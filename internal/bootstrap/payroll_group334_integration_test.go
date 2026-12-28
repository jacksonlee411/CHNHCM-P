//go:build integration

package bootstrap_test

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"maps"
	"os"
	"testing"
	"time"
)

const groupSeal334 = roster328 + "/seal"

func (s *sources331) reviewSeal(t *testing.T, in planBody, permitted bool) planBody {
	t.Helper()
	review := s.actor.call("GET", s.path+"&checkChanges=true", nil, "", 200)
	if (review["canSeal"] == true) != permitted {
		t.Fatal("可封存提示与实际权限不一致")
	}
	task := review["task"].(planBody)
	cmd := s.advance(in, task)
	delete(cmd, "action")
	impact := review["impact"].(planBody)
	if impact["count"] != float64(0) {
		t.Fatal("核对后资料意外变化", impact["count"])
	}
	cmd["proof"] = impact["proof"]
	return cmd
}

func (s *sources331) addSeal() string {
	return s.manager.issue326(s.manager.payrollRole("工资封存", "payroll.seal"), s.primary.group)
}
func TestGroupSeal334(t *testing.T) {
	n := 2
	if os.Getenv("CHNHCM_GROUP_SEAL_100") == "1" {
		n = 100
	}
	testGroupSealCase334(t, n, false)
}
func TestGroupReceiptAfterPartialRevoke334(t *testing.T) {
	testGroupSealCase334(t, 2, true)
}
func testGroupSealCase334(t *testing.T, n int, partial bool) {
	v := roster331(t, n)
	x := v.primary
	s := v.setup()
	for i, w := range v.staff {
		if i != 0 {
			w.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	v.checkAmounts(t, v.actor, in, nil)
	actor := s.actor
	actor.client.Timeout = 3 * time.Minute
	cmd := s.reviewSeal(t, in, false)
	actor.call("POST", groupSeal334, cmd, f.NewID(), 403)
	count := func(table string) int { return x.f.scalar("SELECT count(*) FROM " + table) }
	if count("payroll.group_seal") != 0 || count("payroll.settlement_candidate") != 0 {
		t.Fatal("核算权生成了封存候选")
	}
	stamp := s.addSeal()
	cmd = s.reviewSeal(t, in, true)
	prior := maps.Clone(cmd)
	prior["step"] = f.NewID()
	actor.call("POST", groupSeal334, prior, f.NewID(), 409)
	key := f.NewID()
	lookup := maps.Clone(cmd)
	lookup["receiptOnly"] = true
	actor.call("POST", groupSeal334, lookup, key, 404)
	if count("payroll.group_seal") != 0 || count("payroll.settlement_candidate") != 0 {
		t.Fatal("查本人原答产生新封存")
	}
	var result planBody
	func() {
		defer s.traceChanges332(t, "seal334", 0)()
		start := time.Now()
		result = actor.call("POST", groupSeal334, cmd, key, 200)
		t.Log("334 封存人数和用时", n, time.Since(start))
	}()
	s.checkCollections334(t, result["sealId"].(string))
	if !f.ValidID(result["sealId"].(string)) || result["revision"] != in["revision"] || result["people"] != float64(n) {
		t.Fatal("正式结果没有完整对应应算名单版")
	}
	if !maps.Equal(result, actor.call("POST", groupSeal334, cmd, key, 200)) {
		t.Fatal("同号重试未返回原件")
	}
	if !maps.Equal(result, actor.call("POST", groupSeal334, lookup, key, 200)) {
		t.Fatal("本人原答不符")
	}
	actor.call("POST", groupSeal334, lookup, f.NewID(), 404)
	actor.call("POST", groupSeal334, prior, key, 409)
	actor.call("POST", groupSeal334, cmd, f.NewID(), 409)
	stop := planBody{"action": "cancel", "expectedVersion": in["revision"], "periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"]}
	actor.call("POST", roster328, stop, f.NewID(), 409)
	status := actor.call("GET", s.path, nil, "", 200)
	if status["canFreeze"] == true || status["canCancel"] == true || status["task"].(planBody)["canCheck"] == true || status["versions"].([]any)[0].(planBody)["sealId"] != result["sealId"] {
		t.Fatal("封存未阻止继续办理或未显示原号")
	}
	m := s.manager
	if partial {
		who := v.staff[1]
		id := personalSeals334(t, actor, who, v.period, "", result["sealId"].(string))
		s.manager.revoke(s.sideDuty334)
		personalSeals334(t, actor, who, v.period, id)
		visible := actor.call("GET", s.path, nil, "", 200)
		if visible["visible"] != float64(1) || visible["task"] != nil || visible["versions"] != nil {
			t.Fatal("只撤兼岗权后应仅见一人")
		}
	} else {
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: m.account, ID: stamp, Revision: 1}, 200)
	}
	actor.call("POST", groupSeal334, cmd, key, 403)
	actor.call("POST", groupSeal334, lookup, key, 403)
	checkWithheld334(t, actor, cmd, key)

	for table, want := range map[string]int{"payroll.group_seal": 1, "payroll.group_seal_member": n, "payroll.settlement_candidate": n, "payroll.sealed_result": n, "payroll.regular_seal": n, "payroll.regular_candidate": n, "tax.promise": n} {
		if actual := count(table); actual != want {
			t.Fatal("封存份数不符", table, want, actual)
		}
	}
}

