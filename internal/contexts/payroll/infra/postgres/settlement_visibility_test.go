package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"encoding/json"
	"slices"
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

func TestBonusBalanceProjection327(t *testing.T) {
	zero := p.ItemBalance{Assignment: "A", Payer: "new", Item: "award"}
	old := p.ItemBalance{Assignment: "A", Payer: "old", Item: "award"}
	changed := p.ItemBalance{Assignment: "B", Payer: "old", Item: "award", Delta: -1600000}
	currentNet, retiredNet := zero, old
	currentNet.Item, retiredNet.Item = "NET", "NET"
	v := p.Settlement{
		Trials:   []p.Trial{{Assignment: "A", Lines: []p.Line{{Member: &p.MemberBasis{Group: p.Group{GroupInput: p.GroupInput{Employer: "new"}}}, ResultItem: "award"}}}},
		Earnings: []p.ItemBalance{old, zero, {Assignment: "A", Payer: "new", Item: "expired"}, changed},
		Net:      []p.ItemBalance{retiredNet, currentNet},
	}
	original := v
	projectBonusBalances(&v)
	if !slices.Equal(v.Earnings, []p.ItemBalance{zero, changed}) || !slices.Equal(v.Net, []p.ItemBalance{currentNet}) || original.Net[0] != retiredNet || original.Earnings[0] != old {
		t.Fatal("原付款主体、旧项目、原额差异及本期零额", v.Earnings, v.Net)
	}
}
