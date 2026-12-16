package application

import (
	"slices"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

var ManagementRights = []string{"account", "credential", "role", "policy", "assign", "delegate"}
var DepartmentFields = strings.Fields("code name shortName managementBuId parentDepartmentId departmentPath status effectiveDate operationType operationReason")
var DepartmentWrite = strings.Fields("code name shortName managementBuId parentDepartmentId effectiveDate operationType operationReason")
var QuotaFields = strings.Fields("code name departmentId status effectiveDate quota reason audit usageState sourceVersion")

func DelegableReadFields() []string {
	fields := append(append(append(slices.Clone(DepartmentFields), QuotaFields...), QueryFields...), "rule", "quantity", access.HRServiceCatalogField)
	for _, duty := range paySourceDuties {
		for _, field := range duty.fields {
			if !slices.Contains(fields, field) {
				fields = append(fields, field)
			}
		}
	}
	return withFirstFields(append(payrollAccessFields(appendServiceFields(withStatutoryFields(fields, false), false), false), access.BenefitEnrollmentOptionField,
		access.BenefitEnrollmentPeriodField, access.BenefitEnrollmentAuditField), false)
}

var PayWrite = strings.Fields("amount planId componentId effectiveDate reason note")

func DelegableWriteFields() []string {
	fields := append(append(append(slices.Clone(DepartmentWrite), QuotaWrite...), PayWrite...), access.HRServiceCatalogField)
	fields = append(fields, "scope", "components", "rates")
	return withFirstFields(append(payrollAccessFields(appendServiceFields(withStatutoryFields(fields, true), true), true), access.BenefitEnrollmentOptionField, access.BenefitEnrollmentPeriodField), true)
}

func PayDuty(actions []string) bool {
	return slices.ContainsFunc(actions, func(a string) bool {
		return slices.Contains([]string{"basepay.first", "basepay.adjust", "basepay.correct", "basepay.withdraw", "basepay.use"}, a)
	})
}

var QuotaWrite = strings.Fields("effectiveDate quota reason")

// These entries are the daily delegation catalog. Migrated rights outside it retain their original meaning.
func ManagementCatalog() []access.CatalogAction {
	const dept = "部门"
	const quota = "设置 → 职务配置 → 部门编制分配"
	items := []access.CatalogAction{}
	add := func(key, name, menu, operation string) {
		items = append(items, access.CatalogAction{Key: key, Name: name, Menu: menu, API: operation})
	}
	add("bu.reference.read", "选择管理业务单元", dept, "departmentDepartmentReferences")
	for _, duty := range paySourceDuties {
		add(duty.kind+".read", "查看指定"+duty.name, duty.menu, "PaySourceRead")
		add(duty.kind+".history.read", "查看指定"+duty.name+"历史", duty.menu, "PaySourceRead")
	}
	const planMenu = "设置 → 薪酬配置 → 薪酬计划"
	add("compplan.create", "新建薪酬计划", planMenu, "createCompensationPlan")
	add("compplan.correct", "更正薪酬计划适用范围", planMenu, "maintainCompensationPlan")
	add("graderate.reference", "选择计划引用的职级薪标", planMenu, "compensationPlanRateCandidates")
	const hrCatalogMenu = "设置 → 组织配置 → HR管理范围、HR管理子范围"
	add(access.HRServiceCatalogRead, "查看 HR 服务目录", hrCatalogMenu, "HRServiceCatalogAllowed")
	add(access.HRServiceCatalogMaintain, "维护 HR 服务目录", hrCatalogMenu, "RequireHRServiceCatalog")
	add(access.HRServiceObjectRegister, "登记工作关系或任职的服务归属", "人员 → 工作关系与任职", "RequireHRServiceChange")
	add(access.HRServiceObjectTransfer, "经办工作关系或任职的服务移交", "人员 → 工作关系与任职", "RequireHRServiceChange")
	add(access.HRServiceObjectCorrect, "更正工作关系或任职的服务归属", "人员 → 工作关系与任职", "RequireHRServiceChange")
	for _, duty := range hrServiceDuties {
		menu := "人员"
		if strings.HasPrefix(duty.Action, "hrservice.report.") {
			menu = "报表 → HR 服务归属"
		} else if strings.HasPrefix(duty.Action, "hrservice.pay.") {
			menu = "人员 → 薪酬"
		}
		add(duty.Action, duty.Name, menu, "HRServiceAllowed")
	}
	for _, v := range [][3]string{
		{"read", "查看部门", "departmentDepartments, departmentDepartment, departmentTreeNodes, departmentNavigate"},
		{"history.read", "查看部门历史", "departmentDepartmentChanges"}, {"export", "导出部门", "departmentExportSelection"},
		{"reference.read", "选择上级部门", "departmentParentReferences"}, {"create", "新建部门", "departmentCreateDepartment"},
		{"record.add", "新增部门记录", "departmentAddEffectiveRecord"}, {"record.correct", "更正部门记录", "departmentCorrectRecord"},
		{"reassign", "变更管理业务单元", "departmentAddEffectiveRecord, departmentCorrectRecord"},
		{"deactivate", "停用部门", "departmentDeactivateDepartment"}, {"reactivate", "启用部门", "departmentReactivateDepartment"},
	} {
		add("department."+v[0], v[1], dept, v[2])
	}
	for _, part := range [][2]string{{"first", "首条"}, {"record", "普通"}, {"deactivation", "停用"}, {"reactivation", "启用"}} {
		prefix := "department." + part[0] + "."
		add(prefix+"redate", "调整"+part[1]+"记录日期", dept, "departmentRedateRecord")
		add(prefix+"reclassify", "更正"+part[1]+"记录分类", dept, "departmentCorrectRecord")
		if part[0] != "first" {
			add(prefix+"delete", "删除"+part[1]+"记录", dept, "departmentDeleteRecord")
		}
	}
	for _, v := range [][3]string{{"read", "查看岗位核编", "readDepartmentAllocation, getStaffingQuotaPosition"}, {"history.read", "查看核编历史", "getStaffingQuotaChanges"}, {"create", "建立核编", "saveStaffingQuotaCreate"}, {"adjust", "调整核编", "saveStaffingQuotaAdjust, saveDepartmentAllocation"}, {"correct", "更正核编", "saveStaffingQuotaCorrect"}, {"redate", "调整核编日期", "saveStaffingQuotaRedate"}, {"delete", "删除核编记录", "saveStaffingQuotaDelete"}, {"withdraw", "撤销核编", "saveStaffingQuotaWithdraw"}} {
		add("staffingquota."+v[0], v[1], quota, v[2])
	}
	add("payroll.read", "查看工资试算", "工资 → 工资工作台", "getPayrollDesk, getPayrollTerm, getPayrollTrial, getPayrollTrialReceipt")
	add("payroll.run", "办理工资试算", "工资 → 工资工作台", "receivePayrollDelivery, recoverPayrollDeliveries, runPayrollTrial, cancelPayrollTrial")
	add("payroll.configure", "维护工资期及项目映射", "工资 → 工资工作台", "createPayrollPeriod, setPayrollMapping")
	const ruleMenu = "工资 → 工资配置 → 计薪规则"
	const inputMenu = "工资 → 一次计薪输入"
	add(access.PayrollRuleRead, "查看计薪规则", ruleMenu, "PayrollRuleAccess")
	add(access.PayrollRuleMaintain, "维护计薪规则", ruleMenu, "PayrollRuleAccess")
	add(access.PayrollInputRead, "查看一次计薪输入", inputMenu, "PayrollInputAccess")
	add(access.PayrollInputSubmit, "送交一次计薪输入", inputMenu, "PayrollInputAccess")
	add(access.PayrollInputCorrect, "更正一次计薪输入", inputMenu, "PayrollInputAccess")
	add(access.PayrollInputWithdraw, "撤去一次计薪输入", inputMenu, "PayrollInputAccess")
	const enrollmentMenu = "人员 → 福利参与"
	add(access.BenefitEnrollmentRead, "查看福利参与", enrollmentMenu, "BenefitEnrollmentAccess")
	add(access.BenefitEnrollmentCreate, "新建福利参与", enrollmentMenu, "BenefitEnrollmentCreateAccess")
	add(access.BenefitEnrollmentCorrect, "更正福利参与期间", enrollmentMenu, "BenefitEnrollmentAccess")
	add(access.BenefitEnrollmentDelete, "删除福利参与记录", enrollmentMenu, "BenefitEnrollmentAccess")
	addFirstBusiness(add)
	add("payroll.group", "维护薪资组", "工资 → 工资配置 → 核算基础", "savePayrollGroup")
	add("payroll.calendar", "发布成员日历", "工资 → 工资配置 → 工资日历", "publishMemberCalendar")
	add("payroll.assign", "办理任职归组", "工资 → 工资配置 → 计薪归属", "assignPayrollGroup")
	add("worktime.attendance", "确认出勤月结", "工资 → 工资工作台", "confirmAttendance")
	add("worktime.absence", "确认无薪缺勤", "工资 → 工资工作台", "confirmAbsence")
	const timeMenu = "人员 → 职务信息 → 工时与税费"
	add(access.AttendanceRead, "查看出勤月结来源", timeMenu, "PayrollOriginAccess")
	add(access.AttendanceWithdraw, "撤回出勤月结确认", timeMenu, "PayrollOriginAccess")
	add(access.AbsenceRead, "查看无薪缺勤来源", timeMenu, "PayrollOriginAccess")
	add(access.AbsenceWithdraw, "撤回无薪缺勤确认", timeMenu, "PayrollOriginAccess")
	add(access.DeductionRead, "查看福利费用", enrollmentMenu, "BenefitCostRead、PayrollOriginAccess")
	add(access.DeductionConfirm, "确认福利费用", enrollmentMenu, "BenefitCostCommandEntry、PayrollOriginAccess")
	add(access.DeductionCorrect, "更正福利费用", enrollmentMenu, "BenefitCostCommandEntry、PayrollOriginAccess")
	add(access.DeductionWithdraw, "撤回福利费用确认", enrollmentMenu, "BenefitCostCommandEntry、PayrollOriginAccess")
	add("tax.assess", "确认适用税务评估", "工资 → 工资工作台", "confirmTaxAssessment")
	add("contribution.assess", "确认参缴义务", "工资 → 工资工作台", "confirmContributionObligation")
	for _, d := range regularDuties {
		menu := "工资 → 工资工作台"
		if strings.HasPrefix(d.action, "tax.") {
			menu = "工资 → 个税扣缴"
		}
		if strings.HasPrefix(d.action, "contribution.") {
			menu = "工资 → 社保公积金"
		}
		add(d.action, d.label, menu, d.action)
	}
	add("payroll.seal", "正式封存及确认更正", "工资 → 工资工作台", "confirmSettlement")
	add("payroll.publish", "发布工资单", "工资 → 工资工作台", "publishPayslip")
	add("payment.reconcile", "办理工资付款及核销", "工资 → 工资工作台", "recordBankReceipt")
	const bonusMenu = "薪酬管理 → 调薪与奖金周期"
	add("raise.allocate", "办理调薪预占与释放", bonusMenu, "applyRaiseAction")
	add("raise.confirm", "确认周期调薪", bonusMenu, "applyRaiseAction")
	add("raise.read", "查看周期调薪", bonusMenu, "readRaiseCycle")
	add("raise.manage", "建立周期调薪与冻结名单", bonusMenu, "createRaiseCycle")
	add("raise.budget", "办理调薪预算", bonusMenu, "createRaiseCycle")
	add("bonus.read", "查看奖金周期", bonusMenu, "readBonusCycle")
	add("bonus.manage", "建册与冻结奖金名单", bonusMenu, "createBonusCycle")
	add("bonus.allocate", "办理奖金预占与释放", bonusMenu, "applyBonusAction")
	add("bonus.grant", "确认个人奖金授予", bonusMenu, "applyBonusAction")
	add("bonus.budget", "查看和拨入周期预算", bonusMenu, "applyBonusAction")
	add("bonus.performance", "读取奖金建议的绩效依据", bonusMenu, "previewBonusBasis")
	add(access.BonusApplicationRead, "查阅奖金撤改申请", bonusMenu, "BonusApplicationAccess")
	add(access.BonusApplicationDraft, "拟稿与替代奖金撤改申请", bonusMenu, "BonusApplicationAccess")
	add(access.BonusApplicationWithdraw, "撤去未生效的奖金撤改申请", bonusMenu, "BonusApplicationAccess")
	add(access.BonusApplicationAccept, "受理奖金撤改申请", bonusMenu, "BonusApplicationAccess")
	add("cost.post", "办理成本凭证及过账", "工资 → 工资工作台", "postCostJournal")
	const directory = "人员 → 人员名录"
	add("directory.read", "识别人员姓名和现用编号", directory, "listPersonnelDirectory")
	add("employment.directory", "在名录定位任职", directory, "employeeDirectoryContext, listEmployeeAssignments, listPersonnelDirectory")
	add("employment.read", "查看任职职务信息", directory, "readAssignmentInfo")
	add("basepay.read", "查看任职的个人基本工资", directory+" → 薪酬", "getBasePayAccess, getBasePay, getAwardReceipt")
	add("basepay.history", "查看个人工资核定历史", directory+" → 薪酬", "getAwardOriginal, getAwardReceipt")
	for _, a := range [][2]string{{"first", "首次定薪"}, {"adjust", "调薪"}, {"correct", "更正工资核定"}, {"withdraw", "撤去工资核定"}, {"use", "采用基本工资计划"}} {
		add("basepay."+a[0], a[1], directory+" → 薪酬", "getBasePay, confirmAward")
	}
	return items
}

// Legacy grants can contain business actions outside the publication catalog.
// These names are for reading their original binding. Publication still uses ManagementCatalog.
func ManagementActionName(key string) string {
	object, operation, _ := strings.Cut(key, ".")
	objects := map[string]string{"enterprise": "企业", "bu": "业务单元", "department": "部门", "legalentity": "法律实体", "location": "地点", "jobfunction": "职类", "jobfamily": "职务系列", "job": "职务", "grade": "职级", "gradeladder": "职级阶梯", "position": "岗位", "positionhierarchy": "岗位层级", "country": "国家/地区", "geoarea": "行政区划", "replenishment": "岗位补员", "assignmentpolicy": "任职与占编规则", "legalpurpose": "法律实体用途", "staffingquota": "岗位核编"}
	name := objects[object]
	if name == "" {
		return "原动作名称未登记"
	}
	verbs := map[string]string{"read": "查看", "export": "导出", "create": "新建", "deactivate": "停用", "reactivate": "启用", "maintain": "维护", "check": "核对", "publish": "发布"}
	if verb := verbs[operation]; verb != "" {
		return verb + name
	}
	switch operation {
	case "history.read":
		return "查看" + name + "历史"
	case "lifecycle.pair":
		return "维护" + name + "启停记录"
	}
	part, action, _ := strings.Cut(operation, ".")
	records := map[string]string{"first": "首条记录", "record": "记录", "deactivation": "停用记录", "reactivation": "启用记录"}
	if record := records[part]; record != "" {
		switch action {
		case "add":
			return "新增" + name + record
		case "correct":
			return "更正" + name + record
		case "delete":
			return "删除" + name + record
		case "redate":
			return "调整" + name + record + "日期"
		case "reclassify":
			return "更正" + name + record + "分类"
		}
	}
	return "原动作名称未登记"
}

// A mandate is one complete ceiling. Authorization never forms a Cartesian product of different mandates.
type ManagementCeiling struct {
	access.ManagementLimit
	Actions, Read, Write                 []string
	TargetKind, TargetID, RoleDefinition string
}
type PermissionTerms struct {
	HRService                            *access.HRServiceSelection
	Attribution                          *access.PayrollScope
	PayScope                             *access.PayScope
	Partial                              bool
	Departments                          map[string]access.ScopeValue
	Owner, Purpose, Source               string
	Actions, Read, Write                 []string
	TargetKind, TargetID, RoleDefinition string
	From, Until                          *time.Time
}

func (c ManagementCeiling) AllowsDelegation(rights []string, days int) bool {
	return domain.ContainsAll(c.Rights, rights) && (c.MaxProxyDays == 0 || days > 0 && days <= c.MaxProxyDays)
}

// A mandate for these duties follows the scheduled configuration of its own
// role. Another role with identical fields today can widen independently tomorrow.
func RoleBoundScope(kind string) bool {
	return kind == "payroll_attribution" || kind == "assignment_population" || kind == access.HRServiceScopeKind ||
		access.IsFixedSourceScope(kind)
}

// Enterprise expense roles carry field rights independently of other
// enterprise roles, even if both grant the same personal fields today.
func EnterpriseBenefitCost(kind string, actions []string) bool {
	return kind == "enterprise" && slices.ContainsFunc(actions, func(action string) bool {
		return access.PayrollOriginKind(action) == "deduction"
	})
}

func (c ManagementCeiling) CoversRole(definition string) bool {
	if EnterpriseBenefitCost(c.TargetKind, c.Actions) {
		return c.RoleDefinition != "" && c.RoleDefinition == definition
	}
	return !RoleBoundScope(c.TargetKind) || c.RoleDefinition == definition
}

// Each application action is issued separately, even for one operator holding multiple duties.
func validBonusApplicationBinding(actions []string, kind, target string, read, write []string) bool {
	return len(actions) == 1 && access.IsBonusApplicationAction(actions[0]) && kind == "enterprise" && foundation.ValidID(target) &&
		slices.Equal(read, []string{"amount"}) && len(write) == 0
}

func (c ManagementCeiling) Covers(p PermissionTerms) bool {
	if slices.ContainsFunc(p.Actions, access.IsBonusApplicationAction) {
		if !validBonusApplicationBinding(p.Actions, p.TargetKind, p.TargetID, p.Read, p.Write) ||
			!validBonusApplicationBinding(c.Actions, c.TargetKind, c.TargetID, c.Read, c.Write) ||
			p.Purpose != "" && p.Purpose != "bonus" || p.Source != "" && p.Source != "duty" && p.Source != "proxy" {
			return false
		}
	}
	if !c.CoversRole(p.RoleDefinition) {
		return false
	}
	if !CoversHRService(c.HRService, p.HRService) || !CoversPayrollScope(c.Attribution, p.Attribution) || !CoversPayScope(c.PayScope, p.PayScope, p.Departments, p.Partial) || c.Owner != p.Owner || c.TargetKind != p.TargetKind || c.TargetID != p.TargetID || !domain.ContainsAll(c.Actions, p.Actions) || !domain.ContainsAll(c.Read, p.Read) || !domain.ContainsAll(c.Write, p.Write) {
		return false
	}
	if c.Until != nil && (p.Until == nil || p.Until.After(*c.Until)) {
		return false
	}
	if p.Purpose != "" && !slices.ContainsFunc(c.Actions, func(a string) bool { return strings.HasPrefix(a, p.Purpose+".") }) {
		return false
	}
	return ProxyWithin(c.MaxProxyDays, p.Source, p.From, p.Until)
}
func ProxyWithin(days int, source string, from, until *time.Time) bool {
	if source != "proxy" {
		return true
	}
	return from != nil && until != nil && from.Before(*until) && (days == 0 || until.Sub(*from) <= time.Duration(days)*24*time.Hour)
}

var QueryFields = strings.Fields("name number arrangement basis amount awardHistory")

func QueryPurpose(actions []string) string {
	if len(actions) == 0 {
		return ""
	}
	family, _, _ := strings.Cut(actions[0], ".")
	if family != "directory" && family != "employment" && family != "basepay" {
		return ""
	}
	return family
}
func ValidPublication(role, scope, fields access.Definition) bool {
	if len(role.Actions) == 0 {
		return false
	}
	if slices.ContainsFunc(role.Actions, access.IsBonusApplicationAction) {
		return validBonusApplicationBinding(role.Actions, scope.TargetKind, scope.TargetID, fields.Read, fields.Write)
	}
	if StatutoryScope(scope.TargetKind) || slices.ContainsFunc(role.Actions, IsRegularDuty) || slices.ContainsFunc(fields.Read, statutoryField) || slices.ContainsFunc(fields.Write, statutoryField) {
		return len(role.Actions) == 1 && dutyFor(role.Actions[0]).valid(scope.TargetKind, fields.Read, fields.Write)
	}
	if FirstBusiness(scope.TargetKind, role.Actions) {
		return firstPublication(role.Actions, scope.TargetKind, fields.Read, fields.Write)
	}
	if scope.TargetKind == access.BenefitEnrollmentScope || slices.ContainsFunc(role.Actions, access.IsBenefitEnrollmentAction) {
		return !slices.ContainsFunc(role.Actions, func(action string) bool {
			return !benefitEnrollmentBinding(scope.TargetKind, action, fields.Read, fields.Write)
		})
	}
	if scope.TargetKind == access.PayrollSourceScope || slices.ContainsFunc(role.Actions, access.IsPayrollAccessAction) ||
		slices.Contains(fields.Read, access.EmployerAmountField) || slices.Contains(fields.Write, access.EmployerAmountField) {
		return payrollAccessPublication(role.Actions, scope.TargetKind, fields.Read, fields.Write)
	}
	if access.IsPaySourceKind(scope.TargetKind) || paySourceActions(role.Actions) {
		return validPaySourceRole(role, scope, fields)
	}
	objectDuties := []string{access.HRServiceObjectRegister, access.HRServiceObjectTransfer, access.HRServiceObjectCorrect}
	if slices.ContainsFunc(role.Actions, func(action string) bool { return slices.Contains(objectDuties, action) }) {
		return domain.ContainsAll(objectDuties, role.Actions) &&
			slices.Contains([]string{"enterprise", "person", "employer"}, scope.TargetKind) &&
			slices.Equal(fields.Read, []string{access.HRServiceAssignmentField}) && slices.Equal(fields.Write, fields.Read)
	}
	if scope.TargetKind == access.HRServiceScopeKind || slices.ContainsFunc(role.Actions, func(a string) bool { return strings.HasPrefix(a, "hrservice.") }) {
		if scope.TargetKind != access.HRServiceScopeKind && (!slices.Contains([]string{"enterprise", "person", "employer"}, scope.TargetKind) ||
			slices.ContainsFunc(role.Actions, func(a string) bool { return !ServiceReportOutput(a) })) {
			return false
		}
		return validHRServiceRole(role.Actions, fields.Read, fields.Write)
	}
	if PayDuty(role.Actions) {
		return scope.TargetKind == "enterprise" && domain.ContainsAll(strings.Fields("basepay.first basepay.adjust basepay.correct basepay.withdraw basepay.use"), role.Actions) &&
			domain.ContainsAll([]string{"amount"}, fields.Read) && len(fields.Write) > 0 && domain.ContainsAll(PayWrite, fields.Write)
	}
	if purpose := QueryPurpose(role.Actions); purpose != "" {
		if !slices.Contains([]string{"enterprise", "person", "employer", "department", "assignment_population"}, scope.TargetKind) || len(fields.Write) > 0 {
			return false
		}
		actions := []string{purpose + ".read"}
		required := []string{"amount"}
		switch purpose {
		case "directory":
			if scope.TargetKind != "enterprise" && scope.TargetKind != "person" {
				return false
			}
			required = []string{"name", "number"}
		case "employment":
			actions = append(actions, "employment.directory")
			required = []string{"arrangement", "basis"}
		case "basepay":
			if slices.Contains(role.Actions, "basepay.history") {
				actions = append(actions, "basepay.history")
				required = append(required, "awardHistory")
			}
		}
		return domain.ContainsAll(actions, role.Actions) && domain.ContainsAll(role.Actions, actions) && domain.ContainsAll(required, fields.Read) && domain.ContainsAll(fields.Read, required)
	}
	catalog := ManagementCatalog()
	for _, a := range role.Actions {
		if !slices.ContainsFunc(catalog, func(c access.CatalogAction) bool { return c.Key == a }) {
			return false
		}
		switch {
		case a == access.HRServiceCatalogRead || a == access.HRServiceCatalogMaintain:
			field := []string{access.HRServiceCatalogField}
			if scope.TargetKind != "enterprise" || !slices.Equal(fields.Read, field) {
				return false
			}
			if slices.Contains(role.Actions, access.HRServiceCatalogMaintain) {
				if !slices.Equal(fields.Write, field) {
					return false
				}
			} else if len(fields.Write) != 0 {
				return false
			}
		case a == "worktime.attendance" || a == "worktime.absence":
			if scope.TargetKind != "enterprise" || !slices.Equal(fields.Read, []string{"quantity"}) || len(fields.Write) != 0 {
				return false
			}
		case a == "payroll.seal" || a == "payroll.publish":
			if (scope.TargetKind != "enterprise" && scope.TargetKind != "payroll_attribution") || !slices.Equal(fields.Read, []string{"amount"}) || len(fields.Write) != 0 {
				return false
			}
		case slices.Contains([]string{"tax.assess", "contribution.assess", "payment.reconcile", "cost.post", "raise.allocate", "raise.confirm", "raise.read", "raise.manage", "raise.budget", "bonus.read", "bonus.manage", "bonus.allocate", "bonus.grant", "bonus.budget", "bonus.performance"}, a):
			if scope.TargetKind != "enterprise" || !slices.Equal(fields.Read, []string{"amount"}) || len(fields.Write) != 0 {
				return false
			}
		case strings.HasPrefix(a, "payroll."):
			scopeOK := scope.TargetKind == "payroll_attribution" && (a == "payroll.read" || a == "payroll.run") || scope.TargetKind == "enterprise" || scope.TargetKind == "payroll_member" && slices.Contains([]string{"payroll.read", "payroll.run", "payroll.assign"}, a) || scope.TargetKind == "payroll_group" && (a == "payroll.calendar" || a == "payroll.group")
			if !scopeOK || !domain.ContainsAll([]string{"amount"}, fields.Read) || len(fields.Write) > 0 {
				return false
			}
		case QueryPurpose([]string{a}) != "":
			return false
		case strings.HasPrefix(a, "staffingquota."):
			if scope.TargetKind != "position" || !domain.ContainsAll(QuotaFields, fields.Read) || !domain.ContainsAll(QuotaWrite, fields.Write) {
				return false
			}
		case a == "bu.reference.read":
			if !slices.Contains([]string{"enterprise", "bu"}, scope.TargetKind) || !domain.ContainsAll([]string{"code", "name"}, fields.Read) || len(fields.Write) > 0 {
				return false
			}
		default:
			if !slices.Contains([]string{"enterprise", "bu", "department"}, scope.TargetKind) || !domain.ContainsAll(DepartmentFields, fields.Read) || !domain.ContainsAll(DepartmentWrite, fields.Write) {
				return false
			}
		}
	}
	return true
}
