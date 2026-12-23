package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// M11 must establish that the exact tax sources are still effective even
// after the consumer has rechecked its wage plan and social insurance.
func (s *RegularStore) checkTaxUse(ctx context.Context, l accountState, a anchor, history bool, corrections *filingRevisions, uses deductionHistory) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	var v assessmentBasis
	plan := p.Plan{Person: l.Person, Authority: l.Authority, ID: a.proposal, Revision: a.proposalRevision, Period: a.period, Month: a.month}
	v.Account = l
	v.Input.Date = a.entry.Date
	revision, registration, identity, policy := a.entry.Assessment, a.rules.registration, a.rules.identity, a.policy
	if !f.ValidID(revision) {
		return pending()
	}
	if s.Employment == nil {
		return pending()
	}
	original, err := s.assessmentSlices(ctx, revision)
	if err != nil {
		return err
	}
	if a.postCount == 0 || len(original) != a.postCount {
		return pending()
	}
	var invalid error
	window := oneDay(v.Input.Date)
	window.From = l.Year + "-01-01"
	v.Slices, err = s.Employment(ctx, l.Person, l.Authority, window)
	if err != nil {
		if decisionOf(err) == noPost {
			invalid = adoptionChanged()
		} else {
			return err
		}
	}
	annual := v.Slices
	plan.PlannedDate = v.Input.Date
	if !f.ValidID(a.result) {
		return pending()
	}
	if invalid != nil {
		// Verified absence of all annual posts must not mask a later
		// dependency failure on the separately adopted wage interval.
		if s.WageUse == nil {
			return pending()
		}
		wages, e := s.WageUse(ctx, plan, a.result, original)
		if e != nil && !isAdoptionChange(e) {
			return e
		}
		if e == nil && len(wages) == 0 {
			return pending()
		}
		err = nil
	} else {
		v.Slices, err = s.assessmentUses(ctx, plan, a.result, original, v.Slices, window)
	}
	if err != nil {
		if !isAdoptionChange(err) {
			return err
		}
		invalid = err
	}
	if !equivalentUses(original, v.Slices) {
		invalid = adoptionChanged()
	}
	// Resolve all adopted rules by original revision before asking for
	// the effective set. A corrected registration may leave no matching head.
	var originals int
	var regChanged, policyChanged, identityChanged bool
	err = tx.QueryRow(ctx, `WITH requested AS MATERIALIZED (
 SELECT ARRAY[$2::uuid,$3::uuid,$4::uuid] AS ids
), picked AS MATERIALIZED (
 SELECT r.* FROM requested
 CROSS JOIN LATERAL (
   SELECT id,revision FROM tax.source_record adopted
   WHERE adopted.instance_id=$1 AND adopted.revision=ANY(requested.ids)
   ORDER BY revision LIMIT cardinality(requested.ids)) r
), following AS MATERIALIZED (
 SELECT successor.* FROM (SELECT array_agg(id) AS ids,array_agg(revision) AS revisions FROM picked) keys
 CROSS JOIN LATERAL (
   SELECT id,previous,revision FROM tax.source_record n
   WHERE n.instance_id=$1 AND n.id=ANY(keys.ids) AND n.previous=ANY(keys.revisions)
   ORDER BY id,previous LIMIT cardinality(keys.revisions)) successor
)
SELECT count(*),count(next_row.revision) FILTER(WHERE r.revision=$2)>0,
 count(next_row.revision) FILTER(WHERE r.revision=$3)>0,count(next_row.revision) FILTER(WHERE r.revision=$4)>0
 FROM picked r LEFT JOIN following next_row ON next_row.id=r.id AND next_row.previous=r.revision`, s.Instance, registration, policy, identity).Scan(&originals, &regChanged, &policyChanged, &identityChanged)
	if err != nil {
		return err
	}
	if originals != 3 || registration == policy || registration == identity || policy == identity {
		return pending()
	}
	if a.origin != l.Origin {
		return pending()
	}
	// Only a confirmed ledger entry can carry forward the same liability
	// after renumbering. Never apply the exception to an unpaid or pending
	// promise, including when reading its history.
	expected := a.rules
	if regChanged || identityChanged || policyChanged {
		if a.id != "" && (regChanged || identityChanged) {
			current, err := corrections.successor(ctx, tx, s, l, expected, filingCheck{regChanged: regChanged, identityChanged: identityChanged, original: original, annual: annual})
			if err != nil {
				if !isAdoptionChange(err) {
					return err
				}
				invalid = err
			} else if policyChanged || !regChanged || !identityChanged {
				invalid = adoptionChanged()
			} else {
				expected = current
			}
		} else {
			invalid = adoptionChanged()
		}
	}
	if !history && invalid == nil {
		if err = s.rules(ctx, &v); err != nil {
			if !isAdoptionChange(err) {
				return err
			}
			invalid = err
		} else if v.Registration != expected.registration || v.Input.IdentityRevision != expected.identity || v.Policy.Revision != policy {
			invalid = adoptionChanged()
		}
	}
	if history || invalid != nil {
		// Even when the posting or rule was replaced, verify both original
		// purpose records. The current rule set cannot substitute for them.
		for _, id := range []string{registration, policy} {
			if err = s.comparePrincipal(ctx, l.Authority, id, true); err != nil {
				if !isAdoptionChange(err) {
					return err
				}
				invalid = err
			}
		}
	}
	details, err := s.deductionDetails(ctx, l, revision, v.Input.Date, a.digest)
	if err != nil {
		return err
	}
	if err = details.extend(uses, revision, a.deductionDelta); err != nil {
		return err
	}
	applied := details.declarations
	// A historical prefix depends only on declarations actually adopted.
	// A later election is checked on every new evaluation or commitment.
	if (history || invalid != nil) && a.id != "" {
		for _, rev := range applied {
			if err = s.verifyDeclaration(ctx, rev, v.Input.Date); err != nil {
				if !isAdoptionChange(err) {
					return err
				}
				invalid = err
			}
		}
		return invalid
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

	if a.id == "" && !slices.Equal(applied, wanted) {
		invalid = adoptionChanged()
	}
	for _, rev := range applied {
		if err = s.verifyDeclaration(ctx, rev, v.Input.Date); err != nil {
			if !isAdoptionChange(err) {
				return err
			}
			invalid = err
		}
		if _, found := slices.BinarySearch(wanted, rev); !found {
			invalid = adoptionChanged()
		}
	}
	return invalid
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
