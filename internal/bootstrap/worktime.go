package bootstrap

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	benefit "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	cost "chnhcm.local/chnhcm/internal/contexts/cost/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	payment "chnhcm.local/chnhcm/internal/contexts/payment/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"net/http"
	"slices"
	"time"
)

type settlementServices struct {
	payments      payment.Service
	costs         cost.Service
	tax           tax.Service
	contribution  contrib.Service
	personalCosts benefit.PersonalCosts
	guard         func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error)
	enterprise    org.EnterpriseFloor
	payAccess     a.BasePayAuthorizer
	posts         st.PayAssignments
	times         interface {
		work.Publications
		work.SourceRevisions
		work.Withdrawals
	}
}
type assignmentSession struct {
	post                                                    st.PayAssignment
	active                                                  []f.Period
	assignment, subject, operator, month, enterprise, today string
	guard                                                   a.Guard
}

// A receipt lookup is passive. Explicit resolution, other submissions and
// ordinary source requests still record the operator's activity.
func finishSourceRequest(ctx context.Context, g a.Guard, r *http.Request) error {
	if r.PathValue("requestId") != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		return g.ValidateUse()
	}
	return g.RecordSessionActivity(ctx)
}

// The source and its authorization share the same physical transaction.
func (api *API) withAssignmentRequest(r *http.Request, allowQueryRevision bool, fn func(context.Context, assignmentSession) (any, error)) (any, error) {
	var out any
	id := r.PathValue("assignmentId")
	// Only a source GET that selects its revision in the query accepts it here.
	// A personal cost original already has its revision in the path.
	if refs, present := r.URL.Query()["revision"]; present && (!allowQueryRevision || len(refs) != 1 || !f.ValidID(refs[0])) {
		return nil, f.Fail(422, "SOURCE_REVISION", "无法定位所选原件，请核对修订")
	}
	query, err := queryValues(r, "month", "revision")
	if err != nil {
		return nil, err
	}
	month := query.Get("month")
	if !f.ValidID(id) || !f.ValidDate(month+"-01") {
		return nil, f.Fail(422, "SETTLEMENT_PERIOD", "请选择实际任职与所属月")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	s := api.Runtime.settlement
	err = pgx.BeginFunc(ctx, api.Runtime.Pool, func(tx pgx.Tx) error {
		g, e := s.guard(ctx, tx, credentials(r))
		if e != nil {
			return e
		}
		ctx = dbtx.With(g.Bind(ctx), tx)
		ent, e := s.enterprise.StaffingEnterprise(ctx, false)
		if e != nil {
			return e
		}
		var today string
		if err := tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today); err != nil {
			return err
		}
		out, e = fn(ctx, assignmentSession{
			assignment: id, month: month, enterprise: ent.ID, guard: g,
			subject: g.Principal().ID, operator: g.Principal().Login, today: today,
		})
		if e != nil {
			if cause := g.UseError(); cause != nil {
				return cause
			}
			return e
		}
		return finishSourceRequest(ctx, g, r)
	})
	if err != nil {
		return nil, err
	}
	return out, err
}

func (u assignmentSession) mayUse(ctx context.Context, action, field string) (bool, error) {
	d, err := u.guard.Decide(ctx, a.Intent{Action: action, Kind: "payroll-target", EnterpriseID: u.enterprise, PayrollAssignment: u.assignment})
	return d.Allowed && slices.Contains(d.ReadFields, field), err
}

func (s settlementServices) assignmentAt(ctx context.Context, u assignmentSession, day string, writing bool) (st.PayAssignment, error) {
	return s.posts.PayAssignment(ctx, u.enterprise, u.subject, u.assignment, day, u.today, writing)
}

func assignmentMonthPeriod(month string) f.Period {
	begin, _ := time.Parse("2006-01", month)
	return f.Period{From: month + "-01", Until: begin.AddDate(0, 1, 0).Format(time.DateOnly)}
}

func (s settlementServices) activeAssignmentMonth(ctx context.Context, u assignmentSession) ([]f.Period, error) {
	return st.ActivePayPeriods(ctx, s.posts, u.enterprise, u.subject, u.assignment, u.today, assignmentMonthPeriod(u.month))
}

func (s settlementServices) assignmentMonth(ctx context.Context, u assignmentSession) (assignmentSession, error) {
	active, err := s.activeAssignmentMonth(ctx, u)
	if err != nil || len(active) == 0 {
		return u, err
	}
	post, err := s.assignmentAt(ctx, u, active[0].From, true)
	if err != nil {
		return u, err
	}
	if post.Active && !post.Cancelled && post.From <= endOfWorkMonth(u.month) {
		u.post, u.active = post, active
	}
	return u, nil
}

