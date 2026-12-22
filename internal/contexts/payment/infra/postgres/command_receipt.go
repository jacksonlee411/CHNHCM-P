package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type unboundCommand struct{}

func (unboundCommand) Error() string { return "M14_ORIGINAL" }
func (e unboundCommand) Unwrap() error {
	return f.Fail(404, e.Error(), "未找到可见的付款命令")
}
func receiptMissing() error { return unboundCommand{} }
func IsCommandUnbound(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if _, ok := err.(unboundCommand); ok {
			return true
		}
	}
	return false
}
func receiptFailure() error { return f.Fail(503, "M14_VERIFICATION", "付款原件暂时无法核实") }

// Bind the path and owner before inspecting the snapshot. In particular a
// return can be submitted on a different result from its returned attempt.
const receiptOriginal = `SELECT c.digest,c.attempt_id::text,c.line_count,c.history_count,a.line_count,
 payment.command_result(c.instance_id,c.subject_id,c.request_id),
 (SELECT count(*) FROM payment.attempt_line l WHERE l.instance_id=a.instance_id AND l.id=a.id),
 NOT EXISTS(SELECT FROM payment.receipt_line m
 WHERE (m.instance_id,m.subject_id,m.request_id)=(c.instance_id,c.subject_id,c.request_id)
 AND (m.attempt_id<>a.id OR m.member_count<>c.line_count OR NOT EXISTS(
 SELECT FROM payment.attempt_line l WHERE l.instance_id=m.instance_id AND l.id=a.id AND l.line_id=m.line_id AND l.position=m.position))),
 NOT EXISTS(SELECT FROM payment.receipt_observation m
 WHERE (m.instance_id,m.subject_id,m.request_id)=(c.instance_id,c.subject_id,c.request_id)
 AND (m.attempt_id<>a.id OR m.member_count<>c.history_count OR
 (m.observation_id IS NOT NULL AND NOT EXISTS(SELECT FROM payment.observation o
 LEFT JOIN payment.reversal_observation ro ON (ro.instance_id,ro.observation_id)=(o.instance_id,o.id)
 WHERE o.instance_id=m.instance_id AND o.id=m.observation_id AND o.attempt_id=a.id
 AND ((o.kind IN ('unknown','query') AND o.channel_reply IS NULL)
   OR (o.kind IN ('accepted','credit') AND EXISTS(SELECT FROM payment.channel_reply b
     WHERE b.instance_id=o.instance_id AND b.id=o.channel_reply AND b.attempt_id=a.id
     AND b.kind=o.kind AND b.cents=o.cents AND b.line_id IS NOT DISTINCT FROM o.line_id)))
 AND (ro.reversal_id IS NULL OR (o.kind='query' AND o.channel_reply IS NULL AND EXISTS(
 SELECT FROM payment.local_reversal x
 JOIN payment.local_credit_line cl ON (cl.instance_id,cl.event_id,cl.attempt_id,cl.line_id,cl.reference)=
 (x.instance_id,x.event_id,x.attempt_id,x.line_id,x.reference)
 JOIN payment.local_credit ca ON (ca.instance_id,ca.event_id,ca.attempt_id)=(x.instance_id,x.event_id,x.attempt_id)
 JOIN payment.attempt_line l ON (l.instance_id,l.id,l.line_id)=(cl.instance_id,cl.attempt_id,cl.line_id)
 WHERE x.instance_id=ro.instance_id AND x.reversal_id=ro.reversal_id AND x.attempt_id=a.id
 AND x.line_id=o.line_id AND x.cents=o.cents AND ca.person_id=a.person_id AND x.reversed_on>=ca.paid_on
 AND (l.assignment_id,l.payer_id,l.cents)=(cl.assignment_id,cl.payer_id,cl.cents)))))) OR
 (m.recovery_id IS NOT NULL AND NOT EXISTS(SELECT FROM payment.payroll_recovery r
 WHERE r.instance_id=m.instance_id AND r.id=m.recovery_id AND r.attempt_id=a.id AND r.person_id=a.person_id AND r.period_id=a.period_id))))
 FROM payment.command_receipt c JOIN payment.attempt a ON (a.instance_id,a.id)=(c.instance_id,c.attempt_id)
 WHERE c.instance_id=$1 AND c.subject_id=$2 AND c.request_id=$3
 AND a.person_id=$4 AND a.period_id=$5 AND a.result_id=$6`

