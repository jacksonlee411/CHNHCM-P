package postgres

import (
	"context"
	"slices"
	"strings"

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

// Both the recorded positions and resolved membership windows are in date
// order for the selected calendar. Only coalesce adjacent equal attributions.
func inputCoverage(spans []onceInputAttribution) []onceInputAttribution {
	if len(spans) < 2 {
		return spans
	}
	out := make([]onceInputAttribution, 0, len(spans))
	for _, part := range spans {
		if i := len(out) - 1; i >= 0 && out[i].Until == part.From && out[i].PayrollAttribution == part.PayrollAttribution {
			out[i].Until = part.Until
		} else {
			out = append(out, part)
		}
	}
	return out
}

func (prior onceInputRecord) sameLocation(record onceInputRecord) bool {
	return record.Target == prior.Target && record.window == prior.window &&
		slices.Equal(inputCoverage(record.scope), inputCoverage(prior.scope))
}

func (src inputCorrectionSource) canRetainValueAt(record onceInputRecord) bool {
	return src.visible.Target.Assignment != "" && src.visible.Directive != "" && len(record.scope) > 0 &&
		src.original.sameLocation(record) && record.Directive == src.original.Directive && record.StopUntil == src.original.StopUntil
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
	if shown == nil || in.Value == nil || !src.canRetainValueAt(resolved) || in.OverrideTarget != old.OverrideTarget || in.Value.Amount != "" {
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

// Enumerate minimal changes, using only forms the preview can offer.
// A mismatched unit has to be corrected before any retained measured
// value can be used. An already matching unit cannot be changed alone.
func (src inputCorrectionSource) inPlaceChanges(unit string, forms []string) (sets [][]string) {
	amount := slices.Contains(forms, "AMOUNT")
	measured := slices.Contains(forms, "RATE_UNITS")
	if src.original.Directive == "ZERO" {
		if amount {
			sets = append(sets, []string{"inputOperation", "inputAmount"})
		}
		if measured {
			sets = append(sets, []string{"inputOperation", "inputRate", "quantity", "inputUnit"})
		}
		return
	}
	shown := src.visible.Value
	if shown == nil {
		return nil
	}
	if shown.Amount != "" {
		if amount {
			return [][]string{{"inputAmount"}}
		}
		return nil
	}
	if measured {
		if src.original.Value.Unit != unit {
			if shown.Unit != "" {
				sets = append(sets, []string{"inputUnit"})
			}
		} else {
			if shown.Rate != "" {
				sets = append(sets, []string{"inputRate"})
			}
			if shown.Units != "" {
				sets = append(sets, []string{"quantity"})
			}
		}
	}
	if !src.partialValue() && !measured {
		// Clearing an obsolete measured value also changes all its fields.
		if amount {
			sets = append(sets, []string{"inputAmount", "inputRate", "quantity", "inputUnit"})
		}
		if src.original.Directive == "ADD" {
			sets = append(sets, []string{"inputOperation", "inputRate", "quantity", "inputUnit"})
		}
	}
	return
}

// A target can be listed before the operator supplies a draft. Writable
// directives are specific to the real proposed values at this target.
func (s *Store) previewOnceInputCorrection(ctx context.Context, u *unit, src inputCorrectionSource, record onceInputRecord, unitName string, draft *p.OnceInputCorrectionDraft, read []string, option *p.OnceInputTargetOption) error {
	prior := src.original
	if src.partialValue() {
		matches := src.canRetainValueAt(record) && (record.Directive != "OVERRIDE" || record.OverrideTarget == prior.OverrideTarget)
		v := src.visible.Value
		unitVisible := v != nil && v.Unit != "" && slices.Contains(read, "inputUnit")
		if matches && unitName != "" && (unitVisible || prior.Value.Unit == unitName && v != nil && (v.Rate != "" || v.Units != "")) {
			option.AvailableForms = []string{"RATE_UNITS"}
			if unitVisible {
				option.Units = []string{unitName}
			}
		}
	} else if record.Directive == "ADD" || record.Directive == "OVERRIDE" {
		// These choices describe the proposed target, which can have
		// different field grants even when its unit matches the original.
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
		retaining := record.OverrideTarget == prior.OverrideTarget && record.Target == prior.Target && !strings.HasPrefix(prior.OverrideTarget, "award/")
		// Saving resolves the actual instances before filtering by read scope.
		// A single visible quote need not be the only actual quote.
		if draft.OverrideTarget == "" && len(record.overrideLocations) != 1 && !retaining {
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
