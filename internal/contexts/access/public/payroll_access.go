package public

import (
	"context"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

const (
	PayrollRuleRead       = "payroll.rule.read"
	PayrollRuleMaintain   = "payroll.rule.maintain"
	PayrollInputRead      = "payroll.input.read"
	PayrollInputSubmit    = "payroll.input.submit"
	PayrollInputCorrect   = "payroll.input.correct"
	PayrollInputWithdraw  = "payroll.input.withdraw"
	AttendanceRead        = "worktime.attendance.read"
	AttendanceWithdraw    = "worktime.attendance.withdraw"
	AbsenceRead           = "worktime.absence.read"
	AbsenceWithdraw       = "worktime.absence.withdraw"
	DeductionRead         = "benefits.deduction.read"
	DeductionConfirm      = "benefits.deduction.confirm"
	DeductionCorrect      = "benefits.deduction.correct"
	DeductionWithdraw     = "benefits.deduction.withdraw"
	PayrollSourceScope    = "payroll_source_assignment"
	PersonalDeduction     = "personal-deduction"
	DeductionAmountField  = "deductionAmount"
	EmployerAmountField   = "employerAmount"
	PayrollRuleField      = "payrollRule"
	PayrollInputTargetKey = "inputTarget"
)

// These facts come from the domain's business transaction, not from the request body.
// Original spans identify the actual effects of the original being changed.
type PayrollRuleSpan struct {
	Group  PayrollAttribution
	Period foundation.Period
}

type PayrollRuleFact struct {
	InstanceID, EnterpriseID, RuleID, Revision string
	Spans, Original                            []PayrollRuleSpan
}

// PayrollPayerEligibilityDefaultTarget contains all groups M10 resolves for
// the actual payer and business day in its configuration transaction.
type PayrollPayerEligibilityDefaultTarget struct {
	InstanceID, EnterpriseID, PayerID, BusinessAt string
	Spans                                         []PayrollRuleSpan
}

type PayrollInputSpan struct {
	Group                                                PayrollAttribution
	AssignmentID, PeriodID, CalendarID, CalendarRevision string
	Dates                                                foundation.Period
}

type PayrollInputTarget struct {
	AssignmentID, PeriodID, CalendarID, CalendarRevision, ElementID string
	Operation                                                       string
	Dates                                                           foundation.Period
	Spans                                                           []PayrollInputSpan
}

type PayrollInputFact struct {
	InstanceID, EnterpriseID, InputID, Revision string
	Target                                      PayrollInputTarget
	Original                                    *PayrollInputTarget
}

// The source handler resolves the actual assignment for the requested period,
// including the assignment source version. A target alone never discloses a record.
type PayrollOriginTarget struct {
	InstanceID, EnterpriseID, AssignmentID, AssignmentRevision string
	PersonID, Month, Kind                                      string // attendance, absence, deduction
}

// BenefitCostFormTarget describes an empty M13 confirmation form. It does
// not identify a cost record or confer access to a previous revision.
type BenefitCostFormTarget struct {
	Target  PayrollOriginTarget
	Purpose string
}

type PayrollOriginFact struct {
	Target                           PayrollOriginTarget
	RecordID, Revision, BusinessAt   string
	EnrollmentID, EnrollmentRevision string
	Purpose                          string
	// PreviouslyWithdrawn is established from the locked predecessor only
	// when confirming a withdrawn cost again under the same cost identity.
	PreviouslyWithdrawn bool
}

func PayrollRuleAccess(ctx context.Context, guard Guard, action string, fact PayrollRuleFact, changedFields []string) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "payroll-rule-access", Action: action, EnterpriseID: fact.EnterpriseID, PayrollRule: &fact, Fields: changedFields})
}

// PayrollPayerEligibilityDefaultAccess authorizes the read of the payer's
// default eligibility setting. M10 confirms the absence of a stored setting
// in the same transaction and supplies the business value itself.
func PayrollPayerEligibilityDefaultAccess(ctx context.Context, guard Guard, target PayrollPayerEligibilityDefaultTarget) (bool, error) {
	decision, err := guard.Decide(ctx, Intent{Kind: "payroll-payer-eligibility-default", Action: PayrollRuleRead,
		EnterpriseID: target.EnterpriseID, PayrollPayerEligibilityDefault: &target, PermissionOnly: true})
	return decision.Allowed, err
}

func PayrollInputAccess(ctx context.Context, guard Guard, action string, fact PayrollInputFact, changedFields []string) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "payroll-input-access", Action: action, EnterpriseID: fact.EnterpriseID, PayrollInput: &fact, Fields: changedFields})
}

