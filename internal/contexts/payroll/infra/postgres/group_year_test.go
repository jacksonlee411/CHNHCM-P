package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"reflect"
	"testing"
)

func TestGroupPaymentYears(t *testing.T) {
	person := func(id, day string) groupItem {
		return groupItem{RosterPerson: p.RosterPerson{Person: id, Segments: []p.RosterSegment{{PayDate: day}}}}
	}
	incomplete := person("C", "2025-12-28")
	incomplete.Issue = "calendar"
	got := groupPaymentYears([]groupItem{person("A", "2025-12-31"), person("B", "2026-01-10"), incomplete, person("D", "2026-01-10")})
	want := map[string][]string{"2025": {"A"}, "2026": {"B", "D"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("须按计划发薪年度取账，资料不齐的人不生成扣缴目标")
	}
}
