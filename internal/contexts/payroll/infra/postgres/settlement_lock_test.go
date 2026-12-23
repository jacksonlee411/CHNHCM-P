package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Stop at the second assignment. No staff lookup or permission decision
// may intervene between acquiring the two locks, even on an old receipt.
type termOrder327 struct {
	pgx.Tx
	keys []string
	stop error
}

func (tx *termOrder327) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if sql != "SELECT pg_advisory_xact_lock(hashtextextended($1,0))" {
		return pgconn.CommandTag{}, errors.New("预期先按序锁定任职")
	}
	tx.keys = append(tx.keys, args[0].(string))
	if len(tx.keys) >= 2 {
		return pgconn.CommandTag{}, tx.stop
	}
	return pgconn.CommandTag{}, nil
}

func TestRegularPriorTermOrder327(t *testing.T) {
	s := &Store{Instance: "instance"}
	a := p.Trial{Assignment: "00000000-0000-4000-8000-000000000001"}
	b := p.Trial{Assignment: "00000000-0000-4000-8000-000000000002"}
	for _, old := range [][]p.Trial{{b}, {b, a}, {a, b}} {
		tx := &termOrder327{stop: errors.New("已取齐")}
		ctx := dbtx.With(context.Background(), tx)
		u := &unit{tx: tx, action: "settlement", reviewHistory: map[string]p.Settlement{"old": {ID: "old", Trials: old}}}
		err := s.authorizeSettlement(ctx, u, p.Settlement{Previous: "old", Trials: []p.Trial{b, a}}, true, true)
		if !errors.Is(err, tx.stop) || !slices.Equal(tx.keys, []string{"base-pay/term/instance/" + a.Assignment, "base-pay/term/instance/" + b.Assignment}) {
			t.Fatalf("前件与本次任职锁次序 %v %v", tx.keys, err)
		}
	}
}
