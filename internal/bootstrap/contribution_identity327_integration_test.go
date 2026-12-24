//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Observe only cross-revision comparisons. Optional fault injection omits a
// single original from the provider read without changing retained records.
type identityPath327 struct {
	pgx.Tx
	sql, hide string
	args      []any
	hits      int
	old, head string
	local     map[string][]pgx.TraceQueryStartData
}

func (r *identityPath327) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if r.local != nil && (strings.HasPrefix(sql, "SELECT person_version::text FROM contribution.regular_assessment") || strings.HasPrefix(sql, "SELECT EXISTS(SELECT FROM contribution.regular_assessment AS assessment")) {
		version := args[1].(string)
		if version == r.old || version == r.head {
			r.local[version] = append(r.local[version], pgx.TraceQueryStartData{SQL: sql, Args: append([]any(nil), args...)})
		}
	}
	if strings.HasPrefix(sql, "WITH RECURSIVE retained_person AS") {
		r.sql, r.args = sql, append([]any(nil), args...)
		r.hits++
		if r.hide != "" {
			sql = strings.Replace(sql, "FROM personnel.identity_payload WHERE", "FROM personnel.identity_payload WHERE version<>'"+r.hide+"' AND", 1)
		}
	}
	return r.Tx.QueryRow(ctx, sql, args...)
}

func (c *contributionCase) checkIdentityPath327(v *contributor, depth int, old string) {
	t, db := c.t, c.h.f
	t.Helper()
	cfg := db.runtime.Pool.Config().ConnConfig.Copy()
	tr := &trace326{}
	rounds := new(atomic.Int64)
	countExchanges327(cfg, rounds)
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(db.ctx, cfg)
	must(t, e)
	defer conn.Close(db.ctx)
	tx, e := conn.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	probe := &identityPath327{Tx: tx}
	ctx := dbtx.With(db.ctx, probe)
	view, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Assignment: v.main, Month: "2025-07"})
	must(t, e)
	if view.Revision != old || len(view.Items) != 5 {
		t.Fatal("五项当前原核定不符")
	}
	for _, item := range view.Items {
		if item.ReviewRequired {
			t.Fatal("仅银行或联系变动要求重核", item.Kind)
		}
	}
	t.Log("五项核定，人员覆盖版本及附加查询", depth, probe.hits)
	if depth == 1 {
		if probe.hits != 0 {
			t.Fatal("同版不应读取身份链")
		}
		return
	}
	if probe.hits != 1 {
		t.Fatal("人员版本重复读取", probe.hits)
	}
	calls, sql := tr.calls.Load(), tr.sql.Load()
	rounds.Store(0)
	var complete, same bool
	must(t, tx.QueryRow(ctx, probe.sql, probe.args...).Scan(&complete, &same))
	if !complete || !same || tr.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || rounds.Load() != 1 {
		t.Fatal("人员版核对不符", complete, same, rounds.Load())
	}
	rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+probe.sql, probe.args...)
	must(t, e)
	seen := map[string]float64{}
	planAccess326(t, rows, "source", seen)
	t.Log("身份连续性，驱动、语句、暖往返各一", depth, seen)
	if seen["source"] != float64(depth) || seen["identity_payload"] != float64(depth) || seen["document_payload"] != float64(depth) || seen["person"] != 1 {
		t.Error("仅按本段身份及每版一证取件", seen)
	}
}

