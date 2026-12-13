package postgres

import (
	"bytes"
	"crypto/sha256"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestRuleCommandIdentity129(t *testing.T) {
	const day, next = "2027-04-01", "2027-05-01"
	v1, v2 := f.NewID(), f.NewID()
	target := ruleActionTarget{id: f.NewID(), head: v2, current: &p.CalculationProgram{Revision: v1, CalculationProgramData: p.CalculationProgramData{From: day}}}
	for _, tc := range []struct {
		action, source, from string
		want                 bool
	}{
		{"create", "", day, false}, {"insert", "", day, false}, {"insert", "", next, true},
		{"correct", v1, day, true}, {"delete", v1, day, true}, {"correct", v2, day, false},
		{"correct", v1, next, false}, {"delete", v1, next, false}, {"delete", v2, day, false},
		{"correct", "", day, false}, {"insert", v1, next, false}, {"", "", day, false},
	} {
		cmd := p.CalculationProgramCommand{ID: target.id, Expected: v2, Action: tc.action, SourceRevision: tc.source, CalculationProgramData: p.CalculationProgramData{From: tc.from}}
		ok := validateRuleAction(tc.action, tc.source) == nil && target.checkAction(cmd) == nil
		if ok != tc.want {
			t.Errorf("动作和来源不符 %+v", tc)
		}
	}
}

func TestRuleLegacyReceiptDigest129(t *testing.T) {
	const def = "33333333-3333-4333-8333-333333333333"
	const first = `{"definitionId":"33333333-3333-4333-8333-333333333333","from":"1900-01-01","elements":[{"id":"a","code":"A","name":"原项目","method":"FIXED","proration":"NONE","amount":"100"}]}`
	expected := sha256.Sum256([]byte(first))
	old := p.CalculationProgramCommand{CalculationProgramData: p.CalculationProgramData{Definition: def, Elements: []p.CalculationElement{{ID: "a", Code: "A", Name: "原项目", Method: "FIXED", Proration: "NONE", Amount: "100"}}}}
	original := p.CalculationProgram{CalculationProgramData: p.CalculationProgramData{Definition: def, From: "1900-01-01"}}
	digest, err := ruleDigest(old, &original)
	if err != nil || !bytes.Equal(digest, expected[:]) {
		t.Fatal("旧首建摘要与当时规范化不符", err)
	}
	for _, change := range []func(*p.CalculationProgram){
		func(v *p.CalculationProgram) { v.Predecessor = f.NewID() },
		func(v *p.CalculationProgram) { v.From = "2027-04-01" },
		func(v *p.CalculationProgram) { v.Deleted = true },
	} {
		v := original
		change(&v)
		got, err := ruleDigest(old, &v)
		if err != nil || bytes.Equal(got, expected[:]) {
			t.Fatal("旧首建以外的原件不可套用缺省日期", err)
		}
	}
	newCommand := old
	newCommand.Action, newCommand.From = "create", original.From
	modern, err := ruleDigest(newCommand, nil)
	retried, retryErr := ruleDigest(newCommand, &original)
	if err != nil || retryErr != nil || bytes.Equal(modern, expected[:]) || !bytes.Equal(modern, retried) {
		t.Fatal("显式动作与旧摘要必须分开，新成功体应可同号复读")
	}
}
