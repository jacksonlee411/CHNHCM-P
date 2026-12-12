package bootstrap

import (
	"net/http"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func (a *API) payrollRuleRoutes(mux *http.ServeMux) {
	const prefix = "/api/v1/payroll/rules"
	mux.HandleFunc("GET "+prefix+"/definitions", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.CalculationDefinitionOptions(r.Context(), credentials(r), r.URL.Query().Get("businessAt"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		value, err := a.Runtime.Payroll.CalculationPrograms(r.Context(), credentials(r), q.Get("definitionId"), q.Get("businessAt"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix, func(w http.ResponseWriter, r *http.Request) {
		var in p.CalculationProgramCommand
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.SaveCalculationProgram(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/{id}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.CalculationProgramRevision(r.Context(), credentials(r), r.PathValue("id"), r.PathValue("revision"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET /api/v1/payroll/payers/eligibility-override/candidates", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("pageSize"))
		value, err := a.Runtime.Payroll.PayerCalculationChoices(r.Context(), credentials(r), p.PayerCalculationChoiceQuery{
			BusinessAt: q.Get("businessAt"), Payer: q.Get("payerId"), Search: q.Get("search"), Page: page, Size: size,
		})
		respond(w, http.StatusOK, value, err)
	})
	const option = "/api/v1/payroll/payers/{payer}/eligibility-override"
	mux.HandleFunc("GET "+option, func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.PayerCalculationOption(r.Context(), credentials(r), r.PathValue("payer"), r.URL.Query().Get("businessAt"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+option, func(w http.ResponseWriter, r *http.Request) {
		var in p.PayerCalculationCommand
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.SavePayerCalculationOption(r.Context(), credentials(r), r.PathValue("payer"), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+option+"/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.PayerCalculationRevision(r.Context(), credentials(r), r.PathValue("payer"), r.PathValue("revision"))
		respond(w, http.StatusOK, value, err)
	})
}
