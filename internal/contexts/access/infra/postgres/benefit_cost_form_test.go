package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestBenefitCostFormEmployerRead(t *testing.T) {
	ctx := t.Context()
	target := a.PayrollOriginTarget{InstanceID: f.NewID(), EnterpriseID: f.NewID(), AssignmentID: f.NewID(),
		AssignmentRevision: f.NewID(), PersonID: f.NewID(), Month: "2027-04", Kind: "deduction"}
	amounts := []string{a.DeductionAmountField, a.EmployerAmountField}
	read := a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: a.DeductionRead, ReadFields: amounts}
	confirm := a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: a.DeductionConfirm, WriteFields: amounts}
	personal, employerOnly, audit, other, enterprise := read, read, read, read, read
	personal.ReadFields, employerOnly.ReadFields = amounts[:1], amounts[1:]
	audit.ReadFields = []string{a.DeductionAmountField, "sourceAudit"}
	other.ScopeID = f.NewID()
	enterprise.ScopeKind, enterprise.ScopeID = "enterprise", target.EnterpriseID
	guardFor := func(grants ...a.Grant) *guard {
		return &guard{p: a.Principal{InstanceID: target.InstanceID}, sourceEnterprise: target.EnterpriseID, grants: grants}
	}
	first := a.PayrollOriginFact{Target: target, RecordID: f.NewID(), EnrollmentID: f.NewID(),
		EnrollmentRevision: f.NewID(), BusinessAt: "2027-04-20", Purpose: a.PersonalDeduction}
	again := first
	again.PreviouslyWithdrawn, again.Revision = true, f.NewID()
	for _, tc := range []struct {
		name                     string
		grants                   []a.Grant
		personal, employer, save bool
	}{
		{"both and confirm", []a.Grant{read, confirm}, true, true, true},
		{"confirm revoked", []a.Grant{read}, true, true, false},
		{"employer read revoked", []a.Grant{personal, confirm}, true, false, false},
		{"personal read revoked", []a.Grant{confirm}, false, false, false},
		{"audit is not employer read", []a.Grant{audit, confirm}, true, false, false},
		{"invalid separate employer grant", []a.Grant{personal, employerOnly, confirm}, true, false, false},
		{"other assignment", []a.Grant{personal, other, confirm}, true, false, false},
		{"enterprise read", []a.Grant{enterprise}, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := guardFor(tc.grants...)
			entry, err := a.PayrollOriginEntry(ctx, g, a.DeductionRead, target)
			if err != nil || entry.Allowed != tc.personal || len(entry.ReadFields) != 0 {
				t.Fatalf("personal entry %+v, err %v", entry, err)
			}
			canSave, err := a.BenefitCostCommandEntry(ctx, g, a.DeductionConfirm, target, amounts)
			if err != nil || canSave != tc.save {
				t.Fatalf("confirm entry %v, err %v", canSave, err)
			}
			for _, fact := range []a.PayrollOriginFact{first, again} {
				canRead, err := a.BenefitCostFormEmployerRead(ctx, g, fact.Target, fact.Purpose)
				if err != nil || canRead != tc.employer {
					t.Fatalf("withdrawn=%v employer read=%v want=%v err=%v", fact.PreviouslyWithdrawn, canRead, tc.employer, err)
				}
				d, err := a.PayrollOriginAccess(ctx, g, a.DeductionConfirm, fact, amounts)
				if err != nil || d.Allowed != tc.save {
					t.Fatalf("withdrawn=%v confirm=%+v err=%v", fact.PreviouslyWithdrawn, d, err)
				}
			}
		})
	}
	t.Run("error is not a field denial", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if ok, err := a.BenefitCostFormEmployerRead(cancelled, guardFor(read), target, first.Purpose); ok || !errors.Is(err, context.Canceled) {
			t.Fatalf("read=%v err=%v", ok, err)
		}
	})
	t.Run("restoring read does not restore confirm or create an original", func(t *testing.T) {
		g := guardFor()
		start := time.Now()
		from := start.Add(time.Hour)
		g.windows = []timedGrant{{permission: personal}, {permission: read, from: from}}
		g.selectAt(start)
		if ok, err := a.BenefitCostFormEmployerRead(ctx, g, target, first.Purpose); ok || err != nil {
			t.Fatalf("before restoration read=%v err=%v", ok, err)
		}
		g.selectAt(from)
		if ok, err := a.BenefitCostFormEmployerRead(ctx, g, target, first.Purpose); !ok || err != nil {
			t.Fatalf("after restoration read=%v err=%v", ok, err)
		}
		if ok, err := a.BenefitCostCommandEntry(ctx, g, a.DeductionConfirm, target, amounts); ok || err != nil {
			t.Fatalf("restoring read granted confirmation: %v err=%v", ok, err)
		}
		if d, err := a.BenefitCostRead(ctx, g, first); d.Allowed || err != nil {
			t.Fatalf("read without a revision: %+v err=%v", d, err)
		}
	})
	withAudit := read
	withAudit.ReadFields = []string{a.DeductionAmountField, a.EmployerAmountField, "sourceAudit"}
	for _, tc := range []struct {
		name                 string
		permanent, temporary a.Grant
		keep                 bool
	}{
		{"employer expires", personal, read, false},
		{"both expire", other, read, false},
		{"only confirm expires", read, confirm, true},
		{"only audit expires", read, withAudit, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := guardFor()
			start := time.Now()
			end := start.Add(time.Hour)
			g.windows = []timedGrant{{permission: tc.permanent}, {permission: tc.temporary, until: end}}
			g.selectAt(start)
			if ok, err := a.BenefitCostFormEmployerRead(ctx, g, target, a.PersonalDeduction); !ok || err != nil {
				t.Fatalf("before expiry read=%v err=%v", ok, err)
			}
			g.selectAt(end)
			g.changedWindow = true
			err := g.ValidateUse()
			var fault *f.Fault
			if tc.keep && err != nil || !tc.keep && (!errors.As(err, &fault) || fault.Status != 403 || fault.Code != "ACCESS_DENIED") {
				t.Fatalf("commit expected allowed=%v, err=%v", tc.keep, err)
			}
			// Inspect the new projection in a fresh request. Reusing a failed
			// transaction must never make its previous result deliverable again.
			windows := g.windows
			g = guardFor()
			g.windows = windows
			g.selectAt(end)
			if ok, err := a.BenefitCostFormEmployerRead(ctx, g, target, a.PersonalDeduction); ok != tc.keep || err != nil {
				t.Fatalf("after expiry read=%v err=%v", ok, err)
			}
		})
	}
}
