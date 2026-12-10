//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Observe only the two synthetic requests without changing the fixture's
// listener, HTTP transport, database pool, or timeout budgets.
type offerWireProbe struct{ active atomic.Pointer[offerWirePair] }
type offerWirePair struct {
	firstKey, secondKey string
	first, second       *offerWireLog
}
type offerWireLog struct {
	returned     chan struct{}
	returnedOnce sync.Once
	mu           sync.Mutex
	start        time.Time
	events       []string
	discarded    int
	recent       [6]*offerWireSQL
	count        int
	max          time.Duration
	maxLabel     string
}
type offerWireSQL struct {
	label string
	begin time.Duration
	end   time.Duration
	err   string
}
type offerWireContext struct{}
type offerWireSQLContext struct{}
type offerWirePoolContext struct{}

func newOfferWireLog() *offerWireLog {
	return &offerWireLog{start: time.Now(), returned: make(chan struct{})}
}
func (p *offerWirePair) waitForHandlers(window time.Duration) bool {
	timer := time.NewTimer(window)
	defer timer.Stop()
	for _, log := range []*offerWireLog{p.first, p.second} {
		select {
		case <-log.returned:
		case <-timer.C:
			return false
		}
	}
	return true
}
func (p *offerWirePair) lookup(key string) *offerWireLog {
	if p != nil && key == p.firstKey {
		return p.first
	}
	if p != nil && key == p.secondKey {
		return p.second
	}
	return nil
}
func (p *offerWireLog) mark(event string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	event += "=" + time.Since(p.start).Round(time.Microsecond).String()
	if len(p.events) < 32 {
		p.events = append(p.events, event)
	} else {
		p.discarded++
		p.events[31] = event // Keep early landmarks and the last one.
	}
}
func offerWireError(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "error"
	}
}
func (p *offerWireLog) clientTrace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn:              func(string) { p.mark("client-connection-request") },
		GotConn:              func(v httptrace.GotConnInfo) { p.mark("client-connection-reused-" + strconv.FormatBool(v.Reused)) },
		WroteRequest:         func(v httptrace.WroteRequestInfo) { p.mark("client-wrote-" + offerWireError(v.Err)) },
		GotFirstResponseByte: func() { p.mark("client-first-byte") },
	}
}
func (p *offerWireProbe) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/recruiting/offers" {
			next.ServeHTTP(w, r)
			return
		}
		log := p.active.Load().lookup(r.Header.Get("Idempotency-Key"))
		if log == nil {
			next.ServeHTTP(w, r)
			return
		}
		log.mark("handler-entry")
		ctx := context.WithValue(r.Context(), offerWireContext{}, log)
		defer func() {
			log.mark("handler-return-context-" + offerWireError(ctx.Err()))
			log.returnedOnce.Do(func() { close(log.returned) })
		}()
		next.ServeHTTP(offerWireWriter{ResponseWriter: w, log: log}, r.WithContext(ctx))
	})
}

type offerWireWriter struct {
	http.ResponseWriter
	log *offerWireLog
}

func (w offerWireWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w offerWireWriter) WriteHeader(code int) {
	w.log.mark("handler-writeheader-called-" + strconv.Itoa(code))
	w.ResponseWriter.WriteHeader(code)
}
func (p *offerWireProbe) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	if log, _ := ctx.Value(offerWireContext{}).(*offerWireLog); log != nil {
		log.mark("pool-get")
		return context.WithValue(ctx, offerWirePoolContext{}, log)
	}
	return ctx
}
func (p *offerWireProbe) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, d pgxpool.TraceAcquireEndData) {
	if log, _ := ctx.Value(offerWirePoolContext{}).(*offerWireLog); log != nil {
		log.mark("pool-got-" + offerWireError(d.Err))
	}
}
func (p *offerWireProbe) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	log, _ := ctx.Value(offerWireContext{}).(*offerWireLog)
	if log == nil {
		return ctx
	}
	sample := &offerWireSQL{label: offerWireSQLLabel(d.SQL), begin: time.Since(log.start)}
	log.mu.Lock()
	log.recent[log.count%len(log.recent)] = sample
	log.count++
	log.mu.Unlock()
	return context.WithValue(ctx, offerWireSQLContext{}, sample)
}
func (p *offerWireProbe) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	log, _ := ctx.Value(offerWireContext{}).(*offerWireLog)
	sample, _ := ctx.Value(offerWireSQLContext{}).(*offerWireSQL)
	if log == nil || sample == nil {
		return
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	sample.end, sample.err = time.Since(log.start), offerWireError(d.Err)
	if elapsed := sample.end - sample.begin; elapsed > log.max {
		log.max, log.maxLabel = elapsed, sample.label
	}
}
func offerWireSQLLabel(sql string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(sql), "\n")
	op := strings.ToLower(first)
	switch {
	case op == "begin" || op == "commit" || op == "rollback":
		return op
	case strings.HasPrefix(op, "select pg_advisory_xact_lock"):
		return "advisory-lock"
	case strings.Contains(op, "recruiting.offer_submission"):
		return "offer-submission"
	case strings.Contains(op, "recruiting.offer_revision"):
		return "offer-revision"
	case strings.Contains(op, "recruiting.outbox"):
		return "offer-outbox"
	case strings.HasPrefix(op, "-- name: "):
		fields := strings.Fields(first)
		if len(fields) >= 3 && len(fields[2]) < 80 &&
			strings.IndexFunc(fields[2], func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
			}) < 0 {
			return fields[2]
		}
	}
	return "statement"
}
func (p *offerWireLog) snapshot() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var recent []string
	for i := max(0, p.count-len(p.recent)); i < p.count; i++ {
		v := p.recent[i%len(p.recent)]
		end := "open"
		if v.end != 0 {
			end = v.end.Round(time.Microsecond).String() + "/" + v.err
		}
		recent = append(recent, v.label+"@"+v.begin.Round(time.Microsecond).String()+".."+end)
	}
	return fmt.Sprintf("wire=%v discarded_wire_events=%d queries=%d slowest=%s/%s last=%v", p.events, p.discarded, p.count, p.maxLabel, p.max.Round(time.Microsecond), recent)
}
