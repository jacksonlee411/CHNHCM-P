package postgres

import (
	p "chnhcm.local/chnhcm/internal/contexts/cost/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"time"
)

type Store struct{ Instance string }

func conflict(msg string) error { return f.Fail(409, "M15_JOURNAL", msg) }
func (s *Store) History(ctx context.Context, src p.Source) ([]p.Journal, error) {
	return s.history(ctx, src, src.Result)
}
func (s *Store) history(ctx context.Context, src p.Source, result string) ([]p.Journal, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT j.fact,coalesce(r.reference,''),r.recorded_at FROM cost.journal j LEFT JOIN cost.posting_receipt r ON (r.instance_id,r.journal_id)=(j.instance_id,j.id)
 WHERE j.instance_id=$1 AND j.person_id=$2 AND j.period_id=$3 AND ($4::text='' OR j.result_id=nullif($4,'')::uuid) ORDER BY j.ordinal`, s.Instance, src.Person, src.Period, result)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (j p.Journal, e error) {
		var at *time.Time
		e = r.Scan(&j, &j.Receipt, &at)
		if at != nil {
			j.PostedAt = at.UTC().Format(time.RFC3339Nano)
		}
		return
	})
}
func key(v p.Amount) string { return v.Assignment + "/" + v.Payer + "/" + v.Item }
func (s *Store) Apply(ctx context.Context, subject, key string, src p.Source, in p.Command) (p.Journal, error) {
	return dbtx.CommandReceipt(ctx, pgx.Identifier{"cost", "command_receipt"}, s.Instance, subject, key, src.Result, in, func() (p.Journal, error) { return s.apply(ctx, src, in) })
}
func (s *Store) apply(ctx context.Context, src p.Source, in p.Command) (out p.Journal, err error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return out, e
	}
	if e = dbtx.Lock(ctx, "cost/series/"+s.Instance+"/"+src.Person+"/"+src.Period); e != nil {
		return out, e
	}
	history, e := s.history(ctx, src, "")
	if e != nil {
		return out, e
	}
	if in.Action == "post" {
		i := slices.IndexFunc(history, func(v p.Journal) bool { return v.ID == in.Journal && v.Result == src.Result })
		if i < 0 {
			return out, conflict("找不到本次工资的原凭证请求")
		}
		out = history[i]
		in.Month = out.Month
		if strings.TrimSpace(in.Reference) == "" || len(in.Reference) > 160 {
			return out, f.Fail(422, "M15_RECEIPT", "请输入总账测试渠道回执号")
		}
		if out.Receipt != "" {
			if out.Receipt != in.Reference {
				return out, conflict("原凭证已按另一回执过账")
			}
			return out, nil
		}
	}
	if !f.ValidDate(in.Month + "-01") {
		return out, f.Fail(422, "M15_PERIOD", "请选择会计期间")
	}
	if e = dbtx.Lock(ctx, "cost/period/"+s.Instance+"/"+in.Month); e != nil {
		return out, e
	}
	var open bool
	e = tx.QueryRow(ctx, "SELECT open FROM cost.period_state WHERE instance_id=$1 AND month=$2 ORDER BY ordinal DESC LIMIT 1", s.Instance, in.Month+"-01").Scan(&open)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if in.Action == "open" || in.Action == "close" {
		if in.Action == "close" {
			var pending bool
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM cost.journal j WHERE j.instance_id=$1 AND j.posting_month=$2 AND NOT EXISTS(SELECT FROM cost.posting_receipt r WHERE (r.instance_id,r.journal_id)=(j.instance_id,j.id)))`, s.Instance, in.Month+"-01").Scan(&pending)
			if e != nil {
				return out, e
			}
			if pending {
				return out, conflict("本会计期仍有待查过账凭证")
			}
		}
		if e == nil && open == (in.Action == "open") {
			return out, conflict("会计期间已处于所选状态")
		}
		_, e = tx.Exec(ctx, "INSERT INTO cost.period_state(instance_id,month,open) VALUES($1,$2,$3)", s.Instance, in.Month+"-01", in.Action == "open")
		return p.Journal{Month: in.Month, Channel: "INTERNAL"}, e
	}
	if !open {
		return out, conflict("所选会计期间尚未开放")
	}
	if in.Action == "post" {
		var other bool
		e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM cost.posting_receipt WHERE instance_id=$1 AND reference=$2 AND journal_id<>$3)", s.Instance, in.Reference, out.ID).Scan(&other)
		if e != nil {
			return out, e
		}
		if other {
			return out, conflict("此过账回执已属于另一凭证")
		}
		var at time.Time
		e = tx.QueryRow(ctx, "INSERT INTO cost.posting_receipt(instance_id,journal_id,reference) VALUES($1,$2,$3) RETURNING recorded_at", s.Instance, out.ID, in.Reference).Scan(&at)
		out.Receipt = in.Reference
		out.PostedAt = at.UTC().Format(time.RFC3339Nano)
		return out, e
	}
	if in.Action != "prepare" || in.Month < src.Month {
		return out, f.Fail(422, "M15_ACTION", "请选择原业务期或其后的开放会计期")
	}
	// Use each item's last acknowledged ledger line. A net-zero correction can
	// still require two nonzero journal entries in the next open period.
	prior := map[string]p.Entry{}
	journals := map[string]string{}
	for _, j := range history {
		if j.Result == src.Result {
			return j, nil
		}
		if j.Receipt == "" {
			return out, conflict("请先核对原凭证过账回执")
		}
		for _, line := range j.Entries {
			prior[key(line.Amount)] = line
			journals[key(line.Amount)] = j.ID
		}
	}
	if !src.Current {
		return out, conflict("请按最新确认工资办理成本")
	}
	amounts := map[string]p.Amount{}
	for k, line := range prior {
		v := line.Amount
		v.Cents = 0
		amounts[k] = v
	}
	for _, v := range src.Amounts {
		amounts[key(v)] = v
	}
	out = p.Journal{ID: f.NewID(), Result: src.Result, Month: in.Month, BusinessMonth: src.Month, Channel: "LOCAL_TEST"}
	for k, v := range amounts {
		prev := prior[k]
		delta := v.Cents - prev.Cents
		if delta != 0 {
			out.Entries = append(out.Entries, p.Entry{ID: f.NewID(), Amount: v, Previous: prev.ID, PreviousJournal: journals[k], Delta: delta})
		}
	}
	if len(out.Entries) == 0 {
		return out, conflict("本次没有待过账的成本差额")
	}
	slices.SortFunc(out.Entries, func(a, b p.Entry) int { return strings.Compare(key(a.Amount), key(b.Amount)) })
	_, e = tx.Exec(ctx, "INSERT INTO cost.journal(instance_id,id,result_id,person_id,period_id,posting_month,fact) VALUES($1,$2,$3,$4,$5,$6,$7)", s.Instance, out.ID, src.Result, src.Person, src.Period, in.Month+"-01", out)
	return out, e
}

func (s *Store) Adopt(ctx context.Context, in p.SettlementInput) ([]p.Amount, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO cost.settlement_inbox(instance_id,source,event_id,result_id,source_revision,amounts)
		VALUES($1,$2,$3,$4,$5,coalesce($6::jsonb,'[]'::jsonb)) ON CONFLICT(instance_id,source,event_id) DO NOTHING`,
		s.Instance, in.Source, in.Event, in.Result, in.Revision, in.Amounts)
	if err != nil {
		return nil, err
	}
	var amounts []p.Amount
	err = tx.QueryRow(ctx, `SELECT amounts FROM cost.settlement_inbox WHERE instance_id=$1 AND source=$2 AND event_id=$3
		AND result_id=$4 AND source_revision=$5`, s.Instance, in.Source, in.Event, in.Result, in.Revision).Scan(&amounts)
	return amounts, err
}
