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

// A head lock and its projection read are separate under READ COMMITTED.
// Waiting for a writer must not leave us reading the pre-wait segment.
const payDepartmentHeads = `SELECT department_id::text, head_source_id::text
 FROM organization.department AS hp WHERE instance_id=$1`
const payDepartmentColumns = `SELECT h.department_id::text,h.head_source_id::text,h.enterprise_id::text,h.code,
 d.q_name,d.q_bu::text,coalesce(d.q_parent::text,''),d.q_record::text,d.q_revision::text,
 d.q_date::text,coalesce(d.q_end::text,''),d.q_first_date::text,d.q_state,
 (d.source_id=h.head_source_id AND d.rule=4 AND d.q_relation=r.head_source_id
  AND d.q_owner_seal=organization.q131_owner_seal(h.enterprise_id,h.code,h.first_record_id,r.head_source_id)
  AND d.q_dictionary_seal=sd.digest AND d.q_shape_seal=ss.digest AND d.q_seal=d.q_stored_seal) IS TRUE`

// The exclusion constraint in 00007 rules out two segments for the same
// day. Seek the nearest lower bound, then reject a gap or stale source.
// Keep ordered point reads for small installations too. Equality alone may
// use an unrelated per-tenant index and filter every other department.
const payDepartmentFact = payDepartmentColumns + `
 FROM (SELECT * FROM organization.department WHERE instance_id=$1 AND department_id BETWEEN $3 AND $3
       ORDER BY department_id OFFSET 0) h
 LEFT JOIN LATERAL (
   SELECT * FROM organization.department_read_segment WHERE instance_id=$1 AND object_id=h.department_id
    AND coalesce(lower(span),'-infinity'::date)<=$2::date
   ORDER BY coalesce(lower(span),'-infinity'::date) DESC LIMIT 1
 ) d ON d.span @> $2::date
 LEFT JOIN organization.department_hierarchy_relation r ON (r.instance_id,r.enterprise_id,r.department_id)=(h.instance_id,h.enterprise_id,h.department_id)
 LEFT JOIN LATERAL (
   SELECT instance_id,enterprise_id,digest FROM organization.department_dictionary
   WHERE id BETWEEN d.dictionary_id AND d.dictionary_id ORDER BY id OFFSET 0
 ) sd ON (sd.instance_id,sd.enterprise_id)=(h.instance_id,h.enterprise_id)
 LEFT JOIN LATERAL (
   SELECT instance_id,enterprise_id,digest FROM organization.department_shape
   WHERE id BETWEEN d.shape_id AND d.shape_id ORDER BY id OFFSET 0
 ) ss ON (ss.instance_id,ss.enterprise_id)=(h.instance_id,h.enterprise_id)`

// Scope catalogs need every department. Batch each current projection once,
// including shared dictionary and shape rows, without per-department queries.
// A full join gives each side a single pass (hash or merge) even on an
// unanalyzed small catalog. Only heads drive the result. Discard unmatched
// history after joining, never discard a head with missing evidence.
const payDepartmentFacts = `
 FROM (SELECT * FROM organization.department WHERE instance_id=$1) h
 FULL JOIN (SELECT * FROM organization.department_read_segment WHERE instance_id=$1 AND span @> $2::date OFFSET 0) d
   ON (d.instance_id,d.object_id)=(h.instance_id,h.department_id)
 FULL JOIN (SELECT * FROM organization.department_hierarchy_relation WHERE instance_id=$1 OFFSET 0) r
   ON (r.instance_id,r.enterprise_id,r.department_id)=(h.instance_id,h.enterprise_id,h.department_id)
 FULL JOIN (SELECT id,enterprise_id,digest FROM organization.department_dictionary WHERE instance_id=$1 OFFSET 0) sd
   ON (sd.enterprise_id,sd.id)=(h.enterprise_id,d.dictionary_id)
 FULL JOIN (SELECT id,enterprise_id,digest FROM organization.department_shape WHERE instance_id=$1 OFFSET 0) ss
   ON (ss.enterprise_id,ss.id)=(h.enterprise_id,d.shape_id)`
