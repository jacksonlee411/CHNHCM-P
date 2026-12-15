package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type awardRow struct {
	c.PayAward
	adoption awardAdoption
}

const awardSelect = `SELECT r.award_id::text,r.revision::text,r.assignment_id::text,r.effective_date::text,r.action,r.amount::text,
 r.reason,r.note,r.recorded_at,r.operator_id::text,coalesce(r.previous::text,''),compensation.award_adoption(r),compensation.award_hr_service_original(r),
 EXISTS(SELECT FROM compensation.award_period p WHERE (p.instance_id,p.award_id,p.revision)=(r.instance_id,r.award_id,r.revision))
 FROM compensation.award_revision r `

func scanAward(row pgx.Row) (v awardRow, err error) {
	var stamp time.Time
	err = row.Scan(&v.ID, &v.Revision, &v.Assignment, &v.Day, &v.Action, &v.Amount, &v.Reason, &v.Note, &stamp, &v.Operator, &v.Previous, &v.adoption, &v.adoption.service, &v.Current)
	v.PayMeasure = v.adoption.measure()
	v.FullTimeAmount, v.FullTimeFactor = v.adoption.FullTimeAmount, v.adoption.FullTimeFactor
	v.RecordedAt = stamp.UTC().Format(time.RFC3339Nano)
	return
}
func (s *Store) lookupAward(ctx context.Context, u *unit, id, rev string) (awardRow, error) {
	if !foundation.ValidID(id) || !foundation.ValidID(rev) {
		return awardRow{}, unavailable()
	}
	v, e := scanAward(u.tx.QueryRow(ctx, awardSelect+"WHERE r.instance_id=$1 AND r.award_id=$2 AND r.revision=$3", s.Instance, id, rev))
	if errors.Is(e, pgx.ErrNoRows) {
		return v, unavailable()
	}
	return v, e
}
func (s *Store) awardTerm(ctx context.Context, u *unit, id, day string, write bool) (term st.PayAssignment, rights access.BasePayRights, err error) {
	if !foundation.ValidDate(day) {
		err = d.Invalid("effectiveDate", "请输入有效日期")
		return
	}
	term, err = s.Assignments.PayAssignment(ctx, u.enterprise.ID, u.guard.Principal().ID, id, day, u.today, write)
	if err != nil {
		if f, ok := fault(err); ok && (f.Status == 403 || f.Status == 404) {
			err = unavailable()
		}
		return
	}
	rights, err = s.PayAccessControl.BasePayRights(ctx, u.guard.Principal().ID, payQueryTerm(term, u.today))
	if err != nil {
		return
	}
	if !rights.CanRead("read") {
		err = unavailable()
		return
	}
	return
}

func payQueryTerm(term st.PayAssignment, today string) access.QueryTerm {
	return access.QueryTerm{Assignment: term.Assignment, Person: term.Person, Employer: term.Employer, Department: term.CurrentDepartment, CurrentDepartment: term.CurrentDepartment, CurrentGrade: term.CurrentGrade, CurrentDay: today}
}

// Personal base pay accepts either complete route. Service admission obtains the
// named term and today's original together under the existing transaction guard.
func (s *Store) basePayTerm(ctx context.Context, u *unit, id, day string, write bool) (term st.PayAssignment, rights access.BasePayRights, salaryDuty bool, err error) {
	term, rights, err = s.awardTerm(ctx, u, id, day, write)
	if err == nil {
		salaryDuty = true
		return
	}
	if problem, ok := fault(err); !ok || problem.Status != 404 {
		return
	}
	var fact access.HRServiceFact
	term, fact, err = s.ServicePayAssignment(ctx, u.guard, u.enterprise.ID, id, day, u.today, write)
	if err != nil {
		if problem, ok := fault(err); ok && (problem.Status == 403 || problem.Status == 404) {
			err = unavailable()
		}
		return
	}
	rights, err = s.PayAccessControl.HRServiceBasePayRights(ctx, u.guard.Principal().ID, u.enterprise.ID, payQueryTerm(term, u.today), fact)
	if err == nil && !rights.CanRead("read") {
		err = unavailable()
	}
	return
}

// A concurrent publication or authorization change can invalidate a repeatable
// read. Re-run the complete read and its authorization in a new transaction.
func (s *Store) readSalary(ctx context.Context, cred foundation.Credentials, read func(context.Context, *unit) error) error {
	return s.readSalaryWithActivity(ctx, cred, true, read)
}
func (s *Store) readSalaryWithActivity(ctx context.Context, cred foundation.Credentials, active bool, read func(context.Context, *unit) error) error {
	for range 2 {
		err := s.withActivity(ctx, cred, false, active, read)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "40001" {
			return err
		}
	}
	return d.Conflict()
}

