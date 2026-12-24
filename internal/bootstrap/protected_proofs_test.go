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
	q            c.QuoteResult
	fault        error
	quoteFailure error
	lines        []c.Allocation
}

func (s proofPort) IncomeQuote(_ context.Context, q c.QuoteRequest, previous string, check func(c.QuoteResult, int64) error) (c.QuoteResult, []c.Allocation, error) {
	if q.Purpose != "tax" || q.Expected != "Q" || check == nil {
		return c.QuoteResult{}, nil, errors.New("unexpected quote")
	}
	if s.quoteFailure != nil {
		return s.q, nil, s.quoteFailure
	}
	if err := check(s.q, 0); err != nil {
		return c.QuoteResult{}, nil, err
	}
	if previous != "" {
		if previous != "prior" {
			return c.QuoteResult{}, nil, errors.New("incorrect predecessor")
		}
		return s.q, s.lines, s.fault
	}
	return s.q, nil, nil
}
func TestProtectedProofsNoPartialResult(t *testing.T) {
	checkBalance := func(c.QuoteResult, int64) error { return nil }
	plan := tax.Plan{Person: "A", Month: "2025-07", ContributionRevision: "Q"}
	port := proofPort{q: c.QuoteResult{Obligation: c.Obligation{Revision: "Q", Person: "A", Month: "2025-07", AmountCents: 3},
		Lines: []c.ObligationLine{{ID: "P", Revision: "P1", Kind: "pension", EmployeeCents: 1}, {ID: "H", Revision: "H1", Kind: "housing", EmployeeCents: 2}}}}
	got, e := protectedProofs(t.Context(), port, plan, checkBalance)
	if e != nil || len(got.Proofs) != 2 {
		t.Fatal(got, e)
	}
	check := func() {
		t.Helper()
		v, e := protectedProofs(t.Context(), port, plan, checkBalance)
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
	if v, e := protectedProofs(t.Context(), port, plan, checkBalance); !errors.Is(e, port.quoteFailure) || !reflect.DeepEqual(v, taxdb.ContributionBasis{}) {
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
	got, e = protectedProofs(t.Context(), port, plan, checkBalance)
	if e != nil || got.Expected == nil || len(got.Expected) != 0 || len(got.Proofs) != 0 || got.Revision != "Q" {
		t.Fatal("carry", got, e)
	}
	released := port
	released.lines = []c.Allocation{{Obligation: "P", Revision: "P1", Cents: -1, Original: "x"}, {Obligation: "H", Revision: "H1", Cents: -2, Original: "y"}}
	unpaid, err := protectedProofs(t.Context(), released, plan, checkBalance)
	if err != nil || len(unpaid.Expected) != 2 || len(unpaid.Proofs) != 2 {
		t.Fatal("冲销误作结转", err)
	}
	first := errors.New("工资余额不符")
	out, err := protectedProofs(t.Context(), port, plan, func(c.QuoteResult, int64) error { return first })
	if !errors.Is(err, first) || !reflect.DeepEqual(out, taxdb.ContributionBasis{}) {
		t.Fatal("工资首错", err)
	}
	port.lines = append(port.lines, port.lines[0])
	check()
	port.lines[2].Obligation = "foreign"
	check()
	port.fault = errors.New("late failure")
	check()
}
