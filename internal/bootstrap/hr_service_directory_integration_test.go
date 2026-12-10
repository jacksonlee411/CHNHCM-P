//go:build integration

package bootstrap_test

import (
	"slices"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestHRServiceAssignmentAndDirectoryLockBothOrders(t *testing.T) {
	type M = map[string]any
	now := time.Now().In(f.Shanghai)
	day := now.AddDate(0, 1, 0).Format(time.DateOnly)
	x := setupDatedAssignment(t, now.AddDate(0, 0, -1).Format(time.DateOnly), "目录并发合成人员")
	db := x.h.f
	pass := f.NewID()
	_, err := bootstrap.RecoverManagement(db.ctx, db.admin, db.instance, a.RecoveryCommand{Instance: db.instance, Request: f.NewID(),
		Operation: "bootstrap", Login: "security", Password: pass, Reason: "隔离目录指派交叉验证", Operator: "隔离实例维护员", MaxProxyDays: new(7)})
	must(t, err)
	m := &managementFixture{db, db.login("security", pass), pass}
	enterprise := ""
	for _, target := range viewMgmt(t, m.root, "roles").Targets {
		if target.Kind == "enterprise" {
			enterprise = target.ID
			break
		}
	}
	if !f.ValidID(enterprise) {
		t.Fatal("未取得本实例原企业")
	}
	role := func(name, kind, target, field string, write bool, actions ...string) string {
		fields := a.Definition{Kind: "fields", Name: name + "字段", Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		return m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions},
			NewScope:  &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: target},
			NewFields: &fields}, 200)["target"].(string)
	}
	grant := func(subject, role string, selection *a.HRServiceSelection) {
		t.Helper()
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, ConfigID: role,
			Source: "duty", HRService: selection}, 200)
	}
	catalogID := m.create("catalog-writer", db.instance, pass)
	clerkID := m.create("service-clerk", db.instance, pass)
	observerID := m.create("registration-only", db.instance, pass)
	readerID := m.create("service-source-reader", db.instance, pass)
	catalog, clerk := m.login("catalog-writer", pass), m.login("service-clerk", pass)
	grant(catalogID, role("目录管理员", "enterprise", enterprise, a.HRServiceCatalogField, true, a.HRServiceCatalogRead, a.HRServiceCatalogMaintain), nil)
	registration := role("关系首次登记", "enterprise", enterprise, a.HRServiceAssignmentField, true, a.HRServiceObjectRegister)
	grant(clerkID, registration, nil)
	grant(observerID, registration, nil)
	observer, reader := m.login("registration-only", pass), m.login("service-source-reader", pass)
	destination := role("指派指定子范围", a.HRServiceScopeKind, db.instance, a.HRServiceAssignmentField, true, "hrservice.assign")

	const root = "/api/v1/hr-management-catalog"
	area := catalog.call("POST", root+"/areas", org.HRManagementCommand{
		Action: "create", Day: "1900-01-01", Code: "EAST", Name: "华东", RequestID: f.NewID()}, "", 200)
	asUnit := func(item M, code, name string) a.HRServiceUnit {
		return a.HRServiceUnit{ID: item["id"].(string), RecordID: item["recordId"].(string),
			Revision: item["revision"].(string), SourceVersion: item["sourceVersion"].(string), Code: code, Name: name}
	}
	parent := asUnit(area, "EAST", "华东")
	makeTarget := func(code, name string) a.HRServiceUnit {
		item := catalog.call("POST", root+"/subareas", org.HRManagementCommand{Action: "create", Day: "1900-01-01",
			ParentID: parent.ID, Code: code, Name: name, RequestID: f.NewID()}, "", 200)
		unit := asUnit(item, code, name)
		grant(clerkID, destination, &a.HRServiceSelection{Area: parent, Subarea: &unit})
		return unit
	}
	closedFirst := makeTarget("HZ", "杭州")
	assignedFirst := makeTarget("SH", "上海")

	path := "/api/v1/employments/" + x.hire["employment"].(string) + "/hr-service"
	initial := clerk.call("GET", path+"?businessAt="+day, nil, "", 200)
	find := func(target a.HRServiceUnit) {
		t.Helper()
		choices := rows400(t, clerk, path+"/choices", h.HRServiceSearch{Operation: "assign", BusinessAt: day, Page: 1})
		if !slices.ContainsFunc(choices, func(row M) bool {
			chosen, _ := row["subarea"].(M)
			return row["target"].(M)["subareaId"] == target.ID && chosen["revision"] == target.Revision
		}) {
			t.Fatalf("真实获权目录未返回 %s 的原修订：%v", target.Name, choices)
		}
	}
	find(closedFirst)
	find(assignedFirst)
	newAssignment := func(target a.HRServiceUnit) h.HRServiceCommand {
		return h.HRServiceCommand{Operation: "assign", From: day, AreaID: parent.ID, AreaRevision: parent.Revision, AreaSource: parent.SourceVersion,
			SubareaID: target.ID, SubareaRevision: target.Revision, SubareaSource: target.SourceVersion,
			ObjectVersion: initial["objectVersion"].(string), EmploymentVersion: initial["employmentVersion"].(string)}
	}
	retire := func(target a.HRServiceUnit, action string) org.HRManagementCommand {
		cmd := org.HRManagementCommand{Action: action, ID: target.ID, Expected: target.SourceVersion, Day: day, RequestID: f.NewID()}
		if action == "delete" {
			cmd.Day, cmd.RecordID, cmd.Revision = "", target.RecordID, target.Revision
		}
		return cmd
	}
	post := func(who *browser, endpoint string, command any, key string) <-chan jointReply {
		replies := make(chan jointReply, 1)
		go func() {
			status, result, err := who.response("POST", endpoint, command, key)
			replies <- jointReply{status, result, err}
		}()
		return replies
	}
	want := func(reply jointReply, status int, code string) M {
		t.Helper()
		if reply.err != nil || reply.status != status || code != "" && reply.body["code"] != code {
			t.Fatalf("要求 HTTP %d %s，实际 HTTP %d、%v、错误 %v", status, code, reply.status, reply.body, reply.err)
		}
		return reply.body
	}
	const blockedPID = `SELECT coalesce((SELECT pid FROM pg_stat_activity
		WHERE $1::int=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock' AND wait_event=$2 ORDER BY pid LIMIT 1),0)`
	wait := func(replies <-chan jointReply, blocker uint32, event string) uint32 {
		t.Helper()
		for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); {
			select {
			case reply := <-replies:
				t.Fatalf("请求未等待 %s 锁即返回：HTTP %d %v %v", event, reply.status, reply.body, reply.err)
			default:
			}
			var waiter int32
			must(t, db.admin.QueryRow(db.ctx, blockedPID, blocker, event).Scan(&waiter))
			if waiter != 0 {
				return uint32(waiter)
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("未见请求在后端 %d 持有的 %s 锁等待", blocker, event)
		return 0
	}
	// The fixture parks the first real HTTP writer after it has the catalog
	// advisory lock. SHARE permits the other writer's reads until it reaches
	// that advisory lock. Neither product port nor authorization is replaced.
	order := func(table string, first, second func() <-chan jointReply) (jointReply, jointReply) {
		t.Helper()
		hold, err := db.admin.Begin(db.ctx)
		must(t, err)
		defer hold.Rollback(db.ctx)
		_, err = hold.Exec(db.ctx, "LOCK TABLE "+table+" IN SHARE MODE")
		must(t, err)
		firstReply := first()
		writer := wait(firstReply, hold.Conn().PgConn().PID(), "relation")
		secondReply := second()
		wait(secondReply, writer, "advisory")
		must(t, hold.Commit(db.ctx))
		return <-firstReply, <-secondReply
	}

	aKey := f.NewID()
	stop := retire(closedFirst, "deactivate")
	first, second := order("organization.hr_management_revision",
		func() <-chan jointReply { return post(catalog, root+"/subareas", stop, "") },
		func() <-chan jointReply { return post(clerk, path, newAssignment(closedFirst), aKey) })
	want(first, 200, "")
	want(second, 409, "HR_SERVICE_SOURCE")
	catalog.call("GET", root+"/submissions/"+stop.RequestID, nil, "", 200)
	if db.scalar("SELECT count(*) FROM staffing.hr_service_revision WHERE employment_id=$1", x.hire["employment"]) != 0 {
		t.Fatal("目录先停用仍留下归属修订或提交回执")
	}
	v := clerk.call("GET", path+"?businessAt="+day, nil, "", 200)
	if v["fact"].(M)["sourceKind"] != "unregistered" {
		t.Fatal("被挡的首次指派改变了关系归属", v)
	}

	bKey := f.NewID()
	late := retire(assignedFirst, "deactivate")
	assign := newAssignment(assignedFirst)
	first, second = order("staffing.hr_service_revision",
		func() <-chan jointReply { return post(clerk, path, assign, bKey) },
		func() <-chan jointReply { return post(catalog, root+"/subareas", late, "") })
	assigned := want(first, 200, "")
	want(second, 409, "HR_CATALOG_IN_USE")
	if replay := clerk.call("POST", path, assign, bKey, 200); replay["outcome"] != "accepted" || replay["submissionId"] != bKey || replay["revision"] != nil || replay["recordId"] != nil {
		t.Fatal("仅有首次登记权的回执重送未保留原终态或泄露了历史标识", replay)
	}
	catalog.call("GET", root+"/submissions/"+late.RequestID, nil, "", 404)
	del := retire(assignedFirst, "delete")
	replyStatus, replyBody, replyError := catalog.response("POST", root+"/subareas", del, "")
	want(jointReply{replyStatus, replyBody, replyError}, 409, "HR_CATALOG_IN_USE")
	catalog.call("GET", root+"/submissions/"+del.RequestID, nil, "", 404)
	item := catalog.call("GET", root+"/items/"+assignedFirst.ID+"?businessAt="+day, nil, "", 200)
	if item["active"] != true || item["sourceVersion"] != assignedFirst.SourceVersion {
		t.Fatal("被挡的目录办理改变了采用原件", item)
	}
	term := x.hire["assignment"].(string)
	termPath := path + "?businessAt=" + day + "&assignmentId=" + term
	for _, limited := range []*browser{observer, clerk} {
		limited.call("GET", path+"?businessAt="+day, nil, "", 403)
		limited.call("GET", termPath, nil, "", 403)
		for _, entry := range []string{path, path + "?assignmentId=" + term} {
			beforeDay := limited.call("GET", entry, nil, "", 200)
			fact := beforeDay["fact"].(M)
			if entry != path && len(beforeDay["termVersion"].(string)) != 64 {
				t.Fatal("未登记任期没有独立并发令牌")
			}
			if fact["sourceKind"] != "unregistered" || len(beforeDay["direct"].([]any)) != 0 ||
				beforeDay["employmentVersion"] == assigned["revision"] || len(beforeDay["employmentVersion"].(string)) != 64 {
				t.Fatalf("仅持登记权的经办人可办理未登记对象，但不得读取已排原件或原版号：%+v", beforeDay)
			}
		}
	}
	if db.scalar("SELECT count(*) FROM staffing.hr_service_revision WHERE employment_id=$1", x.hire["employment"]) != 1 {
		t.Fatal("成功指派与竞争重送应只留一份原件")
	}

	// One ordinary legacy role can still sign/read a contract through its
	// pre-existing grants. It does not read the planned service adoption.
	contracts := "/api/v1/employments/" + x.hire["employment"].(string) + "/contracts"
	legacyTerm := "/api/v1/assignments/" + term + "/contracts"
	legacy := x.h.b
	pre := legacy.call("GET", contracts+"?businessAt="+day, nil, "", 200)
	service, _ := pre["serviceVersion"].(string)
	if service == assigned["revision"] || len(service) != 64 || pre["canManage"] != true {
		t.Fatal("旧授权合同准备应保留维护且仅返回不透明的并发值")
	}
	signKey := f.NewID()
	cmd := M{"operation": "sign", "number": "319-旧授权合同", "signed": day, "from": day,
		"expectedSourceVersion": pre["sourceVersion"], "expectedServiceVersion": service}
	signed := legacy.call("POST", contracts, cmd, signKey, 200)
	if signed["outcome"] != "accepted" ||
		db.scalar("SELECT count(*) FROM staffing.contract_hr_service WHERE contract_id=$1 AND service_revision=$2", signed["id"], assigned["revision"]) != 1 {
		t.Fatal("合同的真实原采用没有保留")
	}
	for _, endpoint := range []string{contracts, legacyTerm} {
		items := legacy.call("GET", endpoint+"?businessAt="+day, nil, "", 200)["items"].([]any)
		if len(items) != 1 || items[0].(M)["id"] != signed["id"] {
			t.Fatal("旧授权下的合同列表没有正常读回原合同")
		}
		process := items[0].(M)["processes"].([]any)[0].(M)
		if process["operation"] != "sign" || process["version"] != signed["version"] || process["hrService"] != nil {
			t.Fatal("旧权合同过程应可读，未来服务归属采用须另按权")
		}
	}
	original := legacy.call("GET", "/api/v1/employment-contracts/"+signed["id"].(string), nil, "", 200)
	process := original["processes"].([]any)[0].(M)
	if process["version"] != signed["version"] || process["hrService"] != nil {
		t.Fatal("按原号读取仍须保留正常过程并裁剪归属采用")
	}
	recovery := legacy.call("POST", "/api/v1/employment-contracts/submissions/"+signKey+"/resolve", nil, "", 200)
	if recovery["id"] != signed["id"] || recovery["version"] != signed["version"] {
		t.Fatal("兼容授权的合同原回执发生变化")
	}

	// Filling the still-unregistered earlier period remains possible. The
	// first version from before the later publication is now stale.
	today := time.Now().In(f.Shanghai).Format(time.DateOnly)
	options := rows400(t, clerk, path+"/choices", h.HRServiceSearch{Operation: "assign", BusinessAt: today, Area: parent.ID, Page: 1})
	hz := slices.IndexFunc(options, func(row M) bool { return row["target"].(M)["subareaId"] == closedFirst.ID })
	if hz < 0 {
		t.Fatal("将在未来停用的杭州今日仍应可选", options)
	}
	earlierTarget := options[hz]["subarea"].(M)
	closedFirst.SourceVersion = earlierTarget["sourceVersion"].(string)
	if earlierTarget["revision"] != closedFirst.Revision || earlierTarget["recordId"] != closedFirst.RecordID {
		t.Fatal("安排未来停用改写了今日目录记录", earlierTarget)
	}
	earlier := newAssignment(closedFirst)
	earlier.From = today
	clerk.call("POST", path, earlier, f.NewID(), 409)
	preparation := clerk.call("GET", path+"?businessAt="+today, nil, "", 200)
	earlier.EmploymentVersion = preparation["employmentVersion"].(string)
	basis := clerk.call("POST", path, earlier, f.NewID(), 200)
	if assigned["revision"] == basis["revision"] {
		t.Fatal("补齐较早期间覆盖了未来原件")
	}
	grant(readerID, role("归属资料读取", a.HRServiceScopeKind, db.instance, a.HRServiceResponsibilityField, false,
		a.HRServiceRelationshipSourceRead, a.HRServiceAssignmentSourceRead), &a.HRServiceSelection{Area: parent, Subarea: &closedFirst})
	fact := reader.call("GET", path+"?businessAt="+today, nil, "", 200)["fact"].(M)
	if fact["revision"] != basis["revision"] {
		t.Fatal("获权读者未看到今日实际采用", fact)
	}
	fact = reader.call("GET", termPath, nil, "", 200)["fact"].(M)
	if fact["sourceKind"] != "employment" || fact["revision"] != assigned["revision"] || fact["subareaRevision"] != assignedFirst.Revision ||
		db.scalar("SELECT count(*) FROM staffing.hr_service_revision WHERE employment_id=$1", x.hire["employment"]) != 2 {
		t.Fatal("任期未按所选日沿用保留的未来归属及目录原修订", fact)
	}
}
