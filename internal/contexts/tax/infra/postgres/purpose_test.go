package postgres

import (
	"bytes"
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPrincipalUseMustCoverAllSegments(t *testing.T) {
	entity, version := f.NewID(), f.NewID()
	span := f.Period{From: "2025-01-01"}
	rows := []p.PrincipalUse{
		{Period: f.Period{From: span.From, Until: "2025-08-01"}, EntityVersion: entity, EntityRevision: f.NewID(), PurposeVersion: version, Declaration: f.NewID()},
		{Period: f.Period{From: "2025-08-01"}, EntityVersion: entity, EntityRevision: f.NewID(), PurposeVersion: version, Declaration: f.NewID()},
	}
	if err := validatePrincipal(span, version, rows); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*p.PrincipalUse){
		"gap":       func(v *p.PrincipalUse) { v.From = "2025-08-02" },
		"overlap":   func(v *p.PrincipalUse) { v.From = "2025-07-31" },
		"truncated": func(v *p.PrincipalUse) { v.Until = "2026-01-01" },
		"missing":   func(v *p.PrincipalUse) { v.Declaration = "" },
		"changed":   func(v *p.PrincipalUse) { v.PurposeVersion = f.NewID() },
		"different": func(v *p.PrincipalUse) { v.EntityVersion = f.NewID() },
	} {
		v := slices.Clone(rows)
		mutate(&v[1])
		if validatePrincipal(span, version, v) == nil {
			t.Error(name)
		}
	}
}
func TestAssessmentHashIncludesPriorEventsAndZeroDeclarations(t *testing.T) {
	var b assessmentBasis
	b.Account.Confirmed = []anchor{{id: f.NewID(), result: f.NewID(), sequence: 2}}
	b.Declarations = []string{f.NewID()}
	digest := func() []byte {
		v, err := b.digest()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	initial := digest()
	b.Account.Confirmed[0].result = f.NewID()
	if bytes.Equal(initial, digest()) {
		t.Error("same digest after replacing predecessor")
	}
	initial = digest()
	b.Declarations[0] = f.NewID()
	if bytes.Equal(initial, digest()) {
		t.Error("same digest after replacing an explicit zero")
	}
}
