package postgres

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Compare only complete permissions for an identical target. Two partial
// field or population grants never become one permission in this projection.
type previewRow struct {
	grant  a.ManagedGrant
	scope  a.Definition
	terms  app.PermissionTerms
	label  string
	active bool
	limit  *a.ManagementLimit
}

// Roles may be published for more than one purpose. A personal grant
// retains only its selected purpose, even on an unchanged role version.
func (m *manager) grantActions(g a.ManagedGrant) (actions, names []string) {
	r, _, _ := m.binding(g.Role, g.Scope, g.Fields)
	for i, action := range r.Actions {
		if purposeFor(action) == g.Purpose {
			actions = append(actions, action)
			if i < len(r.ActionNames) {
				names = append(names, r.ActionNames[i])
			}
		}
	}
	return
}

var previewFieldNames = map[string]string{
	"account": "账户", "address": "地址", "amount": "工资金额",
	"arrangement": "任职安排", "audit": "办理来源", "awardHistory": "核定历史",
	"bank": "银行账户", "basis": "任职依据", "birth": "出生日期",
	"code": "编码", "componentId": "基本工资组成", "components": "计划组成项",
	"contributionBasis": "个人参缴资料", "contributionEmployerAmount": "参缴单位承担金额", "contributionSetup": "参缴配置",
	"countryRegionId": "国家/地区引用", "currency": "币种", "date": "日期",
	"deductionAmount": "福利个人扣费金额", "department": "部门", "departmentId": "所属部门",
	"departmentPath": "部门路径", "description": "说明", "document": "主要证件",
	"effectiveDate": "生效日期", "email": "电子邮箱", "employerAmount": "福利单位承担金额",
	"enrollmentAudit": "福利参与经办记录", "enrollmentOption": "福利参与选项", "enrollmentPeriod": "福利参与期间",
	"evidence": "凭证", "form": "金额形式", "frequency": "频率",
	"gradeId": "适用职级", "gradeIds": "允许职级", "guidance": "薪标指导额",
	"health": "健康资料", "identity": "身份资料", "inputAmount": "输入金额",
	"inputOperation": "计薪输入处理指令", "inputRate": "输入单价", "inputTarget": "计薪输入目标",
	"inputUnit": "输入单位", "job": "职务", "jobFamilyId": "所属职务系列",
	"jobFunctionId": "所属职类", "managementBuId": "管理业务单元", "maximum": "薪标上限",
	"minimum": "薪标下限", "missing.document": "缺少证件提示", "missing.expiryDate": "证件有效期提示",
	"missing.inspection": "证件核验提示", "name": "名称", "nameEn": "英文名称",
	"note": "办理说明", "number": "人员编号", "operationReason": "业务原因",
	"operationType": "业务类型", "operator": "经办人", "parentDepartmentId": "上级部门",
	"payrollRule": "计薪规则", "percentage": "比例", "phone": "电话",
	"phoneCode": "国际电话区号", "planId": "薪酬计划", "precision": "小数位数",
	"quantity": "数量", "quota": "编制额度", "rates": "薪标关联",
	"reason": "原因", "rule": "按日用途规则", "scope": "适用范围",
	"serviceAssignment": "服务归属指派与移交", "serviceCatalog": "HR 服务目录资料", "serviceContract": "关系合同资料",
	"serviceCount": "报告汇总", "serviceDetail": "报告名单", "serviceDownload": "报告下载",
	"serviceExport": "报告导出", "serviceOriginal": "报告原件", "servicePublication": "报告快照发布",
	"serviceRelationship": "服务范围的工作关系", "serviceResponsibility": "服务归属资料", "shortName": "简称",
	"sourceAudit": "来源经办记录", "sourceVersion": "来源版本", "state": "国家/地区状态",
	"status": "状态", "subjectType": "主体类型", "taxBasis": "个人扣缴资料",
	"taxOpening": "扣缴期初", "taxSetup": "扣缴配置", "unit": "单位",
	"usageState": "占用状态", "workDates": "实际日期",
}

// A role and its policy can keep the same display names across
// amendments. Distinguish reading and changing a protected value.
func previewFields(fields a.Definition) string {
	display := func(label string, keys []string) string {
		if len(keys) == 0 {
			return ""
		}
		var found []string
		for _, k := range keys {
			if n := previewFieldNames[k]; n != "" {
				found = append(found, n)
			}
		}
		if extra := len(keys) - len(found); extra > 0 {
			found = append(found, fmt.Sprintf("其他 %d 项", extra))
		}
		return " · " + label + strings.Join(found, "、")
	}
	return display("可查阅", fields.Read) + display("可维护", fields.Write)
}

