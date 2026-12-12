package postgres

import (
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func TestOnceInputAdoptionIdentity(t *testing.T) {
	const prefix = "4ba35828-0f3a-4b09-8139-f8df786a746"
	const want = "2a5d9f70-f397-5739-b4db-dfb374c2335b"
	if got := onceInputAdoption(prefix+"1", prefix+"2", prefix+"3"); got != want {
		t.Fatalf("existing regular-pay adoption changed to %s", got)
	}
	for _, key := range []string{"423", "143", "124"} {
		if onceInputAdoption(prefix+key[:1], prefix+key[1:2], prefix+key[2:]) == want {
			t.Fatalf("different source has the same adoption: %s", key)
		}
	}
}

func TestTrialLineIdentityWithoutTimeSource(t *testing.T) {
	trial := p.Trial{Lines: []p.Line{
		{Mapping: p.Mapping{Item: "BASIC"}, Exact: "3000"},
		{ResultItem: "ABSENCE", Exact: "-100"},
	}}
	describeTrialResults([]p.Trial{trial})
	basic, absence := trial.Lines[0], trial.Lines[1]
	if basic.ResultName != "基本工资" || basic.ResultItem != "BASIC" || basic.OriginalLine != 1 {
		t.Fatalf("basic wage identity: %+v", basic)
	}
	if absence.ResultItem != "ABSENCE" || absence.ResultName != "无薪缺勤" || absence.DisplayAmount != "-100.00" || absence.OriginalLine != 2 || absence.Time != nil {
		t.Fatalf("unpaid absence result with no source: %+v", absence)
	}
}
