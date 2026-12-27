package bootstrap

import (
	"errors"
	"net/http"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func (a *API) payrollRoutes(mux *http.ServeMux) {
	a.worktimeRoutes(mux)
	a.settlementRoutes(mux)
	a.fulfillmentRoutes(mux)
	a.payrollInputRoutes(mux)
	a.payrollRuleRoutes(mux)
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
	mux.HandleFunc("GET "+prefix+"/group-runs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page := 1
		if q.Has("page") {
			page, _ = strconv.Atoi(q.Get("page"))
		}
		v, e := a.Runtime.Payroll.GroupRoster(r.Context(), credentials(r), p.GroupRunQuery{RetryPerson: q.Get("retryPerson"), Threshold: q.Get("threshold"), Archives: q.Get("archives") == "true", CheckChanges: q.Get("checkChanges") == "true", Evaluations: q.Get("evaluations") == "true", Detail: q.Get("personId"), History: q.Get("history") == "true", GroupRunScope: p.GroupRunScope{Period: q.Get("periodId"), Payer: q.Get("payerId"), Group: q.Get("groupId")}, Revision: q.Get("revision"), Page: page, Passive: q.Get("passive") == "true"})
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/group-runs", func(w http.ResponseWriter, r *http.Request) {
		var in p.GroupRunCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.ChangeRoster(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/group-runs/tasks", func(w http.ResponseWriter, r *http.Request) {
		var in p.GroupTaskCommand
		if _, e := decodeWithLimit(r, &in, 1<<20); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.ChangeTask(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/group-runs/seal", func(w http.ResponseWriter, r *http.Request) {
		var in p.GroupSealCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.SealGroup(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/group-runs/archive", func(w http.ResponseWriter, r *http.Request) {
		var in p.GroupArchiveCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.ChangeArchive(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/group-runs/comparisons", func(w http.ResponseWriter, r *http.Request) {
		var in p.ComparisonRequest
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.CompareGroup(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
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
	mux.HandleFunc("GET "+prefix+"/setup-receipts/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.SetupReceipt(r.Context(), credentials(r), r.PathValue("id"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/setup", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.Setup(r.Context(), credentials(r), r.URL.Query().Get("assignmentId"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/definitions", func(w http.ResponseWriter, r *http.Request) {
		var in p.Definition
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.SaveDefinition(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/groups", func(w http.ResponseWriter, r *http.Request) {
		var in p.GroupInput
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.SaveGroup(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/member-calendars", func(w http.ResponseWriter, r *http.Request) {
		var in p.CalendarInput
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.PublishCalendar(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+term+"/membership", func(w http.ResponseWriter, r *http.Request) {
		var in p.MembershipInput
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		// The receiver takes the result before the read-only protection is
		// released. Neither database cleanup nor a slow network write can
		// postpone that decision. Do not use the HTTP request in the worker.
		ctx, cred, id, key := r.Context(), credentials(r), r.PathValue("assignmentId"), r.Header.Get("Idempotency-Key")
		type reply struct {
			value p.Membership
			err   error
		}
		answer := make(chan reply)
		go func() {
			var err error
			handed := false
			defer func() {
				if recover() != nil || err == nil {
					err = errors.New("membership reply unavailable")
				}
				if !handed {
					answer <- reply{err: err}
				}
			}()
			err = a.Runtime.Payroll.AssignGroup(ctx, cred, id, key, in, func(v p.Membership) bool {
				select {
				case answer <- reply{value: v}:
					handed = true
					return true
				default:
					return false
				}
			})
		}()
		v := <-answer
		respond(w, 200, v.value, v.err)
	})
	mux.HandleFunc("GET "+term, func(w http.ResponseWriter, r *http.Request) {
		period := r.URL.Query().Get("period")
		v, e := a.Runtime.Payroll.State(r.Context(), credentials(r), r.PathValue("assignmentId"), period)
		if period != "" {
			respond(w, 200, v.PeriodSources, e)
			return
		}
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/mappings", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, e := a.Runtime.Payroll.MappingSetup(r.Context(), credentials(r), q.Get("componentId"), q.Get("purpose"), q["businessAt"])
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+prefix+"/mappings", func(w http.ResponseWriter, r *http.Request) {
		var in p.MappingCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Map(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trial-batches/{submissionId}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("submissionId")
		v, e := a.Runtime.Payroll.BatchReceipt(r.Context(), credentials(r), id)
		respond(w, 200, map[string]any{"submissionId": id, "trials": v}, e)
	})
	mux.HandleFunc("POST "+prefix+"/trial-batches", func(w http.ResponseWriter, r *http.Request) {
		var in p.TrialBatch
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.RunBatch(r.Context(), credentials(r), in, r.Header.Get("Idempotency-Key"))
		respond(w, 200, map[string]any{"submissionId": r.Header.Get("Idempotency-Key"), "trials": v}, e)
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
			Period string `json:"periodId"`
		}
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.Run(r.Context(), credentials(r), r.PathValue("assignmentId"), in.Period, r.Header.Get("Idempotency-Key"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trials/{id}", func(w http.ResponseWriter, r *http.Request) {
		lookup := p.OriginalTrial
		if r.URL.Query().Get("actions") == "true" {
			lookup = p.TrialWithActions
			if r.URL.Query().Get("passive") == "true" {
				lookup = p.RefreshTrialActions
			}
		}
		v, e := a.Runtime.Payroll.ReadTrial(r.Context(), credentials(r), r.PathValue("id"), lookup)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trials/{id}/replay", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.ReplayTrial(r.Context(), credentials(r), r.PathValue("id"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trials/{id}/comparison", func(w http.ResponseWriter, r *http.Request) {
		v, original, err := a.Runtime.Payroll.CompareTrials(r.Context(), credentials(r), r.PathValue("id"), r.URL.Query().Get("previousTrialId"))
		if original != nil {
			respond(w, http.StatusOK, original, err)
			return
		}
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("POST "+prefix+"/trials/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Payroll.ReadTrial(r.Context(), credentials(r), r.PathValue("id"), p.CancelTrial)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+prefix+"/trial-receipts/{submissionId}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Payroll.TrialReceipt(r.Context(), credentials(r), r.PathValue("submissionId"))
		respond(w, 200, v, e)
	})
}
