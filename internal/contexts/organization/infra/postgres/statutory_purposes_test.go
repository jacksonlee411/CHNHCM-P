package postgres

import (
	"context"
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
