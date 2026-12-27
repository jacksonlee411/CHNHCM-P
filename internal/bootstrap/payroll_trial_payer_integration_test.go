//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Only the storage contract uses a synthetic no-line attribution here.
// The full payroll cases exercise the actual proposal and purpose ports.
func TestTrialPayerAdmission140(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	prior := hireMigrationSet(t, func(v string) bool { return v <= "00139" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	instance, period, subject := f.NewID(), f.NewID(), f.NewID()
	_, err := pool.Exec(ctx, "INSERT INTO payroll.pay_period(instance_id,id,month) VALUES ($1,$2,'2025-07-01')", instance, period)
	must(t, err)
	begin := func() pgx.Tx {
		tx, e := pool.Begin(ctx)
		must(t, e)
		t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		return tx
	}
	group, groupRev, payer, def, defRev := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	calendar, calendarRev, person, job, source, membership := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	seed := begin()
	write := func(q string, args ...any) {
		t.Helper()
		_, e := seed.Exec(ctx, q, args...)
		must(t, e)
	}
	write(`INSERT INTO payroll.pay_definition(instance_id,id,revision,valid_period,name,frequency,currency,run_type,rule_version,code)
 VALUES($1,$2,$3,'[2025-01-01,)'::daterange,'SYNTHETIC','MONTH','CNY','REGULAR','1','TRIAL')`, instance, def, defRev)
	write(`INSERT INTO payroll.pay_group(instance_id,id,code) VALUES($1,$2,'TEST')`, instance, group)
	write(`INSERT INTO payroll.group_revision(instance_id,group_id,effective_date,revision,deleted,definition_revision,employer_id)
 VALUES($1,$2,'2025-01-01',$3,false,$4,$5)`, instance, group, groupRev, defRev, payer)
	write(`INSERT INTO payroll.group_original(instance_id,revision,id,definition_id,definition_revision,employer_id,"from","delete",legal_count)
 VALUES($1,$2,$3,$4,$5,$6,'2025-01-01',false,0)`, instance, groupRev, group, def, defRev, payer)
	write(`INSERT INTO payroll.member_calendar(instance_id,id,group_id,period_id,run_type) VALUES($1,$2,$3,$4,'REGULAR')`, instance, calendar, group, period)
	write(`INSERT INTO payroll.calendar_revision(instance_id,calendar_id,revision,group_revision,deleted,basis,days,pay_date,adjustment)
 VALUES($1,$2,$3,$4,false,'CALENDAR',ARRAY['2025-07-01'::date],'2025-07-25','')`, instance, calendar, calendarRev, groupRev)
	write(`INSERT INTO payroll.membership_revision(instance_id,assignment_id,purpose,person_id,assignment_source,effective_date,revision)
 VALUES($1,$2,'REGULAR',$3,$4,'2025-01-01',$5)`, instance, job, person, source, membership)
	write(`INSERT INTO payroll.membership_original(instance_id,revision,assignment_id,assignment_source,"from",shares_count)
 VALUES($1,$2,$3,$4,'2025-01-01',1)`, instance, membership, job, source)
	write(`INSERT INTO payroll.membership_share(instance_id,revision,position1,member_count,group_id,percent,group_revision,employer_id,legal_count)
 VALUES($1,$2,1,1,$3,100,$4,$5,0)`, instance, membership, group, groupRev, payer)
	must(t, seed.Commit(ctx))
	parentWith := func(tx pgx.Tx, id string, bad int, lines int) {
		t.Helper()
		_, e := tx.Exec(ctx, `INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,period_id,status)
 VALUES ($1,$2,$3,gen_random_uuid(),$4,$5,'READY')`, instance, id, subject, job, period)
		must(t, e)
		_, e = tx.Exec(ctx, `INSERT INTO payroll.trial_original(instance_id,trial_id,month,period_id,attributions_count,lines_count,person_id,assignment_id,assignment_source)
 VALUES ($1,$2,'2025-07',$3,1,$4,$5,$6,$7)`, instance, id, period, lines, person, job, source)
		must(t, e)
		keys := []any{instance, id, membership, groupRev, calendarRev, payer, group, def, defRev}
		if bad >= 0 {
			keys[bad+2] = f.NewID()
		}
		_, e = tx.Exec(ctx, `INSERT INTO payroll.trial_attribution_segment(instance_id,trial_id,position1,member_count,"from","until",membership_revision,group_revision,calendar_revision,payer_id,group_id,definition_id,definition_revision,percent)
 VALUES ($1,$2,1,1,'2025-07-01','2025-08-01',$3,$4,$5,$6,$7,$8,$9,100)`, keys...)
		must(t, e)
	}
	parent := func(tx pgx.Tx, id string) { parentWith(tx, id, -1, 0) }
	old := f.NewID()
	original := begin()
	parent(original, old)
	must(t, original.Commit(ctx))
	const read = "SELECT payroll.trial_attribution_segment_value($1,$2,1)::text"
	var frozen, after string
	must(t, pool.QueryRow(ctx, read, instance, old).Scan(&frozen))
	_, err = pool.Exec(ctx, "ALTER TABLE payroll.trial_attribution_segment DISABLE TRIGGER immutable_fact")
	must(t, err)
	if err = bootstrap.Migrate(ctx, pool, migrations.Files); err == nil || err.Error() != "refusing to migrate a different development model; use an isolated fresh database" {
		t.Fatal("139 missing immutable guard", err)
	}
	_, err = pool.Exec(ctx, "ALTER TABLE payroll.trial_attribution_segment ENABLE TRIGGER immutable_fact")
	must(t, err)
	interruptPayerUpgrade328(t, pool)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	}
	checkCandidateLookup328(t, pool, instance)
	must(t, pool.QueryRow(ctx, read, instance, old).Scan(&after))
	if after != frozen {
		t.Fatal("old attribution changed")
	}
	const insert = `INSERT INTO payroll.trial_payer_adoption
 (instance_id,trial_id,attribution,position,segment_count,period,entity_version,entity_revision,purpose_version,declaration)
 VALUES($1,$2,1,$3,$4,daterange($5::date,$6::date,'[)'),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid())`
	put := func(tx pgx.Tx, id string, pos, count int, from, until string) error {
		_, e := tx.Exec(ctx, insert, instance, id, pos, count, from, until)
		return e
	}
	const start, mid, end = "2025-07-01", "2025-07-16", "2025-08-01"
	reject := func(e error) {
		t.Helper()
		var pg *pgconn.PgError
		if !errors.As(e, &pg) || pg.Code != "P0001" && pg.Code != "P0002" && pg.Code != "23503" && pg.Code != "23505" && pg.Code != "23514" {
			t.Fatal("missing protection", e)
		}
		t.Log("rejected", pg.Code, pg.ConstraintName)
	}
	backfill := begin()
	e := put(backfill, old, 1, 1, start, end)
	if e == nil {
		e = backfill.Commit(ctx)
	} else {
		_ = backfill.Rollback(ctx)
	}
	reject(e)
	for bad := range 7 {
		tx := begin()
		id := f.NewID()
		parentWith(tx, id, bad, 0)
		must(t, put(tx, id, 1, 1, start, end))
		reject(tx.Commit(ctx))
	}
	for _, probe := range []string{"complete", "duplicate", "missing_tail", "before_line"} {
		tx := begin()
		id := f.NewID()
		parentWith(tx, id, -1, 1)
		if probe == "before_line" {
			must(t, put(tx, id, 1, 1, start, end))
			_, e = tx.Exec(ctx, "SET CONSTRAINTS payroll.complete_adoption, payroll.require_adoption IMMEDIATE")
			reject(e)
			_ = tx.Rollback(ctx)
			continue
		}
		until := end
		if probe == "missing_tail" {
			until = mid
		}
		_, e = tx.Exec(ctx, `INSERT INTO payroll.trial_earning_line(instance_id,trial_id,position1,member_count,"from","until",amount,bonus_present,time_present,allowance_present,member_present,
 member_membership_revision,member_processing_revision,member_group_revision,member_calendar_revision,member_percent,member_legal_count)
 VALUES($1,$2,1,1,'2025-07-02','2025-07-03',0,false,false,false,true,$3,$4,$5,$6,100,1)`, instance, id, membership, defRev, groupRev, calendarRev)
		must(t, e)
		_, e = tx.Exec(ctx, `INSERT INTO payroll.trial_line_payer_use(instance_id,trial_id,position1,position2,member_count,"from","until",entity_version,entity_revision,purpose_version,declaration,bindings_count)
 VALUES($1,$2,1,1,1,'2025-07-01',$3,gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),0)`, instance, id, until)
		must(t, e)
		_, e = tx.Exec(ctx, "SET CONSTRAINTS payroll.require_adoption IMMEDIATE")
		if probe == "missing_tail" {
			reject(e)
			_ = tx.Rollback(ctx)
			continue
		}
		must(t, e)
		if probe == "duplicate" {
			must(t, put(tx, id, 1, 1, start, end))
			reject(tx.Commit(ctx))
		} else {
			must(t, tx.Commit(ctx))
			t.Log("zero line", id)
		}
	}
	// This storage-only candidate intentionally has no grant. It must
	// not gain a directly adopted payer through either insertion order.
	for _, firstLink := range []bool{true, false} {
		for _, bonus := range []bool{true, false} {
			tx := begin()
			trial, candidate := f.NewID(), f.NewID()
			parent(tx, trial)
			exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); must(t, err) }
			exec(`INSERT INTO payroll.settlement_candidate(instance_id,id,period_id,person_id) VALUES($1,$2,$3,$4)`, instance, candidate, period, person)
			exec(`INSERT INTO payroll.candidate_original(instance_id,candidate_id,person_id,period_id,trials_count,bonus_only)
 VALUES($1,$2,$3,$4,1,$5)`, instance, candidate, person, period, bonus)
			link := func() {
				exec(`INSERT INTO payroll.candidate_trial(instance_id,candidate_id,position1,member_count,trial_id)
 VALUES($1,$2,1,1,$3)`, instance, candidate, trial)
			}
			if firstLink {
				link()
				exec("SET CONSTRAINTS payroll.exclude_bonus_adoption IMMEDIATE")
				must(t, put(tx, trial, 1, 1, start, end))
			} else {
				must(t, put(tx, trial, 1, 1, start, end))
				exec("SET CONSTRAINTS payroll.require_adoption,payroll.complete_adoption IMMEDIATE")
				link()
			}
			e := tx.Commit(ctx)
			if bonus {
				var pg *pgconn.PgError
				if !errors.As(e, &pg) || pg.Code != "P0001" ||
					firstLink && pg.Message != "cannot write new evidence on a separate bonus" ||
					!firstLink && pg.Message != "cannot attach a new payer adoption to a separate bonus" {
					t.Fatal("wrong bonus rejection", e)
				}
			} else {
				must(t, e)
			}
			t.Log("candidate", candidate, "trial", trial, "bonus", bonus, "link first", firstLink)
		}
	}
	// A separate bonus always creates a new trial. Reusing an old
	// trial ID must fail, with or without an existing payer detail.
	current := f.NewID()
	saved := begin()
	parent(saved, current)
	must(t, put(saved, current, 1, 1, start, end))
	must(t, saved.Commit(ctx))
	for _, linked := range []string{old, current} {
		candidate := f.NewID()
		tx := begin()
		_, e = tx.Exec(ctx, `INSERT INTO payroll.settlement_candidate(instance_id,id,period_id,person_id)
 VALUES($1,$2,$3,$4)`, instance, candidate, period, person)
		must(t, e)
		_, e = tx.Exec(ctx, `INSERT INTO payroll.candidate_original(instance_id,candidate_id,person_id,period_id,trials_count,bonus_only)
 VALUES($1,$2,$3,$4,1,true)`, instance, candidate, person, period)
		must(t, e)
		_, e = tx.Exec(ctx, `INSERT INTO payroll.candidate_trial(instance_id,candidate_id,position1,member_count,trial_id)
 VALUES($1,$2,1,1,$3)`, instance, candidate, linked)
		must(t, e)
		e = tx.Commit(ctx)
		var pg *pgconn.PgError
		if !errors.As(e, &pg) || pg.Message != "cannot attach a new payer adoption to a separate bonus" {
			t.Fatal("old trial accepted", e)
		}
		var exists bool
		must(t, pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.settlement_candidate WHERE instance_id=$1 AND id=$2)", instance, candidate).Scan(&exists))
		if exists {
			t.Fatal("orphan candidate")
		}
		t.Log("rejected bonus", candidate, "pre-existing trial", linked)
	}
	missing := begin()
	parent(missing, f.NewID())
	reject(missing.Commit(ctx))
	for _, cut := range []string{"2025-07-15", "2025-07-17", ""} {
		id := f.NewID()
		tx := begin()
		parent(tx, id)
		must(t, put(tx, id, 1, 2, start, mid))
		if cut != "" {
			must(t, put(tx, id, 2, 2, cut, end))
		}
		reject(tx.Commit(ctx))
	}
	// An uncommitted owner cannot be spliced with another writer. An
	// unrelated session may neither supply the tail nor replace the head.
	for _, rollback := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			id := f.NewID()
			owner, other := begin(), begin()
			parent(owner, id)
			pos, from, to := 1, start, mid
			tail, lo, hi := 2, mid, end
			if reverse {
				pos, tail, from, to, lo, hi = tail, pos, lo, hi, from, to
			}
			must(t, put(owner, id, pos, 2, from, to))
			out := make(chan error, 1)
			pid := other.Conn().PgConn().PID()
			go func() {
				err := put(other, id, pos, 2, from, to)
				if err == nil {
					err = other.Commit(ctx)
				} else {
					_ = other.Rollback(ctx)
				}
				out <- err
			}()
			deadline := time.Now().Add(5 * time.Second)
			for {
				var blocked bool
				must(t, pool.QueryRow(ctx, "SELECT $1::integer=ANY(pg_blocking_pids($2::integer))", int32(owner.Conn().PgConn().PID()), int32(pid)).Scan(&blocked))
				if blocked {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("duplicate position did not wait")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if rollback {
				must(t, owner.Rollback(ctx))
			} else {
				must(t, put(owner, id, tail, 2, lo, hi))
				must(t, owner.Commit(ctx))
			}
			reject(<-out)
			var count int
			must(t, pool.QueryRow(ctx, "SELECT count(*) FROM payroll.trial_payer_adoption WHERE instance_id=$1 AND trial_id=$2", instance, id).Scan(&count))
			if rollback && count != 0 || !rollback && count != 2 {
				t.Fatal("partial result", count)
			}
			t.Log("trial", id, "reverse order", reverse, "rollback", rollback, "count", count)
		}
	}
	var n int
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM payroll.trial_attribution_segment WHERE instance_id=$1 AND trial_id=$2 AND adoption_writer IS NULL AND NOT EXISTS(SELECT FROM payroll.trial_payer_adoption WHERE instance_id=$1 AND trial_id=$2)", instance, old).Scan(&n))
	if n != 1 {
		t.Fatal("legacy payer was rewritten")
	}
	t.Log("preserved 139 no-line trial", old)
}
