//go:build integration && accesscapacity

package bootstrap_test

import (
	"maps"
	"os"
	"testing"
)

func (s *sources331) directory334(others ...*payrollCase) {
	people := make([]string, 0, len(s.staff)+len(others))
	for _, workers := range [][]*payrollCase{s.staff, others} {
		for _, member := range workers {
			people = append(people, member.sample.person)
		}
	}
	s.primary.f.exec(`SELECT access.import_query_grant($1,$2,gen_random_uuid(),'migration','directory.read',
     ARRAY['name','number'],ARRAY[id],NULL,NULL,NULL,NULL,false,NULL,NULL,NULL)
 FROM unnest($3::uuid[]) people(id)`, s.primary.f.instance, s.actor.subject, people)
}

func TestGroupMenuMonths334(t *testing.T) {
	if os.Getenv("CHNHCM_GROUP_MENU") != "1" {
		t.Skip("supplementary desktop test, requires an application build")
	}
	s, left := adjacentMonths334(t)
	s.directory334(left)
	for _, zoom := range []bool{false, true} {
		s.menuVisit(t, zoom, 0, "TestGroupAdjacentMonths334")
	}
}

func TestGroupMenuFull334(t *testing.T) {
	if os.Getenv("CHNHCM_GROUP_MENU") != "1" {
		t.Skip("supplementary desktop test, requires an application build")
	}
	s := fixture332(t, 100)
	s.directory334()
	s.addSeal()
	s.login332()
	s.menuVisit(t, false, 0, "TestGroupMenu331")
	head := s.actor.call("GET", s.path, nil, "", 200)
	in := planBody{"revision": head["current"]}
	before := s.checkAmounts(t, s.actor, in, nil)
	changed := s.staff[1]
	version := changed.award("ADJUST", "2025-07-01", "20600", nil)
	for _, zoom := range []bool{false, true} {
		if zoom {
			changed.award("CORRECT", "2025-07-01", "20000", version)
		}
		s.menuVisit(t, zoom, 0, "TestGroupMenu332")
		seen := false
		for id, card := range s.cards332(in["revision"].(string), false) {
			outcome := card["outcome"].(planBody)
			next := outcome["attempt"].(string)
			one := id == changed.sample.person
			if before[id] == "" || (before[id] != next) != one {
				t.Fatal("百人菜单重算误换原号")
			}
			seen = seen || one
			before[id] = next
		}
		if !seen {
			t.Fatal("漏算被调薪人")
		}
	}
	if !maps.Equal(before, s.checkAmounts(t, s.actor, in, nil)) {
		t.Fatal("更正后与独立预期不符")
	}
	s.menuVisit(t, false, 0, "TestGroupMenu334")
	if !maps.Equal(before, s.checkAmountsAt(t, s.actor, in, nil, len(s.staff))) {
		t.Fatal("封存或恢复改变试算原号")
	}
	for table, want := range map[string]int{
		"payroll.group_archive": 2, "payroll.group_seal": 1, "payroll.group_seal_member": 100,
		"payroll.group_task": 3, "payroll.group_attempt": 102, "payroll.group_adoption": 100,
		"payroll.settlement_candidate": 100, "payroll.sealed_result": 100, "payroll.regular_seal": 100,
		"tax.promise": 100, "contribution.deduction": 100, "payroll.balance_batch": 100,
		"tax.ledger_entry": 0, "tax.payment_use": 0,
	} {
		if n := s.primary.f.scalar("SELECT count(*) FROM " + table); n != want {
			t.Fatal("百人正式账或原号数量不符", table, n, want)
		}
	}
	if s.primary.f.scalar("SELECT count(*) FROM payroll.group_comparison WHERE checked=100 AND matched") != 2 {
		t.Fatal("未完成两次百人对照")
	}
	t.Log("应算 100 人 101 岗，调薪及更正各重算一人，封存与恢复仍是一百份正式工资")
}
