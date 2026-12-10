//go:build integration

// Run in a combined M04/X03 checkout with the real grant provider and its 00117 migration.
// Only the M02 directory is supplied by the test.
package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestHRServiceJointEFSameTransfer(t *testing.T) {
	type M = map[string]any
	now := time.Now().In(f.Shanghai)
	yesterday, today := now.AddDate(0, 0, -1).Format(time.DateOnly), now.Format(time.DateOnly)
	x := setupDatedAssignment(t, yesterday, "跨域合成林禾")
	db := x.h.f
	pass := f.NewID()
	_, err := bootstrap.RecoverManagement(db.ctx, db.admin, db.instance, a.RecoveryCommand{Instance: db.instance, Request: f.NewID(), Operation: "bootstrap", Login: "security", Password: pass, Reason: "隔离合成交叉验证", Operator: "本机试办员", MaxProxyDays: new(7)})
	must(t, err)
	m := &managementFixture{db, db.login("security", pass), pass}
	var enterprise string
	for _, v := range viewMgmt(t, m.root, "roles").Targets {
		if v.Kind == "enterprise" {
			enterprise = v.ID
			break
		}
	}
	if enterprise == "" {
		t.Fatal("未取得实例企业")
	}
	hq, east := newServiceArea319("HQ", "总部"), newServiceArea319("EAST", "华东")
	west := newServiceArea319("WEST", "西部")
	directory := serviceDirectory319{hq, east, west}
	db.runtime.Hires.(*st.Store).HRServiceDirectory = directory
	selection := func(c org.HRManagementChoice) a.HRServiceSelection {
		return a.HRServiceSelection{Area: a.HRServiceUnit{ID: c.Area.ID, SourceVersion: c.Area.SourceVersion, RecordID: c.Area.RecordID, Revision: c.Area.Revision, Code: c.Code, Name: c.Name}}
	}
	db.runtime.Management.(*accessdb.Store).HRServiceDirectory = func(ctx context.Context, q a.HRServiceDirectoryQuery) ([]a.HRServiceSelection, error) {
		if q.Protect {
			if err := directory.LockHRManagementAreas(ctx, []string{q.AreaID}); err != nil {
				return nil, err
			}
		}
		var rows []a.HRServiceSelection
		for _, v := range directory {
			if !q.Children && q.SubareaID == "" && (q.AreaID == "" || q.AreaID == v.Area.ID) {
				rows = append(rows, selection(v))
			}
		}
		return rows, nil
	}
	role := func(name, kind, target, field string, write bool, actions ...string) string {
		fields := a.Definition{Kind: "fields", Name: name + "字段", Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		return m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions}, NewScope: &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: target}, NewFields: &fields}, 200)["target"].(string)
	}
	clerkID := m.create("hr-transfer-e", db.instance, pass)
	clerk := m.login("hr-transfer-e", pass)
	grant := func(role string, sel *a.HRServiceSelection) string {
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: clerkID, Role: role, ConfigID: role, HRService: sel, Source: "duty"}, 200)["target"].(string)
	}
	object := role("办理本企业原对象", "enterprise", enterprise, a.HRServiceAssignmentField, true, a.HRServiceObjectRegister, a.HRServiceObjectTransfer)
	out := role("指派和移出", a.HRServiceScopeKind, db.instance, a.HRServiceAssignmentField, true, "hrservice.assign", "hrservice.transfer.out")
	in := role("接收移交", a.HRServiceScopeKind, db.instance, a.HRServiceAssignmentField, true, "hrservice.transfer.in")
	read := role("查阅关系服务归属", a.HRServiceScopeKind, db.instance, a.HRServiceResponsibilityField, false, a.HRServiceRelationshipSourceRead, a.HRServiceRelationshipSourceHistory)
	hsel, esel := selection(hq), selection(east)
	grant(object, nil)
	grant(out, &hsel)
	grant(read, &hsel)
	endpoint := "/api/v1/employments/" + x.hire["employment"].(string) + "/hr-service"
	cmd := func(op, from string, c org.HRManagementChoice) M {
		v := clerk.call("GET", endpoint, nil, "", 200)
		return M{"operation": op, "objectVersion": v["objectVersion"], "employmentVersion": v["employmentVersion"], "termVersion": "", "from": from, "areaId": c.Area.ID, "areaRevision": c.Area.Revision, "areaSource": c.Area.SourceVersion}
	}
	first := clerk.call("POST", endpoint, cmd("assign", yesterday, hq), f.NewID(), 200)
	transfer := cmd("transfer", today, east)
	count := func() int { return db.scalar("SELECT count(*) FROM staffing.hr_service_revision") }
	clerk.call("POST", endpoint, transfer, f.NewID(), 403)
	if count() != 1 {
		t.Fatal("缺转入权留下回执")
	}
	g := grant(in, &esel)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: clerkID, ID: g, Revision: 1}, 200)
	clerk.call("POST", endpoint, transfer, f.NewID(), 403)
	if count() != 1 {
		t.Fatal("撤权先行仍留下回执")
	}
	grant(in, &esel)
	ids := make(chan int, 2)
	for _, session := range []*browser{clerk, m.login("hr-transfer-e", pass)} {
		go func() { code, _, _ := session.response("POST", endpoint, transfer, f.NewID()); ids <- code }()
	}
	one, two := <-ids, <-ids
	if !(one == 200 && two == 409 || one == 409 && two == 200) || count() != 2 {
		t.Fatalf("两会话同版移交 %d/%d，累计成功 %d", one, two, count())
	}
	clerk.call("GET", endpoint+"?businessAt="+yesterday, nil, "", 403)
	grant(read, &esel)
	original := clerk.call("GET", endpoint+"?businessAt="+yesterday, nil, "", 200)["fact"].(M)
	if original["revision"] != first["revision"] || original["areaId"] != hq.Area.ID {
		t.Fatal("新授权读取了错误的旧原件", original)
	}
	// Correct the actual transfer's original. Ordinary transfer authority covers
	// both parties but cannot authorize a correction to an existing record.
	wsel := selection(west)
	grant(out, &esel)
	inWest := grant(in, &wsel)
	v := clerk.call("GET", endpoint, nil, "", 200)
	recordOriginal := v["fact"].(M)
	correction := cmd("correct", today, west)
	correction["recordId"], correction["originalRevision"] = recordOriginal["recordId"], recordOriginal["revision"]
	clerk.call("POST", endpoint, correction, f.NewID(), 403)
	if count() != 2 {
		t.Fatal("仅普通移交权产生更正回执")
	}
	correct := role("更正已登记原值", "enterprise", enterprise, a.HRServiceAssignmentField, true, a.HRServiceObjectCorrect)
	grant(correct, nil)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: clerkID, ID: inWest, Revision: 1}, 200)
	clerk.call("POST", endpoint, correction, f.NewID(), 403)
	if count() != 2 {
		t.Fatal("收回接收范围仍产生更正回执")
	}
	grant(in, &wsel)
	accepted := clerk.call("POST", endpoint, correction, f.NewID(), 200)
	if count() != 3 || accepted["recordId"] != recordOriginal["recordId"] || accepted["revision"] == recordOriginal["revision"] {
		t.Fatal("更正权齐备未取得同一原件的新修订", accepted)
	}
	t.Logf("普通移交用户更正 403、收回移入权后更正 403、各权齐备 200；新增更正 1 笔，原记录 %s，从 %s 至 %s", recordOriginal["recordId"], recordOriginal["revision"], accepted["revision"])
	t.Logf("实际关系 %s，任期 %s，首笔指派 %s，移交 %d/%d，缺转入权和撤权先行各新增 0 成功回执", x.hire["employment"], x.hire["assignment"], first["revision"], one, two)

	t.Run("办理日服务范围准入单一工资任期", func(t *testing.T) {
		assignment := x.hire["assignment"].(string)
		store := db.runtime.Hires.(*st.Store)
		origin, err := url.Parse(db.server.URL)
		must(t, err)
		credentials := a.Credentials{Token: clerk.client.Jar.Cookies(origin)[0].Value, CSRF: clerk.csrf}
		check := func(want, canReadAmount bool) {
			t.Helper()
			tx, err := db.runtime.Pool.Begin(db.ctx)
			must(t, err)
			defer tx.Rollback(db.ctx)
			guard, err := store.Guard(db.ctx, tx, credentials)
			must(t, err)
			ctx := dbtx.With(guard.Bind(db.ctx), tx)
			post, fact, err := store.ServicePayAssignment(ctx, guard, enterprise, assignment, yesterday, today, false)
			if want {
				must(t, err)
				if !post.Active || post.Assignment != assignment || fact.ObjectID != assignment || fact.Day != today || fact.AreaID != west.Area.ID || fact.Revision != accepted["revision"] {
					t.Fatalf("工资业务日取实际任职，服务准入取今日修订，得到 %+v / %+v", post, fact)
				}
				target := a.QueryTerm{Assignment: post.Assignment, Person: post.Person, Employer: post.Employer, Department: post.CurrentDepartment, CurrentDepartment: post.CurrentDepartment, CurrentGrade: post.CurrentGrade, CurrentDay: today}
				rights, err := db.runtime.Management.(*accessdb.Store).HRServiceBasePayRights(ctx, clerkID, enterprise, target, fact)
				must(t, err)
				if rights.CanRead("read") != canReadAmount || rights.CanRead("history") || rights.Write("adjust", f.NewID(), true, "amount") {
					t.Fatalf("任职归属、金额、历史及准用计划的职责不符，预期金额读权 %t", canReadAmount)
				}
			} else {
				var denial *f.Fault
				if !errors.As(err, &denial) || denial.Status != 404 || post.Assignment != "" || fact.ObjectID != "" {
					t.Fatalf("范围外或撤权后，任期=%s 归属=%s 错误=%v", post.Assignment, fact.ObjectID, err)
				}
			}
			_, err = store.PayAssignment(ctx, enterprise, guard.Principal().ID, assignment, yesterday, today, false)
			var denial *f.Fault
			if !errors.As(err, &denial) || denial.Status != 404 {
				t.Fatalf("独立的任职查询授权发生变化 %v", err)
			}
			must(t, guard.ValidateUse())
		}
		arrangement := role("查阅具名范围内的任职安排", a.HRServiceScopeKind, db.instance, "arrangement", false, a.HRServiceAssignmentRead)
		grant(arrangement, &hsel)
		check(false, false)
		current := grant(arrangement, &wsel)
		check(true, false)
		amount := role("查阅服务范围个人基本工资", a.HRServiceScopeKind, db.instance, "amount", false, a.HRServicePayRead)
		amountGrant := grant(amount, &wsel)
		check(true, true)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: clerkID, ID: amountGrant, Revision: 1}, 200)
		check(true, false)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: clerkID, ID: current, Revision: 1}, 200)
		check(false, false)
	})
}
