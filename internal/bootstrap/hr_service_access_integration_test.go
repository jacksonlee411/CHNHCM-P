//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	staffapp "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestHRServiceGrants319(t *testing.T) {
	m := managed(t)
	store := m.runtime.Management.(*postgres.Store)
	id := f.NewID
	unit := func(code, name string) a.HRServiceUnit {
		return a.HRServiceUnit{ID: id(), SourceVersion: id(), RecordID: id(), Revision: id(), Code: code, Name: name}
	}
	east, city, west := unit("EAST", "华东"), unit("SH", "上海"), unit("WEST", "西部")
	area, tree, child := a.HRServiceSelection{Area: east}, a.HRServiceSelection{Area: east, IncludeSubareas: true}, a.HRServiceSelection{Area: east, Subarea: &city}
	// Only the external M02 directory and M04 originals in this component test
	// are synthetic. All security commands, sessions, guards and rows are real.
	store.HRServiceDirectory = func(ctx context.Context, q a.HRServiceDirectoryQuery) ([]a.HRServiceSelection, error) {
		tx, err := dbtx.Require(ctx)
		if err != nil {
			return nil, err
		}
		if q.Protect {
			if q.AreaID == "" {
				t.Error("写入前未限定目录锁")
			}
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", q.AreaID); err != nil {
				return nil, err
			}
		}
		var rows []a.HRServiceSelection
		for _, candidate := range []a.HRServiceSelection{area, child, {Area: west}} {
			if q.Children != (candidate.Subarea != nil) || q.AreaID != "" && q.AreaID != candidate.Area.ID || q.SubareaID != "" && (candidate.Subarea == nil || q.SubareaID != candidate.Subarea.ID) {
				continue
			}
			rows = append(rows, candidate)
		}
		return rows, nil
	}
	var enterprise string
	for _, v := range viewMgmt(t, m.root, "roles").Targets {
		if v.Kind == "enterprise" {
			enterprise = v.ID
			break
		}
	}
	if enterprise == "" {
		t.Fatal("缺少原企业")
	}
	pass := id()
	managerID := m.create("service-manager", m.instance, pass)
	actorID := m.create("service-clerk", m.instance, pass)
	auditID := m.create("service-auditor", m.instance, pass)
	manager, actor, auditor := m.login("service-manager", pass), m.login("service-clerk", pass), m.login("service-auditor", pass)
	origin, err := url.Parse(m.server.URL)
	must(t, err)
	creds := func(b *browser) a.Credentials {
		return a.Credentials{Token: b.client.Jar.Cookies(origin)[0].Value, CSRF: b.csrf, Write: true}
	}
	role := func(name, kind, target, field string, write bool, actions ...string) string {
		t.Helper()
		fields := a.Definition{Kind: "fields", Name: name + "字段", Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		return m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: actions},
			NewScope: &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: kind, TargetID: target}, NewFields: &fields}, 200)["target"].(string)
	}
	catalogRead := role("目录查阅", "enterprise", enterprise, a.HRServiceCatalogField, false, a.HRServiceCatalogRead)
	catalogWrite := role("目录维护", "enterprise", enterprise, a.HRServiceCatalogField, true, a.HRServiceCatalogMaintain)
	assignment := role("任职办理", a.HRServiceScopeKind, m.instance, "arrangement", true, "hrservice.assignment.read", "hrservice.assignment.maintain")
	summary := role("服务报表汇总", a.HRServiceScopeKind, m.instance, "serviceCount", false, "hrservice.report.summary")
	byDate := role("报告日统计", a.HRServiceScopeKind, m.instance, "serviceCount", false, "hrservice.report.bydate")
	publisher := role("发布范围快照", a.HRServiceScopeKind, m.instance, a.HRServicePublicationField, true, a.HRServiceReportPublish)
	originalReader := role("回看报告原件", a.HRServiceScopeKind, m.instance, "serviceOriginal", false, "hrservice.report.original")
	object := role("原对象指派移交", "enterprise", enterprise, a.HRServiceAssignmentField, true, a.HRServiceObjectRegister, a.HRServiceObjectTransfer)
	outRole := role("指派及移出", a.HRServiceScopeKind, m.instance, a.HRServiceAssignmentField, true, "hrservice.assign", "hrservice.transfer.out")
	inRole := role("移入", a.HRServiceScopeKind, m.instance, a.HRServiceAssignmentField, true, "hrservice.transfer.in")
	grant := func(subject, role string, s *a.HRServiceSelection) a.ManagementCommand {
		return a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, ConfigID: role, HRService: s, Source: "duty"}
	}
	revoke := func(subject, grant string) {
		t.Helper()
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: subject, ID: grant, Revision: 1}, 200)
	}
	withGuard := func(b *browser, fn func(a.Guard) error) error {
		t.Helper()
		tx, err := store.Pool.Begin(m.ctx)
		must(t, err)
		defer tx.Rollback(m.ctx)
		g, err := store.Guard(m.ctx, tx, creds(b))
		must(t, err)
		if err = fn(g); err != nil {
			return err
		}
		if err = g.ValidateUse(); err != nil {
			return err
		}
		return tx.Commit(m.ctx)
	}
	assertDenied := func(err error) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 403 {
			t.Fatalf("want 403, got %v", err)
		}
	}
	checkCatalog := func(b *browser, action string) error {
		return withGuard(b, func(g a.Guard) error { return a.RequireHRServiceCatalog(m.ctx, g, enterprise, action) })
	}
	m.cmd(m.root, grant(actorID, catalogRead, nil), 200)
	must(t, checkCatalog(actor, a.HRServiceCatalogRead))
	assertDenied(checkCatalog(actor, a.HRServiceCatalogMaintain))
	catalogOriginal := m.cmd(m.root, grant(actorID, catalogWrite, nil), 200)["target"].(string)
	must(t, checkCatalog(actor, a.HRServiceCatalogMaintain))
	revoke(actorID, catalogOriginal)
	assertDenied(checkCatalog(actor, a.HRServiceCatalogMaintain))
	must(t, checkCatalog(actor, a.HRServiceCatalogRead))
	limit := m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: managerID, Limit: &a.ManagementLimit{
		Rights: []string{"assign"}, Owner: m.instance, Role: assignment, ConfigID: assignment, HRService: &child, MaxProxyDays: 1}}, 200)["target"].(string)
	search := func(dimension string, want int) {
		t.Helper()
		page, err := store.ScopeCandidates(m.ctx, creds(manager), a.ScopeSearch{Subject: actorID, Role: assignment, ConfigID: assignment, Dimension: dimension, Page: 1})
		must(t, err)
		if page.Total != want || len(page.HRServices) != want || want == 1 && (page.HRServices[0].Subarea == nil || *page.HRServices[0].Subarea != city) {
			t.Fatalf("%s 受限候选 %+v", dimension, page)
		}
	}
	search("hr_service_area", 0)
	search("hr_service_tree", 0)
	search("hr_service_subarea", 1)
	m.cmd(manager, grant(actorID, assignment, &tree), 403)
	expired := grant(actorID, assignment, &child)
	expired.Source = "proxy"
	expiry := time.Now().Add(48 * time.Hour)
	expired.Until = &expiry
	m.cmd(manager, expired, 403)
	stale := child
	revised := city
	revised.Revision = id()
	stale.Subarea = &revised
	m.cmd(manager, grant(actorID, assignment, &stale), 409)
	areaOriginal := m.cmd(m.root, grant(actorID, assignment, &area), 200)["target"].(string)
	today := time.Now().In(f.Shanghai).Format(time.DateOnly)
	main, side := a.HRServiceFact{InstanceID: m.instance, EnterpriseID: enterprise, ObjectKind: "assignment", ObjectID: id(), Revision: id(), Day: today, AreaID: east.ID}, a.HRServiceFact{}
	side = main
	side.ObjectID, side.SubareaID = id(), city.ID
	business := func(b *browser, action string, fact a.HRServiceFact, date string) error {
		return withGuard(b, func(g a.Guard) error {
			return a.RequireHRService(m.ctx, g, action, a.HRServiceUse{Fact: fact, ReferenceDay: date})
		})
	}
	must(t, business(actor, "hrservice.assignment.maintain", main, ""))
	assertDenied(business(actor, "hrservice.assignment.maintain", side, ""))
	revoke(actorID, areaOriginal)
	issueChild := grant(actorID, assignment, &child)
	issueChild.Request = id()
	childOriginal := m.cmd(manager, issueChild, 200)["target"].(string)
	if retried := m.cmd(manager, issueChild, 200)["target"]; retried != childOriginal {
		t.Fatalf("相同提交重送后授予原号改变 %v / %s", retried, childOriginal)
	}
	assertDenied(business(actor, "hrservice.assignment.maintain", main, ""))
	must(t, business(actor, "hrservice.assignment.maintain", side, ""))
	t.Run("上海兼岗的任职与个人金额各自核权", func(t *testing.T) {
		payRead := role("上海金额查阅", a.HRServiceScopeKind, m.instance, "amount", false, a.HRServicePayRead)
		maintain := role("上海个人定薪", a.HRServiceScopeKind, m.instance, "amount", true, a.HRServicePayMaintain)
		m.cmd(m.root, grant(actorID, maintain, &child), 200)
		check := func(termID string, fact a.HRServiceFact, want bool) {
			t.Helper()
			tx, err := store.Pool.Begin(m.ctx)
			must(t, err)
			defer tx.Rollback(m.ctx)
			g, err := store.Guard(m.ctx, tx, creds(actor))
			must(t, err)
			term := a.QueryTerm{Assignment: termID, CurrentDay: today}
			rights, err := store.HRServiceBasePayRights(g.Bind(dbtx.With(m.ctx, tx)), actorID, enterprise, term, fact)
			must(t, err)
			if rights.CanRead("read") != want || rights.CanRead("history") ||
				rights.MayWrite("adjust", true, "amount") || rights.Write("adjust", id(), true, "amount") ||
				rights.MayWriteAllowance("") {
				t.Fatalf("个人金额或计划职责不符，读权预期 %t", want)
			}
			must(t, g.ValidateUse())
			must(t, tx.Commit(m.ctx))
		}
		check(side.ObjectID, side, false)
		amountGrant := m.cmd(m.root, grant(actorID, payRead, &child), 200)["target"].(string)
		check(side.ObjectID, side, true)
		check(main.ObjectID, main, false)
		check(main.ObjectID, side, false)
		future := side
		future.Day = time.Now().In(f.Shanghai).AddDate(0, 0, 1).Format(time.DateOnly)
		check(side.ObjectID, future, false)
		unregistered := side
		unregistered.AreaID, unregistered.SubareaID, unregistered.Revision = "", "", ""
		check(side.ObjectID, unregistered, false)
		revoke(actorID, amountGrant)
		check(side.ObjectID, side, false)
	})
	m.cmd(m.root, grant(auditID, assignment, &tree), 200)
	must(t, business(auditor, "hrservice.assignment.maintain", main, ""))
	must(t, business(auditor, "hrservice.assignment.maintain", side, ""))
	limitedProxy := grant(actorID, assignment, &area)
	until := time.Now().Add(4 * time.Second)
	limitedProxy.Source, limitedProxy.Until = "proxy", &until
	m.cmd(m.root, limitedProxy, 200)
	assertDenied(withGuard(actor, func(g a.Guard) error {
		if err := a.RequireHRService(m.ctx, g, "hrservice.assignment.maintain", a.HRServiceUse{Fact: main}); err != nil {
			t.Fatalf("代理到期前应可办理: %v", err)
		}
		time.Sleep(time.Until(until) + 10*time.Millisecond)
		return nil
	}))
	must(t, business(actor, "hrservice.assignment.maintain", side, ""))
	sumGrant := m.cmd(m.root, grant(actorID, summary, &child), 200)["target"].(string)
	must(t, business(actor, "hrservice.report.summary", side, ""))
	reportEntry := func(action, day string) bool {
		var ok bool
		must(t, withGuard(actor, func(g a.Guard) error {
			var err error
			ok, err = a.HRServiceReportEntryAllowed(m.ctx, g, enterprise, action, day)
			return err
		}))
		return ok
	}
	if reportEntry(a.HRServiceReportPublish, "") {
		t.Fatal("仅能汇总却可以发布空报告")
	}
	assertDenied(business(actor, "hrservice.report.original", side, ""))
	assertDenied(business(actor, a.HRServiceReportPublish, side, ""))
	m.cmd(m.root, grant(actorID, originalReader, &child), 200)
	must(t, business(actor, "hrservice.report.original", side, ""))
	assertDenied(business(actor, a.HRServiceReportPublish, side, ""))
	m.cmd(m.root, grant(actorID, publisher, &child), 200)
	if !reportEntry(a.HRServiceReportPublish, "") || reportEntry(a.HRServiceReportPublish, today) {
		t.Fatal("日常发布与按报告日发布应分别核权")
	}
	must(t, business(actor, a.HRServiceReportPublish, side, ""))
	assertDenied(business(actor, a.HRServiceReportPublish, main, ""))
	for _, op := range []string{"detail", "export", "download"} {
		assertDenied(business(actor, "hrservice.report."+op, side, ""))
	}
	yesterday := side
	yesterday.Day = time.Now().In(f.Shanghai).AddDate(0, 0, -1).Format(time.DateOnly)
	assertDenied(business(actor, "hrservice.report.summary", yesterday, ""))
	assertDenied(business(actor, "hrservice.report.summary", yesterday, yesterday.Day))
	m.cmd(m.root, grant(actorID, byDate, &child), 200)
	must(t, business(actor, "hrservice.report.summary", yesterday, yesterday.Day))
	t.Run("空快照按同一原范围逐项复核现权", func(t *testing.T) {
		scope := a.HRServiceReportScope{InstanceID: m.instance, EnterpriseID: enterprise, ReportDay: yesterday.Day,
			Kind: a.HRServiceScopeKind, ScopeID: east.ID, SubareaID: city.ID}
		resolve := func(want a.HRServiceReportScope) {
			t.Helper()
			must(t, withGuard(actor, func(g a.Guard) error {
				got, err := g.HRServiceReportPublishScopes(m.ctx, enterprise, yesterday.Day)
				if err == nil && !slices.Equal(got, []a.HRServiceReportScope{want}) {
					t.Fatalf("发布原范围 %+v，预期 %+v", got, want)
				}
				return err
			}))
		}
		resolve(scope)
		assertOutput := func(who *browser, saved a.HRServiceReportScope, action string, want bool) {
			t.Helper()
			must(t, withGuard(who, func(g a.Guard) error {
				got, err := a.HRServiceReportScopeAllowed(m.ctx, g, action, saved)
				if err == nil && got != want {
					t.Fatalf("原范围 %+v 的 %s 得 %t，应为 %t", saved, action, got, want)
				}
				return err
			}))
		}
		const original = "hrservice.report.original"
		const export, download = "hrservice.report.export", "hrservice.report.download"
		m.cmd(m.root, grant(auditID, originalReader, &a.HRServiceSelection{Area: west}), 200)
		m.cmd(m.root, grant(auditID, byDate, &tree), 200)
		assertOutput(auditor, scope, original, false)
		m.cmd(m.root, grant(auditID, originalReader, &area), 200)
		assertOutput(auditor, scope, original, false)
		head := scope
		head.SubareaID = ""
		assertOutput(auditor, head, original, true)
		whole := head
		whole.IncludeSubareas = true
		assertOutput(auditor, whole, original, false)
		m.cmd(m.root, grant(auditID, originalReader, &tree), 200)
		assertOutput(auditor, scope, original, true)
		assertOutput(auditor, whole, original, true)
		foreign := scope
		foreign.EnterpriseID = id()
		assertOutput(auditor, foreign, original, false)
		assertOutput(auditor, scope, export, false)
		assertOutput(auditor, scope, download, false)
		exporter := role("导出原筛选", a.HRServiceScopeKind, m.instance, "serviceExport", false, export)
		downloader := role("下载原文件", a.HRServiceScopeKind, m.instance, "serviceDownload", false, download)
		exGrant := m.cmd(m.root, grant(auditID, exporter, &child), 200)["target"].(string)
		assertOutput(auditor, scope, export, true)
		assertOutput(auditor, scope, download, false)
		m.cmd(m.root, grant(auditID, downloader, &child), 200)
		revoke(auditID, exGrant)
		assertOutput(auditor, scope, export, false)
		assertOutput(auditor, scope, download, true)
		fullPublish := m.cmd(m.root, grant(actorID, publisher, &tree), 200)["target"].(string)
		fullSummary := m.cmd(m.root, grant(actorID, summary, &tree), 200)["target"].(string)
		resolve(scope) // 按日职责仍只覆盖上海。
		fullDate := m.cmd(m.root, grant(actorID, byDate, &tree), 200)["target"].(string)
		resolve(whole)
		revoke(actorID, fullDate)
		revoke(actorID, fullSummary)
		revoke(actorID, fullPublish)
		resolve(scope)
		t.Logf("报告日 %s 上层 %s 上海 %s，异范围拒绝，同范围另人回看，导出撤回后独立下载仍可办理", yesterday.Day, east.ID, city.ID)
	})
	revoke(actorID, sumGrant)
	assertDenied(business(actor, "hrservice.report.summary", yesterday, yesterday.Day))
	assertDenied(business(actor, a.HRServiceReportPublish, side, ""))
	original := a.HRServiceObject{InstanceID: m.instance, EnterpriseID: enterprise, EmploymentID: id(), AssignmentID: side.ObjectID, PersonID: id(), EmployerID: id(), Revision: side.Revision}
	legacySource := a.HRServiceUnregisteredReport{SourceKind: "unregistered", Object: original, Term: a.QueryTerm{
		Assignment: side.ObjectID, Person: original.PersonID, Employer: original.EmployerID, CurrentDay: today}}
	unregistered := func(action string, src a.HRServiceUnregisteredReport) bool {
		var ok bool
		must(t, withGuard(actor, func(g a.Guard) error {
			var err error
			ok, err = a.UnregisteredHRServiceReportAllowed(m.ctx, g, action, src)
			return err
		}))
		return ok
	}
	objectSummary := role("按原任职权汇总", "enterprise", enterprise, "serviceCount", false, "hrservice.report.summary")
	dailyReportGrant := m.cmd(m.root, grant(actorID, objectSummary, nil), 200)["target"].(string)
	if unregistered("hrservice.report.summary", legacySource) {
		t.Fatal("缺该任职的日常读权却能纳入未登记任期")
	}
	m.exec(`SELECT access.import_query_grant($1,$2,$3,'migration','employment.read',ARRAY['arrangement','basis'],NULL,NULL,NULL,$4,NULL,false,NULL,NULL,NULL)`,
		m.instance, actorID, id(), side.ObjectID)
	if !unregistered("hrservice.report.summary", legacySource) || unregistered("hrservice.report.detail", legacySource) ||
		unregistered("hrservice.report.bydate", legacySource) || unregistered(a.HRServiceReportPublish, legacySource) {
		t.Fatal("原任职读权加汇总用途只应允许该未登记任期的日常汇总")
	}
	unrelated := legacySource
	unrelated.Term.Assignment, unrelated.Object.AssignmentID = main.ObjectID, main.ObjectID
	if unregistered("hrservice.report.summary", unrelated) {
		t.Fatal("甲任期读权不得用于另一未登记任期")
	}
	revoke(actorID, dailyReportGrant)
	if unregistered("hrservice.report.summary", legacySource) {
		t.Fatal("撤去报告用途后原任职读权仍披露汇总")
	}
	none := a.HRServicePoint{Unregistered: true}
	from := a.HRServicePoint{AreaID: east.ID, SubareaID: city.ID, Revision: city.Revision}
	to := a.HRServicePoint{AreaID: west.ID, Revision: west.Revision}
	change := func(op string, before, after a.HRServicePoint) error {
		return withGuard(actor, func(g a.Guard) error { return a.RequireHRServiceChange(m.ctx, g, op, today, original, before, after) })
	}
	m.cmd(m.root, grant(actorID, outRole, &child), 200)
	assertDenied(change("first", none, from))
	m.cmd(m.root, grant(actorID, object, nil), 200)
	must(t, change("first", none, from))
	assertDenied(change("transfer", from, to))
	assertDenied(change("end-exception", from, to))
	receive := m.cmd(m.root, grant(actorID, inRole, &a.HRServiceSelection{Area: west}), 200)["target"].(string)
	must(t, change("transfer", from, to))
	assertDenied(change("correct", from, to))
	corrector := role("更正服务归属原件", "enterprise", enterprise, a.HRServiceAssignmentField, true, a.HRServiceObjectCorrect)
	correctionGrant := m.cmd(m.root, grant(actorID, corrector, nil), 200)["target"].(string)
	must(t, change("correct", from, to))
	must(t, change("correct", from, none))
	must(t, change("correct", none, from))
	assertDenied(change("correct", none, to))
	must(t, change("end-exception", from, none))
	revoke(actorID, receive)
	assertDenied(change("correct", from, to))
	assertDenied(change("transfer", from, to))
	scheduled := role("限期内服务汇总", a.HRServiceScopeKind, m.instance, "serviceCount", false, "hrservice.report.summary")
	midnight, err := time.ParseInLocation(time.DateOnly, today, f.Shanghai)
	must(t, err)
	boundary := midnight.AddDate(0, 0, 2)
	for _, d := range viewMgmt(t, m.root, "roles?object="+scheduled).Versions {
		if d.ID == scheduled {
			d.EffectiveOn, d.RecordID = boundary.Format(time.DateOnly), ""
			m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &d, Revision: d.Number,
				NewScope: &a.Definition{Kind: "scope", Name: "生效后企业汇总", TargetKind: "enterprise", TargetID: enterprise}}, 200)
			break
		}
	}
	scheduledGrant := grant(actorID, scheduled, &child)
	m.cmd(m.root, scheduledGrant, 400)
	scheduledLimit := a.ManagementCommand{Operation: "mandate.issue", Subject: managerID, Limit: &a.ManagementLimit{
		Rights: []string{"assign"}, Owner: m.instance, Role: scheduled, ConfigID: scheduled, HRService: &child, MaxProxyDays: 1}}
	m.cmd(m.root, scheduledLimit, 400)
	overlap := boundary.Add(time.Second)
	scheduledGrant.Source, scheduledGrant.Until = "proxy", &overlap
	m.cmd(m.root, scheduledGrant, 400)
	scheduledGrant.Until, scheduledLimit.Limit.Until = &boundary, &boundary
	m.cmd(m.root, scheduledGrant, 200)
	m.cmd(m.root, scheduledLimit, 200)
	// Repeat in the opposite order. Moving the new record into the last day
	// of the proxy and the mandate must fail; changing it after expiry may pass.
	reverse := role("先授后排的汇总", a.HRServiceScopeKind, m.instance, "serviceCount", false, "hrservice.report.summary")
	reverseGrant := grant(actorID, reverse, &child)
	reverseGrant.Source, reverseGrant.Until = "proxy", &boundary
	proxyReceipt := m.cmd(m.root, reverseGrant, 200)
	scheduledLimit.Limit.Role, scheduledLimit.Limit.ConfigID = reverse, reverse
	limitReceipt := m.cmd(m.root, scheduledLimit, 200)
	for _, d := range viewMgmt(t, m.root, "roles?object="+reverse).Versions {
		if d.ID != reverse {
			continue
		}
		d.RecordID, d.EffectiveOn = "", boundary.AddDate(0, 0, -1).Format(time.DateOnly)
		next := a.ManagementCommand{Operation: "role.add", Version: &d, Revision: d.Number,
			NewScope: &a.Definition{Kind: "scope", Name: "后续企业汇总", TargetKind: "enterprise", TargetID: enterprise}}
		m.cmd(m.root, next, 400)
		d.EffectiveOn = boundary.Format(time.DateOnly)
		m.cmd(m.root, next, 200)
	}
	reverseView := viewMgmt(t, m.root, "roles?object="+reverse)
	if len(reverseView.RoleRecords) != 2 {
		t.Fatal("恰在换类时刻到期的本职或委派应容许该项排期")
	}
	d := reverseView.RoleRecords[1]
	d.EffectiveOn = boundary.AddDate(0, 0, -1).Format(time.DateOnly)
	edit := a.ManagementCommand{Operation: "role.correct", ID: d.ID, Version: &d, Revision: d.Number, Request: id()}
	m.cmd(m.root, edit, 400)
	deniedSchedule := edit.Request
	edit.Request = id()
	d.EffectiveOn = boundary.AddDate(0, 0, 1).Format(time.DateOnly)
	m.cmd(m.root, edit, 200)
	d = viewMgmt(t, m.root, "roles?object="+reverse).RoleRecords[1]
	m.cmd(m.root, a.ManagementCommand{Operation: "role.delete", ID: d.ID, Version: &d, Revision: d.Number}, 200)
	proxyID, mandateID := proxyReceipt["target"].(string), limitReceipt["target"].(string)
	grants := viewMgmt(t, m.root, "grants?subject="+actorID+"&record="+proxyID).Grants
	mandates := viewMgmt(t, m.root, "grants?subject="+managerID+"&panel=mandates&record="+mandateID).Mandates
	if !slices.ContainsFunc(grants, func(g a.ManagedGrant) bool {
		return g.ID == proxyID && g.Revision == 1 && g.Source == "proxy" && g.Until != nil && g.Until.Equal(boundary) &&
			g.HRService != nil && g.HRService.Subarea != nil && *g.HRService.Subarea == city
	}) || !slices.ContainsFunc(mandates, func(v a.Mandate) bool {
		return v.ID == mandateID && !v.Revoked && v.Limit.Until != nil && v.Limit.Until.Equal(boundary) &&
			v.Limit.HRService != nil && v.Limit.HRService.Subarea != nil && *v.Limit.HRService.Subarea == city
	}) {
		t.Fatal("按原号重读时，限期代理或管理委派的到期时刻、上海来源或修订发生变化")
	}
	if m.scalar("SELECT count(*) FROM access.management_receipt WHERE request_id=$1", deniedSchedule) != 0 {
		t.Fatal("与现有授权重叠的换类取得成功回执")
	}
	for _, issued := range []map[string]any{proxyReceipt, limitReceipt} {
		read := m.root.call("GET", "/api/v1/access/submissions/"+issued["requestId"].(string), nil, "", 200)
		if !reflect.DeepEqual(issued, read) {
			t.Fatalf("管理回执按原请求重读不一致，原回执 %+v，重读 %+v", issued, read)
		}
	}
	m.root.call("GET", "/api/v1/access/submissions/"+deniedSchedule, nil, "", 404)
	t.Logf("更正授权 %s，上海归属改回未登记与提前至上海均获准；无目标指派权时拒绝。到期 %s 的代理 %s、回执 %s，委派 %s、回执 %s 原样读回；重叠更正 %s 成功回执零份。",
		correctionGrant, boundary.Format(time.RFC3339), proxyID, proxyReceipt["requestId"], mandateID, limitReceipt["requestId"], deniedSchedule)
	// Queue the mandate revocation before a previously opened grant request.
	// A still-authorized security administrator reads the original and checks
	// the rejected request produced no revision, success event or receipt.
	lock, err := m.admin.Begin(m.ctx)
	must(t, err)
	defer lock.Rollback(m.ctx)
	_, err = lock.Exec(m.ctx, "SELECT pg_advisory_xact_lock(914027,hashtext($1))", m.instance)
	must(t, err)
	blocker := lock.Conn().PgConn().PID()
	type outcome struct {
		v a.ManagementResult
		e error
	}
	run := func(b *browser, c a.ManagementCommand) <-chan outcome {
		ch := make(chan outcome, 1)
		c.Instance = m.instance
		go func() { v, e := store.Manage(m.ctx, creds(b), c); ch <- outcome{v, e} }()
		return ch
	}
	revokeCmd := a.ManagementCommand{Operation: "mandate.revoke", Subject: managerID, ID: limit, Request: id()}
	first := run(m.root, revokeCmd)
	waitForBlockedTransaction(t, m.fixture, blocker)
	var firstPID uint32
	must(t, m.admin.QueryRow(m.ctx, "SELECT pid FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) LIMIT 1", blocker).Scan(&firstPID))
	oldForm := grant(actorID, assignment, &child)
	oldForm.Request = id()
	second := run(manager, oldForm)
	waitForBlockedTransaction(t, m.fixture, firstPID)
	must(t, lock.Commit(m.ctx))
	must(t, (<-first).e)
	assertDenied((<-second).e)
	seen := viewMgmt(t, m.root, "grants?subject="+actorID)
	found := false
	for _, g := range seen.Grants {
		if g.ID == childOriginal && g.HRService != nil && g.HRService.Subarea != nil && *g.HRService.Subarea == city {
			found = true
		}
	}
	if !found || m.scalar("SELECT (SELECT count(*) FROM access.grant_revision WHERE request_id=$1)+(SELECT count(*) FROM access.security_event WHERE request_id=$1)+(SELECT count(*) FROM access.management_receipt WHERE request_id=$1)", oldForm.Request) != 0 {
		t.Fatal("原件或拒绝后的零写入不符")
	}
	t.Logf("合成目录上层 %s，子范围 %s；实库仅本范围授予 %s，直授 %s，上限 %s，收回后拒绝提交 %s。", east.ID, city.ID, areaOriginal, childOriginal, limit, oldForm.Request)
}

