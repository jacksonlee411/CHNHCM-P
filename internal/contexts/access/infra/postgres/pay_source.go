package postgres

import (
	"slices"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (g *guard) paySourceDecision(in access.Intent) access.Decision {
	kind, verb, _ := strings.Cut(in.Action, ".")
	entry := in.Kind == "pay-source-entry"
	if !access.IsPaySourceKind(kind) || !foundation.ValidID(in.EnterpriseID) ||
		in.Attribution != nil || in.HRService != nil || in.HRServiceObject != nil || in.UnregisteredService != nil ||
		in.DepartmentTarget != nil || in.AffectedScope != nil || in.BUID != "" || in.ReportDay != "" ||
		in.PayrollAssignment != "" || in.PayrollGroup != "" || in.PositionID != "" || len(in.Fields) != 0 || len(in.Requirements) != 0 {
		return access.Decision{}
	}
	if entry {
		if in.PaySource != nil || verb != "read" || !in.PermissionOnly {
			return access.Decision{}
		}
	} else if in.Kind != "pay-source" || (verb != "read" && verb != "history.read") ||
		in.PaySource == nil || !in.PaySource.Valid(g.p.InstanceID) || in.PaySource.Kind != kind || in.PaySource.EnterpriseID != in.EnterpriseID {
		return access.Decision{}
	}
	var fields, historyFields []string
	for _, grant := range g.grants {
		if grant.Action != kind+".read" && (verb != "history.read" || grant.Action != in.Action) || len(grant.ReadFields) == 0 {
			continue
		}
		enterprise := grant.ScopeKind == "enterprise" && grant.ScopeID == in.EnterpriseID
		object := grant.ScopeKind == kind && g.sourceEnterprise == in.EnterpriseID && (entry || grant.ScopeID == in.PaySource.ObjectID)
		if enterprise || object {
			if entry {
				return access.Decision{Allowed: true}
			}
			if grant.Action == kind+".read" {
				fields = append(fields, grant.ReadFields...)
			} else {
				historyFields = append(historyFields, grant.ReadFields...)
			}
		}
	}
	// Remember only fields actually disclosed in a historical projection.
	if verb == "history.read" {
		fields = slices.DeleteFunc(fields, func(field string) bool { return !slices.Contains(historyFields, field) })
	}
	// Follow the existing staffing field projection for retired field names.
	fields = slices.DeleteFunc(fields, func(f string) bool { return f == "englishName" || f == "nameEn" })
	slices.Sort(fields)
	return access.Decision{Allowed: len(fields) > 0, ReadFields: slices.Compact(fields)}
}

func sameSourceDuty(a, b access.Definition, actions, otherActions []string) bool {
	if slices.ContainsFunc(actions, access.IsBonusApplicationAction) || slices.ContainsFunc(otherActions, access.IsBonusApplicationAction) {
		return a.TargetKind == "enterprise" && b.TargetKind == "enterprise" && a.TargetID != "" && a.TargetID == b.TargetID &&
			len(actions) == 1 && slices.Equal(actions, otherActions)
	}
	if a.TargetKind == access.AdditionalJobScope || b.TargetKind == access.AdditionalJobScope {
		return a.TargetKind == b.TargetKind && a.ID != "" && a.ID == b.ID && a.TargetID == a.ID && b.TargetID == b.ID && slices.Equal(actions, otherActions)
	}
	if app.StatutoryScope(a.TargetKind) || app.StatutoryScope(b.TargetKind) || slices.ContainsFunc(actions, app.IsRegularDuty) || slices.ContainsFunc(otherActions, app.IsRegularDuty) {
		return a.TargetKind == b.TargetKind && a.TargetID == b.TargetID && a.StatutoryPersonID == b.StatutoryPersonID && slices.Equal(actions, otherActions) && (!app.StatutoryScope(a.TargetKind) || a.ID == b.ID)
	}
	if app.FirstBusiness(a.TargetKind, actions) || app.FirstBusiness(b.TargetKind, otherActions) {
		if a.TargetKind != b.TargetKind || a.TargetID != b.TargetID {
			return false
		}
		if slices.Equal(actions, otherActions) {
			return true
		}
		// Within one read duty the dated configuration may add or remove
		// history. Never reinterpret an existing read as a write or a check.
		if len(actions) == 0 || len(otherActions) == 0 {
			return false
		}
		object, _, _ := strings.Cut(actions[0], ".")
		unrelated := func(action string) bool { return action != object+".read" && action != object+".history.read" }
		return !slices.ContainsFunc(actions, unrelated) && !slices.ContainsFunc(otherActions, unrelated)
	}
	if app.EnterpriseBenefitCost(a.TargetKind, actions) != app.EnterpriseBenefitCost(b.TargetKind, otherActions) {
		return false
	}
	if !access.IsFixedSourceScope(a.TargetKind) && !access.IsFixedSourceScope(b.TargetKind) && !app.EnterpriseBenefitCost(a.TargetKind, actions) {
		return true
	}
	return a.TargetKind == b.TargetKind && a.TargetID == b.TargetID
}

func (m *manager) checkPaySourceSchedule(role access.Definition, from, until *time.Time) error {
	scope := m.versions[definitionKey{"scope", role.Scope}]
	// A legitimate future change to this same role can change its fields.
	// Recheck the issue day after the last wait for grants and mandates.
	if m.pinnedSourceRole(role) {
		m.paySelectionDay, m.paySelectionUntil = m.today, until
	}
	dates := m.schedules[role.DefinitionID]
	for i, d := range dates {
		end := ""
		if i+1 < len(dates) {
			end = dates[i+1].EffectiveOn
		}
		other := m.versions[definitionKey{"scope", d.Scope}]
		if m.rolePeriodOverlaps(d.EffectiveOn, end, from, until) && !sameSourceDuty(scope, other, role.Actions, d.Actions) {
			if scope.TargetKind == access.BenefitEnrollmentScope || other.TargetKind == access.BenefitEnrollmentScope {
				return invalidManagement("所选期限内角色的福利参与人员有变化，请调整期限或选择其他角色")
			}
			if app.EnterpriseBenefitCost(scope.TargetKind, role.Actions) || app.EnterpriseBenefitCost(other.TargetKind, d.Actions) {
				return invalidManagement("所选期限内角色的企业福利费用范围有变化，请调整期限或选择其他角色")
			}
			if scope.TargetKind == access.PayrollSourceScope || other.TargetKind == access.PayrollSourceScope {
				return invalidManagement("所选期限内角色的指定来源任职有变化，请调整期限或选择其他角色")
			}
			return invalidManagement("所选期限内角色的制度原件有变化，请调整期限或选择其他角色")
		}
	}
	return nil
}
