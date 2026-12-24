package postgres

import (
	"testing"

	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestAdditionalJobOriginalPublication(t *testing.T) {
	const first, rename, change, end = "2025-07-01", "2025-08-01", "2025-08-15", "2025-09-01"
	in := h.Secondary{Department: "D2", Job: "J", Grade: "P5"}
	grade := d.Timeline{ID: "P5", Source: "v1", Records: []d.Record{
		{Date: first, End: rename, Revision: "G1", Data: map[string]string{"name": "初级"}},
		{Date: rename, Revision: "G2", Data: map[string]string{"name": "新称"}},
	}}
	period := func(a, b string) f.Period { return f.Period{From: a, Until: b} }
	initial := h.GradeRef{ID: "P5", Source: "v1", Revision: "G1", Name: "初级", Job: "J", JobSource: "jv", JobRevision: "J1"}
	ev := h.SecondaryEvidence{Grade: &initial, Segments: []staff.AssignmentSegment{
		{Period: period(first, change), JobSource: "jv", JobRevision: "J1", DepartmentRevision: "D1"},
		{Period: period(change, end), JobSource: "jv", JobRevision: "J2", DepartmentRevision: "D1"},
	}}
	publication := func() []h.Placement {
		var out []h.Placement
		for i, span := range []f.Period{period(first, rename), period(rename, change), period(change, end)} {
			g, seg := initial, ev.Segments[0]
			if i > 0 {
				g.Revision, g.Name = "G2", "新称"
			}
			if i == 2 {
				seg = ev.Segments[1]
				g.JobRevision = "J2"
			}
			seg.Period = span
			out = append(out, h.Placement{Period: span, Department: "D2", Job: "J", Adoption: seg, Grade: &g})
		}
		return out
	}
	if err := matchAdditionalPlacements(publication(), in, ev, grade); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func([]h.Placement) []h.Placement{
		"missing":            func(p []h.Placement) []h.Placement { return p[:2] },
		"extra":              func(p []h.Placement) []h.Placement { return append(p, p[2]) },
		"gap":                func(p []h.Placement) []h.Placement { p[1].From = "2025-08-02"; return p },
		"wrong grade":        func(p []h.Placement) []h.Placement { p[1].Grade.ID = "P4"; return p },
		"first grade copied": func(p []h.Placement) []h.Placement { p[1].Grade = p[0].Grade; return p },
		"grade source":       func(p []h.Placement) []h.Placement { p[1].Grade.Source = "v2"; return p },
		"wrong job revision": func(p []h.Placement) []h.Placement { p[2].Grade.JobRevision = "J1"; return p },
		"wrong department":   func(p []h.Placement) []h.Placement { p[2].Adoption.DepartmentRevision = "D2"; return p },
	} {
		if matchAdditionalPlacements(mutate(publication()), in, ev, grade) == nil {
			t.Error(name)
		}
	}
}
