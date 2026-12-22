//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollAttribution036(t *testing.T) {
	main := newPayrollNamed(t, "MONTH", "036 许澄")
	side := main.secondPost("2027-04-21")
	main.award("FIRST", "2027-04-01", "8000", nil)
	side.award("FIRST", "2027-04-21", "2200", nil)
	main.mapping(1, "")
	main.permitPayroll()
	primary := main.payGroup("036-A", "CALENDAR", 10)
	secondary := main.payGroup("036-B", "WEEKDAYS", 15)
	natural := main.payGroup("036-C", "CALENDAR", 12)
	other := main.sample.h.create("CN-OTHER036", "CN", "legal_person")["id"].(string)
	otherCase := *main
	otherCase.sample.entity = other
	otherCase.permitPayroll()
	otherGroup := otherCase.b.call("POST", payrollAPI+"/groups", planBody{"code": "036-OTHER", "name": primary["name"], "basis": "CALENDAR", "payDay": 10, "from": "2026-11-01", "employerId": other}, f.NewID(), 200)
	period := main.memberCalendar(primary, "2027-04", "", "", "")["periodId"].(string)
	main.memberCalendar(secondary, "2027-04", "", "", "")
	main.memberCalendar(natural, "2027-04", "", "", "")
	main.memberCalendar(otherGroup, "2027-04", "", "", "")
	mainMember := main.membership(primary, "2027-04-01", "主岗月薪", "")
	sideMember := side.membership(secondary, "2027-04-21", "兼岗月薪", "")
	m := newQueryManager(main.f, main.sample.bu)
	fx := main.f
	xu := *m
	xu.account = m.create("xu036", m.owner, m.password)
	xu.clerk = fx.login("xu036", m.password)
	ep, bp := m.role("employment", "enterprise", m.enterprise), m.role("basepay.history", "enterprise", m.enterprise)
	for _, who := range []*queryManager{m, &xu} {
		fx.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
 SELECT instance_id,gen_random_uuid(),$2,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action IN ('legalentity.read','legalpurpose.check')`, main.b.subject, who.account)
		for _, id := range []string{main.id, side.id} {
			who.grant(ep, id, "duty", nil)
			who.grant(bp, id, "duty", nil)
		}
	}
	role := m.payrollRole("036 工资核算员", "payroll.read", "payroll.run")
	readRole := m.payrollRole("036 工资查询", "payroll.read")
	runRole := m.payrollRole("036 工资试算", "payroll.run")
	scope := func(groups ...planBody) *a.PayrollScope {
		s := &a.PayrollScope{Payer: a.ScopeValue{ID: main.sample.entity}, Definition: a.ScopeValue{ID: primary["definitionId"].(string)}, Groups: []a.ScopeValue{}}
		for _, group := range groups {
			s.Groups = append(s.Groups, a.ScopeValue{ID: group["id"].(string)})
		}
		return s
	}
	managerID := m.create("036-manager", m.owner, m.password)
	manager := fx.login("036-manager", m.password)
	for _, g := range []planBody{primary, secondary} {
		issued := m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: managerID, Limit: &a.ManagementLimit{Role: role, ConfigID: role, Owner: m.owner, Rights: []string{"assign"}, Attribution: scope(g)}}, 200)
		in := a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "mandate.revoke", Subject: managerID, ID: issued["target"].(string)}
		got, err := json.Marshal(m.root.call("POST", "/api/v1/access/preview", in, "", 200))
		must(t, err)
		if !strings.Contains(string(got), g["code"].(string)) || strings.Contains(string(got), "仍有另一份") || strings.Contains(string(got), "036-OTHER") {
			t.Fatal("委派预览没有准确区分薪资组", string(got))
		}
	}
	cmd := func(who string, attr *a.PayrollScope) a.ManagementCommand {
		return a.ManagementCommand{Operation: "grant.issue", Subject: who, Source: "duty", Role: role, ConfigID: role, Attribution: attr}
	}
	bad := cmd(m.account, scope(primary, secondary))
	bad.Request = f.NewID()
	totals := func() []int {
		return []int{fx.scalar("select count(*) from access.grant_assignment"), fx.scalar("select count(*) from access.grant_revision"), fx.scalar("select count(*) from access.management_receipt")}
	}
	before := totals()
	m.cmd(manager, bad, 403)
	broken := cmd(m.account, scope(primary))
	anotherDefinition := main.b.call("POST", payrollAPI+"/definitions", planBody{"code": "036-OTHER-DEF", "name": "另一常规月薪", "frequency": "MONTH", "currency": "CNY", "runType": "REGULAR", "from": "2026-11-01"}, f.NewID(), 200)
	broken.Attribution.Definition.ID = anotherDefinition["id"].(string)
	m.cmd(m.root, broken, 400)
	if !slices.Equal(before, totals()) {
		t.Fatal("拒绝改变授予、修订或成功回执")
	}
	candidates := func(draft *a.PayrollScope, dim, search string) planBody {
		return manager.call("POST", "/api/v1/access/scope-candidates", a.ScopeSearch{Role: role, ConfigID: role, Dimension: dim, Page: 1, Subject: m.account, PayrollDraft: draft, Search: search}, "", 200)
	}
	for _, tc := range []struct {
		draft       *a.PayrollScope
		dim, search string
		total       float64
	}{{scope(), "groups", "", 2}, {scope(primary), "groups", "", 1}, {scope(), "groups", "036-OTHER", 0}, {scope(), "groups", "不存在", 0}, {scope(), "payers", "", 1}} {
		if got := candidates(tc.draft, tc.dim, tc.search); got["total"] != tc.total {
			t.Fatal("委派内候选", tc.dim, got)
		}
	}
	issue := func(who *browser, in a.ManagementCommand) string {
		in.Request = f.NewID()
		v := m.cmd(who, in, 200)
		who.call("GET", "/api/v1/access/submissions/"+in.Request, nil, "", 200)
		return v["target"].(string)
	}
	primaryGrant := issue(manager, cmd(m.account, scope(primary)))
	previewCoverage326(t, m.managementFixture, m.account, primaryGrant, false, "036-A")
	issue(manager, cmd(xu.account, scope(secondary)))
	desk := payrollAPI + "/workbench?period=" + period
	rows := func(b *browser, path string) []any { return b.call("GET", path, nil, "", 200)["terms"].([]any) }
	run := func(b *browser, x *payrollCase) planBody {
		return b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 200)
	}
	absencePath := "/api/v1/worktime/assignments/" + side.id + "/absence?month=2027-04"
	absenceKey := f.NewID()
	absenceInput := planBody{"days": 0, "dates": []string{}}
	absence := side.b.call("POST", absencePath, absenceInput, absenceKey, 200)
	absenceOriginal := absencePath + "&revision=" + absence["revision"].(string)
	for _, reader := range []*browser{m.clerk, xu.clerk} {
		reader.call("GET", absencePath, nil, "", 403)
		reader.call("GET", absenceOriginal, nil, "", 403)
	}
	sourceRole := m.cmd(m.root, a.ManagementCommand{
		Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "036 指定缺勤来源读", EffectiveOn: "1900-01-01", Actions: []string{a.AbsenceRead}},
		NewScope:  &a.Definition{Kind: "scope", Name: "036 兼岗缺勤范围", TargetKind: a.PayrollSourceScope, TargetID: side.id},
		NewFields: &a.Definition{Kind: "fields", Name: "036 缺勤量", Read: []string{"quantity"}},
	}, 200)["target"].(string)
	grantSourceRead := func(subject string) string {
		return issue(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: sourceRole, ConfigID: sourceRole, Source: "duty"})
	}
	checkSourceRead := func(reader *browser) {
		t.Helper()
		for _, path := range []string{absencePath, absenceOriginal} {
			view := reader.call("GET", path, nil, "", 200)
			record := view["record"].(planBody)
			if view["canConfirm"] != false || record["revision"] != absence["revision"] || record["days"] != 0.0 || record["unit"] != "DAY" {
				t.Fatal("获权来源应回原修订和明确零且不可确认", view)
			}
			for _, field := range []string{"assignmentSource", "personId", "dates", "operator", "recordedAt"} {
				if _, exposed := record[field]; exposed {
					t.Fatalf("仅获缺勤数量的读者得到 %s: %v", field, record)
				}
			}
		}
	}
	sourceOnly := *m
	sourceOnly.account = m.create("036-source-only", m.owner, m.password)
	sourceOnly.clerk = fx.login("036-source-only", m.password)
	sourceOnly.grant(ep, side.id, "duty", nil)
	grantSourceRead(sourceOnly.account)
	access := sourceOnly.clerk.call("GET", "/api/v1/worktime/assignments/"+side.id+"/access?month=2027-04", nil, "", 200)
	if access["absenceRead"] != true || access["attendanceRead"] != false || access["absence"] != false || access["attendance"] != false {
		t.Fatal("只读角色可从任职菜单进入获权缺勤", access)
	}
	for _, check := range []struct {
		month string
		want  bool
	}{{"2027-03", false}, {"2027-05", true}} {
		v := sourceOnly.clerk.call("GET", "/api/v1/worktime/assignments/"+side.id+"/access?month="+check.month, nil, "", 200)
		if v["absenceRead"] != check.want || v["absence"] != false {
			t.Fatalf("所选月份 %s 的来源入口不符 %v", check.month, v)
		}
	}
	sourceOnly.clerk.call("GET", strings.Replace(absencePath, "2027-04", "2027-03", 1), nil, "", 403)
	if empty := sourceOnly.clerk.call("GET", strings.Replace(absencePath, "2027-04", "2027-05", 1), nil, "", 200); empty["record"] != nil || empty["canConfirm"] != false {
		t.Fatal("获权月份的真实空态", empty)
	}
	checkSourceRead(sourceOnly.clerk)
	beforeSourceOnlyWrite := fx.scalar("SELECT count(*) FROM worktime.publication")
	sourceOnly.clerk.call("POST", absencePath, absenceInput, f.NewID(), 403)
	if fx.scalar("SELECT count(*) FROM worktime.publication") != beforeSourceOnlyWrite {
		t.Fatal("来源只读角色不能新增确认")
	}
	// Simulate a backward wall-clock step without modifying any previously saved result.
	fx.exec("ALTER TABLE payroll.trial ALTER COLUMN recorded_at SET DEFAULT (clock_timestamp() + interval '5 minutes')")
	mainTrial := run(m.clerk, main)
	sideTrial := run(xu.clerk, side)
	checkSingle := func(b *browser, id, amount string) {
		t.Helper()
		r := rows(b, desk)
		if len(r) != 1 {
			t.Fatal("所管任职数", r)
		}
		v := r[0].(planBody)
		if v["assignmentId"] != id || v["combinedGross"] != nil || v["latest"].(planBody)["gross"] != amount {
			t.Fatal("单组金额", v)
		}
	}
	checkSingle(m.clerk, main.id, "8000.00")
	checkSingle(xu.clerk, side.id, "800.00")
	m.clerk.call("GET", main.term, nil, "", 404)
	m.clerk.call("GET", main.term+"?period="+period, nil, "", 200)
	m.clerk.call("GET", side.term+"?period="+period, nil, "", 404)
	m.clerk.call("GET", payrollAPI+"/trials/"+sideTrial["id"].(string), nil, "", 404)
	periodSources := m.clerk.call("GET", main.term+"?period="+period, nil, "", 200)
	for _, field := range []string{"head", "received", "adopted"} {
		if _, ok := periodSources[field]; ok {
			t.Fatal("期内来源披露了跨期进度", field)
		}
	}
	sourceRows := periodSources["sources"].([]any)
	source := sourceRows[0].(planBody)
	m.clerk.call("POST", main.term+"/receive", planBody{"version": source["version"], "deliveryId": source["deliveryId"]}, "", 404)
	m.clerk.call("POST", main.term+"/recover", planBody{}, "", 404)
	// A second complete role with identical actions cannot use the first role's mandate.
	twin := m.payrollRole("036 相同动作的另一角色", "payroll.read", "payroll.run")
	foreignRole := cmd(m.account, scope(primary))
	foreignRole.Role, foreignRole.ConfigID = twin, twin
	m.cmd(manager, foreignRole, 403)
	sideGrant := issue(manager, cmd(m.account, scope(secondary)))
	both := func(want string) {
		t.Helper()
		response := m.clerk.call("GET", desk, nil, "", 200)
		got := response["terms"].([]any)
		if len(got) != 2 {
			t.Fatal(got)
		}
		for _, raw := range got {
			r := raw.(planBody)
			if r["combinedGross"] != want {
				snapshot, err := json.Marshal(map[string]any{"expected": want, "workbench": response,
					"primary":   m.clerk.call("GET", desk+"&assignment="+main.id, nil, "", 200),
					"secondary": m.clerk.call("GET", desk+"&assignment="+side.id, nil, "", 200)})
				must(t, err)
				t.Fatalf("合计异常现场 %s", snapshot)
			}
		}
		t.Logf("工资期 %s；两岗合计 %s；当前原件 %v / %v", period, want, got[0].(planBody)["latest"], got[1].(planBody)["latest"])
	}
	both("8800.00")
	t.Run("双岗工时可并读且确认仍独占", func(t *testing.T) {
		otherSession := fx.login("query-clerk", m.password)
		reader, e := fx.admin.Begin(fx.ctx)
		must(t, e)
		defer reader.Rollback(fx.ctx)
		var pid int
		must(t, reader.QueryRow(fx.ctx, "select pg_backend_pid()").Scan(&pid))
		for _, id := range []string{main.id, side.id} {
			_, e = reader.Exec(fx.ctx, "select pg_advisory_xact_lock_shared(hashtextextended($1,0))", "worktime/"+fx.instance+"/"+id+"/2027-04")
			must(t, e)
		}
		type reply struct {
			code int
			body planBody
			err  error
		}
		done := make(chan reply, 2)
		for _, client := range []*browser{m.clerk, otherSession} {
			go func() {
				code, body, err := client.response("GET", desk, nil, "")
				done <- reply{code, body, err}
			}()
		}
		for range 2 {
			result := <-done
			if result.err != nil || result.code != 200 {
				t.Fatal("工时共享读取期间工作台不可用", result)
			}
			terms := result.body["terms"].([]any)
			if len(terms) != 2 || !slices.ContainsFunc(terms, func(raw any) bool { return raw.(planBody)["assignmentId"] == main.id }) {
				t.Fatal("并发读取遗漏任职", terms)
			}
			for _, term := range terms {
				if term.(planBody)["combinedGross"] != "8800.00" {
					t.Fatal("并发读取遗漏合计", term)
				}
			}
		}
		go func() {
			code, body, err := side.b.response("POST", absencePath, absenceInput, absenceKey)
			done <- reply{code, body, err}
		}()
		end := time.Now().Add(5 * time.Second)
		for fx.scalar("select count(*) from pg_stat_activity where $1::int = any(pg_blocking_pids(pid))", pid) == 0 {
			if time.Now().After(end) {
				t.Fatal("缺勤确认未等待共享读者")
			}
			time.Sleep(10 * time.Millisecond)
		}
		must(t, reader.Commit(fx.ctx))
		result := <-done
		if result.err != nil || result.code != 200 || result.body["revision"] != absence["revision"] {
			t.Fatal("读者结束后未按原号返回缺勤原件", result)
		}
	})

	main.declare226(main.sample.entity, "withholding")
	main.declare226(main.sample.entity, "contribution")
	main.assess226("2027-04", "8800", "0")
	fx.exec(`INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),$2,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action IN ('payroll.seal','payroll.publish')`, main.b.subject, m.account)
	prepare := m.clerk.call("POST", main.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
	confirm := planBody{"periodId": period, "candidateId": prepare["id"]}
	fx.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.seal'", m.account)
	m.clerk.call("POST", main.term+"/settlement/confirm", confirm, f.NewID(), 403)
	if fx.scalar("SELECT count(*) FROM payroll.sealed_result") != 0 {
		t.Fatal("缺封存权仍新增结果")
	}
	fx.exec("INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),principal_id,scope_kind,scope_id,'payroll.seal',read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.publish'", m.account)
	sealed := main.importPriorAs(m.clerk, prepare["id"].(string), f.NewID())
	publish := payrollAPI + "/results/" + sealed["id"].(string) + "/publish"
	fx.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.publish'", m.account)
	m.clerk.call("POST", publish, planBody{}, f.NewID(), 403)
	if fx.scalar("SELECT count(*) FROM payroll.payslip") != 0 {
		t.Fatal("缺发布权仍新增工资单")
	}
	fx.exec("INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),principal_id,scope_kind,scope_id,'payroll.publish',read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.seal'", m.account)
	slip := m.clerk.call("POST", publish, planBody{}, f.NewID(), 200)
	view := m.clerk.call("GET", main.term+"/settlement?periodId="+period, nil, "", 200)
	if !strings.Contains(fmt.Sprint(view["slips"]), slip["id"].(string)) {
		t.Fatal("双组读权未见整单", view)
	}
	view = xu.clerk.call("GET", side.term+"/settlement?periodId="+period, nil, "", 200)
	if view["results"] != nil || view["slips"] != nil {
		t.Fatal("单组读者取得整单", view)
	}

	fx.exec("ALTER TABLE payroll.trial ALTER COLUMN recorded_at SET DEFAULT clock_timestamp()")
	newMembership := side.membership(natural, "2027-04-21", "兼岗自然日", sideMember["revision"].(string))
	original := payrollAPI + "/trials/" + sideTrial["id"].(string)
	if got := xu.clerk.call("GET", original+"?actions=true", nil, "", 200); got["canCancel"] != true {
		t.Fatal("原组经办人应可取消原试算", got)
	}
	xu.clerk.call("GET", original+"/replay", nil, "", 200)
	xu.clerk.call("GET", absenceOriginal, nil, "", 403)
	xu.clerk.call("GET", absencePath, nil, "", 403)
	xuSourceGrant := grantSourceRead(xu.account)
	checkSourceRead(xu.clerk)
	xu.revoke(xuSourceGrant)
	xu.clerk.call("GET", original+"/replay", nil, "", 200)
	xu.clerk.call("GET", absenceOriginal, nil, "", 403)
	xu.clerk.call("GET", absencePath, nil, "", 403)
	xu.clerk.call("POST", side.term+"/trials", planBody{"periodId": period}, f.NewID(), 403)
	extra := issue(m.root, cmd(m.account, scope(natural)))
	naturalTrial := run(m.clerk, side)
	if fx.scalar("SELECT count(*) FROM payroll.trial n JOIN payroll.trial o ON n.assignment_id=o.assignment_id WHERE n.id=$1 AND o.id=$2 AND n.recorded_at<o.recorded_at AND n.save_order>o.save_order", naturalTrial["id"], sideTrial["id"]) != 1 {
		t.Fatal("未实际造成时刻倒退而保存次序前进")
	}
	both("8733.33")
	side.membership(secondary, "2027-04-21", "恢复工作日", newMembership["revision"].(string))
	m.revoke(extra)
	run(m.clerk, side)
	both("8800.00")
	naturalCancel := payrollAPI + "/trials/" + naturalTrial["id"].(string) + "/cancel"
	m.clerk.call("POST", naturalCancel, planBody{}, "", 404)
	readNatural := cmd(m.account, scope(natural))
	readNatural.Role, readNatural.ConfigID = readRole, readRole
	readNaturalGrant := issue(m.root, readNatural)
	if got := m.clerk.call("GET", payrollAPI+"/trials/"+naturalTrial["id"].(string)+"?actions=true", nil, "", 200); got["canCancel"] != nil {
		t.Fatal("仅可读原组的人员看到了取消动作", got)
	}
	m.clerk.call("POST", naturalCancel, planBody{}, "", 403)
	runNatural := issue(m.root, cmd(m.account, scope(natural)))
	if got := m.clerk.call("POST", naturalCancel, planBody{}, "", 200); got["status"] != "CANCELLED" {
		t.Fatal("取消应以原采用归属核权", got)
	}
	m.revoke(runNatural)
	m.revoke(readNaturalGrant)
	batch := planBody{"periodId": period, "assignments": []string{main.id, side.id}}
	batchPath := payrollAPI + "/trial-batches"
	counts := func() map[string]int {
		out := map[string]int{}
		for _, name := range []string{"trial", "trial_batch", "inbox", "adoption"} {
			out[name] = fx.scalar("select count(*) from payroll." + name)
		}
		return out
	}
	// Inject a failure on the second sorted assignment, after its predecessor has written.
	ordered := []string{main.id, side.id}
	slices.Sort(ordered)
	fx.exec(fmt.Sprintf("CREATE TRIGGER second_insert BEFORE INSERT ON payroll.trial FOR EACH ROW WHEN (NEW.assignment_id='%s'::uuid) EXECUTE FUNCTION payroll.immutable_fact()", ordered[1]))
	key := f.NewID()
	old := counts()
	m.clerk.call("POST", batchPath, batch, key, 503)
	if !maps.Equal(old, counts()) {
		t.Fatal("第二岗失败未整批回滚")
	}
	fx.exec("DROP TRIGGER second_insert ON payroll.trial")
	m.clerk.call("POST", batchPath, batch, key, 200)
	xu.clerk.call("GET", batchPath+"/"+key, nil, "", 404)
	proxy := cmd(m.account, scope(secondary))
	end := time.Now().Add(time.Hour)
	proxy.Source, proxy.Until = "proxy", &end
	overlap := issue(manager, proxy)
	m.revoke(overlap)
	m.clerk.call("POST", batchPath, batch, key, 200)
	// Hold the first request at a business row after it has acquired the policy guard.
	type response struct {
		status int
		body   planBody
		err    error
	}
	start := func(b *browser, path string, in any, key string) chan response {
		done := make(chan response, 1)
		go func() { c, v, e := b.response("POST", path, in, key); done <- response{c, v, e} }()
		return done
	}
	waiter := func(pid int) int {
		t.Helper()
		end := time.Now().Add(5 * time.Second)
		for time.Now().Before(end) {
			v := fx.scalar("select coalesce((select pid from pg_stat_activity where datname=current_database() and $1::integer=ANY(pg_blocking_pids(pid)) limit 1),0)", pid)
			if v != 0 {
				return v
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("未观察到等待连接", pid)
		return 0
	}
	for _, order := range []string{"revoke-first", "save-first", "proxy-expiry"} {
		var expiringGrant string
		if order == "save-first" {
			sideGrant = issue(manager, cmd(m.account, scope(secondary)))
		}
		if order == "proxy-expiry" {
			c := cmd(m.account, scope(secondary))
			c.Source = "proxy"
			var until time.Time
			// Leave time for the HTTP response after releasing the lock at expiry.
			must(t, fx.admin.QueryRow(fx.ctx, "SELECT clock_timestamp() + interval '5 seconds'").Scan(&until))
			c.Until = &until
			expiringGrant = issue(manager, c)
		}
		lock, e := fx.admin.Begin(fx.ctx)
		must(t, e)
		defer lock.Rollback(fx.ctx)
		var blocker int
		must(t, lock.QueryRow(fx.ctx, "select pg_backend_pid()").Scan(&blocker))
		rev := a.ManagementCommand{Instance: fx.instance, Subject: m.account, Operation: "grant.revoke", ID: sideGrant, Revision: 1, Request: f.NewID()}
		key := f.NewID()
		old := counts()
		var save, revoke chan response
		if order == "revoke-first" {
			_, e = lock.Exec(fx.ctx, "select grant_id from access.grant_assignment where grant_id=$1 for update", sideGrant)
			must(t, e)
			revoke = start(manager, "/api/v1/access/commands", rev, "")
		} else {
			_, e = lock.Exec(fx.ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/config/"+fx.instance)
			must(t, e)
			save = start(m.clerk, batchPath, batch, key)
		}
		first := waiter(blocker)
		var second int
		switch order {
		case "revoke-first":
			save = start(m.clerk, batchPath, batch, key)
			second = waiter(first)
		case "save-first":
			revoke = start(manager, "/api/v1/access/commands", rev, "")
			second = waiter(first)
		case "proxy-expiry":
			waitForStoredGrantExpiry(t, fx, lock, expiringGrant)
		}
		must(t, lock.Commit(fx.ctx))
		if revoke != nil {
			r := <-revoke
			if r.err != nil || r.status != 200 {
				t.Fatal("收回", r)
			}
		}
		r := <-save
		after := counts()
		if r.err != nil {
			t.Fatalf("%s 工资提交未取得 HTTP 响应，提交前后行数 %v / %v，错误 %v", order, old, after, r.err)
		}
		trials, receipts := after["trial"]-old["trial"], after["trial_batch"]-old["trial_batch"]
		t.Logf("%s 首会话 %d，等待会话 %d；HTTP %d，新增 %d 笔试算、%d 张批回执", order, first, second, r.status, trials, receipts)
		if order == "save-first" {
			if r.status != 200 || trials != 2 || receipts != 1 {
				t.Fatal(r, after)
			}
			restore := issue(manager, cmd(m.account, scope(secondary)))
			again := m.clerk.call("POST", batchPath, batch, key, 200)
			if fmt.Sprint(again["trials"]) != fmt.Sprint(r.body["trials"]) || !maps.Equal(after, counts()) {
				t.Fatal("有权同号重送未返回原件")
			}
			// The primary remains runnable throughout. Neither submission
			// form may identify the stored form before checking the side job.
			sideKey := f.NewID()
			one := planBody{"periodId": period}
			m.clerk.call("POST", side.term+"/trials", one, sideKey, 200)
			baseline := counts()
			cross := func(expected int) {
				t.Helper()
				m.clerk.call("POST", main.term+"/trials", one, key, expected)
				m.clerk.call("POST", batchPath, batch, sideKey, expected)
				if !maps.Equal(baseline, counts()) {
					t.Fatal("试算跨类型同号重送新增了结果")
				}
			}
			cross(409)
			m.revoke(restore)
			reader := cmd(m.account, scope(secondary))
			reader.Role, reader.ConfigID = readRole, readRole
			readGrant := issue(m.root, reader)
			m.clerk.call("GET", batchPath+"/"+key, nil, "", 200)
			m.clerk.call("POST", batchPath, batch, key, 403)
			cross(403)
			m.revoke(readGrant)
			cross(403)
			m.clerk.call("GET", batchPath+"/"+key, nil, "", 404)
			m.clerk.call("GET", original, nil, "", 404)
			run(xu.clerk, side)
		} else if r.status != 403 || !maps.Equal(old, after) {
			t.Fatal("撤权或到期后发生写入", r, old, after)
		}
	}
	checkSingle(m.clerk, main.id, "8000.00")
	// Split the primary and check its old original separately from current inputs.
	shares := []planBody{{"groupId": primary["id"], "percent": "60"}, {"groupId": secondary["id"], "percent": "40"}}
	split := main.b.call("POST", main.term+"/membership", planBody{"expectedVersion": mainMember["revision"], "from": "2027-04-01", "basis": "两组分摊", "shares": shares}, f.NewID(), 200)
	main.clerkCheckSplit(t, m.clerk, period, mainTrial["id"].(string))
	xu.clerk.call("GET", payrollAPI+"/trials/"+mainTrial["id"].(string)+"/replay", nil, "", 404)
	issue(manager, cmd(m.account, scope(secondary)))
	if got := run(m.clerk, main); got["gross"] != "8000.00" || len(got["lines"].([]any)) != 2 {
		t.Fatal("两组合计", got)
	}
	// Let a membership correction acquire the configuration lock before a waiting batch.
	block, err := fx.admin.Begin(fx.ctx)
	must(t, err)
	defer block.Rollback(fx.ctx)
	var blockingPID int
	must(t, block.QueryRow(fx.ctx, "select pg_backend_pid()").Scan(&blockingPID))
	_, err = block.Exec(fx.ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+fx.instance+"/"+main.id)
	must(t, err)
	change := start(main.b, main.term+"/membership", planBody{"from": "2027-04-01", "expectedVersion": split["revision"], "basis": "工资组更正", "shares": []planBody{{"groupId": natural["id"], "percent": "100"}}}, f.NewID())
	correctionPID := waiter(blockingPID)
	prevCounts := counts()
	waiting := start(m.clerk, batchPath, batch, f.NewID())
	savePID := waiter(correctionPID)
	must(t, block.Commit(fx.ctx))
	corrected := <-change
	rejected := <-waiting
	if corrected.status != 200 || rejected.status != 403 || !maps.Equal(prevCounts, counts()) {
		t.Fatal(corrected, rejected)
	}
	t.Logf("归组更正会话 %d，批保存等待会话 %d，403，试算及回执增量 0/0", correctionPID, savePID)
	main.membership(secondary, "2027-05-01", "五月转组", corrected.body["revision"].(string))
	may := main.memberCalendar(secondary, "2027-05", "", "", "")["periodId"].(string)
	if !slices.ContainsFunc(rows(xu.clerk, payrollAPI+"/workbench?period="+may), func(r any) bool { return r.(planBody)["assignmentId"] == main.id }) {
		t.Fatal("五月转组未进入徐的名单")
	}
	// Keep all independent read prerequisites and isolate a split between duties.
	m.revoke(primaryGrant)
	read := cmd(m.account, scope(primary))
	read.Role, read.ConfigID = readRole, readRole
	issue(m.root, read)
	execute := cmd(m.account, scope(secondary))
	execute.Role, execute.ConfigID = runRole, runRole
	issue(m.root, execute)
	// A fresh entrant uses exactly the selected group. Membership alone does not create payroll input.
	for i, name := range []string{"036 入组有输入", "036 入组暂无输入", "036 乙主体同名组"} {
		person := main.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": name, "primaryDocument": planBody{"kind": "passport", "number": fmt.Sprintf("TEST-036-P%d", i)}}, "", 200)["id"].(string)
		id := main.b.call("POST", "/api/v1/hires", planBody{"person": person, "employer": main.sample.entity, "department": main.sample.dep, "job": main.sample.job, "arrival": "2026-11-01", "notice": name}, f.NewID(), 200)["assignment"].(string)
		clerkCase := *main
		clerkCase.id, clerkCase.term, clerkCase.pay = id, payrollAPI+"/assignments/"+id, "/api/v1/compensation/assignments/"+id+"/base-pay"
		m.grant(ep, id, "duty", nil)
		m.grant(bp, id, "duty", nil)
		if i != 1 {
			fx.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','use'])", fx.instance, main.b.subject, id)
			path := "/api/v1/assignments/" + id
			head := main.b.call("GET", path+"?businessAt=2027-04-01", nil, "", 200)
			main.b.call("POST", path+"/grade-records", planBody{"businessDate": "2027-04-01", "expectedSourceVersion": head["sourceVersion"], "grade": main.grade, "notice": "入组职级"}, f.NewID(), 200)
			clerkCase.award("FIRST", "2027-04-01", "5000", nil)
		}
		group := primary
		if i == 2 {
			group = otherGroup
		}
		clerkCase.membership(group, "2027-04-01", "聘任归组", "")
		got := rows(m.clerk, desk)
		if slices.ContainsFunc(got, func(row any) bool { return row.(planBody)["assignmentId"] == id }) != (i == 0) {
			t.Fatal(name, got)
		}
		if i == 0 {
			m.clerk.call("POST", clerkCase.term+"/trials", planBody{"periodId": period}, f.NewID(), 403)
		}
		if i == 2 {
			m.clerk.call("POST", clerkCase.term+"/trials", planBody{"periodId": period}, f.NewID(), 403)
			foreign := scope(otherGroup)
			foreign.Payer.ID = other
			issue(m.root, cmd(m.account, foreign))
			if got := run(m.clerk, &clerkCase); got["gross"] != "5000.00" {
				t.Fatal("同名组须独立发放乙主体的工资权", got)
			}
		}
	}
	t.Logf("主岗 %s 兼岗 %s 同名异主体 %s 角色 %s 主岗原号 %s", main.id, side.id, other, role, mainTrial["id"])
}
func (x *payrollCase) clerkCheckSplit(t *testing.T, b *browser, period, old string) {
	t.Helper()
	v := b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)["terms"].([]any)[0].(planBody)
	if v["sources"] != nil || v["combinedGross"] != nil || v["canRun"] != false || !strings.Contains(fmt.Sprint(v["trials"]), old) {
		t.Fatal("部分分摊应仅可见旧原件", v)
	}
	b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 403)
}

func TestPayrollCorrectionScope036(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "036 跨组更正")
	award := x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	seal := func(gross string) planBody {
		x.assess226("2027-04", gross, "0")
		pending := x.b.call("POST", x.term+"/settlement/prepare", planBody{"periodId": period}, f.NewID(), 200)
		return x.importPriorPublication(pending["id"].(string))
	}
	first := seal("8000")
	member := first["trials"].([]any)[0].(planBody)["lines"].([]any)[0].(planBody)["member"].(planBody)
	next := x.payGroup("G-NEXT", "CALENDAR", 10)
	x.memberCalendar(next, "2027-04", "", "", "")
	x.membership(next, "2027-04-01", "四月调组", member["membershipRevision"].(string))
	correction := x.award("CORRECT", "2027-04-01", "8200", award)
	corrected := seal("8200")
	slip := x.b.call("POST", payrollAPI+"/results/"+corrected["id"].(string)+"/publish", planBody{}, f.NewID(), 200)
	if corrected["grossDeltaCents"] != 20000.0 || corrected["previous"] != first["id"] {
		t.Fatal("缺少前版差额", corrected["grossDeltaCents"])
	}
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	m.grant(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil)
	role := m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: "更正结果读者", EffectiveOn: "1900-01-01", Actions: []string{"payroll.read"}}, NewScope: &a.Definition{Kind: "scope", Name: "按计薪归属", TargetKind: "payroll_attribution", TargetID: x.f.instance}, NewFields: &a.Definition{Kind: "fields", Name: "金额", Read: []string{"amount"}}}, 200)["target"].(string)
	grant := func(group planBody) {
		scope := &a.PayrollScope{Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "duty", Role: role, ConfigID: role, Attribution: scope}, 200)
	}
	view := func() planBody { return m.clerk.call("GET", x.term+"/settlement?periodId="+period, nil, "", 200) }
	grant(next)
	limited := view()
	if limited["results"] != nil || limited["candidates"] != nil || limited["slips"] != nil {
		t.Fatal("组读者不应取得缺少前版权限的整单")
	}
	x.award("CORRECT", "2027-04-01", "8400", correction)
	latest := seal("8400")
	results := fmt.Sprint(view()["results"])
	if !strings.Contains(results, latest["id"].(string)) || strings.Contains(results, first["id"].(string)) {
		t.Fatal("两版均属新组时，该组应能读取本次更正，第一版仍须隐藏")
	}
	grant(x.group)
	full := view()
	if !strings.Contains(fmt.Sprint(full["slips"]), slip["id"].(string)) || !strings.Contains(fmt.Sprint(full["results"]), corrected["id"].(string)) {
		t.Fatal("补齐两组应能读回更正结果与工资单")
	}
}
