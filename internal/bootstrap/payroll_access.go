package bootstrap

import (
	"context"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func payrollInputAction(operation string) string {
	switch operation {
	case "read":
		return a.PayrollInputRead
	case "submit":
		return a.PayrollInputSubmit
	case "correct":
		return a.PayrollInputCorrect
	case "withdraw":
		return a.PayrollInputWithdraw
	}
	return ""
}

func payrollAccessTarget(fact paydb.InputPolicyFact) a.PayrollInputTarget {
	value := fact.Input
	target := a.PayrollInputTarget{
		AssignmentID: value.Target.Assignment, PeriodID: value.Target.Period, CalendarID: value.Target.Calendar,
		CalendarRevision: value.CalendarRevision, ElementID: value.Target.Element, Operation: strings.ToLower(value.Directive), Dates: fact.Span,
	}
	for _, scope := range fact.Scope {
		target.Spans = append(target.Spans, a.PayrollInputSpan{
			Group: scope.PayrollAttribution, Dates: scope.Period, AssignmentID: target.AssignmentID,
			PeriodID: target.PeriodID, CalendarID: target.CalendarID, CalendarRevision: target.CalendarRevision,
		})
	}
	return target
}

func payrollRuleSpans(scopes []paydb.InputPolicyScope) []a.PayrollRuleSpan {
	spans := make([]a.PayrollRuleSpan, 0, len(scopes))
	for _, scope := range scopes {
		spans = append(spans, a.PayrollRuleSpan{Group: scope.PayrollAttribution, Period: scope.Period})
	}
	return spans
}

func payrollTimeReadAction(kind string) string {
	if kind == "attendance" {
		return a.AttendanceRead
	}
	return a.AbsenceRead
}

func wirePayrollInputAccess(store *paydb.Store) {
	store.InputPolicy = paydb.InputPolicy{
		Entry: func(ctx context.Context, guard a.Guard, _, enterprise, operation string) (a.Decision, error) {
			allowed, err := a.PayrollInputEntry(ctx, guard, enterprise)
			if err != nil || !allowed || operation == "read" {
				return a.Decision{Allowed: allowed}, err
			}
			action := payrollInputAction(operation)
			grants := guard.Grants()
			if err := guard.UseError(); err != nil {
				return a.Decision{}, err
			}
			return a.Decision{Allowed: slices.ContainsFunc(grants, func(g a.Grant) bool { return g.Action == action })}, nil
		},
		Candidate: func(ctx context.Context, guard a.Guard, instance, enterprise string, fact paydb.InputPolicyFact) (a.Decision, error) {
			return a.PayrollInputCandidateAccess(ctx, guard, instance, enterprise, payrollAccessTarget(fact))
		},
		PreviewSubmit: func(ctx context.Context, guard a.Guard, instance, enterprise string, fact paydb.InputPolicyFact, fields []string) (a.Decision, error) {
			return a.PayrollInputCandidateSubmitAccess(ctx, guard, instance, enterprise, payrollAccessTarget(fact), fields)
		},
		Decide: func(ctx context.Context, guard a.Guard, instance, enterprise, operation string, next paydb.InputPolicyFact, previous *paydb.InputPolicyFact, changed []string) (a.Decision, error) {
			fact := a.PayrollInputFact{InstanceID: instance, EnterpriseID: enterprise, InputID: next.Input.ID, Target: payrollAccessTarget(next)}
			if operation == "read" {
				fact.Revision = next.Input.Revision
			}
			if previous != nil {
				target := payrollAccessTarget(*previous)
				fact.Original, fact.Revision = &target, previous.Input.Revision
			}
			return a.PayrollInputAccess(ctx, guard, payrollInputAction(operation), fact, changed)
		},
	}
	store.RuleEntry = a.PayrollRuleEntry
	store.CalculationPolicy = func(ctx context.Context, guard a.Guard, instance, enterprise, operation string, next paydb.CalculationPolicyFact, previous *paydb.CalculationPolicyFact, _ []string) (a.Decision, error) {
		if target := next.Definition; target != nil {
			switch operation {
			case "read-definition":
				allowed, err := a.PayrollRuleDefinitionReadAccess(ctx, guard, a.PayrollRuleDefinitionTarget{
					InstanceID: instance, EnterpriseID: enterprise, DefinitionID: target.ID,
					BusinessAt: target.BusinessAt, Spans: payrollRuleSpans(next.Scope),
				})
				return a.Decision{Allowed: allowed}, err
			case "maintain-definition":
				allowed, err := a.PayrollRuleCreatePreviewAccess(ctx, guard, a.PayrollRuleCreateTarget{
					InstanceID: instance, EnterpriseID: enterprise, DefinitionID: target.ID,
					Effective: f.Period{From: target.BusinessAt, Until: target.Until}, Spans: payrollRuleSpans(next.Scope),
				})
				return a.Decision{Allowed: allowed}, err
			default:
				return a.Decision{}, nil
			}
		}
		if operation == "read-default" {
			option := next.PayerOption
			if option == nil || option.Revision != "" {
				return a.Decision{}, nil
			}
			allowed, err := a.PayrollPayerEligibilityDefaultAccess(ctx, guard, a.PayrollPayerEligibilityDefaultTarget{
				InstanceID: instance, EnterpriseID: enterprise, PayerID: option.Payer, BusinessAt: option.From,
				Spans: payrollRuleSpans(next.Scope),
			})
			return a.Decision{Allowed: allowed}, err
		}
		fact := a.PayrollRuleFact{InstanceID: instance, EnterpriseID: enterprise, RuleID: next.Program.ID, Spans: payrollRuleSpans(next.Scope)}
		revision := next.Program.Revision
		if next.PayerOption != nil {
			fact.RuleID, revision = next.PayerOption.Payer, next.PayerOption.Revision
		}
		if operation == "read" && revision != "" {
			fact.Revision = revision
			return a.PayrollRuleAccess(ctx, guard, a.PayrollRuleRead, fact, nil)
		}
		if previous != nil {
			fact.Revision = previous.Program.Revision
			if previous.PayerOption != nil {
				fact.Revision = previous.PayerOption.Revision
			}
			fact.Original = payrollRuleSpans(previous.Scope)
		}
		return a.PayrollRuleAccess(ctx, guard, a.PayrollRuleMaintain, fact, []string{a.PayrollRuleField})
	}
	store.TimeSourcePolicy = paydb.TimeSourcePolicy{
		Entry: func(ctx context.Context, guard a.Guard, instance, enterprise, assignment, month, kind string) (a.Decision, error) {
			day := time.Now().In(f.Shanghai).Format(time.DateOnly)
			post, err := store.Assignments.PayAssignment(ctx, enterprise, guard.Principal().ID, assignment, month+"-01", day, false)
			if err != nil {
				return a.Decision{}, err
			}
			target := a.PayrollOriginTarget{
				InstanceID: instance, EnterpriseID: enterprise, AssignmentID: post.Assignment, AssignmentRevision: post.Source,
				PersonID: post.Person, Month: month, Kind: kind,
			}
			return a.PayrollOriginEntry(ctx, guard, payrollTimeReadAction(kind), target)
		},
		Read: func(ctx context.Context, guard a.Guard, instance, enterprise string, original w.SourceRevision) (a.Decision, error) {
			target := a.PayrollOriginTarget{
				InstanceID: instance, EnterpriseID: enterprise, AssignmentID: original.Assignment, AssignmentRevision: original.AssignmentSource,
				PersonID: original.Person, Month: original.Month, Kind: original.Kind,
			}
			return a.PayrollOriginAccess(ctx, guard, payrollTimeReadAction(original.Kind), a.PayrollOriginFact{Target: target, Revision: original.Revision}, nil)
		},
	}
}