func (m *manager) previewRow(account a.ManagedAccount, g a.ManagedGrant) previewRow {
	_, scope, fields := m.binding(g.Role, g.Scope, g.Fields)
	g.Actions, g.ActionNames = m.grantActions(g)
	actions := strings.Join(g.ActionNames, "、")
	if len(g.Actions) == 0 && g.State == "disabled" {
		actions = "角色不含这项职责"
	} else if g.Denied {
		actions = "明确拒绝" + actions
	}
	sensitive := previewFields(fields)
	terms := m.terms(g, account.Owner)
	terms.Departments = nil
	terms.Actions = g.Actions
	status := map[string]string{"active": "生效", "revoked": "已撤销", "expired": "已到期", "disabled": "配置停用", "future": "待生效"}[g.State]
	if account.State != "active" {
		status = "账号停用"
	}
	return previewRow{grant: g, scope: scope, terms: terms, label: fmt.Sprintf("%s · %s · %s · %s%s", account.Login, m.grantLabel(g), actions, status, sensitive), active: g.State == "active" && account.State == "active"}
}

// A scope version can stand for a compound business object. Compare
// every constituent used by the decision, never a version or label alone.
func sameBusinessScope(x, y previewRow) bool {
	kind := x.terms.TargetKind
	if kind != y.terms.TargetKind {
		return false
	}
	s, t := x.scope, y.scope
	if employmentTriple(kind) {
		return f.ValidID(s.HirePersonID) && f.ValidID(s.HireEmployerID) && f.ValidID(s.HireDepartmentID) &&
			s.HirePersonID == t.HirePersonID && s.HireEmployerID == t.HireEmployerID && s.HireDepartmentID == t.HireDepartmentID
	}
	if x.terms.TargetID != y.terms.TargetID {
		return false
	}
	if app.StatutoryScope(kind) {
		// The adoption day locates the original label. The live grant
		// applies to the authority/account and, when required, one person.
		if !f.ValidID(x.terms.TargetID) || s.StatutoryPersonID != t.StatutoryPersonID {
			return false
		}
		if app.StatutoryPerson(kind) {
			return f.ValidID(string(s.StatutoryPersonID))
		}
		return s.StatutoryPersonID == ""
	}
	return true
}

// Compare the live business selections in both directions. Ordering,
// captions and source revisions on the original grants are for audit.
// Never infer an identical population from today's matching employees.
func sameTarget(x, y previewRow) bool {
	g, h := x.grant, y.grant
	if g.Subject != h.Subject || g.Purpose != h.Purpose || g.BoundTarget != h.BoundTarget ||
		!sameBusinessScope(x, y) {
		return false
	}
	if directedFamily(g.Purpose) {
		if g.Source == "migration" || h.Source == "migration" || g.Source == "development" || h.Source == "development" {
			return false
		}
		if g.BoundTarget == "" && (!selectedAssignments(x) || !selectedAssignments(y)) {
			return false
		}
	}
	return app.CoversPayrollScope(g.Attribution, h.Attribution) && app.CoversPayrollScope(h.Attribution, g.Attribution) &&
		app.CoversHRService(g.HRService, h.HRService) && app.CoversHRService(h.HRService, g.HRService) &&
		app.CoversPayScope(g.PayScope, h.PayScope, nil, false) && app.CoversPayScope(h.PayScope, g.PayScope, nil, false)
}

// Neither department-based reads nor salary maintenance binds a single
// assignment. An empty target alone is never evidence of coverage.
func selectedAssignments(x previewRow) bool {
	s := x.grant.PayScope
	if s == nil || len(s.Departments) == 0 {
		return false
	}
	if x.terms.TargetKind == "assignment_population" {
		return (x.grant.Purpose == "employment" || x.grant.Purpose == "basepay") && s.PlanMode == "none" && len(s.Plans) == 0
	}
	return x.grant.Purpose == "basepay" && app.PayDuty(x.terms.Actions) &&
		(s.PlanMode == "all" && len(s.Plans) == 0 || s.PlanMode == "list" && len(s.Plans) > 0)
}

func coversGrant(x, y previewRow) bool {
	if !x.active || x.grant.Denied || y.grant.Denied || !sameTarget(x, y) {
		return false
	}
	if x.limit != nil || y.limit != nil {
		if x.limit == nil || y.limit == nil {
			return false
		}
		// The administrator must still be able to issue the entire
		// former mandate today, including its role and end date.
		t := x.terms
		ceiling := app.ManagementCeiling{ManagementLimit: *x.limit, RoleDefinition: t.RoleDefinition, TargetKind: t.TargetKind, TargetID: t.TargetID, Actions: t.Actions, Read: t.Read, Write: t.Write}
		return ceiling.Covers(y.terms) && ceiling.AllowsDelegation(y.limit.Rights, y.limit.MaxProxyDays)
	}
	return domain.ContainsAll(x.terms.Actions, y.terms.Actions) && domain.ContainsAll(x.terms.Read, y.terms.Read) && domain.ContainsAll(x.terms.Write, y.terms.Write)
}

