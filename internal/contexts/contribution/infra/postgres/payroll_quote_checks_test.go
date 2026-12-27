package postgres

import (
	"context"
	"errors"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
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
			ctx := s.lockedQuote(s.WithPayrollOriginals(dbtx.With(t.Context(), tx)), q.Obligation.Authority)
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
		ctx := s.lockedQuote(s.WithPayrollOriginals(dbtx.With(t.Context(), tx)), q.Obligation.Authority)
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
				ctx = s.lockedQuote(ctx, q.Obligation.Authority)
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