func (s *Store) PayAccess(ctx context.Context, cred foundation.Credentials, id, day string) (ok bool, err error) {
	if !foundation.ValidID(id) {
		return false, unavailable()
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		ok = false
		queryDay := day
		if queryDay == "" {
			queryDay = u.today
		}
		_, _, _, e := s.basePayTerm(ctx, u, id, queryDay, false)
		if f, yes := fault(e); yes && (f.Status == 404 || f.Status == 403) {
			return nil
		}
		ok = e == nil
		return e
	})
	return
}
func (s *Store) payHead(ctx context.Context, u *unit, id string) (version string, err error) {
	err = u.tx.QueryRow(ctx, "SELECT coalesce((SELECT head::text FROM compensation.award_timeline WHERE instance_id=$1 AND assignment_id=$2),'')", s.Instance, id).Scan(&version)
	return
}
func (s *Store) awardDetails(ctx context.Context, u *unit, r awardRow, history, salaryDuty bool) (c.PayAward, error) {
	out := r.PayAward
	if !salaryDuty {
		out.FullTimeAmount, out.FullTimeFactor = "", ""
	}
	if history {
		v, e := u.awardVisibility(ctx, &r.adoption, true)
		if e != nil {
			return out, e
		}
		out.Basis = v.project(&r.adoption)
	} else {
		out.Operator, out.Note, out.Previous, out.RecordedAt, out.Reason = "", "", "", "", ""
	}
	return out, nil
}
func (s *Store) readOriginal(ctx context.Context, u *unit, id, rev string, receipt bool) (c.PayAward, error) {
	r, e := s.lookupAward(ctx, u, id, rev)
	if e != nil {
		return c.PayAward{}, e
	}
	term, rights, salaryDuty, e := s.basePayTerm(ctx, u, r.Assignment, r.Day, false)
	if e != nil {
		return c.PayAward{}, e
	}
	if !receipt && !rights.CanRead("history") {
		return c.PayAward{}, unavailable()
	}
	if receipt && !rights.CanRead("history") && !r.Current {
		return c.PayAward{}, unavailable()
	}
	history := rights.CanRead("history")
	out, e := s.awardDetails(ctx, u, r, history, salaryDuty)
	if e != nil || !history {
		return out, e
	}
	if _, e = s.projectAwardOffer(ctx, u, term.Person, &out); e != nil {
		return out, e
	}
	op, e := scanOperation(u.tx.QueryRow(ctx, comparisonSelect+"WHERE r.instance_id=$1 AND r.award_id=$2 AND r.revision=$3", s.Instance, id, rev))
	if e != nil {
		return out, e
	}
	comparison := op.comparison()
	out.Comparison = &comparison
	out.Operator, out.OperatorIdentified = op.actor, op.identified
	return out, nil
}

// Only the original and receipt lookups are side-effect-free throughout.
// Complete the activity transaction once and discard each failed projection,
// including failures from final authorization or transaction completion.
func readAwardSnapshot[T any](ctx context.Context, s *Store, cred foundation.Credentials, read func(context.Context, *unit) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var zero T
	if err := s.recordReadActivity(ctx, cred); err != nil {
		return zero, err
	}
	return retryAwardSnapshot(ctx, func() (T, error) {
		var result T
		err := s.withActivity(ctx, cred, false, false, func(bound context.Context, u *unit) error {
			var err error
			result, err = read(bound, u)
			return err
		})
		return result, err
	})
}

func retryAwardSnapshot[T any](ctx context.Context, attempt func() (T, error)) (T, error) {
	var zero T
	for range 2 {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		value, err := attempt()
		if err == nil {
			return value, nil
		}
		var pg *pgconn.PgError
		if !errors.Is(err, access.ErrSessionSnapshotStale) && !(errors.As(err, &pg) && pg.Code == "40001") {
			return zero, err
		}
	}
	return zero, d.Conflict()
}

