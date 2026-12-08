package bootstrap

import (
	"bytes"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"encoding/json"
	"net/http"
)

func (a *API) compensationAwardRoutes(mux *http.ServeMux) {
	const allowance = "/api/v1/compensation/assignments/{assignmentId}/allowances"
	mux.HandleFunc("GET "+allowance, func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.Allowances(r.Context(), credentials(r), r.PathValue("assignmentId"), q.Get("businessAt"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+allowance, func(w http.ResponseWriter, r *http.Request) {
		var in c.AllowanceCommand
		if e := decodeAward(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.SaveAllowance(r.Context(), credentials(r), r.PathValue("assignmentId"), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET /api/v1/compensation/allowances/{allowanceId}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.AllowanceOriginal(r.Context(), credentials(r), r.PathValue("allowanceId"), r.PathValue("revision"))
		respond(w, 200, v, e)
	})
	const base = "/api/v1/compensation/assignments/{assignmentId}/base-pay"
	mux.HandleFunc("GET "+base+"/access", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt")
		if e != nil {
			writeError(w, e)
			return
		}
		ok, e := a.Runtime.Compensation.PayAccess(r.Context(), credentials(r), r.PathValue("assignmentId"), q.Get("businessAt"))
		respond(w, 200, map[string]bool{"available": ok}, e)
	})
	handleAward := func(pattern, format string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Base-Pay-Format") != format {
				writeError(w, foundation.Fail(400, "M09_AWARD_FORMAT", "薪酬页面已更新，请刷新后继续。"))
				return
			}
			w.Header().Set("X-Base-Pay-Format", format)
			handler(w, r)
		})
	}
	handleAward("GET "+base, "4", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "selectedAwardId")
		if e != nil {
			writeError(w, e)
			return
		}
		if q.Has("selectedAwardId") && q.Get("selectedAwardId") == "" {
			writeError(w, foundation.Fail(400, "M09_INVALID_INPUT", "请选择有效的工资核定"))
			return
		}
		v, e := a.Runtime.Compensation.AwardTimeline(r.Context(), credentials(r), r.PathValue("assignmentId"), q.Get("selectedAwardId"))
		respond(w, 200, v, e)
	})
	handleAward("GET "+base+"/selection", "4", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "legacyDay")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.AwardSelection(r.Context(), credentials(r), r.PathValue("assignmentId"), q.Get("legacyDay"))
		respond(w, 200, v, e)
	})
	handleAward("GET "+base+"/context", "4", func(w http.ResponseWriter, r *http.Request) {
		q, e := queryValues(r, "businessAt", "action", "candidatePage", "planId", "comparisonMonths", "selectedAwardId", "expectedRevision")
		if e != nil {
			writeError(w, e)
			return
		}
		if months := q.Get("comparisonMonths"); months != "" && months != "12" {
			writeError(w, foundation.Fail(400, "M09_INVALID_INPUT", "折算参考支持十二个等额月"))
			return
		}
		page, e := number(q.Get("candidatePage"), 1)
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.BasePay(r.Context(), credentials(r), r.PathValue("assignmentId"), c.PayQuery{Action: q.Get("action"), Award: q.Get("selectedAwardId"), Revision: q.Get("expectedRevision"), Day: q.Get("businessAt"), Page: page, Plan: q.Get("planId"), CompareTwelveMonths: q.Get("comparisonMonths") == "12"})
		respond(w, 200, v, e)
	})
	handleAward("POST "+base+"/offer-comparison", "4", func(w http.ResponseWriter, r *http.Request) {
		var in c.ConfirmAward
		if e := decodeAward(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.PreviewAwardOffer(r.Context(), credentials(r), r.PathValue("assignmentId"), in)
		respond(w, 200, v, e)
	})
	handleAward("POST "+base, "4", func(w http.ResponseWriter, r *http.Request) {
		var in c.ConfirmAward
		if e := decodeAward(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.ConfirmAward(r.Context(), credentials(r), r.PathValue("assignmentId"), r.Header.Get("Idempotency-Key"), r.Header.Get("X-Award-Confirmation"), in)
		respond(w, 200, v, e)
	})
	handleAward("GET /api/v1/compensation/awards/{awardId}/revisions/{revision}", "2", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.AwardOriginal(r.Context(), credentials(r), r.PathValue("awardId"), r.PathValue("revision"))
		respond(w, 200, v, e)
	})
	handleAward("GET /api/v1/compensation/award-receipts/{submissionId}", "2", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.AwardReceipt(r.Context(), credentials(r), r.PathValue("submissionId"))
		respond(w, 200, v, e)
	})
	handleAward("POST /api/v1/compensation/award-receipts/{submissionId}/resolve", "2", func(w http.ResponseWriter, r *http.Request) {
		var input c.RecoveryInput
		if e := decodeAward(r, &input); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.ResolveAward(r.Context(), credentials(r), r.PathValue("submissionId"), input)
		respond(w, 200, v, e)
	})
}

func decodeAward(r *http.Request, out any) error {
	raw, e := decode(r, out)
	if e != nil {
		return e
	}
	var values map[string]json.RawMessage
	if e = json.Unmarshal(raw, &values); e != nil {
		return e
	}
	if command, ok := values["command"]; ok {
		if bytes.Equal(command, []byte("null")) {
			return foundation.Fail(400, "M09_INVALID_INPUT", "原申请格式无效")
		}
		values = nil
		if e = json.Unmarshal(command, &values); e != nil {
			return e
		}
	}
	for key, value := range values {
		if bytes.Equal(value, []byte("null")) {
			return &foundation.Fault{Status: 400, Code: "M09_INVALID_INPUT", Field: key, Message: "已提交的字段须填写有效值"}
		}
	}
	return nil
}
