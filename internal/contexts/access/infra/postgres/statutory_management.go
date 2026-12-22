package postgres

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func statutoryDay(day string) foundation.Period {
	p := foundation.Period{From: day}
	if day != "9999-12-31" {
		d, _ := time.Parse(time.DateOnly, day)
		p.Until = d.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	return p
}

func (m *manager) statutoryDirectory(kind string, ids []string, day string) ([]access.Target, error) {
	base := app.StatutoryBase(kind)
	if !m.root || base == "" || !foundation.ValidDate(day) {
		return nil, managementDenied()
	}
	if m.store.StatutoryTargets == nil || ids != nil && len(ids) == 0 {
		return nil, nil
	}
	rows, e := m.store.StatutoryTargets(m.ctx, base, ids, statutoryDay(day))
	if e != nil {
		return nil, e
	}
	var out []access.Target
	seen := map[string]bool{}
	for _, t := range rows {
		if t.Kind != base || !foundation.ValidID(t.ID) || ids != nil && !slices.Contains(ids, t.ID) || strings.TrimSpace(t.Name) == "" || seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		out = append(out, access.Target{Kind: kind, ID: t.ID, Code: t.Code, Name: t.Name})
	}
	return out, nil
}

func (m *manager) statutoryCandidates(q access.ScopeSearch, g access.Guard) (access.ScopePage, error) {
	page := access.ScopePage{Rows: []access.ScopeValue{}}
	if !m.root {
		return page, managementDenied()
	}
	want := access.ScopeSearch{StatutoryAt: q.StatutoryAt, Dimension: q.Dimension, Search: q.Search, Page: q.Page}
	if !reflect.DeepEqual(want, q) || app.StatutoryBase(q.Dimension) != q.Dimension || !foundation.ValidDate(string(q.StatutoryAt)) {
		return page, invalidManagement("请核对税费范围和业务日期")
	}
	targets, e := m.statutoryDirectory(q.Dimension, nil, string(q.StatutoryAt))
	if e != nil {
		return page, e
	}
	needle := strings.ToLower(strings.TrimSpace(q.Search))
	rows := []access.ScopeValue{}
	for _, t := range targets {
		if strings.Contains(strings.ToLower(t.Code+" "+t.Name), needle) {
			rows = append(rows, access.ScopeValue{ID: t.ID, Name: t.Name, Code: t.Code})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Code == rows[j].Code {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Code < rows[j].Code
	})
	data, e := json.Marshal(rows)
	if e != nil {
		return page, e
	}
	sum := sha256.Sum256(data)
	page.Snapshot = hex.EncodeToString(sum[:])
	page.Total = len(rows)
	page.Page = min(q.Page, max(1, (len(rows)+19)/20))
	start := (page.Page - 1) * 20
	page.Rows = rows[start:min(start+20, len(rows))]
	return page, m.finish(g)
}

func (m *manager) checkStatutoryScope(d access.Definition) error {
	if !m.root {
		return managementDenied()
	}
	if !foundation.ValidID(d.TargetID) || !foundation.ValidDate(string(d.StatutoryAt)) || app.StatutoryPerson(d.TargetKind) != (d.StatutoryPersonID != "") || d.StatutoryPersonID != "" && !foundation.ValidID(string(d.StatutoryPersonID)) {
		return invalidManagement("请核对业务日期、税费目标和适用人员")
	}
	if d.StatutoryPersonID != "" {
		ok, e := m.actualGrantPerson(string(d.StatutoryPersonID))
		if e != nil {
			return e
		}
		if !ok {
			return managementDenied()
		}
	}
	targets, e := m.statutoryDirectory(d.TargetKind, []string{d.TargetID}, string(d.StatutoryAt))
	if e != nil {
		return e
	}
	if len(targets) != 1 {
		return managementDenied()
	}
	return nil
}

func (m *manager) loadStatutoryScopes() error {
	if !m.root {
		return nil
	}
	var ids []string
	for k, d := range m.versions {
		if d.Kind == "scope" && app.StatutoryScope(d.TargetKind) {
			if d.TargetID == d.ID {
				ids = append(ids, d.ID)
			}
			d.TargetID = ""
			m.versions[k] = d
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, e := m.tx.Query(m.ctx, `SELECT version_id,CASE WHEN kind='scope' THEN target_kind ELSE '' END,target_id,to_char(business_at,'YYYY-MM-DD'),coalesce(person_id::text,'')
 FROM access.statutory_scope WHERE instance_id=$1 AND version_id=ANY($2::uuid[])`, m.instance, ids)
	if e != nil {
		return e
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var id, kind, target, day, person string
		if e = rows.Scan(&id, &kind, &target, &day, &person); e != nil {
			return e
		}
		if seen[id] {
			return errDuplicateStatutoryScope
		}
		seen[id] = true
		key := definitionKey{"scope", id}
		d := m.versions[key]
		if d.TargetKind == kind && app.StatutoryPerson(kind) == (person != "") {
			d.TargetID = target
			d.StatutoryAt = access.OptionalText(day)
			d.StatutoryPersonID = access.OptionalText(person)
			m.versions[key] = d
		}
	}
	return rows.Err()
}

// Resolve historical names only on a management read. Revocation and receipt
// replay never depend on the availability of today's business directory.
func (m *manager) statutoryLabels() ([]access.Target, error) {
	if !m.root || !m.showStatutoryLabels {
		return nil, nil
	}
	type lookup struct{ kind, day string }
	groups := map[lookup][]string{}
	for _, d := range m.versions {
		if d.Kind == "scope" && app.StatutoryScope(d.TargetKind) && d.TargetID != "" {
			k := lookup{d.TargetKind, string(d.StatutoryAt)}
			if !slices.Contains(groups[k], d.TargetID) {
				groups[k] = append(groups[k], d.TargetID)
			}
		}
	}
	// Key the display directory by the immutable scope version. The real
	// business ID stays on Definition.TargetID for the editor and commands.
	names := map[lookup]map[string]access.Target{}
	// Keep the same order across views while the directories protect
	// their sources through commit, including different effective dates.
	keys := slices.SortedFunc(maps.Keys(groups), func(a, b lookup) int {
		if a.kind != b.kind {
			return strings.Compare(a.kind, b.kind)
		}
		return strings.Compare(a.day, b.day)
	})
	for _, k := range keys {
		rows, e := m.statutoryDirectory(k.kind, groups[k], k.day)
		if e != nil {
			return nil, e
		}
		names[k] = map[string]access.Target{}
		for _, t := range rows {
			names[k][t.ID] = t
		}
	}
	var out []access.Target
	for _, d := range m.versions {
		if t, ok := names[lookup{d.TargetKind, string(d.StatutoryAt)}][d.TargetID]; ok && d.Kind == "scope" {
			t.ID = d.ID
			out = append(out, t)
		}
	}
	return out, nil
}