// Statutory assessments retain their existing original authorization.
func (api *API) withPost(r *http.Request, action, field string, allowPayrollRead bool, fn func(context.Context, assignmentSession) (any, error)) (any, error) {
	completed := false
	out, err := api.withAssignmentRequest(r, r.Method == http.MethodGet, func(ctx context.Context, u assignmentSession) (any, error) {
		out, err := api.withLegacyPost(ctx, u, r, action, field, allowPayrollRead, fn)
		completed = err == nil
		return out, err
	})
	if r.Method == http.MethodGet && err != nil {
		// withAssignmentRequest clears the output on a failed commit.
		// Classify by the completed read, never by the withheld response.
		if completed {
			return nil, assessmentFinishError(err)
		}
		return nil, err
	}
	return out, err
}
func (api *API) withLegacyPost(ctx context.Context, u assignmentSession, r *http.Request, action, field string, allowPayrollRead bool, fn func(context.Context, assignmentSession) (any, error)) (any, error) {
	s := api.Runtime.settlement
	dependency := func(err error, post bool) error {
		if r.Method != http.MethodGet {
			return err
		}
		return assessmentLookupError(err, post)
	}
	write, err := u.mayUse(ctx, action, field)
	if err != nil {
		return nil, dependency(err, false)
	}
	if !write {
		if !allowPayrollRead || r.Method != http.MethodGet {
			return nil, f.Fail(403, "SETTLEMENT_FORBIDDEN", "当前权限不能办理此项业务")
		}
		read, err := u.mayUse(ctx, "payroll.read", "amount")
		if err != nil {
			return nil, dependency(err, false)
		}
		if !read {
			return nil, f.Fail(403, "SETTLEMENT_FORBIDDEN", "当前权限不能查看此项业务")
		}
	}
	u.post, err = s.assignmentAt(ctx, u, u.month+"-01", false)
	if err != nil {
		return nil, dependency(err, true)
	}
	if !write {
		post := u.post
		rights, err := s.payAccess.BasePayRights(ctx, u.subject, a.QueryTerm{Assignment: u.assignment, Person: post.Person, Employer: post.Employer, Department: post.CurrentDepartment, CurrentDepartment: post.CurrentDepartment, CurrentDay: u.today, DirectedOnly: true})
		if err != nil {
			return nil, dependency(err, false)
		}
		if !rights.CanRead("read") || r.URL.Query().Get("revision") != "" && !rights.CanRead("history") {
			return nil, f.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
		}
	}
	if r.Method != http.MethodGet {
		u, err = s.assignmentMonth(ctx, u)
		if err != nil {
			return nil, err
		}
		if len(u.active) == 0 {
			return nil, f.Fail(422, "SETTLEMENT_ASSIGNMENT", "所属月内须有实际任职")
		}
	}
	return fn(ctx, u)
}
func endOfWorkMonth(month string) string {
	start, _ := time.Parse("2006-01", month)
	return start.AddDate(0, 1, -1).Format(time.DateOnly)
}

func (api *API) withAssignmentSource(r *http.Request, allowQueryRevision bool, fn func(context.Context, assignmentSession) (any, error)) (any, error) {
	s := api.Runtime.settlement
	return api.withAssignmentRequest(r, allowQueryRevision, func(ctx context.Context, u assignmentSession) (any, error) {
		post, err := s.assignmentAt(ctx, u, u.month+"-01", false)
		if err != nil {
			return nil, err
		}
		u.post = post
		return fn(ctx, u)
	})
}

type worktimeRecordView struct {
	Record      *worktimeSourceRecord `json:"record"`
	CanConfirm  bool                  `json:"canConfirm"`
	CanWithdraw bool                  `json:"canWithdraw"`
}