// A historical adoption and a later assessment must each have a
// retained person version. Reuse a proof only for an identical pair.
func (c *contributionCase) checkRevisedAdoption327(result, old, head string, pairs int) {
	t, db := c.t, c.h.f
	t.Helper()
	cfg := db.runtime.Pool.Config().ConnConfig.Copy()
	tr := &trace326{}
	rounds := new(atomic.Int64)
	countExchanges327(cfg, rounds)
	cfg.Tracer = tr
	conn, e := pgx.ConnectConfig(db.ctx, cfg)
	must(t, e)
	defer conn.Close(db.ctx)
	tx, e := conn.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	probe := &identityPath327{Tx: tx, old: old, head: head, local: map[string][]pgx.TraceQueryStartData{}}
	ctx := dbtx.With(db.ctx, probe)
	e = c.s.CheckAdoption(ctx, result)
	if !p.IsAdoptionChanged(e) || probe.hits != pairs || old == head || len(probe.local[old]) != 2 || len(probe.local[head]) != 2 {
		t.Fatal("原采用、后继核定及身份复核数", e, len(probe.local[old]), len(probe.local[head]), probe.hits, pairs)
	}
	var prior string
	for _, assessment := range []string{old, head} {
		queries := probe.local[assessment]
		var version string
		var retained bool
		for i, q := range queries {
			calls, sql := tr.calls.Load(), tr.sql.Load()
			rounds.Store(0)
			if i == 0 {
				must(t, tx.QueryRow(ctx, q.SQL, q.Args...).Scan(&version))
			} else {
				must(t, tx.QueryRow(ctx, q.SQL, q.Args...).Scan(&retained))
				if !retained || q.Args[2] != version {
					t.Fatal("核定与人员原件不符")
				}
			}
			if tr.calls.Load() != calls+1 || tr.sql.Load() != sql+1 || rounds.Load() != 1 {
				t.Fatal("核定人员原件往返", i, rounds.Load())
			}
			rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
			must(t, e)
			seen := map[string]float64{}
			planAccess326(t, rows, "regular_assessment", seen)
			if seen["regular_assessment"] != 1 {
				t.Fatal("未按核定原件读取", seen)
			}
		}
		if prior != "" && (prior == version) != (pairs == 1) {
			t.Fatal("人员版对不符")
		}
		prior = version
	}
	t.Log("原核定和后继各两句，每句读取一行、一次调用一次暖往返，另核人员版对", pairs)
}

