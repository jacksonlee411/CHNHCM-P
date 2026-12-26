//go:build integration

package bootstrap_test

import (
	"maps"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

const groupComparison332 = roster328 + "/comparisons"

func (s *sources331) compareAll(t *testing.T, in planBody) (planBody, string) {
	t.Helper()
	start := time.Now()
	priorTimeout := s.actor.client.Timeout
	if priorTimeout < 22*time.Second {
		s.actor.client.Timeout = 22 * time.Second
		defer func() { s.actor.client.Timeout = priorTimeout }()
	}
	x := s.primary
	db := x.f
	task := s.actor.call("GET", s.path, nil, "", 200)["task"].(planBody)
	cmd := s.advance(in, task)
	delete(cmd, "action")
	cmd["proof"] = s.impact(in, 0)["proof"]
	count := func() [6]int {
		return [6]int{db.scalar("SELECT count(*) FROM payroll.group_attempt"), db.scalar("SELECT count(*) FROM payroll.trial"),
			db.scalar("SELECT count(*) FROM payroll.income_proposal"), db.scalar("SELECT count(*) FROM tax.regular_assessment"),
			db.scalar("SELECT count(*) FROM payroll.sealed_result"), db.scalar("SELECT count(*) FROM payroll.group_adoption")}
	}
	previous := count()
	done := 0
	n := len(s.staff)
	for segment := 1; segment <= n; segment++ {
		key := f.NewID()
		ack := s.actor.call("POST", groupComparison332, cmd, key, 200)
		checked := int(ack["checked"].(float64))
		if ack["requestId"] != key || ack["matched"] != true || checked <= done || checked > n || ack["total"] != float64(n) || ack["complete"] != (checked == n) {
			t.Fatalf("增量及全量核对不一致，已核 %d/%d 人", checked, n)
		}
		if checked == n {
			if !maps.Equal(ack, s.actor.call("POST", groupComparison332, cmd, key, 200)) {
				t.Fatal("重试未返回已核的同一份对照")
			}
			if previous != count() {
				t.Fatal("全量对照重复生成个人工资、评估或正式结果")
			}
			t.Logf("332 增量和全量对照一致 %d 人 %d 段，用时 %s", n, segment, time.Since(start))
			return cmd, key
		}
		cmd["previous"] = key
		done = checked
	}
	t.Fatal("全量对照未完成")
	return nil, ""
}
