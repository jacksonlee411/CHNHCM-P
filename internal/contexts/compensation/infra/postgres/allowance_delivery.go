package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/compensation/application"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Include former payers so an already adopted amount is removed on reassignment.
func (s *Store) AllowanceStreams(ctx context.Context, assignment string) ([]string, error) {
	tx, e := feedTx(ctx)
	if e != nil {
		return nil, e
	}
	if e = s.readAllowancePublication(ctx, tx); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, "SELECT DISTINCT source_id::text FROM compensation.allowance_revision WHERE instance_id=$1 AND pay_assignment=$2 ORDER BY 1", s.Instance, assignment)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
func (s *Store) AllowanceHead(ctx context.Context, id string) (n int64, err error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return
	}
	err = tx.QueryRow(ctx, "SELECT coalesce(max(version),0) FROM compensation.allowance_outbox WHERE instance_id=$1 AND source_id=$2", s.Instance, id).Scan(&n)
	return
}
func (s *Store) AllowanceEvent(ctx context.Context, id string, version int64) (out c.Delivery, err error) {
	tx, err := feedTx(ctx)
	if err != nil {
		return
	}
	err = tx.QueryRow(ctx, "SELECT envelope FROM compensation.allowance_outbox WHERE instance_id=$1 AND source_id=$2 AND version=$3", s.Instance, id, version).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, unavailable()
	}
	return
}

func (s *Store) allowanceParts(ctx context.Context, u *unit, id string) ([]c.AllowancePart, error) {
	rows, e := u.tx.Query(ctx, `SELECT DISTINCT ON(from_date) fact FROM compensation.allowance_revision WHERE instance_id=$1 AND source_id=$2 ORDER BY from_date,ordinal DESC`, s.Instance, id)
	if e != nil {
		return nil, e
	}
	decisions, e := pgx.CollectRows(rows, pgx.RowTo[c.AllowanceDecision])
	if e != nil {
		return nil, e
	}
	parts := []c.AllowancePart{}
	plans := map[string]app.PlanState{}
	for i, v := range decisions {
		if v.Withdraw {
			continue
		}
		span := v.Period
		if i+1 < len(decisions) && (span.Until == "" || decisions[i+1].From < span.Until) {
			span.Until = decisions[i+1].From
		}
		base := c.AllowancePart{Period: span, Assignment: v.PayAssignment, TermSource: v.TermSource, Entitlement: v.Entitlement, Mode: v.Mode, ScopeVersion: v.ScopeVersion, PlanSource: v.PlanSource, Quote: v.Quote}
		if v.Mode == "FIXED" {
			parts = append(parts, base)
			continue
		}
		plan, ok := plans[v.Quote.Plan]
		if !ok {
			plan, e = s.loadPlan(ctx, u, v.Quote.Plan, false)
			if e != nil {
				return nil, e
			}
			plans[v.Quote.Plan] = plan
		}
		var cuts []string
		for i := range plan.Records {
			p := plan.Records.Period(i)
			cuts = append(cuts, p.From, p.Until)
		}
		for _, period := range span.Split(cuts) {
			part := base
			part.Period = period
			options, e := s.allowanceChoices(ctx, u, plan, period.From, v.Subjects)
			if e != nil {
				return nil, e
			}
			n := slices.IndexFunc(options, func(o c.AllowanceChoice) bool {
				return o.Component == v.Quote.Component && o.Entitlement == v.Entitlement && o.PayMeasure == v.Quote.PayMeasure
			})
			if n < 0 {
				part.Issue = "缺少本段适用的待遇资格或计划标准"
				part.Quote.Amount = ""
				part.Quote.PlanRevision = ""
				part.ScopeVersion = ""
				part.PlanSource = ""
			} else {
				o := options[n]
				part.Quote.Amount = o.Standard
				part.Quote.PlanRevision = o.PlanRevision
				part.ScopeVersion = o.ScopeVersion
				part.Quote.ComponentName = o.Name
				e = u.tx.QueryRow(ctx, "SELECT id::text FROM compensation.plan_version WHERE instance_id=$1 AND plan_id=$2 AND revision=$3 AND action<>'DELETE' ORDER BY recorded_at DESC LIMIT 1", s.Instance, plan.ID, o.PlanRevision).Scan(&part.PlanSource)
				if e != nil {
					return nil, e
				}
			}
			parts = append(parts, part)
		}
	}
	return parts, nil
}

func (s *Store) publishAllowance(ctx context.Context, u *unit, id string, origin c.AllowanceDecision, day string) error {
	if e := u.lock(ctx, "compensation/allowance-publication/"+s.Instance); e != nil {
		return e
	}
	parts, e := s.allowanceParts(ctx, u, id)
	if e != nil {
		return e
	}
	head, e := s.AllowanceHead(ctx, id)
	if e != nil {
		return e
	}
	var previous string
	if head > 0 {
		last, e := s.AllowanceEvent(ctx, id, head)
		if e != nil {
			return e
		}
		if origin.Source == "" && reflect.DeepEqual(last.Parts, parts) {
			return nil
		}
		previous = last.ID
	}
	action := "DECISION"
	if origin.Source == "" {
		action = "STANDARD"
		if e = u.tx.QueryRow(ctx, "SELECT fact FROM compensation.allowance_revision WHERE instance_id=$1 AND source_id=$2 ORDER BY ordinal DESC LIMIT 1", s.Instance, id).Scan(&origin); e != nil {
			return e
		}
	} else if origin.Withdraw {
		action = "WITHDRAW"
	}
	var person string
	var stamp time.Time
	if e = u.tx.QueryRow(ctx, "SELECT person_id::text,transaction_timestamp() FROM compensation.allowance WHERE instance_id=$1 AND id=$2", s.Instance, id).Scan(&person, &stamp); e != nil {
		return e
	}
	event := c.Delivery{Source: id, ID: f.NewID(), Instance: s.Instance, Person: person, Assignment: origin.PayAssignment, Employer: origin.Subjects["legalEntity"], TermSource: origin.TermSource, Version: head + 1, Previous: previous, Purpose: c.AllowancePurpose, Action: action, DecidedAt: day, RecordedAt: stamp.UTC().Format(time.RFC3339Nano), Original: origin.Quote, Parts: parts, Period: f.Period{From: day}}
	_, e = u.tx.Exec(ctx, "INSERT INTO compensation.allowance_outbox(instance_id,source_id,version,delivery_id,envelope) VALUES($1,$2,$3,$4,$5)", s.Instance, id, event.Version, event.ID, event)
	return e
}

// The plan writer already owns the same plan lock as personal decision writers.
// Repricing uses the original person's recorded eligibility and keeps every old quote.
func (s *Store) repriceAllowances(ctx context.Context, u *unit, plan, day string) error {
	rows, e := u.tx.Query(ctx, "SELECT DISTINCT source_id::text FROM compensation.allowance_revision WHERE instance_id=$1 AND plan_id=$2 AND fact->>'mode'='FOLLOW' ORDER BY 1", s.Instance, plan)
	if e != nil {
		return e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return e
	}
	for _, id := range ids {
		if e = s.publishAllowance(ctx, u, id, c.AllowanceDecision{}, day); e != nil {
			return e
		}
	}
	return nil
}

// Hold the published source set stable through a caller's complete trial. M09
// writes append their decision and Outbox atomically under the exclusive peer.
func (s *Store) readAllowancePublication(ctx context.Context, tx pgx.Tx) error {
	_, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "compensation/allowance-publication/"+s.Instance)
	return e
}
