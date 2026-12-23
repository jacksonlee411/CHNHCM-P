package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// Read and action grants are independent. Scope and person are always
// resolved from a tax original, never accepted from a command as authority.
func (op *Operator) allowSpans(ctx context.Context, scope, person, revision, action string, spans []p.SourceSlice) error {
	if len(spans) == 0 {
		return pending()
	}
	if _, err := op.person(ctx, person); err != nil {
		return err
	}
	for _, span := range spans {
		v := p.Source{Kind: "assessment", ID: revision, Revision: revision, SourceValue: p.SourceValue{Person: person, Scope: scope, Period: span.Period}}
		if err := op.permit(ctx, v, span.Source, action); err != nil {
			return err
		}
	}
	return nil
}
func (op *Operator) allowAssessment(ctx context.Context, id, action string) error {
	if !f.ValidID(id) {
		return denied()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var scope, person string
	var month f.Period
	var expected int
	err = tx.QueryRow(ctx, `SELECT l.scope_id::text,l.person_id::text,q.authority_use_count,
 to_char(q.month,'YYYY-MM-DD'),to_char(q.month+interval '1 month','YYYY-MM-DD')
 FROM tax.assessment q CROSS JOIN LATERAL (
 SELECT ledger_id FROM tax.regular_assessment
 WHERE instance_id=q.instance_id AND revision=ANY(ARRAY[q.revision])
 ORDER BY revision LIMIT 1
 ) t JOIN tax.ledger l ON (l.instance_id,l.id)=(q.instance_id,t.ledger_id)
 WHERE q.instance_id=$1 AND q.revision=$2`, op.Instance, id).Scan(&scope, &person, &expected, &month.From, &month.Until)
	if err != nil {
		return originalError(err)
	}
	spans, err := op.assessmentSlices(ctx, id)
	if err == noBasis {
		// With no surviving slices, use the original assessment and its
		// own month only to determine whether a gap may be disclosed.
		if _, e := op.person(ctx, person); e != nil {
			return e
		}
		original := p.Source{Kind: "assessment", ID: id, Revision: id, SourceValue: p.SourceValue{Scope: scope, Person: person, Period: month}}
		if e := op.permit(ctx, original, id, action); e != nil {
			return e
		}
		return pending()
	}
	if err != nil {
		return err
	}
	if err = op.allowSpans(ctx, scope, person, id, action, spans); err != nil {
		return err
	}
	if len(spans) != expected {
		return pending()
	}
	return nil
}
func (op *Operator) Evaluate(ctx context.Context, assignment, key string, in p.EvaluateRequest) (p.AssessmentRef, error) {
	var zero p.AssessmentRef
	user := op.guard.Principal()
	r, err := op.receipt(ctx, user.ID, key, "evaluate", "assessment", in)
	if err != nil {
		return zero, err
	}
	if r.original != "" {
		ref, err := op.AssessmentAt(ctx, assignment, r.revision, "tax.evaluate")
		return ref, err
	}
	if !f.ValidID(assignment) || !f.ValidID(in.Ledger) || op.Plan == nil {
		return zero, pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return zero, err
	}
	var scope, person, owner string
	err = tx.QueryRow(ctx, `SELECT l.scope_id::text,l.person_id::text,w.authority_id::text FROM tax.ledger l
 JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(l.instance_id,l.scope_id) WHERE l.instance_id=$1 AND l.id=$2`, op.Instance, in.Ledger).Scan(&scope, &person, &owner)
	if err != nil {
		return zero, originalError(err)
	}
	// Authorize this ledger and its real opening before resolving a
	// protected payroll proposal. Recheck all adopted spans below.
	var opening string
	err = tx.QueryRow(ctx, `SELECT o.revision::text FROM tax.opening o JOIN tax.source_record r USING(instance_id,revision)
 WHERE o.instance_id=$1 AND o.ledger_id=$2 AND r.scope_id=$3 AND r.person_id=$4
 AND r.action<>'delete' AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)
 AND o.revision=$5`, op.Instance, in.Ledger, scope, person, in.OpeningRevision).Scan(&opening)
	if err != nil {
		return zero, originalError(err)
	}
	basis, err := op.sourceSlices(ctx, opening)
	if err != nil {
		return zero, err
	}
	if err = op.allowSpans(ctx, scope, person, opening, "tax.evaluate", basis); err != nil {
		return zero, err
	}
	if op.PlanMatches == nil || !f.ValidID(in.Proposal) || !f.ValidID(in.Revision) {
		return zero, denied()
	}
	match, err := op.PlanMatches(ctx, p.Plan{ID: in.Proposal, Revision: in.Revision, Person: person, Authority: owner, Assignment: assignment})
	if err != nil {
		return zero, err
	}
	if !match {
		return zero, denied()
	}
	plan, err := op.Plan(ctx, in.Proposal, in.Revision)
	if err != nil {
		return zero, err
	}
	if plan.Assignment != assignment || plan.Person != person || plan.Authority != owner || !f.ValidDate(plan.PlannedDate) {
		return zero, denied()
	}
	span := oneDay(plan.PlannedDate)
	span.From = plan.PlannedDate[:4] + "-01-01"
	posts, err := op.employment(ctx, person, owner, span)
	if err != nil {
		return zero, err
	}
	posts, err = op.assessmentUses(ctx, plan, "", nil, posts, span)
	if err != nil {
		return zero, err
	}
	if err = op.allowSpans(ctx, scope, person, plan.Revision, "tax.evaluate", posts); err != nil {
		return zero, err
	}
	ref, err := op.Assess(ctx, user.ID, user.Login, key, in)
	if err != nil {
		return zero, err
	}
	return op.AssessmentAt(ctx, assignment, ref.ID, "tax.evaluate")
}
func (op *Operator) AssessmentAt(ctx context.Context, assignment, id, action string) (p.AssessmentRef, error) {
	if err := op.allowAssessment(ctx, id, action); err != nil {
		return p.AssessmentRef{}, err
	}
	ref, err := op.OriginalAssessment(ctx, id)
	if err == nil && ref.Assignment != assignment {
		return p.AssessmentRef{}, denied()
	}
	return ref, err
}
func (op *Operator) Recognize(ctx context.Context, id, key string, in p.RecognitionRequest) (p.Commitment, error) {
	v, err := op.OriginalCommitment(ctx, id)
	if err != nil {
		return p.Commitment{}, err
	}
	if err = op.allowAssessment(ctx, v.Revision, "tax.recognize"); err != nil {
		return p.Commitment{}, err
	}
	return op.RecognizeIncome(ctx, op.guard.Principal().ID, key, id, in)
}
func (op *Operator) ReadLedger(ctx context.Context, id string, through int64) (p.LedgerView, error) {
	ok, err := a.StatutoryEntry(ctx, op.guard, op.enterprise, "tax.read")
	if err != nil {
		return p.LedgerView{}, VerificationFailure(err)
	}
	if !ok {
		return p.LedgerView{}, denied()
	}
	v, err := op.readLedger(ctx, id, through)
	if err != nil {
		if unavailable(err) || decisionOf(err) == noBasis {
			return p.LedgerView{}, protectedOriginal
		}
		return p.LedgerView{}, err
	}
	return v, nil
}
func (op *Operator) readLedger(ctx context.Context, id string, through int64) (p.LedgerView, error) {
	l, err := op.lockLedger(ctx, id, through)
	if err != nil {
		return p.LedgerView{}, err
	}
	spans, err := op.sourceSlices(ctx, l.Origin)
	if err != nil {
		return p.LedgerView{}, err
	}
	if err = op.allowSpans(ctx, l.Withholding, l.Person, l.Origin, "", spans); err != nil {
		return p.LedgerView{}, err
	}
	for _, entry := range l.Confirmed {
		if err = op.allowAssessment(ctx, entry.entry.Assessment, ""); err != nil {
			return p.LedgerView{}, err
		}
	}
	return op.ledgerView(ctx, l, through)
}

// AssignmentAssessment resolves only M11 regular records. More than one
// assessment in a wage month always needs the exact revision.
func (op *Operator) AssignmentAssessment(ctx context.Context, assignment, month, revision string) (p.AssessmentRef, bool, error) {
	var v p.AssessmentRef
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return v, false, err
	}
	rows, err := tx.Query(ctx, `SELECT b.revision::text FROM tax.assessment b JOIN tax.regular_assessment r USING(instance_id,revision)
 WHERE b.instance_id=$1 AND b.assignment_id=$2 AND b.month=$3 AND ($4::text='' OR b.revision=nullif($4,'')::uuid) ORDER BY b.ordinal DESC LIMIT 2`, op.Instance, assignment, month+"-01", revision)
	if err != nil {
		return v, false, err
	}
	refs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(refs) == 0 {
		return v, false, err
	}
	v, err = op.AssessmentAt(ctx, assignment, refs[0], "")
	if err == nil && revision == "" && len(refs) > 1 {
		return p.AssessmentRef{}, true, assessmentSelection
	}
	return v, true, err
}

func (op *Operator) EvaluateMonth(ctx context.Context, assignment, month, key string, in p.EvaluateRequest) (p.AssessmentRef, error) {
	v, err := op.Evaluate(ctx, assignment, key, in)
	if err != nil {
		return v, err
	}
	ref, ok, err := op.AssignmentAssessment(ctx, assignment, month, v.ID)
	if err == nil && !ok {
		return ref, denied()
	}
	return ref, err
}
