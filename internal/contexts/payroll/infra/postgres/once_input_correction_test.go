package postgres

import (
	"context"
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPartialInputCorrectionRetainsOnlySameInstance129(t *testing.T) {
	var original onceInputRecord
	original.Directive, original.OverrideTarget = "OVERRIDE", "ordinary-a"
	original.Target = p.OnceInputTarget{Assignment: f.NewID(), Calendar: f.NewID(), Period: f.NewID(), Element: f.NewID(), BusinessAt: "2027-04-10"}
	original.window = f.Period{From: "2027-04-01", Until: "2027-05-01"}
	original.scope = []onceInputAttribution{{Period: original.window, PayrollAttribution: a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}}}
	original.Value = &p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "8"}
	src := inputCorrectionSource{original: original, visible: projectOnceInput(original.OnceInput, []string{"inputTarget", "inputOperation", "quantity"})}
	next := original
	next.Value = &p.OnceInputValue{Units: "9"}
	data, err := src.correctionData(next)
	if err != nil || data.Value == nil || *data.Value != (p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "9"}) {
		t.Fatal("原实例只改数量", data.Value, err)
	}
	if original.Value.Units != "8" || next.Value.Rate != "" || next.Value.Unit != "" {
		t.Fatal("保留的值不得改写原版或回填提交体")
	}
	for name, change := range map[string]func(*onceInputRecord){
		"已换实例": func(r *onceInputRecord) { r.OverrideTarget = "ordinary-b" },
		"未解目标": func(r *onceInputRecord) { r.OverrideTarget = "" },
		"改变区间": func(r *onceInputRecord) { r.window.Until = "2027-04-16" },
		"换任职":  func(r *onceInputRecord) { r.Target.Assignment = f.NewID() },
		"猜填原值": func(r *onceInputRecord) { r.Value = original.Value },
	} {
		candidate := next
		change(&candidate)
		if _, err := src.correctionData(candidate); err == nil {
			t.Errorf("%s 不得沿用隐藏单价和单位", name)
		}
	}
}

func TestPartialInputCorrectionChecksInteriorCoverage129(t *testing.T) {
	var full onceInputRecord
	full.Directive, full.OverrideTarget = "OVERRIDE", "ordinary-a"
	full.Target = p.OnceInputTarget{Assignment: f.NewID(), Calendar: f.NewID(), Period: f.NewID(), Element: f.NewID(), BusinessAt: "2027-04-05"}
	full.window = f.Period{From: "2027-04-01", Until: "2027-05-01"}
	full.Value = &p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "8"}
	group := a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}
	span := func(from, until string) onceInputAttribution {
		return onceInputAttribution{Period: f.Period{From: from, Until: until}, PayrollAttribution: group}
	}
	full.scope = []onceInputAttribution{span(full.window.From, full.window.Until)}
	split := full
	split.scope = []onceInputAttribution{span(full.window.From, "2027-04-10"), span("2027-04-10", "2027-04-20"), span("2027-04-20", full.window.Until)}
	gap := full
	gap.scope = []onceInputAttribution{split.scope[0], split.scope[2]}
	moved := split
	moved.scope = slices.Clone(split.scope)
	moved.scope[1].Payer = f.NewID()
	check := func(prior, next onceInputRecord, allowed bool) {
		t.Helper()
		src := inputCorrectionSource{original: prior, visible: projectOnceInput(prior.OnceInput, []string{"inputTarget", "inputOperation", "quantity"})}
		next.Value = &p.OnceInputValue{Units: "9"}
		_, err := src.correctionData(next)
		next.Value = &p.OnceInputValue{Rate: "25.5", Unit: "DAY", Units: "9"}
		fields := changedOnceInputFields(&prior, next)
		want := []string{"quantity"}
		if !allowed {
			want = []string{"inputTarget", "quantity"}
		}
		if (err == nil) != allowed || !slices.Equal(fields, want) {
			t.Fatal("仅实际归属未变时允许保留原值", prior.scope, next.scope, err, fields)
		}
	}
	check(gap, full, false)
	check(full, gap, false)
	check(full, moved, false)
	check(full, split, true)
	check(split, full, true)
}

