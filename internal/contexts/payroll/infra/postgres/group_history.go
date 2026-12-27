package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// Only the requested person's frozen-version detail can expand earlier
// calculations. Never expose a whole-group task ID through partial reads.
// A pending replacement is not evidence that no previous attempt exists.
func (s *Store) personHistory(ctx context.Context, u *unit, out *p.GroupRoster, m *p.RosterPerson, pop groupPopulation) error {
	if out.Revision == "" || m == nil || m.Outcome == nil {
		return nil
	}
	rows, e := u.tx.Query(ctx, `SELECT a.recorded_at,a.attempt::text,a.issue,coalesce(a.proposal_id::text,''),coalesce(a.proposal_revision::text,''),
  coalesce(a.tax_revision::text,''),coalesce(a.tax_member::text,'')
  FROM payroll.group_attempt a JOIN payroll.group_task t ON (t.instance_id,t.id)=(a.instance_id,a.task_id)
  WHERE t.instance_id=$1 AND t.revision=$2 AND a.person_id=$3 AND a.attempt IS DISTINCT FROM nullif($4,'')::uuid
  ORDER BY a.recorded_at DESC,a.attempt`, s.Instance, out.Revision, m.Person, m.Outcome.Attempt)
	if e != nil {
		return e
	}
	attempts, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item p.GroupAttemptHistory, err error) {
		v := &item.Outcome
		var at time.Time
		err = r.Scan(&at, &v.Attempt, &v.IssueKind, &v.Proposal, &v.Revision, &v.Assessment, &v.Member)
		item.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		return
	})
	if e != nil {
		return e
	}
	for _, a := range attempts {
		v := &a.Outcome
		if v.IssueKind != "" {
			v.State = "INCOMPLETE"
			v.Issue, e = groupIssue(v.IssueKind)
			if e != nil {
				return e
			}
		} else {
			v.State = "CALCULATED"
			prior := *m
			prior.Outcome = v
			ledger := p.GroupRoster{GroupRunScope: out.GroupRunScope, Month: out.Month, Members: []p.RosterPerson{prior}}
			if e = s.pageOriginals(ctx, u, &ledger, m.Person, pop); e != nil {
				return e
			}
			if v.Amounts == nil {
				continue
			}
		}
		v.Diagnostics = groupSteps(v)
		m.History = append(m.History, a)
	}
	return nil
}