// Management ceilings can change even if nobody holds an individual
// grant. Reuse the binding and validity conditions of ceilings at the
// comparison instant. The caller's own delegation is always checked now.
func (m *manager) previewMandates(out map[string]previewRow, subjects []string, at *time.Time) error {
	from := strings.ReplaceAll(mandateFrom, "clock_timestamp()", "$3::timestamptz")
	active := strings.ReplaceAll(activeMandate, "clock_timestamp()", "$3::timestamptz")
	rows, err := m.tx.Query(m.ctx, `SELECT m.id::text,m.principal_id::text,p.login,coalesce(p.management_owner::text,''),p.state,
 m.owner_id::text,m.rights,r.version_id::text,s.version_id::text,f.version_id::text,m.max_proxy_days,m.valid_until,
 access.salary_selection_value(m.instance_id,m.salary_selection_id),access.attribution_selection_value(m.instance_id,m.attribution_selection_id),`+m.serviceOriginalSQL(false)+from+`
 JOIN access.principal p ON (p.instance_id,p.principal_id)=(m.instance_id,m.principal_id)
 WHERE m.instance_id=$1 AND ($2::uuid[] IS NULL OR m.principal_id=ANY($2))`+active, m.instance, subjects, at)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var p a.ManagedAccount
		var l a.ManagementLimit
		if err = rows.Scan(&id, &p.ID, &p.Login, &p.Owner, &p.State, &l.Owner, &l.Rights, &l.Role, &l.Scope, &l.Fields, &l.MaxProxyDays, &l.Until, &l.PayScope, &l.Attribution, &l.HRService); err != nil {
			return err
		}
		m.protectOriginalPath(l.PayScope)
		if !m.ownerScope("delegate", p.Owner) || !m.canDelegate(l, p.Owner) {
			continue
		}
		if at.In(f.Shanghai).Format(time.DateOnly) == m.today {
			m.protectSelection(l.Until)
		}
		g := a.ManagedGrant{ID: id, Subject: p.ID, Role: l.Role, Scope: l.Scope, Fields: l.Fields, Purpose: "mandate", State: "active", Attribution: l.Attribution, HRService: l.HRService, PayScope: l.PayScope, Until: l.Until}
		terms := m.terms(g, l.Owner)
		// "mandate" is the display row kind, not an action family.
		terms.Purpose = ""
		terms.Departments = nil
		role, scope, fields := m.binding(l.Role, l.Scope, l.Fields)
		label := p.Login + " · 管理委派 · " + m.mandateLabel(l) + " · 可委派动作 " + strings.Join(role.ActionNames, "、") + previewFields(fields)
		if p.State != "active" {
			label += " · 账号停用"
		}
		out["mandate/"+id] = previewRow{grant: g, scope: scope, terms: terms, label: label, active: p.State == "active", limit: &l}
	}
	return rows.Err()
}

