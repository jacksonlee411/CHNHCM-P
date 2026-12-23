//go:build integration

package bootstrap_test

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestRegularPayrollOpeningScope(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "期初凭证")
	x.permitPayroll()
	const from = "2027-04-01"
	const month = "2027-04"
	g1, g2, sideGroup := x.payGroup("ORIG", "CALENDAR", 10), x.payGroup("NOW", "CALENDAR", 10), x.payGroup("SIDE", "CALENDAR", 10)
	member := x.membership(g1, from, "期初原组", "")
	side := x.secondPost(from)
	sideMember := side.membership(sideGroup, from, "无金额兼岗", "")
	db := x.f
	ctx := db.ctx
	m := x.newPeriodClerk()
	for _, kind := range []string{"employment", "basepay.history"} {
		m.grant(m.role(kind, "enterprise", m.enterprise), side.id, "duty", nil)
	}
	origin, e := url.Parse(db.server.URL)
	must(t, e)
	user := f.Credentials{Token: m.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: m.clerk.csrf, Write: true}
	store := db.runtime.Payroll.(*paydb.Store)
	const read = "payroll.accumulator.read"
	const correct = "payroll.accumulator.correct"
	roles := map[string]string{}
	grants := map[string]string{}
	issue := func(group planBody, action string) {
		t.Helper()
		if roles[action] == "" {
			roles[action] = m.payrollRole("期初 "+action, action)
		}
		role := roles[action]
		scope := &a.PayrollScope{Payer: a.ScopeValue{ID: group["employerId"].(string)}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
		grants[group["id"].(string)+action] = m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role, ConfigID: role, Source: "duty", Attribution: scope}, 200)["target"].(string)
	}
	revoke := func(group planBody, action string) { m.revoke(grants[group["id"].(string)+action]) }
	for _, action := range []string{"payroll.read", read, "payroll.accumulator.configure", "payroll.accumulator.opening", correct} {
		for _, group := range []planBody{g1, g2, sideGroup} {
			issue(group, action)
		}
	}
	id := f.NewID
	definition, e := store.DefineBalance(ctx, user, id(), p.BalanceDefinitionCommand{Action: "create", BalanceValue: p.BalanceValue{Period: f.Period{From: "1900-01-01"}, Code: "gross", Name: "期初毛薪", Dimension: "person", Currency: "CNY", Stage: "gross", Members: []p.BalanceMember{{Member: "GROSS", Sign: 1}}}})
	must(t, e)
	cmd := p.OpeningBalanceCommand{Action: "opening", Person: x.sample.person, Payer: x.sample.entity, Month: month, Source: id(), Lines: []p.OpeningBalanceLine{{Revision: definition.Revision, SourceLine: "gross-04", Member: "GROSS", Amount: 800000}}}
	key := id()
	original, e := store.OpenBalance(ctx, user, key, cmd)
	must(t, e)
	checkPassiveOriginal327(m.clerk, "/api/v1/payroll/balance-definitions/"+definition.ID+"?revision="+definition.Revision)
	checkPassiveOriginal327(m.clerk, "/api/v1/payroll/opening-balances/"+original.ID)
	m.clerk.call("POST", "/api/v1/payroll/opening-balances?passive=true", cmd, id(), 400)
	if db.scalar("SELECT count(*) FROM payroll.balance_attribution WHERE batch_id=$1", original.ID) != 2 {
		t.Fatal("no-line assignment missing")
	}
	x.membership(g2, from, "追溯更正归属", member["revision"].(string))
	correction := cmd
	correction.Lines = []p.OpeningBalanceLine{cmd.Lines[0]}
	correction.Lines[0].Amount++
	correction.Source, correction.Action, correction.Previous = id(), "correct", original.ID
	changeKey := id()
	q := p.BalanceQuery{Person: cmd.Person, Payer: cmd.Payer, From: month, To: month, Code: "gross"}
	denied := func(err error) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 404 && fault.Status != 403 {
			t.Fatal("access failure expected", err)
		}
	}
	checkHidden := func() {
		t.Helper()
		_, err := store.OpeningBalance(ctx, user, original.ID, false)
		denied(err)
		_, err = store.OpeningBalances(ctx, user, cmd.Person, cmd.Payer, month, true, 1)
		denied(err)
		_, err = store.RegularReceipt(ctx, user, key)
		denied(err)
		_, err = store.OpenBalance(ctx, user, key, cmd)
		denied(err)
		_, err = store.OpenBalance(ctx, user, changeKey, correction)
		denied(err)
		v, err := store.PayrollBalance(ctx, user, q)
		denied(err)
		if v.Sequence != 0 || len(v.Lines) != 0 || len(v.Totals) != 0 {
			t.Fatal("partial disclosure")
		}
	}
	for _, g := range []planBody{g1, g2, sideGroup} {
		revoke(g, read)
		checkHidden()
		issue(g, read)
	}
	revoke(g1, correct)
	v, e := store.OpeningBalance(ctx, user, original.ID, false)
	must(t, e)
	if v.Capabilities["correct"].Allowed || v.Lines[0].Amount != 800000 {
		t.Fatal("wrong read-only capability")
	}
	_, e = store.OpenBalance(ctx, user, changeKey, correction)
	denied(e)
	issue(g1, correct)
	saved, e := store.OpenBalance(ctx, user, changeKey, correction)
	must(t, e)
	receipt, e := store.RegularReceipt(ctx, user, changeKey)
	must(t, e)
	if receipt.Original.ID != saved.ID || receipt.Month != month || receipt.Payer != cmd.Payer {
		t.Fatal("receipt")
	}
	for seq, want := range map[int64]int64{1: 800000, 2: 800001} {
		q.Sequence = seq
		v, e := store.PayrollBalance(ctx, user, q)
		must(t, e)
		if len(v.Totals) != 1 || v.Totals[0].Amount != want {
			t.Fatal("wrong sequence", seq, v.Totals)
		}
	}
	revoke(g1, correct)
	_, e = store.RegularReceipt(ctx, user, changeKey)
	denied(e)
	_, e = store.OpenBalance(ctx, user, changeKey, correction)
	denied(e)
	_, e = store.OpeningBalance(ctx, user, saved.ID, false)
	must(t, e)
	revoke(g1, "payroll.read")
	q.Sequence = 2
	checkHidden()
	_, e = store.OpeningBalance(ctx, user, saved.ID, false)
	denied(e)
	if db.scalar("SELECT count(*) FROM payroll.balance_batch") != 2 {
		t.Fatal("duplicate batch")
	}
	t.Log("opening", original.ID, key, "correction", saved.ID, changeKey, "groups", g1["id"], g2["id"], sideGroup["id"])

	// Both employment records have the same employer. The side post now
	// belongs wholly to a different payroll payer, with its own opening.
	h := &legal206{x.t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	other := h.create("OTHER-138", "CN", "legal_person")["id"].(string)
	x.declare226(other, "payroll")
	g3 := x.b.call("POST", payrollAPI+"/groups", planBody{"from": "2026-11-01", "code": "OTHER-138", "name": "另一付款方", "employerId": other, "basis": "CALENDAR", "payDay": 15}, id(), 200)
	side.membership(g3, from, "独立付款方", sideMember["revision"].(string))
	for _, act := range []string{"payroll.read", read, "payroll.accumulator.opening"} {
		issue(g3, act)
	}
	cmd.Payer, cmd.Source = other, id()
	cmd.Lines[0].Amount = 200000
	second, e := store.OpenBalance(ctx, user, id(), cmd)
	must(t, e)
	if db.scalar("SELECT count(*) FROM payroll.balance_attribution WHERE batch_id=$1", second.ID) != 1 || db.scalar("SELECT count(*) FROM payroll.balance_attribution WHERE batch_id=$1 AND assignment_id=$2 AND payer_id=$3", second.ID, side.id, other) != 1 {
		t.Fatal("wrong payer or assignment")
	}
	q.Payer, q.Sequence = other, 0
	balance, e := store.PayrollBalance(ctx, user, q)
	must(t, e)
	if len(balance.Totals) != 1 || balance.Totals[0].Amount != 200000 {
		t.Fatal("second payer amount")
	}
	revoke(g3, read)
	issue(g1, "payroll.read")
	q.Payer = x.sample.entity
	balance, e = store.PayrollBalance(ctx, user, q)
	must(t, e)
	if len(balance.Totals) != 1 || balance.Totals[0].Amount != 800001 {
		t.Fatal("other payer leaked")
	}
	t.Log("separate payer", other, second.ID)
}

