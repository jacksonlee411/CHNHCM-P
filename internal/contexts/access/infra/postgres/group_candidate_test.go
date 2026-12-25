package postgres

import (
	"context"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type groupClock328 struct {
	timeTx326
	observed int
}

func (v *groupClock328) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	if q == validateSessionSQL {
		v.observed++
	}
	return v.timeTx326.QueryRow(ctx, q, args...)
}

func TestGroupCandidates328(t *testing.T) {
	for _, scenario := range []string{"mixed", "denied expired", "retained expired", "database", "error"} {
		t.Run(scenario, func(t *testing.T) {
			at := time.Now()
			db := &groupClock328{timeTx326: timeTx326{now: at}}
			g := &guard{now: at, censusChecked: true, tx: db, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			ctx := dbtx.With(g.Bind(t.Context()), db)
			var first pgx.Tx
			count := 0
			err := g.ReadGroupCandidates(ctx, 100, func(inner context.Context, c a.Guard, i int) (bool, error) {
				tx, _ := dbtx.From(inner)
				if i == 0 {
					first = tx
				} else if _, e := first.Exec(ctx, "savepoint x03_candidate"); e != pgx.ErrTxClosed {
					t.Fatal("已结束的试读仍能执行")
				}
				keep := i%2 == 0
				last := at.Add(time.Hour)
				if i == 0 && scenario == "retained expired" || i == 1 && scenario == "denied expired" {
					last = at
				}
				child := c.(*guard)
				child.queryChecks = append(child.queryChecks, func(now time.Time) bool {
					count++
					return !now.After(last)
				})
				if i == 77 {
					db.now = at.Add(time.Second)
					switch scenario {
					case "database":
						var stamp time.Time
						if e := tx.QueryRow(inner, "SELECT clock_timestamp()").Scan(&stamp); e != nil || db.depth != 1 {
							t.Fatal(e, db.depth)
						}
					case "error":
						return false, context.Canceled
					}
				}
				return keep, nil
			})
			if scenario == "mixed" || scenario == "database" {
				want := 1
				if scenario == "database" {
					want++
				}
				if err != nil || count != 100 || len(g.dependents) != 50 || db.observed != want || db.depth != 0 {
					t.Fatal(err, count, len(g.dependents), db.observed, db.depth)
				}
				if e := g.ValidateUse(); e != nil || count != 150 {
					t.Fatal("只保留同意项的复核", e, count)
				}
			} else if err == nil || g.ValidateUse() == nil {
				t.Fatal("未中断整次读取")
			}
		})
	}
}
