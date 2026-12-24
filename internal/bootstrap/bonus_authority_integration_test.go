//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Synthetic customer organizations supply source documents, not database
// rows. The private keys exist only in memory outside the server. Each deployment
// opens an ordinary product runtime against the same instance.
type bonusOffices327 struct {
	trace bonusTrace327
	x     *payrollCase
	book  bootstrap.BonusRegister327
	keys  map[string]ed25519.PrivateKey
	path  string
}

func newOffices327(x *payrollCase, period, month string, posts ...string) *bonusOffices327 {
	t := x.t
	d := &bonusOffices327{x: x, keys: map[string]ed25519.PrivateKey{}, path: filepath.Join(t.TempDir(), "awards.json")}
	if previous := os.Getenv("CHNHCM_BONUS_AUTHORITY_FILE"); previous != "" {
		raw, e := os.ReadFile(previous)
		must(t, e)
		must(t, json.Unmarshal(raw, &d.book))
	}
	t.Setenv("CHNHCM_BONUS_AUTHORITY_FILE", d.path)
	for _, post := range posts {
		for _, role := range []string{"withholding", "contribution"} {
			pub, key, e := ed25519.GenerateKey(rand.Reader)
			must(t, e)
			office := pay.BonusOffice{Appointment: f.NewID(), Authority: x.sample.entity, Assignment: post, Region: "上海合成样本"}
			d.keys[office.Appointment] = key
			d.book.Appointments = append(d.book.Appointments, bootstrap.BonusAppointment327{Instance: x.f.instance, Person: x.sample.person, Period: period, Month: month, Role: role, Posts: []string{post}, Office: office, Issuer: f.NewID(), From: "2020-01-01T00:00:00Z", Until: "2099-01-01T00:00:00Z", PublicKey: pub})
		}
	}
	d.deploy()
	return d
}
func (d *bonusOffices327) deploy() {
	t := d.x.t
	t.Helper()
	d.book.Edition++
	body, e := json.Marshal(d.book)
	must(t, e)
	must(t, os.WriteFile(d.path, body, 0600))
	d.x.restartTracing(&d.trace)
}
func (d *bonusOffices327) statement(path string, in planBody, gross int64) pay.BonusStatementResult {
	t := d.x.t
	t.Helper()
	activity := func() (times [2]time.Time) {
		h := d.x.f
		must(t, h.admin.QueryRow(h.ctx, "SELECT max(last_seen_at),max(idle_expires_at) FROM access.session WHERE instance_id=$1 AND principal_id=$2", h.instance, d.x.b.subject).Scan(&times[0], &times[1]))
		return
	}
	before := activity()
	start := d.trace.begin()
	data := d.x.b.call("POST", path, in, f.NewID(), 200)
	if activity() != before {
		t.Fatal("核对清单延长会话")
	}
	raw, err := json.Marshal(data)
	must(t, err)
	var out pay.BonusStatementResult
	must(t, json.Unmarshal(raw, &out))
	if out.Facts.GrossCents != gross || len(out.Digest) != 64 || out.Facts.Person != d.x.sample.person || out.Facts.Instance != d.x.f.instance {
		t.Fatalf("核对清单错误，预期应计 %d，实际 %d", gross, out.Facts.GrossCents)
	}
	d.trace.check(d.x, start, len(out.Facts.After), len(out.Facts.Before) > 0)
	return out
}
func (d *bonusOffices327) issue(check pay.BonusStatementResult, version int, tax, employee, employer int64) {
	t := d.x.t
	t.Helper()
	tx, fee, pair := f.NewID(), f.NewID(), f.NewID()
	for _, role := range []string{"withholding", "contribution"} {
		v := bootstrap.BonusDecision327{Format: "CHNHCM-separate-1", Instance: d.x.f.instance, Role: role, Version: version, Statement: check.Digest, Pair: pair, Kind: "SYNTHETIC", IssuedAt: time.Now().Add(-time.Second).UTC().Format(time.RFC3339), ExpiresAt: "2098-12-31T00:00:00Z", Reference: "合成扣缴核定书 " + tx}
		if role == "withholding" {
			v.Appointment = check.Facts.Withholding.Appointment
			v.Original, v.Other, v.GrossCents, v.AmountCents = tx, fee, &check.Facts.GrossCents, &tax
		} else {
			v.Appointment = check.Facts.Contribution.Appointment
			v.Original, v.Other, v.AmountCents, v.EmployerCents = fee, tx, &employee, &employer
			v.Reference, v.EmployerReference = "个人参缴核定书 "+fee, "单位参缴核定书 "+fee
		}
		b, e := json.Marshal(v)
		must(t, e)
		d.book.Originals = append(d.book.Originals, bootstrap.BonusSigned327{Decision: v, Signature: ed25519.Sign(d.keys[v.Appointment], b)})
	}
	d.deploy()
}
func setupBonus327(t *testing.T) (*payrollCase, planBody) {
	x := newPayrollPlan(t, "YEAR", "合成独立责任原件", "180000", true)
	x.award("FIRST", "2026-11-01", "", nil)
	x.mapping(12, "")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	plan := x.b.call("GET", plans210+"/"+x.plan+"/on-date?businessAt=2027-04-01", nil, "", 200)
	component := component210(plan["record"].(planBody), "BONUS")["id"]
	x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": component, "purpose": "ONE_TIME_BONUS", "from": "2026-11-01", "frequency": "ONCE", "factor": 1, "item": "BONUS", "expectedRevision": ""}, f.NewID(), 200)

	policy := planBody{"name": "合成核定", "planId": x.plan, "componentId": component, "periodFrom": "2026-08-01", "periodThrough": "2027-07-31", "censusDate": "2027-04-02", "qualificationDate": "2027-04-01", "targetDate": "2027-04-01", "effectiveDate": "2027-09-01", "openDate": "1900-01-01", "closeDate": "9999-12-31", "capCents": 2000000, "synthetic": true}
	return x, policy
}

