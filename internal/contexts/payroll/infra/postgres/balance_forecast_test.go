package postgres

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestBalanceForecastRows(t *testing.T) {
	q := p.BalanceQuery{From: "2025-07", To: "2025-08", Payer: "P1"}
	def := func(id, code, stage, dimension string, members ...p.BalanceMember) p.BalanceDefinition {
		return p.BalanceDefinition{ID: id, Revision: "current-" + id, BalanceValue: p.BalanceValue{Code: code, Stage: stage, Dimension: dimension, Members: members}}
	}
	defs := []p.BalanceDefinition{
		def("D2", "NET", "net", "person", p.BalanceMember{Member: "GROSS", Sign: 1}, p.BalanceMember{Member: "PERSONAL", Sign: -1}, p.BalanceMember{Member: "TAX", Sign: -1}),
		def("D3", "NETPOST", "net", "assignment", p.BalanceMember{Member: "NET", Sign: 1}),
		def("D1", "GROSS", "gross", "assignment", p.BalanceMember{Member: "GROSS", Sign: 1}),
	}
	posted := func(month, rev, code, post string, cents int64) p.PayrollBalanceLine {
		return p.PayrollBalanceLine{Month: month, Code: code, OpeningBalanceLine: p.OpeningBalanceLine{Assignment: post, Revision: rev, Amount: cents}}
	}
	lines := []p.PayrollBalanceLine{
		posted("2025-07", "sameCode", "GROSS", "J1", 999), posted("2025-08", "old", "GROSS", "J1", 1000000),
		posted("2025-08", "old", "GROSS", "J2", 1000000), posted("2025-07", "prev", "NET", "", 1804650),
		posted("2025-08", "next", "NET", "", 2000000), posted("2025-08", "next", "NET", "", -195350),
		posted("2025-08", "jobs", "NETPOST", "J2", 800000), posted("2025-08", "jobs", "NETPOST", "J1", 1004650),
	}
	ids := map[string]string{"sameCode": "retired", "old": "D1", "prev": "D2", "next": "D2", "jobs": "D3"}
	basis := forecastBasis{posts: map[string][]string{"P1": {"J1", "J2", "J3"}}, increments: map[string][]p.OpeningBalanceLine{
		"P1": {{Assignment: "J1", Member: "GROSS", Amount: 200000}, {Assignment: "J1", Member: "TAX", Amount: 17200},
			{Assignment: "J1", Member: "PERSONAL"}, {Assignment: "J1", Member: "NET", Amount: 182800}, {Assignment: "J2", Member: "NET"}},
		"P2": {{Assignment: "J1", Member: "GROSS", Amount: 911}},
	}}
	result, err := forecastRows(q, basis, defs, lines, ids)
	if err != nil || result.Mode != "proposal" || result.Condition != "awaitingAssessment" || len(result.Rows) != 7 {
		t.Fatal(result, err)
	}
	g, j2, j3, net := result.Rows[0], result.Rows[1], result.Rows[2], result.Rows[3]
	if *g.Posted != 1000000 || *g.Current != 200000 || *g.Projected != 1200000 || !slices.Equal(*g.ProjectedMissing, []string{"2025-07"}) ||
		j2.Unavailable != "noMember" || j2.Reached || j2.Projected != nil || *j2.Posted != 1000000 || j3.Posted != nil || len(j3.PostedMissing) != 2 ||
		net.Unavailable != "notReached" || net.Current != nil || net.ProjectedMissing != nil || *net.Posted != 3609300 {
		t.Fatal(result.Rows)
	}
	q.Candidate = "open"
	result, err = forecastRows(q, basis, defs, lines, ids)
	if err != nil || result.Mode != "candidate" || result.Condition != "awaitingSeal" {
		t.Fatal(err)
	}
	n, j1, zero, empty := result.Rows[3], result.Rows[4], result.Rows[5], result.Rows[6]
	if *n.Current != 182800 || *n.Projected != 3792100 || len(*n.ProjectedMissing) != 0 || *j1.Projected != 1187450 ||
		!zero.Reached || *zero.Current != 0 || *zero.Projected != 800000 || empty.Unavailable != "noMember" {
		t.Fatal(result.Rows)
	}
	for _, tc := range []struct {
		row  p.PayrollForecastRow
		want string
	}{{n, `"projectedMissingMonths":[]`}, {zero, `"currentCents":0`}, {empty, `"postedMissingMonths":["2025-07","2025-08"]`}} {
		encoded, e := json.Marshal(tc.row)
		if e != nil || !bytes.Contains(encoded, []byte(tc.want)) {
			t.Fatal(string(encoded), e)
		}
	}
	q.Assignment = "J2"
	result, err = forecastRows(q, basis, defs, lines, ids)
	if err != nil || len(result.Rows) != 2 || result.Rows[0].Assignment != "J2" || result.Rows[1].Assignment != "J2" {
		t.Fatal(err, result)
	}
	q.Assignment = ""
	q.Code = "NET"
	lines = append(lines, posted("2025-07", "prev", "NET", "", math.MaxInt64-3609300))
	if result, err = forecastRows(q, basis, defs, lines, ids); err == nil || result != nil {
		t.Fatal("overflow")
	}
}

