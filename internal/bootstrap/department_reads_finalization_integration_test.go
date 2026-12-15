//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	dep "chnhcm.local/chnhcm/internal/contexts/organization/application/department"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Observe the result before the real HTTP adapter selects its error response.
type departmentReadObserver struct {
	org.DepartmentService
	results chan departmentReadResult
}
type departmentReadResult struct {
	value any
	err   error
}

func (s departmentReadObserver) Context(ctx context.Context, c access.Credentials) (org.DepartmentContext, error) {
	value, err := s.DepartmentService.Context(ctx, c)
	s.results <- departmentReadResult{value, err}
	return value, err
}

func (s departmentReadObserver) Detail(ctx context.Context, c access.Credentials, in org.DepartmentDetailInput) (org.DepartmentDetail, error) {
	value, err := s.DepartmentService.Detail(ctx, c, in)
	s.results <- departmentReadResult{value, err}
	return value, err
}

func (s departmentReadObserver) Changes(ctx context.Context, c access.Credentials, in org.DepartmentChangeQuery) (org.DepartmentChanges, error) {
	value, err := s.DepartmentService.Changes(ctx, c, in)
	s.results <- departmentReadResult{value, err}
	return value, err
}

func (s departmentReadObserver) Parents(ctx context.Context, c access.Credentials, in org.DepartmentParentQuery) (org.DepartmentParents, error) {
	value, err := s.DepartmentService.Parents(ctx, c, in)
	s.results <- departmentReadResult{value, err}
	return value, err
}

func (s departmentReadObserver) References(ctx context.Context, c access.Credentials, kind string, in org.DepartmentReferenceQuery) (org.DepartmentReferences, error) {
	value, err := s.DepartmentService.References(ctx, c, kind, in)
	s.results <- departmentReadResult{value, err}
	return value, err
}

func (s departmentReadObserver) Navigate(ctx context.Context, c access.Credentials, in org.DepartmentNavigationInput) (org.DepartmentNavigationPage, error) {
	value, err := s.DepartmentService.Navigate(ctx, c, in)
	s.results <- departmentReadResult{value, err}
	return value, err
}

func (s departmentReadObserver) Preview(ctx context.Context, c access.Credentials, id string, in org.DepartmentPreviewInput) (org.DepartmentPreview, error) {
	value, err := s.DepartmentService.Preview(ctx, c, id, in)
	s.results <- departmentReadResult{value, err}
	return value, err
}

// Exercise specific failures inside projection, before BeforeCommit. The
// transaction, snapshots, authorization and iteration still use the real DB.
type interruptedDepartmentStore struct {
	dep.Store
	method string
}

func (s interruptedDepartmentStore) WithinDepartment(ctx context.Context, c access.Credentials, fn func(dep.Unit) error) error {
	return s.Store.WithinDepartment(ctx, c, func(u dep.Unit) error {
		return fn(interruptedDepartmentUnit{u, s.method})
	})
}

type interruptedDepartmentUnit struct {
	dep.Unit
	method string
}

func (u interruptedDepartmentUnit) CreationBUs(context.Context) ([]string, error) {
	return nil, context.DeadlineExceeded
}
func (u interruptedDepartmentUnit) Access() access.Guard {
	if u.method == "Detail" || u.method == "References" {
		return interruptedDepartmentGuard{u.Unit.Access()}
	}
	return u.Unit.Access()
}

type interruptedDepartmentGuard struct{ access.Guard }

func (g interruptedDepartmentGuard) Decide(ctx context.Context, in access.Intent) (access.Decision, error) {
	if in.Kind == "capability" {
		return access.Decision{}, context.DeadlineExceeded
	}
	return g.Guard.Decide(ctx, in)
}
func (g interruptedDepartmentGuard) DecideReads(context.Context, []access.ReadIntent) (access.ReadDecisions, error) {
	return access.ReadDecisions{}, context.DeadlineExceeded
}
func (u interruptedDepartmentUnit) History(ctx context.Context, id, through string) ([]dep.HistorySource, error) {
	rows, err := u.Unit.History(ctx, id, through)
	if err == nil && len(rows) > 0 {
		rows[0].At = "malformed"
	}
	return rows, err
}
func (u interruptedDepartmentUnit) WalkParents(ctx context.Context, in dep.ParentRequest, visit func(dep.ParentFrame) (bool, error)) error {
	return u.Unit.WalkParents(ctx, in, func(frame dep.ParentFrame) (bool, error) {
		more, err := visit(frame)
		if err == nil && !frame.Common {
			return false, context.DeadlineExceeded
		}
		return more, err
	})
}
func (u interruptedDepartmentUnit) WalkQuery(ctx context.Context, in dep.QueryRequest, visit func(dep.QueryFrame) (bool, error)) error {
	if err := u.Unit.WalkQuery(ctx, in, visit); err != nil {
		return err
	}
	return context.DeadlineExceeded
}

