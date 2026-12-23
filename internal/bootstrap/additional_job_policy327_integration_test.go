//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"sync"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type policyWait327 struct {
	key     int64
	held    bool
	stopped chan uint32
	resume  chan struct{}
	once    sync.Once
}
type policyLock327 struct{}

func (tr *policyWait327) stop(ctx context.Context, c *pgx.Conn) {
	tr.once.Do(func() {
		tr.stopped <- c.PgConn().PID()
		select {
		case <-tr.resume:
		case <-ctx.Done():
		}
	})
}
func (tr *policyWait327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if q.SQL == "SELECT pg_advisory_xact_lock_shared($1)" && len(q.Args) == 1 && q.Args[0] == tr.key {
		if tr.held {
			return context.WithValue(ctx, policyLock327{}, true)
		}
		tr.stop(ctx, c)
	}
	return ctx
}
func (tr *policyWait327) TraceQueryEnd(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryEndData) {
	if ctx.Value(policyLock327{}) == true && q.Err == nil {
		tr.stop(ctx, c)
	}
}
func (x assignmentFixture) raceAdditionalPolicy327(cred a.Credentials, source, existing, enterprise, prior string, body planBody) {
	db, b := x.h.f, x.h.b
	t := db.t
	t.Helper()
	const path = "/api/v1/assignment-policies"
	var input h.Secondary
	buf, e := json.Marshal(body)
	must(t, e)
	must(t, json.Unmarshal(buf, &input))
	data, e := json.Marshal([]string{"staffing.assignment_policy", db.instance, enterprise})
	must(t, e)
	digest := sha256.Sum256(data)
	before := db.scalar("SELECT count(*) FROM staffing.employment_outbox")
	for _, held := range []bool{false, true} {
		func() {
			t.Helper()
			mode, when := "JobOnly", "2028-01-01"
			if held {
				mode, when = "PositionCounted", "2029-01-01"
			}
			id, key := f.NewID(), f.NewID()
			change := planBody{"expectedVersion": b.call("GET", path, nil, "", 200)["version"], "insertAfter": prior, "row": planBody{"id": id, "category": "Employee", "purpose": "secondary", "mode": mode, "from": when}}
			st := *db.runtime.Hires.(*staffdb.Store)
			cfg := st.Pool.Config()
			tr := &policyWait327{key: int64(binary.BigEndian.Uint64(digest[:8])), held: held, stopped: make(chan uint32, 1), resume: make(chan struct{})}
			cfg.ConnConfig.Tracer = tr
			pool, e := pgxpool.NewWithConfig(db.ctx, cfg)
			must(t, e)
			defer pool.Close()
			ctx, cancel := context.WithTimeout(db.ctx, 12*time.Second)
			defer cancel()
			release := sync.OnceFunc(func() { close(tr.resume) })
			defer release()
			st.Pool = pool
			type outcome struct {
				r   h.Receipt
				err error
			}
			add := make(chan outcome, 1)
			go func() {
				r, e := st.AddSecondary(ctx, cred, source, key, input)
				add <- outcome{r, e}
			}()
			var pid uint32
			select {
			case pid = <-tr.stopped:
			case got := <-add:
				t.Fatal("未等到制度锁", held, got.err)
			case <-ctx.Done():
				t.Fatal("等待制度锁超时", held)
			}
			writer := make(chan outcome, 1)
			go func() {
				status, _, err := b.response("POST", path, change, f.NewID())
				if err == nil && status != 200 {
					err = f.Fail(status, "POLICY_CHANGE_FAILED", "制度未变更")
				}
				writer <- outcome{err: err}
			}()
			if held {
				waitForBlockedTransaction(t, db, pid)
				release()
			}
			must(t, (<-writer).err)
			release()
			got := <-add
			state := "accepted"
			if held {
				must(t, got.err)
				if got.r.Assignment != existing {
					t.Fatal("未复用原任职", got.r)
				}
			} else {
				var fault *f.Fault
				if !errors.As(got.err, &fault) || fault.Status != 409 || fault.Code != "M03_SOURCE_CHANGED" {
					t.Fatal("未拒绝旧版本", got.err)
				}
				state = "rejected"
			}
			if db.scalar("SELECT count(*) FROM staffing.hire_terminal WHERE instance_id=$1 AND submission_id=$2 AND outcome=$3", db.instance, key, state) != 1 || db.scalar("SELECT count(*) FROM staffing.employment_outbox") != before {
				t.Fatal("制度竞争多办或回执不符", held)
			}
			prior = id
			t.Log("兼岗先锁、回执、错误、任职变动数", held, state, got.err, 0)
		}()
	}
}
