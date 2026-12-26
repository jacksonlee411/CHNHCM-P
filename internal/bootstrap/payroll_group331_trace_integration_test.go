//go:build integration

package bootstrap_test

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
)

type segmentProfile331 struct {
	trace326
	lock    sync.Mutex
	counts  map[string]int
	timeout bool
}

func (tr *segmentProfile331) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	tr.lock.Lock()
	tr.counts[q.SQL]++
	tr.lock.Unlock()
	return tr.trace326.TraceQueryStart(ctx, c, q)
}
func (tr *segmentProfile331) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err != nil && ctx.Err() == context.DeadlineExceeded {
		tr.lock.Lock()
		tr.timeout = true
		tr.lock.Unlock()
	}
	tr.trace326.TraceQueryEnd(ctx, c, d)
}