func (api *API) worktimeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/worktime/assignments/{assignmentId}/access", func(w http.ResponseWriter, r *http.Request) {
		v, e := api.withAssignmentSource(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
			available := map[string]bool{}
			s := api.Runtime.settlement
			active, e := s.activeAssignmentMonth(ctx, u)
			if e != nil {
				return nil, e
			}
			for _, kind := range []string{"attendance", "absence"} {
				canConfirm, e := u.mayUse(ctx, "worktime."+kind, "quantity")
				if e != nil {
					return nil, e
				}
				available[kind] = canConfirm
				target := u.originTarget(api.Runtime.Instance, kind)
				entry, e := a.PayrollOriginEntry(ctx, u.guard, worktimeReadAction(kind), target)
				if e != nil {
					return nil, e
				}
				canRead := entry.Allowed
				if canRead && len(active) == 0 {
					original, e := s.times.CurrentRevision(ctx, u.assignment, u.month, kind)
					if e != nil {
						return nil, e
					}
					canRead = false
					if original.Status != work.SourceMissing {
						decision, e := worktimeOriginalDecision(ctx, u.guard, target, original)
						if e != nil {
							return nil, e
						}
						canRead = decision.Allowed
					}
				}
				available[kind+"Read"] = canRead
			}
			available["deductionRead"], e = api.canReadPersonalCosts(ctx, u, len(active) != 0)
			if e != nil {
				return nil, e
			}
			for _, kind := range []string{"tax", "contribution"} {
				allowed, e := u.mayUse(ctx, kind+".assess", "amount")
				if e != nil {
					return nil, e
				}
				available[kind] = allowed
			}
			return available, nil
		})
		respond(w, 200, v, e)
	})

	for _, kind := range []string{"attendance", "absence"} {
		path := "/api/v1/worktime/assignments/{assignmentId}/" + kind
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			v, e := api.withAssignmentSource(r, true, func(ctx context.Context, u assignmentSession) (any, error) {
				return api.readWorktime(ctx, u, kind, r.URL.Query().Get("revision"))
			})
			respond(w, 200, v, e)
		})
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var cmd work.Confirmation
			if _, e := decode(r, &cmd); e != nil {
				writeError(w, e)
				return
			}
			v, e := api.withAssignmentRequest(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
				return api.confirmWorktime(ctx, u, kind, r.Header.Get("Idempotency-Key"), cmd)
			})
			respond(w, 200, v, e)
		})
		mux.HandleFunc("GET "+path+"/withdrawals/{requestId}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			v, err := api.withAssignmentSource(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
				return api.lookupWithdrawal(ctx, u, kind, r.PathValue("requestId"), r.Header.Values("X-Withdrawal-Target"))
			})
			respond(w, http.StatusOK, v, err)
		})
		mux.HandleFunc("POST "+path+"/withdraw", func(w http.ResponseWriter, r *http.Request) {
			var cmd work.Withdrawal
			if _, err := decode(r, &cmd); err != nil {
				writeError(w, err)
				return
			}
			v, err := api.withAssignmentSource(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
				return api.withdrawWorktime(ctx, u, kind, r.Header.Get("Idempotency-Key"), cmd)
			})
			respond(w, http.StatusOK, v, err)
		})
	}
}

func (api *API) readWorktime(ctx context.Context, u assignmentSession, kind, revision string) (worktimeRecordView, error) {
	s := api.Runtime.settlement
	target := u.originTarget(api.Runtime.Instance, kind)
	entry, err := a.PayrollOriginEntry(ctx, u.guard, worktimeReadAction(kind), target)
	if err != nil {
		return worktimeRecordView{}, err
	}
	if !entry.Allowed {
		return worktimeRecordView{}, f.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
	}
	if revision != "" {
		source, err := s.times.OriginalRevision(ctx, u.assignment, u.month, kind, revision)
		if err != nil {
			return worktimeRecordView{}, err
		}
		record, err := s.worktimeSourceRecord(ctx, u.guard, target, source)
		return worktimeRecordView{Record: record}, err
	}
	active, err := s.activeAssignmentMonth(ctx, u)
	if err != nil {
		return worktimeRecordView{}, err
	}
	source, err := s.times.CurrentRevision(ctx, u.assignment, u.month, kind)
	if err != nil {
		return worktimeRecordView{}, err
	}
	var view worktimeRecordView
	if source.Status == work.SourceMissing && len(active) == 0 {
		return view, f.Fail(403, "TIME_ORIGINAL", "所选月份没有此任职的来源记录可查")
	}
	if source.Status != work.SourceMissing {
		view.Record, err = s.worktimeSourceRecord(ctx, u.guard, target, source)
		if err != nil {
			return worktimeRecordView{}, err
		}
	}
	if len(active) > 0 {
		view.CanConfirm, err = u.mayUse(ctx, "worktime."+kind, "quantity")
		if err != nil {
			return view, err
		}
		if source.Status == work.SourceConfirmed {
			decision, err := worktimeRevisionDecision(ctx, u.guard, target, source, worktimeWithdrawalAction(kind))
			if err != nil {
				return view, err
			}
			view.CanWithdraw = decision.Allowed
		}
	}
	return view, nil
}

