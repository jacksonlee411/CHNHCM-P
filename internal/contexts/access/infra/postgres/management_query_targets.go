package postgres

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (s *Store) QueryTargets(ctx context.Context, c access.Credentials, subject, role, scopeID, fieldsID, search string, page int) (out access.QueryCandidates, err error) {
	// A partially built page must not reach any caller on error, including
	// a denied bulk selection or a failed final session check.
	defer func() {
		if err != nil {
			out = access.QueryCandidates{}
		}
	}()
	out.Page = page
	out.Rows = []access.QueryCandidate{}
	if page < 1 || page > 100000 || utf8.RuneCountInString(search) > 200 {
		return out, invalidManagement("请核对查询条件和页码")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	m, g, e := s.manager(ctx, tx, c, nil)
	if e != nil {
		return out, e
	}
	m.checking = true
	if role == "payroll-source-assignment-scope" && subject == "" {
		out.Rows, out.Total, e = m.sourceAssignmentCandidates(search, page)
	} else if (role == "person-scope" || role == access.BenefitEnrollmentScopeQuery) && subject == "" {
		if !m.permits("policy", "", nil) && !m.permits("role", "", nil) {
			return out, managementDenied()
		}
		kind := "person"
		if role == access.BenefitEnrollmentScopeQuery {
			kind = access.BenefitEnrollmentScope
		}
		var ids []string
		if !m.root {
			ids = []string{}
			for _, cap := range m.caps {
				if cap.TargetKind != kind || slices.Contains(ids, cap.TargetID) {
					continue
				}
				samePerson := func(c app.ManagementCeiling) bool { return c.TargetKind == kind && c.TargetID == cap.TargetID }
				if m.permits("policy", "", samePerson) || m.permits("role", "", samePerson) {
					ids = append(ids, cap.TargetID)
				}
			}
		}
		if ids == nil || len(ids) > 0 {
			out.Rows, out.Total, e = m.grantPeople(ids, search, (page-1)*20, 20, false)
		}
	} else {
		if !foundation.ValidID(role) || !foundation.ValidID(subject) {
			return out, managementDenied()
		}
		a, err := m.account(subject)
		if err != nil {
			return out, err
		}
		if a.ID == m.actor || a.ID == m.protected || !m.ownerScope("assign", a.Owner) {
			return out, managementDenied()
		}
		if e = m.prepare(); e != nil {
			return out, e
		}
		// The binding and ceiling refer to IDs. Do not load display labels
		// for unrelated scopes or apply those people's retention windows.
		r, err := m.issueRole("assign", a.Owner, role, scopeID, fieldsID, "")
		if err != nil {
			return out, err
		}
		role, scopeID, fieldsID = r.ID, r.Scope, r.Fields
		_, scope, f := m.binding(role, scopeID, fieldsID)
		purpose := app.QueryPurpose(r.Actions)
		if purpose == "" || app.PayDuty(r.Actions) || scope.TargetKind == "assignment_population" || r.Disabled || scope.Disabled || f.Disabled || !app.ValidPublication(r, scope, f) || !m.definitionVisible(r, "assign") || !m.definitionVisible(scope, "assign") || !m.definitionVisible(f, "assign") ||
			!m.permits("assign", a.Owner, func(cap app.ManagementCeiling) bool {
				terms := m.terms(access.ManagedGrant{Role: r.ID, Scope: scopeID, Fields: fieldsID, Purpose: purpose, Until: cap.Until}, a.Owner)
				return cap.Covers(terms)
			}) {
			return out, managementDenied()
		}
		out.Rows, out.Total, e = m.candidates(purpose, scope, search, "", page, false)
	}
	if e != nil {
		return out, e
	}
	return out, m.finish(g)
}

func (m *manager) candidates(purpose string, scope access.Definition, search, id string, page int, protect bool) ([]access.QueryCandidate, int, error) {
	today := m.today
	if purpose == "directory" {
		var ids []string
		if scope.TargetKind == "person" {
			ids = []string{scope.TargetID}
			if id != "" && id != scope.TargetID {
				return nil, 0, nil
			}
		} else if scope.TargetKind != "enterprise" {
			return nil, 0, nil
		}
		if id != "" {
			ids = []string{id}
		}
		return m.grantPeople(ids, search, (page-1)*20, 20, protect)
	}
	terms, e := m.store.GrantTerms(m.ctx, scope.TargetKind, scope.TargetID, id, today, protect)
	if e != nil || len(terms) == 0 {
		return []access.QueryCandidate{}, 0, e
	}
	return m.queryTermCandidates(terms, search, page, protect)
}

func (m *manager) queryTermCandidates(terms []access.TermIdentity, search string, page int, protect bool) ([]access.QueryCandidate, int, error) {
	if len(terms) == 0 {
		return []access.QueryCandidate{}, 0, nil
	}
	ids := make([]string, 0, len(terms))
	byPerson := map[string][]access.TermIdentity{}
	for _, t := range terms {
		if _, ok := byPerson[t.Person]; !ok {
			ids = append(ids, t.Person)
		}
		byPerson[t.Person] = append(byPerson[t.Person], t)
	}
	people, _, e := m.grantPeople(ids, search, 0, 0, protect)
	if e != nil {
		return nil, 0, e
	}
	out := []access.QueryCandidate{}
	total := 0
	for _, p := range people {
		for _, t := range byPerson[p.Person] {
			if total >= (page-1)*20 && len(out) < 20 {
				out = append(out, access.QueryCandidate{TermIdentity: t, Name: p.Name, Number: p.Number})
			}
			total++
		}
	}
	return out, total, nil
}

// A concrete source is resolved under the proposed scope both when offering an
// adoption and when saving it. The command locks the source in its transaction.
func (m *manager) queryCandidate(g access.ManagedGrant, protect bool) (*access.QueryCandidate, error) {
	if !foundation.ValidID(g.BoundTarget) {
		return nil, nil
	}
	scope := m.versions[definitionKey{"scope", g.Scope}]
	// Imported permissions use the instance plus their immutable original predicate.
	if scope.TargetKind == "instance" && (g.Source == "migration" || g.Source == "development") {
		scope.TargetKind = "enterprise"
	}
	rows, _, err := m.candidates(g.Purpose, scope, "", g.BoundTarget, 1, protect)
	if err != nil || len(rows) != 1 {
		return nil, err
	}
	return &rows[0], nil
}

func (m *manager) describeQueryTarget(g *access.ManagedGrant) error {
	if g.BoundTarget == "" {
		return nil
	}
	target, err := m.queryCandidate(*g, false)
	if err != nil {
		return err
	}
	if target == nil {
		g.TargetLabel = "原目标当前不可用"
	} else {
		g.QueryTarget = target.ID
		g.TargetLabel = queryLabel(*target)
	}
	return nil
}

func queryLabel(t access.QueryCandidate) string {
	label := strings.TrimSpace(t.Name + " " + t.Number)
	if t.From != "" {
		job := "主岗"
		if t.Record != 0 {
			job = "兼岗"
		}
		return label + " · " + job + " " + strconv.Itoa(t.Record) + " · " + t.DepartmentName + " " + t.From
	}
	return label
}

// Keep the earliest returned retention deadline through the final wait.
// This timestamp is internal to the owning domain and the management guard.
func (m *manager) grantPeople(ids []string, search string, offset, limit int, protect bool) ([]access.QueryCandidate, int, error) {
	matches, err := m.store.GrantPeople(m.ctx, m.instance, ids, search, offset, limit, protect)
	if err != nil {
		return nil, 0, err
	}
	m.retainThroughUse(matches.OrdinaryUntil)
	for i := range matches.Rows {
		matches.Rows[i].OrdinaryUntil = nil
	}
	return matches.Rows, matches.Total, nil
}

func (m *manager) retainThroughUse(until *time.Time) {
	if until != nil && (m.authorityUntil.IsZero() || until.Before(m.authorityUntil)) {
		m.authorityUntil = *until
	}
}
