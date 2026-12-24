package postgres

import (
	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

var areaRights = map[string][]string{"accounts": {"account", "credential"}, "roles": {"role", "policy"}, "grants": {"assign", "delegate"}}

func (m *manager) areaOK(area string) bool {
	return slices.ContainsFunc(areaRights[area], func(r string) bool { return m.permits(r, "", nil) })
}

const accountsSQL = `SELECT p.principal_id::text,p.login,coalesce(p.display_name,''),coalesce(p.management_owner::text,''),p.state,g.policy_no
 FROM access.principal p JOIN access.policy_guard g USING(instance_id,principal_id) WHERE p.instance_id=$1 `

func accountScan(r pgx.Row) (access.ManagedAccount, error) {
	var a access.ManagedAccount
	e := r.Scan(&a.ID, &a.Login, &a.Display, &a.Owner, &a.State, &a.Revision)
	return a, e
}
func (m *manager) account(id string) (access.ManagedAccount, error) {
	a, e := accountScan(m.tx.QueryRow(m.ctx, accountsSQL+"AND p.principal_id=$2", m.instance, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return a, managementDenied()
	}
	return a, e
}
func (m *manager) ownerScope(right, owner string) bool {
	return m.root || owner != "" && m.permits(right, owner, nil)
}
func (m *manager) accounts(q access.ManagementQuery) ([]access.ManagedAccount, error) {
	var owners []string
	if !m.root {
		owners = []string{}
		for _, c := range m.caps {
			if slices.ContainsFunc(areaRights[q.Area], func(r string) bool { return m.permits(r, c.Owner, nil) }) {
				owners = append(owners, c.Owner)
			}
		}
	}
	rows, e := m.tx.Query(m.ctx, accountsSQL+`AND ($2::uuid[] IS NULL OR p.management_owner=ANY($2)) AND ($3='' OR strpos(p.normalized_login,lower($3))>0 OR strpos(lower(p.display_name),lower($3))>0)
 AND ($4='' OR p.management_owner::text=$4) AND ($5='' OR p.state=$5) AND ($6='' OR p.principal_id::text=$6)
 ORDER BY p.normalized_login,p.principal_id`, m.instance, owners, q.Search, q.Owner, q.State, q.Subject)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.ManagedAccount, error) { return accountScan(row) })
}
func (m *manager) grants(subject, kind, version string) ([]access.ManagedGrant, error) {
	var subjects []string
	if subject != "" {
		subjects = []string{subject}
	}
	return m.grantRows(subjects, kind, version)
}
func (m *manager) grantRows(subjects []string, kind, version string) ([]access.ManagedGrant, error) {
	return m.grantRowsAt(subjects, kind, version, nil)
}