func (s *Store) AwardOriginal(ctx context.Context, cred foundation.Credentials, id, rev string) (c.PayAward, error) {
	return readAwardSnapshot(ctx, s, cred, func(ctx context.Context, u *unit) (c.PayAward, error) {
		return s.readOriginal(ctx, u, id, rev, false)
	})
}
func (s *Store) AwardReceipt(ctx context.Context, cred foundation.Credentials, key string) (c.AwardReceipt, error) {
	if !foundation.ValidID(key) {
		return c.AwardReceipt{}, unavailable()
	}
	return readAwardSnapshot(ctx, s, cred, func(ctx context.Context, u *unit) (c.AwardReceipt, error) {
		return s.readAwardReceipt(ctx, u, key)
	})
}
func (s *Store) BasePay(ctx context.Context, cred foundation.Credentials, id string, query c.PayQuery) (out c.PayDetail, err error) {
	if !foundation.ValidID(id) {
		return out, unavailable()
	}
	if (query.Award != "") != (query.Revision != "") || query.Award != "" && (!foundation.ValidID(query.Award) || !foundation.ValidID(query.Revision)) {
		return out, unavailable()
	}
	if query.Action != "" && !slices.Contains([]string{"FIRST", "ADJUST", "CORRECT", "WITHDRAW"}, query.Action) {
		return out, d.Invalid("action", "请选择工资办理动作")
	}
	if query.Page < 1 || query.Page > 1000000 || query.Plan != "" && !foundation.ValidID(query.Plan) {
		return out, d.Invalid("candidatePage", "请选择有效的计划或页码")
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		out = c.PayDetail{CandidatePageSize: 20, CandidatePage: 1, Assignment: id, Actions: []string{}, Candidates: []c.PayBasis{}}
		day := query.Day
		if day == "" {
			day = u.today
		}
		out.BusinessAt = day
		term, rights, salaryDuty, e := s.basePayTerm(ctx, u, id, day, false)
		if e != nil {
			return e
		}
		out.Active = term.Active
		out.CanSetFullTimeFactor = salaryDuty
		if out.Version, e = s.payHead(ctx, u, id); e != nil {
			return e
		}
		var originalPlan string
		if query.Award != "" {
			if !rights.CanRead("history") {
				return unavailable()
			}
			row, e := s.lookupAward(ctx, u, query.Award, query.Revision)
			if e != nil {
				return e
			}
			if row.Assignment != id || row.Day != day || !row.Current {
				return d.Conflict()
			}
			originalPlan = row.adoption.Basis.PlanID
			canCorrect := rights.Write("correct", originalPlan, false)
			canWithdraw := rights.Write("withdraw", originalPlan, false, "note")
			if !canCorrect && !canWithdraw || query.Action == "CORRECT" && !canCorrect || query.Action == "WITHDRAW" && !canWithdraw {
				return unavailable()
			}
			target, e := s.awardDetails(ctx, u, row, true, salaryDuty)
			if e != nil {
				return e
			}
			if _, e = s.projectAwardOffer(ctx, u, term.Person, &target); e != nil {
				return e
			}
			if canWithdraw {
				prior, e := s.previousAward(ctx, u, id, day)
				if e != nil {
					return e
				}
				preview := &c.AwardRestoration{}
				if prior != nil {
					preview.Amount = prior.Amount
					preview.PayMeasure = prior.PayMeasure
				}
				if e := u.tx.QueryRow(ctx, "SELECT coalesce(until_date::text,'') FROM compensation.award_period WHERE instance_id=$1 AND assignment_id=$2 AND award_id=$3", s.Instance, id, query.Award).Scan(&preview.NextDate); e != nil {
					return e
				}
				target.Restoration = preview
			}
			out.Target = &target
		}
		var live int
		if e = u.tx.QueryRow(ctx, "SELECT count(*) FROM compensation.award_period WHERE instance_id=$1 AND assignment_id=$2", s.Instance, id).Scan(&live); e != nil {
			return e
		}
		action := strings.ToLower(query.Action)
		if action == "" {
			switch {
			case query.Award != "":
				action = "correct"
			case live == 0:
				action = "first"
			default:
				action = "adjust"
			}
		}
		var policyID string
		if term.Active {
			r, e := scanAward(u.tx.QueryRow(ctx, awardSelect+`JOIN compensation.award_period p ON (r.instance_id,r.award_id,r.revision)=(p.instance_id,p.award_id,p.revision) WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.valid_period @> $3::date`, s.Instance, id, day))
			if e == nil {
				current, e := s.awardDetails(ctx, u, r, false, salaryDuty)
				if e != nil {
					return e
				}
				out.Current = &current
				if query.CompareTwelveMonths && current.Frequency == "YEAR" {
					out.MonthlyEquivalent = d.MonthlyEquivalent(current.Amount)
				}
				policyID = r.adoption.Basis.PlanID
			} else if !errors.Is(e, pgx.ErrNoRows) {
				return e
			}
		}
		if originalPlan == "" {
			originalPlan = policyID
		}
		out.Actions = awardActions(rights, live, term.Active, originalPlan)
		if query.Action == "FIRST" && has(out.Actions, "FIRST") {
			out.Offer, e = s.acceptedOffer(ctx, u, term.Person, id, day, nil)
			if e != nil {
				return e
			}
		}
		if action == "withdraw" {
			// Disposal uses the selected original and its restoration. It never adopts a new plan.
			out.CandidatePage = 1
			return nil
		}
		var pending bool
		if out.Candidates, e = s.awardCandidates(ctx, u, term, day, action, query.Plan, rights, &pending); e != nil {
			return e
		}
		out.CandidateCount = len(out.Candidates)
		for i := range out.Candidates {
			if query.Plan == out.Candidates[i].PlanID {
				out.SelectedBasis = &out.Candidates[i]
				break
			}
		}
		out.CandidatePage = min(query.Page, max(1, (out.CandidateCount+out.CandidatePageSize-1)/out.CandidatePageSize))
		start := (out.CandidatePage - 1) * out.CandidatePageSize
		out.Candidates = out.Candidates[start:min(start+out.CandidatePageSize, out.CandidateCount)]
		switch {
		case !term.Active:
			out.Message = "该日无有效任职"
		case term.Grade == "":
			out.Message = "该任期缺少实际职级，请按任用依据补记后重读"
		case pending && (out.CandidateCount == 0 || query.Plan != ""):
			out.Message = "该任期的计划资格资料待补，请补齐后重读"
		case policyID != "":
			current, e := s.resolveAward(ctx, u, term, day, policyID, false)
			if e != nil {
				return e
			}
			if current != nil {
				v, err := u.awardVisibility(ctx, current, false)
				if err != nil {
					return err
				}
				if len(v.plans) > 0 {
					out.Policy = v.project(current)
				}
			} else {
				out.Message = "原计划或薪标在拟生效日已不适用"
			}
		case len(out.Candidates) == 0 && rights.MayWrite(action, true, awardCandidateFields(action)...):
			out.Message = "该日没有可采用的基本工资计划"
		}
		return nil
	})
	return
}

