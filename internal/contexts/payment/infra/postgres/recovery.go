package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
)

// Each collectible amount belongs to a credited original line. Current events give
// the complete entitlement, independently of the budget or previous payroll deltas.
func recoverable(src p.Source, attempts []p.Attempt) []p.RecoveryLine {
	type account struct{ assignment, payer string }
	excess := map[account]int64{}
	for _, v := range src.Payees {
		excess[account{v.Assignment, v.Payer}] -= v.Cents
	}
	for _, v := range attempts {
		for _, l := range v.Lines {
			excess[account{l.Assignment, l.Payer}] += l.Credited - l.Returned
		}
	}
	out := []p.RecoveryLine{}
	for i := len(attempts) - 1; i >= 0; i-- {
		v := attempts[i]
		for _, l := range v.Lines {
			k := account{l.Assignment, l.Payer}
			n := min(excess[k], l.Credited-l.Returned)
			if n <= 0 {
				continue
			}
			out = append(out, p.RecoveryLine{Request: v.ID, Result: v.Result, Line: l.ID, Assignment: l.Assignment, Payer: l.Payer, Cents: n})
			excess[k] -= n
		}
	}
	return out
}

func (s *Store) Desk(ctx context.Context, src p.Source) (out p.Desk, err error) {
	all, err := s.history(ctx, src, "")
	if err != nil {
		return out, err
	}
	out.Result, out.Period, out.Month = src.Result, src.Period, src.Month
	out.Records = []p.Attempt{}
	for _, attempt := range all {
		if attempt.Result == src.Result {
			out.Records = append(out.Records, attempt)
		}
		for _, o := range attempt.History {
			if o.Kind == "return" && o.Result == src.Result {
				out.Returns = append(out.Returns, o)
			}
		}
	}
	if src.Current {
		found, e := s.reversed(ctx, src)
		if e != nil {
			return out, e
		}
		if !found {
			out.Recoverable = recoverable(src, all)
		}
	}
	return
}

func (s *Store) receiveReturn(ctx context.Context, src p.Source, in p.Command) (p.Attempt, error) {
	var empty p.Attempt
	ref := strings.TrimSpace(in.Reference)
	cents, e := f.CNYCents(in.Amount)
	if !f.ValidID(in.Request) || !f.ValidID(in.Line) || ref == "" || len(ref) > 160 || e != nil || cents <= 0 {
		return empty, f.Fail(422, "M14_RETURN", "请选择原到账行并填写实际归还金额和独立收款回执")
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return empty, e
	}
	var matches bool
	e = tx.QueryRow(ctx, `SELECT result_id=$3 AND attempt_id=$4 AND line_id=$5 AND cents=$6 FROM payment.payroll_recovery WHERE instance_id=$1 AND reference=$2`, s.Instance, ref, src.Result, in.Request, in.Line, cents).Scan(&matches)
	if e == nil {
		if !matches {
			return empty, conflict("原收款回执已用于其他归还")
		}
		return s.read(ctx, src, in.Request)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	if !src.Current {
		return empty, conflict("请从最新确认工资核对待追收余额")
	}
	all, e := s.history(ctx, src, "")
	if e != nil {
		return empty, e
	}
	if found, err := s.reversed(ctx, src); err != nil {
		return empty, err
	} else if found {
		return empty, conflict("原付款行有渠道撤回，请核对原件")
	}
	var allowed int64
	for _, r := range recoverable(src, all) {
		if r.Request == in.Request && r.Line == in.Line {
			allowed = r.Cents
			break
		}
	}
	if cents > allowed {
		return empty, conflict("归还金额超过原到账行可追收余额")
	}
	tag, e := tx.Exec(ctx, `INSERT INTO payment.payroll_recovery(instance_id,id,result_id,person_id,period_id,attempt_id,line_id,cents,reference)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(instance_id,reference) DO NOTHING`, s.Instance, f.NewID(), src.Result, src.Person, src.Period, in.Request, in.Line, cents, ref)
	if e != nil {
		return empty, e
	}
	if tag.RowsAffected() != 1 {
		return empty, conflict("原收款回执已经使用")
	}
	return s.read(ctx, src, in.Request)
}

func (s *Store) SettlementPaymentStatus(ctx context.Context, person, period string, results []string, lock bool) (string, error) {
	if lock {
		if err := s.lockPeriod(ctx, person, period); err != nil {
			return "", err
		}
	}
	history, err := s.history(ctx, p.Source{Person: person, Period: period}, "")
	if err != nil {
		return "", err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", err
	}
	var found bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payment.local_reversal x
 JOIN payment.attempt a ON (a.instance_id,a.id)=(x.instance_id,x.attempt_id)
 WHERE a.instance_id=$1 AND a.person_id=$2 AND a.period_id=$3 AND a.result_id=ANY($4::uuid[]))`, s.Instance, person, period, results).Scan(&found); err != nil {
		return "", err
	} else if found {
		return "IN_FLIGHT", nil
	}
	status := "SEALED"
	for _, a := range history {
		if !slices.Contains(results, a.Result) {
			continue
		}
		if a.Status != "CREDITED" {
			return "IN_FLIGHT", nil
		}
		status = "PAID"
	}
	return status, nil
}
