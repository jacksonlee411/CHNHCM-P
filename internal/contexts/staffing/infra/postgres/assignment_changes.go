package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (u *unit) historyScope(ctx context.Context, person, id string) (h.Action, bool, error) {
	a, e := u.assignmentAt(ctx, id, "", "")
	if e != nil {
		return a, false, e
	}
	if a.Person != person {
		return a, false, unknownAssignment()
	}
	// Listing can be scoped to either side of a move on this actual term.
	// Capability reads use its published arrangements, even for an empty log.
	rows, err := u.tx.Query(ctx, `SELECT $4::uuid::text UNION
		SELECT department_id::text FROM staffing.assignment_placement_details
		WHERE instance_id=$1 AND assignment_id=$2 AND version=$3 AND department_id IS NOT NULL`,
		u.store.Instance, id, a.SourceVersion, a.Department)
	if err != nil {
		return a, false, err
	}
	departments, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return a, false, err
	}
	for _, dept := range departments {
		history, err := u.employmentAllowed(ctx, "history", person, a.Employer, dept, false)
		if err != nil {
			return a, false, err
		}
		if !history {
			continue
		}
		list, err := u.employmentAllowed(ctx, "register.read", person, a.Employer, dept, false)
		if err != nil || list {
			return a, list, err
		}
	}
	// assignmentAt uses today's placement. A dedicated grant names the
	// original department, even after a transfer. Listing still requires
	// register.read and each revision is checked by readActionOriginal.
	if a.Kind == "Hire" && a.RecordNumber == 0 {
		origin, err := u.assignmentIdentity(ctx, id)
		if err != nil {
			return a, false, err
		}
		list, err := u.employmentAllowed(ctx, "register.read", person, origin.Employer, origin.Department, false)
		if err != nil || !list {
			return a, false, err
		}
		visible, err := u.originalDisclosure(ctx, origin)
		return a, visible.to, err
	}
	return a, false, nil
}

func (s *Store) AssignmentHistoryAccess(ctx context.Context, c f.Credentials, person, id string) (primary, history bool, err error) {
	err = s.within(ctx, c, false, true, func(u *unit) error {
		a, ok, e := u.historyScope(ctx, person, id)
		primary, history = a.PrimaryJob, ok
		return e
	})
	return
}

var jobHistoryNames = map[string]string{"Hire": "入职", "CancelHire": "撤销入职", "DataChange": "地点变更", "Transfer": "调动", "AdditionalAssignment": "新增兼岗", "ParallelEmployment": "新增并行工作关系", "ProbationStart": "试用开始", "ConfirmEmployment": "转正", "GradeRecord": "补记实际职级", "Promotion": "晋升", "SetManager": "指定经理", "EndAssignment": "结束任职", "Leave": "离职", "Rehire": "再聘"}

func jobHistoryLabel(a h.Action) string {
	name := jobHistoryNames[a.Kind]
	if name == "" {
		name = a.Kind
	}
	switch a.Operation {
	case "Rebase":
		return name + "来源修订"
	case "Correct":
		return "更正" + name
	case "Delete", "Withdraw":
		return "撤去" + name
	case "Redate":
		return "调整" + name + "生效日期"
	}
	return name
}

type jobHistoryValues struct {
	location, grade, department, jobID, job, day string
}

// Use the names adopted by this revision, after the original and its listing
// sides have both been projected for the reader.
func jobHistorySides(original h.Original, listed, showDepartment map[string]bool) (before, after jobHistoryValues) {
	if v := original.LocationChange; v != nil {
		if v.Before != nil {
			before.location = v.Before.Name
		}
		after.location = v.After.Name
	}
	if v := original.Promotion; v != nil {
		if v.Before != nil {
			before.grade = v.Before.Name
		}
		after.grade = v.After.Name
	}
	if v := original.Transfer; v != nil {
		if listed[v.BeforeDepartment] {
			before.jobID, before.job = v.BeforeJob, v.BeforeJobName
			if showDepartment[v.BeforeDepartment] {
				before.department = v.BeforeDepartmentName
			}
		}
		if listed[v.After.Department] && len(v.After.Segments) > 0 {
			segment := v.After.Segments[0]
			after.jobID, after.job = v.After.Job, segment.JobName
			if showDepartment[v.After.Department] {
				after.department = segment.DepartmentName
			}
		}
	}
	before.day, after.day = original.Action.BusinessDate, original.Action.BusinessDate
	return
}

func (after jobHistoryValues) differences(before jobHistoryValues) []f.HistoryDifference {
	var diffs []f.HistoryDifference
	add := func(key, label, old, value string) {
		if old != value {
			diffs = append(diffs, f.HistoryDifference{FieldKey: key, Field: label, Before: old, After: value})
		}
	}
	add("location", "工作地点", before.location, after.location)
	add("grade", "职级", before.grade, after.grade)
	add("department", "部门", before.department, after.department)
	if before.job != after.job || (before.job != "" && before.jobID != "" && after.jobID != "" && before.jobID != after.jobID) {
		diffs = append(diffs, f.HistoryDifference{FieldKey: "job", Field: "职务", Before: before.job, After: after.job})
	}
	add("effectiveDate", "生效日期", before.day, after.day)
	return diffs
}

