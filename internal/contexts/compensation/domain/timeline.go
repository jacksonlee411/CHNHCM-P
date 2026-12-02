package domain

import (
	"slices"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/foundation"
)

// ValidThrough is the term set by this version. A successor may supersede it
// earlier. Older facts omit it and retain their original successor boundaries.
type Record[T any] struct {
	ID           string `json:"id"`
	Revision     string `json:"revision"`
	Start        string `json:"start"`
	ValidThrough string `json:"validThrough,omitempty"`
	Active       bool   `json:"active"`
	Operation    string `json:"operation"`
	Reason       string `json:"reason,omitempty"`
	Data         T      `json:"data"`
}

type Timeline[T any] []Record[T]

func (t Timeline[T]) startingBy(day string) int {
	n, exact := slices.BinarySearchFunc(t, day, func(r Record[T], d string) int { return strings.Compare(r.Start, d) })
	if exact {
		return n
	}
	return n - 1
}

func (t Timeline[T]) At(day string) int {
	i := t.startingBy(day)
	if i >= 0 && t[i].ValidThrough != "" && day > t[i].ValidThrough {
		return -1
	}
	return i
}

// ApplicableAt excludes legacy inactive records from business-day decisions.
// They remain addressable by identity for maintenance and history.
func (t Timeline[T]) ApplicableAt(day string) int {
	i := t.At(day)
	if i >= 0 && t[i].Active {
		return i
	}
	return -1
}

// NextBoundary returns the next start or exclusive end, including across a gap.
func (t Timeline[T]) NextBoundary(day string) string {
	i := t.startingBy(day)
	if i >= 0 {
		if until := t.Period(i).Until; until > day {
			return until
		}
	}
	if i+1 < len(t) {
		return t[i+1].Start
	}
	return ""
}

// Maintenance still needs to open an expired version from the directory.
func (t Timeline[T]) MaintenanceIndex(day string) int {
	return max(0, t.startingBy(day))
}

func (t Timeline[T]) Period(index int) foundation.Period {
	r := t[index]
	p := foundation.Period{From: r.Start}
	if index+1 < len(t) {
		p.Until = t[index+1].Start
	}
	if r.ValidThrough != "" && r.ValidThrough < "9999-12-31" {
		end, _ := time.Parse(time.DateOnly, r.ValidThrough)
		until := end.AddDate(0, 0, 1).Format(time.DateOnly)
		if p.Until == "" || until < p.Until {
			p.Until = until
		}
	}
	return p
}

// Removing a version can expose its predecessor only within the predecessor's own term.
func (t Timeline[T]) ApplicableAfterDelete(i int) *Record[T] {
	if i <= 0 {
		return nil
	}
	prev := &t[i-1]
	if !prev.Active || prev.ValidThrough != "" && prev.ValidThrough < t[i].Start {
		return nil
	}
	return prev
}

type Edit struct {
	Action, Date, RecordID, ExpectedRevision string
	ValidThrough                             *string
}

func Conflict() error {
	return foundation.Fail(409, "M09_VERSION_CONFLICT", "资料已变更，请重新读取后核对")
}

func Amend[T any](prior Timeline[T], edit Edit, apply func(T) (T, error)) (Timeline[T], Record[T], error) {
	var target Record[T]
	t := slices.Clone(prior)
	i := -1
	if edit.Action == "CREATE" {
		if len(t) != 0 {
			return nil, target, Conflict()
		}
	} else {
		i = slices.IndexFunc(t, func(r Record[T]) bool { return r.ID == edit.RecordID })
		if i < 0 || t[i].Revision != edit.ExpectedRevision {
			return nil, target, Conflict()
		}
		target = t[i]
	}
	switch edit.Action {
	case "DELETE":
		if i == 0 {
			return nil, target, Invalid("recordId", "首条制度记录须保留，可更正其资料和适用期间")
		}
		return slices.Delete(t, i, i+1), target, nil
	case "CREATE", "ADD":
		if !foundation.ValidDate(edit.Date) || i >= 0 && edit.Date <= target.Start || i+1 < len(t) && edit.Date >= t[i+1].Start {
			return nil, target, Invalid("effectiveDate", "请输入所选位置可用的生效日期")
		}
		target.ID, target.Active = foundation.NewID(), true
		target.Start, target.Operation, target.ValidThrough, target.Reason = edit.Date, edit.Action, "", ""
	case "CORRECT":
		if edit.Date != "" {
			if !foundation.ValidDate(edit.Date) || i > 0 && edit.Date <= t[i-1].Start || i+1 < len(t) && edit.Date >= t[i+1].Start {
				return nil, target, Invalid("effectiveDate", "更正后的日期须留在相邻记录之间")
			}
			target.Start = edit.Date
		}
	default:
		return nil, target, Invalid("action", "所选操作不可用")
	}
	if edit.ValidThrough != nil {
		if !target.Active {
			return nil, target, Invalid("validThrough", "所选历史空档只能更正其起日")
		}
		target.ValidThrough = *edit.ValidThrough
	}
	if target.ValidThrough != "" && (!foundation.ValidDate(target.ValidThrough) || target.ValidThrough < target.Start) {
		return nil, target, Invalid("validThrough", "适用末日须为有效日期，且不得早于生效日期")
	}
	if target.Active {
		data, err := apply(target.Data)
		if err != nil {
			return nil, target, err
		}
		target.Data = data
	}
	target.Revision = foundation.NewID()
	if edit.Action == "CORRECT" {
		t[i] = target
	} else {
		t = slices.Insert(t, i+1, target)
	}
	return t, target, nil
}