func TestDepartmentReadInvalidInputs(t *testing.T) {
	// No store is needed for Go input rejections. Context has no business input.
	s := dep.Service{}
	ctx, c := t.Context(), foundation.Credentials{}
	check := func(value any, err error) {
		t.Helper()
		var fault *foundation.Fault
		if !errors.As(err, &fault) || fault.Status != 400 || !reflect.ValueOf(value).IsZero() {
			t.Errorf("%T: invalid input must return an empty result and 400, got %v", value, err)
		}
	}
	check(s.Detail(ctx, c, org.DepartmentDetailInput{}))
	check(s.Changes(ctx, c, org.DepartmentChangeQuery{}))
	check(s.Parents(ctx, c, org.DepartmentParentQuery{}))
	check(s.References(ctx, c, "invalid", org.DepartmentReferenceQuery{}))
	check(s.References(ctx, c, "bu", org.DepartmentReferenceQuery{Page: 1}))
	check(s.Navigate(ctx, c, org.DepartmentNavigationInput{}))
	check(s.Preview(ctx, c, foundation.NewID(), org.DepartmentPreviewInput{}))
}

func TestDepartmentReadFinalization(t *testing.T) {
	f := fresh(t)
	b := f.login("admin", f.password)
	const root = "/api/v1/departments"
	const parents = root + "/references/parents"
	const refs = root + "/references/business-units"
	const nav = root + "/navigation"
	bu := b.call("POST", "/api/v1/business-units", createBody("DR_BU", "2026-01-01"), foundation.NewID(), 201)["buId"].(string)
	a := b.call("POST", root, departmentCreateBody("DR_A", bu), foundation.NewID(), 201)
	id := a["departmentId"].(string)
	other := b.call("POST", root, departmentCreateBody("DR_B", bu), foundation.NewID(), 201)["departmentId"].(string)
	detail := root + "/" + id
	preview := detail + "/preview"
	t.Logf("department %s source %s revision %s", id, a["sourceVersion"], a["targetRevision"])
	type body = map[string]any
	parent := body{"context": body{"mode": "create", "managementBuId": bu, "effectiveDate": "2026-01-01"}, "pageSize": 20, "selectedId": id}
	ref := body{"context": body{"mode": "filter"}, "page": 1, "pageSize": 20, "selectedId": bu}
	byPath := body{"query": body{"filterField": "departmentPath", "filterOperator": "contains", "filterValue": "研发"}, "anchorId": id, "direction": "next"}
	correction := func(source any, name string) body {
		return body{"action": "CORRECT", "expectedSourceVersion": source, "recordId": a["targetRecordId"], "expectedRecordRevision": a["targetRevision"], "changes": body{"name": name}}
	}
	type request struct {
		name, method, route string
		input               any
	}
	queries := []request{
		{"Context", "GET", root + "/context", nil},
		{"Detail", "GET", detail, nil},
		{"Changes", "GET", detail + "/changes", nil},
		{"Parents", "POST", parents, parent},
		{"References", "POST", refs, ref},
		{"Navigate", "POST", nav, byPath},
		{"Preview", "POST", preview, correction(a["sourceVersion"], "更正名称")},
	}
	base := f.runtime.Department.(dep.Service)
	before := departmentFacts(f)
	for _, q := range queries {
		v := b.call(q.method, q.route, q.input, "", 200)
		switch q.name {
		case "Context":
			if v["capabilities"] == nil {
				t.Fatal("missing capabilities")
			}
		case "Detail":
			if v["resolvedSourceVersion"] != a["sourceVersion"] || v["selectedRecord"].(body)["revision"] != a["targetRevision"] {
				t.Fatal("wrong detail")
			}
		case "Changes":
			if v["total"] != float64(1) || v["items"].([]any)[0].(body)["sourceVersion"] != a["sourceVersion"] {
				t.Fatal("wrong history")
			}
		case "Parents", "References":
			if v["applicable"] != true || len(v["items"].([]any)) == 0 || v["selectedReference"].(body)["id"] != q.input.(body)["selectedId"] {
				t.Fatal("wrong selected label or candidates")
			}
		case "Navigate":
			if v["targetId"] != other {
				t.Fatal("missing path neighbor")
			}
		case "Preview":
			if v["valid"] != true || v["noChange"] != false {
				t.Fatal("invalid preview")
			}
		}
	}
	// The original revision may remain readable even if the selection is absent.
	historical := b.call("GET", detail+"?sourceVersion="+a["sourceVersion"].(string)+"&selectedRecordId="+foundation.NewID(), nil, "", 200)
	if historical["selectionMissing"] != true || historical["path"].(body)["pathMode"] != "restricted" || historical["readOnly"] != true || historical["resolvedSourceVersion"] != a["sourceVersion"] {
		t.Fatal("missing selection lost its original source")
	}
	for _, q := range queries[3:5] {
		input := q.input.(body)
		input["q"] = "NOT_A_MATCH"
		empty := b.call(q.method, q.route, input, "", 200)
		delete(input, "q")
		if !reflect.DeepEqual(empty["items"], []any{}) || empty["selectedReference"].(body)["id"] != input["selectedId"] {
			t.Fatal("eligible empty list lost selected label")
		}
	}
	for _, query := range []any{body{}, byPath["query"]} {
		current := b.call("POST", nav, body{"query": query, "anchorId": id, "direction": "current"}, "", 200)
		if current["position"] != float64(1) || current["count"] != float64(2) || current["nextId"] != other {
			t.Fatal("current navigation")
		}
		if b.call("POST", nav, body{"query": query, "anchorId": other, "direction": "next"}, "", 200)["targetId"] != nil {
			t.Fatal("unexpected next")
		}
	}
	unchanged := b.call("POST", preview, correction(a["sourceVersion"], "研发部门"), "", 200)
	if unchanged["valid"] != true || unchanged["noChange"] != true {
		t.Fatal("valid unchanged preview")
	}
	f.exec(`CREATE FUNCTION public.reject_read_activity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'controlled read activity failure'; END; $$`)
	lastSeen := func() time.Time {
		var at time.Time
		must(t, f.admin.QueryRow(f.ctx, "SELECT last_seen_at FROM access.session WHERE principal_id=$1", b.subject).Scan(&at))
		return at
	}
	check := func(q request, mode string, want int, code string) {
		t.Helper()
		seen := lastSeen()
		store := &departmentFinishStore{Store: base.Store}
		switch mode {
		case "projection":
			store.Store = interruptedDepartmentStore{base.Store, q.name}
		case "unknown":
			store.afterCommit = foundation.Fail(503, code, "查询暂不可用，请重试")
		case "timeout":
			store.afterFill = context.DeadlineExceeded
		}
		svc := base
		svc.Store = store
		results := make(chan departmentReadResult, 2)
		f.runtime.Department = departmentReadObserver{svc, results}
		defer func() { f.runtime.Department = base }()
		var status int
		var reply body
		var err error
		run := func() { status, reply, err = b.response(q.method, q.route, q.input, "") }
		if mode == "expiry" {
			tx, e := f.admin.Begin(f.ctx)
			must(t, e)
			defer tx.Rollback(f.ctx)
			_, e = tx.Exec(f.ctx, "SELECT FROM access.session WHERE principal_id=$1 FOR UPDATE", b.subject)
			must(t, e)
			done := make(chan struct{})
			go func() { defer close(done); run() }()
			waitForBlockedTransaction(t, f, tx.Conn().PgConn().PID())
			if store.filled.Load() != 1 {
				t.Fatalf("%s blocked before completion", q.name)
			}
			_, e = tx.Exec(f.ctx, "UPDATE access.session SET idle_expires_at=clock_timestamp() WHERE principal_id=$1", b.subject)
			must(t, e)
			must(t, tx.Commit(f.ctx))
			<-done
			if f.scalar("SELECT count(*) FROM access.session WHERE principal_id=$1 AND idle_expires_at<=clock_timestamp()", b.subject) != 1 {
				t.Fatal("expired request renewed")
			}
			f.exec("UPDATE access.session SET idle_expires_at=absolute_expires_at WHERE principal_id=$1", b.subject)
		} else {
			run()
		}
		must(t, err)
		if status != want || reply["code"] != code || reply["message"] == nil || len(reply) != 2 || len(results) != 1 {
			t.Fatalf("%s %s: HTTP %d code=%v keys=%d observed=%d", q.name, mode, status, reply["code"], len(reply), len(results))
		}
		r := <-results
		calls, filled := int32(1), int32(1)
		switch mode {
		case "input":
			calls, filled = 0, 0
		case "projection", "refusal", "refusal-commit":
			filled = 0
		}
		if r.err == nil || !reflect.ValueOf(r.value).IsZero() || calls != store.calls.Load() || filled != store.filled.Load() || calls > 0 && r.err != store.result {
			t.Fatalf("%s %s: wrong result, error or execution count, calls=%d filled=%d", q.name, mode, store.calls.Load(), store.filled.Load())
		}
		var fault *foundation.Fault
		if mode == "activity" && errors.As(r.err, &fault) || (mode == "commit" || mode == "refusal-commit") && (!errors.As(r.err, &fault) || fault.Code != code) {
			t.Fatal("incorrect failure stage")
		}
		if mode == "refusal" {
			if !lastSeen().After(seen) {
				t.Fatal("lost activity on committable refusal")
			}
		} else if mode != "unknown" && !lastSeen().Equal(seen) {
			t.Fatalf("%s %s: unexpected activity", q.name, mode)
		}
		t.Logf("%s %s HTTP %d, zero Go result", q.name, mode, status)
	}
	const dependency = "M02_DEPENDENCY_UNAVAILABLE"
	conflict := request{"Preview", "POST", preview, correction(foundation.NewID(), "更正名称")}
	for _, mode := range []string{"expiry", "activity", "commit", "unknown"} {
		status, code := 503, dependency
		switch mode {
		case "expiry":
			status, code = 401, "AUTH_REQUIRED"
		case "activity":
			f.exec("CREATE TRIGGER fail_read BEFORE UPDATE ON access.session FOR EACH ROW EXECUTE FUNCTION public.reject_read_activity()")
		case "commit":
			f.exec("CREATE CONSTRAINT TRIGGER fail_read AFTER UPDATE ON access.session DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.reject_read_activity()")
		}
		for _, q := range queries {
			check(q, mode, status, code)
		}
		if mode == "commit" {
			check(conflict, "refusal-commit", 503, dependency)
		}
		if mode == "activity" || mode == "commit" {
			f.exec("DROP TRIGGER fail_read ON access.session")
		}
	}
	for _, q := range queries[:6] {
		check(q, "projection", 503, dependency)
	}
	check(conflict, "refusal", 409, "M02_SOURCE_CONFLICT")
	check(request{"Detail", "GET", root + "/" + foundation.NewID(), nil}, "refusal", 404, "M02_OBJECT_NOT_FOUND")
	check(request{"Detail", "GET", detail + "?sourceVersion=" + foundation.NewID(), nil}, "refusal", 404, "M02_OBJECT_NOT_FOUND")
	admin := b
	b = f.login("reader", f.readPassword)
	if v := b.call("GET", detail, nil, "", 200); v["resolvedSourceVersion"] != a["sourceVersion"] || v["selectedRecord"].(body)["revision"] != a["targetRevision"] {
		t.Fatal("reader did not retrieve the previewed revision")
	}
	check(queries[6], "refusal", 403, "ACCESS_DENIED")
	b = admin
	for _, q := range []request{queries[2], queries[6]} {
		check(q, "timeout", 503, "M02_EXECUTION_LIMIT")
	}
	for _, q := range queries[3:5] {
		q.input.(body)["pageSize"] = 19
		check(q, "input", 400, "M02_INVALID_INPUT")
	}
	if !reflect.DeepEqual(before, departmentFacts(f)) {
		t.Fatal("reads changed sources, revisions, history, events or receipts")
	}
	// During correction of a deactivation there is no relation to choose.
	stopped := b.call("POST", detail+"/deactivate", body{
		"expectedSourceVersion": a["sourceVersion"], "anchorRecordId": a["targetRecordId"], "effectiveDate": "2026-06-01",
		"operationType": "DEACTIVATE", "operationReason": "ORG_RESTRUCTURING",
	}, foundation.NewID(), 201)
	for _, q := range queries[3:5] {
		input := q.input.(body)
		input["pageSize"] = 20
		input["context"] = body{"mode": "maintain", "action": "CORRECT", "departmentId": id, "recordId": stopped["targetRecordId"],
			"expectedRecordRevision": stopped["targetRevision"], "expectedSourceVersion": stopped["sourceVersion"]}
		result := b.call(q.method, q.route, input, "", 200)
		if result["applicable"] != false || !reflect.DeepEqual(result["items"], []any{}) || result["selectedReference"].(body)["id"] != input["selectedId"] {
			t.Fatalf("%s: inapplicable relation lost approved label", q.name)
		}
	}
	prior := b.call("GET", detail+"?sourceVersion="+a["sourceVersion"].(string)+"&selectedRecordId="+a["targetRecordId"].(string), nil, "", 200)
	if prior["readOnly"] != true || prior["resolvedSourceVersion"] != a["sourceVersion"] || prior["headSourceVersion"] != stopped["sourceVersion"] || prior["selectedRecord"].(body)["revision"] != a["targetRevision"] {
		t.Fatal("prior source changed after deactivation")
	}
	log := b.call("GET", detail+"/changes", nil, "", 200)
	if log["total"] != float64(2) || log["items"].([]any)[0].(body)["sourceVersion"] != stopped["sourceVersion"] || log["items"].([]any)[1].(body)["sourceVersion"] != a["sourceVersion"] {
		t.Fatal("history did not preserve both versions in reverse order")
	}
}