// PayrollInputEntry is a navigation hint, not a candidate or original check.
func PayrollInputEntry(ctx context.Context, guard Guard, enterpriseID string) (bool, error) {
	decision, err := guard.Decide(ctx, Intent{Kind: "payroll-input-entry", Action: PayrollInputRead, EnterpriseID: enterpriseID, PermissionOnly: true})
	return decision.Allowed, err
}

// PayrollInputCandidateAccess filters actual selectable targets before any
// input exists. ReadFields are field capabilities, not original input values.
func PayrollInputCandidateAccess(ctx context.Context, guard Guard, instanceID, enterpriseID string, target PayrollInputTarget) (Decision, error) {
	fact := PayrollInputFact{InstanceID: instanceID, EnterpriseID: enterpriseID, Target: target}
	return guard.Decide(ctx, Intent{Kind: "payroll-input-candidate", Action: PayrollInputRead, EnterpriseID: enterpriseID, PayrollInput: &fact})
}

// PayrollInputCandidateSubmitAccess previews one complete input shape chosen
// by M10. Actual submission still uses PayrollInputAccess in the write transaction.
func PayrollInputCandidateSubmitAccess(ctx context.Context, guard Guard, instanceID, enterpriseID string, target PayrollInputTarget, fields []string) (Decision, error) {
	fact := PayrollInputFact{InstanceID: instanceID, EnterpriseID: enterpriseID, Target: target}
	return guard.Decide(ctx, Intent{Kind: "payroll-input-candidate", Action: PayrollInputSubmit,
		EnterpriseID: enterpriseID, PayrollInput: &fact, Fields: fields})
}

// PayrollOriginEntry checks the actual target, including for a genuinely empty
// current lookup. It must not be used to return an existing source record.
func PayrollOriginEntry(ctx context.Context, guard Guard, action string, target PayrollOriginTarget) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "payroll-origin-entry", Action: action, EnterpriseID: target.EnterpriseID, PayrollOriginTarget: &target, PermissionOnly: true})
}

// PayrollDeductionAccess checks the exact cost consumed by M10. Payroll
// uses the personal amount only, including on historical and warning rows.
func PayrollDeductionAccess(ctx context.Context, guard Guard, fact PayrollOriginFact) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "payroll-deduction-read", Action: DeductionRead,
		EnterpriseID: fact.Target.EnterpriseID, PayrollOrigin: &fact})
}

// BenefitCostRead is the M13 operator projection. M13 personal source
// readers use PayrollOriginAccess, including the audit field when granted.
func BenefitCostRead(ctx context.Context, guard Guard, fact PayrollOriginFact) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "benefit-cost-read", Action: DeductionRead,
		EnterpriseID: fact.Target.EnterpriseID, PayrollOrigin: &fact})
}

// BenefitCostFormEmployerRead reports whether M13 may retain an operator's
// employer draft before first confirmation or after withdrawal. The caller
// resolves the assignment and month and checks participation and personal
// access first. Originals and submissions each require their own decision.
func BenefitCostFormEmployerRead(ctx context.Context, guard Guard, target PayrollOriginTarget, purpose string) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "benefit-cost-form-employer-read", Action: DeductionRead,
		EnterpriseID: target.EnterpriseID, PermissionOnly: true,
		BenefitCostForm: &BenefitCostFormTarget{Target: target, Purpose: purpose}})
	return d.Allowed, err
}

// BenefitCostCommandEntry checks the submitted duties before resolving a
// receipt. New commands must still authorize the actual locked fact.
func BenefitCostCommandEntry(ctx context.Context, guard Guard, action string, target PayrollOriginTarget, fields []string) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "benefit-cost-command-entry", Action: action, EnterpriseID: target.EnterpriseID,
		PayrollOriginTarget: &target, Fields: fields, PermissionOnly: true})
	return d.Allowed, err
}

func PayrollOriginAccess(ctx context.Context, guard Guard, action string, fact PayrollOriginFact, changedFields []string) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "payroll-origin-access", Action: action, EnterpriseID: fact.Target.EnterpriseID, PayrollOrigin: &fact, Fields: changedFields})
}

