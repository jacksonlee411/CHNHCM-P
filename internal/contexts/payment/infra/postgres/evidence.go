package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

var _ p.EvidenceReader = (*Store)(nil)

func (s *Store) lockPeriod(ctx context.Context, person, period string) error {
	if _, err := dbtx.Require(ctx); err != nil {
		return err
	}
	if !f.ValidID(s.Instance) || !f.ValidID(person) || !f.ValidID(period) {
		return conflict("付款人员或工资期间无效")
	}
	return dbtx.Lock(ctx, "payment/"+s.Instance+"/"+person+"/"+period)
}

func (s *Store) reversed(ctx context.Context, src p.Source) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	var found bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM payment.local_reversal x
 JOIN payment.attempt a ON (a.instance_id,a.id)=(x.instance_id,x.attempt_id)
 WHERE a.instance_id=$1 AND a.person_id=$2 AND a.period_id=$3)`, s.Instance, src.Person, src.Period).Scan(&found)
	return found, err
}

// Match all observations and all original lines. The status alone cannot
// establish exclusivity, or distinguish several partial credits on one line.
func completeCredit(v p.Attempt, event, day string) ([]p.CreditLine, bool) {
	if event == "" || !f.ValidDate(day) || v.Channel != "LOCAL_TEST" || v.Status != "CREDITED" || len(v.Lines) == 0 {
		return nil, false
	}
	credits := map[string]p.Observation{}
	refs := map[string]bool{}
	unresolved := false
	for _, o := range v.History {
		switch o.Kind {
		case "unknown":
			unresolved = true
		case "query":
			unresolved = false
		case "accepted":
		case "credit":
			if o.PaymentEvent != event || o.PaidOn != day || o.Reference == "" || refs[o.Reference] || o.Line == "" || credits[o.Line].Line != "" || o.Cents <= 0 {
				return nil, false
			}
			refs[o.Reference] = true
			credits[o.Line] = o
		default:
			return nil, false
		}
	}
	if unresolved || len(credits) != len(v.Lines) {
		return nil, false
	}
	lines := make([]p.CreditLine, 0, len(v.Lines))
	for _, l := range v.Lines {
		o, ok := credits[l.ID]
		if !ok || l.Returned != 0 || l.Credited != l.Cents || o.Cents != l.Cents || l.Assignment == "" || l.Payer == "" {
			return nil, false
		}
		delete(credits, l.ID)
		lines = append(lines, p.CreditLine{Line: l.ID, Assignment: l.Assignment, Payer: l.Payer, Reference: o.Reference, Cents: l.Cents})
	}
	return lines, true
}

func (s *Store) PaymentEvidence(ctx context.Context, person, period, result string) (p.Evidence, error) {
	out := p.Evidence{Person: person, Period: period, Result: result}
	if !f.ValidID(person) || !f.ValidID(period) || !f.ValidID(result) {
		return out, conflict("请核对工资结果及付款期间")
	}
	if err := s.lockPeriod(ctx, person, period); err != nil {
		return out, err
	}
	src := p.Source{Person: person, Period: period, Result: result}
	all, err := s.history(ctx, src, result)
	if err != nil {
		return out, err
	}
	// Occupancy of other issues is checked by the period-level prepare
	// and recovery paths. A later issue cannot rewrite an earlier credit.
	out.Occupied = len(all) > 0
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payment.local_reversal x JOIN payment.attempt a ON (a.instance_id,a.id)=(x.instance_id,x.attempt_id)
 WHERE a.instance_id=$1 AND a.person_id=$2 AND a.period_id=$3 AND a.result_id=$4)`, s.Instance, person, period, result).Scan(&out.Reversed)
	if err != nil {
		return out, err
	}
	if out.Reversed || len(all) != 1 {
		return out, nil
	}
	target := all[0]
	out.Request = target.ID
	if target.Result != result || target.Status != "CREDITED" {
		return out, nil
	}
	// history already checked the request's owner, result, positive
	// line_count and every position while the period lock was held.
	rows, err := tx.Query(ctx, `WITH accepted AS MATERIALIZED (
 SELECT c.event_id,c.revision,c.paid_on FROM payment.local_credit c
 WHERE c.instance_id=$1 AND c.attempt_id=$2 AND c.person_id=$3
 )
 SELECT c.event_id,c.revision,to_char(c.paid_on,'YYYY-MM-DD'),
 l.line_id::text,l.assignment_id::text,l.payer_id::text,l.reference,l.cents
 FROM accepted c JOIN payment.local_credit_line l ON l.event_id=c.event_id
 WHERE l.instance_id=$1 AND l.attempt_id=$2`, s.Instance, target.ID, person)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var expected map[string]p.CreditLine
	var lines []p.CreditLine
	for rows.Next() {
		var event, revision, paidOn string
		var line p.CreditLine
		if err = rows.Scan(&event, &revision, &paidOn, &line.Line, &line.Assignment, &line.Payer, &line.Reference, &line.Cents); err != nil {
			return out, err
		}
		if expected == nil {
			out.Event, out.Revision, out.PaidOn = event, revision, paidOn
			var ok bool
			lines, ok = completeCredit(target, event, paidOn)
			if !ok {
				return out, nil
			}
			expected = make(map[string]p.CreditLine, len(lines))
			for _, l := range lines {
				expected[l.Line] = l
			}
		}
		original, ok := expected[line.Line]
		if !ok || event != out.Event || revision != out.Revision || paidOn != out.PaidOn || original != line {
			return out, nil
		}
		delete(expected, line.Line)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if expected != nil && len(expected) == 0 {
		out.Lines, out.Complete = lines, true
	}
	return out, nil
}

