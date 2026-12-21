package application

import (
	"context"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type contextStore struct {
	Store
	unit Unit
}

func (s contextStore) Within(_ context.Context, _ access.Credentials, fn func(Unit) error) error {
	return fn(s.unit)
}

type contextUnit struct {
	Unit
	guard access.Guard
}

func (u contextUnit) Access() access.Guard                 { return u.guard }
func (contextUnit) Now(context.Context) (time.Time, error) { return time.Now(), nil }
func (contextUnit) Enterprise(context.Context, bool) (org.Enterprise, error) {
	return org.Enterprise{ID: foundation.NewID()}, nil
}

type contextRights struct {
	access.Guard
	create, enterprise, usedEnterprise bool
}

func (r *contextRights) Decide(_ context.Context, in access.Intent) (access.Decision, error) {
	switch {
	case in.Action == "bu.read" && in.Kind == "context":
		return access.Decision{Allowed: true, ReadFields: []string{"code"}}, nil
	case in.Action == "bu.read" && in.Kind == "capability":
		r.usedEnterprise = true
		return access.Decision{Allowed: r.enterprise}, nil
	case in.Action == "bu.create":
		return access.Decision{Allowed: r.create}, nil
	default:
		return access.Decision{}, nil
	}
}

func TestBUContextUsesEnterpriseReadOnlyForCreation(t *testing.T) {
	for _, tc := range []struct{ create, enterprise bool }{{false, true}, {true, false}, {true, true}} {
		r := &contextRights{create: tc.create, enterprise: tc.enterprise}
		s := Service{Store: contextStore{unit: contextUnit{guard: r}}}
		got, err := s.Context(t.Context(), access.Credentials{})
		if err != nil || r.usedEnterprise != tc.create || got.Capabilities.Create != (tc.create && tc.enterprise) || len(got.Capabilities.ReadFields) != 1 {
			t.Fatalf("rights=%+v, context=%+v, err=%v", r, got, err)
		}
	}
}
