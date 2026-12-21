package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) progress(ctx context.Context, u *unit, id string) (received, adopted int64, err error) {
	err = u.tx.QueryRow(ctx, "SELECT received,adopted FROM payroll.progress WHERE instance_id=$1 AND source_id=$2", s.Instance, id).Scan(&received, &adopted)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return
}
func (s *Store) State(ctx context.Context, cred f.Credentials, id, period string) (out p.TermState, err error) {
	if period != "" {
		desk, e := s.Desk(ctx, cred, p.DeskQuery{Assignment: id, Period: period, Page: 1, Size: 20})
		if e != nil {
			return out, e
		}
		if len(desk.Terms) != 1 {
			return out, missing()
		}
		row := desk.Terms[0]
		out.Sources = row.Sources
		if out.Sources == nil {
			out.Sources = []p.Source{}
		}
		out.History = row.History
		out.Trials = []p.TrialRef{}
		for _, v := range row.Trials {
			out.Trials = append(out.Trials, v.TrialRef)
		}
		return out, nil
	}
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		_, r, e := s.term(ctx, u, id, true)
		if e != nil {
			return e
		}
		out, e = s.state(ctx, u, id, r.CanRead("history"))
		return e
	})
	if err != nil {
		return p.TermState{}, err
	}
	return
}
func (s *Store) state(ctx context.Context, u *unit, id string, history bool) (out p.TermState, err error) {
	out.Sources = []p.Source{}
	out.Trials = []p.TrialRef{}
	out.History = history
	if out.Head, err = s.Feed.DeliveryHead(ctx, id); err != nil {
		return
	}
	if out.Received, out.Adopted, err = s.progress(ctx, u, id); err != nil {
		return
	}
	for v := out.Head; v > 0; v-- {
		event, e := s.Feed.DeliveryAt(ctx, id, v)
		if e != nil {
			return out, e
		}
		if !history && (v != out.Head || event.Action == "WITHDRAW") {
			continue
		}
		source := p.Source{OriginalFrom: event.From, Period: event.Period, Version: v, ID: event.ID, Award: event.Original.ID, Revision: event.Original.Revision, Frequency: event.Original.Frequency, Amount: event.Original.Amount, Action: event.Action, State: "未接收"}
		e = u.tx.QueryRow(ctx, `SELECT i.issue,coalesce(a.id::text,'') FROM payroll.inbox i LEFT JOIN payroll.adoption a USING(instance_id,source_id,version) WHERE i.instance_id=$1 AND i.source_id=$2 AND i.version=$3`, s.Instance, id, v).Scan(&source.Issue, &source.Adoption)
		if e == nil {
			switch {
			case source.Adoption != "":
				source.State = "已采用"
			case source.Issue != "":
				source.State = "待补依据"
			default:
				source.State = "已收到"
				if v > out.Adopted+1 {
					source.Issue = fmt.Sprintf("等待连续采用第 %d 版", out.Adopted+1)
				}
			}
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		q := event.Effective
		if q == nil {
			q = &event.Original
		}
		ms, e := s.mappings(ctx, u, q.Component)
		if e != nil {
			return out, e
		}
		if source.Adoption == "" && v > out.Adopted && (v == out.Adopted+1 || source.State == "未接收") {
			_, reason := applicableMappings(event, ms)
			source.Issue = reason
		}
		source.Component, source.Purpose = q.Component, event.Purpose
		source.Mappings = ms
		source.Mapping = mappingAt(ms, event.From)
		out.Sources = append(out.Sources, source)
	}
	other, e := s.allowanceState(ctx, u, id, history)
	if e != nil {
		return out, e
	}
	// A paid month is needed to authorize the rate and its confirmed time source.
	for _, source := range other {
		if source.Frequency != "DAY" {
			out.Sources = append(out.Sources, source)
		}
	}
	bonuses, e := s.Feed.AssignmentBonusDeliveries(ctx, id, history)
	if e != nil {
		return out, e
	}
	for _, bonus := range bonuses {
		source, err := s.inputSource(ctx, u, bonus, false)
		if err != nil {
			return out, err
		}
		if history {
			// A published source revision remains readable after its mapping is withdrawn.
			source.Issue = ""
		}
		out.Sources = append(out.Sources, source)
	}
	if history {
		rows, e := u.tx.Query(ctx, `SELECT payroll.trial_original_result(instance_id,id),id::text,status FROM payroll.trial WHERE instance_id=$1 AND assignment_id=$2 ORDER BY save_order DESC NULLS LAST,recorded_at DESC,id DESC`, s.Instance, id)
		if e != nil {
			return out, e
		}
		trials, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t p.Trial, e error) {
			e = row.Scan(&t, &t.ID, &t.Status)
			return
		})
		if e != nil {
			return out, e
		}
		for _, t := range trials {
			if e := s.currentStatus(ctx, u, id, &t); e != nil {
				return out, e
			}
			out.Trials = append(out.Trials, t.TrialRef)
		}
	}
	return
}
func (s *Store) Receive(ctx context.Context, cred f.Credentials, id string, in *p.Receive) (out p.TermState, err error) {
	var rejected error
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		term, rights, e := s.term(ctx, u, id, true)
		if e != nil {
			return e
		}
		rejected, e = s.syncInputs(ctx, u, id, term.Person, in)
		if e != nil {
			return e
		}
		out, e = s.state(ctx, u, id, rights.CanRead("history"))
		return e
	})
	if err == nil {
		err = rejected
	}
	if err != nil {
		return p.TermState{}, err
	}
	return
}

