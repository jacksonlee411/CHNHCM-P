package postgres

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

// Resolve each event against the immutable revision written by its request, including its predecessor.
func (m *manager) describeEvents(events []access.ManagementEvent, grants []access.ManagedGrant, mandates []access.Mandate, owner string) error {
	if len(events) == 0 {
		return nil
	}
	byRequest := map[string]*access.ManagementEvent{}
	ids := make([]string, 0, len(events))
	for i := range events {
		e := &events[i]
		byRequest[e.Request] = e
		ids = append(ids, e.Request)
	}
	terms := map[string]access.ManagedGrant{}
	for _, g := range grants {
		terms[g.ID] = g
	}
	rows, err := m.tx.Query(m.ctx, `SELECT r.request_id::text,r.grant_id::text,r.role_id::text,r.scope_id::text,r.fields_id::text,
 coalesce(p.role_id::text,''),coalesce(p.scope_id::text,''),coalesce(p.fields_id::text,'')
 FROM access.grant_revision r LEFT JOIN access.grant_revision p ON p.instance_id=r.instance_id AND p.grant_id=r.grant_id AND p.revision=r.revision-1
 WHERE r.instance_id=$1 AND r.request_id=ANY($2::uuid[])`, m.instance, ids)
	if err != nil {
		return err
	}
	type bindingRevision struct{ Request, ID, Role, Scope, Fields, PreviousRole, PreviousScope, PreviousFields string }
	revisions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[bindingRevision])
	if err != nil {
		return err
	}
	for _, rev := range revisions {
		e := byRequest[rev.Request]
		original, ok := terms[rev.ID]
		if !ok || e.Target != rev.ID {
			continue
		}
		describe := func(r, s, f string) (string, error) {
			if r == "" {
				return "", nil
			}
			g := original
			g.Role, g.Scope, g.Fields = r, s, f
			if !m.allowedTerm("assign", m.terms(g, owner)) {
				return "", nil
			}
			if err := m.describeQueryTarget(&g); err != nil {
				return "", err
			}
			role, scope, _ := m.binding(r, s, f)
			e.Summary = fmt.Sprintf("%s / %s / %s", role.Name, m.scopeLabel(scope), grantSource(g.Source))
			if g.Denied {
				e.Summary = "显式拒绝 · " + e.Summary
			}
			return m.grantLabel(g), nil
		}
		e.Before, err = describe(rev.PreviousRole, rev.PreviousScope, rev.PreviousFields)
		if err != nil {
			return err
		}
		e.After, err = describe(rev.Role, rev.Scope, rev.Fields)
		if err != nil {
			return err
		}
		if e.Operation == "grant.revoke" && e.After != "" {
			e.After = "已撤销"
			if original.Denied {
				e.After = "已移除拒绝"
			}
		}
	}
	for i := range events {
		e := &events[i]
		if !strings.HasPrefix(e.Operation, "mandate.") {
			continue
		}
		for _, d := range mandates {
			if d.ID == e.Target {
				l := d.Limit
				if err := m.tx.QueryRow(m.ctx, "SELECT role_id::text,scope_id::text,fields_id::text FROM access.management_mandate WHERE instance_id=$1 AND id=$2", m.instance, d.ID).Scan(&l.Role, &l.Scope, &l.Fields); err != nil {
					return err
				}
				if !m.canDelegate(l, owner) {
					break
				}
				summary := m.mandateLabel(l)
				e.Summary = m.targetLabel(l.Owner) + " / " + m.versions[definitionKey{"role", l.Role}].Name
				if e.Operation == "mandate.revoke" {
					e.Before = summary
					e.After = "已撤销"
				} else {
					e.After = summary
				}
				break
			}
		}
	}
	return nil
}

