package public_test

import (
	"errors"
	"fmt"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestAdoptionChangeIsSingleCause(t *testing.T) {
	e := p.ChangedAdoption()
	wrapped := fmt.Errorf("use: %w", fmt.Errorf("line: %w", e))
	var fault *f.Fault
	if !p.IsAdoptionChanged(e) || !p.IsAdoptionChanged(wrapped) || !errors.As(wrapped, &fault) || fault.Status != 409 {
		t.Fatal(wrapped)
	}
	other := f.Fail(409, "CONTRIBUTION_CHANGED", "")
	for _, err := range []error{nil, other, errors.Join(e), errors.Join(e, other), fmt.Errorf("read: %w", errors.Join(other, wrapped)), fmt.Errorf("%w and %w", wrapped, other)} {
		if p.IsAdoptionChanged(err) {
			t.Fatalf("unexpected change: %v", err)
		}
	}
}
