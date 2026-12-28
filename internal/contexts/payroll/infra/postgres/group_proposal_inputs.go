package postgres

import (
	"context"
	"encoding/json"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Bounded by the current block of a single seal transaction. Only
// original, immutable data is shared. Never carry status or permission
// from one reader to another.
type groupProposalKey struct{}
type groupProposals struct {
	tx       pgx.Tx
	instance string
	plans    map[string]*groupOriginalPlan
}
type groupOriginalPlan struct {
	person, assignment, revision string
	originals                    map[string][]byte
}

func (s *Store) readSealProposals(ctx context.Context, u *unit, period string, d groupDelta, work []groupItem) (context.Context, error) {
	ids := make([]string, 0, len(work))
	for _, v := range work {
		prior := d.prior[v.Person]
		if prior == nil || prior.issue != "" || v.Issue != "" || prior.selected.Person != v.Person {
			return ctx, staleSeal()
		}
		ids = append(ids, prior.selected.Proposal)
	}
	batch := &groupProposals{tx: u.tx, instance: s.Instance, plans: map[string]*groupOriginalPlan{}}
	if err := dbtx.IndexedRead(ctx, u.tx, func() error { return batch.load(ctx, period, ids) }); err != nil {
		return ctx, err
	}
	if len(batch.plans) != len(work) {
		return ctx, staleSeal()
	}
	return context.WithValue(ctx, groupProposalKey{}, batch), nil
}

func (batch *groupProposals) load(ctx context.Context, period string, ids []string) error {
	// Keep the proposal-key lookup correlated. A generic plan for a small
	// block can otherwise scan every proposal's links in the instance.
	rows, err := batch.tx.Query(ctx, `SELECT q.id::text,q.revision::text,q.person_id::text,q.assignment_id::text,i.trial_id::text,
 payroll.trial_original_result(t.instance_id,t.id)
 FROM payroll.income_proposal q
 JOIN LATERAL (
   SELECT instance_id,trial_id,assignment_id FROM payroll.income_trial AS link
   WHERE (link.instance_id,link.proposal_id)=(q.instance_id,q.id) OFFSET 0
 ) i ON true
 JOIN LATERAL (
   SELECT instance_id,id FROM payroll.trial AS original
   WHERE (original.instance_id,original.id,original.assignment_id)=(i.instance_id,i.trial_id,i.assignment_id) OFFSET 0
 ) t ON true
 WHERE q.instance_id=$1 AND q.period_id=$2 AND q.id=ANY($3::uuid[])`, batch.instance, period, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, trial string
		var plan groupOriginalPlan
		var raw []byte
		if err = rows.Scan(&id, &plan.revision, &plan.person, &plan.assignment, &trial, &raw); err != nil {
			return err
		}
		old := batch.plans[id]
		if old == nil {
			plan.originals = map[string][]byte{}
			old = &plan
			batch.plans[id] = old
		}
		if len(raw) == 0 || old.originals[trial] != nil {
			return staleSeal()
		}
		old.originals[trial] = raw
	}
	return rows.Err()
}

func (s *Store) sealPlan(ctx context.Context, tx pgx.Tx, id, revision string) *groupOriginalPlan {
	batch, _ := ctx.Value(groupProposalKey{}).(*groupProposals)
	if batch == nil || batch.tx != tx || batch.instance != s.Instance {
		return nil
	}
	v := batch.plans[id]
	if v == nil || v.revision != revision {
		return nil
	}
	return v
}

// Read trial state at the point of use, just like an individual check.
// The final candidate check locks the actual rows again before commit.
func (plan *groupOriginalPlan) readTrial(row pgx.CollectableRow) (p.Trial, error) {
	var v p.Trial
	if plan == nil {
		err := row.Scan(&v, &v.Status, &v.PeriodID)
		return v, err
	}
	var id, status, period string
	if err := row.Scan(&id, &status, &period); err != nil {
		return v, err
	}
	data := plan.originals[id]
	if len(data) == 0 {
		return v, missing()
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return v, err
	}
	if v.ID != id {
		return v, missing()
	}
	v.Status, v.PeriodID = status, period
	return v, nil
}
