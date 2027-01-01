package postgres

import (
	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func managementDenied() error {
	return foundation.Fail(403, "ACCESS_DENIED", "无权办理此项管理操作")
}
func invalidManagement(message string) error { return foundation.Fail(400, "ACCESS_INPUT", message) }
func changedManagement() error {
	return foundation.Fail(409, "ACCESS_CONFLICT", "资料已更新，请核对当前版本后再保存")
}

type definitionKey struct{ kind, id string }
type manager struct {
	store                               *Store
	ctx                                 context.Context
	tx                                  pgx.Tx
	instance, actor, protected, builtin string
	root                                bool
	hasServiceSelection                 bool
	hasPaySource                        bool
	proxyDays                           int
	checking                            bool
	showStatutoryLabels                 bool
	authorityUntil                      time.Time
	inquiryChecks                       []func(time.Time) bool
	targetUntil                         map[definitionKey]*time.Time
	caps                                []app.ManagementCeiling
	versions                            map[definitionKey]access.Definition
	published                           map[definitionKey]bool
	targets                             []access.Target
	today                               string
	schedules                           map[string][]access.Definition
	roleHeads                           map[string]int64
	payDepartments                      map[string]access.ScopeValue
	protectedPayDepartments             bool
	selectionDay                        string
	selectionUntil                      *time.Time
}

func lockManager(ctx context.Context, tx pgx.Tx, instance string, write bool) error {
	// Only low-frequency administration shares this lock. Business transactions keep the per-subject/version locks.
	fn := "pg_advisory_xact_lock_shared"
	if write {
		fn = "pg_advisory_xact_lock"
	}
	_, err := tx.Exec(ctx, "SELECT "+fn+"(914027,hashtext($1))", instance)
	return err
}
func (s *Store) manager(ctx context.Context, tx pgx.Tx, c access.Credentials, cmd *access.ManagementCommand) (*manager, access.Guard, error) {
	return s.manageWithProjection(ctx, tx, c, cmd, noObjectGrants)
}
func (s *Store) manageWithProjection(ctx context.Context, tx pgx.Tx, c access.Credentials, cmd *access.ManagementCommand, projection grantProjection) (*manager, access.Guard, error) {
	// These short management transactions inspect several publication views.
	// Compiling their expanded joins can dominate the whole preview.
	if _, err := tx.Exec(ctx, "SET LOCAL jit=off"); err != nil {
		return nil, nil, err
	}
	var actor, sessionID string
	if cmd != nil {
		session, e := generated.New(tx).ReadSession(ctx, generated.ReadSessionParams{InstanceID: s.Instance, TokenDigest: digest(c.Token)})
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, nil, denied()
		}
		if e != nil {
			return nil, nil, e
		}
		at, e := refreshExpiredSession(ctx, tx, s.Instance, &session, session.ObservedAt.Time)
		if e != nil {
			return nil, nil, e
		}
		if _, e = validateSession(session, c, at); e != nil {
			return nil, nil, e
		}
		actor, sessionID = session.PrincipalID, session.SessionID
	}
	m := &manager{store: s, ctx: dbtx.With(ctx, tx), tx: tx, instance: s.Instance, actor: actor}
	rootIssue := cmd != nil && cmd.Operation == "grant.issue" && cmd.Source == "duty"
	var version int64
	if cmd == nil {
		if e := lockManager(ctx, tx, s.Instance, false); e != nil {
			return nil, nil, e
		}
	} else {
		var err error
		version, err = m.lockCommand(*cmd, rootIssue)
		if err != nil {
			return nil, nil, err
		}
	}
	var g access.Guard
	var e error
	if cmd != nil && projection == noObjectGrants {
		// The successful attempt still owns the actor row FOR UPDATE.
		// No grant projection intervenes before the fresh session read.
		if e = lockRoleSchedule(ctx, tx, s.Instance, false); e != nil {
			return nil, nil, e
		}
		if c.Token == "" || actor == "" || sessionID == "" || version <= 0 {
			return nil, nil, denied()
		}
		g, e = s.guardForLockedSubject(ctx, tx, c, actor, version, nil, sessionID)
	} else {
		g, e = s.authenticatedGuard(ctx, tx, c, projection)
	}
	if e != nil {
		return nil, nil, e
	}
	if actor != "" && actor != g.Principal().ID {
		return nil, nil, managementDenied()
	}
	m.actor = g.Principal().ID
	if !rootIssue {
		if err := m.loadRoot(); err != nil {
			return nil, nil, err
		}
	}
	if !m.root {
		caps, err := m.ceilings(m.actor)
		if err != nil {
			return nil, nil, err
		}
		m.caps = caps
	}
	return m, g, nil
}

