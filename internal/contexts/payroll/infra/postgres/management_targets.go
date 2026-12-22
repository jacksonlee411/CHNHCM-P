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
	rows, e := tx.Query(ctx, `SELECT 'payroll_group',group_id::text,code,name FROM (
 SELECT DISTINCT ON(group_id) group_id,code,name FROM payroll.group_period WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR group_id=ANY($2)) ORDER BY group_id,lower(period) DESC) g
 UNION ALL SELECT 'payroll_member',assignment_id::text,record_number::text||' 号任职',basis FROM (
 SELECT DISTINCT ON(assignment_id) assignment_id,record_number,basis FROM payroll.membership_period WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR assignment_id=ANY($2)) ORDER BY assignment_id,lower(period) DESC) m`, s.Instance, ids)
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
	return s.attributionDirectory(ctx, day, "", payer, protect)
}

// Resolve a monthly choice at each group's first applicable day. Day-based
// administration queries still require both definitions on the specified date.
func (s *Store) attributionDirectory(ctx context.Context, day, until, payer string, protect bool) ([]a.PayrollChoice, error) {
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
 g.group_id::text,g.code,g.name,g.revision::text,coalesce(g.bu::text,''),coalesce(g.location,''),greatest(lower(g.period),lower(d.period),$2::date)::text
 FROM payroll.group_period g JOIN payroll.definition_period d ON d.instance_id=g.instance_id AND d.id=g.definition_id
 WHERE g.instance_id=$1 AND g.period && d.period
 AND g.period * d.period && daterange($2::date,coalesce(nullif($4,'')::date,$2::date+1),'[)')
 AND ($3='' OR g.employer_id::text=$3)
 ORDER BY g.employer_id,g.group_id,lower(g.period),lower(d.period)`, s.Instance, day, payer, until)
	if err != nil {
		return nil, err
	}
	var contexts []a.PayerContext
	var days []string
	batches := map[string][]a.PayerContext{}
	choices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v a.PayrollChoice, err error) {
		var fact a.PayerContext
		var at string
		err = row.Scan(&fact.Entity, &v.Definition.ID, &v.Definition.Code, &v.Definition.Name, &v.Definition.Revision, &v.Group.ID, &v.Group.Code, &v.Group.Name, &v.Group.Revision, &fact.BU, &fact.Location, &at)
		days = append(days, at)
		batches[at] = append(batches[at], fact)
		contexts = append(contexts, fact)
		return
	})
	if err != nil || len(choices) == 0 {
		return choices, err
	}
	keep := make([]bool, len(choices))
	for _, at := range days {
		batch, ok := batches[at]
		if !ok {
			continue
		}
		delete(batches, at)
		payers, err := s.Payers(ctx, batch, at, protect)
		if err != nil {
			return nil, err
		}
		for i, other := range days {
			if other != at {
				continue
			}
			choices[i].Payer, keep[i] = payers[contexts[i]]
		}
	}
	matched := choices[:0]
	for i, v := range choices {
		if keep[i] {
			matched = append(matched, v)
		}
	}
	return matched, nil
}
