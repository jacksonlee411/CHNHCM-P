package department

import (
	"context"
	"slices"
	"strings"
)

// ManagementSource identifies the department record that actually specified the BU.
type ManagementSource struct {
	BU, DepartmentID, RecordID, Revision string
}

func managementModeAt(r *Record, day string) ManagementMode {
	if r.Data.ManagementFrom != "" && day < r.Data.ManagementFrom {
		return ""
	}
	return r.Data.ManagementMode
}

// ManagementOn resolves an entire locked component once for the business day.
// Each path maintains its own ancestor BUs. An explicit branch stops inherited
// ownership from propagating, while deeper explicit values are still checked.
func ManagementOn(ctx context.Context, s Snapshot, deps Dependencies, day string) (map[string]ManagementSource, error) {
	records := make(map[string]*Record, len(deps.Departments))
	children := make(map[string][]string)
	for _, id := range deps.Departments {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t := s.Department(id)
		if t == nil {
			continue
		}
		r := recordAt(t.Records, day)
		if r != nil && r.State == "active" && (r.End == "" || day < r.End) {
			records[id] = r
			children[r.Data.Parent] = append(children[r.Data.Parent], id)
		}
	}
	for _, id := range deps.Departments {
		r := records[id]
		if r != nil && r.Data.Parent != "" && records[r.Data.Parent] == nil {
			return nil, invalidRelation("M02_DEPARTMENT_PARENT_INVALID", id, r.Data.Parent, day)
		}
	}
	actual := make(map[string]ManagementSource, len(records))
	ancestors := make(map[string]int)
	var walk func(string, ManagementSource) error
	walk = func(id string, parent ManagementSource) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		r := records[id]
		selected := ManagementSource{BU: r.Data.BU, DepartmentID: id, RecordID: r.ID, Revision: r.Revision}
		switch managementModeAt(r, day) {
		case ManagementInherited:
			if r.Data.Parent == "" {
				return invalidRelation("M02_DEPARTMENT_PARENT_INVALID", id, "", day)
			}
			selected = parent
		case ManagementDesignated:
			if ancestors[selected.BU] != 0 {
				return invalidRelation("M02_DEPARTMENT_BU_ANCESTOR_CONFLICT", id, selected.BU, day)
			}
		case "":
			// Before adoption the recorded BU is the fact. Equal values on
			// that old edge do not establish a historical choice to inherit.
			if r.Data.Parent != "" && parent.BU != selected.BU {
				return invalidRelation("M02_DEPARTMENT_PARENT_INVALID", id, r.Data.Parent, day)
			}
		default:
			return invalidRelation("M02_DEPARTMENT_BU_CONFLICT", id, selected.BU, day)
		}
		unit := s.BU(selected.BU)
		if unit == nil || !activeBURecord(BUAt(unit.Records, day)) {
			return invalidRelation("M02_DEPARTMENT_BU_CONFLICT", id, selected.BU, day)
		}
		actual[id] = selected
		ancestors[selected.BU]++
		for _, child := range children[id] {
			if err := walk(child, selected); err != nil {
				return err
			}
		}
		ancestors[selected.BU]--
		return nil
	}
	for _, root := range children[""] {
		if err := walk(root, ManagementSource{}); err != nil {
			return nil, err
		}
	}
	if len(actual) != len(records) {
		for _, id := range deps.Departments {
			if r := records[id]; r != nil && actual[id].BU == "" {
				return nil, invalidRelation("M02_DEPARTMENT_HIERARCHY_CYCLE", id, r.Data.Parent, day)
			}
		}
	}
	return actual, nil
}

func managementBoundaries(s Snapshot, deps Dependencies) []string {
	var dates []string
	for _, id := range deps.Departments {
		if t := s.Department(id); t != nil {
			for _, r := range t.Records {
				dates = append(dates, r.Date, r.End, r.Data.ManagementFrom)
			}
		}
	}
	for _, id := range deps.BUs {
		if b := s.BU(id); b != nil {
			for _, r := range b.Records {
				dates = append(dates, r.Date, r.End)
			}
		}
	}
	slices.Sort(dates)
	return slices.DeleteFunc(slices.Compact(dates), func(day string) bool { return day == "" })
}

func validateManagementPeriods(ctx context.Context, s Snapshot, deps Dependencies) error {
	for _, day := range managementBoundaries(s, deps) {
		if _, err := ManagementOn(ctx, s, deps, day); err != nil {
			return err
		}
	}
	return nil
}

type ManagementPeriod struct {
	Start, End string
	Source     ManagementSource
}

// EffectiveManagementPeriods is a derived date index. Inherited departments
// carry the real specifying record; no new department operation is synthesized.
func EffectiveManagementPeriods(ctx context.Context, s Snapshot, deps Dependencies) (map[string][]ManagementPeriod, error) {
	out := make(map[string][]ManagementPeriod)
	dates := managementBoundaries(s, deps)
	for i, day := range dates {
		active, err := ManagementOn(ctx, s, deps, day)
		if err != nil {
			return nil, err
		}
		end := ""
		if i+1 < len(dates) {
			end = dates[i+1]
		}
		for id, source := range active {
			periods := out[id]
			n := len(periods)
			if n > 0 && periods[n-1].End == day && periods[n-1].Source == source {
				periods[n-1].End = end
			} else {
				periods = append(periods, ManagementPeriod{Start: day, End: end, Source: source})
			}
			out[id] = periods
		}
	}
	return out, nil
}

// Current maintenance uses the future first or last applicable fact for an
// inactive department, matching the ordinary scope record selection.
func (t Timeline) ManagementAt(day string) ManagementSource {
	if len(t.Management) > 0 {
		i, _ := slices.BinarySearchFunc(t.Management, day, func(p ManagementPeriod, day string) int { return strings.Compare(p.Start, day) })
		if i >= len(t.Management) || t.Management[i].Start != day {
			i--
		}
		return t.Management[max(i, 0)].Source
	}
	if r := ScopeRecord(t, day); r != nil {
		return ManagementSource{BU: r.Data.BU, DepartmentID: t.ID, RecordID: r.ID, Revision: r.Revision}
	}
	return ManagementSource{}
}
