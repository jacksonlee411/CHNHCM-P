package legalentity

import (
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func TestStatutoryPrincipalAndAssignmentDiffer(t *testing.T) {
	period := f.Period{From: "2025-01-01", Until: "2026-01-01"}
	for _, role := range []string{"withholding", "contribution", "employer"} {
		in := org.PurposeCheck{Period: period, Role: role, Expected: "V1"}
		entities := []ActiveRecord{{Period: period, Revision: "E1", Active: true}}
		rows := []org.LegalPurpose{{Period: period, Role: role, Kind: "declaration", Revision: "D1", RequireBU: true, RequireLocation: true}}
		got, err := ResolveStatutoryPrincipal(in, "E", "V1", entities, rows)
		if err != nil || len(got) != 1 || got[0].Declaration != "D1" || len(got[0].Bindings) != 0 {
			t.Fatal(got, err)
		}
		if _, err = ResolvePurpose(in, "E", "V1", entities, rows); err == nil {
			t.Fatal("personal missing bindings")
		}
		if _, err = ResolveStatutoryPrincipal(in, "E", "V2", entities, rows); err == nil {
			t.Fatal("changed version")
		}
		if _, err = ResolveStatutoryPrincipal(in, "E", "V1", entities, nil); err == nil {
			t.Fatal("missing declaration")
		}
		if _, err = ResolveStatutoryPrincipal(in, "E", "V1", nil, rows); err == nil {
			t.Fatal("inactive entity")
		}
		in.BU, in.Location = "BU", "L"
		if _, err = ResolveStatutoryPrincipal(in, "E", "V1", entities, rows); err == nil {
			t.Fatal("principal cannot validate a binding")
		}
		rows = append(rows, org.LegalPurpose{Period: period, Role: role, Kind: "bu", Revision: "B1", Target: "BU"}, org.LegalPurpose{Period: period, Role: role, Kind: "location", Revision: "L1", Target: "L"})
		got, err = ResolvePurpose(in, "E", "V1", entities, rows)
		if err != nil || len(got) != 1 || len(got[0].Bindings) != 2 {
			t.Fatal(got, err)
		}
	}
}

func TestEmployerSelectionRequiresOwnDeclaration(t *testing.T) {
	period := f.Period{From: "2025-01-01", Until: "2025-09-01"}
	in := org.PurposeCheck{Period: period, Role: "employer"}
	entities := []ActiveRecord{{Period: period, Revision: "E", Active: true}}
	rows := []org.LegalPurpose{{Period: period, Role: "contribution", Kind: "declaration", Revision: "C"}}
	if _, err := ResolveStatutoryPrincipal(in, "S", "V", entities, rows); err == nil {
		t.Fatal("substituted a contribution declaration")
	}
	rows = append(rows, org.LegalPurpose{Period: period, Role: "employer", Kind: "declaration", Revision: "H"})
	got, err := ResolveStatutoryPrincipal(in, "S", "V", entities, rows)
	if err != nil || len(got) != 1 || got[0].Declaration != "H" {
		t.Fatal(got, err)
	}
	in.Role = "payment"
	if _, err = ResolveStatutoryPrincipal(in, "S", "V", entities, append(rows, org.LegalPurpose{Period: period, Role: "payment", Kind: "declaration", Revision: "P"})); err == nil {
		t.Fatal("unrelated configuration purpose")
	}
}