// The read and the locked disable command compute the same effective references.
// A restricted reference prevents issuing a token. Only permitted identities and counts enter the view.
func (m *manager) versionImpact(d access.Definition, q access.ManagementQuery) (*access.VersionImpact, int, int, error) {
	impact := &access.VersionImpact{}
	complete := !d.Disabled
	accounts, err := m.accounts(access.ManagementQuery{Area: "grants"})
	if err != nil {
		return nil, 0, 0, err
	}
	owners := map[string]access.ManagedAccount{}
	for _, a := range accounts {
		owners[a.ID] = a
	}
	grants, err := m.grants("", d.Kind, d.ID)
	if err != nil {
		return nil, 0, 0, err
	}
	affected := map[string]bool{}
	var parts []string
	for _, g := range grants {
		a, ok := owners[g.Subject]
		visible := ok && m.ownerScope("assign", a.Owner) && m.allowedTerm("assign", m.terms(g, a.Owner))
		live := g.State == "active" || g.State == "future" || d.Kind == "role" && g.State == "disabled"
		if live {
			if !visible || a.ID == m.actor || a.ID == m.protected {
				complete = false
			}
			if visible {
				impact.Grants++
				affected[a.ID] = true
				parts = append(parts, fmt.Sprintf("g/%s/%d/%s", g.ID, g.Revision, g.State))
			}
		}
		if visible && (q.State != "impact" || live) {
			m.protectGrantState(g)
			if err := m.describeQueryTarget(&g); err != nil {
				return nil, 0, 0, err
			}
			impact.References = append(impact.References, access.VersionReference{ID: g.ID, Subject: a.ID, Account: a.Login, Kind: "grant", State: g.State, Summary: m.grantLabel(g)})
		}
	}
	rows, err := m.tx.Query(m.ctx, `SELECT m.id::text,m.principal_id::text,m.owner_id::text,m.rights,
 coalesce(p.config_id,m.role_id)::text,CASE WHEN m.scope_id=issued.scope_id THEN coalesce(pub.scope_id,m.scope_id) ELSE m.scope_id END::text,
 coalesce(pub.fields_id,m.fields_id)::text,m.max_proxy_days,m.valid_until,access.salary_selection_value(m.instance_id,m.salary_selection_id),access.attribution_selection_value(m.instance_id,m.attribution_selection_id),`+m.serviceOriginalSQL(false)+`,coalesce(p.inactive,false)
 FROM access.management_mandate m JOIN access.policy_version origin ON (origin.instance_id,origin.kind,origin.version_id)=(m.instance_id,'role',m.role_id)
 LEFT JOIN access.management_publication issued ON (issued.instance_id,issued.kind,issued.version_id)=(m.instance_id,'role',m.role_id)
 LEFT JOIN access.role_period p ON (p.instance_id,p.role_id)=(m.instance_id,origin.definition_id) AND p.period @> (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
 LEFT JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(m.instance_id,'role',p.config_id)
 WHERE m.instance_id=$1 AND m.revoked_at IS NULL AND (m.valid_until IS NULL OR m.valid_until>clock_timestamp())
 AND (CASE $2 WHEN 'role' THEN origin.definition_id WHEN 'scope' THEN CASE WHEN m.scope_id=issued.scope_id THEN coalesce(pub.scope_id,m.scope_id) ELSE m.scope_id END
 WHEN 'fields' THEN coalesce(pub.fields_id,m.fields_id) END)=$3::uuid`, m.instance, d.Kind, d.ID)
	if err != nil {
		return nil, 0, 0, err
	}
	type ref struct {
		id, subject string
		inactive    bool
		limit       access.ManagementLimit
	}
	refs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ref, error) {
		var x ref
		l := &x.limit
		err := row.Scan(&x.id, &x.subject, &l.Owner, &l.Rights, &l.Role, &l.Scope, &l.Fields, &l.MaxProxyDays, &l.Until, &l.PayScope, &l.Attribution, &l.HRService, &x.inactive)
		m.protectOriginalPath(l.PayScope)
		return x, err
	})
	if err != nil {
		return nil, 0, 0, err
	}
	for _, x := range refs {
		a, ok := owners[x.subject]
		visible := ok && m.ownerScope("delegate", a.Owner) && m.canDelegate(x.limit, a.Owner)
		if !visible || x.subject == m.actor {
			complete = false
		}
		if visible {
			l := x.limit
			m.protectSelection(l.Until)
			state := "active"
			if x.inactive || m.roleUnavailable(m.versions[definitionKey{"role", l.Role}], m.today) {
				state = "disabled"
			}
			impact.Mandates++
			affected[a.ID] = true
			parts = append(parts, "m/"+x.id)
			impact.References = append(impact.References, access.VersionReference{ID: x.id, Subject: x.subject, Account: a.Login, Kind: "mandate", State: state, Summary: m.mandateLabel(l)})
		}
	}
	if d.Kind == "scope" || d.Kind == "fields" {
		future, tokens, allVisible, err := m.futurePolicyReferences(d, owners)
		if err != nil {
			return nil, 0, 0, err
		}
		complete = complete && allVisible
		parts = append(parts, tokens...)
		counted := map[string]bool{}
		for _, ref := range impact.References {
			if ref.State == "active" || ref.State == "future" || ref.Kind == "mandate" {
				counted[ref.ID] = true
			}
		}
		for _, ref := range future {
			if counted[ref.ID] {
				continue
			}
			counted[ref.ID] = true
			affected[ref.Subject] = true
			if ref.Kind == "mandate" {
				impact.Mandates++
			} else {
				impact.Grants++
			}
			impact.References = slices.DeleteFunc(impact.References, func(r access.VersionReference) bool { return r.ID == ref.ID })
			impact.References = append(impact.References, ref)
		}
	}
	impact.Accounts = len(affected)
	if complete {
		sort.Strings(parts)
		sum := sha256.Sum256([]byte(d.Kind + "/" + d.ID + "\n" + strings.Join(parts, "\n")))
		impact.Token = hex.EncodeToString(sum[:])
	}
	sort.Slice(impact.References, func(i, j int) bool {
		a, b := impact.References[i], impact.References[j]
		if a.Account != b.Account {
			return a.Account < b.Account
		}
		return a.ID < b.ID
	})
	if q.Search != "" {
		impact.References = slices.DeleteFunc(impact.References, func(r access.VersionReference) bool {
			return !strings.Contains(strings.ToLower(r.Account+" "+r.Summary), strings.ToLower(q.Search))
		})
	}
	total := len(impact.References)
	q = locate(q, impact.References, func(r access.VersionReference) string { return r.ID })
	start, end, page := window(q, total)
	impact.References = impact.References[start:end]
	return impact, total, page, nil
}