func TestHRServiceUpgrade319(t *testing.T) {
	t.Run("catalog_release", func(t *testing.T) { testHRServiceUpgrade319(t, "00116", "00119") })
	t.Run("access_release", func(t *testing.T) { testHRServiceUpgrade319(t, "00117", "00120") })
}

func testHRServiceUpgrade319(t *testing.T, first, last string) {
	t.Helper()
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	prior := hireMigrationSet(t, func(v string) bool { return v <= "00114" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	instance, password := f.NewID(), f.NewID()
	admin := bootstrap.InitInput{Instance: instance, EnterpriseCode: "OLD319", EnterpriseName: "319原授权企业", Login: "admin", Password: password, DevelopmentFixture: true}
	must(t, bootstrap.Initialize(ctx, pool, admin))
	var before, after string
	const snapshot = `SELECT jsonb_build_array(
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY grant_id) FROM access.grant_assignment a WHERE instance_id=$1),
		(SELECT jsonb_agg(to_jsonb(r) ORDER BY grant_id,revision) FROM access.grant_revision r WHERE instance_id=$1),
		(SELECT jsonb_agg(to_jsonb(v) ORDER BY version_id) FROM access.policy_version v WHERE instance_id=$1),
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY request_id) FROM access.assignment_input a WHERE instance_id=$1),
		(SELECT jsonb_agg(to_jsonb(m) ORDER BY request_id) FROM access.management_receipt m WHERE instance_id=$1),
		(SELECT jsonb_agg(access.original_command(instance_id,request_id) ORDER BY request_id) FROM access.assignment_input WHERE instance_id=$1))::text`
	must(t, pool.QueryRow(ctx, snapshot, instance).Scan(&before))
	var grants int
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM access.grant_assignment WHERE instance_id=$1", instance).Scan(&grants))
	if grants == 0 {
		t.Fatal("旧实例无业务授予")
	}
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00114" || v == first })))
	released := hireMigrationSet(t, func(v string) bool { return v <= "00114" || v == first || v == last })
	must(t, bootstrap.Migrate(ctx, pool, released))
	checkAppliedMigrations(t, pool, released)
	must(t, pool.QueryRow(ctx, snapshot, instance).Scan(&after))
	if before != after {
		t.Fatal("分支迁移改动了基础账本上的原授予")
	}

	access := &postgres.Store{Instance: instance, Pool: pool}
	catalog := &orgdb.Store{Instance: instance, Pool: pool, Guard: access.Guard}
	access.EnterpriseID, access.Targets = catalog.ManagementEnterpriseID, catalog.ManagementTargets
	signed, err := access.Login(ctx, a.LoginInput{Login: admin.Login, Password: password}, f.NewID())
	must(t, err)
	credentials := f.Credentials{Token: signed.Token, CSRF: signed.Principal.CSRF, Write: true}
	var verifyReleaseOriginals func()
	if first == "00116" {
		verifyReleaseOriginals = seedHRManagementRelease319(t, catalog, access, credentials, signed.Principal.ID)
	} else {
		verifyReleaseOriginals = seedPaySourceRelease319(t, catalog, access, credentials)
	}
	verifyReleaseOriginals()
	must(t, pool.QueryRow(ctx, snapshot, instance).Scan(&before))
	if r, err := bootstrap.Open(ctx, pool.Config().ConnString(), instance); err == nil {
		r.Close()
		t.Fatal("合并版在缺少另一侧迁移时启动")
	}
	_, err = pool.Exec(ctx, "CREATE TABLE public.f319_release_ledger AS TABLE public.goose_db_version")
	must(t, err)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		checkAppliedMigrations(t, pool, migrations.Files)
		var sameLedger, sameGrants bool
		must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(TABLE public.f319_release_ledger EXCEPT ALL TABLE public.goose_db_version), (`+snapshot+`)=$2`, instance, before).Scan(&sameLedger, &sameGrants))
		if !sameLedger || !sameGrants {
			t.Fatal("升级或重入改动了原账本、授予、策略、原命令或回执")
		}
		verifyReleaseOriginals()
	}
	must(t, bootstrap.Initialize(ctx, pool, admin))
	must(t, pool.QueryRow(ctx, snapshot, instance).Scan(&after))
	if before != after {
		t.Fatal("升级、重送或旧账号重新初始化改变了原授予、原配置、原命令或回执")
	}
	var selected, catalogGrants int
	must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM access.hr_service_selection WHERE instance_id=$1),
		(SELECT count(*) FROM access.policy_version WHERE instance_id=$1 AND 'hrservicecatalog.read'=ANY(actions))`, instance).Scan(&selected, &catalogGrants))
	if selected != 0 || catalogGrants != 0 {
		t.Fatal("旧账号或原授权出现了未经授予的服务范围权限")
	}
	// Exercise the upgraded enterprise grant through the new public read contract.
	var enterprise string
	must(t, pool.QueryRow(ctx, "SELECT enterprise_id::text FROM organization.enterprise WHERE instance_id=$1", instance).Scan(&enterprise))
	runtime, err := bootstrap.Open(ctx, pool.Config().ConnString(), instance)
	must(t, err)
	defer runtime.Close()
	verifyReleaseOriginals()
	store := runtime.Management.(*postgres.Store)
	signed, err = store.Login(ctx, a.LoginInput{Login: admin.Login, Password: password}, f.NewID())
	must(t, err)
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	guard, err := store.Guard(ctx, tx, a.Credentials{Token: signed.Token})
	must(t, err)
	for _, kind := range []string{"compplan", "graderate", "grade"} {
		fact := a.PaySourceFact{InstanceID: instance, EnterpriseID: enterprise, Kind: kind, ObjectID: f.NewID(), BusinessAt: "2028-04-01", SourceVersion: f.NewID(), RecordID: f.NewID(), Revision: f.NewID()}
		got, err := a.PaySourceRead(ctx, guard, fact, false)
		must(t, err)
		if !got.Allowed || len(got.ReadFields) == 0 || len(got.WriteFields) > 0 {
			t.Fatalf("迁移来的企业读权 %s 未按原权读取：%+v", kind, got)
		}
	}
	must(t, guard.ValidateUse())
	must(t, tx.Commit(ctx))

	t.Logf("00114 + %s/%s → 00116/00117/00119/00120：%d 份旧授予，原账本、修订、策略、命令和回执一致；补发目录权 %d，服务范围 %d。", first, last, grants, catalogGrants, selected)
}

