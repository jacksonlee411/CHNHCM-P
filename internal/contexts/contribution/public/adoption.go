package public

import (
	"errors"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// A confirmed difference has the same refusal semantics for a new payment
// as any other conflict. Only historical readers need to distinguish it.
type changedAdoption struct{}

func (changedAdoption) Error() string { return "CONTRIBUTION_CHANGED" }
func (e changedAdoption) Unwrap() error {
	return f.Fail(409, e.Error(), "参缴原采用已变化，请重新核对")
}

// ChangedAdoption is emitted by M12 after completing CheckAdoption.
func ChangedAdoption() error { return changedAdoption{} }

// IsAdoptionChanged applies only to the original result of CheckAdoption.
// A joined error could include a failed verification. Never classify it by
// matching one cause, a public status, or a similarly named fault.
func IsAdoptionChanged(err error) bool {
	for err != nil {
		if _, ok := err.(changedAdoption); ok {
			return true
		}
		err = errors.Unwrap(err)
	}
	return false
}
