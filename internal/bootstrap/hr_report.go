package bootstrap

import (
	"net/http"

	report "chnhcm.local/chnhcm/internal/contexts/analytics/public"
)

func (a *API) hrReportRoutes(mux *http.ServeMux) {
	s := a.Runtime.HRReports
	const base = "/api/v1/reports/hr-service"
	mux.HandleFunc("GET "+base+"/context", func(w http.ResponseWriter, req *http.Request) {
		q, err := queryValues(req, "reportDay")
		if err != nil {
			writeError(w, err)
			return
		}
		v, err := s.Entry(req.Context(), credentials(req), q.Get("reportDay"))
		respond(w, 200, v, err)
	})
	mux.HandleFunc("POST "+base+"/query", ruleBody(func(req *http.Request, in report.Filter) (any, error) {
		return s.Query(req.Context(), credentials(req), in, false)
	}))
	mux.HandleFunc("POST "+base+"/members", ruleBody(func(req *http.Request, in report.Filter) (any, error) {
		v, err := s.Query(req.Context(), credentials(req), in, true)
		list := memberList(v.Rows, v.Filter.ReportDay)
		list.FilterCovered = v.FilterCovered
		return list, err
	}))
	mux.HandleFunc("POST "+base+"/snapshots", ruleBody(func(req *http.Request, in report.Filter) (any, error) {
		return s.Publish(req.Context(), credentials(req), req.Header.Get("Idempotency-Key"), in)
	}))
	mux.HandleFunc("POST "+base+"/requests/{requestId}/confirm", ruleBody(func(req *http.Request, in report.ConfirmInput) (any, error) {
		return s.Confirm(req.Context(), credentials(req), req.PathValue("requestId"), in)
	}))
	get := func(path string, read func(*http.Request) (any, error)) {
		mux.HandleFunc("GET "+base+path, func(w http.ResponseWriter, req *http.Request) {
			if _, err := queryValues(req); err != nil {
				writeError(w, err)
				return
			}
			v, err := read(req)
			respond(w, 200, v, err)
		})
	}
	get("/requests/{requestId}", func(req *http.Request) (any, error) {
		return s.Resolve(req.Context(), credentials(req), req.PathValue("requestId"))
	})
	get("/export-requests/{requestId}", func(req *http.Request) (any, error) {
		return s.ResolveExport(req.Context(), credentials(req), req.PathValue("requestId"))
	})
	get("/snapshots/{id}", func(req *http.Request) (any, error) {
		return s.Original(req.Context(), credentials(req), req.PathValue("id"), false, "")
	})
	get("/snapshots/{id}/members", func(req *http.Request) (any, error) {
		v, err := s.Original(req.Context(), credentials(req), req.PathValue("id"), true, "")
		return memberList(v.Rows, v.Filter.ReportDay), err
	})
	get("/snapshots/{id}/members/{assignmentId}", func(req *http.Request) (any, error) {
		v, err := s.Original(req.Context(), credentials(req), req.PathValue("id"), true, req.PathValue("assignmentId"))
		if err != nil {
			return nil, err
		}
		return v.Rows[0], nil
	})
	mux.HandleFunc("POST "+base+"/snapshots/{id}/exports", ruleBody(func(req *http.Request, in report.ExportInput) (any, error) {
		return s.Export(req.Context(), credentials(req), req.PathValue("id"), req.Header.Get("Idempotency-Key"), in)
	}))
	mux.HandleFunc("GET "+base+"/exports/{id}/file", func(w http.ResponseWriter, req *http.Request) {
		if _, err := queryValues(req); err != nil {
			writeError(w, err)
			return
		}
		b, err := s.Download(req.Context(), credentials(req), req.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="hr-service-report.csv"`)
		_, _ = w.Write(b)
	})
}

type reportMemberList struct {
	ReportDay     string          `json:"reportDay"`
	Rows          []report.Member `json:"rows"`
	FilterCovered bool            `json:"filterCovered,omitempty"`
}

func memberList(rows []report.Member, day string) reportMemberList {
	if rows == nil {
		rows = []report.Member{}
	}
	return reportMemberList{Rows: rows, ReportDay: day}
}
