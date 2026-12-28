package postgres

import (
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	"context"
	"errors"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	BonusEdition       int64
	ExternalIssuers    func(context.Context, []string) (bool, error)
	PaymentIssued      func(context.Context, string, string, string) (bool, error)
	BonusAuthority     p.BonusAuthority
	BonusTax           tax.SeparateService
	BonusContributions contrib.SeparateService
	PersonBonuses      func(context.Context, string, f.Period) ([]c.BonusGrant, error)
	BonusPurpose       func(context.Context, a.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error)

	PayrollPosts interface {
		st.OriginalPayrollSources
		st.BonusDaySources
		st.StatutorySources
	}
	PayrollPurpose func(context.Context, a.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error)
	BalancePosts   interface {
		st.StatutorySources
		st.StatutoryCandidates
	}
	CostOccupied         func(context.Context, p.Settlement) (bool, error)
	RegularObligations   func(context.Context, string, string, string) (bool, error)
	RegularContributions func(a.Guard) contrib.RegularService
	RegularTax           func(context.Context, a.Guard) (tax.RegularService, error)
	Tax                  tax.Service
	Contributions        contrib.Service
	Times                work.SourceRevisions
	Pool                 *pgxpool.Pool
	Instance             string
	Guard                func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error)
	Purposes             org.LegalPurposes
	Payers               a.PayrollPayerDirectory
	Enterprise           org.EnterpriseFloor
	PayAccess            a.BasePayAuthorizer
	Assignments          st.PayAssignments
	PayPeople            st.PayPersonMatcher
	PayPeriods           st.PayPeriodMatcher
	Feed                 c.DeliveryFeed
	InputPolicy          InputPolicy
	RuleEntry            func(context.Context, a.Guard, string) (bool, error)
	CalculationPolicy    CalculationPolicy
	TimeSourcePolicy     TimeSourcePolicy
	Benefits             b.PersonalCosts
	BenefitAssignments   b.PersonalCostAssignments
	CandidateDirectory   func(context.Context, f.Credentials) (person.CandidateName, error)
	People               func(context.Context, f.Credentials, []string, string) ([]person.Summary, string, error)
}

// Read-only statement evidence. A new head always selects a different
// revision pair. Permissions and time-dependent decisions are never stored.
type separateOriginals struct {
	tax          f.PairedOriginal
	contribution contrib.SeparateSource
}

type unit struct {
	segment          *payrollSegment
	freshTrials      map[string]p.Trial
	replay           *membershipReplay
	exitLegacy       *tax.Assessment
	deskOriginals    map[[2]string]separateOriginals
	reviewHistory    map[string]p.Settlement
	bonusCheck       *bonusCheck
	bonusPeriodIDs   []string
	bonusAssignments map[choiceGroupKey][]a.PayrollAttribution
	verifyBonus      func(context.Context) error

	choiceGroups               map[choiceGroupKey][]groupWindow
	choiceShares               *choiceShareReader
	choiceRevision             string
	choiceRead                 *choiceProjection
	allowanceCatalogs          map[f.Period]*allowanceCatalog
	restrictedAllowances       map[allowanceDecisionKey]bool
	guard                      a.Guard
	action                     string
	cred                       f.Credentials
	operator                   string
	tx                         pgx.Tx
	worktime                   map[worktimeKey]WorktimeObservation
	selection                  *candidateSelection
	forecasting                bool
	benefits                   map[benefitKey][]p.BenefitDeduction
	access                     p.Access
	subject, enterprise, today string
}

// Distinguish a payroll rejection from an unrelated dependency using
// the same HTTP status or code. Multiple causes are never a local decision.
type localDecision struct{ *f.Fault }

func (e localDecision) Unwrap() error { return e.Fault }
func localCode(err error) string {
	for ; err != nil; err = errors.Unwrap(err) {
		if v, ok := err.(localDecision); ok {
			return v.Code
		}
	}
	return ""
}

// IsResultHidden classifies the original wage authorization, before
// WithResult enters its downstream callback.
func IsResultHidden(err error) bool {
	if err == st.PayAssignmentDenied {
		return true
	}
	switch localCode(err) {
	case "M10_FORBIDDEN", "M10_UNAVAILABLE", "ASSIGNMENT_UNAVAILABLE":
		return true
	}
	return false
}

// A negative decision is returned as a value. An error while looking up
// payroll rights is never a denial and may contain private provider detail.
func rightsFailure(err error) error {
	if _, classified := err.(forecastLookupFailure); classified {
		return err
	}
	if err == nil {
		return nil
	}
	for e := err; e != nil; e = errors.Unwrap(e) {
		if v, ok := e.(*f.Fault); ok {
			if v == a.ErrReadScopeChanged {
				return v
			}
			if v.Status == 401 && v.Code == "AUTH_REQUIRED" {
				return errors.Join(f.Fail(401, "AUTH_REQUIRED", "请登录后继续"), err)
			}
			break
		}
	}
	return errors.Join(f.Fail(503, "M10_VERIFICATION", "工资授权依据暂时无法核实"), err)
}

