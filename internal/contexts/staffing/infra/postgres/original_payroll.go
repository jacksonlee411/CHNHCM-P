package postgres

import (
	"context"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ st.OriginalPayrollSources = (*Store)(nil)

// OriginalPayrollPeriods reads no mutable head. An exit belongs here only
// when that action is in this publication. A shared Leave can be anchored on
// a different post and its occurrence revision may have been restated.
func (s *Store) OriginalPayrollPeriods(ctx context.Context, person, assignment, source string, period f.Period) ([]st.StatutoryPeriod, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	unavailable := f.Fail(503, "STAFFING_PAYROLL_ORIGINAL", "原任职依据暂时无法核实")
	if !f.ValidID(s.Instance) || !f.ValidID(person) || !f.ValidID(assignment) || !f.ValidID(source) || !period.Valid() || period.Until == "" {
		return nil, unavailable
	}
	rows, err := tx.Query(ctx, `WITH RECURSIVE ancestry AS (
 SELECT version,previous,action_id FROM staffing.assignment_source
 WHERE instance_id=$1 AND assignment_id=$2 AND version=$3
 UNION
 SELECT s.version,s.previous,s.action_id FROM staffing.assignment_source s
 JOIN ancestry a ON s.version=a.previous
 WHERE s.instance_id=$1 AND s.assignment_id=$2
 ), members AS (
 SELECT a.id,a.kind,a.assignment_id,a.employment_id,m.revision
 FROM staffing.assignment_member m
 JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
 JOIN staffing.employment_action_revision r ON (r.instance_id,r.action_id,r.revision)=(m.instance_id,m.action_id,m.revision)
 WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.version=$3
 ), exits AS (
 SELECT id,employment_id FROM members WHERE kind IN ('Leave','EndAssignment')
 ), original AS (
 SELECT t.person_id,t.id,t.employment_id,e.employer_id,t.bu_id,p.version,
   t.period * daterange(NULL,x.first_inactive,'[)') AS term
 FROM staffing.assignment_publication p
 JOIN staffing.assignment_source src USING(instance_id,assignment_id,version)
 JOIN staffing.assignment t ON (t.instance_id,t.id)=(p.instance_id,p.assignment_id)
 JOIN staffing.employment e ON (e.instance_id,e.id)=(t.instance_id,t.employment_id)
 LEFT JOIN staffing.assignment_exit x ON (x.instance_id,x.assignment_id)=(p.instance_id,p.assignment_id)
    AND x.action_id=(SELECT id FROM exits)
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.version=$3
 AND t.person_id=$4 AND e.person_id=$4
 AND EXISTS(SELECT FROM members WHERE (id,revision)=(src.action_id,src.revision))
 AND EXISTS(SELECT FROM members WHERE kind IN ('Hire','AdditionalAssignment','ParallelEmployment','Rehire')
 AND assignment_id=t.id AND employment_id=t.employment_id)
 AND NOT EXISTS(SELECT FROM members WHERE kind='CancelHire')
 -- A later publication can replace the exit revision, never the original
 -- exit action. Losing that one member cannot reopen a closed term.
 AND EXISTS(SELECT FROM ancestry WHERE previous IS NULL)
 AND NOT EXISTS(SELECT FROM ancestry h
 JOIN staffing.employment_action a ON (a.instance_id,a.id)=($1,h.action_id)
 WHERE a.kind IN ('Leave','EndAssignment') AND NOT EXISTS(SELECT FROM exits WHERE id=h.action_id))
 AND NOT EXISTS(SELECT FROM exits e0 WHERE NOT EXISTS(SELECT FROM ancestry WHERE action_id=e0.id))
 AND NOT EXISTS(SELECT FROM exits WHERE x.action_id IS NULL OR employment_id<>t.employment_id)
 ), requested AS (SELECT daterange($5::date,$6::date,'[)') AS span)
 SELECT o.person_id::text,o.id::text,o.version::text,o.employment_id::text,o.employer_id::text,
 coalesce(o.bu_id::text,''),coalesce(d.location_id::text,''),lower(o.term)::text,coalesce(upper(o.term)::text,''),
 lower(d.period * r.span)::text,upper(d.period * r.span)::text
 FROM original o
 JOIN staffing.assignment_placement_details d ON (d.instance_id,d.assignment_id,d.version)=($1,o.id,o.version)
 CROSS JOIN requested r
 WHERE o.term @> r.span AND d.period && r.span
 ORDER BY lower(d.period)`, s.Instance, assignment, source, person, period.From, period.Until)
	if err != nil {
		return nil, err
	}
	segments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (st.StatutoryPeriod, error) {
		var v st.StatutoryPeriod
		err := row.Scan(&v.Person, &v.Assignment, &v.Source, &v.Employment, &v.Employer, &v.BU, &v.Location, &v.TermFrom, &v.TermUntil, &v.From, &v.Until)
		return v, err
	})
	if err != nil {
		return nil, err
	}
	cursor := period.From
	for _, v := range segments {
		first := segments[0]
		term := f.Period{From: v.TermFrom, Until: v.TermUntil}
		if v.Person != person || v.Assignment != assignment || v.Source != source ||
			!f.ValidID(v.Employment) || !f.ValidID(v.Employer) || v.BU != "" && !f.ValidID(v.BU) || v.Location != "" && !f.ValidID(v.Location) ||
			v.Employment != first.Employment || v.Employer != first.Employer || v.BU != first.BU || v.TermFrom != first.TermFrom || v.TermUntil != first.TermUntil ||
			!term.Valid() || !term.Includes(v.From) || !v.Period.Valid() || v.Until == "" || v.From != cursor || v.Until > period.Until || term.Until != "" && v.Until > term.Until {
			return nil, unavailable
		}
		cursor = v.Until
	}
	if cursor != period.Until {
		return nil, unavailable
	}
	return segments, nil
}

// A subsequent exit changes the end of the term. Only omit that publication
// for a day still covered by the identical placement in its direct predecessor.
// Corrections of the assignment itself always change the award reference.
func (s *Store) BonusDaySource(ctx context.Context, post st.PayAssignment, day string) (string, error) {
	if !post.Active || post.Cancelled || post.Source == "" {
		return "", st.PayAssignmentDenied
	}
	if post.Until == "" || day >= post.Until {
		return post.Source, nil
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", err
	}
	var source string
	err = tx.QueryRow(ctx, `SELECT CASE WHEN a.kind IN ('Leave','EndAssignment') AND EXISTS(
 SELECT FROM staffing.assignment_placement_details d
 JOIN staffing.assignment_placement_details p USING(instance_id,assignment_id)
 WHERE d.instance_id=h.instance_id AND d.assignment_id=h.assignment_id
 AND d.version=h.version AND p.version=h.previous AND d.period @> $4::date AND p.period @> $4::date
 AND (d.department_id,d.job_id,d.location_id,d.published_grade) IS NOT DISTINCT FROM
     (p.department_id,p.job_id,p.location_id,p.published_grade))
 THEN h.previous ELSE h.version END::text
 FROM staffing.assignment_source h JOIN staffing.employment_action a ON (a.instance_id,a.id)=(h.instance_id,h.action_id)
 WHERE h.instance_id=$1 AND h.assignment_id=$2 AND h.version=$3`, s.Instance, post.Assignment, post.Source, day).Scan(&source)
	return source, err
}
