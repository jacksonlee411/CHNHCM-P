package postgres

import (
	"context"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/contribution/domain"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Authorize the exact single line before looking up the month or any other
// account. A client cannot request an aggregate by omitting the line version.
func (s *Store) assessmentCollections(ctx context.Context, g access.Guard, in p.AssessmentQuery, period f.Period) (p.ContributionView, error) {
	var zero p.ContributionView
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	var rev, enrollment, assignment string
	err = tx.QueryRow(ctx, `SELECT b.revision::text,l.enrollment_version::text,b.assignment_id::text
 FROM contribution.obligation b JOIN contribution.obligation_line l ON (l.instance_id,l.summary_revision)=(b.instance_id,b.revision)
 JOIN contribution.obligation_account a ON (a.instance_id,a.id)=(l.instance_id,l.obligation_id)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.month=$3 AND a.account_id=$4 AND a.id=$5 AND l.revision=$6
 AND a.person_id=b.person_id AND a.month=b.month AND a.authority_id=b.authority_id`, s.Instance, in.Person, period.From, in.Account, in.ID, in.Revision).Scan(&rev, &enrollment, &assignment)
	if err == pgx.ErrNoRows {
		return zero, missing()
	}
	if err != nil {
		return zero, dependencyFailure(err)
	}
	target := scope{in.Account, in.Person, in.ID, in.Revision, enrollment, period}
	if _, err = s.check(ctx, g, target, ""); err != nil {
		return zero, err
	}
	head, err := s.Current(ctx, in.Person, in.Month)
	if err != nil {
		return zero, collectionFailure(err)
	}
	if head == nil || head.Person != in.Person || head.Month != in.Month || !ids(head.Revision, head.Authority) {
		return zero, verificationFailure{}
	}
	if err = s.matchObligation(ctx, *head, true); err != nil {
		return zero, collectionFailure(err)
	}
	if err = s.sourceLock(ctx, head.Authority, false); err != nil {
		return zero, dependencyFailure(err)
	}
	// Only the base line is visible by default. Reuse its normal field policy.
	in.IncludePayrollCollections = false
	view, err := s.Assessment(ctx, g, in)
	if err != nil {
		if unavailable(err) || expiredAccess(err) {
			return zero, missing()
		}
		return zero, collectionFailure(err)
	}
	if view.Person != in.Person || view.Month != in.Month || view.Account != in.Account || len(view.Items) != 1 || view.Items[0].Assignment != assignment || !ids(assignment) || view.Items[0].Revision != in.Revision || view.Items[0].ID != in.ID || view.Items[0].EnrollmentVersion != enrollment || view.Items[0].Account != in.Account {
		return zero, verificationFailure{}
	}
	matrix, err := s.collectionScopes(ctx, *head, period, rev)
	if err != nil {
		return zero, collectionFailure(err)
	}
	// The first lookup and the complete authorized projection must agree
	// on the selected version, not just on a stable obligation ID.
	matches := 0
	for i, fact := range matrix.scopes {
		if i%2 == 0 && fact == target {
			if i/(2*len(d.Kinds())) != matrix.through {
				return zero, verificationFailure{}
			}
			matches++
		}
	}
	if matches != 1 {
		return zero, verificationFailure{}
	}
	if err = s.verifyCollectionScopes(ctx, matrix); err != nil {
		return zero, collectionFailure(err)
	}
	extra, err := s.collectionRegistrations(ctx, *head, period)
	if err != nil {
		return zero, collectionFailure(err)
	}
	scopes := append(slices.Clone(matrix.scopes), extra...)
	allowed, err := s.readCollectionScopes(ctx, g, scopes)
	if err != nil {
		return zero, err
	}
	if allowed {
		events, err := s.collectionHistory(ctx, matrix)
		if err != nil {
			return zero, collectionFailure(err)
		}
		// A late change never converts an in-flight group into a fresh omission.
		allowed, err = s.readCollectionScopes(ctx, g, scopes)
		if err != nil {
			return zero, err
		}
		if !allowed {
			return zero, missing()
		}
		view.PayrollCollections = &events
	}
	employer, err := s.check(ctx, g, target, "")
	if err != nil {
		return zero, err
	}
	if !employer && view.Items[0].EmployerCents != nil {
		return zero, missing()
	}
	if err = accessFailure(g.ValidateUse()); err != nil {
		return zero, err
	}
	return view, nil
}

func collectionFailure(err error) error {
	if err == nil {
		return nil
	}
	switch err.(type) {
	case verificationFailure, incompleteSource:
		return err
	}
	if expiredAccess(err) {
		return missing()
	}
	if v := singleFault(err); v != nil && (v == access.ErrReadScopeChanged || v.Status == 401) {
		return accessFailure(err)
	}
	return verificationFailure{cause: err}
}

type collectionMatrix struct {
	scopes        []scope
	revisions     []string
	through       int
	person, month string
}

func (s *Store) readCollectionScopes(ctx context.Context, g access.Guard, scopes []scope) (bool, error) {
	ok := true
	for _, fact := range scopes {
		if _, err := s.check(ctx, g, fact, ""); err != nil {
			if !unavailable(err) {
				return false, err
			}
			ok = false
		}
	}
	return ok, nil
}

// The complete month, including versions without events and later heads,
// determines the grant set. Only versions up to the requested one are shown.
func (s *Store) collectionScopes(ctx context.Context, b p.Obligation, period f.Period, selected string) (collectionMatrix, error) {
	var zero collectionMatrix
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	rows, err := tx.Query(ctx, `SELECT b.revision::text,coalesce(b.previous_revision::text,''),a.kind,a.account_id::text,
 a.id::text,l.revision::text,coalesce(l.previous::text,''),r.id::text,r.revision::text,e.assignment_source::text,
 lower(r.period)::text,coalesce(upper(r.period)::text,'')
 FROM contribution.obligation b JOIN contribution.regular_assessment v USING(instance_id,revision)
 JOIN contribution.obligation_line l ON (l.instance_id,l.summary_revision)=(b.instance_id,b.revision)
 JOIN contribution.obligation_account a ON (a.instance_id,a.id)=(b.instance_id,l.obligation_id)
 JOIN contribution.enrollment e ON (e.instance_id,e.revision)=(b.instance_id,l.enrollment_version)
 JOIN contribution.source_record r ON (r.instance_id,r.revision)=(b.instance_id,e.revision)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.month=$3 AND b.authority_id=$4
 AND a.person_id=b.person_id AND a.month=b.month AND a.authority_id=b.authority_id
 AND r.authority_id=b.authority_id AND r.category='enrollment' AND r.operation<>'delete'
 AND e.account_id=a.account_id AND e.person_id=b.person_id AND e.assignment_id=b.assignment_id AND e.kind=a.kind
 ORDER BY b.ordinal,a.kind`, s.Instance, b.Person, period.From, b.Authority)
	if err != nil {
		return zero, err
	}
	defer rows.Close()
	out := collectionMatrix{person: b.Person, month: b.Month, through: -1}
	prior := map[string]scope{}
	seen := map[string]bool{}
	kinds := d.Kinds()
	slices.Sort(kinds[:])
	var previous, version string
	n := 0
	for rows.Next() {
		var rev, prev, kind, parent string
		line := scope{person: b.Person, period: period}
		reg := scope{person: b.Person}
		if err = rows.Scan(&rev, &prev, &kind, &line.owner, &line.id, &line.revision, &parent, &reg.id, &reg.revision, &reg.version, &reg.period.From, &reg.period.Until); err != nil {
			return zero, err
		}
		if n == 0 {
			previous, version = version, rev
			if slices.Contains(out.revisions, rev) {
				return zero, verificationFailure{}
			}
			if rev == selected {
				out.through = len(out.revisions)
			}
			out.revisions = append(out.revisions, rev)
		}
		old := prior[kind]
		if seen[line.revision] || rev != version || prev != previous || kind != kinds[n] || parent != old.revision || old.id != "" && (old.id != line.id || old.owner != line.owner) ||
			!ids(rev, line.owner, line.id, line.revision, reg.id, reg.revision, reg.version) || !reg.period.Valid() || !covers(reg.period, period) {
			return zero, verificationFailure{}
		}
		reg.owner, line.version = line.owner, reg.revision
		seen[line.revision] = true
		prior[kind] = line
		out.scopes = append(out.scopes, line, reg)
		n = (n + 1) % len(kinds)
	}
	if err = rows.Err(); err != nil {
		return zero, err
	}
	if n != 0 || version != b.Revision || out.through < 0 {
		return zero, verificationFailure{}
	}
	return out, nil
}

// Every table contributes identities independently. An inner join alone
// would make an orphaned event indistinguishable from an empty history.
type collectionLink struct {
	result, previous, revision, event string
}

func (s *Store) collectionLinks(ctx context.Context, m collectionMatrix) (map[string]collectionLink, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	// A deduction may itself point at the wrong person or assessment.
	// Such a row is invisible to joins starting only at the selected versions.
	var orphan bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.deduction d
 WHERE d.instance_id=$1 AND d.person_id=$2 AND d.month=$3 AND d.entry_kind='adopted'
 AND NOT (d.source_revision=ANY($4::uuid[])))`, s.Instance, m.person, m.month+"-01", m.revisions).Scan(&orphan)
	if err != nil {
		return nil, err
	}
	if orphan {
		return nil, verificationFailure{}
	}
	rows, err := tx.Query(ctx, `WITH included AS (
 SELECT revision FROM contribution.regular_assessment WHERE instance_id=$1 AND revision=ANY($2::uuid[])
 ), entries AS (
 SELECT l.revision FROM contribution.obligation_line l JOIN included i ON i.revision=l.summary_revision WHERE l.instance_id=$1
 ), refs AS (
 SELECT result_id FROM contribution.deduction WHERE instance_id=$1 AND entry_kind='adopted' AND source_revision IN (SELECT revision FROM included)
 UNION SELECT result_id FROM contribution.settlement_outbox WHERE instance_id=$1 AND source_revision IN (SELECT revision FROM included)
 UNION SELECT result_id FROM contribution.regular_adoption WHERE instance_id=$1 AND revision IN (SELECT revision FROM included)
 UNION SELECT result_id FROM contribution.adoption_line WHERE instance_id=$1 AND revision IN (SELECT revision FROM entries)
 UNION SELECT movement_id FROM contribution.collection WHERE instance_id=$1 AND source_kind='payroll' AND revision IN (SELECT revision FROM entries)
 )
 SELECT r.result_id::text,coalesce(d.previous_result::text,''),a.revision::text,o.event_id::text
 FROM refs r LEFT JOIN contribution.deduction d ON d.instance_id=$1 AND d.result_id=r.result_id
 AND d.entry_kind='adopted' AND d.person_id=$3 AND d.month=$4
 LEFT JOIN contribution.settlement_outbox o ON o.instance_id=$1 AND o.result_id=r.result_id AND o.source_revision=d.source_revision
 LEFT JOIN contribution.regular_adoption a ON a.instance_id=$1 AND a.result_id=r.result_id AND a.revision=o.source_revision`, s.Instance, m.revisions[:m.through+1], m.person, m.month+"-01")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	next := map[string]collectionLink{}
	for rows.Next() {
		var l collectionLink
		if err = rows.Scan(&l.result, &l.previous, &l.revision, &l.event); err != nil {
			return nil, err
		}
		if _, exists := next[l.previous]; exists || !ids(l.result, l.revision, l.event) || l.previous != "" && !ids(l.previous) {
			return nil, verificationFailure{}
		}
		next[l.previous] = l
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// The union is also checked against the independent adopted population.
	// Walking successors alone cannot detect an omitted last or only event.
	idsSeen := make([]string, 0, len(next))
	for _, l := range next {
		idsSeen = append(idsSeen, l.result)
	}
	var complete bool
	err = tx.QueryRow(ctx, `SELECT count(*)=cardinality($5::uuid[])
 AND count(*) FILTER(WHERE result_id=ANY($5::uuid[]))=count(*)
 FROM contribution.deduction WHERE instance_id=$1 AND person_id=$2 AND month=$3 AND entry_kind='adopted'
 AND source_revision=ANY($4::uuid[])`, s.Instance, m.person, m.month+"-01", m.revisions[:m.through+1], idsSeen).Scan(&complete)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, verificationFailure{}
	}
	return next, nil
}

func (s *Store) collectionHistory(ctx context.Context, m collectionMatrix) ([]p.PayrollCollection, error) {
	next, err := s.collectionLinks(ctx, m)
	if err != nil {
		return nil, err
	}
	out := make([]p.PayrollCollection, 0, len(next))
	var prior bookedResult
	var previous string
	position := 0
	for len(next) > 0 {
		link, found := next[prior.Result]
		if !found {
			return nil, verificationFailure{}
		}
		delete(next, prior.Result)
		for position <= m.through && m.revisions[position] != link.revision {
			position++
		}
		if position > m.through {
			return nil, verificationFailure{}
		}
		booked, err := s.readBooked(ctx, link.result)
		if err != nil {
			return nil, err
		}
		saved := booked.AllocationResult
		b := saved.Quote.Obligation
		if saved.Result != link.result || saved.Previous != link.previous || b.Person != m.person || b.Month != m.month || b.Revision != link.revision {
			return nil, verificationFailure{}
		}
		if prior.Result == "" {
			if booked.reversal || slices.ContainsFunc(saved.Lines, func(a p.Allocation) bool { return a.Carried }) {
				return nil, verificationFailure{}
			}
		} else if !booked.follows(prior) {
			return nil, verificationFailure{}
		}
		event := p.PayrollCollection{EventID: link.event, PreviousEventID: previous, AssessmentRevision: link.revision, Reversal: booked.reversal, DeltaCents: saved.DeltaCents, MonthCents: saved.MonthCents, Status: "valid"}
		if err = s.CheckAdoption(ctx, link.result); err != nil {
			if !p.IsAdoptionChanged(err) {
				return nil, err
			}
			event.Status = "invalid"
		}
		for _, kind := range d.Kinds() {
			i := slices.IndexFunc(saved.Quote.Lines, func(v p.ObligationLine) bool { return v.Kind == kind })
			if i < 0 {
				return nil, verificationFailure{}
			}
			item := saved.Quote.Lines[i]
			if lineScope(b.Person, item) != m.scopes[2*(position*len(d.Kinds())+i)] {
				return nil, verificationFailure{}
			}
			l := p.PayrollCollectionLine{Kind: kind, ObligationID: item.ID, Revision: item.Revision, Assignment: item.Assignment}
			if item.EmployeeCents > 0 {
				idx := slices.IndexFunc(saved.Lines, func(a p.Allocation) bool { return a.Obligation == item.ID })
				if idx < 0 {
					return nil, verificationFailure{}
				}
				allocation := saved.Lines[idx]
				if !ids(allocation.ID) || allocation.Original != "" && !ids(allocation.Original) {
					return nil, verificationFailure{}
				}
				l.Carried, l.AllocationID, l.OriginalAllocationID = allocation.Carried, allocation.ID, allocation.Original
				if !allocation.Carried {
					l.DeltaCents = allocation.Cents
				}
				if allocation.Cents > 0 {
					l.MonthCents = allocation.Cents
				}
			}
			event.Lines = append(event.Lines, l)
		}
		if err = s.verifyCollectionEvent(ctx, link, event); err != nil {
			return nil, err
		}
		out = append(out, event)
		prior, previous = booked, link.event
	}
	return out, nil
}

// Bind the exact identifiers about to be exposed to each other and to the
// event. A successful independent status check cannot attest to a different
// projection, even if its amounts and revision happen to be identical.
func (s *Store) verifyCollectionEvent(ctx context.Context, link collectionLink, event p.PayrollCollection) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT o.event_id::text,coalesce(prev.event_id::text,''),a.revision::text,a.reversal,
 d.delta_cents,d.amount_cents,b.assignment_id::text,t.kind,l.obligation_id::text,l.revision::text,l.carried,
 coalesce(l.allocation_id::text,''),coalesce(c.id::text,''),coalesce(c.original_id::text,''),coalesce(c.cents,0)
 FROM contribution.deduction d
 JOIN contribution.settlement_outbox o USING(instance_id,result_id)
 JOIN contribution.regular_adoption a USING(instance_id,result_id)
 JOIN contribution.obligation b ON (b.instance_id,b.revision)=(a.instance_id,a.revision)
 JOIN contribution.adoption_line l ON (l.instance_id,l.result_id)=(a.instance_id,a.result_id)
 JOIN contribution.obligation_line r ON (r.instance_id,r.revision,r.summary_revision)=(l.instance_id,l.revision,a.revision)
 JOIN contribution.obligation_account t ON (t.instance_id,t.id)=(l.instance_id,l.obligation_id)
 LEFT JOIN contribution.collection c ON (c.instance_id,c.obligation_id,c.revision,c.id)=(l.instance_id,l.obligation_id,l.revision,l.allocation_id)
 LEFT JOIN contribution.settlement_outbox prev ON (prev.instance_id,prev.result_id)=(d.instance_id,d.previous_result)
 WHERE d.instance_id=$1 AND d.result_id=$2 AND d.entry_kind='adopted' AND d.source_revision=$3
 AND d.previous_result IS NOT DISTINCT FROM nullif($4,'')::uuid AND d.source_revision=o.source_revision AND o.source_revision=a.revision
 AND b.person_id=d.person_id AND b.month=d.month AND b.assignment_id=a.assignment_id AND l.obligation_id=r.obligation_id`, s.Instance, link.result, link.revision, link.previous)
	if err != nil {
		return err
	}
	defer rows.Close()
	kinds := d.Kinds()
	seen := make(map[string]bool)
	for rows.Next() {
		var got p.PayrollCollection
		var l p.PayrollCollectionLine
		var id string
		var cents int64
		err = rows.Scan(&got.EventID, &got.PreviousEventID, &got.AssessmentRevision, &got.Reversal, &got.DeltaCents, &got.MonthCents, &l.Assignment, &l.Kind, &l.ObligationID, &l.Revision, &l.Carried, &id, &l.AllocationID, &l.OriginalAllocationID, &cents)
		if err != nil {
			return err
		}
		i := slices.Index(kinds[:], l.Kind)
		if !l.Carried {
			l.DeltaCents = cents
		}
		l.MonthCents = max(cents, 0)
		if i < 0 || seen[l.Kind] || id != l.AllocationID || l != event.Lines[i] || event.EventID != got.EventID || event.PreviousEventID != got.PreviousEventID ||
			event.AssessmentRevision != got.AssessmentRevision || event.DeltaCents != got.DeltaCents || event.MonthCents != got.MonthCents || event.Reversal != got.Reversal {
			return verificationFailure{}
		}
		seen[l.Kind] = true
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(seen) != len(kinds) {
		return verificationFailure{}
	}
	return nil
}

