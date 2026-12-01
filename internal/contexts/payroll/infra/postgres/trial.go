package postgres

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) Run(ctx context.Context, cred f.Credentials, id, calendar, key string) (out p.Trial, err error) {
	if !f.ValidID(calendar) || !f.ValidID(key) {
		return out, invalid("请选择工资期并使用有效申请号")
	}
	var issue error
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		// Serialize request identity across term selections as well as across sessions.
		if _, e := u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/request/"+s.Instance+"/"+u.subject+"/"+key); e != nil {
			return e
		}
		term, rights, e := s.term(ctx, u, id, true)
		if e != nil {
			return e
		}
		e = u.tx.QueryRow(ctx, "SELECT result,status FROM payroll.trial WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&out, &out.Status)
		if e == nil {
			if out.Assignment != id || out.Calendar.ID != calendar {
				return conflict("同一试算申请号已用于其他人员或工资期")
			}
			if err := s.authorizeResult(ctx, rights.Allows("history", ""), out); err != nil {
				return err
			}
			return s.currentStatus(ctx, out.Assignment, &out)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var days []string
		selected := p.Calendar{ID: calendar}
		e = u.tx.QueryRow(ctx, "SELECT to_char(month,'YYYY-MM'),basis,days::text[] FROM payroll.calendar_period WHERE instance_id=$1 AND id=$2", s.Instance, calendar).Scan(&selected.Month, &selected.Basis, &days)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		selected.Denominator = len(days)
		issue, e = s.syncInputs(ctx, u, id, term.Person, nil)
		if e != nil || issue != nil {
			return e
		}
		head, e := s.Feed.DeliveryHead(ctx, id)
		if e != nil {
			return e
		}
		_, adopted, e := s.progress(ctx, u, id)
		if e != nil {
			return e
		}
		if adopted != head {
			if !rights.Allows("history", "") && adopted+1 < head {
				issue = conflict("工资核算所需的基本工资依据尚未齐备，请联系薪酬核算员")
				return nil
			}
			var reason string
			if e := u.tx.QueryRow(ctx, "SELECT issue FROM payroll.inbox WHERE instance_id=$1 AND assignment_id=$2 AND version=$3", s.Instance, id, adopted+1).Scan(&reason); e != nil {
				return e
			}
			issue = conflict(reason)
			return nil
		}
		out = p.Trial{Submission: key, TrialRef: p.TrialRef{ID: f.NewID(), Status: "READY", Month: selected.Month}, Calendar: selected, Assignment: id, Person: term.Person, Watermark: adopted, Lines: []p.Line{}}
		e = u.tx.QueryRow(ctx, "SELECT revision::text,employer_id::text FROM payroll.allocation WHERE instance_id=$1 AND assignment_id=$2", s.Instance, id).Scan(&out.Allocation, &out.Employer)
		if e != nil {
			return e
		}
		var places int
		e = u.tx.QueryRow(ctx, "SELECT calendar_id::text,calendar_name,item_code,rule_version,places FROM payroll.basic_scheme WHERE instance_id=$1", s.Instance).Scan(&out.CalendarID, &out.CalendarName, &out.Item, &out.Rule, &places)
		if e != nil {
			return e
		}
		period := monthPeriod(out.Month)
		live, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, period.From, u.today, true)
		if e != nil {
			return e
		}
		out.AssignmentSource = live.Source
		if live.Cancelled || live.Employer != out.Employer {
			return invalid("所选任职与计薪归属不符")
		}
		if live.From > period.From {
			period.From = live.From
		}
		if live.Until != "" {
			period.Until = min(period.Until, live.Until)
		}
		if !period.Valid() {
			return invalid("工资期内没有有效任职")
		}
		rows, e := u.tx.Query(ctx, `SELECT lower(i.period * daterange($3,$4,'[)'))::text,upper(i.period * daterange($3,$4,'[)'))::text,
    b.envelope,a.id::text FROM payroll.input i JOIN payroll.adoption a USING(instance_id,assignment_id,version)
    JOIN payroll.inbox b USING(instance_id,assignment_id,version) WHERE i.instance_id=$1 AND i.assignment_id=$2 AND i.period && daterange($3,$4,'[)') ORDER BY lower(i.period)`, s.Instance, id, period.From, period.Until)
		if e != nil {
			return e
		}
		type input struct {
			from, until string
			event       c.Delivery
			adoption    string
		}
		inputs, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v input, err error) {
			err = row.Scan(&v.from, &v.until, &v.event, &v.adoption)
			return
		})
		if e != nil {
			return e
		}
		active, e := s.activeWindows(ctx, u, id, period)
		if e != nil {
			return e
		}
		sum := new(big.Rat)
		for _, v := range inputs {
			q := v.event.Effective
			ms, e := s.mappings(ctx, u, q.Component)
			if e != nil {
				return e
			}
			var cuts []string
			for _, m := range ms {
				cuts = append(cuts, m.From)
			}
			for _, part := range (f.Period{From: v.from, Until: v.until}).Split(cuts) {
				for _, window := range active {
					part := f.Period{From: max(part.From, window.From), Until: min(part.Until, window.Until)}
					if !part.Valid() {
						continue
					}
					m := mappingAt(ms, part.From)
					if issue := mappingIssue(q, m); issue != "" {
						return invalid(part.From + " · " + issue)
					}
					lo, _ := slices.BinarySearch(days, part.From)
					hi, _ := slices.BinarySearch(days, part.Until)
					exact, e := d.Portion(q.Amount, m.Factor, hi-lo, len(days))
					if e != nil {
						return e
					}
					out.Lines = append(out.Lines, p.Line{Period: part, Award: q.ID, Revision: q.Revision, Delivery: v.event.ID, Version: v.event.Version, Adoption: v.adoption,
						Component: q.Component, Currency: q.Currency, Unit: q.Unit, Frequency: q.Frequency, Amount: q.Amount, Applied: q.Applied, Mapping: *m, Covered: hi - lo, Exact: exact.RatString()})
					sum.Add(sum, exact)
				}
			}
		}
		if len(out.Lines) == 0 {
			return invalid("工资期内没有有效的基本工资输入")
		}
		if e := s.authorizeResult(ctx, rights.Allows("history", ""), out); e != nil {
			return e
		}
		out.Gross = sum.FloatString(places)
		_, e = u.tx.Exec(ctx, "INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,calendar_id,result,status) VALUES($1,$2,$3,$4,$5,$6,$7,'READY')", s.Instance, out.ID, u.subject, key, id, calendar, out)
		return e
	})
	if err == nil {
		err = issue
	}
	return
}

