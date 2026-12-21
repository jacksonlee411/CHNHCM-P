package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (g *guard) PlanReads(ctx context.Context, enterprise string, at time.Time, action access.ReadAction) (access.ReadPlan, error) {
	return g.planReads(ctx, enterprise, at, action, nil)
}

func (g *guard) PlanBUQuery(ctx context.Context, enterprise string, at time.Time, sameResult func(access.ReadPlan) bool) (access.ReadPlan, error) {
	if sameResult == nil {
		return access.ReadPlan{}, errors.New("BU query requires result validation")
	}
	return g.planReads(ctx, enterprise, at, access.BURead, sameResult)
}

func (g *guard) planReads(ctx context.Context, enterprise string, at time.Time, action access.ReadAction, sameResult func(access.ReadPlan) bool) (access.ReadPlan, error) {
	if err := ctx.Err(); err != nil {
		return access.ReadPlan{}, err
	}
	if !foundation.ValidID(enterprise) || at.IsZero() || !slices.Contains([]access.ReadAction{access.DepartmentRead, access.DepartmentReference, access.DepartmentHistory, access.DepartmentExport, access.BURead, access.BUReference}, action) {
		return access.ReadPlan{}, errors.New("invalid read plan purpose")
	}
	if err := g.refreshActions(string(action)); err != nil {
		return access.ReadPlan{}, err
	}
	p := g.projectReads(enterprise, at, action)
	if !g.boundary.IsZero() {
		used := snapshotPlan(p)
		if sameResult != nil {
			g.buReadPlans = append(g.buReadPlans, buQueryUse{used, sameResult})
		} else {
			g.checks = append(g.checks, func(current *guard) bool {
				return coversPlan(current.projectReads(enterprise, at, action), used)
			})
		}
	}
	return p, nil
}

func (g *guard) projectReads(enterprise string, at time.Time, action access.ReadAction) access.ReadPlan {
	p := access.ReadPlan{Origin: g, Instance: g.p.InstanceID, Enterprise: enterprise, Subject: g.p.ID, Session: g.p.SessionID, Day: at.In(foundation.Shanghai).Format("2006-01-02"), At: at, Action: action, Fields: map[string]access.ReadSet{}}
	add := func(s access.ReadSet, grant access.Grant) access.ReadSet {
		switch grant.ScopeKind {
		case "enterprise":
			s.All = true
		case "bu":
			s.BUs = append(s.BUs, grant.ScopeID)
		case "department":
			s.Departments = append(s.Departments, grant.ScopeID)
		}
		return s
	}
	for _, grant := range g.grants {
		if grant.Action != string(action) {
			continue
		}
		if grant.ScopeKind == "enterprise" && grant.ScopeID != enterprise {
			continue
		}
		if !slices.Contains([]string{"enterprise", "bu", "department"}, grant.ScopeKind) || grant.ScopeKind == "department" && !strings.HasPrefix(string(action), "department.") {
			continue
		}
		p.Allowed = add(p.Allowed, grant)
		for _, field := range grant.ReadFields {
			if field == "nameEn" || field == "englishName" {
				continue
			}
			p.Fields[field] = add(p.Fields[field], grant)
		}
	}
	canonical := func(s access.ReadSet) access.ReadSet {
		slices.Sort(s.BUs)
		s.BUs = slices.Compact(s.BUs)
		slices.Sort(s.Departments)
		s.Departments = slices.Compact(s.Departments)
		return s
	}
	p.Allowed = canonical(p.Allowed)
	for k, v := range p.Fields {
		p.Fields[k] = canonical(v)
	}
	return p
}

