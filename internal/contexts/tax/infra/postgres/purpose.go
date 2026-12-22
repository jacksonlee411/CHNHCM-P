package postgres

import (
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"slices"
)

// Configuration adopts the whole declared period. An active declaration on
// its first day alone cannot establish continuous eligibility.
func validatePrincipal(period f.Period, expected string, spans []p.PrincipalUse) error {
	if !period.Valid() || !f.ValidID(expected) || len(spans) == 0 {
		return pending()
	}
	start := period.From
	for _, span := range spans {
		if !span.Valid() || span.From != start || !f.ValidID(span.EntityVersion) || span.EntityVersion != spans[0].EntityVersion ||
			!f.ValidID(span.EntityRevision) || span.PurposeVersion != expected || !f.ValidID(span.Declaration) {
			return pending()
		}
		start = span.Until
	}
	if start != period.Until {
		return pending()
	}
	return nil
}

func (s *RegularStore) savePrincipal(ctx context.Context, revision string, v p.SourceValue, spans []p.PrincipalUse) error {
	if err := validatePrincipal(v.Period, v.PurposeVersion, spans); err != nil {
		return err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	for _, span := range spans {
		_, err = tx.Exec(ctx, `INSERT INTO tax.source_purpose_use(instance_id,revision,period,entity_version,entity_revision,purpose_version,declaration_revision)
 VALUES($1,$2,daterange($3::date,nullif($4,'')::date,'[)'),$5,$6,$7,$8)`, s.Instance, revision, span.From, span.Until, span.EntityVersion, span.EntityRevision, span.PurposeVersion, span.Declaration)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *RegularStore) principal(ctx context.Context, revision string) ([]p.PrincipalUse, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT to_char(lower(period),'YYYY-MM-DD'),coalesce(to_char(upper(period),'YYYY-MM-DD'),''),
 entity_version::text,entity_revision::text,purpose_version::text,declaration_revision::text
 FROM tax.source_purpose_use WHERE instance_id=$1 AND revision=$2 ORDER BY period`, s.Instance, revision)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.PrincipalUse, error) {
		var a p.PrincipalUse
		err := row.Scan(&a.From, &a.Until, &a.EntityVersion, &a.EntityRevision, &a.PurposeVersion, &a.Declaration)
		return a, err
	})
}

func (s *RegularStore) checkPrincipal(ctx context.Context, authority, revision string) error {
	return s.comparePrincipal(ctx, authority, revision, false)
}

// A historical read compares the complete current spans with their
// originals. Supplying the old Expected would turn a proven replacement
// into an indistinguishable upstream error before returning any spans.
func (s *RegularStore) comparePrincipal(ctx context.Context, authority, revision string, history bool) error {
	spans, err := s.principal(ctx, revision)
	if err != nil {
		return err
	}
	if len(spans) == 0 || s.Principal == nil {
		return pending()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var period f.Period
	err = tx.QueryRow(ctx, `SELECT lower(period)::text,coalesce(upper(period)::text,'') FROM tax.source_record
 WHERE instance_id=$1 AND revision=$2 AND kind IN ('registration','policy') AND action<>'delete'`, s.Instance, revision).Scan(&period.From, &period.Until)
	if err != nil {
		return originalError(err)
	}
	if err = validatePrincipal(period, spans[0].PurposeVersion, spans); err != nil {
		return err
	}
	expected := spans[0].PurposeVersion
	if history {
		expected = ""
	}
	got, err := s.Principal(ctx, authority, period, expected)
	if history && org.IsStatutoryPurposeInapplicable(err) {
		return adoptionChanged()
	}
	if err != nil {
		return err
	}
	if len(got) == 0 {
		return pending()
	}
	if err = validatePrincipal(period, got[0].PurposeVersion, got); err != nil {
		return err
	}
	if !slices.Equal(spans, got) {
		return adoptionChanged()
	}
	return nil
}
