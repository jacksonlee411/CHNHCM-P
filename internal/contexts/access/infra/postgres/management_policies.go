package postgres

import (
	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"slices"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func policyRight(kind string) string {
	if kind == "role" {
		return "role"
	}
	return "policy"
}
func (m *manager) publish(d access.Definition, request string) (string, error) {
	if !slices.Contains([]string{"role", "scope", "fields"}, d.Kind) || strings.TrimSpace(d.Name) == "" || len(d.Name) > 180 {
		return "", invalidManagement("请输入名称并选择角色或策略类型")
	}
	if (d.Kind != "scope" || !employmentTriple(d.TargetKind)) && (d.HirePersonID != "" || d.HireEmployerID != "" || d.HireDepartmentID != "") {
		return "", invalidManagement("该策略不接受首聘目标")
	}
	if (d.Kind != "scope" || !app.StatutoryScope(d.TargetKind)) && (d.StatutoryAt != "" || d.StatutoryPersonID != "") {
		return "", invalidManagement("该策略不接受税费范围")
	}
	right := policyRight(d.Kind)
	if !m.permits(right, "", nil) {
		return "", managementDenied()
	}
	if d.DefinitionID != "" {
		previous := access.Definition{}
		for _, v := range m.versions {
			if v.Kind == d.Kind && v.DefinitionID == d.DefinitionID && v.Number > previous.Number {
				previous = v
			}
		}
		if !m.definitionVisible(previous, right) {
			return "", managementDenied()
		}
		if d.Number != previous.Number {
			return "", changedManagement()
		}
	} else if d.Number != 0 {
		return "", changedManagement()
	}
	id := foundation.NewID()
	if d.DefinitionID == "" {
		d.DefinitionID = id
	}
	d.ID = id
	d.Number++
	d.Disabled = false
	key := definitionKey{d.Kind, id}
	v := access.PolicyVersion{Kind: d.Kind, ID: id, DefinitionID: d.DefinitionID, Number: d.Number}
	switch d.Kind {
	case "scope":
		if d.TargetKind == "person" && !m.hasTarget("person", d.TargetID) && foundation.ValidID(d.TargetID) && m.permits(right, "", func(c app.ManagementCeiling) bool { return c.TargetKind == "person" && c.TargetID == d.TargetID }) {
			rows, _, err := m.grantPeople([]string{d.TargetID}, "", 0, 1, true)
			if err != nil {
				return "", err
			}
			if len(rows) == 1 {
				m.targets = append(m.targets, access.Target{Kind: "person", ID: d.TargetID, Name: rows[0].Name, Code: rows[0].Number})
			}
		}
		if app.StatutoryScope(d.TargetKind) {
			if err := m.checkStatutoryScope(d); err != nil {
				return "", err
			}
		} else if employmentTriple(d.TargetKind) {
			if d.TargetID != "" && d.TargetID != d.ID {
				return "", invalidManagement("请选择实际人员、用人单位和部门")
			}
			if err := m.checkHireScope(d); err != nil {
				return "", err
			}
			d.TargetID = id
		} else if d.TargetKind == access.BenefitEnrollmentScope {
			if !m.permits(right, "", func(c app.ManagementCeiling) bool { return c.TargetKind == d.TargetKind && c.TargetID == d.TargetID }) {
				return "", managementDenied()
			}
			ok, err := m.actualGrantPerson(d.TargetID)
			if err != nil {
				return "", err
			}
			if !ok {
				return "", managementDenied()
			}
		} else if d.TargetKind == access.PayrollSourceScope {
			if !m.permits(right, "", func(c app.ManagementCeiling) bool { return c.TargetKind == d.TargetKind && c.TargetID == d.TargetID }) {
				return "", managementDenied()
			}
			ok, err := m.actualSourceAssignment(d.TargetID)
			if err != nil {
				return "", err
			}
			if !ok {
				return "", managementDenied()
			}
		} else if !m.hasTarget(d.TargetKind, d.TargetID) || d.TargetKind == "instance" && (!m.root || d.TargetID != m.instance) {
			return "", managementDenied()
		}
		v.ScopeKind, v.ScopeID = d.TargetKind, d.TargetID
		if app.StatutoryScope(d.TargetKind) {
			v.ScopeID = id
		}
	case "fields":
		allRead := app.DelegableReadFields()
		allWrite := app.DelegableWriteFields()
		if !domain.ContainsAll(allRead, d.Read) || !domain.ContainsAll(allWrite, d.Write) {
			return "", invalidManagement("所选字段未开放委派")
		}
		v.ReadFields = append([]string{}, d.Read...)
		v.WriteFields = append([]string{}, d.Write...)
	case "role":
		_, scope, fields := m.binding(id, d.Scope, d.Fields)
		if !m.definitionVisible(scope, right) || !m.definitionVisible(fields, right) || scope.Disabled || fields.Disabled {
			return "", managementDenied()
		}
		if app.RootBusiness(scope, d, fields) {
			if !m.root {
				return "", managementDenied()
			}
			if !d.Inactive {
				if err := m.checkFirstTarget(scope); err != nil {
					return "", err
				}
			}
		}
		if !app.ValidPublication(d, scope, fields) {
			return "", invalidManagement("动作、目标和字段不适用于同一职责")
		}
		v.Actions = d.Actions
	}
	m.published[key] = true
	if !m.definitionVisible(d, right) {
		return "", managementDenied()
	}
	if err := PublishVersion(m.ctx, m.tx, m.instance, m.actor, request, v); err != nil {
		return "", err
	}
	_, err := m.tx.Exec(m.ctx, `INSERT INTO access.management_publication(instance_id,kind,version_id,name,scope_id,fields_id) VALUES($1,$2,$3,$4,$5,$6)`, m.instance, d.Kind, id, d.Name, nullable(d.Scope), nullable(d.Fields))
	if err != nil {
		return "", err
	}
	if d.Kind == "scope" && app.StatutoryScope(d.TargetKind) {
		if _, err = m.tx.Exec(m.ctx, `INSERT INTO access.statutory_scope(instance_id,version_id,target_kind,target_id,business_at,person_id)
 VALUES($1,$2,$3,$4,$5::text::date,$6)`, m.instance, id, d.TargetKind, d.TargetID, string(d.StatutoryAt), nullable(string(d.StatutoryPersonID))); err != nil {
			return "", err
		}
	}
	if d.Kind == "scope" && employmentTriple(d.TargetKind) {
		if _, err := m.tx.Exec(m.ctx, "INSERT INTO access.direct_hire_scope(instance_id,version_id,person_id,employer_id,department_id) VALUES ($1,$2,$3,$4,$5)", m.instance, id, d.HirePersonID, d.HireEmployerID, d.HireDepartmentID); err != nil {
			return "", err
		}
	}
	m.versions[key] = d
	return id, nil
}
func (m *manager) changeVersion(in access.ManagementCommand) (string, error) {
	if in.Version == nil {
		return "", invalidManagement("请选择角色或策略")
	}
	d := *in.Version
	switch in.Operation {
	case "version.publish", "role.add", "role.correct", "role.delete":
		if (d.Kind == "role") != strings.HasPrefix(in.Operation, "role.") {
			return "", invalidManagement("角色请按生效日期维护")
		}
		if in.NewScope != nil || in.NewFields != nil {
			if d.Kind != "role" {
				return "", invalidManagement("仅维护角色配置时可以同时新建配套策略")
			}
			for _, p := range []struct {
				value *access.Definition
				kind  string
				ref   *string
			}{{in.NewScope, "scope", &d.Scope}, {in.NewFields, "fields", &d.Fields}} {
				if p.value == nil {
					continue
				}
				if p.value.Kind != p.kind {
					return "", invalidManagement("策略类型无效")
				}
				id, err := m.publish(*p.value, in.Request)
				if err != nil {
					return "", err
				}
				*p.ref = id
			}
		}
		if d.Kind == "role" {
			return m.saveRoleRecord(in, d)
		}
		return m.publish(d, in.Request)
	case "version.disable":
		if d.Kind == "role" {
			return "", invalidManagement("角色停用请登记生效日期")
		}
		v := m.versions[definitionKey{d.Kind, in.ID}]
		if !m.definitionVisible(v, policyRight(v.Kind)) {
			return "", managementDenied()
		}
		if v.Disabled || in.Revision != v.Number {
			return "", changedManagement()
		}
		impact, _, _, e := m.versionImpact(v, access.ManagementQuery{State: "impact"})
		if e != nil {
			return "", e
		}
		if impact.Token == "" {
			return "", managementDenied()
		}
		if in.ImpactToken != impact.Token {
			return "", foundation.Fail(409, "ACCESS_CONFLICT", "版本引用已变化，请重新核对停用影响")
		}
		return v.ID, DisableVersion(m.ctx, m.tx, m.instance, m.actor, in.Request, v.Kind, v.ID)
	}
	return "", invalidManagement("未知版本操作")
}

func (m *manager) grantBinding(g access.ManagedGrant, owner, right string) error {
	r, s, f := m.binding(g.Role, g.Scope, g.Fields)
	if !m.definitionVisible(r, right) || !m.definitionVisible(s, right) || !m.definitionVisible(f, right) || r.Disabled || s.Disabled || f.Disabled {
		return managementDenied()
	}
	if !app.ValidPublication(r, s, f) {
		return invalidManagement("所选版本不能组合授予")
	}
	if s.TargetKind == access.AdditionalJobScope && g.Source != "duty" {
		return managementDenied()
	}
	if !app.ProxyWithin(m.proxyDays, g.Source, g.From, g.Until) || !m.allowedTerm(right, m.terms(g, owner)) {
		return managementDenied()
	}
	if app.RootBusiness(s, r, f) {
		if !m.root || right != "assign" || g.Subject == m.builtin {
			return managementDenied()
		}
		if err := m.checkFirstTarget(s); err != nil {
			return err
		}
	}
	// The discovery directory is an unlocked snapshot. Re-read the
	// selected identity under its lock for an issue or a mandate.
	if s.TargetKind == access.PayrollSourceScope || s.TargetKind == access.BenefitEnrollmentScope {
		actual := m.actualSourceAssignment
		if s.TargetKind == access.BenefitEnrollmentScope {
			actual = m.actualGrantPerson
		}
		ok, err := actual(s.TargetID)
		if err != nil {
			return err
		}
		if !ok {
			return managementDenied()
		}
	} else if !app.StatutoryScope(s.TargetKind) && !m.hasTarget(s.TargetKind, s.TargetID) {
		return managementDenied()
	}
	return nil
}
func (m *manager) changeGrant(in access.ManagementCommand) (string, error) {
	if !foundation.ValidID(in.Subject) {
		return "", managementDenied()
	}
	a, e := m.account(in.Subject)
	if e != nil {
		return "", e
	}
	if a.ID == m.actor || a.ID == m.protected {
		return "", managementDenied()
	}
	if strings.HasPrefix(in.Operation, "mandate.") {
		if a.ID == m.builtin {
			return "", managementDenied()
		}
		return m.changeMandate(in, a)
	}
	if !m.ownerScope("assign", a.Owner) {
		return "", managementDenied()
	}
	op := strings.TrimPrefix(in.Operation, "grant.")
	g := access.ManagedGrant{ID: foundation.NewID(), Subject: a.ID, Role: in.Role, Scope: in.Scope, Fields: in.Fields, From: in.From, Until: in.Until, Source: in.Source, Purpose: in.Purpose}
	var now time.Time
	if err := m.tx.QueryRow(m.ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return "", err
	}
	switch op {
	case "issue":
		if a.State != "active" {
			return "", managementDenied()
		}
		role, err := m.issueRole("assign", a.Owner, g.Role, g.Scope, g.Fields, in.ConfigID)
		if err != nil {
			return "", err
		}
		g.Role, g.Scope, g.Fields = role.ID, role.Scope, role.Fields
		if !slices.Contains([]string{"duty", "proxy"}, g.Source) || in.Revision != 0 {
			return "", invalidManagement("请选择本职或限期代理")
		}
		if g.From == nil {
			g.From = &now
		}
		if g.Until != nil && (!g.From.Before(*g.Until) || !now.Before(*g.Until)) || g.Source == "proxy" && g.Until == nil {
			return "", invalidManagement("到期时刻须晚于开始时刻和当前时刻")
		}
	case "revoke":
		gs, e := m.grants(a.ID, "", "")
		if e != nil {
			return "", e
		}
		i := slices.IndexFunc(gs, func(v access.ManagedGrant) bool { return v.ID == in.ID })
		if i < 0 || !m.allowedTerm("assign", m.terms(gs[i], a.Owner)) {
			return "", managementDenied()
		}
		g = gs[i]
		if g.Revision != in.Revision || g.State == "expired" || g.State == "revoked" {
			return "", changedManagement()
		}

	default:
		return "", invalidManagement("未知授权操作")
	}
	// Eligibility was checked at issue or withdrawal. Recheck the
	// selected expiry for all duties after the last wait.
	m.protectSelection(g.Until)
	b := access.VersionBinding{}
	if op != "revoke" {
		r, _, _ := m.binding(g.Role, g.Scope, g.Fields)
		purposes := []string{}
		for _, action := range r.Actions {
			p := purposeFor(action)
			if !slices.Contains(purposes, p) {
				purposes = append(purposes, p)
			}
		}
		if len(purposes) == 1 && g.Purpose == "" {
			g.Purpose = purposes[0]
		}
		if !slices.Contains(purposes, g.Purpose) {
			return "", invalidManagement("请选择职责可用的用途")
		}
		g.HRService = in.HRService
		if g.HRService != nil && (in.ConfigID != r.ID || !m.allowedTerm("assign", m.terms(g, a.Owner))) {
			return "", managementDenied()
		}
		if e = m.checkPaySourceSchedule(r, g.From, g.Until); e != nil {
			return "", e
		}
		if e = m.resolveHRService(r, g.HRService, g.From, g.Until); e != nil {
			return "", e
		}
		g.Attribution = in.Attribution
		if g.Attribution != nil && (!m.allowedTerm("assign", m.terms(g, a.Owner)) || in.ConfigID != r.ID) {
			return "", managementDenied()
		}
		if e = m.validatePayrollScope(g.Scope, g.Attribution, g.From, g.Until); e != nil {
			return "", e
		}
		population := m.versions[definitionKey{"scope", g.Scope}].TargetKind == "assignment_population"
		if population && in.ConfigID != r.ID {
			return "", changedManagement()
		}
		payScope := app.PayDuty(r.Actions) || population
		if payScope {
			if in.QueryTarget != "" || in.TargetVersion != "" {
				return "", invalidManagement("该职责按部门和实际职级匹配任职")
			}
			g.PayScope = copyPayScope(in.PayScope)
			if !m.allowedTerm("assign", m.terms(g, a.Owner)) {
				return "", managementDenied()
			}
			if e = m.resolvePayScope(g.PayScope, g.Until, population); e != nil {
				return "", e
			}
		} else if in.PayScope != nil {
			return "", invalidManagement("该职责不接受工资办理范围")
		}
		if e = m.grantBinding(g, a.Owner, "assign"); e != nil {
			return "", e
		}
		if directedFamily(g.Purpose) && !payScope {
			if op == "issue" {
				g.BoundTarget = in.QueryTarget
			}
			if !foundation.ValidID(g.BoundTarget) {
				return "", invalidManagement("请选择可授予的人员或任期")
			}
			candidate, err := m.queryCandidate(g, true)
			if err != nil {
				return "", err
			}
			if candidate == nil {
				return "", foundation.Fail(403, "ACCESS_QUERY_TARGET_UNAVAILABLE", "所选目标已不可用，请重新选择")
			}
			if op == "issue" && in.TargetVersion != candidate.Version {
				return "", foundation.Fail(409, "ACCESS_QUERY_TARGET_CHANGED", "目标资料已更新，请重新选择")
			}
		} else if in.QueryTarget != "" || in.TargetVersion != "" {
			return "", invalidManagement("该职责没有定向查询目标")
		}
		b = access.VersionBinding{Role: g.Role, Scope: g.Scope, Fields: g.Fields}
	}
	change := access.AssignmentChange{Actor: m.actor, RequestID: in.Request, Operation: op, Subject: a.ID, ID: g.ID, ExpectedRevision: in.Revision, Binding: b}
	if op == "issue" {
		change.HRService = g.HRService
		change.Attribution = g.Attribution
		change.PayScope = g.PayScope
		change.QueryTarget = g.BoundTarget
		change.TargetVersion = in.TargetVersion
		change.StartsOnIssue = in.From == nil
		change.Source, change.ValidFrom, change.ValidUntil, change.Purpose = g.Source, g.From, g.Until, g.Purpose
	}
	if m.root && op == "issue" && change.Source == "duty" {
		_, e = changeAssignmentLocked(m.ctx, m.tx, m.instance, change, lockRootDuty)
	} else {
		_, e = ChangeAssignment(m.ctx, m.tx, m.instance, change)
	}
	return g.ID, e
}
func (m *manager) changeMandate(in access.ManagementCommand, a access.ManagedAccount) (string, error) {
	if !m.ownerScope("delegate", a.Owner) {
		return "", managementDenied()
	}
	var id string
	switch in.Operation {
	case "mandate.issue":
		if in.Limit == nil {
			return "", invalidManagement("请填写管理职责")
		}
		l := *in.Limit
		l.PayScope = copyPayScope(l.PayScope)
		role, err := m.issueRole("delegate", a.Owner, l.Role, l.Scope, l.Fields, l.ConfigID)
		if err != nil {
			return "", err
		}
		l.Role, l.Scope, l.Fields = role.ID, role.Scope, role.Fields
		if len(l.Rights) == 0 || !domain.ContainsAll(app.ManagementRights, l.Rights) || l.MaxProxyDays < 0 || l.MaxProxyDays > 3650 || l.Until != nil && !time.Now().Before(*l.Until) {
			return "", invalidManagement("请核对委派职责和期限")
		}
		m.protectSelection(l.Until)
		if l.HRService != nil && (l.ConfigID != role.ID || !m.canDelegate(l, a.Owner)) {
			return "", managementDenied()
		}
		// A narrow reference mandate must not become a setup mandate
		// through a scheduled change to its fields or history access.
		dates := m.schedules[role.DefinitionID]
		for i, d := range dates {
			end := ""
			if i+1 < len(dates) {
				end = dates[i+1].EffectiveOn
			}
			_, scope, fields := m.binding(d.ID, d.Scope, d.Fields)
			if m.rolePeriodOverlaps(d.EffectiveOn, end, nil, l.Until) && app.RootBusiness(scope, d, fields) {
				return "", managementDenied()
			}
		}
		if e := m.checkPaySourceSchedule(role, nil, l.Until); e != nil {
			return "", e
		}
		if e := m.resolveHRService(role, l.HRService, nil, l.Until); e != nil {
			return "", e
		}
		if l.Attribution != nil && (!m.canDelegate(l, a.Owner) || l.ConfigID != role.ID) {
			return "", managementDenied()
		}
		if e := m.validatePayrollScope(l.Scope, l.Attribution, nil, l.Until); e != nil {
			return "", e
		}
		population := m.versions[definitionKey{"scope", l.Scope}].TargetKind == "assignment_population"
		if population && l.ConfigID != role.ID {
			return "", changedManagement()
		}
		if app.PayDuty(role.Actions) || population {
			if !m.canDelegate(l, a.Owner) {
				return "", managementDenied()
			}
			if e := m.resolvePayScope(l.PayScope, l.Until, population); e != nil {
				return "", e
			}
		} else if l.PayScope != nil {
			return "", invalidManagement("该职责不接受工资办理范围")
		}
		if !m.ownerAllowed("delegate", l.Owner) || !m.canDelegate(l, a.Owner) || m.proxyDays > 0 && (l.MaxProxyDays == 0 || l.MaxProxyDays > m.proxyDays) {
			return "", managementDenied()
		}
		g := access.ManagedGrant{Role: l.Role, Scope: l.Scope, Fields: l.Fields, Until: l.Until, Attribution: l.Attribution, HRService: l.HRService, PayScope: l.PayScope}
		if e := m.grantBinding(g, l.Owner, "delegate"); e != nil {
			return "", e
		}
		id = foundation.NewID()
		_, e := m.tx.Exec(m.ctx, `INSERT INTO access.management_mandate(instance_id,id,principal_id,owner_id,rights,role_id,scope_id,fields_id,max_proxy_days,valid_until,salary_selection_id,attribution_selection_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,access.capture_salary($1,NULL,$2,NULL,$11::jsonb),access.capture_attribution($1,NULL,$2,NULL,$12::jsonb))`, m.instance, id, a.ID, l.Owner, l.Rights, l.Role, l.Scope, l.Fields, l.MaxProxyDays, l.Until, l.PayScope, l.Attribution)
		if e != nil {
			return "", e
		}
		if e = insertHRServiceSelection(m.ctx, m.tx, m.instance, "", id, l.HRService); e != nil {
			return "", e
		}
	case "mandate.revoke":
		items, e := m.mandates(a.ID)
		if e != nil {
			return "", e
		}
		i := slices.IndexFunc(items, func(v access.Mandate) bool { return v.ID == in.ID })
		if i < 0 || !m.canDelegate(items[i].Limit, a.Owner) {
			return "", managementDenied()
		}
		if items[i].Revoked {
			return "", changedManagement()
		}
		id = in.ID
		if _, e = m.tx.Exec(m.ctx, `UPDATE access.management_mandate SET revoked_at=clock_timestamp() WHERE instance_id=$1 AND id=$2`, m.instance, id); e != nil {
			return "", e
		}
	default:
		return "", invalidManagement("未知管理职责操作")
	}
	if e := bumpSubject(m.ctx, m.tx, m.instance, a.ID); e != nil {
		return "", e
	}
	return id, recordManagement(m.ctx, m.tx, m.instance, m.actor, a.ID, in.Request, in.Operation, managementChangeReason)
}

func (m *manager) checkFirstTarget(s access.Definition) error {
	if app.StatutoryScope(s.TargetKind) {
		return m.checkStatutoryScope(s)
	}
	switch s.TargetKind {
	case access.DirectHireScope, access.AdditionalJobScope:
		return m.checkHireScope(s)
	case "instance":
		if s.TargetID != m.instance {
			return managementDenied()
		}
	case "person":
		ok, err := m.actualGrantPerson(s.TargetID)
		if err != nil {
			return err
		}
		if !ok {
			return managementDenied()
		}
	}
	return nil
}
