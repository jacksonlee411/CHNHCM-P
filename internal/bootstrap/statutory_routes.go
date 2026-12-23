package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type statutorySession struct {
	g      a.Guard
	tax    *taxdb.Operator
	social interface {
		c.SourceService[a.Guard]
		c.OperatorService[a.Guard]
	}
	q   url.Values
	key string
}

func regularQuery(r *http.Request, parameters string) (url.Values, error) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, badLocation()
	}
	names := strings.Fields(parameters)
	for k, v := range values {
		if !slices.Contains(names, k) || len(v) != 1 || v[0] == "" {
			return nil, badLocation()
		}
		switch k {
		case "businessAt":
			if !f.ValidDate(v[0]) {
				return nil, badLocation()
			}
		case "month":
			if !f.ValidDate(v[0] + "-01") {
				return nil, badLocation()
			}
		case "page", "throughSequence":
			n, e := strconv.ParseInt(v[0], 10, 64)
			if e != nil || n < 1 || strconv.FormatInt(n, 10) != v[0] || k == "page" && n > 1000000 {
				return nil, badLocation()
			}
		case "history", "includePayrollCollections", "passive":
			if v[0] != "true" && v[0] != "false" {
				return nil, badLocation()
			}
		default:
			if (strings.HasSuffix(k, "Id") || strings.HasSuffix(k, "Revision") || k == "revision") && !f.ValidID(v[0]) {
				return nil, badLocation()
			}
		}
	}
	return values, nil
}
func queryPage(q url.Values) int {
	if !q.Has("page") {
		return 1
	}
	v, _ := strconv.Atoi(q.Get("page"))
	return v
}

type statutoryAction func(context.Context, statutorySession, *http.Request) (any, error)

// Both HTTP and the passive catalogue probe use the same guard and
// instance-bound services. The caller selects how to finish the session.
func (rt *Runtime) withStatutory(parent context.Context, cred f.Credentials, domain string, r *http.Request, q url.Values, fn func(context.Context, statutorySession) error) error {
	if domain != "tax" && domain != "contribution" && domain != "taxLinks" {
		return badLocation()
	}
	return pgx.BeginFunc(parent, rt.Pool, func(tx pgx.Tx) error {
		reg := rt.regular
		actions := []string{"contribution.setup.read", "contribution.setup", "contribution.read", "contribution.enroll", "contribution.determine", "contribution.reassess"}
		if domain == "tax" || domain == "taxLinks" {
			actions = []string{"tax.setup.read", "tax.setup", "tax.read", "tax.identity", "tax.opening", "tax.correct", "tax.evaluate", "tax.recognize"}
		}
		var g a.Guard
		var e error
		if domain == "taxLinks" {
			g, e = reg.payroll.Guard(parent, tx, cred)
		} else {
			g, e = reg.guard(parent, tx, cred, actions)
		}
		if e != nil {
			return e
		}
		ctx := dbtx.With(g.Bind(parent), tx)
		u := statutorySession{g: g, q: q}
		if r != nil && r.Method == http.MethodPost {
			u.key, e = regularRequestKey(r)
			if e != nil {
				return e
			}
		}
		if domain == "tax" || domain == "taxLinks" {
			u.tax, e = reg.taxOperator(ctx, g)
			if e != nil {
				return e
			}
		} else {
			u.social = reg.contributions.WithGuard(g)
		}

		if e = fn(ctx, u); e != nil {
			if cause := g.UseError(); cause != nil {
				return cause
			}
			// A business refusal after waiting on a source is also a use
			// of the protected scope. Do not disclose it after expiry.
			var fault *f.Fault
			if errors.As(e, &fault) && fault.Status >= 400 && fault.Status < 500 {
				if cause := g.ValidateUse(); cause != nil {
					return cause
				}
			}
			return e
		}
		// q was validated against the route's allowlist. Only exact
		// original readers opt into passive mode. Never skip the guard.
		if r == nil || (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			(r.PathValue("requestId") != "" || q.Get("passive") == "true") {
			return g.ValidateUse()
		}
		return g.RecordSessionActivity(ctx)
	})
}

func (u statutorySession) workspace(ctx context.Context) (any, error) {
	if u.tax != nil {
		return u.tax.Workspace(ctx)
	}
	return u.social.Workspace(ctx, u.g)
}

// The menu and workspace share the same passive transaction. Do not
// return the projection if the final guard check or commit failed.
func (rt *Runtime) workspaceCapabilities(ctx context.Context, cred f.Credentials, domain string) (any, error) {
	if domain != "tax" && domain != "contribution" {
		return nil, badLocation()
	}
	var caps any
	err := rt.withStatutory(ctx, cred, domain, nil, nil, func(ctx context.Context, u statutorySession) error {
		var e error
		caps, e = u.workspace(ctx)
		return e
	})
	if err != nil {
		return nil, err
	}
	return caps, nil
}

// Only navigation predicates, never target grants or command permissions.
func (rt *Runtime) statutoryWorkspace(ctx context.Context, cred f.Credentials, domain string) (map[string]bool, error) {
	caps, err := rt.workspaceCapabilities(ctx, cred, domain)
	if err != nil {
		return nil, err
	}
	switch v := caps.(type) {
	case map[string]t.Capability:
		return map[string]bool{"tax.read": v["tax.read"].Allowed, "tax.setup.read": v["tax.setup.read"].Allowed}, nil
	case map[string]c.Capability:
		return map[string]bool{"contribution.read": v["contribution.read"].Allowed, "contribution.setup.read": v["contribution.setup.read"].Allowed}, nil
	default:
		return nil, badLocation()
	}
}

func (api *API) statutoryHandler(domain, params string, fn statutoryAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, err := regularQuery(r, params)
		if err != nil {
			writeError(w, err)
			return
		}
		var out any
		err = api.Runtime.withStatutory(r.Context(), credentials(r), domain, r, q, func(ctx context.Context, u statutorySession) error {
			var e error
			out, e = fn(ctx, u, r)
			return e
		})
		respond(w, 200, out, err)
	}
}