// Match every authorization fact against the immutable line and registration,
// even for a month with no events. No deduction is consulted at this stage.
func (s *Store) verifyCollectionScopes(ctx context.Context, m collectionMatrix) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	kinds := d.Kinds()
	slices.Sort(kinds[:])
	for i := 0; i < len(m.scopes); i += 2 {
		line, reg := m.scopes[i], m.scopes[i+1]
		var valid bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(
 SELECT FROM contribution.obligation_line l
 JOIN contribution.obligation_account a ON (a.instance_id,a.id)=(l.instance_id,l.obligation_id)
 JOIN contribution.enrollment e ON (e.instance_id,e.revision)=(l.instance_id,l.enrollment_version)
 JOIN contribution.source_record r ON (r.instance_id,r.revision)=(e.instance_id,e.revision)
 WHERE l.instance_id=$1 AND l.summary_revision=$2 AND l.obligation_id=$3 AND l.revision=$4
 AND a.account_id=$5 AND e.account_id=$5 AND a.person_id=$6 AND e.person_id=$6 AND e.kind=a.kind AND a.kind=$12
 AND r.id=$7 AND r.revision=$8 AND e.assignment_source=$9 AND r.period=daterange($10::date,nullif($11,'')::date,'[)'))`,
			s.Instance, m.revisions[i/(2*len(d.Kinds()))], line.id, line.revision, line.owner, line.person, reg.id, reg.revision, reg.version, reg.period.From, reg.period.Until, kinds[(i/2)%len(kinds)]).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return verificationFailure{}
		}
	}
	return nil
}

// Get the scopes required for today's check without first probing for a
// payroll event. An old proof may use an intermediate declaration that
// is neither a current registration nor the one used in an assessment.
// A partial registration is still an authorization fact, not a new
// application for which this reader may demand five full registrations.
func (s *Store) collectionRegistrations(ctx context.Context, b p.Obligation, period f.Period) ([]scope, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	const versions = `SELECT r.revision::text FROM contribution.source_record r
 JOIN contribution.enrollment e USING(instance_id,revision)
 WHERE r.instance_id=$1 AND r.authority_id=$2 AND e.person_id=$3 AND r.category='enrollment'
 AND ((r.period && daterange($4::date,$5::date,'[)') AND ` + currentRecord + `)
 OR EXISTS (SELECT FROM contribution.proof q JOIN contribution.source_record proof USING(instance_id,revision)
  WHERE q.instance_id=r.instance_id AND q.enrollment_version=r.revision
  AND proof.period=daterange($4::date,$5::date,'[)')))
 ORDER BY r.revision`
	args := []any{s.Instance, b.Authority, b.Person, period.From, period.Until}
	var ids []string
	if err = tx.QueryRow(ctx, "SELECT ARRAY("+versions+")", args...).Scan(&ids); err != nil {
		return nil, err
	}
	var exact bool
	if err = tx.QueryRow(ctx, "SELECT ARRAY("+versions+")=$6::text[]", append(args, ids)...).Scan(&exact); err != nil {
		return nil, err
	}
	if !exact {
		return nil, verificationFailure{}
	}
	out := make([]scope, 0, len(ids))
	for _, rev := range ids {
		reg, e := s.record(ctx, "enrollment", "", rev)
		if e != nil {
			return nil, e
		}
		if e = s.matchRecord(ctx, reg); e != nil {
			return nil, e
		}
		if reg.Revision != rev || reg.Authority != b.Authority || reg.person != b.Person || reg.Action == "delete" {
			return nil, verificationFailure{}
		}
		out = append(out, reg.scope())
	}
	return out, nil
}
