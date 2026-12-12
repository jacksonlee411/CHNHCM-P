//go:build integration

package bootstrap_test

import (
	"context"
	"testing"

	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestSamePayPerson321(t *testing.T) {
	type M = map[string]any
	x := newOrderFixture(t, "secondary")
	fx, b := x.h.f, x.h.b
	ctx := fx.ctx
	side := x.secondary(x.dep)
	person := b.call("POST", "/api/v1/persons", M{
		"submissionId": f.NewID(), "name": "联算对照乙",
		"primaryDocument": M{"kind": "passport", "number": "SYN-PAY321"},
	}, "", 200)["id"].(string)
	other := b.call("POST", "/api/v1/hires", M{"person": person, "employer": x.entity,
		"department": x.dep, "job": x.job, "arrival": "2027-04-01", "notice": "另一人独立任用"},
		f.NewID(), 200)["assignment"].(string)
	exit := func(id, action, day string) M {
		return b.call("POST", "/api/v1/assignments/"+id+"/"+action, M{
			"expectedSourceVersion": x.view(id, day)["sourceVersion"], "date": day, "meaning": "last-active", "notice": "按原通知结束"},
			f.NewID(), 200)
	}
	exit(side, "end", "2027-07-15")
	left := exit(x.main, "leave", "2027-08-31")
	decision := f.NewID()
	elected := b.call("POST", "/api/v1/appointment-decisions", M{
		"source": decision, "number": "联算再聘321", "roster": false,
		"rows": []M{{"person": x.person, "arrival": "2027-10-01"}},
	}, f.NewID(), 200)
	next := b.call("POST", "/api/v1/hires", M{
		"person": x.person, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": "2027-10-01",
		"rehireOf": M{"action": left["action"], "revision": left["revision"]},
		"decision": M{"source": decision, "version": elected["version"]},
	}, f.NewID(), 200)["assignment"].(string)
	if next == x.main || next == side || x.view(side, "2027-07-16")["state"] != nil {
		t.Fatal("expected distinct hire terms and an ended secondary assignment")
	}

	var matcher public.PayPersonMatcher = &staffdb.Store{Instance: fx.instance}
	check := func(bound context.Context, owner public.PayPersonMatcher, want bool, ids ...string) {
		t.Helper()
		got, err := owner.SamePayPerson(bound, ids)
		must(t, err)
		if got != want {
			t.Fatalf("assignments %v: same person = %v, want %v", ids, got, want)
		}
	}
	fail := func(bound context.Context, ids ...string) {
		t.Helper()
		if same, err := matcher.SamePayPerson(bound, ids); err == nil || same {
			t.Fatalf("transaction failure was lost: same=%v, error=%v", same, err)
		}
	}
	fail(ctx, x.main)
	fail(ctx)
	tx, err := fx.runtime.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	must(t, err)
	defer tx.Rollback(ctx)
	bound := dbtx.With(ctx, tx)
	check(bound, matcher, true, side)
	check(bound, matcher, true, x.main, side, next)
	check(bound, matcher, true, next, side, x.main)
	check(bound, matcher, false)
	check(bound, matcher, false, x.main, side, side)
	check(bound, matcher, false, x.main, "")
	check(bound, matcher, false, x.main, x.main[:35])
	for _, id := range []string{other, f.NewID()} {
		check(bound, matcher, false, x.main, side, id)
		check(bound, matcher, false, id, side, x.main)
	}
	var locks int
	must(t, tx.QueryRow(ctx, "SELECT count(*) FROM pg_locks WHERE pid=pg_backend_pid() AND locktype='advisory'").Scan(&locks))
	if locks != 0 {
		t.Fatalf("unexpected advisory locks %d", locks)
	}
	must(t, tx.Rollback(ctx))
	fail(bound, x.main)
	t.Logf("321 主岗 %s，已结束兼岗 %s，再聘 %s，另一人 %s，当前事务咨询锁 %d", x.main, side, next, other, locks)

	// Synthetic, rollback-only identity in another instance of this same
	// database. Reuse the local person ID to catch partial or unscoped reads.
	tenant, foreign := f.NewID(), f.NewID()
	seed, err := fx.admin.Begin(ctx)
	must(t, err)
	defer seed.Rollback(ctx)
	insert := func(sql string, args ...any) {
		t.Helper()
		tag, err := seed.Exec(ctx, sql, args...)
		must(t, err)
		if tag.RowsAffected() != 1 {
			t.Fatalf("expected one identity fixture, got %d", tag.RowsAffected())
		}
	}
	insert(`INSERT INTO staffing.employment_record(instance_id,person_id,record_number) VALUES($1,$2,0)`, tenant, x.person)
	insert(`INSERT INTO staffing.employment(instance_id,id,person_id,employer_id,relationship,period)
        SELECT $1,id,person_id,employer_id,relationship,period FROM staffing.employment WHERE instance_id=$2 AND id=$3`, tenant, fx.instance, x.hire["employment"])
	insert(`INSERT INTO staffing.assignment(instance_id,id,employment_id,department_id,job_id,person_id,record_number,period)
        SELECT $1,$2,employment_id,department_id,job_id,person_id,record_number,period
        FROM staffing.assignment WHERE instance_id=$3 AND id=$4`, tenant, foreign, fx.instance, x.main)
	uncommitted := dbtx.With(ctx, seed)
	check(uncommitted, &staffdb.Store{Instance: tenant}, true, foreign)
	check(uncommitted, matcher, false, foreign)
	check(uncommitted, matcher, false, foreign, x.main)
	check(uncommitted, matcher, false, x.main, foreign)
	must(t, seed.Rollback(ctx))
	t.Logf("321 跨实例任职 %s 仅本事务所属实例命中，夹具已回滚", foreign)
}