// Exercise the actual HTTP handler, separating the original from the
// protected command receipt and from any navigation read.
func checkPassiveOriginal327(b *browser, path string) {
	t := b.f.t
	t.Helper()
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	before := sessionTimes326(b)
	active := b.call("GET", path+sep+"passive=false", nil, "", 200)
	after := sessionTimes326(b)
	if before == after {
		t.Fatal("主动读未记活动", path)
	}
	passive := path + sep + "passive=true"
	for _, method := range []string{"GET", "HEAD"} {
		got := b.call(method, passive, nil, "", 200)
		if method == "GET" && !reflect.DeepEqual(active, got) || method == "HEAD" && len(got) != 0 || after != sessionTimes326(b) {
			t.Fatal("重读原件信息或会话变动", method, path)
		}
	}
	b.call("GET", passive+"&passive=false", nil, "", 400)
	b.call("GET", path+sep+"passive=1", nil, "", 400)
	unknown := *b
	unknown.client = &http.Client{}
	unknown.call("GET", passive, nil, "", 401)
	if after != sessionTimes326(b) {
		t.Fatal("无效请求改变会话", path)
	}
	measureOriginal327(b, path, sep)
	t.Log("主动原件、被动 GET 与 HEAD、非规范、重复、未登录通过", path)
}
