//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// The request never waits for a sample. One independent fixture connection per
// arm reads the backend's counters, including time brackets for each read.
type phaseSample struct {
	From, To, Server, Birth, Run, Ready, Slices, Ticks int64
	PID                                                int32
	Active, Sched                                      bool
}
type phaseArm struct {
	PID                            int32
	Ordinal                        int
	Name                           string
	Start, End, PrepStart, PrepEnd int64
	Observed                       int64
	Status, PrepStatus             string
	CachedPrepare                  bool
	Samples                        []phaseSample
	ReadErrors                     int
}
type offerPhases struct {
	mu   sync.Mutex
	base time.Time
	wake chan struct{}
	arm  phaseArm
	sql  string
}

func phaseMicros(base time.Time) int64 { return base.UnixMicro() + time.Since(base).Microseconds() }
func (p *offerPhases) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}
func (p *offerPhases) queryStart(conn *pgx.Conn, sql string, call *offerWireSQL, tracer *offerWireProbe) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.arm.Start != 0 {
		return
	}
	pid := int32(conn.PgConn().PID())
	changed := pid != p.arm.PID
	p.arm.PID = pid
	if call.ordinal != 0 {
		p.sql = sql
		p.arm.Start, p.arm.Ordinal = phaseMicros(p.base), call.ordinal
		if name, ok := tracer.policyNames.Load(conn); ok {
			p.arm.Name = name.(string)
		}
	}
	if changed || call.ordinal != 0 {
		p.signal()
	}
}
func (p *offerPhases) queryEnd(err error) {
	p.mu.Lock()
	p.arm.End, p.arm.Status = phaseMicros(p.base), offerWireError(err)
	p.mu.Unlock()
	p.signal()
}

type phasePrepareKey struct{}

func (p *offerWireProbe) TracePrepareStart(ctx context.Context, conn *pgx.Conn, d pgx.TracePrepareStartData) context.Context {
	if !isOfferPolicyRead(strings.TrimSpace(d.SQL)) {
		return ctx
	}
	p.policyNames.Store(conn, d.Name)
	log, _ := ctx.Value(offerWireContext{}).(*offerWireLog)
	call, _ := ctx.Value(offerWireSQLContext{}).(*offerWireSQL)
	if log == nil || log.phases == nil || call == nil || call.ordinal == 0 {
		return ctx
	}
	ph := log.phases
	ph.mu.Lock()
	ph.arm.Name, ph.arm.PrepStart = d.Name, phaseMicros(ph.base)
	ph.mu.Unlock()
	return context.WithValue(ctx, phasePrepareKey{}, ph)
}
func (p *offerWireProbe) TracePrepareEnd(ctx context.Context, _ *pgx.Conn, d pgx.TracePrepareEndData) {
	if ph, ok := ctx.Value(phasePrepareKey{}).(*offerPhases); ok {
		ph.mu.Lock()
		ph.arm.PrepEnd, ph.arm.PrepStatus, ph.arm.CachedPrepare = phaseMicros(ph.base), offerWireError(d.Err), d.AlreadyPrepared
		ph.mu.Unlock()
	}
}

// procfs pseudo-files report a length of zero through stat. Read an explicit
// bounded length. Field 22 of /proc/PID/stat distinguishes PID lifetimes.
const phaseReadCounters = `SELECT clock_timestamp(), coalesce(state='active' AND starts_with(ltrim(query),$2)
 AND strpos(query,$3)>0 AND right(rtrim(query),length($4))=$4,false),
 coalesce(pg_read_file('/proc/'||pid||'/stat',0,4096,true),''),
 coalesce(pg_read_file('/proc/'||pid||'/schedstat',0,256,true),'')
 FROM pg_stat_activity WHERE datname=current_database() AND pid=$1`