func (api *API) statutorySourceRoutes(mux *http.ServeMux) {
	for _, domain := range []string{"tax", "contribution"} {
		root := "/api/v1/" + domain + "/"
		route := func(method, path, params string, fn statutoryAction) {
			mux.HandleFunc(method+" "+root+path, api.statutoryHandler(domain, params, fn))
		}
		mux.HandleFunc("GET "+root+"workspace", func(w http.ResponseWriter, r *http.Request) {
			if _, e := regularQuery(r, ""); e != nil {
				writeError(w, e)
				return
			}
			caps, e := api.Runtime.workspaceCapabilities(r.Context(), credentials(r), domain)
			respond(w, http.StatusOK, map[string]any{"capabilities": caps}, e)
		})
		route("GET", "command-receipts/{requestId}", "", func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
			key := r.PathValue("requestId")
			if domain == "tax" {
				return u.tax.Receipt(ctx, key)
			}
			return u.social.CommandReceipt(ctx, u.g, key)
		})
		sources := map[string]string{"policies": "policy", "accounts": "account", "enrollments": "enrollment", "proofs": "proof"}
		if domain == "tax" {
			sources = map[string]string{"policies": "policy", "registrations": "registration", "identities": "identity", "deductions": "deduction", "opening-balances": "opening"}
		}
		sources["choices"] = "choices"
		for path, kind := range sources {
			params := "businessAt accountId personId assignmentId q page"
			if kind == "choices" {
				params += " purpose"
			} else {
				params += " history"
			}
			route("GET", path, params, func(ctx context.Context, u statutorySession, _ *http.Request) (any, error) {
				q := u.q
				if !q.Has("businessAt") || kind == "choices" && !q.Has("purpose") {
					return nil, badLocation()
				}
				b := c.Browse{Purpose: q.Get("purpose"), BusinessAt: q.Get("businessAt"), Person: q.Get("personId"), Assignment: q.Get("assignmentId"), Account: q.Get("accountId"), Search: q.Get("q"), Page: queryPage(q), History: q.Get("history") == "true"}
				if domain == "tax" {
					v := t.Browse{Purpose: b.Purpose, BusinessAt: b.BusinessAt, Person: b.Person, Assignment: b.Assignment, Account: b.Account, Search: b.Search, Page: b.Page, History: b.History}
					if kind == "choices" {
						return u.tax.Choices(ctx, v)
					}
					return u.tax.Sources(ctx, kind, v)
				}
				if kind == "choices" {
					return u.social.Choices(ctx, u.g, b)
				}
				return u.social.Sources(ctx, u.g, kind, b)
			})
			if kind == "choices" {
				continue
			}
			route("GET", path+"/{id}", "revision passive", func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
				rev, id := u.q.Get("revision"), r.PathValue("id")
				if !f.ValidID(rev) || !f.ValidID(id) {
					return nil, badLocation()
				}
				if domain == "tax" {
					return u.tax.OriginalSource(ctx, kind, id, rev)
				}
				return u.social.Source(ctx, u.g, kind, id, rev)
			})
			route("POST", path, "", func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
				if domain == "tax" {
					cmd, err := decodeTaxSource(r, kind)
					if err != nil {
						return nil, err
					}
					return u.tax.Change(ctx, kind, u.key, cmd)
				}
				cmd, err := decodeContributionSource(r, kind)
				if err != nil {
					return nil, err
				}
				return u.social.Maintain(ctx, u.g, kind, cmd)
			})
		}
	}
	for _, detail := range []bool{false, true} {
		path := "GET /api/v1/contribution/accounts/{accountId}/obligations"
		params := "month personId"
		if detail {
			path += "/{id}"
			params += " revision includePayrollCollections"
		}
		mux.HandleFunc(path, api.statutoryHandler("contribution", params, func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
			if !u.q.Has("personId") || !u.q.Has("month") || detail && !u.q.Has("revision") {
				return nil, badLocation()
			}
			return u.social.Assessment(ctx, u.g, c.AssessmentQuery{Person: u.q.Get("personId"), Month: u.q.Get("month"), Account: r.PathValue("accountId"), ID: r.PathValue("id"), Revision: u.q.Get("revision"), IncludePayrollCollections: detail && u.q.Get("includePayrollCollections") == "true"})
		}))
	}
}

