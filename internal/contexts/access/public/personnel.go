package public

import (
	"context"
	"slices"
	"time"
)

// Personnel authorization uses its own purposes and field grants. Nested
// catalog adoptions acquire their object guard in the bound transaction.
type PersonnelGuard interface {
	Bind(context.Context) context.Context
	RecordSessionActivity(context.Context) error
}

type PersonScope struct {
	All              bool
	Include, Exclude []string
}

func (s PersonScope) Allows(id string) bool {
	return (s.All || slices.Contains(s.Include, id)) && !slices.Contains(s.Exclude, id)
}

func (s PersonScope) Available() bool {
	if s.All {
		return true
	}
	for _, id := range s.Include {
		if !slices.Contains(s.Exclude, id) {
			return true
		}
	}
	return false
}

type PersonPolicy struct {
	MaterialDays, MaterialEvidenceDays, ContactDays, ContactEvidenceDays int
	Version                                                              string
	OrdinaryDays, EvidenceDays                                           int
	ValidUntil                                                           time.Time
	AllowPermanentDecision                                               bool
}
type PersonDataPurpose struct {
	Version                    string
	ValidUntil                 time.Time
	OrdinaryDays, EvidenceDays int
}
type PersonGrant struct {
	Action, Purpose, Source, ItemID string
	Fields, IDs                     []string
	Denied                          bool
	Starts, Expires                 time.Time
}
type PersonAccess struct {
	// Each directory projection has its own time of first use, even when
	// a single request reuses the same locked rules for several people.
	CurrentDirectory func() (PersonAccess, error) `json:"-"`
	// ObserveDirectory is available only for a time-independent field
	// projection. It validates this read's database clock before use.
	ObserveDirectory func(time.Time) error `json:"-"`
	RetainUntil      func(time.Time)       `json:"-"`
	// Only projections consumed by the caller need to survive a wait before delivery.
	RetainUse  func(person, action string, fields []string) `json:"-"`
	RetainRead func(func(PersonAccess) bool)                `json:"-"`
	Principal  Principal
	Policy     PersonPolicy
	Grants     []PersonGrant
	Purposes   map[string]PersonDataPurpose
	At         time.Time
}

func PersonPurpose(action string) string {
	switch action {
	case "address-type.read", "address-type.maintain":
		return "address-types"
	case "bank.read", "bank.correct":
		return "personal-bank"
	case "health.read", "health.correct":
		return "health-summary"
	case "qualification.read", "qualification.correct":
		return "education-credentials"
	case "hire.check":
		return "hire"
	case "family.read", "family.correct":
		return "family-contact"
	case "profile.read", "profile.correct":
		return "personal-profile"
	case "read":
		return "directory"
	case "verify", "register":
		return "registration"
	case "correct":
		return "maintenance"
	case "renumber", "renumber.decide":
		return "number-decision"
	case "history.read":
		return "history"
	case "evidence.read":
		return "evidence"
	case "hold.read":
		return "preservation"
	}
	return ""
}

// A single allow must cover every requested field. A denial of any requested
// field removes its entire scope from this projection.
func (a PersonAccess) Scope(action string, fields ...string) PersonScope {
	s := a.scope("", "", action, fields...)
	if action == "read" && a.RetainRead != nil && s.Available() {
		a.RetainRead(func(live PersonAccess) bool {
			still := live.scope("", "", action, fields...)
			if s.All {
				return still.All && !slices.ContainsFunc(still.Exclude, func(id string) bool { return !slices.Contains(s.Exclude, id) })
			}
			return !slices.ContainsFunc(s.Include, func(id string) bool { return s.Allows(id) && !still.Allows(id) })
		})
	}
	return s
}

// A detail depends on this person, whereas a directory page consumes its whole SQL scope.
func (a PersonAccess) Allows(action, person string, fields ...string) bool {
	return a.allowed(person, "", "", action, fields...)
}
func (a PersonAccess) allowed(person, version, item, action string, fields ...string) bool {
	ok := a.scope(version, item, action, fields...).Allows(person)
	if ok && (action == "register" || action == CheckHireIdentity) && a.RetainUse != nil {
		a.RetainUse(person, action, fields)
	}
	if ok && action == "read" && a.RetainRead != nil {
		a.RetainRead(func(live PersonAccess) bool {
			return live.scope(version, item, action, fields...).Allows(person)
		})
	}
	return ok
}
func (a PersonAccess) CanReadDirectory() bool {
	available := func(current PersonAccess) bool { return current.scope("", "", "read", "name", "number").Available() }
	ok := available(a)
	if ok && a.RetainRead != nil {
		a.RetainRead(available)
	}
	return ok
}
func (a PersonAccess) EvidenceAllowed(id, version, action, field string) bool {
	return version != "" && a.allowed(id, version, "", action, field)
}
func (a PersonAccess) ItemAllowed(person, item, action string, fields ...string) bool {
	return a.allowed(person, "", item, action, fields...)
}
func (a PersonAccess) ItemWritable(person, item string, fields ...string) bool {
	return a.allowed(person, "", item, "profile.correct", fields...)
}
func (a PersonAccess) scope(version, item, action string, fields ...string) PersonScope {
	s := PersonScope{Include: []string{}, Exclude: []string{}}
	purpose := PersonPurpose(action)
	if purpose == "personal-bank" || purpose == "health-summary" {
		p, ok := a.Purposes[purpose]
		if !ok || (!p.ValidUntil.IsZero() && !a.At.Before(p.ValidUntil)) {
			return s
		}
	}
	for _, g := range a.Grants {
		if g.ItemID != "" && g.ItemID != item {
			continue
		}
		if g.Source != version && !(g.Denied && g.Source == "") {
			continue
		}
		if g.Action != action || g.Purpose != purpose || a.At.Before(g.Starts) || (!g.Expires.IsZero() && !a.At.Before(g.Expires)) {
			continue
		}
		complete, overlap := true, len(g.Fields) == 0
		for _, f := range fields {
			has := slices.Contains(g.Fields, f)
			complete = complete && has
			overlap = overlap || has
		}
		if g.Denied && overlap {
			if g.IDs == nil {
				return PersonScope{}
			}
			s.Exclude = append(s.Exclude, g.IDs...)
		} else if !g.Denied && complete {
			if g.IDs == nil {
				s.All = true
			} else {
				s.Include = append(s.Include, g.IDs...)
			}
		}
	}
	return s
}

// Explicit synthetic profile grants use the same field identifiers as the command and projection.
var PersonalProfileFields = []string{"formerName", "birthDate", "gender", "maritalStatus", "nationality", "ethnicity", "nativePlace", "birthPlace", "householdCategory", "householdNature", "politicalStatus", "documentKind", "documentName", "issuingCountry", "issuer", "issueDate", "expiryDate", "longTerm", "documentPrimary", "contactPurpose", "contactPrimary"}