func seedHRManagementRelease319(t *testing.T, catalog *orgdb.Store, access *postgres.Store, credentials f.Credentials, subject string) func() {
	t.Helper()
	ctx := t.Context()
	// The A1 fixture supplies the X03 catalog decision. M02 writes the actual
	// parent, child and request closure with its released schema and operations.
	catalog.Guard = func(ctx context.Context, tx pgx.Tx, c a.Credentials) (a.Guard, error) {
		g, err := access.Guard(ctx, tx, c)
		if err != nil {
			return nil, err
		}
		return catalogTestGuard{g, subject, false}, nil
	}
	area, err := catalog.HRManagementSave(ctx, credentials, false, org.HRManagementCommand{RequestID: f.NewID(), Action: "create", Day: "1900-01-01", Code: "OLD-EAST", Name: "原华东"})
	must(t, err)
	child, err := catalog.HRManagementSave(ctx, credentials, true, org.HRManagementCommand{RequestID: f.NewID(), Action: "create", Day: "1900-01-01", ParentID: area.ID, Code: "OLD-SH", Name: "原上海"})
	must(t, err)
	closed := f.NewID()
	closure, err := catalog.HRManagementConfirm(ctx, credentials, closed)
	must(t, err)
	if closure.Outcome != "not_applied" {
		t.Fatal("目录封口未建立", closure)
	}
	t.Logf("A1 原华东 %s/%s、原上海 %s/%s、未提交请求 %s", area.ID, area.Revision, child.ID, child.Revision, closed)
	return func() {
		t.Helper()
		for _, original := range []struct {
			receipt      org.HRManagementReceipt
			parent, name string
		}{{area, "", "原华东"}, {child, area.ID, "原上海"}} {
			want := original.receipt
			actual, err := catalog.HRManagementReceipt(ctx, credentials, want.RequestID)
			must(t, err)
			if actual != want {
				t.Fatalf("目录原件不一致：%+v", actual)
			}
			detail, err := catalog.HRManagementDetail(ctx, credentials, want.ID, want.Version, "1900-01-01")
			must(t, err)
			if detail.ID != want.ID || detail.Version != want.Version || detail.ParentID != original.parent ||
				detail.Name != original.name || detail.SelectedRecordID != want.RecordID ||
				len(detail.Rows) != 1 || detail.Rows[0].RecordID != want.RecordID || detail.Rows[0].Revision != want.Revision {
				t.Fatalf("目录详情不一致：%+v", detail)
			}
		}
		_, err := catalog.HRManagementSave(ctx, credentials, false, org.HRManagementCommand{RequestID: closed, Action: "create", Day: "1900-01-01", Code: "CLOSED", Name: "原封口"})
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Code != "HR_CATALOG_NOT_APPLIED" {
			t.Fatal("原未提交封口未按原号拒绝保存", err)
		}
	}
}

