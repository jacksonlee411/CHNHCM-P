//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync/atomic"
	"testing"

	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type unavailableMatcher321 struct{}

func (unavailableMatcher321) SamePayPerson(context.Context, []string) (bool, error) {
	return false, errors.New("同人判定暂不可用")
}

// Observe the real public reads, including attempts that end in a wait.
type batchReads321 struct {
	w.SourceRevisions
	b.PersonalCosts
	b.PersonalCostAssignments
	time, discovery, protected, cost atomic.Int32
}

func (r *batchReads321) CurrentRevision(ctx context.Context, id, month, kind string) (w.SourceRevision, error) {
	r.time.Add(1)
	return r.SourceRevisions.CurrentRevision(ctx, id, month, kind)
}
func (r *batchReads321) CurrentPersonalCosts(ctx context.Context, id, month string) ([]b.PersonalCost, error) {
	r.cost.Add(1)
	return r.PersonalCosts.CurrentPersonalCosts(ctx, id, month)
}
func (r *batchReads321) DiscoverPersonalCostAssignments(ctx context.Context, month, id string) ([]b.PersonalCostAssignment, error) {
	r.discovery.Add(1)
	return r.PersonalCostAssignments.DiscoverPersonalCostAssignments(ctx, month, id)
}
func (r *batchReads321) PositivePersonalCostAssignments(ctx context.Context, month, id string) ([]b.PersonalCostAssignment, error) {
	r.protected.Add(1)
	return r.PersonalCostAssignments.PositivePersonalCostAssignments(ctx, month, id)
}
func (r *batchReads321) counts() [4]int32 {
	return [4]int32{r.time.Load(), r.discovery.Load(), r.protected.Load(), r.cost.Load()}
}