type reply struct {
	kind, line, reference string
	cents                 int64
}

func (s *Store) ReadCommandReceipt(ctx context.Context, subject, key string, src p.Source) (p.CommandReceipt, error) {
	var empty p.CommandReceipt
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	for _, id := range []string{s.Instance, subject, key, src.Person, src.Period, src.Result} {
		if !f.ValidID(id) {
			return empty, receiptMissing()
		}
	}
	if err = dbtx.LockCommand(ctx, pgx.Identifier{"payment", "command_receipt"}, s.Instance, subject, key); err != nil {
		return empty, err
	}
	var digest []byte
	var request string
	var lines, history, original, count int
	var sameLines, sameHistory bool
	var v p.Attempt
	err = tx.QueryRow(ctx, receiptOriginal, s.Instance, subject, key, src.Person, src.Period, src.Result).Scan(&digest, &request, &lines, &history, &original, &v, &count, &sameLines, &sameHistory)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, receiptMissing()
	}
	if err != nil {
		return empty, err
	}
	if request != v.ID || src.Result != v.Result || lines != original || count != lines || lines != len(v.Lines) || history != len(v.History) || !sameLines || !sameHistory {
		return empty, receiptFailure()
	}
	rows, err := tx.Query(ctx, `SELECT kind,coalesce(line_id::text,''),reference,cents FROM payment.channel_reply WHERE instance_id=$1 AND attempt_id=$2`, s.Instance, request)
	if err != nil {
		return empty, err
	}
	replies, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (reply, error) {
		var v reply
		err := r.Scan(&v.kind, &v.line, &v.reference, &v.cents)
		return v, err
	})
	if err != nil {
		return empty, err
	}
	return matchReceipt(key, digest, v, replies)
}

// Use only spellings accepted by the original amount parser. The untrimmed
// channel reference is also part of the original digest.
func amountTexts(cents int64) []string {
	if cents <= 0 {
		return nil
	}
	value := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	var out []string
	for _, s := range []string{value, value[:len(value)-1], value[:len(value)-3]} {
		if n, e := f.CNYCents(s); e == nil && n == cents {
			out = append(out, s)
		}
	}
	return out
}

