package postgres

import (
	"context"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/contribution/domain"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) proof(ctx context.Context, l p.ObligationLine, rev string, current bool) (p.Proof, error) {
	if l.EmployeeCents == 0 {
		return p.Proof{Status: "not_due"}, nil
	}
	unknown := p.Proof{Status: "unknown"}
	var locked *payrollQuote
	var key sealProofKey
	if current {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return p.Proof{}, e
		}
		locked = s.sealQuote(ctx, tx)
		if locked != nil {
			key = locked.proofKey(l)
			rev = locked.setup.currentProofs[key]
		}
		if locked == nil || rev == "" {
			rev, e = s.currentProof(ctx, tx, l)
			if e != nil {
				return p.Proof{}, e
			}
		}
	}
	if rev == "" {
		return unknown, nil
	}
	r, e := s.record(ctx, "proof", "", rev)
	if e != nil {
		return p.Proof{}, e
	}
	if r.Revision != rev {
		return p.Proof{}, incompleteSource{}
	}
	if e = s.matchQuotedProof(ctx, r); e != nil {
		return p.Proof{}, e
	}
	v := r.Proof
	if r.Action == "delete" || r.Period != l.Period || v.Enrollment != l.Enrollment || r.account != l.Account {
		return p.Proof{}, conflict()
	}
	// A changed declared basis does not edit a remittance. Never attach
	// evidence to a different person, agency account, month or employment.
	if v.EnrollmentVersion != l.EnrollmentVersion {
		before, err := s.record(ctx, "enrollment", l.Enrollment, v.EnrollmentVersion)
		if err != nil {
			return p.Proof{}, err
		}
		after, err := s.record(ctx, "enrollment", l.Enrollment, l.EnrollmentVersion)
		if err != nil {
			return p.Proof{}, err
		}
		if before.ID != l.Enrollment || after.ID != l.Enrollment || before.Revision != v.EnrollmentVersion || after.Revision != l.EnrollmentVersion || before.Action == "delete" || after.Action == "delete" {
			return p.Proof{}, incompleteSource{}
		}
		for _, reg := range []record{before, after} {
			if err = s.matchRecord(ctx, reg); err != nil {
				return p.Proof{}, err
			}
		}
		if before.person != after.person || before.Authority != after.Authority || before.account != after.account ||
			before.employment != after.employment || before.Enrollment.Kind != l.Kind || after.Enrollment.Kind != l.Kind ||
			before.Enrollment.Eligibility != "enrolled" || after.Enrollment.Eligibility != "enrolled" ||
			!covers(before.Period, l.Period) || !covers(after.Period, l.Period) {
			if current {
				return unknown, nil
			}
			return p.Proof{}, conflict()
		}
	}
	if !l.Period.Includes(v.BusinessDay) {
		if current {
			return unknown, nil
		}
		return p.Proof{}, conflict()
	}
	proof := p.Proof{ID: r.ID, Origin: v.Origin, BusinessDay: v.BusinessDay, Revision: r.Revision, Event: v.Event, Line: v.Line, SourceVersion: v.Version, Status: v.Status, AmountCents: *v.Amount}
	if v.Status == "paid" {
		proof.PaidOn = v.BusinessDay
	}
	if locked != nil && locked.person == r.person && locked.authority == r.Authority &&
		v.EnrollmentVersion == l.EnrollmentVersion && locked.setup.verifiedProofs[rev] {
		locked.setup.currentProofs[key] = rev
	}
	return proof, nil
}

// The original chain has UNIQUE(instance_id, revision) and a composite
// predecessor FK on (instance_id, id, previous). Include the invariant id
// to probe the unique successor index for one record, even on large imports.
const currentRevisionByID = `r.operation<>'delete' AND NOT EXISTS(SELECT FROM contribution.source_record n WHERE n.instance_id=r.instance_id AND n.id=r.id AND n.previous=r.revision)`

