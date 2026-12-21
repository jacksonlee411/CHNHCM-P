package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type readScope struct{ action, kind, id string }
type readBucket struct{ grants []access.Grant }
type readGrantIndex map[readScope]*readBucket

func organizationRead(action string) bool {
	switch action {
	case "bu.read", "bu.reference.read", "department.read", "department.reference.read":
		return true
	}
	return false
}

// The guard discards this index every time the active window changes.
func indexReadGrants(grants []access.Grant) readGrantIndex {
	index := readGrantIndex{}
	for _, grant := range grants {
		if !organizationRead(grant.Action) {
			continue
		}
		k := readScope{grant.Action, grant.ScopeKind, grant.ScopeID}
		if index[k] == nil {
			index[k] = &readBucket{}
		}
		index[k].grants = append(index[k].grants, grant)
	}
	return index
}

// Bucket identity is local to one policy snapshot. Never use an object ID
// alone to reuse a decision across management moves or a change of action.
type readMatch struct {
	action  string
	buckets [3]*readBucket
}

func (index readGrantIndex) match(in access.Intent, day string) readMatch {
	m := readMatch{action: in.Action}
	if !validIntentScope(in, day) {
		return m
	}
	bu, dept := in.BUID, ""
	if target := in.DepartmentTarget; target != nil {
		bu, dept = target.ScopeFact.ManagementBUID, target.DepartmentID
	}
	m.buckets[0] = index[readScope{in.Action, "enterprise", in.EnterpriseID}]
	if bu != "" {
		m.buckets[1] = index[readScope{in.Action, "bu", bu}]
	}
	if dept != "" {
		m.buckets[2] = index[readScope{in.Action, "department", dept}]
	}
	return m
}

func (m readMatch) decision(in access.Intent) access.Decision {
	var fields domain.FieldUnion
	for _, bucket := range m.buckets {
		if bucket == nil {
			continue
		}
		for _, grant := range bucket.grants {
			if matchesValidatedIntent(grant, in) {
				fields.Include(grant.ReadFields, grant.WriteFields, nil)
			}
		}
	}
	var d access.Decision
	d.Allowed, d.ReadFields, d.WriteFields = fields.Result(m.action)
	return d
}

// DecideReads rechecks each target under the held policy guard. Only field
// unions for identical matches are shared within this call; no proof is built.
func (g *guard) DecideReads(ctx context.Context, inputs []access.ReadIntent) (access.ReadDecisions, error) {
	defer foundation.BeginStage(ctx, "access.read_projection")()
	if err := g.refreshActions("bu.read", "bu.reference.read", "department.read", "department.reference.read"); err != nil {
		return access.ReadDecisions{}, err
	}
	if g.readIndex == nil {
		g.readIndex = indexReadGrants(g.grants)
	}
	unions := map[readMatch]int{}
	var at time.Time
	var day string
	results := access.ReadDecisions{Values: []access.Decision{}, Index: make([]int, 0, len(inputs))}
	for i, read := range inputs {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return access.ReadDecisions{}, err
			}
		}
		if !organizationRead(read.Action) || (read.Kind != "object" && read.Kind != "reference") {
			return access.ReadDecisions{}, errors.New("read projection does not accept command requirements")
		}
		in := read.Intent()
		if target := in.DepartmentTarget; target != nil && (at != target.ScopeFact.EvaluatedAt || day == "") {
			at = target.ScopeFact.EvaluatedAt
			day = at.In(foundation.Shanghai).Format(time.DateOnly)
		}
		key := g.readIndex.match(in, day)
		index, found := unions[key]
		if !found {
			index = len(results.Values)
			results.Values = append(results.Values, key.decision(in))
			unions[key] = index
		}
		if !g.boundary.IsZero() && results.Values[index].Allowed {
			decision := results.Values[index]
			decision.ReadFields = slices.Clone(decision.ReadFields)
			decision.WriteFields = slices.Clone(decision.WriteFields)
			if in.DepartmentTarget != nil {
				target := *in.DepartmentTarget
				in.DepartmentTarget = &target
			}
			g.checks = append(g.checks, func(current *guard) bool { return coversDecision(current.evaluate(in), decision) })
		}
		results.Index = append(results.Index, index)
	}
	if err := ctx.Err(); err != nil {
		return access.ReadDecisions{}, err
	}
	return results, nil
}
