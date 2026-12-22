package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	"testing"
)

func TestTransferTaxEvidence326(t *testing.T) {
	for _, tc := range []struct {
		transfer           bool
		personal, employer int64
		admit              bool
	}{
		{true, 110000, 110000, true},
		{true, 110000, 121000, false},
		{true, 110000, 109999, false},
		{true, 0, 0, false},
		{false, 110000, 121000, true},
	} {
		input := p.QuoteResult{Lines: []p.ObligationLine{{Transferred: tc.transfer, Kind: "housing", EmployeeCents: tc.personal, EmployerCents: tc.employer}}}
		got, err := taxEvidence(input)
		if !tc.admit {
			if err == nil || len(got.Lines) > 0 {
				t.Fatal("不等或为零的调入缴费不可供扣除")
			}
			continue
		}
		if err != nil || len(got.Lines) != 1 || got.Lines[0].Transferred != tc.transfer || got.Lines[0].EmployerCents != 0 || got.Lines[0].EmployeeCents != tc.personal {
			t.Fatal("调入标记、扣除依据或单位金额隐匿有误", err)
		}
	}
}
