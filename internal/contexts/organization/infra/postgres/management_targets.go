package postgres

import (
	"context"
	"errors"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	department "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// ManagementEnterpriseID identifies the enterprise in the original account initialization declaration.
func (s *Store) ManagementEnterpriseID(ctx context.Context) (string, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return "", errors.New("management directory requires a transaction")
	}
	var id string
	err := tx.QueryRow(ctx, "SELECT enterprise_id::text FROM organization.enterprise WHERE instance_id=$1", s.Instance).Scan(&id)
	return id, err
}

// ManagementTargets returns only the identification fields requested by X03's delegation directory.
func (s *Store) ManagementTargets(ctx context.Context, ids []string) ([]access.Target, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("management directory requires a transaction")
	}
	day := time.Now().In(time.FixedZone("CST", 8*60*60)).Format(time.DateOnly)
	rows, e := tx.Query(ctx, `SELECT 'enterprise',enterprise_id::text,code,name FROM organization.enterprise WHERE instance_id=$1 AND ($2::uuid[] IS NULL OR enterprise_id=ANY($2))
 UNION ALL SELECT 'employer',h.legal_entity_id::text,h.code,d.name FROM organization.legal_entity h JOIN organization.legal_entity_read d
 ON (h.instance_id,h.legal_entity_id)=(d.instance_id,d.object_id) WHERE h.instance_id=$1 AND d.valid_period @> $3::date AND ($2::uuid[] IS NULL OR h.legal_entity_id=ANY($2))
 AND EXISTS(SELECT FROM organization.legal_purpose_member m WHERE m.instance_id=h.instance_id AND m.owner_id=h.legal_entity_id
 AND m.version=(SELECT version FROM organization.legal_purpose_source WHERE instance_id=m.instance_id AND owner_id=m.owner_id ORDER BY sequence DESC LIMIT 1)
 AND m.period @> $3::date AND m.fact->>'kind'='declaration' AND m.fact->>'role'='employer')
 UNION ALL SELECT 'department',h.department_id::text,h.code,d.q_name FROM organization.department h JOIN organization.department_read_segment d
 ON (h.instance_id,h.department_id,h.head_source_id)=(d.instance_id,d.object_id,d.source_id) WHERE h.instance_id=$1 AND d.span @> $3::date AND ($2::uuid[] IS NULL OR h.department_id=ANY($2))`, s.Instance, ids, day)
	if e != nil {
		return nil, e
	}
	out, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.Target, error) {
		var t access.Target
		err := r.Scan(&t.Kind, &t.ID, &t.Code, &t.Name)
		return t, err
	})
	if e != nil {
		return nil, e
	}
	var wanted map[string]string
	if ids != nil {
		wanted = map[string]string{}
		for _, id := range ids {
			wanted[id] = ""
		}
	}
	s.historyCatalog.Enter()
	defer s.historyCatalog.Leave()
	u := unit{tx: tx, instance: s.Instance, listCache: s.departmentReadCache(), catalog: &s.historyCatalog}
	bus, e := u.buListFacts(ctx, wanted, day)
	if e != nil {
		return nil, e
	}
	for _, bu := range bus {
		if record := department.BUAt(bu.Records, day); record != nil {
			out = append(out, access.Target{Kind: "bu", ID: bu.ID, Code: bu.Code, Name: record.Name})
		}
	}
	return out, nil
}

// PayrollPayers resolves the effective M02 identity once for all groups of a payer.
func (s *Store) PayrollPayers(ctx context.Context, ids []string, day string, protect bool) (map[string]access.ScopeValue, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	s.historyCatalog.Enter()
	defer s.historyCatalog.Leave()
	u := &unit{tx: tx, instance: s.Instance, catalog: &s.historyCatalog}
	ent, err := u.Enterprise(ctx, protect)
	if err != nil {
		return nil, err
	}
	if protect {
		_, err = tx.Exec(ctx, `SELECT legal_entity_id FROM organization.legal_entity
 WHERE instance_id=$1 AND enterprise_id=$2 AND legal_entity_id=ANY($3::uuid[]) ORDER BY legal_entity_id FOR SHARE`, s.Instance, ent.ID, ids)
		if err != nil {
			return nil, err
		}
	}
	states, err := (&legalentityUnit{unit: u, enterprise: ent}).legalentityCurrent(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[string]access.ScopeValue, len(states))
	for _, state := range states {
		t := state.Timeline
		for _, r := range t.Records {
			if r.State == "active" && r.Date <= day && (r.End == "" || day < r.End) {
				result[t.ID] = access.ScopeValue{ID: t.ID, Code: t.Code, Name: r.Data.Name, Revision: r.Revision}
				break
			}
		}
	}
	return result, nil
}
