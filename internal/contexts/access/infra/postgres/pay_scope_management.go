package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func scopeValues(s *access.PayScope, dimension string) *[]access.ScopeValue {
	switch dimension {
	case "departments":
		return &s.Departments
	case "grades":
		return &s.Grades
	case "plans":
		return &s.Plans
	}
	return nil
}
func scopeIndex(rows []access.ScopeValue) map[string]access.ScopeValue {
	out := make(map[string]access.ScopeValue, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}
func (m *manager) resolvePayScope(s *access.PayScope, until *time.Time, population bool) error {
	m.protectSelection(until)
	if s == nil || len(s.Departments) == 0 {
		return invalidManagement("请选择负责的部门")
	}
	if population {
		if s.PlanMode != "none" || len(s.Plans) != 0 {
			return invalidManagement("任职查询范围只接受部门及实际职级")
		}
	} else if (s.PlanMode != "all" && s.PlanMode != "list") || (s.PlanMode == "all") != (len(s.Plans) == 0) {
		return invalidManagement("请选择准用计划清单或全部合格计划")
	}
	for _, dim := range []string{"departments", "grades", "plans"} {
		values := scopeValues(s, dim)
		if len(*values) == 0 {
			*values = []access.ScopeValue{}
			continue
		}
		rows, e := m.store.PayDirectories[dim](m.ctx, m.today, true)
		if e != nil {
			return e
		}
		available := scopeIndex(rows)
		if dim == "departments" {
			m.payDepartments = available
		}
		seen := map[string]bool{}
		for i, submitted := range *values {
			actual, ok := available[submitted.ID]
			if !ok || seen[actual.ID] || (dim != "departments" && submitted.Children) {
				return invalidManagement(map[string]string{"departments": "部门", "grades": "实际职级", "plans": "准用计划"}[dim] + "选择已变化，请重新选择")
			}
			seen[actual.ID] = true
			actual.Children = submitted.Children
			(*values)[i] = actual
		}
	}
	return nil
}

func (s *Store) ScopeCandidates(ctx context.Context, c access.Credentials, q access.ScopeSearch) (out access.ScopePage, err error) {
	// A partially built page must not reach any caller on error, including
	// a denied bulk selection or a failed final session check.
	defer func() {
		if err != nil {
			out = access.ScopePage{}
		}
	}()
	out.Rows = []access.ScopeValue{}
	payroll := slices.Contains([]string{"payers", "definitions", "groups", "selection"}, q.Dimension)
	service := slices.Contains([]string{"hr_service_area", "hr_service_tree", "hr_service_subarea"}, q.Dimension)
	statutory := app.StatutoryScope(q.Dimension) || q.StatutoryAt != ""
	pay := !payroll && !service
	if !statutory && (!foundation.ValidID(q.Subject) || !foundation.ValidID(q.Role) || pay != (q.Draft != nil) || payroll != (q.PayrollDraft != nil) || pay && scopeValues(q.Draft, q.Dimension) == nil) || q.Page < 1 || q.Page > 100000 || utf8.RuneCountInString(q.Search) > 200 {
		return out, invalidManagement("请核对角色、维度和页码")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	m, g, e := s.manager(ctx, tx, c, nil)
	if e != nil {
		return out, e
	}
	if statutory {
		return m.statutoryCandidates(q, g)
	}
	m.checking = true
	a, e := m.account(q.Subject)
	if e != nil {
		return out, e
	}
	right, owner := "assign", a.Owner
	if q.Owner != "" {
		right, owner = "delegate", q.Owner
		if a.ID == m.builtin {
			return out, managementDenied()
		}
	}
	if a.State != "active" || a.ID == m.actor || a.ID == m.protected || !m.ownerScope(right, a.Owner) || (!m.root && owner != a.Owner) {
		return out, managementDenied()
	}
	if e = m.prepare(); e != nil {
		return out, e
	}
	if q.Owner != "" {
		if e = m.directory(true); e != nil {
			return out, e
		}
		if !m.ownerAllowed(right, owner) {
			return out, managementDenied()
		}
	}
	r, e := m.issueRole(right, a.Owner, q.Role, q.Scope, q.Fields, q.ConfigID)
	if e != nil {
		return out, e
	}
	_, scope, fields := m.binding(r.ID, r.Scope, r.Fields)
	population := scope.TargetKind == "assignment_population"
	if payroll != (scope.TargetKind == "payroll_attribution") || service != (scope.TargetKind == access.HRServiceScopeKind) || (pay && !population && !app.PayDuty(r.Actions)) || !app.ValidPublication(r, scope, fields) || scope.Disabled || fields.Disabled || !m.definitionVisible(r, right) {
		return out, managementDenied()
	}
	if population && (q.ConfigID != r.ID || q.Dimension == "plans" || q.Draft.PlanMode != "none" || len(q.Draft.Plans) != 0) {
		return out, invalidManagement("请核对任职查询职责及部门范围")
	}
	now := time.Now()
	from := q.From
	if from == nil {
		from = &now
	}
	source := q.Source
	if source == "" {
		source = "duty"
	}
	if !slices.Contains([]string{"duty", "proxy"}, source) || q.Until != nil && (!from.Before(*q.Until) || !now.Before(*q.Until)) || source == "proxy" && q.Until == nil || !app.ProxyWithin(m.proxyDays, source, from, q.Until) {
		return out, invalidManagement("请核对本职或代理的起止时刻")
	}
	grant := access.ManagedGrant{Role: r.ID, Scope: r.Scope, Fields: r.Fields, Purpose: app.QueryPurpose(r.Actions), Source: source, From: from, Until: q.Until}
	terms := m.terms(grant, owner)
	if payroll || service {
		if q.ConfigID != r.ID {
			return out, changedManagement()
		}
		if service {
			out, e = m.hrServiceCandidates(q, right, terms)
		} else {
			out, e = m.payrollCandidates(q, right, terms)
		}
		if e != nil {
			return out, e
		}
		return out, m.finish(g)
	}
	terms.Partial = true
	rows, e := s.PayDirectories[q.Dimension](m.ctx, m.today, false)
	if e != nil {
		return out, e
	}
	if q.Dimension == "departments" {
		m.payDepartments = scopeIndex(rows)
	} else if !m.root && len(q.Draft.Departments) > 0 {
		departments, e := s.PayDirectories["departments"](m.ctx, m.today, false)
		if e != nil {
			return out, e
		}
		m.payDepartments = scopeIndex(departments)
	}
	terms.Departments = m.payDepartments
	allows := func(draft *access.PayScope) bool {
		terms.PayScope = draft
		return m.permits(right, owner, func(c app.ManagementCeiling) bool {
			return c.Covers(terms) && (right != "delegate" || c.AllowsDelegation(q.Rights, q.MaxProxyDays))
		})
	}
	// Count a candidate only if a single delegation covers it together with the
	// other draft choices, account owner, role fields, purpose and time window.
	all := *q.Draft
	all.PlanMode = "all"
	all.Plans = nil
	out.AllPlans = !population && allows(&all)
	units := map[string]string{}
	needle := strings.ToLower(strings.TrimSpace(q.Search))
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Code == rows[j].Code {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Code < rows[j].Code
	})
	draft := *q.Draft
	values := scopeValues(&draft, q.Dimension)
	*values = slices.Clone(*values)
	if q.Dimension == "plans" {
		draft.PlanMode = "list"
	}
	matches := []access.ScopeValue{}
	for _, v := range rows {
		*values = append(*values, v)
		ok := allows(&draft)
		if ok && q.Dimension == "departments" {
			(*values)[len(*values)-1].Children = true
			v.MayIncludeChildren = allows(&draft)
			units[v.Unit] = v.UnitName
		}
		*values = (*values)[:len(*values)-1]
		if !ok || q.Unit != "" && q.Unit != v.Unit || !strings.Contains(strings.ToLower(v.Name+" "+v.Code+" "+v.Path), needle) {
			continue
		}
		matches = append(matches, v)
	}
	for id, name := range units {
		out.Units = append(out.Units, access.Target{Kind: "bu", ID: id, Name: name})
	}
	sort.Slice(out.Units, func(i, j int) bool {
		if out.Units[i].Name == out.Units[j].Name {
			return out.Units[i].ID < out.Units[j].ID
		}
		return out.Units[i].Name < out.Units[j].Name
	})
	// Bind bulk selection to the exact authorized result the administrator saw.
	encoded, e := json.Marshal(matches)
	if e != nil {
		return out, e
	}
	digest := sha256.Sum256(encoded)
	out.Snapshot = hex.EncodeToString(digest[:])
	if q.All {
		*values = append(*values, matches...)
		if !allows(&draft) {
			return out, managementDenied()
		}
	}
	out.Total = len(matches)
	out.Page = min(q.Page, max(1, (out.Total+19)/20))
	if q.All {
		out.Rows = matches
	} else {
		start := (out.Page - 1) * 20
		out.Rows = matches[start:min(start+20, out.Total)]
	}
	m.protectSelection(q.Until)
	return out, m.finish(g)
}
