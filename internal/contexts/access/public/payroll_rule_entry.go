package public

import (
	"context"
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/foundation"
)

// PayrollRuleDefinitionTarget contains the actual groups of one definition on
// the selected day. M10 resolves the facts in its configuration transaction.
type PayrollRuleDefinitionTarget struct {
	InstanceID, EnterpriseID, DefinitionID, BusinessAt string
	Spans                                              []PayrollRuleSpan
}

// PayrollRuleCreateTarget uses the full server-resolved interval of a proposed
// first rule, including groups that enter the definition after its start.
type PayrollRuleCreateTarget struct {
	InstanceID, EnterpriseID, DefinitionID string
	Effective                              foundation.Period
	Spans                                  []PayrollRuleSpan
}

// PayrollRuleEntry grants navigation; object reads still resolve actual scope.
func PayrollRuleEntry(ctx context.Context, guard Guard, enterpriseID string) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "payroll-rule-entry", Action: PayrollRuleRead, EnterpriseID: enterpriseID, PermissionOnly: true})
	return d.Allowed, err
}

func PayrollRuleDefinitionReadAccess(ctx context.Context, guard Guard, target PayrollRuleDefinitionTarget) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "payroll-rule-definition-read", Action: PayrollRuleRead, EnterpriseID: target.EnterpriseID,
		PayrollRuleDefinition: &target, PermissionOnly: true})
	return d.Allowed, err
}

func PayrollRuleCreatePreviewAccess(ctx context.Context, guard Guard, target PayrollRuleCreateTarget) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "payroll-rule-create-preview", Action: PayrollRuleMaintain, EnterpriseID: target.EnterpriseID,
		PayrollRuleCreate: &target, PermissionOnly: true, Fields: []string{PayrollRuleField}})
	return d.Allowed, err
}

func (t PayrollRuleDefinitionTarget) Valid(instance, enterprise string) bool {
	return t.InstanceID == instance && t.EnterpriseID == enterprise && payrollIDs(instance, enterprise, t.DefinitionID) &&
		ruleDaySpansValid(t.Spans, t.BusinessAt, func(group PayrollAttribution) bool { return group.Definition == t.DefinitionID })
}

func ruleDaySpansValid(spans []PayrollRuleSpan, day string, belongs func(PayrollAttribution) bool) bool {
	if !foundation.ValidDate(day) || len(spans) == 0 {
		return false
	}
	seen := make(map[string]bool, len(spans))
	for _, span := range spans {
		if seen[span.Group.Group] || !attributionValid(span.Group) || !belongs(span.Group) ||
			!span.Period.Valid() || !span.Period.Includes(day) {
			return false
		}
		seen[span.Group.Group] = true
	}
	return true
}

func (t PayrollRuleCreateTarget) Valid(instance, enterprise string) bool {
	if t.InstanceID != instance || t.EnterpriseID != enterprise || !payrollIDs(instance, enterprise, t.DefinitionID) ||
		!t.Effective.Valid() || len(t.Spans) == 0 {
		return false
	}
	byGroup := make(map[string][]foundation.Period, len(t.Spans))
	for _, span := range t.Spans {
		if span.Group.Definition != t.DefinitionID || !attributionValid(span.Group) || !span.Period.Valid() ||
			span.Period.From < t.Effective.From || (t.Effective.Until != "" && (span.Period.Until == "" || span.Period.Until > t.Effective.Until)) {
			return false
		}
		byGroup[span.Group.Group] = append(byGroup[span.Group.Group], span.Period)
	}
	for _, periods := range byGroup {
		slices.SortFunc(periods, func(a, b foundation.Period) int { return strings.Compare(a.From, b.From) })
		for i := 1; i < len(periods); i++ {
			if periods[i-1].Overlaps(periods[i]) {
				return false
			}
		}
	}
	return true
}
