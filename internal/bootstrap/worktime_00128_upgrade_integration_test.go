//go:build integration

package bootstrap_test

import (
	"crypto/sha256"
	"encoding/json"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	worktime "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgxpool"
)

const legacyAttendanceMonth = "2027-06"

func insertLegacyAttendance(t *testing.T, pool *pgxpool.Pool, instance, subject, assignment, source, person string) (string, string) {
	t.Helper()
	revision, request := foundation.NewID(), foundation.NewID()
	days := 22
	body, err := json.Marshal(worktime.Confirmation{Days: &days})
	must(t, err)
	digest := sha256.Sum256(append([]byte(assignment+"/"+legacyAttendanceMonth+"/attendance/"), body...))
	_, err = pool.Exec(t.Context(), `INSERT INTO worktime.publication
		(instance_id,revision,assignment_id,month,kind,version,subject_id,request_id,digest,
		 assignment_source,person_id,unit,days,operator_name,published_second,published_nanosecond)
		VALUES ($1,$2,$3,'2027-06-01','attendance',1,$4,$5,$6,$7,$8,'DAY',22,'合成旧经办','2027-07-01T01:02:03Z',123456789)`,
		instance, revision, assignment, subject, request, digest[:], source, person)
	must(t, err)
	return revision, request
}

func TestWorktime00128PreservesNonempty00127(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(version string) bool { return version <= "00127" })))
	var before int
	must(t, pool.QueryRow(ctx, "SELECT max(version_id) FROM goose_db_version WHERE is_applied").Scan(&before))
	if before != 127 {
		t.Fatalf("expected 00127 predecessor, got %d", before)
	}
	instance, subject := foundation.NewID(), foundation.NewID()
	assignment, source, person := foundation.NewID(), foundation.NewID(), foundation.NewID()
	revision, request := insertLegacyAttendance(t, pool, instance, subject, assignment, source, person)
	migrate := func() {
		t.Helper()
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	}
	migrate()
	migrate()
	var visits, next, coverage int
	var status string
	var recorded bool
	must(t, pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM worktime.publication WHERE instance_id=$1),
		(SELECT count(*) FROM goose_db_version WHERE version_id=128 AND is_applied),
		(SELECT count(*) FROM worktime.publication_coverage WHERE instance_id=$1 AND revision=$2),
		status,
		(assignment_source=$3 AND request_id=$4 AND days=22 AND published_nanosecond=123456789)
		FROM worktime.publication WHERE instance_id=$1 AND revision=$2`, instance, revision, source, request).
		Scan(&visits, &next, &coverage, &status, &recorded))
	if visits != 1 || next != 1 || coverage != 0 || status != "confirmed" || !recorded {
		t.Fatalf("old publication or migration ledger changed: %d %d %d %s %t", visits, next, coverage, status, recorded)
	}
	t.Logf("非空 00127 → 00128，旧出勤 %s、请求 %s、M04 来源 %s，重复升级仍保留原值", revision, request, source)
}

func TestWorktime00128RecoversCoverageFromRecordedM04(t *testing.T) {
	x := setupDatedAssignment(t, "2027-06-01", "合成旧假勤现权")
	f, clerk := x.h.f, x.h.b
	assignment := x.hire["assignment"].(string)
	term := clerk.call("GET", "/api/v1/assignments/"+assignment+"?businessAt=2027-06-01", nil, "", 200)
	source := term["sourceVersion"].(string)
	// A migrated confirmation has its real M04 origin and no persisted coverage rows.
	original, request := insertLegacyAttendance(t, f.admin, f.instance, clerk.subject, assignment, source, x.person)
	path := "/api/v1/worktime/assignments/" + assignment + "/attendance?month=" + legacyAttendanceMonth
	if replay := clerk.call("POST", path, planBody{"days": 22}, request, 200); replay["revision"] != original {
		t.Fatal("old request did not resolve the original", replay)
	}
	if unchanged := clerk.call("POST", path, planBody{"expectedRevision": original, "days": 22}, foundation.NewID(), 422); unchanged["code"] != "TIME_UNCHANGED" {
		t.Fatal("unchanged value should be rejected using the recorded M04 coverage", unchanged)
	}
	if count := f.scalar("SELECT count(*) FROM worktime.publication WHERE instance_id=$1", f.instance); count != 1 {
		t.Fatalf("replay and unchanged value wrote %d publications", count)
	}
	changed := clerk.call("POST", path, planBody{"expectedRevision": original, "days": 23}, foundation.NewID(), 200)
	if changed["previous"] != original || changed["days"] != 23.0 {
		t.Fatal("changed attendance did not link the old publication", changed)
	}
	old := clerk.call("GET", path+"&revision="+original, nil, "", 200)["record"].(planBody)
	if old["revision"] != original || old["days"] != 22.0 {
		t.Fatal("the original attendance was not retained", old)
	}
	t.Logf("当前 HTTP 按实际 M04 来源 %s 恢复覆盖，旧出勤 %s 保持 22 天，后继 %s 为 23 天", source, original, changed["revision"])
}