func missing() error {
	return localDecision{f.Fail(404, "M10_UNAVAILABLE", "所选工资资料不可用")}
}
func forbidden() error {
	return localDecision{f.Fail(403, "M10_FORBIDDEN", "当前权限不能查看或办理此项工资业务")}
}
func invalid(msg string) error  { return localDecision{f.Fail(422, "M10_INPUT", msg)} }
func conflict(msg string) error { return localDecision{f.Fail(409, "M10_CONFLICT", msg)} }
func hidden(err error) bool {
	var v *f.Fault
	return errors.As(err, &v) && (v.Status == 403 || v.Status == 404)
}
func (s *Store) within(ctx context.Context, cred f.Credentials, action string, fn func(context.Context, *unit) error) error {
	passive := action == "" || action == "refresh" || action == "receipt" || action == "workspace"
	return s.withSession(ctx, cred, action, passive, fn)
}

// Keep the business entry check independent of the session activity policy.
// A setup or input receipt must use its own rights, not general payroll read.
func (s *Store) withinReceipt(ctx context.Context, cred f.Credentials, action string, fn func(context.Context, *unit) error) error {
	return s.withSession(ctx, cred, action, true, fn)
}

func (s *Store) withSession(ctx context.Context, cred f.Credentials, action string, passive bool, fn func(context.Context, *unit) error) error {
	return s.sessionFor(ctx, cred, action, passive, 20*time.Second, fn)
}
func (s *Store) sessionFor(ctx context.Context, cred f.Credentials, action string, passive bool, budget time.Duration, fn func(context.Context, *unit) error) error {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	parent := ctx
	var replay *membershipReplay
	run := func(tx pgx.Tx) error {
		g, e := s.Guard(ctx, tx, cred)
		if e != nil {
			return e
		}
		ctx := dbtx.With(g.Bind(ctx), tx)
		ent, e := s.Enterprise.StaffingEnterprise(ctx, false)
		if e != nil {
			return e
		}
		var today string
		if err := tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today); err != nil {
			return err
		}
		u := &unit{guard: g, action: action, cred: cred, operator: g.Principal().Login, tx: tx, subject: g.Principal().ID, enterprise: ent.ID, today: today}
		actions := []string{"read", "configure", "run", "group", "assign", "calendar"}
		if action == "choices" || action == "workspace" {
			reader, ok := g.(a.CandidateReader)
			if !ok {
				return notRegular()
			}
			if err := reader.CheckCandidates(ctx); err != nil {
				return rightsFailure(err)
			}
		}
		switch action {
		case "membership":
			actions = []string{"assign"}
		case "choices", "receipt":
			actions = []string{"read"}
		case "workspace":
			actions = []string{"read", "run"}
		}
		for _, act := range actions {
			d, e := g.Decide(ctx, a.Intent{Action: "payroll." + act, Kind: "payroll-entry", EnterpriseID: ent.ID})
			if e != nil {
				return rightsFailure(e)
			}
			switch act {
			case "read":
				u.access.Read = d.Allowed && slices.Contains(d.ReadFields, "amount")
			case "configure":
				u.access.Configure = d.Allowed
			case "group":
				u.access.Group = d.Allowed
			case "assign":
				u.access.Assign = d.Allowed
			case "calendar":
				u.access.Calendar = d.Allowed
			case "run":
				u.access.Run = d.Allowed
			}
		}
		u.access.Run = u.access.Read && u.access.Run
		permitted := map[string]bool{"": true, "choices": u.access.Read, "workspace": u.access.Read, "receipt": u.access.Read, "read": u.access.Read, "refresh": u.access.Read, "run": u.access.Run, "configure": u.access.Configure,
			"definition": u.access.Configure, "mapping": u.access.Configure, "mapping-read": u.access.Configure, "group": u.access.Group, "calendar": u.access.Calendar, "membership": u.access.Assign,
			"setup": u.access.Assign || u.access.Group || u.access.Calendar || u.access.Configure, "once-input": true, "calculation-rules": true, "calculation-rules-write": true}
		if action == "settlement" || action == "accumulator-definition" {
			permitted[action] = u.access.Read
		}
		if !permitted[action] {
			return forbidden()
		}
		// All payroll commands take locks in configuration -> term order. Readers share the configuration lock.
		lock := "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))"
		if slices.Contains([]string{"accumulator-definition", "configure", "definition", "mapping", "group", "calendar", "membership", "calculation-rules-write"}, action) {
			lock = "SELECT pg_advisory_xact_lock(hashtextextended($1,0))"
		}
		if _, e = tx.Exec(ctx, lock, "payroll/config/"+s.Instance); e != nil {
			return e
		}
		if e = fn(ctx, u); e != nil {
			var fault *f.Fault
			if errors.As(e, &fault) && fault.Status >= 400 && fault.Status < 500 {
				if cause := g.ValidateUse(); cause != nil {
					return cause
				}
			}
			if cause := g.UseError(); cause != nil {
				return cause
			}
			return e
		}
		if u.replay != nil {
			if action != "membership" || passive {
				return forbidden()
			}
			replay = u.replay
			return replay.protect(parent, s, u)
		}
		// The session row may itself be locked. Check the authority register
		// after this wait and before committing any dependent business facts.
		if passive {
			e = g.ValidateUse()
		} else {
			e = g.RecordSessionActivity(ctx)
		}
		if e == nil && u.verifyBonus != nil {
			e = u.verifyBonus(ctx)
		}
		return e
	}
	if action != "membership" || passive {
		return pgx.BeginFunc(ctx, s.Pool, run)
	}
	// Retain the same physical connection for the independent post-commit
	// observation. The overlapping read holds at most one other connection.
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	defer func() {
		if replay != nil {
			replay.close()
		}
	}()
	if err = pgx.BeginFunc(ctx, conn, run); err != nil || replay == nil {
		return err
	}
	return replay.observeAndDeliver(ctx, conn)
}
func (u *unit) permits(ctx context.Context, action, assignment, group string) (bool, error) {
	d, err := u.guard.Decide(ctx, a.Intent{Action: "payroll." + action, Kind: "payroll-target", EnterpriseID: u.enterprise, PayrollAssignment: assignment, PayrollGroup: group})
	return d.Allowed && (action != "read" || slices.Contains(d.ReadFields, "amount")), rightsFailure(err)
}
func (s *Store) term(ctx context.Context, u *unit, id string, write bool) (out st.PayAssignment, rights a.BasePayRights, err error) {
	if !f.ValidID(id) {
		err = missing()
		return
	}
	visible, e := u.permits(ctx, "read", id, "")
	if e != nil {
		return out, rights, e
	}
	if !visible {
		return out, rights, missing()
	}
	if u.action == "run" {
		run, e := u.permits(ctx, "run", id, "")
		if e != nil {
			return out, rights, e
		}
		if !run {
			return out, rights, forbidden()
		}
	}
	return s.assignmentRights(ctx, u, id, write)
}

