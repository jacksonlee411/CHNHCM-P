package bootstrap

import (
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"net/http"
)

func (a *API) bonusRoutes(mux *http.ServeMux) {
	const base = "/api/v1/compensation/bonus-cycles"
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.BonusCycles(r.Context(), credentials(r))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.BonusSheet(r.Context(), credentials(r), r.PathValue("id"), r.URL.Query().Get("passive") == "true")
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET "+base+"/{id}/lines/{line}/history", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.BonusHistory(r.Context(), credentials(r), r.PathValue("id"), r.PathValue("line"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("GET /api/v1/compensation/bonus-receipts/{key}", func(w http.ResponseWriter, r *http.Request) {
		v, e := a.Runtime.Compensation.BonusReceipt(r.Context(), credentials(r), r.PathValue("key"))
		respond(w, 200, v, e)
	})
	mux.HandleFunc("POST "+base+"/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		var in c.BonusCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.BonusPreview(r.Context(), credentials(r), r.PathValue("id"), in)
		respond(w, 200, v, e)
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var in c.BonusCommand
		if _, e := decode(r, &in); e != nil {
			writeError(w, e)
			return
		}
		v, e := a.Runtime.Compensation.BonusAction(r.Context(), credentials(r), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
		respond(w, 200, v, e)
	}
	mux.HandleFunc("POST "+base, save)
	mux.HandleFunc("POST "+base+"/{id}", save)
}