func (s *Store) readAwardReceipt(ctx context.Context, u *unit, key string) (v c.AwardReceipt, err error) {
	var id, rev string
	e := u.tx.QueryRow(ctx, "SELECT award_id,revision FROM compensation.award_receipt WHERE instance_id=$1 AND subject_id=$2 AND submission_id=$3", s.Instance, u.guard.Principal().ID, key).Scan(&id, &rev)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, unavailable()
	}
	if e != nil {
		return v, e
	}
	v.Submission = key
	v.Award, e = s.readOriginal(ctx, u, id, rev, true)
	return v, e
}

func (s *Store) ResolveAward(ctx context.Context, cred foundation.Credentials, key string, input c.RecoveryInput) (out c.AwardResolution, err error) {
	if !foundation.ValidID(key) {
		return out, unavailable()
	}
	if (input.Command == nil) != (input.Assignment == "") || input.Assignment != "" && !foundation.ValidID(input.Assignment) {
		return out, d.Invalid("assignmentId", "请选择原申请的任职")
	}
	err = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		subject := u.guard.Principal().ID
		if e := u.lock(ctx, "base-pay/receipt/"+s.Instance+"/"+subject+"/"+key); e != nil {
			return e
		}
		var exists bool
		if e := u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM compensation.award_receipt WHERE instance_id=$1 AND subject_id=$2 AND submission_id=$3)", s.Instance, subject, key).Scan(&exists); e != nil {
			return e
		}
		out.Submission = key
		if exists {
			r, e := s.readAwardReceipt(ctx, u, key)
			if e != nil {
				return e
			}
			out.Outcome = "accepted"
			out.Award = &r.Award
			return nil
		}
		var digest []byte
		if input.Command != nil {
			if _, _, _, e := s.basePayTerm(ctx, u, input.Assignment, input.Command.EffectiveDate, false); e != nil {
				return e
			}
			var e error
			digest, e = normalizedAward(input.Assignment, input.Command)
			if e != nil {
				return e
			}
		}
		_, e := u.tx.Exec(ctx, "INSERT INTO compensation.award_recovery VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", s.Instance, subject, key, foundation.NewID(), digest)
		if e != nil {
			return e
		}
		out.Outcome = "not_applied"
		return u.tx.QueryRow(ctx, "SELECT confirmation::text FROM compensation.award_recovery WHERE instance_id=$1 AND subject_id=$2 AND submission_id=$3", s.Instance, subject, key).Scan(&out.Confirmation)
	})
	return
}