const payDepartmentDirectory = "SELECT * FROM (" + payDepartmentColumns + `,
 coalesce(c.business_date::text,''),coalesce(p.record_id::text,''),coalesce(p.management_mode,''),
 coalesce(p.effective_from::text,''),coalesce(p.designated_bu::text,''),
 coalesce(m.actual_bu::text,''),coalesce(m.specifying_department::text,''),
 coalesce(m.specifying_record::text,''),coalesce(m.specifying_revision::text,'')` + payDepartmentFacts + `
 FULL JOIN (SELECT * FROM organization.department_management_cutover WHERE instance_id=$1 OFFSET 0) c ON (c.instance_id,c.enterprise_id)=(h.instance_id,h.enterprise_id)
 FULL JOIN (SELECT * FROM organization.department_management_policy WHERE instance_id=$1 OFFSET 0) p ON (p.instance_id,p.department_id,p.revision_id)=(h.instance_id,h.department_id,d.q_revision)
 FULL JOIN (SELECT * FROM organization.department_management_period WHERE instance_id=$1 AND start_on<=$2::date AND (end_before IS NULL OR end_before>$2::date) OFFSET 0) m ON (m.instance_id,m.department_id)=(h.instance_id,h.department_id)
 OFFSET 0) facts WHERE facts.department_id IS NOT NULL ORDER BY facts.department_id`

var errPayDepartment = errors.New("department scope evidence unavailable")

type payDepartment struct {
	id, version, enterprise, code string
	record                        dept.Record
	source                        dept.ManagementSource
}

func readPayDepartment(row pgx.Row, day string, directory bool) (payDepartment, error) {
	var v payDepartment
	r := &v.record
	var valid bool
	var first, cutover, policyRecord, designated string
	cols := []any{&v.id, &v.version, &v.enterprise, &v.code, &r.Data.Name, &r.Data.BU, &r.Data.Parent, &r.ID, &r.Revision, &r.Date, &r.End, &first, &r.State, &valid}
	if directory {
		cols = append(cols, &cutover, &policyRecord, &r.Data.ManagementMode, &r.Data.ManagementFrom, &designated,
			&v.source.BU, &v.source.DepartmentID, &v.source.RecordID, &v.source.Revision)
	}
	if err := row.Scan(cols...); err != nil {
		return payDepartment{}, err
	}
	if !valid || first > r.Date {
		return payDepartment{}, errPayDepartment
	}
	switch r.State {
	case "not_effective":
		if day >= first {
			return payDepartment{}, errPayDepartment
		}
	case "inactive":
		if day < first {
			return payDepartment{}, errPayDepartment
		}
	case "active":
		if day < r.Date || r.End != "" && day >= r.End {
			return payDepartment{}, errPayDepartment
		}
		if !directory {
			return v, nil
		}
		if policyRecord != "" && (policyRecord != r.ID || r.Data.ManagementMode == dept.ManagementDesignated && designated != r.Data.BU) {
			return payDepartment{}, errPayDepartment
		}
		if cutover != "" && day >= cutover && (policyRecord == "" || r.Data.ManagementFrom > day) {
			return payDepartment{}, errPayDepartment
		}
		if v.source.BU == "" && policyRecord != "" && day >= r.Data.ManagementFrom {
			return payDepartment{}, errPayDepartment
		}
	default:
		return payDepartment{}, errPayDepartment
	}
	return v, nil
}

