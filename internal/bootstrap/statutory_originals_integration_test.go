//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	contribution "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These are the original writer's wire values. The expected results deliberately
// do not use the new SQL projection or either domain's persistence structs.
func legacyStatutory(kind, person, assignment, revision, previous, authority string, refs []string, cents int) planBody {
	fact := planBody{"personId": person, "assignmentId": assignment, "month": "2027-04", "revision": revision,
		"authorityId": authority, "authorityRevisions": refs, "amountCents": cents, "region": "合成地区",
		"operator": "原确认经办", "basisKind": "SYNTHETIC", "evidence": "当时核定依据"}
	if previous != "" {
		fact["previous"] = previous
	}
	if kind == "tax" {
		fact["grossCents"] = 1000025
	} else {
		fact["employerCents"] = 20003
	}
	return fact
}

func insertLegacyStatutory(t *testing.T, pool *pgxpool.Pool, table, instance string, fact planBody) {
	t.Helper()
	_, err := pool.Exec(t.Context(), "INSERT INTO "+table+`(instance_id,person_id,month,revision,fact,subject_id,request_id,digest)
		VALUES ($1,$2,'2027-04-01',$3,$4,$5,$6,'old digest')`, instance, fact["personId"], fact["revision"], fact, f.NewID(), f.NewID())
	must(t, err)
}

