package postgres

import (
	"slices"
	"strconv"
	"strings"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (m *manager) sourceAssignmentTerms(id string, protect bool) ([]access.TermIdentity, error) {
	if id != "" && !foundation.ValidID(id) || protect && id == "" ||
		m.store.EnterpriseID == nil || m.store.GrantTerms == nil {
		return nil, nil
	}
	enterprise, err := m.store.EnterpriseID(m.ctx)
	if err != nil || !foundation.ValidID(enterprise) {
		return nil, err
	}
	day := m.today
	if day == "" {
		day = time.Now().In(foundation.Shanghai).Format(time.DateOnly)
	}
	return m.store.GrantTerms(m.ctx, access.PayrollSourceScope, enterprise, id, day, protect)
}

func (m *manager) actualSourceAssignment(id string) (bool, error) {
	if !foundation.ValidID(id) {
		return false, nil
	}
	rows, err := m.sourceAssignmentTerms(id, true)
	return len(rows) == 1 && rows[0].ID == id && foundation.ValidID(rows[0].Version), err
}

func (m *manager) sourceAssignmentCandidates(search string, page int) ([]access.QueryCandidate, int, error) {
	if !m.permits("policy", "", nil) && !m.permits("role", "", nil) {
		return nil, 0, managementDenied()
	}
	// Exact original lookup is useful when one person has several 0-number
	// assignments. Apply the same scope before returning anything about it.
	exact := strings.TrimSpace(search)
	if foundation.ValidID(exact) {
		search = ""
	} else {
		exact = ""
	}
	if m.root {
		terms, err := m.sourceAssignmentTerms(exact, false)
		if err != nil {
			return nil, 0, err
		}
		return m.sourceAssignmentProjection(terms, search, page)
	}
	var terms []access.TermIdentity
	seen := map[string]bool{}
	for _, cap := range m.caps {
		if cap.TargetKind != access.PayrollSourceScope || seen[cap.TargetID] || exact != "" && exact != cap.TargetID {
			continue
		}
		seen[cap.TargetID] = true
		same := func(v app.ManagementCeiling) bool {
			return v.TargetKind == cap.TargetKind && v.TargetID == cap.TargetID
		}
		if !m.permits("policy", "", same) && !m.permits("role", "", same) {
			continue
		}
		items, err := m.sourceAssignmentTerms(cap.TargetID, false)
		if err != nil {
			return nil, 0, err
		}
		terms = append(terms, items...)
	}
	slices.SortFunc(terms, func(a, b access.TermIdentity) int { return strings.Compare(a.ID, b.ID) })
	return m.sourceAssignmentProjection(terms, search, page)
}

func (m *manager) sourceAssignmentProjection(terms []access.TermIdentity, search string, page int) ([]access.QueryCandidate, int, error) {
	rows, total, err := m.queryTermCandidates(terms, search, page, false)
	for i := range rows {
		// The security scope picker only needs to distinguish the main and
		// concurrent assignments. The server resolves the real revision again.
		rows[i].TermIdentity = access.TermIdentity{ID: rows[i].ID, Record: rows[i].Record}
	}
	return rows, total, err
}

// Only the assignments named by existing scopes appear in ordinary workspace
// reads. The scope picker has its own filtered and paginated lookup.
func (m *manager) sourceAssignmentsByPerson() (map[string][]access.TermIdentity, error) {
	allowed := map[string]bool{}
	for _, cap := range m.caps {
		if cap.TargetKind == access.PayrollSourceScope && (cap.Until == nil || time.Now().Before(*cap.Until)) {
			allowed[cap.TargetID] = true
		}
	}
	seen := map[string]bool{}
	out := make(map[string][]access.TermIdentity)
	for key, scope := range m.versions {
		if scope.Kind != "scope" || scope.TargetKind != access.PayrollSourceScope || seen[scope.TargetID] ||
			!m.published[key] || !m.root && !allowed[scope.TargetID] {
			continue
		}
		seen[scope.TargetID] = true
		items, err := m.sourceAssignmentTerms(scope.TargetID, false)
		if err != nil {
			return nil, err
		}
		for _, term := range items {
			out[term.Person] = append(out[term.Person], term)
		}
	}
	return out, nil
}

func sourceAssignmentLabel(term access.TermIdentity, person access.QueryCandidate) access.Target {
	post := "主岗"
	if term.Record != 0 {
		post = "兼岗"
	}
	return access.Target{Kind: access.PayrollSourceScope, ID: term.ID, Code: person.Number,
		Name: person.Name + " · " + post + " " + strconv.Itoa(term.Record) + " · 任职标识 " + term.ID}
}
