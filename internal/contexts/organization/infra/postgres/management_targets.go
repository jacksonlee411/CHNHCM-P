package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	department "chnhcm.local/chnhcm/internal/contexts/organization/domain/department"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"chnhcm.local/chnhcm/internal/platform/rulesource"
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

// X03 authorizes the directory. M02 verifies the same payroll designation and
// required bindings used for a payment, returning only the effective entity label.
func (s *Store) PayrollPayers(ctx context.Context, groups []access.PayerContext, day string, protect bool) (map[access.PayerContext]access.ScopeValue, error) {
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
	byEntity := make(map[string][]access.PayerContext)
	var ids []string
	for _, group := range groups {
		if _, seen := byEntity[group.Entity]; !seen {
			ids = append(ids, group.Entity)
		}
		if !slices.Contains(byEntity[group.Entity], group) {
			byEntity[group.Entity] = append(byEntity[group.Entity], group)
		}
	}
	if protect {
		_, err = tx.Exec(ctx, `SELECT legal_entity_id FROM organization.legal_entity
 WHERE instance_id=$1 AND enterprise_id=$2 AND legal_entity_id=ANY($3::uuid[]) ORDER BY legal_entity_id FOR SHARE`, s.Instance, ent.ID, ids)
		if err != nil {
			return nil, err
		}
	}
	lu := &legalentityUnit{unit: u, enterprise: ent}
	states, err := lu.legalentityCurrent(ctx, ids)
	if err != nil {
		return nil, err
	}
	start, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, err
	}
	span := f.Period{From: day, Until: start.AddDate(0, 0, 1).Format(time.DateOnly)}
	result := make(map[access.PayerContext]access.ScopeValue)
	for _, state := range states {
		t := state.Timeline
		pu := purposeUnit{legalentityUnit: lu, entity: state, Store: rulesource.Store[org.LegalPurpose]{SQL: purposeSQL, Tx: tx, Instance: s.Instance, Owner: t.ID}}
		for _, group := range byEntity[t.ID] {
			facts, e := pu.resolvePurposeTargets(ctx, org.PurposeCheck{Role: "payroll", Period: span, BU: group.BU, Location: group.Location}, protect, pu.activePurposeTarget)
			if e != nil {
				var fault *f.Fault
				if errors.As(e, &fault) && (fault.Status == 409 || fault.Status == 404) {
					continue
				}
				return nil, e
			}
			result[group] = access.ScopeValue{ID: t.ID, Code: t.Code, Name: facts[0].EntityName, Revision: facts[0].EntityRevision}
		}
	}
	return result, nil
}
