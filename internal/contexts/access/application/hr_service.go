package application

import (
	"slices"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type HRServiceDuty struct {
	Action, Name, Object, Field string
	Write                       bool
}

// Each action protects one grain of the owning domain. Financial, historical
// and reporting projections use separate duties even on the same assignment.
var hrServiceDuties = []HRServiceDuty{
	{"hrservice.assign", "首次指派到服务范围", "target", "serviceAssignment", true},
	{"hrservice.transfer.out", "从服务范围移出", "target", "serviceAssignment", true},
	{"hrservice.transfer.in", "向服务范围移入", "target", "serviceAssignment", true},
	{"hrservice.relationship.read", "查看服务范围的工作关系", "relationship", "serviceRelationship", false},
	{access.HRServiceRelationshipSourceRead, "查看工作关系服务归属", "relationship", access.HRServiceResponsibilityField, false},
	{access.HRServiceRelationshipSourceHistory, "查看工作关系服务归属历史", "relationship", access.HRServiceResponsibilityField, false},
	{access.HRServiceAssignmentSourceRead, "查看任职服务归属", "assignment", access.HRServiceResponsibilityField, false},
	{access.HRServiceAssignmentSourceHistory, "查看任职服务归属历史", "assignment", access.HRServiceResponsibilityField, false},
	{"hrservice.contract.read", "查看服务范围的关系合同", "relationship", "serviceContract", false},
	{"hrservice.contract.history", "查看关系合同历史", "relationship", "serviceContract", false},
	{"hrservice.contract.maintain", "办理服务范围的关系合同", "relationship", "serviceContract", true},
	{access.HRServiceAssignmentRead, "查看服务范围的任职", "assignment", "arrangement", false},
	{"hrservice.assignment.maintain", "办理服务范围的任职", "assignment", "arrangement", true},
	{access.HRServicePayRead, "查看服务范围的个人金额", "assignment", "amount", false},
	{access.HRServicePayMaintain, "办理服务范围的个人定薪", "assignment", "amount", true},
	{"hrservice.report.bydate", "按报告日服务范围统计", "assignment", "serviceCount", false},
	{"hrservice.report.summary", "查看 HR 服务归属汇总", "assignment", "serviceCount", false},
	{"hrservice.report.detail", "下钻 HR 服务归属名单", "assignment", "serviceDetail", false},
	{"hrservice.report.original", "查看 HR 服务归属报告原件", "assignment", "serviceOriginal", false},
	{access.HRServiceReportPublish, "发布 HR 服务归属报告快照", "assignment", access.HRServicePublicationField, true},
	{"hrservice.report.export", "导出 HR 服务归属报告", "assignment", "serviceExport", false},
	{"hrservice.report.download", "下载 HR 服务归属报告", "assignment", "serviceDownload", false},
}

func ServiceDuty(action string) (HRServiceDuty, bool) {
	for _, duty := range hrServiceDuties {
		if action == duty.Action {
			return duty, true
		}
	}
	return HRServiceDuty{}, false
}

func ServiceReportOutput(action string) bool {
	_, ok := ServiceDuty(action)
	return ok && strings.HasPrefix(action, "hrservice.report.") && action != "hrservice.report.bydate"
}

// Entry permits opening the operation. For a named scope the duties must
// overlap at a common area or child. A real row, especially an employment-
// scoped row, still needs its full object and field checks.
func ServiceReportEntryAllowed(grants []access.Grant, instance, enterprise, action, reportDay string) bool {
	for _, grant := range grants {
		scope, ok := ReportGrantScope(grant, instance, enterprise, reportDay)
		if ok && ServiceReportScopeAllowed(grants, instance, action, scope) {
			return true
		}
	}
	return false
}

// ReportGrantScope proposes one extent. Access is checked against every duty
// required for the operation, including when two grants intersect at a child.
func ReportGrantScope(g access.Grant, instance, enterprise, day string) (access.HRServiceReportScope, bool) {
	scope := access.HRServiceReportScope{InstanceID: instance, EnterpriseID: enterprise, ReportDay: day, Kind: g.ScopeKind, ScopeID: g.ScopeID}
	if !ServiceReportOutput(g.Action) && g.Action != "hrservice.report.bydate" {
		return scope, false
	}
	if g.ScopeKind == access.HRServiceScopeKind {
		if g.ScopeID != instance || !validHRServiceSelection(g.HRService) {
			return scope, false
		}
		scope.ScopeID, scope.IncludeSubareas = g.HRService.Area.ID, g.HRService.IncludeSubareas
		if g.HRService.Subarea != nil {
			scope.SubareaID = g.HRService.Subarea.ID
		}
	}
	return scope, scope.Valid(instance)
}

func ServiceReportScopeAllowed(grants []access.Grant, instance, action string, scope access.HRServiceReportScope) bool {
	if !scope.Valid(instance) || scope.Kind == "assignment" || !ServiceReportOutput(action) {
		return false
	}
	point := access.HRServiceSelection{Area: access.HRServiceUnit{ID: scope.ScopeID}, IncludeSubareas: scope.IncludeSubareas}
	if scope.SubareaID != "" {
		point.Subarea = &access.HRServiceUnit{ID: scope.SubareaID}
	}
	covered := func(d HRServiceDuty) bool {
		return slices.ContainsFunc(grants, func(g access.Grant) bool {
			if g.Action != d.Action || !slices.Contains(g.ReadFields, d.Field) || d.Write && !slices.Contains(g.WriteFields, d.Field) {
				return false
			}
			if scope.Kind == access.HRServiceScopeKind {
				return g.ScopeKind == scope.Kind && g.ScopeID == instance && CoversHRService(g.HRService, &point)
			}
			return g.ScopeKind == "enterprise" && g.ScopeID == scope.EnterpriseID ||
				g.ScopeKind == scope.Kind && g.ScopeID == scope.ScopeID
		})
	}
	duty, _ := ServiceDuty(action)
	dating, _ := ServiceDuty("hrservice.report.bydate")
	return reportOutputCovered(duty, covered) && (scope.ReportDay == "" || covered(dating))
}

func reportOutputCovered(duty HRServiceDuty, covered func(HRServiceDuty) bool) bool {
	if !covered(duty) {
		return false
	}
	if duty.Action == access.HRServiceReportPublish {
		summary, _ := ServiceDuty("hrservice.report.summary")
		return covered(summary)
	}
	return true
}

// The caller additionally evaluates the existing employment read in the same
// guard. A missing, historical or mismatched source cannot authorize a row.
func UnregisteredReportDutyAllowed(grants []access.Grant, instance, today, action string, source access.HRServiceUnregisteredReport) bool {
	o, t := source.Object, source.Term
	if !ServiceReportOutput(action) || source.SourceKind != "unregistered" || !o.Valid(instance) ||
		!foundation.ValidID(o.AssignmentID) || t.Assignment != o.AssignmentID || t.Person != o.PersonID ||
		t.Employer != o.EmployerID || t.CurrentDay != today {
		return false
	}
	duty, _ := ServiceDuty(action)
	return reportOutputCovered(duty, func(d HRServiceDuty) bool {
		return slices.ContainsFunc(grants, func(g access.Grant) bool {
			matches := g.ScopeKind == "enterprise" && g.ScopeID == o.EnterpriseID || g.ScopeKind == "person" && g.ScopeID == o.PersonID ||
				g.ScopeKind == "employer" && g.ScopeID == o.EmployerID
			return matches && g.Action == d.Action && slices.Contains(g.ReadFields, d.Field) && (!d.Write || slices.Contains(g.WriteFields, d.Field))
		})
	})
}

func appendServiceFields(fields []string, writable bool) []string {
	for _, duty := range hrServiceDuties {
		if (!writable || duty.Write) && !slices.Contains(fields, duty.Field) {
			fields = append(fields, duty.Field)
		}
	}
	return fields
}

func validHRServiceRole(actions, read, write []string) bool {
	var requiredRead, requiredWrite []string
	for _, action := range actions {
		duty, ok := ServiceDuty(action)
		if !ok {
			return false
		}
		if !slices.Contains(requiredRead, duty.Field) {
			requiredRead = append(requiredRead, duty.Field)
		}
		if duty.Write && !slices.Contains(requiredWrite, duty.Field) {
			requiredWrite = append(requiredWrite, duty.Field)
		}
	}
	return sameFieldSet(requiredRead, read) && sameFieldSet(requiredWrite, write)
}

func sameFieldSet(required, fields []string) bool {
	if len(required) != len(fields) {
		return false
	}
	for _, f := range required {
		if !slices.Contains(fields, f) {
			return false
		}
	}
	return true
}

func validHRServiceSelection(s *access.HRServiceSelection) bool {
	return s != nil && foundation.ValidID(s.Area.ID) &&
		(s.Subarea == nil || !s.IncludeSubareas && foundation.ValidID(s.Subarea.ID) && s.Subarea.ID != s.Area.ID)
}

// CoversHRService handles grants and further delegation with the same upper
// bound. An area-only grant excludes child rows even if today it has no children.
func CoversHRService(limit, requested *access.HRServiceSelection) bool {
	if limit == nil || requested == nil {
		return limit == requested
	}
	if !validHRServiceSelection(limit) || !validHRServiceSelection(requested) || limit.Area.ID != requested.Area.ID {
		return false
	}
	if limit.IncludeSubareas {
		return true
	}
	if limit.Subarea != nil {
		return requested.Subarea != nil && requested.Subarea.ID == limit.Subarea.ID
	}
	return requested.Subarea == nil && !requested.IncludeSubareas
}

func ServiceFactAllowed(grants []access.Grant, instance, today, action string, use access.HRServiceUse) bool {
	duty, ok := ServiceDuty(action)
	f := use.Fact
	if !ok || action == "hrservice.report.bydate" || f.InstanceID != instance || f.ObjectKind != duty.Object || !foundation.ValidID(f.EnterpriseID) ||
		!foundation.ValidID(f.ObjectID) || !foundation.ValidID(f.Revision) || !foundation.ValidDate(f.Day) {
		return false
	}
	target := access.HRServiceSelection{Area: access.HRServiceUnit{ID: f.AreaID}}
	if f.SubareaID != "" {
		target.Subarea = &access.HRServiceUnit{ID: f.SubareaID}
	}
	if !validHRServiceSelection(&target) {
		return false
	}
	covered := func(d HRServiceDuty) bool {
		return slices.ContainsFunc(grants, func(g access.Grant) bool {
			return g.Action == d.Action && g.ScopeKind == access.HRServiceScopeKind && g.ScopeID == instance &&
				CoversHRService(g.HRService, &target) && slices.Contains(g.ReadFields, d.Field) &&
				(!d.Write || slices.Contains(g.WriteFields, d.Field))
		})
	}
	if duty.Object == "target" {
		targetID := f.AreaID
		if f.SubareaID != "" {
			targetID = f.SubareaID
		}
		return f.ObjectID == targetID && f.Day == use.ReferenceDay && covered(duty)
	}
	if use.ReferenceDay == "" {
		return f.Day == today && reportOutputCovered(duty, covered)
	}
	datingDuty, _ := ServiceDuty("hrservice.report.bydate")
	return ServiceReportOutput(action) && f.Day == use.ReferenceDay && covered(datingDuty) && reportOutputCovered(duty, covered)
}
