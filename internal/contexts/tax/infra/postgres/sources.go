package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// SourceAccess resolves the legal principal, actual person and assignments,
// and checks both sides of a change on the caller's transaction.
type SourceAccess func(context.Context, string, p.SourceCommand, *p.Source) (p.SourceAuthority, error)

func onlyValue(kind string, v p.SourceValue) bool {
	total := 0
	for k, present := range map[string]bool{"registration": v.Registration != nil, "policy": v.Policy != nil, "identity": v.Identity != nil, "opening": v.Opening != nil, "deduction": v.Deduction != nil} {
		if present {
			if k != kind {
				return false
			}
			total++
		}
	}
	return total == 1
}

func (s *RegularStore) Maintain(ctx context.Context, auth SourceAccess, subject, key, kind string, in p.SourceCommand) (p.Source, error) {
	var zero p.Source
	if auth == nil || !slices.Contains([]string{"create", "correct", "delete"}, in.Action) ||
		(in.Action == "create" && (in.ID != "" || in.Expected != "")) ||
		(in.Action != "create" && (!f.ValidID(in.ID) || !f.ValidID(in.Expected))) ||
		(in.Action == "delete" && in.SourceValue != (p.SourceValue{})) ||
		(in.Action != "delete" && (!in.Period.Valid() || !onlyValue(kind, in.SourceValue))) {
		return zero, pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	r, err := s.receipt(ctx, subject, key, in.Action, kind, in)
	if err != nil {
		return zero, err
	}
	var prev *p.Source
	if in.Expected != "" {
		orig, err := s.Source(ctx, kind, in.ID, in.Expected)
		if err != nil {
			return zero, err
		}
		prev = &orig
	}
	if r.original != "" {
		original, err := s.Source(ctx, kind, r.original, r.revision)
		if err != nil {
			return zero, err
		}
		// The digest still covers Expected. For a receipt use only the
		// two stored originals and their current permissions. Never resolve
		// a prospective source again on this path.
		if original.Previous != in.Expected || original.Action != in.Action {
			return zero, pending()
		}
		replay := p.SourceCommand{Action: in.Action}
		if prev != nil {
			if _, err = auth(ctx, kind, replay, prev); err != nil {
				return zero, err
			}
		}
		if _, err = auth(ctx, kind, replay, &original); err != nil {
			return zero, err
		}
		return original, nil
	}
	a, err := auth(ctx, kind, in, prev)
	if err != nil {
		return zero, err
	}
	if !f.ValidID(a.Authority) {
		return zero, pending()
	}
	if err = dbtx.Lock(ctx, "tax/source/"+s.Instance+"/"+a.Authority); err != nil {
		return zero, err
	}
	var scope string
	err = tx.QueryRow(ctx, "SELECT id::text FROM tax.withholding_scope WHERE instance_id=$1 AND authority_id=$2", s.Instance, a.Authority).Scan(&scope)
	if errors.Is(err, pgx.ErrNoRows) && kind == "registration" && in.Action == "create" {
		scope = f.NewID()
		_, err = tx.Exec(ctx, "INSERT INTO tax.withholding_scope(instance_id,id,authority_id) VALUES($1,$2,$3)", s.Instance, scope, a.Authority)
	}
	if err != nil {
		return zero, originalError(err)
	}
	if in.Action == "delete" {
		in.SourceValue = prev.SourceValue
	}
	if in.Authority != "" && in.Authority != a.Authority || in.Scope != "" && in.Scope != scope || in.Person != a.Person ||
		(kind == "identity" || kind == "deduction" || kind == "opening") != f.ValidID(a.Person) {
		return zero, pending()
	}
	if prev != nil && (prev.Scope != scope || prev.Person != in.Person || prev.Action == "delete") {
		return zero, pending()
	}
	id := in.ID
	if id == "" {
		id = f.NewID()
	}
	if in.Person != "" {
		if err := dbtx.Lock(ctx, "tax/deductions/"+s.Instance+"/"+in.Person); err != nil {
			return zero, err
		}
	}
	var conflict bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.source_record r
 WHERE r.instance_id=$1 AND r.scope_id=$2 AND r.kind=$3 AND r.person_id IS NOT DISTINCT FROM nullif($4,'')::uuid
 AND (r.previous=nullif($5,'')::uuid OR (r.id<>$6 AND r.action<>'delete' AND r.kind<>'deduction'
 AND r.period && daterange($7::date,nullif($8,'')::date,'[)')
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision))))`,
		s.Instance, scope, kind, in.Person, in.Expected, id, in.From, in.Until).Scan(&conflict)
	if err != nil {
		return zero, err
	}
	if conflict {
		return zero, pending()
	}
	if in.Expected != "" {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.regular_assessment a JOIN tax.promise p USING(instance_id,revision)
 WHERE a.instance_id=$1 AND ($2::uuid IN (a.identity_revision,a.registration_revision,a.policy_revision,a.opening_revision)
 OR EXISTS(SELECT FROM tax.deduction_basis u WHERE u.instance_id=a.instance_id AND u.revision=a.revision AND u.deduction_revision=$2)))
 OR EXISTS(SELECT FROM tax.deduction_use WHERE instance_id=$1 AND deduction_revision=$2 AND opening_revision IS NOT NULL)`, s.Instance, in.Expected).Scan(&conflict)
		if err != nil {
			return zero, err
		}
		if conflict && (in.Action == "delete" || kind == "opening") {
			return zero, pending()
		}
	}
	revision := f.NewID()
	_, err = tx.Exec(ctx, `INSERT INTO tax.source_record(instance_id,id,revision,previous,kind,action,scope_id,person_id,period,operator_id)
 VALUES($1,$2,$3,nullif($4,'')::uuid,$5,$6,$7,nullif($8,'')::uuid,daterange($9::date,nullif($10,'')::date,'[)'),$11)`,
		s.Instance, id, revision, in.Expected, kind, in.Action, scope, in.Person, in.From, in.Until, subject)
	if err != nil {
		return zero, err
	}
	if in.Action != "delete" {
		if err = s.saveValue(ctx, kind, revision, scope, a, in.SourceValue); err != nil {
			return zero, err
		}
	}
	if err = s.saveReceipt(ctx, r, id, revision); err != nil {
		return zero, err
	}
	return s.Source(ctx, kind, id, revision)
}

