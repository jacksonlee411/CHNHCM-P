package bootstrap

import (
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"net/http"
)

func (a *API) raiseRoutes(mux *http.ServeMux) {
	const base = "/api/v1/compensation/raise-cycles"
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.RaiseCycles(r.Context(), credentials(r))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/candidates", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.RaiseCandidates(r.Context(), credentials(r), r.URL.Query().Get("effectiveDate"), r.URL.Query().Get("q"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.RaiseSheet(r.Context(), credentials(r), r.PathValue("id"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET /api/v1/compensation/raise-receipts/{key}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.ReadRaiseReceipt(r.Context(), credentials(r), r.PathValue("key"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in c.RaiseAction
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.ApplyRaise(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+base, func(w http.ResponseWriter, r *http.Request) {
		var in c.CreateRaise
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.CreateRaise(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+base+"/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		var in c.RaiseDraft
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.PreviewRaise(r.Context(), credentials(r), r.PathValue("id"), in)
		respond(w, 200, v, e)
	})
}
