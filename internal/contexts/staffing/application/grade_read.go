package application

import (
	"context"
	"slices"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func directoryRead(ctx context.Context, u Unit, k d.Kind, enterprise string) (access.Decision, error) {
	if k != d.Grade {
		return decide(ctx, u, k, enterprise, "read", nil)
	}
	entry, err := access.PaySourceEntry(ctx, u.Access(), enterprise, string(d.Grade))
	if err != nil {
		return access.Decision{}, err
	}
	if !entry {
		return access.Decision{}, gradeReadDenied()
	}
	// Only enterprise-wide fields apply before a grade has been identified.
	read, err := allowed(ctx, u, k, enterprise, "read")
	if read.ReadFields == nil {
		read.ReadFields = []string{}
	}
	return read, err
}

func gradeReadDenied() error {
	return foundation.Fail(403, "M03_FORBIDDEN", "当前没有执行此操作的权限")
}

func gradeSourceDecision(ctx context.Context, u Unit, t d.Timeline, r d.Record, date string, history bool) (access.Decision, error) {
	guard := u.Access()
	fact := access.PaySourceFact{
		InstanceID: guard.Principal().InstanceID, EnterpriseID: t.Enterprise, Kind: string(d.Grade), ObjectID: t.ID,
		BusinessAt: date, SourceVersion: t.Source, RecordID: r.ID, Revision: r.Revision,
	}
	return access.PaySourceRead(ctx, guard, fact, history)
}

func currentGradeRead(ctx context.Context, u Unit, t d.Timeline, history bool) (access.Decision, error) {
	if len(t.Records) == 0 {
		return access.Decision{}, nil
	}
	day := today(u)
	i, status := selected(t, day)
	if status == "not_effective" {
		day = t.Records[i].Date
	}
	return gradeSourceDecision(ctx, u, t, t.Records[i], day, history)
}

func gradeNotVisible() error {
	return foundation.Fail(404, "M03_OBJECT_NOT_FOUND", "资料不存在或当前不可见")
}

func gradeHistoryAccess(ctx context.Context, u Unit, t d.Timeline) (read, history access.Decision, err error) {
	read, err = currentGradeRead(ctx, u, t, false)
	if err != nil {
		return
	}
	if !read.Allowed {
		return read, history, gradeNotVisible()
	}
	history, err = currentGradeRead(ctx, u, t, true)
	if err == nil && !history.Allowed {
		err = gradeReadDenied()
	}
	return
}

func mergeGradeFields(fields, add []string) []string {
	for _, field := range add {
		if !slices.Contains(fields, field) {
			fields = append(fields, field)
		}
	}
	return fields
}

func gradeDetail(ctx context.Context, u Unit, t d.Timeline, record string, exact bool, enterprise access.Decision) (s.View, error) {
	if len(t.Records) == 0 {
		return nil, gradeReadDenied()
	}
	day := today(u)
	current, status := selected(t, day)
	i := current
	if j := d.Index(t, record); j >= 0 {
		i = j
	}
	if exact || i != current || status == "not_effective" {
		day = t.Records[i].Date
	}
	read, err := gradeSourceDecision(ctx, u, t, t.Records[i], day, exact)
	if err != nil {
		return nil, err
	}
	if !read.Allowed {
		if exact {
			return nil, gradeReadDenied()
		}
		return nil, gradeNotVisible()
	}
	history := read
	if !exact {
		history, err = gradeSourceDecision(ctx, u, t, t.Records[i], day, true)
		if err != nil {
			return nil, err
		}
	}
	if !enterprise.Allowed && !has(read.ReadFields, "effectiveDate") {
		if !exact && i != current {
			if !history.Allowed {
				return nil, gradeReadDenied()
			}
			read = history
		}
		t.Records = []d.Record{t.Records[i]}
	} else {
		t.Records = slices.Clone(t.Records)
	}
	for j, r := range t.Records {
		if !enterprise.Allowed {
			t.Records[j].Summary = d.Audit{}
		}
		if len(t.Records) == 1 {
			continue
		}
		part, err := gradeSourceDecision(ctx, u, t, r, r.Date, exact)
		if err != nil {
			return nil, err
		}
		if !part.Allowed {
			return nil, gradeReadDenied()
		}
		read.ReadFields = intersection(read.ReadFields, part.ReadFields)
	}
	out, err := detailView(ctx, u, t, read, record, exact)
	if err != nil {
		return nil, err
	}
	out["capabilities"].(s.View)["actions"].(map[string]bool)["history.read"] = history.Allowed
	return out, nil
}

type readableGrade struct {
	head   d.Timeline
	fields []string
}

// A fixed selection and the directory use the same current grants. Only the
// directory evaluates field values: a later rename cannot change a captured ID.
func gradeQueryRows(ctx context.Context, u Unit, enterprise string, q s.Query, read access.Decision) ([]readableGrade, access.Decision, error) {
	ts, err := u.Current(ctx, d.Grade)
	if err != nil {
		return nil, read, err
	}
	var rows []readableGrade
	fields := slices.Clone(read.ReadFields)
	for _, t := range ts {
		row, err := currentGradeRead(ctx, u, t, false)
		if err != nil {
			return nil, read, err
		}
		if !row.Allowed {
			continue
		}
		fields = mergeGradeFields(fields, row.ReadFields)
		if q.FilterField != "" && !has(row.ReadFields, q.FilterField) ||
			q.Status != "" && q.Status != "all" && !has(row.ReadFields, "status") ||
			strings.TrimSpace(q.Q) != "" && !has(row.ReadFields, "code") && !has(row.ReadFields, "name") {
			continue
		}
		rows = append(rows, readableGrade{head: t, fields: row.ReadFields})
	}
	if err := queryCheck(ctx, u, d.Grade, enterprise, q, fields); err != nil {
		return nil, read, err
	}
	slices.Sort(fields)
	read.ReadFields = fields
	return rows, read, nil
}

func gradeList(ctx context.Context, u Unit, enterprise string, q s.Query, read access.Decision) ([]s.View, access.Decision, map[string]d.Timeline, error) {
	grades, read, err := gradeQueryRows(ctx, u, enterprise, q, read)
	if err != nil {
		return nil, read, nil, err
	}
	rows := []s.View{}
	heads := map[string]d.Timeline{}
	for _, grade := range grades {
		v, err := summary(ctx, u, grade.head, grade.fields)
		if err != nil {
			return nil, read, nil, err
		}
		if matches(v, q) {
			rows = append(rows, v)
			heads[grade.head.ID] = grade.head
		}
	}
	sortViews(rows, q.Sort, read.ReadFields)
	return rows, read, heads, nil
}
