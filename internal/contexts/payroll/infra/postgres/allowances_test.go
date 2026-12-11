package postgres

import (
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestSettlementComparesDatedElementFacts(t *testing.T) {
	span := f.Period{From: "2027-04-01", Until: "2027-05-01"}
	transport := p.ElementDecision{
		Period: span, Membership: "share", Group: "g", GroupRevision: "group", CalendarRevision: "calendar",
		Component: "transport", Selection: "REGULAR", Inherited: true, Mapping: "transport mapping",
		Outcome: "INCLUDED", Award: "grant", Revision: "rate", Source: "source", Version: 1, Delivery: "delivery", Received: true, Adoption: "adoption",
		Name: "交通津贴", SelectionName: "常规工资及已核给待遇",
	}
	duty := p.ElementDecision{Period: span, Component: "duty", Name: "值班津贴", Outcome: "UNASSIGNED"}
	original := []p.ElementDecision{transport, duty}
	labeled := transport
	labeled.Name, labeled.SelectionName = "交通津贴 · A/T", "常规"
	newOrder := []p.ElementDecision{duty, labeled}
	snapshot := func(rows []p.ElementDecision) p.Settlement {
		return p.Settlement{Trials: []p.Trial{{TrialRef: p.TrialRef{Month: "2027-04"}, Assignment: "post", Eligibility: rows}}}
	}
	check := func(rows []p.ElementDecision, want bool) {
		t.Helper()
		same, err := (&Store{}).sameSettlementBasis(t.Context(), snapshot(original), snapshot(rows))
		if err != nil || same != want {
			t.Fatalf("资格业务事实比较得到 %t, %v，预期 %t", same, err, want)
		}
	}
	check(newOrder, true)
	if !slices.Equal(original, []p.ElementDecision{transport, duty}) || !slices.Equal(newOrder, []p.ElementDecision{duty, labeled}) {
		t.Fatal("比较修改了调用方持有的显示名或原顺序")
	}
	for name, edit := range map[string]func(*p.ElementDecision){
		"不同组成项":  func(v *p.ElementDecision) { v.Component = "different" },
		"归属":     func(v *p.ElementDecision) { v.Membership = "new share" },
		"资格选择":   func(v *p.ElementDecision) { v.Selection = "BASE_ONLY" },
		"个人覆盖":   func(v *p.ElementDecision) { v.Inherited = false },
		"资格结论":   func(v *p.ElementDecision) { v.Outcome = "EXCLUDED" },
		"期间":     func(v *p.ElementDecision) { v.From = "2027-04-16" },
		"映射":     func(v *p.ElementDecision) { v.Mapping = "new mapping" },
		"日历":     func(v *p.ElementDecision) { v.CalendarRevision = "new calendar" },
		"原分配":    func(v *p.ElementDecision) { v.Revision = "new rate" },
		"已计行的采用": func(v *p.ElementDecision) { v.Adoption = "different adoption" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := slices.Clone(newOrder)
			edit(&changed[1])
			same, err := (&Store{}).sameSettlementBasis(t.Context(), snapshot(original), snapshot(changed))
			if err != nil || same {
				t.Fatalf("业务依据改变后应重新核算，得到 %t, %v", same, err)
			}
		})
	}
}