// Salary denial can hide a row only after the assignment and its
// salary rights were checked successfully. Other failures stop a list.
var errSalaryReadDenied = missing()

func (s *Store) assignmentRights(ctx context.Context, u *unit, id string, write bool) (out st.PayAssignment, rights a.BasePayRights, err error) {
	if !f.ValidID(id) {
		return out, rights, missing()
	}
	if write {
		if _, err = u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+s.Instance+"/"+id); err != nil {
			return
		}
	}
	out, err = s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, u.today, u.today, false)
	if err != nil {
		if err == st.PayAssignmentDenied || err == st.PayAssignmentAbsent || s.forecastAbsence(err) {
			return st.PayAssignment{}, a.BasePayRights{}, err
		}
		return st.PayAssignment{}, a.BasePayRights{}, rightsFailure(err)
	}
	return s.checkedPayRights(ctx, u, id, out)
}

func (s *Store) checkedPayRights(ctx context.Context, u *unit, id string, term st.PayAssignment) (out st.PayAssignment, rights a.BasePayRights, err error) {
	out = term
	rights, err = s.PayAccess.BasePayRights(ctx, u.subject, a.QueryTerm{
		Assignment: id, Person: out.Person, Employer: out.Employer,
		Department: out.CurrentDepartment, CurrentDepartment: out.CurrentDepartment, CurrentDay: u.today, DirectedOnly: true,
	})
	if err != nil {
		err = rightsFailure(err)
		return
	}
	if !rights.CanRead("read") {
		if cause := u.guard.UseError(); cause != nil {
			return st.PayAssignment{}, a.BasePayRights{}, cause
		}
		err = errSalaryReadDenied
		return
	}
	return
}
func (s *Store) Menu(ctx context.Context, cred f.Credentials, id string) (out p.Access, err error) {
	err = s.within(ctx, cred, "", func(ctx context.Context, u *unit) error {
		out = u.access
		if s.RuleEntry != nil {
			allowed, err := s.RuleEntry(ctx, u.guard, u.enterprise)
			if err != nil {
				return err
			}
			out.RuleRead = allowed
		}
		if id != "" && out.Read {
			_, rights, e := s.term(ctx, u, id, false)
			if hidden(e) {
				out.Read, out.History, out.Run = false, false, false
				return nil
			}
			if e != nil {
				return e
			}
			out.History = rights.CanRead("history")
			out.Run, e = u.permits(ctx, "run", id, "")
			if e != nil {
				return e
			}
			out.Assign, e = u.permits(ctx, "assign", id, "")
			if e != nil {
				return e
			}
		}
		return nil
	})
	return committedResult(out, err)
}

// A public lookup never distinguishes a payroll denial of the selected
// assignment from an unknown payroll original. Do this only after the
// transaction, so no internal census can skip a missing required record.
func readOriginalResult[T any](result T, err error) (T, error) {
	if err == st.PayAssignmentDenied || err == st.PayAssignmentAbsent {
		err = missing()
	}
	return committedResult(result, err)
}

// An operation can fail after a result was loaded, including during replay
// authorization, the final session check or commit. No partial value escapes.
func committedResult[T any](result T, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}
