package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

// A correction always starts with the currently readable, unwithdrawn
// revision. Never infer which fields differed from a concealed original.
func (s *Store) inputCorrectionOriginal(ctx context.Context, u *unit, id, expected string) (*onceInputRecord, error) {
	prior, err := s.onceInputRecord(ctx, u, id, "")
	if err != nil {
		return nil, err
	}
	visible, err := s.authorizeInput(ctx, u, "read", nil, prior, nil)
	if err != nil {
		return nil, err
	}
	if visible.Target.Assignment == "" || visible.Directive == "" ||
		prior.Value != nil && (visible.Value == nil || *visible.Value != *prior.Value) {
		return nil, forbidden()
	}
	if prior.Withdrawn || prior.Revision != expected {
		return nil, conflict("一次计薪输入的当前版已变化，请重新读取")
	}
	return &prior, nil
}

// A target can be listed before the operator supplies a draft. Writable
// directives are specific to the real proposed values at this target.
func (s *Store) previewOnceInputCorrection(ctx context.Context, u *unit, prior, record onceInputRecord, unitName string, draft *p.OnceInputCorrectionDraft, read []string, option *p.OnceInputTargetOption) error {
	if record.Directive == "ADD" || record.Directive == "OVERRIDE" {
		if slices.Contains(read, "inputAmount") {
			option.AvailableForms = append(option.AvailableForms, "AMOUNT")
		}
		if unitName != "" && slices.Contains(read, "inputUnit") && slices.Contains(read, "inputRate") && slices.Contains(read, "quantity") {
			option.AvailableForms = append(option.AvailableForms, "RATE_UNITS")
			option.Units = []string{unitName}
		}
	}
	if draft == nil || s.InputPolicy.Decide == nil {
		return nil
	}
	record.ID = prior.ID
	if record.Directive == "OVERRIDE" {
		if draft.OverrideTarget == "" && len(record.overrideOptions) != 1 {
			return nil
		}
		if draft.OverrideTarget != "" {
			if !slices.Contains(record.overrideOptions, draft.OverrideTarget) {
				return nil
			}
			record.OverrideTarget = draft.OverrideTarget
		}
	} else if draft.OverrideTarget != "" {
		return nil
	}
	record.Value = draft.Value
	if _, err := onceInputValue(record.OnceInputData, unitName); err != nil {
		return nil
	}
	var form string
	if record.Value != nil {
		form = "AMOUNT"
		if record.Value.Amount == "" {
			form = "RATE_UNITS"
		}
		if !slices.Contains(option.AvailableForms, form) {
			return nil
		}
	}
	fields := changedOnceInputFields(&prior, record)
	if len(fields) == 0 {
		return nil
	}
	original := inputPolicyFact(prior)
	decision, err := s.InputPolicy.Decide(ctx, u.guard, s.Instance, u.enterprise, "correct", inputPolicyFact(record), &original, fields)
	if err != nil || !decision.Allowed {
		return err
	}
	option.Directives = []string{record.Directive}
	option.ChangedFields = fields
	if form != "" {
		option.ValueForms = []string{form}
	}
	return nil
}
