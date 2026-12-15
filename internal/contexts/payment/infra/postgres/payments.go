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
	"time"
)

type Store struct{ Instance string }

func conflict(msg string) error { return f.Fail(409, "M14_PAYMENT", msg) }
func (s *Store) read(ctx context.Context, source p.Source, id string) (v p.Attempt, e error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return v, e
	}
	e = tx.QueryRow(ctx, "SELECT id::text,result_id::text,payment.original_lines(instance_id,id) FROM payment.attempt WHERE instance_id=$1 AND id=$2 AND person_id=$3 AND period_id=$4", s.Instance, id, source.Person, source.Period).Scan(&v.ID, &v.Result, &v.Lines)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, f.Fail(404, "M14_REQUEST", "付款原请求不可用")
	}
	if e != nil {
		return v, e
	}
	rows, e := tx.Query(ctx, `SELECT id::text,kind,reference,line,cents,recorded_at,result,event_id,paid_on,reversal_id,reversed_on FROM (
   SELECT o.id,CASE WHEN x.reversal_id IS NULL THEN o.kind ELSE 'reversal' END AS kind,coalesce(r.reference,x.reference,'') AS reference,coalesce(o.line_id::text,'') AS line,o.cents,o.recorded_at,'' AS result,o.ordinal,
    coalesce(c.event_id,x.event_id,'') AS event_id, coalesce(to_char(c.paid_on,'YYYY-MM-DD'),'') AS paid_on,
    coalesce(x.reversal_id,'') AS reversal_id,coalesce(to_char(x.reversed_on,'YYYY-MM-DD'),'') AS reversed_on
   FROM payment.observation o LEFT JOIN payment.channel_reply r ON (r.instance_id,r.id)=(o.instance_id,o.channel_reply)
   LEFT JOIN payment.local_credit_line l ON (l.instance_id,l.attempt_id,l.line_id,l.reference,l.cents)=(r.instance_id,r.attempt_id,r.line_id,r.reference,r.cents)
   LEFT JOIN payment.local_credit c ON (c.instance_id,c.event_id)=(l.instance_id,l.event_id)
   LEFT JOIN payment.reversal_observation ro ON (ro.instance_id,ro.observation_id)=(o.instance_id,o.id)
   LEFT JOIN payment.local_reversal x ON (x.instance_id,x.reversal_id)=(ro.instance_id,ro.reversal_id)
   WHERE o.instance_id=$1 AND o.attempt_id=$2
   UNION ALL SELECT id,'return',reference,line_id::text,cents,recorded_at,result_id::text,0,'','','','' FROM payment.payroll_recovery WHERE instance_id=$1 AND attempt_id=$2
  ) obs ORDER BY recorded_at,ordinal,id`, s.Instance, id)
	if e != nil {
		return v, e
	}
	v.History, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (o p.Observation, e error) {
		var t time.Time
		e = r.Scan(&o.ID, &o.Kind, &o.Reference, &o.Line, &o.Cents, &t, &o.Result, &o.PaymentEvent, &o.PaidOn, &o.ReversalEvent, &o.ReversedOn)
		o.RecordedAt = t.UTC().Format(time.RFC3339Nano)
		return
	})
	if e != nil {
		return v, e
	}
	return summarizeAttempt(v), nil
}

