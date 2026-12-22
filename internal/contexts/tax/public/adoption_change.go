package public

import (
	"errors"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type adoptionChange struct{}

func (adoptionChange) Error() string { return "M11_ADOPTION_CHANGED" }
func (e adoptionChange) Unwrap() error {
	return f.Fail(409, e.Error(), "已采用依据失效，请核对原件")
}

// AdoptionChanged reports a verified replacement in the adopted source chain.
func AdoptionChanged() error { return adoptionChange{} }

// IsAdoptionChanged accepts only a single cause from CheckAdoption.
func IsAdoptionChanged(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if _, ok := err.(adoptionChange); ok {
			return true
		}
	}
	return false
}
