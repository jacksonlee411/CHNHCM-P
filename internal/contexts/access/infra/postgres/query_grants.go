package postgres

import (
	"context"
	"slices"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type queryRule struct {
	payScope                                                                     *access.PayScope
	actions, write                                                               []string
	imported                                                                     bool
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
	case "assignment_population":
		return r.payScope != nil && r.payScope.PlanMode == "none" && t.Assignment != ""
	}
	return false
}

func directedFamily(p string) bool { return p == "directory" || p == "employment" || p == "basepay" }

func (g *guard) queryRules(ctx context.Context) ([]queryRule, error) {
	if g.queryLoaded {
		return g.query, nil
	}
	// Take the same ordered version locks as publication before reading any predicates.
	// Select directed grants before resolving their role periods, then materialize the distinct version keys.
	_, err := g.tx.Exec(ctx, `WITH version_keys AS MATERIALIZED (
 SELECT DISTINCT refs.kind,refs.id FROM access.grant_configuration_period b
 CROSS JOIN LATERAL (VALUES ('role',b.role_id),('scope',b.scope_id),('fields',b.fields_id)) refs(kind,id)
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke'
 AND b.grant_id=ANY(ARRAY(
  SELECT t.grant_id FROM access.query_target t JOIN access.grant_assignment a USING(instance_id,grant_id)
  WHERE t.instance_id=$1 AND a.principal_id=$2
 ))
)
SELECT v.version_id FROM version_keys k JOIN access.policy_version v
 ON (v.instance_id,v.kind,v.version_id)=($1,k.kind,k.id)
ORDER BY v.kind COLLATE "C",v.version_id FOR SHARE OF v`, g.p.InstanceID, g.p.ID)
	if err != nil {
		return nil, err
	}
	// A committed immediate grant has already started. Keep its recorded start
	// for audit, while explicit schedules and all expirations follow database time.
	// Resolve this principal's targets and their recorded selections once before expanding role actions.
	rows, err := g.tx.Query(ctx, `WITH bindings AS MATERIALIZED (
 SELECT b.instance_id,b.grant_id,b.role_id,b.scope_id,b.fields_id,b.valid_from,b.valid_until,b.purpose
 FROM access.grant_configuration_period b
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke'
), targets AS MATERIALIZED (
 SELECT b.instance_id,b.role_id,b.scope_id,b.fields_id,b.valid_from,b.valid_until,
 t.person_ids,t.employer_id,t.department_id,t.assignment_id,t.plan_id,t.denied,t.source_version,t.item_id,
 access.salary_selection_value(t.instance_id,t.salary_selection_id) AS pay_scope,
 coalesce(sc.plan_mode='none',false) AS population,a.source IN ('migration','development') AS imported
 FROM bindings b JOIN access.query_target t USING(instance_id,grant_id)
 JOIN access.grant_assignment a USING(instance_id,grant_id)
 LEFT JOIN access.salary_selection sc ON (sc.instance_id,sc.selection_id)=(t.instance_id,t.salary_selection_id)
 WHERE b.purpose=t.purpose
)
SELECT op.action,s.scope_kind,s.scope_id::text,f.read_fields,t.person_ids::text[],coalesce(t.employer_id::text,''),coalesce(t.department_id::text,''),
 coalesce(t.assignment_id::text,''),coalesce(t.plan_id::text,''),t.denied,coalesce(t.source_version::text,''),coalesce(t.item_id::text,''),
 t.valid_from,t.valid_until,t.pay_scope,r.actions,f.write_fields,t.imported
 FROM targets t JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(t.instance_id,'role',t.role_id)
 JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(t.instance_id,'scope',t.scope_id)
 JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(t.instance_id,'fields',t.fields_id)
 CROSS JOIN LATERAL unnest(r.actions) op(action)
 WHERE (s.scope_kind='assignment_population')=t.population
 AND r.disabled_at IS NULL AND s.disabled_at IS NULL AND f.disabled_at IS NULL`, g.p.InstanceID, g.p.ID)
	if err != nil {
		return nil, err
	}
	g.query, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (queryRule, error) {
		var r queryRule
		e := row.Scan(&r.action, &r.scope, &r.scopeID, &r.fields, &r.ids, &r.employer, &r.department, &r.assignment, &r.plan, &r.deny, &r.source, &r.item, &r.from, &r.until, &r.payScope, &r.actions, &r.write, &r.imported)
		return r, e
	})
	if err == nil {
		g.queryLoaded = true
	}
	return g.query, err
}

