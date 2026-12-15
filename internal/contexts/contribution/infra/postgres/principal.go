package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
)

// Principal statements are separate from the actual post bindings. A
// configuration cannot invent BU/location bindings to satisfy a declaration.
func (s *Store) principalUses(ctx context.Context, g access.Guard, authority string, period f.Period, expected string) ([]org.LegalAdoption, error) {
	if s.Principal == nil || g == nil {
		return nil, missing()
	}
	uses, e := s.Principal(ctx, g, authority, org.PurposeCheck{Period: period, Role: "contribution", Expected: expected})
	if e != nil {
		return nil, sourceFailure(e, conflict())
	}
	return validateConfigurationUses(uses, period, expected)
}
func validateConfigurationUses(uses []org.LegalAdoption, period f.Period, expected string) ([]org.LegalAdoption, error) {
	if len(uses) == 0 {
		return nil, conflict()
	}
	if expected == "" {
		expected = uses[0].PurposeVersion
	}
	cursor := period.From
	for _, u := range uses {
		if !u.Period.Valid() || u.From != cursor || u.PurposeVersion != expected || len(u.Bindings) != 0 ||
			!ids(u.EntityVersion, u.EntityRevision, u.PurposeVersion, u.Declaration) {
			return nil, conflict()
		}
		cursor = u.Until
	}
	if cursor != period.Until {
		return nil, conflict()
	}
	return uses, nil
}
func (s *Store) configurationUses(ctx context.Context, rev string, period f.Period) ([]org.LegalAdoption, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT lower(period)::text,coalesce(upper(period)::text,''),entity_version::text,entity_revision::text,purpose_version::text,declaration_revision::text
 FROM contribution.source_purpose_use WHERE instance_id=$1 AND revision=$2 ORDER BY period`, s.Instance, rev)
	if e != nil {
		return nil, e
	}
	uses, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (org.LegalAdoption, error) {
		var v org.LegalAdoption
		err := row.Scan(&v.From, &v.Until, &v.EntityVersion, &v.EntityRevision, &v.PurposeVersion, &v.Declaration)
		return v, err
	})
	if e != nil {
		return nil, e
	}
	return validateConfigurationUses(uses, period, "")
}
