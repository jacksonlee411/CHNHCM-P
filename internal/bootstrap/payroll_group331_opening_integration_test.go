//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Observe the setting on the transaction that actually reads the opening.
// Count only exchanges added around the query, not the query or our probe.
type openingRead331 struct {
	pgx.Tx
	wire                *atomic.Int64
	enter, leave        int64
	readErr, restoreErr error
}

func seqscan331(ctx context.Context, tx pgx.Tx) (bool, error) {
	var enabled bool
	e := tx.QueryRow(ctx, "SELECT current_setting('enable_seqscan')::boolean").Scan(&enabled)
	return enabled, e
}

func (p *openingRead331) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	p.enter = p.wire.Load() - p.enter
	enabled, e := seqscan331(ctx, p.Tx)
	if e != nil {
		return nil, e
	}
	if enabled {
		return nil, fmt.Errorf("扣缴账读取未限定顺序扫描")
	}
	if p.readErr != nil {
		return nil, p.readErr
	}
	return p.Tx.Query(ctx, q, args...)
}

func (p *openingRead331) Exec(ctx context.Context, q string, args ...any) (pgconn.CommandTag, error) {
	before := p.wire.Load()
	tag, e := p.Tx.Exec(ctx, q, args...)
	p.leave += p.wire.Load() - before
	if e == nil {
		e = p.restoreErr
	}
	return tag, e
}

func (s *sources331) checkOpeningRead(t *testing.T) {
	t.Helper()
	var wire atomic.Int64
	cfg := s.pool.Config()
	countExchanges327(cfg.ConnConfig, &wire)
	pool, e := pgxpool.NewWithConfig(s.primary.f.ctx, cfg)
	must(t, e)
	defer pool.Close()
	before := s.pool
	s.pool = pool
	defer func() { s.pool = before }()
	must(t, s.with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return e
		}
		people := []string{s.staff[0].sample.person}
		// Include a cold lookup, automatic prepared statement reuse and both
		// original settings. Inject errors without breaking the transaction.
		for _, want := range []bool{true, false} {
			if _, e = tx.Exec(ctx, fmt.Sprintf("SET LOCAL enable_seqscan=%t", want)); e != nil {
				return e
			}
			for i := 0; i < 10; i++ {
				p := &openingRead331{Tx: tx, wire: &wire, enter: wire.Load()}
				if i >= 8 {
					p.readErr = errors.New("模拟读账中断")
				}
				if i == 9 && want {
					p.restoreErr = errors.New("模拟未收到恢复确认")
				}
				got, e := op.PayrollEvaluations(dbtx.With(ctx, p), people, "2025")
				if !errors.Is(e, p.readErr) || p.restoreErr != nil && !errors.Is(e, p.restoreErr) || (got == nil) != (e != nil) {
					return fmt.Errorf("读取或恢复设置未返回原错，开关 %t 第 %d 次，%v", want, i+1, e)
				}
				if p.enter != 1 || want && p.leave != 1 || !want && p.leave != 0 {
					return fmt.Errorf("设置往返超限或未执行，开关 %t 第 %d 次，读取前 %d 恢复 %d", want, i+1, p.enter, p.leave)
				}
				enabled, e := seqscan331(ctx, tx)
				if e != nil {
					return e
				}
				if enabled != want {
					return fmt.Errorf("第 %d 次读账后改变了开关 %t", i+1, want)
				}
			}
			t.Logf("331 取账前顺扫=%t，首次及复用、读取中断、恢复结果核对通过", want)
		}
		return nil
	}))
}