func TestSeparateBonus327(t *testing.T) {
	x, policy := setupBonus327(t)
	side := x.secondPost("2027-03-01")
	x.checkGrantRevisions(policy, side, nil)
}

func (d *bonusOffices327) withdrawLast(at time.Time) {
	n := len(d.book.Originals)
	for _, v := range d.book.Originals[n-2:] {
		d.book.Withdrawals = append(d.book.Withdrawals, bootstrap.BonusWithdrawal327{ID: v.Decision.Original, RevokedAt: at.UTC().Format(time.RFC3339)})
	}
	d.deploy()
}

func (x *payrollCase) changePayerEnd327(until string) {
	x.t.Helper()
	path := "/api/v1/legal-entities/" + x.sample.entity + "/purposes"
	view := x.b.call("GET", path, nil, "", 200)
	for _, raw := range view["rows"].([]any) {
		r := raw.(planBody)
		if r["role"] == "payroll" && r["kind"] == "declaration" {
			r["until"] = until
			x.b.call("POST", path, planBody{"expectedVersion": view["version"], "row": r}, f.NewID(), 200)
			return
		}
	}

	x.t.Fatal("未找到付款用途声明")
}

func TestSeparateBonusSegments327(t *testing.T) { checkBonusRecovery327(t, 3) }
func TestSeparateBonusGap327(t *testing.T)      { checkBonusRecovery327(t, 2) }
func TestSeparateBonusRecovery327(t *testing.T) {
	for _, count := range []int{1, 12} {
		t.Run(fmt.Sprintf("grants-%d", count), func(t *testing.T) { checkBonusRecovery327(t, count) })
	}
}
func checkBonusRecovery327(t *testing.T, count int) {
	x, policy := setupBonus327(t)
	h := x.f
	x.permitPayroll()
	x.group = x.payGroup("PG-BASE", "CALENDAR", 10)
	firstMember := x.membership(x.group, "2026-11-01", "首次任用通知", "")
	period := x.period("2027-09", "CALENDAR")
	var late planBody
	if count == 1 {
		late = x.payGroup("327-B", "CALENDAR", 10)
		x.memberCalendar(late, "2027-09", "", "", "")
		x.b.call("POST", x.term+"/membership", planBody{"from": "2027-09-16", "correct": true, "expectedVersion": firstMember["revision"], "shares": []planBody{{"groupId": late["id"], "percent": "100"}}}, f.NewID(), 200)
	}
	d := newOffices327(x, period, "2027-09", x.id)
	primary, line := x.grants327(policy, count)
	x.otherBonus327(policy)
	wages := x.term + "/settlement/"
	query := planBody{"periodId": period}
	in := planBody{"periodId": period, "bonusOnly": true}
	gross := int64(1800000 + (count-1)*10000)
	if count == 2 {
		d.crossFinal327(wages+"bonus-statement", query, 401)
	}
	d.trace.headCalls[0].Store(0)
	check := d.statement(wages+"bonus-statement", query, gross)
	if count == 1 || count == 3 {
		d.measureHead327(count, 0)
	}
	if len(check.Facts.After) != count {
		t.Fatalf("应有%d笔，实际 %d", count, len(check.Facts.After))
	}
	d.issue(check, 1, 20000, 3000, 2000)
	if count == 2 {
		d.crossFinal327(wages+"prepare", in, 409)
		d.issue(check, 1, 20000, 3000, 2000)
	}
	if count == 1 {
		d.rejectInvalidRegisters()
	}
	// Replace only the payroll declaration after signing. Its effective
	// period still covers the award, and the employer stays the same.
	if count == 1 {
		x.changePayerEnd327("2030-01-01")
		x.b.call("POST", wages+"prepare", in, f.NewID(), 409)
		renew := d.statement(wages+"bonus-statement", query, gross)
		if renew.Digest == check.Digest || renew.Facts.After[0].PayerUses[0].PurposeVersion == check.Facts.After[0].PayerUses[0].PurposeVersion {
			t.Fatal("付款用途已改而原件摘要未变")
		}
		// The fixture's statutory offices and payer share one legal entity.
		// Isolate the payment revision, keeping both statutory heads unchanged.
		hash := func(statement pay.BonusStatement) string {
			raw, err := json.Marshal(statement)
			must(t, err)
			return fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		if hash(renew.Facts) != renew.Digest {
			t.Fatal("按原清单复核摘要不相符")
		}
		probe := renew.Facts
		probe.After = append([]pay.BonusEarning(nil), probe.After...)
		probe.After[0].PayerUses = check.Facts.After[0].PayerUses
		if hash(probe) == renew.Digest {
			t.Fatal("仅调换付款用途仍能复用原件")
		}
		d.issue(renew, 1, 20000, 3000, 2000)
	}
	// Simulate the downstream provider failing after the tax domain accepted
	// its original. No business facts are introduced by this fault.
	h.exec("CREATE FUNCTION contribution.interrupt327() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''interrupted''; END'")
	h.exec("CREATE TRIGGER interrupt327 BEFORE INSERT ON contribution.bonus_source FOR EACH ROW EXECUTE FUNCTION contribution.interrupt327()")
	key := f.NewID()
	x.b.call("POST", wages+"prepare", in, key, 503)
	for _, table := range []string{"tax.assessment", "tax.bonus_source", "contribution.obligation", "contribution.bonus_source", "payroll.settlement_candidate", "payroll.bonus_statement", "payroll.bonus_review_scope", "payroll.settlement_receipt"} {
		if h.scalar("SELECT count(*) FROM "+table) != 0 {
			t.Fatalf("后域失败后仍写入 %s", table)
		}
	}
	h.exec("DROP TRIGGER interrupt327 ON contribution.bonus_source")
	h.exec("DROP FUNCTION contribution.interrupt327()")
	candidate := x.b.call("POST", wages+"prepare", in, key, 200)
	if count == 2 {
		for _, action := range []string{"legalentity.read", "legalpurpose.check"} {
			h.exec("CREATE TABLE public.saved_access327 AS SELECT * FROM access.subject_grant WHERE principal_id=$1 AND action=$2", x.b.subject, action)
			if h.scalar("SELECT count(*) FROM public.saved_access327") == 0 {
				t.Fatal("未找到需要撤销的权限", action)
			}
			h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action=$2", x.b.subject, action)
			x.b.call("POST", wages+"bonus-statement", query, f.NewID(), 403)
			x.b.call("POST", wages+"prepare", in, f.NewID(), 403)
			x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 404)
			h.exec("INSERT INTO access.subject_grant SELECT * FROM public.saved_access327")
			h.exec("DROP TABLE public.saved_access327")
		}
		x.changePayerEnd327("2027-09-01")
		result := settlementRow(x.b, x.term+"/settlement?periodId="+period, "candidates", candidate["id"].(string))
		if result["canConfirm"] == true || result["canCancel"] != true || result["needsRecalculation"] != true {
			t.Fatal("付款用途失效后原件状态", result["canConfirm"], result["canCancel"], result["needsRecalculation"])
		}
		in := planBody{"periodId": period, "candidateId": candidate["id"]}
		x.b.call("POST", wages+"confirm", in, f.NewID(), 409)
		x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 200)
		x.b.call("POST", wages+"cancel", in, f.NewID(), 200)
		if h.scalar("SELECT count(*) FROM payroll.sealed_result") != 0 {
			t.Fatal("用途失效后仍封存")
		}
		return
	}
	if count == 3 {
		x.b.call("POST", wages+"cancel", planBody{"candidateId": candidate["id"], "periodId": period}, f.NewID(), 200)
		retry := f.NewID()
		func() {
			defer d.maskPair327()()
			d.trace.headCalls[0].Store(0)
			activity := sessionTimes326(x.b)
			if denied := x.b.call("POST", wages+"bonus-statement", query, retry, 409); denied["code"] != "M10_CONFLICT" || activity != sessionTimes326(x.b) {
				t.Fatal("无配对标记却交付清单或计活")
			}
			d.measureHead327(3, 0)
			d.rejectHead327(wages, query, in, retry, bonusCounts327("saved_pair327", "assessment", "obligation"))
		}()
		candidate = x.b.call("POST", wages+"prepare", in, retry, 200)
		if h.scalar("SELECT count(*) FROM payroll.bonus_statement") != 1 {
			t.Fatal("首发同证重备重复受理")
		}
	}
	confirmKey := f.NewID()
	confirmBody := planBody{"candidateId": candidate["id"], "periodId": period}
	first := x.b.call("POST", wages+"confirm", confirmBody, confirmKey, 200)
	if first["netCents"] != float64(gross-23000) {
		t.Fatalf("首发净额 %v", first["netCents"])
	}
	bank := "/api/v1/payment/results/" + first["id"].(string)
	pay := func(in planBody) planBody { t.Helper(); return x.b.call("POST", bank, in, f.NewID(), 200) }
	sent := pay(planBody{"action": "prepare"})
	x.rejectNonRegular327(period, "2027-09-25", sent, gross, 20000, 3000)
	target := sent["lines"].([]any)[0].(planBody)["id"]
	pay(planBody{"action": "accepted", "requestId": sent["id"], "reference": "多笔受理"})
	pay(planBody{"action": "credit", "lineId": target, "requestId": sent["id"], "amount": fmt.Sprint((gross - 23000) / 100), "reference": "多笔到账"})
	change := planBody{"action": "CORRECT", "lineId": line["id"], "expectedRoster": 2, "expectedAllocation": 2, "assignmentId": x.id, "amountCents": 1600000, "reason": "已付后更正"}
	if count == 12 {
		old := check.Facts.After[0]
		x.b.call("POST", payrollAPI+"/mappings", planBody{"componentId": old.Component, "purpose": "ONE_TIME_BONUS", "from": "2026-11-01", "frequency": "ONCE", "factor": 1, "item": "BONUS", "expectedRevision": old.Mapping}, f.NewID(), 200)
		x.changePayerEnd327("2030-01-01")
	}
	replay := f.NewID()
	if count == 3 {
		d.missingPair327(primary.path+"/statement", primary.path, change, gross-200000, replay)
	}
	d.trace.headCalls[1].Store(0)
	next := d.statement(primary.path+"/statement", change, gross-200000)
	if count == 1 || count == 3 {
		d.measureHead327(count, 1)
	}
	if count == 12 {
		old := check.Facts.After[0].PayerUses[0].PurposeVersion
		if len(next.Facts.Before) != 12 || len(next.Facts.After) != 12 {
			t.Fatal("更正丢失原工资行")
		}
		for i, line := range next.Facts.After {
			if next.Facts.Before[i].Mapping != check.Facts.After[0].Mapping || line.Mapping == check.Facts.After[0].Mapping {
				t.Fatal("原工资和新工资项目对应未分开", i)
			}
			if next.Facts.Before[i].PayerUses[0].PurposeVersion != old || line.PayerUses[0].PurposeVersion == old {
				t.Fatal("原工资和新工资付款依据未分开", i)
			}
		}
	}
	d.issue(next, 2, 16000, 3000, 4000)
	startDeploy := time.Now()
	deadline := startDeploy.Add(25 * time.Second).UTC().Truncate(time.Second)
	d.withdrawLast(deadline)
	t.Logf("换证耗时 %s，距作废 %s", time.Since(startDeploy), time.Until(deadline))
	if time.Until(deadline) < 5*time.Second {
		t.Fatal("部署后未预留完整的等锁观察窗口")
	}
	tx, e := h.admin.Begin(h.ctx)
	must(t, e)
	defer tx.Rollback(h.ctx)
	must(t, dbtx.Lock(dbtx.With(h.ctx, tx), "payment/"+h.instance+"/"+x.sample.person+"/"+period))
	// Stage the command at the last pre-payment write, then observe the
	// payment lock itself. Neither wait should exhaust the 3s lock timeout.
	stage, e := h.admin.Begin(h.ctx)
	must(t, e)
	defer stage.Rollback(h.ctx)
	_, e = stage.Exec(h.ctx, "LOCK TABLE payroll.bonus_review_scope IN SHARE MODE")
	must(t, e)
	_, e = tx.Exec(h.ctx, "SELECT pg_sleep_until($1::timestamptz)", deadline.Add(-4400*time.Millisecond))
	must(t, e)
	blockedKey := f.NewID()
	done := make(chan struct{})
	var status int
	var err error
	go func() { defer close(done); status, _, err = x.b.response("POST", primary.path, change, blockedKey) }()
	waitForBlockedTransaction(t, h, stage.Conn().PgConn().PID())
	_, e = tx.Exec(h.ctx, "SELECT pg_sleep_until($1::timestamptz)", deadline.Add(-2150*time.Millisecond))
	must(t, e)
	must(t, stage.Rollback(h.ctx))
	waitForBlockedTransaction(t, h, tx.Conn().PgConn().PID())
	var waiting, released time.Time
	must(t, tx.QueryRow(h.ctx, "SELECT clock_timestamp()").Scan(&waiting))
	_, e = tx.Exec(h.ctx, "SELECT pg_sleep_until($1::timestamptz)", deadline)
	must(t, e)
	must(t, tx.QueryRow(h.ctx, "SELECT clock_timestamp()").Scan(&released))
	must(t, tx.Rollback(h.ctx))
	<-done
	t.Logf("更正等待付款锁 %v，作废 %v，释放前 %v，响应 %d", waiting, deadline, released, status)
	if !waiting.Before(deadline) || released.Before(deadline) {
		t.Fatal("未观测到等锁跨越作废时刻")
	}
	must(t, err)
	if status != 409 || h.scalar("SELECT count(*) FROM payroll.bonus_review_scope WHERE source_kind='grant'") != 0 || h.scalar("SELECT count(*) FROM compensation.bonus_receipt WHERE request_id=$1", blockedKey) != 0 || h.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") != 0 {
		t.Fatalf("等锁跨越双证作废时刻却受理 %d", status)
	}
	d.issue(next, 2, 16000, 3000, 4000)
	if count == 1 {
		d.crossFinal327(primary.path, change, 409)
		d.issue(next, 2, 16000, 3000, 4000)
	}
	if count == 3 {
		d.missingUse327(primary.path, change, replay)
	}
	d.trace.resetUses327()
	applied := x.b.call("POST", primary.path, change, replay, 200)
	if count == 1 || count == 3 {
		d.measureUses327(count, false)
	}
	d.trace.begin()
	if again := x.b.call("POST", primary.path, change, replay, 200); again["revisionId"] != applied["revisionId"] || d.trace.scopeReads.Load() != 1 {
		t.Fatal("重送授予原号应只取一次原范围且不重复修订")
	}
	d.scopePlan("grant")
	if late != nil {
		x.replayGroup327(primary.path, change, late, replay, applied, func(allow bool) {
			for _, op := range []struct {
				action, number    string
				payload, expected planBody
			}{
				{"prepare", key, in, candidate}, {"confirm", confirmKey, confirmBody, first},
			} {
				if allow {
					x.b.call("GET", payrollAPI+"/command-receipts/"+op.number, nil, "", 200)
					if x.b.call("POST", wages+op.action, op.payload, op.number, 200)["id"] != op.expected["id"] {
						t.Fatal("重复生成单发工资", op.action)
					}
					continue
				}
				other := maps.Clone(op.payload)
				if op.action == "prepare" {
					other["bonusOnly"] = false
				} else {
					other["candidateId"] = f.NewID()
				}
				g, _, err := x.b.response("GET", payrollAPI+"/command-receipts/"+op.number, nil, "")
				must(t, err)
				a, _, err := x.b.response("POST", wages+op.action, op.payload, op.number)
				must(t, err)
				b, _, err := x.b.response("POST", wages+op.action, other, op.number)
				must(t, err)
				t.Logf("%s 撤权后查原号 %d、同载 %d、异载 %d", op.action, g, a, b)
				if g != 404 || a != 403 || b != 403 {
					t.Errorf("工资原动作未按原办理范围核权 %s", op.action)
				}
			}
		})
	}
	// A customer's replacement files arrive after a successful M09 change.
	// Re-open M10 with only the actual period. Do not repeat the grant action.
	d.withdrawLast(time.Now().Add(-time.Second))
	x.b.call("POST", wages+"prepare", in, f.NewID(), 409)
	actual := d.statement(wages+"bonus-statement", query, gross-200000)
	if actual.Digest != next.Digest {
		t.Fatal("拟办和实际已落的清单不一致")
	}
	d.issue(actual, 2, 16000, 3000, 4000)
	prepareAgain := f.NewID()
	if count == 3 {
		d.missingUse327(wages+"prepare", in, prepareAgain)
	}
	d.trace.resetUses327()
	nextCandidate := x.b.call("POST", wages+"prepare", in, prepareAgain, 200)
	pairs := 2
	if count == 1 || count == 3 {
		d.trace.assertUses327(x, [4]int64{1, 1, 2, 4})
	}
	if count == 3 {
		nextCandidate = d.cancelledHead327(wages, in, query, nextCandidate, actual)
		pairs = 3
	}
	amendKey := f.NewID()
	amendBody := planBody{"candidateId": nextCandidate["id"], "periodId": period}
	result := x.b.call("POST", wages+"confirm", amendBody, amendKey, 200)
	for _, method := range []string{"GET", "POST"} {
		d.trace.begin()
		if method == "GET" {
			x.b.call("GET", payrollAPI+"/command-receipts/"+amendKey, nil, "", 200)
		} else if again := x.b.call("POST", wages+"confirm", amendBody, amendKey, 200); again["id"] != result["id"] {
			t.Fatal("按原号重复封存")
		}
		t.Log(method, "更正确认原号读取前件", d.trace.predecessors.Load(), "范围", d.trace.scopeReads.Load())
		if d.trace.predecessors.Load() != 1 || d.trace.scopeReads.Load() != 1 {
			t.Fatal("未定点核原工资与范围")
		}
	}
	if result["netDeltaCents"] != -196000.0 || result["netCents"] != float64(gross-219000) {
		t.Fatal("应退 1960 元", result["netDeltaCents"])
	}
	desk := "/api/v1/payment/results/" + result["id"].(string)
	rows := x.b.call("GET", desk, nil, "", 200)["recoverable"].([]any)
	if len(rows) != 1 || rows[0].(planBody)["cents"] != 196000.0 || rows[0].(planBody)["lineId"] != target {
		t.Fatal("追收行与实付不符")
	}
	x.b.call("POST", desk, planBody{"action": "return", "requestId": sent["id"], "lineId": target, "amount": "1960", "reference": "追收已入账"}, f.NewID(), 200)
	if h.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") != 1 || h.scalar("SELECT count(*) FROM payroll.bonus_statement") != pairs {
		t.Fatal("重复更正或遗漏承接")
	}
	d.verifyHistory()
	// Simulate damaged evidence only after all business and archive checks.
	size := h.scalar("SELECT bonus_scope_size FROM compensation.bonus_revision_outbox WHERE revision_id=$1", applied["revisionId"])
	if size < 2 || size != h.scalar("SELECT count(*) FROM payroll.bonus_review_scope WHERE source_kind='grant' AND source_id=$1", applied["revisionId"]) {
		t.Fatal("授予明细缺少应有计数")
	}
	h.exec("ALTER TABLE payroll.bonus_review_scope DISABLE TRIGGER immutable_fact")
	other := maps.Clone(change)
	other["amountCents"] = 1500000
	h.exec("INSERT INTO payroll.bonus_review_scope SELECT instance_id,source_kind,source_id,position+$2,original_result,original_candidate,assignment_id,proposed,payer_id,definition_id,group_id FROM payroll.bonus_review_scope WHERE source_kind='grant' AND source_id=$1 AND position=1", applied["revisionId"], size)
	x.b.call("POST", primary.path, change, replay, 404)
	x.b.call("POST", primary.path, other, replay, 404)
	for _, pos := range []int{size, 1} {
		h.exec("DELETE FROM payroll.bonus_review_scope WHERE source_kind='grant' AND source_id=$1 AND position >= $2", applied["revisionId"], pos)
		if pos == 1 {
			h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='tax.assess'", x.b.subject)
		}
		x.b.call("POST", primary.path, change, replay, 404)
		x.b.call("POST", primary.path, other, replay, 404)
	}
	h.exec("ALTER TABLE payroll.bonus_review_scope ENABLE TRIGGER immutable_fact")
	if h.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") != 1 {
		t.Fatal("缺行后额外修订")
	}
	t.Log("授予核权应有", size, "缺末行、全缺并撤税权，同载及异载均隐藏")
	t.Logf("%d 笔合计 %d，个税 200→160，个人 30 不变，单位 20→40，实退 1960。原工资 %v，授予更正 %v，工资更正 %v。", count, gross/100, first["id"], applied["revisionId"], result["id"])
}