func (api *API) statutoryLedgerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tax/ledgers/{id}", api.statutoryHandler("tax", "throughSequence", func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
		if !f.ValidID(r.PathValue("id")) {
			return nil, badLocation()
		}
		v, _ := strconv.ParseInt(u.q.Get("throughSequence"), 10, 64)
		return u.tax.ReadLedger(ctx, r.PathValue("id"), v)
	}))
	for _, target := range []string{"commitments", "recognitions"} {
		params := ""
		if target == "recognitions" {
			params = "passive"
		}
		mux.HandleFunc("GET /api/v1/tax/"+target+"/{id}", api.statutoryHandler("taxLinks", params, func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
			return u.tax.CommitmentAt(ctx, r.PathValue("id"), target == "recognitions", func(ctx context.Context, result string) (bool, error) {
				return api.Runtime.regular.payroll.PaymentLink(ctx, u.g, result)
			})
		}))
	}
	mux.HandleFunc("POST /api/v1/tax/commitments/{id}/recognitions", api.statutoryHandler("tax", "", func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
		var in t.RecognitionRequest
		if _, e := decode(r, &in); e != nil {
			return nil, e
		}
		return u.tax.Recognize(ctx, r.PathValue("id"), u.key, in)
	}))
	for _, kind := range []string{"tax", "contribution"} {
		path := "/api/v1/" + kind + "/assignments/{assignmentId}/assessment"
		mux.HandleFunc("GET "+path, api.assessmentHandler(kind))
		mux.HandleFunc("POST "+path, api.statutoryHandler(kind, "month", func(ctx context.Context, u statutorySession, r *http.Request) (any, error) {
			assignment, month := r.PathValue("assignmentId"), u.q.Get("month")
			if !f.ValidID(assignment) || month == "" {
				return nil, badLocation()
			}
			if kind == "tax" {
				if err := u.tax.RequireAssessmentEntry(ctx); err != nil {
					return nil, err
				}
				var in t.EvaluateRequest
				if _, e := decode(r, &in); e != nil {
					return nil, e
				}
				if !f.ValidID(in.Proposal) || !f.ValidID(in.Revision) || !f.ValidID(in.Ledger) || !f.ValidID(in.OpeningRevision) || in.ExpectedVersion < 1 {
					return nil, badLocation()
				}
				return u.tax.EvaluateMonth(ctx, assignment, month, u.key, in)
			}
			var in c.DetermineRequest
			if _, e := decode(r, &in); e != nil {
				return nil, e
			}
			if in.Month != month || in.Assignment != assignment {
				return nil, badLocation()
			}
			in.RequestID = u.key
			return u.social.Determine(ctx, u.g, in)
		}))
	}
}

func statutoryMissing() error {
	return f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
}
