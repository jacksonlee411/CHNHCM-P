//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// LocalCredit is supplied by the isolated channel fixture, never the payment
// operator. The caller owns the administrator transaction and rolls back on error.
type LocalCredit struct {
	Person, Period, Result, Request, Event, Revision, PaidOn string
	Lines                                                    []p.CreditLine
}

type LocalReversal struct {
	Person, Period, Request, Event, Line, Reference, Reversal, ReversedOn string
	Cents                                                                 int64
}

func (s *Store) ImportLocalCredit(ctx context.Context, in LocalCredit) error {
	if !f.ValidID(in.Request) || !f.ValidID(in.Result) || !f.ValidDate(in.PaidOn) || strings.TrimSpace(in.Event) == "" || strings.TrimSpace(in.Revision) == "" || len(in.Lines) == 0 {
		return conflict("测试渠道原件不全")
	}
	if err := s.lockPeriod(ctx, in.Person, in.Period); err != nil {
		return err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	orig, err := s.read(ctx, p.Source{Person: in.Person, Period: in.Period}, in.Request)
	if err != nil {
		return err
	}
	if orig.Result != in.Result || len(orig.Lines) != len(in.Lines) {
		return conflict("测试渠道付款行不完整")
	}
	byID := map[string]p.Line{}
	for _, l := range orig.Lines {
		byID[l.ID] = l
	}
	refs := make([]string, 0, len(in.Lines))
	for _, l := range in.Lines {
		b, ok := byID[l.Line]
		if !ok || l.Assignment != b.Assignment || l.Payer != b.Payer || l.Cents != b.Cents || l.Cents <= 0 || strings.TrimSpace(l.Reference) == "" || len(l.Reference) > 160 {
			return conflict("测试渠道原付款行不一致")
		}
		delete(byID, l.Line)
		refs = append(refs, l.Reference)
	}
	slices.Sort(refs)
	for i, ref := range refs {
		if i > 0 && refs[i-1] == ref {
			return conflict("重复渠道回执")
		}
		if err := dbtx.Lock(ctx, "payment/reference/"+s.Instance+"/"+ref); err != nil {
			return err
		}
	}
	var matches bool
	err = tx.QueryRow(ctx, `SELECT event_id=$3 AND revision=$4 AND paid_on=$5::date AND person_id=$6
 FROM payment.local_credit WHERE instance_id=$1 AND attempt_id=$2`, s.Instance, in.Request, in.Event, in.Revision, in.PaidOn, in.Person).Scan(&matches)
	if err == nil {
		if !matches {
			return conflict("测试渠道事件与首次不一致")
		}
		for _, l := range in.Lines {
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payment.local_credit_line WHERE instance_id=$1 AND attempt_id=$2 AND line_id=$3 AND reference=$4 AND cents=$5 AND assignment_id=$6 AND payer_id=$7)`, s.Instance, in.Request, l.Line, l.Reference, l.Cents, l.Assignment, l.Payer).Scan(&matches)
			if err != nil {
				return err
			}
			if !matches {
				return conflict("测试渠道事件原行与首次不一致")
			}
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM payment.channel_reply WHERE instance_id=$1 AND
 ((attempt_id=$2 AND kind='credit') OR reference=ANY($3::text[]))) OR EXISTS(
 SELECT FROM payment.local_credit_line WHERE instance_id=$1 AND reference=ANY($3::text[]))`, s.Instance, in.Request, refs).Scan(&matches)
	if err != nil {
		return err
	}
	if matches {
		return conflict("已记录的回执不得补记渠道事件")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO payment.local_credit(instance_id,event_id,revision,attempt_id,person_id,paid_on)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, s.Instance, in.Event, in.Revision, in.Request, in.Person, in.PaidOn)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return conflict("测试渠道事件已占用")
	}
	for _, l := range in.Lines {
		_, err = tx.Exec(ctx, `INSERT INTO payment.local_credit_line(instance_id,event_id,attempt_id,line_id,assignment_id,payer_id,cents,reference)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.Instance, in.Event, in.Request, l.Line, l.Assignment, l.Payer, l.Cents, l.Reference)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ImportLocalReversal(ctx context.Context, in LocalReversal) error {
	if !f.ValidID(in.Line) || !f.ValidID(in.Request) || !f.ValidDate(in.ReversedOn) || strings.TrimSpace(in.Reversal) == "" || in.Cents <= 0 {
		return conflict("测试渠道撤回原件不全")
	}
	if err := s.lockPeriod(ctx, in.Person, in.Period); err != nil {
		return err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	src := p.Source{Person: in.Person, Period: in.Period}
	v, err := s.read(ctx, src, in.Request)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(v.History, func(o p.Observation) bool {
		return o.Kind == "credit" && o.Line == in.Line && o.Reference == in.Reference && o.PaymentEvent != "" && o.PaymentEvent == in.Event && o.PaidOn <= in.ReversedOn
	}) {
		return conflict("缺少原到账行")
	}
	var same bool
	err = tx.QueryRow(ctx, `SELECT event_id=$3 AND attempt_id=$4 AND line_id=$5 AND reference=$6 AND reversed_on=$7::date AND cents=$8
 FROM payment.local_reversal WHERE instance_id=$1 AND reversal_id=$2`, s.Instance, in.Reversal, in.Event, in.Request, in.Line, in.Reference, in.ReversedOn, in.Cents).Scan(&same)
	if err == nil {
		if !same {
			return conflict("撤回号已用于其他原件")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var reversed int64
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(cents),0) FROM payment.local_reversal WHERE instance_id=$1 AND line_id=$2`, s.Instance, in.Line).Scan(&reversed)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(v.Lines, func(l p.Line) bool { return l.ID == in.Line && l.Credited-l.Returned-reversed >= in.Cents }) {
		return conflict("撤回超过原行可撤余额")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO payment.local_reversal(instance_id,reversal_id,event_id,attempt_id,line_id,reference,reversed_on,cents)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING`, s.Instance, in.Reversal, in.Event, in.Request, in.Line, in.Reference, in.ReversedOn, in.Cents)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return conflict("测试撤回事件已占用")
	}
	return nil
}
