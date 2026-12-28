//go:build integration && accesscapacity

package bootstrap_test

import (
	"strconv"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestGroupCapacity334(t *testing.T) {
	n := capacity332(t, "CHNHCM_GROUP_SEAL_CAPACITY")
	s := fixture332(t, n)
	db := s.primary.f
	locks := db.scalar("SELECT current_setting('max_locks_per_transaction')::int")
	connections := db.scalar("SELECT current_setting('max_connections')::int")
	t.Logf("seal334 database locks=%d connections=%d", locks, connections)
	if locks != 384 || connections != 100 {
		t.Fatal("封存容量数据库设置与本地新库不符")
	}
	s.addSeal()
	in, before := s.computed332(t)
	// The ordinary page reads are measured in checkAmountsAt. Observe
	// a separate pass before any of the sealing requests are timed.
	s.observe332(t, "pages334", func(r *commands332) {
		seen := map[string]bool{}
		for page := 1; page <= (n+19)/20; page++ {
			path := s.path + "&revision=" + in["revision"].(string) + "&page=" + strconv.Itoa(page)
			reply := r.call(t, s.actor, "GET", path, nil)
			for _, raw := range reply["members"].([]any) {
				row := raw.(planBody)
				person := row["personId"].(string)
				if seen[person] || before[person] == "" || row["outcome"].(planBody)["attempt"] != before[person] {
					t.Fatal("核对金额页办理原号不符")
				}
				seen[person] = true
			}
			r.checked++
		}
		if len(seen) != n {
			t.Fatal("金额页缺人")
		}
	})
	cmd := s.reviewSeal(t, in, true)
	var id string
	s.series332(t, "seal334", time.Duration(10+n)*time.Second, func(r *commands332) {
		s.actor.client.Timeout = 26 * time.Minute
		response := r.call(t, s.actor, "POST", groupSeal334, cmd)
		id, _ = response["sealId"].(string)
		if !f.ValidID(id) || response["people"] != float64(n) || response["revision"] != in["revision"] {
			t.Fatal("整组正式件不符")
		}
		r.checked++
	}, func() {
		s.checkCollections334(t, id)
		for table, want := range map[string]int{"payroll.group_seal": 1, "payroll.group_seal_member": n, "payroll.settlement_candidate": n, "payroll.sealed_result": n, "payroll.regular_seal": n, "payroll.balance_batch": n, "payroll.payable": n + n/100, "payroll.settlement_outbox": n, "tax.promise": n, "contribution.deduction": n, "contribution.regular_adoption": n, "contribution.settlement_outbox": n} {
			if db.scalar("SELECT count(*) FROM "+table) != want {
				t.Fatal("正式件数错误", table, want)
			}
		}
		rows, e := db.admin.Query(db.ctx, `SELECT d.person_id::text,d.attempt::text
 FROM payroll.group_seal_member d
 JOIN payroll.sealed_result r ON (r.instance_id,r.id,r.person_id)=(d.instance_id,d.result_id,d.person_id)
 JOIN payroll.candidate_original c ON (c.instance_id,c.candidate_id)=(r.instance_id,r.candidate_id)
 WHERE d.instance_id=$1 AND d.seal_id=$2 AND d.revision=$3 AND r.period_id=$4
 AND c.gross_cents=2000000 AND c.net_cents=1804650 AND c.tax_amount_cents=40350 AND c.contribution_amount_cents=155000`, db.instance, id, in["revision"], s.period)
		must(t, e)
		defer rows.Close()
		seen := map[string]bool{}
		for rows.Next() {
			var person, attempt string
			must(t, rows.Scan(&person, &attempt))
			if seen[person] || before[person] != attempt {
				t.Fatal("正式结果采用人员或办理号不符")
			}
			seen[person] = true
		}
		must(t, rows.Err())
		if len(seen) != n {
			t.Fatal("存在漏人或金额不符")
		}
		s.actor.client.Timeout = 22 * time.Second
	})
}

// Observe only the API transactions on the isolated diagnostic database.
// The first and last observations bound a minimum hold time, not the
// acquisition and release instants. Several locks can share one object.
func (s *sources331) sampleSealLocks334(t *testing.T) func() {
	db := s.primary.f
	stop, done := make(chan struct{}), make(chan struct{})
	const q = `SELECT count(*) FILTER(WHERE l.granted),count(*) FILTER(WHERE l.granted AND l.locktype='advisory'),
 count(*) FILTER(WHERE NOT l.granted) FROM pg_locks l JOIN pg_stat_activity a USING(pid)
 WHERE a.datname=current_database() AND a.usename='chnhcm_api' AND a.xact_start IS NOT NULL`
	var first, last time.Time
	var samples, peak, advisory, waiting int
	go func() {
		defer close(done)
		timer := time.NewTicker(250 * time.Millisecond)
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return
			case <-timer.C:
				var held, adv, w int
				if err := db.admin.QueryRow(db.ctx, q).Scan(&held, &adv, &w); err != nil {
					t.Error(err)
					return
				}
				now := time.Now()
				samples++
				peak, advisory, waiting = max(peak, held), max(advisory, adv), max(waiting, w)
				if adv > 0 {
					if first.IsZero() {
						first = now
					}
					last = now
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		var remaining, adv, w int
		must(t, db.admin.QueryRow(db.ctx, q).Scan(&remaining, &adv, &w))
		t.Logf("seal334 locks n=%d samples=%d peak=%d advisory=%d waiting=%d observed_hold=%s after=%d", len(s.staff), samples, peak, advisory, waiting, last.Sub(first), remaining)
		if !t.Failed() && (advisory == 0 || !last.After(first) || adv != 0 || w != 0) {
			t.Error("未观测到封存持锁或结束后仍持有咨询锁")
		}
	}
}
