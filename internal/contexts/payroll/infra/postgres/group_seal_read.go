package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"context"
	"github.com/jackc/pgx/v5"
)

// The individual wage does not by itself authorize the rest of its group.
// Resolve only groups the current reader may open in full. Never send the
// number of suppressed links, or a URL to a hidden or archived roster.
func (s *Store) sourceSeals(ctx context.Context, u *unit, v p.Settlement) ([]p.GroupSealLink, error) {
	rows, e := u.tx.Query(ctx, `SELECT g.id::text,g.payer_id::text,g.group_id::text,m.revision::text,m.seal_id::text
 FROM payroll.group_seal_member m JOIN payroll.group_seal z ON (z.instance_id,z.id)=(m.instance_id,m.seal_id)
 JOIN payroll.group_run g ON (g.instance_id,g.id)=(z.instance_id,z.run_id)
 WHERE m.instance_id=$1 AND m.result_id=$2 AND m.person_id=$3 AND g.period_id=$4
 ORDER BY z.recorded_at,z.id`, s.Instance, v.ID, v.Person, v.Period)
	if e != nil {
		return nil, e
	}
	found, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (link p.GroupSealLink, err error) {
		link.Period = v.Period
		err = row.Scan(&link.Run, &link.Payer, &link.Group, &link.Revision, &link.ID)
		return
	})
	if e != nil {
		return nil, e
	}
	visible := []p.GroupSealLink{}
	for _, link := range found {
		versions, e := s.rosterVersions(ctx, u, link.GroupRunScope)
		if e != nil {
			return nil, e
		}
		head := headVersion(versions)
		if head.Run != link.Run || head.Revision != link.Revision || head.Seal != link.ID {
			return nil, missing()
		}
		if head.Archived {
			continue
		}
		original, e := s.checkOriginal(ctx, u, link.GroupRunScope, v.Month, head)
		if e != nil {
			return nil, e
		}
		if original.complete() {
			visible = append(visible, link)
		}
	}
	return visible, nil
}

// Read a sealed page from its actual, immutable person-period links. A
// replacement paid later must never be substituted for this original.
func (s *Store) originalSeals(ctx context.Context, u *unit, v rosterVersion, period string, people []string) (map[string]string, error) {
	rows, e := u.tx.Query(ctx, `SELECT m.person_id::text,m.result_id::text
 FROM payroll.group_seal_member m
 JOIN payroll.group_adoption d ON (m.instance_id,m.revision,m.person_id,m.attempt)=(d.instance_id,d.revision,d.person_id,d.attempt)
 JOIN payroll.group_attempt a ON (m.instance_id,m.person_id,m.attempt)=(a.instance_id,a.person_id,a.attempt)
 JOIN payroll.sealed_result r ON (r.instance_id,r.id,r.person_id)=(m.instance_id,m.result_id,m.person_id)
 JOIN payroll.regular_seal z ON (z.instance_id,z.result_id,z.proposal_id)=(r.instance_id,r.id,a.proposal_id)
 JOIN payroll.regular_candidate c ON (c.instance_id,c.candidate_id,c.proposal_id,c.proposal_revision,c.tax_revision,c.tax_member)
  =(r.instance_id,r.candidate_id,a.proposal_id,a.proposal_revision,a.tax_revision,a.tax_member)
 WHERE m.instance_id=$1 AND m.seal_id=$2 AND m.revision=$3 AND r.period_id=$4 AND m.person_id=ANY($5::uuid[])`, s.Instance, v.Seal, v.Revision, period, people)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	ids := map[string]string{}
	for rows.Next() {
		var id, result string
		if e = rows.Scan(&id, &result); e != nil {
			return nil, e
		}
		ids[id] = result
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(ids) != len(people) {
		return nil, missing()
	}
	return ids, nil
}

// The proposal is independent evidence; it cannot substitute for a
// missing member of the actual candidate. In particular a restored
// database might have its parent rows but lack a whole details table.
func (s *Store) checkSealCandidates(ctx context.Context, u *unit, seal string, expected int) error {
	var complete int
	err := u.tx.QueryRow(ctx, `WITH chosen AS MATERIALIZED (
 SELECT r.candidate_id,z.proposal_id,o.trials_count,o.earnings_count,o.net_count
 FROM payroll.group_seal_member m
 JOIN payroll.sealed_result r ON (r.instance_id,r.id,r.person_id)=(m.instance_id,m.result_id,m.person_id)
 JOIN payroll.regular_seal z ON (z.instance_id,z.result_id)=(r.instance_id,r.id)
 JOIN payroll.candidate_original o ON (o.instance_id,o.candidate_id,o.person_id,o.period_id)
   =(r.instance_id,r.candidate_id,r.person_id,r.period_id)
 WHERE m.instance_id=$1 AND m.seal_id=$2 AND r.previous_result IS NOT DISTINCT FROM o.previous
 ), trials AS (
 SELECT t.candidate_id,array_agg(t.trial_id ORDER BY t.trial_id) AS ids
 FROM payroll.candidate_trial t JOIN chosen c USING(candidate_id)
 WHERE t.instance_id=$1 GROUP BY t.candidate_id
 ), proposed AS (
 SELECT t.proposal_id,array_agg(t.trial_id ORDER BY t.trial_id) AS ids
 FROM payroll.income_trial t JOIN chosen c USING(proposal_id)
 WHERE t.instance_id=$1 GROUP BY t.proposal_id
 ), earnings AS (
 SELECT d.candidate_id,count(*) AS n FROM payroll.candidate_earning d JOIN chosen c USING(candidate_id)
 WHERE d.instance_id=$1 GROUP BY d.candidate_id
 ), net AS (
 SELECT d.candidate_id,count(*) AS n FROM payroll.candidate_net d JOIN chosen c USING(candidate_id)
 WHERE d.instance_id=$1 GROUP BY d.candidate_id
 )
 SELECT count(*) FROM chosen c JOIN trials t USING(candidate_id) JOIN proposed p USING(proposal_id)
 LEFT JOIN earnings e USING(candidate_id) LEFT JOIN net n USING(candidate_id)
 WHERE c.trials_count>0 AND cardinality(t.ids)=c.trials_count AND t.ids=p.ids
 AND greatest(coalesce(c.earnings_count,0),0)=coalesce(e.n,0)
 AND greatest(coalesce(c.net_count,0),0)=coalesce(n.n,0)`, s.Instance, seal).Scan(&complete)
	if err != nil {
		return err
	}
	if complete != expected || expected == 0 {
		return conflict("工资确认原件不完整")
	}
	return nil
}
