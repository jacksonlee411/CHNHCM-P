package postgres

import (
	"context"
	"slices"
	"time"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The source reader returns the observed head even when there is no quantity.
// The publication is set only for a confirmed source revision.
type WorktimeObservation struct {
	State, Revision string
	Publication     *w.Publication
	Coverage        []f.Period
}

type worktimeKey struct{ assignment, month, kind string }

func (s *Store) worktimeHead(ctx context.Context, u *unit, assignment, month, kind string) (WorktimeObservation, error) {
	key := worktimeKey{assignment, month, kind}
	if head, ok := u.worktime[key]; ok {
		return head, nil
	}
	head, err := s.observeWorktime(ctx, assignment, month, kind)
	if err != nil {
		return WorktimeObservation{}, err
	}
	if u.worktime == nil {
		u.worktime = make(map[worktimeKey]WorktimeObservation)
	}
	u.worktime[key] = head
	return head, nil
}

func (s *Store) observeWorktime(ctx context.Context, assignment, month, kind string) (WorktimeObservation, error) {
	source, err := s.Times.CurrentRevision(ctx, assignment, month, kind)
	if err != nil {
		return WorktimeObservation{}, err
	}
	valid := source.Assignment == assignment && source.Month == month && source.Kind == kind && f.ValidID(source.Revision)
	var record *w.Publication
	switch source.Status {
	case w.SourceMissing:
		valid = source.Revision == "" && source.Days == nil
	case w.SourceWithdrawn:
		valid = valid && source.Days == nil
	case w.SourceConfirmed:
		valid = valid && source.Days != nil
		if valid {
			publication := worktimePublication(source)
			record = &publication
		}
	default:
		valid = false
	}
	if !valid {
		return WorktimeObservation{}, conflict("计薪来源的确认状态与原号不一致")
	}
	return WorktimeObservation{State: string(source.Status), Revision: source.Revision, Publication: record, Coverage: source.Coverage}, nil
}

func worktimePublication(source w.SourceRevision) w.Publication {
	return w.Publication{Revision: source.Revision, Previous: source.Previous, Version: source.Version,
		Kind: source.Kind, Month: source.Month, Assignment: source.Assignment, AssignmentSource: source.AssignmentSource,
		Person: source.Person, Unit: source.Unit, Days: *source.Days, Dates: source.Dates,
		AbsenceCoverage: source.AbsenceCoverage, Operator: source.Operator, RecordedAt: source.RecordedAt}
}

// Attendance is usable only against the absence revision that the time clerk
// actually reconciled, including when the two monthly quantities have no dates.
func (s *Store) currentAttendance(ctx context.Context, u *unit, assignment, month string, absence WorktimeObservation) (*w.Publication, string, error) {
	head, err := s.worktimeHead(ctx, u, assignment, month, "attendance")
	if err != nil {
		return nil, "", err
	}
	record := head.Publication
	if record == nil {
		message := attendanceRequired
		if head.State == "withdrawn" {
			message = "出勤月结已经撤回，请重新确认"
		}
		message, err := s.timeIssue(ctx, u, assignment, month, "attendance", head.Revision, message)
		return nil, message, err
	}
	if record.AbsenceCoverage != absence.Revision {
		allowed, err := s.readTimeAmounts(ctx, u, assignment, month, "absence", absence.Revision)
		if err != nil || !allowed {
			return nil, payrollSourcesPending, err
		}
		message, err := s.timeIssue(ctx, u, assignment, month, "attendance", record.Revision, "缺勤确认已变化，请核对并重新确认出勤月结")
		return nil, message, err
	}
	const pendingCoverage = "任职实际期间已变化或无法核实，请重新核对出勤月结"
	valid, err := s.timeCoverageMatches(ctx, u, head)
	if err != nil {
		return nil, "", err
	}
	if !valid {
		message, err := s.timeIssue(ctx, u, assignment, month, "attendance", record.Revision, pendingCoverage)
		return nil, message, err
	}
	return record, "", nil
}

// Confirmed zero days still describe a particular period of employment.
func (s *Store) confirmedAbsence(ctx context.Context, u *unit, id, month string) (WorktimeObservation, string, error) {
	head, err := s.worktimeHead(ctx, u, id, month, "absence")
	if err != nil || head.Publication == nil {
		return head, "", err
	}
	valid, err := s.timeCoverageMatches(ctx, u, head)
	if err != nil || valid {
		return head, "", err
	}
	message, err := s.timeIssue(ctx, u, id, month, "absence", head.Revision, "任职实际期间已变化或无法核实，请重新核对缺勤确认")
	return head, message, err
}

func (s *Store) timeCoverageMatches(ctx context.Context, u *unit, head WorktimeObservation) (bool, error) {
	record := head.Publication
	period := monthPeriod(record.Month)
	if len(head.Coverage) > 0 {
		active, err := s.activeWindows(ctx, u, record.Assignment, period)
		return slices.Equal(head.Coverage, active) && datesCovered(record.Dates, head.Coverage), err
	}
	if !f.ValidID(record.AssignmentSource) {
		return false, nil
	}
	original, err := s.Assignments.OriginalPayPeriods(ctx, record.Assignment, record.AssignmentSource, period)
	if err != nil || len(original) == 0 {
		return false, err
	}
	changed, err := s.Assignments.PayCoverageChanged(ctx, u.enterprise, u.subject, record.Assignment, record.AssignmentSource, u.today, period)
	if err != nil || changed {
		return false, err
	}
	return datesCovered(record.Dates, original), nil
}

func datesCovered(dates []string, coverage []f.Period) bool {
	for _, day := range dates {
		if !slices.ContainsFunc(coverage, func(span f.Period) bool { return span.Includes(day) }) {
			return false
		}
	}
	return true
}

const payrollSourcesPending = "计薪依据待核"

func (s *Store) timeIssue(ctx context.Context, u *unit, assignment, month, kind, revision, message string) (string, error) {
	allowed, err := s.readTimeAmounts(ctx, u, assignment, month, kind, revision)
	if !allowed || err != nil {
		return payrollSourcesPending, err
	}
	return message, nil
}

func (s *Store) configuredPrerequisiteIssue(ctx context.Context, u *unit, assignment string, calendar p.PayPeriod, coverage f.Period, members []memberWindow) (string, error) {
	windows, err := s.trialProgramWindows(ctx, u, members)
	if err != nil || len(windows) == 0 {
		return "", err
	}
	month, err := time.Parse("2006-01", calendar.Month)
	if err != nil {
		return "", err
	}
	inputs, err := s.currentOnceInputs(ctx, u, assignment, calendar.ID)
	if err != nil {
		return "", err
	}
	work := configuredTrial{ctx: ctx, store: s, unit: u, assignment: assignment, period: monthPeriod(calendar.Month), inputs: inputs}
	instances, err := calculationInstances(windows)
	if err != nil {
		return "", err
	}
	// Track the presence of actual preceding instances without calculating
	// wages or writing adoptions from a workbench read. Applied inputs,
	// including explicit zeros, count even outside the ordinary months.
	required := make([][]int, len(instances))
	needed := make([]bool, len(instances))
	for i, instance := range instances {
		for _, ref := range instance.element.Bases {
			if needsOriginalBasis(ref, needsUnroundedBasis(instance.rule)) {
				index := instance.bases[ref.Element]
				required[i] = append(required[i], index)
				needed[index] = true
			}
		}
	}
	present := make([]bool, len(instances))
	for i, instance := range instances {
		window, item := instance.window, instance.element
		if !needed[i] && len(required[i]) == 0 && item.QuantityKind == "" {
			continue
		}
		_, applied, err := work.applicableInputs(window, item)
		if err != nil {
			return "", err
		}
		present[i] = len(applied.Applied) > 0
		if !instance.rule.AppliesIn(int(month.Month())) {
			continue
		}
		if instance.rule.Method == d.AdoptedAmount {
			sources, err := work.calculationSources(item.SourceComponent)
			if err != nil {
				return "", err
			}
			for _, source := range sources {
				if quotedAmountAvailable(source) && ordinaryAdoption(source, window, item, applied) {
					present[i] = true
					break
				}
			}
			continue
		}
		for _, member := range window.parts {
			allowed, err := work.elementPermits(member, item, false, member.span.From, "")
			if err != nil {
				return "", err
			}
			if !allowed {
				continue
			}
			for _, span := range applied.OrdinaryWindows(window.instance, member.span) {
				for _, index := range required[i] {
					if !present[index] {
						return payrollSourcesPending, nil
					}
				}
				present[i] = true
				if item.QuantityKind == "" {
					continue
				}
				issue, err := s.timePortionIssue(ctx, u, assignment, calendar.Month, item.QuantityKind, span, coverage)
				if issue != "" || err != nil {
					return issue, err
				}
			}
		}
	}
	return "", nil
}

func (s *Store) timePortionIssue(ctx context.Context, u *unit, assignment, month, kind string, span, coverage f.Period) (string, error) {
	absence, err := s.worktimeHead(ctx, u, assignment, month, "absence")
	if err != nil {
		return "", err
	}
	record := absence.Publication
	if kind == "attendance" {
		var issue string
		record, issue, err = s.currentAttendance(ctx, u, assignment, month, absence)
		if issue != "" || err != nil {
			return issue, err
		}
	}
	if record == nil {
		return s.absenceQuantityIssue(ctx, u, assignment, month, absence)
	}
	if _, err := attendanceDays(record, span, coverage); err != nil {
		return s.timeIssue(ctx, u, assignment, month, kind, record.Revision, err.Error())
	}
	return "", nil
}

func (s *Store) absenceQuantityIssue(ctx context.Context, u *unit, assignment, month string, absence WorktimeObservation) (string, error) {
	message := "请先确认无薪缺勤量"
	if absence.State == "withdrawn" {
		message = "无薪缺勤已经撤回，请重新确认"
	}
	return s.timeIssue(ctx, u, assignment, month, "absence", absence.Revision, message)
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
