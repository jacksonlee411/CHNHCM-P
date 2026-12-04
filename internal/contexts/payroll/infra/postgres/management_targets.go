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
func (s *Store) AttributionDirectory(ctx context.Context, day, payer string, protect bool) ([]a.PayrollChoice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if protect {
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "payroll/config/"+s.Instance); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, `SELECT g.employer_id::text,d.id::text,d.code,d.name,d.revision::text,
 g.group_id::text,g.details->>'code',g.details->>'name',g.revision::text,coalesce(g.details->>'bu',''),coalesce(g.details->>'location','')
 FROM payroll.group_period g JOIN payroll.definition_period d ON d.instance_id=g.instance_id AND d.id=(g.details->>'definitionId')::uuid
 WHERE g.instance_id=$1 AND g.period @> $2::date AND d.period @> $2::date AND ($3='' OR g.employer_id::text=$3)
 ORDER BY g.employer_id,g.group_id`, s.Instance, day, payer)
	if err != nil {
		return nil, err
	}
	var contexts []a.PayerContext
	choices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v a.PayrollChoice, err error) {
		var fact a.PayerContext
		err = row.Scan(&fact.Entity, &v.Definition.ID, &v.Definition.Code, &v.Definition.Name, &v.Definition.Revision, &v.Group.ID, &v.Group.Code, &v.Group.Name, &v.Group.Revision, &fact.BU, &fact.Location)
		contexts = append(contexts, fact)
		return
	})
	if err != nil || len(choices) == 0 {
		return choices, err
	}
	payers, err := s.Payers(ctx, contexts, day, protect)
	if err != nil {
		return nil, err
	}
	matched := choices[:0]
	for i, choice := range choices {
		if current, ok := payers[contexts[i]]; ok {
			choice.Payer = current
			matched = append(matched, choice)
		}
	}
	return matched, nil
}
