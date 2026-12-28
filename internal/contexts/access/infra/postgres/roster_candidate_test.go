package postgres

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"reflect"
	"testing"
	"time"
)

func readSingleRoster328(g *guard, ctx context.Context, read func(context.Context, a.Guard) (bool, error)) error {
	return g.ReadRosterCandidates(ctx, 1, func(c context.Context, child a.Guard, _ int) (bool, error) { return read(c, child) }, func(int) error { return nil })
}

func TestRosterSavepoint327(t *testing.T) {
	at := time.Now()
	for _, tc := range []struct {
		name            string
		sql, keep, fail bool
	}{
		{"exclude", false, false, false}, {"retain", false, true, false},
		{"new job retained", true, true, false}, {"new job discarded", true, false, false},
		{"save failed", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := &timeTx326{now: at}
			if tc.fail {
				parent.fail = "savepoint x03_candidate"
			}
			g := &guard{now: at, censusChecked: true, tx: parent, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			ctx := dbtx.With(g.Bind(t.Context()), parent)
			var pending pgx.Tx
			transferred := false
			err := readSingleRoster328(g, ctx, func(inner context.Context, child a.Guard) (bool, error) {
				tx, _ := dbtx.From(inner)
				pending = tx
				r := tx.(*rosterTx)
				if parent.depth != 0 || !r.IsSavepointOf(parent) {
					t.Fatal("未用数据库即建保存点或父事务不符")
				}
				for _, other := range []pgx.Tx{parent, &rosterTx{point: r.point}, &rosterTx{point: &candidateTx{Tx: &timeTx326{}}}} {
					if _, e := queryGuard(inner, other, ""); e == nil {
						t.Fatal("串用其他事务")
					}
				}
				if _, e := queryGuard(inner, tx, ""); e != nil {
					t.Fatal(e)
				}
				if _, e := queryGuard(ctx, tx, ""); e == nil {
					t.Fatal("父守卫串用子事务")
				}
				r.OnRelease(func() {
					if parent.depth != 0 {
						t.Fatal("过早移交")
					}
					transferred = true
				})
				if tc.sql {
					for range 2 {
						var stamp time.Time
						e := tx.QueryRow(inner, "SELECT clock_timestamp()").Scan(&stamp)
						if e != nil {
							return false, e
						}
						if parent.depth != 1 || !stamp.Equal(at) {
							t.Fatal("未先建立唯一保存点")
						}
					}
				}
				child.(*guard).queryChecks = append(child.(*guard).queryChecks, func(now time.Time) bool { return now.Equal(at) })
				return tc.keep, nil
			})
			if (err != nil) != tc.fail || parent.depth != 0 || transferred != (tc.keep && !tc.fail) {
				t.Fatal(err, parent.depth, transferred)
			}
			if _, e := pending.Exec(ctx, "savepoint x03_candidate"); e != pgx.ErrTxClosed {
				t.Fatal("试读完成后仍接受调用")
			}
			parent.now = at.Add(time.Second)
			if (g.ValidateUse() != nil) != (tc.keep || tc.fail) {
				t.Fatal("未保留有效试读依赖或丢弃后仍有依赖")
			}
		})
	}
}