func seedPaySourceRelease319(t *testing.T, catalog *orgdb.Store, access *postgres.Store, credentials f.Credentials) func() {
	t.Helper()
	ctx := t.Context()
	store := &staffdb.Store{Instance: access.Instance, Pool: access.Pool, Guard: access.Guard, Organization: catalog}
	access.PaySourceTargets = store.GradeManagementTargets
	request := f.NewID()
	digest := sha256.Sum256([]byte(request))
	name, day := "原五级", "1900-01-01"
	grade, err := (staffapp.Service{Store: store}).Execute(ctx, credentials, staff.Command{
		Kind: staff.Grade, SubmissionID: request, Digest: digest[:],
		Input: staff.Input{Action: "CREATE", Code: "OLD-P5", Name: &name, EffectiveDate: day, OperationType: "CREATE", OperationReason: "NEW_GRADE"},
	})
	must(t, err)
	manage := func(cmd a.ManagementCommand) a.ManagementResult {
		t.Helper()
		cmd.Request, cmd.Instance = f.NewID(), access.Instance
		result, err := access.Manage(ctx, credentials, cmd)
		if err != nil {
			t.Fatalf("%s: %v", cmd.Operation, err)
		}
		return result
	}
	secret := f.NewID()
	reader := manage(a.ManagementCommand{Operation: "account.create", Owner: access.Instance, Login: "old-pay-reader", Password: secret})
	role := manage(a.ManagementCommand{Operation: "role.add",
		Version:   &a.Definition{Kind: "role", Name: "原职级职责", EffectiveOn: day, Actions: []string{"grade.read"}},
		NewScope:  &a.Definition{Kind: "scope", Name: "原职级原号", TargetKind: "grade", TargetID: grade.ObjectID},
		NewFields: &a.Definition{Kind: "fields", Name: "原职级名称", Read: []string{"name"}},
	})
	issued := manage(a.ManagementCommand{Operation: "grant.issue", Subject: reader.Target, Role: role.Target, ConfigID: role.Target, Source: "duty"})
	t.Logf("F1 原职级 %s/%s，指定授予 %s，原请求 %s", grade.ObjectID, grade.SelectedRecordRevision, issued.Target, issued.Request)
	return func() {
		t.Helper()
		receipt, err := access.ManagementResult(ctx, credentials, issued.Request)
		must(t, err)
		if receipt != issued {
			t.Fatal("指定原件授予回执不一致", receipt)
		}
		signed, err := access.Login(ctx, a.LoginInput{Login: "old-pay-reader", Password: secret}, f.NewID())
		must(t, err)
		tx, err := access.Pool.Begin(ctx)
		must(t, err)
		defer tx.Rollback(ctx)
		g, err := access.Guard(ctx, tx, a.Credentials{Token: signed.Token})
		must(t, err)
		enterprise, err := catalog.ManagementEnterpriseID(dbtx.With(ctx, tx))
		must(t, err)
		fact := a.PaySourceFact{InstanceID: access.Instance, EnterpriseID: enterprise, Kind: "grade", ObjectID: grade.ObjectID, BusinessAt: day, SourceVersion: grade.SourceVersion, RecordID: grade.SelectedRecordID, Revision: grade.SelectedRecordRevision}
		decision, err := a.PaySourceRead(ctx, g, fact, false)
		must(t, err)
		if !decision.Allowed || !slices.Equal(decision.ReadFields, []string{"name"}) || len(decision.WriteFields) != 0 {
			t.Fatalf("原职级职责不一致：%+v", decision)
		}
		must(t, g.ValidateUse())
		must(t, tx.Commit(ctx))
	}
}

