package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// The benefit month is protected by CurrentPersonalCosts throughout the
// transaction. Payroll serializes consumption using the stable cost key,
// independently of assignment, issue, calendar or source revision.
func (s *Store) applyCosts(ctx context.Context, u *unit, v p.Settlement, result string, reverse bool) error {
	var all []p.BenefitDeduction
	for _, trial := range v.Trials {
		for _, line := range trial.Lines {
			if line.Benefit != nil {
				all = append(all, *line.Benefit)
			}
		}
	}
	slices.SortFunc(all, func(x, y p.BenefitDeduction) int { return strings.Compare(x.Cost, y.Cost) })
	for i, d := range all {
		if i > 0 && d.Cost == all[i-1].Cost || d.Month != v.Month || d.Person != v.Person || d.Purpose != a.PersonalDeduction || d.Cents <= 0 {
			return notRegular()
		}
		charges, err := s.benefitCosts(ctx, u, d.Assignment, d.Month)
		if err != nil {
			return err
		}
		expected := d
		expected.Receipt, expected.Adoption = "", ""
		if !slices.Contains(charges, expected) {
			return notRegular()
		}
		if err = dbtx.Lock(ctx, "payroll/cost/"+s.Instance+"/"+d.Cost+"/"+d.Month+"/"+d.Purpose); err != nil {
			return err
		}
		var seq, amount int64
		var original, adoption, priorResult string
		err = u.tx.QueryRow(ctx, `SELECT e.sequence,coalesce(e.original_id,e.id)::text,e.result_id::text,e.adoption_id::text,coalesce(o.cents,e.cents)
 FROM payroll.personal_cost_entry e LEFT JOIN payroll.personal_cost_entry o ON (o.instance_id,o.id)=(e.instance_id,e.original_id)
 WHERE e.instance_id=$1 AND e.cost_id=$2 AND e.month=$3 AND e.purpose=$4 ORDER BY e.sequence DESC LIMIT 1`, s.Instance, d.Cost, d.Month+"-01", d.Purpose).Scan(&seq, &original, &priorResult, &adoption, &amount)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var carry, release string
		delta := d.Cents
		switch {
		case reverse:
			if priorResult != v.ID || adoption != d.Adoption || amount != d.Cents {
				return notRegular()
			}
			var debit bool
			err = u.tx.QueryRow(ctx, "SELECT result_id=$3 FROM payroll.personal_cost_entry WHERE instance_id=$1 AND id=$2", s.Instance, original, v.ID).Scan(&debit)
			if err != nil {
				return err
			}
			if !debit {
				carry, delta = original, 0
			} else {
				release, delta = original, -amount
			}
		case amount > 0:
			if v.Previous != priorResult || d.Cents != amount || d.Adoption != adoption {
				return notRegular()
			}
			carry, delta = original, 0
		}
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.personal_cost_entry(instance_id,id,result_id,cost_id,month,purpose,sequence,adoption_id,original_id,reversed_id,cents)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,'')::uuid,nullif($10,'')::uuid,$11)`, s.Instance, f.NewID(), result, d.Cost, d.Month+"-01", d.Purpose, seq+1, d.Adoption, carry, release, delta)
		if err != nil {
			return err
		}
	}
	return nil
}
