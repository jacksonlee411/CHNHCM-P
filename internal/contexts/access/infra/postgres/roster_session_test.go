package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestRosterSessionObservation327(t *testing.T) {
	at := time.Now()
	for _, name := range []string{"last read", "inside", "another wait", "inside wait", "inside expiry", "new condition", "timed", "expired", "near expiry", "backward", "canceled"} {
		t.Run(name, func(t *testing.T) {
			tx := &timeTx326{now: at.Add(3 * time.Second)}
			parent := &guard{tx: tx, requestContext: t.Context(), now: at, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			trial := &rosterTx{point: &candidateTx{Tx: tx}}
			child := &guard{tx: trial, now: at, sessionLife: &sessionLife{until: at.Add(time.Hour)}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if name == "timed" {
				child.boundary = at.Add(2 * time.Second)
			}
			b := new(pgx.Batch)
			if name == "inside" || name == "inside wait" || name == "inside expiry" {
				if err := trial.start(ctx); err != nil {
					t.Fatal(err)
				}
				if child.QueueRosterValidation(b, tx) {
					t.Fatal("取新锁后不得借父事务发送")
				}
			}
			queued := child.QueueRosterValidation(b, trial)
			if queued != (name != "timed") || queued && (b.Len() != 1 || b.QueuedQueries[0].SQL != validateSessionSQL) {
				t.Fatal("名册会话复核范围不符")
			}
			if queued {
				trial.sample = &rosterSession{started: time.Now(), at: at.Add(time.Second), until: at.Add(time.Hour)}
			}
			switch name {
			case "another wait", "inside wait":
				if e := trial.start(ctx); e != nil || trial.sample != nil {
					t.Fatal("额外等待后仍保留先前时刻", e)
				}
			case "new condition":
				child.queryChecks = []func(time.Time) bool{func(time.Time) bool { return true }}
			case "near expiry":
				trial.sample.started = time.Now().Add(-2 * time.Second)
				trial.sample.until = trial.sample.at.Add(time.Second)
			case "expired", "inside expiry":
				trial.sample.until = trial.sample.at
			case "backward":
				trial.sample.at = at.Add(-time.Second)
			case "canceled":
				cancel()
			}
			err := trial.validate(ctx, parent, child)
			if trial.sample != nil {
				t.Fatal("复核时刻未消耗")
			}
			switch name {
			case "backward":
				if err == nil {
					t.Fatal("接受倒退时钟")
				}
			case "canceled":
				if !errors.Is(err, context.Canceled) {
					t.Fatal("取消仍能通过", err)
				}
			default:
				want := tx.now
				if name == "last read" || name == "inside" {
					want = at.Add(time.Second)
				}
				if err != nil || !parent.lastObserved.Equal(want) {
					t.Fatal("没有使用最后一次等待后的时刻", parent.lastObserved, want, err)
				}
			}
		})
	}
}

func TestDirectoryObservation327(t *testing.T) {
	at := time.Now()
	before, after := at.Add(-time.Second), at.Add(time.Second)
	a := access.PersonAccess{At: at, Policy: access.PersonPolicy{Version: "active"}}
	if !fixedDirectory(a, []queryRule{{from: &before}}) || fixedDirectory(a, []queryRule{{until: &after}}) || fixedDirectory(a, []queryRule{{deny: true, from: &after}}) || fixedDirectory(a, []queryRule{{from: &after}}) {
		t.Fatal("目录授权窗口不符")
	}
	a.Policy.ValidUntil = after
	if fixedDirectory(a, nil) {
		t.Fatal("未复核限时政策")
	}
	a.Policy.ValidUntil = time.Time{}
	a.RetainRead = func(func(access.PersonAccess) bool) {}
	if fixedDirectory(a, nil) {
		t.Fatal("未复核变动授权")
	}
	g := guard{now: at}
	if g.observeTime(after) != nil || g.observeTime(at) == nil || g.observeTime(after) == nil {
		t.Fatal("时钟倒退应终止查询")
	}
}
