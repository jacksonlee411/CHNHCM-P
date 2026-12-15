package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"errors"
)

// Inspect a single fault only. errors.As alone can select just the first
// cause of a join, hiding a later failure behind a legitimate refusal.
func singleFault(err error) *f.Fault {
	for err != nil {
		if v, ok := err.(*f.Fault); ok {
			return v
		}
		err = errors.Unwrap(err)
	}
	return nil
}

func unavailable(err error) bool {
	v := singleFault(err)
	return v != nil && (v.Status == 403 && (v.Code == "CONTRIBUTION_DENIED" || v.Code == "ACCESS_DENIED") || v.Status == 404 && v.Code == "CONTRIBUTION_UNAVAILABLE")
}

func inapplicable(err error) bool {
	if unavailable(err) {
		return true
	}
	v := singleFault(err)
	if v == nil || v.Status != 409 {
		return false
	}
	switch v.Code {
	case "CONTRIBUTION_CHANGED", "CONTRIBUTION_ENROLLMENT", "CONTRIBUTION_POLICY", "CONTRIBUTION_BALANCE", "CONTRIBUTION_PRECISION":
		return true
	}
	return false
}

func sourceFailure(err, masked error) error {
	if inapplicable(err) {
		return masked
	}
	return err
}

// Keep the provider cause for internal matching and retries. The first
// public fault contains no private identifier, label or provider message.
type verificationFailure struct{ cause error }

func (verificationFailure) Error() string { return "CONTRIBUTION_VERIFICATION" }
func (e verificationFailure) Unwrap() []error {
	status := 503
	if v := singleFault(e.cause); v != nil && v.Status == 409 {
		status = 409
	}
	out := []error{f.Fail(status, e.Error(), "参缴依据暂时无法核实")}
	if e.cause != nil {
		out = append(out, e.cause)
	}
	return out
}

func dependencyFailure(err error) error {
	if err == nil {
		return nil
	}
	if v := singleFault(err); v != nil && (v.Status == 401 || v == access.ErrReadScopeChanged) {
		return err
	}
	var fault *f.Fault
	if !errors.As(err, &fault) {
		return err
	}
	return verificationFailure{err}
}

func accessFailure(err error) error {
	if v := singleFault(err); v != nil && v.Code == "ACCESS_DENIED" && v.Status == 403 {
		return err
	}
	return dependencyFailure(err)
}

func personFailure(err error) error {
	if v := singleFault(err); v != nil && v.Status == 404 && v.Code == "STATUTORY_PERSON" {
		return missing()
	}
	return dependencyFailure(err)
}

func (s *Store) purposeFailure(err error) error {
	if s.PurposeInapplicable != nil && s.PurposeInapplicable(err) {
		return conflict()
	}
	return dependencyFailure(err)
}
