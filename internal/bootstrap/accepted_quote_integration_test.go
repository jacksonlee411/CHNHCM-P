//go:build integration

package bootstrap_test

import (
	"errors"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	recruit "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Exercise the same authenticated transaction and public ports used by a salary consumer.
type offerPayReader struct {
	x          assignmentFixture
	enterprise string
	c          f.Credentials
}

func newOfferPayReader(t *testing.T, x assignmentFixture) offerPayReader {
	t.Helper()
	db := x.h.f
	r := offerPayReader{x: x, c: geoCredentials203(t, db, "admin", db.password)}
	must(t, db.admin.QueryRow(db.ctx, "SELECT enterprise_id FROM organization.enterprise WHERE instance_id=$1", db.instance).Scan(&r.enterprise))
	return r
}

func (r offerPayReader) read(t *testing.T, person, assignment string, supplied *staff.HireOfferRef) (*staff.HireOfferRef, recruit.AcceptedOfferQuote, error) {
	t.Helper()
	db := r.x.h.f
	tx, err := db.runtime.Pool.Begin(db.ctx)
	must(t, err)
	defer tx.Rollback(db.ctx)
	return r.readIn(t, tx, person, assignment, supplied)
}

func (r offerPayReader) readIn(t *testing.T, tx pgx.Tx, person, assignment string, supplied *staff.HireOfferRef) (*staff.HireOfferRef, recruit.AcceptedOfferQuote, error) {
	t.Helper()
	db := r.x.h.f
	g, err := db.runtime.Management.(*accessdb.Store).Guard(db.ctx, tx, r.c)
	must(t, err)
	ctx := dbtx.With(g.Bind(db.ctx), tx)
	ref, err := db.runtime.Hires.(staff.HireOfferSources).HireOfferForPay(ctx, r.enterprise, g.Principal().ID, person, assignment, "2027-05-07", "2027-04-01")
	if err != nil || ref == nil {
		return ref, recruit.AcceptedOfferQuote{}, err
	}
	if supplied != nil {
		ref = supplied
	}
	q, err := db.runtime.Offers.(recruit.AcceptedQuoteSources).AcceptedQuoteForHire(ctx, r.c, person, assignment, ref.OfferID, ref.HandoffVersion, ref.HireAction, ref.HireRevision)
	return ref, q, err
}

// An owner transaction in this disposable fixture hides one handoff at a time.
// Rollback restores the original table, its permissions and all its rows.
func (r offerPayReader) checkMissingHandoffs(t *testing.T, person, assignment string, want staff.HireOfferRef) {
	t.Helper()
	for _, part := range []struct{ schema, table string }{
		{"staffing", "hired_offer"}, {"recruiting", "hire_handoff"},
	} {
		t.Run(part.table, func(t *testing.T) {
			db := r.x.h.f
			tx, err := db.admin.Begin(db.ctx)
			must(t, err)
			defer tx.Rollback(db.ctx)
			table := pgx.Identifier{part.schema, part.table}.Sanitize()
			var count int
			must(t, tx.QueryRow(db.ctx, "SELECT count(*) FROM "+table).Scan(&count))
			if count != 1 {
				t.Fatalf("期望隔离样本只有一笔交接，实际 %d", count)
			}
			_, err = tx.Exec(db.ctx, "ALTER TABLE "+table+" RENAME TO original_handoff_for_test")
			must(t, err)
			original := pgx.Identifier{part.schema, "original_handoff_for_test"}.Sanitize()
			_, err = tx.Exec(db.ctx, "CREATE VIEW "+table+" AS SELECT * FROM "+original+" WHERE false")
			must(t, err)
			ref, q, err := r.readIn(t, tx, person, assignment, nil)
			expectQuoteFault(t, err, 409)
			if q != (recruit.AcceptedOfferQuote{}) || (part.schema == "staffing" && ref != nil) || (part.schema == "recruiting" && (ref == nil || *ref != want)) {
				t.Fatalf("单侧缺交接时来源裁决不符 %v %+v", ref, q)
			}
		})
	}
}

func expectQuoteFault(t *testing.T, err error, status int) {
	t.Helper()
	var fault *f.Fault
	if !errors.As(err, &fault) || fault.Status != status {
		t.Fatalf("期望 %d，实际 %v", status, err)
	}
}

func (r offerPayReader) verifyExpiry(t *testing.T, person string) {
	t.Helper()
	db := r.x.h.f
	var until time.Time
	must(t, db.admin.QueryRow(db.ctx, `UPDATE access.offer_grant SET expires_at=clock_timestamp()+interval '2 seconds'
		WHERE instance_id=$1 AND principal_id=$2 AND action='read_quote' AND person_id=$3 RETURNING expires_at`, db.instance, r.x.h.b.subject, person).Scan(&until))
	tx, err := db.runtime.Pool.Begin(db.ctx)
	must(t, err)
	defer tx.Rollback(db.ctx)
	store := db.runtime.Management.(*accessdb.Store)
	g, err := store.Guard(db.ctx, tx, r.c)
	must(t, err)
	ok, err := store.OfferAllowed(g.Bind(db.ctx), tx, g.Principal().ID, "read_quote", person, r.x.entity, r.x.dep, false)
	must(t, err)
	if !ok {
		t.Fatal("限时报价权在读取时应有效")
	}
	_, err = tx.Exec(db.ctx, "SELECT pg_sleep_until($1)", until)
	must(t, err)
	expectQuoteFault(t, g.ValidateUse(), 403)
	must(t, tx.Rollback(db.ctx))
	db.exec("UPDATE access.offer_grant SET expires_at=NULL WHERE instance_id=$1 AND principal_id=$2 AND action='read_quote' AND person_id=$3", db.instance, r.x.h.b.subject, person)
}
