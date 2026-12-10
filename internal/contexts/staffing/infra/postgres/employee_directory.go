package postgres

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func (s *Store) CanListAssignments(ctx context.Context, c f.Credentials) (yes bool, err error) {
	err = s.within(ctx, c, false, true, func(u *unit) error {
		var e error
		yes, e = u.employmentAllowed(ctx, "directory", "", "", "", true)
		return e
	})
	return
}

func (s *Store) ListAssignments(ctx context.Context, c f.Credentials, q h.AssignmentQuery) (h.EmployeeDirectory, error) {
	return s.directory(ctx, c, q, nil)
}
func (s *Store) PersonnelDirectory(ctx context.Context, c f.Credentials, q h.PersonnelQuery) (h.PersonnelDirectory, error) {
	if !slices.Contains([]string{"", "primary", "secondary"}, q.Primary) {
		return h.PersonnelDirectory{}, f.Fail(400, "EMPLOYEE_QUERY", "主兼岗条件无效")
	}
	if q.Selection != nil {
		seen := map[string]bool{}
		for _, id := range q.Selection.IDs {
			if !f.ValidID(id) || seen[id] {
				return h.PersonnelDirectory{}, f.Fail(400, "EMPLOYEE_QUERY", "所选行无效")
			}
			seen[id] = true
		}
	}
	v, err := s.directory(ctx, c, h.AssignmentQuery{Anchor: q.Anchor, Department: q.Department, Ref: q.Ref, Page: q.Page, PageSize: q.PageSize, Sort: q.Sort}, &q)
	if err != nil {
		return h.PersonnelDirectory{}, err
	}
	out := h.PersonnelDirectory{CanListAssignments: v.CanListAssignments, Selection: v.Selection, Rows: []h.PersonnelRow{}, Departments: v.Departments, Navigation: v.Navigation, People: v.People, Total: v.Total, Assignments: v.Assignments, Keyword: v.Keyword}
	for _, r := range v.Rows {
		row := h.PersonnelRow{ID: r.ID, Person: r.Person, Name: r.Name, Number: r.Number, Historical: r.Historical}
		if r.Employment != "" {
			row.Assignment = &r
			row.Future = r.From > v.BusinessAt
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
func (s *Store) directory(ctx context.Context, c f.Credentials, q h.AssignmentQuery, options *h.PersonnelQuery) (out h.EmployeeDirectory, err error) {
	if q.Anchor != "" && !f.ValidID(q.Anchor) || q.BusinessAt != "" && !f.ValidDate(q.BusinessAt) || q.Department != "" && !f.ValidID(q.Department) || q.Person != "" && !f.ValidID(q.Person) || q.Page < 1 || q.Page > 1000000 || !slices.Contains([]int{20, 50, 100}, q.PageSize) || !slices.Contains([]string{"", "name", "-name", "number", "-number"}, q.Sort) {
		return out, f.Fail(400, "EMPLOYEE_QUERY", "请核对日期、部门及页码")
	}
	personnel := options != nil
	var lookup person.DirectoryLookup
	out.Rows = []h.EmployeeRow{}
	out.Departments = []h.EmployeeDepartment{}
	err = s.within(ctx, c, false, true, func(u *unit) error {
		ok, e := u.employmentAllowed(ctx, "directory", "", "", "", true)
		if e != nil {
			return e
		}
		out.CanListAssignments = ok
		if !ok && !personnel {
			return f.Fail(403, "EMPLOYEE_DIRECTORY", "当前权限不允许查询员工任职")
		}
		out.BusinessAt = q.BusinessAt
		if out.BusinessAt == "" {
			out.BusinessAt = u.now.In(f.Shanghai).Format("2006-01-02")
		}
		// Read the displayed segment and the security department in one source snapshot.
		// Service-scope access is resolved separately against the actual term.
		today := u.now.In(f.Shanghai).Format(time.DateOnly)
		serviceList := personnel && out.BusinessAt == today && hasServiceArrangement(u.guard)
		rows, e := u.tx.Query(ctx, `SELECT h.version,t.id,t.person_id,t.employment_id,t.record_number,d.department_id,e.employer_id,
 d.adopted_department_name,d.adopted_job_name,coalesce(d.adopted_position_name,''),lower(t.period)::text,
 coalesce(ended.first_inactive::text,upper(t.period)::text,''),coalesce(s.department_id::text,''),coalesce(s.grade_id::text,'')`+queryTermSource+`
 JOIN staffing.assignment_placement_details d ON (d.instance_id,d.assignment_id,d.version)=(t.instance_id,t.id,h.version)
 WHERE t.instance_id=$1 AND $4 AND (d.period @> $6::date OR ($5 AND lower(t.period)>$6::date AND d.period @> lower(t.period)))
 AND ($3='' OR t.person_id=NULLIF($3,'')::uuid) ORDER BY t.person_id,t.record_number,lower(t.period),t.id`, s.Instance, today, q.Person, ok || serviceList, personnel, out.BusinessAt)
		if e != nil {
			return e
		}
		type candidate struct {
			h.EmployeeRow
			employer string
		}
		var candidates []candidate
		var ids []string
		u.queryTerms = map[string]assignmentScopeFacts{}
		for rows.Next() {
			var r candidate
			var current assignmentScopeFacts
			if e = rows.Scan(&r.SourceVersion, &r.ID, &r.Person, &r.Employment, &r.RecordNumber, &r.Department, &r.employer, &r.DepartmentName, &r.JobName, &r.PositionName, &r.From, &r.Until, &current.department, &current.grade); e != nil {
				rows.Close()
				return e
			}
			u.queryTerms[r.ID] = current
			r.PrimaryJob = r.RecordNumber == 0
			candidates = append(candidates, r)
			ids = append(ids, r.Person)
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return e
		}
		lookup, e = s.HirePeople.OpenDirectory(u.transactionContext(ctx), c, person.Query{Ref: q.Ref, Page: q.Page, Size: q.PageSize, Sort: q.Sort})
		if e != nil {
			return e
		}
		people, k, e := lookup.Candidates(ids)
		if e != nil {
			return e
		}
		out.Keyword = k
		identities := map[string]person.Summary{}
		for _, p := range people {
			identities[p.ID] = p
		}

		var matching []h.EmployeeRow
		type recordKey struct {
			person string
			number int
		}
		selected := map[recordKey]bool{}
		for _, r := range candidates {
			p, recognized := identities[r.Person]
			if !recognized {
				continue
			}
			key := recordKey{r.Person, r.RecordNumber}
			if personnel && selected[key] {
				continue
			}
			read, e := u.termQuery(ctx, "read", r.ID, r.Person, r.employer, r.Department, false)
			if e != nil {
				return e
			}
			list := false
			if ok && read {
				list, e = u.termQuery(ctx, "directory", r.ID, r.Person, r.employer, r.Department, false)
				if e != nil {
					return e
				}
			}
			if !list && serviceList && r.Period.Includes(today) {
				list, e = u.serviceArrangementReadable(ctx, r.Employment, r.ID, r.Person, r.employer)
				if e != nil {
					return e
				}
			}
			if !list {
				continue
			}
			selected[key] = true
			r.Name, r.Number, r.Historical = p.Name, p.Number, p.Historical
			r.PersonVersion = p.SourceVersion
			matching = append(matching, r.EmployeeRow)
		}

		out.CanListAssignments = ok || len(matching) > 0
		tree, paths, e := directoryDepartments(ctx, u, matching, out.BusinessAt, personnel)
		if e != nil {
			return e
		}
		out.Departments = tree
		var primary string
		var directOnly bool
		if options != nil {
			primary = options.Primary
			directOnly = options.DirectOnly
		}
		kept := matching[:0]
		count := map[string]bool{}
		for _, r := range matching {
			if primary == "primary" && !r.PrimaryJob || primary == "secondary" && r.PrimaryJob {
				continue
			}
			if q.Department != "" && r.Department != q.Department && (directOnly || !slices.Contains(paths[r.ID], q.Department)) {
				continue
			}
			if r.Employment != "" {
				out.Assignments++
			}
			kept = append(kept, r)
			count[r.Person] = true
		}
		mixed := personnel && primary == "" && q.Department == ""
		var keys []person.DirectoryKey
		if mixed {
			for _, r := range kept {
				keys = append(keys, person.DirectoryKey{Person: r.Person, ID: r.ID, Order: r.RecordNumber})
			}
		}
		if mixed {
			assignments := make(map[string]h.EmployeeRow, len(kept))
			for _, r := range kept {
				assignments[r.ID] = r
			}
			page, err := lookup.Page(keys, q.Anchor)
			if err != nil {
				return err
			}
			out.Total, out.People, out.Keyword = page.Total, page.Total-len(kept)+len(count), page.Keyword
			if options.Selection != nil {
				base, found, err := lookup.SelectionState(keys, options.Selection.IDs)
				if err != nil {
					return err
				}
				out.Selection = directorySelection(*options, kept, u.guard.Principal().SessionID, out.BusinessAt, out.CanListAssignments, base, found, out.Total)
			}
			for _, p := range page.Rows {
				row, found := assignments[p.Key]
				if !found {
					row = h.EmployeeRow{ID: p.ID, Person: p.ID, Name: p.Name, Number: p.Number, Historical: p.Historical}
				}
				out.Rows = append(out.Rows, row)
			}
			if page.Nav.Position > 0 {
				link := func(key string) *h.AssignmentLink {
					if key == "" {
						return nil
					}
					if r, ok := assignments[key]; ok {
						return directoryLink(r)
					}
					return &h.AssignmentLink{Person: key}
				}
				out.Navigation = &h.AssignmentNav{Position: page.Nav.Position, Previous: link(page.Nav.Prev), Next: link(page.Nav.Next)}
			}
			return nil
		}
		slices.SortFunc(kept, func(a, b h.EmployeeRow) int {
			order := cmp.Compare(a.Number, b.Number)
			if strings.TrimPrefix(q.Sort, "-") == "name" {
				order = cmp.Compare(a.Name, b.Name)
			}
			if strings.HasPrefix(q.Sort, "-") {
				order = -order
			}
			return cmp.Or(order, cmp.Compare(a.Person, b.Person), cmp.Compare(a.RecordNumber, b.RecordNumber), cmp.Compare(a.ID, b.ID))
		})
		out.People, out.Total = len(count), len(kept)
		if personnel && options.Selection != nil {
			requested := make(map[string]bool, len(options.Selection.IDs))
			for _, id := range options.Selection.IDs {
				requested[id] = true
			}
			found := 0
			for _, r := range kept {
				if requested[r.ID] {
					found++
				}
			}
			out.Selection = directorySelection(*options, kept, u.guard.Principal().SessionID, out.BusinessAt, out.CanListAssignments, "", found, out.Total)
		}
		if q.Anchor != "" {
			for index, row := range kept {
				if row.ID != q.Anchor {
					continue
				}
				nav := h.AssignmentNav{Position: index + 1}
				if index > 0 {
					r := kept[index-1]
					nav.Previous = directoryLink(r)
				}
				if index+1 < len(kept) {
					r := kept[index+1]
					nav.Next = directoryLink(r)
				}
				out.Navigation = &nav
				break
			}
		}
		from := min((q.Page-1)*q.PageSize, len(kept))
		out.Rows = append(out.Rows, kept[from:min(from+q.PageSize, len(kept))]...)
		return nil
	})
	if err == nil && personnel && q.Ref != "" {
		err = lookup.Renew(ctx)
	}
	return
}

func directoryLink(r h.EmployeeRow) *h.AssignmentLink {
	link := &h.AssignmentLink{Person: r.Person}
	if r.Employment != "" {
		link.Assignment = r.ID
	}
	return link
}
