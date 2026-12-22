package postgres

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func window(q access.ManagementQuery, total int) (int, int, int) {
	size := q.PageSize
	if size != 50 && size != 100 {
		size = 20
	}
	page := min(max(0, q.Page), max(total-1, 0)/size)
	return page * size, min((page+1)*size, total), page
}

// The caller supplies only events visible on the selected account, version or grant.
func pageManagementEvents(q access.ManagementQuery, events []access.ManagementEvent, v *access.ManagementView) error {
	value := strings.TrimSpace(q.Search)
	switch q.LogField {
	case "":
	case "actor":
		needle := strings.ToLower(value)
		events = slices.DeleteFunc(events, func(e access.ManagementEvent) bool { return !strings.Contains(strings.ToLower(e.Actor), needle) })
	case "action":
		events = slices.DeleteFunc(events, func(e access.ManagementEvent) bool { return e.Operation != value })
	case "recordedAt":
		if !foundation.ValidDate(value) {
			return invalidManagement("请输入有效的记录日期")
		}
		events = slices.DeleteFunc(events, func(e access.ManagementEvent) bool {
			return e.At.In(foundation.Shanghai).Format(time.DateOnly) != value
		})
	default:
		return invalidManagement("请选择有效的日志筛选列")
	}
	start, end, page := window(q, len(events))
	v.Total, v.Page, v.Events = len(events), page, events[start:end]
	return nil
}

func (m *manager) mandateState(d access.Mandate, now time.Time) string {
	r, s, f := m.binding(d.Limit.Role, d.Limit.Scope, d.Limit.Fields)
	switch {
	case d.Revoked:
		return "revoked"
	case d.Limit.Until != nil && !now.Before(*d.Limit.Until):
		return "expired"
	case r.Disabled || r.Inactive || m.roleUnavailable(r, now.In(foundation.Shanghai).Format(time.DateOnly)) || s.Disabled || f.Disabled:
		return "disabled"
	default:
		return "active"
	}
}

