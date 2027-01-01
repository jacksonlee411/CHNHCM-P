package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type openingTx struct {
	pgx.Tx
	overlap, seq        bool
	reads, prior        int
	readErr, restoreErr error
}
type openingFlag bool

func (flag openingFlag) Scan(dest ...any) error {
	*dest[0].(*bool) = bool(flag)
	return nil
}

type noPriorProofs struct{ pgx.Rows }

func (noPriorProofs) Next() bool { return false }
func (noPriorProofs) Close()     {}
func (noPriorProofs) Err() error { return nil }
func (tx *openingTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if tx.seq || !strings.Contains(sql, "FROM tax.applied_proof ") {
		return nil, errors.New("unexpected proof read")
	}
	tx.prior++
	return noPriorProofs{}, tx.readErr
}
func (tx *openingTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "current_setting('enable_seqscan')") {
		changed := tx.seq
		tx.seq = false
		return openingFlag(changed)
	}
	tx.reads++
	return openingFlag(tx.overlap)
}
func (tx *openingTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if tx.seq || sql != "SET LOCAL enable_seqscan=on" {
		return pgconn.CommandTag{}, errors.New("unexpected planner setting")
	}
	tx.seq = true
	return pgconn.CommandTag{}, tx.restoreErr
}

func TestPriorProofReadFailure(t *testing.T) {
	read, restore := errors.New("read"), errors.New("restore")
	for _, tx := range []*openingTx{
		{readErr: read}, {seq: true, readErr: read}, {seq: true, restoreErr: restore},
		{seq: true, readErr: read, restoreErr: restore},
	} {
		seq := tx.seq
		store := &RegularStore{Store: &Store{Instance: f.NewID()}}
		_, err := store.proofs(dbtx.With(t.Context(), tx), &assessmentBasis{})
		if err == nil || tx.reads != 0 || tx.prior != 1 || tx.seq != seq ||
			errors.Is(err, read) != (tx.readErr != nil) || errors.Is(err, restore) != (tx.restoreErr != nil) {
			t.Fatal("已用凭证或恢复设置失败应中止本次核税", err)
		}
	}
}

func TestOpeningOverlapPerAssessment(t *testing.T) {
	proof := ContributionProof{Account: f.NewID(), Person: f.NewID(), Obligation: f.NewID(), Revision: f.NewID(), ProofRevision: f.NewID(), Kind: "housing", Month: "2025-05", Origin: "payment", Event: "event", Line: "line", SourceVersion: "one", BusinessDay: "2025-05-01", Status: "unknown"}
	bad := proof
	bad.Month = "2025-04"
	housing := proof
	housing.TransferHousing = true
	second := proof
	second.Kind = "medical"
	second.Line = "second"
	other := proof
	other.Person = f.NewID()
	for _, tc := range []struct {
		name    string
		proofs  []ContributionProof
		overlap bool
		reads   int
		success bool
	}{
		{"empty", nil, false, 0, true},
		{"wrong month", []ContributionProof{bad}, false, 0, false},
		{"first limit", []ContributionProof{housing}, false, 0, false},
		{"same month", []ContributionProof{proof, second}, false, 1, true},
		{"unknown still conflicts", []ContributionProof{proof}, true, 1, false},
		{"second person", []ContributionProof{proof, other}, false, 1, false},
		{"second limit", []ContributionProof{proof, housing}, false, 1, false},
		{"second month", []ContributionProof{proof, bad}, false, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &openingTx{overlap: tc.overlap, seq: true}
			store := &RegularStore{Store: &Store{Instance: f.NewID()}, Contributions: func(_ context.Context, plan p.Plan) (ContributionBasis, error) {
				if !tx.seq {
					t.Fatal("参缴读取前未恢复原设置")
				}
				return ContributionBasis{Revision: plan.ContributionRevision, Expected: []string{}, Proofs: tc.proofs}, nil
			}}
			ctx := dbtx.With(t.Context(), tx)
			var original assessmentBasis
			original.Account.Person = proof.Person
			original.Plan.Month = proof.Month
			original.Input.Date = "2025-05-30"
			original.Plan.ContributionRevision = f.NewID()
			for i := 1; i <= 2; i++ {
				b := original
				_, err := store.proofs(ctx, &b)
				if (err == nil) != tc.success || tx.prior != i || tx.reads != tc.reads*i || tc.success && len(b.Input.Contributions) != len(tc.proofs) {
					t.Fatal("未按本次核税顺序核对凭证和占用", err, tx.reads)
				}
			}
		})
	}
}
