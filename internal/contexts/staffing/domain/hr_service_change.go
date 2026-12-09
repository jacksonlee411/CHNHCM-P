package domain

import (
	"slices"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type ServiceChange struct {
	Operation      string
	Record         ServiceRecord
	Original       string
	FirstInherited string
}

type ServiceTransition struct {
	f.Period
	Before, After ServiceSpan
}

// ChangedServicePeriods compares both complete effective timelines. Moving an
// earlier record or deleting a future instruction can affect multiple receivers.
func ChangedServicePeriods(lifetime f.Period, oldBase, newBase, oldTerm, newTerm []ServiceSpan) ([]ServiceTransition, error) {
	var boundaries []string
	for _, spans := range [][]ServiceSpan{oldBase, newBase, oldTerm, newTerm} {
		for _, s := range spans {
			boundaries = append(boundaries, s.From, s.Until)
		}
	}
	var changes []ServiceTransition
	for _, part := range lifetime.Split(boundaries) {
		before, err := ServiceOn(part.From, lifetime, oldBase, oldTerm)
		if err != nil {
			return nil, err
		}
		after, err := ServiceOn(part.From, lifetime, newBase, newTerm)
		if err != nil {
			return nil, err
		}
		a, b := before.Record, after.Record
		if before.Kind != after.Kind || a.ID != b.ID || a.Area != b.Area || a.Subarea != b.Subarea {
			changes = append(changes, ServiceTransition{part, before, after})
		}
	}
	return changes, nil
}

// ReviseService keeps the original row identity on corrections, early end and
// deletion. The returned revision is kept even when its row leaves the timeline.
func ReviseService(employment bool, lifetime f.Period, current []ServiceRecord, in ServiceChange, revision string) (ServiceRecord, []ServiceRecord, error) {
	var original ServiceRecord
	next := slices.Clone(current)
	at := slices.IndexFunc(next, func(r ServiceRecord) bool { return r.ID == in.Record.ID })
	row := in.Record
	switch in.Operation {
	case "assign", "transfer":
		if at >= 0 || in.Original != "" {
			return original, nil, f.Fail(409, "HR_SERVICE_SOURCE", "原安排已变化，请重新打开")
		}
		next = append(next, row)
		at = len(next) - 1
	case "correct", "end", "delete":
		if at < 0 || in.Original != next[at].Revision {
			return original, nil, f.Fail(409, "HR_SERVICE_SOURCE", "选中的原件已变化，请重新打开")
		}
		original = next[at]
		if in.Operation == "correct" && row.Period == original.Period && row.Area == original.Area && row.Subarea == original.Subarea {
			return original, nil, f.Fail(422, "HR_SERVICE_UNCHANGED", "日期和服务范围均未改变")
		}
		if in.Operation == "end" || in.Operation == "delete" {
			row = original
		}
		if in.Operation == "end" {
			if employment || !f.ValidDate(in.FirstInherited) || in.FirstInherited <= row.From || in.FirstInherited >= row.Until {
				return original, nil, f.Fail(422, "HR_SERVICE_END", "请在例外期间选择提前恢复关系归属的日期")
			}
			row.Until = in.FirstInherited
		}
	default:
		return original, nil, f.Fail(422, "HR_SERVICE_OPERATION", "请选择服务归属办理动作")
	}
	row.Revision = revision
	if in.Operation == "delete" {
		return row, slices.Delete(next, at, at+1), nil
	}
	if !lifetime.Includes(row.From) || !employment && lifetime.Until != "" && row.Until > lifetime.Until {
		return original, nil, f.Fail(422, "HR_SERVICE_TERM", "服务安排须位于所选工作关系或任期内")
	}
	next[at] = row
	if _, err := DirectServiceSpans(employment, lifetime, next); err != nil {
		return original, nil, err
	}
	return row, next, nil
}