func TestContributionIdentity327(t *testing.T) {
	c := newContributionCase(t)
	db, b := c.h.f, c.h.b
	init := bootstrap.InitInput{Instance: db.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: db.password, PersonnelProfile: "registrar", PersonalProfileFixture: true, SensitiveProfileFixture: true, HireIdentityFixture: true, EmploymentFixture: true, FirstHireRule: &bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2024-01-01"}}
	must(t, bootstrap.Initialize(db.ctx, db.admin, init))
	c.setup(false)
	v := c.people[0]
	path := "/api/v1/persons/" + v.person
	read := func() planBody { return b.call("GET", path, nil, "", 200) }
	edit := func(in planBody) string {
		t.Helper()
		key := f.NewID()
		before := read()["sourceVersion"]
		in["submissionId"], in["expectedSourceVersion"] = key, before
		saved := b.call("POST", path+"/corrections", in, "", 200)
		replay := b.call("POST", path+"/corrections", in, "", 200)
		if saved["sourceVersion"] == before || replay["sourceVersion"] != saved["sourceVersion"] || read()["sourceVersion"] != saved["sourceVersion"] {
			t.Fatal("原号重送未命中原修订")
		}
		return key
	}
	bank := func(name string) planBody {
		return planBody{"fields": planBody{"bankName": "合成银行" + name, "accountHolder": "合成甲", "accountNumber": "000" + name, "currency": "CNY", "bankPrimary": "yes"}}
	}
	create := edit(planBody{"bankAccounts": []planBody{bank("A327")}})
	initial := read()
	prior := initial["sourceVersion"].(string)
	item := initial["bankAccounts"].([]any)[0].(planBody)
	const month = "2025-07"
	determine := func(previous string) (p.ContributionView, error) {
		in := p.DetermineRequest{Assignment: v.main, Month: month, Expected: previous, RequestID: f.NewID()}
		for _, r := range v.regs {
			in.Enrollments = append(in.Enrollments, r.Revision)
		}
		var got p.ContributionView
		e := c.tx(func(ctx context.Context) error { var e error; got, e = c.s.Determine(ctx, c.g, in); return e })
		return got, e
	}
	first, e := determine("")
	must(t, e)
	c.checkIdentityPath327(v, 1, first.Revision)
	for _, l := range c.quote(v, month).Lines {
		if l.EmployeeCents > 0 {
			c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
		}
	}
	saved := c.collect(v, month, c.quote(v, month))
	check := func() { c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, saved.Result) }) }
	check()
	replace := func(code string, body planBody) {
		t.Helper()
		body["bankAccounts"] = []planBody{{"itemId": item["itemId"], "expectedRevision": item["revision"], "remove": true}, bank(code)}
		edit(body)
		accounts := read()["bankAccounts"].([]any)
		if len(accounts) != 1 {
			t.Fatal("应仅留换户后主要账户")
		}
		next := accounts[0].(planBody)
		fields := next["fields"].(planBody)
		if item["itemId"] == next["itemId"] || item["revision"] == next["revision"] || fields["bankName"] != "合成银行"+code || fields["bankPrimary"] != "yes" || fields["accountNumber"] != "********" {
			t.Fatal("换户身份、主要账户或遮罩不符")
		}
		item = next
	}
	replace("B327", planBody{})
	check()
	if got := b.call("POST", "/api/v1/persons/submissions/"+create+"/resolve", nil, "", 200); got["sourceVersion"] != prior || got["id"] != v.person {
		t.Fatal("原号未查回原开户修订")
	}
	c.checkIdentityPath327(v, 2, first.Revision)
	replace("C327", planBody{"contacts": []planBody{{"kind": "phone", "value": "10004071"}}})
	check()
	c.checkIdentityPath327(v, 3, first.Revision)
	for i := 0; i < 12; i++ {
		b.call("POST", "/api/v1/persons", planBody{"name": "无关人员", "submissionId": f.NewID(), "primaryDocument": planBody{"kind": "passport", "number": "TEST-327-" + f.NewID()[:8]}}, "", 200)
	}
	c.checkIdentityPath327(v, 3, first.Revision)
	before := c.counts()
	_, e = determine(first.Revision)
	var fault *f.Fault
	if !errors.As(e, &fault) || fault.Code != "CONTRIBUTION_CHANGED" || before != c.counts() {
		t.Fatal("换户后重复核定义务", e)
	}
	requests := []p.AssessmentQuery{{Assignment: v.main, Month: month}, {Account: c.accounts["housing"].ID, Person: v.person, Month: month}}
	allowed := func() []p.ContributionView {
		t.Helper()
		views := make([]p.ContributionView, len(requests))
		for i, q := range requests {
			c.run(func(ctx context.Context) error {
				var e error
				views[i], e = c.s.Assessment(ctx, c.g, q)
				return e
			})
		}
		if views[0].Revision != first.Revision || len(views[0].Items) != 5 ||
			views[1].Revision != "" || views[1].Account != requests[1].Account || len(views[1].Items) != 1 || views[1].Items[0].Kind != "housing" {
			t.Fatal("完整核定或住房单户读取不符")
		}
		return views
	}
	beforeHide := allowed()
	c.g.hidden = c.accounts["housing"].ID
	for _, request := range requests {
		err := c.tx(func(ctx context.Context) error {
			got, e := c.s.Assessment(ctx, c.g, request)
			if !reflect.DeepEqual(got, p.ContributionView{}) {
				t.Fatal("撤销住房读取仍返回受限核定")
			}
			return e
		})
		var cause *f.Fault
		if !errors.As(err, &cause) || cause.Status != 404 || cause.Code != "CONTRIBUTION_UNAVAILABLE" {
			t.Fatal("撤住房权，整份和单户均须不可见", request.Account != "", err)
		}
	}
	c.run(func(ctx context.Context) error {
		account := c.accounts["social"].ID
		got, e := c.s.Assessment(ctx, c.g, p.AssessmentQuery{Account: account, Person: v.person, Month: month})
		if e != nil {
			return e
		}
		if got.Revision != "" || got.Account != account || len(got.Items) != 4 {
			t.Fatal("单账户误交付整月或缺社保项目")
		}
		for _, r := range got.Items {
			if r.Kind == "housing" || r.ReviewRequired {
				t.Fatal("单账户返回住房或误失效")
			}
		}
		return nil
	})
	c.g.hidden = ""
	if !reflect.DeepEqual(beforeHide, allowed()) || before != c.counts() {
		t.Fatal("恢复住房权后同参原件不一致或新增事实")
	}
	t.Log("整份和住房单户撤权均404且不返回内容，恢复后原值可读，社保四项未变")
	check()
	t.Log("真实换户，原号、连续换户及电话、重核拒绝与权限通过")
	// Separate current adoption: no policy revision can explain this change.
	other := c.people[1]
	initialOther := c.determine(other, month, "")
	other.original[month] = c.quote(other, month)
	for _, l := range other.original[month].Lines {
		if l.EmployeeCents > 0 {
			c.evidence(other, month, l.Kind, l.EmployeeCents, p.Source{})
		}
	}
	independent := c.collect(other, month, c.quote(other, month))
	if independent.Quote.Obligation.Revision != initialOther.Revision {
		t.Fatal("另人核定不符")
	}
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, independent.Result) })
	otherPath := "/api/v1/persons/" + other.person
	changeOther := func(in planBody) string {
		in["submissionId"], in["expectedSourceVersion"] = f.NewID(), b.call("GET", otherPath, nil, "", 200)["sourceVersion"]
		return b.call("POST", otherPath+"/corrections", in, "", 200)["sourceVersion"].(string)
	}
	c.setup(true)
	revisedOther := c.determine(other, month, initialOther.Revision)
	// August is still at its first assessment. No policy or
	// assessment replacement can account for a changed adoption here.
	const aug = "2025-08"
	current := c.determine(other, aug, "")
	other.original[aug] = c.quote(other, aug)
	for _, l := range other.original[aug].Lines {
		if l.EmployeeCents > 0 {
			c.evidence(other, aug, l.Kind, l.EmployeeCents, p.Source{})
		}
	}
	august := c.collect(other, aug, c.quote(other, aug))
	if august.Quote.Obligation.Revision != current.Revision {
		t.Fatal("八月未采用原核定")
	}
	c.run(func(ctx context.Context) error { return c.s.CheckAdoption(ctx, august.Result) })
	version := changeOther(planBody{"name": "更名原件核验"})
	c.changed135(august.Result)
	c.changed135(independent.Result)
	c.checkRevisedAdoption327(independent.Result, initialOther.Revision, revisedOther.Revision, 1)
	for _, late := range []error{f.Fail(409, "UNVERIFIED", "受控读故障"), f.Fail(404, "STATUTORY_PERSON", "普通保留期届满")} {
		s := *c.s
		reader := &changedPerson135{StatutoryIdentities: s.People, version: version, final: late}
		s.People = reader
		e := c.tx(func(ctx context.Context) error {
			original, changed, e := s.CheckTaxAdoption(ctx, august.Result)
			if changed || !reflect.DeepEqual(original, p.AllocationResult{}) {
				t.Fatal("核验迟错仍返回金额或已变")
			}
			return e
		})
		if reader.seen != 3 || e == nil || p.IsAdoptionChanged(e) {
			t.Fatal("终检故障被身份改变掩盖", reader.seen, e)
		}
	}
	changeOther(planBody{"name": "参缴合成P2"})
	c.changed135(august.Result)
	c.changed135(independent.Result)
	t.Log("原人员变更、改回仍判变，末次故障和保留到期待核")
	second, e := determine(first.Revision)
	must(t, e)
	if second.Revision == first.Revision {
		t.Fatal("调基未换版")
	}
	c.changed135(saved.Result)
	var hidden *identityPath327
	e = c.tx(func(ctx context.Context) error {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return e
		}
		hidden = &identityPath327{Tx: tx, hide: prior}
		return c.s.CheckAdoption(dbtx.With(ctx, hidden), saved.Result)
	})
	if hidden == nil || hidden.hits != 1 || e == nil || p.IsAdoptionChanged(e) || !errors.As(e, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" {
		t.Fatal("后继掩盖人员原件缺失", e)
	}
	c.changed135(saved.Result)
	t.Log("调基后原件完整已失效，原人员资料缺件转待核")
	replace("C328", planBody{})
	c.checkRevisedAdoption327(saved.Result, first.Revision, second.Revision, 2)
	// A confirmed identity change and its reversal must remain visible
	// even when they coincide with an account change.
	head := read()
	// A document correction and correction back to its original number
	// have different document revisions throughout.
	for _, number := range []string{"TEST-SH321-P3", "TEST-SH321-P1"} {
		edit(planBody{"primaryDocument": planBody{"kind": "passport", "number": number}})
		c.run(func(ctx context.Context) error {
			who, e := c.s.People.StatutoryPerson(ctx, v.person)
			if e != nil {
				return e
			}
			same, e := c.s.People.SameStatutoryIdentity(ctx, v.person, head["sourceVersion"].(string), who.SourceVersion)
			if same {
				t.Fatal("遗漏证件修订")
			}
			return e
		})
	}
	head = read()
	replace("D327", planBody{"name": "参缴更名验证"})
	verify := func() {
		c.run(func(ctx context.Context) error {
			who, e := c.s.People.StatutoryPerson(ctx, v.person)
			if e != nil {
				return e
			}
			same, e := c.s.People.SameStatutoryIdentity(ctx, v.person, head["sourceVersion"].(string), who.SourceVersion)
			if same {
				t.Fatal("漏核更名或中途更名")
			}
			return e
		})
	}
	verify()
	edit(planBody{"name": head["name"]})
	verify()
	c.run(func(ctx context.Context) error {
		got, e := c.s.Adoption(ctx, saved.Result)
		if e == nil && !reflect.DeepEqual(got, saved) {
			t.Fatal("原采用被覆盖")
		}
		return e
	})
}