func (s *Store) currentProof(ctx context.Context, tx pgx.Tx, l p.ObligationLine) (string, error) {
	rows, e := tx.Query(ctx, `SELECT r.revision::text FROM contribution.proof q JOIN contribution.source_record r USING(instance_id,revision)
 WHERE r.instance_id=$1 AND q.enrollment_id=$2 AND r.period=daterange($3::date,$4::date,'[)') AND `+currentRevisionByID, s.Instance, l.Enrollment, l.Period.From, l.Period.Until)
	if e != nil {
		return "", dependencyFailure(e)
	}
	rev, e := pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
	if e == pgx.ErrTooManyRows {
		return "", conflict()
	}
	if e != nil && e != pgx.ErrNoRows {
		return "", dependencyFailure(e)
	}
	if e == nil && !ids(rev) {
		return "", verificationFailure{}
	}
	var exact bool
	e = tx.QueryRow(ctx, `SELECT coalesce((SELECT r.revision::text FROM contribution.source_record r JOIN contribution.proof q USING(instance_id,revision)
 WHERE r.instance_id=$1 AND q.enrollment_id=$2 AND r.period=daterange($3::date,$4::date,'[)') AND `+currentRevisionByID+"),'')=$5", s.Instance, l.Enrollment, l.Period.From, l.Period.Until, rev).Scan(&exact)
	if e != nil {
		return "", dependencyFailure(e)
	}
	if !exact {
		return "", verificationFailure{}
	}
	return rev, nil
}

func balance(l *p.ObligationLine) error {
	b, e := (d.Account{Due: l.EmployeeCents, Payroll: l.PayrollCents, Collected: l.CollectedCents, Reserved: l.ReservedCents}).Balance()
	l.AvailableCents, l.ExcessCents = b.Available, b.Excess
	return e
}
func (s *Store) live(ctx context.Context, l *p.ObligationLine) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	e = tx.QueryRow(ctx, `SELECT coalesce(sum(cents) FILTER(WHERE source_kind='payroll'),0),
 coalesce(sum(cents) FILTER(WHERE source_kind='other'),0),coalesce(sum(cents) FILTER(WHERE source_kind='reservation'),0)
 FROM contribution.collection WHERE instance_id=$1 AND obligation_id=$2`, s.Instance, l.ID).Scan(&l.PayrollCents, &l.CollectedCents, &l.ReservedCents)
	if e != nil {
		return dependencyFailure(e)
	}
	if l.Proof, e = s.proof(ctx, *l, "", true); e != nil {
		return e
	}
	if e = balance(l); e != nil {
		return e
	}
	if l.ReservedCents > 0 {
		frozen, err := s.heldForReview(ctx, l.ID)
		if err != nil {
			return err
		}
		var correct bool
		err = tx.QueryRow(ctx, `SELECT $3::boolean=EXISTS(SELECT FROM contribution.reservation_review v
 JOIN contribution.collection charge ON (charge.instance_id,charge.id)=(v.instance_id,v.reservation_id)
 LEFT JOIN contribution.collection offset_row ON (offset_row.instance_id,offset_row.original_id)=(charge.instance_id,charge.id)
 WHERE v.instance_id=$1 AND charge.obligation_id=$2 AND offset_row.id IS NULL)`, s.Instance, l.ID, frozen).Scan(&correct)
		if err != nil {
			return dependencyFailure(err)
		}
		if !correct {
			return verificationFailure{}
		}
		if frozen || l.ReservedCents > max(l.EmployeeCents-l.PayrollCents-l.CollectedCents, 0) {
			l.Status = "pending"
			l.AvailableCents = 0
		}
	}
	return nil
}
func (s *Store) OriginalQuote(ctx context.Context, person, month, revision string) (p.QuoteResult, error) {
	return s.originalQuote(ctx, person, month, revision, false)
}