func TestHRServiceEmptyReportTermIntersection319(t *testing.T) {
	today := time.Now().In(f.Shanghai).Format(time.DateOnly)
	x := setupDatedAssignment(t, today, "空快照交集经办样本")
	m := newQueryManager(x.h.f, x.bu)
	term := x.hire["assignment"].(string)
	source := a.HRServiceUnregisteredReport{SourceKind: "unregistered", Object: a.HRServiceObject{
		InstanceID: m.instance, EnterpriseID: m.enterprise, EmploymentID: x.hire["employment"].(string), AssignmentID: term,
		Revision: x.hire["revision"].(string), PersonID: x.person, EmployerID: x.entity},
		Term: a.QueryTerm{Assignment: term, Person: x.person, Employer: x.entity, CurrentDepartment: x.dep, Department: x.dep, CurrentDay: today}}
	issue := func(action, kind, target, field string, write bool) {
		t.Helper()
		fields := a.Definition{Kind: "fields", Name: field, Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		r := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:  &a.Definition{Kind: "role", Name: action, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope: &a.Definition{Kind: "scope", Name: kind, TargetKind: kind, TargetID: target}, NewFields: &fields}, 200)["target"].(string)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: r, ConfigID: r, Source: "duty"}, 200)
	}
	issue(a.HRServiceReportPublish, "person", x.person, a.HRServicePublicationField, true)
	issue("hrservice.report.summary", "employer", x.entity, "serviceCount", false)
	issue("hrservice.report.original", "person", x.person, "serviceOriginal", false)
	expected := a.HRServiceReportScope{InstanceID: m.instance, EnterpriseID: m.enterprise, Kind: "assignment", ScopeID: term, PersonID: x.person, EmployerID: x.entity}
	origin, err := url.Parse(m.server.URL)
	must(t, err)
	credentials := a.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: m.clerk.csrf, Write: true}
	store := m.runtime.Management.(*postgres.Store)
	check := func(want bool, terms ...a.HRServiceUnregisteredReport) {
		t.Helper()
		tx, err := store.Pool.Begin(m.ctx)
		must(t, err)
		defer tx.Rollback(m.ctx)
		g, err := store.Guard(m.ctx, tx, credentials)
		must(t, err)
		scopes, err := g.HRServiceReportPublishScopes(m.ctx, m.enterprise, "", terms...)
		must(t, err)
		if want && !slices.Equal(scopes, []a.HRServiceReportScope{expected}) || !want && len(scopes) != 0 {
			t.Fatalf("发布交集 %+v，预期可用 %t", scopes, want)
		}
		for _, action := range []string{"hrservice.report.original", "hrservice.report.download"} {
			ok, err := a.HRServiceReportScopeAllowed(m.ctx, g, action, expected, terms...)
			must(t, err)
			if ok != (want && action == "hrservice.report.original") {
				t.Fatalf("交集 %s 权限 %t", action, ok)
			}
		}
		dated, err := g.HRServiceReportPublishScopes(m.ctx, m.enterprise, today, terms...)
		must(t, err)
		if len(dated) != 0 {
			t.Fatalf("日常交集进入按日报告 %+v", dated)
		}
		must(t, g.ValidateUse())
		must(t, tx.Commit(m.ctx))
	}
	check(false, source)
	grant := m.grant(m.role("employment", "enterprise", m.enterprise), term, "duty", nil)
	check(false)
	stale := source
	stale.Term.CurrentDay = time.Now().In(f.Shanghai).AddDate(0, 0, -1).Format(time.DateOnly)
	check(false, stale)
	registered := source
	registered.SourceKind = "registered"
	check(false, registered)
	check(true, stale, source)
	m.revoke(grant)
	check(false, source)
	t.Logf("本日入职任期 %s，人员 %s，用人单位 %s，读权授予 %s 已撤后复核", term, x.person, x.entity, grant)
}

