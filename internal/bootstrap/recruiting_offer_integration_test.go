//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/bootstrap"
	recruitdb "chnhcm.local/chnhcm/internal/contexts/recruiting/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"maps"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRecruitingOfferReservationAndDecision(t *testing.T) {
	type M = map[string]any
	trace := &offerWireProbe{}
	h := prepareLegal206(t, freshWithProbe(t, "1900-01-01", false, trace))
	x := prepareAssignment(t, "工作地点试办陈禾", bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2027-04-01"}, h)
	b := x.h.b
	p := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": p["version"], "row": M{"id": f.NewID(), "category": "Employee", "purpose": "recruit", "mode": "PositionCounted", "from": "2027-04-01"}}, f.NewID(), 200)
	position := b.call("POST", "/api/v1/positions", M{"code": "R500", "name": "招聘有编岗", "effectiveDate": "2027-04-01", "operationType": "CREATE", "operationReason": "NEW_POSITION", "departmentId": x.dep, "jobId": x.job, "locationId": x.locations[0]}, f.NewID(), 201)["objectId"].(string)
	b.call("POST", "/api/v1/staffing-quotas", M{"positionId": position, "effectiveDate": "2027-04-01", "quota": 1, "reason": "一份正式名额"}, f.NewID(), 200)
	person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "录用周平", "primaryDocument": M{"kind": "passport", "number": "REC-50-P"}}, "", 200)["id"].(string)
	terms := M{"number": "录用通知650", "person": person, "employer": x.entity, "position": position, "arrival": "2027-05-01", "reserveFrom": "2027-04-01"}
	doc := M{"operation": "issue", "businessDate": "2027-04-01", "basis": "已签发录用通知", "terms": terms}
	path := "/api/v1/recruiting/offers"
	key := f.NewID()
	db := x.h.f
	for _, invalid := range []M{{"amount": "4800.00", "currency": "CNY"}, {"amount": "-1", "currency": "CNY", "frequency": "MONTH"},
		{"amount": "4.8e3", "currency": "CNY", "frequency": "MONTH"}, {"amount": "4800.00", "currency": "元", "frequency": "MONTH"}} {
		terms["quote"] = invalid
		b.call("POST", path, doc, key, 400)
	}
	delete(terms, "quote")
	if db.scalar("SELECT count(*) FROM recruiting.offer_submission") != 0 || db.scalar("SELECT count(*) FROM recruiting.offer_revision") != 0 {
		t.Fatal("不完整或无效报价留下成功回执或录用修订")
	}
	usage := func(day string) M {
		return b.call("GET", "/api/v1/positions/"+position+"/replenishment?businessAt="+day, nil, "", 200)
	}
	// Hold publication after the cross-domain employer and assignment checks return.
	issueCheck := replaceAdminPurposeGrant(t, db, b)
	hold, err := db.admin.Begin(db.ctx)
	must(t, err)
	defer hold.Rollback(db.ctx)
	_, err = hold.Exec(db.ctx, "LOCK TABLE recruiting.outbox IN EXCLUSIVE MODE")
	must(t, err)
	expiry := time.Now().Add(1800 * time.Millisecond)
	grant := issueCheck(&expiry)
	result := make(chan int, 1)
	go func() {
		status, _, _ := b.response("POST", path, doc, key)
		result <- status
	}()
	waitForBlockedTransaction(t, db, hold.Conn().PgConn().PID())
	waitForStoredGrantExpiry(t, db, hold, grant)
	must(t, hold.Commit(db.ctx))
	if status := <-result; status != 403 || db.scalar("SELECT count(*) FROM recruiting.offer_submission") != 0 || usage("2027-05-01")["reserved"] != 0.0 {
		t.Fatalf("用途授权在录用发布前到期，返回 %d，要求拒绝且无回执、无名额占用", status)
	}
	issueCheck(nil)
	db.exec("ALTER TABLE recruiting.outbox ADD CONSTRAINT fail_offering CHECK(false) NOT VALID")
	b.call("POST", path, doc, key, 503)
	db.exec("ALTER TABLE recruiting.outbox DROP CONSTRAINT fail_offering")
	if usage("2027-05-01")["reserved"] != 0.0 || db.scalar("SELECT count(*) FROM recruiting.offer_submission") != 0 {
		t.Fatal("录用末步失败后留有名额或回执")
	}
	// With issue scope alone, emitting the notice cannot acquire a counted seat.
	x.h.policy("UPDATE access.offer_grant SET department_id=$2 WHERE principal_id=$1 AND action='reserve'", b.subject, f.NewID())
	b.call("POST", path, doc, key, 403)
	x.h.policy("UPDATE access.offer_grant SET department_id=NULL WHERE principal_id=$1 AND action='reserve'", b.subject)
	concurrencyKey := f.NewID()
	competitor := maps.Clone(doc)
	competingTerms := maps.Clone(terms)
	competingTerms["number"] = "同一末编另一份录用"
	competitor["terms"] = competingTerms
	stopWaits := watchOfferWaits(t, db)
	race := &offerWirePair{firstKey: key, secondKey: concurrencyKey, first: newOfferWireLog(), second: newOfferWireLog()}
	trace.active.Store(race)
	t.Cleanup(func() { trace.active.Store(nil) })
	replies := make(chan jointReply, 2)
	send := func(body M, submission string) {
		started := time.Now()
		wire := race.lookup(submission)
		timing := responseTiming{wire: wire.clientTrace()}
		status, v, err := b.responseTimed("POST", path, body, submission, &timing)
		wire.mark("client-call-return-" + offerWireError(err))
		at := func(when time.Time) string {
			if when.IsZero() {
				return "not_reached"
			}
			return when.Sub(started).Round(time.Microsecond).String()
		}
		var timeout net.Error
		arm := "first"
		if submission == race.secondKey {
			arm = "second"
		}
		t.Logf("offer-race arm=%s HTTP=%d headerHTTP=%d headers=%s body=%s elapsed=%s error[%T]=%v deadline=%t timeout=%t",
			arm, status, timing.headerStatus, at(timing.headers), at(timing.body), time.Since(started).Round(time.Microsecond),
			err, err, errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout())
		replies <- jointReply{status, v, err}
	}
	go send(doc, key)
	go send(competitor, concurrencyKey)
	one, two := <-replies, <-replies
	stopWaits()
	t.Logf("offer-wire clients-collected first %s", race.first.snapshot())
	t.Logf("offer-wire clients-collected second %s", race.second.snapshot())
	if one.status == 409 {
		one, two = two, one
	}
	usageStatus, resultUsage, usageErr := b.response("GET", "/api/v1/positions/"+position+"/replenishment?businessAt=2027-05-01", nil, "")
	var receipts, revisions int
	observe, cancel := context.WithTimeout(db.ctx, time.Second)
	receiptErr := db.admin.QueryRow(observe, `SELECT
	  (SELECT count(*) FROM recruiting.offer_submission WHERE submission_id IN ($1,$2) AND offer_id IS NOT NULL),
	  (SELECT count(*) FROM recruiting.offer_revision)`, key, concurrencyKey).Scan(&receipts, &revisions)
	cancel()
	t.Logf("offer-race readback HTTP=%d reserved=%v usage_error=%v receipts=%d revisions=%d receipt_error=%v",
		usageStatus, resultUsage["reserved"], usageErr, receipts, revisions, receiptErr)
	if one.err != nil || two.err != nil || one.status != 200 || two.status != 409 ||
		usageErr != nil || usageStatus != 200 || resultUsage["reserved"] != 1.0 {
		// Neither the client deadline nor immediate business readback waits
		// for the diagnostic window. A late handler may still report its last stage.
		drained := race.waitForHandlers(750 * time.Millisecond)
		trace.active.Store(nil)
		t.Logf("offer-wire bounded-follow-up both_keys_seen_handler_return=%t first %s", drained, race.first.snapshot())
		t.Logf("offer-wire bounded-follow-up both_keys_seen_handler_return=%t second %s", drained, race.second.snapshot())
		t.Fatalf("末编争抢预期 200/409 和一份名额，实际 HTTP %d/%d (%v/%v)，名额接口 HTTP %d (%v)，占用 %v",
			one.status, two.status, one.err, two.err, usageStatus, usageErr, resultUsage["reserved"])
	}
	trace.active.Store(nil) // The existing same-key replay is not part of the race.
	saved := one.body
	if saved["submissionId"] == concurrencyKey {
		key = concurrencyKey
		doc = competitor
	}
	id := saved["id"].(string)
	detail := path + "/" + id
	original := b.call("GET", detail, nil, "", 200)
	if b.call("POST", path, doc, key, 200)["id"] != id || original["status"] != "issued" || original["personName"] != "录用周平" || original["employerAdoption"].([]any)[0].(M)["declaration"] == nil {
		t.Fatal(original)
	}
	segs := original["segments"].([]any)
	if len(segs) == 0 || segs[0].(M)["seats"] != 1.0 || segs[0].(M)["quotaSource"] == nil || segs[0].(M)["recruitingCoverage"] == nil {
		t.Fatal(segs)
	}
	other := maps.Clone(doc)
	otherTerms := maps.Clone(terms)
	otherTerms["number"] = "第二份"
	other["terms"] = otherTerms
	b.call("POST", path, other, f.NewID(), 409)
	releasedFirst := b.call("POST", detail+"/changes", M{"operation": "release", "businessDate": "2027-04-02", "basis": "先由招聘释放", "expected": saved["version"]}, f.NewID(), 200)
	b.call("POST", detail+"/changes", M{"operation": "accept", "businessDate": "2027-04-03", "basis": "份额缺失时尝试登记接受", "expected": releasedFirst["version"]}, f.NewID(), 409)
	reservedAgain := b.call("POST", detail+"/changes", M{"operation": "reserve", "businessDate": "2027-04-04", "basis": "恢复本份录用预留", "expected": releasedFirst["version"]}, f.NewID(), 200)
	b.call("POST", detail+"/changes", M{"operation": "accept", "businessDate": "2027-04-05", "basis": "本人已书面接受", "expected": reservedAgain["version"]}, f.NewID(), 200)
	accepted := b.call("GET", detail, nil, "", 200)
	if accepted["status"] != "accepted" || len(accepted["revisions"].([]any)) != 4 {
		t.Fatal(accepted)
	}
	released := b.call("POST", detail+"/changes", M{"operation": "release", "businessDate": "2027-04-15", "basis": "原份额释放", "expected": accepted["version"]}, f.NewID(), 200)
	read := b.call("GET", detail, nil, "", 200)
	if read["segments"].([]any)[1].(M)["until"] != "2027-04-15" {
		t.Fatal(read)
	}
	b.call("POST", detail+"/changes", M{"operation": "reserve", "businessDate": "2027-04-20", "basis": "重新取得份额", "expected": released["version"]}, f.NewID(), 200)
	if len(b.call("GET", detail, nil, "", 200)["segments"].([]any)) != 3 {
		t.Fatal("重新预留覆盖了原历史")
	}
	unused := f.NewID()
	resolved := b.call("POST", "/api/v1/recruiting/submissions/"+unused+"/resolve", M{}, "", 200)
	if resolved["outcome"] != "not_applied" {
		t.Fatal(resolved)
	}
	b.call("POST", path, other, unused, 409)
	x.h.policy("DELETE FROM access.offer_grant WHERE principal_id=$1 AND action='read'", b.subject)
	b.call("GET", detail, nil, "", 403)
	b.call("GET", path, nil, "", 403)
	b.call("POST", "/api/v1/recruiting/submissions/"+key+"/resolve", M{}, "", 403)
	b.call("POST", path, doc, key, 403)
}

