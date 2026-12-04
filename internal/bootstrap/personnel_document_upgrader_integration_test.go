//go:build integration

package bootstrap_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPersonnelDocumentUpgraderTimeout(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00086" })))
	conn, err := pool.Acquire(ctx)
	must(t, err)
	defer conn.Release()
	people := 2
	if os.Getenv("CHNHCM_PERSONNEL_CAPACITY") == "1" {
		people = 30000
	}
	seedDocumentUpgradeHistory(t, conn, people)

	// Join on the original source and item. Missing, extra or changed rows must all fail.
	checkRows := func(projection string) {
		t.Helper()
		var total, mismatches int
		must(t, conn.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE old.digest IS DISTINCT FROM actual.digest)
			FROM original_documents old FULL JOIN (
				SELECT instance_id,person_id,version,item_id,md5((`+projection+`)::text) AS digest
				FROM personnel.document_payload v
			) actual USING (instance_id,person_id,version,item_id)`).Scan(&total, &mismatches))
		if total != people*20*2 || mismatches != 0 {
			t.Fatalf("compared %d source/document rows, %d differ", total, mismatches)
		}
	}

	bin := filepath.Join(t.TempDir(), "upgrader")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/upgrader")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build upgrader: %v: %s", err, output)
	}
	migrate := func(ctx context.Context, envTimeout string, flags ...string) (string, error) {
		cmd := exec.CommandContext(ctx, bin, append([]string{"-mode", "migrate"}, flags...)...)
		cmd.Env = append(os.Environ(), "CHNHCM_ADMIN_DATABASE_URL="+pool.Config().ConnString(), "CHNHCM_MIGRATION_TIMEOUT="+envTimeout)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// A reader holds the table while the deployer tries to start 00087.
	reader, err := conn.Begin(ctx)
	must(t, err)
	defer reader.Rollback(ctx)
	_, err = reader.Exec(ctx, `LOCK TABLE personnel.document_payload IN ACCESS SHARE MODE`)
	must(t, err)
	watchdog, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	output, err := migrate(watchdog, "3s")
	if err == nil || watchdog.Err() != nil || !strings.Contains(output, "deadline exceeded") || !strings.Contains(output, "version:87") {
		t.Fatalf("expected 00087 to hit the configured deadline: %v: %s", err, output)
	}
	must(t, reader.Rollback(ctx))
	var last int
	must(t, conn.QueryRow(ctx, "SELECT max(version_id) FROM goose_db_version WHERE is_applied").Scan(&last))
	if last != 86 {
		t.Fatalf("timeout advanced ledger to %05d", last)
	}
	checkRows("to_jsonb(v)")

	start := time.Now()
	if output, err = migrate(ctx, os.Getenv("CHNHCM_MIGRATION_TIMEOUT")); err != nil {
		t.Fatalf("upgrade after releasing the reader: %v: %s", err, output)
	}
	t.Logf("upgraded %d historical document rows in %s", people*20*2, time.Since(start))
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	checkRows(documentRowInBackupFormat)
	start = time.Now()
	if output, err = migrate(ctx, "1ns", "-migration-timeout", "5m"); err != nil {
		t.Fatalf("retry with command-line timeout: %v: %s", err, output)
	}
	t.Logf("reran upgrader in %s", time.Since(start))
	checkRows(documentRowInBackupFormat)
}

func seedDocumentUpgradeHistory(t *testing.T, conn *pgxpool.Conn, people int) {
	t.Helper()
	ctx := t.Context()
	tx, err := conn.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE sample_people ON COMMIT DROP AS
		SELECT '2b57e785-c4d2-46a2-a31e-a6aba4ba2a35'::uuid instance_id, gen_random_uuid() person_id,
			'P'||lpad(i::text,8,'0') number, gen_random_uuid() passport, gen_random_uuid() passport_revision,
			gen_random_uuid() other_document, gen_random_uuid() other_revision
		FROM generate_series(1,$1::int) i`, people)
	must(t, err)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE sample_sources ON COMMIT DROP AS
		SELECT p.*, n, gen_random_uuid() version FROM sample_people p CROSS JOIN generate_series(1,20) n;
		INSERT INTO personnel.person
			SELECT instance_id,person_id,number,version,'infinity','infinity','legacy','infinity','infinity'
			FROM sample_sources WHERE n=20;
		INSERT INTO personnel.number SELECT instance_id,number,person_id FROM sample_people;
		INSERT INTO personnel.source
			SELECT instance_id,person_id,version,lag(version) OVER (PARTITION BY person_id ORDER BY n),
				number,'71528a81-2541-4657-abc8-72c4d8003dd9','样本经办',date '2020-01-01'+n*interval '1 month',
				CASE WHEN n=1 THEN 'register' ELSE 'correct' END,NULL,'legacy',NULL FROM sample_sources;
		INSERT INTO personnel.identity_payload(instance_id,person_id,version,name)
			SELECT instance_id,person_id,version,'档案姓名'||number||'-'||n FROM sample_sources;
		INSERT INTO personnel.document_payload(instance_id,person_id,version,item_id,revision,ordinal,kind,number,
				attributes,issuing_country_adoption,long_term,is_primary,occupied)
			SELECT instance_id,person_id,version,item_id,revision,ordinal,kind,doc_number,
				CASE WHEN ordinal=0 THEN jsonb_build_object('documentName','证载姓名'||number,'issuingCountry','目录原文',
					'issuer','签发机关','issueDate','2016-02-29','expiryDate','2036-02-29')
					ELSE jsonb_build_object('issuingCountry','手工原文') END,
				CASE WHEN ordinal=0 THEN '{"id":"b1b7932f-282b-4423-8df2-adcd29369f2e","sourceVersion":"a259f76d-b0a5-47b4-97fe-030620342324",
					"recordId":"91616651-f945-4060-861e-0410ad91a946","revision":"3e2ec948-8a50-4a91-a42a-de2069092a23","date":"2020-02-01"}'::jsonb END,
				ordinal=1,ordinal=0,ordinal=0 AND n=20
			FROM sample_sources CROSS JOIN LATERAL (VALUES
				(0,passport,passport_revision,'passport','000A'||number),
				(1,other_document,other_revision,'other','000B'||number)
			) docs(ordinal,item_id,revision,kind,doc_number);
		CREATE TEMP TABLE original_documents AS
			SELECT instance_id,person_id,version,item_id,md5(to_jsonb(v)::text) AS digest FROM personnel.document_payload v;
		ANALYZE original_documents;
		ANALYZE personnel.document_payload`)
	must(t, err)
	must(t, tx.Commit(ctx))
}
