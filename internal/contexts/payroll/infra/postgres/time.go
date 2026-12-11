package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Attendance is usable only against the absence revision that the time clerk
// actually reconciled, including when the two monthly quantities have no dates.
func (s *Store) currentAttendance(ctx context.Context, u *unit, assignment, month string, absence *w.Publication) (*w.Publication, string, error) {
	record, err := s.Times.Current(ctx, assignment, month, "attendance")
	if err != nil || record == nil {
		return nil, attendanceRequired, err
	}
	absenceRevision := ""
	if absence != nil {
		absenceRevision = absence.Revision
	}
	if record.AbsenceCoverage != absenceRevision {
		return nil, "缺勤确认已变化，请核对并重新确认出勤月结", nil
	}
	const pendingCoverage = "任职实际期间已变化或无法核实，请重新核对出勤月结"
	if !f.ValidID(record.AssignmentSource) {
		return nil, pendingCoverage, nil
	}
	period := monthPeriod(month)
	original, err := s.Assignments.OriginalPayPeriods(ctx, assignment, record.AssignmentSource, period)
	if err != nil {
		return nil, "", err
	}
	if len(original) == 0 {
		return nil, pendingCoverage, nil
	}
	changed, err := s.Assignments.PayCoverageChanged(ctx, u.enterprise, u.subject, assignment, record.AssignmentSource, u.today, period)
	if err != nil {
		return nil, "", err
	}
	if changed {
		return nil, pendingCoverage, nil
	}
	for _, day := range record.Dates {
		if !slices.ContainsFunc(original, func(coverage f.Period) bool { return coverage.Includes(day) }) {
			return nil, pendingCoverage, nil
		}
	}
	return record, "", nil
}

func attendanceDays(v *w.Publication, part, coverage f.Period) (int, error) {
	if len(v.Dates) == 0 {
		if v.Days == 0 || part == coverage {
			return v.Days, nil
		}
		return 0, conflict("期间内待遇或计薪归属分段，请在出勤月结补齐实际日期")
	}
	return coveredDays(v.Dates, part), nil
}
func (s *Store) adoptTime(ctx context.Context, u *unit, v *w.Publication) (*p.TimeBasis, error) {
	// The publication lock is already held by this transaction. A second delivery
	// reuses the original adoption, even when requested through a different trial.
	var id string
	_, e := u.tx.Exec(ctx, "INSERT INTO payroll.time_adoption(instance_id,source_revision,id,assignment_id,month,kind) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(instance_id,source_revision) DO NOTHING", s.Instance, v.Revision, f.NewID(), v.Assignment, v.Month+"-01", v.Kind)
	if e != nil {
		return nil, e
	}
	e = u.tx.QueryRow(ctx, "SELECT id::text FROM payroll.time_adoption WHERE instance_id=$1 AND source_revision=$2", s.Instance, v.Revision).Scan(&id)
	return &p.TimeBasis{Revision: v.Revision, Kind: v.Kind, Days: v.Days, Adoption: id}, e
}
