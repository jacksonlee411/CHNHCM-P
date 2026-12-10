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
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Observe only the two synthetic requests without changing the fixture's
// listener, HTTP transport, database pool, or timeout budgets.
type offerWireProbe struct {
	active      atomic.Pointer[offerWirePair]
	policyNames sync.Map // *pgx.Conn -> name observed by the Prepare tracer on this connection
}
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
	policyRead   *offerWireSQL
	phases       *offerPhases
}
type offerWireSQL struct {
	ordinal int
	pid     int32
	label   string
	begin   time.Duration
	end     time.Duration
	err     string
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
func (p *offerWireProbe) TraceQueryStart(ctx context.Context, conn *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	log, _ := ctx.Value(offerWireContext{}).(*offerWireLog)
	if log == nil {
		return ctx
	}
	sample := &offerWireSQL{label: offerWireSQLLabel(d.SQL), begin: time.Since(log.start)}
	log.mu.Lock()
	log.recent[log.count%len(log.recent)] = sample
	log.count++
	if sample.label == offerPolicyReadLabel && log.policyRead == nil {
		sample.ordinal = log.count
		sample.pid = int32(conn.PgConn().PID())
		log.policyRead = sample
	}
	log.mu.Unlock()
	if log.phases != nil {
		log.phases.queryStart(conn, d.SQL, sample, p)
	}
	return context.WithValue(ctx, offerWireSQLContext{}, sample)
}
func (p *offerWireProbe) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	log, _ := ctx.Value(offerWireContext{}).(*offerWireLog)
	sample, _ := ctx.Value(offerWireSQLContext{}).(*offerWireSQL)
	if log == nil || sample == nil {
		return
	}
	if sample.ordinal > 0 && log.phases != nil {
		log.phases.queryEnd(d.Err)
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	sample.end, sample.err = time.Since(log.start), offerWireError(d.Err)
	if elapsed := sample.end - sample.begin; elapsed > log.max {
		log.max, log.maxLabel = elapsed, sample.label
	}
}
func offerWireSQLLabel(sql string) string {
	if isOfferPolicyRead(sql) {
		return offerPolicyReadLabel
	}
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

// Observe only the first policy-version read of each synthetic request, while
// the traced query is still open. Backend IDs are used for lookup only.
const offerPolicyReadLabel = "query-policy-version-read"

// The diagnostic workflow checks the owning product file against F's source.
// Compare the complete statement in pgx and in both server activity samples.
const offerPolicyReadSQL = `WITH version_keys AS MATERIALIZED (
 SELECT DISTINCT refs.kind,refs.id FROM access.grant_configuration_period b
 CROSS JOIN LATERAL (VALUES ('role',b.role_id),('scope',b.scope_id),('fields',b.fields_id)) refs(kind,id)
 WHERE b.instance_id=$1 AND b.principal_id=$2 AND b.operation<>'revoke'
 AND b.grant_id=ANY(ARRAY(
  SELECT t.grant_id FROM access.query_target t JOIN access.grant_assignment a USING(instance_id,grant_id)
  WHERE t.instance_id=$1 AND a.principal_id=$2
 ))
)
SELECT v.version_id FROM version_keys k JOIN access.policy_version v
 ON (v.instance_id,v.kind,v.version_id)=($1,k.kind,k.id)
ORDER BY v.kind COLLATE "C",v.version_id FOR SHARE OF v`

func isOfferPolicyRead(sql string) bool {
	return sql == offerPolicyReadSQL
}

func (p *offerWireLog) activePolicyRead() *offerWireSQL {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.policyRead == nil || p.policyRead.pid <= 0 || p.policyRead.end != 0 {
		return nil
	}
	return p.policyRead
}

func (p *offerWireLog) policyReadSummary() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	v := p.policyRead
	if v == nil {
		return "not_seen"
	}
	end := "open"
	if v.end != 0 {
		end = v.end.Round(time.Microsecond).String() + "/" + v.err
	}
	return fmt.Sprintf("%s#%d@%s..%s pid_available=%t", v.label, v.ordinal, v.begin.Round(time.Microsecond), end, v.pid > 0)
}

type offerPolicyState struct {
	state, waitType, event string
	blockers               int
	matches                bool
}

type offerPolicyObservation struct {
	at, last time.Duration
	state    offerPolicyState
	hits     int
}

func (v offerPolicyObservation) String() string {
	return fmt.Sprintf("%s/%s/%s target_active=%t blockers=%d hits=%d @%s..%s", v.state.state, v.state.waitType, v.state.event, v.state.matches, v.state.blockers, v.hits, v.at, v.last)
}

type offerPolicySamples struct {
	attempts, samples, errors, missing, closed, omitted int
	targetSamples, targetLockSamples                    int
	observations                                        []offerPolicyObservation
}

func (s *offerPolicySamples) observe(state offerPolicyState, at time.Duration) {
	s.samples++
	if state.matches {
		s.targetSamples++
		if state.waitType == "Lock" && state.blockers > 0 {
			s.targetLockSamples++
		}
	}
	for i := range s.observations {
		v := &s.observations[i]
		if v.state == state {
			v.last, v.hits = at, v.hits+1
			return
		}
	}
	if len(s.observations) == 8 {
		s.omitted++
		return
	}
	s.observations = append(s.observations, offerPolicyObservation{at: at, last: at, state: state, hits: 1})
}

func readOfferPolicyStates(ctx context.Context, db *fixture, pids []int32) (map[int32]offerPolicyState, error) {
	// pgx enters its tracer before sending the statement. A PID match alone
	// can still show a prior command. Return a server-side active match bit,
	// never the contents of pg_stat_activity.query.
	query := "SELECT pid, coalesce(state,'none'), coalesce(wait_event_type,'none'), coalesce(wait_event,'none'), " +
		"cardinality(pg_blocking_pids(pid)), coalesce(state='active' AND query=$2,false) " +
		"FROM pg_stat_activity WHERE datname=current_database() AND pid=ANY($1::integer[])"
	rows, err := db.admin.Query(ctx, query, pids, offerPolicyReadSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make(map[int32]offerPolicyState, len(pids))
	for rows.Next() {
		var pid int32
		var v offerPolicyState
		if err := rows.Scan(&pid, &v.state, &v.waitType, &v.event, &v.blockers, &v.matches); err != nil {
			return nil, err
		}
		states[pid] = v
	}
	return states, rows.Err()
}

func watchOfferPolicyReads(t *testing.T, db *fixture, race *offerWirePair) (stop func(), report func()) {
	t.Helper()
	ctx, cancelWatch := context.WithCancel(db.ctx)
	t.Cleanup(cancelWatch)
	logs := [2]*offerWireLog{race.first, race.second}
	done := make(chan [2]offerPolicySamples, 1)
	go func() {
		var out [2]offerPolicySamples
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		defer func() { done <- out }()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			var targets [2]*offerWireSQL
			pids := make([]int32, 0, len(logs))
			for i, log := range logs {
				if target := log.activePolicyRead(); target != nil {
					targets[i] = target
					pids = append(pids, target.pid)
					out[i].attempts++
				}
			}
			if len(pids) == 0 {
				continue
			}
			read, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
			states, err := readOfferPolicyStates(read, db, pids)
			observedAt := time.Now()
			cancel()
			for i, target := range targets {
				if target == nil {
					continue
				}
				s := &out[i]
				switch {
				case ctx.Err() != nil || logs[i].activePolicyRead() != target:
					// The observation may be for a different statement on a reused connection.
					s.closed++
				case err != nil:
					s.errors++
				default:
					if v, ok := states[target.pid]; ok {
						s.observe(v, observedAt.Sub(logs[i].start).Round(time.Microsecond))
					} else {
						s.missing++
					}
				}
			}
		}
	}()
	return cancelWatch, func() {
		timer := time.NewTimer(250 * time.Millisecond)
		defer timer.Stop()
		select {
		case all := <-done:
			for i, s := range all {
				t.Logf("offer-policy arm=%s stage=%s attempts=%d samples=%d target_active_samples=%d target_lock_samples=%d sample_errors=%d missing=%d closed=%d omitted=%d states=%v",
					[2]string{"first", "second"}[i], logs[i].policyReadSummary(), s.attempts, s.samples, s.targetSamples, s.targetLockSamples, s.errors, s.missing, s.closed, s.omitted, s.observations)
			}
		case <-timer.C:
			t.Log("offer-policy report unavailable: canceled observer did not return within its reporting window")
		}
	}
}
