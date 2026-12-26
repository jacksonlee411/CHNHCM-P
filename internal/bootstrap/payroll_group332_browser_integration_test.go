//go:build integration && accesscapacity

package bootstrap_test

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestGroupMenu332(t *testing.T) {
	if os.Getenv("CHNHCM_GROUP_MENU") != "1" {
		t.Skip("supplementary desktop test, requires make build")
	}
	v := roster331(t, 3)
	s := v.setup()
	role := s.manager.role("directory", "enterprise", s.manager.enterprise)
	for i, w := range v.staff {
		s.manager.grantMatching(role, w.sample.person, "duty", nil, fmt.Sprintf("合成人员%04d", i+1))
		if i > 0 {
			w.award("FIRST", "2025-01-01", "20000", nil)
		}
		s.enroll(w)
		s.opening(w)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	before := v.checkAmounts(t, v.actor, in, nil)
	change := v.staff[1].award("ADJUST", "2025-07-01", "20600", nil)
	for _, zoom := range []bool{false, true} {
		v.actor.client.Timeout = 25 * time.Second
		if zoom {
			v.staff[1].award("CORRECT", "2025-07-01", "20000", change)
		}
		s.menu(t, zoom, 0)
		v.actor.client.Timeout = 25 * time.Second
		data := v.actor.call("GET", v.path, nil, "", 200)
		n := 0
		for _, r := range data["members"].([]any) {
			row := r.(planBody)
			person := row["personId"].(string)
			attempt := row["outcome"].(planBody)["attempt"].(string)
			if before[person] == "" || (attempt != before[person]) != (v.staff[1].sample.person == person) {
				t.Fatal("菜单重算范围不符")
			}
			before[person] = attempt
			n++
		}
		if n != 3 {
			t.Fatal("漏了人")
		}
	}
	if v.primary.f.scalar("SELECT count(*) FROM payroll.group_attempt") != 5 || v.primary.f.scalar("SELECT count(*) FROM tax.regular_assessment") != 5 || v.primary.f.scalar("SELECT count(*) FROM payroll.group_comparison WHERE checked=3 AND matched") != 2 {
		t.Fatal("重算人数不对或全量对照产生多余原件")
	}
}