func (m *manager) loadRoot() error {
	ctx, tx, s := m.ctx, m.tx, m.store
	e := tx.QueryRow(ctx, "SELECT principal_id::text,max_proxy_days,to_regclass('access.hr_service_selection') IS NOT NULL, to_regprocedure('access.valid_pre_pay_source_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL FROM access.management_root WHERE instance_id=$1", s.Instance).Scan(&m.protected, &m.proxyDays, &m.hasServiceSelection, &m.hasPaySource)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if m.protected != "" {
		enterprise, e := s.EnterpriseID(m.ctx)
		if e != nil {
			return e
		}
		m.builtin, e = initializedAdminID(ctx, tx, s.Instance, enterprise)
		if e != nil {
			return e
		}
	}
	m.root = m.isAdministrator(m.actor)
	return nil
}

func (m *manager) lockCommandInputs(cmd access.ManagementCommand, rootIssue bool, waiting *managementLockResult) error {
	ctx, tx, s := m.ctx, m.tx, m.store
	if rootIssue {
		if err := m.loadRoot(); err != nil {
			return err
		}
	}
	target := cmd.Subject
	var retireKind, retireID string
	if cmd.Operation == "version.disable" && cmd.Version != nil {
		retireKind, retireID = cmd.Version.Kind, cmd.ID
	}
	if target != "" && !foundation.ValidID(target) || retireID != "" && !foundation.ValidID(retireID) {
		return managementDenied()
	}
	// Order actor and target before any session/version locks to avoid lock upgrades in opposite order.
	binding := access.VersionBinding{}
	switch cmd.Operation {
	case "grant.issue":
		binding = access.VersionBinding{Role: cmd.Role, Scope: cmd.Scope, Fields: cmd.Fields}
	case "mandate.issue":
		if l := cmd.Limit; l != nil {
			binding = access.VersionBinding{Role: l.Role, Scope: l.Scope, Fields: l.Fields}
		}
	case "version.publish", "role.add", "role.correct", "role.delete":
		if d := cmd.Version; d != nil && d.Kind == "role" {
			binding.Scope, binding.Fields = d.Scope, d.Fields
		}
	}
	for _, id := range []string{binding.Role, binding.Scope, binding.Fields} {
		if id != "" && !foundation.ValidID(id) {
			return managementDenied()
		}
	}
	mode := lockDelegation
	if m.root && rootIssue {
		if err := lockRoleSchedule(ctx, tx, s.Instance, false); err != nil {
			return err
		}
		mode = lockRootDuty
	}
	if e := lockManagementAttempt(ctx, tx, s.Instance, m.actor, target, binding, retireKind, retireID, mode, waiting); e != nil {
		if errors.Is(e, pgx.ErrNoRows) || errors.Is(e, errMissingPolicyVersion) {
			return managementDenied()
		}
		return e
	}
	return nil
}

func (m *manager) isAdministrator(subject string) bool {
	return subject != "" && (subject == m.protected || subject == m.builtin)
}

