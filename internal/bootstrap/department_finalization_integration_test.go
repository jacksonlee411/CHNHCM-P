//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	dep "chnhcm.local/chnhcm/internal/contexts/organization/application/department"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Observe both boundaries of the same request. The real callback must have
// finished successfully before any injected failure can count as evidence.
type departmentFinishStore struct {
	dep.Store
	calls, filled          atomic.Int32
	afterFill, afterCommit error
	result                 error
}

func (s *departmentFinishStore) WithinDepartment(ctx context.Context, c access.Credentials, fn func(dep.Unit) error) error {
	s.calls.Add(1)
	s.result = s.Store.WithinDepartment(ctx, c, func(u dep.Unit) error {
		if err := fn(u); err != nil {
			return err
		}
		s.filled.Add(1)
		return s.afterFill
	})
	if s.result == nil {
		// Simulate an unconfirmed outcome at the store boundary. No replay.
		s.result = s.afterCommit
	}
	return s.result
}

type departmentFinishObserver struct {
	org.DepartmentService
	checked chan bool
	store   *departmentFinishStore
}

func (s departmentFinishObserver) check(value any, err error) {
	s.checked <- err != nil && err == s.store.result && reflect.ValueOf(value).IsZero()
}

func (s departmentFinishObserver) List(ctx context.Context, c foundation.Credentials, in org.DepartmentListInput) (org.DepartmentList, error) {
	out, err := s.DepartmentService.List(ctx, c, in)
	s.check(out, err)
	return out, err
}
func (s departmentFinishObserver) StartSelection(ctx context.Context, c foundation.Credentials, in org.DepartmentSelectionStartInput) (org.DepartmentSelectionPage, error) {
	out, err := s.DepartmentService.StartSelection(ctx, c, in)
	s.check(out, err)
	return out, err
}
func (s departmentFinishObserver) ResolveSelection(ctx context.Context, c foundation.Credentials, in org.DepartmentSelectionInput) (org.DepartmentSelectionPage, error) {
	out, err := s.DepartmentService.ResolveSelection(ctx, c, in)
	s.check(out, err)
	return out, err
}

