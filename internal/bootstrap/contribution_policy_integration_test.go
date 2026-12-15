//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Keep the real SQL, altering just one returned policy or one lookup key.
type policyTx135 struct {
	pgx.Tx
	kind, defect, other string
	reads               []string
	hit                 bool
	cause               error
}

func (tx *policyTx135) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if tx.defect == "mixed-uses" && len(tx.reads) > 0 && tx.reads[len(tx.reads)-1] == tx.kind && strings.Contains(q, "FROM contribution.source_purpose_use") {
		tx.hit = true
		return nil, tx.cause
	}
	if !strings.Contains(q, "FROM contribution.policy p JOIN contribution.source_record") {
		return tx.Tx.Query(ctx, q, args...)
	}
	k := args[3].(string)
	tx.reads = append(tx.reads, k)
	if tx.defect == "" || k != tx.kind {
		return tx.Tx.Query(ctx, q, args...)
	}
	if tx.defect == "mixed-query" {
		tx.hit = true
		return nil, tx.cause
	}
	if tx.defect == "mixed-uses" {
		return tx.Tx.Query(ctx, q, args...)
	}
	if tx.defect == "medical" {
		tx.hit = true
		args[3] = "medical"
		return tx.Tx.Query(ctx, q, args...)
	}
	rows, e := tx.Tx.Query(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	return policyRows135{rows, tx}, nil
}

type policyRows135 struct {
	pgx.Rows
	probe *policyTx135
}

func (r policyRows135) Scan(v ...any) error {
	if err := r.Rows.Scan(v...); err != nil {
		return err
	}
	r.probe.hit = true
	switch r.probe.defect {
	case "id":
		*v[0].(*string) = r.probe.other
	case "authority":
		*v[5].(*string) = f.NewID()
	case "deleted":
		*v[4].(*string) = "delete"
	case "short":
		*v[6].(*string) = "2025-07-02"
	case "outside":
		*v[7].(*string) = "2025-07-01"
	case "region":
		*v[10].(*string) = "BJ"
	case "future":
		*v[11].(*string) = "9999-12-31"
	case "reference":
		*v[13].(*string) = ""
	case "rate":
		**v[16].(**int) = 200
	case "lower":
		**v[14].(**int64) = 1
	case "revision":
		*v[2].(*string) = f.NewID()
	case "instance":
		*v[18].(*string) = f.NewID()
	case "obsolete":
		*v[19].(*bool) = false
	case "mixed":
		return r.probe.cause
	default:
		panic("unhandled policy probe")
	}
	return nil
}

