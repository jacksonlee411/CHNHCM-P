package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"

	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type assessmentBasis struct {
	HousingAverage2024   *int64          `json:"housingAverage2024,omitempty"`
	HousingProof2024     string          `json:"housingProof2024,omitempty"`
	annual               []p.SourceSlice // pre-union order for verification of complete earlier digests
	Plan                 p.Plan
	Input                d.Proposal
	Policy               d.Policy
	Account              accountState
	Registration, Region string
	Slices               []p.SourceSlice
	Contributions        ContributionBasis
	Declarations         []string
	Deductions           []appliedDeduction
	PriorTax, PriorGross int64
	Output               d.Projection
}
type appliedDeduction struct {
	Revision, Month, Category string
	Amount, Share             int64
}

func (b assessmentBasis) digest() ([]byte, error) {
	// anchor is private. Include its original keys explicitly in the digest.
	type event struct {
		ID, Result, Period, Commitment string
		Sequence                       int64
	}
	var events []event
	for _, v := range b.Account.Confirmed {
		events = append(events, event{v.id, v.result, v.period, v.commitment, v.sequence})
	}
	data, err := json.Marshal(struct {
		Basis  assessmentBasis
		Events []event
	}{b, events})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return sum[:], nil
}

func (s *RegularStore) rules(ctx context.Context, b *assessmentBasis) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	l := b.Account
	// Registration and policy are the only sources without a person.
	// Bound the three uses of active to this person and those shared rows.
	// A successor has the same source id, even if deleted or out of period.
	var post, source string
	err = dbtx.IndexedRead(ctx, tx, func() error {
		rows, err := tx.Query(ctx, `WITH active AS (SELECT r.* FROM (
 SELECT * FROM tax.source_record WHERE instance_id=$1 AND scope_id=$2 AND person_id=$4 AND kind='identity'
 UNION ALL
 SELECT * FROM tax.source_record WHERE instance_id=$1 AND scope_id=$2 AND person_id IS NULL
 ) r WHERE r.period @> $3::date AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.id=r.id AND n.previous=r.revision OFFSET 0))
 SELECT i.assignment_id::text,i.assignment_source::text,i.revision::text,w.revision::text,w.region,t.revision::text,t.monthly_expense,i.housing_average_2024_cents,coalesce(i.housing_average_2024_proof,''),
 to_char(lower(pr.period),'YYYY-MM-DD'),coalesce(to_char(upper(pr.period),'YYYY-MM-DD'),'')
 FROM active ir
 JOIN LATERAL (SELECT * FROM tax.tax_identity
 WHERE instance_id=ir.instance_id AND revision=ir.revision OFFSET 0) i ON true
 JOIN active wr ON wr.revision=i.registration_revision JOIN tax.withholding_registration w ON (w.instance_id,w.revision)=(wr.instance_id,wr.revision)
 JOIN active pr ON pr.kind='policy' JOIN tax.tax_policy t ON (t.instance_id,t.revision)=(pr.instance_id,pr.revision)
 WHERE ir.person_id=$4 AND i.residence='resident' AND i.expense_method='monthly'
 AND w.region=t.region AND t.published<=$3 AND ir.kind='identity' AND wr.kind='registration'`, s.Instance, l.Withholding, b.Input.Date, l.Person)
		if err != nil {
			return err
		}
		_, err = pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (int, error) {
			return 0, row.Scan(&post, &source, &b.Input.IdentityRevision, &b.Registration, &b.Region, &b.Policy.Revision, &b.Policy.MonthlyExpense, &b.HousingAverage2024, &b.HousingProof2024, &b.Policy.Effective.From, &b.Policy.Effective.Until)
		})
		if errors.Is(err, pgx.ErrTooManyRows) {
			return pending()
		}
		return originalError(err)
	})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(b.Slices, func(span p.SourceSlice) bool {
		return span.Assignment == post && span.Source == source && span.Employer == l.Authority && span.From <= b.Input.Date && span.Until > b.Input.Date[:4]+"-01-01"
	}) {
		return pending()
	}
	for _, revision := range []string{b.Registration, b.Policy.Revision} {
		if err = s.checkPrincipal(ctx, l.Authority, revision); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `SELECT ceiling,rate_bps,quick FROM tax.rate_bracket WHERE instance_id=$1 AND revision=$2 ORDER BY position`, s.Instance, b.Policy.Revision)
	if err != nil {
		return err
	}
	b.Policy.Brackets, err = pgx.CollectRows(rows, pgx.RowToStructByPos[d.Bracket])
	return err
}

