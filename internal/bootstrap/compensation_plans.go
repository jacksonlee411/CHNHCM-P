package bootstrap

import (
	"net/http"
	"reflect"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
)

var planChangesType = reflect.TypeFor[c.PlanChanges]()

// Validate nested protocol names and types before keeping their raw bytes so
// omitted protected fields and explicitly cleared values remain distinguishable.
type planChangesWire struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Scope       *struct {
		Mode    string   `json:"mode,omitempty"`
		Groups  []string `json:"groups,omitempty"`
		Choices []struct {
			Group     string `json:"group,omitempty"`
			Dimension string `json:"dimension"`
			ID        string `json:"id"`
			Exclude   bool   `json:"exclude,omitempty"`
		} `json:"choices,omitempty"`
	} `json:"scope,omitempty"`
	Components []struct {
		ID          string        `json:"id,omitempty"`
		Code        string        `json:"code,omitempty"`
		Name        string        `json:"name,omitempty"`
		Nature      string        `json:"nature,omitempty"`
		Entitlement string        `json:"entitlement,omitempty"`
		Basis       *c.BasisGroup `json:"basis,omitempty"`
		Currency    string        `json:"currency,omitempty"`
		Frequency   string        `json:"frequency,omitempty"`
		Unit        string        `json:"unit,omitempty"`
		Precision   int           `json:"precision,omitempty"`
		Method      string        `json:"method,omitempty"`
		Amount      *string       `json:"amount,omitempty"`
		BaseID      *string       `json:"baseId,omitempty"`
		Percent     *string       `json:"percent,omitempty"`
		Rounding    *string       `json:"rounding,omitempty"`
		Rates       []struct {
			GradeID string `json:"gradeId"`
			RateID  string `json:"rateId"`
		} `json:"rates,omitempty"`
	} `json:"components,omitempty"`
}

func (a *API) compensationPlanRoutes(mux *http.ServeMux) {
	const base = "/api/v1/compensation/plans"
	mux.HandleFunc("GET "+base+"/create-context", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.PlanContext(r.Context(), credentials(r))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET /api/v1/compensation/plan-recommendations", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.Recommendations(r.Context(), credentials(r), q.Get("businessAt"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST /api/v1/compensation/plan-recommendations", func(w http.ResponseWriter, r *http.Request) {
		var in c.RecommendationInput
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.SaveRecommendation(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "q", "status", "page", "pageSize")
		if e != nil {
			writeError(w, e)
			return
		}
		page, e := number(q.Get("page"), 1)
		if e != nil {
			writeError(w, e)
			return
		}
		size, e := number(q.Get("pageSize"), 20)
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.ListPlans(r.Context(), credentials(r), c.RateQuery{Q: q.Get("q"), Status: q.Get("status"), Page: page, Size: size})
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/service-choices", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt", "dimension", "q", "page")
		if e != nil {
			writeError(w, e)
			return
		}
		page, e := number(q.Get("page"), 1)
		if e != nil {
			writeError(w, e)
			return
		}
		items, more, e := a.Runtime.Compensation.PlanServiceChoices(r.Context(), credentials(r), q.Get("businessAt"), q.Get("dimension"), q.Get("q"), page)
		respond(w, 200, map[string]any{"items": items, "hasMore": more}, e)
	})
	mux.HandleFunc("GET "+base+"/rate-candidates", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt", "q", "currency", "frequency", "limit")
		if e != nil {
			writeError(w, e)
			return
		}
		limit, e := number(q.Get("limit"), 50)
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.RateCandidates(r.Context(), credentials(r), q.Get("businessAt"), q.Get("q"), q.Get("currency"), q.Get("frequency"), limit)
		respond(w, 200, map[string]any{"items": v}, e)
	})
	mux.HandleFunc("GET "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "recordId")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.ReadPlan(r.Context(), credentials(r), r.PathValue("id"), q.Get("recordId"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/{id}/navigation", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "direction", "q", "status")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.NavigatePlan(r.Context(), credentials(r), r.PathValue("id"), q.Get("direction"), c.RateQuery{Q: q.Get("q"), Status: q.Get("status")})
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/{id}/on-date", func(w http.ResponseWriter, r *http.Request) {
		q, err := queryValues(r, "businessAt")
		if err != nil {
			writeError(w, err)
			return
		}
		v, err := a.Runtime.Compensation.PlanOnDate(r.Context(), credentials(r), r.PathValue("id"), q.Get("businessAt"))
		respond(w, 200, v, err)
	})
	mux.HandleFunc("GET "+base+"/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "sourceVersion")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.PlanHistory(r.Context(), credentials(r), r.PathValue("id"), q.Get("sourceVersion"))
		respond(w, 200, map[string]any{"items": v}, e)
	})
	mux.HandleFunc("GET "+base+"/{id}/applicability", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt", "legalEntityId", "jobFamilyId", "gradeId", "hrServiceAreaId", "hrServiceSubareaId")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.PlanApplicable(r.Context(), credentials(r), r.PathValue("id"), q.Get("businessAt"), map[string]string{"legalEntity": q.Get("legalEntityId"), "jobFamily": q.Get("jobFamilyId"), "grade": q.Get("gradeId"), "hrServiceArea": q.Get("hrServiceAreaId"), "hrServiceSubarea": q.Get("hrServiceSubareaId")})
		respond(w, 200, v, e)
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var input c.WritePlan
		if _, e := decode(r, &input); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.SavePlan(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), input)
		respond(w, 200, v, e)
	}
	mux.HandleFunc("POST "+base, save)
	mux.HandleFunc("POST "+base+"/{id}", save)
	mux.HandleFunc("GET /api/v1/compensation/plan-receipts/{submissionId}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.PlanReceipt(r.Context(), credentials(r), r.PathValue("submissionId"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST /api/v1/compensation/plan-receipts/{submissionId}/resolve", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.ResolvePlan(r.Context(), credentials(r), r.PathValue("submissionId"))
		respond(w, 200, v, e)
	})
}
