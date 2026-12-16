package bootstrap

import (
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"net/http"
	"time"
)

func (api *API) authorityRefs(ctx context.Context, r *http.Request, u assignmentSession, entity, role string) ([]string, error) {
	month, _ := time.Parse("2006-01", u.month)
	from := max(u.post.From, month.Format(time.DateOnly))
	until := month.AddDate(0, 1, 0).Format(time.DateOnly)
	if u.post.Until != "" {
		until = min(until, u.post.Until)
	}
	rows, e := api.Runtime.LegalPurposes.CheckPurpose(ctx, credentials(r), entity, org.PurposeCheck{Role: role, Period: f.Period{From: from, Until: until}, BU: u.post.BU, Location: u.post.Location})
	if e != nil {
		return nil, e
	}
	var ids []string
	for _, v := range rows {
		ids = append(ids, v.PurposeVersion, v.Declaration)
	}
	return ids, nil
}
func (api *API) settlementRoutes(mux *http.ServeMux) {
	const path = "/api/v1/payroll/assignments/{assignmentId}/settlement"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		v, e := api.Runtime.Payroll.SettlementView(r.Context(), credentials(r), r.PathValue("assignmentId"), r.URL.Query().Get("periodId"))
		respond(w, 200, v, e)
	})
	for _, action := range []string{"prepare", "confirm", "cancel"} {
		mux.HandleFunc("POST "+path+"/"+action, func(w http.ResponseWriter, r *http.Request) {
			var in p.SettlementCommand
			if _, e := decode(r, &in); e != nil {
				writeError(w, e)
				return
			}
			v, e := api.Runtime.Payroll.SettlementAction(r.Context(), credentials(r), r.PathValue("assignmentId"), action, r.Header.Get("Idempotency-Key"), in)
			respond(w, 200, v, e)
		})
	}
	mux.HandleFunc("POST /api/v1/payroll/results/{resultId}/publish", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := api.Runtime.Payroll.PublishPayslip(r.Context(), credentials(r), r.PathValue("resultId"), r.Header.Get("Idempotency-Key"))
		respond(w, 200, v, e)
	})
	for _, kind := range []string{"tax", "contribution"} {
		path := "/api/v1/" + kind + "/assignments/{assignmentId}/assessment"
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			ref := r.URL.Query().Get("revision")
			v, e := api.withPost(r, kind+".assess", "amount", ref != "", func(ctx context.Context, u assignmentSession) (any, error) {
				return api.legacyAssessment(ctx, u, kind, ref)
			})
			respond(w, 200, v, e)
		})
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			v, e := api.withPost(r, kind+".assess", "amount", false, func(ctx context.Context, u assignmentSession) (any, error) {
				key := r.Header.Get("Idempotency-Key")
				if kind == "tax" {
					var in tax.Confirmation
					if _, e := decode(r, &in); e != nil {
						return nil, e
					}
					refs, e := api.authorityRefs(ctx, r, u, in.Authority, "withholding")
					if e != nil {
						return nil, e
					}
					return api.Runtime.settlement.tax.Confirm(ctx, u.post.Person, u.post.Assignment, u.month, u.subject, u.operator, key, refs, in)
				}
				var in c.Confirmation
				if _, e := decode(r, &in); e != nil {
					return nil, e
				}
				refs, e := api.authorityRefs(ctx, r, u, in.Authority, "contribution")
				if e != nil {
					return nil, e
				}
				return api.Runtime.settlement.contribution.Confirm(ctx, u.post.Person, u.post.Assignment, u.month, u.subject, u.operator, key, refs, in)
			})
			respond(w, 200, v, e)
		})
	}
}

func (api *API) legacyAssessment(ctx context.Context, u assignmentSession, kind, ref string) (any, error) {
	invalid := func() (any, error) {
		return nil, assessmentLookupFailure{errors.New("inconsistent statutory original")}
	}
	if !f.ValidID(u.assignment) || u.post.Assignment != u.assignment || !f.ValidID(u.post.Person) {
		return invalid()
	}
	if kind == "tax" && ref == "" {
		found, e := api.Runtime.regular.taxes.HasRegular(ctx, u.post.Person, u.month)
		if e != nil {
			return nil, assessmentLookupError(e, false)
		}
		if found {
			return nil, statutoryMissing()
		}
	}
	if kind == "contribution" {
		regular, e := api.Runtime.regular.contributions.IsRegular(ctx, u.post.Person, u.month, ref)
		if e != nil {
			return nil, assessmentLookupError(e, false)
		}
		if regular {
			return nil, statutoryMissing()
		}
	}
	var fact any
	var e error
	if ref != "" {
		if kind == "tax" {
			fact, e = api.Runtime.settlement.tax.Original(ctx, u.post.Person, u.month, ref)
		} else {
			fact, e = api.Runtime.settlement.contribution.Original(ctx, u.post.Person, u.month, ref)
		}
	} else if kind == "tax" {
		fact, e = api.Runtime.settlement.tax.Current(ctx, u.post.Person, u.month)
	} else {
		fact, e = api.Runtime.settlement.contribution.Current(ctx, u.post.Person, u.month)
	}
	if e != nil {
		return nil, legacyOriginalError(e)
	}
	var person, month, bearer, revision string
	var empty bool
	switch v := fact.(type) {
	case *tax.Assessment:
		empty = v == nil
		if !empty {
			person, month, bearer, revision = v.Person, v.Month, v.Assignment, v.Revision
		}
	case *c.Obligation:
		empty = v == nil
		if !empty {
			person, month, bearer, revision = v.Person, v.Month, v.Assignment, v.Revision
		}
	default:
		return invalid()
	}
	if empty {
		if ref != "" {
			return invalid()
		}
		return map[string]any{"record": nil}, nil
	}
	if ref != "" && bearer != u.assignment {
		return nil, statutoryMissing()
	}
	if person != u.post.Person || month != u.month || !f.ValidID(bearer) || !f.ValidID(revision) || ref != "" && ref != revision {
		return invalid()
	}
	if bearer != u.assignment {
		// Historical identity is independent of activity on the month's first day.
		actual, err := api.Runtime.settlement.posts.PayAssignment(ctx, u.enterprise, u.subject, bearer, u.month+"-01", u.today, false)
		if err != nil {
			return nil, assessmentLookupError(err, true)
		}
		if actual.Assignment != bearer || actual.Person != person {
			return invalid()
		}
	}
	return map[string]any{"record": fact}, nil
}