func (s *RegularStore) proofs(ctx context.Context, b *assessmentBasis) ([]d.Applied, error) {
	var prior []d.Applied
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	l := b.Account
	// A single seal grows the initially empty promise table before it can
	// be analysed. Keep the lookup by person, across all payers and years.
	// OFFSET 0 preserves the correlated probes. As in payroll_revisions,
	// using IS NOT DISTINCT FROM on the non-null instance prevents an
	// instance-only scan on an unrelated promise or release index.
	err = dbtx.IndexedRead(ctx, tx, func() error {
		rows, err := tx.Query(ctx, `SELECT pr.kind,to_char(pr.month,'YYYY-MM'),pr.origin,pr.event_id,pr.line_id
 FROM tax.assessment x
 JOIN LATERAL (SELECT c.id,c.revision FROM tax.promise c
 WHERE c.instance_id IS NOT DISTINCT FROM $1::uuid AND c.revision=x.revision OFFSET 0) selected ON true
 JOIN LATERAL (SELECT kind,month,origin,event_id,line_id FROM tax.applied_proof pr
 WHERE pr.instance_id=$1 AND pr.revision=selected.revision AND pr.status='paid' OFFSET 0) pr ON true
 WHERE x.instance_id=$1 AND x.person_id=$2 AND NOT EXISTS(
 SELECT FROM tax.promise_release r WHERE r.instance_id IS NOT DISTINCT FROM $1::uuid AND r.commitment_id=selected.id OFFSET 0)`, s.Instance, l.Person)
		if err != nil {
			return err
		}
		prior, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d.Applied, error) {
			var k, m, origin, event, line string
			err := row.Scan(&k, &m, &origin, &event, &line)
			return d.Applied{Key: k + "/" + m, Evidence: proofKey(origin, event, line)}, err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	cb, err := s.Contributions(ctx, b.Plan)
	if err != nil {
		return nil, err
	}
	if cb.Revision != b.Plan.ContributionRevision || !f.ValidID(cb.Revision) || cb.Expected == nil {
		return nil, pending()
	}
	b.Contributions = cb
	b.Input.ContributionVersion = cb.Revision
	b.Input.ContributionKeys = slices.Clone(cb.Expected)
	for i, c := range cb.Proofs {
		if c.Person != l.Person || c.Month != b.Plan.Month || !f.ValidID(c.Account) || !f.ValidID(c.Obligation) || !f.ValidID(c.Revision) ||
			!f.ValidID(c.ProofRevision) || c.Kind == "" || c.Origin == "" || !f.ValidDate(c.BusinessDay) || c.BusinessDay > b.Input.Date || c.BusinessDay[:7] != c.Month || c.Status == "paid" && c.PaidOn != c.BusinessDay || c.Event == "" || c.Line == "" || c.SourceVersion == "" {
			return nil, pending()
		}
		if err := b.applyHousingLimit(&c); err != nil {
			return nil, err
		}
		b.Contributions.Proofs[i].Limit = c.Limit
		// A monthly opening without detailed insurance lines reserves its
		// entire special deduction month. Do not infer a remaining allowance.
		// resolve holds this person's deduction lock across all payers.
		// Every proof above must match that same person and month.
		if i == 0 {
			var overlap bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.opening_month m JOIN tax.source_record r USING(instance_id,revision)
 WHERE m.instance_id=$1 AND r.person_id=$2 AND m.month=$3 AND m.special>0 AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision))`, s.Instance, l.Person, c.Month+"-01").Scan(&overlap)
			if err != nil {
				return nil, err
			}
			if overlap {
				return nil, pending()
			}
		}
		b.Input.Contributions = append(b.Input.Contributions, d.Contribution{Key: c.Kind + "/" + c.Month, Evidence: proofKey(c.Origin, c.Event, c.Line), Revision: c.ProofRevision, Status: c.Status, PaidOn: c.PaidOn, Paid: c.Paid, Limit: c.Limit})
	}
	return prior, nil
}

func proofKey(origin, event, line string) string {
	return strconv.Itoa(len(origin)) + ":" + origin + strconv.Itoa(len(event)) + ":" + event + line
}

// A known change cannot mask a missing original in the confirmed prefix.
// The caller supplies only fully collected uses, never a partly evaluated
// set of deductions. The ledger and source locks are still held here.
func (s *RegularStore) verifyPriorChange(ctx context.Context, l accountState, cause error) error {
	if isAdoptionChange(cause) {
		if late := s.verifyChain(ctx, l, nil, true, nil); late != nil && !isAdoptionChange(late) {
			return late
		}
	}
	return cause
}

func (s *RegularStore) resolve(ctx context.Context, in p.EvaluateRequest, check *deductionCheck) (assessmentBasis, error) {
	var b assessmentBasis
	if s.Plan == nil || s.Employment == nil || s.Contributions == nil || !f.ValidID(in.Proposal) || !f.ValidID(in.Revision) {
		return b, pending()
	}
	plan, err := s.Plan(ctx, in.Proposal, in.Revision)
	if err != nil {
		return b, err
	}
	if plan.ID != in.Proposal || plan.Revision != in.Revision || !f.ValidID(plan.Person) || !f.ValidID(plan.Authority) || !f.ValidID(plan.Period) ||
		!f.ValidID(plan.Assignment) || !f.ValidDate(plan.PlannedDate) || !f.ValidDate(plan.Month+"-01") || plan.Personal < 0 {
		return b, pending()
	}
	b.Plan = plan
	window := withholdingEmploymentPeriod(plan.PlannedDate)
	if !window.Valid() {
		return b, pending()
	}
	b.Slices, err = s.Employment(ctx, plan.Person, plan.Authority, window)
	if err != nil {
		return b, err
	}
	if err = dbtx.Lock(ctx, "tax/"+s.Instance+"/"+plan.Person+"/"+plan.Month); err != nil {
		return b, err
	}
	if err = dbtx.Lock(ctx, "tax/source/"+s.Instance+"/"+plan.Authority); err != nil {
		return b, err
	}
	if err = dbtx.Lock(ctx, "tax/deductions/"+s.Instance+"/"+plan.Person); err != nil {
		return b, err
	}
	l, err := s.lockLedger(ctx, in.Ledger, 0)
	if err != nil {
		return b, err
	}
	if l.Authority != plan.Authority || l.Person != plan.Person || l.Year != plan.PlannedDate[:4] {
		return b, pending()
	}
	if l.Pending || l.Version != in.ExpectedVersion {
		// A new evaluation must still wait for the ledger. Only reassess has
		// checked the original request and its receipt. The locked ledger has
		// supplied every entry in order, including the original base version.
		if check == nil || in.ExpectedVersion < 1 || in.ExpectedVersion > l.Version || l.Origin != in.OpeningRevision {
			return b, pending()
		}
		return b, s.verifyLedgerChange(ctx, l, in.Ledger)
	}
	if l.Origin != in.OpeningRevision {
		// Only reassess has verified the original command and its receipt.
		// A new request with an arbitrary opening retains the old rejection.
		if check == nil || !f.ValidID(in.OpeningRevision) {
			return b, pending()
		}
		tx, err := dbtx.Require(ctx)
		if err != nil {
			return b, err
		}
		// A deleted mistaken opening may be replaced by a new record on
		// this ledger. Require both the original record's explicit deletion
		// and the replacement currently adopted by the same account. Neither
		// a missing source nor a user-supplied foreign reference is sufficient.
		var replaced bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM tax.opening o
 JOIN tax.source_record r ON (r.instance_id,r.revision)=(o.instance_id,o.revision)
 JOIN tax.opening current_opening ON (current_opening.instance_id,current_opening.ledger_id)=(o.instance_id,o.ledger_id)
 JOIN tax.source_record h ON (h.instance_id,h.revision)=(current_opening.instance_id,current_opening.revision)
 WHERE o.instance_id=$1 AND o.ledger_id=$2 AND o.revision=$3
 AND h.revision=$4 AND (r.scope_id,r.person_id)=(h.scope_id,h.person_id)
 AND r.kind='opening' AND r.action<>'delete' AND h.kind='opening' AND h.action<>'delete'
 AND ((h.id=r.id AND h.action='correct') OR
      (h.id<>r.id AND EXISTS(SELECT FROM tax.source_record removed
        WHERE (removed.instance_id,removed.id)=(r.instance_id,r.id)
        AND removed.kind='opening' AND removed.action='delete'))))`,
			s.Instance, l.ID, in.OpeningRevision, l.Origin).Scan(&replaced)
		if err != nil {
			return b, err
		}
		if !replaced {
			return b, pending()
		}
		return b, s.verifyPriorChange(ctx, l, adoptionChanged())
	}
	b.Account = l
	b.Account.check = check
	if check != nil {
		if err = check.verify(ctx, s, l, plan.PlannedDate); err != nil {
			return b, err
		}
	}
	b.Input = d.Proposal{WageMonth: plan.Month, Account: l.Account, ID: plan.ID, Revision: plan.Revision, Date: plan.PlannedDate, Order: plan.Order, ExpectedVersion: l.Version}
	for _, span := range b.Slices {
		if span.Employer != plan.Authority || span.From < window.From || span.Until > window.Until {
			return b, pending()
		}
		b.Input.Employment = append(b.Input.Employment, span.Period)
	}
	b.annual = b.Slices
	b.Slices, err = s.assessmentUses(ctx, plan, "", nil, b.Slices, window)
	if err != nil {
		return b, s.verifyPriorChange(ctx, b.Account, err)
	}
	posts := map[string]bool{}
	for _, id := range plan.Assignments {
		posts[id] = true
	}
	if !posts[plan.Assignment] {
		return b, pending()
	}
	for _, line := range plan.Lines {
		if !posts[line.Assignment] || !f.ValidID(line.ID) || !f.ValidID(line.Revision) || !f.ValidID(line.Payer) {
			return b, pending()
		}
		b.Input.Lines = append(b.Input.Lines, d.IncomeLine{Source: line.ID, Revision: line.Revision, Cents: line.Cents})
	}
	if err = s.rules(ctx, &b); err != nil {
		return b, s.verifyPriorChange(ctx, b.Account, err)
	}
	beforeDeductions := b.Account
	if err = s.deductions(ctx, &b); err != nil {
		return b, s.verifyPriorChange(ctx, beforeDeductions, err)
	}
	prior, err := s.proofs(ctx, &b)
	if err != nil {
		return b, s.verifyPriorChange(ctx, b.Account, err)
	}
	b.Output, err = d.Evaluate(l.Ledger, b.Input, b.Policy, prior)
	if err != nil {
		return b, err
	}
	if b.Output.Gross-plan.Personal <= b.Output.Tax {
		return b, pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return b, err
	}
	// The actual tail is also the only admissible predecessor after a
	// release. Its remaining balance excludes the released member.
	var previous string
	err = tx.QueryRow(ctx, `SELECT c.result_id::text,c.amount_cents,
 b.gross_cents-CASE WHEN r.result_id IS NULL THEN 0 ELSE t.current_gross END
 FROM tax.commitment c
 LEFT JOIN tax.regular_assessment t ON (t.instance_id,t.revision)=(c.instance_id,c.source_revision)
 LEFT JOIN tax.assessment b ON (b.instance_id,b.revision)=(c.instance_id,c.source_revision)
 LEFT JOIN tax.promise p ON (p.instance_id,p.revision)=(c.instance_id,c.source_revision)
 LEFT JOIN tax.ledger_entry e ON (e.instance_id,e.commitment_id)=(p.instance_id,p.id)
 LEFT JOIN tax.promise_release r ON (r.instance_id,r.commitment_id)=(p.instance_id,p.id)
 WHERE c.instance_id=$1 AND c.person_id=$2 AND c.month=$3 AND c.entry_kind='adopted'
 AND NOT EXISTS (SELECT FROM tax.commitment n WHERE n.instance_id=c.instance_id AND n.previous_result=c.result_id AND n.entry_kind='adopted')
 AND c.authority_id=$4 AND t.ledger_id=$5 AND t.period_id=$6
 AND ((e.id IS NOT NULL AND p.result_id=c.result_id AND r.result_id IS NULL) OR
 (r.result_id=c.result_id AND c.previous_result=p.result_id AND e.id IS NULL))`,
		s.Instance, l.Person, plan.Month+"-01", plan.Authority, l.ID, plan.Period).Scan(&previous, &b.PriorTax, &b.PriorGross)
	if errors.Is(err, pgx.ErrNoRows) {
		var occupied bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.commitment WHERE instance_id=$1 AND person_id=$2 AND month=$3)`, s.Instance, l.Person, plan.Month+"-01").Scan(&occupied)
		if err == nil && occupied {
			return b, pending()
		}
	}
	if err != nil {
		return b, err
	}
	if plan.Previous != previous || b.PriorTax < 0 || b.PriorTax > math.MaxInt64-b.Output.Tax || b.PriorGross < 0 || b.PriorGross > l.Income || b.PriorGross > math.MaxInt64-b.Output.Gross {
		return b, pending()
	}
	return b, s.checkChain(ctx, b.Account, nil)
}

func (b *assessmentBasis) applyHousingLimit(c *ContributionProof) error {
	if !c.TransferHousing {
		return nil
	}
	if c.Kind != "housing" || c.Status != "paid" || c.PaidOn != c.BusinessDay || b.HousingAverage2024 == nil || b.HousingProof2024 == "" {
		return pending()
	}
	limit, err := d.TransferHousingLimit(b.Region, c.Month, b.Input.Date, c.BusinessDay, *b.HousingAverage2024, c.Limit, c.Paid)
	if err != nil {
		return pending()
	}
	c.Limit = limit
	return nil
}

// An outstanding promise is not part of the confirmed prefix. Check
// its actual adoption too, so a missing original cannot be interpreted
// as an ordinary reason for recalculation.
func (s *RegularStore) verifyLedgerChange(ctx context.Context, l accountState, id string) error {
	if !l.Pending {
		return s.verifyPriorChange(ctx, l, adoptionChanged())
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var result string
	err = tx.QueryRow(ctx, `SELECT min(c.result_id::text)
 FROM tax.promise c JOIN tax.regular_assessment a USING(instance_id,revision)
 WHERE c.instance_id=$1 AND a.ledger_id=$2
 AND NOT EXISTS(SELECT FROM tax.ledger_entry e WHERE e.instance_id=c.instance_id AND e.commitment_id=c.id)
 AND NOT EXISTS(SELECT FROM tax.promise_release r WHERE r.instance_id=c.instance_id AND r.commitment_id=c.id)
 HAVING count(*)=1`, s.Instance, id).Scan(&result)
	if err != nil {
		return originalError(err)
	}
	if err = s.CheckAdoption(ctx, result); err != nil {
		return err
	}
	return adoptionChanged()
}

// Both the assessment and the change check cover the tax year
// through the planned pay day, including jobs outside the wage month.
func withholdingEmploymentPeriod(date string) f.Period {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return f.Period{}
	}
	return f.Period{From: date[:4] + "-01-01", Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
}
