package postgres

import (
	"context"
	"reflect"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/contribution/domain"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type assessment struct {
	personVersion string
	uses          []use
	quote         p.QuoteResult
}

func (s *Store) applicable(ctx context.Context, owner, person string, period f.Period) ([]record, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT r.revision::text FROM contribution.enrollment e JOIN contribution.source_record r USING(instance_id,revision)
 WHERE e.instance_id=$1 AND e.person_id=$2 AND r.authority_id=$3 AND r.period && daterange($4::date,$5::date,'[)') AND `+currentRevisionByID+` ORDER BY e.kind`, s.Instance, person, owner, period.From, period.Until)
	if e != nil {
		return nil, dependencyFailure(e)
	}
	revs, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, dependencyFailure(e)
	}
	kinds := d.Kinds()
	slices.Sort(kinds[:])
	if len(revs) != len(kinds) {
		return nil, conflict()
	}
	var records []record
	for i, rev := range revs {
		r, e := s.record(ctx, "enrollment", "", rev)
		if e != nil {
			return nil, e
		}
		if !covers(r.Period, period) || r.Enrollment.Kind != kinds[i] {
			return nil, conflict()
		}
		records = append(records, r)
	}
	return records, nil
}

func (s *Store) applicablePolicy(ctx context.Context, authority, region, kind string, period f.Period) (record, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return record{}, dependencyFailure(e)
	}
	var selectedDay string
	key := sealPolicyKey{authority, region, kind, period}
	locked := s.sealQuote(ctx, tx)
	if locked != nil && locked.authority == authority {
		if saved, ok := locked.setup.policies[key]; ok {
			var today string
			if err := tx.QueryRow(ctx, sealPolicyDaySQL).Scan(&today); err != nil {
				return record{}, dependencyFailure(err)
			}
			if saved.day == today {
				return copySealPolicy(saved.original), nil
			}
		}
	}
	// Select the record and its values together. A second lookup by revision
	// could return a historical, deleted or unrelated policy.
	// Bound the selection before checking its stored values. Otherwise,
	// even a two-person unanalysed import can join every source to itself.
	rows, e := tx.Query(ctx, `WITH selected AS MATERIALIZED (
 SELECT r.instance_id,r.id,r.revision FROM contribution.policy p JOIN contribution.source_record r USING(instance_id,revision)
 WHERE r.instance_id=$1 AND r.authority_id=$2 AND p.region=$3 AND p.kind=$4
 AND r.period && daterange($5::date,$6::date,'[)') AND p.published <= (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date AND `+currentRevisionByID+`
 )
 SELECT r.id::text,r.revision::text,p.revision::text,r.category,r.operation,r.authority_id::text,
 lower(r.period)::text,coalesce(upper(r.period)::text,''),r.period @> daterange($5::date,$6::date,'[)'),
 p.kind,p.region,p.published::text,(statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text,
 p.reference,p.lower_cents,p.upper_cents,p.employee_bps,p.employer_bps,r.instance_id::text,(`+currentRevisionByID+`),selected.id::text,selected.revision::text
 FROM selected
 JOIN contribution.source_record r USING(instance_id,revision)
 JOIN contribution.policy p USING(instance_id,revision)`, s.Instance, authority, region, kind, period.From, period.Until)
	if e != nil {
		return record{}, dependencyFailure(e)
	}
	policies, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (record, error) {
		var r record
		var detail, today, instance, id, revision string
		var full, current bool
		v := new(p.PolicyInput)
		err := row.Scan(&r.ID, &r.Revision, &detail, &r.kind, &r.Action, &r.Authority, &r.From, &r.Until, &full, &v.Kind, &v.Region, &v.Published, &today, &v.Reference, &v.Lower, &v.Upper, &v.Employee, &v.Employer, &instance, &current, &id, &revision)
		if err != nil {
			return record{}, err
		}
		if !current || instance != s.Instance || !ids(r.ID, r.Revision) || id != r.ID || revision != r.Revision || detail != revision || r.kind != "policy" || r.Action != "create" && r.Action != "correct" || r.Authority != authority ||
			v.Kind != kind || v.Region != region || !f.ValidDate(today) || v.Published > today || !r.Period.Valid() || !r.Period.Overlaps(period) || full != covers(r.Period, period) {
			return record{}, verificationFailure{}
		}
		r.Policy = v
		selectedDay = today
		return r, nil
	})
	if e != nil {
		return record{}, dependencyFailure(e)
	}
	for i := range policies {
		r := &policies[i]
		r.adopted, e = s.configurationUses(ctx, r.Revision, "contribution", r.Period)
		if e != nil {
			return record{}, dependencyFailure(e)
		}
		r.PurposeVersion = r.adopted[0].PurposeVersion
		if r.validate() != nil {
			return record{}, verificationFailure{}
		}
	}
	if len(policies) != 1 {
		return record{}, conflict()
	}
	if locked != nil && locked.authority == authority {
		locked.setup.policies[key] = sealPolicy{selectedDay, copySealPolicy(policies[0])}
	}
	return policies[0], nil
}

func (s *Store) calculate(ctx context.Context, g access.Guard, b p.Obligation, old *p.QuoteResult) (assessment, error) {
	return s.calculateWithOriginals(ctx, g, b, old, nil)
}

func (s *Store) calculateWithOriginals(ctx context.Context, g access.Guard, b p.Obligation, old *p.QuoteResult, saved *adoptionPosts) (assessment, error) {
	var a assessment
	period, e := monthPeriod(b.Month)
	if e != nil {
		return a, e
	}
	regs, e := s.applicable(ctx, b.Authority, b.Person, period)
	if e != nil {
		return a, e
	}
	return s.calculateRegistered(ctx, g, b, old, saved, period, regs)
}

// The directory authorizes these exact registrations under the source lock.
// Never replace them with an unchecked second selection during calculation.
func (s *Store) calculateRegistered(ctx context.Context, g access.Guard, b p.Obligation, old *p.QuoteResult, saved *adoptionPosts, period f.Period, regs []record) (assessment, error) {
	var a assessment
	b.AmountCents, b.EmployerCents, b.AuthorityRevisions = 0, 0, nil
	var employer string
	var social *d.Policy
	for i, reg := range regs {
		v := reg.Enrollment
		account, e := s.quoteAccount(ctx, v.Account)
		if e != nil {
			return a, sourceFailure(e, conflict())
		}
		if saved != nil {
			if err := s.matchRecord(ctx, reg); err != nil {
				return a, err
			}
			if err := s.matchRecord(ctx, account); err != nil {
				return a, err
			}
		}
		if account.Revision != v.AccountVersion || !covers(account.Period, period) || account.Authority != reg.Authority ||
			account.Account.Region != b.Region || (account.Account.Scheme == "housing") != (v.Kind == d.Housing) || v.Assignment != b.Assignment {
			return a, conflict()
		}
		if i == 0 {
			employer = account.Account.Employer
			a.personVersion, a.uses, e = s.resolveEmployments(ctx, g, b.Authority, employer, b.Person, b.Assignment, period, nil, saved)
			if e != nil {
				return a, e
			}
			for _, u := range a.uses {
				b.AuthorityRevisions = append(b.AuthorityRevisions, u.purpose.PurposeVersion, u.purpose.Declaration)
			}
		}
		if account.Account.Employer != employer {
			return a, conflict()
		}
		if i > 0 && (v.IncomeYear != regs[0].Enrollment.IncomeYear || v.IncomeYear == 2025 && *v.Declared != *regs[0].Enrollment.Declared) {
			return a, conflict()
		}
		if saved != nil && saved.vacant {
			post, err := originalPost(saved.head, b.Person, b.Assignment)
			if err != nil {
				return a, err
			}
			if reg.Authority != b.Authority || reg.person != b.Person || v.Person != b.Person || v.AssignmentSource != post.Source || reg.employment != post.Employment || account.Account.Employer != post.Employer {
				return a, verificationFailure{}
			}
			if i == 0 {
				if err := s.verifyAdoptedIncome(ctx, post, reg.Period, v.IncomeYear); err != nil {
					return a, err
				}
			}
		}
		for _, u := range a.uses {
			if u.post.Assignment != b.Assignment {
				continue
			}
			ok, err := s.supportsDeclaration(ctx, u.post, reg.Period, v.IncomeYear)
			if err != nil {
				return a, err
			}
			if !ok || u.post.Employment != reg.employment {
				return a, conflict()
			}
			if u.post.Source != v.AssignmentSource {
				// A later personnel action may republish the same historical
				// term. Only the adoption check has verified the stored bearing
				// post, its original enrollment and the full current census. Finish
				// that comparison so the different versions invalidate adoption.
				// A new calculation must always use today's publication.
				if saved == nil || old == nil || i >= len(old.Lines) || old.Lines[i].EnrollmentVersion != reg.Revision ||
					!slices.ContainsFunc(saved.head, func(prior use) bool {
						return prior.post.Assignment == b.Assignment && prior.post.Employment == reg.employment &&
							prior.post.Employer == employer && prior.post.Source == v.AssignmentSource
					}) {
					return a, conflict()
				}
			}
		}
		policy, e := s.applicablePolicy(ctx, b.Authority, b.Region, v.Kind, period)
		if e != nil {
			return a, e
		}
		if saved != nil && (policy.Policy.Kind != v.Kind || policy.Authority != b.Authority || policy.Policy.Region != b.Region || reg.Authority != b.Authority || v.Person != b.Person || account.ID != v.Account) {
			return a, verificationFailure{}
		}
		rule := policy.policy()
		if rule.Kind != d.Housing {
			if social != nil && !social.SameSchedule(rule) {
				return a, conflict()
			}
			social = &rule
		}
		amounts, e := rule.Evaluate(b.Month, *v.Declared, v.Eligibility)
		if e != nil {
			return a, e
		}
		l := p.ObligationLine{ID: f.NewID(), Revision: f.NewID(), Kind: v.Kind, Account: v.Account, AccountVersion: v.AccountVersion,
			Transferred: v.IncomeYear == 2025, Enrollment: reg.ID, EnrollmentVersion: reg.Revision, Policy: policy.ID, PolicyVersion: policy.Revision, BaseVersion: f.NewID(), Assignment: b.Assignment,
			Status: v.Eligibility, Period: period, DeclaredCents: *v.Declared, BaseCents: amounts.Base, EmployeeCents: amounts.Employee, EmployerCents: amounts.Employer,
			EmployeeBPS: rule.EmployeeBPS, EmployerBPS: rule.EmployerBPS, DeltaCents: amounts.Employee, EmployerDeltaCents: amounts.Employer}
		if old != nil {
			prev := old.Lines[i]
			if prev.Kind != l.Kind || prev.Account != l.Account || old.Obligation.Authority != b.Authority {
				return a, conflict()
			}
			l.ID, l.Previous = prev.ID, prev.Revision
			l.DeltaCents -= prev.EmployeeCents
			l.EmployerDeltaCents -= prev.EmployerCents
		}
		if e = s.live(ctx, &l); e != nil {
			return a, e
		}
		if saved != nil {
			if e = s.verifyCurrentLine(ctx, b, l); e != nil {
				return a, e
			}
		}
		a.quote.Lines = append(a.quote.Lines, l)
		b.AmountCents += amounts.Employee
		b.EmployerCents += amounts.Employer
	}
	a.quote.Obligation = b
	return a, nil
}
func (s *Store) adoptedUses(ctx context.Context, b p.Obligation) ([]use, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT assignment_id::text,assignment_source::text,employment_id::text,employer_id::text,coalesce(bu_id::text,''),coalesce(location_id::text,''),lower(period)::text,upper(period)::text,entity_version::text,entity_revision::text,purpose_version::text,declaration_revision::text,bindings::text[] FROM contribution.assignment_use WHERE instance_id=$1 AND revision=$2 ORDER BY assignment_id,period`, s.Instance, b.Revision)
	if e != nil {
		return nil, dependencyFailure(e)
	}
	matches, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (use, error) {
		var u use
		x, y := &u.post, &u.purpose
		e := row.Scan(&x.Assignment, &x.Source, &x.Employment, &x.Employer, &x.BU, &x.Location, &x.From, &x.Until, &y.EntityVersion, &y.EntityRevision, &y.PurposeVersion, &y.Declaration, &y.Bindings)
		y.Period = x.Period
		return u, e
	})

	return matches, dependencyFailure(e)
}

