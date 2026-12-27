//go:build integration

package bootstrap_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	paybank "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// As in the July joint test, only the external bank credit and independent
// income evidence are synthetic. Payroll, payment, recognition and cost use
// their ordinary commands, roles and respective receipts.
func (s *sources331) settleJuly334(t *testing.T, in planBody) {
	s.payJuly334(t, in, "2025-07-25")
}
func (s *sources331) payJuly334(t *testing.T, in planBody, paidOn string) {
	x, db := s.primary, s.primary.f
	m := s.manager
	m.issue326(m.payrollRole("发布整组已封工资", "payroll.publish"), x.group)
	s.grant(m.account, "tax_withholding_all", s.registration.Scope, "tax.recognize", "", "")
	if db.scalar("SELECT count(*) FROM tax.ledger_entry") != 0 {
		t.Fatal("封存提前确认实际所得")
	}
	for i, w := range s.staff {
		if i%10 == 0 {
			*x.b = *db.login("admin", db.password)
			*s.actor = *db.login("statutory331", s.loginPassword)
		}
		var result, promise, assessment, member string
		must(t, db.admin.QueryRow(db.ctx, `SELECT r.id::text,z.commitment_id::text,a.tax_revision::text,a.tax_member::text
 FROM payroll.group_seal_member d
 JOIN payroll.group_attempt a ON (a.instance_id,a.person_id,a.attempt)=(d.instance_id,d.person_id,d.attempt)
 JOIN payroll.sealed_result r ON (r.instance_id,r.person_id,r.id)=(d.instance_id,d.person_id,d.result_id)
 JOIN payroll.regular_seal z ON (z.instance_id,z.result_id,z.proposal_id)=(r.instance_id,r.id,a.proposal_id)
 WHERE d.instance_id=$1 AND d.revision=$2 AND d.person_id=$3`, db.instance, in["revision"], w.sample.person).Scan(&result, &promise, &assessment, &member))
		cmd := func(actor *browser, path string, in any) planBody {
			t.Helper()
			key := f.NewID()
			first := actor.call("POST", path, in, key, 200)
			again := actor.call("POST", path, in, key, 200)
			for _, id := range []string{"id", "resultId", "commitmentId", "recognitionId"} {
				if first[id] != again[id] {
					t.Fatal("后续重送换件", id)
				}
			}
			return first
		}
		slip := cmd(s.actor, payrollAPI+"/results/"+result+"/publish", planBody{})
		if slip["resultId"] != result || !f.ValidID(fmt.Sprint(slip["id"])) {
			t.Fatal("发布未引用整组的个人正式结果")
		}
		root := "/api/v1/payment/results/" + result
		attempt := cmd(x.b, root, planBody{"action": "prepare"})
		key := fmt.Sprintf("G334-%04d", i+1)
		event := "CREDIT-" + key
		proof := paybank.LocalCredit{Person: w.sample.person, Period: s.period, Result: result, Request: attempt["id"].(string), Event: event, Revision: "1", PaidOn: paidOn}
		parts := map[string]int64{w.id: 1804650}
		if i%100 == 0 {
			parts = map[string]int64{w.id: 1004650, s.extra[i/100].id: 800000}
		}
		for _, raw := range attempt["lines"].([]any) {
			row := raw.(planBody)
			post := row["assignmentId"].(string)
			cents := parts[post]
			if cents == 0 || row["cents"] != float64(cents) || row["payerId"] != x.sample.entity {
				t.Fatal("按岗实发与独立预期不符")
			}
			delete(parts, post)
			proof.Lines = append(proof.Lines, pay.CreditLine{Line: row["id"].(string), Assignment: post, Payer: x.sample.entity, Reference: key + "-" + post, Cents: cents})
		}
		if len(parts) != 0 {
			t.Fatal("漏掉付款任职")
		}
		income := taxdb.IndependentIncome{Person: w.sample.person, Authority: x.sample.entity, Result: result, Event: "IIT-" + key, Line: "1", Revision: "1", PaymentEvent: event, PaidOn: proof.PaidOn, Gross: 2000000, Personal: 155000, Tax: 40350, Net: 1804650}
		must(t, pgx.BeginFunc(db.ctx, db.admin, func(tx pgx.Tx) error {
			ctx := dbtx.With(db.ctx, tx)
			ledger := taxdb.RegularStore{Store: &taxdb.Store{Instance: db.instance}}
			if e := ledger.ImportIndependentIncome(ctx, income); e != nil {
				return e
			}
			bank := paybank.Store{Instance: db.instance}
			return bank.ImportLocalCredit(ctx, proof)
		}))
		for _, line := range proof.Lines {
			cmd(x.b, root, planBody{"action": "credit", "requestId": proof.Request, "lineId": line.Line, "reference": line.Reference, "amount": fmt.Sprintf("%d.%02d", line.Cents/100, line.Cents%100)})
		}
		confirmation := cmd(s.actor, "/api/v1/tax/commitments/"+promise+"/recognitions", tax.RecognitionRequest{Member: member, Expected: assessment})
		if confirmation["resultId"] != result || confirmation["commitmentId"] != promise || confirmation["status"] != "confirmed" || confirmation["incomeDate"] != proof.PaidOn ||
			!f.ValidID(fmt.Sprint(confirmation["recognitionId"])) {
			t.Fatal("实际所得与扣缴承诺未对应")
		}
		cost := "/api/v1/cost/results/" + result
		if i == 0 {
			cmd(x.b, cost, planBody{"action": "open", "postingMonth": "2025-07"})
		}
		journal := cmd(x.b, cost, planBody{"action": "prepare", "postingMonth": "2025-07"})
		expected := map[string]int{"salary": 2000000, "company": 307000}
		amounts := map[string]int{}
		for _, raw := range journal["entries"].([]any) {
			row := raw.(planBody)
			field := "salary"
			if row["item"] == "EMPLOYER_CONTRIBUTION" {
				field = "company"
			}
			amounts[field] += int(row["deltaCents"].(float64))
		}
		if !maps.Equal(expected, amounts) {
			t.Fatal("成本与工资及单位缴费不符", amounts)
		}
		cmd(x.b, cost, planBody{"action": "post", "journalId": journal["id"], "reference": "GL-" + key})
		if (i+1)%10 == 0 {
			t.Log("七月发布、实付、确认所得、成本过账逐笔核完", i+1)
		}
	}
	if db.scalar("SELECT count(*) FROM tax.ledger_entry") != len(s.staff) || db.scalar("SELECT count(*) FROM tax.payment_use") != len(s.staff)+len(s.extra) {
		t.Fatal("确认所得或付款行重复")
	}
}

