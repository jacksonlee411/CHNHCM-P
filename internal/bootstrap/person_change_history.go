package bootstrap

import (
	"cmp"
	"container/heap"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	p "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type changeRequest struct {
	Mode       string `json:"mode,omitempty"`
	Assignment string `json:"assignmentId,omitempty"`
	Source     string `json:"source,omitempty"`
	Snapshot   string `json:"snapshotRef,omitempty"`
	Through    string `json:"throughSourceVersion,omitempty"`
	Page       *int   `json:"page,omitempty"`
	Size       *int   `json:"pageSize,omitempty"`
	Field      string `json:"filterField,omitempty"`
	Operator   string `json:"filterOperator,omitempty"`
	Value      string `json:"filterValue,omitempty"`
}
type historyAccess struct {
	Mode    string   `json:"mode"`
	Sources []string `json:"sources"`
}
type historyPage struct {
	historyAccess
	Snapshot string           `json:"snapshotRef"`
	Items    []f.HistoryEntry `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	Size     int              `json:"pageSize"`
	Fields   []string         `json:"readFields"`
	Actions  []string         `json:"actions"`
}

func unavailableHistory() error { return f.Fail(404, "PERSON_UNAVAILABLE", "所选资料不可用") }
func invalidHistory(field string) error {
	message := "日志查询条件不可用"
	if field == "filterValue" {
		message = "筛选值无效"
	}
	return &f.Fault{Status: 400, Code: "PERSON_INVALID_INPUT", Field: field, Message: message}
}
func (a *API) personChanges(w http.ResponseWriter, r *http.Request) {
	if _, e := queryValues(r); e != nil {
		writeError(w, e)
		return
	}
	id := r.PathValue("id")
	if !f.ValidID(id) {
		writeError(w, unavailableHistory())
		return
	}
	var q changeRequest
	raw, e := decode(r, &q)
	if e != nil {
		writeError(w, e)
		return
	}
	var keys map[string]json.RawMessage
	if e = json.Unmarshal(raw, &keys); e != nil {
		writeError(w, e)
		return
	}
	c := credentials(r)
	ctx := r.Context()
	if _, ok := keys["mode"]; !ok {
		if keys["assignmentId"] != nil || keys["source"] != nil || keys["snapshotRef"] != nil {
			writeError(w, invalidHistory("mode"))
			return
		}
		var old p.ChangeQuery
		if e = json.Unmarshal(raw, &old); e != nil {
			writeError(w, invalidHistory("page"))
			return
		}
		v, e := a.Runtime.Personnel.Changes(ctx, c, id, old)
		respond(w, 200, v, e)
		return
	}
	for k, v := range keys {
		if string(v) == "null" || (k == "assignmentId" || k == "source" || k == "snapshotRef" || k == "mode" || k == "throughSourceVersion") && string(v) == `""` {
			writeError(w, invalidHistory(k))
			return
		}
	}
	if q.Mode != "access" && q.Mode != "unified" || q.Through != "" || q.Mode == "access" && (len(keys) > 2 || len(keys) == 2 && q.Assignment == "") {
		writeError(w, invalidHistory("mode"))
		return
	}
	sources, e := a.historyAccess(ctx, c, id, q.Assignment)
	if e != nil {
		writeError(w, e)
		return
	}
	if q.Mode == "access" {
		respond(w, 200, historyAccess{"access", sources}, nil)
		return
	}
	if len(sources) == 0 {
		writeError(w, unavailableHistory())
		return
	}
	v, e := a.personHistoryPage(ctx, c, id, sources, q)
	respond(w, 200, v, e)
}
func (a *API) historyAccess(ctx context.Context, c f.Credentials, person, assignment string) ([]string, error) {
	sources := []string{}
	primary, job := true, false
	if assignment != "" {
		var e error
		primary, job, e = a.Runtime.Hires.AssignmentHistoryAccess(ctx, c, person, assignment)
		if e != nil {
			var fault *f.Fault
			if errors.As(e, &fault) && (fault.Status == 403 || fault.Status == 404) {
				return nil, unavailableHistory()
			}
			return nil, e
		}
	}
	if primary {
		read, history, e := a.Runtime.Personnel.ChangeAccess(ctx, c, person)
		if e != nil {
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Status != 403 && fault.Status != 404 {
				return nil, e
			}
		}
		if !read && assignment == "" {
			return nil, unavailableHistory()
		}
		if history {
			sources = append(sources, "profile")
		}
	}
	if job {
		sources = append(sources, "job")
	}
	if assignment != "" {
		ok, e := a.Runtime.Compensation.PayHistoryAccess(ctx, c, assignment)
		if e != nil {
			return nil, e
		}
		if ok {
			sources = append(sources, "pay")
		}
	}
	return sources, nil
}

func (a *API) personHistoryPage(ctx context.Context, c f.Credentials, id string, sources []string, q changeRequest) (out historyPage, err error) {
	page, size := 1, 20
	if q.Page != nil {
		page = *q.Page
	}
	if q.Size != nil {
		size = *q.Size
	}
	if page < 1 || !slices.Contains([]int{20, 50, 100}, size) {
		return out, invalidHistory("page")
	}
	principal, e := a.Runtime.Access.Session(ctx, c)
	if e != nil {
		return out, e
	}
	owner := p.HistoryOwner{Instance: principal.InstanceID, Subject: principal.ID, Session: principal.SessionID, Person: id, Assignment: q.Assignment}
	scope := p.HistoryScope{Sources: sources, Versions: map[string]map[string]bool{}}
	if q.Snapshot != "" {
		scope, e = a.Runtime.Personnel.LoadHistoryScope(ctx, owner, q.Snapshot)
		if e != nil {
			return out, e
		}
		sources = slices.DeleteFunc(slices.Clone(sources), func(s string) bool { return !slices.Contains(scope.Sources, s) })
	}
	if q.Source != "" && !slices.Contains(sources, q.Source) {
		return out, invalidHistory("source")
	}
	out.historyAccess = historyAccess{"unified", sources}
	fields := map[string]bool{}
	actions := map[string]bool{}
	var chains [][]f.HistoryEntry
	for _, source := range sources {
		var rows []f.HistoryEntry
		switch source {
		case "profile":
			result, e := a.Runtime.Personnel.HistoryChanges(ctx, c, id, scope.Through)
			if e != nil {
				return out, e
			}
			scope.Through = result.Through
			if q.Source == "" || q.Source == source {
				for _, field := range result.ReadFields {
					fields[field] = true
				}
			}
			for _, g := range result.Items {
				rows = append(rows, f.HistoryEntry{ID: g.Version, Previous: g.Previous, PublishedPrevious: g.Previous, Source: "profile", At: g.At, Operator: g.Operator, Action: g.Action, Diffs: g.Diffs, Originals: []f.HistoryOriginal{{ID: id, Revision: g.Version, Label: "个人资料"}}})
			}
		case "job":
			rows, e = a.Runtime.Hires.AssignmentChanges(ctx, c, id, q.Assignment, scope.Versions[source])
		case "pay":
			rows, e = a.Runtime.Compensation.PayHistory(ctx, c, q.Assignment)
		}
		if e != nil {
			return out, e
		}
		if source != "profile" {
			if q.Snapshot == "" {
				versions := map[string]bool{}
				for _, row := range rows {
					versions[row.ID] = true
					for _, original := range row.Originals {
						versions[original.Revision] = true
					}
				}
				scope.Versions[source] = versions
			} else {
				rows = slices.DeleteFunc(rows, func(v f.HistoryEntry) bool { return !scope.Versions[source][v.ID] })
			}
			rows = orderedHistory(rows)
		}
		if q.Source != "" && q.Source != source {
			continue
		}
		for _, g := range rows {
			actions[g.Action] = true
			for _, d := range g.Diffs {
				fields[d.FieldKey] = true
			}
		}
		chains = append(chains, rows)
	}
	out.Fields = sortedHistoryKeys(fields)
	out.Actions = sortedHistoryKeys(actions)
	if e := validateHistoryFilter(q, fields, actions); e != nil {
		return out, e
	}
	for i, rows := range chains {
		chains[i] = slices.DeleteFunc(rows, func(g f.HistoryEntry) bool { return !historyMatches(q, g) })
		out.Total += len(chains[i])
	}
	out.Page = min(page, max(1, (out.Total+size-1)/size))
	out.Size = size
	out.Items = []f.HistoryEntry{}
	start := (out.Page - 1) * size
	for n := 0; n < min(out.Total, start+size); n++ {
		best := -1
		for i, rows := range chains {
			if len(rows) > 0 && (best < 0 || historyLess(rows[0], chains[best][0]) < 0) {
				best = i
			}
		}
		g := chains[best][0]
		chains[best] = chains[best][1:]
		if n >= start {
			out.Items = append(out.Items, g)
		}
	}
	out.Snapshot = q.Snapshot
	if out.Snapshot == "" {
		out.Snapshot, err = a.Runtime.Personnel.SaveHistoryScope(ctx, owner, scope)
	}
	return out, err
}
func sortedHistoryKeys(m map[string]bool) []string {
	v := make([]string, 0, len(m))
	for key := range m {
		v = append(v, key)
	}
	slices.Sort(v)
	return v
}
func historyLess(a, b f.HistoryEntry) int {
	if v := b.At.Compare(a.At); v != 0 {
		return v
	}
	if v := cmp.Compare(a.Source, b.Source); v != 0 {
		return v
	}
	return cmp.Compare(a.ID, b.ID)
}

type historyQueue []f.HistoryEntry

func (q historyQueue) Len() int           { return len(q) }
func (q historyQueue) Less(i, j int) bool { return historyLess(q[i], q[j]) < 0 }
func (q historyQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *historyQueue) Push(v any)        { *q = append(*q, v.(f.HistoryEntry)) }
func (q *historyQueue) Pop() any {
	i := len(*q) - 1
	v := (*q)[i]
	(*q)[i] = f.HistoryEntry{}
	*q = (*q)[:i]
	return v
}

// Parent links constrain each chain, including independent decisions with the same clock time.
func orderedHistory(rows []f.HistoryEntry) []f.HistoryEntry {
	left := map[string]f.HistoryEntry{}
	children := map[string]int{}
	for _, v := range rows {
		left[v.ID] = v
		children[v.Previous]++
	}
	var ready historyQueue
	for id, v := range left {
		if children[id] == 0 {
			ready = append(ready, v)
		}
	}
	heap.Init(&ready)
	result := make([]f.HistoryEntry, 0, len(rows))
	for len(ready) > 0 {
		v := heap.Pop(&ready).(f.HistoryEntry)
		result = append(result, v)
		children[v.Previous]--
		if prev, exists := left[v.Previous]; exists && children[v.Previous] == 0 {
			heap.Push(&ready, prev)
		}
	}
	return result
}
func validateHistoryFilter(q changeRequest, fields, actions map[string]bool) error {
	if q.Field == "" && q.Operator == "" && q.Value == "" {
		return nil
	}
	if strings.TrimSpace(q.Value) == "" || utf8.RuneCountInString(q.Value) > 200 {
		return invalidHistory("filterValue")
	}
	switch q.Field {
	case "recordedAt":
		if f.ValidDate(q.Value) && slices.Contains([]string{"is", "before", "after", "onOrBefore", "onOrAfter"}, q.Operator) {
			return nil
		}
	case "actor":
		if q.Operator == "equals" || q.Operator == "contains" {
			return nil
		}
	case "action", "changedField":
		values := strings.Split(q.Value, ",")
		if q.Operator != "isAnyOf" && !(q.Operator == "is" && len(values) == 1) {
			break
		}
		allowed := actions
		if q.Field == "changedField" {
			allowed = fields
		}
		for _, v := range values {
			if !allowed[v] {
				return invalidHistory("filterValue")
			}
		}
		return nil
	}
	return invalidHistory("filterField")
}
func historyMatches(q changeRequest, g f.HistoryEntry) bool {
	switch q.Field {
	case "recordedAt":
		day := g.At.In(f.Shanghai).Format(time.DateOnly)
		switch q.Operator {
		case "before":
			return day < q.Value
		case "after":
			return day > q.Value
		case "onOrBefore":
			return day <= q.Value
		case "onOrAfter":
			return day >= q.Value
		default:
			return day == q.Value
		}
	case "actor":
		a, v := strings.ToLower(g.Operator), strings.ToLower(strings.TrimSpace(q.Value))
		if q.Operator == "equals" {
			return a == v
		}
		return strings.Contains(a, v)
	case "action":
		return slices.Contains(strings.Split(q.Value, ","), g.Action)
	case "changedField":
		v := strings.Split(q.Value, ",")
		return slices.ContainsFunc(g.Diffs, func(d f.HistoryDifference) bool { return slices.Contains(v, d.FieldKey) })
	}
	return true
}
