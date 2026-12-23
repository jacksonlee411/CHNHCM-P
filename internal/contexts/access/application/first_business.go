package application

import (
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

type businessObject struct {
	kind, name, menu, fields string
}

const basic = "code name effectiveDate operationType operationReason"
const jobsMenu = "设置 → 职务配置 → "
const orgMenu = "设置 → 组织配置 → "

var firstObjects = []businessObject{
	{"country", "国家/地区", "设置 → 国家/地区", basic + " nameEn phoneCode"},
	{"legalentity", "法律实体", orgMenu + "法律实体", basic + " countryRegionId subjectType"},
	{"legalpurpose", "法律实体用途", orgMenu + "法律实体用途", "rule"},
	{"assignmentpolicy", "任职与占编规则", jobsMenu + "任职与占编规则", "rule"},
	{"bu", "业务单元", orgMenu + "业务单元", basic},
	{"jobfunction", "职类", jobsMenu + "职类", basic},
	{"jobfamily", "职务系列", jobsMenu + "职务系列", basic},
	{"grade", "职级", jobsMenu + "职级", basic},
	{"job", "职务", jobsMenu + "职务", basic + " jobFunctionId jobFamilyId gradeIds"},
	{"graderate", "职级薪标", "设置 → 薪酬配置 → 职级薪酬标准", "gradeId currency frequency unit precision effectiveDate form minimum maximum guidance"},
}

func addFirstBusiness(add func(string, string, string, string)) {
	for _, o := range firstObjects {
		if o.kind != "grade" && o.kind != "graderate" {
			add(o.kind+".read", "查看"+o.name, o.menu, o.kind+".read")
			add(o.kind+".history.read", "查看"+o.name+"历史", o.menu, o.kind+".history.read")
		}
		if o.fields == "rule" {
			add(o.kind+".check", "核对"+o.name, o.menu, o.kind+".check")
			add(o.kind+".maintain", "维护"+o.name, o.menu, o.kind+".maintain")
		} else {
			add(o.kind+".create", "新建"+o.name, o.menu, o.kind+".create")
		}
	}
	add("job.record.add", "新增职务允许职级记录", jobsMenu+"职务", "job.record.add")
	add(access.RegisterPerson, "登记人员", "人员 → 人员登记", "Personnel")
	const hire = "人员 → 直接入职"
	add(access.CheckHireIdentity, "核对指定人员入职身份", hire, "Personnel")
	add(access.DirectHire, "按职务直接首聘", hire, "EmploymentAllowed")
	add(access.AdditionalJob, "按职务新增兼岗", "人员 → 人员名录 → 职务信息", "addSecondaryAssignment,assignmentSecondaryArrangement,assignmentSecondaryOptions")
	add(access.AdditionalJobTarget, "查看兼岗拟任目标", "人员 → 人员名录 → 职务信息", "addSecondaryAssignment,assignmentSecondaryOptions")
	add(access.DirectHireHistory, "查看按职务直接首聘原件", hire, "EmploymentAllowed")
}

const identityFields = "name document missing.document missing.expiryDate missing.inspection"

func withFirstFields(fields []string, write bool) []string {
	add := func(v string) {
		for _, key := range strings.Fields(v) {
			if !slices.Contains(fields, key) {
				fields = append(fields, key)
			}
		}
	}
	for _, o := range firstObjects {
		add(o.fields)
	}
	if write {
		add("document")
	} else {
		add(identityFields + " state department job")
	}
	return fields
}

// FirstBusiness distinguishes ordinary enterprise setup from named payroll
// sources and from pre-existing reference duties with narrower semantics.
func FirstBusiness(kind string, actions []string) bool {
	if kind == "instance" || kind == access.DirectHireScope || kind == access.AdditionalJobScope {
		return true
	}
	if access.IsPaySourceKind(kind) {
		return false
	}
	for _, a := range actions {
		switch a {
		case access.RegisterPerson, access.CheckHireIdentity, access.DirectHire, access.DirectHireHistory, access.AdditionalJob, access.AdditionalJobTarget:
			return true
		case "bu.reference.read", "graderate.reference":
			continue
		}
		k, _, _ := strings.Cut(a, ".")
		if slices.ContainsFunc(firstObjects, func(o businessObject) bool { return k == o.kind }) {
			return true
		}
	}
	return false
}

// RootBusiness keeps pre-existing enterprise reference mandates usable
// within their original field ceilings. The wider setup rights stay root-only.
func RootBusiness(scope, role, fields access.Definition) bool {
	if scope.TargetKind == "enterprise" && len(role.Actions) == 1 && len(fields.Write) == 0 {
		switch role.Actions[0] {
		case "grade.read", "legalentity.read":
			return !slices.Contains(fields.Read, "name") || !domain.ContainsAll([]string{"name", "code"}, fields.Read)
		case "legalpurpose.check":
			return !slices.Equal(fields.Read, []string{"rule"})
		}
	}
	return StatutoryScope(scope.TargetKind) || slices.ContainsFunc(role.Actions, IsRegularDuty) || FirstBusiness(scope.TargetKind, role.Actions)
}

func firstPublication(actions []string, kind string, read, write []string) bool {
	one := len(actions) == 1
	switch actions[0] {
	case access.RegisterPerson:
		return one && kind == "enterprise" && len(read) == 0 && (sameFieldSet([]string{"name"}, write) || sameFieldSet([]string{"name", "document"}, write))
	case access.CheckHireIdentity:
		return one && kind == "person" && len(write) == 0 && domain.ContainsAll(read, []string{"name", "document"}) && domain.ContainsAll(strings.Fields(identityFields), read)
	case access.AdditionalJob, access.AdditionalJobTarget:
		return one && kind == access.AdditionalJobScope && ValidAdditionalJobFields(actions[0], read, write)
	case access.DirectHire, access.DirectHireHistory:
		return one && kind == access.DirectHireScope && len(write) == 0 && sameFieldSet([]string{"arrangement", "basis"}, read)
	}
	object, op, _ := strings.Cut(actions[0], ".")
	if object == "country" && kind != "instance" || object != "country" && kind != "enterprise" {
		return false
	}
	for _, o := range firstObjects {
		if o.kind != object {
			continue
		}
		if o.fields == "rule" {
			if !slices.Equal(read, []string{"rule"}) {
				return false
			}
			if op == "maintain" {
				return one && slices.Equal(write, read)
			}
			if op == "check" {
				return one && len(write) == 0
			}
			return len(write) == 0 && domain.ContainsAll([]string{object + ".read", object + ".history.read"}, actions)
		}
		writable := strings.Fields(o.fields)
		readable := slices.Clone(writable)
		switch object {
		case "country":
			readable = append(readable, "state")
		case "bu", "graderate":
		default:
			readable = append(readable, "status")
		}
		if !domain.ContainsAll(readable, read) {
			return false
		}
		switch op {
		case "read", "history.read":
			if object == "graderate" && op != "read" {
				return false
			}
			return len(read) > 0 && len(write) == 0 && (object == "graderate" && one || object != "graderate" && slices.Contains(read, "name") && domain.ContainsAll([]string{object + ".read", object + ".history.read"}, actions))
		case "create":
			return one && len(write) > 0 && domain.ContainsAll(writable, write)
		case "record.add":
			return one && object == "job" && sameFieldSet([]string{"effectiveDate", "operationType", "gradeIds"}, write)
		}
	}
	return false
}

// ValidAdditionalJobFields keeps the proposal check separate from the command.
func ValidAdditionalJobFields(action string, read, write []string) bool {
	if len(write) != 0 {
		return false
	}
	switch action {
	case access.AdditionalJob:
		return sameFieldSet([]string{"arrangement", "basis", "department", "job"}, read)
	case access.AdditionalJobTarget:
		return sameFieldSet([]string{"arrangement", "basis"}, read)
	}
	return false
}
