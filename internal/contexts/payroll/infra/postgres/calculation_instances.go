package postgres

import (
	"cmp"
	"maps"
	"reflect"
	"slices"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

type calculationInstance struct {
	window  trialProgramWindow
	element p.CalculationElement
	rule    d.CalculationRule
	bases   map[string]int
	last    int
}

// Keep contiguous uses of the same item and basis instances together across
// unrelated edits to the processing list. The members still carry each exact
// processing-list revision for its original wage slice.
func calculationInstances(windows []trialProgramWindow) ([]calculationInstance, error) {
	windows = slices.Clone(windows)
	slices.SortStableFunc(windows, func(a, b trialProgramWindow) int {
		return cmp.Or(cmp.Compare(a.parts[0].basis.Calendar.ID, b.parts[0].basis.Calendar.ID), cmp.Compare(a.parts[0].span.From, b.parts[0].span.From))
	})
	previous := map[[3]string]int{}
	var instances []calculationInstance
	for position, window := range windows {
		rules, err := compileCalculationProgram(window.program.CalculationProgramData)
		if err != nil {
			return nil, err
		}
		inOrder := make(map[string]int, len(rules))
		for i, rule := range rules {
			element := window.program.Elements[i]
			bases := make(map[string]int, len(element.Bases))
			for _, base := range element.Bases {
				bases[base.Element] = inOrder[base.Element]
			}
			key := [3]string{window.parts[0].basis.Calendar.ID, window.program.ID, element.ID}
			index, found := previous[key]
			if found {
				old := &instances[index]
				found = old.last == position-1 && sameCalculationElement(old.element, element) && reflect.DeepEqual(old.rule.Rounding, rule.Rounding) && maps.Equal(old.bases, bases)
			}
			if !found {
				index = len(instances)
				instance := window.program.ID + "/" + element.ID + "/" + window.parts[0].span.From
				instances = append(instances, calculationInstance{
					window:  trialProgramWindow{program: window.program, instance: instance, labels: make(map[string]calculationLabels)},
					element: element, rule: rule, bases: bases,
				})
				previous[key] = index
			}
			instance := &instances[index]
			instance.last = position
			instance.window.labels[window.program.Revision] = calculationLabels{code: element.Code, name: element.Name, unit: element.Unit}
			instance.window.parts = append(instance.window.parts, window.parts...)
			inOrder[element.ID] = index
		}
	}
	return instances, nil
}

func sameCalculationElement(a, b p.CalculationElement) bool {
	a.Code, a.Name = "", ""
	b.Code, b.Name = "", ""
	// A manual unit changes the accepted value on that day, not the
	// ordinary basis, coverage, or rounding of a non-measured item.
	if a.QuantityKind == "" && b.QuantityKind == "" {
		a.Unit, b.Unit = "", ""
	}
	return reflect.DeepEqual(a, b)
}
