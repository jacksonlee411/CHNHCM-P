package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	dept "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

const payDepartmentsFrom = ` FROM organization.department h JOIN organization.department_read_segment d
 ON (d.instance_id,d.object_id,d.source_id)=(h.instance_id,h.department_id,h.head_source_id)
 WHERE h.instance_id=$1 AND d.span @> $2::date AND d.q_state='active'`

func (s *Store) PayDepartments(ctx context.Context, day string, protect bool) ([]access.ScopeValue, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("department scope needs a transaction")
	}
	query := `SELECT h.department_id::text,h.code,d.q_name,d.q_bu::text,coalesce(d.q_parent::text,'')` + payDepartmentsFrom + " ORDER BY h.department_id"
	if protect {
		query += " FOR SHARE OF h"
	}
	rows, err := tx.Query(ctx, query, s.Instance, day)
	if err != nil {
		return nil, err
	}
	parents := map[string]string{}
	names := map[string]string{}
	units := map[string]string{}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.ScopeValue, error) {
		var v access.ScopeValue
		var parent string
		e := row.Scan(&v.ID, &v.Code, &v.Name, &v.Unit, &parent)
		parents[v.ID], names[v.ID], units[v.Unit] = parent, v.Name, ""
		return v, e
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	s.historyCatalog.Enter()
	defer s.historyCatalog.Leave()
	u := unit{tx: tx, instance: s.Instance, listCache: s.departmentReadCache(), catalog: &s.historyCatalog}
	bus, err := u.buListFacts(ctx, units, day)
	if err != nil {
		return nil, err
	}
	for _, b := range bus {
		if r := dept.BUAt(b.Records, day); r != nil {
			units[b.ID] = r.Name
		}
	}
	for i := range out {
		v := &out[i]
		v.UnitName = units[v.Unit]
		parts := []string{v.Name}
		for id := parents[v.ID]; id != ""; id = parents[id] {
			if _, found := names[id]; !found || id == v.ID || slices.Contains(v.Ancestors, id) {
				return nil, errors.New("department path unavailable")
			}
			v.Ancestors = append(v.Ancestors, id)
			parts = append(parts, names[id])
		}
		if v.UnitName != "" {
			parts = append(parts, v.UnitName)
		}
		slices.Reverse(parts)
		v.Path = strings.Join(parts, " / ")
	}
	return out, nil
}

// Read and protect each current head before following its parent. A later
// transfer therefore cannot change an ancestor used by this transaction.
func (s *Store) PayDepartmentLineage(ctx context.Context, id, day string) ([]string, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("department lineage needs a transaction")
	}
	lineage := []string{}
	for id != "" {
		var parent string
		err := tx.QueryRow(ctx, `SELECT coalesce(d.q_parent::text,'')`+payDepartmentsFrom+` AND h.department_id=$3 FOR SHARE OF h`, s.Instance, day, id).Scan(&parent)
		if errors.Is(err, pgx.ErrNoRows) {
			if len(lineage) != 0 {
				return nil, errors.New("active department has no effective parent")
			}
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if slices.Contains(lineage, id) {
			return nil, errors.New("cyclic department hierarchy")
		}
		lineage = append(lineage, id)
		id = parent
	}
	return lineage, nil
}
