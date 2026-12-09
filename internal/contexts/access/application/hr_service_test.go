package application

import (
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestHRServiceScopeAndDelegation319(t *testing.T) {
	east := access.HRServiceUnit{ID: foundation.NewID()}
	shanghai := access.HRServiceUnit{ID: foundation.NewID()}
	head := access.HRServiceSelection{Area: east}
	all := access.HRServiceSelection{Area: east, IncludeSubareas: true}
	child := access.HRServiceSelection{Area: east, Subarea: &shanghai}
	other := access.HRServiceSelection{Area: access.HRServiceUnit{ID: foundation.NewID()}}
	for i, tc := range []struct {
		grant access.HRServiceSelection
		want  [4]bool
	}{{head, [4]bool{true, false, false, false}}, {all, [4]bool{true, true, true, false}}, {child, [4]bool{false, false, true, false}}} {
		for j, target := range []access.HRServiceSelection{head, all, child, other} {
			if got := CoversHRService(&tc.grant, &target); got != tc.want[j] {
				t.Errorf("grant %d, target %d: got %v, want %v", i, j, got, tc.want[j])
			}
		}
	}
}

func TestHRServiceCurrentAndReportDate319(t *testing.T) {
	instance, enterprise, assignment, area, child := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	scope := &access.HRServiceSelection{Area: access.HRServiceUnit{ID: area}, Subarea: &access.HRServiceUnit{ID: child}}
	fact := access.HRServiceFact{InstanceID: instance, EnterpriseID: enterprise, ObjectKind: "assignment", ObjectID: assignment, Revision: foundation.NewID(),
		Day: "2026-12-09", AreaID: area, SubareaID: child}
	grant := func(action, field string) access.Grant {
		return access.Grant{Action: action, ScopeKind: access.HRServiceScopeKind, ScopeID: instance, HRService: scope, ReadFields: []string{field}}
	}
	summary := grant("hrservice.report.summary", "serviceCount")
	byDate := grant("hrservice.report.bydate", "serviceCount")
	allowed := func(action string, f access.HRServiceFact, referenceDay string, grants ...access.Grant) bool {
		return ServiceFactAllowed(grants, instance, "2026-12-09", action, access.HRServiceUse{Fact: f, ReferenceDay: referenceDay})
	}
	if !allowed(summary.Action, fact, "", summary) || allowed("hrservice.report.detail", fact, "", summary) || allowed("hrservice.report.download", fact, "", summary) {
		t.Fatal("汇总授予应只允许本日的汇总")
	}
	fact.Day = "2026-11-15"
	if allowed(summary.Action, fact, "", summary) || allowed(summary.Action, fact, fact.Day, summary) || !allowed(summary.Action, fact, fact.Day, summary, byDate) ||
		allowed(summary.Action, fact, "2026-11-14", summary, byDate) || allowed("hrservice.pay.read", fact, fact.Day, grant("hrservice.pay.read", "amount"), byDate) {
		t.Fatal("查看报告日的任职须具有该日范围的相应报告授予和独立按日职责")
	}
	fact.Day = "2026-12-09"
	fact.AreaID = ""
	if allowed(summary.Action, fact, "", summary) {
		t.Fatal("未登记的归属命中具名子范围")
	}
	fact.AreaID = area
	fact.InstanceID = foundation.NewID()
	if allowed(summary.Action, fact, "", summary) {
		t.Fatal("跨实例来源命中本实例的授予")
	}
}

func TestHRServiceRelationshipAndTransfer319(t *testing.T) {
	instance, enterprise, area := foundation.NewID(), foundation.NewID(), foundation.NewID()
	scope := &access.HRServiceSelection{Area: access.HRServiceUnit{ID: area}}
	fact := access.HRServiceFact{InstanceID: instance, EnterpriseID: enterprise, ObjectKind: "relationship", ObjectID: foundation.NewID(), Revision: foundation.NewID(),
		Day: "2026-12-09", AreaID: area}
	grant := access.Grant{ScopeKind: access.HRServiceScopeKind, ScopeID: instance, HRService: scope, Action: "hrservice.contract.history", ReadFields: []string{"serviceContract"}}
	check := func(f access.HRServiceFact, day string, grants ...access.Grant) bool {
		return ServiceFactAllowed(grants, instance, "2026-12-09", grant.Action, access.HRServiceUse{Fact: f, ReferenceDay: day})
	}
	if !check(fact, "", grant) {
		t.Fatal("当前获授的关系历史字段应可读")
	}
	fact.ObjectKind = "assignment"
	if check(fact, "", grant) {
		t.Fatal("任期不能代替关系取得合同")
	}
	fact.ObjectKind = "relationship"
	fact.Day = "2026-11-01"
	if check(fact, fact.Day, grant) {
		t.Fatal("旧日期不能代替当前关系归属")
	}
	fact.ObjectKind = "target"
	fact.ObjectID = area
	grant.Action = "hrservice.transfer.in"
	grant.ReadFields = []string{"serviceAssignment"}
	writeOnly := grant
	writeOnly.ReadFields = nil
	writeOnly.WriteFields = []string{"serviceAssignment"}
	if check(fact, fact.Day, grant, writeOnly) {
		t.Fatal("不同授予不能拼出一次移交许可")
	}
	grant.WriteFields = []string{"serviceAssignment"}
	if !check(fact, fact.Day, grant) || check(fact, "2026-11-02", grant) {
		t.Fatal("转入须匹配该笔目标及生效日")
	}
}

func TestHRServiceDutyPublication319(t *testing.T) {
	enterprise := access.Definition{TargetKind: "enterprise"}
	scoped := access.Definition{TargetKind: access.HRServiceScopeKind}
	catalog := access.Definition{Read: []string{access.HRServiceCatalogField}}
	if !ValidPublication(access.Definition{Actions: []string{access.HRServiceCatalogRead}}, enterprise, catalog) ||
		ValidPublication(access.Definition{Actions: []string{access.HRServiceCatalogMaintain}}, enterprise, catalog) {
		t.Fatal("目录查询与维护的写字段要求不同")
	}
	for _, action := range []string{access.HRServiceRelationshipSourceRead, access.HRServiceRelationshipSourceHistory, access.HRServiceAssignmentSourceRead, access.HRServiceAssignmentSourceHistory} {
		role := access.Definition{Actions: []string{action}}
		fields := access.Definition{Read: []string{access.HRServiceResponsibilityField}}
		if !ValidPublication(role, scoped, fields) || ValidPublication(role, enterprise, fields) ||
			ValidPublication(role, scoped, access.Definition{Read: []string{"serviceContract"}}) {
			t.Errorf("%s 只能按服务范围发布，并限归属资料字段", action)
		}
	}
}

func TestHRReportEntry319(t *testing.T) {
	id := foundation.NewID
	instance, enterprise, p1, p2 := id(), id(), id(), id()
	grant := func(action, scope, identity, field string, write bool) access.Grant {
		g := access.Grant{Action: action, ScopeKind: scope, ScopeID: identity, ReadFields: []string{field}}
		if write {
			g.WriteFields = []string{field}
		}
		return g
	}
	publish := grant(access.HRServiceReportPublish, "person", p1, access.HRServicePublicationField, true)
	summary := grant("hrservice.report.summary", "person", p2, "serviceCount", false)
	original := grant("hrservice.report.original", "enterprise", enterprise, "serviceOriginal", false)
	check := func(day string, gs ...access.Grant) bool {
		return ServiceReportEntryAllowed(gs, instance, enterprise, access.HRServiceReportPublish, day)
	}
	if check("", publish, summary, original) {
		t.Fatal("两个人的发布和汇总不可拼出空快照")
	}
	summary.ScopeKind = "employer"
	if check("", publish, summary) {
		t.Fatal("没有任期原件时，人员与用人单位范围不能证明有共同可见范围")
	}
	assignment := id()
	term := access.HRServiceUnregisteredReport{SourceKind: "unregistered",
		Object: access.HRServiceObject{InstanceID: instance, EnterpriseID: enterprise, EmploymentID: id(), AssignmentID: assignment, PersonID: p1, EmployerID: p2, Revision: id()},
		Term:   access.QueryTerm{Assignment: assignment, Person: p1, Employer: p2, CurrentDay: "2026-12-09"}}
	ordinary := []access.Grant{publish, summary}
	if !UnregisteredReportDutyAllowed(ordinary, instance, term.Term.CurrentDay, access.HRServiceReportPublish, term) {
		t.Fatal("同一原任期应能证明人员发布与该用人单位汇总的交集")
	}
	term.Object.EmployerID = id()
	term.Term.Employer = term.Object.EmployerID
	if UnregisteredReportDutyAllowed(ordinary, instance, term.Term.CurrentDay, access.HRServiceReportPublish, term) {
		t.Fatal("另一用人单位的任期不在两项许可的交集")
	}
	publish.ScopeKind, publish.ScopeID = "enterprise", enterprise
	if !check("", publish, summary) {
		t.Fatal("企业发布与单位汇总在该单位范围上相交")
	}
	publish.ScopeKind, publish.ScopeID, summary.ScopeKind = "person", p1, "person"
	summary.ScopeID = p1
	if !check("", publish, summary) || check("2026-11-01", publish, summary) {
		t.Fatal("同人范围发布仅可走日常路径")
	}
	child := access.HRServiceUnit{ID: id()}
	tree := access.HRServiceSelection{Area: access.HRServiceUnit{ID: id()}, IncludeSubareas: true}
	sh := access.HRServiceSelection{Area: tree.Area, Subarea: &child}
	publish.ScopeKind, publish.ScopeID, publish.HRService = access.HRServiceScopeKind, instance, &tree
	summary.ScopeKind, summary.ScopeID, summary.HRService = access.HRServiceScopeKind, instance, &sh
	dated := grant("hrservice.report.bydate", access.HRServiceScopeKind, instance, "serviceCount", false)
	dated.HRService = &sh
	if !check("", publish, summary) || !check("2026-11-01", publish, summary, dated) || check("2026-11-01", publish, dated) {
		t.Fatal("树授予与上海交集上的发布、汇总和报告日职责应逐份匹配")
	}
}