// The release of a real savepoint, not just a positive business decision,
// determines whether a subsequent employee can use these department locks.
func TestRosterDepartments327(t *testing.T) {
	for _, fail := range []bool{false, true} {
		at := time.Now()
		parent := &timeTx326{now: at}
		g := &guard{now: at, censusChecked: true, tx: parent, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
		outer := dbtx.With(g.Bind(t.Context()), parent)
		calls := 0
		s := &Store{DepartmentLineage: func(ctx context.Context, id, day string) ([]string, error) {
			calls++
			tx, _ := dbtx.From(ctx)
			var stamp time.Time
			if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&stamp); err != nil {
				return nil, err
			}
			if id == "A" {
				return []string{"A"}, nil
			}
			return []string{"B", "A"}, nil
		}}
		scope := &a.PayScope{Departments: []a.ScopeValue{{ID: "B", Children: true}}}
		check := func(day, dept string, keep bool, expected int) {
			t.Helper()
			err := readSingleRoster328(g, outer, func(ctx context.Context, child a.Guard) (bool, error) {
				allowed, e := s.matchesResponsibility(ctx, child.(*guard), scope, a.QueryTerm{CurrentDay: day, CurrentDepartment: dept})
				if e != nil || allowed != (dept == "B") {
					t.Fatal("部门与下级范围不符", e, allowed)
				}
				return keep, nil
			})
			if (err != nil) != (parent.fail != "") || calls != expected {
				t.Fatal("路径查阅数或释放不符", err, calls, expected)
			}
		}
		const day = "2025-05-01"
		check(day, "B", false, 1)
		if fail {
			parent.fail = "release savepoint x03_candidate"
		}
		check(day, "B", true, 2)
		if fail {
			if len(g.departmentPaths) != 0 {
				t.Fatal("未能释放保存点却移交了部门路径")
			}
			continue
		}
		check(day, "B", true, 2)
		check(day, "A", false, 2)
		check("2025-05-02", "B", true, 3)
	}
}

func TestRosterWindows327(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cut, resume := at.Add(time.Second), at.Add(2*time.Second)
	id, enterprise := f.NewID(), f.NewID()
	target := a.PayrollAttribution{Payer: f.NewID(), Definition: f.NewID(), Group: f.NewID()}
	intent := a.Intent{Action: "payroll.accumulator.read", Kind: "payroll-target", EnterpriseID: enterprise, Attribution: &target}
	pay := a.Grant{ID: f.NewID(), Action: intent.Action, ScopeKind: "payroll_attribution", ScopeID: id, ReadFields: []string{"amount"}, Attribution: &a.PayrollScope{Payer: a.ScopeValue{ID: target.Payer}, Definition: a.ScopeValue{ID: target.Definition}, Groups: []a.ScopeValue{{ID: target.Group}}}}
	next := pay
	next.ID = f.NewID()
	other := timedGrant{permission: a.Grant{ID: f.NewID(), Action: "worktime.attendance"}, until: cut}
	for _, tc := range []struct {
		name       string
		windows    []timedGrant
		late, pass bool
	}{
		{"other purpose", []timedGrant{{permission: pay}}, false, true},
		{"handover", []timedGrant{{permission: pay, until: cut}, {permission: next, from: cut}}, false, true},
		{"gap", []timedGrant{{permission: pay, until: cut}, {permission: next, from: resume}}, false, false},
		{"expires", []timedGrant{{permission: pay, until: cut}}, false, false},
		{"first use after start", []timedGrant{{permission: pay, until: at}, {permission: next, from: resume}}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &timeTx326{now: at}
			g := &guard{now: at, sourceEnterprise: enterprise, p: a.Principal{InstanceID: id}, censusChecked: true, tx: tx, sessionLife: &sessionLife{until: at.Add(time.Hour)}, windows: append([]timedGrant{other}, tc.windows...)}
			g.selectAt(at)
			ctx := dbtx.With(g.Bind(t.Context()), tx)
			if tc.late {
				tx.now = resume
			}
			err := readSingleRoster328(g, ctx, func(c context.Context, trial a.Guard) (bool, error) {
				child := trial.(*guard)
				if !reflect.DeepEqual(child.windows, tc.windows) {
					t.Fatal("名册丢失工资时段或沿用了其他用途")
				}
				d, e := trial.Decide(c, intent)
				if e != nil || !d.Allowed {
					t.Fatal("首次查累计", e)
				}
				if tc.name == "other purpose" && tx.depth != 0 {
					t.Fatal("出勤到期导致工资试读建保存点")
				}
				return true, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(g.windows, append([]timedGrant{other}, tc.windows...)) {
				t.Fatal("父事务授权发生改变")
			}
			err = g.ReadCandidate(ctx, func(_ context.Context, trial a.Guard) (bool, error) {
				if !reflect.DeepEqual(trial.(*guard).windows, g.windows) {
					t.Fatal("普通试读丢失其他用途")
				}
				return false, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			tx.now = resume
			if err = g.ValidateUse(); (err == nil) != tc.pass {
				t.Fatal("等待期间工资授权连续性判定不符", err)
			}
		})
	}
}
