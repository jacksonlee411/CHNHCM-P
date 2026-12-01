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
 SELECT refs.kind,refs.id FROM access.grant_assignment a JOIN access.query_target t USING(instance_id,grant_id)
 JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 CROSS JOIN LATERAL (VALUES ('role',b.role_id),('scope',b.scope_id),('fields',b.fields_id)) refs(kind,id)
 WHERE a.instance_id=$1 AND a.principal_id=$2 AND b.operation<>'revoke') ORDER BY v.kind COLLATE "C",v.version_id FOR SHARE`, g.p.InstanceID, g.p.ID)
	if err != nil {
		return nil, err
	}
	// A committed immediate grant has already started. Keep its recorded start
	// for audit, while explicit schedules and all expirations follow database time.
	rows, err := g.tx.Query(ctx, `SELECT q.action,q.scope_kind,q.scope_id::text,q.read_fields,q.person_ids::text[],coalesce(q.employer_id::text,''),coalesce(q.department_id::text,''),
 coalesce(q.assignment_id::text,''),coalesce(q.plan_id::text,''),q.denied,coalesce(q.source_version::text,''),coalesce(q.item_id::text,''),
 CASE WHEN original.command->>'StartsOnIssue'='true' THEN NULL ELSE q.valid_from END,q.valid_until
 FROM access.query_permission q JOIN access.grant_revision original ON (original.instance_id,original.grant_id,original.revision)=(q.instance_id,q.grant_id,1)
 WHERE q.instance_id=$1 AND q.principal_id=$2`, g.p.InstanceID, g.p.ID)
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
