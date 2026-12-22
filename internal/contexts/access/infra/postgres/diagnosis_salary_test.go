package postgres

import (
	"strings"
	"testing"
	"time"
)

func TestSalaryDenyDiagnosis326(t *testing.T) {
	now := time.Now()
	permit := queryRule{action: "basepay.read", fields: []string{"amount"}}
	history := queryRule{action: "basepay.history", fields: []string{"amount", "awardHistory"}}
	denial := queryRule{action: "basepay.read", deny: true}
	for _, rules := range [][]queryRule{{permit, history, denial}, {denial, history, permit}} {
		g := &guard{now: now}
		set := directedRules{today: rules}
		read := set.salaryDecision(g, salaryUse{action: "read"})
		if read || !set.salaryDecision(g, salaryUse{action: "history"}) || !strings.Contains(inquiryReason(read, "basepay.read", rules, now), "明确的拒绝") {
			t.Fatal("金额拒绝必须优先，历史权不能补足金额权")
		}
	}
}

func TestDiagnosisFields326(t *testing.T) {
	now := time.Now()
	partial := queryRule{action: "basepay.history", fields: []string{"amount"}}
	peers := []queryRule{partial, {action: partial.action, fields: []string{"awardHistory"}}}
	set := directedRules{today: peers}
	if set.salaryDecision(&guard{now: now}, salaryUse{action: "history"}) || inquiryReason(false, partial.action, peers, now) != "没有一份许可覆盖全部必要字段" {
		t.Fatal("不完整的字段许可不能拼成一份")
	}
	if inquiryReason(false, partial.action, nil, now) != "缺少相应的有效业务职责" {
		t.Fatal("没有相应职责时不能判为字段不足")
	}
}
