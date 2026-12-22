package postgres

import (
	"context"
	"time"
	"unicode/utf8"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// BenefitEnrollmentNames is called only with the already authorized
// enrollment identities. Keep the matching set's retention window through
// the last session wait for the directory and for a single person's record.
func (s *Store) BenefitEnrollmentNames(ctx context.Context, instance string, ids []string, search string, offset, limit int, protect bool) (access.QueryCandidates, error) {
	g, _ := ctx.Value(guardContextKey{}).(*guard)
	tx, ok := dbtx.From(ctx)
	if g == nil || g.store != s || !ok || g.tx != tx || instance != s.Instance || len(ids) == 0 || s.GrantPeople == nil {
		return access.QueryCandidates{}, managementDenied()
	}
	matches, err := s.GrantPeople(ctx, instance, ids, search, offset, limit, protect)
	if err != nil {
		return access.QueryCandidates{}, err
	}
	if until := matches.OrdinaryUntil; until != nil {
		deadline := *until
		g.queryChecks = append(g.queryChecks, func(now time.Time) bool { return now.Before(deadline) })
	}
	return matches, nil
}

// BenefitEnrollmentPeople supplies the M13 directory from currently granted
// identities, after rechecking the read grant for each candidate person.
func (s *Store) BenefitEnrollmentPeople(ctx context.Context, cred access.Credentials, search string, page int) (access.BenefitEnrollmentPeoplePage, error) {
	if page < 1 || page > 100000 || utf8.RuneCountInString(search) > 200 {
		return access.BenefitEnrollmentPeoplePage{}, foundation.Fail(422, "BENEFIT_ENROLLMENT_PEOPLE_QUERY", "请核对查询条件和页码")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	defer tx.Rollback(ctx)
	authorized, err := s.Guard(ctx, tx, cred)
	if err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	g := authorized.(*guard)
	ctx = dbtx.With(g.Bind(ctx), tx)
	if s.EnterpriseID == nil || s.GrantPeople == nil {
		return access.BenefitEnrollmentPeoplePage{}, foundation.Fail(503, "BENEFIT_ENROLLMENT_PEOPLE_UNAVAILABLE", "暂时无法查询福利参与人员")
	}
	enterprise, err := s.EnterpriseID(ctx)
	if err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	g.sourceEnterprise = enterprise
	ids, err := g.benefitEnrollmentPersonIDs(ctx, enterprise)
	if err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	out := access.BenefitEnrollmentPeoplePage{Page: page, Rows: []access.BenefitEnrollmentPersonOption{}}
	if len(ids) > 0 {
		const size = 20
		matches, err := s.BenefitEnrollmentNames(ctx, s.Instance, ids, search, (page-1)*size, size, false)
		if err != nil {
			return access.BenefitEnrollmentPeoplePage{}, err
		}
		out.Total = matches.Total
		for _, row := range matches.Rows {
			out.Rows = append(out.Rows, access.BenefitEnrollmentPersonOption{ID: row.ID, Name: row.Name, Number: row.Number})
		}
	}
	if err := g.RecordSessionActivity(ctx); err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	if err := g.ValidateUse(); err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return access.BenefitEnrollmentPeoplePage{}, err
	}
	return out, nil
}

func (g *guard) benefitEnrollmentPersonIDs(ctx context.Context, enterprise string) ([]string, error) {
	if err := g.refresh(); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var ids []string
	for _, grant := range g.grants {
		if grant.ScopeKind != access.BenefitEnrollmentScope || grant.Action != access.BenefitEnrollmentRead || seen[grant.ScopeID] {
			continue
		}
		seen[grant.ScopeID] = true
		person := access.BenefitEnrollmentPerson{InstanceID: g.p.InstanceID, EnterpriseID: enterprise, PersonID: grant.ScopeID}
		allowed, err := access.BenefitEnrollmentEntry(ctx, g, person)
		if err != nil {
			return nil, err
		}
		if allowed {
			ids = append(ids, grant.ScopeID)
		}
	}
	return ids, nil
}

func (m *manager) actualGrantPerson(id string) (bool, error) {
	if !foundation.ValidID(id) {
		return false, nil
	}
	rows, _, err := m.grantPeople([]string{id}, "", 0, 1, true)
	return len(rows) == 1, err
}
