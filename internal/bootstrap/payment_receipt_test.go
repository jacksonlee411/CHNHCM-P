package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type receiptResult struct {
	p.Service
	failure, finish error
	t               *testing.T
	subject         string
}

func (s receiptResult) WithResult(ctx context.Context, cred f.Credentials, id, action string, use p.ResultUse, fn func(context.Context, string, p.Settlement, bool, func() error) error) error {
	if action != "payment.reconcile" || use != p.ReceiptResult || cred.Write {
		s.t.Fatal("unexpected receipt scope")
	}
	if s.failure != nil {
		return s.failure
	}
	if e := fn(ctx, s.subject, p.Settlement{ID: id, Person: f.NewID(), Period: f.NewID()}, false, func() error { s.t.Fatal("checked execution"); return nil }); e != nil {
		return e
	}
	return s.finish
}

type receiptLookup struct {
	pay.Service
	failure error
	subject string
	t       *testing.T
}

func (s receiptLookup) ReadCommandReceipt(_ context.Context, subject, key string, src pay.Source) (pay.CommandReceipt, error) {
	if subject != s.subject || !f.ValidID(src.Person) || !f.ValidID(src.Period) || !f.ValidID(src.Result) || !f.ValidID(key) || src.Current || len(src.Payees) != 0 {
		s.t.Fatal("unexpected receipt input")
	}
	return pay.CommandReceipt{Command: key, Result: src.Result, Request: f.NewID()}, s.failure
}

func TestReceiptFailureClearsResult(t *testing.T) {
	subject := f.NewID()
	path := "/api/v1/payment/results/" + f.NewID() + "/command-receipts/" + f.NewID()
	expired := f.Fail(401, "AUTH_REQUIRED", "PRIVATE")
	for _, failure := range []error{f.Fail(404, "M14_ORIGINAL", "PRIVATE"), f.Fail(403, "M10_FORBIDDEN", "PRIVATE"), f.Fail(404, "M10_UNAVAILABLE", "PRIVATE"), f.Fail(409, "UNKNOWN", "PRIVATE"), errors.Join(expired, errors.New("PRIVATE")), errors.New("PRIVATE"), expired} {
		for _, stage := range []string{"authorize", "lookup", "finish"} {
			result := receiptResult{subject: subject, t: t}
			reader := receiptLookup{subject: subject, t: t}
			switch stage {
			case "authorize":
				result.failure = failure
			case "lookup":
				reader.failure = failure
			case "finish":
				result.finish = failure
			}
			api := API{Runtime: &Runtime{Payroll: result, settlement: settlementServices{payments: reader}}}
			mux := http.NewServeMux()
			api.fulfillmentRoutes(mux)
			req := httptest.NewRequest("GET", path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			want := 503
			if failure == expired && stage != "lookup" {
				want = 401
			}
			raw := rec.Body.String()
			if rec.Code != want || strings.Contains(raw, "PRIVATE") || strings.Contains(raw, "requestId") || strings.Contains(raw, "commandId") {
				t.Fatal(stage, failure, rec.Code, raw)
			}
			v, e := api.paymentReceipt(req)
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Status != want || v != (pay.CommandReceipt{}) {
				t.Fatal(stage, v, e)
			}
		}
	}
}