func (m *manager) previewSnapshot(in a.ManagementCommand, at *time.Time) (map[string]previewRow, error) {
	out := map[string]previewRow{}
	var subjects []string
	if areaFor(in.Operation) == "grants" {
		if !f.ValidID(in.Subject) {
			return nil, managementDenied()
		}
		subjects = []string{in.Subject}
	} else if !m.root && !strings.HasPrefix(in.Operation, "role.") && in.Operation != "version.disable" {
		return out, nil
	}
	// Resolve only holders of the affected role. Include their other roles
	// for the complete-cover check, without reading unrelated accounts.
	if in.Version != nil && strings.HasPrefix(in.Operation, "role.") {
		if in.Version.DefinitionID == "" {
			return out, nil
		}
		rows, err := m.tx.Query(m.ctx, `SELECT DISTINCT a.principal_id::text
 FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 JOIN access.policy_version v ON (v.instance_id,v.kind,v.version_id)=(a.instance_id,'role',b.role_id)
 WHERE a.instance_id=$1 AND v.definition_id=$2 AND b.operation<>'revoke'
 UNION SELECT m.principal_id::text FROM access.management_mandate m
 JOIN access.policy_version v ON (v.instance_id,v.kind,v.version_id)=(m.instance_id,'role',m.role_id)
 WHERE m.instance_id=$1 AND v.definition_id=$2 AND m.revoked_at IS NULL
 ORDER BY 1`, m.instance, in.Version.DefinitionID)
		if err != nil {
			return nil, err
		}
		subjects, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		if len(subjects) == 0 {
			return out, nil
		}

	}
	if !strings.HasPrefix(in.Operation, "grant.") {
		if err := m.previewMandates(out, subjects, at); err != nil {
			return nil, err
		}
		if strings.HasPrefix(in.Operation, "mandate.") {
			return out, nil
		}
	}
	grants, err := m.grantRowsAt(subjects, "", "", at)
	if err != nil {
		return nil, err
	}
	accounts := map[string]a.ManagedAccount{}
	if len(grants) > 0 {
		rows, err := m.tx.Query(m.ctx, accountsSQL+"AND ($2::uuid[] IS NULL OR p.principal_id=ANY($2))", m.instance, subjects)
		if err != nil {
			return nil, err
		}
		entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (a.ManagedAccount, error) { return accountScan(r) })
		if err != nil {
			return nil, err
		}
		for _, v := range entries {
			accounts[v.ID] = v
		}
	}
	for _, g := range grants {
		account, ok := accounts[g.Subject]
		if !ok {
			return nil, managementDenied()
		}
		if !m.ownerScope("assign", account.Owner) || !m.allowedTerm("assign", m.terms(g, account.Owner)) {
			continue
		}
		if at.In(f.Shanghai).Format(time.DateOnly) == m.today {
			m.protectGrantState(g)
		}
		if err = m.describeQueryTarget(&g); err != nil {
			return nil, err
		}
		out[g.ID] = m.previewRow(account, g)
	}
	return out, nil
}
func (m *manager) previewChanges(before, after map[string]previewRow) a.ManagementPreview {
	v := a.ManagementPreview{Changes: []string{}}
	if !m.root {
		v.Notes = append(v.Notes, "仅列本次获准管理的分工。账号整体权限须由安全管理员核对。")
	}
	keys := slices.Collect(maps.Keys(before))
	for k := range after {
		if _, ok := before[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		x, existed := before[k]
		y, exists := after[k]
		if existed && exists && x.grant.Role == y.grant.Role && x.grant.Scope == y.grant.Scope && x.grant.Fields == y.grant.Fields && x.grant.Revision == y.grant.Revision && x.grant.State == y.grant.State {
			continue
		}
		if existed {
			title := "变更前  "
			if x.active && (!exists || !y.active) {
				title = "不再生效的分工  "
			}
			v.Changes = append(v.Changes, title+x.label)
		}
		if exists {
			title := "变更后  "
			if y.active && (!existed || !x.active) {
				title = "新增生效的分工  "
			}
			v.Changes = append(v.Changes, title+y.label)
		}
		if !m.root {
			continue
		}
		ref := y
		if existed && x.active {
			ref = x
		}
		if !ref.active || ref.grant.Denied {
			continue
		}
		covered := false
		for key, other := range after {
			if key == k || !coversGrant(other, ref) {
				continue
			}
			covered = true
			v.Changes = append(v.Changes, "相同范围和字段仍有另一份有效许可。办理时还须核对拒绝规定和业务条件。")
			break
		}
		if existed && x.active && !x.grant.Denied && !covered && (!exists || !coversGrant(y, x)) {
			v.Changes = append(v.Changes, "未找到可完整接替原分工的同范围许可。其他范围的授权须按具体业务核对。")
		}
	}
	if len(v.Changes) == 0 && !m.root {
		v.Notes = append(v.Notes, "在可管理的范围内没有可确认的分工变化。")
	} else if len(v.Changes) == 0 {
		v.Notes = append(v.Notes, "当前可见的授予和管理委派没有变化。后续生效的角色按办理日期重新核对。")
	}
	v.Notes = append(v.Notes, "预览未保存。提交时重新核对权限、范围和有效期。")
	return v
}

func (m *manager) diagnose(account a.ManagedAccount, g *a.ManagedGrant) error {
	if g.State == "expired" && g.Source == "proxy" {
		g.Diagnosis = append(g.Diagnosis, "代理期限已过。仍需代理时，应重新限定期限。")
	}
	if g.State == "disabled" {
		if len(g.Actions) == 0 {
			g.Diagnosis = append(g.Diagnosis, "适用的角色不含这项职责，原授予不能用于办理。")
		} else {
			g.Diagnosis = append(g.Diagnosis, "请检查角色生效日、停用记录和字段策略。")
		}
	}
	if !m.root {
		g.Diagnosis = append(g.Diagnosis, "仅显示获管分工。本页不判断该账号的整体权限。")
		return nil
	}
	if account.State != "active" {
		return nil
	}
	all, err := m.grants(account.ID, "", "")
	if err != nil {
		return err
	}
	x := m.previewRow(account, *g)
	if x.active {
		duplicate, conflict := false, false
		for _, other := range all {
			if g.ID == other.ID || other.State != "active" {
				continue
			}
			y := m.previewRow(account, other)
			if !sameTarget(x, y) {
				continue
			}
			if !conflict && g.Denied != other.Denied && slices.ContainsFunc(x.terms.Actions, func(action string) bool { return slices.Contains(y.terms.Actions, action) }) {
				g.Diagnosis = append(g.Diagnosis, "同一对象存在许可和拒绝。重合字段以拒绝为准。")
				conflict = true
				continue
			}
			if !duplicate && coversGrant(y, x) {
				note := "同一范围和字段另有完整许可，请核对是否重复授予。"
				if other.Source != g.Source {
					note = "本职和代理可能重叠，可按实际分工保留各自期限。"
				}
				g.Diagnosis = append(g.Diagnosis, note)
				duplicate = true
			}
		}
	}
	if !directedFamily(g.Purpose) || g.BoundTarget == "" {
		switch g.Purpose {
		case "payroll":
			g.Diagnosis = append(g.Diagnosis, "核对工资查阅时需确认支付主体、工资定义、薪资组、所属月的全部任职及归组分摊。累计和分项还须分别核对累计查阅和相关来源权限。")
		case "tax":
			g.Diagnosis = append(g.Diagnosis, "请按扣缴主体、个人和所得月份核对税账、扣缴登记及有关原件。工资查阅权限不能代替税务资料查阅权限。")
		case "contribution":
			g.Diagnosis = append(g.Diagnosis, "请按经办账户、人员、参缴月和任职核对登记、缴费义务和凭据。查阅个人缴费依据和单位承担金额需要各自相应的字段权限。")
		case "basepay":
			g.Diagnosis = append(g.Diagnosis, "人群范围不代表具体任职已获权。请在实际查阅权限中单独核对该岗的基本工资。")
		}
		g.Diagnosis = append(g.Diagnosis, "清单反映角色配置和生效状态。尚未指定完整业务事实，无法确认具体办理结果。")
		return nil
	}
	return m.diagnoseTarget(account, g)
}

// Resolve the original target from the owning domain, never from a scope
// supplied by the browser. This projection has no session or business port.
func (m *manager) diagnoseTarget(account a.ManagedAccount, g *a.ManagedGrant) error {
	target, err := m.queryCandidate(*g, true)
	if err != nil {
		return err
	}
	if target == nil {
		g.Diagnosis = append(g.Diagnosis, "原对象不在当前范围内或缺少有效业务资料，无法确认。")
		return nil
	}
	for _, purpose := range inquiryKinds(g.Purpose) {
		result, err := m.targetDecision(account, purpose, *target)
		if err != nil {
			return err
		}
		g.Diagnosis = append(g.Diagnosis, result.message)
	}
	return nil
}

// A change to employment visibility can affect both ordinary pay
// inquiries. Never infer rights to another job of the same person.
func inquiryKinds(purpose string) []string {
	switch purpose {
	case "basepay":
		return []string{"basepay", "basepay-history"}
	case "employment":
		return []string{"employment", "basepay", "basepay-history"}
	case "directory":
		return []string{"directory"}
	}
	return nil
}
func inquiryActions(purpose string) []string {
	switch purpose {
	case "directory":
		return []string{"directory.read"}
	case "employment":
		return []string{"employment.read"}
	case "basepay":
		return []string{"employment.read", "basepay.read"}
	case "basepay-history":
		return []string{"employment.read", "basepay.read", "basepay.history"}
	}
	return nil
}

type targetResult struct {
	known, allowed bool
	message        string
}

// A management inquiry reads the target principal's actual publications.
// It never authenticates as that principal or writes to their session.
func (m *manager) targetDecision(account a.ManagedAccount, purpose string, target a.QueryCandidate) (out targetResult, err error) {
	if !m.root || len(inquiryActions(purpose)) == 0 {
		return out, managementDenied()
	}
	label := map[string]string{"directory": "查阅姓名和人员编号", "employment": "查阅指定任职", "basepay": "查阅该岗基本工资金额", "basepay-history": "查阅该岗基本工资历史"}[purpose]
	if account.State != "active" {
		return targetResult{true, false, label + " · 账号已停用，不能办理。"}, nil
	}
	_, err = generated.New(m.tx).LockPolicyShared(m.ctx, generated.LockPolicySharedParams{InstanceID: m.instance, PrincipalID: account.ID})
	if err != nil {
		return out, err
	}
	probe := &guard{tx: m.tx, requestContext: m.ctx, store: m.store, p: a.Principal{InstanceID: m.instance, ID: account.ID}}
	rules, err := probe.queryRules(m.ctx)
	if err != nil {
		return out, err
	}
	if err = m.tx.QueryRow(m.ctx, "select clock_timestamp()").Scan(&probe.now); err != nil {
		return out, err
	}
	if probe.now.In(f.Shanghai).Format(time.DateOnly) != m.today {
		return out, changedManagement()
	}
	actions := inquiryActions(purpose)
	local := probe.now.In(f.Shanghai)
	midnight := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, f.Shanghai)
	if m.authorityUntil.IsZero() || midnight.Before(m.authorityUntil) {
		m.authorityUntil = midnight
	}
	// Reconcile each dependency, even on a denial, before explaining
	// the first missing permission. No session is opened for this account.
	checked := ""
	for _, action := range actions {
		family := purposeFor(action)
		if family == checked {
			continue
		}
		if err = probe.checkSourceWindows(m.ctx, rules, family); err != nil {
			if err == incompleteSources {
				out.message = label + " · 授权依据不完整，无法确认查阅权限。"
				return out, nil
			}
			return out, err
		}
		checked = family
	}
	action := actions[0]
	allowed := false
	var matched []queryRule
	if purpose == "directory" {
		live := a.PersonAccess{At: probe.now, Grants: directoryGrants(rules, probe.now)}
		allowed = live.Allows("read", target.ID, "name", "number")
		for _, r := range rules {
			if r.action == action && r.source == "" && r.item == "" && r.matches(a.QueryTerm{Person: target.ID}, false) {
				matched = append(matched, r)
			}
		}
	} else {
		term := a.QueryTerm{Assignment: target.ID, Person: target.Person, Employer: target.Employer, Department: target.Department, CurrentDepartment: target.Department, CurrentGrade: target.CurrentGrade, CurrentDay: m.today, DepartmentIsCurrent: true}
		if term.Person == "" || target.MissingPlacement || term.Employer == "" {
			out.message = label + " · 当前任职资料不完整，无法确认。"
			return out, nil
		}
		set, e := m.store.employmentRules(m.ctx, probe, rules, "read", term, false, "arrangement", "basis")
		if e != nil {
			return out, e
		}
		matched = set.today
		allowed = set.authorize(probe, employmentAllowed)
		if !allowed {
			// The actual reader drops incomplete field grants before doing a
			// scope check. Inspect these only to explain a negative decision.
			var partial []queryRule
			for _, r := range rules {
				if r.action == action && !r.deny && r.matchesAssignment(term, false) && !domain.ContainsAll(r.fields, []string{"arrangement", "basis"}) {
					partial = append(partial, r)
				}
			}
			fields, err := m.store.directedRules(m.ctx, probe, partial, term, false, false)
			if err != nil {
				return out, err
			}
			matched = append(matched, fields.today...)
		}
		if allowed && len(actions) > 1 {
			term.DepartmentIsCurrent = false
			set, e = m.store.salaryRules(m.ctx, probe, rules, term)
			if e != nil {
				return out, e
			}
			matched = set.today
			for _, needed := range actions[1:] {
				action = needed
				allowed = set.salaryDecision(probe, salaryUse{action: strings.TrimPrefix(action, "basepay.")})
				if !allowed {
					break
				}
			}
		}
	}
	// Retain permissions, not individual grants. A seamless replacement
	// or another assignment expiring does not invalidate this decision.
	if purpose == "directory" && allowed {
		check := func(at time.Time) bool {
			live := a.PersonAccess{At: at, Grants: directoryGrants(matched, at)}
			return live.Allows("read", target.ID, "name", "number")
		}
		probe.queryChecks = append(probe.queryChecks, domain.RetainUse(probe.now, ruleChanges(matched, probe.now), check))
	}
	if !allowed {
		// Do not serve a stale explanation if its matched predicates change.
		for _, r := range matched {
			if r.action != action {
				continue
			}
			for _, at := range []*time.Time{r.from, r.until} {
				if at != nil && at.After(probe.now) && at.Before(m.authorityUntil) {
					m.authorityUntil = *at
				}
			}
		}
	}
	m.inquiryChecks = append(m.inquiryChecks, probe.queryChecks...)
	if err = probe.ValidateUse(); err != nil {
		return out, err
	}
	reason := inquiryReason(allowed, action, matched, probe.now)
	// A past proxy can explain a missing permission only for its own
	// bound target. It never contributes to the live decision.
	if !allowed && reason == "缺少相应的有效业务职责" {
		// A live responsibility directed at this assignment, or a
		// population assignment, may be outside its current department/grade.
		// Unrelated directed grants and denies give no explanation here.
		if purpose != "directory" {
			for _, r := range rules {
				if r.action != action || r.deny || r.assignment != target.ID && (r.assignment != "" || r.scope != "assignment_population" || r.payScope == nil) {
					continue
				}
				if r.live(probe.now) {
					reason = "职责范围未覆盖该岗当前的单位、部门或职级"
					if r.until != nil && r.until.Before(m.authorityUntil) {
						m.authorityUntil = *r.until
					}
				}
			}
		}
		history, e := m.grants(account.ID, "", "")
		if e != nil {
			return out, e
		}
		notes := []string{}
		for _, prior := range history {
			if prior.Denied || prior.BoundTarget != target.ID || prior.Purpose != purposeFor(action) {
				continue
			}
			actions, _ := m.grantActions(prior)
			if !slices.Contains(actions, action) {
				continue
			}
			msg := map[string]string{"future": "授权尚未生效", "expired": "授权已到期", "disabled": "角色或策略已失效", "revoked": "授权已撤销"}[prior.State]
			if prior.Source == "proxy" {
				if prior.State == "revoked" {
					msg = "代理已撤回"
				}
				if prior.State == "expired" {
					msg = "代理已到期"
				}
			}
			if msg != "" && !slices.Contains(notes, msg) {
				notes = append(notes, msg)
			}
			if prior.State == "future" && prior.From != nil && (m.authorityUntil.IsZero() || prior.From.Before(m.authorityUntil)) {
				m.authorityUntil = *prior.From
			}
		}
		if len(notes) > 0 {
			reason += "，" + strings.Join(notes, "、")
		}
	}

	note := "仅核当前授权，查阅时还须满足资料用途和保存期限。"
	if len(actions) > 1 {
		if !allowed {
			reason = map[string]string{"employment.read": "任职查阅未通过", "basepay.read": "基本工资金额查阅未通过", "basepay.history": "基本工资历史查阅未通过"}[action] + "，" + reason
		}
		note = "仅核此任职的普通查阅权限，未查询金额、历史记录或人力资源服务委派。"
	}
	out = targetResult{true, allowed, label + " · " + reason + "。" + note}
	return out, nil
}

