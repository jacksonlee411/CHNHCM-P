package postgres

import (
	"context"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	recruit "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestDirectHirePermission(t *testing.T) {
	ctx := t.Context()
	offer := offerWork(ctx, recruit.Offer{})
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		ref      *h.ActionRef
		position bool
		want     string
	}{
		{"direct", ctx, nil, false, "hire.direct"},
		{"position", ctx, nil, true, "hire"},
		{"offer by job", offer, nil, false, "hire"},
		{"offer by position", offer, nil, true, "hire"},
		{"rehire by job", ctx, &h.ActionRef{}, false, "employment.rehire"},
		{"rehire by position", ctx, &h.ActionRef{}, true, "employment.rehire"},
	} {
		if got := hirePermission(tc.ctx, tc.ref, tc.position); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.name, got, tc.want)
		}
	}
}

type directGuard struct{ access.Guard }
type directKey struct{}

func (g *directGuard) Bind(ctx context.Context) context.Context {
	return context.WithValue(ctx, directKey{}, g)
}
func (g *directGuard) Principal() access.Principal { return access.Principal{ID: "clerk"} }

func TestDirectHireExactScope(t *testing.T) {
	guard := &directGuard{}
	u := unit{store: &Store{}, guard: guard}
	calls := 0
	u.store.EmploymentAllowed = func(ctx context.Context, _ pgx.Tx, actor, action, person, employer, department string, capability bool, _ ...string) (bool, error) {
		calls++
		if ctx.Value(directKey{}) != guard || actor != "clerk" || action != "hire.direct" || person != "P" || employer != "E" || capability != (department == "") {
			t.Fatal("wrong decision context or target", actor, action, person, employer, department, capability)
		}
		return department == "" || department == "D", nil
	}
	for _, tc := range []struct {
		action, department      string
		candidate, want, called bool
	}{
		{access.DirectHire, "", true, true, true},
		{access.DirectHire, "", false, false, false},
		{access.DirectHireHistory, "", true, false, false},
		{access.DirectHire, "D", true, true, true},
		{access.DirectHire, "D", false, true, true},
		{access.DirectHire, "other", false, false, true},
	} {
		before := calls
		got, err := u.employmentAllowed(t.Context(), tc.action, "P", "E", tc.department, tc.candidate)
		if err != nil || got != tc.want || (before != calls) != tc.called {
			t.Errorf("%+v: got %v, called %v, error %v", tc, got, before != calls, err)
		}
	}
}

// The source row and the two authorization ports are substituted here. A
// response still goes through originalDisclosure and the actual term target.
type publishedHire struct {
	pgx.Tx
	t                *testing.T
	source           *h.Adoption
	position, rehire bool
}

