//go:build integration

package bootstrap_test

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	workdb "chnhcm.local/chnhcm/internal/contexts/worktime/infra/postgres"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// The old release uses a publication timestamp independent of the database
// transaction time. Both must survive, including sub-microsecond precision.
func TestWorktimePublicationColumnsUpgrade(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00088" })))
	instance, subject := f.NewID(), f.NewID()
	post := work.Assignment{ID: f.NewID(), Person: f.NewID(), Source: f.NewID()}
	old := work.Publication{Revision: f.NewID(), Version: 1, Kind: "absence", Month: "2028-02",
		Assignment: post.ID, AssignmentSource: post.Source, Person: post.Person, Unit: "DAY", Days: 2,
		Dates: []string{"2028-02-13", "2028-02-29"}, Operator: "合成经办", RecordedAt: "2028-03-01T02:03:04.123456789Z"}
	total := old
	total.Revision, total.Kind, total.Days, total.Dates = f.NewID(), "attendance", 20, nil
	total.AbsenceCoverage, total.RecordedAt = old.Revision, "2028-03-01T02:03:05Z"
	corrected := total
	corrected.Revision, corrected.Version, corrected.Previous = f.NewID(), 2, total.Revision
	corrected.Days, corrected.Dates = 2, []string{"2028-02-18", "2028-02-24"}
	originals := []work.Publication{old, total, corrected}
	var requests []string
	for _, v := range originals {
		request := f.NewID()
		requests = append(requests, request)
		in := work.Confirmation{Expected: v.Previous, Days: &v.Days, Dates: v.Dates}
		raw, err := json.Marshal(in)
		must(t, err)
		digest := sha256.Sum256(append([]byte(post.ID+"/2028-02/"+v.Kind+"/"), raw...))
		_, err = pool.Exec(ctx, `INSERT INTO worktime.publication(instance_id,revision,assignment_id,month,kind,
			version,subject_id,request_id,digest,fact,recorded_at) VALUES($1,$2,$3,'2028-02-01',$4,$5,$6,$7,$8,$9,'2028-03-03')`,
			instance, v.Revision, post.ID, v.Kind, v.Version, subject, request, digest[:], v)
		must(t, err)
	}
	bin := filepath.Join(t.TempDir(), "upgrader")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/upgrader")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	migrate := func() (string, error) {
		cmd := exec.CommandContext(ctx, bin, "-mode", "migrate")
		cmd.Env = append(os.Environ(), "CHNHCM_ADMIN_DATABASE_URL="+pool.Config().ConnString())
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	execSQL := func(sql string) { t.Helper(); _, err := pool.Exec(ctx, sql); must(t, err) }
	readBackup := func() []string {
		t.Helper()
		rows, err := pool.Query(ctx, "SELECT to_jsonb(p)::text FROM worktime.publication p ORDER BY instance_id,revision")
		must(t, err)
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(t, err)
		return out
	}
	requireRollback := func(expected string, before []string) {
		t.Helper()
		out, err := migrate()
		if err == nil || !strings.Contains(out, expected) {
			t.Fatalf("expected %q: %v: %s", expected, err, out)
		}
		var rolledBack bool
		must(t, pool.QueryRow(ctx, `SELECT to_regclass('worktime.publication_date') IS NULL
			AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=89)`).Scan(&rolledBack))
		if !rolledBack || !slices.Equal(readBackup(), before) {
			t.Fatal("failed migration changed old schema, ledger or originals")
		}
	}
	execSQL(`ALTER TABLE worktime.publication DISABLE TRIGGER immutable_publication;
		UPDATE worktime.publication SET fact=fact || '{"unknown":true}' WHERE kind='attendance';
		ALTER TABLE worktime.publication ENABLE TRIGGER immutable_publication`)
	requireRollback("fact.keys=2", readBackup())
	execSQL(`ALTER TABLE worktime.publication DISABLE TRIGGER immutable_publication;
		UPDATE worktime.publication SET fact=fact-'unknown' WHERE kind='attendance';
		ALTER TABLE worktime.publication ENABLE TRIGGER immutable_publication;
		CREATE FUNCTION worktime.skip_old_publication() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
		CREATE TRIGGER skip_old_publication BEFORE UPDATE ON worktime.publication FOR EACH ROW
			WHEN(OLD.kind='attendance' AND OLD.version=1) EXECUTE FUNCTION worktime.skip_old_publication()`)
	requireRollback("fact reconciliation (rows): 1", readBackup())
	execSQL(`DROP TRIGGER skip_old_publication ON worktime.publication; DROP FUNCTION worktime.skip_old_publication()`)
	for range 2 {
		if out, err := migrate(); err != nil {
			t.Fatalf("upgrader: %v: %s", err, out)
		}
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	}
	store := workdb.Store{Instance: instance}
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	src := dbtx.With(ctx, tx)
	beforeCount := len(originals)
	for i, want := range originals {
		got, err := store.Original(src, post.ID, want.Revision)
		must(t, err)
		in := work.Confirmation{Expected: want.Previous, Days: &want.Days, Dates: want.Dates}
		replay, err := store.Confirm(src, post, want.Month, want.Kind, subject, "改名后", requests[i], in)
		must(t, err)
		for _, v := range []work.Publication{got, replay} {
			a, err := json.Marshal(v)
			must(t, err)
			b, err := json.Marshal(want)
			must(t, err)
			if string(a) != string(b) {
				t.Fatalf("original %s differs: %s", want.Revision, a)
			}
		}
	}
	otherDays := 1
	_, err = store.Confirm(src, post, total.Month, total.Kind, subject, "改名后", requests[1], work.Confirmation{Days: &otherDays})
	if fault, ok := err.(*f.Fault); !ok || fault.Code != "TIME_REQUEST" {
		t.Fatalf("changed request: %v", err)
	}
	post.Active = []f.Period{{From: "2028-02-01", Until: "2028-03-01"}}
	post.LegacyCoverage = post.Active // The caller recovered these dates from the pinned M04 source.
	_, err = store.Confirm(src, post, corrected.Month, corrected.Kind, subject, "改名后", f.NewID(),
		work.Confirmation{Expected: corrected.Revision, Days: &corrected.Days, Dates: corrected.Dates})
	if fault, ok := err.(*f.Fault); !ok || fault.Code != "TIME_UNCHANGED" {
		t.Fatalf("unchanged migrated confirmation: %v", err)
	}
	var count, dates, transactionTimes int
	must(t, tx.QueryRow(ctx, `SELECT count(*),(SELECT count(*) FROM worktime.publication_date),
		count(*) FILTER(WHERE recorded_at='2028-03-03') FROM worktime.publication`).Scan(&count, &dates, &transactionTimes))
	if count != beforeCount || dates != 4 || transactionTimes != beforeCount {
		t.Fatalf("publications=%d dates=%d original transaction times=%d", count, dates, transactionTimes)
	}

	// Hold the M04 identifier, dates, quantity and absence original constant.
	// Only the effective coverage differs from the reconstructed old span.
	post.Active = []f.Period{{From: "2028-02-10", Until: "2028-03-01"}}
	input := work.Confirmation{Expected: corrected.Revision, Days: &corrected.Days, Dates: corrected.Dates}
	updated, err := store.Confirm(src, post, corrected.Month, corrected.Kind, subject, "合成经办", f.NewID(), input)
	must(t, err)
	current, err := store.CurrentRevision(src, post.ID, corrected.Month, corrected.Kind)
	must(t, err)
	if current.Revision != updated.Revision || current.Previous != corrected.Revision ||
		current.AssignmentSource != corrected.AssignmentSource || current.AbsenceCoverage != corrected.AbsenceCoverage ||
		!slices.Equal(current.Coverage, post.Active) || current.Days == nil || *current.Days != corrected.Days ||
		!slices.Equal(current.Dates, corrected.Dates) {
		t.Fatalf("only the covered interval should change: %+v", current)
	}
	input.Expected = updated.Revision
	_, err = store.Confirm(src, post, corrected.Month, corrected.Kind, subject, "合成经办", f.NewID(), input)
	if fault, ok := err.(*f.Fault); !ok || fault.Code != "TIME_UNCHANGED" {
		t.Fatalf("unchanged current coverage must take precedence over legacy coverage: %v", err)
	}
	must(t, tx.QueryRow(ctx, "SELECT count(*) FROM worktime.publication").Scan(&count))
	if count != beforeCount+1 {
		t.Fatalf("coverage correction created %d publications", count-beforeCount)
	}
	t.Logf("仅覆盖从 2028-02-01 起缩至 02-10 起，出勤 %s → %s，新号再送相同覆盖未新增", corrected.Revision, updated.Revision)
}
