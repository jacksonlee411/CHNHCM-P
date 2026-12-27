//go:build integration && accesscapacity

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"reflect"
	"testing"
	"time"
)

func TestGroupArchiveRecovery334(t *testing.T) {
	v := roster331(t, 2)
	x, y := v.primary, v.staff[1]
	s := v.setup()
	db := x.f
	if db.container == nil || db.admin.Config().ConnConfig.Database != "chnhcm" {
		t.Fatal("requires an isolated database")
	}
	db.runtime.StopDraftCleanupForCapacity()
	s.actor.client.Timeout = 2 * time.Minute
	s.addSeal()
	y.award("FIRST", "2025-01-01", "20000", nil)
	for _, w := range v.staff {
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	rev := in["revision"].(string)
	v.finish331(in, v.step(in, nil, "start"))
	y.award("ADJUST", "2025-07-01", "20100", nil)
	s.replaceOnce332(t, in, y.sample.person, 1814350)
	cmd := s.reviewSeal(t, in, true)
	key := f.NewID()
	receipt := s.actor.call("POST", groupSeal334, cmd, key, 200)
	original := s.person332(t, rev, y.sample.person)
	if original["history"] == nil || original["difference"] == nil || original["outcome"].(planBody)["resultId"] == nil {
		t.Fatal("未取得前后原件及正式结果")
	}
	seal := receipt["sealId"]
	if seal == nil {
		t.Fatal("组封存号缺失")
	}
	const api = roster328 + "/archive"
	archive := planBody{"action": "archive", "periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"], "revision": rev, "runId": receipt["runId"]}
	result := s.actor.call("POST", api, archive, f.NewID(), 200)
	archive["action"], archive["expected"] = "restore", result["archiveVersion"]
	firstRevoke(s.management, s.actor.subject, s.runDuty)

	dump := func(tag string, extra ...string) {
		args := []string{"pg_dump", "-U", "postgres", "-d", "chnhcm", "-Fc", "-Z1", "-f", "/tmp/" + tag}
		code, _, err := db.container.Exec(db.ctx, append(args, extra...))
		must(t, err)
		if code != 0 {
			t.Fatal("备份失败", code)
		}
	}
	// Three separate copies. Never remove evidence from the original.
	dump("full334")
	dump("gap334", "--exclude-table-data=payroll.group_change_cause")
	dump("missingTrials334", "--exclude-table-data=payroll.candidate_trial")
	for _, tag := range []string{"gap334", "missingTrials334", "full334"} {
		x.copyFixture326("archived", true, tag)
		s.login332()
		s.actor.call("GET", s.path+"&revision="+rev+"&personId="+y.sample.person, nil, "", 404)
		s.actor.call("POST", api, archive, f.NewID(), 403)
		s.manager.issue326(s.runRole, x.group)
		if tag != "full334" {
			t.Log("不完整的归档副本应拒绝恢复", tag)
			s.actor.call("POST", api, archive, f.NewID(), 409)
			if db.scalar("SELECT count(*) FROM payroll.group_archive") != 1 {
				t.Fatal("不完整批次恢复了入口")
			}
			continue
		}
		restored := s.actor.call("POST", api, archive, f.NewID(), 200)
		if restored["records"] != result["records"] || restored["archived"] != false {
			t.Fatal("恢复清单不符")
		}
		if !reflect.DeepEqual(original, s.person332(t, rev, y.sample.person)) {
			t.Fatal("恢复后个人的原件、差异或办理记录不符")
		}
		if !reflect.DeepEqual(receipt, s.actor.call("POST", groupSeal334, cmd, key, 200)) {
			t.Fatal("恢复后原封存回执有变")
		}
		for table, n := range map[string]int{"payroll.group_archive": 2, "payroll.group_seal": 1, "payroll.group_attempt": 3, "payroll.sealed_result": 2, "payroll.regular_seal": 2, "contribution.deduction": 2, "tax.promise": 2} {
			if db.scalar("SELECT count(*) FROM "+table) != n {
				t.Fatal("物理还原后原件数量不符", table)
			}
		}
	}
	t.Log("三份已封并归档的备份实还原，失权拒绝，缺重算原因或个人试算引用均拒绝，完整副本按现权恢复，逐人原件和凭据不变")
}
