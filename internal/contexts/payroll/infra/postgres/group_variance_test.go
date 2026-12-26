package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"testing"
)

func TestPreviousNetThreshold333(t *testing.T) {
	row := func(net int64) p.RosterPerson {
		return p.RosterPerson{Outcome: &p.GroupOutcome{State: "CALCULATED", Amounts: &p.GroupAmounts{Net: net}}}
	}
	old := comparableMonth{complete: true, members: map[string]p.RosterPerson{"023": row(1804650), "024": row(1804650), "099": row(0), "103": row(0)}}
	now := comparableMonth{complete: true, members: map[string]p.RosterPerson{"023": row(1814350), "024": row(1794950), "099": {Outcome: &p.GroupOutcome{State: "INCOMPLETE"}}, "100": row(0)}}
	differences := groupVariances(old, now, 9700)
	if len(differences) != 5 || *differences["023"].Net != 9700 || *differences["024"].Net != -9700 || differences["099"].Kind != "INCOMPLETE" ||
		differences["099"].Previous.Amounts.Net != 0 || differences["100"].Kind != "ADDED" || differences["103"].Kind != "REMOVED" {
		t.Fatal("金额零、无记录、应算未成或差额边界不符")
	}
	if len(groupVariances(old, now, 9701)) != 3 {
		t.Fatal("97 元超过了 97.01 元门槛")
	}
	delete(old.members, "023")
	old.complete = false
	hidden := groupVariances(old, now, 9700)
	if len(hidden) != 2 || hidden["024"].Kind != "DIFFERENCE" || hidden["099"].Kind != "INCOMPLETE" {
		t.Fatal("两期权限不同暴露了单边名单")
	}
}