const mandateFrom = ` FROM access.management_mandate m
 JOIN access.role_binding_period rb ON (rb.instance_id,rb.original_id)=(m.instance_id,m.role_id)
 AND rb.period @> (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(m.instance_id,'role',rb.config_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(m.instance_id,'scope',CASE WHEN m.scope_id=rb.original_scope THEN rb.scope_id ELSE m.scope_id END)
 JOIN access.policy_version issued_scope ON (issued_scope.instance_id,issued_scope.kind,issued_scope.version_id)=(m.instance_id,'scope',m.scope_id)
 AND ((issued_scope.scope_kind NOT IN ('compplan','graderate','grade','payroll_source_assignment','benefit_enrollment_person')
   AND s.scope_kind NOT IN ('compplan','graderate','grade','payroll_source_assignment','benefit_enrollment_person'))
 OR (issued_scope.scope_kind=s.scope_kind AND issued_scope.scope_id=s.scope_id))
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(m.instance_id,'fields',coalesce(rb.fields_id,m.fields_id)) `

const activeMandate = ` AND (s.scope_kind='payroll_attribution')=(m.attribution_selection_id IS NOT NULL) AND m.revoked_at IS NULL AND (m.valid_until IS NULL OR m.valid_until>clock_timestamp()) AND r.disabled_at IS NULL AND s.disabled_at IS NULL AND f.disabled_at IS NULL`

func (m *manager) ceilings(subject string) ([]app.ManagementCeiling, error) {
	rows, e := m.tx.Query(m.ctx, `SELECT m.owner_id::text,m.rights,access.salary_selection_value(m.instance_id,m.salary_selection_id),access.attribution_selection_value(m.instance_id,m.attribution_selection_id),`+m.serviceOriginalSQL(false)+`,r.definition_id::text,r.version_id::text,s.version_id::text,f.version_id::text,m.max_proxy_days,m.valid_until,r.actions,s.scope_kind,s.scope_id::text,f.read_fields,f.write_fields,upper(rb.period)::timestamp AT TIME ZONE 'Asia/Shanghai'`+mandateFrom+`WHERE m.instance_id=$1 AND m.principal_id=$2`+activeMandate, m.instance, subject)
	if e != nil {
		return nil, e
	}
	caps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.ManagementCeiling, error) {
		var c app.ManagementCeiling
		var boundary *time.Time
		e := r.Scan(&c.Owner, &c.Rights, &c.PayScope, &c.Attribution, &c.HRService, &c.RoleDefinition, &c.Role, &c.Scope, &c.Fields, &c.MaxProxyDays, &c.Until, &c.Actions, &c.TargetKind, &c.TargetID, &c.Read, &c.Write, &boundary)
		if boundary != nil && (m.authorityUntil.IsZero() || boundary.Before(m.authorityUntil)) {
			m.authorityUntil = *boundary
		}
		return c, e
	})
	return slices.DeleteFunc(caps, func(c app.ManagementCeiling) bool {
		return (c.TargetKind == access.HRServiceScopeKind) != (c.HRService != nil)
	}), err
}
func (m *manager) permits(right, owner string, check func(app.ManagementCeiling) bool) bool {
	if m.root {
		return true
	}
	now := time.Now()
	var last time.Time
	for _, c := range m.caps {
		if c.Until != nil && !now.Before(*c.Until) || owner != "" && c.Owner != owner || !slices.Contains(c.Rights, right) || check != nil && !check(c) {
			continue
		}
		if c.Until == nil {
			return true
		}
		if c.Until.After(last) {
			last = *c.Until
		}
	}
	if last.IsZero() {
		return false
	}
	if m.checking && (m.authorityUntil.IsZero() || last.Before(m.authorityUntil)) {
		m.authorityUntil = last
	}
	return true
}

// A view or preview can depend on several visible permissions. Keep
// the first applicable boundary across all reads and the final wait.
func (m *manager) protectSelection(until *time.Time) {
	if m.selectionDay == "" {
		m.selectionDay = m.today
	}
	if until != nil && (m.selectionUntil == nil || until.Before(*m.selectionUntil)) {
		m.selectionUntil = until
	}
}

