package postgres

import (
	"context"
	"errors"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type deskTestTx struct {
	pgx.Tx
	reads int
}
type missingDeskAssignment struct{}

func (missingDeskAssignment) Scan(...any) error { return pgx.ErrNoRows }
func (tx *deskTestTx) QueryRow(context.Context, string, ...any) pgx.Row {
	tx.reads++
	return missingDeskAssignment{}
}

type deskChildTx struct{ *deskTestTx }

func (tx *deskChildTx) IsSavepointOf(other pgx.Tx) bool { return tx.deskTestTx == other }

func TestDeskReadScope327(t *testing.T) {
	parent := new(deskTestTx)
	store := new(Store)
	id, who, enterprise, actor, dep := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	const today = "2025-08-01"
	plain := dbtx.With(t.Context(), parent)
	ctx := store.DeskPayReads(plain, enterprise, actor, today)
	first := ctx.Value(deskPayKey{}).(*deskPayReads)
	if _, e := store.PayAssignment(ctx, enterprise, actor, id, today, today, false); !errors.Is(e, st.PayAssignmentAbsent) || len(first.identities) != 0 || len(first.jobs) != 0 || len(first.placement) != 0 {
		t.Fatal("缺少任职时留下资料", e)
	}
	first.identities[id] = payIdentity{Assignment: id, SourceVersion: f.NewID(), Person: who, Period: f.Period{From: "2024-01-01"}}
	first.placement[id] = currentPlacement{department: dep}
	var decisions int
	store.EmploymentQuery = func(_ context.Context, tx pgx.Tx, subject, action string, q a.QueryTerm, writing bool, fields ...string) (bool, error) {
		if tx != parent || subject != actor || action != "read" || q.Assignment != id || q.Person != who || q.CurrentDepartment != dep || q.CurrentDay != today || writing {
			t.Fatal("任职授权范围改变")
		}
		decisions++
		return false, nil
	}
	for _, day := range []string{"2025-07-01", today} {
		if _, e := store.PayAssignment(ctx, enterprise, actor, id, day, today, false); !errors.Is(e, st.PayAssignmentDenied) {
			t.Fatal("已有任职依据仍须逐次核权", e)
		}
	}
	other := new(deskTestTx)
	for _, tc := range []struct {
		c              context.Context
		s              *Store
		org, user, day string
		write          bool
	}{
		{plain, store, enterprise, actor, today, false},
		{store.DeskPayReads(plain, enterprise, actor, today), store, enterprise, actor, today, false},
		{dbtx.With(ctx, other), store, enterprise, actor, today, false},
		{dbtx.With(ctx, &deskChildTx{parent}), store, enterprise, actor, today, false},
		{ctx, new(Store), enterprise, actor, today, false},
		{ctx, store, f.NewID(), actor, today, false},
		{ctx, store, enterprise, f.NewID(), today, false},
		{ctx, store, enterprise, actor, "2025-08-02", false},
		{ctx, store, enterprise, actor, today, true},
	} {
		if _, e := tc.s.PayAssignment(tc.c, tc.org, tc.user, id, today, tc.day, tc.write); !errors.Is(e, st.PayAssignmentAbsent) {
			t.Fatal("在其他读取范围采用工作台资料", e)
		}
	}
	_, e := store.payAssignment(ctx, enterprise, actor, id, today, today, false, func(a.QueryTerm, string) (bool, error) {
		t.Fatal("受托查询沿用工作台任职")
		return false, nil
	})
	if !errors.Is(e, st.PayAssignmentAbsent) || decisions != 2 || other.reads != 1 || parent.reads != 10 {
		t.Fatal("工作台授权或独立读取次数", e, decisions, parent.reads, other.reads)
	}
}
