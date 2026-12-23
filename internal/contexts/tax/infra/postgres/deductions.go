package postgres

import (
	"context"
	"math"
	"time"

	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// The deduction registry includes explicit zero declarations. A payroll input
// is never enough to infer either eligibility or the absence of deductions.
func (s *RegularStore) deductions(ctx context.Context, b *assessmentBasis) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	b.Account.claimed = map[deductionLineKey]int64{}
	l := b.Account
	choices, err := s.deductionChoices(ctx, l)
	if err != nil {
		return err
	}
	if err = s.annualElection(ctx, l, choices); err != nil {
		return err
	}
	var empty, positive bool
	current := false
	seen := map[deductionUnit]bool{}
	b.Account.selected = seen
	selected := map[[2]string]string{}
	date, _ := time.Parse(time.DateOnly, b.Input.Date)
	for _, v := range choices {
		// Elections are annual, but a future declaration has no part in this payment.
		if v.from > b.Input.Date {
			continue
		}
		if v.scope == l.Withholding && (v.until == "" || v.until > b.Input.Date) {
			current = true
			if v.category == "none" {
				if empty {
					return pending()
				}
				empty = true
			} else {
				positive = true
			}
			if empty && positive {
				return pending()
			}
		}
		if v.scope == l.Withholding {
			if err = s.verifyDeclaration(ctx, v.rev, b.Input.Date); err != nil {
				return err
			}
			b.Declarations = append(b.Declarations, v.rev)
		}
		if v.category == "none" {
			if v.cents != 0 {
				return pending()
			}
			continue
		}
		if v.category == "additional" && v.item == "majorMedical" {
			return pending()
		}
		for m := time.Date(date.Year(), 1, 1, 0, 0, 0, 0, time.UTC); !m.After(date); m = m.AddDate(0, 1, 0) {
			first := m.Format(time.DateOnly)
			last := min(m.AddDate(0, 1, -1).Format(time.DateOnly), b.Input.Date)
			if v.from > last || v.until != "" && v.until <= first {
				continue
			}
			month := first[:7]
			if v.category == "additional" {
				k := [2]string{v.item, month}
				if other := selected[k]; other != "" && other != v.scope {
					return pending()
				}
				selected[k] = v.scope
			}
			// Itemized opening uses participate in the same monthly difference. Other
			// opening totals cannot prove the unused amount of a specific item.
			if v.scope != l.Withholding || month <= l.OpeningThrough && v.category != "additional" {
				continue
			}
			k := deductionSubject(v.category, v.item, v.beneficiary, month)
			if seen[k] {
				return pending()
			}
			seen[k] = true
			// Match the month and item before reading the owner of each original.
			// Keep this join boundary: otherwise small ledgers can rescan the
			// source table once per unrelated item. Keep all uses across scopes.
			rows, err := tx.Query(ctx, `SELECT u.revision::text,u.deduction_revision::text,r.scope_id::text,u.cents,
 (u.assessment_revision IS NOT NULL AND e.id IS NULL)
 FROM tax.deduction_use u
 CROSS JOIN LATERAL (
   SELECT d.revision,d.category,d.item,d.beneficiary
   FROM tax.deduction d WHERE d.instance_id=$1 AND d.revision=u.deduction_revision OFFSET 0
 ) original
 CROSS JOIN LATERAL (
   SELECT owner_source.person_id,owner_source.scope_id FROM tax.source_record owner_source
   WHERE owner_source.instance_id=$1 AND owner_source.revision=original.revision OFFSET 0
 ) r
 LEFT JOIN tax.promise c ON (c.instance_id,c.revision)=(u.instance_id,u.assessment_revision)
 LEFT JOIN tax.ledger_entry e ON (e.instance_id,e.commitment_id)=(c.instance_id,c.id)
 LEFT JOIN tax.promise_release z ON (z.instance_id,z.commitment_id)=(c.instance_id,c.id)
 WHERE u.instance_id=$1 AND u.month=$6 AND original.category=$3 AND original.item=$4
 AND (original.beneficiary=$5 OR original.item='elderCare') AND r.person_id=$2
 AND ((u.opening_revision IS NOT NULL AND NOT EXISTS(SELECT FROM tax.source_record newer WHERE newer.instance_id=u.instance_id AND newer.previous=u.opening_revision))
 OR (c.id IS NOT NULL AND z.commitment_id IS NULL))`, s.Instance, l.Person, v.category, v.item, v.beneficiary, first)
			if err != nil {
				return err
			}
			used, err := b.usedAmounts(rows, month)
			if err != nil {
				return err
			}
			if used > v.cents {
				return pending()
			}
			if used == v.cents {
				continue
			}
			amount := v.cents - used
			var total *int64
			switch v.category {
			case "additional":
				total = &b.Input.Additional
			case "other":
				total = &b.Input.Other
			case "exempt":
				total = &b.Input.Exempt
			case "relief":
				total = &b.Input.Relief
			default:
				return pending()
			}
			if amount > math.MaxInt64-*total {
				return pending()
			}
			*total += amount
			b.Deductions = append(b.Deductions, appliedDeduction{Revision: v.rev, Month: month, Category: v.category, Amount: amount, Share: v.share})
		}
	}
	if !current {
		return pending()
	}
	return nil
}

