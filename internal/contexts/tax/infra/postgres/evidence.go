package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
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
	// Compare both sides of this one opening once. The full join also
	// catches a use without a month, including a no-prior-income opening.
	var complete bool
	var amounts []int64
	err = tx.QueryRow(ctx, `SELECT NOT coalesce(bool_or(m.month IS NULL OR m.additional<>coalesce(u.used,0)),false),
    coalesce(array_agg(m.additional ORDER BY m.month) FILTER(WHERE m.month IS NOT NULL),ARRAY[]::bigint[])
 FROM (SELECT month,additional FROM tax.opening_month WHERE instance_id=$1 AND revision=$2) m
 FULL JOIN (SELECT month,sum(cents) AS used FROM tax.deduction_use
     WHERE instance_id=$1 AND revision=$2 AND opening_revision=$2 GROUP BY month) u ON m.month=u.month`, s.Instance, l.Origin).Scan(&complete, &amounts)
	if err != nil {
		return err
	}
	// Both the original ledger and a new opening require contiguous
	// months starting in January. Their checked total is independent
	// of this second read, including for an empty opening.
	if !complete || len(amounts) > 12 || len(amounts) == 0 && l.OpeningThrough != "" ||
		len(amounts) > 0 && l.OpeningThrough != fmt.Sprintf("%s-%02d", l.Year, len(amounts)) {
		return pending()
	}
	unallocated := l.opening.Additional
	for _, n := range amounts {
		if n < 0 || n > unallocated {
			return pending()
		}
		unallocated -= n
	}
	if unallocated != 0 {
		return pending()
	}
	// Uses must be strictly positive. A verified zero needs no proofs.
	if l.opening.Additional == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT u.deduction_revision::text,
 r.scope_id=$3 AND r.person_id=$4 AND d.category='additional' AND d.share_bps=u.share_bps
 AND d.monthly_cents>=u.cents AND r.period @> u.month,
 to_char(u.month+interval '1 month - 1 day','YYYY-MM-DD'),u.cents,d.item,d.beneficiary
 FROM tax.deduction_use u
 CROSS JOIN LATERAL (
    SELECT category,share_bps,monthly_cents,item,beneficiary FROM tax.deduction
    WHERE instance_id=$1 AND revision=u.deduction_revision OFFSET 0
 ) d
 CROSS JOIN LATERAL (
    SELECT person_id,scope_id,period FROM tax.source_record
    WHERE instance_id=$1 AND revision=u.deduction_revision OFFSET 0
 ) r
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
	// A join can lose an entire month. Match each detail against the
	// checked monthly amounts before classifying any change of proof.
	remaining := l.opening.Additional
	seen := make(map[[2]string]bool, len(uses))
	for _, u := range uses {
		if !u.valid || u.cents <= 0 || u.cents > remaining || !f.ValidDate(u.date) {
			return pending()
		}
		month := u.date[:7]
		n, err := strconv.Atoi(month[5:])
		if err != nil || month[:4] != l.Year || n < 1 || n > len(amounts) || u.cents > amounts[n-1] {
			return pending()
		}
		amounts[n-1] -= u.cents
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
