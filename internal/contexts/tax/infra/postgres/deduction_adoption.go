package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"slices"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// The Go writer, the verifier and migration 00162 use the same ordering
// and separators. All identifiers are canonical UUIDs. Dates are month
// starts. The existing full assessment digest is checked independently.
func deductionDigest(instance, assessment string, declarations []string, uses []appliedDeduction) []byte {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s", instance, assessment)
	for _, revision := range declarations {
		fmt.Fprintf(h, "\nB|%s", revision)
	}
	for _, u := range uses {
		fmt.Fprintf(h, "\nU|%s|%s-01|%d|%d", u.Revision, u.Month, u.Amount, u.Share)
	}
	return h.Sum(nil)
}

type deductionUnit struct{ category, item, object, month string }

func deductionSubject(category, item, beneficiary, month string) deductionUnit {
	if item == "elderCare" {
		beneficiary = ""
	}
	return deductionUnit{category, item, beneficiary, month}
}

type deductionLineKey struct{ source, revision, month string }

type deductionHistory struct {
	required map[string]bool
	amounts  map[deductionLineKey]int64
	selected map[deductionUnit]bool
}

func newDeductionHistory() deductionHistory {
	return deductionHistory{required: map[string]bool{}, amounts: map[deductionLineKey]int64{}}
}

func (h deductionHistory) add(source, revision, month string, cents int64, unit deductionUnit) error {
	key := deductionLineKey{source, revision, month}
	if cents <= 0 || h.amounts[key] != 0 {
		return pending()
	}
	h.required[revision] = true
	if h.selected == nil || h.selected[unit] {
		h.amounts[key] = cents
	}
	return nil
}

type deductionDetails struct {
	sources      map[string]deductionChoice
	declarations []string
	uses         []appliedDeduction
	totals       d.Totals
}

func (v *deductionDetails) add(u appliedDeduction) error {
	var total *int64
	switch u.Category {
	case "additional":
		total = &v.totals.Additional
	case "exempt":
		total = &v.totals.Exempt
	case "other":
		total = &v.totals.Other
	case "relief":
		total = &v.totals.Relief
	default:
		return pending()
	}
	if u.Amount <= 0 || *total > math.MaxInt64-u.Amount {
		return pending()
	}
	*total += u.Amount
	v.uses = append(v.uses, u)
	return nil
}

func (v deductionDetails) extend(h deductionHistory, revision string, delta d.Totals) error {
	if delta.Additional != v.totals.Additional || delta.Exempt != v.totals.Exempt || delta.Other != v.totals.Other || delta.Relief != v.totals.Relief {
		return pending()
	}
	if err := v.includesPrevious(h); err != nil {
		return err
	}
	for _, u := range v.uses {
		origin := v.sources[u.Revision]
		if err := h.add(revision, u.Revision, u.Month, u.Amount, deductionSubject(u.Category, origin.item, origin.beneficiary, u.Month)); err != nil {
			return err
		}
	}
	return nil
}

func (v deductionDetails) includesPrevious(h deductionHistory) error {
	for _, ref := range v.declarations {
		h.required[ref] = true
	}
	// All declarations previously adopted by this ledger were mandatory
	// when a later assessment was approved, including zero-increase issues.
	if len(h.required) != len(v.declarations) {
		return pending()
	}
	return nil
}

// Keep declaration identity even when there is no monthly deduction.
// The second branch reads the original lines once without a product join.
const deductionDetailsSQL = `WITH adopted AS MATERIALIZED (
 SELECT deduction_revision FROM tax.deduction_basis WHERE instance_id=$1 AND revision=$2 ORDER BY deduction_revision
), declarations AS MATERIALIZED (
 SELECT d.* FROM (SELECT array_agg(deduction_revision) AS revisions FROM adopted) keys
 CROSS JOIN LATERAL (
   SELECT * FROM tax.deduction d WHERE d.instance_id=$1 AND d.revision=ANY(keys.revisions)
   ORDER BY revision LIMIT cardinality(keys.revisions)) d
), sources AS MATERIALIZED (
 SELECT r.* FROM (SELECT array_agg(deduction_revision) AS revisions FROM adopted) keys
 CROSS JOIN LATERAL (
   SELECT * FROM tax.source_record r WHERE r.instance_id=$1 AND r.revision=ANY(keys.revisions) AND r.action<>'delete'
   ORDER BY revision LIMIT cardinality(keys.revisions)) r
)
SELECT 0 AS part,b.deduction_revision::text,r.person_id::text,r.scope_id::text,
 d.category,to_char(lower(r.period),'YYYY-MM-DD'),coalesce(to_char(upper(r.period),'YYYY-MM-DD'),''),
 d.monthly_cents,d.share_bps, '' AS applied,d.item,d.beneficiary
 FROM adopted b
 JOIN declarations d ON d.revision=b.deduction_revision
 JOIN sources r ON r.revision=b.deduction_revision
 UNION ALL
 SELECT 1,u.deduction_revision::text,'','','','','',u.cents,u.share_bps,to_char(u.month,'YYYY-MM-DD'),'',''
 FROM tax.deduction_use u WHERE u.instance_id=$1 AND u.revision=$2 AND u.assessment_revision=$2
 ORDER BY 1,2,10`