// A scheduled role can introduce a policy dependency before the personal grant ends.
// Include this in retirement review even if a different policy applies on today's date.
func (m *manager) futurePolicyReferences(d access.Definition, owners map[string]access.ManagedAccount) ([]access.VersionReference, []string, bool, error) {
	rows, err := m.tx.Query(m.ctx, `SELECT 'grant',a.grant_id::text,a.principal_id::text,b.role_id::text,b.scope_id::text,b.fields_id::text,
 a.source,a.purpose,a.valid_from,a.valid_until,NULL::text[],NULL::text,0,b.period::text,access.salary_selection_value(t.instance_id,t.salary_selection_id),access.attribution_selection_value(a.instance_id,a.attribution_selection_id),`+m.serviceOriginalSQL(true)+`
 FROM access.grant_configuration_period b JOIN access.grant_assignment a USING(instance_id,grant_id) LEFT JOIN access.query_target t USING(instance_id,grant_id)
 WHERE b.instance_id=$1 AND b.operation<>'revoke' AND lower(b.period)>(statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
 AND (b.valid_until IS NULL OR b.valid_from<b.valid_until)
 AND (CASE $2 WHEN 'scope' THEN b.scope_id ELSE b.fields_id END)=$3::uuid
 UNION ALL SELECT 'mandate',m.id::text,m.principal_id::text,b.config_id::text,s.version_id::text,coalesce(b.fields_id,m.fields_id)::text,
 '','',NULL,m.valid_until,m.rights,m.owner_id::text,m.max_proxy_days,b.period::text,access.salary_selection_value(m.instance_id,m.salary_selection_id),access.attribution_selection_value(m.instance_id,m.attribution_selection_id),`+m.serviceOriginalSQL(false)+`
 FROM access.management_mandate m JOIN access.role_binding_period b ON (b.instance_id,b.original_id)=(m.instance_id,m.role_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(m.instance_id,'scope',CASE WHEN m.scope_id=b.original_scope THEN b.scope_id ELSE m.scope_id END)
 WHERE m.instance_id=$1 AND m.revoked_at IS NULL AND lower(b.period)>(statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
 AND (m.valid_until IS NULL OR m.valid_until>(lower(b.period)::timestamp AT TIME ZONE 'Asia/Shanghai'))
 AND (CASE $2 WHEN 'scope' THEN s.version_id ELSE coalesce(b.fields_id,m.fields_id) END)=$3::uuid
 ORDER BY 1,2,14`, m.instance, d.Kind, d.ID)
	if err != nil {
		return nil, nil, false, err
	}
	defer rows.Close()
	var references []access.VersionReference
	var tokens []string
	complete := true
	for rows.Next() {
		var kind, period string
		var g access.ManagedGrant
		var l access.ManagementLimit
		var owner *string
		if err := rows.Scan(&kind, &g.ID, &g.Subject, &g.Role, &g.Scope, &g.Fields, &g.Source, &g.Purpose, &g.From, &g.Until, &l.Rights, &owner, &l.MaxProxyDays, &period, &g.PayScope, &g.Attribution, &g.HRService); err != nil {
			return nil, nil, false, err
		}
		m.protectOriginalPath(g.PayScope)
		a, known := owners[g.Subject]
		visible := known && m.ownerScope("assign", a.Owner) && m.allowedTerm("assign", m.terms(g, a.Owner))
		summary := m.grantLabel(g)
		if kind == "mandate" {
			l.Attribution, l.HRService = g.Attribution, g.HRService
			l.PayScope = g.PayScope
			l.Role, l.Scope, l.Fields, l.Owner, l.Until = g.Role, g.Scope, g.Fields, *owner, g.Until
			visible = known && m.ownerScope("delegate", a.Owner) && m.canDelegate(l, a.Owner)
			summary = m.mandateLabel(l)
		}
		if !visible || g.Subject == m.actor || g.Subject == m.protected {
			complete = false
		}
		if visible {
			references = append(references, access.VersionReference{ID: g.ID, Subject: g.Subject, Account: a.Login, Kind: kind, State: "future", Summary: summary})
			tokens = append(tokens, strings.Join([]string{kind, g.ID, g.Role, g.Scope, g.Fields, period}, "/"))
		}
	}
	return references, tokens, complete, rows.Err()
}
