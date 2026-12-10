package bootstrap

import (
	"net/http"
	"net/url"

	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
)

func (a *API) hrServiceRoutes(mux *http.ServeMux) {
	hires := a.Runtime.Hires
	read := func(path string, keys []string, load func(*http.Request, string, url.Values) (any, error)) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			q, e := queryValues(r, keys...)
			if e != nil {
				writeError(w, e)
				return
			}
			value, e := load(r, r.PathValue("id"), q)
			respond(w, 200, value, e)
		})
	}
	read("/api/v1/persons/{id}/contract-relationships", nil, func(r *http.Request, id string, _ url.Values) (any, error) {
		return hires.ContractRelationships(r.Context(), credentials(r), id)
	})
	read("/api/v1/employments/{id}/contracts", []string{"businessAt"}, func(r *http.Request, id string, q url.Values) (any, error) {
		return hires.RelationshipContracts(r.Context(), credentials(r), id, q.Get("businessAt"))
	})
	mux.HandleFunc("POST /api/v1/employments/{id}/contracts", ruleBody(func(r *http.Request, in h.ContractCommand) (any, error) {
		return hires.RecordRelationshipContract(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
	}))
	read("/api/v1/employment-contracts/{id}", nil, func(r *http.Request, id string, _ url.Values) (any, error) {
		return hires.OriginalContract(r.Context(), credentials(r), id)
	})
	read("/api/v1/employments/{id}/hr-service", []string{"assignmentId", "businessAt"}, func(r *http.Request, id string, q url.Values) (any, error) {
		return hires.ViewHRService(r.Context(), credentials(r), id, q.Get("assignmentId"), q.Get("businessAt"))
	})
	mux.HandleFunc("POST /api/v1/employments/{id}/hr-service", ruleBody(func(r *http.Request, in h.HRServiceCommand) (any, error) {
		return hires.ChangeHRService(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
	}))
	mux.HandleFunc("POST /api/v1/employments/{id}/hr-service/choices", ruleBody(func(r *http.Request, in h.HRServiceSearch) (any, error) {
		return hires.HRServiceChoices(r.Context(), credentials(r), r.PathValue("id"), in)
	}))
	read("/api/v1/employments/{id}/hr-service/history", []string{"assignmentId"}, func(r *http.Request, id string, q url.Values) (any, error) {
		return hires.HRServiceHistory(r.Context(), credentials(r), id, q.Get("assignmentId"))
	})
	mux.HandleFunc("POST /api/v1/hr-service/submissions/{sub}/resolve", func(w http.ResponseWriter, r *http.Request) {
		if _, e := queryValues(r); e != nil {
			writeError(w, e)
			return
		}
		result, e := hires.ResolveHRService(r.Context(), credentials(r), r.PathValue("sub"))
		respond(w, 200, result, e)
	})
}