func TestOverrideOptionsBySpan321(t *testing.T) {
	const long, short = "award/whole", "award/second"
	early := f.Period{From: "2027-04-01", Until: "2027-04-16"}
	late := f.Period{From: early.Until, Until: "2027-05-01"}
	full := f.Period{From: early.From, Until: late.Until}
	first := onceInputAttribution{Period: early, PayrollAttribution: a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}}
	second := first
	second.Payer, second.Period = f.NewID(), late
	var row onceInputRecord
	row.Directive, row.Value = "OVERRIDE", &p.OnceInputValue{Amount: "0"}
	row.overrideLocations = map[string]overrideLocation{
		long:  {window: full, purpose: "BASE_PAY", scope: []onceInputAttribution{first, second}},
		short: {window: late, purpose: "RECURRING_ALLOWANCE", scope: []onceInputAttribution{second}},
	}
	for _, ids := range [][]string{{long, short}, {short, long}} {
		for _, grant := range []string{"none", "amount", "both"} {
			t.Run(ids[0]+"/"+grant, func(t *testing.T) {
				var store Store
				store.InputPolicy.Candidate = func(context.Context, a.Guard, string, string, InputPolicyFact) (a.Decision, error) {
					return a.Decision{Allowed: true, ReadFields: []string{"inputTarget"}}, nil
				}
				calls := 0
				store.InputPolicy.PreviewSubmit = func(_ context.Context, _ a.Guard, _, _ string, fact InputPolicyFact, fields []string) (a.Decision, error) {
					calls++
					measured := slices.Equal(fields, []string{"inputOperation", "inputRate", "quantity", "inputUnit"})
					if !measured && !slices.Equal(fields, []string{"inputOperation", "inputAmount"}) {
						t.Fatalf("形状不完整 %v", fields)
					}
					if fact.Input.OverrideTarget == short {
						if fact.Span != late || len(fact.Scope) != 1 || fact.Scope[0].Payer != second.Payer {
							t.Fatal("短号应仅核后段", fact)
						}
						return a.Decision{Allowed: true}, nil
					}
					if fact.Span != full || len(fact.Scope) != 2 || fact.Scope[0].Payer != first.Payer || fact.Scope[1].Payer != second.Payer {
						t.Fatal("整月应核前后两段", fact)
					}
					return a.Decision{Allowed: grant == "both" || grant == "amount" && !measured}, nil
				}
				input := row.forOverride(ids[0])
				input.overrideOptions = ids
				u := &unit{}
				visible, _, err := store.visibleInputChoice(t.Context(), u, input, p.OnceInputTargetQuery{}, nil)
				if err != nil {
					t.Fatal(err)
				}
				var option p.OnceInputTargetOption
				if err := store.previewOverrides(t.Context(), u, visible, "DAY", true, &option); err != nil {
					t.Fatal(err)
				}
				both := []string{"AMOUNT", "RATE_UNITS"}
				common := map[string][]string{"none": {}, "amount": {"AMOUNT"}, "both": both}[grant]
				if calls != 4 || len(option.OverrideOptions) != 2 || !slices.Equal(option.Directives, []string{"OVERRIDE"}) ||
					!slices.Equal(option.ValueForms, common) || slices.Contains(option.Units, "DAY") != (grant == "both") {
					t.Fatal("行只列共有值形和单位", calls, option)
				}
				for i, choice := range option.OverrideOptions {
					forms := common
					if ids[i] == short {
						forms = both
					}
					if choice.OverrideTarget != ids[i] || choice.ValueForms == nil || !slices.Equal(choice.ValueForms, forms) ||
						slices.Contains(choice.Units, "DAY") != (len(forms) == 2) {
						t.Fatal("顺序不得改变每号可办形状", choice)
					}
				}
			})
		}
	}
}

func TestStopUntilIsARecordedTarget321(t *testing.T) {
	var prior onceInputRecord
	prior.Directive = "STOP"
	prior.window = f.Period{From: "2027-04-01", Until: "2027-05-01"}
	prior.Target.BusinessAt = prior.window.From
	if got := changedOnceInputFields(nil, prior); !slices.Equal(got, []string{"inputOperation"}) {
		t.Fatal("首次停止按指令送交", got)
	}
	for _, before := range []string{"", prior.window.Until, "2027-05-02"} {
		prior.StopUntil = before
		for _, after := range []string{"", prior.window.Until, "2027-05-02"} {
			next := prior
			next.StopUntil = after
			var want []string
			if before != after {
				want = []string{"inputTarget"}
			}
			if got := changedOnceInputFields(&prior, next); !slices.Equal(got, want) {
				t.Fatalf("%q 到 %q 的真实变化 %v，应为 %v", before, after, got, want)
			}
		}
	}
}

func TestOrdinaryEffectRequiresRetainedTarget321(t *testing.T) {
	var prior onceInputRecord
	prior.Directive = "OVERRIDE"
	prior.Target.Element, prior.Target.BusinessAt = f.NewID(), "2027-04-20"
	prior.window = f.Period{From: "2027-04-16", Until: "2027-05-01"}
	var part memberWindow
	part.span = f.Period{From: "2027-04-01", Until: "2027-05-01"}
	g := &part.basis.Group
	g.Employer, g.Definition, g.ID = f.NewID(), f.NewID(), f.NewID()
	prior.scope = []onceInputAttribution{{Period: prior.window, PayrollAttribution: a.PayrollAttribution{Payer: g.Employer, Definition: g.Definition, Group: g.ID}}}
	var instance calculationInstance
	instance.element.ID, instance.element.Method = prior.Target.Element, "FIXED"
	instance.window.program.ID = f.NewID()
	instance.window.parts = []memberWindow{part}
	prior.OverrideTarget = instance.window.program.ID + "/" + prior.Target.Element + "/" + prior.window.From
	check := func(want []onceInputAttribution) {
		t.Helper()
		got, err := new(configuredTrial).affectedInputScope(instance, prior)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("原普通覆盖获权范围 %v，预期 %v，错误 %v", got, want, err)
		}
	}
	check(prior.scope)
	instance.element.Method = "ADOPTED_AMOUNT"
	check(nil)
	instance.element.Method = "FIXED"
	instance.window.parts[0].basis.Group.Employer = f.NewID()
	check(nil)
	instance.window.parts[0] = part
	instance.window.parts[0].span.From = "2027-04-19"
	check(nil)
	instance.window.parts[0] = part
	instance.window.program.ID = f.NewID()
	check(nil)
}
