package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type timeTx326 struct {
	pgx.Tx
	now   time.Time
	fail  string
	depth int
}

func (r *timeTx326) Conn() *pgx.Conn { return nil }

type reading326 struct{ time.Time }

func (r reading326) Scan(dest ...any) error {
	*dest[0].(*time.Time) = r.Time
	if len(dest) > 1 {
		*dest[1].(*time.Time) = r.Add(time.Hour)
	}
	return nil
}
func (r *timeTx326) QueryRow(context.Context, string, ...any) pgx.Row { return reading326{r.now} }
func (r *timeTx326) Exec(_ context.Context, q string, _ ...any) (tag pgconn.CommandTag, err error) {
	if a, b, ok := strings.Cut(q, "; "); ok {
		if _, err = r.Exec(context.Background(), a); err != nil {
			return tag, err
		}
		return r.Exec(context.Background(), b)
	}
	if q == r.fail {
		return tag, errors.New("savepoint operation failed")
	}
	switch q {
	case "savepoint x03_candidate":
		r.depth++
	case "rollback to savepoint x03_candidate":
	case "release savepoint x03_candidate":
		r.depth--
	default:
		return tag, errors.New("unexpected operation")
	}
	return tag, nil
}

func TestCandidateMemory326(t *testing.T) {
	at := time.Date(2025, 5, 1, 12, 0, 0, 0, f.Shanghai)
	for _, tc := range []struct {
		label string
		stop  int
		pass  bool
	}{
		{"rollback", 2, true}, {"first", 1, false}, {"last", 3, false}, {"parent", 0, false}, {"shared", 4, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			tx := &timeTx326{now: at}
			g := &guard{now: at, censusChecked: true, tx: tx, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			ctx := dbtx.With(g.Bind(t.Context()), tx)
			checks := func(i int) func(time.Time) bool {
				return func(now time.Time) bool { return tc.stop != i || !now.After(at) }
			}
			g.queryChecks = []func(time.Time) bool{checks(0), checks(4)}
			for _, i := range []int{1, 2, 3} {
				err := g.ReadCandidate(ctx, func(ctx context.Context, child a.Guard) (bool, error) {
					c := child.(*guard)
					if c.sessionLife == g.sessionLife {
						t.Fatal("shared session deadline")
					}
					c.queryChecks = append(c.queryChecks, checks(i), checks(4))
					return i != 2, nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if tx.depth != 0 {
				t.Fatal("保存点未释放", tx.depth)
			}
			tx.now = at.Add(time.Second)
			if err := g.ValidateUse(); (err == nil) != tc.pass {
				t.Fatal(err)
			}
		})
	}
	for _, stage := range []string{"parent", "child", "rollback", "release", "save"} {
		t.Run("abort-"+stage, func(t *testing.T) {
			tx := &timeTx326{now: at}
			g := &guard{now: at, censusChecked: true, tx: tx, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			ctx := dbtx.With(g.Bind(t.Context()), tx)
			if stage == "save" {
				tx.fail = "savepoint x03_candidate"
			}
			err := g.ReadCandidate(ctx, func(ctx context.Context, child a.Guard) (bool, error) {
				invalid := func(time.Time) bool { return false }
				switch stage {
				case "parent":
					g.queryChecks = []func(time.Time) bool{invalid}
				case "child":
					child.(*guard).queryChecks = []func(time.Time) bool{invalid}
				case "rollback":
					tx.fail = "rollback to savepoint x03_candidate"
				case "release":
					tx.fail = "release savepoint x03_candidate"
				}
				return false, nil
			})
			if err == nil || g.ValidateUse() == nil {
				t.Fatal("discarded failure")
			}
		})
	}
}

func TestPayrollContinuity326(t *testing.T) {
	at := time.Now().Add(time.Hour)
	cut, resume := at.Add(time.Second), at.Add(2*time.Second)
	id := f.NewID()
	target := a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}
	enterprise := f.NewID()
	intent := a.Intent{Action: "payroll.accumulator.read", Kind: "payroll-target", EnterpriseID: enterprise, Attribution: &target}
	grant := a.Grant{ID: f.NewID(), ScopeKind: "payroll_attribution", ScopeID: id, Action: intent.Action, ReadFields: []string{"amount"}, Attribution: &a.PayrollScope{Payer: a.ScopeValue{ID: target.Payer}, Definition: a.ScopeValue{ID: target.Definition}, Groups: []a.ScopeValue{{ID: target.Group}}}}
	next := grant
	next.ID = f.NewID()
	opening := grant
	opening.Action = "payroll.accumulator.opening"
	openIntent := intent
	openIntent.Action = opening.Action
	for _, tc := range []struct {
		label                 string
		firstLate, continuous bool
		from                  time.Time
	}{
		{"one second gap", false, false, resume}, {"late first use", true, true, resume}, {"same instant", false, true, cut}, {"independent", false, true, at},
	} {
		t.Run(tc.label, func(t *testing.T) {
			g := &guard{now: at, sourceEnterprise: enterprise, p: a.Principal{InstanceID: id}, windows: []timedGrant{{permission: grant, until: cut}, {permission: next, from: tc.from}, {permission: opening, from: resume}}}
			g.selectAt(at)
			outer := &guard{dependents: []*guard{g}}
			denied, err := g.Decide(t.Context(), openIntent)
			if err != nil || denied.Allowed {
				t.Fatal("opening not yet effective", err)
			}
			if !tc.firstLate {
				d, e := g.Decide(t.Context(), intent)
				if e != nil || !d.Allowed {
					t.Fatal("first read", e)
				}
			}
			if err = outer.validateUseAt(resume); (err == nil) != tc.continuous {
				t.Fatal("coverage at handover", err)
			}
			if tc.continuous {
				if denied.Allowed {
					t.Fatal("previous refusal rewritten")
				}
				g.now = resume
				d, e := g.Decide(t.Context(), intent)
				if e != nil || !d.Allowed {
					t.Fatal("read after handover", e)
				}
				d, e = g.Decide(t.Context(), openIntent)
				if e != nil || !d.Allowed {
					t.Fatal("new decision", e)
				}
			} else if outer.validateUseAt(resume.Add(time.Second)) == nil {
				t.Fatal("gap erased")
			}
		})
	}
}

func TestEmploymentContinuity326(t *testing.T) {
	at := time.Now().Add(time.Hour)
	cut, resume := at.Add(time.Second), at.Add(2*time.Second)
	term := a.QueryTerm{Assignment: f.NewID(), Person: f.NewID()}
	r := queryRule{grant: f.NewID(), scope: "enterprise", assignment: term.Assignment, action: "employment.read", fields: []string{"arrangement", "basis"}, until: &cut}
	s := r
	s.grant, s.from, s.until = f.NewID(), &resume, nil
	for _, test := range []string{"gap", "endpoint", "independent", "deny", "split"} {
		t.Run(test, func(t *testing.T) {
			rules := []queryRule{r, s}
			switch test {
			case "endpoint":
				rules[1].from = &cut
			case "independent":
				rules[1].from = nil
			case "deny":
				rules[1].from = nil
				d := s
				d.deny, d.from, d.until = true, &cut, &resume
				rules = append(rules, d)
			case "split":
				rules[1].from = nil
				rules[0].fields = []string{"arrangement"}
				rules[1].fields = []string{"basis"}
			}
			g := &guard{now: at}
			d, e := new(Store).employmentDecision(t.Context(), g, rules, "read", term, false, "basis", "arrangement")
			if e != nil || d != (test != "split") {
				t.Fatal("initial", d, e)
			}
			if !d {
				return
			}
			if err := g.validateUseAt(resume); (err == nil) != (test == "endpoint" || test == "independent") {
				t.Fatal("discontinuity", err)
			}
		})
	}
}

// A job read under a discarded lock must never reach the parent, including
// on a failed release or an interruption discovered after the read.
func TestCandidateRetainedFacts326(t *testing.T) {
	for _, mode := range []string{"keep", "discard", "error", "expired", "release"} {
		t.Run(mode, func(t *testing.T) {
			at := time.Now()
			tx := &timeTx326{now: at}
			g := &guard{now: at, censusChecked: true, tx: tx, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			if mode == "release" {
				tx.fail = "release savepoint x03_candidate"
			}
			called := 0
			err := g.ReadCandidate(dbtx.With(g.Bind(t.Context()), tx), func(ctx context.Context, child a.Guard) (bool, error) {
				inner, err := dbtx.Require(ctx)
				if err != nil {
					return false, err
				}
				child.(*guard).sourceEnterprise = "initialized"
				inner.(*candidateTx).OnRelease(func() {
					called++
					if tx.depth != 0 {
						t.Fatal("发布时保存点未释放")
					}
				})
				if mode == "error" {
					return false, errors.New("read failed")
				}
				if mode == "expired" {
					child.(*guard).queryChecks = []func(time.Time) bool{func(time.Time) bool { return false }}
				}
				return mode != "discard", nil
			})
			if (g.sourceEnterprise == "initialized") != (mode == "keep") {
				t.Fatal("企业原件未按保存点状态保留")
			}
			if (err == nil) != (mode == "keep" || mode == "discard") || (mode == "keep" && called != 1) || (mode != "keep" && called != 0) {
				t.Fatal("保留的事实或读取结果错误", called, err)
			}
		})
	}
}
