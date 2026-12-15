package postgres

import (
	app "chnhcm.local/chnhcm/internal/contexts/organization/application/legalentity"
	"chnhcm.local/chnhcm/internal/contexts/organization/domain/dated"
	"context"
	"slices"
	"testing"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestStatutoryDirectoryPurposeAndDay(t *testing.T) {
	day := f.Period{From: "2024-02-29", Until: "2024-03-01"}
	for kind, role := range map[string]string{"tax_principal": "withholding", "contribution_principal": "contribution"} {
		if got, err := statutoryRole(kind, day); err != nil || got != role {
			t.Fatalf("%s: %s %v", kind, got, err)
		}
	}
	for _, kind := range []string{"tax_withholding", "employer", "contribution_account", "tax_withholding_all", ""} {
		if _, err := statutoryRole(kind, day); err == nil {
			t.Errorf("unexpected kind %s", kind)
		}
	}
	for _, until := range []string{"", day.From, "2024-03-02", "2024-02-30"} {
		if _, err := statutoryRole("tax_principal", f.Period{From: day.From, Until: until}); err == nil {
			t.Errorf("unexpected end %s", until)
		}
	}
	s := Store{Instance: f.NewID()}
	if _, err := s.StatutoryTargets(context.Background(), "tax_principal", nil, day); err == nil {
		t.Fatal("directory without transaction")
	}
	if _, err := s.CheckStatutoryPurpose(context.Background(), nil, f.NewID(), org.PurposeCheck{Period: day, Role: "withholding"}); err == nil {
		t.Fatal("purpose without transaction")
	}
}

func TestStatutoryPurposeConflictHasNoDetails(t *testing.T) {
	for _, status := range []int{403, 404, 409} {
		src := f.Fail(status, "M02_DETAILS", "2025-07-03")
		src.Field = "location"
		err, ok := statutoryPurposeError(src).(*f.Fault)
		if !ok || *err != *f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "当前安排不满足办理条件") {
			t.Fatal(err)
		}
	}
	if statutoryPurposeError(context.Canceled) != context.Canceled {
		t.Fatal("cancellation lost")
	}
}

func TestStatutoryTargetDuplicateKeys(t *testing.T) {
	a, b := "10000000-0000-4000-8000-000000000001", "20000000-0000-4000-8000-000000000002"
	ids := []string{b, a, a}
	if got := statutoryIDs(ids); !slices.Equal(got, []string{a, b}) || !slices.Equal(ids, []string{b, a, a}) {
		t.Fatal(ids, got)
	}
}

func TestStatutoryLastDay(t *testing.T) {
	if _, err := statutoryRole("tax_principal", f.Period{From: "9999-12-31"}); err != nil {
		t.Fatal(err)
	}
	if _, err := statutoryRole("contribution_principal", f.Period{From: "9999-12-30"}); err == nil {
		t.Fatal("open tail accepted")
	}
}

func TestStatutoryResultCannotHideChangedAdoption(t *testing.T) {
	current := []org.LegalAdoption{{EntityVersion: f.NewID()}}
	for _, gap := range []bool{false, true} {
		old := []org.LegalAdoption{{EntityVersion: f.NewID()}}
		if got, err := statutoryResult(current, gap, old); got != nil || err == nil || org.IsStatutoryPurposeInapplicable(err) {
			t.Fatal(got, err)
		}
	}
	if got, err := statutoryResult(nil, true, nil); got != nil || !org.IsStatutoryPurposeInapplicable(err) {
		t.Fatal(got, err)
	}
	if got, err := statutoryResult(current, false, current); len(got) != 1 || err != nil {
		t.Fatal(got, err)
	}
}

func TestStatutoryDamagedTimelineIsNotInactive(t *testing.T) {
	for _, state := range []string{"", "corrupt", "active", "inactive"} {
		rows := []dated.Record[int]{{Date: "2025-01-01", End: "2025-07-01", Revision: f.NewID(), State: "inactive"}, {Date: "2025-07-01", Revision: f.NewID(), State: state}}
		got, err := qualificationRecords(rows, true)
		if state == "" || state == "corrupt" {
			if err == nil || got != nil || org.IsStatutoryPurposeInapplicable(err) {
				t.Fatal(state, got, err)
			}
			continue
		}
		if err != nil || len(got) != 2 {
			t.Fatal(state, got, err)
		}
		got[1].Revision = got[0].Revision
		if ok, e := app.StatutoryTargetActive(f.Period{From: "2025-07-01"}, got); ok || e == nil {
			t.Fatal(state, ok, e)
		}
	}
}
