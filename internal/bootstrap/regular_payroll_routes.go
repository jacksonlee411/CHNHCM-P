package bootstrap

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// These handlers delegate both the command and its replay to the same
// payroll transaction. GET never reconstructs a command from browser state.
func payrollCommand[T, R any](execute func(*http.Request, string, T) (R, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, err := regularCommandKey(r)
		if err != nil {
			writeError(w, badLocation())
			return
		}
		var in T
		if cmd, ok := any(&in).(*p.BalanceDefinitionCommand); ok {
			*cmd, err = decodeBalanceDefinition(r)
		} else {
			_, err = decode(r, &in)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		v, e := execute(r, key, in)
		respond(w, http.StatusOK, v, e)
	}
}

func (api *API) regularPayrollRoutes(mux *http.ServeMux) {
	s := api.Runtime.regular.payroll
	const prefix = "/api/v1/payroll/"
	get := func(path, required, optional string, read func(*http.Request, url.Values) (any, error)) {
		mux.HandleFunc("GET "+prefix+path, func(w http.ResponseWriter, r *http.Request) {
			q, e := regularQuery(r, required+" "+optional)
			if e != nil {
				writeError(w, e)
				return
			}
			for _, key := range strings.Fields(required) {
				if !q.Has(key) {
					writeError(w, badLocation())
					return
				}
			}
			v, e := read(r, q)
			respond(w, http.StatusOK, v, e)
		})
	}
	get("workspace", "", "", func(r *http.Request, _ url.Values) (any, error) {
		caps, e := s.RegularWorkspaceEntry(r.Context(), credentials(r))
		return map[string]any{"capabilities": caps}, e
	})
	get("choices", "purpose businessAt", "accountId personId assignmentId q page periodId payerId proposalId proposalRevision passive", func(r *http.Request, q url.Values) (any, error) {
		if q.Has("passive") {
			switch q.Get("purpose") {
			case "trial", "additional", "proposal", "assessment":
			default:
				return nil, badLocation()
			}
		}
		if q.Get("purpose") == "forecastProposal" {
			if !q.Has("assignmentId") || !q.Has("periodId") || q.Has("personId") || q.Has("payerId") || q.Has("q") || q.Has("proposalId") || q.Has("proposalRevision") {
				return nil, badLocation()
			}
		}
		if q.Has("accountId") {
			return nil, badLocation()
		}
		return s.RegularChoices(r.Context(), credentials(r), p.RegularBrowse{Passive: q.Get("passive") == "true", Purpose: q.Get("purpose"), Day: q.Get("businessAt"), Person: q.Get("personId"), Payer: q.Get("payerId"), Assignment: q.Get("assignmentId"), Period: q.Get("periodId"), Proposal: q.Get("proposalId"), Revision: q.Get("proposalRevision"), Search: q.Get("q"), Page: queryPage(q)})
	})
	get("command-receipts/{requestId}", "", "", func(r *http.Request, _ url.Values) (any, error) {
		return s.RegularReceipt(r.Context(), credentials(r), r.PathValue("requestId"))
	})
	const proposals = "assignments/{assignmentId}/income-proposals"
	mux.HandleFunc("POST "+prefix+proposals, payrollCommand(func(r *http.Request, key string, in p.ProposalCommand) (p.Proposal, error) {
		return s.Propose(r.Context(), credentials(r), r.PathValue("assignmentId"), key, in)
	}))
	get(proposals+"/{id}", "revision", "passive", func(r *http.Request, q url.Values) (any, error) {
		return s.OriginalProposal(r.Context(), credentials(r), r.PathValue("assignmentId"), r.PathValue("id"), q.Get("revision"), q.Get("passive") == "true")
	})
	mux.HandleFunc("POST "+prefix+"results/{resultId}/reverse", payrollCommand(func(r *http.Request, key string, in p.ReverseCommand) (p.Settlement, error) {
		return s.ReverseResult(r.Context(), credentials(r), r.PathValue("resultId"), key, in)
	}))
	mux.HandleFunc("POST "+prefix+"balance-definitions", payrollCommand(func(r *http.Request, key string, in p.BalanceDefinitionCommand) (p.BalanceDefinition, error) {
		return s.DefineBalance(r.Context(), credentials(r), key, in)
	}))
	get("balance-definitions", "businessAt", "q history page", func(r *http.Request, q url.Values) (any, error) {
		return s.BalanceDefinitions(r.Context(), credentials(r), q.Get("businessAt"), q.Get("q"), q.Get("history") == "true", queryPage(q))
	})
	get("balance-definitions/{id}", "revision", "passive", func(r *http.Request, q url.Values) (any, error) {
		return s.BalanceDefinition(r.Context(), credentials(r), r.PathValue("id"), q.Get("revision"), q.Get("passive") == "true")
	})
	mux.HandleFunc("POST "+prefix+"opening-balances", payrollCommand(func(r *http.Request, key string, in p.OpeningBalanceCommand) (p.OpeningBalance, error) {
		return s.OpenBalance(r.Context(), credentials(r), key, in)
	}))
	get("opening-balances", "payerId personId month", "history page", func(r *http.Request, q url.Values) (any, error) {
		return s.OpeningBalances(r.Context(), credentials(r), q.Get("personId"), q.Get("payerId"), q.Get("month"), q.Get("history") == "true", queryPage(q))
	})
	get("opening-balances/{id}", "", "passive", func(r *http.Request, q url.Values) (any, error) {
		return s.OpeningBalance(r.Context(), credentials(r), r.PathValue("id"), q.Get("passive") == "true")
	})
	get("balances", "personId payerId fromMonth toMonth", "assignmentId code throughSequence proposalId proposalRevision candidateId", func(r *http.Request, q url.Values) (any, error) {
		if q.Has("proposalId") || q.Has("proposalRevision") || q.Has("candidateId") {
			if q.Has("throughSequence") || q.Has("proposalId") != q.Has("proposalRevision") || q.Has("proposalId") == q.Has("candidateId") ||
				!f.ValidDate(q.Get("fromMonth")+"-01") || !f.ValidDate(q.Get("toMonth")+"-01") || q.Get("fromMonth") > q.Get("toMonth") || strings.TrimSpace(q.Get("code")) != q.Get("code") {
				return nil, badLocation()
			}
		}
		seq, _ := strconv.ParseInt(q.Get("throughSequence"), 10, 64)
		return s.PayrollBalance(r.Context(), credentials(r), p.BalanceQuery{Proposal: q.Get("proposalId"), ProposalRevision: q.Get("proposalRevision"), Candidate: q.Get("candidateId"), Person: q.Get("personId"), Payer: q.Get("payerId"), Assignment: q.Get("assignmentId"), Code: q.Get("code"), From: q.Get("fromMonth"), To: q.Get("toMonth"), Sequence: seq})
	})
}
