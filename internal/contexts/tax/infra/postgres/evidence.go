package postgres

import (
	"context"
	"errors"
	"strings"

	f "chnhcm.local/chnhcm/internal/foundation"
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
func (s *RegularStore) verifyDeclaration(ctx context.Context, rev, cutoff string) error {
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
 AND ($3::text='' OR (p.issued_at AT TIME ZONE 'Asia/Shanghai')::date<=nullif($3,'')::date)
 AND NOT EXISTS(SELECT FROM tax.deduction_evidence n WHERE n.instance_id=p.instance_id AND n.proof_id=p.proof_id
 AND (n.ordinal>p.ordinal OR n.person_id<>p.person_id OR n.item<>p.item OR n.beneficiary<>p.beneficiary OR n.category<>p.category))
 WHERE r.instance_id=$1 AND r.revision=$2 AND r.action<>'delete'
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)`, s.Instance, rev, cutoff).Scan(&e.category, &e.item, &e.person, &e.beneficiary, &e.share, &e.monthly, &e.ceiling, &e.enjoyed)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !e.eligible() {
		// Only a successor of an existing original proves that it changed.
		// A missing proof cannot be treated as a known withdrawal.
		var changed bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
   SELECT FROM tax.deduction d JOIN tax.source_record r USING(instance_id,revision)
   LEFT JOIN tax.deduction_evidence p ON (p.instance_id,p.proof_id,p.revision)=(d.instance_id,d.proof_id,d.proof_revision)
   WHERE d.instance_id=$1 AND d.revision=$2 AND (d.category='none' OR p.revision IS NOT NULL)
    AND (EXISTS (SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)
     OR EXISTS (SELECT FROM tax.deduction_evidence n WHERE n.instance_id=p.instance_id AND n.proof_id=p.proof_id AND n.ordinal>p.ordinal)))`, s.Instance, rev).Scan(&changed)
		if err != nil {
			return err
		}
		if changed {
			return adoptionChanged()
		}
		return pending()
	}
	return err
}

// Never silently replace an opening's proof by a later declaration. Its
// sources, share and allocation must still justify the original monthly sum.
func (s *RegularStore) checkOpeningUses(ctx context.Context, l accountState) error {
	return s.openingDeductions(ctx, l, newDeductionHistory())
}

func (s *RegularStore) openingDeductions(ctx context.Context, l accountState, h deductionHistory) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var complete bool
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS(
 SELECT FROM tax.opening_month m WHERE m.instance_id=$1 AND m.revision=$2 AND m.additional<>coalesce((
 SELECT sum(u.cents) FROM tax.deduction_use u WHERE u.instance_id=m.instance_id AND u.revision=m.revision AND u.opening_revision=m.revision AND u.month=m.month),0))
 AND NOT EXISTS(SELECT FROM tax.deduction_use u WHERE u.instance_id=$1 AND u.opening_revision=$2 AND u.revision=$2 AND ($3::bigint=0 OR NOT EXISTS(
 SELECT FROM tax.opening_month m WHERE m.instance_id=u.instance_id AND m.revision=u.opening_revision AND m.month=u.month)))`, s.Instance, l.Origin, l.opening.Additional).Scan(&complete)
	if err != nil {
		return err
	}
	if !complete {
		return pending()
	}
	// The zero case above excluded every use, including an orphan
	// outside the opening months. No declaration can remain to verify.
	if l.opening.Additional == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT u.deduction_revision::text,
 r.scope_id=$3 AND r.person_id=$4 AND d.category='additional' AND d.share_bps=u.share_bps
 AND d.monthly_cents>=u.cents AND r.period @> u.month AND m.additional=sum(u.cents) OVER(PARTITION BY u.month),
 to_char(u.month+interval '1 month - 1 day','YYYY-MM-DD'),u.cents,d.item,d.beneficiary
 FROM tax.deduction_use u JOIN tax.deduction d ON (d.instance_id,d.revision)=(u.instance_id,u.deduction_revision)
 JOIN tax.source_record r ON (r.instance_id,r.revision)=(d.instance_id,d.revision)
 JOIN tax.opening_month m ON (m.instance_id,m.revision,m.month)=(u.instance_id,u.opening_revision,u.month)
 WHERE u.instance_id=$1 AND u.opening_revision=$2 AND u.revision=$2`, s.Instance, l.Origin, l.Withholding, l.Person)
	if err != nil {
		return err
	}
	type basis struct {
		revision, date, item, beneficiary string
		cents                             int64
		valid                             bool
	}
	uses, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (basis, error) {
		var b basis
		return b, r.Scan(&b.revision, &b.valid, &b.date, &b.cents, &b.item, &b.beneficiary)
	})
	if err != nil {
		return err
	}
	// An inner join can lose an entire month, leaving no partition for
	// the window sum. Reconcile every positive line with the independently
	// verified opening before classifying any later change of declaration.
	remaining := l.opening.Additional
	seen := make(map[[2]string]bool, len(uses))
	for _, u := range uses {
		if !u.valid || u.cents <= 0 || u.cents > remaining || !f.ValidDate(u.date) {
			return pending()
		}
		month := u.date[:7]
		key := [2]string{u.revision, month}
		if seen[key] {
			return pending()
		}
		seen[key] = true
		unit := deductionSubject("additional", u.item, u.beneficiary, month)
		if h.add(l.Origin, u.revision, month, u.cents, unit) != nil {
			return pending()
		}
		remaining -= u.cents
	}
	if remaining != 0 {
		return pending()
	}
	var invalid error
	for _, u := range uses {
		if err = s.verifyDeclaration(ctx, u.revision, u.date); err != nil {
			if !isAdoptionChange(err) {
				return err
			}
			invalid = err
		}
	}
	return invalid
}