func (s *Store) PayDepartments(ctx context.Context, day string, protect bool) ([]access.ScopeValue, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("department scope needs a transaction")
	}
	var held map[string]string
	if protect {
		rows, err := tx.Query(ctx, payDepartmentHeads+" ORDER BY hp.department_id FOR SHARE", s.Instance)
		if err != nil {
			return nil, err
		}
		held = map[string]string{}
		var id, version string
		_, err = pgx.ForEachRow(rows, []any{&id, &version}, func() error { held[id] = version; return nil })
		if err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, payDepartmentDirectory, s.Instance, day)
	if err != nil {
		return nil, err
	}
	raw, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (payDepartment, error) { return readPayDepartment(row, day, true) })
	if err != nil {
		return nil, err
	}
	if protect && len(raw) != len(held) {
		return nil, errPayDepartment
	}
	var snapshot dept.Snapshot
	var deps dept.Dependencies
	names := map[string]string{}
	parents := map[string]string{}
	units := map[string]string{}
	original := map[string]dept.ManagementSource{}
	out := make([]access.ScopeValue, 0, len(raw))
	for i, v := range raw {
		if i > 0 && (v.id == raw[i-1].id || v.enterprise != raw[0].enterprise) || protect && held[v.id] != v.version {
			return nil, errPayDepartment
		}
		if v.record.State != "active" {
			if v.source.BU != "" {
				return nil, errPayDepartment
			}
			continue
		}
		r := v.record
		snapshot.Departments = append(snapshot.Departments, dept.Timeline{ID: v.id, Enterprise: v.enterprise, Source: v.version, Records: []dept.Record{r}})
		deps.Departments = append(deps.Departments, v.id)
		names[v.id], parents[v.id] = r.Data.Name, r.Data.Parent
		original[v.id] = v.source
		// The ultimate source of every inherited unit is a designated
		// ancestor in this same closed set. Do not load stale recorded units.
		if r.Data.ManagementMode != dept.ManagementInherited || day < r.Data.ManagementFrom {
			units[r.Data.BU] = ""
		}
		out = append(out, access.ScopeValue{ID: v.id, Code: v.code, Name: r.Data.Name,
			Reference: &access.DepartmentTarget{DepartmentID: v.id, EnterpriseID: v.enterprise, ScopeFact: access.ScopeFact{
				BusinessDate: day, Mode: "current_record", CurrentSourceVersion: v.version, RecordID: r.ID, Revision: r.Revision,
			}},
		})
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
		snapshot.BusinessUnits = append(snapshot.BusinessUnits, b)
	}
	// The same M02 kernel used by publication verifies the parent forest,
	// designated ancestors, inheritance, and the actual unit's effectivity.
	actual, err := dept.ManagementOn(ctx, snapshot.ReadIndexed(), deps, day)
	if err != nil {
		return nil, err
	}
	for i := range out {
		v := &out[i]
		chosen := actual[v.ID]
		if chosen.BU == "" || original[v.ID].BU != "" && original[v.ID] != chosen {
			return nil, errPayDepartment
		}
		r := dept.BUAt(bus[chosen.BU].Records, day)
		if r == nil || r.Name == "" {
			return nil, errPayDepartment
		}
		v.Unit, v.UnitName = chosen.BU, r.Name
		v.Reference.ScopeFact.ManagementBUID = chosen.BU
		parts := []string{v.Name}
		for id := parents[v.ID]; id != ""; id = parents[id] {
			v.Ancestors = append(v.Ancestors, id)
			parts = append(parts, names[id])
		}
		parts = append(parts, v.UnitName)
		slices.Reverse(parts)
		v.Path = strings.Join(parts, " / ")
	}
	return out, nil
}

// Administrative authorization uses only the parent edge. Management-unit
// periods and names are relevant to the directory, not to this decision.
func (s *Store) PayDepartmentLineage(ctx context.Context, id, day string) ([]string, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, errors.New("department lineage needs a transaction")
	}
	if id == "" {
		return nil, errPayDepartment
	}
	const head = payDepartmentHeads + " AND department_id BETWEEN $2 AND $2 ORDER BY hp.department_id FOR SHARE"

	var path []string
	seen := map[string]bool{}
	var enterprise string
	for id != "" {
		if seen[id] {
			return nil, errPayDepartment
		}
		seen[id] = true
		var locked, version string
		if err := tx.QueryRow(ctx, head, s.Instance, id).Scan(&locked, &version); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, payDepartmentFact, s.Instance, day, id)
		if err != nil {
			return nil, err
		}
		v, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (payDepartment, error) { return readPayDepartment(row, day, false) })
		if err != nil {
			return nil, err
		}
		if locked != id || v.id != id || version != v.version || v.record.State != "active" || enterprise != "" && enterprise != v.enterprise {
			return nil, errPayDepartment
		}
		enterprise = v.enterprise
		path = append(path, id)
		id = v.record.Data.Parent
	}
	return path, nil
}
