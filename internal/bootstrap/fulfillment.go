package bootstrap

import (
	cost "chnhcm.local/chnhcm/internal/contexts/cost/public"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"context"
	"net/http"
)

func paymentSource(v p.Settlement, current bool) pay.Source {
	src := pay.Source{Current: current, Person: v.Person, Period: v.Period, Result: v.ID}
	names := map[string]string{}
	for _, t := range v.Trials {
		for _, line := range t.Lines {
			if line.Member != nil {
				g := line.Member.Group
				names[g.Employer] = g.EmployerName
			}
		}
	}
	for _, n := range v.Net {
		if n.Delta <= 0 {
			continue
		}
		src.Payees = append(src.Payees, pay.Payee{PayerName: names[n.Payer], Assignment: n.Assignment, Payer: n.Payer, Cents: n.Cents})
	}
	return src
}
func costSource(v p.Settlement, current bool) cost.Source {
	src := cost.Source{Current: current, Person: v.Person, Period: v.Period, Month: v.Month, Result: v.ID}
	for _, item := range v.Earnings {
		src.Amounts = append(src.Amounts, cost.Amount{Assignment: item.Assignment, Payer: item.Payer, Item: item.Item, Cents: item.Cents})
	}
	if v.Contribution.Employer != 0 {
		for _, n := range v.Net {
			if n.Assignment == v.Contribution.Assignment {
				src.Amounts = append(src.Amounts, cost.Amount{Assignment: n.Assignment, Payer: n.Payer, Item: "EMPLOYER_CONTRIBUTION", Cents: v.Contribution.Employer})
				break
			}
		}
	}
	return src
}
func (api *API) fulfillmentRoutes(mux *http.ServeMux) {
	for _, kind := range []string{"payment", "cost"} {
		path := "/api/v1/" + kind + "/results/{resultId}"
		role := map[string]string{"payment": "payment.reconcile", "cost": "cost.post"}[kind]
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			var records any
			e := api.Runtime.Payroll.WithResult(r.Context(), credentials(r), r.PathValue("resultId"), role, false, func(ctx context.Context, subject string, v p.Settlement, current bool) (err error) {
				if kind == "payment" {
					records, err = api.Runtime.settlement.payments.History(ctx, paymentSource(v, current))
				} else {
					records, err = api.Runtime.settlement.costs.History(ctx, costSource(v, current))
				}
				return
			})
			respond(w, 200, map[string]any{"records": records}, e)
		})
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var bank pay.Command
			var journal cost.Command
			var action string
			if kind == "payment" {
				if _, e := decode(r, &bank); e != nil {
					writeError(w, e)
					return
				}
				action = bank.Action
			} else {
				if _, e := decode(r, &journal); e != nil {
					writeError(w, e)
					return
				}
				action = journal.Action
			}
			var out any
			e := api.Runtime.Payroll.WithResult(r.Context(), credentials(r), r.PathValue("resultId"), role, action == "prepare", func(ctx context.Context, subject string, v p.Settlement, current bool) (err error) {
				key := r.Header.Get("Idempotency-Key")
				if kind == "payment" {
					out, err = api.Runtime.settlement.payments.Apply(ctx, subject, key, paymentSource(v, current), bank)
				} else {
					out, err = api.Runtime.settlement.costs.Apply(ctx, subject, key, costSource(v, current), journal)
				}
				return
			})
			respond(w, 200, out, e)
		})
	}
}