// syncInputs runs under the assignment lock. A content conflict is returned
// separately so its diagnostic can commit without producing a trial.
func (s *Store) syncInputs(ctx context.Context, u *unit, id, person string, in *p.Receive) (error, error) {
	streams, e := s.Feed.AllowanceStreams(ctx, id)
	if e != nil {
		return nil, e
	}
	if in != nil && in.Source != "" && in.Source != id {
		if !slices.Contains(streams, in.Source) {
			return nil, missing()
		}
		return s.syncSource(ctx, u, in.Source, person, c.AllowancePurpose, in)
	}
	rejected, e := s.syncSource(ctx, u, id, person, c.BasePayPurpose, in)
	if e != nil || rejected != nil || in != nil {
		return rejected, e
	}
	for _, source := range streams {
		rejected, e = s.syncSource(ctx, u, source, person, c.AllowancePurpose, nil)
		if e != nil || rejected != nil {
			return rejected, e
		}
	}
	return nil, nil
}

func (s *Store) syncSource(ctx context.Context, u *unit, id, person, purpose string, in *p.Receive) (error, error) {
	headOf, eventAt := s.Feed.DeliveryHead, s.Feed.DeliveryAt
	if purpose == c.AllowancePurpose {
		headOf, eventAt = s.Feed.AllowanceHead, s.Feed.AllowanceEvent
		if _, e := u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/source/"+s.Instance+"/"+id); e != nil {
			return nil, e
		}
	}
	head, e := headOf(ctx, id)
	if e != nil {
		return nil, e
	}
	if head == 0 && in == nil {
		return nil, nil
	}
	if head == 0 {
		return nil, invalid("所选来源没有有效下发")
	}
	_, adopted, e := s.progress(ctx, u, id)
	if e != nil {
		return nil, e
	}
	from, to := adopted+1, head
	if in != nil {
		if !f.ValidID(in.Delivery) || in.Version < 1 || in.Version > head {
			return nil, invalid("下发身份或版本无效")
		}
		from, to = in.Version, in.Version
	}
	for v := from; v <= to; v++ {
		event, e := eventAt(ctx, id, v)
		if e != nil {
			return nil, e
		}
		if event.Instance != s.Instance || deliverySource(event) != id || event.Person != person || event.Purpose != purpose || event.Version != v {
			return nil, conflict("下发来源身份不一致")
		}
		claimed := event.ID
		if in != nil {
			claimed = in.Delivery
		}
		var same bool
		e = u.tx.QueryRow(ctx, `SELECT payroll.received_delivery_value(instance_id,delivery_id)=$4::jsonb AND delivery_id=$5 FROM payroll.inbox WHERE instance_id=$1 AND source_id=$2 AND version=$3`, s.Instance, id, v, event, claimed).Scan(&same)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		if claimed != event.ID || e == nil && !same {
			const reason = "同一下发身份与原件内容不一致"

			_, e = u.tx.Exec(ctx, "INSERT INTO payroll.delivery_conflict(instance_id,source_id,version,claimed_delivery,reason) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", s.Instance, id, v, claimed, reason)
			return conflict(reason), e
		}
		if e == nil {
			continue
		}
		_, e = u.tx.Exec(ctx, insertDelivery, s.Instance, id, v, event.ID, event)
		if e != nil {
			return nil, e
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.progress(instance_id,source_id,received) VALUES($1,$2,$3) ON CONFLICT(instance_id,source_id) DO UPDATE SET received=greatest(payroll.progress.received,excluded.received)`, s.Instance, id, v)
		if e != nil {
			return nil, e
		}
		if purpose == c.BasePayPurpose {
			e = s.markAffected(ctx, u, id, event.Period)
		}
		if e != nil {
			return nil, e
		}
	}
	// A duplicate of an already adopted version only reads the original outcome.
	if in == nil || in.Version > adopted {
		for v := adopted + 1; v <= head; v++ {
			var event c.Delivery
			e = u.tx.QueryRow(ctx, "SELECT payroll.received_delivery_value(instance_id,delivery_id) FROM payroll.inbox WHERE instance_id=$1 AND source_id=$2 AND version=$3", s.Instance, id, v).Scan(&event)
			if errors.Is(e, pgx.ErrNoRows) {
				break
			}
			if e != nil {
				return nil, e
			}
			maps, issue, e := s.adoptionMappings(ctx, u, event)
			if e != nil {
				return nil, e
			}
			if issue != "" {
				_, e = u.tx.Exec(ctx, "UPDATE payroll.inbox SET issue=$4 WHERE instance_id=$1 AND source_id=$2 AND version=$3", s.Instance, id, v, issue)
				if e != nil {
					return nil, e
				}
				break
			}
			if e = s.adopt(ctx, u, event, maps); e != nil {
				return nil, e
			}
		}
	}
	return nil, nil
}
func (s *Store) adoptionMappings(ctx context.Context, u *unit, event c.Delivery) ([]p.Mapping, string, error) {
	used := []p.Mapping{}
	if event.Purpose == c.AllowancePurpose {
		for _, part := range event.Parts {
			if part.Issue != "" {
				continue
			}
			ms, e := s.mappingRecords(ctx, u, part.Quote.Component, event.Purpose, false)
			if e != nil {
				return nil, "", e
			}
			for _, span := range mappingPeriods(part.Period, ms) {
				mapping := mappingAt(ms, span.From)
				if issue := mappingIssue(&part.Quote, mapping); issue != "" {
					// Only waive a mapping when all dated shares explicitly exclude
					// this allowance. An unresolved allocation still needs its mapping.
					members, err := s.allocationWindows(ctx, u, part.Assignment, span)
					var fault *f.Fault
					if err != nil && (!errors.As(err, &fault) || fault.Status != 409) {
						return nil, "", err
					}
					if err == nil && len(members) > 0 && !slices.ContainsFunc(members, func(m memberWindow) bool { return m.allows(part.Quote.Component) }) {
						continue
					}
					return nil, span.From + " · " + issue, nil
				}
				used = append(used, *mapping)
			}
		}
		return used, "", nil
	}
	q := event.Effective
	if q == nil {
		return used, "", nil
	}
	ms, e := s.mappings(ctx, u, q.Component)
	if e != nil {
		return nil, "", e
	}
	maps, issue := applicableMappings(event, ms)
	return maps, issue, nil
}

// Preserve effective mapping boundaries even when the factor is unchanged.
// Workbench prerequisites, source adoption and trial lines use the same cuts.
func mappingPeriods(span f.Period, mappings []p.Mapping) []f.Period {
	cuts := make([]string, len(mappings))
	for i, mapping := range mappings {
		cuts[i] = mapping.From
	}
	return span.Split(cuts)
}

func applicableMappings(event c.Delivery, ms []p.Mapping) ([]p.Mapping, string) {
	used := []p.Mapping{}
	q := event.Effective
	if q == nil {
		return used, ""
	}
	if event.Purpose == "ONE_TIME_BONUS" {
		mapping, issue := bonusMapping(ms, event.From)
		if issue != "" {
			return used, issue
		}
		return append(used, *mapping), ""
	}
	for _, part := range mappingPeriods(event.Period, ms) {
		m := mappingAt(ms, part.From)
		if issue := mappingIssue(q, m); issue != "" {
			return nil, part.From + " · " + issue
		}
		used = append(used, *m)
	}
	return used, ""
}
func (s *Store) markAffected(ctx context.Context, u *unit, id string, period f.Period) error {
	_, e := u.tx.Exec(ctx, `UPDATE payroll.trial t SET status='STALE' FROM payroll.pay_period c WHERE (t.instance_id,t.period_id)=(c.instance_id,c.id) AND t.instance_id=$1 AND t.assignment_id=$2 AND t.status='READY'
 AND daterange(c.month,(c.month+interval '1 month')::date,'[)') && daterange($3::date,nullif($4,'')::date,'[)')`, s.Instance, id, period.From, period.Until)
	return e
}
func (s *Store) adopt(ctx context.Context, u *unit, event c.Delivery, maps []p.Mapping) error {
	id, v := deliverySource(event), event.Version
	if v > 1 {
		var previous string
		if e := u.tx.QueryRow(ctx, "SELECT delivery_id::text FROM payroll.inbox WHERE instance_id=$1 AND source_id=$2 AND version=$3", s.Instance, id, v-1).Scan(&previous); e != nil {
			return e
		}
		if previous != event.Previous {
			return conflict("下发前驱与已采用序列不符")
		}
	}
	_, e := u.tx.Exec(ctx, insertAdoption, s.Instance, id, v, f.NewID(), maps)
	if e != nil {
		return e
	}
	if event.Purpose == c.AllowancePurpose {
		if _, e = u.tx.Exec(ctx, "DELETE FROM payroll.input WHERE instance_id=$1 AND source_id=$2", s.Instance, id); e != nil {
			return e
		}
		for i, part := range event.Parts {
			if _, e = u.tx.Exec(ctx, `INSERT INTO payroll.input(instance_id,source_id,period,version,assignment_id,part_index) VALUES($1,$2,daterange($3::date,nullif($4,'')::date,'[)'),$5,$6,$7)`, s.Instance, id, part.From, part.Until, v, part.Assignment, i); e != nil {
				return e
			}
		}
	} else {
		// Subtract only the changed interval. This can return both a left and an
		// independent right fragment, including the original future decision.
		_, e = u.tx.Exec(ctx, `WITH removed AS (DELETE FROM payroll.input WHERE instance_id=$1 AND source_id=$2
 AND period && daterange($3::date,nullif($4,'')::date,'[)') RETURNING period,version)
 INSERT INTO payroll.input(instance_id,source_id,assignment_id,period,version) SELECT $1,$2,$2,unnest(datemultirange(period) - datemultirange(daterange($3::date,nullif($4,'')::date,'[)'))),version FROM removed`, s.Instance, id, event.From, event.Until)
		if e != nil {
			return e
		}
		if event.Effective != nil {
			_, e = u.tx.Exec(ctx, "INSERT INTO payroll.input(instance_id,source_id,assignment_id,period,version) VALUES($1,$2,$2,daterange($3::date,nullif($4,'')::date,'[)'),$5)", s.Instance, id, event.From, event.Until, v)
			if e != nil {
				return e
			}
		}
	}
	_, e = u.tx.Exec(ctx, "UPDATE payroll.inbox SET issue='' WHERE instance_id=$1 AND source_id=$2 AND version=$3", s.Instance, id, v)
	if e != nil {
		return e
	}
	_, e = u.tx.Exec(ctx, "UPDATE payroll.progress SET adopted=$3 WHERE instance_id=$1 AND source_id=$2", s.Instance, id, v)
	return e
}

func deliverySource(event c.Delivery) string {
	if event.Source != "" {
		return event.Source
	}
	return event.Assignment
}