func TestGroupHandoff334(t *testing.T) {
	v := roster331(t, 2)
	s := v.setup()
	s.addSeal()
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	for _, person := range v.staff {
		s.enroll(person)
		s.opening(person)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	cmd := s.reviewSeal(t, in, true)
	key := f.NewID()
	original := s.actor.call("POST", groupSeal334, cmd, key, 200)
	s.settleJuly334(t, in)
	if !maps.Equal(original, s.actor.call("POST", groupSeal334, cmd, key, 200)) {
		t.Fatal("后续产生实付后未能查回原封存")
	}
}

func TestGroupSubsequentPay334(t *testing.T) {
	const date = "2025-08-25"
	v := pairCalendar334(t, 2, "12000", "8000", "2025-07-01", date, "次月发薪")
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	s := v.setupUntil("2025-09-01")
	s.actor.client.Timeout = 2 * time.Minute
	s.addSeal()
	for _, w := range v.staff {
		s.enroll(w)
		s.openBeforePay(w, 7, true)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	before := v.checkAmounts(t, s.actor, in, nil)
	check, key := s.compareAll(t, in)
	old := s.reviewSeal(t, in, true)
	y := v.staff[1]
	side := y.additionalGradedPost("2025-08-01", y.grade)
	m := s.manager
	for _, purpose := range []string{"employment", "basepay.history"} {
		m.grantMatching(m.role(purpose, "enterprise", m.enterprise), side.id, "duty", nil, "合成人员0002")
	}
	fresh := s.impact(in, 1)
	s.actor.call("POST", groupComparison332, check, key, 409)
	s.actor.call("POST", groupSeal334, old, f.NewID(), 409)
	task := s.actor.call("POST", groupTasks331, fresh, f.NewID(), 200)
	if task["processing"] != float64(1) {
		t.Fatal("次月兼岗未单独重核")
	}
	v.finish331(in, task)
	afterCheck := v.checkAmounts(t, s.actor, in, nil)
	for person, first := range before {
		if (first == afterCheck[person]) == (person == y.sample.person) {
			t.Fatal("新兼岗人员与其余人员的原号处理不符")
		}
	}
	s.compareAll(t, in)
	t.Log("七月核毕后新增八月兼岗。旧核对和封存回执失效，仅本人重算，其余人保号")
	db := v.primary.f
	id := v.staff[1].sample.person
	ledger := taxdb.Store{Instance: db.instance}
	read := func() []string {
		t.Helper()
		var entries []string
		must(t, pgx.BeginFunc(db.ctx, db.admin, func(tx pgx.Tx) error {
			rows, e := ledger.WithholdingRevisions(dbtx.With(db.ctx, tx), []string{id}, date, "2025-07-01")
			entries = rows[id]
			return e
		}))
		return entries
	}
	s.actor.call("POST", groupSeal334, s.reviewSeal(t, in, true), f.NewID(), 200)
	var promise, entry string
	must(t, db.admin.QueryRow(db.ctx, `SELECT p.id::text FROM tax.promise p JOIN tax.regular_assessment a USING(instance_id,revision) JOIN tax.ledger l ON l.instance_id=a.instance_id AND l.id=a.ledger_id WHERE p.instance_id=$1 AND l.person_id=$2 AND a.planned_date=$3::date`, db.instance, id, date).Scan(&promise))
	if !slices.Contains(read(), promise) {
		t.Fatal("次月工资缺未支付承诺")
	}
	s.payJuly334(t, in, date)
	must(t, db.admin.QueryRow(db.ctx, `SELECT id::text FROM tax.ledger_entry WHERE instance_id=$1 AND commitment_id=$2 AND income_date=$3::date`, db.instance, promise, date).Scan(&entry))
	after := read()
	if !slices.Contains(after, entry) || slices.Contains(after, promise) {
		t.Fatal("次月确认未替换待付承诺")
	}
	t.Log("7 月份两人三岗，8 月支付。按发薪年读得待付承诺，确认后读得 8 月实际所得号")
}
