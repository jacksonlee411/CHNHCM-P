package postgres

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
)

func (s *Store) BenefitRevisions(ctx context.Context, ids []string, span f.Period) (map[string][]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT e.person_id::text, r.revision::text
 FROM benefits.enrollment e JOIN benefits.enrollment_revision r ON (r.instance_id,r.enrollment_id)=(e.instance_id,e.id)
 WHERE e.instance_id=$1 AND e.person_id=ANY($2::uuid[]) AND lower(r.period)<$4::date
 AND (r.period && daterange($3::date,$4::date,'[)') OR r.previous_revision IS NOT NULL)
 UNION ALL SELECT e.person_id::text,r.revision::text
 FROM benefits.cost c
 JOIN benefits.enrollment e ON (e.instance_id,e.id)=(c.instance_id,c.enrollment_id)
 JOIN benefits.cost_revision r ON (r.instance_id,r.cost_id)=(c.instance_id,c.id)
 WHERE c.instance_id=$1 AND e.person_id=ANY($2::uuid[]) AND c.month>=$3::date AND c.month<$4::date
 AND c.purpose='personal-deduction' `, s.Instance, ids, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := make(map[string][]string, len(ids))
	for rows.Next() {
		var id, revision string
		if e = rows.Scan(&id, &revision); e != nil {
			return nil, e
		}
		out[id] = append(out[id], revision)
	}
	return out, rows.Err()
}
