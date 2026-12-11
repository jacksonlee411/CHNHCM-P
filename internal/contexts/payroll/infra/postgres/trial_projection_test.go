package postgres

import (
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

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