func (s *RegularStore) saveValue(ctx context.Context, kind, rev, scope string, a p.SourceAuthority, v p.SourceValue) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	if kind == "registration" || kind == "policy" {
		if err = s.savePrincipal(ctx, rev, v, a.Purposes); err != nil {
			return err
		}
	} else if v.PurposeVersion != "" {
		return pending()
	}
	if a.Person != "" && len(a.Assignments) == 0 {
		return pending()
	}
	for _, span := range a.Assignments {
		if span.Employer != a.Authority || !span.Valid() || !span.Period.Overlaps(v.Period) || !f.ValidID(span.Assignment) || !f.ValidID(span.Source) || !f.ValidID(span.Declaration) || !f.ValidID(span.PurposeVersion) || !f.ValidID(span.EntityVersion) || !f.ValidID(span.EntityRevision) {
			return pending()
		}
		var bindings [2]string
		if len(span.Bindings) > len(bindings) {
			return pending()
		}
		copy(bindings[:], span.Bindings)
		_, err = tx.Exec(ctx, `INSERT INTO tax.source_assignment_use(instance_id,revision,assignment_id,source_id,employer_id,period,purpose_version,declaration_revision,
 entity_version,entity_revision,bu_id,location_id,binding_1,binding_2)
 VALUES($1,$2,$3,$4,$5,daterange($6::date,nullif($7,'')::date,'[)'),$8,$9,$10,$11,nullif($12,'')::uuid,nullif($13,'')::uuid,nullif($14,'')::uuid,nullif($15,'')::uuid)`,
			s.Instance, rev, span.Assignment, span.Source, span.Employer, span.From, span.Until, span.PurposeVersion, span.Declaration,
			span.EntityVersion, span.EntityRevision, span.BU, span.Location, bindings[0], bindings[1])
		if err != nil {
			return err
		}
	}
	switch kind {
	case "registration":
		r := v.Registration
		if r.Region != "SH" || strings.TrimSpace(r.Number) == "" {
			return pending()
		}
		_, err = tx.Exec(ctx, `INSERT INTO tax.withholding_registration(instance_id,revision,region,registration_no)
 VALUES($1,$2,$3,$4)`, s.Instance, rev, r.Region, r.Number)
	case "identity":
		i := v.Identity
		if !f.ValidID(a.AssignmentSource) || !f.ValidID(i.Assignment) || !f.ValidID(i.Registration) || i.Residence != "resident" || i.Method != "monthly" || strings.TrimSpace(i.Evidence) == "" {
			return pending()
		}
		if (i.HousingAverage2024 == nil) != (i.HousingProof2024 == "") || i.HousingAverage2024 != nil && (*i.HousingAverage2024 <= 0 || utf8.RuneCountInString(i.HousingProof2024) > 500 || strings.TrimSpace(i.HousingProof2024) != i.HousingProof2024) {
			return pending()
		}
		tag, e := tx.Exec(ctx, `INSERT INTO tax.tax_identity(instance_id,revision,assignment_id,assignment_source,registration_revision,residence,expense_method,evidence,housing_average_2024_cents,housing_average_2024_proof)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$10,nullif($11::text,'') FROM tax.source_record r WHERE r.instance_id=$1 AND r.revision=$5 AND r.scope_id=$9 AND r.kind='registration' AND r.action<>'delete'
 AND NOT EXISTS (SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)`, s.Instance, rev, i.Assignment, a.AssignmentSource, i.Registration, i.Residence, i.Method, i.Evidence, scope, i.HousingAverage2024, i.HousingProof2024)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return pending()
		}
	case "policy":
		t := v.Policy
		if t.Region != "SH" || !f.ValidDate(t.Published) || strings.TrimSpace(t.Reference) == "" {
			return pending()
		}
		pol := d.Policy{Revision: rev, MonthlyExpense: t.MonthlyExpense, Effective: v.Period}
		for _, br := range t.Brackets {
			pol.Brackets = append(pol.Brackets, d.Bracket{Upper: br.Ceiling, RateBPS: br.Rate, Quick: br.Quick})
		}
		if err = pol.Validate(); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO tax.tax_policy(instance_id,revision,region,published,reference,monthly_expense) VALUES($1,$2,$3,$4,$5,$6)`, s.Instance, rev, t.Region, t.Published, t.Reference, t.MonthlyExpense)
		if err != nil {
			return err
		}
		for n, br := range t.Brackets {
			_, err = tx.Exec(ctx, `INSERT INTO tax.rate_bracket(instance_id,revision,position,ceiling,rate_bps,quick) VALUES($1,$2,$3,$4,$5,$6)`, s.Instance, rev, n+1, br.Ceiling, br.Rate, br.Quick)
			if err != nil {
				return err
			}
		}
	case "deduction":
		a := v.Deduction
		if !slices.Contains([]string{"none", "additional", "other", "relief", "exempt"}, a.Category) || a.Item == "" || a.Item == "majorMedical" || a.Beneficiary == "" ||
			a.Proof == "" || a.Revision == "" || a.Amount == nil || *a.Amount < 0 || a.Share <= 0 || a.Share > 10000 || a.Category == "none" && *a.Amount != 0 {
			return pending()
		}
		_, err = tx.Exec(ctx, `INSERT INTO tax.deduction(instance_id,revision,category,item,beneficiary,proof_id,proof_revision,share_bps,monthly_cents)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.Instance, rev, a.Category, a.Item, a.Beneficiary, a.Proof, a.Revision, a.Share, *a.Amount)
		if err == nil {
			err = s.verifyDeclaration(ctx, rev, "")
		}
	case "opening":
		v.Authority = a.Authority
		return s.saveOpening(ctx, rev, scope, v)
	default:
		return pending()
	}
	return err
}