func checkWithheld334(t *testing.T, actor *browser, cmd planBody, original string) {
	t.Helper()
	for _, lookup := range []bool{false, true} {
		for _, kind := range []string{"本人原号", "未提交号", "原号异载"} {
			if original == "" && kind != "未提交号" {
				continue
			}
			key, body := original, maps.Clone(cmd)
			if kind == "未提交号" {
				key = f.NewID()
			}
			if kind == "原号异载" {
				body["step"] = f.NewID()
			}
			if lookup {
				body["receiptOnly"] = true
			}
			code, r, e := actor.response("POST", groupSeal334, body, key)
			must(t, e)
			t.Log("撤权后只查", lookup, kind, code, r["code"])
			if code != 403 || r["code"] != "M10_FORBIDDEN" || r["message"] != "当前权限不能查看或办理此项工资业务" || r["sealId"] != nil || r["people"] != nil {
				t.Error("原答状态外泄", lookup, kind, code, len(r))
			}
		}
	}
}

// Check each person's links to the five assessed obligations, including
// the item with no employee charge. Only the four charged lines may debit.
func (s *sources331) checkCollections334(t *testing.T, seal string) {
	t.Helper()
	db := s.primary.f
	actual := db.scalar(`SELECT count(*) FROM (
 SELECT m.person_id FROM payroll.group_seal_member m
 JOIN contribution.deduction d USING(instance_id,result_id,person_id)
 JOIN contribution.adoption_line a USING(instance_id,result_id)
 JOIN contribution.obligation_line l ON (l.instance_id,l.obligation_id,l.revision,l.summary_revision)=(a.instance_id,a.obligation_id,a.revision,d.source_revision)
 LEFT JOIN contribution.collection c ON (c.instance_id,c.id,c.revision,c.movement_id)=(a.instance_id,a.allocation_id,a.revision,a.result_id)
 LEFT JOIN contribution.proof p ON (p.instance_id,p.revision,p.enrollment_version)=(a.instance_id,a.proof_version,l.enrollment_version)
 WHERE m.instance_id=$1 AND m.seal_id=$2 AND NOT a.carried
 GROUP BY m.person_id HAVING count(*)=5 AND count(c.id)=4
 AND count(*) FILTER(WHERE c.source_kind='payroll' AND c.cents=l.employee_cents AND p.amount_cents=c.cents AND p.revision=l.proof_version)=4
 AND count(*) FILTER(WHERE l.employee_cents=0 AND a.allocation_id IS NULL AND a.proof_version IS NULL)=1
 AND sum(c.cents)=155000) matched`, db.instance, seal)
	if actual != len(s.staff) {
		t.Fatal("五项应缴、四笔实扣及其凭证原件不符", actual, len(s.staff))
	}
}