// Receipts conceal a structurally incomplete original. Payroll and
// assessment consumers retain the normal conflict for malformed lines.
func (s *Store) originalQuote(ctx context.Context, person, month, revision string, receipt bool) (p.QuoteResult, error) {
	var zero p.QuoteResult
	if !ids(person, revision) {
		return zero, missing()
	}
	period, e := monthPeriod(month)
	if e != nil {
		// A receipt gets its month from a successful lookup, not user input.
		if receipt {
			return zero, missing()
		}
		return zero, e
	}
	head, e := s.Original(ctx, person, month, revision)
	if e != nil {
		return zero, e
	}
	// Verify the returned keys before using them as typed SQL arguments.
	if receipt && (head.Person != person || head.Month != month || head.Revision != revision ||
		!ids(head.Assignment, head.Authority) || head.Previous != "" && !ids(head.Previous)) {
		return zero, missing()
	}
	tx, _ := dbtx.Require(ctx)
	rows, e := tx.Query(ctx, `SELECT a.id::text,l.revision::text,coalesce(l.previous::text,''),a.kind,a.account_id::text,e.account_version::text,
 er.id::text,e.revision::text,pr.id::text,t.revision::text,l.base_version::text,e.assignment_id::text,e.eligibility,
 e.income_year=2025,e.declared_cents,l.base_cents,l.employee_cents,l.employer_cents,l.delta_cents,l.employer_delta_cents,
 t.employee_bps,t.employer_bps,l.payroll_cents,l.collected_cents,l.reserved_cents,coalesce(l.proof_version::text,''),
 EXISTS(SELECT FROM contribution.reservation_review v WHERE v.instance_id=l.instance_id AND v.revision=l.revision)
 FROM contribution.obligation_line l JOIN contribution.obligation_account a ON a.instance_id=l.instance_id AND a.id=l.obligation_id
 JOIN contribution.enrollment e ON e.instance_id=l.instance_id AND e.revision=l.enrollment_version
 JOIN contribution.source_record er ON er.instance_id=e.instance_id AND er.revision=e.revision
 JOIN contribution.policy t ON t.instance_id=l.instance_id AND t.revision=l.policy_version
 JOIN contribution.source_record pr ON pr.instance_id=t.instance_id AND pr.revision=t.revision
 WHERE l.instance_id=$1 AND l.summary_revision=$2 AND a.person_id=$3 AND a.month=$4 AND a.authority_id=$5
 AND a.kind=e.kind AND a.kind=t.kind AND a.account_id=e.account_id AND a.person_id=e.person_id AND a.region=t.region
 ORDER BY a.kind`, s.Instance, revision, person, period.From, head.Authority)
	if e != nil {
		return zero, dependencyFailure(e)
	}
	lines, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.ObligationLine, error) {
		var disputed bool
		l := p.ObligationLine{Period: period}
		err := row.Scan(&l.ID, &l.Revision, &l.Previous, &l.Kind, &l.Account, &l.AccountVersion, &l.Enrollment, &l.EnrollmentVersion, &l.Policy, &l.PolicyVersion,
			&l.BaseVersion, &l.Assignment, &l.Status, &l.Transferred, &l.DeclaredCents, &l.BaseCents, &l.EmployeeCents, &l.EmployerCents, &l.DeltaCents, &l.EmployerDeltaCents,
			&l.EmployeeBPS, &l.EmployerBPS, &l.PayrollCents, &l.CollectedCents, &l.ReservedCents, &l.Proof.Revision, &disputed)
		if disputed {
			l.Status = "pending"
		}
		return l, err
	})
	if e != nil {
		return zero, dependencyFailure(e)
	}
	malformed := conflict
	if receipt {
		malformed = missing
		if err := s.matchAssessment(ctx, p.QuoteResult{Obligation: *head, Lines: lines}); err != nil {
			return zero, err
		}
	}
	kinds := d.Kinds()
	slices.Sort(kinds[:])
	if len(lines) != len(kinds) {
		return zero, malformed()
	}
	var amount, other int64
	for i := range lines {
		l := &lines[i]
		if l.Kind != kinds[i] || l.Assignment != head.Assignment || l.Transferred != lines[0].Transferred {
			return zero, malformed()
		}
		amount += l.EmployeeCents
		other += l.EmployerCents
		if l.Proof, e = s.proof(ctx, *l, l.Proof.Revision, false); e != nil {
			return zero, e
		}
		if e = balance(l); e != nil {
			return zero, e
		}
		if l.Status == "pending" {
			l.AvailableCents = 0
		}
	}
	if amount != head.AmountCents || other != head.EmployerCents {
		return zero, malformed()
	}
	return p.QuoteResult{Obligation: *head, Lines: lines}, nil
}

func lineScope(person string, l p.ObligationLine) scope {
	return scope{l.Account, person, l.ID, l.Revision, l.EnrollmentVersion, l.Period}
}