func (d *bonusOffices327) verifyHistory() {
	t, h := d.x.t, d.x.f
	t.Helper()
	t.Setenv("CHNHCM_BONUS_AUTHORITY_FILE", "")
	d.x.restart()
	tx, err := h.runtime.Pool.Begin(h.ctx)
	must(t, err)
	defer tx.Rollback(h.ctx)
	var pairs []string
	must(t, tx.QueryRow(h.ctx, "SELECT array_agg(pair_id::text) FROM payroll.bonus_statement WHERE instance_id=$1", h.instance).Scan(&pairs))
	if len(pairs) < 2 {
		t.Fatal("缺少历史签发原件")
	}
	for _, pair := range pairs {
		must(t, h.runtime.Payroll.(*paydb.Store).VerifyBonusArchive(dbtx.With(h.ctx, tx), pair))
	}
	must(t, tx.Rollback(h.ctx))
	t.Logf("当前名册已卸载，以原采用及不可变明细还原并核验 %d 对签发件", len(pairs))
	t.Setenv("CHNHCM_BONUS_AUTHORITY_FILE", d.path)
	d.x.restartTracing(&d.trace)
}

// Exercise the deployment path, including the instance's previously
// registered prefix. Re-sign structural cases to isolate signature failure.
func (d *bonusOffices327) rejectInvalidRegisters() {
	t, h := d.x.t, d.x.f
	original, err := os.ReadFile(d.path)
	must(t, err)
	defer func() { must(t, os.WriteFile(d.path, original, 0600)) }()
	n := h.scalar("SELECT count(*) FROM payroll.bonus_register")
	type book = bootstrap.BonusRegister327
	cases := []struct {
		name   string
		change func(*book)
	}{
		{"缺失明确税额", func(b *book) { b.Originals[0].Decision.AmountCents = nil }},
		{"缺失单位缴费", func(b *book) { b.Originals[1].Decision.EmployerCents = nil }},
		{"仅单边原件", func(b *book) { b.Originals = b.Originals[:1] }},
		{"两用同密钥", func(b *book) { b.Appointments[1].PublicKey = b.Appointments[0].PublicKey }},
		{"两用同签发方", func(b *book) { b.Appointments[1].Issuer = b.Appointments[0].Issuer }},
		{"同号跨档", func(b *book) { b.Originals[1].Decision.Original = b.Originals[0].Decision.Original }},
		{"核对号错配", func(b *book) { b.Originals[1].Decision.Pair = f.NewID() }},
		{"签名不符", nil},
		{"回退目录", func(b *book) { b.Edition -= 2 }},
		{"删除前件", func(b *book) { b.Originals = nil }},
		{"替换已收原件", func(b *book) { b.Originals[1].Decision.Reference = "另一份核定" }},
		{"将产品经办加入签发名册", func(b *book) {
			a := b.Appointments[0]
			a.Office.Appointment = f.NewID()
			a.Issuer = d.x.b.subject
			b.Appointments = append(b.Appointments, a)
		}},
	}
	for _, tc := range cases {
		var b book
		must(t, json.Unmarshal(original, &b))
		b.Edition++
		if tc.change == nil {
			b.Originals[0].Signature[0] ^= 1
		} else {
			tc.change(&b)
			for i, v := range b.Originals {
				msg, err := json.Marshal(v.Decision)
				must(t, err)
				b.Originals[i].Signature = ed25519.Sign(d.keys[v.Decision.Appointment], msg)
			}
		}
		raw, err := json.Marshal(b)
		must(t, err)
		must(t, os.WriteFile(d.path, raw, 0600))
		r, err := bootstrap.OpenForDiagnostics(h.ctx, h.runtime.Pool.Config().ConnString(), h.instance, nil)
		if r != nil {
			r.Close()
		}
		if err == nil || err.Error() != "单发责任名册或签发原件无效" || h.scalar("SELECT count(*) FROM payroll.bonus_register") != n {
			t.Fatalf("%s 未拒绝或登记发生变化 %v", tc.name, err)
		}
		t.Log("目录未登记", tc.name)
	}
}

