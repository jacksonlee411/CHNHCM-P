package postgres

import (
	"context"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ p.PayrollEvaluator = (*Operator)(nil)

type evaluationSet struct {
	parent                  pgx.Tx
	instance, subject, year string
	inputs                  map[[2]string]p.EvaluateRequest
}

// The unique key is the wages ledger of one person, withholding authority,
// income year and currency. These are optimistic references, never grants.
// The ordinary command must validate them again at its usual lock positions.
func (op *Operator) PayrollEvaluations(ctx context.Context, people []string, year string) (p.EvaluationSet, error) {
	y, e := strconv.Atoi(year)
	if e != nil || len(year) != 4 || y < 1 || len(people) == 0 {
		return nil, pending()
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	v := &evaluationSet{parent: tx, instance: op.Instance, subject: op.guard.Principal().ID, year: year, inputs: map[[2]string]p.EvaluateRequest{}}
	rows, e := tx.Query(ctx, `SELECT l.person_id::text,w.authority_id::text,l.id::text,o.revision::text,
 coalesce((SELECT max(sequence) FROM tax.ledger_entry e WHERE (e.instance_id,e.ledger_id)=(l.instance_id,l.id)),1)
 FROM tax.ledger l JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(l.instance_id,l.scope_id)
 JOIN tax.opening o ON (o.instance_id,o.ledger_id)=(l.instance_id,l.id)
 JOIN tax.source_record r ON (r.instance_id,r.revision)=(o.instance_id,o.revision)
 WHERE l.instance_id=$1 AND l.person_id=ANY($2::uuid[]) AND l.income_year=$3
 AND l.income_class='WAGES' AND l.currency='CNY' AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE (n.instance_id,n.previous)=(o.instance_id,o.revision))`, op.Instance, people, y)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var k [2]string
		var in p.EvaluateRequest
		if e = rows.Scan(&k[0], &k[1], &in.Ledger, &in.OpeningRevision, &in.ExpectedVersion); e != nil {
			return nil, e
		}
		if _, found := v.inputs[k]; found {
			return nil, pending()
		}
		v.inputs[k] = in
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return v, nil
}

// Return a pending item only for an explicit M11 business decision. The
// caller rolls that person's savepoint back, including the proposal. A
// failed authority lookup or an interrupted session must abort the segment.
func (v *evaluationSet) EvaluatePayroll(ctx context.Context, svc p.RegularService, target p.EvaluationTarget) (p.AssessmentRef, bool, error) {
	var zero p.AssessmentRef
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return zero, false, e
	}
	child, save := tx.(interface{ IsSavepointOf(pgx.Tx) bool })
	op, ok := svc.(*Operator)
	if !ok || (tx != v.parent && (!save || !child.IsSavepointOf(v.parent))) || op.Instance != v.instance || op.guard.Principal().ID != v.subject || !f.ValidDate(target.PayDate) || target.PayDate[:4] != v.year {
		return zero, false, denied()
	}
	in, ok := v.inputs[[2]string{target.Person, target.Authority}]
	if !ok {
		return zero, true, nil
	}
	in.Proposal, in.Revision = target.Proposal, target.Revision
	ref, err := op.Evaluate(ctx, target.Assignment, target.Request, in)
	if err != nil {
		if e = op.guard.UseError(); e != nil {
			return zero, false, e
		}
		switch decisionOf(err) {
		case noPost, noBasis, deniedAccess:
			return zero, true, nil
		}
		if p.IsAdoptionChanged(err) {
			return zero, true, nil
		}
		return zero, false, err
	}
	return ref, false, nil
}