type deductionChoice struct {
	rev, category, item, beneficiary, scope, from, until, owner string
	cents, share                                                int64
}

func (s *RegularStore) deductionChoices(ctx context.Context, l accountState) ([]deductionChoice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT r.revision::text,d.category,d.item,d.beneficiary,r.scope_id::text,
 to_char(lower(r.period),'YYYY-MM-DD'),coalesce(to_char(upper(r.period),'YYYY-MM-DD'),''),d.monthly_cents,d.share_bps,w.authority_id::text
 FROM tax.source_record r JOIN tax.deduction d USING(instance_id,revision)
 JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(r.instance_id,r.scope_id)
 WHERE r.instance_id=$1 AND r.person_id=$2 AND r.action<>'delete'
 AND r.period && daterange($3::date,$4::date,'[]')
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)
 ORDER BY r.revision`, s.Instance, l.Person, l.Year+"-01-01", l.Year+"-12-31")
	if err != nil {
		return nil, err
	}
	choices, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (deductionChoice, error) {
		var v deductionChoice
		return v, r.Scan(&v.rev, &v.category, &v.item, &v.beneficiary, &v.scope, &v.from, &v.until, &v.cents, &v.share, &v.owner)
	})
	if err != nil {
		return nil, err
	}
	return choices, nil
}

// A change of withholding unit requires a real, non-overlapping transition.
// A second declaration in another month cannot evade the annual election.
// Include historical deductions used by an opening or an unreleased promise.
func (s *RegularStore) annualElection(ctx context.Context, l accountState, choices []deductionChoice) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	current := map[string]bool{}
	for _, v := range choices {
		if v.category == "additional" && v.scope == l.Withholding {
			current[v.item] = true
		}
	}
	if len(current) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT d.item,r.scope_id::text, w.authority_id::text,to_char(u.month,'YYYY-MM')
 FROM tax.deduction_use u JOIN tax.deduction d ON (d.instance_id,d.revision)=(u.instance_id,u.deduction_revision)
 JOIN tax.source_record r ON (r.instance_id,r.revision)=(d.instance_id,d.revision)
 JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(r.instance_id,r.scope_id)
 LEFT JOIN tax.promise c ON (c.instance_id,c.revision)=(u.instance_id,u.assessment_revision)
 LEFT JOIN tax.promise_release z ON (z.instance_id,z.commitment_id)=(c.instance_id,c.id)
 WHERE u.instance_id=$1 AND r.person_id=$2 AND d.category='additional' AND r.scope_id<>$3
 AND u.month BETWEEN $4::date AND $5::date
 AND ((u.opening_revision IS NOT NULL AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=u.instance_id AND n.previous=u.opening_revision))
 OR (c.id IS NOT NULL AND z.commitment_id IS NULL))`, s.Instance, l.Person, l.Withholding, l.Year+"-01-01", l.Year+"-12-31")
	if err != nil {
		return err
	}
	used, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (deductionChoice, error) {
		var v deductionChoice
		err := row.Scan(&v.item, &v.scope, &v.owner, &v.from)
		v.category = "additional"
		return v, err
	})
	if err != nil {
		return err
	}
	owners := map[string]bool{}
	for _, other := range append(choices, used...) {
		if other.scope == l.Withholding || other.category != "additional" || !current[other.item] {
			continue
		}
		owners[other.owner] = true
		for _, here := range choices {
			if here.scope != l.Withholding || here.category != "additional" || here.item != other.item {
				continue
			}
			if len(other.from) == 7 {
				if here.from[:7] <= other.from && (here.until == "" || here.until > other.from+"-01") {
					return pending()
				}
			} else if (other.until == "" || other.until > here.from) && (here.until == "" || here.until > other.from) {
				return pending()
			}
		}
	}
	if len(owners) == 0 {
		return nil
	}
	if s.Employment == nil {
		return pending()
	}
	window := oneDay(l.Year + "-12-31")
	window.From = l.Year + "-01-01"
	local, err := s.Employment(ctx, l.Person, l.Authority, window)
	if err != nil {
		return err
	}
	if len(local) == 0 {
		return pending()
	}
	for owner := range owners {
		prior, err := s.Employment(ctx, l.Person, owner, window)
		if err != nil {
			return err
		}
		if len(prior) == 0 {
			return pending()
		}
		for _, a := range local {
			for _, b := range prior {
				if a.Overlaps(b.Period) {
					return pending()
				}
			}
		}
	}
	return nil
}