func originalColumnsUpgrader(t *testing.T, pool *pgxpool.Pool) func() (string, error) {
	t.Helper()
	ctx := t.Context()
	bin := filepath.Join(t.TempDir(), "upgrader")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/upgrader")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build upgrader: %v %s", err, out)
	}
	return func() (string, error) {
		cmd := exec.CommandContext(ctx, bin, "-mode", "migrate")
		cmd.Env = append(os.Environ(), "CHNHCM_ADMIN_DATABASE_URL="+pool.Config().ConnString())
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func TestStatutoryOriginalsUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00088" })))
	instance, person, assignment, authority := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	v, d1, d2 := f.NewID(), f.NewID(), f.NewID()
	tables := []struct{ kind, table string }{{"tax", "tax.assessment"}, {"contribution", "contribution.obligation"}}
	type original struct {
		kind, revision string
		want           planBody
	}
	var expected []original
	for _, domain := range tables {
		first, second := f.NewID(), f.NewID()
		for _, record := range []planBody{
			legacyStatutory(domain.kind, person, assignment, first, "", authority, []string{v, d1, v, d2}, 12345),
			legacyStatutory(domain.kind, person, assignment, second, first, authority, []string{v, d2, v, d1, v, d1}, 0),
		} {
			insertLegacyStatutory(t, pool, domain.table, instance, record)
			var stamped []byte
			must(t, pool.QueryRow(ctx, "SELECT fact || jsonb_build_object('recordedAt',recorded_at) FROM "+domain.table+
				" WHERE instance_id=$1 AND revision=$2", instance, record["revision"]).Scan(&stamped))
			var want planBody
			must(t, json.Unmarshal(stamped, &want))
			expected = append(expected, original{domain.kind, record["revision"].(string), want})
		}
	}
	migrate := originalColumnsUpgrader(t, pool)
	// Simulate an unsupported historical field and a source membership that
	// cannot be paired. Keep the old data until the complete migration succeeds.
	_, err := pool.Exec(ctx, `ALTER TABLE tax.assessment DISABLE TRIGGER immutable_assessment;
		UPDATE tax.assessment SET fact=fact||'{"unknown":null,"authorityRevisions":[]}'::jsonb;
		ALTER TABLE tax.assessment ENABLE TRIGGER immutable_assessment`)
	must(t, err)
	checkRollback := func() {
		t.Helper()
		var rolledBack bool
		must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=92)
			AND to_regclass('tax.assessment_authority_use') IS NULL
			AND to_regclass('contribution.obligation_authority_use') IS NULL
			AND (SELECT count(*) FROM tax.assessment WHERE fact IS NOT NULL)=2
			AND (SELECT count(*) FROM contribution.obligation WHERE fact IS NOT NULL)=2`).Scan(&rolledBack))
		if !rolledBack {
			t.Fatal("failed migration changed originals, relations or the ledger")
		}
	}
	out, err := migrate()
	if err == nil || !strings.Contains(out, "tax.assessment.fact.unknown=2") || !strings.Contains(out, "tax.assessment.fact.authorityRevisions=2") {
		t.Fatalf("expected two rejected rows for both fields: %s %v", out, err)
	}
	checkRollback()
	var affected int
	must(t, pool.QueryRow(ctx, `SELECT count(*) FROM tax.assessment WHERE fact ? 'unknown' AND fact->'authorityRevisions'='[]'`).Scan(&affected))
	if affected != 2 {
		t.Fatal("original invalid inputs changed")
	}
	_, err = pool.Exec(ctx, "ALTER TABLE tax.assessment DISABLE TRIGGER immutable_assessment")
	must(t, err)
	for _, old := range expected {
		if old.kind == "tax" {
			value := maps.Clone(old.want)
			delete(value, "recordedAt")
			_, err = pool.Exec(ctx, "UPDATE tax.assessment SET fact=$3 WHERE instance_id=$1 AND revision=$2", instance, old.revision, value)
			must(t, err)
		}
	}
	_, err = pool.Exec(ctx, `ALTER TABLE tax.assessment ENABLE TRIGGER immutable_assessment;
		CREATE FUNCTION contribution.skip_prior_original() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
		CREATE TRIGGER skip_prior_original BEFORE UPDATE ON contribution.obligation FOR EACH ROW
		WHEN (NOT OLD.fact ? 'previous') EXECUTE FUNCTION contribution.skip_prior_original()`)
	must(t, err)
	out, err = migrate()
	if err == nil || !strings.Contains(out, "contribution.obligation.fact reconciliation (rows): 1") {
		t.Fatalf("expected one missed historic obligation: %s %v", out, err)
	}
	checkRollback()
	_, err = pool.Exec(ctx, "DROP TRIGGER skip_prior_original ON contribution.obligation; DROP FUNCTION contribution.skip_prior_original()")
	must(t, err)
	for attempt := 1; attempt <= 2; attempt++ {
		if out, err = migrate(); err != nil {
			t.Fatalf("upgrader attempt %d: %s %v", attempt, out, err)
		}
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			ctx := dbtx.With(ctx, tx)
			for _, old := range expected {
				var value any
				var e error
				if old.kind == "tax" {
					value, e = (&tax.Store{Instance: instance}).Original(ctx, person, "2027-04", old.revision)
				} else {
					value, e = (&contribution.Store{Instance: instance}).Original(ctx, person, "2027-04", old.revision)
				}
				if e != nil {
					return e
				}
				raw, e := json.Marshal(value)
				if e != nil {
					return e
				}
				var got planBody
				if e = json.Unmarshal(raw, &got); e != nil {
					return e
				}
				if !reflect.DeepEqual(got, old.want) {
					t.Errorf("attempt %d %s revision %s: got %v, want %v", attempt, old.kind, old.revision, got, old.want)
				}
			}
			return nil
		})
		must(t, err)
	}
	_, err = pool.Exec(ctx, "ALTER TABLE contribution.obligation_authority_use RENAME declaration_revision TO incorrect_revision")
	must(t, err)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("运行时接受了缺少声明修订的已迁移账本")
	}
	if _, err = migrate(); err == nil {
		t.Fatal("正式 upgrader 重跑时接受了与账本不符的明细列")
	}

}

func TestStatutoryOriginalsRetryAndPermissions(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "税费历史与撤权")
	for _, d := range []struct{ kind, role, table, other string }{{"tax", "withholding", "tax.assessment", "gross"}, {"contribution", "contribution", "contribution.obligation", "employerAmount"}} {
		x.declare226(x.sample.entity, d.role)
		url := "/api/v1/" + d.kind + "/assignments/" + x.id + "/assessment?month=2027-04"
		key := f.NewID()
		in := planBody{"authorityId": x.sample.entity, "amount": "123.45", d.other: "1000.01", "region": "合成地区", "basisKind": "SYNTHETIC", "evidence": "原文"}
		first := x.historicalAssessment(url, in, key, 200)
		changed := maps.Clone(in)
		changed["amount"] = "0.00"
		changed["expectedRevision"] = first["revision"]
		second := x.historicalAssessment(url, changed, f.NewID(), 200)
		original := url + "&revision=" + first["revision"].(string)
		if current := x.b.call("GET", url, nil, "", 200)["record"]; !reflect.DeepEqual(current, second) {
			t.Fatal("当前查回不等于更正结果")
		}
		if first["amountCents"] != 12345.0 || second["amountCents"] != 0.0 || second["previous"] != first["revision"] {
			t.Fatal("税费修订和金额有误", d.kind)
		}
		if !reflect.DeepEqual(first, x.b.call("GET", original, nil, "", 200)["record"]) || !reflect.DeepEqual(first, x.historicalAssessment(url, in, key, 200)) {
			t.Fatal("按原号查回与同内容重送应返回当时的确认")
		}
		x.historicalAssessment(url, changed, key, 409)
		x.historicalAssessment(url, changed, f.NewID(), 409)
		if x.f.scalar("SELECT count(*) FROM "+d.table) != 2 {
			t.Fatal("被拒绝的申请改变修订数")
		}
		x.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ($2,'payroll.read')", x.b.subject, d.kind+".assess")
		hidden := x.b.call("GET", original, nil, "", 404)
		absent := x.b.call("GET", url+"&revision="+f.NewID(), nil, "", 404)
		if !reflect.DeepEqual(hidden, absent) || hidden["code"] != "STATUTORY_ORIGINAL" {
			t.Fatal("受限原件与不存在的原件响应不同")
		}
		x.historicalAssessment(url, in, key, 403)
		if x.f.scalar("SELECT count(*) FROM "+d.table) != 2 {
			t.Fatal("撤权后修订数变化")
		}
	}
}
