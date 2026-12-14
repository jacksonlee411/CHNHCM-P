package application

import (
	"slices"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestBenefitEnrollmentRequiresCurrentReadAndCompletePersonDuties(t *testing.T) {
	person := access.BenefitEnrollmentPerson{InstanceID: foundation.NewID(), EnterpriseID: foundation.NewID(), PersonID: foundation.NewID()}
	other := person
	other.PersonID = foundation.NewID()
	target := access.BenefitEnrollmentTarget{BenefitEnrollmentPerson: person, OptionID: foundation.NewID(), Effective: foundation.Period{From: "2027-04-01"}}
	grant := func(action string, read, write []string) access.Grant {
		return access.Grant{ScopeKind: access.BenefitEnrollmentScope, ScopeID: person.PersonID, Action: action, ReadFields: read, WriteFields: write}
	}
	read := grant(access.BenefitEnrollmentRead, benefitEnrollmentFields, nil)
	create := grant(access.BenefitEnrollmentCreate, nil, benefitEnrollmentFields)
	option := grant(access.BenefitEnrollmentCreate, nil, []string{access.BenefitEnrollmentOptionField})
	period := grant(access.BenefitEnrollmentCreate, nil, []string{access.BenefitEnrollmentPeriodField})
	writeElsewhere := create
	writeElsewhere.ScopeID = other.PersonID
	oldDirectory := read
	oldDirectory.ScopeKind = "person"
	entry := access.Intent{Kind: "benefit-enrollment-entry", Action: access.BenefitEnrollmentRead, EnterpriseID: person.EnterpriseID,
		BenefitEnrollment: &access.BenefitEnrollmentUse{Person: person}, PermissionOnly: true}
	options := entry
	options.Kind, options.Action = "benefit-enrollment-options", access.BenefitEnrollmentCreate
	options.BenefitEnrollment = &access.BenefitEnrollmentUse{Person: person, StartOn: target.Effective.From}
	createIntent := access.Intent{Kind: "benefit-enrollment-create", Action: access.BenefitEnrollmentCreate, EnterpriseID: person.EnterpriseID,
		BenefitEnrollment: &access.BenefitEnrollmentUse{Person: person, Target: &target}}
	for _, test := range []struct {
		name    string
		intent  access.Intent
		grants  []access.Grant
		allowed bool
	}{
		{"complete read enters without an enrollment", entry, []access.Grant{read}, true},
		{"an ordinary person grant does not enter", entry, []access.Grant{oldDirectory}, false},
		{"read alone cannot list options", options, []access.Grant{read}, false},
		{"create alone cannot list options", options, []access.Grant{create}, false},
		{"split create grants cannot be combined", options, []access.Grant{read, option, period}, false},
		{"write for another person does not count", options, []access.Grant{read, writeElsewhere}, false},
		{"complete duties can list options", options, []access.Grant{read, create}, true},
		{"complete duties can create before an original exists", createIntent, []access.Grant{read, create}, true},
		{"write-only person cannot create", createIntent, []access.Grant{create}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			decision := DecideBenefitEnrollment(test.grants, person.InstanceID, person.EnterpriseID, test.intent)
			if decision.Allowed != test.allowed {
				t.Fatalf("got %+v; want allowed %v", decision, test.allowed)
			}
			if test.intent.PermissionOnly && (len(decision.ReadFields) != 0 || len(decision.WriteFields) != 0) {
				t.Fatalf("entry projected fields: %+v", decision)
			}
		})
	}

	fact := access.BenefitEnrollmentFact{BenefitEnrollmentTarget: target, EnrollmentID: foundation.NewID(), Revision: foundation.NewID(),
		BusinessAt: target.Effective.From, Original: true, Deleted: true}
	recovery := entry
	recovery.Kind, recovery.PermissionOnly = "benefit-enrollment-access", false
	recovery.BenefitEnrollment = &access.BenefitEnrollmentUse{Person: person, Fact: &fact}
	decision := DecideBenefitEnrollment([]access.Grant{read}, person.InstanceID, person.EnterpriseID, recovery)
	if !decision.Allowed || !slices.Equal(decision.ReadFields, benefitEnrollmentFields) {
		t.Fatalf("ordinary deletion original: %+v", decision)
	}
	audited := read
	audited.ReadFields = append(slices.Clone(benefitEnrollmentFields), access.BenefitEnrollmentAuditField)
	decision = DecideBenefitEnrollment([]access.Grant{audited}, person.InstanceID, person.EnterpriseID, recovery)
	if !decision.Allowed || !slices.Contains(decision.ReadFields, access.BenefitEnrollmentAuditField) {
		t.Fatalf("audited deletion original: %+v", decision)
	}
	current := fact
	current.Original, current.Deleted = false, false
	next := target
	next.Effective.Until = "2027-07-01"
	current.Proposed = &next
	correct := recovery
	correct.Action, correct.Fields = access.BenefitEnrollmentCorrect, []string{access.BenefitEnrollmentPeriodField}
	correct.BenefitEnrollment = &access.BenefitEnrollmentUse{Person: person, Fact: &current}
	grants := []access.Grant{read, grant(access.BenefitEnrollmentCorrect, nil, correct.Fields)}
	if !DecideBenefitEnrollment(grants, person.InstanceID, person.EnterpriseID, correct).Allowed {
		t.Fatal("valid correction was denied")
	}
	next.OptionID = foundation.NewID()
	if DecideBenefitEnrollment(grants, person.InstanceID, person.EnterpriseID, correct).Allowed {
		t.Fatal("correction accepted an unrelated option for the existing enrollment")
	}
}
