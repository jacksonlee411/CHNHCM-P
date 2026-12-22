//go:build integration

package bootstrap_test

import (
	"errors"
	"maps"

	paydb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	payment "chnhcm.local/chnhcm/internal/contexts/payment/public"
	wages "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"reflect"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// End-to-end probes run from the existing 223 and 226 authorized sessions.
// Include business rows, replay snapshots and deliveries, excluding sessions.
func paymentFacts(h *fixture) map[string]string {
	out := map[string]string{}
	for _, name := range []string{"payment.attempt", "payment.attempt_line", "payment.observation", "payment.channel_reply", "payment.command_receipt", "payment.receipt_line", "payment.receipt_observation", "payment.payroll_recovery", "payment.settlement_inbox", "payment.settlement_payee", "tax.ledger_entry", "tax.command_receipt"} {
		var signature string
		must(h.t, h.admin.QueryRow(h.ctx, `SELECT count(*)::text||'/'||coalesce(md5(string_agg(t::text,',' ORDER BY t::text)),'') FROM `+name+` t WHERE instance_id=$1`, h.instance).Scan(&signature))
		out[name] = signature
	}
	return out
}

func assertPaymentUnchanged(t *testing.T, h *fixture, before map[string]string) {
	t.Helper()
	after := paymentFacts(h)
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("付款查回或拒绝改变 %s", k)
		}
	}
}

func (x *payrollCase) readBankCommand(result, key, request, line string) {
	x.t.Helper()
	path := "/api/v1/payment/results/" + result + "/command-receipts/" + key
	want := planBody{"resultId": result, "commandId": key, "requestId": request}
	if line != "" {
		want["lineId"] = line
	}
	before := paymentFacts(x.f)
	got := x.passiveTrial326(path)
	if !maps.Equal(got, want) {
		x.t.Fatalf("查回字段与原件不符 %v", got)
	}
	if line == "" {
		store := x.f.runtime.Payroll.(*wages.Store)
		real := store.Assignments
		defer func() { store.Assignments = real }()
		absent := x.b.call("GET", "/api/v1/payment/results/"+f.NewID()+"/command-receipts/"+key, nil, "", 404)
		for _, cause := range []error{st.PayAssignmentDenied, st.PayAssignmentAbsent, errors.Join(st.PayAssignmentDenied, errors.New("synthetic verification failure"))} {
			probe := &assignmentProbe326{real, x.id, cause, 0}
			store.Assignments = probe
			want := 404
			if cause != st.PayAssignmentDenied {
				want = 503
			}
			got := x.b.call("GET", path, nil, "", want)
			if probe.visits == 0 || want == 404 && !reflect.DeepEqual(got, absent) || want == 503 && got["code"] != "M14_VERIFICATION" {
				x.t.Fatal("付款原号拒读或核实失败", got)
			}
		}
	}
	assertPaymentUnchanged(x.t, x.f, before)
}

func (x *payrollCase) checkPaymentRejections(result, request, line string, amount string) {
	t := x.t
	t.Helper()
	path := "/api/v1/payment/results/" + result
	prepare := planBody{"action": "prepare"}
	over := planBody{"action": "credit", "requestId": request, "lineId": line, "amount": amount, "reference": "超额回滚-" + f.NewID()}
	key := f.NewID()
	before := paymentFacts(x.f)
	for i := 0; i < 2; i++ {
		// Drop the first response from the client's perspective. A later
		// rejection does not prove what happened on an earlier attempt.
		got := x.b.call("POST", path, over, key, 409)
		if got["code"] != "M14_PAYMENT" {
			t.Fatal("首次与重试拒绝", i, got)
		}
		if x.f.scalar("SELECT count(*) FROM payment.channel_reply WHERE reference=$1", over["reference"]) != 0 ||
			x.f.scalar("SELECT count(*) FROM payment.command_receipt WHERE request_id=$1", key) != 0 {
			t.Fatal("过额留下渠道回复或回执")
		}
		x.b.call("GET", path+"/command-receipts/"+key, nil, "", 404)
		assertPaymentUnchanged(t, x.f, before)
	}
	original := f.NewID()
	first := x.b.call("POST", path, prepare, original, 200)
	if first["id"] != request {
		t.Fatal("原请求变更")
	}
	before = paymentFacts(x.f)
	got := x.b.call("POST", path, over, original, 409)
	if got["code"] != "COMMAND_REUSE" {
		t.Fatal("异载原错", got)
	}
	x.readBankCommand(result, original, request, "")
	retry := x.b.call("POST", path, prepare, original, 200)
	if !reflect.DeepEqual(first, retry) {
		t.Fatal("按号重试改写原响应")
	}
	assertPaymentUnchanged(t, x.f, before)
	t.Log("付款超额拒绝与未明后同载再拒均无写入，异载冲突原件未动", result, request, line, key, original)
}

