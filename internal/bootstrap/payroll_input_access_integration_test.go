//go:build integration

package bootstrap_test

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	workdb "chnhcm.local/chnhcm/internal/contexts/worktime/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestPayrollInputAccess520(t *testing.T) {
	main := newPayrollNamed(t, "MONTH", "520 林蕴")
	side := main.secondPost("2027-04-21")
	fx := main.f
	m := newQueryManager(fx, main.sample.bu)
	for _, x := range []*payrollCase{main, side} {
		// The source role is independent of both wage rights and M09.
		m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	}
	if got := fx.scalar("SELECT count(*) FROM payroll.membership_period WHERE assignment_id IN ($1,$2)", main.id, side.id); got != 0 {
		t.Fatal("source assignment must not be selected by prior membership", got)
	}
	const candidates = "/api/v1/access/query-targets?role=payroll-source-assignment-scope&q="
	who := url.QueryEscape("520 林蕴")
	list := func(b *browser, expected ...string) {
		t.Helper()
		rows := b.call("GET", candidates+who, nil, "", 200)
		var ids []string
		for _, v := range rows["rows"].([]any) {
			row := v.(planBody)
			ids = append(ids, row["id"].(string))
			number, ok := row["number"].(string)
			if len(row) != 4 || row["record"] == nil || row["name"] != "520 林蕴" || !ok || number == "" {
				t.Fatal("source scope search must expose only the assignment identity and label", row)
			}
		}
		slices.Sort(ids)
		slices.Sort(expected)
		if !slices.Equal(ids, expected) || rows["total"] != float64(len(expected)) {
			t.Fatalf("actual candidate scope: %v, total %v, expected %v", ids, rows["total"], expected)
		}
	}
	list(m.root, main.id, side.id)
	role := func(kind, id, name, action string, read, write []string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: id},
			NewFields: &a.Definition{Kind: "fields", Name: name + "字段", Read: read, Write: write}}
	}
	mainRole := m.cmd(m.root, role(a.PayrollSourceScope, main.id, "520 主岗来源读", a.AttendanceRead, []string{"quantity"}, nil), 200)["target"].(string)
	sideRole := m.cmd(m.root, role(a.PayrollSourceScope, side.id, "520 兼岗来源读", a.AttendanceRead, []string{"quantity"}, nil), 200)["target"].(string)
	m.cmd(m.root, role(a.PayrollSourceScope, main.id, "仅日期不能发放", a.AttendanceRead, []string{"workDates"}, nil), 400)
	m.cmd(m.root, role(a.PayrollSourceScope, f.NewID(), "不存在的任职", a.AttendanceRead, []string{"quantity"}, nil), 403)
	managerID := m.create("f520-delegate", m.owner, m.password)
	// Both positions have configured scopes. Neither is part of this
	// account's empty grant list, but their role choices do use the name.
	for _, tc := range []struct {
		name, path string
		status     int
	}{
		{"unused-source", "grants?subject=" + managerID, 200},
		{"visible-source", "roles?object=" + mainRole, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var code int
			var view planBody
			var failure error
			waitForPersonCutoff326(t, fx, m.root.subject, main.sample.person, func() {
				code, view, failure = m.root.response("GET", "/api/v1/access/"+tc.path, nil, "")
			})
			must(t, failure)
			if code != tc.status || view["targets"] != nil {
				t.Fatal("来源任职姓名截止", code, tc.status)
			}
		})
	}
	delegate := fx.login("f520-delegate", m.password)
	m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: managerID, Limit: &a.ManagementLimit{
		Role: mainRole, ConfigID: mainRole, Owner: m.owner, Rights: []string{"assign", "policy", "role"},
	}}, 200)
	list(delegate, main.id)
	knownOwn := delegate.call("GET", candidates+main.id, nil, "", 200)
	if knownOwn["total"] != float64(1) || knownOwn["rows"].([]any)[0].(planBody)["id"] != main.id {
		t.Fatal("the exact assignment identifier did not locate the permitted term", knownOwn)
	}
	if wrong := delegate.call("GET", candidates+side.id, nil, "", 200); wrong["total"] != float64(0) || len(wrong["rows"].([]any)) != 0 {
		t.Fatal("knowing a different assignment identifier bypassed the delegated search", wrong)
	}
	assignmentPath := "/api/v1/assignments/" + main.id + "?businessAt=2027-06-01"
	main.b.call("GET", assignmentPath, nil, "", 200)
	status, _, err := delegate.response("GET", assignmentPath, nil, "")
	must(t, err)
	if status != 403 && status != 404 {
		t.Fatal("source scope administration must not imply M04 business reads", status)
	}
	beforeGrants := fx.scalar("SELECT count(*) FROM access.grant_assignment")
	issue := func(id string) a.ManagementCommand {
		return a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: id, ConfigID: id, Source: "duty"}
	}
	m.cmd(delegate, issue(sideRole), 403)
	if got := fx.scalar("SELECT count(*) FROM access.grant_assignment"); got != beforeGrants {
		t.Fatal("out-of-scope candidate or grant was persisted", got)
	}
	sourceGrant := m.cmd(delegate, issue(mainRole), 200)["target"].(string)
	schedule := func(id, kind, targetID, name string) a.ManagementCommand {
		in := role(kind, targetID, name, a.AttendanceRead, []string{"quantity"}, nil)
		in.Version.DefinitionID, in.Version.EffectiveOn = id, "2099-01-01"
		in.Revision = 1
		return in
	}
	m.cmd(m.root, schedule(mainRole, a.PayrollSourceScope, side.id, "已有主岗授予不能改到兼岗"), 400)
	m.cmd(m.root, schedule(mainRole, "enterprise", m.enterprise, "已有单岗授予不能扩大到企业"), 400)
	pendingRole := m.cmd(m.root, role(a.PayrollSourceScope, main.id, "先排期再授予", a.AttendanceRead, []string{"quantity"}, nil), 200)["target"].(string)
	m.cmd(m.root, schedule(pendingRole, a.PayrollSourceScope, side.id, "未发角色可另排兼岗"), 200)
	m.cmd(m.root, issue(pendingRole), 400)
	m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: managerID, Limit: &a.ManagementLimit{
		Role: pendingRole, ConfigID: pendingRole, Owner: m.owner, Rights: []string{"assign"},
	}}, 400)
	noConfig := issue(mainRole)
	noConfig.ConfigID = ""
	m.cmd(m.root, noConfig, 409)

	dsn, err := url.Parse(fx.server.URL)
	must(t, err)
	store := accessdb.Store{Pool: fx.runtime.Pool, Instance: fx.instance, EnterpriseID: func(context.Context) (string, error) { return m.enterprise, nil }}
	withGuard := func(t *testing.T, fn func(context.Context, a.Guard)) {
		t.Helper()
		err := pgx.BeginFunc(fx.ctx, fx.runtime.Pool, func(tx pgx.Tx) error {
			guard, err := store.Guard(fx.ctx, tx, a.Credentials{Token: m.clerk.client.Jar.Cookies(dsn)[0].Value})
			if err != nil {
				return err
			}
			fn(guard.Bind(fx.ctx), guard)
			return guard.ValidateUse()
		})
		must(t, err)
	}
	const month = "2027-06"
	sourcePath := "/api/v1/worktime/assignments/" + main.id + "/attendance?month=" + month
	original := main.b.call("POST", sourcePath, planBody{"days": 2, "dates": []string{"2027-06-01", "2027-06-02"}}, f.NewID(), 200)
	fact := readAttendanceFact(t, fx, m.enterprise, main.id, month, original["revision"].(string))
	target := fact.Target
	withGuard(t, func(ctx context.Context, g a.Guard) {
		entry, err := a.PayrollOriginEntry(ctx, g, a.AttendanceRead, target)
		must(t, err)
		got, err := a.PayrollOriginAccess(ctx, g, a.AttendanceRead, fact, nil)
		must(t, err)
		if !entry.Allowed || len(entry.ReadFields) != 0 || !got.Allowed || !slices.Equal(got.ReadFields, []string{"quantity"}) {
			t.Fatalf("actual source-only account: entry %+v, original %+v", entry, got)
		}
		other := fact
		other.Target.AssignmentID = side.id
		blocked, err := a.PayrollOriginAccess(ctx, g, a.AttendanceRead, other, nil)
		must(t, err)
		if blocked.Allowed {
			t.Fatal("grant covered another assignment of the same person")
		}
		legacy, err := g.Decide(ctx, a.Intent{Kind: "payroll-target", EnterpriseID: m.enterprise, Action: a.AttendanceRead, PayrollAssignment: main.id})
		must(t, err)
		if legacy.Allowed {
			t.Fatal("generic intent bypassed the exact source fact")
		}
	})
	count := fx.scalar("SELECT count(*) FROM worktime.publication")
	m.clerk.call("POST", sourcePath, planBody{"days": 3, "dates": []string{"2027-06-01", "2027-06-02", "2027-06-03"},
		"expectedRevision": fact.Revision}, f.NewID(), 403)
	if fx.scalar("SELECT count(*) FROM worktime.publication") != count {
		t.Fatal("a read-only subject produced a confirmation")
	}
	m.revoke(sourceGrant)
	withGuard(t, func(ctx context.Context, g a.Guard) {
		got, err := a.PayrollOriginAccess(ctx, g, a.AttendanceRead, fact, nil)
		must(t, err)
		if got.Allowed {
			t.Fatal("original source still readable after revoke in the same session")
		}
	})

	// This checks the provider against a published calendar and real grants.
	// It does not represent an M10 input write (C owns that endpoint).
	main.permitPayroll()
	group := main.payGroup("520-ACCESS", "CALENDAR", 10)
	calendar := main.memberCalendar(group, month, "", "", "")
	main.membership(group, "2026-11-01", "520 核算归属", "")
	attribution := a.PayrollAttribution{Payer: main.sample.entity, Definition: group["definitionId"].(string), Group: group["id"].(string)}
	browserFor := func(t *testing.T, b *browser) *browser {
		copy := *b
		fixture := *b.f
		fixture.t = t
		copy.f = &fixture
		return &copy
	}
	payrollGrant := func(t *testing.T, at a.PayrollAttribution, name, action string, read, write []string) string {
		t.Helper()
		issuer := browserFor(t, m.root)
		roleID := m.cmd(issuer, role("payroll_attribution", fx.instance, name, action, read, write), 200)["target"].(string)
		grant := issue(roleID)
		grant.Attribution = &a.PayrollScope{Payer: a.ScopeValue{ID: at.Payer}, Definition: a.ScopeValue{ID: at.Definition},
			Groups: []a.ScopeValue{{ID: at.Group}}}
		return m.cmd(issuer, grant, 200)["target"].(string)
	}
	revoke := func(t *testing.T, id string) {
		t.Helper()
		m.cmd(browserFor(t, m.root), a.ManagementCommand{Operation: "grant.revoke", Subject: m.account, ID: id, Revision: 1}, 200)
	}
	amountFields := []string{"inputOperation", "inputAmount"}
	inputRead := payrollGrant(t, attribution, "520 输入查阅", a.PayrollInputRead, amountFields, nil)
	dates := f.Period{From: month + "-01", Until: "2027-07-01"}
	inputTarget := a.PayrollInputTarget{AssignmentID: main.id, PeriodID: calendar["periodId"].(string),
		CalendarID: calendar["id"].(string), CalendarRevision: calendar["revision"].(string),
		ElementID: f.NewID(), Operation: "add", Dates: dates}
	inputTarget.Spans = []a.PayrollInputSpan{{Group: attribution, AssignmentID: main.id, PeriodID: inputTarget.PeriodID,
		CalendarID: inputTarget.CalendarID, CalendarRevision: inputTarget.CalendarRevision, Dates: dates}}
	t.Run("first_input_candidate", func(t *testing.T) {
		payrollBrowser := browserFor(t, main.b)
		mainCase, sideCase := *main, *side
		mainCase.b, sideCase.b = payrollBrowser, payrollBrowser
		groupB := payrollBrowser.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-25", "code": "520-INPUT-B",
			"name": "520 兼岗输入", "employerId": main.sample.entity, "definitionId": attribution.Definition,
			"basis": "CALENDAR", "payDay": 12}, f.NewID(), 200)
		calendarB := mainCase.memberCalendar(groupB, month, "", "", "")
		sideCase.membership(groupB, dates.From, "520 兼岗归组", "")
		atB := a.PayrollAttribution{Payer: attribution.Payer, Definition: groupB["definitionId"].(string), Group: groupB["id"].(string)}
		targetB := inputTarget
		targetB.AssignmentID, targetB.PeriodID = side.id, calendarB["periodId"].(string)
		targetB.CalendarID, targetB.CalendarRevision = calendarB["id"].(string), calendarB["revision"].(string)
		targetB.Spans = []a.PayrollInputSpan{{Group: atB, AssignmentID: side.id, PeriodID: targetB.PeriodID,
			CalendarID: targetB.CalendarID, CalendarRevision: targetB.CalendarRevision, Dates: dates}}

		assertCandidate := func(target a.PayrollInputTarget, fields []string, canRead, canSubmit bool) {
			t.Helper()
			withGuard(t, func(ctx context.Context, g a.Guard) {
				read, err := a.PayrollInputCandidateAccess(ctx, g, fx.instance, m.enterprise, target)
				must(t, err)
				submit, err := a.PayrollInputCandidateSubmitAccess(ctx, g, fx.instance, m.enterprise, target, fields)
				must(t, err)
				if read.Allowed != canRead || submit.Allowed != canSubmit || len(read.WriteFields)+len(submit.ReadFields) != 0 ||
					canSubmit && !slices.Equal(submit.WriteFields, fields) || !canSubmit && len(submit.WriteFields) != 0 {
					t.Fatalf("input candidate: read %+v and submit %+v, expected %v/%v", read, submit, canRead, canSubmit)
				}
			})
		}
		payrollGrant(t, atB, "520 兼岗金额送交", a.PayrollInputSubmit, nil, amountFields)
		assertCandidate(inputTarget, amountFields, true, false)
		assertCandidate(targetB, amountFields, false, false)
		readB := payrollGrant(t, atB, "520 兼岗输入查阅", a.PayrollInputRead, amountFields, nil)
		assertCandidate(targetB, amountFields, true, true)
		assertCandidate(inputTarget, amountFields, true, false)

		rate := []string{"inputOperation", "inputRate", "quantity", "inputUnit"}
		for _, key := range rate[1:] {
			payrollGrant(t, atB, "520 单授 "+key, a.PayrollInputSubmit, nil, []string{"inputOperation", key})
		}
		assertCandidate(targetB, rate, true, false)
		rateB := payrollGrant(t, atB, "520 兼岗完整量价送交", a.PayrollInputSubmit, nil, rate)
		assertCandidate(targetB, rate, true, true)
		revoke(t, rateB)
		assertCandidate(targetB, rate, true, false)
		revoke(t, readB)
		assertCandidate(targetB, amountFields, false, false)
		t.Logf("同一查询者从 A 任职 %s 的只读和 B 任职 %s 的只写起步，按实历 %s / %s 核完整形状和分撤权",
			main.id, side.id, inputTarget.CalendarID, targetB.CalendarID)
	})

	inputSubmit := payrollGrant(t, attribution, "520 输入送交", a.PayrollInputSubmit, nil, amountFields)
	input := a.PayrollInputFact{InstanceID: fx.instance, EnterpriseID: m.enterprise, InputID: f.NewID(), Target: inputTarget}
	checkInput := func(read, submit bool) {
		t.Helper()
		withGuard(t, func(ctx context.Context, g a.Guard) {
			entry, err := a.PayrollInputEntry(ctx, g, m.enterprise)
			must(t, err)
			candidate, err := a.PayrollInputCandidateAccess(ctx, g, fx.instance, m.enterprise, inputTarget)
			must(t, err)
			if candidate.Allowed != read || read && !slices.Equal(candidate.ReadFields, []string{"inputAmount", "inputOperation"}) {
				t.Fatalf("candidate before first input: %+v", candidate)
			}
			history, err := a.PayrollInputAccess(ctx, g, a.PayrollInputRead, input, nil)
			must(t, err)
			if history.Allowed {
				t.Fatal("a candidate without a saved revision was treated as an original")
			}
			result, err := a.PayrollInputAccess(ctx, g, a.PayrollInputSubmit, input, amountFields)
			must(t, err)
			if entry != read || result.Allowed != submit || len(result.ReadFields) != 0 {
				t.Fatalf("input with separate read and command rights: entry %v decision %+v", entry, result)
			}
			wage, err := g.Decide(ctx, a.Intent{Kind: "payroll-target", Action: "payroll.read", EnterpriseID: m.enterprise, Attribution: &attribution})
			must(t, err)
			if wage.Allowed {
				t.Fatal("input access implies a wage disclosure")
			}
		})
	}
	checkInput(true, true)
	m.revoke(inputSubmit)
	checkInput(true, false)
	payrollGrant(t, attribution, "520 输入送交另授", a.PayrollInputSubmit, nil, amountFields)
	m.revoke(inputRead)
	checkInput(false, false)

	t.Run("payer_eligibility_default_read", func(t *testing.T) {
		payrollBrowser := browserFor(t, main.b)
		definition := payrollBrowser.call("POST", payrollAPI+"/definitions", planBody{"code": "520-OTHER-REGULAR",
			"name": "520 资格开关另一工资定义", "from": "1900-01-01", "frequency": "MONTH",
			"currency": "CNY", "runType": "REGULAR"}, f.NewID(), 200)
		other := payrollBrowser.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-16", "code": "520-EMPTY-PAYER-GROUP",
			"name": "520 同主体无成员组", "employerId": main.sample.entity, "definitionId": definition["id"],
			"basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
		atOther := a.PayrollAttribution{Payer: attribution.Payer, Definition: other["definitionId"].(string), Group: other["id"].(string)}
		if atOther.Definition == attribution.Definition {
			t.Fatal("expected a real second payroll definition")
		}
		const countGroups = "SELECT count(*) FROM payroll.group_period WHERE instance_id=$1 AND employer_id=$2 AND period @> $3::date"
		if payrollBrowser.f.scalar(countGroups, fx.instance, attribution.Payer, "2026-11-15") != 1 ||
			payrollBrowser.f.scalar(countGroups, fx.instance, attribution.Payer, "2026-11-16") != 2 {
			t.Fatal("the payer's actual effective groups did not change on the selected day")
		}
		if payrollBrowser.f.scalar("SELECT count(*) FROM payroll.membership_share WHERE instance_id=$1 AND group_id=$2", fx.instance, atOther.Group) != 0 {
			t.Fatal("the effective second group must have no payroll members")
		}
		first := a.PayrollRuleSpan{Group: attribution, Period: f.Period{From: "2026-11-01"}}
		second := a.PayrollRuleSpan{Group: atOther, Period: f.Period{From: "2026-11-16"}}
		before := a.PayrollPayerEligibilityDefaultTarget{InstanceID: fx.instance, EnterpriseID: m.enterprise,
			PayerID: attribution.Payer, BusinessAt: "2026-11-15", Spans: []a.PayrollRuleSpan{first}}
		current := before
		current.BusinessAt, current.Spans = "2026-11-16", []a.PayrollRuleSpan{first, second}
		assertRead := func(target a.PayrollPayerEligibilityDefaultTarget, want bool) {
			t.Helper()
			withGuard(t, func(ctx context.Context, g a.Guard) {
				got, err := a.PayrollPayerEligibilityDefaultAccess(ctx, g, target)
				must(t, err)
				if got != want {
					t.Fatalf("%s with %d actual groups: read %v, expected %v", target.BusinessAt, len(target.Spans), got, want)
				}
			})
		}
		readA := payrollGrant(t, attribution, "520 首组规则只读", a.PayrollRuleRead, []string{a.PayrollRuleField}, nil)
		maintainB := payrollGrant(t, atOther, "520 另一组规则维护", a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField})
		assertRead(before, true)
		assertRead(current, false)
		payrollGrant(t, atOther, "520 另一组规则只读", a.PayrollRuleRead, []string{a.PayrollRuleField}, nil)
		assertRead(current, true)
		revoke(t, maintainB)
		assertRead(current, true)
		revoke(t, readA)
		assertRead(current, false)
		assertRead(before, false)
		t.Logf("付款主体 %s 同一会话核 11-15 单组、11-16 两实际定义 %s/%s 及空成员组 %s 的规则读权",
			attribution.Payer, attribution.Definition, atOther.Definition, atOther.Group)
	})
	t.Run("rule definition entry", func(t *testing.T) {
		priorAccount, priorClerk := m.account, m.clerk
		m.account = m.create("rule-entry-reader", m.owner, m.password)
		m.clerk = fx.login("rule-entry-reader", m.password)
		defer func() { m.account, m.clerk = priorAccount, priorClerk }()
		payrollBrowser := browserFor(t, main.b)
		other := payrollBrowser.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-16", "code": "520-EMPTY-DEFINITION-GROUP",
			"name": "520 同定义无成员组", "employerId": attribution.Payer, "definitionId": attribution.Definition,
			"basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
		atOther := a.PayrollAttribution{Payer: attribution.Payer, Definition: other["definitionId"].(string), Group: other["id"].(string)}
		if atOther.Definition != attribution.Definition || fx.scalar("SELECT count(*) FROM payroll.membership_share WHERE instance_id=$1 AND group_id=$2", fx.instance, atOther.Group) != 0 {
			t.Fatal("expected another actual group on the same definition with no members")
		}
		first := a.PayrollRuleSpan{Group: attribution, Period: f.Period{From: "2026-11-01"}}
		second := a.PayrollRuleSpan{Group: atOther, Period: f.Period{From: "2026-11-16"}}
		before := a.PayrollRuleDefinitionTarget{InstanceID: fx.instance, EnterpriseID: m.enterprise,
			DefinitionID: attribution.Definition, BusinessAt: "2026-11-15", Spans: []a.PayrollRuleSpan{first}}
		current := before
		current.BusinessAt, current.Spans = "2026-11-16", []a.PayrollRuleSpan{first, second}
		create := a.PayrollRuleCreateTarget{InstanceID: fx.instance, EnterpriseID: m.enterprise, DefinitionID: attribution.Definition,
			Effective: f.Period{From: "2026-11-01"}, Spans: current.Spans}
		check := func(entry, beforeDay, currentDay, preview bool) {
			t.Helper()
			withGuard(t, func(ctx context.Context, g a.Guard) {
				nav, err := a.PayrollRuleEntry(ctx, g, m.enterprise)
				must(t, err)
				prior, err := a.PayrollRuleDefinitionReadAccess(ctx, g, before)
				must(t, err)
				after, err := a.PayrollRuleDefinitionReadAccess(ctx, g, current)
				must(t, err)
				canCreate, err := a.PayrollRuleCreatePreviewAccess(ctx, g, create)
				must(t, err)
				if nav != entry || prior != beforeDay || after != currentDay || canCreate != preview {
					t.Fatalf("rule entry/earlier day/later day/create: got %v/%v/%v/%v, want %v/%v/%v/%v", nav, prior, after, canCreate, entry, beforeDay, currentDay, preview)
				}
			})
		}
		fields := []string{a.PayrollRuleField}
		payrollGrant(t, attribution, "520 首组规则维护", a.PayrollRuleMaintain, nil, fields)
		check(false, false, false, false)
		readFirst := payrollGrant(t, attribution, "520 首组规则导航读", a.PayrollRuleRead, fields, nil)
		check(true, true, false, false)
		readSecond := payrollGrant(t, atOther, "520 后组规则导航读", a.PayrollRuleRead, fields, nil)
		check(true, true, true, false)
		writeSecond := payrollGrant(t, atOther, "520 后组规则维护预览", a.PayrollRuleMaintain, nil, fields)
		check(true, true, true, true)
		revoke(t, writeSecond)
		check(true, true, true, false)
		payrollGrant(t, atOther, "520 后组规则维护重发", a.PayrollRuleMaintain, nil, fields)
		check(true, true, true, true)
		revoke(t, readFirst)
		check(true, false, false, false)
		revoke(t, readSecond)
		check(false, false, false, false)
		t.Logf("规则定义 %s 的实际组 %s、后生效空成员组 %s，使用独立规则读和维护授撤", attribution.Definition, attribution.Group, atOther.Group)
	})
	t.Run("one rule group changes payer", func(t *testing.T) {
		priorAccount, priorClerk := m.account, m.clerk
		m.account = m.create("rule-payer-change-reader", m.owner, m.password)
		m.clerk = fx.login("rule-payer-change-reader", m.password)
		defer func() { m.account, m.clerk = priorAccount, priorClerk }()
		payrollBrowser := browserFor(t, main.b)
		legal := &legal206{t, payrollBrowser.f, payrollBrowser, map[string]string{"CN": geoCountry203(t, payrollBrowser.f, "CN")}}
		newPayer := legal.create("CN-RULE-PAYER-520", "CN", "legal_person")["id"].(string)
		main.declare226(newPayer, "payroll")
		definition := payrollBrowser.call("POST", payrollAPI+"/definitions", planBody{"code": "520-SAME-GROUP-TWO-PAYERS",
			"name": "520 工资规则同组两个主体", "from": "1900-01-01", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR"}, f.NewID(), 200)
		initial := payrollBrowser.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-01", "code": "520-GROUP-PAYER-CHANGE",
			"name": "520 工资规则换主体的空成员组", "employerId": attribution.Payer, "definitionId": definition["id"],
			"basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
		first := a.PayrollAttribution{Payer: attribution.Payer, Definition: definition["id"].(string), Group: initial["id"].(string)}
		fields := []string{a.PayrollRuleField}
		payrollGrant(t, first, "520 原付款主体规则读", a.PayrollRuleRead, fields, nil)
		payrollGrant(t, first, "520 原付款主体规则维护", a.PayrollRuleMaintain, nil, fields)
		updated := payrollBrowser.call("POST", payrollAPI+"/groups", planBody{"id": first.Group, "expectedVersion": initial["revision"],
			"from": "2026-11-16", "code": initial["code"], "name": initial["name"], "employerId": newPayer, "definitionId": first.Definition,
			"basis": "CALENDAR", "payDay": 10}, f.NewID(), 200)
		if updated["id"] != first.Group || updated["employerId"] != newPayer || updated["definitionId"] != first.Definition {
			t.Fatalf("expected a new fact for the same group and definition with the later payer: %v", updated)
		}
		second := first
		second.Payer = newPayer
		const matchingSpans = `SELECT count(*) FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND definition_id=$3
AND (employer_id=$4 AND period=daterange('2026-11-01','2026-11-16','[)') OR employer_id=$5 AND period=daterange('2026-11-16',NULL,'[)'))`
		if fx.scalar(matchingSpans, fx.instance, first.Group, first.Definition, first.Payer, second.Payer) != 2 {
			t.Fatal("the stored group timeline must contain the real before and after payer spans")
		}
		before := a.PayrollRuleDefinitionTarget{InstanceID: fx.instance, EnterpriseID: m.enterprise, DefinitionID: first.Definition,
			BusinessAt: "2026-11-15", Spans: []a.PayrollRuleSpan{{Group: first, Period: f.Period{From: "2026-11-01", Until: "2026-11-16"}}}}
		after := before
		after.BusinessAt, after.Spans = "2026-11-16", []a.PayrollRuleSpan{{Group: second, Period: f.Period{From: "2026-11-16"}}}
		target := a.PayrollRuleCreateTarget{InstanceID: fx.instance, EnterpriseID: m.enterprise, DefinitionID: first.Definition,
			Effective: f.Period{From: "2026-11-01"}, Spans: []a.PayrollRuleSpan{before.Spans[0], after.Spans[0]}}
		check := func(readAfter, preview bool) {
			t.Helper()
			withGuard(t, func(ctx context.Context, g a.Guard) {
				old, err := a.PayrollRuleDefinitionReadAccess(ctx, g, before)
				must(t, err)
				current, err := a.PayrollRuleDefinitionReadAccess(ctx, g, after)
				must(t, err)
				canCreate, err := a.PayrollRuleCreatePreviewAccess(ctx, g, target)
				must(t, err)
				if !old || current != readAfter || canCreate != preview {
					t.Fatalf("before/after/preview: got %v/%v/%v, want true/%v/%v", old, current, canCreate, readAfter, preview)
				}
			})
		}
		check(false, false)
		payrollGrant(t, second, "520 新付款主体规则读", a.PayrollRuleRead, fields, nil)
		check(true, false)
		payrollGrant(t, second, "520 新付款主体规则维护", a.PayrollRuleMaintain, nil, fields)
		check(true, true)
		t.Logf("工资定义 %s、实际同组 %s，从付款主体 %s 切至 %s", first.Definition, first.Group, first.Payer, second.Payer)
	})

	for _, p := range []struct {
		kind, id, action string
		read, write      []string
		want             bool
	}{
		{a.PayrollSourceScope, main.id, a.AttendanceRead, []string{"quantity"}, nil, true},
		{a.PayrollSourceScope, main.id, a.AttendanceRead, []string{"workDates"}, nil, false},
		{a.PayrollSourceScope, main.id, "payroll.run", []string{"amount"}, nil, false},
		{"enterprise", m.enterprise, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, false},
		{"payroll_attribution", fx.instance, a.PayrollInputSubmit, nil, []string{"inputOperation", "inputAmount"}, true},
		{"payroll_attribution", fx.instance, a.PayrollInputSubmit, nil, []string{"inputAmount"}, false},
		{"payroll_attribution", fx.instance, "payroll.read", []string{"amount"}, nil, true},
	} {
		var got bool
		read, write := append([]string{}, p.read...), append([]string{}, p.write...)
		must(t, fx.admin.QueryRow(fx.ctx, "SELECT access.valid_permission($1,$2,$3,$4,$5,$6)", fx.instance, p.kind, p.id, p.action, read, write).Scan(&got))
		if got != p.want {
			t.Fatalf("DB action/scope/field combination %s %s (%v,%v): %v", p.kind, p.action, read, write, got)
		}
	}
	t.Logf("未归组任职 %s、兼岗 %s，同一实际来源修订 %s，授予 %s，同会话撤读。E 的两类直接 GET 保持原交付顺序。", main.id, side.id, fact.Revision, sourceGrant)
}

func TestPayrollInputAccess520RehireOriginals(t *testing.T) {
	x := setupDatedAssignment(t, "2027-04-01", "520 再聘来源")
	fx, operator := x.h.f, x.h.b
	m := newQueryManager(fx, x.bu)
	assignmentPath := func(id string) string { return "/api/v1/assignments/" + id }
	original := func(id, month string, dates ...string) a.PayrollOriginFact {
		t.Helper()
		got := operator.call("POST", "/api/v1/worktime/assignments/"+id+"/attendance?month="+month,
			planBody{"days": len(dates), "dates": dates}, f.NewID(), 200)
		return readAttendanceFact(t, fx, m.enterprise, id, month, got["revision"].(string))
	}
	oldID := x.hire["assignment"].(string)
	old := original(oldID, "2027-06", "2027-06-01", "2027-06-02")
	const leaveDate, arrival = "2027-08-31", "2027-10-01"
	prior := operator.call("GET", assignmentPath(oldID)+"?businessAt="+leaveDate, nil, "", 200)
	left := operator.call("POST", assignmentPath(oldID)+"/leave", planBody{
		"expectedSourceVersion": prior["sourceVersion"], "date": leaveDate, "meaning": "last-active", "notice": "原退出通知",
	}, f.NewID(), 200)
	decision := f.NewID()
	elected := operator.call("POST", "/api/v1/appointment-decisions", planBody{
		"source": decision, "number": "520 再聘决定", "roster": false,
		"rows": []planBody{{"person": x.person, "arrival": arrival}},
	}, f.NewID(), 200)
	hire := planBody{"person": x.person, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": arrival,
		"rehireOf": planBody{"action": left["action"], "revision": left["revision"]},
		"decision": planBody{"source": decision, "version": elected["version"]}}
	hire["expected"] = operator.call("POST", "/api/v1/hires/preview", hire, "", 200)["adoption"]
	next := operator.call("POST", "/api/v1/hires", hire, f.NewID(), 200)
	newID := next["assignment"].(string)
	if newID == oldID || x.hire["recordNumber"] != 0.0 || next["recordNumber"] != 0.0 {
		t.Fatal("the old and new primary employment must each have its own original", x.hire, next)
	}
	fresh := original(newID, "2027-10", "2027-10-12", "2027-10-13", "2027-10-14")
	if old.Target.PersonID != x.person || fresh.Target.PersonID != x.person || old.Revision == fresh.Revision {
		t.Fatal("the two original publications must belong to two periods for the same person")
	}

	const candidates = "/api/v1/access/query-targets?role=payroll-source-assignment-scope&q="
	dsn, err := url.Parse(fx.server.URL)
	must(t, err)
	store := accessdb.Store{Pool: fx.runtime.Pool, Instance: fx.instance, EnterpriseID: func(context.Context) (string, error) { return m.enterprise, nil }}
	check := func(oldRead, newRead bool) {
		t.Helper()
		must(t, pgx.BeginFunc(fx.ctx, fx.runtime.Pool, func(tx pgx.Tx) error {
			guard, err := store.Guard(fx.ctx, tx, a.Credentials{Token: m.clerk.client.Jar.Cookies(dsn)[0].Value})
			if err != nil {
				return err
			}
			ctx := guard.Bind(fx.ctx)
			for i, fact := range []a.PayrollOriginFact{old, fresh} {
				want := []bool{oldRead, newRead}[i]
				entry, err := a.PayrollOriginEntry(ctx, guard, a.AttendanceRead, fact.Target)
				must(t, err)
				exact, err := a.PayrollOriginAccess(ctx, guard, a.AttendanceRead, fact, nil)
				must(t, err)
				if entry.Allowed != want || exact.Allowed != want || want && !slices.Equal(exact.ReadFields, []string{"quantity"}) ||
					!want && len(exact.ReadFields) != 0 {
					t.Fatalf("month %s, original %s: wanted %v, entry %+v, exact %+v", fact.Target.Month, fact.Revision, want, entry, exact)
				}
			}
			return guard.ValidateUse()
		}))
	}
	grant := func(id, title string) string {
		t.Helper()
		found := m.root.call("GET", candidates+id, nil, "", 200)
		if found["total"] != 1.0 || found["rows"].([]any)[0].(planBody)["id"] != id {
			t.Fatal("exact lookup did not select the intended original assignment", found)
		}
		role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: title, EffectiveOn: "1900-01-01", Actions: []string{a.AttendanceRead}},
			NewScope:  &a.Definition{Kind: "scope", Name: title + "范围", TargetKind: a.PayrollSourceScope, TargetID: id},
			NewFields: &a.Definition{Kind: "fields", Name: title + "字段", Read: []string{"quantity"}},
		}, 200)["target"].(string)
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty"}, 200)["target"].(string)
	}
	before := fx.scalar("SELECT count(*) FROM worktime.publication")
	check(false, false)
	oldGrant := grant(oldID, "520 原聘来源")
	check(true, false)
	newGrant := grant(newID, "520 再聘来源")
	check(true, true)
	m.revoke(oldGrant)
	check(false, true)
	m.revoke(newGrant)
	check(false, false)
	if before != 2 || fx.scalar("SELECT count(*) FROM worktime.publication") != before {
		t.Fatal("scope or revoke must not modify the two original publications")
	}
	t.Logf("520 同人再聘：旧岗 %s / 原出勤 %s / 授予 %s，新岗 %s / 原出勤 %s / 授予 %s",
		oldID, old.Revision, oldGrant, newID, fresh.Revision, newGrant)
}