// Count only this page's account IDs and evaluate each complete grant with the same ceiling as the detail.
func (m *manager) countVisibleGrants(accounts []access.ManagedAccount) error {
	byID := make(map[string]*access.ManagedAccount)
	ids := []string{}
	for i := range accounts {
		a := &accounts[i]
		if m.ownerScope("assign", a.Owner) {
			a.ActiveGrants = new(int)
			byID[a.ID] = a
			ids = append(ids, a.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	grants, err := m.grantRows(ids, "", "")
	if err != nil {
		return err
	}
	for _, g := range grants {
		a := byID[g.Subject]
		if g.Denied || (g.State != "active" && g.State != "future") || !m.allowedTerm("assign", m.terms(g, a.Owner)) {
			continue
		}
		// Only a visible grant can change this count at its next boundary.
		m.protectGrantState(g)
		if g.State == "active" {
			*a.ActiveGrants += 1
		}
	}
	return nil
}

func (m *manager) targetLabel(id string) string {
	for _, t := range m.targets {
		if t.ID == id && !app.StatutoryScope(t.Kind) && t.Kind != "assignment_population" && t.Kind != "payroll_attribution" && t.Kind != access.HRServiceScopeKind {
			m.useTarget(t.Kind, t.ID)
			return strings.TrimSpace(strings.TrimSpace(t.Code) + " " + t.Name)
		}
	}
	if id != "" {
		return "原范围 " + id
	}
	return "原范围未登记"
}
func (m *manager) scopeLabel(s access.Definition) string {
	if kind := app.StatutoryBase(s.TargetKind); kind != "" {
		const unavailable = "原税费范围当前不可用"
		if !m.root || s.TargetID == "" {
			return unavailable
		}
		target, person := "", ""
		for _, t := range m.targets {
			if t.Kind == s.TargetKind && t.ID == s.ID {
				target = strings.TrimSpace(t.Code + " " + t.Name)
			}
			if t.Kind == "person" && t.ID == string(s.StatutoryPersonID) {
				m.useTarget(t.Kind, t.ID)
				person = strings.TrimSpace(t.Code + " " + t.Name)
			}
		}
		if target == "" {
			return unavailable
		}
		label := map[string]string{"tax_principal": "扣缴配置主体", "contribution_principal": "参缴配置主体", "tax_withholding": "扣缴范围", "contribution_account": "参缴账户"}[kind]
		parts := []string{label, target}
		if app.StatutoryPerson(s.TargetKind) {
			if person == "" {
				return unavailable
			}
			parts = append(parts, "指定人员", person)
		} else if strings.HasSuffix(s.TargetKind, "_all") {
			parts = append(parts, "范围内全部人员")
		}
		return strings.Join(append(parts, string(s.StatutoryAt)), " · ")
	}
	if s.TargetKind == "person" && !m.hasTarget("person", s.TargetID) {
		return "原人员范围当前不可用"
	}
	if employmentTriple(s.TargetKind) {
		for _, t := range m.targets {
			if t.Kind == s.TargetKind && t.ID == s.TargetID {
				m.useTarget(t.Kind, t.ID)
				return t.Name
			}
		}
		if s.TargetKind == access.AdditionalJobScope {
			return "原兼岗范围当前不可用"
		}
		return "原首聘范围当前不可用"
	}
	if s.TargetKind == access.HRServiceScopeKind {
		return "按 HR 服务范围"
	}
	if s.TargetKind == "payroll_attribution" {
		return "按计薪归属"
	}
	if s.TargetKind == "assignment_population" {
		return "按部门匹配任职"
	}
	if access.IsFixedSourceScope(s.TargetKind) {
		for _, t := range m.targets {
			if t.Kind == s.TargetKind && t.ID == s.TargetID {
				m.useTarget(t.Kind, t.ID)
				return strings.TrimSpace(t.Code + " " + t.Name)
			}
		}
		return "原范围 " + s.TargetID
	}
	return m.targetLabel(s.TargetID)
}
func (m *manager) bindingLabel(role, scope, fields string) string {
	r, s, f := m.binding(role, scope, fields)
	return fmt.Sprintf("%s / %s（%s） / %s", r.Name, s.Name, m.scopeLabel(s), f.Name)
}
func grantSource(source string) string {
	switch source {
	case "duty":
		return "本职"
	case "proxy":
		return "限期代理"
	case "migration":
		return "存量迁入"
	case "development":
		return "开发样本"
	}
	return source
}
func period(from, until *time.Time) string {
	format := func(t *time.Time, fallback string) string {
		if t == nil {
			return fallback
		}
		return t.In(time.FixedZone("北京时间", 8*60*60)).Format("2006-01-02 15:04:05")
	}
	return format(from, "原始起点未登记") + " 至 " + format(until, "长期")
}

// Render only the choices retained on this visible grant or mandate.
// Equal counts alone cannot identify which employees or groups are affected.
func selectedScopeLabel(pay *access.PayScope, payroll *access.PayrollScope) string {
	values := func(rows ...access.ScopeValue) string {
		names := make([]string, 0, len(rows))
		for _, row := range rows {
			name := strings.TrimSpace(row.Code + " " + row.Name)
			if row.Path != "" {
				name = strings.TrimSpace(row.Code + " " + row.Path)
			}
			if row.Path == "" && row.UnitName != "" {
				name = row.UnitName + " / " + name
			}
			if row.Children {
				name += "（含下级）"
			}
			names = append(names, name)
		}
		return strings.Join(names, "、")
	}
	if payroll != nil {
		return " · 薪资责任主体 " + values(payroll.Payer) + " · 工资定义 " + values(payroll.Definition) + " · 薪资组 " + values(payroll.Groups...)
	}
	if pay == nil {
		return ""
	}
	label := " · 部门 " + values(pay.Departments...)
	if len(pay.Grades) > 0 {
		label += " · 实际职级 " + values(pay.Grades...)
	} else {
		label += " · 不限实际职级"
	}
	switch pay.PlanMode {
	case "list":
		label += " · 薪酬计划 " + values(pay.Plans...)
	case "all":
		label += " · 全部合格计划"
	}
	return label
}

func (m *manager) grantLabel(g access.ManagedGrant) string {
	label := m.bindingLabel(g.Role, g.Scope, g.Fields)
	if g.HRService != nil {
		label += " · " + hrServiceLabel(*g.HRService)
	}
	label += selectedScopeLabel(g.PayScope, g.Attribution)
	if g.Denied {
		label = "显式拒绝 · " + label
	}
	if g.TargetLabel != "" {
		label += " · " + g.TargetLabel
	}
	return label + " · " + grantSource(g.Source) + " · " + period(g.From, g.Until)
}

func (m *manager) grantMatches(g access.ManagedGrant, search string) bool {
	needle := strings.ToLower(search)
	if strings.Contains(strings.ToLower(m.grantLabel(g)+" "+g.ID), needle) {
		return true
	}
	if g.PayScope != nil {
		for _, group := range [][]access.ScopeValue{g.PayScope.Departments, g.PayScope.Grades, g.PayScope.Plans} {
			for _, v := range group {
				if strings.Contains(strings.ToLower(v.Name+" "+v.Code+" "+v.Path), needle) {
					return true
				}
			}
		}
	}
	return false
}

func (m *manager) mandateLabel(l access.ManagementLimit) string {
	names := map[string]string{"account": "账号管理", "credential": "凭据重置", "role": "角色管理", "policy": "策略管理", "assign": "业务授权", "delegate": "管理职责委派"}
	rights := make([]string, 0, len(l.Rights))
	for _, r := range l.Rights {
		rights = append(rights, names[r])
	}
	days := "无限制"
	if l.MaxProxyDays > 0 {
		days = fmt.Sprintf("%d 天", l.MaxProxyDays)
	}
	until := "长期"
	if l.Until != nil {
		until = l.Until.In(time.FixedZone("北京时间", 8*60*60)).Format("2006-01-02 15:04:05")
	}
	scope := m.bindingLabel(l.Role, l.Scope, l.Fields) + selectedScopeLabel(l.PayScope, l.Attribution)
	if l.HRService != nil {
		scope += " · " + hrServiceLabel(*l.HRService)
	}
	return strings.Join(rights, "、") + " · " + m.targetLabel(l.Owner) + " · " + scope + " · 代理期限上限 " + days + " · 职责到期 " + until
}

func (m *manager) grantWorkspace(q access.ManagementQuery, a access.ManagedAccount, v *access.ManagementView) error {
	canAssign, canDelegate := m.ownerScope("assign", a.Owner), m.ownerScope("delegate", a.Owner)
	if q.Choices && canAssign {
		v.ProxyDays = m.proxyDays
		if !m.root {
			maxDays := 0
			for _, c := range m.caps {
				if c.Owner == a.Owner && slices.Contains(c.Rights, "assign") {
					if c.MaxProxyDays == 0 {
						maxDays = 0
						break
					}
					maxDays = max(maxDays, c.MaxProxyDays)
				}
			}
			if maxDays > 0 && (v.ProxyDays == 0 || maxDays < v.ProxyDays) {
				v.ProxyDays = maxDays
			}
		}
	}
	if canAssign {
		v.Panels = append(v.Panels, "grants")
		if m.root {
			v.Panels = append(v.Panels, "diagnosis")
		}
	}
	if canDelegate {
		v.Panels = append(v.Panels, "mandates")
	}
	v.Panels = append(v.Panels, "events")
	v.Panel = q.Panel
	if v.Panel == "" {
		v.Panel = v.Panels[0]
	}
	if !slices.Contains(v.Panels, v.Panel) {
		return managementDenied()
	}
	if v.Panel == "diagnosis" {
		return m.inquire(q, a, v)
	}
	if !q.Choices {
		v.Versions = nil
	}
	needed := map[definitionKey]bool{}
	addBinding := func(r, s, f string) {
		needed[definitionKey{"role", r}] = true
		needed[definitionKey{"scope", s}] = true
		needed[definitionKey{"fields", f}] = true
	}
	displayRole := func(configID, state string) (string, string) {
		role := m.versions[definitionKey{"role", configID}]
		// The first configuration shares its ID with the role identity. Keep
		// each visible row's resolved configuration apart from today's choices.
		if !slices.ContainsFunc(v.RoleRecords, func(d access.Definition) bool { return d.ID == configID }) {
			v.RoleRecords = append(v.RoleRecords, role)
		}
		if _, managed := m.schedules[role.DefinitionID]; managed && state != "revoked" && state != "expired" {
			return role.DefinitionID, configID
		}
		return configID, configID
	}
	grants := []access.ManagedGrant{}
	mandates := []access.Mandate{}
	if canAssign && v.Panel != "mandates" {
		all, err := m.grants(a.ID, "", "")
		if err != nil {
			return err
		}
		for _, g := range all {
			if !m.allowedTerm("assign", m.terms(g, a.Owner)) {
				continue
			}
			m.protectGrantState(g)
			if q.Filters {
				addBinding(g.Role, g.Scope, g.Fields)
				continue
			}
			if v.Panel == "grants" {
				if q.Source != "" && q.Source != g.Source || q.State != "" && q.State != g.State || q.Version != "" && q.Version != g.Role && q.Version != m.versions[definitionKey{"role", g.Role}].DefinitionID && q.Version != g.Scope && q.Version != g.Fields {
					continue
				}
				if err := m.describeQueryTarget(&g); err != nil {
					return err
				}
				if q.Search != "" && !m.grantMatches(g, q.Search) {
					continue
				}
			}
			grants = append(grants, g)
		}
	}
	if q.Filters {
		// Filters select a whole role, while scope and field policies select one version.
		// Label each role with the latest configuration among the caller's visible rows.
		options := map[definitionKey]access.Definition{}
		for k := range needed {
			d := m.versions[k]
			if d.Kind == "role" && d.DefinitionID != "" {
				k.id = d.DefinitionID
			}
			if previous, found := options[k]; !found || previous.Number < d.Number {
				options[k] = access.Definition{ID: k.id, Kind: d.Kind, Number: d.Number, Name: d.Name}
			}
		}
		for _, option := range options {
			v.Versions = append(v.Versions, option)
		}
		v.Owners, v.Targets, v.Actions = nil, nil, nil
		return nil
	}
	if canDelegate && v.Panel != "grants" {
		all, err := m.mandates(a.ID)
		if err != nil {
			return err
		}
		for _, d := range all {
			if m.canDelegate(d.Limit, a.Owner) {
				if d.State == "active" || d.State == "disabled" {
					m.protectSelection(d.Limit.Until)
				}
				d.CanRevoke = !d.Revoked && slices.Contains(v.Accounts[0].Options, "delegate")
				mandates = append(mandates, d)
			}
		}
	}
	switch v.Panel {
	case "events":
		events, err := m.events(q, access.ManagementView{Grants: grants, Mandates: mandates})
		if err != nil {
			return err
		}
		if q.Record != "" {
			events = slices.DeleteFunc(events, func(e access.ManagementEvent) bool { return e.Target != q.Record })
		}
		if err := pageManagementEvents(q, events, v); err != nil {
			return err
		}
		if err := m.describeEvents(v.Events, grants, mandates, a.Owner); err != nil {
			return err
		}
	case "mandates":
		q = locate(q, mandates, func(d access.Mandate) string { return d.ID })
		start, end, page := window(q, len(mandates))
		v.Total, v.Page, v.Mandates = len(mandates), page, mandates[start:end]
		for i := range v.Mandates {
			d := &v.Mandates[i]
			l := &d.Limit
			addBinding(l.Role, l.Scope, l.Fields)
			l.Role, l.ConfigID = displayRole(l.Role, d.State)
		}
	case "grants":
		labels := map[string]int{}
		for _, g := range grants {
			labels[m.grantLabel(g)+g.State]++
		}
		for i := range grants {
			g := &grants[i]
			g.Distinguish = labels[m.grantLabel(*g)+g.State] > 1
		}
		rank := map[string]int{"active": 0, "future": 1, "expired": 2, "revoked": 3, "disabled": 4}
		sort.SliceStable(grants, func(i, j int) bool { return rank[grants[i].State] < rank[grants[j].State] })
		q = locate(q, grants, func(g access.ManagedGrant) string { return g.ID })
		start, end, page := window(q, len(grants))
		v.Total, v.Page, v.Grants = len(grants), page, grants[start:end]
		for i := range v.Grants {
			g := &v.Grants[i]
			g.Actions, g.ActionNames = m.grantActions(*g)
			if q.Record == g.ID {
				g.Explanation = app.GrantExplanation(a.State, *g)
				if err := m.diagnose(a, g); err != nil {
					return err
				}
			}
			addBinding(g.Role, g.Scope, g.Fields)
			g.Role, g.ConfigID = displayRole(g.Role, g.State)
			if slices.Contains(v.Accounts[0].Options, "assign") && g.State != "expired" && g.State != "revoked" {
				g.CanRevoke = true
			}
		}
	}
	for k := range needed {
		if !slices.ContainsFunc(v.Versions, func(d access.Definition) bool { return d.ID == k.id && d.Kind == k.kind }) {
			d := m.versions[k]
			if d.Kind == "role" && m.roleRepresentative(d.DefinitionID).ID == d.ID {
				d.ConfigID, d.ID = d.ID, d.DefinitionID
			}
			if !slices.ContainsFunc(v.Versions, func(v access.Definition) bool { return v.Kind == d.Kind && v.ID == d.ID }) {
				v.Versions = append(v.Versions, d)
			}
		}
	}
	if !q.Choices {
		used := map[string]bool{}
		for _, d := range v.Versions {
			if app.StatutoryScope(d.TargetKind) {
				used[d.ID] = true
				if d.StatutoryPersonID != "" {
					used[string(d.StatutoryPersonID)] = true
				}
				continue
			}
			if d.TargetID != "" {
				used[d.TargetID] = true
			}
		}
		for _, d := range v.Mandates {
			used[d.Limit.Owner] = true
		}
		v.Targets = slices.DeleteFunc(v.Targets, func(t access.Target) bool { return !used[t.ID] })
		v.Owners = slices.DeleteFunc(v.Owners, func(t access.Target) bool { return t.ID != a.Owner && !used[t.ID] })
	}
	return nil
}
func locate[T any](q access.ManagementQuery, rows []T, id func(T) string) access.ManagementQuery {
	if q.Record != "" {
		if index := slices.IndexFunc(rows, func(r T) bool { return id(r) == q.Record }); index >= 0 {
			size := q.PageSize
			if size != 50 && size != 100 {
				size = 20
			}
			q.Page = index / size
		}
	}
	return q
}
