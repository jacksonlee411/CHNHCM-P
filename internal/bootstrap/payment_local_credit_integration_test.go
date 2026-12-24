//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/db/migrations"
	"context"
	"reflect"
	"strings"
	"testing"

	paydb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	payment "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestPaymentLocalCreditEvidence(t *testing.T) {
	h := fresh(t)
	s := &paydb.Store{Instance: h.instance}
	subject := f.NewID()
	src := payment.Source{Current: true, Person: f.NewID(), Period: f.NewID(), Result: f.NewID(), Payees: []payment.Payee{
		{Assignment: f.NewID(), Payer: f.NewID(), Cents: 1004650},
		{Assignment: f.NewID(), Payer: f.NewID(), Cents: 800000},
	}}
	apply := func(key string, in payment.Command, expectOK bool) payment.Attempt {
		t.Helper()
		var got payment.Attempt
		err := pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
			var err error
			got, err = s.Apply(dbtx.With(h.ctx, tx), subject, key, src, in, func() error { return nil })
			return err
		})
		if expectOK {
			must(t, err)
		} else {
			requirePaymentConflict(t, err)
		}
		return got
	}
	evidence := func(occupied, complete bool) payment.Evidence {
		t.Helper()
		var got payment.Evidence
		must(t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
			var err error
			got, err = s.PaymentEvidence(dbtx.With(h.ctx, tx), src.Person, src.Period, src.Result)
			return err
		}))
		if got.Occupied != occupied || got.Complete != complete {
			t.Fatalf("payment evidence %+v", got)
		}
		return got
	}
	evidence(false, false)
	prepareKey := f.NewID()
	a := apply(prepareKey, payment.Command{Action: "prepare"}, true)
	checkReceiptSerialization(t, h, s, src, subject, a.ID, prepareKey)
	evidence(true, false)
	if len(a.Lines) != 2 {
		t.Fatal(a)
	}
	credit := paydb.LocalCredit{Person: src.Person, Period: src.Period, Result: src.Result, Request: a.ID, Event: "C08", Revision: "1", PaidOn: "2025-08-25",
		Lines: []payment.CreditLine{
			{Line: a.Lines[0].ID, Payer: src.Payees[0].Payer, Assignment: src.Payees[0].Assignment, Reference: "R08-J1", Cents: 1004650},
			{Line: a.Lines[1].ID, Payer: src.Payees[1].Payer, Assignment: src.Payees[1].Assignment, Reference: "R08-J2", Cents: 800000},
		}}
	admin := func(fn func(context.Context) error) error {
		return pgx.BeginFunc(h.ctx, h.admin, func(tx pgx.Tx) error { return fn(dbtx.With(h.ctx, tx)) })
	}
	importEvent := func(c paydb.LocalCredit) error {
		return admin(func(ctx context.Context) error { return s.ImportLocalCredit(ctx, c) })
	}
	alias := credit
	alias.Person = "{" + src.Person + "}"
	requirePaymentConflict(t, importEvent(alias))
	partial := credit
	partial.Lines = partial.Lines[:1]
	requirePaymentConflict(t, importEvent(partial))
	must(t, importEvent(credit))
	must(t, importEvent(credit))
	changed := credit
	changed.PaidOn = "2025-08-26"
	requirePaymentConflict(t, importEvent(changed))
	one := payment.Command{Action: "credit", Request: a.ID, Line: a.Lines[0].ID, Amount: "10046.50", Reference: "R08-J1"}
	bad := one
	bad.Reference = "R08-J2"
	apply(f.NewID(), bad, false)
	key := f.NewID()
	first := apply(key, one, true)
	evidence(true, false)
	apply(f.NewID(), payment.Command{Action: "unknown", Request: a.ID}, true)
	two := payment.Command{Action: "credit", Request: a.ID, Line: a.Lines[1].ID, Amount: "8000.00", Reference: "R08-J2"}
	apply(f.NewID(), two, true)
	evidence(true, false)
	query := payment.Command{Action: "query", Request: a.ID}
	qkey := f.NewID()
	paid := apply(qkey, query, true)
	ev := evidence(true, true)
	if ev.Event != "C08" || ev.PaidOn != "2025-08-25" || !reflect.DeepEqual(ev.Lines, credit.Lines) {
		t.Fatal(ev)
	}
	if got := apply(key, one, true); !reflect.DeepEqual(got, first) {
		t.Fatal("credit recovery changed", got, first)
	}
	apply(f.NewID(), payment.Command{Action: "return", Request: a.ID, Line: one.Line, Amount: "1.00", Reference: "NO-EXCESS"}, false)
	reversal := paydb.LocalReversal{Result: credit.Result, Revision: credit.Revision, PaidOn: credit.PaidOn, Person: src.Person, Period: src.Period, Request: a.ID, Event: "C08", Line: one.Line, Reference: one.Reference, Reversal: "CR08", ReversedOn: "2025-08-26", Cents: 1004651}
	reverse := func() error {
		return admin(func(ctx context.Context) error { return s.ImportLocalReversal(ctx, reversal) })
	}
	requirePaymentConflict(t, reverse())
	// A later payroll entitlement is 100 yuan less on this credited
	// assignment. The recovery and the bank reversal share the same cap.
	originalResult := src.Result
	src.Result = f.NewID()
	reducedResult := src.Result
	src.Payees[0].Cents -= 10000
	recoveryKey := f.NewID()
	recovery := payment.Command{Action: "return", Request: a.ID, Line: one.Line, Amount: "100.00", Reference: "PARTIAL-RECOVERY"}
	returned := apply(recoveryKey, recovery, true)
	if returned.Lines[0].Returned != 10000 || !reflect.DeepEqual(returned, apply(recoveryKey, recovery, true)) {
		t.Fatal("实退原件重送")
	}
	reversal.Cents = 994651
	requirePaymentConflict(t, reverse())
	if h.scalar("SELECT count(*) FROM payment.local_reversal WHERE line_id=$1", one.Line) != 0 {
		t.Fatal("实退后越过余额一分")
	}
	src.Result = originalResult
	src.Payees[0].Cents += 10000
	reversal.Cents = 100
	reversal.Period = "{" + src.Period + "}"
	requirePaymentConflict(t, reverse())
	reversal.Period = src.Period
	must(t, reverse())
	must(t, reverse())
	evidence(true, false)
	expectRecordedPayment(t, h, s, src, subject, key, a.ID, one.Line)
	expectRecordedPayment(t, h, s, src, subject, qkey, a.ID, "")
	reversal.Cents++
	requirePaymentConflict(t, reverse())
	if got := apply(qkey, query, true); !reflect.DeepEqual(got, paid) {
		t.Fatal("old query recovered different history", got, paid)
	}
	for range 2 {
		k := f.NewID()
		got := apply(k, query, true)
		expectRecordedPayment(t, h, s, src, subject, k, a.ID, "")
		if got.Status != "REVIEW" {
			t.Fatal(got)
		}
		count := 0
		for _, o := range got.History {
			if o.Kind == "reversal" {
				count++
				if o.Line != one.Line || o.ReversalEvent != "CR08" || o.PaymentEvent != "C08" || o.Cents != 100 || o.ReversedOn != "2025-08-26" {
					t.Fatal(o)
				}
			}
		}
		if count != 1 || !reflect.DeepEqual(got, apply(k, query, true)) {
			t.Fatal("reversal count or history", got)
		}
	}
	// Exactly exhaust the remaining balance. A fresh correction with
	// further excess cannot claim a line with a channel reversal.
	reversal.Reversal = "CR08-FINAL"
	reversal.Cents = 994550
	must(t, reverse())
	must(t, reverse())
	reversal.Reversal = "CR08-EXCESS"
	reversal.Cents = 1
	requirePaymentConflict(t, reverse())
	src.Result = reducedResult
	src.Payees[0].Cents -= 10000
	if !reflect.DeepEqual(returned, apply(recoveryKey, recovery, true)) {
		t.Fatal("撤回改变原归还回执")
	}
	src.Result = f.NewID()
	src.Payees[0].Cents -= 100
	recovery.Reference, recovery.Amount = "AFTER-REVERSAL", "1.00"
	apply(f.NewID(), recovery, false)
	if h.scalar("SELECT coalesce(sum(cents),0) FROM payment.local_reversal WHERE line_id=$1", one.Line) != 994650 ||
		h.scalar("SELECT coalesce(sum(cents),0) FROM payment.payroll_recovery WHERE line_id=$1", one.Line) != 10000 {
		t.Fatal("原行实退与撤回合计有误")
	}
	t.Log("原到账10046.50元，实退100元，撤回1元及9945.50元，超一分与撤后新追收拒绝，原号重送唯一")
	src.Result = originalResult
	src.Payees[0].Cents += 10100
	// Competing withdrawals cannot together exceed the credited line.
	ch := make(chan error, 2)
	for _, name := range []string{"X1", "X2"} {
		v := reversal
		v.Line = two.Line
		v.Reference = two.Reference
		v.Reversal = name
		v.Cents = 480000
		go func() { ch <- admin(func(ctx context.Context) error { return s.ImportLocalReversal(ctx, v) }) }()
	}
	left, right := <-ch, <-ch
	if left == nil {
		left, right = right, left
	}
	must(t, right)
	requirePaymentConflict(t, left)
	src.Result = f.NewID()
	src.Payees[0].Cents += 182800
	apply(f.NewID(), payment.Command{Action: "prepare"}, false)
}