func TestContributionPolicy135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v := c.people[0]
	const month = "2025-07"
	g := sourceGuard135{c.g, c.accounts["social"].ID, c.entity, c.accounts["housing"].ID}
	page := p.Browse{Purpose: "assignment", Person: v.person, Account: g.account, BusinessAt: month + "-01", Page: 1}
	type run func(context.Context) (any, error)
	choices := func(ctx context.Context) (any, error) { return c.s.Choices(ctx, g, page) }
	in := p.DetermineRequest{Assignment: v.main, Month: month, RequestID: f.NewID()}
	for _, r := range v.regs {
		in.Enrollments = append(in.Enrollments, r.Revision)
	}
	determine := func(ctx context.Context) (any, error) { return c.s.Determine(ctx, g, in) }
	probe := func(tx *policyTx135, fn run) (any, error) {
		var out any
		e := c.tx(func(ctx context.Context) error {
			var e error
			tx.Tx, e = dbtx.Require(ctx)
			if e != nil {
				return e
			}
			out, e = fn(dbtx.With(ctx, tx))
			return e
		})
		return out, e
	}
	reject := func(name string, fn run) {
		t.Helper()
		before := c.counts()
		for _, defect := range []string{"medical", "id", "authority", "deleted", "short", "outside", "region", "future", "reference", "rate", "lower", "revision", "instance", "obsolete", "mixed", "mixed-query", "mixed-uses"} {
			tx := &policyTx135{kind: "pension", defect: defect, other: c.policies["medical"].ID}
			if strings.HasPrefix(defect, "mixed") {
				tx.kind = "unemployment"
				first := f.Fail(409, "CONTRIBUTION_CHANGED", "synthetic")
				if defect == "mixed-query" {
					first = f.Fail(404, "CONTRIBUTION_UNAVAILABLE", "synthetic")
				}
				if defect == "mixed-uses" {
					first = f.Fail(403, "CONTRIBUTION_DENIED", "synthetic")
				}
				tx.cause = errors.Join(first, errors.New("late policy failure"))
			}
			if defect == "deleted" {
				tx.kind = "housing"
			}
			out, err := probe(tx, fn)
			var fault *f.Fault
			if !tx.hit || err == nil || p.IsAdoptionChanged(err) || !reflect.ValueOf(out).IsZero() || tx.cause != nil && !errors.Is(err, tx.cause) || !errors.As(err, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || fault.Status != 503 {
				t.Fatalf("%s %s: reads=%v hit=%t result=%v err=%v", name, defect, tx.reads, tx.hit, out, err)
			}
		}
		if c.counts() != before {
			t.Fatal(name, "ledger changed")
		}
	}
	allowed := func(out any) bool {
		for _, item := range out.(p.Page[p.Choice]).Items {
			if item.Assignment == v.main {
				return item.Capabilities["determine"].Allowed
			}
		}
		t.Fatal("missing main assignment")
		return false
	}
	control := func(fn run, expected ...string) any {
		t.Helper()
		tx := new(policyTx135)
		out, err := probe(tx, fn)
		must(t, err)
		if !slices.Equal(tx.reads, expected) {
			t.Fatal("unexpected policies", tx.reads, expected)
		}
		return out
	}
	all := []string{"housing", "injury", "medical", "pension", "unemployment"}
	if !allowed(control(choices, all...)) {
		t.Fatal("no determination capability")
	}
	page.Purpose = "person"
	control(choices)
	page.Purpose = "assignment"
	page.Assignment = v.jobs[1]
	control(choices)
	page.Assignment = ""
	g.hidden = g.housing
	if allowed(control(choices)) {
		t.Fatal("one-account determination")
	}
	g.hidden = ""
	reject("choices", choices)
	reject("initial", determine)
	c.policyOrder135(g, page, v.main)
	if !allowed(control(choices, all...)) {
		t.Fatal("capability not restored")
	}
	first := c.determine(v, month, "")
	if allowed(control(choices)) {
		t.Fatal("duplicate initial determination")
	}
	in.Expected = first.Revision
	for _, l := range c.quote(v, month).Lines {
		if l.EmployeeCents > 0 {
			c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
		}
	}
	saved := c.collect(v, month, c.quote(v, month))
	t.Logf("instance=%s request=%s policy=%s assessment=%s result=%s", c.s.Instance, in.RequestID, c.policies["pension"].Revision, first.Revision, saved.Result)
	quote := func(ctx context.Context) (any, error) {
		return c.s.Quote(ctx, p.QuoteRequest{Person: v.person, Month: month, Assignments: v.jobs, Purpose: "payroll"})
	}
	check := func(ctx context.Context) (any, error) { return false, c.s.CheckAdoption(ctx, saved.Result) }
	balance := func(q p.AssessmentQuery) run {
		return func(ctx context.Context) (any, error) { return c.s.Assessment(ctx, g, q) }
	}
	current := balance(p.AssessmentQuery{Assignment: v.main, Month: month})
	original := balance(p.AssessmentQuery{Assignment: v.main, Month: month, Revision: first.Revision})
	reject("reassessment", determine)
	reject("quote", quote)
	reject("balance", current)
	reject("adoption", check)
	control(check, all...)
	control(quote, all...)
	control(balance(p.AssessmentQuery{Person: v.person, Account: g.housing, Month: month}), "housing")
	prior := control(original)
	old := c.policies["pension"]
	next := old.SourceValue
	next.From = "2025-07-02"
	revised := c.save("policy", next, old)
	c.refused(func(ctx context.Context) error { _, e := quote(ctx); return e })
	c.refused(func(ctx context.Context) error { _, e := determine(ctx); return e })
	c.run(func(ctx context.Context) error {
		view, e := c.s.Assessment(ctx, g, p.AssessmentQuery{Person: v.person, Account: g.account, Month: month})
		if e != nil {
			return e
		}
		for _, line := range view.Items {
			if line.Kind == "pension" && line.Status == "pending" && line.AvailableCents == 0 {
				return nil
			}
		}
		return errors.New("partial month not pending")
	})
	if !reflect.DeepEqual(prior, control(original)) {
		t.Fatal("history changed")
	}
	restored := c.save("policy", old.SourceValue, revised)
	c.changed135(saved.Result)
	if !reflect.DeepEqual(prior, control(original)) {
		t.Fatal("later edition rewrote history")
	}
	t.Logf("partial=%s restored=%s counts=%v", revised.Revision, restored.Revision, c.counts())
}

