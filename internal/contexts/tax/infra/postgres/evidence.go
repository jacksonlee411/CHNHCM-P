package postgres

import (
	"context"
	"errors"
	"strings"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type deductionEvidence struct {
	category, item, person, beneficiary string
	share, monthly, ceiling, enjoyed    int64
}

// The ceiling precedes apportionment. Only amounts already enjoyed outside
// this ledger are imported. The live ledger subtracts its own uses separately.
func (e deductionEvidence) eligible() bool {
	if strings.TrimSpace(e.beneficiary) == "" || e.share <= 0 || e.share > 10000 {
		return false
	}
	if e.category == "none" {
		return e.item == "none" && e.person == e.beneficiary && e.monthly == 0 && e.share == 10000
	}
	if e.monthly <= 0 || e.ceiling <= 0 || e.enjoyed < 0 {
		return false
	}
	switch e.category {
	case "additional":
		switch e.item {
		case "elderCare", "childEducation", "infantCare", "continuingEducation", "housingRent", "housingLoanInterest":
		default:
			return false
		}
	case "other":
		if e.item != "annuity" {
			return false
		}
	case "exempt":
		if e.item != "statutoryAllowance" {
			return false
		}
	case "relief":
		if e.item != "disability" {
			return false
		}
	default:
		return false
	}
	limit := e.ceiling/10000*e.share + e.ceiling%10000*e.share/10000
	return e.monthly <= limit-e.enjoyed
}

// Called with the person's deduction lock held. A proof remains readable
// after replacement, but cannot be adopted by another transaction.
func (s *RegularStore) verifyDeclaration(ctx context.Context, rev string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var e deductionEvidence
	err = tx.QueryRow(ctx, `SELECT d.category,d.item,r.person_id::text,d.beneficiary,d.share_bps,d.monthly_cents,
 coalesce(p.ceiling,0),coalesce(p.enjoyed,0)
 FROM tax.source_record r JOIN tax.deduction d USING(instance_id,revision)
 LEFT JOIN tax.deduction_evidence p ON p.instance_id=d.instance_id AND p.proof_id=d.proof_id AND p.revision=d.proof_revision
 AND p.verified AND p.person_id=r.person_id AND p.category=d.category AND p.item=d.item AND p.beneficiary=d.beneficiary
 AND p.period @> r.period AND p.share_bps=d.share_bps AND isfinite(p.issued_at) AND p.issued_at<=p.recorded_at
 AND NOT EXISTS(SELECT FROM tax.deduction_evidence n WHERE n.instance_id=p.instance_id AND n.proof_id=p.proof_id
 AND (n.ordinal>p.ordinal OR n.person_id<>p.person_id OR n.item<>p.item OR n.beneficiary<>p.beneficiary OR n.category<>p.category))
 WHERE r.instance_id=$1 AND r.revision=$2 AND r.action<>'delete'`, s.Instance, rev).Scan(&e.category, &e.item, &e.person, &e.beneficiary, &e.share, &e.monthly, &e.ceiling, &e.enjoyed)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !e.eligible() {
		return pending()
	}
	return err
}
