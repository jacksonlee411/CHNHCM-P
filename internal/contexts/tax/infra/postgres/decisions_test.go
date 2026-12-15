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