func requirePaymentConflict(t *testing.T, err error) {
	t.Helper()
	if fault, ok := err.(*f.Fault); !ok || fault.Status != 409 {
		t.Fatalf("expected payment conflict, got %v", err)
	}
}

// Only the disposable exact-prefix fixtures use the embedded predecessor SQL.
func removeEmptyPaymentEvidenceFixture(h *fixture) {
	h.t.Helper()
	if h.scalar(`SELECT (SELECT count(*) FROM payment.local_credit) +
 (SELECT count(*) FROM payment.local_credit_line) + (SELECT count(*) FROM payment.local_reversal)
 + (SELECT count(*) FROM payment.reversal_observation)`) != 0 {
		h.t.Fatal("channel originals in prefix fixture")
	}
	b, err := migrations.Files.ReadFile("00101_settlement_fulfillment_columns.sql")
	must(h.t, err)
	_, body, ok := strings.Cut(string(b), "CREATE FUNCTION payment.command_result(")
	if !ok {
		h.t.Fatal("payment command predecessor missing")
	}
	body, _, ok = strings.Cut(body, "-- +goose StatementEnd")
	if !ok {
		h.t.Fatal("incomplete command predecessor")
	}
	h.exec("CREATE OR REPLACE FUNCTION payment.command_result(" + body + `
 DROP TABLE payment.reversal_observation,payment.local_reversal,payment.local_credit_line,payment.local_credit;
 DELETE FROM public.goose_db_version WHERE version_id=136`)
}
