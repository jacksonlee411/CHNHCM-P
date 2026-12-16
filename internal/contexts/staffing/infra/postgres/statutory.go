package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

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

var _ st.OriginalStatutorySources = (*Store)(nil)

// OriginalStatutoryPeriod uses only immutable membership and placement data.
// An exit on a later version must not shorten this adoption. A shared leave
// belongs to every assignment closed by the action, even after a revision.
func (s *Store) OriginalStatutoryPeriod(ctx context.Context, v st.StatutoryPeriod) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	for _, id := range []string{s.Instance, v.Person, v.Assignment, v.Employment, v.Employer, v.Source} {
		if !f.ValidID(id) {
			return false, nil
		}
	}
	if !v.Period.Valid() || v.Until == "" || v.BU != "" && !f.ValidID(v.BU) || v.Location != "" && !f.ValidID(v.Location) {
		return false, nil
	}
	var ok bool
	err = tx.QueryRow(ctx, `WITH members AS (
 SELECT a.id,a.kind,a.employment_id,a.assignment_id
 FROM staffing.assignment_member m
 JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
 WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.version=$3
 ), adopted AS (SELECT daterange($9::date,$10::date,'[)') AS span)
 SELECT EXISTS(
 SELECT FROM staffing.assignment_publication p
 JOIN staffing.assignment_placement_details d USING(instance_id,assignment_id,version)
 JOIN staffing.assignment t ON (t.instance_id,t.id)=(p.instance_id,p.assignment_id)
 JOIN staffing.employment e ON (e.instance_id,e.id)=(t.instance_id,t.employment_id)
 CROSS JOIN adopted
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.version=$3
 AND t.person_id=$4 AND e.person_id=$4 AND t.employment_id=$5 AND e.employer_id=$6
 AND t.bu_id IS NOT DISTINCT FROM nullif($7,'')::uuid
 AND d.location_id IS NOT DISTINCT FROM nullif($8,'')::uuid
 AND t.period @> adopted.span AND d.period @> adopted.span
 AND EXISTS (SELECT FROM members WHERE kind IN ('Hire','AdditionalAssignment','ParallelEmployment','Rehire')
 AND assignment_id=$2 AND employment_id=$5)
 AND NOT EXISTS(SELECT FROM members WHERE kind='CancelHire')
 AND NOT EXISTS(SELECT FROM members m LEFT JOIN staffing.assignment_exit x
 ON x.instance_id=$1 AND x.assignment_id=$2 AND x.action_id=m.id
 WHERE m.kind IN ('Leave','EndAssignment') AND (x.first_inactive IS NULL OR x.first_inactive<upper(adopted.span)))
 )`, s.Instance, v.Assignment, v.Source, v.Person, v.Employment, v.Employer, v.BU, v.Location, v.From, v.Until).Scan(&ok)
	if err != nil {
		return false, err
	}
	return ok, nil
}

var _ st.StatutoryVacancies = (*Store)(nil)

// StatutoryMonthVacant verifies an empty census independently. Check all
// assignments whose original terms intersect the month, including those
// never present in either adoption. A missing head is not an exit.
func (s *Store) StatutoryMonthVacant(ctx context.Context, person string, period f.Period, assignments []string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if !f.ValidID(s.Instance) || !f.ValidID(person) || !period.Valid() || period.Until == "" || len(assignments) == 0 {
		return false, nil
	}
	month, err := time.Parse("2006-01-02", period.From)
	if err != nil || month.Day() != 1 || month.AddDate(0, 1, 0).Format("2006-01-02") != period.Until {
		return false, nil
	}
	if err = lock(ctx, tx, true, "staffing.hire.person", s.Instance, person); err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text FROM staffing.assignment
 WHERE instance_id=$1 AND person_id=$2 AND period && daterange($3::date,$4::date,'[)') ORDER BY id`, s.Instance, person, period.From, period.Until)
	if err != nil {
		return false, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range assignments {
		if _, ok := slices.BinarySearch(all, id); !ok {
			return false, nil
		}
	}
	for _, id := range all {
		// A published version contains the original membership and its current
		// cancellation or exit, including a shared exit for multiple posts.
		a, e := scanHireAction(tx.QueryRow(ctx, assignmentIdentitySQL+" FOR SHARE OF h", s.Instance, id))
		if e != nil {
			return false, e
		}
		if a.Person != person || a.Assignment != id || !f.ValidID(a.SourceVersion) || !a.Period.Valid() {
			return false, assignmentConflict()
		}
		// The identity row establishes the lock, not completeness of the
		// current publication. Bind the exit, publishing action and placements
		// to that same head, including an exit shared by several posts.
		var cancelled bool
		var active *bool
		if err = tx.QueryRow(ctx, activePayDaySQL, s.Instance, id, a.SourceVersion, period.From, period.Until).Scan(&cancelled, &active); err != nil {
			return false, err
		}
		if cancelled != a.Cancelled || !cancelled && (active == nil || *active || a.Period.Overlaps(period)) {
			return false, nil
		}
		var matches bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
   SELECT FROM staffing.assignment_head h
   JOIN staffing.assignment t ON (t.instance_id,t.id)=(h.instance_id,h.assignment_id)
   LEFT JOIN staffing.assignment_exit x ON (x.instance_id,x.assignment_id)=(h.instance_id,h.assignment_id)
   WHERE h.instance_id=$1 AND h.assignment_id=$2 AND h.version=$3 AND t.person_id=$4
    AND t.employment_id=$5 AND ($6 OR (
    t.period * daterange(NULL,x.first_inactive,'[)')=daterange($7::date,nullif($8,'')::date,'[)')
    AND (SELECT range_agg(seg.period) FROM staffing.assignment_placement_details seg
     WHERE (seg.instance_id,seg.assignment_id,seg.version)=(h.instance_id,h.assignment_id,h.version))
     @> daterange($7::date,nullif($8,'')::date,'[)'))))`, s.Instance, id, a.SourceVersion, person, a.Employment, cancelled, a.From, a.Until).Scan(&matches)
		if err != nil {
			return false, err
		}
		if !matches {
			return false, nil
		}
	}
	return true, nil
}
