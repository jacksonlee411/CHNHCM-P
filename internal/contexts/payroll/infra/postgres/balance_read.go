package postgres

import (
	"context"
	"strings"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) PayrollBalance(ctx context.Context, cred f.Credentials, q p.BalanceQuery) (out p.PayrollBalance, err error) {
	from, e := time.Parse("2006-01", q.From)
	to, e2 := time.Parse("2006-01", q.To)
	if e != nil || e2 != nil || to.Before(from) || !f.ValidID(q.Person) || !f.ValidID(q.Payer) || q.Assignment != "" && !f.ValidID(q.Assignment) || q.Sequence < 0 || strings.TrimSpace(q.Code) != q.Code {
		return out, invalid("请核对累计月份、人员及薪资责任主体")
	}
	predict := q.Proposal != "" || q.ProposalRevision != "" || q.Candidate != ""
	if predict && (q.Sequence != 0 || (q.Candidate != "" && (!f.ValidID(q.Candidate) || q.Proposal != "" || q.ProposalRevision != "")) || (q.Candidate == "" && (!f.ValidID(q.Proposal) || !f.ValidID(q.ProposalRevision)))) {
		return out, invalid("请指定唯一的预测原件")
	}
	months := (to.Year()-from.Year())*12 + int(to.Month()-from.Month()) + 1
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		var basis forecastBasis
		if predict {
			var err error
			if err = forecastPrerequisites(ctx, u); err != nil {
				return err
			}
			basis, err = s.forecastOriginal(ctx, u, q)
			if IsResultHidden(err) {
				return missing()
			}

			if err != nil {
				return err
			}
		}
		var latest int64
		e := u.tx.QueryRow(ctx, "SELECT coalesce(max(sequence),0) FROM payroll.balance_batch WHERE instance_id=$1 AND person_id=$2 AND payer_id=$3", s.Instance, q.Person, q.Payer).Scan(&latest)
		if e != nil {
			return e
		}
		if q.Sequence == 0 {
			q.Sequence = latest
		}
		if q.Sequence > latest {
			return missing()
		}
		if !predict {
			if e = s.authorizeBalancePrefix(ctx, u, q); e != nil {
				return e
			}
		}
		originals := map[string]string{}
		rows, e := u.tx.Query(ctx, `SELECT to_char(b.month,'YYYY-MM'),d.id::text,d.code,e.definition_revision::text,coalesce(e.assignment_id::text,''),b.id::text,b.kind,
 b.source_id::text,e.source_line,e.member,e.cents,b.sequence FROM payroll.balance_batch b
 JOIN payroll.balance_entry e ON (e.instance_id,e.batch_id)=(b.instance_id,b.id)
 JOIN payroll.balance_definition d ON (d.instance_id,d.revision)=(e.instance_id,e.definition_revision)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3 AND b.month BETWEEN $4 AND $5 AND b.sequence<=$6
 AND ($7::text='' OR e.assignment_id=nullif($7,'')::uuid) AND ($8::text='' OR d.code=$8)
 ORDER BY b.month,b.sequence,e.position`, s.Instance, q.Person, q.Payer, q.From+"-01", q.To+"-01", q.Sequence, q.Assignment, q.Code)
		if e != nil {
			return e
		}
		lines, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.PayrollBalanceLine, error) {
			var l p.PayrollBalanceLine
			var definition string
			err := r.Scan(&l.Month, &definition, &l.Code, &l.Revision, &l.Assignment, &l.Batch, &l.Kind, &l.Source, &l.SourceLine, &l.Member, &l.Amount, &l.Sequence)
			if predict {
				originals[l.Revision] = definition
			}
			return l, err
		})
		if e != nil {
			return e
		}
		out = p.PayrollBalance{Person: q.Person, Payer: q.Payer, From: q.From, To: q.To, Sequence: q.Sequence, Posted: len(lines) > 0, Lines: lines, Totals: []p.PayrollBalanceTotal{}}
		if e = balanceTotals(&out, months); e != nil || !predict {
			return e
		}
		defs, e := s.activeBalances(ctx, u, q.To)
		if e != nil {
			return e
		}
		out.Forecast, e = forecastRows(q, basis, defs, lines, originals)
		return e
	})
	return readOriginalResult(out, err)
}
func balanceTotals(v *p.PayrollBalance, months int) error {
	type key struct{ code, post string }
	seen := map[key]map[string]bool{}
	index := map[key]int{}
	for _, l := range v.Lines {
		k := key{l.Code, l.Assignment}
		if seen[k] == nil {
			seen[k] = map[string]bool{}
			index[k] = len(v.Totals)
			v.Totals = append(v.Totals, p.PayrollBalanceTotal{Code: l.Code, Assignment: l.Assignment})
		}
		t := &v.Totals[index[k]]
		sum, e := addBalance(t.Amount, l.Amount)
		if e != nil {
			return e
		}
		t.Amount = sum
		seen[k][l.Month] = true
		t.Complete = len(seen[k]) == months
	}
	v.Complete = len(v.Totals) > 0
	for _, t := range v.Totals {
		v.Complete = v.Complete && t.Complete
	}
	return nil
}

func (s *Store) authorizeBalancePrefix(ctx context.Context, u *unit, q p.BalanceQuery) error {
	// The sequence is a person/payer reference, even when filtering by post,
	// code or month. Authorize the complete prefix before exposing that number.
	rows, e := u.tx.Query(ctx, `SELECT b.id::text,to_char(b.month,'YYYY-MM'),b.kind,coalesce(o.source_id,b.source_id)::text
 FROM payroll.balance_batch b LEFT JOIN payroll.balance_batch o ON b.kind='reverse' AND (o.instance_id,o.id)=(b.instance_id,b.previous)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3 AND b.sequence<=$4 ORDER BY b.sequence`, s.Instance, q.Person, q.Payer, q.Sequence)
	if e != nil {
		return e
	}
	type batch struct{ id, month, kind, source string }
	batches, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (batch, error) {
		var v batch
		return v, r.Scan(&v.id, &v.month, &v.kind, &v.source)
	})
	if e != nil {
		return e
	}
	if len(batches) == 0 {
		if _, e = s.currentOpeningScope(ctx, u, q.Person, q.Payer, q.To, ""); e != nil {
			return e
		}
	}
	authorized := map[string]bool{}
	for _, b := range batches {
		if !authorized[b.month] {
			if _, e = s.currentOpeningScope(ctx, u, q.Person, q.Payer, b.month, ""); e != nil {
				return e
			}
			authorized[b.month] = true
		}
		if b.kind == "opening" || b.kind == "correct" {
			if e = s.openingOriginals(ctx, u, b.id, ""); e != nil {
				return e
			}
		} else if b.kind == "seal" || b.kind == "reverse" {
			var v p.Settlement
			e = u.tx.QueryRow(ctx, "SELECT payroll.sealed_original_result(instance_id,id) FROM payroll.sealed_result WHERE instance_id=$1 AND id=$2 AND person_id=$3", s.Instance, b.source, q.Person).Scan(&v)
			if e != nil {
				return e
			}
			if len(v.Trials) == 0 {
				return missing()
			}
			for _, trial := range v.Trials {
				for _, action := range []string{"read", "accumulator.read"} {
					ok, e := s.originalGroupPermit(ctx, u, action, v, trial)
					if e != nil {
						return e
					}
					if !ok {
						return missing()
					}
				}
			}
		}
	}
	return nil
}
