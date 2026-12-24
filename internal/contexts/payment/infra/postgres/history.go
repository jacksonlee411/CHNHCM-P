package postgres

import (
	"cmp"
	"context"
	"slices"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// Separate the two one-to-many relations. Joining both to the request in
// one result would repeat every original line for every observation.
const originalPaymentLines = `SELECT a.id::text,a.result_id::text,a.line_count,
 coalesce(l.position,0),coalesce(l.member_count,0),coalesce(l.line_id::text,''),
 coalesce(l.assignment_id::text,''),coalesce(l.payer_id::text,''),coalesce(l.payer_name,''),
 coalesce(l.cents,0),coalesce(l.credited_cents,0),coalesce(l.returned_cents,0)
 FROM payment.attempt a LEFT JOIN payment.attempt_line l
 ON (l.instance_id,l.id)=(a.instance_id,a.id)
 WHERE a.instance_id=$1 AND a.person_id=$2 AND a.period_id=$3
 AND ($4::uuid IS NULL OR a.result_id=$4) AND ($5::uuid IS NULL OR a.id=$5)
 ORDER BY a.recorded_at,a.id,l.position`

// Each event is shared by all the credited lines of one request.
// Restrict headers to the authorized request IDs before joining observations.
const paymentObservations = `WITH credits AS MATERIALIZED (
 SELECT instance_id,attempt_id,event_id,paid_on FROM payment.local_credit
 WHERE instance_id=$1 AND attempt_id=ANY($2::uuid[])
)
SELECT attempt_id::text,id::text,kind,reference,line,cents,recorded_at,result,ordinal,event_id,paid_on,reversal_id,reversed_on,valid FROM (
 SELECT o.attempt_id,o.id,CASE WHEN x.reversal_id IS NULL THEN o.kind ELSE 'reversal' END AS kind,
 coalesce(r.reference,x.reference,'') AS reference,coalesce(o.line_id::text,'') AS line,o.cents,o.recorded_at,'' AS result,o.ordinal,
 coalesce(c.event_id,x.event_id,'') AS event_id,coalesce(to_char(c.paid_on,'YYYY-MM-DD'),'') AS paid_on,
 coalesce(x.reversal_id,'') AS reversal_id,coalesce(to_char(x.reversed_on,'YYYY-MM-DD'),'') AS reversed_on,
 CASE WHEN ro.reversal_id IS NOT NULL THEN o.kind='query' AND x.attempt_id=o.attempt_id AND x.line_id=o.line_id AND x.cents=o.cents
 WHEN o.kind IN ('accepted','credit') THEN r.id IS NOT NULL AND r.kind=o.kind AND r.attempt_id=o.attempt_id
 AND r.line_id IS NOT DISTINCT FROM o.line_id AND r.cents=o.cents
 ELSE o.channel_reply IS NULL END AS valid
 FROM payment.observation o LEFT JOIN payment.channel_reply r ON (r.instance_id,r.id)=(o.instance_id,o.channel_reply)
 LEFT JOIN payment.local_credit_line l ON (l.instance_id,l.attempt_id,l.line_id,l.reference,l.cents)=(r.instance_id,r.attempt_id,r.line_id,r.reference,r.cents)
 LEFT JOIN credits c ON (c.instance_id,c.attempt_id,c.event_id)=(l.instance_id,l.attempt_id,l.event_id)
 LEFT JOIN payment.reversal_observation ro ON (ro.instance_id,ro.observation_id)=(o.instance_id,o.id)
 LEFT JOIN payment.local_reversal x ON (x.instance_id,x.reversal_id)=(ro.instance_id,ro.reversal_id)
 WHERE o.instance_id=$1 AND o.attempt_id=ANY($2::uuid[])
 UNION ALL SELECT attempt_id,id,'return',reference,line_id::text,cents,recorded_at,result_id::text,0,'','','','',
 person_id=$3 AND period_id=$4 FROM payment.payroll_recovery WHERE instance_id=$1 AND attempt_id=ANY($2::uuid[])
 ) obs ORDER BY attempt_id,recorded_at,ordinal,id`

func (s *Store) read(ctx context.Context, source p.Source, id string) (p.Attempt, error) {
	if !f.ValidID(id) {
		return p.Attempt{}, missingAttempt()
	}
	list, err := s.loadPayments(ctx, source, nil, &id)
	if err != nil {
		return p.Attempt{}, err
	}
	if len(list) != 1 {
		return p.Attempt{}, missingAttempt()
	}
	return list[0], nil
}

func missingAttempt() error { return f.Fail(404, "M14_REQUEST", "付款原请求不可用") }

func (s *Store) history(ctx context.Context, src p.Source, result string) ([]p.Attempt, error) {
	if result == "" {
		return s.loadPayments(ctx, src, nil, nil)
	}
	if !f.ValidID(result) {
		return nil, missingAttempt()
	}
	return s.loadPayments(ctx, src, &result, nil)
}

func (s *Store) loadPayments(ctx context.Context, src p.Source, result, request *string) ([]p.Attempt, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	if !f.ValidID(s.Instance) || !f.ValidID(src.Person) || !f.ValidID(src.Period) {
		return nil, missingAttempt()
	}
	rows, e := tx.Query(ctx, originalPaymentLines, s.Instance, src.Person, src.Period, result, request)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []p.Attempt{}
	var ids []string
	positions := map[string]int{}
	type lineKey struct{ attempt, line string }
	lines := map[lineKey]bool{}
	remaining := 0
	for rows.Next() {
		var id, res string
		var n, pos, count int
		var line p.Line
		if e := rows.Scan(&id, &res, &n, &pos, &count, &line.ID, &line.Assignment, &line.Payer, &line.PayerName, &line.Cents, &line.Credited, &line.Returned); e != nil {
			return nil, e
		}
		if len(out) == 0 || out[len(out)-1].ID != id {
			if _, ok := positions[id]; ok || remaining != 0 || n < 1 || !f.ValidID(id) || !f.ValidID(res) {
				return nil, receiptFailure()
			}
			positions[id] = len(out)
			ids = append(ids, id)
			out = append(out, p.Attempt{ID: id, Result: res, History: []p.Observation{}})
			remaining = n
		}
		a := &out[len(out)-1]
		key := lineKey{id, line.ID}
		if remaining < 1 || count != n || pos != len(a.Lines)+1 || lines[key] || !f.ValidID(line.ID) || !f.ValidID(line.Assignment) || !f.ValidID(line.Payer) || line.Cents <= 0 || line.Credited != 0 || line.Returned != 0 {
			return nil, receiptFailure()
		}
		lines[key] = true
		a.Lines = append(a.Lines, line)
		remaining--
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if remaining != 0 {
		return nil, receiptFailure()
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, e = tx.Query(ctx, paymentObservations, s.Instance, ids, src.Person, src.Period)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	firstCredit, lastCredit := map[string]int64{}, map[string]int64{}
	members := map[lineKey]bool{}
	ordinals := map[int64]bool{}
	for rows.Next() {
		var id string
		var o p.Observation
		var at time.Time
		var ordinal int64
		var valid bool
		if err := rows.Scan(&id, &o.ID, &o.Kind, &o.Reference, &o.Line, &o.Cents, &at, &o.Result, &ordinal, &o.PaymentEvent, &o.PaidOn, &o.ReversalEvent, &o.ReversedOn, &valid); err != nil {
			return nil, err
		}
		i, ok := positions[id]
		if !ok || !valid || !f.ValidID(o.ID) || members[lineKey{id, o.ID}] {
			return nil, receiptFailure()
		}
		members[lineKey{id, o.ID}] = true
		switch o.Kind {
		case "query", "unknown", "accepted":
			if o.Line != "" || o.Cents != 0 {
				return nil, receiptFailure()
			}
		case "credit", "return", "reversal":
			if o.Kind == "return" && !f.ValidID(o.Result) {
				return nil, receiptFailure()
			}
			if !lines[lineKey{id, o.Line}] || o.Cents <= 0 {
				return nil, receiptFailure()
			}
		default:
			return nil, receiptFailure()
		}
		if o.Kind == "credit" {
			if ordinal <= 0 || ordinals[ordinal] {
				return nil, receiptFailure()
			}
			ordinals[ordinal] = true
			if firstCredit[id] == 0 || ordinal < firstCredit[id] {
				firstCredit[id] = ordinal
			}
			lastCredit[id] = max(lastCredit[id], ordinal)
		}
		o.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		out[i].History = append(out[i].History, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The period lock serializes credits. A new instruction is possible
	// only when the previous one was fully credited. now() at request creation
	// is the transaction start, not the order in which the money arrived.
	slices.SortStableFunc(out, func(a, b p.Attempt) int { return cmp.Compare(lastCredit[a.ID], lastCredit[b.ID]) })
	for i, a := range out {
		if i > 0 && firstCredit[a.ID] != 0 && lastCredit[out[i-1].ID] >= firstCredit[a.ID] {
			return nil, receiptFailure()
		}
		out[i] = summarizeAttempt(a)
		for _, l := range a.Lines {
			if l.Returned > l.Credited || l.Credited > l.Cents {
				return nil, receiptFailure()
			}
		}
	}
	return out, nil
}

// InstructionIssued is used while the owner of the wage result holds the
// series lock. It is not a substitute for checking the original at M14.
func (s *Store) InstructionIssued(ctx context.Context, person, period, result string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	var found bool
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payment.attempt WHERE instance_id=$1 AND person_id=$2 AND period_id=$3 AND result_id=$4)", s.Instance, person, period, result).Scan(&found)
	return found, err
}