// A later group contributes to the monthly read and calculation. It has
// no wage line on the grant date and need not authorize the actual seal.
func (x *payrollCase) replayGroup327(path string, change, late planBody, key string, applied planBody, wages func(bool)) {
	h := x.f
	m := newQueryManager(h, x.sample.bu)
	m.account = x.b.subject
	h.exec("CREATE TABLE public.former_grants327 AS SELECT * FROM access.subject_grant WHERE principal_id=$1 AND action IN ('payroll.read','payroll.run','payroll.seal')", x.b.subject)
	h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('payroll.read','payroll.run','payroll.seal')", x.b.subject)
	defer h.exec("INSERT INTO access.subject_grant SELECT * FROM public.former_grants327")
	m.groupDuty(m.payrollRole("甲乙原工资读取", "payroll.read"), nil, x.group, late)
	run := m.payrollRole("所属月工资核算", "payroll.run")
	seal := m.payrollRole("实际工资封存", "payroll.seal")
	m.groupDuty(run, nil, x.group)
	runB := m.groupDuty(run, nil, late)
	sealA := m.groupDuty(seal, nil, x.group)
	sealB := m.groupDuty(seal, nil, late)
	again := func() {
		x.t.Helper()
		v := x.b.call("POST", path, change, key, 200)
		if applied["revisionId"] == nil || v["revisionId"] != applied["revisionId"] {
			x.t.Fatal("同号重送未返回原授予更正")
		}
	}
	hide := func() {
		x.t.Helper()
		x.b.call("POST", path, change, key, 403)
		other := maps.Clone(change)
		other["amountCents"] = 1500000
		x.b.call("POST", path, other, key, 403)
	}
	again()
	m.revoke(sealB)
	again()
	wages(true)
	m.groupDuty(seal, nil, late)
	m.revoke(runB)
	hide()
	wages(false)
	m.groupDuty(run, nil, late)
	again()
	m.revoke(sealA)
	hide()
	wages(false)
	m.groupDuty(seal, nil, x.group)
	again()
	wages(true)
	x.t.Log("原授予日甲组，月中更正为乙。单撤乙封存可重送，单撤乙核算或甲封存同异载均拒绝，恢复后按原号查回", key)
}

