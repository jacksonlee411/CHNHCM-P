package public

import (
	"testing"
	"time"
)

func TestPersonGrantScope(t *testing.T) {
	at := time.Now()
	a := PersonAccess{At: at, Grants: []PersonGrant{
		{Action: "read", Purpose: "directory", Fields: []string{"name", "number"}, IDs: []string{"a", "b"}},
		{Action: "read", Purpose: "directory", Fields: []string{"phone"}, IDs: []string{"b"}},
		{Action: "read", Purpose: "maintenance", Fields: []string{"name", "number", "phone"}},
		{Action: "read", Purpose: "directory", Fields: []string{"name", "number", "phone"}, Expires: at},
		{Action: "read", Purpose: "directory", Fields: []string{"name", "number", "phone"}, IDs: []string{"c", "d"}},
		{Action: "read", Purpose: "directory", Fields: []string{"phone"}, IDs: []string{"d"}, Denied: true},
		{Action: "hold.read", Purpose: "preservation", Fields: []string{"evidence"}, IDs: []string{"a"}, Source: "original"},
	}}
	for _, id := range []string{"a", "b", "d"} {
		if a.Scope("read", "name", "number", "phone").Allows(id) {
			t.Fatal("spliced, expired or denied grant", id)
		}
	}
	if !a.Scope("read", "name", "number", "phone").Allows("c") || !a.Scope("read", "name", "number").Allows("b") {
		t.Fatal("complete scope denied")
	}
	if !a.EvidenceAllowed("a", "original", "hold.read", "evidence") || a.EvidenceAllowed("a", "other", "hold.read", "evidence") || a.Scope("hold.read", "evidence").Allows("a") {
		t.Fatal("source scope mismatch")
	}
}

// A short-lived phone or source grant must not shorten a normal name lookup.
func TestDirectoryRechecksOnlyConsumedFieldsAndSource(t *testing.T) {
	now := time.Now()
	name := PersonGrant{Action: "read", Purpose: "directory", Fields: []string{"name", "number"}}
	phone := PersonGrant{Action: "read", Purpose: "directory", Fields: []string{"phone"}, Expires: now.Add(time.Second)}
	source := PersonGrant{Action: "read", Purpose: "directory", Source: "v1", Fields: []string{"name"}, Expires: phone.Expires}
	for _, tc := range []struct {
		label string
		allow bool
		use   func(PersonAccess) bool
	}{
		{"identity", true, func(a PersonAccess) bool { return a.Scope("read", "name", "number").Allows("p") }},
		{"phone", false, func(a PersonAccess) bool { return a.Scope("read", "phone").Allows("p") }},
		{"source", false, func(a PersonAccess) bool { return a.EvidenceAllowed("p", "v1", "read", "name") }},
	} {
		var retained func(PersonAccess) bool
		a := PersonAccess{At: now, Grants: []PersonGrant{name, phone, source}, RetainRead: func(check func(PersonAccess) bool) { retained = check }}
		if !tc.use(a) || retained == nil {
			t.Fatal("missing read", tc.label)
		}
		if live := retained(PersonAccess{At: phone.Expires, Grants: a.Grants}); live != tc.allow {
			t.Fatal(tc.label, live)
		}
	}
}

func TestPersonReadExpiryUsesTheRequestedPerson(t *testing.T) {
	now := time.Now()
	expiry := now.Add(time.Minute)
	permanent := PersonGrant{Action: "read", Purpose: "directory", Fields: []string{"name", "number"}, IDs: []string{"a"}}
	temporary := permanent
	temporary.IDs, temporary.Expires = []string{"b"}, expiry
	for _, tc := range []struct {
		name     string
		use      func(PersonAccess) bool
		survives bool
	}{
		{"permanent detail", func(a PersonAccess) bool { return a.Allows("read", "a", "name", "number") }, true},
		{"expired detail", func(a PersonAccess) bool { return a.Allows("read", "b", "name", "number") }, false},
		{"directory entry", func(a PersonAccess) bool { return a.CanReadDirectory() }, true},
		{"whole directory", func(a PersonAccess) bool { return a.Scope("read", "name", "number").Available() }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var check func(PersonAccess) bool
			access := PersonAccess{At: now, Grants: []PersonGrant{permanent, temporary}, RetainRead: func(c func(PersonAccess) bool) { check = c }}
			if !tc.use(access) || check == nil {
				t.Fatal("live read was not retained")
			}
			if got := check(PersonAccess{At: expiry, Grants: access.Grants}); got != tc.survives {
				t.Fatalf("retained after expiry = %v", got)
			}
		})
	}
}