func expectRecordedPayment(t *testing.T, h *fixture, s *paydb.Store, src payment.Source, subject, key, request, line string) {
	t.Helper()
	must(t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
		v, err := s.ReadCommandReceipt(dbtx.With(h.ctx, tx), subject, key, src)
		if err == nil && v != (payment.CommandReceipt{Command: key, Result: src.Result, Request: request, Line: line}) {
			t.Fatalf("wrong command references %+v", v)
		}
		return err
	}))
}

func checkReceiptSerialization(t *testing.T, h *fixture, s *paydb.Store, src payment.Source, subject, attempt, prepared string) {
	t.Helper()
	begin := func() pgx.Tx {
		tx, e := h.runtime.Pool.Begin(h.ctx)
		must(t, e)
		t.Cleanup(func() { _ = tx.Rollback(h.ctx) })
		return tx
	}
	missing := func(tx pgx.Tx, actor, key string, src payment.Source) {
		t.Helper()
		got, e := s.ReadCommandReceipt(dbtx.With(h.ctx, tx), actor, key, src)
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Status != 404 || got != (payment.CommandReceipt{}) {
			t.Fatal("unbound", got, e)
		}
	}
	oldLockHeld := func(key string) {
		t.Helper()
		var free bool
		must(t, h.admin.QueryRow(h.ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", `"payment"."command_receipt"/`+s.Instance+"/"+subject+"/"+key).Scan(&free))
		if free {
			t.Fatal("old key not held")
		}
	}
	hidden := begin()
	missing(hidden, f.NewID(), prepared, src)
	for i := 0; i < 3; i++ {
		other := src
		switch i {
		case 0:
			other.Person = f.NewID()
		case 1:
			other.Period = f.NewID()
		case 2:
			other.Result = f.NewID()
		}
		missing(hidden, subject, prepared, other)
	}
	must(t, hidden.Rollback(h.ctx))
	write := func(tx pgx.Tx, key string) error {
		_, err := s.Apply(dbtx.With(h.ctx, tx), subject, key, src, payment.Command{Action: "prepare"}, func() error { return nil })
		return err
	}
	blocked := func(tx pgx.Tx, op func() error) {
		t.Helper()
		_, e := tx.Exec(h.ctx, "SET LOCAL lock_timeout='150ms'")
		must(t, e)
		var pg *pgconn.PgError
		if e = op(); !errors.As(e, &pg) || pg.Code != "55P03" {
			t.Fatal("not serialized", e)
		}
		must(t, tx.Rollback(h.ctx))
	}
	key := f.NewID()
	read := begin()
	missing(read, subject, key, src)
	oldLockHeld(key)
	writer := begin()
	blocked(writer, func() error { return write(writer, key) })
	must(t, read.Commit(h.ctx))
	writer = begin()
	must(t, write(writer, key))
	oldLockHeld(key)
	read = begin()
	blocked(read, func() error {
		v, e := s.ReadCommandReceipt(dbtx.With(h.ctx, read), subject, key, src)
		if v != (payment.CommandReceipt{}) {
			t.Fatal("partial command")
		}
		return e
	})
	must(t, writer.Commit(h.ctx))
	expectRecordedPayment(t, h, s, src, subject, key, attempt, "")
	aborted := f.NewID()
	writer = begin()
	must(t, write(writer, aborted))
	must(t, writer.Rollback(h.ctx))
	read = begin()
	missing(read, subject, aborted, src)
	must(t, read.Rollback(h.ctx))
	t.Log("原命令锁两序、提交和回滚", src.Result, attempt, prepared, key, aborted)
}
