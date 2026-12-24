package postgres

import (
	"context"
	"errors"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type deskPeriodTx327 struct {
	pgx.Tx
	reads int
}

func (tx *deskPeriodTx327) Query(context.Context, string, ...any) (pgx.Rows, error) {
	tx.reads++
	return nil, pgx.ErrNoRows
}

func TestDeskPeriodBoundaries327(t *testing.T) {
	tx := new(deskPeriodTx327)
	other := new(deskPeriodTx327)
	u := &unit{tx: tx}
	ctx := withDeskPeriods(t.Context(), u)
	desk := lockedDeskPeriods(ctx, u)
	id := f.NewID()
	may := f.Period{From: "2025-05-01", Until: "2025-06-01"}
	june := f.Period{From: "2025-06-01", Until: "2025-07-01"}
	key := choiceGroupKey{id, may}
	desk.groups[key] = []groupWindow{{span: may}}
	desk.memberships[key] = []membershipWindow{{span: may}}
	store := new(Store)
	check := func(ctx context.Context, u *unit, id string, span f.Period, same bool) {
		t.Helper()
		members, e1 := store.membershipWindows(ctx, u, id, span)
		groups, e2 := store.groupWindows(ctx, u, id, span)
		if same {
			if e1 != nil || e2 != nil || len(members) != 1 || len(groups) != 1 || members[0].span != may || groups[0].span != may {
				t.Fatal("同次工作台已锁期间应可复用", e1, e2)
			}
		} else if !errors.Is(e1, pgx.ErrNoRows) || !errors.Is(e2, pgx.ErrNoRows) {
			t.Fatal("跨工作台、任职、薪资组、期间或事务复用了原件", e1, e2)
		}
	}
	check(ctx, u, id, may, true)
	check(ctx, u, id, june, false)
	check(ctx, u, f.NewID(), may, false)
	check(withDeskPeriods(ctx, u), u, id, may, false)
	check(t.Context(), u, id, may, false)
	copyUnit := *u
	check(ctx, &copyUnit, id, may, false)
	copyUnit.tx = other
	check(ctx, &copyUnit, id, may, false)
	u.tx = other
	check(ctx, u, id, may, false)
	u.tx = tx
	check(ctx, u, id, may, true)
	if tx.reads != 10 || other.reads != 4 || len(desk.groups) != 1 || len(desk.memberships) != 1 {
		t.Fatal("失败的独立读取留下复用资料", tx.reads, other.reads)
	}
}