// A security administrator can investigate a missing grant without issuing
// one first. The client supplies an identity only. M01 and M04 supply facts.
func (m *manager) inquire(q a.ManagementQuery, account a.ManagedAccount, v *a.ManagementView) error {
	if !m.root || q.Page < 0 || q.Page > 100000 || q.Choices || q.Filters {
		return managementDenied()
	}
	purpose := q.Source
	if purpose == "" {
		purpose = "employment"
	}
	if len(inquiryActions(purpose)) == 0 {
		return managementDenied()
	}
	v.Targets = nil
	v.Versions = nil
	enterprise, err := m.store.EnterpriseID(m.ctx)
	if err != nil {
		return err
	}
	scope := a.Definition{TargetKind: "enterprise", TargetID: enterprise}
	if q.Record != "" {
		if !f.ValidID(q.Record) {
			return managementDenied()
		}
		rows, _, err := m.candidates(purpose, scope, "", q.Record, 1, true)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return changedManagement()
		}
		decision, err := m.targetDecision(account, purpose, rows[0])
		if err != nil {
			return err
		}
		v.Inquiry = rows
		v.Total = 1
		v.Diagnosis = decision.message
		return nil
	}
	if strings.TrimSpace(q.Search) == "" {
		return nil
	}
	rows, total, err := m.candidates(purpose, scope, strings.TrimSpace(q.Search), "", q.Page+1, false)
	if err != nil {
		return err
	}
	v.Inquiry, v.Total, v.Page = rows, total, q.Page
	return nil
}