// Call after applying the management ceiling, before filtering or paging.
// Only grants visible to this administrator can constrain this response.
func (m *manager) protectGrantState(g access.ManagedGrant) {
	switch g.State {
	case "future":
		m.protectSelection(g.From)
	case "active", "disabled":
		m.protectSelection(g.Until)
	}
}

func (m *manager) selectionCurrent(now time.Time) bool {
	return m.selectionDay == "" || now.In(foundation.Shanghai).Format(time.DateOnly) == m.selectionDay && (m.selectionUntil == nil || now.Before(*m.selectionUntil))
}

// finish checks the authority actually used by this request after its final lock wait.
func (m *manager) finish(g access.Guard) error {
	if err := m.verifyFinish(g); err != nil {
		return err
	}
	return m.tx.Commit(m.ctx)
}
func (m *manager) verifyFinish(g access.Guard) error {
	if err := g.RecordSessionActivity(m.ctx); err != nil {
		return err
	}
	return m.verifyCurrent(g)
}

// Passive receipt reads share the same time and permission checks without
// recording activity or advancing the session's idle deadline.
func (m *manager) verifyCurrent(g access.Guard) error {
	if m.selectionDay != "" || !m.authorityUntil.IsZero() || len(m.inquiryChecks) > 0 {
		var now time.Time
		if err := m.tx.QueryRow(m.ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		for _, check := range m.inquiryChecks {
			if !check(now) {
				return managementDenied()
			}
		}
		if !m.selectionCurrent(now) {
			return changedManagement()
		}
		if !m.authorityUntil.IsZero() && (!now.Before(m.authorityUntil) || !time.Now().Before(m.authorityUntil)) {
			return managementDenied()
		}
	}
	return g.ValidateUse()
}
func (m *manager) allowedTerm(right string, t app.PermissionTerms) bool {
	return m.permits(right, t.Owner, func(c app.ManagementCeiling) bool { return c.Covers(t) })
}
func (m *manager) prepare() error {
	rows, e := m.tx.Query(m.ctx, `SELECT v.kind,v.version_id::text,v.definition_id::text,v.version_no,coalesce(p.name,''),v.actions,
 coalesce(v.scope_kind,''),coalesce(v.scope_id::text,''),v.read_fields,v.write_fields, v.disabled_at IS NOT NULL,
 coalesce(p.scope_id::text,''),coalesce(p.fields_id::text,'') FROM access.policy_version v LEFT JOIN access.management_publication p USING(instance_id,kind,version_id) WHERE v.instance_id=$1`, m.instance)
	if e != nil {
		return e
	}
	defer rows.Close()
	m.versions = map[definitionKey]access.Definition{}
	m.published = map[definitionKey]bool{}
	names := map[string]string{}
	for _, a := range app.ManagementCatalog() {
		names[a.Key] = a.Name
	}
	for rows.Next() {
		var v access.Definition
		if e = rows.Scan(&v.Kind, &v.ID, &v.DefinitionID, &v.Number, &v.Name, &v.Actions, &v.TargetKind, &v.TargetID, &v.Read, &v.Write, &v.Disabled, &v.Scope, &v.Fields); e != nil {
			return e
		}
		v.PayDuty = v.Kind == "role" && app.PayDuty(v.Actions)
		key := definitionKey{v.Kind, v.ID}
		m.published[key] = v.Name != ""
		for _, action := range v.Actions {
			name := names[action]
			if name == "" {
				name = app.ManagementActionName(action)
			}
			v.ActionNames = append(v.ActionNames, name)
		}
		if v.Name == "" {
			switch v.Kind {
			case "role":
				v.Name = strings.Join(v.ActionNames, "、")
			case "scope":
				v.Name = map[string]string{"bu": "业务单元范围", "enterprise": "企业范围", "position": "岗位范围", "department": "部门范围", "instance": "实例范围"}[v.TargetKind]
				if v.Name == "" {
					v.Name = "原范围策略"
				}
			case "fields":
				v.Name = "原字段策略"
			}
		}
		m.versions[key] = v
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := m.loadHireScopes(); err != nil {
		return err
	}
	if err := m.loadStatutoryScopes(); err != nil {
		return err
	}
	return m.loadRoleDates()
}
func (m *manager) directory(ownersOnly bool) error {
	var ids []string
	if !m.root {
		ids = []string{}
		for _, c := range m.caps {
			if c.Until == nil || time.Now().Before(*c.Until) {
				ids = append(ids, c.Owner, c.TargetID)
			}
		}
	}
	targets, e := m.store.Targets(m.ctx, ids)
	if e != nil {
		return e
	}
	instance := access.Target{Kind: "instance", ID: m.instance, Name: "实例直管"}
	// Limited operators still need department ancestry to decide which
	// accounts and grants they can manage, even without any scope labels.
	if !m.root && slices.ContainsFunc(m.caps, func(c app.ManagementCeiling) bool { return c.PayScope != nil }) {
		rows, err := m.store.PayDirectories["departments"](m.ctx, m.today, m.checking)
		if err != nil {
			return err
		}
		m.payDepartments = scopeIndex(rows)
		m.protectedPayDepartments = m.checking
	}
	if ownersOnly {
		m.targets = append(targets, instance)
		return nil
	}
	if m.hasPaySource && m.store.PaySourceTargets != nil {
		var sourceIDs []string
		if !m.root {
			sourceIDs = []string{}
			for _, c := range m.caps {
				if access.IsPaySourceKind(c.TargetKind) {
					sourceIDs = append(sourceIDs, c.TargetID)
				}
			}
		}
		if m.root || len(sourceIDs) > 0 {
			enterprise, err := m.store.EnterpriseID(m.ctx)
			if err != nil {
				return err
			}
			rows, err := m.store.PaySourceTargets(m.ctx, enterprise, sourceIDs, m.today)
			if err != nil {
				return err
			}
			targets = append(targets, rows...)
		}
	}
	personIDs := []string{}
	ordinaryPeople := make(map[string]bool)
	enrollmentPeople := make(map[string]bool)
	for _, d := range m.versions {
		if m.root && d.StatutoryPersonID != "" {
			personIDs = append(personIDs, string(d.StatutoryPersonID))
			ordinaryPeople[string(d.StatutoryPersonID)] = true
		}
		if m.root && employmentTriple(d.TargetKind) && d.HirePersonID != "" {
			personIDs = append(personIDs, d.HirePersonID)
			ordinaryPeople[d.HirePersonID] = true
		}
		if d.TargetKind == "person" && (m.root || slices.Contains(ids, d.TargetID)) {
			personIDs = append(personIDs, d.TargetID)
			ordinaryPeople[d.TargetID] = true
		}
		if d.TargetKind == access.BenefitEnrollmentScope &&
			(m.root || slices.ContainsFunc(m.caps, func(c app.ManagementCeiling) bool {
				return c.TargetKind == d.TargetKind && c.TargetID == d.TargetID && (c.Until == nil || time.Now().Before(*c.Until))
			})) {
			personIDs = append(personIDs, d.TargetID)
			enrollmentPeople[d.TargetID] = true
		}
	}
	sources, err := m.sourceAssignmentsByPerson()
	if err != nil {
		return err
	}
	for person := range sources {
		personIDs = append(personIDs, person)
	}
	if len(personIDs) > 0 {
		// This is a label lookup, not a search result. An unused label
		// contributes neither to the visible count nor to the decision.
		people, err := m.store.GrantPeople(m.ctx, m.instance, personIDs, "", 0, 0, false)
		if err != nil {
			return err
		}
		m.targetUntil = make(map[definitionKey]*time.Time)
		for _, p := range people.Rows {
			add := func(target access.Target) {
				targets = append(targets, target)
				if p.OrdinaryUntil != nil {
					m.targetUntil[definitionKey{target.Kind, target.ID}] = p.OrdinaryUntil
				}
			}
			if enrollmentPeople[p.ID] {
				add(access.Target{Kind: access.BenefitEnrollmentScope, ID: p.ID, Name: p.Name, Code: p.Number})
			}
			if ordinaryPeople[p.ID] {
				add(access.Target{Kind: "person", ID: p.ID, Name: p.Name, Code: p.Number})
			}
			for _, term := range sources[p.ID] {
				add(sourceAssignmentLabel(term, p))
			}
		}
	}
	statutory, err := m.statutoryLabels()
	if err != nil {
		return err
	}
	targets = m.hireLabels(append(targets, statutory...))
	targets = append(targets, access.Target{Kind: "payroll_attribution", ID: m.instance, Name: "按计薪归属"}, access.Target{Kind: "assignment_population", ID: m.instance, Name: "按部门匹配任职"})
	if m.hasServiceSelection && m.store.HRServiceDirectory != nil {
		targets = append(targets, access.Target{Kind: access.HRServiceScopeKind, ID: m.instance, Name: "按 HR 服务范围"})
	}
	targets = append(targets, instance)
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Kind != targets[j].Kind {
			return targets[i].Kind < targets[j].Kind
		}
		return targets[i].Code < targets[j].Code
	})
	m.targets = targets
	return nil
}

