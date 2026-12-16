//go:build integration

package bootstrap_test

import (
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"strings"
	"testing"
	"time"
)

type payrollPeriodProbe321 struct {
	pgx.Tx
	defect string
	cause  error
	hit    bool
}

func (tx *payrollPeriodProbe321) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if !strings.Contains(q, "FROM staffing.assignment_publication p") {
		return tx.Tx.Query(ctx, q, args...)
	}
	switch tx.defect {
	case "unpublished":
		q = strings.Replace(q, "WHERE p.instance_id", "WHERE false AND p.instance_id", 1)
	case "exit-only":
		q = strings.Replace(q, "WHERE m.instance_id", "WHERE a.kind<>'Leave' AND m.instance_id", 1)
	case "member":
		q = strings.Replace(q, "WHERE m.instance_id", "WHERE false AND m.instance_id", 1)
	case "first":
		q += " OFFSET 1"
	case "last":
		q += " LIMIT 2"
	case "middle":
		q = strings.Replace(q, "ORDER BY lower(d.period)", "AND lower(d.period)<>date '2027-07-15' ORDER BY lower(d.period)", 1)
	default:
		rows, err := tx.Tx.Query(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		return &payrollPeriodRows321{Rows: rows, tx: tx}, nil
	}
	tx.hit = true
	return tx.Tx.Query(ctx, q, args...)
}

type payrollPeriodRows321 struct {
	pgx.Rows
	tx *payrollPeriodProbe321
	n  int
}

func (r *payrollPeriodRows321) Scan(v ...any) error {
	if err := r.Rows.Scan(v...); err != nil {
		return err
	}
	r.n++
	if r.n == 2 {
		r.tx.hit = true
		switch r.tx.defect {
		case "overlap":
			*v[9].(*string) = "2027-07-14"
		case "source":
			*v[2].(*string) = f.NewID()
		case "employment":
			*v[3].(*string) = f.NewID()
		default:
			return r.tx.cause
		}
	}
	return nil
}