func TestHRServiceEmptyReportTermIntersection319(t *testing.T) {
	today := time.Now().In(f.Shanghai).Format(time.DateOnly)
	x := setupDatedAssignment(t, today, "空快照交集经办样本")
	m := newQueryManager(x.h.f, x.bu)
	term := x.hire["assignment"].(string)
	source := a.HRServiceUnregisteredReport{SourceKind: "unregistered", Object: a.HRServiceObject{
		InstanceID: m.instance, EnterpriseID: m.enterprise, EmploymentID: x.hire["employment"].(string), AssignmentID: term,
		Revision: x.hire["revision"].(string), PersonID: x.person, EmployerID: x.entity},
		Term: a.QueryTerm{Assignment: term, Person: x.person, Employer: x.entity, CurrentDepartment: x.dep, Department: x.dep, CurrentDay: today}}
	issue := func(action, kind, target, field string, write bool) {
		t.Helper()
		fields := a.Definition{Kind: "fields", Name: field, Read: []string{field}}
		if write {
			fields.Write = []string{field}
		}
		r := m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:  &a.Definition{Kind: "role", Name: action, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope: &a.Definition{Kind: "scope", Name: kind, TargetKind: kind, TargetID: target}, NewFields: &fields}, 200)["target"].(string)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: r, ConfigID: r, Source: "duty"}, 200)
	}
	issue(a.HRServiceReportPublish, "person", x.person, a.HRServicePublicationField, true)
	issue("hrservice.report.summary", "employer", x.entity, "serviceCount", false)
	issue("hrservice.report.original", "person", x.person, "serviceOriginal", false)
	expected := a.HRServiceReportScope{InstanceID: m.instance, EnterpriseID: m.enterprise, Kind: "assignment", ScopeID: term, PersonID: x.person, EmployerID: x.entity}
	origin, err := url.Parse(m.server.URL)
	must(t, err)
	credentials := a.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: m.clerk.csrf, Write: true}
	store := m.runtime.Management.(*postgres.Store)
	check := func(want bool, terms ...a.HRServiceUnregisteredReport) {
		t.Helper()
		tx, err := store.Pool.Begin(m.ctx)
		must(t, err)
		defer tx.Rollback(m.ctx)
		g, err := store.Guard(m.ctx, tx, credentials)
		must(t, err)
		scopes, err := g.HRServiceReportPublishScopes(m.ctx, m.enterprise, "", terms...)
		must(t, err)
		if want && !slices.Equal(scopes, []a.HRServiceReportScope{expected}) || !want && len(scopes) != 0 {
			t.Fatalf("发布交集 %+v，预期可用 %t", scopes, want)
		}
		for _, action := range []string{"hrservice.report.original", "hrservice.report.download"} {
			ok, err := a.HRServiceReportScopeAllowed(m.ctx, g, action, expected, terms...)
			must(t, err)
			if ok != (want && action == "hrservice.report.original") {
				t.Fatalf("交集 %s 权限 %t", action, ok)
			}
		}
		dated, err := g.HRServiceReportPublishScopes(m.ctx, m.enterprise, today, terms...)
		must(t, err)
		if len(dated) != 0 {
			t.Fatalf("日常交集进入按日报告 %+v", dated)
		}
		must(t, g.ValidateUse())
		must(t, tx.Commit(m.ctx))
	}
	check(false, source)
	grant := m.grant(m.role("employment", "enterprise", m.enterprise), term, "duty", nil)
	check(false)
	stale := source
	stale.Term.CurrentDay = time.Now().In(f.Shanghai).AddDate(0, 0, -1).Format(time.DateOnly)
	check(false, stale)
	registered := source
	registered.SourceKind = "registered"
	check(false, registered)
	check(true, stale, source)
	m.revoke(grant)
	check(false, source)
	t.Logf("本日入职任期 %s，人员 %s，用人单位 %s，读权授予 %s 已撤后复核", term, x.person, x.entity, grant)
}