func phaseCounters(ctx context.Context, conn *pgx.Conn, pid int32, base time.Time) (phaseSample, bool) {
	s := phaseSample{PID: pid, From: phaseMicros(base)}
	var stat, sched string
	var stamp time.Time
	err := conn.QueryRow(ctx, phaseReadCounters, pid, offerPolicyReadPrefix, offerPolicyReadJoin, offerPolicyReadTail).Scan(&stamp, &s.Active, &stat, &sched)
	s.To = phaseMicros(base)
	if err != nil {
		return s, false
	}
	s.Server = stamp.UnixMicro()
	closeParen := strings.LastIndexByte(stat, ')')
	if closeParen < 0 {
		return s, false
	}
	fields := strings.Fields(stat[closeParen+1:])
	if len(fields) < 20 {
		return s, false
	}
	birth, e1 := strconv.ParseInt(fields[19], 10, 64)
	u, e2 := strconv.ParseInt(fields[11], 10, 64)
	k, e3 := strconv.ParseInt(fields[12], 10, 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return s, false
	}
	s.Birth, s.Ticks = birth, u+k
	if vals := strings.Fields(sched); len(vals) >= 3 {
		s.Run, e1 = strconv.ParseInt(vals[0], 10, 64)
		s.Ready, e2 = strconv.ParseInt(vals[1], 10, 64)
		s.Slices, e3 = strconv.ParseInt(vals[2], 10, 64)
		s.Sched = e1 == nil && e2 == nil && e3 == nil
	}
	return s, true
}
func (p *offerPhases) observe(ctx context.Context, conn *pgx.Conn) {
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-tick.C:
		}
		p.mu.Lock()
		pid := p.arm.PID
		p.mu.Unlock()
		if pid <= 0 {
			continue
		}
		read, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		s, ok := phaseCounters(read, conn, pid, p.base)
		cancel()
		p.mu.Lock()
		if ok {
			p.arm.Samples = append(p.arm.Samples, s)
		} else {
			p.arm.ReadErrors++
		}
		after := p.arm.End != 0 && s.From >= p.arm.End
		p.mu.Unlock()
		if after {
			return
		}
	}
}

// Bound the server clock offset relative to the common monotonic origin.
// Wide or incompatible bounds are rejected by the postprocessor.
type phaseClock struct {
	Low, High int64
	OK        bool
}

func readPhaseClock(ctx context.Context, db *fixture, base time.Time) phaseClock {
	var best phaseClock
	for range 3 {
		a := phaseMicros(base)
		var server time.Time
		err := db.admin.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&server)
		b := phaseMicros(base)
		if err == nil && (!best.OK || b-a < best.High-best.Low) {
			best = phaseClock{server.UnixMicro() - b, server.UnixMicro() - a, true}
		}
	}
	return best
}

var phaseSettings = [][2]string{
	{"log_min_duration_statement", "0"}, {"log_statement", "all"}, {"log_planner_stats", "on"}, {"log_min_messages", "debug2"},
}

//go:embed testdata/offer_phase_log.sql
var phaseLogProjection string

//go:embed testdata/offer_query_phases.py
var phaseSummarizer string

func configurePhaseLogging(ctx context.Context, db *fixture, on bool) bool {
	ok := true
	for _, kv := range phaseSettings {
		stmt := "ALTER SYSTEM RESET " + kv[0]
		if on {
			stmt = "ALTER SYSTEM SET " + kv[0] + " = '" + kv[1] + "'"
		}
		if _, err := db.admin.Exec(ctx, stmt); err != nil {
			ok = false
		}
	}
	var reloaded bool
	err := db.admin.QueryRow(ctx, "SELECT pg_reload_conf()").Scan(&reloaded)
	if !ok || err != nil || !reloaded {
		return false
	}
	for ctx.Err() == nil {
		var applied bool
		err = db.admin.QueryRow(ctx, `SELECT CASE WHEN $1::boolean THEN
			current_setting('log_min_messages')='debug2' AND current_setting('log_statement')='all'
			AND current_setting('log_min_duration_statement')='0' AND current_setting('log_planner_stats')='on'
			ELSE current_setting('log_min_messages')='warning' AND current_setting('log_statement')='none'
			AND current_setting('log_min_duration_statement')='-1' AND current_setting('log_planner_stats')='off' END`, on).Scan(&applied)
		if err != nil {
			return false
		}
		if applied {
			return true
		}
		time.Sleep(3 * time.Millisecond)
	}
	return false
}

