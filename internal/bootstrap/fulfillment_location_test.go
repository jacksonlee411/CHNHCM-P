package bootstrap

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"testing"
)

func TestFulfillmentLocation(t *testing.T) {
	v := p.Settlement{Month: "2025-08", Period: "aug", Trials: []p.Trial{{Assignment: "J1"}, {Assignment: "J2"}}}
	for _, q := range []string{"", "month=2025-08&periodId=aug&assignmentId=J2", "assignmentId=J1"} {
		if err := checkFulfillmentLocation(q, v); err != nil {
			t.Fatal(q, err)
		}
	}
	for _, q := range []string{"month=", "month=2025-07", "periodId=jul", "assignmentId=J3", "assignmentId=J1&assignmentId=J2", "month=%xx"} {
		if checkFulfillmentLocation(q, v) == nil {
			t.Fatal(q)
		}
	}
}
