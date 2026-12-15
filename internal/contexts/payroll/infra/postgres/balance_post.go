package postgres

import (
	"context"
	"maps"
	"math"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) balanceLock(ctx context.Context, u *unit, person, payer string) (int64, error) {
	if err := dbtx.Lock(ctx, "payroll/balance/"+s.Instance+"/"+person+"/"+payer); err != nil {
		return 0, err
	}
	var seq int64
	e := u.tx.QueryRow(ctx, "SELECT coalesce(max(sequence),0) FROM payroll.balance_batch WHERE instance_id=$1 AND person_id=$2 AND payer_id=$3", s.Instance, person, payer).Scan(&seq)
	return seq, e
}
func (s *Store) postLines(ctx context.Context, u *unit, v p.OpeningBalance) error {
	tag, e := u.tx.Exec(ctx, `INSERT INTO payroll.balance_batch(instance_id,id,person_id,payer_id,month,sequence,kind,source_id,previous,subject_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,'')::uuid,$10) ON CONFLICT DO NOTHING`, s.Instance, v.ID, v.Person, v.Payer, v.Month+"-01", v.Sequence, v.Action, v.Source, v.Previous, u.subject)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return balanceConflict()
	}
	for i, l := range v.Lines {
		if l.Amount == math.MinInt64 {
			return balanceConflict()
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.balance_entry(instance_id,batch_id,position,definition_revision,assignment_id,source_line,member,cents)
 VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8)`, s.Instance, v.ID, i+1, l.Revision, l.Assignment, l.SourceLine, l.Member, l.Amount)
		if e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) batchLines(ctx context.Context, u *unit, id string) ([]p.OpeningBalanceLine, error) {
	rows, e := u.tx.Query(ctx, `SELECT definition_revision::text,coalesce(assignment_id::text,''),source_line,member,cents FROM payroll.balance_entry WHERE instance_id=$1 AND batch_id=$2 ORDER BY position`, s.Instance, id)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.OpeningBalanceLine, error) {
		var l p.OpeningBalanceLine
		return l, r.Scan(&l.Revision, &l.Assignment, &l.SourceLine, &l.Member, &l.Amount)
	})
}
func (s *Store) activeBalances(ctx context.Context, u *unit, month string) ([]p.BalanceDefinition, error) {
	span := monthPeriod(month)
	rows, e := u.tx.Query(ctx, `SELECT d.revision::text FROM payroll.balance_definition d WHERE d.instance_id=$1
 AND d.operation<>'delete' AND d.period && daterange($2::date,$3::date,'[)')
 AND NOT EXISTS(SELECT FROM payroll.balance_definition n WHERE n.instance_id=d.instance_id AND n.previous=d.revision)
 ORDER BY d.code,d.revision`, s.Instance, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, e
	}
	var defs []p.BalanceDefinition
	for _, id := range ids {
		d, _, _, e := s.definitionAt(ctx, u, id)
		if e != nil {
			return nil, e
		}
		if !validBalance(d.BalanceValue) || d.From > span.From || d.Until != "" && d.Until < span.Until {
			return nil, balanceConflict()
		}
		defs = append(defs, d)
	}
	return defs, nil
}

// Keep the exact per-payer cent allocation already used for the result.
// No second rounding and no mixing a restated month with its increment.
func balanceIncrements(v, head p.Settlement, plan proposalState) (map[string][]p.OpeningBalanceLine, error) {
	type key struct{ post, payer string }
	gross := map[key]int64{}
	lines := map[string][]p.OpeningBalanceLine{}
	add := func(post, payer, src, member string, n int64) {
		lines[payer] = append(lines[payer], p.OpeningBalanceLine{Assignment: post, SourceLine: src, Member: member, Amount: n})
	}
	// A member is a rounded allocation to one original trial row, even
	// when another row on the same post has the same result item.
	if len(plan.MemberIDs) != len(plan.Members) {
		return nil, balanceConflict()
	}
	fees := map[key]int64{}
	for i, l := range plan.Members {
		k := key{l.Assignment, l.Payer}
		if !f.ValidID(plan.MemberIDs[i]) || l.Cents < 0 {
			return nil, balanceConflict()
		}
		if l.Kind == "benefit" {
			if fees[k] > math.MaxInt64-l.Cents {
				return nil, balanceConflict()
			}
			fees[k] += l.Cents
			add(l.Assignment, l.Payer, plan.MemberIDs[i], "PERSONAL", l.Cents)
			continue
		}
		if gross[k] > math.MaxInt64-l.Cents {
			return nil, balanceConflict()
		}
		gross[k] += l.Cents
		add(l.Assignment, l.Payer, plan.MemberIDs[i], "GROSS", l.Cents)
	}
	social := v.Contribution.Amount - head.Contribution.Amount
	if social < 0 {
		return nil, balanceConflict()
	}
	tax := v.Tax.Amount - head.Tax.Amount
	if tax < 0 {
		return nil, balanceConflict()
	}
	remaining, net := v.GrossDelta, v.NetDelta
	for _, n := range v.Net {
		k := key{n.Assignment, n.Payer}
		amount := gross[k]
		if n.Delta < 0 || n.Delta > amount || n.Delta > net || amount > remaining {
			return nil, balanceConflict()
		}
		delete(gross, k)
		remaining -= amount
		net -= n.Delta
		charge := int64(0)
		if n.Assignment == v.Tax.Assignment {
			charge, tax = tax, 0
		}
		if charge > amount-n.Delta {
			return nil, balanceConflict()
		}
		add(n.Assignment, n.Payer, itemKey(n), "NET", n.Delta)
		add(n.Assignment, n.Payer, itemKey(n), "TAX", charge)
		debit := int64(0)
		if n.Assignment == v.Contribution.Assignment {
			debit, social = social, 0
		}
		if debit > amount-n.Delta-charge || amount-n.Delta-charge-debit != fees[k] {
			return nil, balanceConflict()
		}
		delete(fees, k)
		add(n.Assignment, n.Payer, itemKey(n), "PERSONAL", debit)
	}
	if social != 0 || len(fees) > 0 || tax != 0 || remaining != 0 || net != 0 || len(gross) > 0 || len(lines) == 0 {
		return nil, balanceConflict()
	}
	return lines, nil
}

// Both writers call this in a separate statement after taking the balance
// lock. Include the existing limits even on a formerly overlapping ledger.
// Corrections and reversals do not move the boundaries.
func (s *Store) checkBalanceHandoff(ctx context.Context, u *unit, person, payer, month string, opening bool) error {
	var clash bool
	err := u.tx.QueryRow(ctx, `SELECT coalesce(
 greatest(max(month) FILTER (WHERE kind='opening'),CASE WHEN $5 THEN $4::date END)
 >= least(min(month) FILTER (WHERE kind='seal'),CASE WHEN NOT $5 THEN $4::date END),false)
 OR ($5 AND count(*) FILTER (WHERE kind='opening' AND month=$4::date)>0)
 FROM payroll.balance_batch WHERE instance_id=$1 AND person_id=$2 AND payer_id=$3`, s.Instance, person, payer, month+"-01", opening).Scan(&clash)
	if err != nil {
		return err
	}
	if clash {
		return balanceConflict()
	}
	return nil
}
func (s *Store) postBalances(ctx context.Context, u *unit, v, head p.Settlement, plan proposalState) error {
	lines, e := balanceIncrements(v, head, plan)
	if e != nil {
		return e
	}
	defs, e := s.activeBalances(ctx, u, v.Month)
	if e != nil {
		return e
	}
	for _, payer := range slices.Sorted(maps.Keys(lines)) {
		seq, e := s.balanceLock(ctx, u, v.Person, payer)
		if e != nil {
			return e
		}
		if e = s.checkBalanceHandoff(ctx, u, v.Person, payer, v.Month, false); e != nil {
			return e
		}
		b := p.OpeningBalance{ID: f.NewID(), Sequence: seq + 1, OpeningBalanceCommand: p.OpeningBalanceCommand{Action: "seal", Person: v.Person, Payer: payer, Month: v.Month, Source: v.ID}}
		for _, d := range defs {
			for _, m := range d.Members {
				for _, l := range lines[payer] {
					if l.Member != m.Member {
						continue
					}
					if d.Dimension == "person" {
						l.Assignment = ""
					}
					l.Revision = d.Revision
					l.Amount *= m.Sign
					b.Lines = append(b.Lines, l)
				}
			}
		}
		if e = s.postLines(ctx, u, b); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) reverseBalances(ctx context.Context, u *unit, v p.Settlement, successor string) error {
	payers := map[string]bool{}
	for _, n := range v.Net {
		payers[n.Payer] = true
	}
	for _, payer := range slices.Sorted(maps.Keys(payers)) {
		seq, e := s.balanceLock(ctx, u, v.Person, payer)
		if e != nil {
			return e
		}
		b := p.OpeningBalance{ID: f.NewID(), Sequence: seq + 1, OpeningBalanceCommand: p.OpeningBalanceCommand{Action: "reverse", Person: v.Person, Payer: payer, Month: v.Month, Source: successor}}
		e = u.tx.QueryRow(ctx, `SELECT id::text FROM payroll.balance_batch WHERE instance_id=$1 AND person_id=$2 AND payer_id=$3 AND month=$4 AND source_id=$5 AND kind='seal'`, s.Instance, v.Person, payer, v.Month+"-01", v.ID).Scan(&b.Previous)
		if e != nil {
			return e
		}
		b.Lines, e = s.batchLines(ctx, u, b.Previous)
		if e != nil {
			return e
		}
		for i := range b.Lines {
			b.Lines[i].Amount = -b.Lines[i].Amount
		}
		if e = s.postLines(ctx, u, b); e != nil {
			return e
		}
	}
	return nil
}
