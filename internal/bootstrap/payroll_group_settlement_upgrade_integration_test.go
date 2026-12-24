//go:build integration

package bootstrap_test

import (
	"context"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollGroupSettlementUpgrade117(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	prior := hireMigrationSet(t, func(v string) bool { return v <= "00113" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	instance, password := f.NewID(), f.NewID()
	must(t, bootstrap.Initialize(ctx, pool, bootstrap.InitInput{Instance: instance, EnterpriseCode: "OLD", EnterpriseName: "旧企业", Start: "2020-01-01", Login: "admin", Password: password}))
	_, err := bootstrap.RecoverManagement(ctx, pool, instance, a.RecoveryCommand{Instance: instance, Request: f.NewID(), Operation: "bootstrap", Login: "security117", Password: password, Operator: "迁移验证", Reason: "旧库安全管理原件"})
	must(t, err)
	var enterprise string
	must(t, pool.QueryRow(ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", instance).Scan(&enterprise))
	value := func(name string) a.ScopeValue {
		return a.ScopeValue{ID: f.NewID(), Code: name, Name: name, Revision: f.NewID()}
	}
	choice := a.PayrollChoice{Payer: value("原责任主体"), Definition: value("原工资定义"), Group: value("原具名组")}
	// The directory returns synthetic master data. Storage, publication, grants,
	// receipts, the release ledger and the upgrader are real in this database.
	store := accessdb.Store{Instance: instance, Pool: pool,
		EnterpriseID: func(context.Context) (string, error) { return enterprise, nil },
		Targets: func(context.Context, []string) ([]a.Target, error) {
			return []a.Target{{Kind: "enterprise", ID: enterprise, Name: "旧企业"}}, nil
		},
		PayrollDirectory: func(context.Context, string, string, bool) ([]a.PayrollChoice, error) {
			return []a.PayrollChoice{choice}, nil
		},
	}
	login := func(name string) a.Credentials {
		t.Helper()
		v, err := store.Login(ctx, a.LoginInput{Login: name, Password: password}, f.NewID())
		must(t, err)
		return a.Credentials{Token: v.Token, CSRF: v.Principal.CSRF, Write: true}
	}
	restoreSessionSchema := prepareLegacyGrantDriver(t, pool)
	admin := login("security117")
	save := func(c a.ManagementCommand) a.ManagementResult {
		t.Helper()
		c.Instance, c.Request = instance, f.NewID()
		v, err := store.Manage(ctx, admin, c)
		must(t, err)
		return v
	}
	clerk := save(a.ManagementCommand{Operation: "account.create", Login: "clerk117", Password: password, Owner: instance, Display: "原经办人"})
	scope := &a.PayrollScope{Payer: choice.Payer, Definition: choice.Definition, Groups: []a.ScopeValue{choice.Group}}
	var grants []a.ManagementResult
	for _, def := range []struct {
		action, kind, id string
		selected         *a.PayrollScope
	}{{"payroll.read", "payroll_attribution", instance, scope}, {"payroll.seal", "enterprise", enterprise, nil}} {
		role := save(a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: def.action, EffectiveOn: "1900-01-01", Actions: []string{def.action}},
			NewScope:  &a.Definition{Kind: "scope", Name: def.kind, TargetKind: def.kind, TargetID: def.id},
			NewFields: &a.Definition{Kind: "fields", Name: "金额", Read: []string{"amount"}},
		})
		grants = append(grants, save(a.ManagementCommand{Operation: "grant.issue", Subject: clerk.Target, Source: "duty", Role: role.Target, ConfigID: role.Target, Attribution: def.selected}))
	}
	actor := login("clerk117")
	fact := &a.PayrollAttribution{Payer: choice.Payer.ID, Definition: choice.Definition.ID, Group: choice.Group.ID}
	verifyOriginals := func() []string {
		t.Helper()
		for _, original := range grants {
			receipt, err := store.ManagementResult(ctx, admin, original.Request)
			must(t, err)
			if receipt != original {
				t.Fatalf("原授予回执改变 %+v %+v", original, receipt)
			}
		}
		tx, err := pool.Begin(ctx)
		must(t, err)
		defer tx.Rollback(ctx)
		g, err := store.Guard(ctx, tx, actor)
		must(t, err)
		for _, want := range []struct {
			action string
			fact   *a.PayrollAttribution
			ok     bool
		}{
			{"payroll.read", fact, true}, {"payroll.read", nil, false}, {"payroll.seal", nil, true}, {"payroll.publish", fact, false},
		} {
			d, err := g.Decide(ctx, a.Intent{Kind: "payroll-target", EnterpriseID: enterprise, Action: want.action, Attribution: want.fact})
			must(t, err)
			if d.Allowed != want.ok || slices.Contains(d.ReadFields, "amount") != want.ok {
				t.Fatalf("原授权 %s %+v：%+v", want.action, want.fact, d)
			}
		}
		var originalRows []string
		for _, table := range []string{"grant_assignment", "grant_revision", "policy_version", "management_receipt", "attribution_selection", "attribution_group"} {
			var rows string
			must(t, tx.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r))::text FROM access."+table+" r WHERE instance_id=$1", instance).Scan(&rows))
			originalRows = append(originalRows, rows)
		}
		return originalRows
	}
	validate := func(upgraded bool) {
		t.Helper()
		for _, action := range []string{"payroll.seal", "payroll.publish"} {
			var valid, wrongInstance, emptyRead, writes, unrelated bool
			must(t, pool.QueryRow(ctx, `SELECT access.valid_permission($1,'payroll_attribution',$1,$2,ARRAY['amount'],'{}'),
			 access.valid_permission($1,'payroll_attribution',$3,$2,ARRAY['amount'],'{}'),
			 access.valid_permission($1,'payroll_attribution',$1,$2,'{}','{}'),
			 access.valid_permission($1,'payroll_attribution',$1,$2,ARRAY['amount'],ARRAY['amount']),
			 access.valid_permission($1,'payroll_attribution',$1,'tax.assess',ARRAY['amount'],'{}')`, instance, action, f.NewID()).Scan(&valid, &wrongInstance, &emptyRead, &writes, &unrelated))
			if valid != upgraded || wrongInstance || emptyRead || writes || unrelated {
				t.Fatalf("%s 迁移后=%t 权限配置 %t %t %t %t %t", action, upgraded, valid, wrongInstance, emptyRead, writes, unrelated)
			}
		}
	}
	validate(false)
	before := verifyOriginals()
	restoreSessionSchema()
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	validate(true)
	after := verifyOriginals()
	if !slices.Equal(before, after) {
		t.Fatal("升级改变原授予、配置、修订、回执或选组")
	}
	t.Logf("00113→00114 原授予 %s / %s，原提交 %s / %s，六表逐行一致", grants[0].Target, grants[1].Target, grants[0].Request, grants[1].Request)
}