func (api *API) withdrawWorktime(ctx context.Context, u assignmentSession, kind, request string, cmd work.Withdrawal) (*worktimeSourceRecord, error) {
	s := api.Runtime.settlement
	target := u.originTarget(api.Runtime.Instance, kind)
	readAction := worktimeReadAction(kind)
	entry, err := a.PayrollOriginEntry(ctx, u.guard, readAction, target)
	if err != nil {
		return nil, err
	}
	if !entry.Allowed {
		return nil, f.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
	}
	if !f.ValidID(cmd.Expected) {
		return nil, f.Fail(422, "TIME_INPUT", "请选择要撤回的确认修订")
	}
	original, err := s.times.OriginalRevision(ctx, u.assignment, u.month, kind, cmd.Expected)
	if err != nil {
		return nil, err
	}
	read, err := worktimeOriginalDecision(ctx, u.guard, target, original)
	if err != nil {
		return nil, err
	}
	if !read.Allowed {
		return nil, f.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
	}
	action, err := worktimeRevisionDecision(ctx, u.guard, target, original, worktimeWithdrawalAction(kind))
	if err != nil {
		return nil, err
	}
	if !action.Allowed {
		return nil, f.Fail(403, "SETTLEMENT_FORBIDDEN", "当前权限不能撤回此项确认")
	}
	// Resolve M04 before locking the source slot. Only new withdrawals
	// require an active month. The original determines the pinned source.
	u, err = s.assignmentMonth(ctx, u)
	if err != nil {
		return nil, err
	}
	post := work.Assignment{ID: u.assignment, Person: u.post.Person, Active: u.active}
	result, err := s.times.Withdraw(ctx, post, u.month, kind, u.subject, u.operator, request, cmd)
	if err != nil {
		return nil, err
	}
	return s.worktimeSourceRecord(ctx, u.guard, target, result)
}

func (api *API) confirmWorktime(ctx context.Context, u assignmentSession, kind, request string, cmd work.Confirmation) (*worktimeSourceRecord, error) {
	s := api.Runtime.settlement
	canConfirm, err := u.mayUse(ctx, "worktime."+kind, "quantity")
	if err != nil {
		return nil, err
	}
	if !canConfirm {
		return nil, f.Fail(403, "SETTLEMENT_FORBIDDEN", "当前权限不能办理此项业务")
	}
	u.post, err = s.assignmentAt(ctx, u, u.month+"-01", false)
	if err != nil {
		return nil, err
	}
	// Resolve M04 before taking the source slot. A replay requires the old original's
	// current read permission; only a new write requires the month to be in service.
	u, err = s.assignmentMonth(ctx, u)
	if err != nil {
		return nil, err
	}
	receipt, err := s.times.ConfirmationReceipt(ctx, u.assignment, u.month, kind, u.subject, request, cmd)
	if err != nil {
		return nil, err
	}
	target := u.originTarget(api.Runtime.Instance, kind)
	if receipt.Status != work.SourceMissing {
		return s.worktimeSourceRecord(ctx, u.guard, target, receipt)
	}
	if len(u.active) == 0 {
		return nil, f.Fail(422, "SETTLEMENT_ASSIGNMENT", "所属月内须有实际任职")
	}
	post := work.Assignment{ID: u.post.Assignment, Person: u.post.Person, Source: u.post.Source, Active: u.active}
	if cmd.Expected != "" {
		post.LegacyCoverage, err = s.originalWorktimeCoverage(ctx, u, kind, cmd.Expected)
		if err != nil {
			return nil, err
		}
	}
	confirmed, err := s.times.Confirm(ctx, post, u.month, kind, u.subject, u.operator, request, cmd)
	if err != nil {
		return nil, s.worktimeConfirmationError(ctx, u.guard, target, err)
	}
	source, err := s.times.OriginalRevision(ctx, u.assignment, u.month, kind, confirmed.Revision)
	if err != nil {
		return nil, err
	}
	return s.worktimeSourceRecord(ctx, u.guard, target, source)
}

func (s settlementServices) originalWorktimeCoverage(ctx context.Context, u assignmentSession, kind, expected string) ([]f.Period, error) {
	prior, err := s.times.CurrentRevision(ctx, u.assignment, u.month, kind)
	if err != nil || prior.Status != work.SourceConfirmed || prior.Revision != expected ||
		prior.AssignmentSource != u.post.Source || len(prior.Coverage) != 0 {
		return nil, err
	}
	periods, err := s.posts.OriginalPayPeriods(ctx, u.assignment, prior.AssignmentSource, assignmentMonthPeriod(u.month))
	if err != nil {
		return nil, err
	}
	var covered []f.Period
	for _, span := range periods {
		last := len(covered) - 1
		if last >= 0 && covered[last].Until == span.From {
			covered[last].Until = span.Until
		} else {
			covered = append(covered, span)
		}
	}
	return covered, nil
}