func watchOfferPhases(t *testing.T, db *fixture, pair *offerWirePair) func() {
	t.Helper()
	base := pair.first.start
	setup, done := context.WithTimeout(db.ctx, 3*time.Second)
	defer done()
	before := readPhaseClock(setup, db, base)
	var logPath string
	var offset int64
	err := db.admin.QueryRow(setup, "SELECT p,(pg_stat_file(p)).size FROM pg_current_logfile('jsonlog') p").Scan(&logPath, &offset)
	var kernel string
	_ = db.admin.QueryRow(setup, "SELECT coalesce(pg_read_file('/proc/sys/kernel/sched_schedstats',0,32,true),'')").Scan(&kernel)
	kernel = strings.TrimSpace(kernel)
	if kernel != "0" && kernel != "1" {
		kernel = "unknown"
	}
	watch, cancelWatch := context.WithCancel(db.ctx)
	var watchers sync.WaitGroup
	logs := []*offerWireLog{pair.first, pair.second}
	for _, log := range logs {
		p := &offerPhases{base: base, wake: make(chan struct{}, 1)}
		log.phases = p
		conn, e := pgx.ConnectConfig(setup, db.admin.Config().ConnConfig.Copy())
		if e != nil {
			continue
		}
		// Keep sampler traffic out of the diagnostic log; only this fixture's
		// two observer sessions change their own log settings.
		_, e = conn.Exec(setup, "SET log_statement='none'; SET log_min_duration_statement=-1; SET log_min_messages=warning; SET log_planner_stats=off")
		if e != nil {
			_ = conn.Close(setup)
			continue
		}
		watchers.Go(func() { p.observe(watch, conn) })
	}
	enabled := err == nil && configurePhaseLogging(setup, db, true)
	var closeOnce sync.Once
	resetOK := false
	closeDiagnostics := func() {
		closeOnce.Do(func() {
			cancelWatch()
			watchers.Wait()
			c, cancel := context.WithTimeout(db.ctx, time.Second)
			defer cancel()
			resetOK = configurePhaseLogging(c, db, false)
		})
	}
	t.Cleanup(closeDiagnostics)
	return func() {
		// Called only after the two clients and their immediate business readback.
		c, cancel := context.WithTimeout(db.ctx, 4*time.Second)
		defer cancel()
		serverCut := phaseMicros(base)
		_, fenceErr := db.admin.Exec(c, "DO $$ BEGIN RAISE LOG 'E126_PHASE_END'; END $$")
		closeDiagnostics()
		after := readPhaseClock(c, db, base)
		arms := map[string]phaseArm{}
		var pids []int32
		var names, statements []string
		for i, log := range logs {
			p := log.phases
			p.mu.Lock()
			p.arm.Observed = phaseMicros(base)
			arms[[]string{"first", "second"}[i]] = p.arm
			pids = append(pids, p.arm.PID)
			names = append(names, p.arm.Name)
			statements = append(statements, p.sql)
			p.mu.Unlock()
		}
		projected := json.RawMessage(`{"fence":false,"invalid":true,"records":[]}`)
		const budget = 16 << 20
		if err == nil && fenceErr == nil {
			// PostgreSQL returns counters and enum values only.
			for c.Err() == nil {
				var result []byte
				e := db.admin.QueryRow(c, phaseLogProjection, logPath, offset, int64(budget), pids, names, statements).Scan(&result)
				var status struct{ Fence, HardStop bool }
				if e != nil || json.Unmarshal(result, &status) != nil {
					break
				}
				projected = result
				if status.Fence || status.HardStop {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		meta, _ := json.Marshal(map[string]any{"arms": arms, "before": before, "after": after, "server_cut": serverCut, "kernel": kernel, "enabled": enabled, "reset": resetOK, "pg_log": projected, "collection_us": phaseMicros(base) - serverCut})
		summarize, stop := context.WithTimeout(db.ctx, 2*time.Second)
		defer stop()
		cmd := exec.CommandContext(summarize, "python3", "-B", "-c", phaseSummarizer)
		cmd.Stdin = bytes.NewReader(meta)
		out, e := cmd.Output()
		if e != nil {
			t.Log("offer-phases unavailable: phase postprocessor did not return")
			return
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			t.Log(line)
		}
	}
}
