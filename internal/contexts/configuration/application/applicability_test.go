package application

import (
	"slices"
	"testing"

	config "chnhcm.local/chnhcm/internal/contexts/configuration/public"
)

func TestPlanScopeRequiresEveryDimensionAndHonorsExclusions(t *testing.T) {
	a, b, pro, ops := "61056e13-fc8e-482b-82ed-2e2265bc8df7", "fe47e1a7-44df-49fd-af49-b12e62a13c3b", "04bf8ad4-dc7f-4d92-9268-0d66284768a4", "cd3b8995-4b8f-45f7-90ea-14d6d3e75cc1"
	scope := config.Scope{Mode: "SELECTED", Choices: []config.Choice{{Dimension: "legalEntity", ID: a}, {Dimension: "legalEntity", ID: b}, {Dimension: "jobFamily", ID: pro}, {Dimension: "jobFamily", ID: ops}, {Dimension: "jobFamily", ID: ops, Exclude: true}}}
	n, err := Normalize(scope)
	if err != nil {
		t.Fatal(err)
	}
	p := config.Policy{Mode: n.Mode}
	for _, choice := range n.Choices {
		p.Members = append(p.Members, config.Member{Choice: choice})
	}
	for _, tc := range []struct {
		entity, family string
		want           bool
	}{{a, pro, true}, {b, pro, true}, {b, ops, false}, {a, "", false}, {"", pro, false}} {
		got := Matches(p, map[string]string{"legalEntity": tc.entity, "jobFamily": tc.family})
		if got != tc.want {
			t.Fatalf("%v = %v", tc, got)
		}
	}
	if _, err = Normalize(config.Scope{}); err == nil {
		t.Fatal("empty condition accepted")
	}
	if !Matches(config.Policy{Mode: "ENTERPRISE"}, nil) {
		t.Fatal("explicit enterprise scope rejected")
	}
}

func TestPlanHRServiceApplicability319(t *testing.T) {
	const (
		east     = "00000000-0000-4000-8000-000000000319"
		shanghai = "00000000-0000-4000-8000-000000000320"
		p4       = "00000000-0000-4000-8000-000000000004"
		p5       = "00000000-0000-4000-8000-000000000005"
	)
	area := config.Choice{Group: "服务与职级", Dimension: "hrServiceArea", ID: east}
	child := config.Choice{Group: area.Group, Dimension: "hrServiceSubarea", ID: shanghai}
	grade := config.Choice{Group: area.Group, Dimension: "grade", ID: p5}
	other := config.Choice{Group: "其他允许组", Dimension: "grade", ID: p5}
	p4Area := config.Choice{Group: "本级 P4", Dimension: area.Dimension, ID: east}
	p4Grade := config.Choice{Group: p4Area.Group, Dimension: "grade", ID: p4}
	exclude := config.Choice{Dimension: child.Dimension, ID: shanghai, Exclude: true}
	mainPost := map[string]string{area.Dimension: east, "grade": p4}
	sidePost := map[string]string{area.Dimension: east, child.Dimension: shanghai, "grade": p5}

	for _, tc := range []struct {
		name    string
		choices []config.Choice
		facts   map[string]string
		want    string
	}{
		{"主岗须满足本岗职级", []config.Choice{area, grade}, mainPost, "EXCLUDED"},
		{"子范围不匹配其上层", []config.Choice{area, grade}, sidePost, "EXCLUDED"},
		{"制度明列子范围", []config.Choice{area, child, grade}, sidePost, "ELIGIBLE"},
		{"直接归上层", []config.Choice{area, child, grade}, map[string]string{area.Dimension: east, "grade": p5}, "ELIGIBLE"},
		{"子范围全局排除", []config.Choice{area, child, grade, other, exclude}, sidePost, "EXCLUDED"},
		{"服务归属未登记", []config.Choice{child, grade}, map[string]string{"grade": p5}, "NEEDS_INFO"},
		{"归属未知不能判明排除", []config.Choice{other, exclude}, map[string]string{"grade": p5}, "NEEDS_INFO"},
		{"另一个已知子范围", []config.Choice{other, exclude}, map[string]string{child.Dimension: east, "grade": p5}, "ELIGIBLE"},
		{"同号不同类的目录项", []config.Choice{area}, map[string]string{child.Dimension: east}, "EXCLUDED"},
		{"P5 唯一可能子范围已全局排除", []config.Choice{child, grade, p4Area, p4Grade, exclude}, map[string]string{"grade": p5}, "EXCLUDED"},
		{"P4 仍可能属于未排除的本级", []config.Choice{child, grade, p4Area, p4Grade, exclude}, map[string]string{"grade": p4}, "NEEDS_INFO"},
		{"既有制度只按职级", []config.Choice{grade}, map[string]string{"grade": p5}, "ELIGIBLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope, err := Normalize(config.Scope{Mode: "SELECTED", Choices: tc.choices})
			if err != nil {
				t.Fatal(err)
			}
			policy := config.Policy{Mode: scope.Mode}
			for _, c := range scope.Choices {
				policy.Members = append(policy.Members, config.Member{Choice: c})
			}
			if got := Evaluate(policy, tc.facts); got.Status != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
		})
	}
}

// A missing fact is useful only if changing it can change plan eligibility.
func TestOnlyDecisiveMissingFacts319(t *testing.T) {
	const (
		east     = "00000000-0000-4000-8000-000000000319"
		shanghai = "00000000-0000-4000-8000-000000000320"
		p4       = "00000000-0000-4000-8000-000000000004"
		p5       = "00000000-0000-4000-8000-000000000005"
	)
	grade := func(group, id string) config.Choice { return config.Choice{Group: group, Dimension: "grade", ID: id} }
	area := func(group string) config.Choice {
		return config.Choice{Group: group, Dimension: config.HRServiceArea, ID: east}
	}
	city := func(group string) config.Choice {
		return config.Choice{Group: group, Dimension: config.HRServiceSubarea, ID: shanghai}
	}
	excludeCity := city("")
	excludeCity.Exclude = true
	for _, tc := range []struct {
		name    string
		choices []config.Choice
		want    []string
	}{
		{"上层归属被任意归属的职级组覆盖", []config.Choice{grade("A", p5), grade("B", p5), area("B")}, []string{"grade"}},
		{"两个职级组的并集覆盖地域组", []config.Choice{grade("A", p4), grade("B", p5), grade("C", p4), grade("C", p5), area("C")}, []string{"grade"}},
		{"不同地区与职级可以各自决定结果", []config.Choice{grade("A", p4), area("A"), grade("B", p5), city("B")}, []string{"grade", config.HRServiceArea}},
		{"全局排除独立于允许组", []config.Choice{grade("A", p5), grade("B", p5), area("B"), excludeCity}, []string{"grade", config.HRServiceArea}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope, err := Normalize(config.Scope{Mode: "SELECTED", Choices: tc.choices})
			if err != nil {
				t.Fatal(err)
			}
			policy := config.Policy{Mode: scope.Mode}
			for _, choice := range scope.Choices {
				policy.Members = append(policy.Members, config.Member{Choice: choice})
			}
			got := Evaluate(policy, nil)
			if got.Status != "NEEDS_INFO" || !slices.Equal(got.Missing, tc.want) {
				t.Fatalf("got %+v, want NEEDS_INFO %v", got, tc.want)
			}
		})
	}
}