func TestBalanceForecastPosts(t *testing.T) {
	one, two := f.NewID(), f.NewID()
	got, e := forecastPosts([]p.Trial{{Assignment: "J2", Attributions: []p.AttributionSegment{{Payer: one}, {Payer: two}, {Payer: one}}}, {Assignment: "J1", Attributions: []p.AttributionSegment{{Payer: one}}}})
	if e != nil || !slices.Equal(got[one], []string{"J1", "J2"}) || !slices.Equal(got[two], []string{"J2"}) {
		t.Fatal(got, e)
	}
}

func TestForecastFilterRequiresKnownRejection(t *testing.T) {
	for _, err := range []error{missing(), notRegular(), incomeSourceChanged(), invalid("无效试算")} {
		if !unavailablePlan(err) {
			t.Fatal("lost row rejection", err)
		}
	}
	for _, err := range []error{errors.Join(notRegular(), forbidden()), f.Fail(409, "M10_INCOME_CHANGED", "伪码"), f.Fail(401, "EXPIRED", "会话截止"), forbidden(), f.Fail(409, "OTHER_CONFLICT", "守卫冲突"), f.Fail(409, "M10_INCOME_BUSY", "工资依据被占用"), f.Fail(409, "CONTRIBUTION_CHANGED", "未核实的冲突"), f.Fail(503, "DB", "依赖不可用")} {
		if unavailablePlan(err) {
			t.Fatal("filtered dependency", err)
		}
	}
}

func TestSettlementVerificationNeedsUnambiguousChange(t *testing.T) {
	for _, changed := range []error{tax.AdoptionChanged(), incomeSourceChanged()} {
		wrapped := fmt.Errorf("source: %w", changed)
		if review, visible, err := visibleSourceChange(false, wrapped); !review || !visible || err != nil {
			t.Fatal("confirmed change", err)
		}
		for _, cause := range []error{f.Fail(409, "M10_INCOME_BUSY", "争锁"), f.Fail(409, "M11_ADOPTION_CHANGED", "伪码"), f.Fail(403, "OTHER", "依赖拒绝"), f.Fail(404, "OTHER", "缺件"), f.Fail(409, "CONTRIBUTION_CHANGED", "未核实")} {
			for _, err := range []error{cause, errors.Join(wrapped, cause), errors.Join(cause, wrapped)} {
				if review, visible, failure := visibleSourceChange(true, err); review || visible || !errors.Is(failure, err) || IsIncomeSourceChanged(err) || tax.IsAdoptionChanged(err) {
					t.Fatal("unproven change", err)
				}
			}
		}
	}
}
