// Package application defines the population, grouping and content of HR service reports.
package application

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	report "chnhcm.local/chnhcm/internal/contexts/analytics/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func Normalize(q report.Filter) (report.Filter, error) {
	q.Person, q.BU = strings.TrimSpace(q.Person), strings.TrimSpace(q.BU)
	q.Area, q.Subarea = strings.TrimSpace(q.Area), strings.TrimSpace(q.Subarea)
	if q.Scope == "" {
		q.Scope = "all"
	}
	valid := f.ValidDate(q.ReportDay) && (q.Mode == "daily" || q.Mode == "bydate")
	for _, value := range []string{q.Person, q.BU, q.Area, q.Subarea} {
		valid = valid && utf8.RuneCountInString(value) <= 160
	}
	switch q.Scope {
	case "all", "unregistered":
		valid = valid && q.Area == "" && q.Subarea == ""
	case "direct", "subtree":
		valid = valid && q.Area != "" && q.Subarea == ""
	case "child":
		valid = valid && q.Area != "" && q.Subarea != ""
	default:
		valid = false
	}
	if !valid {
		return q, f.Fail(422, "REPORT_FILTER", "请核对报告日期、统计权限方式和服务范围")
	}
	return q, nil
}

func Matches(q report.Filter, row report.Member) bool {
	if q.Person != "" && q.Person != row.Person && q.Person != row.Name && q.Person != row.Number {
		return false
	}
	if q.BU != "" && q.BU != row.BU && q.BU != row.BUCode {
		return false
	}
	if q.Scope == "all" {
		return true
	}
	if q.Scope == "unregistered" {
		return row.Kind == "unregistered"
	}
	if row.Area == "" || q.Area != row.Area && q.Area != row.AreaName {
		return false
	}
	switch q.Scope {
	case "direct":
		return row.Subarea == ""
	case "subtree":
		return true
	case "child":
		return row.Subarea != "" && (q.Subarea == row.Subarea || q.Subarea == row.SubareaName)
	}
	return false
}

func Summarize(q report.Filter, rows []report.Member, detail bool) report.Result {
	type counter struct {
		group  report.Group
		people map[string]bool
	}
	groups := map[[2]string]*counter{}
	people, assignments := map[string]bool{}, map[string]bool{}
	out := report.Result{Filter: q, Metric: report.MetricVersion, Groups: []report.Group{}}
	for _, r := range rows {
		if assignments[r.Assignment] {
			continue
		}
		assignments[r.Assignment], people[r.Person] = true, true
		k := [2]string{r.Area, r.Subarea}
		c := groups[k]
		if c == nil {
			c = &counter{group: report.Group{Area: r.Area, AreaName: r.AreaName, Subarea: r.Subarea, SubareaName: r.SubareaName}, people: map[string]bool{}}
			groups[k] = c
		}
		c.group.Assignments++
		c.people[r.Person] = true
		if detail {
			out.Rows = append(out.Rows, r)
		}
	}
	out.Assignments, out.People = len(assignments), len(people)
	for _, c := range groups {
		c.group.People = len(c.people)
		out.Groups = append(out.Groups, c.group)
	}
	slices.SortFunc(out.Groups, func(a, b report.Group) int {
		return cmp.Or(cmp.Compare(a.AreaName, b.AreaName), cmp.Compare(a.Area, b.Area), cmp.Compare(a.SubareaName, b.SubareaName), cmp.Compare(a.Subarea, b.Subarea))
	})
	return out
}
