package postgres

import (
	"context"
	"errors"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type quoteTestTx struct {
	pgx.Tx
	sent           *pgx.Batch
	reads, closed  int
	mismatch, fail int
	closeErr       error
}
type quoteResults struct {
	pgx.BatchResults
	tx *quoteTestTx
}
type quoteRow struct{ tx *quoteTestTx }

func (tx *quoteTestTx) QueryRow(context.Context, string, ...any) pgx.Row { return quoteRow{tx} }
func (tx *quoteTestTx) SendBatch(_ context.Context, b *pgx.Batch) pgx.BatchResults {
	tx.sent = b
	return &quoteResults{tx: tx}
}
func (r *quoteResults) QueryRow() pgx.Row { return quoteRow{r.tx} }
func (r *quoteResults) Close() error      { r.tx.closed++; return r.tx.closeErr }
func (r quoteRow) Scan(v ...any) error {
	tx := r.tx
	tx.reads++
	if tx.reads == tx.fail {
		return context.Canceled
	}
	*v[0].(*bool) = tx.reads != tx.mismatch
	return nil
}

func TestPayrollQuoteLineChecks(t *testing.T) {
	s := &Store{Instance: "unit"}
	q := p.QuoteResult{Obligation: p.Obligation{Authority: "employer"}, Lines: []p.ObligationLine{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}}
	broken := errors.New("failed query in remaining results")
	for _, tc := range []struct {
		name           string
		mismatch, fail int
		closeErr       error
		wantReads      int
		want           error
	}{
		{"complete", 0, 0, nil, 5, nil},
		{"absent", 2, 0, nil, 2, nil},
		{"canceled", 0, 3, nil, 3, context.Canceled},
		{"drain", 2, 0, broken, 2, broken},
		{"close", 0, 0, broken, 5, broken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &quoteTestTx{mismatch: tc.mismatch, fail: tc.fail, closeErr: tc.closeErr}
			ctx := s.lockedQuote(s.WithPayrollOriginals(dbtx.With(t.Context(), tx)), q.Obligation.Authority, q.Obligation.Person)
			err := s.matchAssessment(ctx, q)
			if tc.name == "absent" {
				if err == nil || err.Error() != missing().Error() {
					t.Fatalf("missing original: %v", err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("wrong result: %v", err)
			}
			if tx.sent == nil || tx.sent.Len() != 5 || tx.closed != 1 || tx.reads != tc.wantReads {
				t.Fatalf("reads=%d closes=%d", tx.reads, tx.closed)
			}
			for i, r := range tx.sent.QueuedQueries {
				if len(r.Arguments) != 31 || r.Arguments[2] != q.Lines[i].ID {
					t.Fatal("wrong original or order", i)
				}
			}
		})
	}
	t.Run("live mismatch", func(t *testing.T) {
		tx := &quoteTestTx{mismatch: 4}
		ctx := s.lockedQuote(s.WithPayrollOriginals(dbtx.With(t.Context(), tx)), q.Obligation.Authority, q.Obligation.Person)
		err := s.verifyCurrentLines(ctx, q.Obligation, q.Lines)
		if !errors.As(err, new(verificationFailure)) || tx.reads != 4 || tx.closed != 1 || tx.sent == nil || tx.sent.Len() != 5 {
			t.Fatalf("live verification: %v", err)
		}
		for i, r := range tx.sent.QueuedQueries {
			if len(r.Arguments) != 32 || r.Arguments[24] != q.Lines[i].ID {
				t.Fatal("wrong live line or order", i)
			}
		}
	})
	for _, path := range []string{"individual", "unlocked", "other authority", "other transaction", "other instance", "single"} {
		t.Run(path, func(t *testing.T) {
			tx := new(quoteTestTx)
			ctx := dbtx.With(t.Context(), tx)
			copy := q
			store := s
			if path != "individual" {
				ctx = s.WithPayrollOriginals(ctx)
			}
			if path != "unlocked" {
				ctx = s.lockedQuote(ctx, q.Obligation.Authority, q.Obligation.Person)
			}
			switch path {
			case "other authority":
				copy.Obligation.Authority = "other"
			case "other transaction":
				tx = new(quoteTestTx)
				ctx = dbtx.With(ctx, tx)
			case "other instance":
				store = &Store{Instance: "other"}
			case "single":
				copy.Lines = copy.Lines[:1]
			}
			if err := store.matchAssessment(ctx, copy); err != nil || tx.sent != nil || tx.reads != len(copy.Lines) {
				t.Fatalf("unexpected batch or read failure: %v", err)
			}
		})
	}
}

func TestSealEvidenceVerification(t *testing.T) {
	s := &Store{Instance: f.NewID()}
	tx := &quoteTestTx{mismatch: 1}
	ctx := s.WithSealOriginals(dbtx.With(t.Context(), tx))
	var v record
	v.ID, v.kind, v.Action, v.Revision = f.NewID(), "proof", "create", f.NewID()
	v.Authority, v.person, v.account = f.NewID(), f.NewID(), f.NewID()
	amount := int64(12500)
	v.Proof = &p.ProofInput{Enrollment: f.NewID(), EnrollmentVersion: f.NewID(), Amount: &amount}
	setup := ctx.Value(setupKey{}).(*payrollSetup)
	key := [3]string{"proof", "", v.Revision}
	setup.originals[key] = copyPayrollSource(v)
	locked := s.lockedQuote(ctx, v.Authority, v.person)
	if err := s.matchQuotedProof(locked, v); !errors.As(err, new(incompleteSource)) {
		t.Fatal("接受了原件不符的凭证", err)
	}
	for range 2 {
		if err := s.matchQuotedProof(locked, copyPayrollSource(v)); err != nil {
			t.Fatal(err)
		}
	}
	if tx.reads != 2 {
		t.Fatal("首次失败后须重查，成功且相同才可复用", tx.reads)
	}
	check := func(c context.Context, store *Store, db *quoteTestTx, r record) {
		t.Helper()
		before := db.reads
		if err := store.matchQuotedProof(c, r); err != nil || db.reads != before+1 {
			t.Fatal("不应复用", err, db.reads, before)
		}
	}
	amount++
	check(locked, s, tx, v)
	amount--
	other := new(quoteTestTx)
	check(dbtx.With(locked, other), s, other, v)
	check(locked, &Store{Instance: f.NewID()}, tx, v)
	check(ctx, s, tx, v)
	check(s.lockedQuote(ctx, f.NewID(), v.person), s, tx, v)
	check(s.lockedQuote(ctx, v.Authority, f.NewID()), s, tx, v)
	child := context.WithValue(dbtx.With(ctx, other), quoteKey{}, &payrollQuote{setup: setup, tx: other, authority: v.Authority, person: v.person})
	check(child, s, other, v)
	segment := s.WithPayrollOriginals(ctx)
	segment.Value(setupKey{}).(*payrollSetup).originals[key] = copyPayrollSource(v)
	for range 2 {
		check(s.lockedQuote(segment, v.Authority, v.person), s, tx, v)
	}
	v.Action = "delete"
	setup.originals[key] = copyPayrollSource(v)
	check(locked, s, tx, v)
}
