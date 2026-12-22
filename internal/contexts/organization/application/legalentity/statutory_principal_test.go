package legalentity

import (
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"strings"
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

func TestStatutoryGapRequiresCompleteEvidence(t *testing.T) {
	source, version := f.NewID(), f.NewID()
	month := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	entity := []ActiveRecord{{Period: f.Period{From: "2020-01-01"}, Revision: f.NewID(), Active: true}}
	in := org.PurposeCheck{Role: "contribution", Period: month}
	row := func(kind, target string) org.LegalPurpose {
		return org.LegalPurpose{Period: month, ID: f.NewID(), Revision: f.NewID(), Role: in.Role, Kind: kind, Target: target, Basis: "合成依据"}
	}
	role := row("declaration", "")
	role.RequireBU, role.RequireLocation = true, true
	if got, gap, err := CheckStatutoryQualification(in, source, version, entity, []org.LegalPurpose{role}, true, nil); err != nil || gap || len(got) != 1 || got[0].Declaration != role.Revision || len(got[0].Bindings) != 0 {
		t.Fatal(got, gap, err)
	}
	in.BU, in.Location = f.NewID(), f.NewID()
	bu, loc := row("bu", in.BU), row("location", in.Location)
	failure := f.Fail(404, "M02_OBJECT_NOT_FOUND", "missing")
	failed := ""
	var visits []string
	check := func(kind, id string, span f.Period) (bool, error) {
		visits = append(visits, kind)
		if kind == failed {
			return false, failure
		}
		return kind != "bu", nil
	}
	assess := func(wantGap bool, wantErr error, rows ...org.LegalPurpose) {
		t.Helper()
		visits = nil
		got, gap, err := CheckStatutoryQualification(in, source, version, entity, rows, false, check)
		if got != nil || gap != wantGap || err != wantErr {
			t.Fatal(got, gap, err)
		}
	}
	assess(true, nil)
	assess(true, nil, role)
	assess(true, nil, role, bu, loc)
	if len(visits) != 2 {
		t.Fatal(visits)
	}
	failed = "location"
	assess(false, failure, role, bu, loc)
	assess(false, failure, role, loc)
	// No declaration at first. Later eligibility still needs the target.
	role.From = "2025-07-15"
	assess(false, failure, role, bu, loc)
	failed = "bu"
	assess(false, failure, role, bu, loc)
	for _, bad := range [][]org.LegalPurpose{{role, row("declaration", "")}, {role, bu, bu}, {{}}} {
		if got, gap, err := CheckStatutoryQualification(in, source, version, entity, bad, false, nil); err == nil || gap || got != nil {
			t.Fatal(got, gap, err)
		}
	}
	in.Expected = f.NewID()
	if got, gap, err := CheckStatutoryQualification(in, source, version, entity, nil, false, nil); err == nil || gap || got != nil {
		t.Fatal("expected version", got, gap, err)
	}
	if ok, err := StatutoryTargetActive(month, nil); ok || err == nil {
		t.Fatal("missing", ok, err)
	}
	entity[0].Active = false
	if ok, err := StatutoryTargetActive(month, entity); ok || err != nil {
		t.Fatal("inactive", ok, err)
	}
	entity[0].Active = true
	if ok, err := StatutoryTargetActive(month, entity); !ok || err != nil {
		t.Fatal("active", ok, err)
	}
}

func TestStatutoryMissingBasisIsNotAGap(t *testing.T) {
	source, version := f.NewID(), f.NewID()
	in := org.PurposeCheck{Role: "withholding", Period: f.Period{From: "2025-07-01", Until: "2025-08-01"}}
	records := []ActiveRecord{{Period: f.Period{From: "2020-01-01"}, Revision: f.NewID(), Active: true}}
	for _, principal := range []bool{true, false} {
		for _, basis := range []string{"", "  ", strings.Repeat("据", 501)} {
			for _, kind := range []string{"declaration", "bu", "location"} {
				row := org.LegalPurpose{Period: f.Period{From: "2025-07-15"}, ID: f.NewID(), Revision: f.NewID(), Kind: kind, Role: in.Role, Basis: basis}
				if kind != "declaration" {
					row.Target = f.NewID()
				}
				got, gap, err := CheckStatutoryQualification(in, source, version, records, []org.LegalPurpose{row}, principal, nil)
				if got != nil || gap || err == nil {
					t.Fatal(principal, kind, got, gap, err)
				}
			}
		}
	}
}
