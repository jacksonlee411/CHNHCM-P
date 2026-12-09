package postgres

import (
	"context"
	"errors"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ st.HRServiceReportLookup = (*Store)(nil)
var _ st.HRServiceReportPopulation = (*Store)(nil)

const reportTermSource = `SELECT t.person_id,t.employment_id,t.id,coalesce(t.bu_id::text,''),h.version,a.id,m.revision,e.employer_id,s.department_id,coalesce(s.grade_id::text,'')` + queryTermSource + `
		JOIN staffing.employment_action a ON (a.instance_id,a.assignment_id)=(t.instance_id,t.id)
			AND a.kind IN ('Hire','ParallelEmployment','AdditionalAssignment','Rehire')
		JOIN staffing.assignment_member m ON (m.instance_id,m.assignment_id,m.version,m.action_id)=(t.instance_id,t.id,h.version,a.id)
		WHERE t.instance_id=$1 AND s.assignment_id IS NOT NULL AND e.period @> $2::date
			AND NOT EXISTS (SELECT FROM staffing.employment_exit x WHERE (x.instance_id,x.employment_id)=(e.instance_id,e.id) AND x.first_inactive <= $2::date)`

func (s *Store) HRServiceReportTerms(ctx context.Context, businessAt, afterAssignment string, limit int) ([]st.HRServiceReportTerm, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if !f.ValidDate(businessAt) || afterAssignment != "" && !f.ValidID(afterAssignment) || limit < 1 || limit > 200 {
		return nil, f.Fail(422, "HR_SERVICE_REPORT", "请核对报告日期与分页条件")
	}
	rows, err := tx.Query(ctx, reportTermSource+` AND ($3::uuid IS NULL OR t.id>$3::uuid) ORDER BY t.id LIMIT $4`, s.Instance, businessAt, nullableQueryID(afterAssignment), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (st.HRServiceReportTerm, error) { return scanReportTerm(row) })
}

func scanReportTerm(row pgx.Row) (t st.HRServiceReportTerm, err error) {
	err = row.Scan(&t.Person, &t.Employment, &t.Assignment, &t.BU, &t.Source, &t.Action, &t.Revision, &t.Employer, &t.Department, &t.Grade)
	return
}

func (s *Store) HRServiceReportTermAt(ctx context.Context, assignment, businessAt string) (st.HRServiceReportTerm, bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return st.HRServiceReportTerm{}, false, err
	}
	if !f.ValidID(assignment) || !f.ValidDate(businessAt) {
		return st.HRServiceReportTerm{}, false, f.Fail(422, "HR_SERVICE_REPORT", "请核对报告日期与具体任期")
	}
	term, err := scanReportTerm(tx.QueryRow(ctx, reportTermSource+` AND t.id=$3`, s.Instance, businessAt, assignment))
	if errors.Is(err, pgx.ErrNoRows) {
		return st.HRServiceReportTerm{}, false, nil
	}
	return term, err == nil, err
}
