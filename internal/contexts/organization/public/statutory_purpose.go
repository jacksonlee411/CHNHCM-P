package public

import (
	"errors"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// statutoryGap contains no dates, roles, IDs or dependency errors. Its wire
// representation deliberately matches that of an unavailable qualification.
type statutoryGap struct{}

func (statutoryGap) Error() string { return "M02_PURPOSE_UNAVAILABLE" }
func (e statutoryGap) Unwrap() error {
	return f.Fail(409, e.Error(), "当前安排不满足办理条件")
}

// StatutoryPurposeInapplicable is issued by M02 only after checking all
// required sources and the final guard.
func StatutoryPurposeInapplicable() error { return statutoryGap{} }

// IsStatutoryPurposeInapplicable is for the original CheckStatutoryPrincipal
// and CheckStatutoryPurpose errors. Never select a cause out of a multi-error.
func IsStatutoryPurposeInapplicable(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if _, ok := err.(statutoryGap); ok {
			return true
		}
	}
	return false
}
