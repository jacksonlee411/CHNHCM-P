package postgres

import (
	"context"
	"errors"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ st.StatutorySources = (*Store)(nil)

// This census must not silently omit an assignment hidden from the HR browser.
// The consumer checks the purpose and access of the complete set before use.
func (s *Store) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if !f.ValidID(s.Instance) || !f.ValidID(person) || !period.Valid() || period.Until == "" && period.From != "9999-12-31" {
		return nil, f.Fail(400, "STATUTORY_PERIOD", "人员或任职期间无效")
	}
	if err = lock(ctx, tx, true, "staffing.hire.person", s.Instance, person); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text,record_number,coalesce(bu_id::text,'') FROM staffing.assignment
 WHERE instance_id=$1 AND person_id=$2 AND period && daterange($3::date,nullif($4,'')::date,'[)') ORDER BY id`, s.Instance, person, period.From, period.Until)
	if err != nil {
		return nil, err
	}
	posts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (st.StatutoryPeriod, error) {
		var v st.StatutoryPeriod
		err := r.Scan(&v.Assignment, &v.RecordNumber, &v.BU)
		return v, err
	})
	if err != nil {
		return nil, err
	}
	var out []st.StatutoryPeriod
	for _, v := range posts {
		a, err := scanHireAction(tx.QueryRow(ctx, assignmentIdentitySQL+" FOR SHARE OF h", s.Instance, v.Assignment))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assignmentConflict()
		}
		if err != nil {
			return nil, err
		}
		if a.Person != person || a.Assignment != v.Assignment || a.SourceVersion == "" {
			return nil, assignmentConflict()
		}
		if a.Cancelled || !a.Period.Overlaps(period) {
			continue
		}
		v.Person, v.Employer, v.Employment, v.Source = person, a.Employer, a.Employment, a.SourceVersion
		v.TermFrom, v.TermUntil = a.From, a.Until
		first, last := max(period.From, a.From), period.Until
		if a.Until != "" {
			if last == "" || a.Until < last {
				last = a.Until
			}
		}
		rows, err = tx.Query(ctx, `SELECT lower(span)::text,coalesce(upper(span)::text,''),coalesce(location_id::text,'')
 FROM (SELECT period * daterange($4::date,nullif($5,'')::date,'[)') span,location_id
 FROM staffing.assignment_placement_details WHERE instance_id=$1 AND assignment_id=$2 AND version=$3) seg
 WHERE NOT isempty(span) ORDER BY lower(span)`, s.Instance, v.Assignment, v.Source, first, last)
		if err != nil {
			return nil, err
		}
		parts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (st.StatutoryPeriod, error) {
			item := v
			err := r.Scan(&item.From, &item.Until, &item.Location)
			return item, err
		})
		if err != nil {
			return nil, err
		}
		for _, item := range parts {
			if item.From != first || !item.Period.Valid() || item.Until == "" && last != "" {
				return nil, assignmentConflict()
			}
			first = item.Until
		}
		if first != last {
			return nil, assignmentConflict()
		}
		out = append(out, parts...)
	}
	return out, nil
}

var _ st.StatutoryCandidates = (*Store)(nil)

func (s *Store) StatutoryCandidates(ctx context.Context, employer string, period f.Period) ([]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	if !f.ValidID(s.Instance) || !f.ValidID(employer) || !period.Valid() || period.Until == "" && period.From != "9999-12-31" {
		return nil, f.Fail(400, "STATUTORY_PERIOD", "单位或任职期间无效")
	}
	rows, e := tx.Query(ctx, `SELECT DISTINCT e.person_id::text FROM staffing.employment e
 JOIN staffing.assignment a ON a.instance_id=e.instance_id AND a.employment_id=e.id AND a.person_id=e.person_id
 WHERE e.instance_id=$1 AND e.employer_id=$2 AND e.period && daterange($3::date,nullif($4,'')::date,'[)')
 AND a.period && daterange($3::date,nullif($4,'')::date,'[)') ORDER BY 1`, s.Instance, employer, period.From, period.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
