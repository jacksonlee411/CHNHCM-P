package postgres

import (
	"context"
	"slices"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Take this lock before subject locks. Existing business transactions finish on
// their original configuration; transactions starting after a correction read it afresh.
func lockRoleSchedule(ctx context.Context, tx pgx.Tx, instance string, write bool) error {
	query := "SELECT pg_advisory_xact_lock_shared(914033,hashtext($1))"
	if write {
		query = "SELECT pg_advisory_xact_lock(914033,hashtext($1))"
	}
	_, err := tx.Exec(ctx, query, instance)
	return err
}

func (m *manager) loadRoleDates() error {
	if err := m.tx.QueryRow(m.ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&m.today); err != nil {
		return err
	}
	rows, err := m.tx.Query(m.ctx, `SELECT i.role_id::text,coalesce(r.record_id::text,''),coalesce(r.effective_on::text,''),coalesce(r.config_id::text,''),coalesce(r.inactive,false)
 FROM access.role_identity i LEFT JOIN access.role_record r USING(instance_id,role_id)
 WHERE i.instance_id=$1 ORDER BY i.role_id,r.effective_on`, m.instance)
	if err != nil {
		return err
	}
	defer rows.Close()
	m.schedules = map[string][]access.Definition{}
	m.roleHeads = map[string]int64{}
	for _, d := range m.versions {
		if d.Kind == "role" {
			m.roleHeads[d.DefinitionID] = max(m.roleHeads[d.DefinitionID], d.Number)
		}
	}
	for rows.Next() {
		var role, record, day, config string
		var inactive bool
		if err := rows.Scan(&role, &record, &day, &config, &inactive); err != nil {
			return err
		}
		dates := m.schedules[role]
		if config != "" {
			key := definitionKey{"role", config}
			d := m.versions[key]
			d.RecordID = record
			d.EffectiveOn = day
			d.Inactive = inactive
			m.versions[key] = d
			dates = append(dates, d)
		}
		m.schedules[role] = dates
	}
	return rows.Err()
}

func (m *manager) roleAt(role, day string) (access.Definition, bool) {
	dates := m.schedules[role]
	for i := len(dates) - 1; i >= 0; i-- {
		if dates[i].EffectiveOn <= day {
			return dates[i], true
		}
	}
	return access.Definition{}, false
}

func (m *manager) roleRepresentative(role string) access.Definition {
	if d, ok := m.roleAt(role, m.today); ok {
		return d
	}
	if dates := m.schedules[role]; len(dates) > 0 {
		return dates[0]
	}
	d := m.versions[definitionKey{"role", role}]
	d.Disabled = true
	return d
}

func (m *manager) pinnedSourceRole(d access.Definition) bool {
	kind := m.versions[definitionKey{"scope", d.Scope}].TargetKind
	return slices.ContainsFunc(d.Actions, access.IsBonusApplicationAction) || app.StatutoryScope(kind) || slices.ContainsFunc(d.Actions, app.IsRegularDuty) || kind == "instance" || employmentTriple(kind) || slices.Contains(d.Actions, access.RegisterPerson) ||
		slices.Contains(d.Actions, access.CheckHireIdentity) || access.IsFixedSourceScope(kind) || app.EnterpriseBenefitCost(kind, d.Actions)
}

// Input identifies the role. The personal issue receipt keeps the exact source;
// the runtime subsequently resolves all still-effective grants by role identity.
func (m *manager) issueRole(right, owner, role, scope, fields, config string) (access.Definition, error) {
	// Check the subject owner's ceiling before returning information about the schedule.
	if !m.root && !m.definitionVisibleForOwner(m.roleRepresentative(role), right, owner) {
		return access.Definition{}, managementDenied()
	}
	d, ok := m.roleAt(role, m.today)
	if !ok || d.Disabled || d.Inactive {
		original := m.versions[definitionKey{"role", config}]
		if original.DefinitionID == role && m.pinnedSourceRole(original) {
			return d, changedManagement()
		}
		return d, invalidManagement("该角色今天没有可授予的配置")
	}
	if m.pinnedSourceRole(d) && config == "" {
		return d, changedManagement()
	}
	if (config != "" && config != d.ID) || (scope != "" && scope != d.Scope) || (fields != "" && fields != d.Fields) {
		return d, changedManagement()
	}
	return d, nil
}

// Role records change at Shanghai midnight. The last covered day of an
// exclusive grant expiry at midnight belongs to the preceding role record.
func (m *manager) rolePeriodOverlaps(start, end string, from, until *time.Time) bool {
	first := max(m.today, m.payrollDay(from))
	if end != "" && end <= first {
		return false
	}
	return until == nil || until.Add(-time.Nanosecond).In(foundation.Shanghai).Format(time.DateOnly) >= start
}

func (m *manager) checkRoleHolders(d access.Definition, start, end string) error {
	rows, err := m.tx.Query(m.ctx, `SELECT a.principal_id::text,coalesce(p.management_owner::text,''),b.scope_id::text,a.purpose,a.source,a.valid_from,a.valid_until,false,b.scope_id<>pub.scope_id,access.salary_selection_value(t.instance_id,t.salary_selection_id),access.attribution_selection_value(a.instance_id,a.attribution_selection_id),`+m.serviceOriginalSQL(true)+`,origin.actions
 FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 LEFT JOIN access.query_target t USING(instance_id,grant_id)
 JOIN access.principal p USING(instance_id,principal_id)
 JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(a.instance_id,'role',b.role_id)
 JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(a.instance_id,'role',b.role_id)
 WHERE a.instance_id=$1 AND origin.definition_id=$2 AND b.operation<>'revoke' AND (a.valid_until IS NULL OR a.valid_until>clock_timestamp())
 UNION ALL SELECT m.principal_id::text,m.owner_id::text,m.scope_id::text,'','',NULL,m.valid_until,true,m.scope_id<>pub.scope_id,access.salary_selection_value(m.instance_id,m.salary_selection_id),access.attribution_selection_value(m.instance_id,m.attribution_selection_id),`+m.serviceOriginalSQL(false)+`,origin.actions
 FROM access.management_mandate m JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(m.instance_id,'role',m.role_id)
 JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(m.instance_id,'role',m.role_id)
 WHERE m.instance_id=$1 AND origin.definition_id=$2 AND m.revoked_at IS NULL AND (m.valid_until IS NULL OR m.valid_until>clock_timestamp())`, m.instance, d.DefinitionID)
	if err != nil {
		return err
	}
	defer rows.Close()
	field := m.versions[definitionKey{"fields", d.Fields}]
	intended := m.versions[definitionKey{"scope", d.Scope}]
	for rows.Next() {
		var subject, owner, scope, purpose, source string
		var from, until *time.Time
		var mandate, personalScope bool
		var issuedActions []string
		var hrService *access.HRServiceSelection
		var attribution *access.PayrollScope
		var payScope *access.PayScope
		if err := rows.Scan(&subject, &owner, &scope, &purpose, &source, &from, &until, &mandate, &personalScope, &payScope, &attribution, &hrService, &issuedActions); err != nil {
			return err
		}
		if !m.rolePeriodOverlaps(start, end, from, until) {
			continue
		}
		s := m.versions[definitionKey{"scope", scope}]
		if mandate && app.RootBusiness(intended, d, field) {
			return managementDenied()
		}
		if !sameSourceDuty(intended, s, d.Actions, issuedActions) {
			if intended.TargetKind == access.BenefitEnrollmentScope || s.TargetKind == access.BenefitEnrollmentScope {
				return invalidManagement("已有授予或委派指向不同福利参与人员，请另建角色")
			}
			if app.EnterpriseBenefitCost(intended.TargetKind, d.Actions) || app.EnterpriseBenefitCost(s.TargetKind, issuedActions) {
				return invalidManagement("已有授予或委派使用不同的企业福利费用范围，请另建角色")
			}
			if intended.TargetKind == access.PayrollSourceScope || s.TargetKind == access.PayrollSourceScope {
				return invalidManagement("已有授予或委派指向不同来源任职，请另建角色")
			}
			return invalidManagement("已有授予或委派指向另一制度原件，请另建角色")
		}
		if (intended.TargetKind == access.HRServiceScopeKind) != (hrService != nil) {
			return invalidManagement("已有分配使用不同的 HR 服务范围，请另建角色")
		}
		if (intended.TargetKind == "payroll_attribution") != (attribution != nil) {
			return invalidManagement("已有分配使用不同的计薪范围，请另建角色")
		}
		population := intended.TargetKind == "assignment_population"
		if (payScope != nil) != (app.PayDuty(d.Actions) || population) || population != (payScope != nil && payScope.PlanMode == "none") {
			return invalidManagement("已有分配使用不同的范围方式，请另建角色")
		}
		terms := app.PermissionTerms{RoleDefinition: d.DefinitionID, Attribution: attribution, HRService: hrService, PayScope: payScope, Departments: m.payDepartments, Owner: owner, Actions: d.Actions, Read: field.Read, Write: field.Write, TargetKind: intended.TargetKind, TargetID: intended.TargetID, Purpose: purpose, Source: source, From: from, Until: until}
		right := "assign"
		if mandate {
			right = "delegate"
		}
		if !m.root && (subject == m.actor || subject == m.protected || !m.ownerScope(right, owner) || !m.allowedTerm(right, terms)) {
			return managementDenied()
		}
		if (personalScope || directedFamily(purpose)) && (intended.TargetKind != s.TargetKind || intended.TargetID != s.TargetID) {
			return invalidManagement("该调整与已有授予的责任范围不一致")
		}
	}
	return rows.Err()
}

func firstHireDuty(d access.Definition) bool {
	return slices.ContainsFunc(d.Actions, func(action string) bool {
		switch action {
		case access.RegisterPerson, access.CheckHireIdentity, access.DirectHire, access.DirectHireHistory:
			return true
		}
		return false
	})
}

func (m *manager) saveRoleRecord(in access.ManagementCommand, d access.Definition) (string, error) {
	op := in.Operation
	if op != "role.add" && op != "role.correct" && op != "role.delete" {
		return "", invalidManagement("未知角色操作")
	}
	if d.Kind != "role" {
		return "", invalidManagement("请选择角色")
	}
	if !foundation.ValidDate(d.EffectiveOn) {
		return "", invalidManagement("请填写有效的生效日期")
	}
	record := d.RecordID
	dates := m.schedules[d.DefinitionID]
	if d.DefinitionID != "" {
		old := m.roleRepresentative(d.DefinitionID)
		if !m.definitionVisible(old, "role") {
			return "", managementDenied()
		}
		// Pin the duty across gaps, including after the last revocation. All
		// dated records remain attached to the same business role identity.
		if op != "role.delete" {
			next := m.versions[definitionKey{"scope", d.Scope}]
			for _, prior := range dates {
				source := m.versions[definitionKey{"scope", prior.Scope}]
				if slices.ContainsFunc(prior.Actions, access.IsBonusApplicationAction) || slices.ContainsFunc(d.Actions, access.IsBonusApplicationAction) {
					if !m.definitionVisible(next, "role") || !m.definitionVisible(source, "role") {
						return "", managementDenied()
					}
					if !sameSourceDuty(source, next, prior.Actions, d.Actions) {
						return "", invalidManagement("奖金撤改申请的职责或企业有变化，请另建角色")
					}
				}
				if source.TargetKind == access.AdditionalJobScope || next.TargetKind == access.AdditionalJobScope {
					if !m.definitionVisible(next, "role") || !m.definitionVisible(source, "role") {
						return "", managementDenied()
					}
					if !sameSourceDuty(source, next, prior.Actions, d.Actions) {
						return "", invalidManagement("兼岗职责和人员、单位、部门不可变更，请另建角色")
					}
				}
				if app.StatutoryScope(source.TargetKind) || app.StatutoryScope(next.TargetKind) || slices.ContainsFunc(prior.Actions, app.IsRegularDuty) || slices.ContainsFunc(d.Actions, app.IsRegularDuty) {
					if !m.definitionVisible(next, "role") || !m.definitionVisible(source, "role") {
						return "", managementDenied()
					}
					if !sameSourceDuty(source, next, prior.Actions, d.Actions) {
						return "", invalidManagement("扣缴、参缴和按组工资职责不可改作其他动作或范围，请另建角色")
					}
				}
			}
		}
		// A role identity cannot be repurposed even between assignments.
		if op != "role.delete" && (firstHireDuty(d) || firstHireDuty(old)) {
			source := m.versions[definitionKey{"scope", old.Scope}]
			next := m.versions[definitionKey{"scope", d.Scope}]
			if !m.definitionVisible(next, "role") {
				return "", managementDenied()
			}
			if !sameSourceDuty(source, next, old.Actions, d.Actions) {
				return "", invalidManagement("登记、核身或直接首聘的职责和范围不可变更，请另建角色")
			}
		}
		if in.Revision != m.roleHeads[d.DefinitionID] {
			return "", changedManagement()
		}
	}
	i := slices.IndexFunc(dates, func(v access.Definition) bool { return v.RecordID == record })
	if op == "role.delete" && i >= 0 {
		d = dates[i]
	}
	var end string
	for _, v := range dates {
		if v.RecordID == record {
			continue
		}
		if v.EffectiveOn == d.EffectiveOn {
			return "", invalidManagement("同一角色在该日期已有记录，可更正原记录")
		}
		if end == "" && v.EffectiveOn > d.EffectiveOn {
			end = v.EffectiveOn
		}
	}
	if op == "role.add" {
		if record != "" {
			return "", invalidManagement("新增记录不接收已有记录编号")
		}
		if prior, ok := m.roleAt(d.DefinitionID, d.EffectiveOn); ok {
			if !m.definitionVisible(prior, "role") {
				return "", managementDenied()
			}
			if err := m.checkRoleHolders(prior, d.EffectiveOn, end); err != nil {
				return "", err
			}
		}
		record = foundation.NewID()
	} else {
		if i < 0 || in.ID != dates[i].ID {
			return "", changedManagement()
		}
		if !m.definitionVisible(dates[i], "role") {
			return "", managementDenied()
		}
		if op == "role.correct" && ((i > 0 && d.EffectiveOn < dates[i-1].EffectiveOn) ||
			(i+1 < len(dates) && d.EffectiveOn > dates[i+1].EffectiveOn)) {
			return "", invalidManagement("更正后的生效日期必须在前后相邻记录之间")
		}
		if err := m.checkRoleHolders(dates[i], dates[i].EffectiveOn, end); err != nil {
			return "", err
		}
		if op == "role.correct" && i > 0 && dates[i].EffectiveOn != d.EffectiveOn {
			oldDay, newDay := dates[i].EffectiveOn, d.EffectiveOn
			if err := m.checkRoleHolders(dates[i-1], min(oldDay, newDay), max(oldDay, newDay)); err != nil {
				return "", err
			}
		}
		if op == "role.delete" {
			if i == 0 {
				return "", invalidManagement("首条角色记录不能删除")
			}
			if err := m.checkRoleHolders(dates[i-1], d.EffectiveOn, end); err != nil {
				return "", err
			}
		}
	}
	if d.DefinitionID != "" && op != "role.delete" {
		if err := m.checkRoleHolders(d, d.EffectiveOn, end); err != nil {
			return "", err
		}
	}
	if scope := m.versions[definitionKey{"scope", d.Scope}]; (scope.TargetKind == access.PayrollSourceScope || scope.TargetKind == access.BenefitEnrollmentScope) &&
		op != "role.delete" && !d.Inactive {
		if !m.definitionVisible(scope, "role") {
			return "", managementDenied()
		}
		actual := m.actualSourceAssignment
		if scope.TargetKind == access.BenefitEnrollmentScope {
			actual = m.actualGrantPerson
		}
		ok, err := actual(scope.TargetID)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", managementDenied()
		}
	}
	d.Number = m.roleHeads[d.DefinitionID]
	config, err := m.publish(d, in.Request)
	if err != nil {
		return "", err
	}
	role := d.DefinitionID
	if role == "" {
		role = config
	}
	_, err = m.tx.Exec(m.ctx, `INSERT INTO access.role_identity VALUES($1,$2) ON CONFLICT DO NOTHING`, m.instance, role)
	if err != nil {
		return "", err
	}
	switch op {
	case "role.add":
		_, err = m.tx.Exec(m.ctx, `INSERT INTO access.role_record(instance_id,role_id,record_id,effective_on,config_id,inactive) VALUES($1,$2,$3,$4::text::date,$5,$6)`, m.instance, role, record, d.EffectiveOn, config, d.Inactive)
	case "role.correct":
		_, err = m.tx.Exec(m.ctx, `UPDATE access.role_record SET effective_on=$4::text::date,config_id=$5,inactive=$6 WHERE instance_id=$1 AND role_id=$2 AND record_id=$3`, m.instance, role, record, d.EffectiveOn, config, d.Inactive)
	case "role.delete":
		_, err = m.tx.Exec(m.ctx, `DELETE FROM access.role_record WHERE instance_id=$1 AND role_id=$2 AND record_id=$3`, m.instance, role, record)
	}
	if err != nil {
		return "", err
	}
	_, err = m.tx.Exec(m.ctx, `INSERT INTO access.role_record_history(instance_id,role_id,record_id,config_id,effective_on,inactive,operation,actor_id,request_id) VALUES($1,$2,$3,$4,$5::text::date,$6,$7,$8,$9)`, m.instance, role, record, config, d.EffectiveOn, d.Inactive, op[5:], m.actor, in.Request)
	return role, err
}

func (m *manager) roleUnavailable(d access.Definition, day string) bool {
	if _, ok := m.schedules[d.DefinitionID]; !ok {
		return false
	}
	current, ok := m.roleAt(d.DefinitionID, day)
	return !ok || current.Inactive || current.Disabled
}

func (m *manager) roleHistoryLabel(id, day string, inactive bool) string {
	d := m.versions[definitionKey{"role", id}]
	if id == "" || !m.definitionVisible(d, "role") {
		return ""
	}
	state := "启用"
	if inactive {
		state = "停用"
	}
	limit := m.versions[definitionKey{"scope", d.Scope}]
	fields := m.versions[definitionKey{"fields", d.Fields}]
	return strings.Join([]string{day, d.Name, state, strings.Join(d.ActionNames, "、"), limit.Name, fields.Name}, " · ")
}
