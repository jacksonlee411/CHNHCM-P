package postgres

import (
	"context"
	"errors"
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
	// Even for a single correction, a prepared plan on recently analyzed
	// tables can rescan every person's opening for each requested person.
	// Scope the preference to this read and preserve the caller's setting.
	var changed bool
	e = tx.QueryRow(ctx, `SELECT CASE WHEN current_setting('enable_seqscan')::boolean
 THEN set_config('enable_seqscan','off',true)='off' ELSE false END`, pgx.QueryExecModeExec).Scan(&changed)
	if e != nil {
		return nil, e
	}
	e = v.readOpenings(ctx, people, y)
	if changed {
		if _, restore := tx.Exec(ctx, "SET LOCAL enable_seqscan=on"); restore != nil {
			return nil, errors.Join(e, restore)
		}
	}
	if e != nil {
		return nil, e
	}
	return v, nil
}

func (v *evaluationSet) readOpenings(ctx context.Context, people []string, year int) error {
	// Start with the distinct people in this segment. Keep the indexed
	// lookup correlated even with a generic plan. Each result still has
	// its own scope, dated opening and sequence. Do not hide competing
	// openings with LIMIT or a latest-record shortcut.
	rows, e := v.parent.Query(ctx, `SELECT requested.person_id::text,a.authority_id::text,a.id::text,a.revision::text,
 coalesce((SELECT max(sequence) FROM tax.ledger_entry e WHERE (e.instance_id,e.ledger_id)=($1,a.id)),1)
 FROM (SELECT DISTINCT unnest($2::uuid[]) AS person_id) requested
 CROSS JOIN LATERAL (
 SELECT w.authority_id,l.id,o.revision
 FROM tax.ledger l JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(l.instance_id,l.scope_id)
 JOIN tax.opening o ON (o.instance_id,o.ledger_id)=(l.instance_id,l.id)
 JOIN tax.source_record r ON (r.instance_id,r.revision)=(o.instance_id,o.revision)
 WHERE l.instance_id=$1 AND l.person_id=requested.person_id AND l.income_year=$3
 AND l.income_class='WAGES' AND l.currency='CNY' AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n
 WHERE (n.instance_id,n.id,n.previous)=(r.instance_id,r.id,r.revision))
 OFFSET 0
 ) a`, v.instance, people, year)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var k [2]string
		var in p.EvaluateRequest
		if e = rows.Scan(&k[0], &k[1], &in.Ledger, &in.OpeningRevision, &in.ExpectedVersion); e != nil {
			return e
		}
		if _, found := v.inputs[k]; found {
			return pending()
		}
		v.inputs[k] = in
	}
	return rows.Err()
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