// Compare the same locked subject, action and target on both sides of a
// preview. Scheduled changes without future facts remain explicitly unconfirmed.
type targetComparison struct {
	account a.ManagedAccount
	purpose string
	target  a.QueryCandidate
	before  targetResult
}

func (m *manager) previewTargets(in a.ManagementCommand, before map[string]previewRow, at *time.Time) ([]targetComparison, error) {
	if !m.root || at.In(f.Shanghai).Format(time.DateOnly) != m.today {
		return nil, nil
	}
	var targets []a.ManagedGrant
	switch in.Operation {
	case "grant.issue":
		if !f.ValidID(in.QueryTarget) || in.From != nil && in.From.After(*at) {
			return nil, nil
		}
		r, ok := m.roleAt(in.Role, m.today)
		if !ok {
			return nil, nil
		}
		targets = append(targets, a.ManagedGrant{Subject: in.Subject, BoundTarget: in.QueryTarget, Scope: r.Scope, Purpose: app.QueryPurpose(r.Actions)})
	case "grant.revoke":
		if x, ok := before[in.ID]; ok {
			targets = append(targets, x.grant)
		}
	case "version.disable":
		if in.Version == nil || !f.ValidID(in.ID) {
			return nil, nil
		}
		// Snapshot grants carry the binding effective on the preview day,
		// including a scope selected for just one grant.
		for _, id := range slices.Sorted(maps.Keys(before)) {
			row := before[id]
			if row.active && usesPolicy(in.Version.Kind, in.ID, row.grant.Scope, row.grant.Fields) {
				targets = append(targets, row.grant)
			}
		}
	default:
		if in.Version == nil || !strings.HasPrefix(in.Operation, "role.") {
			return nil, nil
		}
		for _, id := range slices.Sorted(maps.Keys(before)) {
			g := before[id].grant
			if m.versions[definitionKey{"role", g.Role}].DefinitionID == in.Version.DefinitionID && g.State != "revoked" {
				targets = append(targets, g)
			}
		}
	}
	seen := map[[3]string]bool{}
	var checks []targetComparison
	for _, g := range targets {
		if g.BoundTarget == "" || !directedFamily(g.Purpose) {
			continue
		}
		account, err := m.account(g.Subject)
		if err != nil {
			return nil, err
		}
		target, err := m.queryCandidate(g, true)
		if err != nil {
			return nil, err
		}
		if target == nil {
			continue
		}
		for _, purpose := range inquiryKinds(g.Purpose) {
			key := [3]string{g.Subject, purpose, g.BoundTarget}
			if seen[key] {
				continue
			}
			seen[key] = true
			previous, err := m.targetDecision(account, purpose, *target)
			if err != nil {
				return nil, err
			}
			checks = append(checks, targetComparison{account, purpose, *target, previous})
		}
	}
	return checks, nil
}
func (m *manager) compareTargets(v *a.ManagementPreview, checks []targetComparison) error {
	if !m.root {
		return nil
	}
	if len(checks) == 0 {
		v.Notes = append(v.Notes, "仅比较分工。缺少可核对的具体对象或生效日业务资料，实际能否办理尚未确认。")
	}
	for _, item := range checks {
		after, err := m.targetDecision(item.account, item.purpose, item.target)
		if err != nil {
			return err
		}
		label := "资料不足，尚未确认"
		if item.before.known && after.known {
			switch {
			case item.before.allowed && after.allowed:
				label = "仍可查阅"
			case item.before.allowed:
				label = "失去查阅权限"
			case after.allowed:
				label = "新增查阅权限"
			default:
				label = "仍不能查阅"
			}
		}
		v.Changes = append(v.Changes, item.account.Login+" · "+queryLabel(item.target)+" · "+label+"。变更前"+item.before.message+"变更后"+after.message)
	}
	return nil
}

