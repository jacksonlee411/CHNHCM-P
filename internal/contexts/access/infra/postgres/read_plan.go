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
	if err := g.refresh(); err != nil {
		return access.ReadPlan{}, err
	}
	p, used := g.projectReads(enterprise, at, action, sameResult == nil && !g.boundary.IsZero())
	if sameResult != nil && !g.boundary.IsZero() {
		g.buReadPlans = append(g.buReadPlans, buQueryUse{snapshotPlan(p), sameResult})
	} else {
		g.retainReadProjection(used, enterprise)
	}
	return p, nil
}

func (g *guard) projectReads(enterprise string, at time.Time, action access.ReadAction, collectGrants bool) (access.ReadPlan, []access.Grant) {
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
	var used []access.Grant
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
		if collectGrants {
			used = append(used, grant)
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
	return p, used
}

func (g *guard) DecidePlan(ctx context.Context, p access.ReadPlan, r access.ReadIntent) (access.Decision, error) {
	if err := ctx.Err(); err != nil {
		return access.Decision{}, err
	}
	if p.Origin != g || p.Instance != g.p.InstanceID || p.Subject != g.p.ID || p.Session != g.p.SessionID || p.Enterprise != r.EnterpriseID || string(p.Action) != r.Action || !slices.Contains([]string{"object", "reference"}, r.Kind) {
		return access.Decision{}, errors.New("read plan binding differs")
	}
	// Recheck time-sensitive plans. Timeless row projections need no
	// separate clock round trip. The owner always validates before delivery.
	if err := g.refresh(); err != nil {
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

// A broader grant can keep a compiled read projection valid. Newly eligible
// rows cannot enter this fixed plan. BU selections use sameResult separately.
func (g *guard) retainReadProjection(used []access.Grant, enterprise string) {
	if len(used) == 0 {
		return
	}
	g.checks = append(g.checks, func(current *guard) bool {
		for _, old := range used {
			if !slices.ContainsFunc(current.grants, func(live access.Grant) bool {
				covers := live.ScopeKind == "enterprise" && live.ScopeID == enterprise || live.ScopeKind == old.ScopeKind && live.ScopeID == old.ScopeID
				return covers && live.Action == old.Action && domain.ContainsAll(live.ReadFields, old.ReadFields)
			}) {
				return false
			}
		}
		return true
	})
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
