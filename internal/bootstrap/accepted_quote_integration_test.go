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