func matchReceipt(key string, digest []byte, v p.Attempt, replies []reply) (p.CommandReceipt, error) {
	var empty p.CommandReceipt
	if len(digest) != 32 || !f.ValidID(v.ID) || !f.ValidID(v.Result) || v.Channel != "LOCAL_TEST" || len(v.Lines) == 0 {
		return empty, receiptFailure()
	}
	lines := map[string]p.Line{}
	for _, l := range v.Lines {
		if !f.ValidID(l.ID) || !f.ValidID(l.Assignment) || !f.ValidID(l.Payer) || l.Cents <= 0 || lines[l.ID].ID != "" {
			return empty, receiptFailure()
		}
		lines[l.ID] = l
	}
	totals := map[string]int64{}
	refs := map[string]bool{}
	stored := map[reply]bool{}
	for _, r := range replies {
		if len(r.reference) > 160 || strings.TrimSpace(r.reference) == "" || refs[r.reference] {
			return empty, receiptFailure()
		}
		switch r.kind {
		case "accepted":
			if r.line != "" || r.cents != 0 {
				return empty, receiptFailure()
			}
		case "credit":
			if r.cents <= 0 || r.cents > lines[r.line].Cents-totals[r.line] || len(amountTexts(r.cents)) == 0 {
				return empty, receiptFailure()
			}
		default:
			return empty, receiptFailure()
		}
		refs[r.reference] = true
		totals[r.line] += r.cents
		stored[r] = true
	}
	observed := map[reply]bool{}
	members := map[string]bool{}
	credited, returned := map[string]int64{}, map[string]int64{}
	reversed := map[string]int64{}
	events := map[string]p.Observation{}
	for _, o := range v.History {
		if o.Kind == "credit" && o.PaymentEvent != "" && f.ValidDate(o.PaidOn) {
			events[o.Line] = o
		}
	}
	for _, o := range v.History {
		if !f.ValidID(o.ID) || members[o.ID] || o.RecordedAt == "" {
			return empty, receiptFailure()
		}
		members[o.ID] = true
		r := reply{o.Kind, o.Line, o.Reference, o.Cents}
		switch o.Kind {
		case "query", "unknown":
			if o.Line != "" || o.Reference != "" || o.Cents != 0 || o.ReversalEvent != "" {
				return empty, receiptFailure()
			}
		case "accepted", "credit":
			if !stored[r] || observed[r] {
				return empty, receiptFailure()
			}
			if o.Kind == "credit" {
				if o.Cents > lines[o.Line].Cents-credited[o.Line] {
					return empty, receiptFailure()
				}
				credited[o.Line] += o.Cents
			}
		case "return":
			if o.Reference == "" || strings.TrimSpace(o.Reference) != o.Reference || len(o.Reference) > 160 || !f.ValidID(o.Result) || o.Cents <= 0 || o.Cents > lines[o.Line].Cents-returned[o.Line] {
				return empty, receiptFailure()
			}
			returned[o.Line] += o.Cents
		case "reversal":
			credit, ok := events[o.Line]
			if !ok || credit.Cents != lines[o.Line].Cents || o.ReversalEvent == "" || o.PaymentEvent != credit.PaymentEvent || o.Reference != credit.Reference ||
				!f.ValidDate(o.ReversedOn) || o.ReversedOn < credit.PaidOn || o.Cents <= 0 || o.Cents > credit.Cents-reversed[o.Line] {
				return empty, receiptFailure()
			}
			reversed[o.Line] += o.Cents
		default:
			return empty, receiptFailure()
		}
		observed[r] = true
	}
	projection := p.Attempt{History: v.History}
	for id, l := range lines {
		if credited[id] != l.Credited || returned[id] != l.Returned || l.Returned > l.Credited-reversed[id] {
			return empty, receiptFailure()
		}
		projection.Lines = append(projection.Lines, p.Line{ID: l.ID, Payee: l.Payee})
	}
	if summarizeAttempt(projection).Status != v.Status {
		return empty, receiptFailure()
	}
	matches := 0
	var line string
	verify := func(cmd p.Command, member bool) error {
		sum, err := dbtx.CommandDigest(v.Result, cmd)
		if err != nil {
			return err
		}
		if bytes.Equal(sum[:], digest) {
			if !member {
				return receiptFailure()
			}
			matches++
			line = cmd.Line
		}
		return nil
	}
	if err := verify(p.Command{Action: "prepare"}, true); err != nil {
		return empty, err
	}
	for _, kind := range []string{"unknown", "query"} {
		if err := verify(p.Command{Action: kind, Request: v.ID}, observed[reply{kind: kind}]); err != nil {
			return empty, err
		}
	}
	for _, r := range replies {
		member := observed[r] || observed[reply{kind: "unknown"}]
		amounts := []string{""}
		if r.kind == "credit" {
			amounts = amountTexts(r.cents)
		}
		for _, amount := range amounts {
			if err := verify(p.Command{Action: r.kind, Request: v.ID, Reference: r.reference, Line: r.line, Amount: amount}, member); err != nil {
				return empty, err
			}
		}
	}
	if matches != 1 {
		return empty, receiptMissing()
	}
	return p.CommandReceipt{Command: key, Result: v.Result, Request: v.ID, Line: line}, nil
}