func readAttendanceFact(t *testing.T, fx *fixture, enterprise, assignment, month, revision string) (out a.PayrollOriginFact) {
	t.Helper()
	store := &workdb.Store{Instance: fx.instance}
	must(t, pgx.BeginFunc(fx.ctx, fx.runtime.Pool, func(tx pgx.Tx) error {
		source, err := store.OriginalRevision(dbtx.With(fx.ctx, tx), assignment, month, "attendance", revision)
		if err != nil {
			return err
		}
		out = a.PayrollOriginFact{Target: a.PayrollOriginTarget{
			InstanceID: fx.instance, EnterpriseID: enterprise, PersonID: source.Person, AssignmentID: source.Assignment,
			AssignmentRevision: source.AssignmentSource, Month: source.Month, Kind: source.Kind,
		}, Revision: source.Revision}
		return nil
	}))
	return out
}

func TestPayrollInputAccess520Upgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	prefix := hireMigrationSet(t, func(v string) bool { return v <= "00126" })
	must(t, bootstrap.Migrate(ctx, pool, prefix))
	instance := f.NewID()
	must(t, bootstrap.Initialize(ctx, pool, bootstrap.InitInput{
		Instance: instance, EnterpriseCode: "UPGRADE520", EnterpriseName: "合成授权升级",
		Start: "2020-01-01", Login: "admin", Password: f.NewID(), DevelopmentFixture: true,
	}))
	request := f.NewID()
	_, err := bootstrap.RecoverManagement(ctx, pool, instance, a.RecoveryCommand{Instance: instance, Request: request,
		Operation: "bootstrap", Login: "upgrade-owner", Password: f.NewID(), Reason: "旧库验证", Operator: "合成维护员"})
	must(t, err)
	snapshot := func() (out [4]string) {
		t.Helper()
		must(t, pool.QueryRow(ctx, `SELECT
 (SELECT md5(string_agg(row_to_json(p)::text,',' ORDER BY kind,version_id)) FROM access.policy_version p WHERE instance_id=$1),
 (SELECT md5(string_agg(row_to_json(g)::text,',' ORDER BY grant_id)) FROM access.grant_assignment g WHERE instance_id=$1),
 (SELECT md5(string_agg(row_to_json(r)::text,',' ORDER BY grant_id,revision)) FROM access.grant_revision r WHERE instance_id=$1),
 (SELECT md5(row_to_json(m)::text) FROM access.management_receipt m WHERE instance_id=$1 AND request_id=$2)`, instance, request).
			Scan(&out[0], &out[1], &out[2], &out[3]))
		return out
	}
	before := snapshot()
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	if after := snapshot(); after != before {
		t.Fatal("upgrade or rerun changed an existing access policy, grant, revision or receipt")
	}
	t.Logf("00126→00127 旧角色、授予和原管理回执 %s 保持，重跑未改", request)
}
