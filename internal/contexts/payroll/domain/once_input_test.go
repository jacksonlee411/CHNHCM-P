package domain

import (
	"slices"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

func TestOnceInputStopsOnlyApplicableWindows(t *testing.T) {
	month := foundation.Period{From: "2027-04-01", Until: "2027-05-01"}
	early := foundation.Period{From: month.From, Until: "2027-04-16"}
	late := foundation.Period{From: early.Until, Until: month.Until}
	stop := InputOccurrence{ID: "stop", Revision: "first", BusinessAt: early.From, Directive: StopInput, Window: early}
	add := InputOccurrence{ID: "add", Revision: "first", BusinessAt: "2027-04-20", Directive: AddInput, Window: late}
	application, err := ApplyInputDirectives([]InputOccurrence{add, stop, add})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(application.Applied, []InputOccurrence{add}) || !slices.Equal(application.OrdinaryWindows("regular", month), []foundation.Period{late}) {
		t.Fatalf("early stop changed late input or ordinary period: %+v", application)
	}
	stop.Window = month
	application, err = ApplyInputDirectives([]InputOccurrence{stop, add})
	if err != nil || len(application.Applied) != 0 || len(application.OrdinaryWindows("regular", month)) != 0 {
		t.Fatalf("whole-period stop must suppress all occurrences: %+v, %v", application, err)
	}
	if !slices.Equal(application.Suppressed, []InputOccurrence{add}) {
		t.Fatal("suppressed occurrence must keep its original identity")
	}
}

func TestOnceInputZeroAndIndependentOverride(t *testing.T) {
	period := foundation.Period{From: "2027-06-01", Until: "2027-07-01"}
	first := InputOccurrence{ID: "override", Revision: "first", BusinessAt: period.From, Directive: OverrideInput, Window: period, OverrideTarget: "regular"}
	zero := InputOccurrence{ID: "zero", Revision: "first", BusinessAt: period.From, Directive: ZeroInput, Window: period}
	application, err := ApplyInputDirectives([]InputOccurrence{first, zero})
	if err != nil || !slices.Equal(application.Applied, []InputOccurrence{first, zero}) {
		t.Fatalf("zero and override should produce independent occurrences: %+v, %v", application, err)
	}
	if len(application.OrdinaryWindows("regular", period)) != 0 || len(application.OrdinaryWindows("other", period)) != 1 {
		t.Fatal("override affected the wrong ordinary occurrence")
	}
	second := first
	second.ID = "different"
	for _, order := range [][]InputOccurrence{{first, second}, {second, first}} {
		if _, err := ApplyInputDirectives(order); err == nil {
			t.Fatal("overlapping replacements must be rejected independently of order")
		}
	}
	value, err := AddInput.Value(InputValue{Rate: "25.50", Units: "22", Unit: "DAY"}, "DAY")
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, value, "561")
	if _, err := ZeroInput.Value(InputValue{Amount: "0"}, ""); err == nil {
		t.Fatal("explicit zero should not accept an input amount")
	}
}
