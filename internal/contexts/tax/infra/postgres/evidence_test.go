package postgres

import (
	"math"
	"testing"
)

func TestDeductionEvidence(t *testing.T) {
	v := deductionEvidence{category: "additional", item: "elderCare", beneficiary: "parent", person: "employee", share: 10000, monthly: 300000, ceiling: 300000}
	if !v.eligible() {
		t.Fatal("verified monthly allowance rejected")
	}
	for name, mutate := range map[string]func(*deductionEvidence){
		"over":        func(v *deductionEvidence) { v.monthly++ },
		"share":       func(v *deductionEvidence) { v.share = 5000 },
		"used":        func(v *deductionEvidence) { v.enjoyed = 1 },
		"unknown":     func(v *deductionEvidence) { v.item = "unknown" },
		"annual":      func(v *deductionEvidence) { v.item = "majorMedical" },
		"missing":     func(v *deductionEvidence) { v.ceiling = 0 },
		"zero":        func(v *deductionEvidence) { v.monthly = 0 },
		"falseNone":   func(v *deductionEvidence) { v.category = "none" },
		"beneficiary": func(v *deductionEvidence) { v.beneficiary = " " },
	} {
		t.Run(name, func(t *testing.T) {
			w := v
			mutate(&w)
			if w.eligible() {
				t.Fatal("unsupported proof accepted")
			}
		})
	}
	v.share, v.enjoyed, v.monthly = 5000, 10000, 140000
	if !v.eligible() {
		t.Fatal("partial entitlement rejected")
	}
	v.ceiling, v.share, v.enjoyed, v.monthly = math.MaxInt64, 10000, 0, math.MaxInt64
	if !v.eligible() {
		t.Fatal("overflow at upper bound")
	}
	if !(deductionEvidence{category: "none", item: "none", person: "p", beneficiary: "p", share: 10000}).eligible() {
		t.Fatal("explicit none rejected")
	}
}
