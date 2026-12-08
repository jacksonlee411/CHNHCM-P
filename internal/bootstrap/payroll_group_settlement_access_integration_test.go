//go:build integration

package bootstrap_test

import (
	"net/url"
	"slices"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollGroupSettlementDuties117(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "117 唐岑")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	second := x.payGroup("117-B", "CALENDAR", 10)
	x.memberCalendar(second, "2027-04", "", "", "")
	m := x.newPeriodClerk()
	seal := m.payrollRole("甲乙工资封存", "payroll.seal")
	publish := m.payrollRole("独立工资单发布", "payroll.publish")
	readRun := m.payrollRole("工资核算", "payroll.read", "payroll.run")
	groupA := a.PayrollAttribution{Payer: x.sample.entity, Definition: x.group["definitionId"].(string), Group: x.group["id"].(string)}
	groupB := a.PayrollAttribution{Payer: groupA.Payer, Definition: groupA.Definition, Group: second["id"].(string)}
	scope := func(groups ...string) *a.PayrollScope {
		v := &a.PayrollScope{Payer: a.ScopeValue{ID: groupA.Payer}, Definition: a.ScopeValue{ID: groupA.Definition}}
		for _, id := range groups {
			v.Groups = append(v.Groups, a.ScopeValue{ID: id})
		}
		return v
	}
	managerID := m.create("117-group-manager", m.owner, m.password)
	manager := x.f.login("117-group-manager", m.password)
	m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: managerID,
		Limit: &a.ManagementLimit{Owner: m.owner, Role: seal, ConfigID: seal, Rights: []string{"assign"}, Attribution: scope(groupA.Group)}}, 200)
	assign := func(role string, groups ...string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "grant.issue", Source: "duty", Subject: m.account, Role: role, ConfigID: role, Attribution: scope(groups...)}
	}
	m.cmd(manager, assign(seal, groupA.Group, groupB.Group), 403)
	m.cmd(manager, assign(publish, groupA.Group), 403)
	first := m.cmd(manager, assign(seal, groupA.Group), 200)["target"].(string)
	m.cmd(m.root, assign(readRun, groupA.Group, groupB.Group), 200)
	origin, err := url.Parse(x.f.server.URL)
	must(t, err)
	store := accessdb.Store{Instance: m.instance, Pool: x.f.runtime.Pool}
	check := func(actor *browser, action, kind string, fact *a.PayrollAttribution, allowed bool, expires *time.Time) {
		t.Helper()
		tx, err := store.Pool.Begin(x.f.ctx)
		must(t, err)
		defer tx.Rollback(x.f.ctx)
		guard, err := store.Guard(x.f.ctx, tx, a.Credentials{Token: actor.client.Jar.Cookies(origin)[0].Value, CSRF: actor.csrf, Write: true})
		must(t, err)
		d, err := guard.Decide(x.f.ctx, a.Intent{Action: action, Kind: kind, EnterpriseID: m.enterprise, PayrollAssignment: x.id, Attribution: fact})
		must(t, err)
		if d.Allowed != allowed || slices.Contains(d.ReadFields, "amount") != allowed || len(d.WriteFields) != 0 {
			t.Fatalf("%s %s %+v: got %+v, want allowed and amount %v", action, kind, fact, d, allowed)
		}
		must(t, guard.ValidateUse())
		if expires != nil {
			time.Sleep(time.Until(*expires))
			if err := guard.ValidateUse(); err == nil {
				t.Fatal("提交前代理到期后仍允许使用原判定")
			}
		}
	}
	check(m.clerk, "payroll.seal", "payroll-target", &groupA, true, nil)
	check(m.clerk, "payroll.seal", "payroll-target", &groupB, false, nil)
	check(m.clerk, "payroll.publish", "payroll-target", &groupA, false, nil)
	for _, kind := range []string{"payroll-entry", "payroll-attribution-entry", "payroll-target"} {
		check(m.clerk, "payroll.seal", kind, nil, false, nil)
	}
	for _, fact := range []a.PayrollAttribution{
		{Payer: groupA.Payer, Definition: groupA.Definition},
		{Payer: f.NewID(), Definition: groupA.Definition, Group: groupA.Group},
		{Payer: groupA.Payer, Definition: f.NewID(), Group: groupA.Group},
	} {
		check(m.clerk, "payroll.seal", "payroll-target", &fact, false, nil)
	}
	other := m.cmd(m.root, assign(seal, groupB.Group), 200)["target"].(string)
	check(m.clerk, "payroll.seal", "payroll-target", &groupA, true, nil)
	check(m.clerk, "payroll.seal", "payroll-target", &groupB, true, nil)
	check(m.clerk, "payroll.publish", "payroll-target", &groupB, false, nil)
	publisherID := m.create("117-publisher", m.owner, m.password)
	publisher := x.f.login("117-publisher", m.password)
	publication := assign(publish, groupA.Group, groupB.Group)
	publication.Subject = publisherID
	m.cmd(m.root, publication, 200)
	check(publisher, "payroll.publish", "payroll-target", &groupA, true, nil)
	check(publisher, "payroll.publish", "payroll-target", &groupB, true, nil)
	check(publisher, "payroll.seal", "payroll-target", &groupA, false, nil)
	check(publisher, "payroll.read", "payroll-target", &groupA, false, nil)
	for _, kind := range []string{"payroll-entry", "payroll-attribution-entry", "payroll-target"} {
		check(publisher, "payroll.publish", kind, nil, false, nil)
	}
	m.revoke(first)
	check(m.clerk, "payroll.seal", "payroll-target", &groupA, false, nil)
	check(m.clerk, "payroll.seal", "payroll-target", &groupB, true, nil)

	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "8000", "0")
	candidate := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)["id"].(string)
	confirm := planBody{"periodId": period, "candidateId": candidate}
	m.clerk.call("POST", x.term+"/settlement/confirm", confirm, f.NewID(), 403)
	seals := "SELECT count(*) FROM payroll.sealed_result WHERE candidate_id=$1"
	if x.f.scalar(seals, candidate) != 0 {
		t.Fatal("仅具乙组职责的经办人封存了甲组候选")
	}
	result := x.b.call("POST", x.term+"/settlement/confirm", confirm, f.NewID(), 200)["id"].(string)
	path := payrollAPI + "/results/" + result + "/publish"
	proxy := assign(publish, groupB.Group)
	until := time.Now().Add(5 * time.Second)
	proxy.Source, proxy.Until = "proxy", &until
	limited := m.cmd(m.root, proxy, 200)["target"].(string)
	check(m.clerk, "payroll.publish", "payroll-target", &groupB, true, &until)
	check(m.clerk, "payroll.publish", "payroll-target", &groupB, false, nil)
	m.clerk.call("POST", path, planBody{}, f.NewID(), 403)
	slips := "SELECT count(*) FROM payroll.payslip WHERE result_id=$1"
	if x.f.scalar(seals, candidate) != 1 || x.f.scalar(slips, result) != 0 {
		t.Fatal("发布拒绝后原号的封存数或工资单数有误")
	}
	key := f.NewID()
	slip := x.b.call("POST", path, planBody{}, key, 200)["id"]
	if retry := x.b.call("POST", path, planBody{}, key, 200); retry["id"] != slip || x.f.scalar(slips, result) != 1 {
		t.Fatal("企业发布职责重送产生了不同工资单", retry)
	}
	t.Logf("候选 %s，封存 %s，工资单 %s，按原号 403 (0,0)、企业封存 (1,0)、403 (1,0)、企业发布及重送 (1,1)。封存甲 %s 乙 %s，发布代理 %s", candidate, result, slip, first, other, limited)
}
