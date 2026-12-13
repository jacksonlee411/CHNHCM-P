package bootstrap

import (
	"context"
	"errors"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// worktimeSourceRead carries the current decision for the selected original.
// Related originals are admitted separately and identified by exact revision.
type worktimeSourceRead struct {
	assignment, month, kind, revision string
	allowed, quantity, dates          bool
	operator, recordedAt              bool
	previous, absence                 string
}

type worktimeSourceRecord struct {
	Status          work.SourceStatus `json:"status"`
	Revision        string            `json:"revision"`
	Kind            string            `json:"kind"`
	Month           string            `json:"month"`
	Assignment      string            `json:"assignmentId"`
	Previous        string            `json:"previous,omitempty"`
	Unit            string            `json:"unit,omitempty"`
	Days            *int              `json:"days,omitempty"`
	Dates           []string          `json:"dates,omitempty"`
	AbsenceCoverage string            `json:"absenceCoverage,omitempty"`
	Operator        string            `json:"operator,omitempty"`
	RecordedAt      string            `json:"recordedAt,omitempty"`
}

func (u assignmentSession) originTarget(instance, kind string) a.PayrollOriginTarget {
	return a.PayrollOriginTarget{
		InstanceID: instance, EnterpriseID: u.enterprise, AssignmentID: u.assignment, AssignmentRevision: u.post.Source,
		PersonID: u.post.Person, Month: u.month, Kind: kind,
	}
}

func worktimeReadAction(kind string) string {
	if kind == "absence" {
		return a.AbsenceRead
	}
	return a.AttendanceRead
}

func worktimeWithdrawalAction(kind string) string {
	if kind == "absence" {
		return a.AbsenceWithdraw
	}
	return a.AttendanceWithdraw
}

func worktimeOriginalDecision(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, source work.SourceRevision) (a.Decision, error) {
	return worktimeRevisionDecision(ctx, guard, target, source, worktimeReadAction(target.Kind))
}

func worktimeRevisionDecision(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, source work.SourceRevision, action string) (a.Decision, error) {
	if source.Assignment != target.AssignmentID || source.Person != target.PersonID ||
		source.Month != target.Month || source.Kind != target.Kind {
		return a.Decision{}, foundation.Fail(404, "TIME_ORIGINAL", "所选工时原件不可用")
	}
	target.AssignmentRevision = source.AssignmentSource
	fact := a.PayrollOriginFact{Target: target, Revision: source.Revision}
	return a.PayrollOriginAccess(ctx, guard, action, fact, nil)
}

func (s settlementServices) worktimeConfirmationError(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, cause error) error {
	var fault *foundation.Fault
	if target.Kind != "attendance" || !errors.As(cause, &fault) || fault.Code != "TIME_OVERLAP" {
		return cause
	}
	// Confirm has locked this assignment month, so the absence head is the one evaluated by the failed command.
	source, err := s.times.CurrentRevision(ctx, target.AssignmentID, target.Month, "absence")
	if err != nil {
		return err
	}
	if source.Status == work.SourceConfirmed {
		target.Kind = "absence"
		decision, err := worktimeOriginalDecision(ctx, guard, target, source)
		if err != nil {
			return err
		}
		if decision.Allowed && slices.Contains(decision.ReadFields, "workDates") {
			return cause
		}
	}
	return foundation.Fail(422, "TIME_RECHECK", "请复核本期出勤记录后再确认")
}

func (s settlementServices) worktimeSourceRecord(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, source work.SourceRevision) (*worktimeSourceRecord, error) {
	decision, err := worktimeOriginalDecision(ctx, guard, target, source)
	if err != nil {
		return nil, err
	}
	audit := slices.Contains(decision.ReadFields, "sourceAudit")
	read := worktimeSourceRead{
		assignment: target.AssignmentID, month: target.Month, kind: target.Kind, revision: source.Revision, allowed: decision.Allowed,
		quantity: slices.Contains(decision.ReadFields, "quantity"), dates: slices.Contains(decision.ReadFields, "workDates"),
		operator: audit, recordedAt: audit,
	}
	if read.allowed {
		read.previous, err = s.worktimeLink(ctx, guard, target, source.Previous)
		if err != nil {
			return nil, err
		}
		if source.Kind == "attendance" && source.Status == work.SourceConfirmed {
			target.Kind = "absence"
			read.absence, err = s.worktimeLink(ctx, guard, target, source.AbsenceCoverage)
			if err != nil {
				return nil, err
			}
		}
	}
	return projectWorktimeSource(source, read)
}

func (s settlementServices) worktimeLink(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, revision string) (string, error) {
	if revision == "" {
		return "", nil
	}
	related, err := s.times.OriginalRevision(ctx, target.AssignmentID, target.Month, target.Kind, revision)
	if err != nil {
		var unavailable *foundation.Fault
		if errors.As(err, &unavailable) && unavailable.Status == 404 {
			return "", nil
		}
		return "", err
	}
	decision, err := worktimeOriginalDecision(ctx, guard, target, related)
	if err != nil || !decision.Allowed {
		return "", err
	}
	return related.Revision, nil
}

func projectWorktimeSource(source work.SourceRevision, read worktimeSourceRead) (*worktimeSourceRecord, error) {
	if !read.allowed || read.assignment == "" || read.assignment != source.Assignment || read.month != source.Month ||
		read.kind != source.Kind || read.revision != source.Revision {
		return nil, foundation.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
	}
	switch source.Status {
	case work.SourceMissing:
		return nil, nil
	case work.SourceConfirmed, work.SourceWithdrawn:
		if source.Revision == "" {
			return nil, errors.New("missing worktime source revision")
		}
	default:
		return nil, errors.New("invalid worktime source status")
	}
	out := &worktimeSourceRecord{
		Status: source.Status, Revision: source.Revision, Kind: source.Kind, Month: source.Month, Assignment: source.Assignment,
	}
	if read.previous == source.Previous {
		out.Previous = source.Previous
	}
	if read.operator {
		out.Operator = source.Operator
	}
	if read.recordedAt {
		out.RecordedAt = source.RecordedAt
	}
	if source.Status == work.SourceConfirmed {
		if source.Kind == "attendance" && read.absence == source.AbsenceCoverage {
			out.AbsenceCoverage = source.AbsenceCoverage
		}
		if read.quantity && source.Days != nil {
			days := *source.Days
			out.Days = &days
			out.Unit = source.Unit
			if read.dates {
				out.Dates = slices.Clone(source.Dates)
			}
		}
	}
	return out, nil
}
