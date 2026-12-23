package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"slices"
)

// VerifyBonusArchive is an internal consistency check. It returns no
// employee information, creates no receipt and grants no rights. A cancelled
// first candidate remains the anchor even after later replacements.
func (s *Store) VerifyBonusArchive(ctx context.Context, pair string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var v, prior p.Settlement
	var digest, txID, feeID string
	var facts p.BonusStatement
	err = tx.QueryRow(ctx, `SELECT payroll.candidate_original_result(instance_id,candidate_id),statement_hash,tax_original::text,contribution_original::text,
        coalesce(prior_tax_original::text,''),coalesce(prior_contribution_original::text,'')
        FROM payroll.bonus_statement WHERE instance_id=$1 AND pair_id=$2`, s.Instance, pair).Scan(&v, &digest, &txID, &feeID, &facts.TaxOriginal, &facts.ContributionOriginal)
	if err != nil {
		return err
	}
	if !v.BonusOnly || v.Previous == v.ID {
		return noEvidence()
	}
	if v.Previous != "" {
		prior, err = s.previousSettlement(ctx, &unit{tx: tx}, v)
		if err != nil {
			return err
		}
	}
	facts.Instance, facts.Person, facts.Period, facts.Month = s.Instance, v.Person, v.Period, v.Month
	facts.Previous, facts.AdoptedTax, facts.AdoptedContribution = prior.ID, prior.Tax.Revision, prior.Contribution.Revision
	facts.Before, _, err = bonusEarnings(prior, nil)
	if err != nil {
		return err
	}
	original := map[string]p.BonusEarning{}
	for _, line := range facts.Before {
		if line.Grant != "" {
			original[line.Grant] = line
		}
	}
	facts.After, facts.GrossCents, err = bonusEarnings(v, original)
	if err != nil {
		return err
	}
	t, err := s.Tax.Original(ctx, v.Person, v.Month, v.Tax.Revision)
	if err != nil {
		return err
	}
	b, err := s.Contributions.Original(ctx, v.Person, v.Month, v.Contribution.Revision)
	if err != nil {
		return err
	}
	left, err := s.BonusTax.SeparateOriginal(ctx, v.Tax.Revision)
	if err != nil {
		return err
	}
	right, err := s.BonusContributions.SeparateOriginal(ctx, v.Contribution.Revision)
	if err != nil {
		return err
	}
	if left.Pair != pair || right.Pair != pair || left.Statement != digest || right.Statement != digest || left.Seal.Original != txID || right.Seal.Original != feeID || left.Other != feeID || right.Other != txID || t.GrossCents != facts.GrossCents {
		return noEvidence()
	}
	facts.TaxHead, facts.ContributionHead = t.Previous, b.Previous
	facts.Withholding = p.BonusResponsibility{Appointment: left.Seal.Appointment, Authority: t.Authority, Assignment: t.Assignment, Region: t.Region, Uses: t.AuthorityRevisions}
	facts.Contribution = p.BonusResponsibility{Appointment: right.Seal.Appointment, Authority: b.Authority, Assignment: b.Assignment, Region: b.Region, Uses: b.AuthorityRevisions}
	rows, err := tx.Query(ctx, `SELECT previous_side,position,record_number,assignment_id::text,assignment_source,to_char(lower(active),'YYYY-MM-DD'),
        to_char(upper(active),'YYYY-MM-DD'),bu,location,tax_uses::text[],contribution_uses::text[]
        FROM payroll.bonus_statement_segment WHERE instance_id=$1 AND pair_id=$2 ORDER BY previous_side,position`, s.Instance, pair)
	if err != nil {
		return err
	}
	defer rows.Close()
	var taxUses, feeUses []string
	for rows.Next() {
		var previous bool
		var pos int
		var seg p.BonusSegment
		if err = rows.Scan(&previous, &pos, &seg.RecordNumber, &seg.Assignment, &seg.Source, &seg.From, &seg.Until, &seg.BU, &seg.Location, &seg.TaxUses, &seg.ContributionUses); err != nil {
			return err
		}
		dest := &facts.Segments
		if previous {
			dest = &facts.PreviousSegments
		} else {
			taxUses = append(taxUses, seg.TaxUses...)
			feeUses = append(feeUses, seg.ContributionUses...)
		}
		if len(*dest)+1 != pos {
			return noEvidence()
		}
		*dest = append(*dest, seg)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rebuilt, err := bonusDigest(facts)
	if err != nil {
		return err
	}
	if rebuilt.Digest != digest || !slices.Equal(taxUses, t.AuthorityRevisions) || !slices.Equal(feeUses, b.AuthorityRevisions) {
		return noEvidence()
	}
	taxDoc := p.BonusDocument{Seal: left.Seal, Pair: pair, Other: feeID, Statement: digest, Kind: t.BasisKind, Reference: t.Evidence, Gross: t.GrossCents, Amount: t.AmountCents}
	feeDoc := p.BonusDocument{Seal: right.Seal, Pair: pair, Other: txID, Statement: digest, Kind: b.BasisKind, Reference: b.Evidence, EmployerReference: right.EmployerReference, Amount: b.AmountCents, Employer: b.EmployerCents}
	if !s.BonusAuthority.VerifyOriginal(s.Instance, "withholding", taxDoc) || !s.BonusAuthority.VerifyOriginal(s.Instance, "contribution", feeDoc) {
		return noEvidence()
	}
	return nil
}