// Compute both current and historical status from each snapshot's own
// immutable observations, starting with the original uncredited lines.
func summarizeAttempt(v p.Attempt) p.Attempt {
	v.Channel = "LOCAL_TEST"
	v.Status = "PREPARED"
	accepted, reversed := false, false
	for _, o := range v.History {
		switch o.Kind {
		case "unknown":
			v.Status = "UNKNOWN"
		case "query":
			// A query can confirm an already observed acceptance. Without a
			// channel reply the original instruction is still unknown.
			if accepted {
				v.Status = "ACCEPTED"
			}
		case "accepted":
			accepted = true
			v.Status = "ACCEPTED"
		case "reversal":
			reversed = true
		case "credit", "return":
			for i := range v.Lines {
				if v.Lines[i].ID == o.Line {
					if o.Kind == "return" {
						v.Lines[i].Returned += o.Cents
					} else {
						v.Lines[i].Credited += o.Cents
					}
				}
			}
		}
	}
	var total, credited int64
	for _, line := range v.Lines {
		total += line.Cents
		credited += line.Credited
	}
	switch {
	case reversed:
		v.Status = "REVIEW"
	case credited == total:
		v.Status = "CREDITED"
	case credited > 0:
		v.Status = "PARTIAL"
	}
	return v
}
func (s *Store) history(ctx context.Context, src p.Source, result string) ([]p.Attempt, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, "SELECT id::text FROM payment.attempt WHERE instance_id=$1 AND person_id=$2 AND period_id=$3 AND ($4::text='' OR result_id=nullif($4,'')::uuid) ORDER BY recorded_at", s.Instance, src.Person, src.Period, result)
	if e != nil {
		return nil, e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, e
	}
	out := []p.Attempt{}
	for _, id := range ids {
		v, e := s.read(ctx, src, id)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) Apply(ctx context.Context, subject, key string, src p.Source, in p.Command, check func() error) (p.Attempt, error) {
	return dbtx.RecordedCommand(ctx, pgx.Identifier{"payment", "command_receipt"}, s.Instance, subject, key, src.Result, in, readCommand, saveCommand, func() (p.Attempt, error) {
		if in.Action == "prepare" {
			if err := check(); err != nil {
				return p.Attempt{}, err
			}
		}
		return s.apply(ctx, src, in)
	})
}
func (s *Store) apply(ctx context.Context, src p.Source, in p.Command) (v p.Attempt, err error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return v, e
	}
	if e = s.lockPeriod(ctx, src.Person, src.Period); e != nil {
		return v, e
	}
	if in.Action == "return" {
		return s.receiveReturn(ctx, src, in)
	}
	if in.Action == "prepare" {
		if found, err := s.reversed(ctx, src); err != nil {
			return v, err
		} else if found {
			return v, conflict("原付款行有渠道撤回，请核对原件")
		}
		history, e := s.history(ctx, src, "")
		if e != nil {
			return v, e
		}
		held := map[string]int64{}
		for _, attempt := range history {
			if attempt.Result == src.Result {
				return attempt, nil
			}
			for _, line := range attempt.Lines {
				held[line.Assignment+line.Payer] += line.Cents - line.Returned
			}
			if attempt.Status != "CREDITED" {
				return v, conflict("前次付款尚未全部查明，请查原请求")
			}
		}
		if !src.Current {
			return v, conflict("请按最新确认工资办理付款")
		}
		if src.BonusChanged {
			return v, conflict("原奖金授予已经撤改，请先更正工资再办理付款")
		}
		if len(recoverable(src, history)) > 0 {
			return v, conflict("原任职有已付超额，请先核对追收后再付款")
		}
		v.ID = f.NewID()
		for _, payee := range src.Payees {
			payee.Cents -= held[payee.Assignment+payee.Payer]
			if payee.Cents > 0 {
				v.Lines = append(v.Lines, p.Line{ID: f.NewID(), Payee: payee})
			}
		}
		if len(v.Lines) == 0 {
			return v, conflict("本次没有新增付款")
		}
		_, e = tx.Exec(ctx, insertAttempt, s.Instance, v.ID, src.Result, src.Person, src.Period, v.Lines)
		if e != nil {
			return v, e
		}
		return s.read(ctx, src, v.ID)
	}
	if !f.ValidID(in.Request) {
		return v, conflict("请选择原付款请求")
	}
	v, e = s.read(ctx, src, in.Request)
	if e != nil {
		return v, e
	}
	if v.Result != src.Result {
		return v, conflict("付款请求与所选结果不符")
	}
	switch in.Action {
	case "unknown", "query":
		if in.Action == "unknown" && v.Status == "CREDITED" {
			return v, conflict("原请求已全部到账")
		}
		_, e = tx.Exec(ctx, "INSERT INTO payment.observation(instance_id,id,attempt_id,kind,cents) VALUES($1,$2,$3,$4,0)", s.Instance, f.NewID(), v.ID, in.Action)
		if e == nil && in.Action == "query" {
			e = s.reconcile(ctx, v.ID)
			if e == nil {
				e = s.observeReversals(ctx, v.ID)
			}
		}
	case "accepted", "credit":
		if strings.TrimSpace(in.Reference) == "" || len(in.Reference) > 160 {
			return v, f.Fail(422, "M14_RECEIPT", "请填写测试渠道的回执号")
		}
		var cents int64
		if in.Action == "credit" {
			cents, e = f.CNYCents(in.Amount)
			if e != nil || cents <= 0 || !slices.ContainsFunc(v.Lines, func(line p.Line) bool { return line.ID == in.Line }) {
				return v, f.Fail(422, "M14_LINE", "请选择付款行并填写到账金额")
			}
		} else if in.Line != "" || in.Amount != "" {
			return v, f.Fail(422, "M14_ACCEPTANCE", "银行受理回执以原请求为单位")
		}
		if err := s.checkReply(ctx, v, in, cents); err != nil {
			return v, err
		}
		// Keep the bank observation separate from the M14 clearing movement.
		_, e = tx.Exec(ctx, `INSERT INTO payment.channel_reply(instance_id,id,attempt_id,kind,line_id,cents,reference)
   VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7) ON CONFLICT(instance_id,reference) DO NOTHING`, s.Instance, f.NewID(), v.ID, in.Action, in.Line, cents, in.Reference)
		if e != nil {
			return v, e
		}
		var match bool
		e = tx.QueryRow(ctx, "SELECT attempt_id=$3 AND kind=$4 AND line_id IS NOT DISTINCT FROM nullif($5,'')::uuid AND cents=$6 FROM payment.channel_reply WHERE instance_id=$1 AND reference=$2", s.Instance, in.Reference, v.ID, in.Action, in.Line, cents).Scan(&match)
		if e != nil {
			return v, e
		}
		if !match {
			return v, conflict("同一渠道回执的原请求或金额不同")
		}
		if in.Action == "credit" {
			var sum int64
			e = tx.QueryRow(ctx, "SELECT sum(cents) FROM payment.channel_reply WHERE instance_id=$1 AND attempt_id=$2 AND line_id=$3", s.Instance, v.ID, in.Line).Scan(&sum)
			if e != nil {
				return v, e
			}
			for _, l := range v.Lines {
				if l.ID == in.Line && sum > l.Cents {
					return v, conflict("已确认到账超过原付款行")
				}
			}
		}
		// Once the transport returned unknown, replies are matched by original
		// request during an explicit inquiry; a new instruction never clears them.
		if !slices.ContainsFunc(v.History, func(o p.Observation) bool { return o.Kind == "unknown" }) {
			e = s.reconcile(ctx, v.ID)
		}
	default:
		return v, f.Fail(422, "M14_ACTION", "请选择付款办理动作")
	}
	if e != nil {
		return v, e
	}
	return s.read(ctx, src, v.ID)
}
func (s *Store) reconcile(ctx context.Context, id string) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO payment.observation(instance_id,id,attempt_id,channel_reply,kind,line_id,cents)
 SELECT instance_id,gen_random_uuid(),attempt_id,id,kind,line_id,cents FROM payment.channel_reply WHERE instance_id=$1 AND attempt_id=$2 ORDER BY ordinal
 ON CONFLICT(instance_id,channel_reply) DO NOTHING`, s.Instance, id)
	return e
}

// Adopt retains the full balance per assignment and payer for this result.
// Retrying the publication reads the original basis for payment.
func (s *Store) Adopt(ctx context.Context, event string, src p.Source) (p.Source, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return src, err
	}
	_, err = tx.Exec(ctx, insertSettlementPayees, s.Instance, event, src.Result, src.Payees)
	if err != nil {
		return src, err
	}
	err = tx.QueryRow(ctx, `SELECT payment.received_payees(instance_id,event_id) FROM payment.settlement_inbox
		WHERE instance_id=$1 AND event_id=$2 AND result_id=$3`, s.Instance, event, src.Result).Scan(&src.Payees)
	return src, err
}
