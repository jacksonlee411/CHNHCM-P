package postgres

import (
	"context"
	"maps"
	"slices"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func (s *Store) WithholdingRevisions(ctx context.Context, ids []string, payDate, monthStart string) (map[string][]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	out := make(map[string][]string, len(ids))
	e = dbtx.IndexedRead(ctx, tx, func() error {
		// The payroll month and payment year are independent. Keep the
		// lookups keyed by each distinct target, including under a generic
		// plan. Instance IDs are NOT NULL. For lookups by the secondary
		// key keep the instance check as a filter so a stale estimate
		// cannot favor index scans constrained only by the first column.
		// OFFSET 0 retains the correlated boundary on these short reads.
		rows, e := tx.Query(ctx, `WITH targets AS MATERIALIZED (
 SELECT DISTINCT unnest($2::uuid[]) AS person_id
 ), sources AS MATERIALIZED (
 SELECT r.person_id,r.scope_id,r.revision FROM targets t
 CROSS JOIN LATERAL (
 SELECT person_id,scope_id,revision FROM tax.source_record
 WHERE instance_id=$1 AND person_id=t.person_id OFFSET 0
 ) r
 ), affected AS MATERIALIZED (
 SELECT person_id,scope_id FROM sources GROUP BY person_id,scope_id
 ), accounts AS MATERIALIZED (
 SELECT t.person_id,l.id FROM targets t
 CROSS JOIN LATERAL (
 SELECT id FROM tax.ledger
 WHERE instance_id IS NOT DISTINCT FROM $1::uuid AND person_id=t.person_id AND income_year=extract(year from $3::date)::int OFFSET 0
 ) l
 )
 SELECT person_id::text,revision::text FROM sources
 UNION ALL SELECT a.person_id::text,s.revision::text FROM affected a
 CROSS JOIN LATERAL (
 SELECT revision FROM tax.source_record WHERE instance_id IS NOT DISTINCT FROM $1::uuid AND scope_id=a.scope_id AND person_id IS NULL OFFSET 0
 ) s
 UNION ALL SELECT l.person_id::text,e.id::text
 FROM accounts l
 CROSS JOIN LATERAL (
 SELECT id FROM tax.ledger_entry WHERE instance_id IS NOT DISTINCT FROM $1::uuid AND ledger_id=l.id OFFSET 0
 ) e
 UNION ALL SELECT t.person_id::text,a.revision::text
 FROM targets t
 CROSS JOIN LATERAL (
 SELECT revision FROM tax.assessment WHERE instance_id IS NOT DISTINCT FROM $1::uuid AND person_id=t.person_id AND month=$4::date OFFSET 0
 ) a
 CROSS JOIN LATERAL (
 SELECT revision FROM tax.regular_assessment WHERE instance_id=$1 AND revision=a.revision OFFSET 0
 ) b
 UNION ALL SELECT l.person_id::text,c.id::text
 FROM accounts l
 CROSS JOIN LATERAL (
 SELECT revision FROM tax.regular_assessment WHERE instance_id IS NOT DISTINCT FROM $1::uuid AND ledger_id=l.id OFFSET 0
 ) a
 CROSS JOIN LATERAL (
 SELECT p.id FROM tax.promise p WHERE p.instance_id IS NOT DISTINCT FROM $1::uuid AND p.revision=a.revision
 OFFSET 0
 ) c
 WHERE NOT EXISTS(SELECT FROM tax.ledger_entry e WHERE e.instance_id IS NOT DISTINCT FROM $1::uuid AND e.commitment_id=c.id OFFSET 0)
 AND NOT EXISTS(SELECT FROM tax.promise_release r WHERE r.instance_id IS NOT DISTINCT FROM $1::uuid AND r.commitment_id=c.id OFFSET 0)`, s.Instance, ids, payDate, monthStart)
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

// Staff changes are candidates only. A job at an unrelated employer
// must not expose an employment change to this payroll. M11 rechecks
// statutory use, authority and the original for each candidate.
func (s *Store) WithholdingEmploymentRevisions(ctx context.Context, payers map[string][]string, payDate string) (map[string][]string, error) {
	window := withholdingEmploymentPeriod(payDate)
	if !window.Valid() || s.PayrollPosts == nil {
		return nil, pending()
	}
	people := slices.Sorted(maps.Keys(payers))
	entries, err := s.PayrollPosts.StatutoryBatch(ctx, people, window)
	if err != nil {
		return nil, VerificationFailure(err)
	}
	if len(entries) != len(people) {
		return nil, pending()
	}
	out := make(map[string][]string, len(people))
	for i, entry := range entries {
		person := people[i]
		if entry.Err != nil {
			return nil, VerificationFailure(entry.Err)
		}
		for _, post := range entry.Periods {
			if post.Person != person {
				return nil, pending()
			}
			if slices.Contains(payers[person], post.Employer) {
				out[person] = append(out[person], post.Employer+"/"+post.Assignment+"/"+post.Source+"/"+post.From+"/"+post.Until)
			}
		}
	}
	return out, nil
}
