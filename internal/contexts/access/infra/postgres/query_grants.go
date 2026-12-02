package postgres

import (
	"context"
	"slices"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type queryRule struct {
	action, scope, scopeID, employer, department, assignment, plan, source, item string
	ids, fields                                                                  []string
	deny                                                                         bool
	from, until                                                                  *time.Time
}

func (r queryRule) live(now time.Time) bool {
	return (r.from == nil || !now.Before(*r.from)) && (r.until == nil || now.Before(*r.until))
}

// Migrated employment predicates use the original request's department. A new
// grant retains both the actual assignment and today's delegable boundary.
func (r queryRule) matches(t access.QueryTerm, capability bool) bool {
	if r.assignment != "" && !(capability && t == (access.QueryTerm{})) && r.assignment != t.Assignment {
		return false
	}
	if r.ids != nil && !(capability && t.Person == "") && !slices.Contains(r.ids, t.Person) {
		return false
	}
	if r.employer != "" && !(capability && t.Employer == "") && r.employer != t.Employer {
		return false
	}
	if r.department != "" && !(capability && t.Department == "") && r.department != t.Department {
		return false
	}
	if capability && t.Assignment == "" && t.Person == "" && t.Employer == "" && t.Department == "" {
		return true
	}
	switch r.scope {
	case "instance", "enterprise":
		return true
	case "person":
		return r.scopeID == t.Person
	case "employer":
		return r.scopeID == t.Employer
	case "department":
		return r.scopeID == t.CurrentDepartment
	}
	return false
}

func directedFamily(p string) bool { return p == "directory" || p == "employment" || p == "basepay" }

func (g *guard) queryRules(ctx context.Context) ([]queryRule, error) {
	if g.queryLoaded {
		return g.query, nil
	}
	// Take the same ordered version locks as publication before reading any predicates.
	_, err := g.tx.Exec(ctx, `SELECT v.version_id FROM access.policy_version v WHERE v.instance_id=$1 AND (v.kind,v.version_id) IN (
 SELECT refs.kind,refs.id FROM access.grant_configuration_period b JOIN access.query_target t USING(instance_id,grant_id)
 CROSS JOIN LATERAL (VALUES ('role',b.role_id),('scope',b.scope_id),('fields',b.fields_id)) refs(kind,id)
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke') ORDER BY v.kind COLLATE "C",v.version_id FOR SHARE`, g.p.InstanceID, g.p.ID)
	if err != nil {
		return nil, err
	}
	// A committed immediate grant has already started. Keep its recorded start
	// for audit, while explicit schedules and all expirations follow database time.
	rows, err := g.tx.Query(ctx, `SELECT op.action,s.scope_kind,s.scope_id::text,f.read_fields,t.person_ids::text[],coalesce(t.employer_id::text,''),coalesce(t.department_id::text,''),
 coalesce(t.assignment_id::text,''),coalesce(t.plan_id::text,''),t.denied,coalesce(t.source_version::text,''),coalesce(t.item_id::text,''),
 b.valid_from,b.valid_until
 FROM access.grant_configuration_period b JOIN access.query_target t USING(instance_id,grant_id)
 JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(b.instance_id,'role',b.role_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(b.instance_id,'scope',b.scope_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(b.instance_id,'fields',b.fields_id)
 CROSS JOIN LATERAL unnest(r.actions) op(action)
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke' AND b.purpose=t.purpose
 AND r.disabled_at IS NULL AND s.disabled_at IS NULL AND f.disabled_at IS NULL`, g.p.InstanceID, g.p.ID)
	if err != nil {
		return nil, err
	}
	g.query, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (queryRule, error) {
		var r queryRule
		e := row.Scan(&r.action, &r.scope, &r.scopeID, &r.fields, &r.ids, &r.employer, &r.department, &r.assignment, &r.plan, &r.deny, &r.source, &r.item, &r.from, &r.until)
		return r, e
	})
	if err == nil {
		g.queryLoaded = true
	}
	return g.query, err
}

func queryGuard(ctx context.Context, tx pgx.Tx, subject string) (*guard, error) {
	g, ok := ctx.Value(guardContextKey{}).(*guard)
	if !ok || g.p.ID != subject || g.tx.Conn() != tx.Conn() {
		return nil, foundation.Fail(403, "ACCESS_DENIED", "查询需要当前会话授权")
	}
	return g, nil
}

func hasQueryWindow(rules []queryRule) bool {
	return slices.ContainsFunc(rules, func(r queryRule) bool {
		return r.until != nil || r.deny && r.from != nil
	})
}

func (g *guard) rememberQuery(rules []queryRule, check func(time.Time) bool) {
	if hasQueryWindow(rules) {
		g.queryChecks = append(g.queryChecks, check)
	}
}

func (s *Store) EmploymentQuery(ctx context.Context, tx pgx.Tx, actor, action string, t access.QueryTerm, capability bool, fields ...string) (bool, error) {
	g, e := queryGuard(ctx, tx, actor)
	if e != nil {
		return false, e
	}
	rules, e := g.queryRules(ctx)
	if e != nil {
		return false, e
	}
	var match []queryRule
	for _, r := range rules {
		if r.action == "employment."+action && r.matches(t, capability) && domain.ContainsAll(r.fields, []string{"arrangement", "basis"}) && domain.ContainsAll(r.fields, fields) {
			match = append(match, r)
		}
	}
	live := func(now time.Time) bool {
		return slices.ContainsFunc(match, func(r queryRule) bool { return r.live(now) })
	}
	allowed := live(g.now)
	if allowed {
		g.rememberQuery(match, live)
	}
	return allowed, nil
}

func salaryRights(rules []queryRule, now time.Time) access.BasePayRights {
	out := access.BasePayRights{Plans: map[string]bool{}}
	for _, r := range rules {
		if !r.live(now) {
			continue
		}
		switch strings.TrimPrefix(r.action, "basepay.") {
		case "read":
			out.Read = true
		case "history":
			out.History = true
		case "first":
			out.First = true
		case "adjust":
			out.Adjust = true
		case "correct":
			out.Correct = true
		case "withdraw":
			out.Withdraw = true
		case "use":
			if r.plan == "" {
				out.UseAll = true
			} else {
				out.Plans[r.plan] = true
			}
		}
	}
	return out
}

func directoryGrants(rules []queryRule, now time.Time) []access.PersonGrant {
	var grants []access.PersonGrant
	for _, r := range rules {
		if r.action != "directory.read" || !r.live(now) {
			continue
		}
		v := access.PersonGrant{Action: "read", Purpose: "directory", Fields: r.fields, IDs: r.ids, Denied: r.deny, Source: r.source, ItemID: r.item}
		if r.until != nil {
			v.Expires = *r.until
		}
		grants = append(grants, v)
	}
	return grants
}