// PayrollAccessIntent closes the generic intent and batched-read fallbacks.
func PayrollAccessIntent(in Intent) bool {
	if in.PayrollRule != nil || in.PayrollRuleDefinition != nil || in.PayrollRuleCreate != nil ||
		in.PayrollPayerEligibilityDefault != nil || in.PayrollInput != nil ||
		in.PayrollOrigin != nil || in.PayrollOriginTarget != nil || in.BenefitCostForm != nil || IsPayrollAccessAction(in.Action) {
		return true
	}
	switch in.Kind {
	case "payroll-rule-access", "payroll-rule-entry", "payroll-rule-definition-read", "payroll-rule-create-preview",
		"payroll-payer-eligibility-default", "payroll-input-access", "payroll-input-entry",
		"payroll-input-candidate", "payroll-origin-access", "payroll-origin-entry", "payroll-deduction-read",
		"benefit-cost-read", "benefit-cost-form-employer-read", "benefit-cost-command-entry":
		return true
	}
	return false
}

// IsFixedSourceScope describes issued object scopes that cannot follow a role
// schedule onto a different object or to an enterprise-wide selection.
func IsFixedSourceScope(kind string) bool {
	return kind == PayrollSourceScope || kind == BenefitEnrollmentScope || IsPaySourceKind(kind)
}

func IsPayrollAccessAction(action string) bool {
	switch action {
	case PayrollRuleRead, PayrollRuleMaintain, PayrollInputRead, PayrollInputSubmit, PayrollInputCorrect, PayrollInputWithdraw:
		return true
	default:
		return PayrollOriginKind(action) != ""
	}
}

func PayrollOriginKind(action string) string {
	switch action {
	case AttendanceRead, AttendanceWithdraw:
		return "attendance"
	case AbsenceRead, AbsenceWithdraw:
		return "absence"
	case DeductionRead, DeductionConfirm, DeductionCorrect, DeductionWithdraw:
		return "deduction"
	}
	return ""
}

func payrollIDs(ids ...string) bool {
	for _, id := range ids {
		if !foundation.ValidID(id) {
			return false
		}
	}
	return true
}

func attributionValid(at PayrollAttribution) bool {
	return payrollIDs(at.Payer, at.Definition, at.Group)
}

func ruleSpansValid(spans []PayrollRuleSpan) bool {
	seen := make(map[PayrollRuleSpan]bool, len(spans))
	for _, span := range spans {
		if seen[span] || !attributionValid(span.Group) || !span.Period.Valid() {
			return false
		}
		seen[span] = true
	}
	return len(spans) > 0
}

// Valid verifies the shape, not the owner's calculation of affected groups.
func (f PayrollRuleFact) Valid(instance, enterprise, action string) bool {
	if f.InstanceID != instance || f.EnterpriseID != enterprise || !payrollIDs(instance, enterprise, f.RuleID) || !ruleSpansValid(f.Spans) {
		return false
	}
	switch action {
	case PayrollRuleRead:
		return foundation.ValidID(f.Revision) && len(f.Original) == 0
	case PayrollRuleMaintain:
		if f.Revision == "" {
			return len(f.Original) == 0
		}
		return foundation.ValidID(f.Revision) && ruleSpansValid(f.Original)
	}
	return false
}

func (t PayrollPayerEligibilityDefaultTarget) Valid(instance, enterprise string) bool {
	return t.InstanceID == instance && t.EnterpriseID == enterprise && payrollIDs(instance, enterprise, t.PayerID) &&
		ruleDaySpansValid(t.Spans, t.BusinessAt, func(group PayrollAttribution) bool { return group.Payer == t.PayerID })
}

func (t PayrollInputTarget) valid() bool {
	if !payrollIDs(t.AssignmentID, t.PeriodID, t.CalendarID, t.CalendarRevision, t.ElementID) || !t.Dates.Valid() {
		return false
	}
	switch t.Operation {
	case "add", "override", "zero", "stop":
	default:
		return false
	}
	seen := make(map[PayrollInputSpan]bool, len(t.Spans))
	target := false
	for _, s := range t.Spans {
		if seen[s] || !attributionValid(s.Group) || !payrollIDs(s.AssignmentID, s.PeriodID, s.CalendarID, s.CalendarRevision) ||
			s.AssignmentID != t.AssignmentID || !s.Dates.Valid() || !s.Dates.Overlaps(t.Dates) {
			return false
		}
		seen[s] = true
		if s.PeriodID == t.PeriodID && s.CalendarID == t.CalendarID && s.CalendarRevision == t.CalendarRevision {
			target = true
		}
	}
	return target
}

func (t PayrollInputTarget) sameLocation(other PayrollInputTarget) bool {
	return t.AssignmentID == other.AssignmentID && t.PeriodID == other.PeriodID && t.CalendarID == other.CalendarID &&
		t.ElementID == other.ElementID && t.Dates == other.Dates
}

