package public

import (
	"context"
	"errors"
	"fmt"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestStatutoryPurposeOnlyRecognizesSingleCause(t *testing.T) {
	gap := StatutoryPurposeInapplicable()
	outer := fmt.Errorf("read: %w", fmt.Errorf("purpose: %w", gap))
	var fault *f.Fault
	if !IsStatutoryPurposeInapplicable(gap) || !IsStatutoryPurposeInapplicable(outer) || !errors.As(outer, &fault) || *fault != *f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "当前安排不满足办理条件") {
		t.Fatal(outer)
	}
	for _, err := range []error{nil, fault, errors.New(gap.Error()), errors.Join(gap), errors.Join(gap, context.Canceled), fmt.Errorf("read: %w", errors.Join(context.Canceled, outer)), fmt.Errorf("%w %w", gap, fault)} {
		if IsStatutoryPurposeInapplicable(err) {
			t.Fatal("unexpected qualification exclusion", err)
		}
	}
}
