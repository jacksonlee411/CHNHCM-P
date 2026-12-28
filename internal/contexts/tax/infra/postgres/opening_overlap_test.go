package postgres

import (
	"context"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type openingTx struct {
	pgx.Tx
	overlap bool
	reads   int
}
type noPriorProofs struct{ pgx.Rows }

func (noPriorProofs) Next() bool { return false }
func (noPriorProofs) Close()     {}
func (noPriorProofs) Err() error { return nil }
func (*openingTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return noPriorProofs{}, nil
}
func (tx *openingTx) QueryRow(context.Context, string, ...any) pgx.Row { return tx }
func (tx *openingTx) Scan(dest ...any) error {
	tx.reads++
	*dest[0].(*bool) = tx.overlap
	return nil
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
			tx := &openingTx{overlap: tc.overlap}
			store := &RegularStore{Store: &Store{Instance: f.NewID()}, Contributions: func(_ context.Context, plan p.Plan) (ContributionBasis, error) {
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
				if (err == nil) != tc.success || tx.reads != tc.reads*i || tc.success && len(b.Input.Contributions) != len(tc.proofs) {
					t.Fatal("未按本次核税顺序核对凭证和占用", err, tx.reads)
				}
			}
		})
	}
}
