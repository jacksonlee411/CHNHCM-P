//go:build integration || localchannel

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

// LocalCredit is supplied by the independent LOCAL_TEST channel, never the payment
// operator. The caller owns the administrator transaction and rolls back on error.
type LocalCredit struct {
	Person, Period, Result, Request, Event, Revision, PaidOn string
	Lines                                                    []p.CreditLine
}

type LocalReversal struct {
	Person, Period, Result, Request, Event, Revision, PaidOn, Line, Reference, Reversal, ReversedOn string
	Cents                                                                                           int64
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
	if orig.Channel != "LOCAL_TEST" || orig.Result != in.Result || len(orig.Lines) != len(in.Lines) {
		return conflict("测试渠道付款行不完整")
	}
	byID := map[string]p.Line{}
	for _, l := range orig.Lines {
		byID[l.ID] = l
	}
	expected := make(map[string]p.CreditLine, len(in.Lines))
	refs := make([]string, 0, len(in.Lines))
	for _, l := range in.Lines {
		b, ok := byID[l.Line]
		if !ok || l.Assignment != b.Assignment || l.Payer != b.Payer || l.Cents != b.Cents || l.Cents <= 0 || strings.TrimSpace(l.Reference) == "" || len(l.Reference) > 160 {
			return conflict("测试渠道原付款行不一致")
		}
		delete(byID, l.Line)
		expected[l.Line] = l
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
	// Resolve the original and all its lines in one read, including
	// retries after one or more observations have already been made.
	prior, err := tx.Query(ctx, `SELECT c.event_id=$3 AND c.revision=$4 AND c.paid_on=$5::date AND c.person_id=$6,
 l.line_id::text,l.assignment_id::text,l.payer_id::text,l.reference,l.cents
 FROM payment.local_credit c JOIN payment.local_credit_line l USING(instance_id,attempt_id,event_id)
 WHERE c.instance_id=$1 AND c.attempt_id=$2`, s.Instance, in.Request, in.Event, in.Revision, in.PaidOn, in.Person)
	if err != nil {
		return err
	}
	defer prior.Close()
	for prior.Next() {
		var same bool
		var l p.CreditLine
		if err = prior.Scan(&same, &l.Line, &l.Assignment, &l.Payer, &l.Reference, &l.Cents); err != nil {
			return err
		}
		if !same || expected[l.Line] != l {
			return conflict("测试渠道事件或原行与首次不一致")
		}
		delete(expected, l.Line)
	}
	if err = prior.Err(); err != nil {
		return err
	}
	if len(expected) == 0 {
		return nil
	}
	if len(expected) != len(in.Lines) {
		return conflict("测试渠道原件不完整")
	}
	// The receipt field on the payment screen is a single-line input.
	// Reject unrepresentable new references without rewriting old replies.
	for _, ref := range refs {
		if strings.ContainsAny(ref, "\r\n") {
			return conflict("付款回执号不能含换行")
		}
	}
	var matches bool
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
	count, err := tx.CopyFrom(ctx, pgx.Identifier{"payment", "local_credit_line"}, []string{"instance_id", "event_id", "attempt_id", "line_id", "assignment_id", "payer_id", "cents", "reference"},
		pgx.CopyFromSlice(len(in.Lines), func(i int) ([]any, error) {
			l := in.Lines[i]
			return []any{s.Instance, in.Event, in.Request, l.Line, l.Assignment, l.Payer, l.Cents, l.Reference}, nil
		}))
	if err != nil {
		return err
	}
	if count != int64(len(in.Lines)) {
		return conflict("测试渠道原件不完整")
	}
	return nil
}

func (s *Store) ImportLocalReversal(ctx context.Context, in LocalReversal) error {
	if !f.ValidID(in.Result) || !f.ValidDate(in.PaidOn) || in.Revision == "" || !f.ValidID(in.Line) || !f.ValidID(in.Request) || !f.ValidDate(in.ReversedOn) || strings.TrimSpace(in.Reversal) == "" || in.Cents <= 0 {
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
	if v.Channel != "LOCAL_TEST" || v.Result != in.Result || !slices.ContainsFunc(v.History, func(o p.Observation) bool {
		return o.Kind == "credit" && o.Line == in.Line && o.Reference == in.Reference && o.PaymentEvent != "" && o.PaymentEvent == in.Event && o.PaidOn == in.PaidOn && o.PaidOn <= in.ReversedOn
	}) {
		return conflict("缺少原到账行")
	}
	var same bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payment.local_credit
 WHERE instance_id=$1 AND attempt_id=$2 AND event_id=$3 AND revision=$4 AND paid_on=$5::date AND person_id=$6)`, s.Instance, in.Request, in.Event, in.Revision, in.PaidOn, in.Person).Scan(&same); err != nil {
		return err
	}
	if !same {
		return conflict("渠道原件版本与实际到账不符")
	}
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
