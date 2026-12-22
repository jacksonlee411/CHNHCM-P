//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Wait only after a retained candidate has used both its assignment and
// accumulator rights. No clock override and no policy edits during the read.
func TestPayrollWindows326(t *testing.T) {
	x := jointPayrollNamed(t, "五月期间授权")
	group := x.group326("MAY")
	x.membership(group, may326, "主岗五月", "")
	m := x.newPeriodClerk()
	m.issue326(m.payrollRole("工资查阅", "payroll.read"), group)
	acc := m.payrollRole("累计查阅", "payroll.accumulator.read")
	open := m.payrollRole("期初登记", "payroll.accumulator.opening")
	var post string
	for _, g := range viewMgmt(t, m.root, "grants?subject="+m.account).Grants {
		if g.Purpose == "employment" {
			post = g.ID
		}
	}
	if post == "" {
		t.Fatal("未取得初始任职授权")
	}
	scope := &a.PayrollScope{Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
	issue := func(role string, from, until *time.Time) string {
		op := a.ManagementCommand{Operation: "grant.issue", Role: role, ConfigID: role, Subject: m.account, Source: "duty", Attribution: scope, From: from, Until: until}
		if until != nil {
			op.Source = "proxy"
		}
		return m.cmd(m.root, op, 200)["target"].(string)
	}
	path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + x.sample.entity + "&page=1"
	store := x.f.runtime.Payroll.(*paydb.Store)
	original := store.CandidateDirectory
	defer func() { store.CandidateDirectory = original }()
	deadline := func() time.Time {
		var cut time.Time
		must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT clock_timestamp()+interval '4 seconds'").Scan(&cut))
		return cut
	}
	check := func(cut, resume time.Time, status int, allowed bool) {
		t.Helper()
		var waited bool
		if !cut.IsZero() {
			store.CandidateDirectory = func(ctx context.Context, c f.Credentials) (person.CandidateName, error) {
				var live bool
				err := x.f.admin.QueryRow(ctx, "SELECT clock_timestamp()<$1::timestamptz", cut).Scan(&live)
				if err != nil || !live {
					return nil, fmt.Errorf("尚未取得候选就已到期 %v", err)
				}
				if _, err = x.f.admin.Exec(ctx, "SELECT pg_sleep(greatest(0,extract(epoch from ($1::timestamptz-clock_timestamp())))::double precision+0.04)", resume); err != nil {
					return nil, err
				}
				waited = true
				return original(ctx, c)
			}
		}
		got, body, err := m.clerk.response("GET", path, nil, "")
		store.CandidateDirectory = original
		must(t, err)
		if got != status || waited != !cut.IsZero() {
			t.Fatalf("选人返回 %d 预期 %d 等待 %t %v", got, status, waited, body["code"])
		}
		if status != 200 {
			if body["items"] != nil || body["hasMore"] != nil || strings.Contains(fmt.Sprint(body), x.sample.person) {
				t.Fatal("授权中断仍返回候选")
			}
			return
		}
		rows := body["items"].([]any)
		if len(rows) != 1 || rows[0].(planBody)["id"] != x.sample.person || rows[0].(planBody)["capabilities"].(planBody)["opening"].(planBody)["allowed"] != allowed {
			t.Fatal("人员或期初办理资格不符", allowed)
		}
	}
	var now time.Time
	steady := issue(acc, nil, nil)
	cut := deadline()
	openingGrant := issue(open, &cut, nil)
	check(cut, cut, 200, false)
	check(now, now, 200, true)
	t.Log("09 取得人选之后生效的登记权只影响下一次办理")
	// Keep the original selection and payload. Withdraw only the right to
	// enter the opening balance, leaving the wage and accumulator reads intact.
	config := issue(m.payrollRole("累计配置", "payroll.accumulator.configure"), nil, nil)
	definition := m.clerk.call("POST", payrollAPI+"/balance-definitions", p.BalanceDefinitionCommand{Action: "create", BalanceValue: p.BalanceValue{
		Period: f.Period{From: "1900-01-01"}, Code: "gross", Name: "期初应发", Dimension: "person", Currency: "CNY", Stage: "gross", Members: []p.BalanceMember{{Member: "GROSS", Sign: 1}},
	}}, f.NewID(), 200)
	m.revoke(config)
	selected := m.clerk.call("GET", path, nil, "", 200)["items"].([]any)[0].(planBody)
	if selected["capabilities"].(planBody)["opening"].(planBody)["allowed"] != true {
		t.Fatal("期初尚不可登记")
	}
	command := p.OpeningBalanceCommand{Action: "opening", Person: selected["personId"].(string), Payer: selected["payerId"].(string), Month: "2025-05", Source: f.NewID(),
		Lines: []p.OpeningBalanceLine{{Revision: definition["revision"].(string), SourceLine: "may-opening", Member: "GROSS", Amount: 800000}}}
	key := f.NewID()
	balance := payrollAPI + "/balances?fromMonth=2025-05&toMonth=2025-05&payerId=" + command.Payer + "&personId=" + command.Person
	readBefore := m.clerk.call("GET", balance, nil, "", 200)
	m.revoke(openingGrant)
	before := x.ledger("")
	check(now, now, 200, false)
	readAfter := m.clerk.call("GET", balance, nil, "", 200)
	if !reflect.DeepEqual(readBefore, readAfter) || readAfter["throughSequence"] != float64(0) {
		t.Fatal("撤登记权后累计序号变化")
	}
	denied := m.clerk.call("POST", payrollAPI+"/opening-balances", command, key, 404)
	if denied["code"] != "M10_UNAVAILABLE" || len(denied) != 2 || !maps.Equal(before, x.ledger("")) {
		t.Fatal("旧选择仍能办或改变工资原账")
	}
	issue(open, nil, nil)
	check(now, now, 200, true)
	created := m.clerk.call("POST", payrollAPI+"/opening-balances", command, key, 200)
	if !f.ValidID(created["id"].(string)) || created["throughSequence"] != float64(1) {
		t.Fatal("恢复权后未按原号首次登记")
	}
	t.Log("15 单撤期初登记仍可查阅，原选择拒办且零新增，补权同号办理")
	m.revoke(steady)
	for _, gap := range []time.Duration{time.Second, 0} {
		cut = deadline()
		from := cut.Add(gap)
		issue(acc, nil, &cut)
		steady = issue(acc, &from, nil)
		want := 403
		if gap == 0 {
			want = 200
		}
		check(cut, from, want, true)
		check(now, now, 200, true)
		if gap != 0 {
			m.revoke(steady)
		}
	}
	cut = deadline()
	issue(acc, nil, &cut)
	check(cut, cut, 200, true)
	t.Log("10 12 累计权空档一秒整页终止，同刻接替及独立覆盖均可继续")
	m.revoke(post)
	role := m.role("employment", "enterprise", m.enterprise)
	targets := m.root.call("GET", "/api/v1/access/query-targets?subject="+m.account+"&role="+role.ID, nil, "", 200)
	for _, entry := range targets["rows"].([]any) {
		row := entry.(planBody)
		if row["id"] != x.id {
			continue
		}
		cut = deadline()
		from := cut.Add(time.Second)
		cmd := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, Scope: role.Scope, Fields: role.Fields, QueryTarget: x.id, TargetVersion: row["version"].(string), Source: "proxy", Until: &cut}
		m.cmd(m.root, cmd, 200)
		cmd.Source, cmd.From, cmd.Until = "duty", &from, nil
		m.cmd(m.root, cmd, 200)
		check(cut, from, 403, true)
		check(now, now, 200, true)
		t.Log("11 任职代理到期一秒后本职接替，首次丢弃、下一次正确")
		return
	}
	t.Fatal("指定任职未找到")
}