func (s *Store) AssignmentChanges(ctx context.Context, c f.Credentials, person, id string, allowedRevisions map[string]bool) (items []f.HistoryEntry, err error) {
	err = s.within(ctx, c, false, true, func(u *unit) error {
		term, allowed, e := u.historyScope(ctx, person, id)
		if e != nil {
			return e
		}
		if !allowed {
			return unknownAssignment()
		}
		// The publication which first included a revision identifies the operation
		// that issued it, including any companion and derived revisions.
		rows, e := u.tx.Query(ctx, `SELECT r.action_id::text,r.revision::text,issued.version::text,coalesce(src.previous::text,''),
			coalesce(r.previous_revision::text,''),r.operation,r.recorded_at,coalesce(nullif(r.operator_display_name,''),nullif(r.operator_login,''),r.actor::text)
		FROM staffing.employment_revision_details r JOIN staffing.employment_revision_publication issued USING(instance_id,assignment_id,action_id,revision)
		JOIN staffing.assignment_source src USING(instance_id,assignment_id,version)
		JOIN staffing.employment_action a ON (a.instance_id,a.id)=(r.instance_id,r.action_id)
		WHERE r.instance_id=$1 AND (r.assignment_id=$2 OR (a.employment_id=$3 AND a.kind IN ('ProbationStart','ConfirmEmployment','Leave')))
		ORDER BY (r.operation='Rebase'),r.recorded_at DESC,r.revision`, s.Instance, id, term.Employment)
		if e != nil {
			return e
		}
		type issued struct {
			ID, Revision, Group, Previous, PreviousRevision, Operation string
			At                                                         time.Time
			Actor                                                      string
		}
		all, e := pgx.CollectRows(rows, pgx.RowToStructByPos[issued])
		if e != nil {
			return e
		}
		groups := map[string]int{}
		type comparison struct {
			group                       int
			operation, previousRevision string
			before, after               jobHistoryValues
		}
		var comparisons []comparison
		issuedValues := map[string]jobHistoryValues{}
		for _, r := range all {
			if allowedRevisions != nil && !allowedRevisions[r.Revision] {
				continue
			}
			var original h.Original
			e := u.readActionOriginal(ctx, c, r.ID, r.Revision, &original)
			var denied *f.Fault
			if errors.As(e, &denied) && (denied.Status == 403 || denied.Status == 404) {
				continue
			}
			if e != nil {
				return e
			}
			a := original.Action
			a.Operation = r.Operation
			depts := []string{a.Department}
			if original.Transfer != nil {
				depts = []string{original.Transfer.BeforeDepartment, original.Transfer.After.Department}
			}
			if h.RelationAction(a.Kind) {
				depts = []string{term.Department}
			}
			listed, operator := false, false
			visibleDepartments := map[string]bool{}
			departmentNames := map[string]bool{}
			for _, dept := range depts {
				if visibleDepartments[dept] || (dept == "" && a.Kind == "Transfer") {
					continue
				}
				ok, e := u.employmentAllowed(ctx, "register.read", person, term.Employer, dept, false)
				if e != nil {
					return e
				}
				if !ok {
					continue
				}
				listed = true
				visibleDepartments[dept] = true
				if original.Transfer != nil {
					departmentNames[dept], e = u.employmentAllowed(ctx, "register.read", person, term.Employer, dept, false, "department")
					if e != nil {
						return e
					}
				}
				ok, e = u.employmentAllowed(ctx, "register.read", person, term.Employer, dept, false, "operator")
				if e != nil {
					return e
				}
				operator = operator || ok
			}
			if !listed {
				continue
			}
			label := jobHistoryLabel(a)
			index, ok := groups[r.Group]
			if !ok {
				index = len(items)
				groups[r.Group] = index
				items = append(items, f.HistoryEntry{ID: r.Group, Previous: r.Previous, Source: "job", Day: a.BusinessDate, At: r.At, Diffs: []f.HistoryDifference{}})
			}
			item := &items[index]
			if operator {
				item.Operator = r.Actor
			}
			if (r.Operation != "Rebase" || item.Action == "") && !slices.Contains(strings.Split(item.Action, "、"), label) {
				if item.Action != "" {
					item.Action += "、"
				}
				item.Action += label
			}
			item.Originals = append(item.Originals, f.HistoryOriginal{ID: r.ID, Revision: r.Revision, Label: label})
			before, after := jobHistorySides(original, visibleDepartments, departmentNames)
			issuedValues[r.Revision] = after
			if r.Operation != "Rebase" {
				comparisons = append(comparisons, comparison{group: index, operation: r.Operation, previousRevision: r.PreviousRevision, before: before, after: after})
			}
		}
		for _, change := range comparisons {
			before, after := change.before, change.after
			switch change.operation {
			case "Correct", "Redate":
				// A correction replaces the last issued value of this action.
				// A predecessor outside the readable revisions supplies no fields.
				var visible bool
				before, visible = issuedValues[change.previousRevision]
				if !visible {
					before.day = after.day
				}
			case "Delete", "Withdraw":
				before, after = after, before
			}
			item := &items[change.group]
			item.Diffs = append(item.Diffs, after.differences(before)...)
		}
		return nil
	})
	return
}