func (g *guard) DecidePlan(ctx context.Context, p access.ReadPlan, r access.ReadIntent) (access.Decision, error) {
	if err := ctx.Err(); err != nil {
		return access.Decision{}, err
	}
	if p.Origin != g || p.Instance != g.p.InstanceID || p.Subject != g.p.ID || p.Session != g.p.SessionID || p.Enterprise != r.EnterpriseID || string(p.Action) != r.Action || !slices.Contains([]string{"object", "reference"}, r.Kind) {
		return access.Decision{}, errors.New("read plan binding differs")
	}
	// Project rows from one immutable plan. Creation and terminal validation
	// cover the whole plan, including all intervening changes. Rows are not
	// separate authorizations and must not issue per-row clock queries.
	if err := g.useFailure; err != nil {
		return access.Decision{}, err
	}
	out := access.Decision{ReadFields: []string{}, WriteFields: []string{}}
	if !validIntentScope(r.Intent(), p.Day) {
		return out, nil
	}
	bu, department := r.BUID, ""
	if r.DepartmentTarget != nil {
		if r.DepartmentTarget.ScopeFact.EvaluatedAt != p.At {
			return out, nil
		}
		bu, department = r.DepartmentTarget.ScopeFact.ManagementBUID, r.DepartmentTarget.DepartmentID
	}
	out.Allowed = p.Allowed.Contains(bu, department)
	if out.Allowed {
		out.ReadFields = make([]string, 0, len(p.Fields))
		for field, set := range p.Fields {
			if set.Contains(bu, department) {
				out.ReadFields = append(out.ReadFields, field)
			}
		}
	}
	slices.Sort(out.ReadFields)
	return out, nil
}

// An M02 read plan is a union per disclosed field. Unlike a command it
// does not require a single grant to supply all independently readable fields.
func coversPlan(live, used access.ReadPlan) bool {
	covers := func(current, old access.ReadSet) bool {
		return current.All || !old.All && domain.ContainsAll(current.BUs, old.BUs) && domain.ContainsAll(current.Departments, old.Departments)
	}
	if !covers(live.Allowed, used.Allowed) {
		return false
	}
	for name, set := range used.Fields {
		if !covers(live.Fields[name], set) {
			return false
		}
	}
	return true
}

func snapshotPlan(p access.ReadPlan) access.ReadPlan {
	clone := func(s access.ReadSet) access.ReadSet {
		s.BUs = slices.Clone(s.BUs)
		s.Departments = slices.Clone(s.Departments)
		return s
	}
	p.Allowed = clone(p.Allowed)
	fields := make(map[string]access.ReadSet, len(p.Fields))
	for name, set := range p.Fields {
		fields[name] = clone(set)
	}
	p.Fields = fields
	return p
}

// ReadFixedDepartments uses a plan to constrain the SQL query, then binds
// its projection only to the captured identities. An unselected department
// changing visibility cannot change membership in a fixed export.
func (g *guard) ReadFixedDepartments(ctx context.Context, enterprise string, at time.Time, capture func(access.ReadPlan) ([]access.DepartmentTarget, error)) ([]access.Decision, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !foundation.ValidID(enterprise) || at.IsZero() || capture == nil {
		return nil, errors.New("invalid fixed department read")
	}
	if err := g.refreshActions(string(access.DepartmentRead)); err != nil {
		return nil, err
	}
	p := g.projectReads(enterprise, at, access.DepartmentRead)
	next := g.boundary
	targets, err := capture(snapshotPlan(p))
	if err != nil {
		return nil, err
	}
	if !next.Equal(g.boundary) || len(targets) == 0 {
		return nil, access.ErrReadScopeChanged
	}
	out := make([]access.Decision, 0, len(targets))
	for _, target := range targets {
		r := access.ReadIntent{Action: string(access.DepartmentRead), Kind: "object", EnterpriseID: enterprise, DepartmentTarget: &target}
		d, err := g.DecidePlan(ctx, p, r)
		if err != nil {
			return nil, err
		}
		if !d.Allowed {
			return nil, foundation.Fail(403, "ACCESS_DENIED", "当前授权不允许读取所选部门")
		}
		if !next.IsZero() {
			used := d
			used.ReadFields = slices.Clone(d.ReadFields)
			in := r.Intent()
			g.checks = append(g.checks, func(current *guard) bool { return coversDecision(current.evaluate(in), used) })
		}
		out = append(out, d)
	}
	return out, nil
}
