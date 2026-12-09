package postgres

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Predecessor databases can still supply their original authorization receipts
// during the upgrade. They have no HR service selections.
func (m *manager) serviceOriginalSQL(grant bool) string {
	if !m.hasServiceSelection {
		return "NULL::jsonb"
	}
	if grant {
		return "access.hr_service_selection_value(a.instance_id,a.grant_id,true)"
	}
	return "access.hr_service_selection_value(m.instance_id,m.id,false)"
}

func insertHRServiceSelection(ctx context.Context, tx pgx.Tx, instance, grant, mandate string, selection *access.HRServiceSelection) error {
	if selection == nil {
		return nil
	}
	var child access.HRServiceUnit
	if selection.Subarea != nil {
		child = *selection.Subarea
	}
	area := selection.Area
	_, err := tx.Exec(ctx, `INSERT INTO access.hr_service_selection
 (instance_id,selection_id,grant_id,mandate_id,area_id,area_revision,area_code,area_name,include_subareas,
  subarea_id,subarea_revision,subarea_code,subarea_name,area_source_version,area_record_id,subarea_source_version,subarea_record_id)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		instance, cmp.Or(grant, mandate), nullable(grant), nullable(mandate), area.ID, area.Revision, area.Code, area.Name,
		selection.IncludeSubareas, nullable(child.ID), nullable(child.Revision), nullable(child.Code), nullable(child.Name),
		area.SourceVersion, area.RecordID, nullable(child.SourceVersion), nullable(child.RecordID))
	return err
}

func hrServiceGrants(ctx context.Context, tx pgx.Tx, instance string, grants []generated.ReadGrantsRow) (map[string]*access.HRServiceSelection, error) {
	var ids []string
	for _, grant := range grants {
		if grant.ScopeKind == access.HRServiceScopeKind {
			ids = append(ids, grant.GrantID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT selection_id::text,access.hr_service_selection_value(instance_id,selection_id,true)
 FROM access.hr_service_selection WHERE instance_id=$1 AND selection_id=ANY($2::uuid[]) AND grant_id IS NOT NULL`, instance, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]*access.HRServiceSelection, len(ids))
	for rows.Next() {
		var id string
		var selection access.HRServiceSelection
		if err := rows.Scan(&id, &selection); err != nil {
			return nil, err
		}
		out[id] = &selection
	}
	return out, rows.Err()
}

func (m *manager) serviceDirectory(query access.HRServiceDirectoryQuery) ([]access.HRServiceSelection, error) {
	if m.store.HRServiceDirectory == nil {
		return nil, foundation.Fail(409, "ACCESS_HR_SERVICE_DIRECTORY_UNAVAILABLE", "HR 服务目录尚未就绪")
	}
	return m.store.HRServiceDirectory(m.ctx, query)
}

func (m *manager) resolveHRService(role access.Definition, proposed *access.HRServiceSelection, from, until *time.Time) error {
	scoped := m.versions[definitionKey{"scope", role.Scope}].TargetKind == access.HRServiceScopeKind
	if m.hasServiceSelection {
		start := m.payrollDay(from)
		var last string
		if until != nil {
			last = until.Add(-time.Nanosecond).In(foundation.Shanghai).Format(time.DateOnly)
		}
		dates := m.schedules[role.DefinitionID]
		for i, d := range dates {
			if last != "" && d.EffectiveOn > last {
				break
			}
			if d.Inactive || d.Disabled || i+1 < len(dates) && dates[i+1].EffectiveOn <= start {
				continue
			}
			if (m.versions[definitionKey{"scope", d.Scope}].TargetKind == access.HRServiceScopeKind) != scoped {
				return invalidManagement("所选期限内角色的 HR 服务范围方式有变化，请调整期限或选择其他角色")
			}
		}
	}
	if !scoped && proposed == nil {
		return nil
	}
	if !scoped || proposed == nil || !validServiceUnit(proposed.Area) ||
		proposed.Subarea != nil && (!validServiceUnit(*proposed.Subarea) || proposed.IncludeSubareas) {
		return invalidManagement("请选择 HR管理范围或HR管理子范围及适用方式")
	}
	query := access.HRServiceDirectoryQuery{Day: m.payrollDay(from), AreaID: proposed.Area.ID, Protect: true}
	if proposed.Subarea != nil {
		query.Children, query.SubareaID = true, proposed.Subarea.ID
	}
	rows, err := m.serviceDirectory(query)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if !sameServiceOriginal(row.Area, proposed.Area) || (row.Subarea == nil) != (proposed.Subarea == nil) {
			continue
		}
		if row.Subarea != nil && !sameServiceOriginal(*row.Subarea, *proposed.Subarea) {
			continue
		}
		row.IncludeSubareas = proposed.IncludeSubareas
		*proposed = row
		m.paySelectionDay, m.paySelectionUntil = m.today, until
		return nil
	}
	return foundation.Fail(409, "ACCESS_HR_SERVICE_CHANGED", "所选 HR 服务目录记录已变化，请重新选择")
}