func (s *Store) sameSources(ctx context.Context, a assessment, q p.QuoteResult) (bool, error) {
	matches, err := s.adoptedUses(ctx, q.Obligation)
	if err != nil {
		return false, err
	}
	return s.compareSources(ctx, a, q, matches)
}

func (s *Store) samePerson(ctx context.Context, b p.Obligation, head string) (bool, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return false, e
	}
	var version string
	e = tx.QueryRow(ctx, "SELECT person_version::text FROM contribution.regular_assessment WHERE instance_id=$1 AND revision=$2", s.Instance, b.Revision).Scan(&version)
	if e != nil {
		return false, dependencyFailure(e)
	}
	var exact bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.regular_assessment AS assessment
 WHERE instance_id=$1 AND revision=$2 AND person_version=$3)`, s.Instance, b.Revision, version).Scan(&exact)
	if e != nil {
		return false, dependencyFailure(e)
	}
	if !exact {
		return false, verificationFailure{}
	}
	if !ids(version, head) || s.People == nil {
		return false, verificationFailure{}
	}
	if version == head {
		return true, nil
	}
	same, e := s.People.SameStatutoryIdentity(ctx, b.Person, version, head)
	if e != nil {
		return false, personFailure(e)
	}
	return same, nil
}

func (s *Store) compareSources(ctx context.Context, a assessment, q p.QuoteResult, matches []use) (bool, error) {
	same, e := s.samePerson(ctx, q.Obligation, a.personVersion)
	if e != nil || !same {
		return false, e
	}
	if len(matches) != len(a.uses) {
		return false, nil
	}
	for i, u := range a.uses {
		u.post.RecordNumber = 0 // display only
		u.post.Person, u.post.TermFrom, u.post.TermUntil = "", "", ""
		if u.purpose.Bindings == nil {
			u.purpose.Bindings = []string{}
		}
		if !reflect.DeepEqual(u, matches[i]) {
			return false, nil
		}
	}
	for i, l := range a.quote.Lines {
		prev := q.Lines[i]
		if l.Transferred != prev.Transferred || l.EnrollmentVersion != prev.EnrollmentVersion || l.PolicyVersion != prev.PolicyVersion || l.AccountVersion != prev.AccountVersion ||
			l.EmployeeCents != prev.EmployeeCents || l.EmployerCents != prev.EmployerCents || l.BaseCents != prev.BaseCents {
			return false, nil
		}
	}
	return true, nil
}

func (s *Store) insertAssessment(ctx context.Context, a assessment, subject, key string, digest []byte) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	b := a.quote.Obligation
	if e = s.insertSummary(ctx, &b, subject, key, digest); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "INSERT INTO contribution.regular_assessment VALUES($1,$2,$3)", s.Instance, b.Revision, a.personVersion); e != nil {
		return e
	}
	for _, u := range a.uses {
		x, y := u.post, u.purpose
		_, e = tx.Exec(ctx, `INSERT INTO contribution.assignment_use VALUES($1,$2,$3,$4,$5,$6,nullif($7,'')::uuid,nullif($8,'')::uuid,daterange($9::date,$10::date,'[)'),$11,$12,$13,$14,coalesce($15::uuid[],'{}'))`, s.Instance, b.Revision, x.Assignment, x.Source, x.Employment, x.Employer, x.BU, x.Location, x.From, x.Until, y.EntityVersion, y.EntityRevision, y.PurposeVersion, y.Declaration, y.Bindings)
		if e != nil {
			return e
		}
	}
	for _, l := range a.quote.Lines {
		if l.Previous == "" {
			_, e = tx.Exec(ctx, `INSERT INTO contribution.obligation_account VALUES($1,$2,$3,$4,$5,$6,$7,'CNY',$8)`, s.Instance, l.ID, b.Authority, b.Person, b.Region, l.Kind, l.Period.From, l.Account)
			if e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO contribution.obligation_line VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,nullif($9,'')::uuid,$10,$11,$12,$13,$14,$15,$16,$17)`,
			s.Instance, b.Revision, l.ID, l.Revision, l.Previous, l.EnrollmentVersion, l.PolicyVersion, l.BaseVersion, l.Proof.Revision, l.BaseCents, l.EmployeeCents, l.EmployerCents, l.DeltaCents, l.EmployerDeltaCents, l.PayrollCents, l.CollectedCents, l.ReservedCents)
		if e != nil {
			return e
		}
		if l.ReservedCents > 0 && l.Status == "pending" {
			_, e = tx.Exec(ctx, `INSERT INTO contribution.reservation_review SELECT c.instance_id,c.id,$3 FROM contribution.collection c
 WHERE c.instance_id=$1 AND c.obligation_id=$2 AND c.source_kind='reservation' AND c.original_id IS NULL
 AND NOT EXISTS(SELECT FROM contribution.collection z WHERE z.instance_id=c.instance_id AND z.original_id=c.id)`, s.Instance, l.ID, l.Revision)
			if e != nil {
				return e
			}
		}
	}
	return nil
}

