package postgres

import (
	"errors"
	"fmt"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestOnlyLocalChoicesMayBeSuppressed(t *testing.T) {
	for _, d := range []error{denied(), NoEmployment(), protectedOriginal} {
		if !unavailable(fmt.Errorf("choice: %w", d)) {
			t.Fatal(d)
		}
		for _, other := range []error{pending(), f.Fail(409, "M11_NO_EMPLOYMENT", "private"), f.Fail(403, "M11_ACCESS", "private"), f.Fail(404, "STATUTORY_ORIGINAL", "private")} {
			for _, failure := range []error{other, errors.Join(other, d), errors.Join(d, other)} {
				if unavailable(failure) {
					t.Fatal("masked an unknown", failure)
				}
				safe := VerificationFailure(failure)
				var detail *f.Fault
				if !errors.As(safe, &detail) || detail.Code != "M11_VERIFICATION" || !errors.Is(safe, failure) || unavailable(safe) || p.IsAdoptionChanged(safe) {
					t.Fatal("failure boundary", safe)
				}
			}
		}
	}
}

func TestVerificationAuthentication(t *testing.T) {
	denied := f.Fail(401, "AUTH_REQUIRED", "private")
	other := errors.New("private")
	for _, c := range []struct {
		err  error
		want int
	}{
		{f.Fail(401, "UNKNOWN", "private"), 503},
		{fmt.Errorf("dependency: %w", f.Fail(401, "UNKNOWN", "private")), 503},
		{fmt.Errorf("source: %w", errors.Join(denied, fmt.Errorf("nested: %w", errors.Join(denied, denied)))), 401},
		{errors.Join(fmt.Errorf("nested: %w", errors.Join(other, denied)), denied), 503},
		{denied, 401}, {errors.Join(denied, fmt.Errorf("source: %w", denied)), 401},
		{errors.Join(denied, other), 503}, {errors.Join(other, denied), 503},
		{errors.Join(denied, errors.Join(denied, other)), 503}, {errors.Join(denied, f.Fail(401, "other", "private")), 503},
	} {
		var fault *f.Fault
		err := VerificationFailure(c.err)
		if !errors.As(err, &fault) || fault.Status != c.want || fault == denied || !errors.Is(err, c.err) {
			t.Fatal(c.err, err)
		}
	}
}

func TestPayrollAssessmentSelection(t *testing.T) {
	if ok, err := assessmentEligible(nil); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, err := range []error{pending(), denied(), NoEmployment(), protectedOriginal, p.AdoptionChanged()} {
		if ok, e := assessmentEligible(fmt.Errorf("assessment: %w", err)); ok || e != nil {
			t.Fatal(err, ok, e)
		}
	}
	for _, err := range []error{errors.Join(pending(), denied()), errors.Join(p.AdoptionChanged(), errors.New("late")), f.Fail(409, "M11_PENDING", "private"), f.Fail(403, "M11_ACCESS", "private"), VerificationFailure(pending()), f.Fail(409, "M10_INCOME_BUSY", "busy")} {
		if ok, e := assessmentEligible(err); ok || e != err {
			t.Fatal(err, ok, e)
		}
	}
}

func TestAssessmentSelectionRequiresDirectDecision(t *testing.T) {
	if !IsAssessmentSelection(assessmentSelection) {
		t.Fatal("lost direct selection decision")
	}
	private := f.Fail(409, "M11_ASSESSMENT_SELECTION", "请按原件选择评估记录")
	for _, e := range []error{nil, private, denied(), pending(), NoEmployment(), protectedOriginal,
		fmt.Errorf("dependency: %w", assessmentSelection), errors.Join(assessmentSelection), errors.Join(assessmentSelection, private), errors.Join(private, assessmentSelection), VerificationFailure(assessmentSelection)} {
		if IsAssessmentSelection(e) {
			t.Fatalf("inferred decision from %T", e)
		}
	}
}