func (s *RegularStore) saveOpening(ctx context.Context, rev, scope string, v p.SourceValue) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	o := v.Opening
	year := v.From[:4]
	if v.From != year+"-01-01" || o.Months == nil || strings.TrimSpace(o.Origin) == "" {
		return pending()
	}
	months := make([]d.Month, 0, len(o.Months))
	for _, m := range o.Months {
		if m.Employed == nil || m.Income == nil || m.Exempt == nil || m.Expenses == nil || m.Special == nil || m.Additional == nil || m.Other == nil || m.Relief == nil || m.Withheld == nil {
			return pending()
		}
		months = append(months, d.Month{Source: m.Line, Month: m.Month, Employed: *m.Employed, Totals: d.Totals{Income: *m.Income, Exempt: *m.Exempt, Expenses: *m.Expenses, Special: *m.Special, Additional: *m.Additional, Other: *m.Other, Relief: *m.Relief, Withheld: *m.Withheld}})
	}
	totals, err := d.CheckOpening(year, o.Through, o.Origin, o.NoPrior, months)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.ledger(instance_id,id,person_id,scope_id,income_year,income_class,currency)
 VALUES($1,$2,$3,$4,$5::text::integer,'WAGES','CNY') ON CONFLICT DO NOTHING`, s.Instance, f.NewID(), v.Person, scope, year)
	if err != nil {
		return err
	}
	var ledger string
	err = tx.QueryRow(ctx, `SELECT id::text FROM tax.ledger WHERE instance_id=$1 AND person_id=$2 AND scope_id=$3 AND income_year=$4::text::integer AND income_class='WAGES' AND currency='CNY'`, s.Instance, v.Person, scope, year).Scan(&ledger)
	if err != nil {
		return err
	}
	if err = dbtx.Lock(ctx, "tax/ledger/"+s.Instance+"/"+ledger); err != nil {
		return err
	}
	var used bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.assessment a WHERE a.instance_id=$1 AND a.person_id=$2
 AND a.authority_id=$3 AND extract(year FROM a.month)::integer=$4::text::integer AND NOT EXISTS(
 SELECT FROM tax.regular_assessment x WHERE x.instance_id=a.instance_id AND x.revision=a.revision))
 OR EXISTS(SELECT FROM tax.regular_assessment a JOIN tax.promise c USING(instance_id,revision) WHERE a.instance_id=$1 AND a.ledger_id=$5)`,
		s.Instance, v.Person, v.Authority, year, ledger).Scan(&used)
	if err != nil {
		return err
	}
	if used {
		return pending()
	}
	tag, err := tx.Exec(ctx, `INSERT INTO tax.opening(instance_id,revision,ledger_id,origin,no_prior,through_month)
 VALUES($1,$2,$3,$4,$5,nullif($6,'-01')::date) ON CONFLICT DO NOTHING`, s.Instance, rev, ledger, o.Origin, o.NoPrior, o.Through+"-01")
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return pending()
	}
	// Match both directions against other active openings and promises.
	// A monthly total has no proof lines, so it occupies that entire month.
	for i, m := range months {
		if m.Special > 0 {
			var taken bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.opening_month m JOIN tax.source_record r USING(instance_id,revision)
 WHERE m.instance_id=$1 AND r.person_id=$2 AND m.month=$3 AND m.special>0 AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision))
 OR EXISTS(SELECT FROM tax.applied_proof p JOIN tax.promise c USING(instance_id,revision)
 JOIN tax.assessment x USING(instance_id,revision)
 JOIN tax.regular_assessment a USING(instance_id,revision)
 WHERE extract(year FROM a.planned_date)=extract(year FROM p.business_day) AND p.instance_id=$1 AND x.person_id=$2 AND p.month=$3 AND p.status='paid'
 AND NOT EXISTS(SELECT FROM tax.promise_release z WHERE z.instance_id=c.instance_id AND z.commitment_id=c.id))`, s.Instance, v.Person, m.Month+"-01").Scan(&taken)
			if err != nil {
				return err
			}
			if taken {
				return pending()
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO tax.opening_month(instance_id,revision,month,source_line,employed,income,exempt,expenses,special,additional,other_amount,relief,withheld)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, s.Instance, rev, m.Month+"-01", m.Source, m.Employed, m.Income, m.Exempt, m.Expenses, m.Special, m.Additional, m.Other, m.Relief, m.Withheld)
		if err != nil {
			return err
		}
		remaining := m.Additional
		for _, use := range o.Months[i].Uses {
			if !f.ValidID(use.Revision) || use.Amount <= 0 || use.Amount > remaining || use.Share <= 0 || use.Share > 10000 {
				return pending()
			}
			if err := s.verifyDeclaration(ctx, use.Revision, ""); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `INSERT INTO tax.deduction_use(instance_id,revision,opening_revision,deduction_revision,month,cents,share_bps)
 SELECT $1,$2,$2,$3,$4,$5,$6 FROM tax.source_record r JOIN tax.deduction d USING(instance_id,revision)
 WHERE r.instance_id=$1 AND r.revision=$3 AND r.scope_id=$7 AND r.person_id=$8 AND d.category='additional'
 AND r.period @> $4::date AND d.share_bps=$6 AND d.monthly_cents>=$5 AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)
 AND NOT EXISTS(SELECT FROM tax.deduction_use u JOIN tax.deduction x ON (x.instance_id,x.revision)=(u.instance_id,u.deduction_revision)
 JOIN tax.source_record y ON (y.instance_id,y.revision)=(x.instance_id,x.revision)
 LEFT JOIN tax.promise c ON (c.instance_id,c.revision)=(u.instance_id,u.assessment_revision)
 WHERE u.instance_id=$1 AND y.person_id=r.person_id AND x.category=d.category AND x.item=d.item
 AND (x.beneficiary=d.beneficiary OR x.item='elderCare') AND u.month=$4
 AND ((u.opening_revision IS NOT NULL AND NOT EXISTS(SELECT FROM tax.source_record z WHERE z.instance_id=u.instance_id AND z.previous=u.opening_revision))
 OR (c.id IS NOT NULL AND NOT EXISTS(SELECT FROM tax.promise_release z WHERE z.instance_id=c.instance_id AND z.commitment_id=c.id))))`, s.Instance, rev, use.Revision, m.Month+"-01", use.Amount, use.Share, scope, v.Person)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return pending()
			}
			remaining -= use.Amount
		}
		if remaining != 0 {
			return pending()
		}
	}
	l := accountState{}
	l.Person, l.Year, l.Withholding, l.Authority = v.Person, year, scope, v.Authority
	l.Origin = rev
	l.opening = totals
	l.OpeningThrough = o.Through
	if err = s.checkOpeningUses(ctx, l); err != nil {
		return err
	}
	choices, err := s.deductionChoices(ctx, l)
	if err != nil {
		return err
	}
	return s.annualElection(ctx, l, choices)
}