func TestPayrollBatchAdmission321(t *testing.T) {
	const day = "2026-11-01"
	x := newPayrollNamed(t, "MONTH", "321 同人联算首送及重送")
	side := x.secondPost(day)
	x.award("FIRST", day, "8000", nil)
	side.award("FIRST", day, "2200", nil)
	x.mapping(1, "")
	period := x.period("2026-11", "CALENDAR")
	side.membership(x.group, day, "十一月兼岗", "")
	root := "/api/v1/assignments/" + side.id
	prior := x.b.call("GET", root+"?businessAt="+day, nil, "", 200)
	x.b.call("POST", root+"/end", planBody{"date": "2026-12-01", "meaning": "first-inactive", "expectedSourceVersion": prior["sourceVersion"], "notice": "合成十一月底届满"}, f.NewID(), 200)
	// Use the published exit and dated state. The immutable hire
	// range alone does not include a later end-of-assignment action.
	end := x.b.call("GET", root+"?businessAt=2026-12-12", nil, "", 200)
	last := x.b.call("GET", root+"?businessAt=2026-11-30", nil, "", 200)
	if end["lastActive"] != "2026-11-30" || end["state"] != nil || last["state"] == nil {
		t.Fatal("兼岗十一月在岗，十二月已届满", end["lastActive"])
	}
	const path = payrollAPI + "/trial-batches"
	ctx := t.Context()
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	matcher := store.PayPeople
	obs := &batchReads321{SourceRevisions: store.Times, PersonalCosts: store.Benefits, PersonalCostAssignments: store.BenefitAssignments}
	store.Times, store.BenefitAssignments, store.Benefits = obs, obs, obs
	ids := []string{x.id, side.id}
	slices.Sort(ids)
	batch := planBody{"periodId": period, "assignments": ids}
	other := planBody{"periodId": period, "assignments": []string{ids[0], f.NewID()}}
	wrong := planBody{"periodId": f.NewID(), "assignments": ids}
	key := f.NewID()
	counts := func() [6]int {
		r := costRows321(x)
		return [6]int{r[0], r[1], r[2], r[3], x.f.scalar("SELECT count(*) FROM payroll.adoption"), x.f.scalar("SELECT count(*) FROM payroll.input")}
	}
	noReads := func(before [4]int32) {
		t.Helper()
		if obs.counts() != before {
			t.Fatal("后核岗失权前读取了当期来源", before, obs.counts())
		}
	}
	initial := counts()
	malformed := planBody{"periodId": period, "assignments": []string{ids[0], "invalid"}}
	store.PayPeople = nil
	x.b.call("POST", path, malformed, key, 422)
	x.b.call("POST", path, batch, key, 503)
	store.PayPeople = unavailableMatcher321{}
	x.b.call("POST", path, batch, key, 503)
	x.b.call("GET", path+"/"+key, nil, "", 404)
	store.PayPeople = matcher
	x.b.call("POST", path, planBody{"periodId": period, "assignments": []string{x.id, x.id}}, f.NewID(), 422)

	holder, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer holder.Rollback(ctx)
	must(t, dbtx.Lock(dbtx.With(ctx, holder), "base-pay/term/"+x.f.instance+"/"+ids[0]))
	denied := payResponse321(t, payCall321(x.b, "POST", path, other), 403)
	if denied["code"] != "M10_FORBIDDEN" || counts() != initial {
		t.Fatal("失败或未知岗写入", denied, initial, counts())
	}
	noReads([4]int32{})
	correct := make(chan jointReply, 1)
	go func() {
		status, body, err := x.b.response("POST", path, batch, key)
		correct <- jointReply{status, body, err}
	}()
	payBlocked321(x, holder.Conn().PgConn().PID())
	must(t, holder.Commit(ctx))
	first := payResponse321(t, correct, 200)
	trials := first["trials"].([]any)
	if len(trials) != 2 || first["submissionId"] != key {
		t.Fatal("恢复后不是同一次联算", first)
	}
	expected := map[string]string{x.id: "8000.00", side.id: "2200.00"}
	for _, raw := range trials {
		tr := raw.(planBody)
		if tr["gross"] != expected[tr["assignmentId"].(string)] {
			t.Fatal("十一月份原额", tr["gross"])
		}
	}
	t.Log("十二月已结束兼岗，重开十一月双岗，同键恢复", key, trials[0].(planBody)["id"], trials[1].(planBody)["id"], "首送前后", initial, counts())
	after := counts()
	if after[0] != initial[0]+2 || after[1] != initial[1]+1 {
		t.Fatal("应只形成一批两份原件")
	}
	same := func(got planBody) {
		t.Helper()
		rows := got["trials"].([]any)
		if got["submissionId"] != key || len(rows) != len(trials) {
			t.Fatal("批回执不符")
		}
		for i, r := range rows {
			if r.(planBody)["id"] != trials[i].(planBody)["id"] || r.(planBody)["gross"] != trials[i].(planBody)["gross"] {
				t.Fatal("重送原号或金额变化")
			}
		}
	}
	store.PayPeople = unavailableMatcher321{}
	x.b.call("POST", path, malformed, key, 422)
	same(x.b.call("GET", path+"/"+key, nil, "", 200))
	same(x.b.call("POST", path, batch, key, 200))
	x.b.call("POST", path, wrong, key, 409)
	x.b.call("POST", path, other, key, 409)
	store.PayPeople = matcher
	// Narrow only the second post. Keep the original amount read first.
	limit := func(action string) {
		x.f.exec("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id=$2 WHERE principal_id=$1 AND action=$3", x.b.subject, ids[0], action)
	}
	var kind, scope string
	must(t, x.f.admin.QueryRow(ctx, "SELECT scope_kind,scope_id::text FROM access.subject_grant WHERE principal_id=$1 AND action='payroll.run'", x.b.subject).Scan(&kind, &scope))
	limit("payroll.run")
	same(x.b.call("GET", path+"/"+key, nil, "", 200))
	before := obs.counts()
	x.b.call("POST", path, batch, key, 403)
	x.b.call("POST", path, wrong, key, 403)
	noReads(before)
	cost := newPayCost321(x, x.sample.person, side.id, "2026-11-20")
	writer, err := x.f.runtime.Pool.Begin(ctx)
	must(t, err)
	defer writer.Rollback(ctx)
	change, err := cost.write(dbtx.With(ctx, writer), 12000)
	must(t, err)
	fail := payResponse321(t, payCall321(x.b, "POST", path, batch), 403)
	if !maps.Equal(denied, fail) {
		t.Fatal("拒绝透露了人员归属", denied, fail)
	}
	noReads(before)
	x.f.exec("UPDATE access.subject_grant SET scope_kind=$2,scope_id=$3 WHERE principal_id=$1 AND action='payroll.run'", x.b.subject, kind, scope)
	allowed := payCall321(x.b, "POST", path, batch)
	payBlocked321(x, writer.Conn().PgConn().PID())
	must(t, writer.Commit(ctx))
	payResponse321(t, allowed, 409)
	now := obs.counts()
	if now[1] != before[1]+1 || now[2] != before[2]+1 {
		t.Fatal("获权后费用变化没有核齐", before, now)
	}
	limit("payroll.read")
	x.b.call("POST", path, batch, f.NewID(), 403)
	x.b.call("POST", path, other, key, 403)
	x.b.call("GET", path+"/"+key, nil, "", 404)
	noReads(now)
	if counts() != after {
		t.Fatal("批回执或采用新增", after, counts())
	}
	t.Log("后核岗撤试算 POST 403 原键 GET 200，撤读 GET 404。拒绝前来源均无新增，完整授权 409", change.Revision, "工时、初筛、按月、按岗", before, now, "写入", after, counts())
}
