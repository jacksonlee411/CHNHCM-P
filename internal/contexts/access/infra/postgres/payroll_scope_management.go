package postgres

import (
	"cmp"
	"slices"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (m *manager) payrollDay(from *time.Time) string {
	if from == nil {
		return m.today
	}
	return from.In(foundation.Shanghai).Format(time.DateOnly)
}

func (m *manager) validatePayrollScope(scope string, proposed *access.PayrollScope, from, until *time.Time) error {
	scoped := m.versions[definitionKey{"scope", scope}].TargetKind == "payroll_attribution"
	if !scoped && proposed == nil {
		return nil
	}
	if !scoped || proposed == nil || len(proposed.Groups) == 0 {
		return invalidManagement("请选择薪资责任主体、工资定义及工资组")
	}
	day := m.payrollDay(from)
	rows, e := m.store.PayrollDirectory(m.ctx, day, proposed.Payer.ID, true)
	if e != nil {
		return e
	}
	choices := map[string]access.PayrollChoice{}
	for _, r := range rows {
		if r.Payer.ID == proposed.Payer.ID && r.Definition.ID == proposed.Definition.ID {
			choices[r.Group.ID] = r
		}
	}
	for i, g := range proposed.Groups {
		r, ok := choices[g.ID]
		if !ok || !sameSelection(g, r.Group) || !sameSelection(proposed.Definition, r.Definition) || !sameSelection(proposed.Payer, r.Payer) {
			return invalidManagement("所选工资组或工资定义在起授日已变化，请重新选择")
		}
		delete(choices, g.ID)
		proposed.Groups[i] = r.Group
		proposed.Payer, proposed.Definition = r.Payer, r.Definition
	}
	m.paySelectionDay, m.paySelectionUntil = m.today, until
	return nil
}

func sameSelection(selected, available access.ScopeValue) bool {
	return selected.ID == available.ID && (selected.Revision == "" || selected.Revision == available.Revision)
}

func (m *manager) payrollCandidates(q access.ScopeSearch, right string, terms app.PermissionTerms) (access.ScopePage, error) {
	out := access.ScopePage{Page: q.Page, Rows: []access.ScopeValue{}}
	draft := q.PayrollDraft
	if draft == nil || q.All {
		return out, invalidManagement("请核对计薪归属选择")
	}
	payer := draft.Payer.ID
	if q.Dimension == "payers" {
		payer = ""
	}
	rows, e := m.store.PayrollDirectory(m.ctx, m.payrollDay(q.From), payer, false)
	if e != nil {
		return out, e
	}
	terms.Purpose = "payroll"
	allows := func(scope *access.PayrollScope) bool {
		terms.Attribution = scope
		return m.permits(right, terms.Owner, func(c app.ManagementCeiling) bool {
			return c.Covers(terms) && (right != "delegate" || c.AllowsDelegation(q.Rights, q.MaxProxyDays))
		})
	}
	if q.Dimension == "selection" {
		for _, group := range draft.Groups {
			valid := slices.ContainsFunc(rows, func(r access.PayrollChoice) bool {
				return sameSelection(draft.Payer, r.Payer) && sameSelection(draft.Definition, r.Definition) && sameSelection(group, r.Group) && allows(&access.PayrollScope{Payer: r.Payer, Definition: r.Definition, Groups: []access.ScopeValue{r.Group}})
			})
			if !valid {
				out.InvalidSelections = append(out.InvalidSelections, group.ID)
			}
		}
		if !allows(draft) {
			out.SelectionIssue = "一份有效管理委派须覆盖全部已选工资组"
		}
		m.paySelectionDay, m.paySelectionUntil = m.today, q.Until
		return out, nil
	}
	choices := map[string]access.ScopeValue{}
	for _, r := range rows {
		var choice access.ScopeValue
		groups := []access.ScopeValue{r.Group}
		switch q.Dimension {
		case "payers":
			choice = r.Payer
		case "definitions":
			if draft.Payer.ID != r.Payer.ID {
				continue
			}
			choice = r.Definition
		case "groups":
			if draft.Payer.ID != r.Payer.ID || draft.Definition.ID != r.Definition.ID {
				continue
			}
			choice = r.Group
			groups = append(groups, draft.Groups...)
		default:
			return out, invalidManagement("请选择计薪归属维度")
		}
		proposed := &access.PayrollScope{Payer: r.Payer, Definition: r.Definition, Groups: groups}
		if allows(proposed) && strings.Contains(strings.ToLower(choice.Code+" "+choice.Name), strings.ToLower(strings.TrimSpace(q.Search))) {
			choices[choice.ID] = choice
		}
	}
	matches := make([]access.ScopeValue, 0, len(choices))
	for _, v := range choices {
		matches = append(matches, v)
	}
	slices.SortFunc(matches, func(a, b access.ScopeValue) int {
		return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	out.Total = len(matches)
	start, end, page := window(access.ManagementQuery{Page: q.Page - 1, PageSize: 20}, out.Total)
	out.Page, out.Rows = page+1, matches[start:end]
	m.paySelectionDay, m.paySelectionUntil = m.today, q.Until
	return out, nil
}