// A registered event reserves each reference before an operator can use it.
// Legacy replies remain readable without fabricating an event for them.
func (s *Store) checkReply(ctx context.Context, v p.Attempt, in p.Command, cents int64) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	if err = dbtx.Lock(ctx, "payment/reference/"+s.Instance+"/"+in.Reference); err != nil {
		return err
	}
	var valid bool
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS (
 SELECT FROM payment.local_credit_line l WHERE l.instance_id=$1 AND l.reference=$2
 AND NOT ($3='credit' AND l.attempt_id=$4 AND l.line_id=nullif($5,'')::uuid AND l.cents=$6))
 AND ($3<>'credit' OR NOT EXISTS (SELECT FROM payment.local_credit WHERE instance_id=$1 AND attempt_id=$4)
 OR EXISTS (SELECT FROM payment.local_credit_line WHERE instance_id=$1 AND attempt_id=$4 AND reference=$2 AND line_id=nullif($5,'')::uuid AND cents=$6))`, s.Instance, in.Reference, in.Action, v.ID, in.Line, cents).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return conflict("请核对渠道原件及对应付款行")
	}
	return nil
}

func (s *Store) observeReversals(ctx context.Context, id string) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH pending AS MATERIALIZED (
 SELECT x.*,gen_random_uuid() AS observation_id FROM payment.local_reversal x
 WHERE x.instance_id=$1 AND x.attempt_id=$2 AND NOT EXISTS (
 SELECT FROM payment.reversal_observation r WHERE (r.instance_id,r.reversal_id)=(x.instance_id,x.reversal_id))
 ), observed AS (
 INSERT INTO payment.observation(instance_id,id,attempt_id,kind,line_id,cents)
 SELECT instance_id,observation_id,attempt_id,'query',line_id,cents FROM pending ORDER BY recorded_at,reversal_id
 RETURNING instance_id,id)
 INSERT INTO payment.reversal_observation(instance_id,reversal_id,observation_id)
 SELECT p.instance_id,p.reversal_id,o.id FROM pending p JOIN observed o ON o.instance_id=p.instance_id AND o.id=p.observation_id`, s.Instance, id)
	return err
}