func departmentDraftState(t *testing.T, f *fixture) string {
	t.Helper()
	var state string
	must(t, f.admin.QueryRow(f.ctx, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(d ORDER BY draft_id) FROM organization.department_selection_draft d WHERE instance_id=$1),
 (SELECT jsonb_agg(b ORDER BY draft_id,first_id) FROM organization.department_selection_block b WHERE instance_id=$1))::text`, f.instance).Scan(&state))
	return state
}

func TestDepartmentFinalization(t *testing.T) {
	f := fresh(t)
	b := f.login("admin", f.password)
	const path = "/api/v1/departments"
	const startPath = path + "/selection/start"
	const resolvePath = path + "/selection/resolve"
	bu := b.call("POST", "/api/v1/business-units", createBody("FINISH_BU", "2026-01-01"), foundation.NewID(), 201)["buId"].(string)
	id := b.call("POST", path, departmentCreateBody("FINISH_A", bu), foundation.NewID(), 201)["departmentId"].(string)
	other := b.call("POST", path, departmentCreateBody("FINISH_B", bu), foundation.NewID(), 201)["departmentId"].(string)
	if b.call("GET", path, nil, "", 200)["count"] != float64(2) {
		t.Fatal("list control")
	}
	start := map[string]any{"query": map[string]any{}, "selection": map[string]any{"mode": "allMatching", "excludedIds": []string{}}, "page": 1, "pageSize": 20}
	initial := b.call("POST", startPath, start, "", 200)["summary"].(map[string]any)
	edit := draft133Body(initial)
	edit["removeIds"] = []string{id}
	summary := b.call("POST", resolvePath, edit, "", 200)["summary"].(map[string]any)
	if summary["selectedCount"] != float64(1) || summary["revision"] != float64(2) {
		t.Fatal("exclusion control")
	}
	t.Logf("draft %s revision 2, one of two members excluded", summary["draftId"])
	restore := draft133Body(summary)
	restore["restoreIds"] = []string{id}
	base := f.runtime.Department.(dep.Service)
	f.exec(`CREATE FUNCTION public.reject_department_activity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'controlled session activity failure'; END; $$`)
	check := func(mode, method, route string, body any, want int, code string) {
		t.Helper()
		before := departmentDraftState(t, f)
		var seen time.Time
		must(t, f.admin.QueryRow(f.ctx, "SELECT last_seen_at FROM access.session WHERE principal_id=$1", b.subject).Scan(&seen))
		store := &departmentFinishStore{Store: base.Store}
		switch mode {
		case "deny":
			store.afterFill = foundation.Fail(403, code, "无权操作")
		case "unknown":
			store.afterCommit = foundation.Fail(503, code, "查询暂不可用，请重试")
		}
		svc := base
		svc.Store = store
		observer := departmentFinishObserver{svc, make(chan bool, 1), store}
		f.runtime.Department = observer
		defer func() { f.runtime.Department = base }()
		var status int
		var reply map[string]any
		var err error
		run := func() { status, reply, err = b.response(method, route, body, "") }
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
				t.Fatal("blocked before page completion")
			}
			_, e = tx.Exec(f.ctx, "UPDATE access.session SET idle_expires_at=clock_timestamp() WHERE principal_id=$1", b.subject)
			must(t, e)
			must(t, tx.Commit(f.ctx))
			<-done
			if f.scalar("SELECT count(*) FROM access.session WHERE principal_id=$1 AND idle_expires_at<=clock_timestamp()", b.subject) != 1 {
				t.Fatal("expired request renewed the session")
			}
			f.exec("UPDATE access.session SET idle_expires_at=absolute_expires_at WHERE principal_id=$1", b.subject)
		} else {
			run()
		}
		must(t, err)
		filled := int32(1)
		if mode == "refusal" {
			filled = 0
		}
		if store.calls.Load() != 1 || store.filled.Load() != filled || len(observer.checked) != 1 || !<-observer.checked {
			t.Fatalf("%s %s: expected one completed callback, zero Go result and original error, calls=%d filled=%d status=%d", mode, route, store.calls.Load(), store.filled.Load(), status)
		}
		if status != want || len(reply) != 2 || reply["code"] != code || reply["message"] == nil {
			t.Fatalf("%s %s: unexpected HTTP %d %v", mode, route, status, reply)
		}
		if mode == "activity" {
			var fault *foundation.Fault
			if errors.As(store.result, &fault) {
				t.Fatal("expected actual activity persistence failure")
			}
		}
		if mode == "commit" {
			var fault *foundation.Fault
			if !errors.As(store.result, &fault) || fault.Code != code {
				t.Fatal("expected commit error")
			}
		}
		if mode != "unknown" {
			if departmentDraftState(t, f) != before || mode != "refusal" && f.scalar("SELECT count(*) FROM access.session WHERE principal_id=$1 AND last_seen_at=$2", b.subject, seen) != 1 {
				t.Fatalf("%s %s: rollback changed draft, admission slot, members or activity", mode, route)
			}
		}
		t.Logf("%s %s HTTP %d, original error with zero Go value", mode, route, status)
	}
	for _, mode := range []string{"expiry", "activity", "commit", "deny", "unknown"} {
		status, code := 503, "M02_DEPENDENCY_UNAVAILABLE"
		switch mode {
		case "expiry":
			status, code = 401, "AUTH_REQUIRED"
		case "activity":
			f.exec("CREATE TRIGGER fail_finish BEFORE UPDATE ON access.session FOR EACH ROW EXECUTE FUNCTION public.reject_department_activity()")
		case "commit":
			f.exec("CREATE CONSTRAINT TRIGGER fail_finish AFTER UPDATE ON access.session DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.reject_department_activity()")
		case "deny":
			status, code = 403, "M02_FORBIDDEN"
		}
		check(mode, "GET", path, nil, status, code)
		check(mode, "POST", resolvePath, restore, status, code)
		check(mode, "POST", startPath, start, status, code)
		if mode == "activity" || mode == "commit" {
			f.exec("DROP TRIGGER fail_finish ON access.session")
		}
	}
	// Choose one on the first page, then add an actual second-page member.
	// Repeating the previous revision cannot apply that edit twice.
	var last string
	for i := 1; i <= 19; i++ {
		last = b.call("POST", path, departmentCreateBody(fmt.Sprintf("FINISH_C%02d", i), bu), foundation.NewID(), 201)["departmentId"].(string)
	}
	explicit := map[string]any{"query": map[string]any{}, "selection": map[string]any{"mode": "explicit", "ids": []string{id}}, "page": 1, "pageSize": 20}
	first := b.call("POST", startPath, explicit, "", 200)
	if !reflect.DeepEqual(first["selectedIds"], []any{id}) {
		t.Fatal("explicit selection on first page")
	}
	original := first["summary"].(map[string]any)
	current := original
	for i, action := range []string{"addIds", "removeIds", "restoreIds"} {
		next := draft133Body(current)
		next["page"] = 2
		next[action] = []string{last}
		page := b.call("POST", resolvePath, next, "", 200)
		current = page["summary"].(map[string]any)
		selected := page["selectedIds"].([]any)
		want := 1
		if action == "removeIds" {
			want = 0
		}
		if current["draftId"] != original["draftId"] || current["revision"] != float64(i+2) || current["selectedCount"] != float64(1+want) ||
			!reflect.DeepEqual(page["memberIds"], []any{last}) || len(selected) != want || want == 1 && selected[0] != last {
			t.Fatalf("wrong second-page result after %s", action)
		}
		b.call("POST", resolvePath, next, "", 409)
	}
	if page := b.call("POST", resolvePath, draft133Body(current), "", 200); !reflect.DeepEqual(page["selectedIds"], []any{id}) || !reflect.DeepEqual(page["summary"], current) {
		t.Fatal("second-page edits changed original page or empty edit consumed revision")
	}
	// A successful empty edit may return just the summary. A later failure
	// must withhold even that summary. A rejected list still records activity.
	b = f.login("reader", f.readPassword)
	start["query"] = map[string]any{"scopeDepartmentId": id}
	summary = b.call("POST", startPath, start, "", 200)["summary"].(map[string]any)
	body := draft133Body(summary)
	body["query"] = start["query"]
	f.exec("UPDATE access.subject_grant SET scope_kind='department',scope_id=$2 WHERE principal_id=$1 AND action='department.read'", b.subject, other)
	unavailable := b.call("POST", resolvePath, body, "", 200)
	if unavailable["pageState"] != "scope_unavailable" || !reflect.DeepEqual(unavailable["summary"], summary) || unavailable["page"] != nil || unavailable["memberIds"] != nil || unavailable["selectedIds"] != nil {
		t.Fatal("invalid scope summary")
	}
	check("expiry", "POST", resolvePath, body, 401, "AUTH_REQUIRED")
	var previous time.Time
	must(t, f.admin.QueryRow(f.ctx, "SELECT last_seen_at FROM access.session WHERE principal_id=$1", b.subject).Scan(&previous))
	check("refusal", "GET", path+"?scopeDepartmentId="+id, nil, 409, "M02_TREE_SCOPE_UNAVAILABLE")
	if f.scalar("SELECT count(*) FROM access.session WHERE principal_id=$1 AND last_seen_at>$2", b.subject, previous) != 1 {
		t.Fatal("committable list refusal lost activity")
	}
	check("refusal", "POST", startPath, start, 409, "M02_TREE_SCOPE_UNAVAILABLE")
	body["removeIds"] = []string{id}
	check("refusal", "POST", resolvePath, body, 409, "M02_TREE_SCOPE_UNAVAILABLE")
	delete(body, "removeIds")
	if !reflect.DeepEqual(b.call("POST", resolvePath, body, "", 200)["summary"], summary) {
		t.Fatal("failed edit consumed revision")
	}
	b.call("POST", path+"/selection/cancel", map[string]any{"draftId": summary["draftId"], "expectedRevision": summary["revision"]}, "", 204)
	b.call("POST", resolvePath, body, "", 409)
}
