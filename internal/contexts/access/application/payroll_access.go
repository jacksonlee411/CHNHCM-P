package application

import (
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

var inputCandidateFields = []string{"inputOperation", "inputAmount", "quantity", "inputUnit", "inputRate"}
var inputFields = append(slices.Clone(inputCandidateFields), access.PayrollInputTargetKey)
var worktimeSourceFields = []string{"quantity", "workDates", "sourceAudit"}
var deductionSourceFields = []string{access.DeductionAmountField, access.EmployerAmountField, "sourceAudit"}
var costAmounts = []string{access.DeductionAmountField, access.EmployerAmountField}

func payrollAccessFields(fields []string, write bool) []string {
	fields = appendUnique(fields, inputFields...)
	fields = appendUnique(fields, access.PayrollRuleField, access.DeductionAmountField, access.EmployerAmountField)
	if !write {
		fields = appendUnique(fields, worktimeSourceFields...)
	}
	return fields
}

func appendUnique(values []string, extra ...string) []string {
	for _, value := range extra {
		if !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}

func payrollAccessBinding(scope, action string, read, write []string) bool {
	quantity := []string{"quantity"}
	deduction := []string{access.DeductionAmountField}
	switch action {
	case access.PayrollRuleRead:
		return scope == "payroll_attribution" && slices.Equal(read, []string{access.PayrollRuleField}) && len(write) == 0
	case access.PayrollRuleMaintain:
		return scope == "payroll_attribution" && len(read) == 0 && slices.Equal(write, []string{access.PayrollRuleField})
	case access.PayrollInputRead:
		return scope == "payroll_attribution" && len(read) > 0 && domain.ContainsAll(inputFields, read) && len(write) == 0
	case access.PayrollInputSubmit, access.PayrollInputCorrect:
		required := action != access.PayrollInputSubmit || slices.Contains(write, "inputOperation")
		return scope == "payroll_attribution" && required && len(read) == 0 && len(write) > 0 && domain.ContainsAll(inputFields, write)
	case access.PayrollInputWithdraw:
		return scope == "payroll_attribution" && len(read) == 0 && len(write) == 0
	}
	if scope != "enterprise" && scope != access.PayrollSourceScope {
		return false
	}
	switch action {
	case access.AttendanceRead, access.AbsenceRead:
		return domain.ContainsAll(read, quantity) && domain.ContainsAll(worktimeSourceFields, read) && len(write) == 0
	case access.DeductionRead:
		// 00127 treated personal and audit reads as sets. The stricter
		// cardinality constraint applies only to new employer projections.
		return slices.Contains(read, access.DeductionAmountField) && domain.ContainsAll(deductionSourceFields, read) &&
			(!slices.Contains(read, access.EmployerAmountField) || len(read) == len(appendUnique(nil, read...))) && len(write) == 0
	case access.AttendanceWithdraw, access.AbsenceWithdraw, access.DeductionWithdraw:
		return len(read) == 0 && len(write) == 0
	case access.DeductionConfirm, access.DeductionCorrect:
		return len(read) == 0 && (slices.Equal(write, deduction) || sameFieldSet(costAmounts, write))
	}
	return false
}

func payrollAccessPublication(actions []string, scope string, read, write []string) bool {
	family, _, _ := strings.Cut(actions[0], ".")
	for _, action := range actions {
		purpose, _, _ := strings.Cut(action, ".")
		if purpose != family || !payrollAccessBinding(scope, action, read, write) {
			return false
		}
	}
	return true
}

func payrollIntentShape(in access.Intent) bool {
	return in.BenefitEnrollment == nil && in.PaySource == nil && in.Attribution == nil && in.HRService == nil && in.HRServiceObject == nil &&
		in.ReportScope == nil && in.UnregisteredService == nil && in.ReportDay == "" && in.PayrollAssignment == "" &&
		in.PayrollGroup == "" && in.PositionID == "" && in.DepartmentTarget == nil && in.AffectedScope == nil &&
		len(in.Requirements) == 0 && in.ItemID == "" && in.BUID == "" &&
		(!in.PermissionOnly || in.Kind == "benefit-cost-command-entry" || in.Kind == "benefit-cost-form-employer-read" ||
			in.Kind == "payroll-input-entry" || in.Kind == "payroll-origin-entry" ||
			in.Kind == "payroll-payer-eligibility-default" || in.Kind == "payroll-rule-entry" ||
			in.Kind == "payroll-rule-definition-read" || in.Kind == "payroll-rule-create-preview")
}

func payrollWriteRequest(action string, fields []string) bool {
	switch action {
	case access.PayrollRuleMaintain:
		return slices.Equal(fields, []string{access.PayrollRuleField})
	case access.PayrollInputSubmit, access.PayrollInputCorrect:
		return len(fields) > 0 && domain.ContainsAll(inputFields, fields)
	case access.DeductionConfirm:
		return sameFieldSet(costAmounts, fields)
	case access.DeductionCorrect:
		return sameFieldSet(costAmounts, fields) || slices.Equal(fields, []string{access.DeductionAmountField})
	default:
		return len(fields) == 0
	}
}

func validInputCandidateSubmitFields(fields []string) bool {
	if len(fields) > len(inputCandidateFields) || !slices.Contains(fields, "inputOperation") {
		return false
	}
	for i, field := range fields {
		if !slices.Contains(inputCandidateFields, field) || slices.Contains(fields[:i], field) {
			return false
		}
	}
	return true
}

func payrollScopeMatches(grant access.Grant, instance string, attribution access.PayrollAttribution) bool {
	s := grant.Attribution
	return grant.ScopeKind == "payroll_attribution" && grant.ScopeID == instance && s != nil &&
		foundation.ValidID(s.Payer.ID) && foundation.ValidID(s.Definition.ID) && len(s.Groups) > 0 &&
		(attribution.Payer == "" || s.Payer.ID == attribution.Payer && s.Definition.ID == attribution.Definition &&
			slices.ContainsFunc(s.Groups, func(g access.ScopeValue) bool { return g.ID == attribution.Group }))
}

// Site-wide and single-assignment source duties are explicit. Legacy approval
// carries only the same class of quantity and dates needed by that form.
func payrollOriginReadLegacy(g access.Grant, enterprise, action string) bool {
	base := ""
	switch action {
	case access.AttendanceRead:
		base = "worktime.attendance"
	case access.AbsenceRead:
		base = "worktime.absence"
	}
	return base != "" && g.Action == base && g.ScopeKind == "enterprise" && g.ScopeID == enterprise &&
		slices.Equal(g.ReadFields, []string{"quantity"}) && len(g.WriteFields) == 0
}

func sourceReadAction(action string) bool {
	return action == access.AttendanceRead || action == access.AbsenceRead || action == access.DeductionRead
}

// Check only the fields used on this assignment. A personal correction or
// withdrawal must remain independent of the employer field.
func canReadCostFields(grants []access.Grant, target access.PayrollOriginTarget, fields []string) bool {
	read := access.Intent{Action: access.DeductionRead, Kind: "benefit-cost-read"}
	d := projectOriginGrants(grants, read, target, false)
	return d.Allowed && domain.ContainsAll(d.ReadFields, fields)
}

func payrollOriginDecision(grants []access.Grant, in access.Intent, target access.PayrollOriginTarget, entry bool) access.Decision {
	if target.Kind == "deduction" && in.Action != access.DeductionRead && !canReadCostFields(grants, target, in.Fields) {
		return access.Decision{}
	}
	return projectOriginGrants(grants, in, target, entry)
}

func projectOriginGrants(grants []access.Grant, in access.Intent, target access.PayrollOriginTarget, entry bool) access.Decision {
	var result access.Decision
	for _, g := range grants {
		if target.Kind == "deduction" && (g.Attribution != nil || g.HRService != nil) {
			continue
		}
		if payrollOriginReadLegacy(g, target.EnterpriseID, in.Action) {
			result.Allowed = true
			if !entry {
				result.ReadFields = appendUnique(result.ReadFields, "quantity", "workDates")
			}
			continue
		}
		if g.Action != in.Action || !payrollAccessBinding(g.ScopeKind, g.Action, g.ReadFields, g.WriteFields) ||
			!domain.ContainsAll(g.WriteFields, in.Fields) {
			continue
		}
		if g.ScopeKind == "enterprise" && g.ScopeID == target.EnterpriseID || g.ScopeKind == access.PayrollSourceScope && g.ScopeID == target.AssignmentID {
			result.Allowed = true
			if !entry {
				for _, field := range g.ReadFields {
					// Retain only the fields the caller uses. The guard also
					// records this projection for commit-time validation.
					if in.Kind == "payroll-deduction-read" && field != access.DeductionAmountField {
						continue
					}
					if field == access.EmployerAmountField && in.Kind != "benefit-cost-read" {
						continue
					}
					result.ReadFields = appendUnique(result.ReadFields, field)
				}
			}
		}
	}
	if result.Allowed {
		result.WriteFields = slices.Clone(in.Fields)
		slices.Sort(result.ReadFields)
	}
	return result
}

func payrollScopedDecision(grants []access.Grant, instance string, in access.Intent, groups []access.PayrollAttribution) access.Decision {
	result := access.Decision{Allowed: true}
	seen := map[access.PayrollAttribution]bool{}
	for _, group := range groups {
		if seen[group] {
			continue
		}
		var read []string
		matched := false
		for _, g := range grants {
			if g.Action == in.Action && payrollScopeMatches(g, instance, group) &&
				payrollAccessBinding(g.ScopeKind, g.Action, g.ReadFields, g.WriteFields) && domain.ContainsAll(g.WriteFields, in.Fields) {
				matched = true
				read = appendUnique(read, g.ReadFields...)
			}
		}
		if !matched {
			return access.Decision{}
		}
		if len(seen) == 0 {
			result.ReadFields = read
		} else {
			result.ReadFields = slices.DeleteFunc(result.ReadFields, func(field string) bool { return !slices.Contains(read, field) })
		}
		seen[group] = true
	}
	result.WriteFields = slices.Clone(in.Fields)
	slices.Sort(result.ReadFields)
	return result
}

func payrollRuleGroups(spans []access.PayrollRuleSpan) []access.PayrollAttribution {
	groups := make([]access.PayrollAttribution, 0, len(spans))
	for _, span := range spans {
		groups = append(groups, span.Group)
	}
	return groups
}

// DecidePayrollAccess evaluates every actual group under the same live grant
// snapshot. One grant must cover all changed fields in each group.
func DecidePayrollAccess(grants []access.Grant, instance, enterprise string, in access.Intent) access.Decision {
	if !foundation.ValidID(instance) || !foundation.ValidID(enterprise) || enterprise != in.EnterpriseID ||
		!payrollIntentShape(in) || !payrollWriteRequest(in.Action, in.Fields) {
		return access.Decision{}
	}
	var factCount int
	for _, present := range []bool{in.PayrollRule != nil, in.PayrollRuleDefinition != nil, in.PayrollRuleCreate != nil, in.PayrollPayerEligibilityDefault != nil,
		in.PayrollInput != nil, in.PayrollOrigin != nil, in.PayrollOriginTarget != nil, in.BenefitCostForm != nil} {
		if present {
			factCount++
		}
	}
	if in.Kind == "payroll-input-entry" || in.Kind == "payroll-rule-entry" {
		action := access.PayrollInputRead
		if in.Kind == "payroll-rule-entry" {
			action = access.PayrollRuleRead
		}
		if factCount != 0 || in.Action != action || !in.PermissionOnly {
			return access.Decision{}
		}
		for _, g := range grants {
			if g.Action == in.Action && payrollScopeMatches(g, instance, access.PayrollAttribution{}) &&
				payrollAccessBinding(g.ScopeKind, g.Action, g.ReadFields, g.WriteFields) {
				return access.Decision{Allowed: true}
			}
		}
		return access.Decision{}
	}
	if factCount != 1 {
		return access.Decision{}
	}
	switch in.Kind {
	case "payroll-rule-access":
		if f := in.PayrollRule; f != nil && f.Valid(instance, enterprise, in.Action) {
			groups := make([]access.PayrollAttribution, 0, len(f.Spans)+len(f.Original))
			for _, spans := range [][]access.PayrollRuleSpan{f.Spans, f.Original} {
				for _, span := range spans {
					groups = append(groups, span.Group)
				}
			}
			return payrollScopedDecision(grants, instance, in, groups)
		}
	case "payroll-payer-eligibility-default":
		if t := in.PayrollPayerEligibilityDefault; t != nil && in.Action == access.PayrollRuleRead &&
			in.PermissionOnly && t.Valid(instance, enterprise) {
			return access.Decision{Allowed: payrollScopedDecision(grants, instance, in, payrollRuleGroups(t.Spans)).Allowed}
		}
	case "payroll-rule-definition-read":
		if t := in.PayrollRuleDefinition; t != nil && in.Action == access.PayrollRuleRead && in.PermissionOnly && t.Valid(instance, enterprise) {
			return access.Decision{Allowed: payrollScopedDecision(grants, instance, in, payrollRuleGroups(t.Spans)).Allowed}
		}
	case "payroll-rule-create-preview":
		if t := in.PayrollRuleCreate; t != nil && in.Action == access.PayrollRuleMaintain && in.PermissionOnly && t.Valid(instance, enterprise) {
			groups := payrollRuleGroups(t.Spans)
			read := payrollScopedDecision(grants, instance, access.Intent{Action: access.PayrollRuleRead}, groups)
			return access.Decision{Allowed: read.Allowed && payrollScopedDecision(grants, instance, in, groups).Allowed}
		}
	case "payroll-input-access", "payroll-input-candidate":
		if f := in.PayrollInput; f != nil &&
			(in.Kind == "payroll-input-access" && f.Valid(instance, enterprise, in.Action, in.Fields) ||
				in.Kind == "payroll-input-candidate" &&
					(in.Action == access.PayrollInputRead && f.ValidCandidate(instance, enterprise) ||
						in.Action == access.PayrollInputSubmit && f.ValidSubmitCandidate(instance, enterprise) && validInputCandidateSubmitFields(in.Fields))) {
			groups := make([]access.PayrollAttribution, 0, len(f.Target.Spans))
			for _, s := range f.Target.Spans {
				groups = append(groups, s.Group)
			}
			if f.Original != nil {
				for _, s := range f.Original.Spans {
					groups = append(groups, s.Group)
				}
			}
			// An open form or a known receipt is not evidence of current
			// input read permission. Require it separately on both scopes.
			if in.Action != access.PayrollInputRead {
				read := access.Intent{Action: access.PayrollInputRead}
				if !payrollScopedDecision(grants, instance, read, groups).Allowed {
					return access.Decision{}
				}
			}
			return payrollScopedDecision(grants, instance, in, groups)
		}
	case "benefit-cost-form-employer-read":
		if form := in.BenefitCostForm; form != nil && in.PermissionOnly && in.Action == access.DeductionRead &&
			form.Purpose == access.PersonalDeduction && form.Target.Valid(instance, enterprise, in.Action) {
			// The guard rechecks the boolean itself on expiry. No amount or
			// audit fields are projected by an empty form.
			return access.Decision{Allowed: canReadCostFields(grants, form.Target, costAmounts)}
		}
	case "benefit-cost-command-entry":
		if t := in.PayrollOriginTarget; t != nil && in.PermissionOnly && t.Kind == "deduction" &&
			in.Action != access.DeductionRead && t.Valid(instance, enterprise, in.Action) {
			d := payrollOriginDecision(grants, in, *t, true)
			return access.Decision{Allowed: d.Allowed}
		}
	case "benefit-cost-read", "payroll-deduction-read":
		if f := in.PayrollOrigin; f != nil && in.Action == access.DeductionRead && f.Valid(instance, enterprise, in.Action) {
			return payrollOriginDecision(grants, in, f.Target, false)
		}
	case "payroll-origin-entry":
		if t := in.PayrollOriginTarget; t != nil && in.PermissionOnly && sourceReadAction(in.Action) && t.Valid(instance, enterprise, in.Action) {
			return payrollOriginDecision(grants, in, *t, true)
		}
	case "payroll-origin-access":
		if f := in.PayrollOrigin; f != nil && f.Valid(instance, enterprise, in.Action) {
			return payrollOriginDecision(grants, in, f.Target, false)
		}
	}
	return access.Decision{}
}
