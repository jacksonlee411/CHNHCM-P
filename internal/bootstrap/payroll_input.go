package bootstrap

import (
	"net/http"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func (a *API) payrollInputRoutes(mux *http.ServeMux) {
	const prefix = "/api/v1/payroll/inputs"
	mux.HandleFunc("GET "+prefix+"/access", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.OnceInputAccess(r.Context(), credentials(r))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("pageSize"))
		value, err := a.Runtime.Payroll.OnceInputs(r.Context(), credentials(r), p.OnceInputQuery{
			Period: q.Get("periodId"), Assignment: q.Get("assignmentId"), Calendar: q.Get("calendarId"),
			Input: q.Get("inputId"), Element: q.Get("elementId"), Page: page, Size: size,
		})
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix+"/target-query", func(w http.ResponseWriter, r *http.Request) {
		var in p.OnceInputTargetQuery
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.OnceInputTargets(r.Context(), credentials(r), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix, func(w http.ResponseWriter, r *http.Request) {
		var in p.OnceInputSubmission
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.SubmitOnceInput(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix+"/{id}/revisions", func(w http.ResponseWriter, r *http.Request) {
		var in p.OnceInputCorrection
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.CorrectOnceInput(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix+"/{id}/withdrawals", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Expected string `json:"expectedRevision"`
		}
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.WithdrawOnceInput(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in.Expected)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/{id}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.OnceInputRevision(r.Context(), credentials(r), r.PathValue("id"), r.PathValue("revision"))
		respond(w, http.StatusOK, value, err)
	})
	for _, operation := range []string{"submit", "correct", "withdraw"} {
		mux.HandleFunc("GET "+prefix+"/receipts/"+operation+"/{request}", func(w http.ResponseWriter, r *http.Request) {
			value, err := a.Runtime.Payroll.OnceInputReceipt(r.Context(), credentials(r), operation, r.PathValue("request"))
			respond(w, http.StatusOK, value, err)
		})
	}
	mux.HandleFunc("POST "+prefix+"/batches", func(w http.ResponseWriter, r *http.Request) {
		var in p.OnceInputBatch
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.SubmitOnceInputBatch(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/batch-receipts/{request}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.OnceInputBatchReceipt(r.Context(), credentials(r), r.PathValue("request"))
		respond(w, http.StatusOK, value, err)
	})
}
