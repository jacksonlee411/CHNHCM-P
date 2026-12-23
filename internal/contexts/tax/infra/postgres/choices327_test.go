package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type principalGuard327 struct {
	a.Guard
	instance        string
	grants          []a.Grant
	calls           int
	failure, onList error
	facts           []a.StatutoryFact
}

func (g *principalGuard327) Principal() a.Principal { return a.Principal{InstanceID: g.instance} }
func (g *principalGuard327) UseError() error        { return g.failure }
func (g *principalGuard327) ValidateUse() error     { return g.failure }
func (g *principalGuard327) Grants() []a.Grant {
	g.calls++
	g.failure = g.onList
	return g.grants
}
func (g *principalGuard327) Decide(_ context.Context, in a.Intent) (a.Decision, error) {
	if in.Statutory != nil {
		g.facts = append(g.facts, *in.Statutory)
	}
	return a.Decision{Allowed: in.Action == "tax.setup.read", ReadFields: []string{"taxSetup"}}, nil
}

func TestPrincipalChoices327(t *testing.T) {
	key := f.NewID
	owner, other, version := key(), key(), key()
	valid := a.Grant{Action: "tax.setup.read", ScopeKind: "tax_principal", ScopeID: key(), StatutoryTargetID: owner, ReadFields: []string{"taxSetup"}}
	wrong := valid
	wrong.StatutoryTargetID = other
	wrong.ScopeKind = "contribution_principal"
	emptyVersion, incomplete, personal := valid, valid, valid
	emptyVersion.ScopeID = ""
	incomplete.ReadFields = nil
	personal.StatutoryPersonID = key()
	expired := f.Fail(403, "ACCESS_DENIED", "内部原因")
	for _, tc := range []struct {
		mode                   string
		lookups, names, status int
	}{
		{"原用途", 1, 1, 0}, {"清单全无效", 0, 0, 0}, {"清单失权", 0, 0, 403}, {"未登录", 0, 0, 401}, {"守卫故障", 0, 0, 503},
		{"等锁失权", 1, 0, 403}, {"返回前失权", 1, 1, 403}, {"越界", 1, 1, 503}, {"缺行", 1, 1, 503}, {"重复", 2, 1, 503},
		{"异类", 1, 1, 503}, {"空码", 1, 1, 503}, {"空名", 1, 1, 503},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			g := &principalGuard327{instance: key(), grants: []a.Grant{wrong, emptyVersion, incomplete, personal}}
			if tc.mode != "清单全无效" {
				g.grants = append(g.grants, valid, valid)
			}
			switch tc.mode {
			case "清单失权":
				g.onList = expired
			case "守卫故障":
				g.onList = errors.New("内部故障")
			case "未登录":
				g.onList = f.Fail(401, "AUTH_REQUIRED", "内部原因")
			case "重复":
				another := valid
				another.StatutoryTargetID = other
				g.grants = append(g.grants, another)
			}
			var locked []string
			names := 0
			op := &Operator{guard: g, enterprise: key(), RegularStore: &RegularStore{Store: &Store{Instance: g.instance}}}
			op.directory.Principal = func(_ context.Context, guard a.Guard, id string, q org.PurposeCheck) ([]org.LegalAdoption, error) {
				if guard != g || q.Role != "withholding" || id != owner && tc.mode != "重复" {
					t.Fatal("非本次许可的用途", id)
				}
				locked = append(locked, id)
				if tc.mode == "等锁失权" {
					g.failure = expired
				}
				return []org.LegalAdoption{{Period: q.Period, EntityVersion: key(), EntityRevision: key(), PurposeVersion: version, Declaration: key()}}, nil
			}
			op.directory.Principals = func(_ context.Context, kind string, ids []string, _ f.Period) ([]a.Target, error) {
				names++
				if kind != "tax_principal" || len(ids) == 0 || !slices.IsSorted(ids) || !slices.Equal(ids, locked) || len(g.facts) != 3*len(ids) {
					t.Fatal("先取名称、缺少许可或越界", ids, locked, g.facts)
				}
				for _, fact := range g.facts {
					if fact.SourceVersion != version || !slices.Contains(ids, fact.ScopeID) || fact.PersonID != "" {
						t.Fatal("冒用主体或用途", fact)
					}
				}
				v := a.Target{ID: owner, Kind: kind, Code: "T1", Name: "合成主体"}
				switch tc.mode {
				case "返回前失权":
					g.failure = expired
				case "越界":
					v.ID = other
				case "缺行":
					return nil, nil
				case "重复":
					return []a.Target{v, v}, nil
				case "异类":
					v.Kind = "contribution_principal"
				case "空码":
					v.Code = " "
				case "空名":
					v.Name = ""
				}
				return []a.Target{v}, nil
			}
			result, err := op.Choices(t.Context(), p.Browse{Page: 1, BusinessAt: "2025-07-01", Purpose: "principal"})
			if g.calls != 1 || len(locked) != tc.lookups || names != tc.names {
				t.Fatal("授权、用途或目录次数不符", g.calls, locked, names)
			}
			if tc.status == 0 {
				if err != nil || len(result.Items) != tc.names || len(result.Items) > 0 && (result.Items[0].ID != owner || result.Items[0].Capabilities["create"].Allowed) {
					t.Fatal("候选", err, result)
				}
				return
			}
			var v *f.Fault
			if !errors.As(err, &v) || v.Status != tc.status || len(result.Items) != 0 || v.Message == expired.Message {
				t.Fatal("错误或结果不符", err, result)
			}
		})
	}
}
