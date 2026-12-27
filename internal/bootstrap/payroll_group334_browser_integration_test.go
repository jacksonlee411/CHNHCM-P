//go:build integration && accesscapacity

package bootstrap_test

import (
	"fmt"
	"os"
	"testing"
)

func TestGroupMenu334(t *testing.T) {
	if os.Getenv("CHNHCM_GROUP_MENU") != "1" {
		t.Skip("desktop joint test requires the built application")
	}
	v := roster331(t, 3)
	s := v.setup()
	s.addSeal()
	role := s.manager.role("directory", "enterprise", s.manager.enterprise)
	for i, w := range v.staff {
		s.manager.grantMatching(role, w.sample.person, "duty", nil, fmt.Sprintf("合成人员%04d", i+1))
		if i != 0 {
			w.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	before := v.checkAmounts(t, v.actor, in, nil)
	x := v.primary
	x.f.runtime.StopDraftCleanupForCapacity()
	x.snapshot326("beforemenu334", false)
	for _, zoom := range []bool{false, true} {
		if zoom {
			x.snapshot326("beforemenu334", true)
			s.login332()
		}
		s.menu(t, zoom, 0)
		got := v.checkAmountsAt(t, v.actor, in, nil, len(v.staff))
		for person, id := range before {
			if got[person] != id {
				t.Fatal("办理原号被替换")
			}
		}
		for table, k := range map[string]int{"payroll.group_archive": 2, "payroll.group_seal": 1, "payroll.group_seal_member": 3, "payroll.settlement_candidate": 3, "payroll.sealed_result": 3, "payroll.regular_seal": 3, "tax.promise": 3, "payroll.group_attempt": 3} {
			if x.f.scalar("SELECT count(*) FROM "+table) != k {
				t.Fatal("归档恢复改变了正式件或核算原号", table)
			}
		}
	}

	for _, delayed := range []bool{false, true} {
		x.snapshot326("beforemenu334", true)
		s.login332()
		s.menuVisit(t, delayed, 0, "TestGroupMenuCut334")
		if x.f.scalar("SELECT count(*) FROM payroll.group_seal_member") != 3 {
			t.Fatal("撤权改变已封存工资")
		}
	}
}