func (x *payrollCase) grants327(policy planBody, count int) (bonusWorkbook, planBody) {
	var primary bonusWorkbook
	var line planBody
	for i := range count {
		p := maps.Clone(policy)
		p["name"] = fmt.Sprintf("九月单发第%d笔", i+1)
		if count == 3 && i == 2 {
			p["effectiveDate"] = "2027-09-20"
		}
		w := x.bonusWorkbook(p)
		l := w.sheet()["lines"].([]any)[0].(planBody)
		w.freeze(l, x.id)
		amount := 10000
		if i == 0 {
			primary = w
			line = l
			amount = 1800000
		}
		w.call(planBody{"action": "FUND", "amountCents": 2000000, "reference": fmt.Sprintf("批次拨款%d", i)}, 200)
		in := planBody{"action": "RESERVE", "lineId": l["id"], "expectedRoster": 2, "amountCents": amount, "reason": "合成多笔"}
		w.call(in, 200)
		in["action"], in["expectedAllocation"] = "GRANT", 1
		w.call(in, 200)
	}
	return primary, line
}

func TestSeparateBonusGroups327(t *testing.T) {
	for _, count := range []int{1, 12} {
		t.Run(fmt.Sprintf("grants-%d", count), func(t *testing.T) { separateGroups327(t, count) })
	}
}
func separateGroups327(t *testing.T, count int) {
	x, policy := setupBonus327(t)
	h := x.f
	x.permitPayroll()
	x.group = x.payGroup("PG-BASE", "CALENDAR", 10)
	first := x.membership(x.group, "2026-11-01", "首次任用通知", "")
	period := x.period("2027-09", "CALENDAR")
	late := func(code string) planBody {
		g := x.payGroup(code, "CALENDAR", 10)
		x.memberCalendar(g, "2027-09", "", "", "")
		return g
	}
	b, c, last := late("327-B"), late("327-C"), late("327-D")
	move := func(g planBody) {
		first = x.b.call("POST", x.term+"/membership", planBody{"from": "2027-09-16", "correct": true, "expectedVersion": first["revision"], "shares": []planBody{{"groupId": g["id"], "percent": "100"}}}, f.NewID(), 200)
	}
	move(b)
	d := newOffices327(x, period, "2027-09", x.id)
	x.grants327(policy, count)
	gross := int64(1800000 + (count-1)*10000)
	path := x.term + "/settlement/"
	query := planBody{"periodId": period}
	in := planBody{"periodId": period, "bonusOnly": true}
	original := d.statement(path+"bonus-statement", query, gross)
	d.issue(original, 1, 20000, 3000, 2000)
	m := newQueryManager(h, x.sample.bu)
	m.account = x.b.subject
	h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('payroll.read','payroll.run','payroll.seal')", x.b.subject)
	read := m.payrollRole("工资分组读取", "payroll.read")
	run := m.payrollRole("工资分组核算", "payroll.run")
	m.groupDuty(read, nil, x.group, c, last)
	readB := m.groupDuty(read, nil, b)
	m.groupDuty(run, nil, x.group, last)
	runB, runC := m.groupDuty(run, nil, b), m.groupDuty(run, nil, c)
	seal := m.payrollRole("授予日封存", "payroll.seal")
	sealA := m.groupDuty(seal, nil, x.group)
	prepareKey := f.NewID()
	v := d.checkScope(count, "prepare", in, prepareKey)
	bad := func(action, key string, body planBody) {
		t.Helper()
		change := func(size any) {
			h.exec("ALTER TABLE payroll.settlement_receipt DISABLE TRIGGER immutable_settlement_receipt")
			h.exec("UPDATE payroll.settlement_receipt SET bonus_scope_size=$1 WHERE request_id=$2", size, key)
			h.exec("ALTER TABLE payroll.settlement_receipt ENABLE TRIGGER immutable_settlement_receipt")
		}
		if _, err := h.admin.Exec(h.ctx, "UPDATE payroll.settlement_receipt SET bonus_scope_size=NULL WHERE request_id=$1", key); err == nil {
			t.Fatal("正常身份可损坏范围条数")
		}
		change(nil)
		defer change(2)
		d.rejectBroken327(path, action, key, body, 1)
	}
	check := func(action, key string, body, expected planBody, allowed bool) {
		t.Helper()
		if allowed {
			x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 200)
			if x.b.call("POST", path+action, body, key, 200)["id"] != expected["id"] {
				t.Fatal("同号未返回原值", action, key)
			}
			return
		}
		x.b.call("GET", payrollAPI+"/command-receipts/"+key, nil, "", 404)
		x.b.call("POST", path+action, body, key, 403)
		other := maps.Clone(body)
		if action == "prepare" {
			other["bonusOnly"] = false
		} else {
			other["candidateId"] = f.NewID()
		}
		x.b.call("POST", path+action, other, key, 403)
	}
	old := func(ok bool) { t.Helper(); check("prepare", prepareKey, in, v, ok) }
	state := func(ok bool) {
		t.Helper()
		row := settlementRow(x.b, x.term+"/settlement?periodId="+period, "candidates", v["id"].(string))
		if (row["canConfirm"] == true) != ok || row["canCancel"] != true {
			t.Fatal("原候选可确认、取消", row["canConfirm"], row["canCancel"], "预期确认", ok)
		}
	}
	confirm := planBody{"periodId": period, "candidateId": v["id"]}
	state(true)
	m.revoke(readB)
	old(false)
	d.trace.begin()
	state(false)
	if d.trace.reads.Load()+d.trace.whole.Load()+d.trace.periods.Load() != 0 {
		t.Fatal("仅有授予原件权时查看撤销取了当期人员待遇")
	}
	m.revoke(sealA)
	row := settlementRow(x.b, x.term+"/settlement?periodId="+period, "candidates", v["id"].(string))
	if row["canCancel"] == true || row["canConfirm"] == true {
		t.Fatal("撤原封存权后仍能取消或确认")
	}
	x.b.call("POST", path+"cancel", confirm, f.NewID(), 403)
	m.groupDuty(seal, nil, x.group)
	state(false)
	x.b.call("POST", path+"confirm", confirm, f.NewID(), 403)
	m.groupDuty(read, nil, b)
	m.revoke(runB)
	old(false)
	if d.trace.legacyCalls[0].Load() != 0 {
		t.Fatal("完整原件额外查旧件")
	}
	bad("prepare", prepareKey, in)
	state(false)
	x.b.call("POST", path+"confirm", confirm, f.NewID(), 403)
	runB = m.groupDuty(run, nil, b)
	state(true)
	old(true)
	bad("prepare", prepareKey, in)
	// Cancel once before changing the grouping. A second candidate consumes
	// the same signed pair but does not own the first acceptance.
	x.b.call("POST", path+"cancel", confirm, f.NewID(), 200)
	retryKey := f.NewID()
	again := x.b.call("POST", path+"prepare", in, retryKey, 200)
	if h.scalar("SELECT count(*) FROM payroll.bonus_statement") != 1 || again["id"] == v["id"] {
		t.Fatal("未原证重备")
	}
	confirm = planBody{"periodId": period, "candidateId": again["id"]}
	move(c)
	row = settlementRow(x.b, x.term+"/settlement?periodId="+period, "candidates", again["id"].(string))
	if row["canConfirm"] == true || row["canCancel"] != true {
		t.Fatal("调组后重备原件权限")
	}
	x.b.call("POST", path+"cancel", confirm, f.NewID(), 200)
	old(true)
	next := d.statement(path+"bonus-statement", query, gross)
	if next.Digest != original.Digest {
		d.issue(next, 2, 20000, 3000, 2000)
	}
	pending := x.b.call("POST", path+"prepare", in, f.NewID(), 200)
	confirmKey := f.NewID()
	now := planBody{"periodId": period, "candidateId": pending["id"]}
	result := d.checkScope(count, "confirm", now, confirmKey)
	current := func(ok bool) { t.Helper(); check("confirm", confirmKey, now, result, ok) }
	move(last)
	m.revoke(runB)
	old(false)
	current(true)
	m.groupDuty(run, nil, b)
	m.revoke(runC)
	old(true)
	current(false)
	bad("confirm", confirmKey, now)
	m.groupDuty(run, nil, c)
	current(true)
	bad("confirm", confirmKey, now)
	check("prepare", retryKey, in, again, true)
	if h.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE bonus_scope_size=2") != 4 || h.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE bonus_scope_size IS NULL AND response_state='CANCELLED'") != 2 || h.scalar("SELECT count(*) FROM payroll.bonus_review_scope") != 8 || h.scalar("SELECT count(*) FROM payroll.sealed_result") != 1 {
		t.Fatal("准备、取消、确认或重送留存错误")
	}
	t.Log("甲乙准备，甲丙确认，现行甲丁，单撤后段乙或丙只拒该段原件，甲组单独封存", prepareKey, confirmKey)
	// Corrupt just the reference in this disposable test database, after
	// testing that an ordinary delete is refused by the immutable trigger.
	if _, err := h.admin.Exec(h.ctx, "DELETE FROM payroll.bonus_review_scope WHERE source_id=$1", result["id"]); err == nil {
		t.Fatal("可删原件范围")
	}
	h.exec("ALTER TABLE payroll.bonus_review_scope DISABLE TRIGGER immutable_fact")
	h.exec("DELETE FROM payroll.bonus_review_scope WHERE source_id=$1 AND position=2", result["id"])
	h.exec("ALTER TABLE payroll.bonus_review_scope ENABLE TRIGGER immutable_fact")
	d.rejectBroken327(path, "confirm", confirmKey, now, 0)
	old(true)
	// A second employee has a different accepted pair in the same month.
	y := x.otherBonus327(policy)
	y.membership(x.group, "2026-11-01", "同月另一人员", "")
	d = newOffices327(y, period, "2027-09", y.id)
	d.trace.headCalls[0].Store(0)
	theirs := d.statement(y.term+"/settlement/bonus-statement", query, 100000)
	d.measureHead327(1, 0)
	d.issue(theirs, 1, 1000, 200, 300)
	y.b.call("POST", y.term+"/settlement/prepare", in, f.NewID(), 200)
	d.trace.headCalls[1].Store(0)
	if got := d.statement(y.term+"/settlement/bonus-statement", query, 100000); got.Digest != theirs.Digest {
		t.Fatal("同月其他人员清单串件")
	}
	d.measureHead327(1, 1)
	d.x = x
	// Remove both the count and scopes of the retried candidate. The
	// original acceptance still identifies this pair as a new source.
	h.exec("ALTER TABLE payroll.bonus_review_scope DISABLE TRIGGER immutable_fact")
	h.exec("DELETE FROM payroll.bonus_review_scope WHERE source_id=$1", again["id"])
	h.exec("ALTER TABLE payroll.bonus_review_scope ENABLE TRIGGER immutable_fact")
	bad("prepare", retryKey, in)
	old(true)
	d.measureLegacy327(count, again["id"].(string))
}

