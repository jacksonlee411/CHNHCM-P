//go:build integration

package bootstrap_test

import (
	"os"
	"strconv"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// A batch-generated proposal has a real assessment, but it cannot be used
// to turn one member of an incomplete or superseded batch into a payment.
func TestGroupPrivateProposals334(t *testing.T) {
	n := 3
	if os.Getenv("CHNHCM_GROUP_ISOLATION_100") == "1" {
		n = 100
	}
	s, in, initial := pendingLast332(t, n)
	s.addSeal()
	y := s.staff[1]
	var o planBody
	for page := 1; page <= (n+19)/20 && o == nil; page++ {
		path := s.path + "&revision=" + in["revision"].(string) + "&page=" + strconv.Itoa(page)
		rows := s.actor.call("GET", path, nil, "", 200)["members"].([]any)
		for _, raw := range rows {
			if raw.(planBody)["personId"] == y.sample.person {
				o = s.personAt332(t, path, y.sample.person)["outcome"].(planBody)
				break
			}
		}
	}
	if o["attempt"] != initial[y.sample.person] || o["state"] != "CALCULATED" {
		t.Fatal("缺少批内已算的个人办理")
	}
	prepare := planBody{"periodId": s.period}
	for _, key := range []string{"proposalId", "proposalRevision", "assessmentRevision", "memberId"} {
		prepare[key] = o[key]
	}
	base := payrollAPI + "/assignments/" + y.id + "/settlement"
	check := func(stage string) {
		t.Helper()
		desk := s.actor.call("GET", base+"?periodId="+s.period, nil, "", 200)
		candidates, _ := desk["candidates"].([]any)
		results, _ := desk["results"].([]any)
		if len(candidates) != 0 || len(results) != 0 {
			t.Fatal("个人待办出现组内候选或正式件", stage)
		}
		try := func(action string, body planBody, status int) {
			key := f.NewID()
			for range 2 {
				s.actor.call("POST", base+"/"+action, body, key, status)
			}
		}
		try("prepare", prepare, 409)
		for _, key := range []string{"attempt", "proposalId", "assessmentRevision"} {
			direct := planBody{"periodId": s.period, "candidateId": o[key]}
			try("confirm", direct, 404)
			try("cancel", direct, 404)
		}
		for _, table := range []string{"payroll.settlement_candidate", "payroll.regular_candidate", "payroll.candidate_cancellation", "payroll.sealed_result", "payroll.group_seal", "tax.promise", "contribution.deduction", "payroll.balance_batch"} {
			if s.primary.f.scalar("SELECT count(*) FROM "+table) != 0 {
				t.Fatal("个人入口产生组内办理", stage, table)
			}
		}
		t.Log("个人入口隔离", n, stage, "无候选，准备、确认、取消及各次重送拒绝，原账无新增")
	}
	check("待补一人")
	add, _ := s.newHire331(101, "2025-07-16")
	s.staff = append(s.staff, add)
	next := s.freeze()
	if next["revision"] == in["revision"] {
		t.Fatal("名单变化未重冻")
	}
	check("重新冻结")
	stop := planBody{"action": "cancel", "expectedVersion": next["revision"], "periodId": s.period, "groupId": in["groupId"], "payerId": in["payerId"]}
	s.primary.b.call("POST", roster328, stop, f.NewID(), 200)
	check("已取消")
}
