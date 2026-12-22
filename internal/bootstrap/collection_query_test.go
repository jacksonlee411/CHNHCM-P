package bootstrap

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollectionQueryScope(t *testing.T) {
	id := f.NewID()
	account := "/api/v1/contribution/accounts/" + id + "/obligations"
	base := "?month=2025-07&personId=" + id
	detail := account + "/" + id + base + "&revision=" + id
	mux := http.NewServeMux()
	(&API{}).statutorySourceRoutes(mux)
	invalid := []string{account + base + "&includePayrollCollections=true", account + base + "&includePayrollCollections=false"}
	for _, value := range []string{"", "1", "TRUE", "False", "yes", "true&includePayrollCollections=false", "true&includePayrollCollections=true", "true&unrelated=yes"} {
		invalid = append(invalid, detail+"&includePayrollCollections="+value)
	}
	for _, path := range invalid {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 400 {
			t.Fatal(path, rec.Code)
		}
	}
	for _, suffix := range []string{"", "&includePayrollCollections=true", "&includePayrollCollections=false"} {
		q, err := regularQuery(httptest.NewRequest("GET", detail+suffix, nil), "month personId revision includePayrollCollections")
		if err != nil || q.Has("includePayrollCollections") != (suffix != "") || (suffix != "" && suffix != "&includePayrollCollections="+q.Get("includePayrollCollections")) {
			t.Fatal(suffix, q, err)
		}
	}
}
