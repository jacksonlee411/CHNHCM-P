package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

type inputCorrectionSource struct {
	original onceInputRecord
	visible  p.OnceInput
}

// A correction always starts with the currently readable, unwithdrawn
// revision. Never infer which fields differed from a concealed original.
func (s *Store) inputCorrectionOriginal(ctx context.Context, u *unit, id, expected string) (*inputCorrectionSource, error) {
	prior, err := s.onceInputRecord(ctx, u, id, "")
	if err != nil {
		return nil, err
	}
	visible, err := s.authorizeInput(ctx, u, "read", nil, prior, nil)
	if err != nil {
		return nil, err
	}
	if visible.Target.Assignment == "" || visible.Directive == "" {
		return nil, forbidden()
	}
	if prior.Withdrawn || prior.Revision != expected {
		return nil, conflict("一次计薪输入的当前版已变化，请重新读取")
	}
	return &inputCorrectionSource{original: prior, visible: visible}, nil
}

func (src inputCorrectionSource) partialValue() bool {
	v := src.original.Value
	return v != nil && (src.visible.Value == nil || *v != *src.visible.Value)
}

func (src inputCorrectionSource) sameLocation(record onceInputRecord) bool {
	return src.visible.Target.Assignment != "" && src.visible.Directive != "" &&
		record.Target == src.original.Target && record.window == src.original.window &&
		record.Directive == src.original.Directive && record.StopUntil == src.original.StopUntil
}

// A partial projection can edit the visible parts of an existing measured
// value in place. Restore concealed parts only inside the transaction. Never
// compare user guesses with hidden values or carry them to another target.
func (src inputCorrectionSource) correctionData(resolved onceInputRecord) (p.OnceInputData, error) {
	in := resolved.OnceInputData
	if !src.partialValue() {
		return in, nil
	}
	old, shown := src.original, src.visible.Value
	if shown == nil || in.Value == nil || !src.sameLocation(resolved) || in.OverrideTarget != old.OverrideTarget || in.Value.Amount != "" {
		return in, forbidden()
	}
	next := *in.Value
	for _, part := range []struct {
		original, visible string
		submitted         *string
	}{
		{old.Value.Rate, shown.Rate, &next.Rate},
		{old.Value.Units, shown.Units, &next.Units},
		{old.Value.Unit, shown.Unit, &next.Unit},
	} {
		if part.visible != "" {
			continue
		}
		if *part.submitted != "" {
			return in, forbidden()
		}
		*part.submitted = part.original
	}
	in.Value = &next
	return in, nil
}

// A target can be listed before the operator supplies a draft. Writable
// directives are specific to the real proposed values at this target.
func (s *Store) previewOnceInputCorrection(ctx context.Context, u *unit, src inputCorrectionSource, record onceInputRecord, unitName string, draft *p.OnceInputCorrectionDraft, read []string, option *p.OnceInputTargetOption) error {
	prior := src.original
	if src.partialValue() {
		matches := src.sameLocation(record) && (record.Directive != "OVERRIDE" || slices.Contains(record.overrideOptions, prior.OverrideTarget))
		if v := src.visible.Value; matches && v != nil && (v.Rate != "" || v.Units != "") {
			option.AvailableForms = []string{"RATE_UNITS"}
			if v.Unit != "" && slices.Contains(read, "inputUnit") {
				option.Units = []string{v.Unit}
			}
		}
	} else if record.Directive == "ADD" || record.Directive == "OVERRIDE" {
		if slices.Contains(read, "inputAmount") || prior.Value != nil && prior.Value.Amount != "" {
			option.AvailableForms = append(option.AvailableForms, "AMOUNT")
		}
		if unitName != "" && (slices.Contains(read, "inputUnit") && slices.Contains(read, "inputRate") && slices.Contains(read, "quantity") || prior.Value != nil && prior.Value.Unit == unitName) {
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
	data, err := src.correctionData(record)
	if err != nil {
		return nil
	}
	record.OnceInputData = data
	if _, err := onceInputValue(record.OnceInputData, unitName); err != nil {
		return nil
	}
	var form string
	if record.Value != nil {
		form = "AMOUNT"
		if record.Value.Amount == "" {
			form = "RATE_UNITS"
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