func validServiceUnit(unit access.HRServiceUnit) bool {
	return foundation.ValidID(unit.ID) && foundation.ValidID(unit.SourceVersion) && foundation.ValidID(unit.RecordID) && foundation.ValidID(unit.Revision)
}

func sameServiceOriginal(a, b access.HRServiceUnit) bool {
	return a.ID == b.ID && a.RecordID == b.RecordID && a.Revision == b.Revision && a.SourceVersion == b.SourceVersion
}

func hrServiceLabel(scope access.HRServiceSelection) string {
	name := scope.Area.Code + " " + scope.Area.Name
	if scope.Subarea != nil {
		return name + " / " + scope.Subarea.Code + " " + scope.Subarea.Name
	}
	if scope.IncludeSubareas {
		return name + "（含HR管理子范围）"
	}
	return name + "（仅本范围）"
}

func (m *manager) hrServiceCandidates(q access.ScopeSearch, right string, terms app.PermissionTerms) (access.ScopePage, error) {
	out := access.ScopePage{Rows: []access.ScopeValue{}, Page: q.Page}
	rows, err := m.serviceDirectory(access.HRServiceDirectoryQuery{Day: m.payrollDay(q.From), Children: q.Dimension == "hr_service_subarea", Search: q.Search})
	if err != nil {
		return out, err
	}
	terms.Purpose = "hrservice"
	var matches []access.HRServiceSelection
	needle := strings.ToLower(strings.TrimSpace(q.Search))
	for _, row := range rows {
		if (q.Dimension == "hr_service_subarea") != (row.Subarea != nil) {
			continue
		}
		row.IncludeSubareas = q.Dimension == "hr_service_tree"
		label := row.Area.Code + " " + row.Area.Name
		if row.Subarea != nil {
			label += " " + row.Subarea.Code + " " + row.Subarea.Name
		}
		terms.HRService = &row
		if strings.Contains(strings.ToLower(label), needle) && m.permits(right, terms.Owner, func(c app.ManagementCeiling) bool {
			return c.Covers(terms) && (right != "delegate" || c.AllowsDelegation(q.Rights, q.MaxProxyDays))
		}) {
			matches = append(matches, row)
		}
	}
	slices.SortFunc(matches, func(a, b access.HRServiceSelection) int {
		if diff := cmp.Or(cmp.Compare(a.Area.Code, b.Area.Code), cmp.Compare(a.Area.ID, b.Area.ID)); diff != 0 || a.Subarea == nil {
			return diff
		}
		return cmp.Or(cmp.Compare(a.Subarea.Code, b.Subarea.Code), cmp.Compare(a.Subarea.ID, b.Subarea.ID))
	})
	start, end, page := window(access.ManagementQuery{Page: q.Page - 1, PageSize: 20}, len(matches))
	out.HRServices, out.Total, out.Page = matches[start:end], len(matches), page+1
	m.paySelectionDay, m.paySelectionUntil = m.today, q.Until
	return out, nil
}
