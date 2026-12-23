package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *RegularStore) assessmentSlices(ctx context.Context, revision string) ([]p.SourceSlice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT assignment_id::text,source_id::text,employer_id::text,to_char(lower(period),'YYYY-MM-DD'),
 coalesce(to_char(upper(period),'YYYY-MM-DD'),''),purpose_version::text,declaration_revision::text,entity_version::text,entity_revision::text,
 coalesce(bu_id::text,''),coalesce(location_id::text,''),array_remove(ARRAY[binding_1::text,binding_2::text],NULL)
 FROM tax.assignment_use WHERE instance_id=$1 AND revision=$2 ORDER BY assignment_id,period`, s.Instance, revision)
	if err != nil {
		return nil, err
	}
	return collectSpans(rows)
}

func collectSpans(rows pgx.Rows) ([]p.SourceSlice, error) {
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.SourceSlice, error) {
		var v p.SourceSlice
		err := row.Scan(&v.Assignment, &v.Source, &v.Employer, &v.From, &v.Until, &v.PurposeVersion, &v.Declaration, &v.EntityVersion, &v.EntityRevision, &v.BU, &v.Location, &v.Bindings)
		return v, err
	})
	if err == nil && len(out) == 0 {
		return nil, pending()
	}
	return out, err
}

// The caller matches the assignment and intersects the applicable dates.
func samePostEvidence(a, v p.SourceSlice) bool {
	return a.Source == v.Source && a.Employer == v.Employer && a.BU == v.BU && a.Location == v.Location &&
		a.PurposeVersion == v.PurposeVersion && a.Declaration == v.Declaration && a.EntityVersion == v.EntityVersion &&
		a.EntityRevision == v.EntityRevision && slices.Equal(a.Bindings, v.Bindings)
}

func sameAssignments(old, current []p.SourceSlice) bool {
	if len(old) == 0 || len(old) != len(current) {
		return false
	}
	type key struct {
		assignment string
		period     f.Period
	}
	byPost := map[key]p.SourceSlice{}
	for _, v := range old {
		byPost[key{v.Assignment, v.Period}] = v
	}
	for _, v := range current {
		k := key{v.Assignment, v.Period}
		a, ok := byPost[k]
		if !ok || !samePostEvidence(a, v) {
			return false
		}
		delete(byPost, k)
	}
	return len(byPost) == 0
}

func (s *RegularStore) sourceSlices(ctx context.Context, revision string) ([]p.SourceSlice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT assignment_id::text,source_id::text,employer_id::text,to_char(lower(period),'YYYY-MM-DD'),
 coalesce(to_char(upper(period),'YYYY-MM-DD'),''),purpose_version::text,declaration_revision::text,entity_version::text,entity_revision::text,
 coalesce(bu_id::text,''),coalesce(location_id::text,''),array_remove(ARRAY[binding_1::text,binding_2::text],NULL)
 FROM tax.source_assignment_use WHERE instance_id=$1 AND revision=$2 ORDER BY assignment_id,period`, s.Instance, revision)
	if err != nil {
		return nil, err
	}
	return collectSpans(rows)
}
