package postgres

import (
	"slices"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestBenefitEnrollmentRechecksOnlyUsedRights(t *testing.T) {
	person := access.BenefitEnrollmentPerson{InstanceID: foundation.NewID(), EnterpriseID: foundation.NewID(), PersonID: foundation.NewID()}
	fields := []string{access.BenefitEnrollmentOptionField, access.BenefitEnrollmentPeriodField}
	read := access.Grant{ScopeKind: access.BenefitEnrollmentScope, ScopeID: person.PersonID, Action: access.BenefitEnrollmentRead, ReadFields: fields}
	audit := read
	audit.ReadFields = append(slices.Clone(fields), access.BenefitEnrollmentAuditField)
	create := access.Grant{ScopeKind: read.ScopeKind, ScopeID: read.ScopeID, Action: access.BenefitEnrollmentCreate, WriteFields: fields}
	other := access.Grant{ScopeKind: "enterprise", ScopeID: person.EnterpriseID, Action: "payroll.read", ReadFields: []string{"amount"}}
	for _, tc := range []struct {
		name             string
		used             string
		expiring         access.Grant
		keepRead, reject bool
	}{
		{"last read expires during lookup", "people", read, false, true},
		{"optional audit expires during lookup", "people", audit, true, false},
		{"unrelated payroll grant expires", "people", other, true, false},
		{"read expires during option selection", "options", read, false, true},
		{"create expires during option selection", "options", create, true, true},
		{"create expires during replay", "replay", create, true, true},
		{"audit expires after original projection", "original", audit, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			end := start.Add(time.Hour)
			g := &guard{p: access.Principal{InstanceID: person.InstanceID}, sourceEnterprise: person.EnterpriseID,
				windows: []timedGrant{{permission: tc.expiring, until: end}}}
			if tc.keepRead {
				g.windows = append(g.windows, timedGrant{permission: read})
			}
			if tc.expiring.Action != access.BenefitEnrollmentCreate {
				g.windows = append(g.windows, timedGrant{permission: create})
			}
			g.selectAt(start)
			var allowed bool
			var err error
			switch tc.used {
			case "people":
				var ids []string
				ids, err = g.benefitEnrollmentPersonIDs(t.Context(), person.EnterpriseID)
				allowed = slices.Equal(ids, []string{person.PersonID})
			case "options":
				allowed, err = access.BenefitEnrollmentCreateOptionsAccess(t.Context(), g, person, "2027-06-01")
			case "replay":
				allowed, err = access.BenefitEnrollmentCommandEntry(t.Context(), g, create.Action, person)
			case "original":
				fact := access.BenefitEnrollmentFact{BenefitEnrollmentTarget: access.BenefitEnrollmentTarget{BenefitEnrollmentPerson: person,
					OptionID: foundation.NewID(), Effective: foundation.Period{From: "2027-06-01"}}, EnrollmentID: foundation.NewID(),
					Revision: foundation.NewID(), BusinessAt: "2027-06-01", Original: true}
				var d access.Decision
				d, err = access.BenefitEnrollmentAccess(t.Context(), g, read.Action, fact, nil)
				allowed = d.Allowed && slices.Contains(d.ReadFields, access.BenefitEnrollmentAuditField)
			}
			if err != nil || !allowed {
				t.Fatalf("precondition before expiry: allowed=%v, err=%v", allowed, err)
			}
			g.selectAt(end)
			g.changedWindow = true
			if err := g.ValidateUse(); (err != nil) != tc.reject {
				t.Fatalf("commit expected rejection=%v, got %v", tc.reject, err)
			}
		})
	}
}
