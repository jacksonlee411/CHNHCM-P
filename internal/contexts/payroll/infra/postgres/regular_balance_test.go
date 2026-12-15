package postgres

import (
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"testing"
)

func TestRegularAvailableBalance(t *testing.T) {
	for _, tc := range []struct {
		name                                           string
		prior, payroll, other, held, available, excess int64
		ok                                             bool
	}{
		{"first", 0, 0, 0, 0, 80000, 0, true}, {"carry", 80000, 80000, 0, 0, 0, 0, true},
		{"other", 0, 0, 1, 0, 79999, 0, false}, {"held", 0, 0, 0, 1, 79999, 0, false},
		{"excess", 80000, 80000, 0, 1, 0, 1, false}, {"short", 0, 0, 0, 0, 79999, 0, false},
		{"unrelated", 0, 80000, 0, 0, 0, 0, false}, {"missing", 80000, 0, 0, 0, 80000, 0, false},
	} {
		q := c.QuoteResult{Obligation: c.Obligation{AmountCents: 80000}, Lines: []c.ObligationLine{{EmployeeCents: 80000, PayrollCents: tc.payroll, CollectedCents: tc.other, ReservedCents: tc.held, AvailableCents: tc.available, ExcessCents: tc.excess, Proof: c.Proof{Status: "paid"}}}}
		if (checkPayrollBalance(q, tc.prior) == nil) != tc.ok {
			t.Error(tc.name)
		}
	}
}