// Protect an identity when using its name, presence, or a composite
// employment label derived from it. The directory itself can be broader.
func (m *manager) useTarget(kind, id string) {
	if employmentTriple(kind) {
		kind, id = "person", m.versions[definitionKey{"scope", id}].HirePersonID
	}
	m.retainThroughUse(m.targetUntil[definitionKey{kind, id}])
}

func (m *manager) hasTarget(kind, id string) bool {
	found := slices.ContainsFunc(m.targets, func(t access.Target) bool { return t.Kind == kind && t.ID == id })
	if found {
		m.useTarget(kind, id)
	}
	return found
}
func (m *manager) ownerAllowed(right, owner string) bool {
	return (m.hasTarget("bu", owner) || m.hasTarget("instance", owner)) && m.permits(right, owner, nil)
}
func (m *manager) binding(role, scope, fields string) (r, s, f access.Definition) {
	return m.versions[definitionKey{"role", role}], m.versions[definitionKey{"scope", scope}], m.versions[definitionKey{"fields", fields}]
}
func (m *manager) terms(g access.ManagedGrant, owner string) app.PermissionTerms {
	r, s, f := m.binding(g.Role, g.Scope, g.Fields)
	return app.PermissionTerms{RoleDefinition: r.DefinitionID, Attribution: g.Attribution, HRService: g.HRService, PayScope: g.PayScope, Departments: m.payDepartments, Owner: owner, Actions: r.Actions, Read: f.Read, Write: f.Write, TargetKind: s.TargetKind, TargetID: s.TargetID, Purpose: g.Purpose, Source: g.Source, From: g.From, Until: g.Until}
}
func (m *manager) definitionVisible(v access.Definition, right string) bool {
	return m.definitionVisibleForOwner(v, right, "")
}
func (m *manager) definitionVisibleForOwner(v access.Definition, right, owner string) bool {
	if !m.root && (app.StatutoryScope(v.TargetKind) || slices.ContainsFunc(v.Actions, app.IsRegularDuty)) {
		return false
	}
	if !m.published[definitionKey{v.Kind, v.ID}] {
		return false
	}
	return m.permits(right, owner, func(c app.ManagementCeiling) bool {
		switch v.Kind {
		case "role":
			_, s, f := m.binding(v.ID, v.Scope, v.Fields)
			return c.CoversRole(v.DefinitionID) && domain.ContainsAll(c.Actions, v.Actions) && c.TargetKind == s.TargetKind && c.TargetID == s.TargetID && domain.ContainsAll(c.Read, f.Read) && domain.ContainsAll(c.Write, f.Write)
		case "scope":
			return c.TargetKind == v.TargetKind && c.TargetID == v.TargetID
		case "fields":
			return domain.ContainsAll(c.Read, v.Read) && domain.ContainsAll(c.Write, v.Write)
		}
		return false
	})
}