func usesPolicy(kind, id, scope, fields string) bool {
	return kind == "fields" && fields == id || kind == "scope" && scope == id
}

// Both the removed and the proposed start can change a live interval.
// A correction must not conceal reinstatement between two inactive dates.
func (m *manager) previewDays(in a.ManagementCommand) []string {
	d := in.Version
	// A policy can be unused today yet be selected by an already scheduled
	// role. Compare only dates on which its binding starts. As with the
	// impact token, do not expose unrelated or hidden schedules.
	if d != nil && in.Operation == "version.disable" && in.ID != "" {
		days := []string{m.today}
		for _, schedule := range m.schedules {
			for _, role := range schedule {
				if role.EffectiveOn > m.today && !role.Inactive &&
					usesPolicy(d.Kind, in.ID, role.Scope, role.Fields) {
					days = append(days, role.EffectiveOn)
				}
			}
		}
		slices.Sort(days)
		return slices.Compact(days)
	}
	if d == nil || !strings.HasPrefix(in.Operation, "role.") || !f.ValidDate(d.EffectiveOn) {
		return []string{m.today}
	}
	days := []string{max(m.today, d.EffectiveOn)}
	if d.RecordID != "" {
		for _, old := range m.schedules[d.DefinitionID] {
			if old.RecordID != d.RecordID {
				continue
			}
			day := max(m.today, old.EffectiveOn)
			if in.Operation == "role.delete" {
				return []string{day}
			}
			if day != days[0] {
				days = append(days, day)
			}
			break
		}
	}
	slices.Sort(days)
	return days
}

func inquiryReason(allowed bool, action string, matched []queryRule, at time.Time) string {
	reason := "已取得此项查阅权限"
	if !allowed {
		reason = "缺少相应的有效业务职责"
		for _, r := range matched {
			if r.action != action || !r.live(at) {
				continue
			}
			if r.deny {
				reason = "存在明确的拒绝规定"
				break
			}
			reason = "没有一份许可覆盖全部必要字段"
		}
	}
	return reason
}
