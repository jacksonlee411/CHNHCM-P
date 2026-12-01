package bootstrap

import (
	"net/http"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func (a *API) payrollRoutes(mux *http.ServeMux) {
	const prefix = "/api/v1/payroll"
	const term = prefix + "/assignments/{assignmentId}"
	mux.HandleFunc("GET /api/v1/compensation/delivery-receipts/{submissionId}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.DeliveryReceipt(r.Context(), credentials(r), r.PathValue("submissionId"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/access", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.Menu(r.Context(), credentials(r), r.URL.Query().Get("assignmentId"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/workbench", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		page, size := 1, 20
		if query.Has("page") {
			page, _ = strconv.Atoi(query.Get("page"))
		}
		if query.Has("pageSize") {
			size, _ = strconv.Atoi(query.Get("pageSize"))
		}
		v, e := a.Runtime.Payroll.Desk(r.Context(), credentials(r), p.DeskQuery{Primary: query.Get("primary"), Passive: query.Get("passive") == "true", Period: query.Get("period"), Assignment: query.Get("assignment"), Ref: query.Get("ref"), Sort: query.Get("sort"), Page: page, Size: size})
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/periods", func(w http.ResponseWriter, r *http.Request) {
		var in p.CalendarCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Calendar(r.Context(), credentials(r), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+term, func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.State(r.Context(), credentials(r), r.PathValue("assignmentId"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+term+"/mapping", func(w http.ResponseWriter, r *http.Request) {
		var in p.MappingCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Map(r.Context(), credentials(r), r.PathValue("assignmentId"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+term+"/receive", func(w http.ResponseWriter, r *http.Request) {
		var in p.Receive
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Receive(r.Context(), credentials(r), r.PathValue("assignmentId"), &in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+term+"/recover", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Receive(r.Context(), credentials(r), r.PathValue("assignmentId"), nil)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+term+"/trials", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Calendar string `json:"calendarId"`
		}
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Run(r.Context(), credentials(r), r.PathValue("assignmentId"), in.Calendar, r.Header.Get("Idempotency-Key"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trials/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.ReadTrial(r.Context(), credentials(r), r.PathValue("id"), false)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/trials/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.ReadTrial(r.Context(), credentials(r), r.PathValue("id"), true)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trial-receipts/{submissionId}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.TrialReceipt(r.Context(), credentials(r), r.PathValue("submissionId"))
		respond(w, 200, v, e)
	})
}