func (s *Store) Determine(ctx context.Context, g access.Guard, in p.DetermineRequest) (p.ContributionView, error) {
	s = s.checkIdentities()
	var zero p.ContributionView
	if !ids(in.Assignment) || in.Expected != "" && !ids(in.Expected) || len(in.Enrollments) != len(d.Kinds()) || !ids(in.Enrollments...) {
		return zero, invalid()
	}
	if _, e := monthPeriod(in.Month); e != nil {
		return zero, e
	}
	in.Enrollments = slices.Clone(in.Enrollments)
	slices.Sort(in.Enrollments)
	if len(slices.Compact(slices.Clone(in.Enrollments))) != len(in.Enrollments) {
		return zero, invalid()
	}
	action := "determine"
	if in.Expected != "" {
		action = "reassess"
	}
	r, digest, e := s.request(ctx, g, in.RequestID, "assessment", action, in)
	if e != nil {
		return zero, e
	}
	if r != nil {
		v, err := s.view(ctx, g, r.quote, "", "")
		if err != nil {
			return zero, receiptFailure(err)
		}
		return checkedReplay(g, v)
	}
	b := p.Obligation{Revision: f.NewID(), Previous: in.Expected, Month: in.Month, Assignment: in.Assignment, Region: "SH", Operator: g.Principal().Login, Evidence: "参缴登记及分项核定", BasisKind: "SYNTHETIC"}
	for _, rev := range in.Enrollments {
		reg, e := s.record(ctx, "enrollment", "", rev)
		if e != nil {
			return zero, e
		}
		if _, e = s.check(ctx, g, reg.scope(), action); e != nil {
			return zero, e
		}
		if b.Person == "" {
			b.Person, b.Authority = reg.person, reg.Authority
		}
		if b.Person != reg.person || b.Authority != reg.Authority || reg.Enrollment.Assignment != b.Assignment {
			return zero, missing()
		}
	}
	head, e := s.Current(ctx, b.Person, b.Month)
	if e != nil {
		return zero, e
	}
	if e = s.sourceLock(ctx, b.Authority, false); e != nil {
		return zero, e
	}
	var old *p.QuoteResult
	if head != nil {
		q, err := s.OriginalQuote(ctx, b.Person, b.Month, head.Revision)
		if err != nil {
			return zero, err
		}
		if _, err = s.view(ctx, g, q, "", action); err != nil {
			return zero, err
		}
		old = &q
	}
	if head == nil && in.Expected != "" || head != nil && head.Revision != in.Expected {
		return zero, conflict()
	}
	a, e := s.calculate(ctx, g, b, old)
	if e != nil {
		return zero, e
	}
	for _, l := range a.quote.Lines {
		if !slices.Contains(in.Enrollments, l.EnrollmentVersion) {
			return zero, conflict()
		}
	}
	if old != nil {
		same, err := s.sameSources(ctx, a, *old)
		if err != nil {
			return zero, err
		}
		if same {
			return zero, conflict()
		}
	}
	v, e := s.view(ctx, g, a.quote, "", action)
	if e != nil {
		return zero, e
	}
	if e = s.retained(ctx, b.Person, a.personVersion); e != nil {
		return zero, e
	}
	if e = s.insertAssessment(ctx, a, g.Principal().ID, in.RequestID, digest); e != nil {
		return zero, e
	}
	if e = s.saveReceipt(ctx, g, in.RequestID, "assessment", action, b.Assignment, b.Revision, digest); e != nil {
		return zero, e
	}
	return v, nil
}

