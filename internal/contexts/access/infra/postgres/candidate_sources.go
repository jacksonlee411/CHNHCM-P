package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// Start with assignments, including the ones that an accidental inner join
// would lose. Reconstruct role periods independently of the consumption view.
// A stopped role and a revoked grant legitimately contribute no rows.
const candidateSources = `WITH periods AS (
 SELECT instance_id,role_id,config_id,inactive,effective_on,
 lead(effective_on) OVER(PARTITION BY instance_id,role_id ORDER BY effective_on) AS until
 FROM access.role_record WHERE instance_id=$1
)
SELECT a.grant_id::text,a.purpose,coalesce(b.operation,''),coalesce(op.action,''),
 greatest(CASE WHEN i.starts_on_issue THEN NULL ELSE a.valid_from END,
 d.effective_on::timestamp AT TIME ZONE 'Asia/Shanghai'),
 least(a.valid_until,d.until::timestamp AT TIME ZONE 'Asia/Shanghai'),
 coalesce(d.inactive,false) OR r.disabled_at IS NOT NULL OR s.disabled_at IS NOT NULL OR f.disabled_at IS NOT NULL,
 b.grant_id IS NULL OR issued.grant_id IS NULL OR original.version_id IS NULL OR
 (ri.role_id IS NOT NULL AND (d.config_id IS NULL OR pub.version_id IS NULL OR base.version_id IS NULL)) OR
 r.version_id IS NULL OR s.version_id IS NULL OR f.version_id IS NULL OR cardinality(r.actions)=0 OR
 NOT EXISTS(SELECT FROM unnest(original.actions) x WHERE split_part(x,'.',1)=a.purpose) OR
 (a.purpose IN ('directory','employment','basepay') AND t.purpose IS DISTINCT FROM a.purpose)
 FROM access.grant_assignment a
 LEFT JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 LEFT JOIN access.grant_revision issued ON (issued.instance_id,issued.grant_id,issued.revision)=(a.instance_id,a.grant_id,1)
 LEFT JOIN access.assignment_input i ON (i.instance_id,i.request_id)=(a.instance_id,issued.request_id)
 LEFT JOIN access.query_target t ON (t.instance_id,t.grant_id)=(a.instance_id,a.grant_id)
 LEFT JOIN access.policy_version original ON (original.instance_id,original.kind,original.version_id)=(a.instance_id,'role',b.role_id)
 LEFT JOIN access.role_identity ri ON (ri.instance_id,ri.role_id)=(a.instance_id,original.definition_id)
 LEFT JOIN periods d ON (d.instance_id,d.role_id)=(a.instance_id,ri.role_id)
 LEFT JOIN access.management_publication base ON (base.instance_id,base.kind,base.version_id)=(a.instance_id,'role',b.role_id)
 LEFT JOIN access.management_publication pub ON (pub.instance_id,pub.kind,pub.version_id)=(a.instance_id,'role',d.config_id)
 LEFT JOIN access.policy_version r ON (r.instance_id,r.kind,r.version_id)=(a.instance_id,'role',coalesce(d.config_id,b.role_id))
 LEFT JOIN access.policy_version s ON (s.instance_id,s.kind,s.version_id)=(a.instance_id,'scope',CASE WHEN d.config_id IS NOT NULL AND b.scope_id=base.scope_id THEN pub.scope_id ELSE b.scope_id END)
 LEFT JOIN access.policy_version f ON (f.instance_id,f.kind,f.version_id)=(a.instance_id,'fields',coalesce(pub.fields_id,b.fields_id))
 LEFT JOIN LATERAL unnest(r.actions) op(action) ON split_part(op.action,'.',1)=a.purpose
 WHERE a.instance_id=$1 AND a.principal_id=$2 AND a.purpose IN ('directory','employment','basepay','payroll') AND ($3::text='' OR a.purpose=$3)`

type selectionWindow struct {
	grant, action string
	from, until   time.Time
}

func selectionTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}

var incompleteSources = errors.New("authorization sources incomplete")

func (g *guard) CheckCandidates(ctx context.Context) error {
	tx, ok := dbtx.From(ctx)
	if !ok || tx != g.tx || ctx.Value(guardContextKey{}) != g {
		return denied()
	}
	if g.censusChecked {
		return g.useFailure
	}
	rules, err := g.queryRules(ctx)
	if err != nil {
		return err
	}
	if err = g.checkSourceWindows(ctx, rules, ""); err != nil {
		return err
	}
	g.indexEmployment(rules)
	g.censusChecked = true
	return nil
}

func (g *guard) indexEmployment(rules []queryRule) {
	// Index only verified source rows, including future, disabled-by-time
	// and negative predicates. An unrestricted target must be considered
	// together with each explicitly named assignment, never as a fallback.
	g.employmentByPost = make(map[string][]queryRule)
	g.salaryByPost = make(map[string][]queryRule)
	for _, rule := range rules {
		if rule.action == "employment.read" {
			g.employmentByPost[rule.assignment] = append(g.employmentByPost[rule.assignment], rule)
		} else if strings.HasPrefix(rule.action, "basepay.") {
			g.salaryByPost[rule.assignment] = append(g.salaryByPost[rule.assignment], rule)
		}
	}
}

// An inquiry checks only its declared purpose. The live payroll census
// checks the complete four-purpose projection before any entry refusal.
func (g *guard) checkSourceWindows(ctx context.Context, rules []queryRule, only string) error {
	projection := make(map[selectionWindow]int)
	for _, r := range rules {
		if only != "" && purposeFor(r.action) != only {
			continue
		}
		projection[selectionWindow{r.grant, r.action, selectionTime(r.from), selectionTime(r.until)}]++
	}
	for _, w := range g.windows {
		if only == "" && purposeFor(w.permission.Action) == "payroll" {
			projection[selectionWindow{w.permission.ID, w.permission.Action, w.from.UTC(), w.until.UTC()}]++
		}
	}
	rows, err := g.tx.Query(ctx, candidateSources, g.p.InstanceID, g.p.ID, only)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var grant, purpose, operation, action string
		var from, until *time.Time
		var inactive, missing bool
		if err = rows.Scan(&grant, &purpose, &operation, &action, &from, &until, &inactive, &missing); err != nil {
			return err
		}
		if operation == "revoke" {
			continue
		}
		// A complete dated version may introduce or remove a purpose.
		// The original issue must still contain it. Any unexpected row
		// in the expanded projection is rejected below.
		if !missing && action == "" {
			continue
		}
		if missing || purposeFor(action) != purpose {
			return incompleteSources
		}
		if inactive {
			continue
		}
		k := selectionWindow{grant, action, selectionTime(from), selectionTime(until)}
		if projection[k] != 1 {
			return incompleteSources
		}
		delete(projection, k)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(projection) != 0 {
		return incompleteSources
	}
	return nil
}
