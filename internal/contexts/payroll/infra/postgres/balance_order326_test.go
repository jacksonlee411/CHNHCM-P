package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

type openingProbe326 struct {
	a.Guard
	visits []string
	fault  error
}

func (g *openingProbe326) Decide(_ context.Context, in a.Intent) (a.Decision, error) {
	g.visits = append(g.visits, in.Action+"/"+in.PayrollAssignment)
	if in.Action == "payroll.read" {
		if in.PayrollAssignment == "secondary" && g.fault != nil {
			return a.Decision{}, g.fault
		}
		return a.Decision{Allowed: true, ReadFields: []string{"amount"}}, nil
	}
	return a.Decision{}, nil
}
func TestOpeningAccessOrder326(t *testing.T) {
	var scope openingScope
	for _, id := range []string{"main", "secondary"} {
		scope = append(scope, openingShare{assignment: id, AttributionSegment: p.AttributionSegment{Payer: "payer", Definition: "monthly", Group: id}})
	}
	for _, failure := range []error{errors.New("second wage unavailable"), nil} {
		probe := &openingProbe326{fault: failure}
		ok, err := scope.allowed(context.Background(), &unit{guard: probe}, "opening")
		want := []string{"payroll.read/main", "payroll.read/secondary"}
		if failure == nil {
			want = append(want, "payroll.accumulator.read/main")
		}
		if ok || !errors.Is(err, failure) || !reflect.DeepEqual(want, probe.visits) {
			t.Fatal(ok, err, probe.visits)
		}
	}
}