// Use two actual sessions. Keep the first transaction open until PostgreSQL
// confirms that the other session is waiting for its transaction lock.
func (c *contributionCase) policyOrder135(g sourceGuard135, page p.Browse, main string) {
	t := c.t
	old := c.policies["pension"]
	short := old.SourceValue
	short.From = "2025-07-02"
	var changed p.Source
	write := func(ctx context.Context) error {
		var e error
		changed, e = c.s.Maintain(ctx, g, "policy", p.SourceCommand{Action: "correct", ID: old.ID, Expected: old.Revision, RequestID: f.NewID(), SourceValue: short})
		return e
	}
	read := func(want bool) func(context.Context) error {
		return func(ctx context.Context) error {
			got, e := c.s.Choices(ctx, g, page)
			if e != nil {
				return e
			}
			for _, v := range got.Items {
				if v.Assignment == main && v.Capabilities["determine"].Allowed == want {
					return nil
				}
			}
			return errors.New("wrong policy after lock")
		}
	}
	c.blockPolicy135(read(true), write, false)
	c.blockPolicy135(write, read(false), true)
	c.policies["pension"] = c.save("policy", old.SourceValue, changed)
	t.Logf("policy lock both orders %s -> %s -> %s", old.Revision, changed.Revision, c.policies["pension"].Revision)
}

func (c *contributionCase) blockPolicy135(first, second func(context.Context) error, commit bool) {
	t, db := c.t, c.h.f
	tx, e := db.runtime.Pool.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	var pid int
	must(t, tx.QueryRow(db.ctx, "SELECT pg_backend_pid()").Scan(&pid))
	must(t, first(dbtx.With(db.ctx, tx)))
	done := make(chan error, 1)
	go func() {
		rollback := errors.New("rollback after lock probe")
		err := c.tx(func(ctx context.Context) error {
			if e := second(ctx); e != nil {
				return e
			}
			return rollback
		})
		if err == rollback {
			err = nil
		}
		done <- err
	}()
	deadline := time.Now().Add(4 * time.Second)
	for db.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid))", pid) == 0 {
		select {
		case err := <-done:
			t.Fatal("did not wait for policy lock", err)
		default:
		}
		if time.Now().After(deadline) {
			tx.Rollback(db.ctx)
			t.Fatal("no blocked policy session", <-done)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if commit {
		must(t, tx.Commit(db.ctx))
	} else {
		must(t, tx.Rollback(db.ctx))
	}
	must(t, <-done)
}

// Before commit the pension policy is too short. After commit the new
// housing account is hidden. Neither state authorizes determination.
func TestContributionPolicyScope135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v := c.people[0]
	full, h1 := c.policies["pension"], c.accounts["housing"]
	cut := full.SourceValue
	cut.From = "2025-07-02"
	short := c.save("policy", cut, full)
	var old p.Source
	for _, reg := range v.regs {
		if reg.Enrollment.Kind == "housing" {
			old = reg
		}
	}
	guard := *c.g
	g := sourceGuard135{&guard, c.accounts["social"].ID, c.entity, h1.ID}
	page := p.Browse{Purpose: "assignment", Person: v.person, Account: g.account, BusinessAt: "2025-07-01", Page: 1}
	read := func(want bool, n int) func(context.Context) error {
		return func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe := &policyTx135{Tx: tx}
			got, e := c.s.Choices(dbtx.With(ctx, probe), g, page)
			if e != nil {
				return e
			}
			for _, item := range got.Items {
				if item.ID == v.main && item.Capabilities["determine"].Allowed == want && len(probe.reads) == n {
					return nil
				}
			}
			return errors.New("wrong account capability or policy read count")
		}
	}
	c.run(read(false, 4))
	write := func(ctx context.Context) error {
		save := func(kind, op string, prior p.Source, value p.SourceValue) p.Source {
			got, err := c.s.Maintain(ctx, c.g, kind, p.SourceCommand{Action: op, ID: prior.ID, Expected: prior.Revision, SourceValue: value, RequestID: f.NewID()})
			if err != nil {
				t.Fatal(kind, op, err)
			}
			return got
		}
		save("enrollment", "delete", old, p.SourceValue{})
		next := h1.SourceValue
		next.From = "2025-08-01"
		save("account", "correct", h1, next)
		july := h1.SourceValue
		july.Until = next.From
		input := *july.Account
		input.Code = "SH-H2"
		july.Account = &input
		h2 := save("account", "create", p.Source{}, july)
		reg := old.SourceValue
		reg.Until = july.Until
		row := *reg.Enrollment
		row.Account, row.AccountVersion, row.IncomeSource = h2.ID, h2.Revision, ""
		reg.Enrollment = &row
		replaced := save("enrollment", "create", p.Source{}, reg)
		save("policy", "correct", short, full.SourceValue)
		guard.hidden = h2.ID
		t.Logf("account=%s -> %s enrollment=%s -> %s", h1.ID, h2.ID, old.Revision, replaced.Revision)
		return nil
	}
	c.blockPolicy135(write, read(false, 0), true)
	c.run(read(false, 0))
	g.housing, guard.hidden = guard.hidden, ""
	c.run(read(true, 5))
	if c.counts()[0] != 0 {
		t.Fatal("capability created an obligation")
	}
}
