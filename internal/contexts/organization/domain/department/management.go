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

type managementInterval struct {
	start, end string
	mode       ManagementMode
}

func recordedManagementIntervals(rows []Record) []managementInterval {
	var result []managementInterval
	for _, row := range rows {
		if row.State != "active" || row.Data.ManagementMode == "" {
			continue
		}
		start := max(row.Date, row.Data.ManagementFrom)
		if row.End != "" && start >= row.End {
			continue
		}
		if n := len(result); n > 0 && result[n-1].end == start && result[n-1].mode == row.Data.ManagementMode {
			result[n-1].end = row.End
			continue
		}
		result = append(result, managementInterval{start, row.End, row.Data.ManagementMode})
	}
	return result
}

// A recorded parent and concrete BU can stay identical while a department
// starts or stops inheriting later changes. Only identical effective policies
// and identical relation edges permit a write to omit reverse dependencies.
func RequiresRelationClosure(before Timeline, rows []Record) bool {
	// The inherited projection can acquire a new specifying revision even
	// when the edited record keeps both its parent and its BU.
	return len(before.Management) != 0 || Plan(before, rows).Changed ||
		!slices.Equal(recordedManagementIntervals(before.Records), recordedManagementIntervals(rows))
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
	ancestors := make(map[string]string)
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
			if ancestor := ancestors[selected.BU]; ancestor != "" {
				return &QualificationError{Code: "M02_DEPARTMENT_BU_ANCESTOR_CONFLICT", DepartmentID: id, DependencyID: selected.BU, AncestorID: ancestor, Start: day}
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
		previous := ancestors[selected.BU]
		ancestors[selected.BU] = selected.DepartmentID
		for _, child := range children[id] {
			if err := walk(child, selected); err != nil {
				return err
			}
		}
		ancestors[selected.BU] = previous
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

// ManagementMove is an actual transfer between two active BUs. Source record
// changes and independently managed branches whose BU stays the same are not
// transfers. Every interval is half open, including an open-ended last one.
type ManagementMove struct {
	DepartmentID, OldBU, NewBU, Start, End string
}

func ManagementMoves(ctx context.Context, snapshot Snapshot, before, after Timeline) ([]ManagementMove, error) {
	oldPolicies := recordedManagementIntervals(before.Records)
	newPolicies := recordedManagementIntervals(after.Records)
	if len(oldPolicies) == 0 && len(newPolicies) == 0 || slices.Equal(oldPolicies, newPolicies) && !Plan(before, after.Records).Changed {
		return nil, nil
	}
	proposed := snapshot.With(after)
	oldDeps := Discover(snapshot, before.ID, nil, nil)
	newDeps := Discover(proposed, after.ID, nil, nil)
	dates := append(managementBoundaries(snapshot, oldDeps), managementBoundaries(proposed, newDeps)...)
	slices.Sort(dates)
	dates = slices.Compact(dates)
	var moves []ManagementMove
	last := map[string]int{}
	for i, day := range dates {
		original, err := ManagementOn(ctx, snapshot, oldDeps, day)
		if err != nil {
			return nil, err
		}
		current, err := ManagementOn(ctx, proposed, newDeps, day)
		if err != nil {
			return nil, err
		}
		end := ""
		if i+1 < len(dates) {
			end = dates[i+1]
		}
		for _, id := range newDeps.Departments {
			oldBU, newBU := original[id].BU, current[id].BU
			if oldBU == "" || newBU == "" || oldBU == newBU {
				continue
			}
			if j, ok := last[id]; ok && moves[j].End == day && moves[j].OldBU == oldBU && moves[j].NewBU == newBU {
				moves[j].End = end
				continue
			}
			last[id] = len(moves)
			moves = append(moves, ManagementMove{DepartmentID: id, OldBU: oldBU, NewBU: newBU, Start: day, End: end})
		}
	}
	return moves, nil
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
