package domain

import (
	"cmp"
	"math/big"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

type InputDirective string

const (
	AddInput      InputDirective = "ADD"
	OverrideInput InputDirective = "OVERRIDE"
	ZeroInput     InputDirective = "ZERO"
	StopInput     InputDirective = "STOP"
)

type InputValue struct {
	Amount, Rate, Units string
	Unit                string
}

func (directive InputDirective) Value(input InputValue, allowedUnit string) (*big.Rat, error) {
	switch directive {
	case ZeroInput, StopInput:
		if input != (InputValue{}) {
			return nil, calculationError("该指令无需金额、数量或费率")
		}
		if directive == ZeroInput {
			return new(big.Rat), nil
		}
		return nil, nil
	case AddInput, OverrideInput:
		if input.Amount != "" && input.Rate == "" && input.Units == "" && input.Unit == "" {
			return ParseCalculationDecimal(input.Amount)
		}
		if input.Amount == "" && input.Unit != "" && input.Unit == allowedUnit {
			rate, err := ParseCalculationDecimal(input.Rate)
			if err != nil {
				return nil, err
			}
			units, err := ParseCalculationDecimal(input.Units)
			if err != nil {
				return nil, err
			}
			return rate.Mul(rate, units), nil
		}
		return nil, calculationError("请选择项目允许的金额或单价、数量及单位")
	default:
		return nil, calculationError("请选择有效的一次计薪指令")
	}
}

// InputOccurrence is already scoped to one actual assignment, period, calendar,
// and element. Its window includes the ordinary target range for an override.
type InputOccurrence struct {
	ID, Revision, BusinessAt string
	Directive                InputDirective
	Window                   foundation.Period
	OverrideTarget           string
}

type InputApplication struct {
	Stops      []InputOccurrence
	Applied    []InputOccurrence
	Suppressed []InputOccurrence
}

// ApplyInputDirectives gives stops precedence and leaves each valid add or
// explicit zero as its own occurrence. Callers use the same plan for the
// ordinary and once-only sides of an element's calculation.
func ApplyInputDirectives(records []InputOccurrence) (InputApplication, error) {
	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b InputOccurrence) int {
		if choice := cmp.Compare(a.BusinessAt, b.BusinessAt); choice != 0 {
			return choice
		}
		return cmp.Compare(a.ID, b.ID)
	})
	var application InputApplication
	type entryPart struct {
		id   string
		stop foundation.Period
	}
	seen := make(map[entryPart]InputOccurrence, len(ordered))
	identities := make(map[string]InputOccurrence, len(ordered))
	unique := make([]InputOccurrence, 0, len(ordered))
	for _, record := range ordered {
		if record.ID == "" || record.Revision == "" || record.Window.Until == "" || !record.Window.Valid() || !record.Window.Includes(record.BusinessAt) {
			return application, calculationError("计薪输入原件及适用期间无效")
		}
		key := entryPart{id: record.ID}
		if original, ok := identities[record.ID]; ok && (original.Revision != record.Revision || original.Directive != record.Directive) {
			return application, calculationError("同一输入存在不一致的现行原件")
		}
		identities[record.ID] = record
		if record.Directive == StopInput {
			key.stop = record.Window
		}
		if original, ok := seen[key]; ok {
			if original != record {
				return application, calculationError("同一输入存在不一致的现行原件")
			}
			continue
		}
		seen[key] = record
		if record.Directive == StopInput {
			application.Stops = append(application.Stops, record)
		} else {
			unique = append(unique, record)
		}
	}
	overrides := map[string][]foundation.Period{}
	for _, record := range unique {
		if slices.ContainsFunc(application.Stops, func(stop InputOccurrence) bool { return stop.Window.Includes(record.BusinessAt) }) {
			application.Suppressed = append(application.Suppressed, record)
			continue
		}
		switch record.Directive {
		case AddInput, ZeroInput:
		case OverrideInput:
			if record.OverrideTarget == "" || slices.ContainsFunc(overrides[record.OverrideTarget], record.Window.Overlaps) {
				return application, foundation.Fail(409, "M10_OVERRIDE_CONFLICT", "同一普通计薪目标已有重叠覆盖")
			}
			overrides[record.OverrideTarget] = append(overrides[record.OverrideTarget], record.Window)
		default:
			return application, calculationError("请选择有效的一次计薪指令")
		}
		application.Applied = append(application.Applied, record)
	}
	return application, nil
}

// OrdinaryWindows keeps the portions of an ordinary instance not affected by
// a stop or an applicable replacement of that instance.
func (application InputApplication) OrdinaryWindows(target string, window foundation.Period) []foundation.Period {
	var blocked []foundation.Period
	for _, stop := range application.Stops {
		if stop.Window.Overlaps(window) {
			blocked = append(blocked, stop.Window)
		}
	}
	for _, input := range application.Applied {
		if input.Directive == OverrideInput && input.OverrideTarget == target && input.Window.Overlaps(window) {
			blocked = append(blocked, input.Window)
		}
	}
	var dates []string
	for _, period := range blocked {
		dates = append(dates, period.From, period.Until)
	}
	return slices.DeleteFunc(window.Split(dates), func(part foundation.Period) bool {
		return slices.ContainsFunc(blocked, func(period foundation.Period) bool { return period.Includes(part.From) })
	})
}
