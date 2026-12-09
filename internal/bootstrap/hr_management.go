package bootstrap

import (
	"net/http"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func (a *API) hrManagementRoutes(mux *http.ServeMux) {
	const root = "/api/v1/hr-management-catalog"
	mux.HandleFunc("GET "+root+"/context", func(w http.ResponseWriter, r *http.Request) {
		if _, err := queryValues(r); err != nil {
			writeError(w, err)
			return
		}
		v, err := a.Runtime.HRCatalog.HRManagementContext(r.Context(), credentials(r))
		respond(w, 200, v, err)
	})
	mux.HandleFunc("GET "+root+"/{kind}", func(w http.ResponseWriter, r *http.Request) {
		child, err := hrManagementKind(r)
		if err != nil {
			writeError(w, err)
			return
		}
		q, err := queryValues(r, "businessAt", "search", "page", "pageSize")
		if err != nil {
			writeError(w, err)
			return
		}
		page, err := number(q.Get("page"), 1)
		if err != nil {
			writeError(w, err)
			return
		}
		size, err := number(q.Get("pageSize"), 25)
		if err != nil {
			writeError(w, err)
			return
		}
		v, err := a.Runtime.HRCatalog.HRManagementList(r.Context(), credentials(r), org.HRManagementListQuery{Children: child, Day: q.Get("businessAt"), Search: q.Get("search"), Page: page, Size: size})
		respond(w, 200, v, err)
	})
	mux.HandleFunc("GET "+root+"/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		q, err := queryValues(r, "businessAt", "sourceVersion")
		if err != nil {
			writeError(w, err)
			return
		}
		v, err := a.Runtime.HRCatalog.HRManagementDetail(r.Context(), credentials(r), r.PathValue("id"), q.Get("sourceVersion"), q.Get("businessAt"))
		respond(w, 200, v, err)
	})
	mux.HandleFunc("POST "+root+"/{kind}", func(w http.ResponseWriter, r *http.Request) {
		child, err := hrManagementKind(r)
		if err != nil {
			writeError(w, err)
			return
		}
		if _, err = queryValues(r); err != nil {
			writeError(w, err)
			return
		}
		var cmd org.HRManagementCommand
		if _, err = decode(r, &cmd); err != nil {
			writeError(w, err)
			return
		}
		v, err := a.Runtime.HRCatalog.HRManagementSave(r.Context(), credentials(r), child, cmd)
		respond(w, 200, v, err)
	})
	mux.HandleFunc("POST "+root+"/submissions/{requestId}/confirm", func(w http.ResponseWriter, r *http.Request) {
		if _, err := queryValues(r); err != nil {
			writeError(w, err)
			return
		}
		var empty struct{}
		if _, err := decode(r, &empty); err != nil {
			writeError(w, err)
			return
		}
		result, err := a.Runtime.HRCatalog.HRManagementConfirm(r.Context(), credentials(r), r.PathValue("requestId"))
		respond(w, 200, result, err)
	})
	mux.HandleFunc("GET "+root+"/submissions/{requestId}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := queryValues(r); err != nil {
			writeError(w, err)
			return
		}
		v, err := a.Runtime.HRCatalog.HRManagementReceipt(r.Context(), credentials(r), r.PathValue("requestId"))
		respond(w, 200, v, err)
	})
}

func hrManagementKind(r *http.Request) (bool, error) {
	switch r.PathValue("kind") {
	case "areas":
		return false, nil
	case "subareas":
		return true, nil
	default:
		return false, foundation.Fail(404, "HR_CATALOG_KIND", "该目录类型不存在")
	}
}