func (s *RegularStore) deductionDetails(ctx context.Context, l accountState, revision, date string, digest []byte) (deductionDetails, error) {
	var out deductionDetails
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, deductionDetailsSQL, s.Instance, revision)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var covered bool
	declared := map[string]deductionChoice{}
	out.sources = declared
	for rows.Next() {
		var kind int
		var v deductionChoice
		var person, day string
		if err = rows.Scan(&kind, &v.rev, &person, &v.scope, &v.category, &v.from, &v.until, &v.cents, &v.share, &day, &v.item, &v.beneficiary); err != nil {
			return out, err
		}
		if kind == 0 {
			if person != l.Person || v.scope != l.Withholding || !f.ValidDate(v.from) || v.from > date || v.until != "" && v.until <= l.Year+"-01-01" || declared[v.rev].rev != "" {
				return out, pending()
			}
			covered = covered || v.until == "" || v.until > date
			declared[v.rev] = v
			out.declarations = append(out.declarations, v.rev)
			continue
		}
		basis, ok := declared[v.rev]
		if !ok || !f.ValidDate(day) || !strings.HasSuffix(day, "-01") || day[:4] != l.Year || day > date || day[:7] < basis.from[:7] || basis.until != "" && day >= basis.until || v.cents > basis.cents || v.share != basis.share {
			return out, pending()
		}
		if err = out.add(appliedDeduction{Revision: v.rev, Month: day[:7], Category: basis.category, Amount: v.cents, Share: v.share}); err != nil {
			return out, err
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if !covered || !bytes.Equal(deductionDigest(s.Instance, revision, out.declarations, out.uses), digest) {
		return out, pending()
	}
	return out, nil
}

// Verify the persisted lines against the exact previous ledger before
// applying today's rules. A new policy must not mask an incomplete original.
type deductionCheck struct {
	revision   string
	digest     []byte
	cumulative d.Totals
	original   deductionDetails
}

func (c *deductionCheck) verify(ctx context.Context, s *RegularStore, l accountState, date string) error {
	prior := d.Totals{Exempt: l.Exempt, Additional: l.Additional, Other: l.Other, Relief: l.Relief}
	delta, ok := c.cumulative.Increase(prior)
	if !ok {
		return pending()
	}
	original, err := s.deductionDetails(ctx, l, c.revision, date, c.digest)
	if err != nil {
		return err
	}
	c.original = original
	return original.extend(newDeductionHistory(), c.revision, delta)
}

func (c deductionCheck) matches(b assessmentBasis) bool {
	return slices.Equal(c.original.declarations, b.Declarations) && slices.Equal(c.original.uses, b.Deductions)
}

// Keep the actual rows used in the difference calculation until the
// independent verification of this ledger's opening and confirmed prefix.
func (b *assessmentBasis) usedAmounts(rows pgx.Rows, month string) (int64, error) {
	defer rows.Close()
	var sum int64
	for rows.Next() {
		var source, decl, scope string
		var amount int64
		var reserved bool
		if err := rows.Scan(&source, &decl, &scope, &amount, &reserved); err != nil {
			return 0, err
		}
		if reserved || amount <= 0 || amount > math.MaxInt64-sum {
			return 0, pending()
		}
		if scope == b.Account.Withholding {
			key := deductionLineKey{source, decl, month}
			if b.Account.claimed[key] != 0 {
				return 0, pending()
			}
			b.Account.claimed[key] = amount
		}
		sum += amount
	}
	return sum, rows.Err()
}