// The exact same effective-dated binding serves an ordinary inspection and
// both sides of a planned role change. The preview date never changes the
// administrator's own authority or the business clock.
func (m *manager) grantRowsAt(subjects []string, kind, version string, asOf *time.Time) ([]access.ManagedGrant, error) {
	// Future grants first use the role on their actual start day, even
	// when today's non-overlapping configuration names a different person.
	// Immediate issues retain 00109's clock-correction semantics.
	// Resolve the current revision once per candidate. On a newly populated
	// database without table statistics, joining both revisions directly
	// allowed a complete rescan of the current pairs for each original.
	rows, e := m.tx.Query(m.ctx, `WITH current_grants AS MATERIALIZED (
 SELECT g.instance_id,g.grant_id,g.principal_id,g.revision,g.source,g.purpose,g.valid_from,g.valid_until,
 g.attribution_selection_id,r.role_id,r.scope_id,r.fields_id,r.operation
 FROM access.grant_assignment g JOIN access.grant_revision r USING(instance_id,grant_id,revision)
 WHERE g.instance_id=$1 AND ($2::uuid[] IS NULL OR g.principal_id=ANY($2))
 )
 SELECT a.grant_id::text,a.principal_id::text,coalesce(live.config_id,a.role_id)::text,(CASE WHEN a.scope_id=issued.scope_id THEN coalesce(pub.scope_id,a.scope_id) ELSE a.scope_id END)::text,coalesce(pub.fields_id,a.fields_id)::text,a.revision,a.source,a.purpose,a.valid_from,a.valid_until,a.operation,coalesce(t.assignment_id::text,CASE WHEN t.purpose='directory' AND cardinality(t.person_ids)=1 THEN t.person_ids[1]::text END,''),coalesce(t.denied,false),access.salary_selection_value(t.instance_id,t.salary_selection_id),access.attribution_selection_value(a.instance_id,a.attribution_selection_id),`+m.serviceOriginalSQL(true)+`, CASE WHEN t.purpose='directory' AND a.source IN ('migration','development') THEN
 CASE WHEN t.person_ids IS NULL THEN '全部人员' WHEN cardinality(t.person_ids)=0 THEN '无适用人员'
 WHEN cardinality(t.person_ids)>1 THEN '指定 '||cardinality(t.person_ids)||' 名人员' ELSE '' END ELSE '' END,coalesce(input.starts_on_issue,false),coalesce($5::timestamptz,statement_timestamp()),applicable.day::text
 FROM current_grants a LEFT JOIN access.query_target t USING(instance_id,grant_id)
 JOIN access.grant_revision original ON (original.instance_id,original.grant_id,original.revision)=(a.instance_id,a.grant_id,1)
 LEFT JOIN access.assignment_input input ON (input.instance_id,input.request_id)=(original.instance_id,original.request_id)
 JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(a.instance_id,'role',a.role_id)
 LEFT JOIN access.management_publication issued ON (issued.instance_id,issued.kind,issued.version_id)=(a.instance_id,'role',a.role_id)
 CROSS JOIN LATERAL (SELECT (greatest(coalesce($5::timestamptz,statement_timestamp()),CASE WHEN input.starts_on_issue THEN NULL ELSE a.valid_from END)
   AT TIME ZONE 'Asia/Shanghai')::date AS day) applicable
 LEFT JOIN access.role_period live ON (live.instance_id,live.role_id)=(a.instance_id,origin.definition_id)
 AND live.period @> applicable.day AND a.operation<>'revoke' AND (a.valid_until IS NULL OR a.valid_until>coalesce($5::timestamptz,statement_timestamp()))
 LEFT JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(a.instance_id,'role',live.config_id)
 WHERE ($3='' OR (CASE $3 WHEN 'role' THEN origin.definition_id WHEN 'scope' THEN CASE WHEN a.scope_id=issued.scope_id THEN coalesce(pub.scope_id,a.scope_id) ELSE a.scope_id END WHEN 'fields' THEN coalesce(pub.fields_id,a.fields_id) END)=$4::uuid)
 ORDER BY a.grant_id`, m.instance, subjects, kind, nullable(version), asOf)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.ManagedGrant, error) {
		var g access.ManagedGrant
		var op string
		var startsOnIssue bool
		var applicableDay string
		var now time.Time
		e := row.Scan(&g.ID, &g.Subject, &g.Role, &g.Scope, &g.Fields, &g.Revision, &g.Source, &g.Purpose, &g.From, &g.Until, &op, &g.BoundTarget, &g.Denied, &g.PayScope, &g.Attribution, &g.HRService, &g.TargetLabel, &startsOnIssue, &now, &applicableDay)
		m.protectOriginalPath(g.PayScope)
		r, s, f := m.binding(g.Role, g.Scope, g.Fields)
		switch {
		case op == "revoke":
			g.State = "revoked"
		case g.Until != nil && !now.Before(*g.Until):
			g.State = "expired"
		case r.Disabled || r.Inactive || s.Disabled || f.Disabled || m.roleUnavailable(r, applicableDay) ||
			!slices.ContainsFunc(r.Actions, func(action string) bool { return purposeFor(action) == g.Purpose }):
			g.State = "disabled"
		case !startsOnIssue && g.From != nil && now.Before(*g.From):
			g.State = "future"
		default:
			g.State = "active"
		}
		return g, e
	})
}
func (m *manager) mandates(subject string) ([]access.Mandate, error) {
	rows, e := m.tx.Query(m.ctx, `SELECT m.id::text,m.owner_id::text,m.rights,coalesce(live.config_id,m.role_id)::text,(CASE WHEN m.scope_id=issued.scope_id THEN coalesce(pub.scope_id,m.scope_id) ELSE m.scope_id END)::text,coalesce(pub.fields_id,m.fields_id)::text,m.max_proxy_days,m.valid_until,access.salary_selection_value(m.instance_id,m.salary_selection_id),access.attribution_selection_value(m.instance_id,m.attribution_selection_id),`+m.serviceOriginalSQL(false)+`,m.revoked_at IS NOT NULL,
 (SELECT r.recorded_at FROM access.management_receipt r WHERE r.instance_id=m.instance_id AND r.target_id=m.id AND r.subject_id=m.principal_id AND r.operation='mandate.issue'),statement_timestamp()
 FROM access.management_mandate m JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(m.instance_id,'role',m.role_id)
 LEFT JOIN access.management_publication issued ON (issued.instance_id,issued.kind,issued.version_id)=(m.instance_id,'role',m.role_id)
 LEFT JOIN access.role_period live ON (live.instance_id,live.role_id)=(m.instance_id,origin.definition_id)
 AND live.period @> (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date AND m.revoked_at IS NULL AND (m.valid_until IS NULL OR m.valid_until>statement_timestamp())
 LEFT JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(m.instance_id,'role',live.config_id)
 WHERE m.instance_id=$1 AND m.principal_id=$2 ORDER BY m.id`, m.instance, subject)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.Mandate, error) {
		var v access.Mandate
		var now time.Time
		l := &v.Limit
		e := r.Scan(&v.ID, &l.Owner, &l.Rights, &l.Role, &l.Scope, &l.Fields, &l.MaxProxyDays, &l.Until, &l.PayScope, &l.Attribution, &l.HRService, &v.Revoked, &v.IssuedAt, &now)
		m.protectOriginalPath(l.PayScope)
		v.State = m.mandateState(v, now)
		return v, e
	})
}
func (m *manager) canDelegate(l access.ManagementLimit, accountOwner string) bool {
	if m.root {
		return true
	}
	if accountOwner != l.Owner {
		return false
	}
	t := m.terms(access.ManagedGrant{Role: l.Role, Scope: l.Scope, Fields: l.Fields, Until: l.Until, Attribution: l.Attribution, HRService: l.HRService, PayScope: l.PayScope}, l.Owner)
	return m.permits("delegate", accountOwner, func(c app.ManagementCeiling) bool {
		return c.Covers(t) && c.AllowsDelegation(l.Rights, l.MaxProxyDays)
	})
}
func (m *manager) controls(a access.ManagedAccount, right string) (bool, error) {
	if a.ID == m.actor || m.isAdministrator(a.ID) || !m.ownerScope(right, a.Owner) {
		return false, nil
	}
	if m.root {
		return true, nil
	}
	var outside bool
	if e := m.tx.QueryRow(m.ctx, `SELECT EXISTS(SELECT FROM access.person_grant WHERE instance_id=$1 AND principal_id=$2 AND NOT denied AND (expires_at IS NULL OR expires_at>clock_timestamp())
 UNION ALL SELECT FROM access.employment_grant WHERE instance_id=$1 AND principal_id=$2 AND (expires_at IS NULL OR expires_at>clock_timestamp())

 UNION ALL SELECT FROM access.offer_grant WHERE instance_id=$1 AND principal_id=$2 AND (expires_at IS NULL OR expires_at>clock_timestamp()))`, m.instance, a.ID).Scan(&outside); e != nil || outside {
		return false, e
	}
	gs, e := m.grants(a.ID, "", "")
	if e != nil {
		return false, e
	}
	for _, g := range gs {
		if !g.Denied && (g.State == "active" || g.State == "future") && !m.allowedTerm(right, m.terms(g, a.Owner)) {
			return false, nil
		}
	}
	caps, e := m.ceilings(a.ID)
	if e != nil {
		return false, e
	}
	for _, c := range caps {
		if !m.canDelegate(c.ManagementLimit, a.Owner) {
			return false, nil
		}
	}
	return true, nil
}
func (m *manager) options(a access.ManagedAccount, area string) ([]string, error) {
	out := []string{}
	if area == "accounts" {
		for _, right := range []string{"account", "credential"} {
			ok, e := m.controls(a, right)
			if e != nil {
				return nil, e
			}
			if ok {
				out = append(out, right)
			}
		}
	}
	if a.ID != m.actor && a.ID != m.protected {
		for _, right := range areaRights["grants"] {
			if (right != "delegate" || a.ID != m.builtin) && m.ownerScope(right, a.Owner) {
				out = append(out, right)
			}
		}
	}
	return out, nil
}
func (m *manager) view(q access.ManagementQuery) (v access.ManagementView, err error) {
	for _, r := range app.ManagementRights {
		if m.permits(r, "", nil) {
			v.Rights = append(v.Rights, r)
		}
	}
	if q.Area == "context" {
		v.CanReadObjectCatalog = m.root
		return v, nil
	}
	if !m.areaOK(q.Area) {
		return v, managementDenied()
	}
	if strings.HasPrefix(q.Object, "new-") {
		switch q.Area + "/" + q.Object {
		case "accounts/new-account":
			if !m.permits("account", "", nil) {
				return v, managementDenied()
			}
		case "roles/new-role", "roles/new-scope", "roles/new-fields":
			if !m.permits(policyRight(strings.TrimPrefix(q.Object, "new-")), "", nil) {
				return v, managementDenied()
			}
		default:
			return v, managementDenied()
		}
	} else if q.Object != "" && (q.Area != "roles" || !foundation.ValidID(q.Object)) {
		return v, managementDenied()
	}
	if err = m.prepare(); err != nil {
		return v, err
	}
	// The diagnostic panel displays the account owner, but the only
	// people it uses are the matches loaded in inquire.
	ownersOnly := q.Area == "accounts" || q.Area == "grants" && (q.Subject == "" || q.Filters || q.Panel == "diagnosis")
	if err = m.directory(ownersOnly); err != nil {
		return v, err
	}
	// Use the selected subject's ownership for version and target choices.
	if q.Area == "grants" && q.Subject != "" && !m.root {
		if !foundation.ValidID(q.Subject) {
			return v, managementDenied()
		}
		target, e := m.account(q.Subject)
		if e != nil {
			return v, e
		}
		if !m.ownerScope("assign", target.Owner) && !m.ownerScope("delegate", target.Owner) {
			return v, managementDenied()
		}
		m.caps = slices.DeleteFunc(slices.Clone(m.caps), func(c app.ManagementCeiling) bool { return c.Owner != target.Owner })
	}
	if q.Area == "grants" && m.permits("delegate", "", nil) {
		v.SuggestedProxyDays = m.proxyDays
		for _, c := range m.caps {
			if slices.Contains(c.Rights, "delegate") && c.MaxProxyDays > 0 && (v.SuggestedProxyDays == 0 || c.MaxProxyDays < v.SuggestedProxyDays) {
				v.SuggestedProxyDays = c.MaxProxyDays
			}
		}
	}
	// The returned role bindings and management date must still agree after the final session wait.
	m.protectSelection(nil)
	v.Today = m.today
	if q.Area == "roles" && q.Object != "" {
		for _, d := range m.schedules[q.Object] {
			if m.definitionVisible(d, "role") {
				v.RoleRecords = append(v.RoleRecords, d)
			}
		}
	}
	for _, t := range m.targets {
		if (t.Kind == "bu" || t.Kind == "instance") && slices.ContainsFunc(areaRights[q.Area], func(r string) bool { return m.ownerScope(r, t.ID) }) {
			for _, r := range app.ManagementRights {
				if m.ownerScope(r, t.ID) {
					t.Options = append(t.Options, r)
				}
			}
			v.Owners = append(v.Owners, t)
		}
		if q.Area != "accounts" && slices.ContainsFunc(areaRights[q.Area], func(r string) bool {
			return m.permits(r, "", func(c app.ManagementCeiling) bool { return c.TargetID == t.ID && c.TargetKind == t.Kind })
		}) && (t.Kind != "instance" || m.root) {
			if t.Kind == "instance" {
				t.Name = "国家/地区目录"
				t.Options = nil
			}
			v.Targets = append(v.Targets, t)
		}
	}
	if q.Area == "roles" || q.Area == "grants" && q.Choices && q.Subject != "" {
		for _, d := range m.versions {
			if d.Kind == "role" {
				if m.roleRepresentative(d.DefinitionID).ID != d.ID {
					continue
				}
				if q.Area == "grants" && (d.EffectiveOn == "" || d.EffectiveOn > m.today || d.Inactive) {
					continue
				}
			}
			if slices.ContainsFunc(areaRights[q.Area], func(r string) bool { return m.definitionVisible(d, r) }) {
				for _, r := range app.ManagementRights {
					if r == "delegate" && d.Kind == "role" && app.RootBusiness(m.versions[definitionKey{"scope", d.Scope}], d, m.versions[definitionKey{"fields", d.Fields}]) {
						continue
					}
					if m.definitionVisible(d, r) {
						d.Options = append(d.Options, r)
					}
				}
				if d.Kind == "role" {
					d.ConfigID, d.ID = d.ID, d.DefinitionID
					d.Number = m.roleHeads[d.DefinitionID]
					d.Disabled = d.Disabled || d.Inactive || d.EffectiveOn == ""
				}
				v.Versions = append(v.Versions, d)
			}
		}
		for _, a := range app.ManagementCatalog() {
			if m.permits("role", "", func(c app.ManagementCeiling) bool { return slices.Contains(c.Actions, a.Key) }) {
				v.Actions = append(v.Actions, a)
			}
		}
		for _, fields := range []struct {
			all   []string
			dst   *[]string
			write bool
		}{{app.DelegableReadFields(), &v.Read, false}, {app.DelegableWriteFields(), &v.Write, true}} {
			for _, f := range fields.all {
				if !slices.Contains(*fields.dst, f) && m.permits("policy", "", func(c app.ManagementCeiling) bool {
					if fields.write {
						return slices.Contains(c.Write, f)
					}
					return slices.Contains(c.Read, f)
				}) {
					*fields.dst = append(*fields.dst, f)
				}
			}
		}
	}
	if q.Object != "" && !strings.HasPrefix(q.Object, "new-") && !slices.ContainsFunc(v.Versions, func(d access.Definition) bool { return d.ID == q.Object }) {
		return v, managementDenied()
	}
	if q.Area != "roles" && q.Object == "" {
		identityQuery := q
		if q.Subject != "" {
			identityQuery.Search, identityQuery.State, identityQuery.Owner = "", "", ""
		}
		v.Accounts, err = m.accounts(identityQuery)
		if err != nil {
			return v, err
		}
		for i, a := range v.Accounts {
			// Only account maintenance uses the policy number for concurrency.
			// A partial grant listing must not expose changes to other assignments.
			if q.Area == "grants" {
				v.Accounts[i].Revision = 0
			}
			// Expose required-target controls only in the selected account. The candidate list contains identity and status.
			if a.ID == q.Subject {
				v.Accounts[i].BuiltinSecurityAdmin = a.ID == m.builtin
				v.Accounts[i].GrantReadable = m.ownerScope("assign", a.Owner) || m.ownerScope("delegate", a.Owner)
				v.Accounts[i].Options, err = m.options(a, q.Area)
				if err != nil {
					return v, err
				}
			}
		}
	}
	if q.Subject != "" {
		if !foundation.ValidID(q.Subject) || !slices.ContainsFunc(v.Accounts, func(a access.ManagedAccount) bool { return a.ID == q.Subject }) {
			return v, managementDenied()
		}
		a, err := m.account(q.Subject)
		if err != nil {
			return v, err
		}
		if q.Area == "grants" {
			if err = m.grantWorkspace(q, a, &v); err != nil {
				return v, err
			}
		}

	}
	sort.Slice(v.Versions, func(i, j int) bool {
		a, b := v.Versions[i], v.Versions[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Number != b.Number {
			return a.Number > b.Number
		}
		return a.ID < b.ID
	})
	if q.Subject == "" && q.Object == "" {
		if q.Area == "roles" {
			v.Versions = slices.DeleteFunc(v.Versions, func(d access.Definition) bool {
				return (q.VersionKind != "" && d.Kind != q.VersionKind) || !strings.Contains(strings.ToLower(d.Name), strings.ToLower(q.Search))
			})
			v.Total = len(v.Versions)
		} else {
			v.Total = len(v.Accounts)
		}
		start, end, page := window(q, v.Total)
		v.Page = page
		if q.Area == "roles" {
			v.Versions = v.Versions[start:end]
		} else {
			v.Accounts = v.Accounts[start:end]
			if q.Area == "grants" {
				if err = m.countVisibleGrants(v.Accounts); err != nil {
					return v, err
				}
				v.Versions, v.Targets = nil, nil
			}
		}
	} else if q.Subject != "" {
		v.Accounts = slices.DeleteFunc(v.Accounts, func(a access.ManagedAccount) bool { return a.ID != q.Subject })
	}
	if q.Area != "grants" && (q.Subject != "" || q.Object != "") {
		v.Events, err = m.events(q, v)
		if err == nil && q.Panel == "events" {
			err = pageManagementEvents(q, v.Events, &v)
		}
	}
	if err == nil && q.Area == "roles" && q.Panel == "references" {
		var d access.Definition
		for _, def := range v.Versions {
			if def.ID == q.Object {
				d = def
				break
			}
		}
		if d.ID == "" {
			return v, managementDenied()
		}
		v.Impact, v.Total, v.Page, err = m.versionImpact(d, q)
	}
	return v, err
}
func (m *manager) events(q access.ManagementQuery, v access.ManagementView) ([]access.ManagementEvent, error) {
	ids := []string{}
	var selectedVersion *access.Definition
	switch q.Area {
	case "roles":
		for i := range v.Versions {
			d := &v.Versions[i]
			if d.ID == q.Object {
				selectedVersion = d
				ids = append(ids, d.ID)
				break
			}
		}
	case "accounts":
		if q.Subject != "" {
			ids = append(ids, q.Subject)
		}
	case "grants":
		for _, g := range v.Grants {
			ids = append(ids, g.ID)
		}
		for _, d := range v.Mandates {
			ids = append(ids, d.ID)
		}
	}
	rows, e := m.tx.Query(m.ctx, `SELECT coalesce(h.previous_owner::text,''),coalesce(h.assigned_owner::text,''),e.event_id::text,coalesce(p.login,h.operator_name,''),obj.id,
 CASE WHEN e.action='admin.handover.end' THEN e.action ELSE h.operation END,h.reason,e.occurred_at,h.request_id::text,
 coalesce(prior.config_id::text,''),coalesce(prior.effective_on::text,''),coalesce(prior.inactive,false),
 coalesce(rh.config_id::text,''),coalesce(rh.effective_on::text,''),coalesce(rh.inactive,false)
 FROM access.management_receipt h JOIN access.security_event e USING(instance_id,request_id)
 LEFT JOIN access.role_record_history rh ON rh.instance_id=h.instance_id AND rh.request_id=h.request_id AND e.action='version.publish.role'
 LEFT JOIN access.policy_version rv ON (rv.instance_id,rv.kind,rv.version_id)=(rh.instance_id,'role',rh.config_id)
 LEFT JOIN LATERAL (SELECT old.config_id,old.effective_on,old.inactive FROM access.role_record_history old
   JOIN access.policy_version cfg ON (cfg.instance_id,cfg.kind,cfg.version_id)=(old.instance_id,'role',old.config_id)
   WHERE old.instance_id=rh.instance_id AND old.record_id=rh.record_id AND cfg.version_no<rv.version_no
   ORDER BY cfg.version_no DESC LIMIT 1) prior ON true
 LEFT JOIN access.principal p ON (h.instance_id,h.actor_id)=(p.instance_id,p.principal_id)
 CROSS JOIN LATERAL (SELECT CASE WHEN h.operation LIKE 'role.%' AND e.action='version.publish.role' THEN h.target_id::text WHEN e.action LIKE 'version.%' OR e.action LIKE 'assignment.%' THEN e.reason_code
 WHEN e.action='admin.handover.end' THEN e.target_subject_id::text ELSE h.target_id::text END AS id) obj
 WHERE h.instance_id=$1 AND obj.id=ANY($2::text[]) AND ($3='' OR h.request_id::text=$3) ORDER BY h.receipt_order DESC,e.occurred_at DESC,e.event_id`, m.instance, ids, q.Request)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.ManagementEvent, error) {
		var event access.ManagementEvent
		var beforeID, beforeDay, afterID, afterDay string
		var beforeInactive, afterInactive bool
		err := row.Scan(&event.PreviousOwner, &event.AssignedOwner, &event.ID, &event.Actor, &event.Target, &event.Operation, &event.Reason, &event.At, &event.Request, &beforeID, &beforeDay, &beforeInactive, &afterID, &afterDay, &afterInactive)
		for _, owner := range []*string{&event.PreviousOwner, &event.AssignedOwner} {
			if *owner != "" && !m.ownerScope("account", *owner) && !m.ownerScope("credential", *owner) {
				*owner = ""
			}
		}
		// Version identities are immutable. Use the definition named by this event,
		// even when a newer version is now available or this one has been disabled.
		switch event.Operation {
		case "role.add", "role.correct", "role.delete":
			event.Summary = "角色生效记录"
			event.Before = m.roleHistoryLabel(beforeID, beforeDay, beforeInactive)
			if event.Operation == "role.delete" {
				event.After = "已删除"
			} else {
				event.After = m.roleHistoryLabel(afterID, afterDay, afterInactive)
			}
		case "version.publish":
			if selectedVersion != nil && selectedVersion.ID == event.Target {
				if selectedVersion.Kind == "role" {
					event.Summary = "原角色配置"
					event.After = m.versions[definitionKey{"role", event.Target}].Name
				} else {
					event.Summary = "版本"
					event.After = fmt.Sprintf("%s · V%d", selectedVersion.Name, selectedVersion.Number)
				}
			}
		case "version.disable":
			event.Summary, event.Before, event.After = "版本状态", "可用", "已停用"
		case "account.disable":
			event.Summary, event.Before, event.After = "账号状态", "启用", "停用"
		case "account.enable":
			event.Summary, event.Before, event.After = "账号状态", "停用", "启用"
		}
		return event, err
	})
}
func (s *Store) ManagementView(ctx context.Context, c access.Credentials, q access.ManagementQuery) (v access.ManagementView, err error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return v, e
	}
	defer tx.Rollback(ctx)
	m, g, e := s.manager(ctx, tx, c, nil)
	if e != nil {
		return v, e
	}
	m.checking = true
	m.showStatutoryLabels = m.root && q.Area != "accounts"
	v, e = m.view(q)
	if e != nil {
		return access.ManagementView{}, e
	}
	// A migrated policy version can be shared by country and non-country roles.
	// Grant details follow their own binding. A shared version shows common fields.
	countryOnly := map[string]bool{}
	registerBinding := func(role, fields string) bool {
		actions := m.versions[definitionKey{"role", role}].Actions
		country := slices.ContainsFunc(actions, func(a string) bool { return strings.HasPrefix(a, "country.") })
		allCountry, seen := countryOnly[fields]
		countryOnly[fields] = country && (!seen || allCountry)
		return country
	}
	for i := range v.Grants {
		grant := &v.Grants[i]
		country := registerBinding(grant.ConfigID, grant.Fields)
		def := m.versions[definitionKey{"fields", grant.Fields}]
		grant.Read, grant.Write = publicPolicyFields(def.Read, country), publicPolicyFields(def.Write, country)
	}
	for _, mandate := range v.Mandates {
		registerBinding(mandate.Limit.ConfigID, mandate.Limit.Fields)
	}
	for i := range v.Versions {
		def := &v.Versions[i]
		// Grant details can append an original scope after the choices
		// have been collected. Redact once, after both projections are complete.
		if def.Kind == "scope" {
			if app.StatutoryScope(def.TargetKind) {
				if !m.root {
					def.StatutoryAt = ""
				}
				if !m.root || !m.hasTarget(def.TargetKind, def.ID) {
					def.TargetID = ""
					def.StatutoryPersonID = ""
				}
				if !m.hasTarget("person", string(def.StatutoryPersonID)) {
					def.StatutoryPersonID = ""
				}
			}
			switch def.TargetKind {
			case access.DirectHireScope, access.AdditionalJobScope:
				if !m.hasTarget(def.TargetKind, def.TargetID) {
					def.HirePersonID, def.HireEmployerID, def.HireDepartmentID = "", "", ""
				}
			case "person":
				if !m.hasTarget(def.TargetKind, def.TargetID) {
					def.TargetID = ""
				}
			}
		}
		if def.Kind == "fields" {
			country, bound := countryOnly[def.ID]
			// In the policy editor nameEn is an explicit country field. Only
			// legacy or shared bindings need the old cross-object suppression.
			if !bound && m.published[definitionKey{"fields", def.ID}] {
				country = true
			}
			def.Read, def.Write = publicPolicyFields(def.Read, country), publicPolicyFields(def.Write, country)
		}
	}
	// The workspace may keep only a subset of preloaded scope choices.
	for _, target := range v.Targets {
		m.useTarget(target.Kind, target.ID)
	}
	if err = m.finish(g); err != nil {
		return access.ManagementView{}, err
	}
	return v, nil
}

func publicPolicyFields(fields []string, country bool) []string {
	return slices.DeleteFunc(slices.Clone(fields), func(field string) bool {
		return field == "englishName" || field == "nameEn" && !country
	})
}

func areaFor(op string) string {
	switch strings.Split(op, ".")[0] {
	case "version", "role":
		return "roles"
	case "grant", "mandate":
		return "grants"
	default:
		return "accounts"
	}
}
