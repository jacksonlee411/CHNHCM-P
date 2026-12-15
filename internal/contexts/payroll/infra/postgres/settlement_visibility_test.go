package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"encoding/json"
	"testing"
)

func TestStatutoryAmountWithoutOrigin(t *testing.T) {
	b := p.StatutoryBasis{Evidence: "proof", Assignment: "job", Authority: "authority", RecordedAt: "when", Employer: 500, Kind: "basis", Region: "area", Revision: "version"}
	v, err := json.Marshal(restrictBasis(b, false))
	if err != nil || string(v) != `{"amountCents":0}` {
		t.Fatal(string(v), err)
	}
	if !restrictBasis(b, true).CanReadOriginal || b.CanReadOriginal {
		t.Fatal("projection must not change original")
	}
}
