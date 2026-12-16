package bootstrap

import (
	"context"
	"errors"
	"reflect"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
)

type proofPort struct {
	c.RegularService
	q            c.QuoteResult
	fault        error
	quoteFailure error
	lines        []c.Allocation
}

func (s proofPort) Quote(_ context.Context, q c.QuoteRequest) (c.QuoteResult, error) {
	if q.Purpose != "tax" || q.Expected != "Q" {
		return c.QuoteResult{}, errors.New("unexpected quote")
	}
	return s.q, s.quoteFailure
}
func (s proofPort) Adoption(context.Context, string) (c.AllocationResult, error) {
	return c.AllocationResult{Result: "prior", Lines: s.lines}, s.fault
}
func TestProtectedProofsNoPartialResult(t *testing.T) {
	plan := tax.Plan{Person: "A", Month: "2025-07", ContributionRevision: "Q"}
	port := proofPort{q: c.QuoteResult{Obligation: c.Obligation{Revision: "Q", Person: "A", Month: "2025-07", AmountCents: 3},
		Lines: []c.ObligationLine{{ID: "P", Revision: "P1", Kind: "pension", EmployeeCents: 1}, {ID: "H", Revision: "H1", Kind: "housing", EmployeeCents: 2}}}}
	got, e := protectedProofs(t.Context(), port, plan)
	if e != nil || len(got.Proofs) != 2 {
		t.Fatal(got, e)
	}
	check := func() {
		t.Helper()
		v, e := protectedProofs(t.Context(), port, plan)
		if e == nil || !reflect.DeepEqual(v, taxdb.ContributionBasis{}) || port.fault != nil && !errors.Is(e, port.fault) {
			t.Fatal("partial proof or hidden failure", v, e)
		}
	}
	for _, amount := range []int64{-1, 1, 3} {
		port.q.Lines[1].EmployeeCents = amount
		check()
	}
	port.q.Lines[1].EmployeeCents = 2
	port.quoteFailure = errors.New("quote and late failure")
	if v, e := protectedProofs(t.Context(), port, plan); !errors.Is(e, port.quoteFailure) || !reflect.DeepEqual(v, taxdb.ContributionBasis{}) {
		t.Fatal("quote failure", v, e)
	}
	port.quoteFailure = nil
	original := port.q.Obligation
	port.q.Obligation.Person = "B"
	check()
	port.q.Obligation = original
	port.q.Obligation.Month = "2025-08"
	check()
	port.q.Obligation = original
	port.q.Obligation.Revision = "Q2"
	check()
	port.q.Obligation = original
	plan.Previous = "prior"
	port.lines = []c.Allocation{{ID: "x", Obligation: "P", Revision: "P1", Cents: 1}, {ID: "y", Obligation: "H", Revision: "H1", Cents: 2}}
	got, e = protectedProofs(t.Context(), port, plan)
	if e != nil || got.Expected == nil || len(got.Expected) != 0 || len(got.Proofs) != 0 || got.Revision != "Q" {
		t.Fatal("carry", got, e)
	}
	port.lines = append(port.lines, port.lines[0])
	check()
	port.lines[2].Obligation = "foreign"
	check()
	port.fault = errors.New("late failure")
	check()
}