func queryGuard(ctx context.Context, tx pgx.Tx, subject string) (*guard, error) {
	g, ok := ctx.Value(guardContextKey{}).(*guard)
	if !ok || g.p.ID != subject {
		return nil, foundation.Fail(403, "ACCESS_DENIED", "查询需要当前会话授权")
	}
	if err := g.checkBinding(ctx, tx); err != nil {
		return nil, err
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

// M04 supplies one assignment's current department and grade. The same
// department tree is reused for all assignments read in this transaction.
func (s *Store) matchesResponsibility(ctx context.Context, g *guard, scope *access.PayScope, t access.QueryTerm) (bool, error) {
	if t.CurrentDay == "" || t.CurrentDepartment == "" || len(scope.Grades) > 0 && !app.ContainsScopeID(scope.Grades, t.CurrentGrade) {
		return false, nil
	}
	key := [2]string{t.CurrentDay, t.CurrentDepartment}
	path, ok := g.departmentPaths[key]
	if !ok {
		var err error
		path, err = s.DepartmentLineage(ctx, t.CurrentDepartment, t.CurrentDay)
		if err != nil {
			return false, err
		}
		if g.departmentPaths == nil {
			g.departmentPaths = make(map[[2]string][]string)
		}
		g.departmentPaths[key] = path
	}
	return len(path) != 0 && app.IncludesDepartment(scope.Departments, t.CurrentDepartment, path, false), nil
}

func (g *guard) rememberManagementDay() {
	if g.managementDayChecked {
		return
	}
	g.managementDayChecked = true
	day := g.now.In(foundation.Shanghai).Format(time.DateOnly)
	g.queryChecks = append(g.queryChecks, func(now time.Time) bool { return now.In(foundation.Shanghai).Format(time.DateOnly) == day })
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
		if r.action == "employment."+action && domain.ContainsAll(r.fields, []string{"arrangement", "basis"}) && domain.ContainsAll(r.fields, fields) {
			// A department denial not matching today can become relevant
			// before delivery. Keep all other predicates intact.
			if !r.matches(t, capability) && !(t.DepartmentIsCurrent && r.possibleDepartmentDeny(t)) {
				continue
			}
			if r.scope == "assignment_population" && !(capability && t == (access.QueryTerm{})) {
				ok, err := s.matchesResponsibility(ctx, g, r.payScope, t)
				if err != nil {
					return false, err
				}
				if !ok {
					continue
				}
				g.rememberManagementDay()
			}
			match = append(match, r)
		}
	}
	return g.authorizeEmployment(match, t, capability), nil
}

// The integration build can advance the department calendar independently
// of session and grant expiry. Production always uses the database instant.
func (g *guard) departmentDay(now time.Time) string {
	if g.departmentCalendar != nil {
		return g.departmentCalendar(now)
	}
	return now.In(foundation.Shanghai).Format(time.DateOnly)
}

func (g *guard) authorizeEmployment(match []queryRule, t access.QueryTerm, capability bool) bool {
	concrete := !(capability && t == (access.QueryTerm{}))
	dated := func(r queryRule) bool {
		return concrete && (r.scope == "department" || t.DepartmentIsCurrent && r.department != "")
	}
	department := slices.ContainsFunc(match, dated)
	// CurrentDay is the actual lookup day, including when the guard was
	// acquired before midnight. A dated historical segment is never redated.
	allowed := func(now time.Time, final bool) bool {
		allow := false
		for _, r := range match {
			if !r.live(now) {
				continue
			}
			if dated(r) {
				valid := completeDepartment(t) && (!t.DepartmentIsCurrent || t.Department == t.CurrentDepartment) &&
					(!final || g.departmentDay(now) == t.CurrentDay)
				if !valid {
					if r.deny {
						return false
					}
					continue
				}
				if r.deny && !r.matches(t, capability) {
					continue
				}
			}
			if r.deny {
				return false
			}
			allow = true
		}
		return allow
	}
	if !allowed(g.now, false) {
		return false
	}
	if department || hasQueryWindow(match) {
		g.queryChecks = append(g.queryChecks, func(now time.Time) bool { return allowed(now, true) })
	}
	return true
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
