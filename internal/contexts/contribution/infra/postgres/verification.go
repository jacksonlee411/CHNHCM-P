package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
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
	return v != nil && (v.Status == 403 && v.Code == "CONTRIBUTION_DENIED" || v.Status == 404 && v.Code == "CONTRIBUTION_UNAVAILABLE")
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
	if v := singleFault(e.cause); v != nil && v.Status == 401 {
		return []error{f.Fail(401, "AUTH_REQUIRED", "请重新登录"), e.cause}
	}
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
	// Only a completed CheckAdoption can assert a change. An identical
	// error returned by a dependency remains a verification failure.
	if p.IsAdoptionChanged(err) {
		return verificationFailure{err}
	}
	if v := singleFault(err); v != nil && v == access.ErrReadScopeChanged {
		return err
	}
	var fault *f.Fault
	if !errors.As(err, &fault) {
		return err
	}
	return verificationFailure{err}
}

func expiredAccess(err error) bool {
	v := singleFault(err)
	return v != nil && v.Status == 403 && v.Code == "ACCESS_DENIED"
}
func accessFailure(err error) error {
	if expiredAccess(err) {
		return err
	}
	return dependencyFailure(err)
}

func personUnavailable(err error) bool {
	v := singleFault(err)
	return v != nil && v.Status == 404 && v.Code == "STATUTORY_PERSON"
}
func personFailure(err error) error {
	if personUnavailable(err) {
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

// Each operation has one transaction. Keep the first version, not the
// identity payload. Nested calls share this check but still read the source
// again, including its retention deadline.
type checkedIdentities struct {
	person.StatutoryIdentities
	versions   map[string]string
	expired    map[string]bool
	continuity map[[3]string]bool
}

func (s Store) checkIdentities() *Store {
	if s.purposeVersions == nil {
		s.purposeVersions = make(map[string][2]string)
	}
	if _, ok := s.People.(*checkedIdentities); !ok && s.People != nil {
		s.People = &checkedIdentities{StatutoryIdentities: s.People, versions: make(map[string]string), expired: make(map[string]bool)}
	}
	return &s
}
func (c *checkedIdentities) StatutoryPerson(ctx context.Context, id string) (person.Summary, error) {
	v, err := c.StatutoryIdentities.StatutoryPerson(ctx, id)
	if err != nil {
		if personUnavailable(err) {
			c.expired[id] = true
		}
		return person.Summary{}, err
	}
	if c.expired[id] || v.ID != id || !ids(v.SourceVersion) || c.versions[id] != "" && c.versions[id] != v.SourceVersion {
		return person.Summary{}, verificationFailure{}
	}
	c.versions[id] = v.SourceVersion
	return v, nil
}

// Share only a completed proof within this operation. The actual current
// identity and the ordinary retention deadline are still checked on every
// call to StatutoryPerson, including at the end of the operation.
func (c *checkedIdentities) SameStatutoryIdentity(ctx context.Context, id, original, head string) (bool, error) {
	if c.versions[id] != head || c.expired[id] {
		return false, verificationFailure{}
	}
	key := [3]string{id, original, head}
	if same, ok := c.continuity[key]; ok {
		return same, nil
	}
	same, err := c.StatutoryIdentities.SameStatutoryIdentity(ctx, id, original, head)
	if err != nil {
		return false, err
	}
	if c.continuity == nil {
		c.continuity = make(map[[3]string]bool)
	}
	c.continuity[key] = same
	return same, nil
}

// Only completed business checks produce a changed-adoption conclusion.
// Preserve public refusals and retry causes, and keep a joined provider
// fault from becoming the public error of a read or a posting.
func adoptionFailure(err error) error {
	if err == nil {
		return nil
	}
	switch err.(type) {
	case verificationFailure, incompleteSource:
		return err
	}
	if p.IsAdoptionChanged(err) || singleFault(err) == nil {
		return dependencyFailure(err)
	}
	return err
}
