package postgres

import (
	"context"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Principal statements are separate from the actual post bindings. A
// configuration cannot invent BU/location bindings to satisfy a declaration.
func (s *Store) principalUses(ctx context.Context, g access.Guard, authority, role string, period f.Period, expected string) ([]org.LegalAdoption, error) {
	if s.Principal == nil || g == nil {
		return nil, verificationFailure{}
	}
	uses, e := s.Principal(ctx, g, authority, org.PurposeCheck{Period: period, Role: role, Expected: expected})
	if e != nil {
		return nil, s.purposeFailure(e)
	}
	uses, e = validateConfigurationUses(uses, period, expected)
	if e != nil {
		return nil, e
	}
	if e = s.checkPurposeVersion(authority, uses[0]); e != nil {
		return nil, e
	}
	return uses, nil
}
func validateConfigurationUses(uses []org.LegalAdoption, period f.Period, expected string) ([]org.LegalAdoption, error) {
	if len(uses) == 0 {
		return nil, verificationFailure{}
	}
	if expected == "" {
		expected = uses[0].PurposeVersion
	}
	cursor := period.From
	for _, u := range uses {
		if !u.Period.Valid() || !covers(period, u.Period) || u.EntityVersion != uses[0].EntityVersion || u.PurposeVersion != uses[0].PurposeVersion || u.From != cursor || len(u.Bindings) != 0 ||
			!ids(u.EntityVersion, u.EntityRevision, u.PurposeVersion, u.Declaration) {
			return nil, verificationFailure{}
		}

		cursor = u.Until
	}
	if cursor != period.Until {
		return nil, verificationFailure{}
	}
	if uses[0].PurposeVersion != expected {
		return nil, conflict()
	}
	return uses, nil
}
func (s *Store) configurationUses(ctx context.Context, rev, role string, period f.Period) ([]org.LegalAdoption, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	cache := s.quoteSetup(ctx, tx)
	key := useKey{rev, role, period}
	if cache != nil {
		if v, ok := cache.setup.uses[key]; ok {
			return slices.Clone(v), nil
		}
	}
	rows, e := tx.Query(ctx, `SELECT lower(period)::text,coalesce(upper(period)::text,''),entity_version::text,entity_revision::text,purpose_version::text,declaration_revision::text
 FROM contribution.source_purpose_use WHERE instance_id=$1 AND revision=$2 AND purpose_role=$3 ORDER BY period`, s.Instance, rev, role)
	if e != nil {
		return nil, dependencyFailure(e)
	}
	uses, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (org.LegalAdoption, error) {
		var v org.LegalAdoption
		err := row.Scan(&v.From, &v.Until, &v.EntityVersion, &v.EntityRevision, &v.PurposeVersion, &v.Declaration)
		return v, err
	})
	if e != nil {
		return nil, dependencyFailure(e)
	}
	uses, e = validateConfigurationUses(uses, period, "")
	if e != nil {
		return nil, incompleteSource{verificationFailure{e}}
	}
	if cache != nil {
		original := slices.Clone(uses)
		cache.retain(func() { cache.setup.uses[key] = original })
	}
	return uses, nil
}

// Configuration and its receipts require both read scopes. Only the
// responsible principal grants the operation. Personal scopes are separate.
func (s *Store) checkSource(ctx context.Context, g access.Guard, r record, action string) error {
	if r.Account != nil {
		// A missing read scope must not be exposed by a denial of the
		// separately granted write action.
		employer := r.scope()
		employer.owner, employer.version = r.Account.Employer, r.Account.EmployerPurposeVersion
		if _, err := s.check(ctx, g, employer, ""); err != nil {
			return err
		}
	}
	_, err := s.check(ctx, g, r.scope(), action)
	return err
}

// Lock distinct legal entities in stable order. The employer must itself
// qualify for the authorized configuration directory before its independent
// employer declaration is consumed.
func (s *Store) adoptConfiguration(ctx context.Context, g access.Guard, r *record) error {
	primary := func() error {
		refs, err := s.principalUses(ctx, g, r.Authority, "contribution", r.Period, r.PurposeVersion)
		r.adopted = refs
		return err
	}
	if r.Account == nil {
		return primary()
	}
	employer := r.Account.Employer
	expected := r.Account.EmployerPurposeVersion
	secondary := func() error {
		if employer != r.Authority {
			if _, err := s.principalUses(ctx, g, employer, "contribution", r.Period, expected); err != nil {
				return err
			}
		}
		refs, err := s.principalUses(ctx, g, employer, "employer", r.Period, expected)
		r.employerUses = refs
		return err
	}
	first, second := primary, secondary
	if employer < r.Authority {
		first, second = secondary, primary
	}
	if err := first(); err != nil {
		return err
	}
	return second()
}

func (s *Store) checkPurposeVersion(owner string, ref org.LegalAdoption) error {
	if s.purposeVersions == nil {
		return nil
	}
	next := [2]string{ref.EntityVersion, ref.PurposeVersion}
	if prior, ok := s.purposeVersions[owner]; ok && prior != next {
		return verificationFailure{}
	}
	s.purposeVersions[owner] = next
	return nil
}
