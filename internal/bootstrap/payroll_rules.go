package bootstrap

import (
	"encoding/json"
	"net/http"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func (a *API) payrollRuleRoutes(mux *http.ServeMux) {
	const prefix = "/api/v1/payroll/rules"
	mux.HandleFunc("GET "+prefix+"/definitions", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("pageSize"))
		value, err := a.Runtime.Payroll.CalculationDefinitionOptions(r.Context(), credentials(r), p.CalculationDefinitionQuery{
			BusinessAt: q.Get("businessAt"), Search: q.Get("search"), Page: page, Size: size,
		})
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/maintenance-context", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		value, err := a.Runtime.Payroll.PreviewCalculationRuleAction(r.Context(), credentials(r), p.CalculationRuleActionQuery{
			Definition: q.Get("definitionId"), BusinessAt: q.Get("businessAt"), From: q.Get("from"),
			Action: q.Get("action"), SourceRevision: q.Get("sourceRevision"),
		})
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/receipts/{requestId}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.CalculationRuleReceipt(r.Context(), credentials(r), r.PathValue("requestId"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		value, err := a.Runtime.Payroll.CalculationPrograms(r.Context(), credentials(r), q.Get("definitionId"), q.Get("businessAt"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix, func(w http.ResponseWriter, r *http.Request) {
		in, err := decodePayrollRuleCommand(r)
		if err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.SaveCalculationProgram(r.Context(), credentials(r), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/{id}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.CalculationProgramRevision(r.Context(), credentials(r), r.PathValue("id"), r.PathValue("revision"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET /api/v1/payroll/payers/eligibility-override/candidates", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("pageSize"))
		value, err := a.Runtime.Payroll.PayerCalculationChoices(r.Context(), credentials(r), p.PayerCalculationChoiceQuery{
			BusinessAt: q.Get("businessAt"), Payer: q.Get("payerId"), Search: q.Get("search"), Page: page, Size: size,
		})
		respond(w, http.StatusOK, value, err)
	})
	const option = "/api/v1/payroll/payers/{payer}/eligibility-override"
	mux.HandleFunc("GET "+option+"/maintenance-context", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := a.Runtime.Payroll.PreviewPayerCalculation(r.Context(), credentials(r), r.PathValue("payer"), q.Get("from"), q.Get("action"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+option+"/changes", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Runtime.Payroll.PayerCalculationChanges(r.Context(), credentials(r), r.PathValue("payer"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+option+"/receipts/{requestId}", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Runtime.Payroll.PayerCalculationReceipt(r.Context(), credentials(r), r.PathValue("payer"), r.PathValue("requestId"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET /api/v1/payroll/member-calendars/exclusion-candidates", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := a.Runtime.Payroll.CalendarExclusionChoices(r.Context(), credentials(r), q.Get("groupId"), q.Get("month"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+option, func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.PayerCalculationOption(r.Context(), credentials(r), r.PathValue("payer"), r.URL.Query().Get("businessAt"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+option, func(w http.ResponseWriter, r *http.Request) {
		var in p.PayerCalculationCommand
		if _, err := decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		value, err := a.Runtime.Payroll.SavePayerCalculationOption(r.Context(), credentials(r), r.PathValue("payer"), r.Header.Get("Idempotency-Key"), in)
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+option+"/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		value, err := a.Runtime.Payroll.PayerCalculationRevision(r.Context(), credentials(r), r.PathValue("payer"), r.PathValue("revision"))
		respond(w, http.StatusOK, value, err)
	})
}

// Decode the pre-action request shape for receipt recovery only. Missing dates
// must reach the original receipt lookup before validating a new command.
func decodePayrollRuleCommand(r *http.Request) (p.CalculationProgramCommand, error) {
	var body struct {
		ID             string                  `json:"id,omitempty"`
		Expected       string                  `json:"expectedRevision,omitempty"`
		Action         string                  `json:"action,omitempty"`
		SourceRevision string                  `json:"sourceRevision,omitempty"`
		Delete         *bool                   `json:"delete,omitempty"`
		Definition     string                  `json:"definitionId"`
		From           *string                 `json:"from,omitempty"`
		Elements       []p.CalculationElement  `json:"elements,omitempty"`
		Rounding       []p.CalculationRounding `json:"roundingRules,omitempty"`
	}
	raw, err := decode(r, &body)
	if err != nil {
		return p.CalculationProgramCommand{}, err
	}
	in := p.CalculationProgramCommand{ID: body.ID, Expected: body.Expected, Action: body.Action, SourceRevision: body.SourceRevision, LegacyDelete: body.Delete,
		CalculationProgramData: p.CalculationProgramData{Definition: body.Definition, Elements: body.Elements, Rounding: body.Rounding}}
	if body.From != nil {
		in.From = *body.From
	} else {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || fields["from"] != nil {
			return in, f.Fail(422, "M10_INPUT", "请填写实际生效日")
		}
	}
	return in, nil
}
