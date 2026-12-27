package postgres

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
)

func (s *Store) ContributionRevisions(ctx context.Context, ids []string, span f.Period) (map[string][]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	out := make(map[string][]string, len(ids))
	e = dbtx.IndexedRead(ctx, tx, func() error {
		// Bound each lookup by the selected people and retained enrollment
		// identities. Resolve shared policy revisions once per authority. Only
		// the obligation branch restricts the month of an adopted revision.
		rows, e := tx.Query(ctx, `WITH contributors AS MATERIALIZED (
 SELECT DISTINCT unnest($2::uuid[]) AS person_id
 ), joined AS MATERIALIZED (
 SELECT DISTINCT e.person_id,e.account_id,e.account_version,e.kind,r.id
 FROM contributors t
 CROSS JOIN LATERAL (
 SELECT person_id,account_id,account_version,kind,revision FROM contribution.enrollment
 WHERE instance_id=$1 AND person_id=t.person_id OFFSET 0
 ) e
 CROSS JOIN LATERAL (
 SELECT id FROM contribution.source_record
 WHERE instance_id=$1 AND revision=e.revision OFFSET 0
 ) r
 ), accounts AS MATERIALIZED (
 SELECT DISTINCT j.person_id,j.kind,r.authority_id,a.region
 FROM joined j
 CROSS JOIN LATERAL (
 SELECT authority_id,revision FROM contribution.source_record
 WHERE instance_id=$1 AND id=j.account_id OFFSET 0
 ) r
 CROSS JOIN LATERAL (
 SELECT region FROM contribution.agency_account
 WHERE instance_id=$1 AND revision=r.revision OFFSET 0
 ) a
 ), applicable AS MATERIALIZED (
 SELECT p.region,p.kind,k.authority_id,r.revision
 FROM (SELECT DISTINCT authority_id FROM accounts) k
 CROSS JOIN LATERAL (
 SELECT revision FROM contribution.source_record
 WHERE instance_id=$1 AND category='policy' AND authority_id=k.authority_id OFFSET 0
 ) r
 CROSS JOIN LATERAL (
 SELECT region,kind FROM contribution.policy WHERE instance_id=$1 AND revision=r.revision OFFSET 0
 ) p
 )
 SELECT t.person_id::text,o.revision::text FROM contributors t
 CROSS JOIN LATERAL (
 SELECT revision FROM contribution.obligation
 WHERE instance_id=$1 AND person_id=t.person_id AND month>=$3::date AND month<$4::date OFFSET 0
 ) o
 UNION ALL SELECT j.person_id::text,r.revision::text FROM joined j
 CROSS JOIN LATERAL (
 SELECT revision FROM contribution.source_record WHERE instance_id=$1 AND id IN (j.account_id,j.id) OFFSET 0
 ) r
 UNION ALL SELECT j.person_id::text,r.revision::text FROM joined j
 CROSS JOIN LATERAL (
 SELECT revision FROM contribution.proof WHERE instance_id=$1 AND enrollment_id=j.id OFFSET 0
 ) p
 CROSS JOIN LATERAL (
 SELECT revision FROM contribution.source_record WHERE instance_id=$1 AND revision=p.revision OFFSET 0
 ) r
 UNION ALL SELECT a.person_id::text,p.revision::text FROM accounts a
 JOIN applicable p USING(region,kind,authority_id)`, s.Instance, ids, span.From, span.Until)
		if e != nil {
			return e
		}
		defer rows.Close()

		for rows.Next() {
			var id, revision string
			if e = rows.Scan(&id, &revision); e != nil {
				return e
			}
			out[id] = append(out[id], revision)
		}
		return rows.Err()
	})
	if e != nil {
		return nil, e
	}
	return out, nil
}
