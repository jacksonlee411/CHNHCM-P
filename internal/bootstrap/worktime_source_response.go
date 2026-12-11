package bootstrap

import (
	"errors"
	"slices"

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
