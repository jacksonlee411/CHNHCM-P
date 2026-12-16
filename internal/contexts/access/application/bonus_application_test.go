package application

import (
	"slices"
	"strings"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestBonusApplicationCatalogAndPublication(t *testing.T) {
	want := []string{"bonus.application.read", "bonus.application.draft", "bonus.application.withdraw", "bonus.application.accept"}
	var keys []string
	for _, item := range ManagementCatalog() {
		if !strings.HasPrefix(item.Key, "bonus.application.") {
			continue
		}
		if item.Name == "" || item.Menu != "薪酬管理 → 调薪与奖金周期" || item.API != "BonusApplicationAccess" {
			t.Fatal(item)
		}
		keys = append(keys, item.Key)
	}
	if !slices.Equal(keys, want) {
		t.Fatal(keys)
	}
	enterprise := foundation.NewID()
	for _, action := range want {
		for _, tc := range []struct {
			kind, id, actions, read, write string
			ok                             bool
		}{
			{"enterprise", enterprise, action, "amount", "", true},
			{"enterprise", "", action, "amount", "", false},
			{"bu", enterprise, action, "amount", "", false},
			{"enterprise", enterprise, action, "", "", false},
			{"enterprise", enterprise, action, "amount name", "", false},
			{"enterprise", enterprise, action, "amount", "amount", false},
			{"enterprise", enterprise, action + " bonus.grant", "amount", "", false},
			{"enterprise", enterprise, "bonus.read " + action, "amount", "", false},
			{"enterprise", enterprise, action + " bonus.application.accept", "amount", "", false},
		} {
			got := ValidPublication(access.Definition{Actions: strings.Fields(tc.actions)}, access.Definition{TargetKind: tc.kind, TargetID: tc.id}, access.Definition{Read: strings.Fields(tc.read), Write: strings.Fields(tc.write)})
			if got != tc.ok {
				t.Fatalf("publication %+v got %v", tc, got)
			}
		}
	}
}

func TestBonusApplicationCeiling(t *testing.T) {
	from := time.Date(2027, 4, 1, 10, 0, 0, 0, foundation.Shanghai)
	end := from.Add(72 * time.Hour)
	later := end.Add(time.Second)
	deadline := from.Add(120 * time.Hour)
	c := ManagementCeiling{ManagementLimit: access.ManagementLimit{Owner: foundation.NewID(), Rights: []string{"assign", "delegate"}, Until: &deadline, MaxProxyDays: 3},
		TargetKind: "enterprise", TargetID: foundation.NewID(), Actions: []string{access.BonusApplicationDraft}, Read: []string{"amount"}}
	p := PermissionTerms{Owner: c.Owner, TargetKind: c.TargetKind, TargetID: c.TargetID, Actions: c.Actions, Read: c.Read, Source: "proxy", Purpose: "bonus", From: &from, Until: &end}
	if !c.Covers(p) || !c.AllowsDelegation([]string{"assign"}, 3) {
		t.Fatal("exact ceiling refused")
	}
	for name, change := range map[string]func(*PermissionTerms){
		"owner":           func(v *PermissionTerms) { v.Owner = foundation.NewID() },
		"enterprise":      func(v *PermissionTerms) { v.TargetID = foundation.NewID() },
		"purpose":         func(v *PermissionTerms) { v.Purpose = "payroll" },
		"other duty":      func(v *PermissionTerms) { v.Actions = []string{access.BonusApplicationAccept} },
		"missing amount":  func(v *PermissionTerms) { v.Read = nil },
		"unknown source":  func(v *PermissionTerms) { v.Source = "legacy" },
		"unbounded proxy": func(v *PermissionTerms) { v.Until = nil },
		"unbounded duty":  func(v *PermissionTerms) { v.Source = "duty"; v.Until = nil },
		"over 72 hours":   func(v *PermissionTerms) { v.Until = &later },
		"empty interval":  func(v *PermissionTerms) { v.Until = &from },
	} {
		bad := p
		change(&bad)
		if c.Covers(bad) {
			t.Errorf("covered %s", name)
		}
	}
	if c.AllowsDelegation([]string{"role"}, 2) || c.AllowsDelegation([]string{"assign"}, 0) || c.AllowsDelegation([]string{"assign"}, 4) {
		t.Fatal("delegation widened")
	}
	earlier := end.Add(-time.Second)
	c.Until = &earlier
	if c.Covers(p) {
		t.Fatal("exceeded mandate expiry")
	}
}