func (f PayrollInputFact) Valid(instance, enterprise, action string, fields []string) bool {
	if f.InstanceID != instance || f.EnterpriseID != enterprise || !payrollIDs(instance, enterprise, f.InputID) || !f.Target.valid() {
		return false
	}
	switch action {
	case PayrollInputRead:
		return foundation.ValidID(f.Revision) && f.Original == nil
	case PayrollInputSubmit:
		return f.Revision == "" && f.Original == nil && slices.Contains(fields, "inputOperation")
	case PayrollInputCorrect, PayrollInputWithdraw:
		if !foundation.ValidID(f.Revision) || f.Original == nil || !f.Original.valid() {
			return false
		}
		moved, operationChanged := !f.Target.sameLocation(*f.Original), f.Target.Operation != f.Original.Operation
		if action == PayrollInputWithdraw {
			return !moved && !operationChanged
		}
		return (!moved || slices.Contains(fields, PayrollInputTargetKey)) && (!operationChanged || slices.Contains(fields, "inputOperation"))
	}
	return false
}

func (f PayrollInputFact) ValidCandidate(instance, enterprise string) bool {
	return f.InstanceID == instance && f.EnterpriseID == enterprise && payrollIDs(instance, enterprise) &&
		f.InputID == "" && f.Revision == "" && f.Original == nil && f.Target.valid()
}

// ValidSubmitCandidate requires all incoming spans to come from the one
// published member calendar M10 resolved for this first submission.
func (f PayrollInputFact) ValidSubmitCandidate(instance, enterprise string) bool {
	if !f.ValidCandidate(instance, enterprise) {
		return false
	}
	for _, span := range f.Target.Spans {
		if span.PeriodID != f.Target.PeriodID || span.CalendarID != f.Target.CalendarID ||
			span.CalendarRevision != f.Target.CalendarRevision {
			return false
		}
	}
	return true
}

func (t PayrollOriginTarget) Valid(instance, enterprise, action string) bool {
	return t.InstanceID == instance && t.EnterpriseID == enterprise &&
		payrollIDs(instance, enterprise, t.AssignmentID, t.AssignmentRevision, t.PersonID) &&
		foundation.ValidDate(t.Month+"-01") && t.Kind != "" && PayrollOriginKind(action) == t.Kind
}

func (f PayrollOriginFact) Valid(instance, enterprise, action string) bool {
	if !f.Target.Valid(instance, enterprise, action) || f.PreviouslyWithdrawn && action != DeductionConfirm {
		return false
	}
	if f.Target.Kind != "deduction" {
		return foundation.ValidID(f.Revision) && f.RecordID == "" && f.BusinessAt == "" &&
			f.EnrollmentID == "" && f.EnrollmentRevision == "" && f.Purpose == ""
	}
	if !payrollIDs(f.RecordID, f.EnrollmentID, f.EnrollmentRevision) || !foundation.ValidDate(f.BusinessAt) ||
		f.BusinessAt[:7] != f.Target.Month || f.Purpose != PersonalDeduction {
		return false
	}
	if action == DeductionConfirm && !f.PreviouslyWithdrawn {
		return f.Revision == ""
	}
	return foundation.ValidID(f.Revision)
}

// SnapshotPayrollIntent keeps the scopes immutable during the guard's commit-time checks.
func SnapshotPayrollIntent(in Intent) Intent {
	in.Fields = slices.Clone(in.Fields)
	if f := in.PayrollRule; f != nil {
		v := *f
		v.Spans, v.Original = slices.Clone(f.Spans), slices.Clone(f.Original)
		in.PayrollRule = &v
	}
	if t := in.PayrollPayerEligibilityDefault; t != nil {
		v := *t
		v.Spans = slices.Clone(t.Spans)
		in.PayrollPayerEligibilityDefault = &v
	}
	if t := in.PayrollRuleDefinition; t != nil {
		v := *t
		v.Spans = slices.Clone(t.Spans)
		in.PayrollRuleDefinition = &v
	}
	if t := in.PayrollRuleCreate; t != nil {
		v := *t
		v.Spans = slices.Clone(t.Spans)
		in.PayrollRuleCreate = &v
	}
	if f := in.PayrollInput; f != nil {
		v := *f
		v.Target.Spans = slices.Clone(f.Target.Spans)
		if f.Original != nil {
			t := *f.Original
			t.Spans = slices.Clone(t.Spans)
			v.Original = &t
		}
		in.PayrollInput = &v
	}
	if f := in.PayrollOrigin; f != nil {
		v := *f
		in.PayrollOrigin = &v
	}
	if t := in.PayrollOriginTarget; t != nil {
		v := *t
		in.PayrollOriginTarget = &v
	}
	if form := in.BenefitCostForm; form != nil {
		v := *form
		in.BenefitCostForm = &v
	}
	return in
}
