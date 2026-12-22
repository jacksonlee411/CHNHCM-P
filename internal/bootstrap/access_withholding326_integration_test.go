//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Keep the real M02, M11 and X03 directories. Neither the registration
// number nor the internal key is a business name for a withholding scope.
func TestWithholdingDirectory326(t *testing.T) {
	const day = "2025-07-01"
	const code, name, number = "NET321", "合成法律实体 NET321", "REG326PRIVATE"
	x := jointPayrollNamed(t, "扣缴目录验证")
	db, entity := x.f, x.sample.entity
	q := newQueryManager(db, db.instance)
	m := q.managementFixture
	principal := a.Definition{TargetKind: "tax_principal", TargetID: entity, StatutoryAt: day}
	firstIssue(m, q.account, firstRole(principal, "tax.setup.read", "taxSetup", ""), nil)
	firstIssue(m, q.account, firstRole(principal, "tax.setup", "", "taxSetup"), nil)
	purpose := x.b.call("GET", "/api/v1/legal-entities/"+entity+"/purposes", nil, "", 200)["version"].(string)
	origin, err := url.Parse(db.server.URL)
	must(t, err)
	creds := f.Credentials{Token: q.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: q.clerk.csrf, Write: true}
	store := db.runtime.Payroll.(*paydb.Store)
	var reg tax.Source
	must(t, pgx.BeginFunc(db.ctx, db.runtime.Pool, func(tx pgx.Tx) error {
		g, e := store.Guard(db.ctx, tx, creds)
		if e != nil {
			return e
		}
		ctx := dbtx.With(g.Bind(db.ctx), tx)
		svc, e := store.RegularTax(ctx, g)
		if e != nil {
			return e
		}
		reg, e = svc.(*taxdb.Operator).Change(ctx, "registration", f.NewID(), tax.SourceCommand{Action: "create", SourceValue: tax.SourceValue{
			Authority: entity, Period: f.Period{From: day, Until: "2026-01-01"}, PurposeVersion: purpose, Registration: &tax.Registration{Region: "SH", Number: number},
		}})
		if e != nil {
			return e
		}
		return g.RecordSessionActivity(ctx)
	}))
	candidates := func(at, search string) a.ScopePage {
		t.Helper()
		body := m.root.call("POST", "/api/v1/access/scope-candidates", a.ScopeSearch{Dimension: "tax_withholding", StatutoryAt: a.OptionalText(at), Search: search, Page: 1}, "", 200)
		raw, e := json.Marshal(body)
		must(t, e)
		var page a.ScopePage
		must(t, json.Unmarshal(raw, &page))
		return page
	}
	page := candidates(day, code)
	if !f.ValidID(reg.Scope) || reg.Scope == entity || len(page.Rows) != 1 || page.Rows[0].ID != reg.Scope || page.Rows[0].Code != code || page.Rows[0].Name != name {
		t.Fatal("扣缴范围必须以原标识关联同日主体的编码和名称", page)
	}
	if candidates(day, number).Total != 0 || candidates(day, reg.Scope).Total != 0 || candidates("2025-06-30", "").Total != 0 || candidates("2026-01-01", "").Total != 0 {
		t.Fatal("登记号、内部标识或非生效日被用于候选")
	}
	// The Go port must also withhold any page assembled before an error.
	service, root := m.runtime.Management, resultCredentials(t, m.root)
	people := func() (a.QueryCandidates, error) {
		return service.QueryTargets(m.ctx, root, "", "person-scope", "", "", "扣缴目录验证", 1)
	}
	targets, err := people()
	must(t, err)
	if targets.Total != 1 || len(targets.Rows) != 1 || targets.Rows[0].ID != x.sample.person {
		t.Fatal("人员查阅候选原值不符", targets)
	}
	m.exec("ALTER TABLE access.session ADD CONSTRAINT test_candidate_finish CHECK(false) NOT VALID")
	targets, err = people()
	if err == nil || !strings.Contains(err.Error(), "test_candidate_finish") || !reflect.DeepEqual(targets, a.QueryCandidates{}) {
		t.Error("人员候选终检失败仍返回资料", err)
	}
	failed, err := service.ScopeCandidates(m.ctx, root, a.ScopeSearch{Dimension: "tax_withholding", StatutoryAt: day, Search: code, Page: 1})
	if err == nil || !strings.Contains(err.Error(), "test_candidate_finish") || !reflect.DeepEqual(failed, a.ScopePage{}) {
		t.Error("范围候选终检失败仍返回资料", err)
	}
	m.exec("ALTER TABLE access.session DROP CONSTRAINT test_candidate_finish")
	invalid, err := service.ScopeCandidates(m.ctx, root, a.ScopeSearch{Dimension: "tax_withholding", StatutoryAt: day, All: true, Page: 1})
	checkNoResult(t, invalid, err, nil)
	// Keep the July directory open while another transaction reads August.
	// Check the exact lock used by registration maintenance before and after
	// the first reader commits. No timing assumption or sleep is needed.
	read := func(tx pgx.Tx, from, until string) error {
		if _, e := tx.Exec(db.ctx, "SET LOCAL lock_timeout = '1s'"); e != nil {
			return e
		}
		rows, e := db.runtime.Management.(*accessdb.Store).StatutoryTargets(dbtx.With(db.ctx, tx), "tax_withholding", []string{reg.Scope}, f.Period{From: from, Until: until})
		if e == nil && (len(rows) != 1 || rows[0].ID != reg.Scope || rows[0].Code != code) {
			t.Fatal("读取扣缴登记不一致", rows)
		}
		return e
	}
	tryWrite := func(want bool) {
		t.Helper()
		must(t, pgx.BeginFunc(db.ctx, db.runtime.Pool, func(tx pgx.Tx) error {
			var got bool
			e := tx.QueryRow(db.ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", "tax/source/"+db.instance+"/"+entity).Scan(&got)
			if e == nil && got != want {
				t.Fatalf("扣缴登记维护锁 got=%v want=%v", got, want)
			}
			return e
		}))
	}
	must(t, pgx.BeginFunc(db.ctx, db.runtime.Pool, func(tx pgx.Tx) error {
		if e := read(tx, day, "2025-07-02"); e != nil {
			return e
		}
		if e := pgx.BeginFunc(db.ctx, db.runtime.Pool, func(other pgx.Tx) error { return read(other, "2025-08-01", "2025-08-02") }); e != nil {
			return e
		}
		tryWrite(false)
		return nil
	}))
	tryWrite(true)
	d := a.Definition{TargetKind: "tax_withholding", TargetID: reg.Scope, StatutoryAt: day, StatutoryPersonID: a.OptionalText(x.sample.person)}
	grant := firstIssue(m, q.account, firstRole(d, "tax.read", "taxBasis", ""), nil)
	preview := previewCoverage326(t, m, q.account, grant, false, "扣缴范围", code+" "+name, "指定人员", day)
	if strings.Contains(preview, number) || strings.Contains(preview, reg.Scope) || strings.Contains(preview, entity) {
		t.Fatal("预览不应出现登记号或内部范围标识")
	}
	view := viewMgmt(t, m.root, "grants?subject="+q.account+"&panel=grants&record="+grant)
	for _, g := range view.Grants {
		if g.ID != grant {
			continue
		}
		for _, target := range view.Targets {
			if target.Kind == d.TargetKind && target.ID == g.Scope && target.Code == code && target.Name == name {
				return
			}
		}
	}
	t.Fatal("查阅授予时未按原范围版本返回扣缴主体名称")
}