// Hold a successful final clock response inside the driver. A later separate
// read for appointment expiry would leave a stale authorization (and vice versa).
func (d *bonusOffices327) crossFinal327(path string, in planBody, want int) {
	x := d.x
	t, h := x.t, x.f
	t.Helper()
	var until time.Time
	if want == 401 {
		must(t, h.admin.QueryRow(h.ctx, `UPDATE access.session SET idle_expires_at=clock_timestamp()+interval '5s'
 WHERE session_id=(SELECT session_id FROM access.session WHERE principal_id=$1 ORDER BY last_seen_at DESC LIMIT 1)
 RETURNING idle_expires_at`, x.b.subject).Scan(&until))
	} else {
		until = time.Now().UTC().Add(19 * time.Second).Truncate(time.Second)
		d.withdrawLast(until)
		time.Sleep(time.Until(until.Add(-5 * time.Second)))
	}
	var sid string
	var seen, idle time.Time
	must(t, h.admin.QueryRow(h.ctx, `SELECT session_id::text,last_seen_at,idle_expires_at FROM access.session WHERE principal_id=$1 ORDER BY last_seen_at DESC LIMIT 1`, x.b.subject).Scan(&sid, &seen, &idle))
	gate := &bonusFinal327{until: until, seen: make(chan time.Time, 1)}
	d.trace.final.Store(gate)
	key := f.NewID()
	got, out, err := x.b.response("POST", path, in, key)
	d.trace.final.Store(nil)
	must(t, err)
	var observed time.Time
	must(t, h.admin.QueryRow(h.ctx, "SELECT clock_timestamp()").Scan(&observed))
	var read time.Time
	select {
	case read = <-gate.seen:
	default:
		t.Fatal("未到最后一次共同核验", got, out["code"])
	}
	t.Logf("末次核验已读 %v，截止 %v，收答 %v，取时 %d，HTTP %d %v", read, until, observed, gate.samples.Load(), got, out["code"])
	if !read.Before(until) || observed.Before(until) || gate.samples.Load() != 1 || got != want || out["digest"] != nil || out["facts"] != nil || want == 409 && out["code"] != "M10_CONFLICT" {
		t.Fatal("共同复核失效或等待边界不符")
	}
	if h.scalar("SELECT count(*) FROM access.session WHERE session_id=$1 AND last_seen_at=$2 AND idle_expires_at=$3", sid, seen, idle) != 1 {
		t.Fatal("失败后仍延长登录")
	}
	for _, table := range []string{"compensation.bonus_receipt", "payroll.settlement_receipt"} {
		if h.scalar("SELECT count(*) FROM "+table+" WHERE request_id=$1", key) != 0 {
			t.Fatal("超期仍产生成功回执", table)
		}
	}
	if h.scalar("SELECT count(*) FROM compensation.bonus_grant_revision") != 0 || h.scalar("SELECT count(*) FROM payroll.bonus_review_scope WHERE source_kind='grant'") != 0 {
		t.Fatal("超期仍产生授予更正")
	}
	if strings.HasSuffix(path, "/prepare") {
		for _, table := range []string{"tax.assessment", "tax.bonus_source", "contribution.obligation", "contribution.bonus_source", "payroll.settlement_candidate", "payroll.bonus_statement", "payroll.bonus_review_scope", "payroll.settlement_receipt"} {
			if h.scalar("SELECT count(*) FROM "+table) != 0 {
				t.Fatalf("末验到期后仍写入 %s", table)
			}
		}
	}
	if want == 401 {
		x.b = h.login("admin", h.password)
	}
}