// This private fixture observes existing waits without holding a product lock
// or retaining SQL text. It keeps at most eight distinct waiter/event pairs.
func watchOfferWaits(t *testing.T, db *fixture) func() {
	t.Helper()
	ctx, stop := context.WithCancel(db.ctx)
	t.Cleanup(stop)
	type observations struct {
		waits  []string
		missed int
	}
	done := make(chan observations, 1)
	started := time.Now()
	go func() {
		found := observations{}
		seen := make(map[string]bool)
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		defer func() { done <- found }()
		const sample = `SELECT DISTINCT concat(w.pid,'→',h.pid,' ',w.wait_event_type,'/',w.wait_event,
		  ' blocker=',h.state,'/',coalesce(h.wait_event,'none'))
		  FROM pg_stat_activity w CROSS JOIN LATERAL unnest(pg_blocking_pids(w.pid)) p(pid)
		  JOIN pg_stat_activity h ON h.pid=p.pid WHERE w.datname=current_database()`
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			read, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
			rows, err := db.admin.Query(read, sample)
			if err == nil {
				for rows.Next() {
					var wait string
					if rows.Scan(&wait) == nil && !seen[wait] && len(found.waits) < 8 {
						seen[wait] = true
						found.waits = append(found.waits, time.Since(started).Round(time.Millisecond).String()+" "+wait)
					}
				}
				err = rows.Err()
				rows.Close()
			}
			cancel()
			if err != nil && ctx.Err() == nil {
				found.missed++
			}
		}
	}()
	return func() {
		stop()
		found := <-done
		t.Logf("offer-race db_waits=%v sample_errors=%d", found.waits, found.missed)
	}
}

