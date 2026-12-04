package postgres

import (
	"context"
	"errors"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only business identities and designation labels enter the security administration directory.
func (s *Store) ManagementTargets(ctx context.Context, ids []string) ([]a.Target, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("payroll management directory requires transaction")
	}
	rows, e := tx.Query(ctx, `SELECT 'payroll_group',group_id::text,details->>'code',details->>'name' FROM (
 SELECT DISTINCT ON(group_id) group_id,details FROM payroll.group_period WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR group_id=ANY($2)) ORDER BY group_id,lower(period) DESC) g
 UNION ALL SELECT 'payroll_member',assignment_id::text,coalesce(details->>'recordNumber','0')||' 号任职',details->>'basis' FROM (
 SELECT DISTINCT ON(assignment_id) assignment_id,details FROM payroll.membership_period WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR assignment_id=ANY($2)) ORDER BY assignment_id,lower(period) DESC) m`, s.Instance, ids)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v a.Target, err error) {
		err = r.Scan(&v.Kind, &v.ID, &v.Code, &v.Name)
		return
	})
}

// AttributionDirectory returns only identification fields for effective group relationships.
func (s *Store) AttributionDirectory(ctx context.Context, day string, protect bool) ([]a.PayrollChoice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if protect {
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "payroll/config/"+s.Instance); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, `SELECT g.employer_id::text,coalesce(adopted.fact->>'entityName',g.details->>'employerName'),coalesce(adopted.fact->>'entityRevision',''),
 d.id::text,d.code,d.name,d.revision::text,g.group_id::text,g.details->>'code',g.details->>'name',g.revision::text
 FROM payroll.group_period g JOIN payroll.definition_period d ON d.instance_id=g.instance_id AND d.id=(g.details->>'definitionId')::uuid
 LEFT JOIN LATERAL (SELECT fact FROM jsonb_array_elements(g.details->'legal') fact
    WHERE (fact->>'from')::date <= $2::date AND (nullif(fact->>'until','') IS NULL OR (fact->>'until')::date > $2::date)
    ORDER BY fact->>'from' DESC LIMIT 1) adopted ON true
 WHERE g.instance_id=$1 AND g.period @> $2::date AND d.period @> $2::date ORDER BY g.group_id`, s.Instance, day)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v a.PayrollChoice, err error) {
		err = row.Scan(&v.Payer.ID, &v.Payer.Name, &v.Payer.Revision, &v.Definition.ID, &v.Definition.Code, &v.Definition.Name, &v.Definition.Revision, &v.Group.ID, &v.Group.Code, &v.Group.Name, &v.Group.Revision)
		return
	})
}
