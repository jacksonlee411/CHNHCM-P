//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestHRServiceUpgradeKeepsUnregisteredOriginals(t *testing.T) {
	type M = map[string]any
	const previous = "071f3247570be0119daa4bba1127f6863a5ac45f"
	dir := staffingReleaseDump(t, previous, "CHNHCM_HR_SERVICE_DUMP_DIR", "TestBuildOriginalHRServiceContractFixture", "testdata/hr_service_00114_test.go")
	raw, err := os.ReadFile(filepath.Join(dir, "fixture.json"))
	must(t, err)
	var old struct {
		Instance, Password, Person, Employer, Department, BU, Relation, Term, Action, Revision, Source, Key, Contract string
		Command, Receipt                                                                                              M
		Items                                                                                                         []any
	}
	must(t, json.Unmarshal(raw, &old))
	// Restore the old program's read-back on a separate physical DB and run
	// the normal upgrader again before a legacy-authorized user reuses it.
	db := restoreStaffingRelease(t, dir, "hr_service_legacy", old.Instance, 114)
	ctx := t.Context()
	must(t, bootstrap.Migrate(ctx, db.admin, migrations.Files))
	// pg_restore creates fresh tables. Rebuild the optimizer statistics on the
	// restored copy before timing the ordinary authorization and contract reads.
	db.exec("ANALYZE")
	b := db.login("admin", old.Password)
	endpoint := "/api/v1/assignments/" + old.Term + "/contracts"
	v := b.call("GET", endpoint+"?businessAt=2027-05-01", nil, "", 200)
	if !reflect.DeepEqual(v["items"], old.Items) {
		t.Fatal("升级改写原合同或过程", v["items"])
	}
	if replay := b.call("POST", endpoint, old.Command, old.Key, 200); !reflect.DeepEqual(replay, old.Receipt) {
		t.Fatal("原请求重送改变了结果", replay)
	}
	if original := b.call("GET", "/api/v1/employment-contracts/"+old.Contract, nil, "", 200); original["number"] != "319-旧合同" {
		t.Fatal("原授权不能按原业务号读取")
	}
	if db.scalar("SELECT count(*) FROM staffing.contract_submission") != 1 || db.scalar("SELECT count(*) FROM staffing.contract_hr_service") != 0 || db.scalar("SELECT count(*) FROM staffing.hr_service_revision") != 0 {
		t.Fatal("升级或重送产生了新采用或业务回执")
	}
	s := db.runtime.Hires.(*staffdb.Store)
	tx, err := db.admin.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	bound := dbtx.With(ctx, tx)
	for _, assignment := range []string{"", old.Term} {
		fact, err := s.HRServiceAt(bound, old.Relation, assignment, "2027-05-01")
		must(t, err)
		if fact.SourceKind != "unregistered" || fact.Area != "" || fact.Revision != "" {
			t.Fatalf("旧 BU 或部门成为服务归属：%+v", fact)
		}
	}
	term, active, err := s.HRServiceReportTermAt(bound, old.Term, "2027-05-01")
	must(t, err)
	if !active || term.BU != old.BU || term.Employer != old.Employer || term.Department != old.Department || term.Person != old.Person || term.Employment != old.Relation || term.Action != old.Action || term.Revision != old.Revision || term.Source != old.Source {
		t.Fatal("报告任期或原采用与旧程序不同", term)
	}
	_, active, err = s.HRServiceReportTermAt(bound, old.Term, "2027-03-31")
	must(t, err)
	if active {
		t.Fatal("入职前一天被计入在任")
	}
	cursor, found, count := "", false, 0
	for {
		rows, err := s.HRServiceReportTerms(bound, "2027-05-01", cursor, 1)
		must(t, err)
		if len(rows) == 0 {
			break
		}
		if rows[0].Assignment <= cursor || count >= 2 {
			t.Fatal("分页重复", rows)
		}
		cursor = rows[0].Assignment
		found = found || rows[0] == term
		count++
	}
	if count != 2 || !found || !f.ValidID(old.Key) {
		t.Fatal("旧版的两个未登记任期未完整分页")
	}
}