func (p *publishedHire) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	if len(args) != 3 || args[0] != "instance" || args[1] != "origin" || args[2] != "issued" {
		p.t.Fatal(args...)
	}
	return p
}
func (p *publishedHire) Scan(dest ...any) error {
	*dest[0].(**h.Adoption) = p.source
	*dest[1].(*bool) = p.position
	*dest[2].(*bool) = p.rehire
	return nil
}
func TestDirectHireOriginalRights(t *testing.T) {
	cases := []struct {
		name                              string
		change                            func(*h.Action, *publishedHire)
		noDirectory, noRead, legacy, want bool
	}{
		{name: "direct", want: true},
		{name: "no directory", noDirectory: true},
		{name: "no read", noRead: true},
		{name: "old history plus read", noDirectory: true, legacy: true, want: true},
		{name: "old history without read", noRead: true, legacy: true},
		{name: "no hire evidence", change: func(a *h.Action, p *publishedHire) { p.source = nil }},
		{name: "unknown segments", change: func(a *h.Action, p *publishedHire) { p.source.Segments = nil }},
		{name: "other person", change: func(a *h.Action, p *publishedHire) { p.source.Identity.PersonID = "other" }},
		{name: "offer", change: func(a *h.Action, p *publishedHire) { p.source.Offer = &recruit.HandoffRef{} }},
		{name: "planned position", change: func(a *h.Action, p *publishedHire) { p.position = true }},
		{name: "second period uncounted position", change: func(a *h.Action, p *publishedHire) { p.source.Segments[1].Position = "job-seat" }},
		{name: "other department", change: func(a *h.Action, p *publishedHire) { p.source.Segments[1].DepartmentID = "other" }},
		{name: "rehire origin", change: func(a *h.Action, p *publishedHire) { p.rehire = true }},
		{name: "rehire", change: func(a *h.Action, p *publishedHire) { a.Kind = "Rehire" }},
		{name: "other action", change: func(a *h.Action, p *publishedHire) { a.Kind = "DataChange" }},
		{name: "additional assignment", change: func(a *h.Action, p *publishedHire) { a.RecordNumber = 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := h.Action{ID: "origin", Revision: "issued", Assignment: "term", Kind: "Hire", Person: "P", Employer: "E", Department: "D"}
			tx := &publishedHire{t: t, source: &h.Adoption{Rule: "rule", Identity: h.IdentitySource{PersonID: "P"}, Segments: []staff.AssignmentSegment{{Policy: "first"}, {Policy: "second"}}}}
			if tc.change != nil {
				tc.change(&a, tx)
			}
			u := unit{store: &Store{Instance: "instance"}, guard: &directGuard{}, tx: tx, queryTerms: map[string]assignmentScopeFacts{"term": {department: "after-transfer"}}}
			u.store.EmploymentQuery = func(ctx context.Context, tx pgx.Tx, actor, action string, target access.QueryTerm, anyTarget bool, _ ...string) (bool, error) {
				if target.Assignment != "term" || target.CurrentDepartment != "after-transfer" || target.Department != "D" || anyTarget {
					t.Fatal(target)
				}
				return action == "read" && !tc.noRead || action == "directory" && !tc.noDirectory, nil
			}
			u.store.EmploymentAllowed = func(ctx context.Context, tx pgx.Tx, actor, action, person, employer, department string, anyTarget bool, _ ...string) (bool, error) {
				if ctx.Value(directKey{}) != u.guard || person != "P" || employer != "E" || department != "D" || anyTarget {
					t.Fatal("wrong original scope")
				}
				return action == "hire.direct.history" || tc.legacy && action == "history", nil
			}
			got, err := u.originalDisclosure(t.Context(), a)
			if err != nil || got.to != tc.want || got.from {
				t.Fatalf("got %+v, %v", got, err)
			}
			// A receipt uses current term read alone, never original history.
			receipt, err := u.actionDisclosure(t.Context(), a, false)
			if err != nil || receipt.to == tc.noRead {
				t.Fatalf("receipt %+v, %v", receipt, err)
			}
		})
	}
}

func TestDirectHireCandidatePeriod(t *testing.T) {
	first := staff.AssignmentPolicy{Category: "Employee", Purpose: "hire", Revision: "one", Mode: "JobOnly", Period: f.Period{From: "2026-12-15", Until: "2027-04-01"}}
	second := first
	second.Revision = "two"
	second.Period = f.Period{From: first.Until}
	for _, tc := range []struct{ mode, from, until, want string }{
		{"JobOnly", first.From, "", "hire.direct"},
		{"PositionExempt", first.From, first.Until, "hire.direct"},
		{"PositionExempt", first.From, "", "hire"},
		{"PositionCounted", first.Until, "", "hire"},
		{"PositionCounted", first.From, "2027-04-02", "hire"},
		{"JobOnly", "2026-12-14", first.Until, "hire"},
	} {
		second.Mode = tc.mode
		if got := periodHireAction(f.Period{From: tc.from, Until: tc.until}, "enterprise", []staff.AssignmentPolicy{first, second}); got != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}