var _ p.OperatorService[access.Guard] = (*Store)(nil)

func (s *Store) Assessment(ctx context.Context, g access.Guard, in p.AssessmentQuery) (p.ContributionView, error) {
	s = s.checkIdentities()
	var zero p.ContributionView
	period, e := monthPeriod(in.Month)
	if e != nil {
		return zero, e
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return zero, e
	}
	if in.Revision != "" && !ids(in.Revision) {
		return zero, invalid()
	}
	if in.IncludePayrollCollections {
		if !ids(in.Account, in.Person, in.ID, in.Revision) || in.Assignment != "" {
			return zero, invalid()
		}
		v, err := s.WithGuard(g).assessmentCollections(ctx, g, in, period)
		if expiredAccess(err) || unavailable(err) {
			return zero, missing()
		}
		return v, err
	}
	var person, rev string
	if in.Account != "" {
		if !ids(in.Account, in.Person) || in.ID != "" && !ids(in.ID) || in.Revision != "" && in.ID == "" || in.Assignment != "" && !ids(in.Assignment) {
			return zero, invalid()
		}
		e = tx.QueryRow(ctx, `SELECT b.person_id::text,b.revision::text FROM contribution.obligation b
         JOIN contribution.obligation_line l ON l.instance_id=b.instance_id AND l.summary_revision=b.revision
         JOIN contribution.obligation_account a ON a.instance_id=l.instance_id AND a.id=l.obligation_id
         WHERE b.instance_id=$1 AND b.person_id=$2 AND b.month=$3 AND a.account_id=$4
         AND ($5::text='' OR l.obligation_id=nullif($5,'')::uuid)
         AND ($6::text='' OR l.revision=nullif($6,'')::uuid)
         AND ($7::text='' OR b.assignment_id=nullif($7,'')::uuid) ORDER BY b.ordinal DESC LIMIT 1`,
			s.Instance, in.Person, period.From, in.Account, in.ID, in.Revision, in.Assignment).Scan(&person, &rev)
	} else {
		if !ids(in.Assignment) || in.ID != "" || in.Person != "" {
			return zero, invalid()
		}
		e = tx.QueryRow(ctx, `SELECT b.person_id::text,b.revision::text FROM contribution.obligation b JOIN contribution.regular_assessment r USING(instance_id,revision)
         WHERE b.instance_id=$1 AND b.assignment_id=$2 AND b.month=$3 AND ($4::text='' OR b.revision=nullif($4,'')::uuid) ORDER BY b.ordinal DESC LIMIT 1`, s.Instance, in.Assignment, period.From, in.Revision).Scan(&person, &rev)
	}
	if e == pgx.ErrNoRows {
		return zero, missing()
	}
	if e != nil {
		return zero, e
	}
	q, e := s.OriginalQuote(ctx, person, in.Month, rev)
	if e != nil {
		return zero, e
	}
	if q.Obligation.Revision != rev || q.Obligation.Person != person || q.Obligation.Month != in.Month {
		return zero, verificationFailure{}
	}
	if e = s.matchObligation(ctx, q.Obligation, false); e != nil {
		return zero, collectionFailure(e)
	}
	if e = s.matchAssessment(ctx, q); e != nil {
		return zero, collectionFailure(e)
	}
	if in.Revision == "" {
		if _, e = s.view(ctx, g, q, in.Account, ""); e != nil {
			return zero, e
		}
		head, e := s.Current(ctx, person, in.Month)
		if e != nil {
			return zero, e
		}
		if e = s.sourceLock(ctx, q.Obligation.Authority, false); e != nil {
			return zero, e
		}
		if head == nil || head.Revision != rev {
			return zero, conflict()
		}
		for i := range q.Lines {
			if in.Account != "" && q.Lines[i].Account != in.Account {
				continue
			}
			if e = s.currentLine(ctx, g, q.Obligation, &q.Lines[i]); e != nil {
				return zero, e
			}
		}
	}
	if in.ID != "" {
		q.Lines = slices.DeleteFunc(q.Lines, func(l p.ObligationLine) bool { return l.ID != in.ID })
	}
	return s.view(ctx, g, q, in.Account, "")
}
