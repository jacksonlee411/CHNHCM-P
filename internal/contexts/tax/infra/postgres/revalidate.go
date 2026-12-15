package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// M11 must establish that the exact tax sources are still effective even
// after the consumer has rechecked its wage plan and social insurance.
func (s *RegularStore) checkTaxUse(ctx context.Context, l accountState, a anchor) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var v assessmentBasis
	v.Account = l
	var registration, identity, policy, revision, origin string
	err = tx.QueryRow(ctx, `SELECT t.revision::text,t.registration_revision::text,t.identity_revision::text,t.policy_revision::text,
 t.opening_revision::text,to_char(t.planned_date,'YYYY-MM-DD')
 FROM tax.regular_assessment t JOIN tax.promise p USING(instance_id,revision)
 WHERE t.instance_id=$1 AND p.id=$2 AND t.ledger_id=$3 AND p.result_id=$4`, s.Instance, a.commitment, l.ID, a.result).Scan(&revision, &registration, &identity, &policy, &origin, &v.Input.Date)
	if err != nil {
		return originalError(err)
	}
	if s.Employment == nil {
		return pending()
	}
	original, err := s.assessmentSlices(ctx, revision)
	if err != nil {
		return err
	}
	window := oneDay(v.Input.Date)
	window.From = l.Year + "-01-01"
	v.Slices, err = s.Employment(ctx, l.Person, l.Authority, window)
	if err != nil {
		return err
	}
	if !sameAssignments(original, v.Slices) {
		return adoptionChanged()
	}
	// Resolve all adopted rules by original revision before asking for
	// the effective set. A corrected registration may leave no matching head.
	var originals int
	var superseded bool
	err = tx.QueryRow(ctx, `SELECT count(*),coalesce(bool_or(EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)),false)
 FROM tax.source_record r WHERE r.instance_id=$1 AND r.revision IN ($2,$3,$4)`, s.Instance, registration, policy, identity).Scan(&originals, &superseded)
	if err != nil {
		return err
	}
	if originals != 3 {
		return pending()
	}
	if superseded {
		return adoptionChanged()
	}
	if err = s.rules(ctx, &v); err != nil {
		return err
	}
	if l.Origin != origin || v.Registration != registration || v.Input.IdentityRevision != identity || v.Policy.Revision != policy {
		return adoptionChanged()
	}
	rows, err := tx.Query(ctx, `SELECT deduction_revision::text FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$2 ORDER BY deduction_revision`, s.Instance, revision)
	if err != nil {
		return err
	}
	applied, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	current, err := s.deductionChoices(ctx, l)
	if err != nil {
		return err
	}
	if err = s.annualElection(ctx, l, current); err != nil {
		return err
	}
	var wanted []string
	for _, item := range current {
		if item.scope == l.Withholding && item.from <= v.Input.Date {
			wanted = append(wanted, item.rev)
		}
	}
	// A pending promise must still match its entire assessment. Once
	// recognized, new declarations can add unused months to a later issue,
	// but the original adopted declarations must remain current.
	if len(applied) == 0 {
		return pending()
	}
	if a.id == "" && !slices.Equal(applied, wanted) {
		return adoptionChanged()
	}
	for _, rev := range applied {
		if err = s.verifyDeclaration(ctx, rev, v.Input.Date); err != nil {
			return err
		}
		if _, found := slices.BinarySearch(wanted, rev); !found {
			return adoptionChanged()
		}
	}
	return nil
}

// Compare the expected net by assignment and payer. A correct total does
// not establish that the tax and other personal deductions have the right
// bearer. All debits are supplied by protected payroll sources.
func validateTransfers(plan p.Plan, tax int64, lines []p.NetTransfer) error {
	type key struct{ post, payer string }
	gross := map[key]int64{}
	for _, v := range plan.Lines {
		k := key{v.Assignment, v.Payer}
		if v.Cents < 0 || gross[k]+v.Cents < gross[k] {
			return pending()
		}
		gross[k] += v.Cents
	}
	debit := func(assignment, payer string, cents int64) error {
		if cents < 0 {
			return pending()
		}
		var target key
		for k := range gross {
			if k.post == assignment && (payer == "" || k.payer == payer) {
				if target.post != "" {
					return pending()
				}
				target = k
			}
		}
		if target.post == "" || gross[target] < cents {
			return pending()
		}
		gross[target] -= cents
		return nil
	}
	if err := debit(plan.Assignment, "", tax); err != nil {
		return err
	}
	left := plan.Personal
	for _, charge := range plan.Debits {
		if charge.Cents <= 0 || charge.Cents > left {
			return pending()
		}
		if err := debit(charge.Assignment, charge.Payer, charge.Cents); err != nil {
			return err
		}
		left -= charge.Cents
	}
	if left != 0 {
		return pending()
	}
	for _, line := range lines {
		k := key{line.Assignment, line.Payer}
		if line.Cents <= 0 || gross[k] != line.Cents {
			return pending()
		}
		delete(gross, k)
	}
	for _, cents := range gross {
		if cents != 0 {
			return pending()
		}
	}
	return nil
}
