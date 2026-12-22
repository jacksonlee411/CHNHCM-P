//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	workdb "chnhcm.local/chnhcm/internal/contexts/worktime/infra/postgres"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestWorktimeWithdrawalHTTPChecksActionAndReadIndependently(t *testing.T) {
	const start, month = "2027-05-01", "2027-06"
	x := setupDatedAssignment(t, start, "合成假勤撤回人")
	f, operator := x.h.f, x.h.b
	assignment := x.hire["assignment"].(string)
	base := "/api/v1/worktime/assignments/" + assignment
	path := base + "/absence"
	current := path + "?month=" + month
	attendancePath := base + "/attendance?month=" + month
	original := operator.call("POST", current, planBody{"days": 1, "dates": []string{"2027-06-12"}}, foundation.NewID(), 200)
	absence := original["revision"].(string)
	attendance := operator.call("POST", attendancePath, planBody{"days": 22}, foundation.NewID(), 200)["revision"].(string)
	m := newQueryManager(f, x.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), assignment, "duty", nil)
	grantFor := func(assignment, action, title string, read []string) string {
		t.Helper()
		role := m.cmd(m.root, access.ManagementCommand{
			Operation: "role.add",
			Version:   &access.Definition{Kind: "role", Name: title, EffectiveOn: "1900-01-01", Actions: []string{action}},
			NewScope:  &access.Definition{Kind: "scope", Name: title + "范围", TargetKind: access.PayrollSourceScope, TargetID: assignment},
			NewFields: &access.Definition{Kind: "fields", Name: title + "字段", Read: read},
		}, 200)["target"].(string)
		return m.cmd(m.root, access.ManagementCommand{
			Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty",
		}, 200)["target"].(string)
	}
	grant := func(action, title string, read []string) string { return grantFor(assignment, action, title, read) }
	previous := current + "&revision=" + absence
	request := foundation.NewID()
	body := planBody{"expectedRevision": absence}
	withdraw := func(status int) planBody {
		return m.clerk.call("POST", path+"/withdraw?month="+month, body, request, status)
	}
	readGrant := grant(access.AbsenceRead, "查看本岗缺勤量", []string{"quantity"})
	if view := m.clerk.call("GET", current, nil, "", 200); view["canWithdraw"] != false {
		t.Fatal("来源读权不得开放撤回", view)
	}
	withdraw(403)
	// Authorization for the other kind must not permit withdrawal here.
	grant(access.AttendanceRead, "查看本岗出勤量", []string{"quantity"})
	grant(access.AttendanceWithdraw, "撤回本岗出勤", nil)
	withdraw(403)
	withdrawGrant := grant(access.AbsenceWithdraw, "撤回本岗缺勤", nil)
	if view := m.clerk.call("GET", current, nil, "", 200); view["canWithdraw"] != true || view["canConfirm"] != false {
		t.Fatal("撤回与确认应分别授权", view)
	}
	if view := m.clerk.call("GET", previous, nil, "", 200); view["canWithdraw"] != false {
		t.Fatal("原件应保持只读", view)
	}
	url := path + "/withdraw?month=" + month
	m.clerk.call("POST", url+"&revision="+absence, body, request, 422)
	m.clerk.call("POST", url+"&month="+month, body, request, 400)
	m.clerk.call("POST", url, planBody{"expectedRevision": absence, "days": 0}, request, 400)
	m.clerk.call("POST", url, planBody{}, request, 400)
	m.clerk.call("POST", url, planBody{"expectedRevision": attendance}, request, 404)
	m.clerk.call("POST", path+"/withdraw?month=2027-05", body, request, 404)
	m.revoke(withdrawGrant)
	withdraw(403)
	if f.scalar("SELECT count(*) FROM worktime.publication WHERE instance_id=$1", f.instance) != 2 {
		t.Fatal("无权、撤权、歧义目标或跨期跨类型不得写入")
	}
	withdrawGrant = grant(access.AbsenceWithdraw, "恢复本岗缺勤撤回", nil)
	check := func(b *browser, root, period, key string, binding map[string]string, status int, want, revision, retry string) {
		t.Helper()
		path := root + "/withdrawals/" + key + "?month=" + period
		if status != 200 {
			got := b.call("GET", path, nil, "", status, binding)
			if got["revision"] != nil || got["retryRevision"] != nil {
				t.Fatal("unauthorized receipt", got)
			}
			return
		}
		got := b.passiveReceipt326(path, binding)
		expected := planBody{"submissionId": key, "outcome": want}
		if revision != "" {
			expected["revision"] = revision
		}
		if retry != "" {
			expected["retryRevision"] = retry
		}
		if !maps.Equal(got, expected) {
			t.Fatalf("receipt %+v, want %+v", got, expected)
		}
	}
	bind := func(key, rev string) map[string]string {
		raw := "withdraw/" + f.instance + "/" + m.account + "/" + key + "/" + assignment + "/" + month + "/absence/" + rev
		return map[string]string{"X-Withdrawal-Target": fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))}
	}
	proof := bind(request, absence)
	never := foundation.NewID()
	absentProof := bind(never, absence)
	check(m.clerk, path, month, never, nil, 200, "pending", "", "")
	check(m.clerk, path, month, never, bind(never, attendance), 200, "pending", "", "")
	check(m.clerk, path, month, never, absentProof, 200, "pending", "", absence)
	m.revoke(withdrawGrant)
	check(m.clerk, path, month, never, absentProof, 200, "pending", "", "")
	withdrawGrant = grant(access.AbsenceWithdraw, "恢复本岗撤回重试", nil)
	check(m.clerk, path, month, request, proof, 200, "pending", "", absence)
	success := withdraw(200)
	w := success["revision"].(string)
	check(m.clerk, path, month, request, nil, 200, "accepted", w, "")
	check(m.clerk, path, month, request, proof, 200, "accepted", w, "")
	check(m.clerk, path, month, request, bind(request, w), 200, "pending", "", "")
	check(m.clerk, path, "2027-05", request, nil, 200, "pending", "", "")
	check(m.clerk, base+"/attendance", month, request, nil, 200, "pending", "", "")
	check(operator, path, month, request, nil, 200, "pending", "", "")
	check(m.clerk, path, month, never, absentProof, 200, "not_applied", "", "")
	m.clerk.call("POST", url, body, never, 409)
	// A request is scoped to the actual assignment, not just the person.
	policies := operator.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	operator.call("POST", "/api/v1/assignment-policies", planBody{
		"expectedVersion": policies["version"], "row": planBody{"id": foundation.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": start},
	}, foundation.NewID(), 200)
	const sideDay = "2027-05-02"
	mainPath := "/api/v1/assignments/" + assignment
	side := operator.call("POST", mainPath+"/additional-assignments", planBody{
		"expectedSourceVersion": operator.call("GET", mainPath+"?businessAt="+sideDay, nil, "", 200)["sourceVersion"],
		"from":                  sideDay, "parallel": false, "department": x.dep, "job": x.job, "notice": "同人兼岗"},
		foundation.NewID(), 200)["assignment"].(string)
	m.grant(m.role("employment", "enterprise", m.enterprise), side, "duty", nil)
	grantFor(side, access.AbsenceRead, "同人兼岗缺勤原件", []string{"quantity"})
	sideRead := "/api/v1/worktime/assignments/" + side + "/absence"
	m.clerk.call("GET", sideRead+"?month="+month, nil, "", 200)
	check(m.clerk, sideRead, month, request, nil, 200, "pending", "", "")
	check(m.clerk, sideRead, month, request, proof, 200, "pending", "", "")
	check(m.clerk, path, month, request, proof, 200, "accepted", w, "")
	if f.scalar("SELECT count(*) FROM worktime.publication WHERE assignment_id=$1", side) != 0 {
		t.Fatal("查询主岗请求号不得向同人兼岗写发布记录")
	}
	t.Logf("同人主岗 %s，兼岗 %s，主岗原号 %s 两种查询均未披露，兼岗零新增", assignment, side, request)
	sidePath := "/api/v1/assignments/" + side
	operator.call("POST", sidePath+"/end", planBody{
		"expectedSourceVersion": operator.call("GET", sidePath+"?businessAt=2027-05-25", nil, "", 200)["sourceVersion"],
		"date":                  "2027-05-25", "meaning": "last-active", "notice": "兼岗期满",
	}, foundation.NewID(), 200)
	otherPerson := operator.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": "合成错岗回执", "primaryDocument": planBody{"kind": "passport", "number": "G159-SCOPE"}}, "", 200)["id"]
	other := operator.call("POST", "/api/v1/hires", planBody{"person": otherPerson, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": start, "location": x.locations[0], "notice": "合成另岗"}, foundation.NewID(), 200)["assignment"].(string)
	m.grant(m.role("employment", "enterprise", m.enterprise), other, "duty", nil)
	grantFor(other, access.AbsenceRead, "另岗缺勤原件", []string{"quantity"})
	check(m.clerk, "/api/v1/worktime/assignments/"+other+"/absence", month, request, nil, 200, "pending", "", "")
	t.Logf("withdrawal request %s original %s receipt %s; superseded target %s", request, absence, w, never)
	if success["status"] != "withdrawn" || success["previous"] != absence || success["days"] != nil || success["dates"] != nil {
		t.Fatal("撤回回执应给后继和原版，有效量保持空缺", success)
	}
	if success["operator"] != nil || success["recordedAt"] != nil || success["unit"] != nil {
		t.Fatal("无审计读权不能从撤回读到办理信息，撤回本身没有数量单位", success)
	}
	if view := m.clerk.call("GET", current, nil, "", 200); view["canWithdraw"] != false ||
		view["record"].(planBody)["revision"] != success["revision"] {
		t.Fatal("撤回后不能再次撤回", view)
	}
	m.clerk.call("POST", url, body, foundation.NewID(), 409)
	// Reconciliation may keep the attendance quantity unchanged, but must
	// bind the actual withdrawal instead of the previously confirmed absence.
	rechecked := operator.call("POST", attendancePath, planBody{"days": 22, "expectedRevision": attendance}, foundation.NewID(), 200)
	if rechecked["previous"] != attendance || rechecked["absenceCoverage"] != success["revision"] {
		t.Fatal("同量重核必须引用新的缺勤观察版", rechecked)
	}
	if old := m.clerk.call("GET", attendancePath+"&revision="+attendance, nil, "", 200); old["record"].(planBody)["absenceCoverage"] != absence {
		t.Fatal("原出勤不能改指撤回版", old)
	}
	term := "/api/v1/assignments/" + assignment
	head := operator.call("GET", term+"?businessAt=2027-05-31", nil, "", 200)
	operator.call("POST", term+"/leave", planBody{
		"expectedSourceVersion": head["sourceVersion"], "date": "2027-05-31", "meaning": "last-active", "notice": "合成追溯退出",
	}, foundation.NewID(), 200)
	if replay := withdraw(200); replay["revision"] != success["revision"] || replay["operator"] != nil {
		t.Fatal("退出后同号应按现权查回同一后继", replay)
	}
	if view := m.clerk.call("GET", attendancePath, nil, "", 200); view["canWithdraw"] != false {
		t.Fatal("不在岗月份只查原件，不开新办理", view)
	}
	m.clerk.call("POST", base+"/attendance/withdraw?month="+month, planBody{"expectedRevision": rechecked["revision"]}, foundation.NewID(), 422)
	m.revoke(withdrawGrant)
	withdraw(403)
	check(m.clerk, path, month, request, proof, 200, "accepted", w, "")
	if view := m.clerk.call("GET", previous, nil, "", 200); view["record"].(planBody)["days"] != 1.0 {
		t.Fatal("单撤办理权时原缺勤仍获权可查", view)
	}
	grant(access.AbsenceWithdraw, "仅授本岗撤回", nil)
	m.revoke(readGrant)
	withdraw(403)
	check(m.clerk, path, month, request, proof, 403, "", "", "")
	restoredRead := grant(access.AbsenceRead, "恢复撤回原件读取", []string{"quantity"})
	check(m.clerk, path, month, request, proof, 200, "accepted", w, "")
	m.revoke(restoredRead)
	m.clerk.call("GET", previous, nil, "", 403)
	if f.scalar("SELECT count(*) FROM worktime.publication WHERE instance_id=$1", f.instance) != 4 {
		t.Fatal("失败及同号重试不得新增修订")
	}
}

func TestWorktimeWithdrawalRetainsOriginalsAndIdempotentResult(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00128" })))
	store := &workdb.Store{Instance: foundation.NewID()}
	const month, operator = "2027-06", "合成假勤经办"
	subject, absenceRequest, withdrawalRequest := foundation.NewID(), foundation.NewID(), foundation.NewID()
	post := work.Assignment{ID: foundation.NewID(), Person: foundation.NewID(), Source: foundation.NewID(),
		Active: []foundation.Period{{From: "2027-06-01", Until: "2027-07-01"}}}
	within := func(run func(context.Context) error) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return run(dbtx.With(ctx, tx)) })
	}
	one, twentyTwo := 1, 22
	absenceInput := work.Confirmation{Days: &one, Dates: []string{"2027-06-12"}}
	var absence, attendance work.Publication
	must(t, within(func(tx context.Context) error {
		var err error
		absence, err = store.Confirm(tx, post, month, "absence", subject, operator, absenceRequest, absenceInput)
		if err != nil {
			return err
		}
		attendance, err = store.Confirm(tx, post, month, "attendance", subject, operator, foundation.NewID(), work.Confirmation{Days: &twentyTwo})
		return err
	}))
	var withdrawal work.Withdrawals = store
	withdraw := func(forMonth, kind, key, expected string) (out work.SourceRevision, err error) {
		err = within(func(tx context.Context) error {
			out, err = withdrawal.Withdraw(tx, post, forMonth, kind, subject, operator, key, work.Withdrawal{Expected: expected})
			return err
		})
		return out, err
	}
	assertFault := func(err error, code string) {
		t.Helper()
		var fault *foundation.Fault
		if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != code {
			t.Fatalf("got %v, want 409 %s", err, code)
		}
	}
	_, err := withdraw(month, "attendance", foundation.NewID(), absence.Revision)
	assertFault(err, "TIME_VERSION")
	_, err = withdraw("2027-07", "absence", foundation.NewID(), absence.Revision)
	assertFault(err, "TIME_VERSION")
	_, err = withdraw(month, "absence", absenceRequest, absence.Revision)
	assertFault(err, "TIME_REQUEST")
	writer, err := pool.Begin(ctx)
	must(t, err)
	defer writer.Rollback(ctx)
	withdrawn, err := store.Withdraw(dbtx.With(ctx, writer), post, month, "absence", subject, operator, withdrawalRequest, work.Withdrawal{Expected: absence.Revision})
	must(t, err)
	reader, err := pool.Begin(ctx)
	must(t, err)
	defer reader.Rollback(ctx)
	holding, waiting := writer.Conn().PgConn().PID(), reader.Conn().PgConn().PID()
	probe, stop := context.WithTimeout(ctx, 10*time.Second)
	done := make(chan struct{})
	var lookup work.WithdrawalLookup
	var lookupErr error
	go func() {
		defer close(done)
		lookup, lookupErr = store.LookupWithdrawal(dbtx.With(probe, reader), post.ID, month, "absence", subject, withdrawalRequest, "")
	}()
	defer func() { stop(); <-done }()
	for {
		var blocked bool
		must(t, pool.QueryRow(probe, "SELECT $1::int=ANY(pg_blocking_pids($2::int))", holding, waiting).Scan(&blocked))
		if blocked {
			break
		}
		select {
		case <-done:
			t.Fatal("lookup did not wait for in-flight withdrawal", lookup, lookupErr)
		case <-time.After(10 * time.Millisecond):
		}
	}
	must(t, writer.Commit(ctx))
	<-done
	must(t, lookupErr)
	if lookup.Record.Revision != withdrawn.Revision || lookup.Superseded {
		t.Fatal("lost committed receipt", lookup)
	}
	t.Logf("withdrawal %s pending backend %d waited for %d, read %s", withdrawalRequest, waiting, holding, withdrawn.Revision)
	must(t, reader.Commit(ctx))
	if withdrawn.Status != work.SourceWithdrawn || withdrawn.Previous != absence.Revision || withdrawn.Revision == absence.Revision ||
		withdrawn.Version != absence.Version+1 || withdrawn.AssignmentSource != post.Source || withdrawn.Person != post.Person ||
		withdrawn.Days != nil || len(withdrawn.Dates) != 0 || len(withdrawn.Coverage) != 0 || withdrawn.AbsenceCoverage != "" {
		t.Fatal("撤回结果应持原任职和前版且没有可采用量", withdrawn)
	}
	_, err = withdraw(month, "absence", foundation.NewID(), absence.Revision)
	assertFault(err, "TIME_VERSION")
	err = within(func(tx context.Context) error {
		zero := 0
		_, err := store.Confirm(tx, post, month, "absence", subject, operator, withdrawalRequest,
			work.Confirmation{Expected: withdrawn.Revision, Days: &zero})
		return err
	})
	assertFault(err, "TIME_REQUEST")
	var zeroConfirmation work.Publication
	must(t, within(func(tx context.Context) error {
		current, err := store.CurrentRevision(tx, post.ID, month, "absence")
		must(t, err)
		if current.Revision != withdrawn.Revision || current.Status != work.SourceWithdrawn || current.Days != nil {
			t.Fatal("新观察应查到撤回后继", current)
		}
		_, err = store.Current(tx, post.ID, month, "absence")
		assertFault(err, "TIME_SOURCE_STATE")
		original, err := store.Confirm(tx, post, month, "absence", subject, operator, absenceRequest, absenceInput)
		must(t, err)
		if original.Revision != absence.Revision || original.Days != one || !slices.Equal(original.Dates, absenceInput.Dates) {
			t.Fatal("撤回后重送应定位原确认与实际日期", original)
		}
		priorAttendance, err := store.Original(tx, post.ID, attendance.Revision)
		must(t, err)
		if priorAttendance.AbsenceCoverage != absence.Revision || priorAttendance.Days != twentyTwo {
			t.Fatal("旧出勤仍应引用原缺勤确认", priorAttendance)
		}
		zero := 0
		zeroConfirmation, err = store.Confirm(tx, post, month, "absence", subject, operator, foundation.NewID(),
			work.Confirmation{Expected: withdrawn.Revision, Days: &zero})
		return err
	}))
	if zeroConfirmation.Days != 0 || zeroConfirmation.Previous != withdrawn.Revision {
		t.Fatal("重新确认零应保留撤回为前版", zeroConfirmation)
	}
	must(t, within(func(tx context.Context) error {
		bad := fmt.Sprintf("%x", sha256.Sum256([]byte("withdraw/"+store.Instance+"/"+subject+"/"+withdrawalRequest+"/"+post.ID+"/"+month+"/absence/"+zeroConfirmation.Revision)))
		for _, q := range []struct{ key, proof string }{{withdrawalRequest, bad}, {absenceRequest, ""}} {
			res, err := store.LookupWithdrawal(tx, post.ID, month, "absence", subject, q.key, q.proof)
			if err != nil {
				return err
			}
			if res.Record.Revision != "" || res.Superseded {
				t.Fatal("wrong original or operation revealed a receipt", res)
			}
		}
		return nil
	}))
	replay, err := withdraw(month, "absence", withdrawalRequest, absence.Revision)
	must(t, err)
	if replay.Revision != withdrawn.Revision || replay.RecordedAt != withdrawn.RecordedAt || replay.Status != work.SourceWithdrawn {
		t.Fatal("同号应查回旧撤回结果", replay)
	}
	_, err = withdraw(month, "absence", withdrawalRequest, zeroConfirmation.Revision)
	assertFault(err, "TIME_REQUEST")
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := withdraw(month, "absence", foundation.NewID(), zeroConfirmation.Revision)
			results <- err
		}()
	}
	accepted := 0
	for range 2 {
		if err := <-results; err == nil {
			accepted++
		} else {
			assertFault(err, "TIME_VERSION")
		}
	}
	if accepted != 1 {
		t.Fatalf("并发撤回应只有一次取得后继，实际 %d 次", accepted)
	}
	must(t, within(func(tx context.Context) error {
		old, err := store.OriginalRevision(tx, post.ID, month, "absence", zeroConfirmation.Revision)
		must(t, err)
		if old.Status != work.SourceConfirmed || old.Days == nil || *old.Days != 0 {
			t.Fatal("原确认零应可按确切原号读取", old)
		}
		return nil
	}))
	var count int
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM worktime.publication WHERE instance_id=$1", store.Instance).Scan(&count))
	if count != 5 {
		t.Fatal("重试、变版冲突和两次实际撤回应仅留下五份业务修订", count)
	}
	// The two workers replay the same attendance request. Both see the
	// same success even though only one may append a successor.
	key := foundation.NewID()
	receipts := make(chan work.SourceRevision, 2)
	for range 2 {
		go func() {
			result, err := withdraw(month, "attendance", key, attendance.Revision)
			receipts <- result
			results <- err
		}()
	}
	for range 2 {
		must(t, <-results)
	}
	a, b := <-receipts, <-receipts
	if a.Status != work.SourceWithdrawn || a.Revision == "" || a.Revision != b.Revision || a.Previous != attendance.Revision ||
		a.RecordedAt != b.RecordedAt || a.AbsenceCoverage != "" || a.Days != nil {
		t.Fatal("出勤同号并发须查回同一撤回后继", a, b)
	}
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM worktime.publication WHERE instance_id=$1", store.Instance).Scan(&count))
	if count != 6 {
		t.Fatal("同号并发只能新增一个后继", count)
	}
}