func TestOriginalPayrollPeriods321(t *testing.T) {
	x := newOrderFixture(t, "secondary", "transfer")
	db := x.h.f
	src := &staffdb.Store{Instance: db.instance}
	side := x.secondary(x.dep)
	const start = "2027-07-01"
	version := func(id string) string { return x.view(id, start)["sourceVersion"].(string) }
	full := f.Period{From: start, Until: "2027-08-01"}
	initial, peer := version(x.main), version(side)
	read := func(person, id, ver string, span f.Period, ok bool, probe *payrollPeriodProbe321) []st.StatutoryPeriod {
		t.Helper()
		tx, err := db.runtime.Pool.BeginTx(db.ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		must(t, err)
		defer tx.Rollback(db.ctx)
		ctx := dbtx.With(db.ctx, tx)
		if probe != nil {
			probe.Tx = tx
			ctx = dbtx.With(db.ctx, probe)
		}
		got, err := src.OriginalPayrollPeriods(ctx, person, id, ver, span)
		if !ok {
			if got != nil || err == nil || probe != nil && (!probe.hit || probe.cause != nil && !errors.Is(err, probe.cause)) {
				t.Fatal("invalid original", probe, got, err)
			}
			return nil
		}
		must(t, err)
		if len(got) == 0 || got[0].From != span.From || got[len(got)-1].Until != span.Until {
			t.Fatal("partial span", got)
		}
		for _, s := range got {
			if s.Person != x.person || s.Assignment != id || s.Source != ver || s.Employer != x.entity || s.Employment != x.hire["employment"] {
				t.Fatal("wrong publication", s)
			}
		}
		return got
	}
	valid := func(id, ver string, span f.Period) []st.StatutoryPeriod {
		return read(x.person, id, ver, span, true, nil)
	}
	if got, e := src.OriginalPayrollPeriods(db.ctx, x.person, x.main, initial, full); got != nil || e == nil {
		t.Fatal("no transaction")
	}
	read(f.NewID(), x.main, initial, full, false, nil)
	read(x.person, side, initial, full, false, nil)
	read(x.person, x.main, peer, full, false, nil)
	read(x.person, x.main, f.NewID(), full, false, nil)
	read(x.person, x.main, initial, f.Period{From: start}, false, nil)
	x.write(x.main, "location-changes", "2027-07-15", orderInput{"location": x.locations[1]}, 200)
	moved := version(x.main)
	two := valid(x.main, moved, full)
	if len(two) != 2 || two[0].Location != x.locations[0] || two[1].Location != x.locations[1] || two[0].Until != "2027-07-15" || two[1].From != two[0].Until {
		t.Fatal("location", two)
	}
	for _, ver := range []string{initial, moved} {
		early := valid(x.main, ver, f.Period{From: start, Until: "2027-07-10"})
		if len(early) != 1 || early[0].Location != x.locations[0] {
			t.Fatal(early)
		}
	}
	x.write(x.main, "location-changes", "2027-07-18", orderInput{"location": x.locations[2]}, 200)
	final := version(x.main)
	before := x.totals()
	for _, d := range []string{"unpublished", "member", "first", "middle", "last", "overlap", "source", "employment", "mixed"} {
		p := &payrollPeriodProbe321{defect: d}
		if d == "mixed" {
			p.cause = errors.Join(f.Fail(404, "STAFFING", "test"), errors.New("late failure"))
		}
		read(x.person, x.main, final, full, false, p)
	}
	if got := valid(x.main, final, full); len(got) != 3 || got[2].Location != x.locations[2] || before != x.totals() {
		t.Fatal("recovery", got)
	}
	l := lifecycleSample{x.assignmentFixture}
	left := l.exit(x.main, "leave", "2027-07-22", "first-inactive", 200)
	old := []string{version(x.main), version(side)}
	dep := x.department("D321R")
	x.write(x.main, "transfers", "2027-07-20", orderInput{"job": x.job, "department": dep, "insert": true, "notice": "追录离职前的调动"}, 200)
	before = x.totals()
	for i, id := range []string{x.main, side} {
		head := version(id)
		if old[i] == head {
			t.Fatal("no exit restatement", id)
		}
		if id == x.main {
			read(x.person, id, head, f.Period{From: start, Until: "2027-07-22"}, false, &payrollPeriodProbe321{defect: "exit-only"})
		}
		for _, ver := range []string{old[i], head} {
			rows := valid(id, ver, f.Period{From: start, Until: "2027-07-22"})
			if rows[0].TermUntil != "2027-07-22" {
				t.Fatal("exit boundary", rows)
			}
			read(x.person, id, ver, f.Period{From: start, Until: "2027-07-23"}, false, nil)
		}
		if got := valid(id, []string{initial, peer}[i], full); len(got) != 1 || got[0].TermUntil != "" {
			t.Fatal("rewrote original", got)
		}
		t.Logf("id=%s exit=%s changed=%s", id, old[i], head)
	}
	if before != x.totals() {
		t.Fatal("read modified action, publication or event")
	}
	t.Logf("instance=%s person=%s initial=%s peer=%s move=%s final=%s leave=%s", db.instance, x.person, initial, peer, moved, final, left["action"])
}

func TestOriginalPayrollCancellation321(t *testing.T) {
	arrival := time.Now().In(f.Shanghai).AddDate(0, 2, 0)
	day := arrival.Format(time.DateOnly)
	fixture := setupDatedAssignment(t, day, "原件撤销样本")
	x := orderFixture{fixture, fixture.hire["assignment"].(string)}
	db := x.h.f
	version := func() string { return x.view(x.main, day)["sourceVersion"].(string) }
	old := version()
	x.h.b.call("POST", "/api/v1/employment-actions/"+x.hire["action"].(string)+"/cancel", orderInput{"revision": x.hire["revision"], "reason": "未开始的聘任撤回"}, f.NewID(), 200)
	current := version()
	tx, e := db.runtime.Pool.BeginTx(db.ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	must(t, e)
	defer tx.Rollback(db.ctx)
	src := &staffdb.Store{Instance: db.instance}
	read := func(v string) ([]st.StatutoryPeriod, error) {
		return src.OriginalPayrollPeriods(dbtx.With(db.ctx, tx), x.person, x.main, v, f.Period{From: day, Until: arrival.AddDate(0, 1, 0).Format(time.DateOnly)})
	}
	if got, e := read(current); got != nil || e == nil {
		t.Fatal("cancelled", got, e)
	}
	if got, e := read(old); len(got) != 1 || e != nil {
		t.Fatal("before cancellation", got, e)
	}
	t.Logf("hire=%s cancelled=%s", old, current)
}

func TestOriginalPayrollVacancy321(t *testing.T) {
	c := newContributionAt135(t, "2025-06-01")
	v := c.people[0]
	src := c.s.Posts.(st.OriginalPayrollSources)
	period := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	version := func(id string) string {
		return c.h.b.call("GET", "/api/v1/assignments/"+id+"?businessAt=2025-06-30", nil, "", 200)["sourceVersion"].(string)
	}
	before := []string{version(v.main), version(v.jobs[1])}
	for i, id := range []string{v.jobs[1], v.main} {
		c.h.b.call("POST", "/api/v1/assignments/"+id+[]string{"/end", "/leave"}[i], planBody{"date": period.From, "meaning": "first-inactive", "expectedSourceVersion": version(id), "notice": "原工资段追溯全退"}, f.NewID(), 200)
	}
	for i, id := range []string{v.main, v.jobs[1]} {
		head := version(id)
		c.run(func(ctx context.Context) error {
			if got, e := src.OriginalPayrollPeriods(ctx, v.person, id, head, period); got != nil || e == nil {
				t.Fatal("inactive", got, e)
			}
			got, e := src.OriginalPayrollPeriods(ctx, v.person, id, before[i], period)
			if e == nil && (len(got) != 1 || got[0].Source != before[i] || got[0].Period != period || got[0].Assignment != id) {
				t.Fatal("lost old payroll period", got)
			}
			return e
		})
		t.Logf("person=%s assignment=%s original=%s inactive=%s", v.person, id, before[i], head)
	}
}