// Without access to historical compensation, every line must still point to the
// accessible latest award. Apply the same check to a new trial and its receipt.
func (s *Store) authorizeResult(ctx context.Context, history bool, trial p.Trial) error {
	if history {
		return nil
	}
	head, err := s.Feed.DeliveryHead(ctx, trial.Assignment)
	if err != nil {
		return err
	}
	event, err := s.Feed.DeliveryAt(ctx, trial.Assignment, head)
	if err != nil {
		return err
	}
	for _, line := range trial.Lines {
		if event.Action == "WITHDRAW" || line.Version != head || line.Revision != event.Original.Revision {
			return missing()
		}
	}
	return nil
}
func monthPeriod(month string) f.Period {
	start, _ := time.Parse("2006-01", month)
	return f.Period{From: start.Format(time.DateOnly), Until: start.AddDate(0, 1, 0).Format(time.DateOnly)}
}
func (s *Store) currentStatus(ctx context.Context, id string, v *p.Trial) error {
	if v.Status != "READY" {
		return nil
	}
	head, e := s.Feed.DeliveryHead(ctx, id)
	if e != nil {
		return e
	}
	for n := head; n > v.Watermark; n-- {
		change, e := s.Feed.DeliveryAt(ctx, id, n)
		if e != nil {
			return e
		}
		if change.Period.Overlaps(monthPeriod(v.Month)) {
			v.Status = "STALE"
			break
		}
	}
	return nil
}
func (s *Store) trial(ctx context.Context, cred f.Credentials, key string, byRequest, cancel bool) (out p.Trial, err error) {
	if !f.ValidID(key) {
		return out, missing()
	}
	action := "read"
	if cancel {
		action = "run"
	}
	err = s.within(ctx, cred, action, func(ctx context.Context, u *unit) error {
		var id string
		filter := "instance_id=$1 AND id=$2"
		args := []any{s.Instance, key}
		if byRequest {
			filter = "instance_id=$1 AND request_id=$2 AND subject_id=$3"
			args = append(args, u.subject)
		}
		e := u.tx.QueryRow(ctx, "SELECT assignment_id::text FROM payroll.trial WHERE "+filter, args...).Scan(&id)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		_, r, e := s.term(ctx, u, id, true)
		if e != nil {
			return e
		}
		e = u.tx.QueryRow(ctx, "SELECT result,status FROM payroll.trial WHERE "+filter, args...).Scan(&out, &out.Status)
		if e != nil {
			return e
		}
		if e := s.authorizeResult(ctx, r.Allows("history", ""), out); e != nil {
			return e
		}
		if cancel {
			if _, e = u.tx.Exec(ctx, "UPDATE payroll.trial SET status='CANCELLED' WHERE instance_id=$1 AND id=$2 AND status<>'CANCELLED'", s.Instance, out.ID); e != nil {
				return e
			}
			out.Status = "CANCELLED"
		}
		return s.currentStatus(ctx, id, &out)
	})
	return
}
func (s *Store) ReadTrial(ctx context.Context, cred f.Credentials, id string, cancel bool) (p.Trial, error) {
	return s.trial(ctx, cred, id, false, cancel)
}
func (s *Store) TrialReceipt(ctx context.Context, cred f.Credentials, key string) (p.Trial, error) {
	return s.trial(ctx, cred, key, true, false)
}

func (s *Store) activeWindows(ctx context.Context, u *unit, id string, period f.Period) ([]f.Period, error) {
	// M04 owns the active windows in the selected real term. Walk its dated
	// boundaries so a gap cannot count as paid coverage inside a longer award.
	active := []f.Period{}
	for day := period.From; day < period.Until; {
		state, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, day, u.today, false)
		if e != nil {
			return nil, e
		}
		end := period.Until
		if state.NextChange > day && state.NextChange < end {
			end = state.NextChange
		}
		if state.Active {
			if n := len(active); n > 0 && active[n-1].Until == day {
				active[n-1].Until = end
			} else {
				active = append(active, f.Period{From: day, Until: end})
			}
		}
		day = end
	}
	return active, nil
}