func TestOfferQueryCurrentAccessAndLifetime(t *testing.T) {
	type M = map[string]any
	x := setupAssignment(t)
	b, db := x.h.b, x.h.f
	const path = "/api/v1/recruiting/offers"
	day := "2027-04-01"
	rules := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", M{"expectedVersion": rules["version"], "row": M{"id": f.NewID(), "category": "Employee", "purpose": "recruit", "mode": "JobOnly", "from": day}}, f.NewID(), 200)
	var people, offers []string
	for _, sample := range []struct{ name, number string }{{"候选甲é", "通知-01"}, {"候选乙", "通知-02"}} {
		person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": sample.name}, "", 200)["id"].(string)
		offer := b.call("POST", path, M{"operation": "issue", "businessDate": day, "basis": "合成通知", "terms": M{"number": sample.number, "person": person, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": day, "reserveFrom": day}}, f.NewID(), 200)
		people = append(people, person)
		offers = append(offers, offer["id"].(string))
	}
	issue := func(actor *browser, keyword, person string) string {
		t.Helper()
		result := actor.call("POST", path+"/queries", M{"keyword": keyword, "person": person}, "", 200)
		ref, ok := result["ref"].(string)
		if !ok || !f.ValidID(ref) || len(result) != 1 {
			t.Fatal("签发结果应只含查询引用")
		}
		return ref
	}
	read := func(actor *browser, params, keyword string, expect ...string) {
		t.Helper()
		result := actor.call("GET", path+params, nil, "", 200)
		rows := result["offers"].([]any)
		if result["keyword"] != keyword || len(rows) != len(expect) {
			t.Fatalf("条件 %q 返回 %q 和 %d 行，预期 %d 行", keyword, result["keyword"], len(rows), len(expect))
		}
		for i, id := range expect {
			if rows[i].(M)["id"] != id {
				t.Fatal("行身份或排序错误")
			}
		}
	}
	refused := func(actor *browser, ref string, status int) {
		t.Helper()
		response := actor.call("GET", path+"?ref="+ref, nil, "", status)
		if response["keyword"] != nil || response["offers"] != nil {
			t.Fatal("不可用引用返回了条件或录用")
		}
	}
	reader := db.login("reader", db.readPassword)
	db.exec("DELETE FROM access.fixture_person_grant WHERE principal_id=$1", reader.subject)
	db.exec("INSERT INTO access.offer_grant(instance_id,principal_id,action,person_id) VALUES($1,$2,'read',$3)", db.instance, reader.subject, people[0])
	reader.call("POST", "/api/v1/persons/queries", M{"keyword": "甲"}, "", 403)
	read(b, "", "", offers...)
	read(b, "?person="+people[1], "", offers[1])
	read(reader, "", "", offers[0])
	ref := issue(reader, " 甲e\u0301 ", "")
	read(reader, "?ref="+ref, "甲é", offers[0])
	read(reader, "?ref="+issue(reader, "02", ""), "02")
	read(reader, "?ref="+issue(reader, "01", ""), "01", offers[0])
	scoped := issue(reader, "通知", people[0])
	read(reader, "?person="+people[0]+"&ref="+scoped, "通知", offers[0])
	refused(reader, scoped, 404)
	reader.call("POST", path+"/queries", M{"keyword": "乙", "person": people[1]}, "", 403)
	refused(b, ref, 404)
	second := db.login("reader", db.readPassword)
	refused(second, ref, 404)
	for _, bad := range []string{"", "bad", f.NewID()} {
		refused(reader, bad, 404)
	}
	reader.call("POST", path+"/queries", M{"keyword": strings.Repeat("甲", 201)}, "", 400)
	reader.call("POST", path+"/queries", M{"keyword": "  "}, "", 400)
	issue(reader, strings.Repeat("甲", 200), "")
	noCSRF := *reader
	noCSRF.csrf = ""
	noCSRF.call("POST", path+"/queries", M{"keyword": "甲"}, "", 403)
	other := &fixture{t: t, ctx: db.ctx, admin: db.admin, instance: f.NewID(), password: db.password}
	init := x.init
	init.Instance = other.instance
	must(t, bootstrap.Initialize(db.ctx, db.admin, init))
	var err error
	other.runtime, err = bootstrap.Open(db.ctx, db.runtime.Pool.Config().ConnString(), other.instance)
	must(t, err)
	t.Cleanup(other.runtime.Close)
	api := &bootstrap.API{Runtime: other.runtime, InsecureLocal: true}
	other.server = httptest.NewUnstartedServer(nil)
	api.Origin = "http://" + other.server.Listener.Addr().String()
	other.server.Config.Handler = api.Handler()
	other.server.Start()
	t.Cleanup(other.server.Close)
	foreign := other.login("admin", other.password)
	read(foreign, "", "")
	refused(foreign, ref, 404)
	if db.scalar("SELECT count(*) FROM recruiting.offer_query WHERE ref=$1 AND expires_at BETWEEN clock_timestamp()+interval '29 minutes' AND clock_timestamp()+interval '30 minutes'", ref) != 1 {
		t.Fatal("引用未按签发时间计时")
	}
	db.exec("UPDATE recruiting.offer_query SET expires_at=clock_timestamp()-interval '1 second' WHERE ref=$1", ref)
	refused(reader, ref, 404)
	cleanup := &recruitdb.Store{Pool: db.runtime.Pool, Instance: db.instance}
	must(t, cleanup.Sweep(db.ctx))
	if db.scalar("SELECT count(*) FROM recruiting.offer_query WHERE ref=$1", ref) != 0 {
		t.Fatal("过期引用未回收")
	}
	db.exec("DELETE FROM access.offer_grant WHERE principal_id=$1", reader.subject)
	refused(reader, scoped, 403)
	reader.call("POST", path+"/queries", M{"keyword": "甲"}, "", 403)
	adminRef := issue(b, "通知", "")
	reader.call("DELETE", "/api/v1/session", nil, "", 204)
	if db.scalar("SELECT count(*) FROM recruiting.offer_query WHERE subject=$1", reader.subject) != 0 {
		t.Fatal("注销后仍保留查询正文")
	}
	read(b, "?ref="+adminRef, "通知", offers...)
}