// A monthly line and the declaration it adopted can have different periods
// and different grants. Always check the exact registration revision.
func (s *Store) assessmentSources(ctx context.Context, g access.Guard, q p.QuoteResult, action string) error {
	for _, line := range q.Lines {
		reg, err := s.record(ctx, "enrollment", line.Enrollment, line.EnrollmentVersion)
		if unavailable(err) {
			return incompleteSource{verificationFailure{err}}
		}
		if err != nil {
			return err
		}
		if reg.ID != line.Enrollment || reg.Revision != line.EnrollmentVersion || reg.Action == "delete" || reg.Authority != q.Obligation.Authority || reg.account != line.Account || reg.person != q.Obligation.Person || reg.Enrollment.Assignment != line.Assignment || reg.Enrollment.Kind != line.Kind || !covers(reg.Period, line.Period) {
			return incompleteSource{}
		}
		if err = s.matchRecord(ctx, reg); err != nil {
			return err
		}
		if _, err = s.check(ctx, g, reg.scope(), action); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) view(ctx context.Context, g access.Guard, q p.QuoteResult, account, required string) (p.ContributionView, error) {
	var zero p.ContributionView
	b := q.Obligation
	v := p.ContributionView{Month: b.Month, Person: b.Person, Account: account, Capabilities: map[string]p.Capability{}}
	can := account == ""
	if can {
		v.Revision = b.Revision
	}
	for _, l := range q.Lines {
		if account != "" && account != l.Account {
			continue
		}
		fact := lineScope(b.Person, l)
		employer, e := s.check(ctx, g, fact, required)
		if e != nil {
			return zero, e
		}
		item := p.ContributionItem{Assignment: l.Assignment, ReviewRequired: l.Status == "pending", AccountVersion: l.AccountVersion, EnrollmentVersion: l.EnrollmentVersion, ID: l.ID, Revision: l.Revision, Previous: l.Previous, Account: l.Account, Kind: l.Kind, Status: l.Status, Period: l.Period,
			EmployeeCents: l.EmployeeCents, PayrollCents: l.PayrollCents, CollectedCents: l.CollectedCents, ReservedCents: l.ReservedCents,
			AvailableCents: l.AvailableCents, ExcessCents: l.ExcessCents, DeltaCents: l.DeltaCents,
			Proofs: []p.ProofView{{ID: l.Proof.ID, Revision: l.Proof.Revision, Status: l.Proof.Status, PaidOn: l.Proof.PaidOn, AmountCents: l.Proof.AmountCents}}}
		if employer {
			item.PolicyVersion, item.BaseVersion, item.BaseCents = l.PolicyVersion, l.BaseVersion, &l.BaseCents
			item.EmployerCents = &l.EmployerCents
			item.EmployerDeltaCents = &l.EmployerDeltaCents
		}
		v.Items = append(v.Items, item)
		if can {
			decision, e := s.authorize(ctx, g, fact, "reassess")
			if e != nil {
				return zero, e
			}
			can = employer && decision.Allowed
		}
	}
	if len(v.Items) == 0 {
		return zero, missing()
	}
	if required != "" {
		if err := s.assessmentSources(ctx, g, q, required); err != nil {
			return zero, err
		}
	}
	if can && required != "reassess" {
		if err := s.assessmentSources(ctx, g, q, "reassess"); err != nil {
			if !unavailable(err) {
				return zero, err
			}
			can = false
		}
	}
	v.Capabilities["reassess"] = p.Capability{Allowed: can}
	return v, nil
}
func receiptFailure(err error) error {
	if expiredAccess(err) || unavailable(err) {
		return missing()
	}
	if v := singleFault(err); v != nil && v.Status == 404 && v.Code == "STATUTORY_ORIGINAL" {
		return missing()
	}
	if _, incomplete := err.(incompleteSource); incomplete {
		return err
	}
	if _, safe := err.(verificationFailure); safe {
		return err
	}
	return dependencyFailure(err)
}

func (s *Store) receiptAccess(ctx context.Context, g access.Guard, r *checkedReceipt) error {
	if err := s.matchReceipt(ctx, g.Principal().ID, r); err != nil {
		return receiptFailure(err)
	}
	if err := s.checkReceiptSources(ctx, g, r); err != nil {
		if _, incomplete := err.(incompleteSource); incomplete {
			return missing()
		}
		return receiptFailure(err)
	}
	// The last source decision may have crossed a grant or session deadline.
	// Apply the same visibility rule to receipt reads and idempotent retries.
	return receiptUse(g)
}

func receiptUse(g access.Guard) error {
	err := accessFailure(g.ValidateUse())
	if expiredAccess(err) || unavailable(err) {
		return missing()
	}
	return err
}

// Replaying a command projects the original source again. This can require
// additional decisions after the receipt itself has been authorized.
func checkedReplay[T p.Source | p.ContributionView](g access.Guard, value T) (T, error) {
	if err := receiptUse(g); err != nil {
		var zero T
		return zero, err
	}
	return value, nil
}

func (s *Store) checkReceiptSources(ctx context.Context, g access.Guard, r *checkedReceipt) error {
	if r.Original.Kind == "assessment" {
		return s.checkAssessmentReceipt(ctx, g, r)
	}
	v, e := s.record(ctx, r.Original.Kind, r.Original.ID, r.Original.Revision)
	if e != nil {
		return e
	}
	if v.Action != r.Action || v.Subject != g.Principal().ID || v.ID != r.Original.ID || v.Revision != r.Original.Revision ||
		(v.Previous == "") != (r.Action == "create") || v.validate() != nil {
		return missing()
	}
	if e = s.matchRecord(ctx, v); e != nil {
		return e
	}
	r.source = v
	if e = s.checkSource(ctx, g, v, sourceAction(v.kind)); e != nil {
		return e
	}
	// Creation and correction used the registration in force at submission.
	// Deletion, on the other hand, never adopted a registration.
	if v.Proof != nil && r.Action != "delete" {
		reg, err := s.record(ctx, "enrollment", v.Proof.Enrollment, v.Proof.EnrollmentVersion)
		if err != nil {
			return err
		}
		if reg.ID != v.Proof.Enrollment || reg.Revision != v.Proof.EnrollmentVersion || reg.Action == "delete" || reg.Authority != v.Authority || reg.person != v.person || reg.account != v.account || !covers(reg.Period, v.Period) {
			return missing()
		}
		if err = s.matchRecord(ctx, reg); err != nil {
			return err
		}
		if _, err = s.check(ctx, g, reg.scope(), "enroll"); err != nil {
			return err
		}
	}
	if v.Previous != "" {
		old, e := s.record(ctx, v.kind, v.ID, v.Previous)
		if e != nil {
			return e
		}
		if old.ID != v.ID || old.Revision != v.Previous || old.Action == "delete" || old.Authority != v.Authority {
			return missing()
		}
		if e = s.matchRecord(ctx, old); e != nil {
			return e
		}
		if e = s.checkSource(ctx, g, old, sourceAction(v.kind)); e != nil {
			return e
		}
	}
	return nil
}

// A disputed reservation belongs to the assessment snapshot. Current
// balances and a later payroll adoption have their own movement snapshot.
func (s *Store) restoreEligibility(ctx context.Context, l *p.ObligationLine) error {
	if l.Status == "pending" {
		original, err := s.record(ctx, "enrollment", l.Enrollment, l.EnrollmentVersion)
		if err != nil {
			return err
		}
		l.Status = original.Enrollment.Eligibility
	}
	return nil
}

// A single-account read must not consult the state of another account. Keep
// original amounts and versions, but suppress availability if they are stale.
func (s *Store) currentLine(ctx context.Context, g access.Guard, b p.Obligation, l *p.ObligationLine) error {
	mark := func(e error) error {
		if e != nil && !inapplicable(e) {
			return e
		}
		l.Status = "pending"
		l.AvailableCents = 0
		return nil
	}
	if e := s.restoreEligibility(ctx, l); e != nil {
		return e
	}
	if e := s.live(ctx, l); e != nil {
		return mark(e)
	}
	if l.PayrollCents > 0 {
		// Compare the proof used by a still-active payroll allocation on this
		// revision. A later assessment has its own source snapshot.
		tx, err := dbtx.Require(ctx)
		if err != nil {
			return err
		}
		var changed bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.adoption_line a
 JOIN contribution.collection c ON c.instance_id=a.instance_id AND c.id=a.allocation_id AND c.obligation_id=a.obligation_id
 WHERE a.instance_id=$1 AND a.obligation_id=$2 AND a.revision=$3 AND c.original_id IS NULL AND NOT a.carried
 AND a.proof_version IS DISTINCT FROM nullif($4,'')::uuid
 AND NOT EXISTS(SELECT FROM contribution.collection n WHERE n.instance_id=c.instance_id AND n.original_id=c.id))`,
			s.Instance, l.ID, l.Revision, l.Proof.Revision).Scan(&changed)
		if err != nil || changed {
			return mark(err)
		}
	}
	acct, e := s.quoteAccount(ctx, l.Account)
	if e != nil || acct.Revision != l.AccountVersion {
		return mark(e)
	}
	reg, e := s.record(ctx, "enrollment", l.Enrollment, "")
	if e != nil || reg.Revision != l.EnrollmentVersion {
		return mark(e)
	}
	rule, e := s.applicablePolicy(ctx, b.Authority, b.Region, l.Kind, l.Period)
	if e != nil || rule.Revision != l.PolicyVersion {
		return mark(e)
	}
	version, uses, e := s.employments(ctx, g, b.Authority, acct.Account.Employer, b.Person, b.Assignment, l.Period)
	if e != nil {
		return mark(e)
	}
	same, e := s.sameSources(ctx, assessment{personVersion: version, uses: uses}, p.QuoteResult{Obligation: b})
	if e != nil || !same {
		return mark(e)
	}
	return nil
}

// The operator and request identify only this action. Its predecessor may
// have another operator or another bearing assignment, but it must be the
// immediately preceding edition of each stable obligation.
func (s *Store) checkAssessmentReceipt(ctx context.Context, g access.Guard, r *checkedReceipt) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	var person, month, previous string
	e = tx.QueryRow(ctx, `SELECT b.person_id::text,to_char(b.month,'YYYY-MM'),coalesce(b.previous_revision::text,'')
 FROM contribution.obligation b JOIN contribution.regular_assessment a USING(instance_id,revision)
 WHERE b.instance_id=$1 AND b.revision=$2 AND b.subject_id=$3 AND b.request_id=$4
 AND b.assignment_id=$5 AND b.digest=$6
 AND (b.previous_revision IS NULL OR EXISTS(SELECT FROM contribution.regular_assessment p WHERE p.instance_id=b.instance_id AND p.revision=b.previous_revision))`,
		s.Instance, r.Original.Revision, g.Principal().ID, r.RequestID, r.Original.ID, r.digest).Scan(&person, &month, &previous)
	if e == pgx.ErrNoRows {
		return missing()
	}
	if e != nil {
		return dependencyFailure(e)
	}
	if (previous == "") != (r.Action == "determine") {
		return missing()
	}
	q, e := s.originalQuote(ctx, person, month, r.Original.Revision, true)
	if e != nil {
		return e
	}
	b := q.Obligation
	if b.Assignment != r.Original.ID || b.Previous != previous {
		return missing()
	}
	if e = s.receiptAssessmentAccess(ctx, g, q, r.Action); e != nil {
		return e
	}
	if previous == "" {
		for _, l := range q.Lines {
			if l.Previous != "" {
				return missing()
			}
		}
	} else {
		prior, err := s.originalQuote(ctx, person, month, previous, true)
		if err != nil {
			return err
		}
		old := prior.Obligation
		if old.Authority != b.Authority || old.Region != b.Region {
			return missing()
		}
		for i, l := range q.Lines {
			prev := prior.Lines[i]
			if l.ID != prev.ID || l.Kind != prev.Kind || l.Account != prev.Account || l.Previous != prev.Revision {
				return missing()
			}
		}
		if err = s.receiptAssessmentAccess(ctx, g, prior, r.Action); err != nil {
			return err
		}
	}
	r.Month = b.Month
	r.quote = q
	return nil
}

// A receipt needs the original operation, not a second projection of
// today's optional reassessment capability. Replay computes that once.
func (s *Store) receiptAssessmentAccess(ctx context.Context, g access.Guard, q p.QuoteResult, action string) error {
	for _, l := range q.Lines {
		if _, err := s.check(ctx, g, lineScope(q.Obligation.Person, l), action); err != nil {
			return err
		}
	}
	return s.assessmentSources(ctx, g, q, action)
}
