package application

import (
	"slices"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"encoding/json"
)

func TestRegularBindings(t *testing.T) {
	for _, tc := range []struct {
		kind, action, read, write string
		want                      bool
	}{
		{"tax_principal", "tax.setup.read", "taxSetup", "", true},
		{"tax_principal", "tax.setup", "", "taxSetup", true},
		{"tax_withholding", "tax.setup.read", "taxSetup", "", false},
		{"tax_withholding_all", "tax.identity", "", "taxBasis", true},
		{"tax_withholding", "tax.recognize", "", "", true},
		{"tax_withholding", "tax.read", "taxOpening", "", false},
		{"tax_withholding", "tax.correct", "", "taxOpening", true},
		{"contribution_principal", "contribution.setup", "", "contributionSetup", true},
		{"contribution_account_all", "contribution.determine", "", "", true},
		{"contribution_account", "contribution.read", "contributionEmployerAmount", "", false},
		{"contribution_account", "contribution.read", "employerAmount", "", false},
		{"contribution_account", "contribution.enroll", "", "contributionBasis", true},
		{"enterprise", "tax.assess", "amount", "", true},
		{"enterprise", "tax.evaluate", "", "", false},
		{"enterprise", "payroll.reverse", "amount", "", false},
		{"payroll_attribution", "payroll.reverse", "amount", "", true},
		{"payroll_attribution", "payroll.accumulator.correct", "amount", "", true},
		{"payroll_attribution", "payroll.accumulator.read", "", "", false},
	} {
		fields := access.Definition{}
		if tc.read != "" {
			fields.Read = []string{tc.read}
		}
		if tc.write != "" {
			fields.Write = []string{tc.write}
		}
		if got := ValidPublication(access.Definition{Actions: []string{tc.action}}, access.Definition{TargetKind: tc.kind}, fields); got != tc.want {
			t.Errorf("%+v allowed=%v", tc, got)
		}
	}
	for _, raw := range []string{`{"statutoryPersonId":null}`, `{"statutoryPersonId":""}`, `{"statutoryAt":null}`, `{"statutoryAt":""}`} {
		var d access.Definition
		if json.Unmarshal([]byte(raw), &d) == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestStatutoryCompleteGrant(t *testing.T) {
	id := foundation.NewID
	f := access.StatutoryFact{InstanceID: id(), EnterpriseID: id(), PersonID: id(), ScopeKind: "tax_withholding", ScopeID: id(), BusinessAt: "2025-07-01", Period: foundation.Period{From: "2025-07-01"}, SourceVersion: id()}
	in := access.Intent{Action: "tax.correct", EnterpriseID: f.EnterpriseID, Kind: "statutory", Statutory: &f, Fields: []string{"taxOpening", "taxBasis"}}
	grant := access.Grant{ID: id(), ScopeID: id(), StatutoryTargetID: f.ScopeID, StatutoryPersonID: f.PersonID, ScopeKind: f.ScopeKind, Action: in.Action, WriteFields: []string{"taxBasis"}}
	other := grant
	other.ID = id()
	other.WriteFields = []string{"taxOpening"}
	allowed := func(grants ...access.Grant) bool {
		return DecideStatutory(grants, f.InstanceID, in.EnterpriseID, in).Allowed
	}
	if allowed(grant, other) {
		t.Fatal("joined split fields")
	}
	grant.WriteFields = slices.Clone(in.Fields)
	if !allowed(grant) {
		t.Fatal("complete grant denied")
	}
	for _, bad := range [][]string{nil, {"taxBasis", "taxBasis"}, {"taxOpening", "amount"}, {"taxOpening", "taxBasis", "taxBasis"}} {
		in.Fields = bad
		if allowed(grant) {
			t.Fatal("invalid changes", bad)
		}
	}
	in.Fields = []string{"taxOpening"}
	if !allowed(grant) {
		t.Fatal("subset denied")
	}
	f.Revision = id()
	if allowed(grant) {
		t.Fatal("unpaired original")
	}
	f.RecordID = id()
	in.PermissionOnly = true
	if allowed(grant) {
		t.Fatal("discarded evidence")
	}
	in.PermissionOnly = false
	f.PersonID = id()
	if allowed(grant) {
		t.Fatal("other person")
	}
	grant.ScopeKind = "tax_withholding_all"
	grant.StatutoryPersonID = ""
	if !allowed(grant) {
		t.Fatal("explicit all denied")
	}
	f.PersonID = ""
	if allowed(grant) {
		t.Fatal("missing target person")
	}
}
