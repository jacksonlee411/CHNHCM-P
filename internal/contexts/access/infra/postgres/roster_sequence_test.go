package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5/pgconn"
)

type rosterSequenceTx328 struct {
	*timeTx326
	messages []string
	fault    string
}

func (r *rosterSequenceTx328) Exec(ctx context.Context, q string, args ...any) (pgconn.CommandTag, error) {
	r.messages = append(r.messages, q)
	r.fail = r.fault
	return r.timeTx326.Exec(ctx, q, args...)
}

func rosterState328(ctx context.Context) (*guard, *rosterSequenceTx328, context.Context) {
	now := time.Now()
	tx := &rosterSequenceTx328{timeTx326: &timeTx326{now: now}}
	g := &guard{now: now, censusChecked: true, tx: tx, sessionLife: &sessionLife{until: now.Add(time.Hour)}}
	return g, tx, dbtx.With(g.Bind(ctx), tx)
}

func TestRosterSequence328(t *testing.T) {
	const open = "savepoint x03_candidate"
	const release = "release " + open
	const drop = "rollback to " + open + "; " + release
	const next = "rollback to " + open
	for _, tc := range []struct {
		name, trials string
		want         []string
	}{
		{"all excluded", "---", []string{open, next, next, drop}},
		{"alternating", "-+-+", []string{open, next, release, open, drop, open, release}},
		{"empty before and after", "o-oo+", []string{open, next, drop, open, release}},
		{"empty retained", "-p+", []string{open, next, release, open, release}},
		{"parent after handoff", "+-oo", []string{open, release, open, drop}},
		{"parent only", "opo", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, tx, ctx := rosterState328(t.Context())
			var got, expected, released []int
			var previous a.Guard
			err := g.ReadRosterCandidates(ctx, len(tc.trials), func(c context.Context, child a.Guard, i int) (bool, error) {
				if previous == child || child == g {
					t.Fatal("试读守卫串用")
				}
				previous = child
				raw, e := dbtx.Require(c)
				if e != nil {
					return false, e
				}
				trial := raw.(*rosterTx)
				trial.OnRelease(func() { released = append(released, i) })
				kind := tc.trials[i]
				if kind == '+' || kind == '-' {
					var stamp time.Time
					if e := raw.QueryRow(c, "SELECT clock_timestamp()").Scan(&stamp); e != nil {
						return false, e
					}
					if tx.depth != 1 || !stamp.Equal(tx.now) {
						t.Fatal("独立保存点或时刻不符", i, tx.depth)
					}
				}
				keep := kind == '+' || kind == 'p'
				if keep {
					expected = append(expected, i)
				}
				return keep, nil
			}, func(i int) error {
				if tx.depth != 0 || !slices.Equal(released, expected) {
					t.Fatal("未移交锁就查姓名", i)
				}
				got = append(got, i)
				return nil
			})
			if err != nil || !slices.Equal(got, expected) || !slices.Equal(tx.messages, tc.want) || tx.depth != 0 || len(g.dependents) != len(expected) {
				t.Fatal(err, got, tx.messages, tx.depth, len(g.dependents))
			}
		})
	}
}

func TestRosterSequenceFailure328(t *testing.T) {
	for _, fault := range []string{"rollback to savepoint x03_candidate", "release savepoint x03_candidate", "savepoint x03_candidate", "expired", "canceled", "read", "publish"} {
		t.Run(fault, func(t *testing.T) {
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			g, tx, ctx := rosterState328(parent)
			tx.fault = fault
			stop := errors.New("stop")
			seen, published := 0, 0
			err := g.ReadRosterCandidates(ctx, 3, func(c context.Context, child a.Guard, i int) (bool, error) {
				seen++
				raw, e := dbtx.Require(c)
				if e != nil {
					return false, e
				}
				var stamp time.Time
				if err := raw.QueryRow(c, "SELECT clock_timestamp()").Scan(&stamp); err != nil {
					return false, err
				}
				if i == 0 {
					return false, nil
				}
				switch fault {
				case "expired":
					child.(*guard).queryChecks = append(child.(*guard).queryChecks, func(time.Time) bool { return false })
				case "canceled":
					cancel()
				case "read":
					return false, stop
				}
				return true, nil
			}, func(int) error { published++; return stop })
			want := 2
			if fault == "rollback to savepoint x03_candidate" || fault == "savepoint x03_candidate" {
				want = 1
			}
			wantPublished := 0
			if fault == "publish" {
				wantPublished = 1
			}
			if err == nil || g.ValidateUse() == nil || seen != want || published != wantPublished {
				t.Fatal(err, seen, published)
			}
			if (fault == "read" || fault == "publish") && !errors.Is(err, stop) {
				t.Fatal("首错改变", err)
			}
		})
	}
}
