package postgres

import (
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"slices"
)

// Follow the attempts actually adopted for this revision. Keep each
// lookup correlated (OFFSET 0) and prefer its composite key even on a
// newly populated table. Restore the planner before any other reads.
func readAdoptedTrials[T any](ctx context.Context, tx pgx.Tx, instance, revision, query string, scan pgx.RowToFunc[T]) ([]T, error) {
	var out []T
	e := dbtx.IndexedRead(ctx, tx, func() error {
		rows, err := tx.Query(ctx, query, instance, revision)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scan)
		return err
	})
	return out, e
}

// A new basic pay mapping can have exactly the old rate. Resolve all
// dates for a component once, then compare against the actual earning
// lines. Unsupported or missing line evidence goes to the full verifier.
func (s *Store) changedMappings(ctx context.Context, u *unit, revision string) (map[string]bool, error) {
	type used struct {
		person, component, revision, from, until string
		other, recheck                           bool
	}
	lines, e := readAdoptedTrials(ctx, u.tx, s.Instance, revision, `SELECT d.person_id::text,l.component_id::text,l.mapping_revision::text,l."from"::text,l.until::text,
   l.allowance_present OR l.bonus_present,coalesce(t.status,'')<>'READY'
 FROM payroll.group_adoption d
 JOIN LATERAL (
   SELECT instance_id,proposal_id FROM payroll.group_attempt
   WHERE (instance_id,person_id,attempt)=(d.instance_id,d.person_id,d.attempt) OFFSET 0
 ) a ON true
 JOIN LATERAL (
   SELECT instance_id,assignment_id,trial_id FROM payroll.income_trial
   WHERE (instance_id,proposal_id)=(a.instance_id,a.proposal_id) OFFSET 0
 ) i ON true
 JOIN LATERAL (
   -- Both keys are non-null. Use the trial ID to locate the row, and
   -- keep the instance check as a filter: other indexes share its prefix.
   SELECT status FROM payroll.trial
   WHERE id=i.trial_id AND instance_id IS NOT DISTINCT FROM i.instance_id OFFSET 0
 ) t ON true
 JOIN LATERAL (
   SELECT component_id,mapping_revision,"from",until,allowance_present,bonus_present
   FROM payroll.trial_earning_line
   -- The component/date index also starts with instance_id. Match the
   -- trial key and check the non-null instance on every returned line.
   WHERE trial_id=i.trial_id AND instance_id IS NOT DISTINCT FROM i.instance_id
     AND mapping_revision IS NOT NULL OFFSET 0
 ) l ON true
 WHERE d.instance_id=$1 AND d.revision=$2`, func(row pgx.CollectableRow) (v used, err error) {
		err = row.Scan(&v.person, &v.component, &v.revision, &v.from, &v.until, &v.other, &v.recheck)
		return
	})
	if e != nil {
		return nil, e
	}
	components := map[string][]p.Mapping{}
	var ids []string
	for _, line := range lines {
		if _, ok := components[line.component]; !ok {
			ids = append(ids, line.component)
			components[line.component] = nil
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, e := u.tx.Query(ctx, `SELECT DISTINCT ON(m.component_id,m.effective_date)
 m.component_id::text,m.revision::text,m.effective_date::text,z.revision IS NOT NULL
 FROM payroll.mapping m LEFT JOIN payroll.mapping_deletion z USING(instance_id,revision)
 WHERE m.instance_id=$1 AND m.component_id=ANY($2::uuid[]) AND m.purpose=$3
 ORDER BY m.component_id,m.effective_date,m.ordinal DESC`, s.Instance, ids, c.BasePayPurpose)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var component string
		var m p.Mapping
		if e = rows.Scan(&component, &m.Revision, &m.From, &m.Deleted); e != nil {
			return nil, e
		}
		if !m.Deleted {
			components[component] = append(components[component], m)
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	selected := map[string]bool{}
	unknown := map[string]bool{}
	for _, line := range lines {
		if line.recheck {
			unknown[line.person] = true
		}
		if line.other {
			unknown[line.person] = true
			continue
		}
		ms := components[line.component]
		current := mappingAt(ms, line.from)
		selected[line.person] = selected[line.person] || current == nil || current.Revision != line.revision || slices.ContainsFunc(ms, func(m p.Mapping) bool { return line.from < m.From && m.From < line.until })
	}
	for id := range unknown {
		if !selected[id] {
			delete(selected, id)
		}
	}
	return selected, nil
}

// A newer overlapping base-pay event than the actual trial watermark
// always invalidates the old wage. A negative match is inconclusive:
// allowances, bonuses and adoption state still require source checks.
func (s *Store) newerGroupPay(ctx context.Context, u *unit, revision, month string) (map[string]bool, error) {
	type basis struct {
		person, id string
		through    int64
	}
	items, e := readAdoptedTrials(ctx, u.tx, s.Instance, revision, `SELECT d.person_id::text,i.assignment_id::text,t.watermark
 FROM payroll.group_adoption d
 JOIN LATERAL (
   SELECT instance_id,proposal_id FROM payroll.group_attempt
   WHERE (instance_id,person_id,attempt)=(d.instance_id,d.person_id,d.attempt) OFFSET 0
 ) a ON true
 JOIN LATERAL (
   SELECT instance_id,assignment_id,trial_id FROM payroll.income_trial
   WHERE (instance_id,proposal_id)=(a.instance_id,a.proposal_id) OFFSET 0
 ) i ON true
 JOIN LATERAL (
   SELECT watermark FROM payroll.trial_original
   WHERE (instance_id,trial_id,assignment_id,person_id)=(i.instance_id,i.trial_id,i.assignment_id,d.person_id)
     AND watermark IS NOT NULL OFFSET 0
 ) t ON true
 WHERE d.instance_id=$1 AND d.revision=$2`, func(row pgx.CollectableRow) (v basis, err error) {
		err = row.Scan(&v.person, &v.id, &v.through)
		return
	})
	if e != nil {
		return nil, e
	}
	source, ok := s.Feed.(c.PayrollRevisions)
	if !ok {
		return nil, missing()
	}
	ids := make([]string, len(items))
	for i, v := range items {
		ids[i] = v.id
	}
	latest, e := source.BasePayThrough(ctx, ids, monthPeriod(month))
	if e != nil {
		return nil, e
	}
	changed := map[string]bool{}
	for _, v := range items {
		if latest[v.id] > v.through {
			changed[v.person] = true
		}
	}
	return changed, nil
}
