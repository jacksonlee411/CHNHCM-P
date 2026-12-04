package bootstrap

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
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
	"strings"
	"time"
)

type settlementServices struct {
	payrollTimeRead func(context.Context, a.Guard, string, string, string, string, string) (bool, error)
	payments        payment.Service
	costs           cost.Service
	tax             tax.Service
	contribution    contrib.Service
	guard           func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error)
	enterprise      org.EnterpriseFloor
	payAccess       a.BasePayAuthorizer
	posts           st.PayAssignments
	times           work.Publications
}
type assignmentSession struct {
	post                                 st.PayAssignment
	active                               []f.Period
	subject, operator, month, enterprise string
	write                                bool
	guard                                a.Guard
}

// The source-domain command and its authorization share the physical transaction.
// Payroll may read exact originals with current assignment and payroll read rights.
func (api *API) withPost(r *http.Request, action, field string, allowPayrollRead bool, fn func(context.Context, assignmentSession) (any, error)) (any, error) {
	var out any
	id := r.PathValue("assignmentId")
	month := r.URL.Query().Get("month")
	if refs, present := r.URL.Query()["revision"]; present && (r.Method != http.MethodGet || len(refs) != 1 || !f.ValidID(refs[0])) {
		return nil, f.Fail(422, "SOURCE_REVISION", "无法定位所选原件，请核对修订")
	}
	if !f.ValidID(id) || !f.ValidDate(month+"-01") {
		return nil, f.Fail(422, "SETTLEMENT_PERIOD", "请选择实际任职与所属月")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	s := api.Runtime.settlement
	err := pgx.BeginFunc(ctx, api.Runtime.Pool, func(tx pgx.Tx) error {
		g, e := s.guard(ctx, tx, credentials(r))
		if e != nil {
			return e
		}
		ctx = dbtx.With(g.Bind(ctx), tx)
		ent, e := s.enterprise.StaffingEnterprise(ctx, false)
		if e != nil {
			return e
		}
		decide := func(act string, field string) (bool, error) {
			d, e := g.Decide(ctx, a.Intent{Action: act, Kind: "payroll-target", EnterpriseID: ent.ID, PayrollAssignment: id})
			return d.Allowed && slices.Contains(d.ReadFields, field), e
		}
		write := false
		if action != "" {
			write, e = decide(action, field)
			if e != nil {
				return e
			}
			if !write {
				if !allowPayrollRead || r.Method != "GET" {
					return f.Fail(403, "SETTLEMENT_FORBIDDEN", "当前权限不能办理此项业务")
				}
				allowed, e := decide("payroll.read", "amount")
				if e != nil {
					return e
				}
				if !allowed && (action == "worktime.attendance" || action == "worktime.absence") {
					allowed, e = s.payrollTimeRead(ctx, g, ent.ID, id, month, strings.TrimPrefix(action, "worktime."), r.URL.Query().Get("revision"))
					if e != nil {
						return e
					}
				}
				if !allowed {
					return f.Fail(403, "SETTLEMENT_FORBIDDEN", "当前权限不能查看此项业务")
				}
			}
		}
		today := time.Now().In(f.Shanghai).Format(time.DateOnly)
		post, e := s.posts.PayAssignment(ctx, ent.ID, g.Principal().ID, id, month+"-01", today, false)
		if e != nil {
			return e
		}
		if !write && action != "" {
			rights, e := s.payAccess.BasePayRights(ctx, g.Principal().ID, a.QueryTerm{Assignment: id, Person: post.Person, Employer: post.Employer, Department: post.CurrentDepartment, CurrentDepartment: post.CurrentDepartment})
			if e != nil {
				return e
			}
			if !rights.CanRead("read") || r.URL.Query().Get("revision") != "" && !rights.CanRead("history") {
				return f.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
			}
		}
		var active []f.Period
		if r.Method != "GET" {
			begin, _ := time.Parse("2006-01", month)
			active, e = st.ActivePayPeriods(ctx, s.posts, ent.ID, g.Principal().ID, id, today, f.Period{From: month + "-01", Until: begin.AddDate(0, 1, 0).Format(time.DateOnly)})
			if e != nil {
				return e
			}
			if len(active) == 0 {
				return f.Fail(422, "SETTLEMENT_ASSIGNMENT", "所属月内须有实际任职")
			}
			post, e = s.posts.PayAssignment(ctx, ent.ID, g.Principal().ID, id, active[0].From, today, true)
			if e != nil {
				return e
			}
			if !post.Active || post.Cancelled || post.From > endOfWorkMonth(month) {
				return f.Fail(422, "SETTLEMENT_ASSIGNMENT", "所属月内须有实际任职")
			}
		}
		out, e = fn(ctx, assignmentSession{guard: g, post: post, active: active, month: month, subject: g.Principal().ID, operator: g.Principal().Login, enterprise: ent.ID, write: write})
		if e != nil {
			return e
		}
		return g.RecordSessionActivity(ctx)
	})
	return out, err
}
func endOfWorkMonth(month string) string {
	start, _ := time.Parse("2006-01", month)
	return start.AddDate(0, 1, -1).Format(time.DateOnly)
}
func (api *API) worktimeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/worktime/assignments/{assignmentId}/access", func(w http.ResponseWriter, r *http.Request) {
		v, e := api.withPost(r, "", "", false, func(ctx context.Context, u assignmentSession) (any, error) {
			available := map[string]bool{}
			for _, task := range []struct{ key, role, field string }{{"attendance", "worktime.attendance", "quantity"}, {"absence", "worktime.absence", "quantity"}, {"tax", "tax.assess", "amount"}, {"contribution", "contribution.assess", "amount"}} {
				decision, e := u.guard.Decide(ctx, a.Intent{Action: task.role, Kind: "payroll-target", EnterpriseID: u.enterprise, PayrollAssignment: u.post.Assignment})
				if e != nil {
					return nil, e
				}
				available[task.key] = decision.Allowed && slices.Contains(decision.ReadFields, task.field)
			}
			return available, nil
		})
		respond(w, 200, v, e)
	})

	for _, kind := range []string{"attendance", "absence"} {
		path := "/api/v1/worktime/assignments/{assignmentId}/" + kind
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			v, e := api.withPost(r, "worktime."+kind, "quantity", true, func(ctx context.Context, u assignmentSession) (any, error) {
				var fact *work.Publication
				var e error
				if ref := r.URL.Query().Get("revision"); ref != "" {
					original, err := api.Runtime.settlement.times.Original(ctx, u.post.Assignment, ref)
					if err != nil {
						return nil, err
					}
					if original.Month != u.month || original.Kind != kind {
						return nil, f.Fail(404, "TIME_ORIGINAL", "所选工时原件不可用")
					}
					fact = &original
				} else {
					fact, e = api.Runtime.settlement.times.Current(ctx, u.post.Assignment, u.month, kind)
				}
				return map[string]any{"record": fact, "canConfirm": u.write}, e
			})
			respond(w, 200, v, e)
		})
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var cmd work.Confirmation
			if _, e := decode(r, &cmd); e != nil {
				writeError(w, e)
				return
			}
			v, e := api.withPost(r, "worktime."+kind, "quantity", false, func(ctx context.Context, u assignmentSession) (any, error) {
				post := work.Assignment{ID: u.post.Assignment, Person: u.post.Person, Source: u.post.Source, Active: u.active}
				return api.Runtime.settlement.times.Confirm(ctx, post, u.month, kind, u.subject, u.operator, r.Header.Get("Idempotency-Key"), cmd)
			})
			respond(w, 200, v, e)
		})
	}
}
