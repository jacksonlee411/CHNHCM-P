package bootstrap

import (
	cost "chnhcm.local/chnhcm/internal/contexts/cost/public"
	bankdb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
)

func paymentSource(v p.Settlement, current bool) pay.Source {
	src := pay.Source{Current: current, Person: v.Person, Period: v.Period, Result: v.ID, Month: v.Month}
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
		src.Payees = append(src.Payees, pay.Payee{PayerName: names[n.Payer], Assignment: n.Assignment, Payer: n.Payer, Cents: n.Cents})
	}
	return src
}
func (api *API) paymentBasis(ctx context.Context, events []p.SettlementEvent, current bool) (src pay.Source, err error) {
	for _, event := range events {
		src, err = api.Runtime.settlement.payments.Adopt(ctx, event.ID, paymentSource(event.Result, current))
		if err != nil {
			return src, err
		}
	}
	return src, nil
}

func (api *API) costBasis(ctx context.Context, events []p.SettlementEvent, current bool) (src cost.Source, err error) {
	for _, event := range events {
		v := event.Result
		taxEvent, tax, err := api.Runtime.settlement.tax.SettlementEvent(ctx, v.ID)
		if err != nil {
			return src, err
		}
		contributionEvent, obligation, err := api.Runtime.settlement.contribution.SettlementEvent(ctx, v.ID)
		if err != nil {
			return src, err
		}
		if tax.Revision != v.Tax.Revision || obligation.Revision != v.Contribution.Revision {
			return src, fmt.Errorf("工资封存与税费投递原件不符")
		}
		earnings := make([]cost.Amount, 0, len(v.Earnings))
		for _, item := range v.Earnings {
			earnings = append(earnings, cost.Amount{Assignment: item.Assignment, Payer: item.Payer, Item: item.Item, Cents: item.Cents})
		}
		// The obligation remains the original M12 fact. A complete offset
		// has no employer cost, while an offset of an extra issue keeps the
		// previous monthly cost. Only the designated reversal can clear it.
		if event.Reversal {
			if v.GrossCents == 0 && v.Contribution.Employer == 0 {
				obligation.EmployerCents = 0
			} else if v.Contribution.Employer != obligation.EmployerCents {
				return src, fmt.Errorf("反向金额与原单位缴费不符")
			}
		}
		var employer []cost.Amount
		if obligation.EmployerCents != 0 {
			if event.ContributionPayer == "" {
				return src, fmt.Errorf("封存工资缺少参缴承担任职的付款主体")
			}
			employer = []cost.Amount{{Assignment: obligation.Assignment, Payer: event.ContributionPayer, Item: "EMPLOYER_CONTRIBUTION", Cents: obligation.EmployerCents}}
		}
		src = cost.Source{Current: current, Person: v.Person, Period: v.Period, Month: v.Month, Result: v.ID}
		// The tax commitment supports reconciliation. Personal withholding
		// contributes no additional employer expense.
		for _, input := range []cost.SettlementInput{
			{Source: "payroll", Event: event.ID, Result: v.ID, Revision: v.ID, Amounts: earnings},
			{Source: "tax", Event: taxEvent, Result: v.ID, Revision: tax.Revision},
			{Source: "contribution", Event: contributionEvent, Result: v.ID, Revision: obligation.Revision, Amounts: employer},
		} {
			amounts, err := api.Runtime.settlement.costs.Adopt(ctx, input)
			if err != nil {
				return src, err
			}
			src.Amounts = append(src.Amounts, amounts...)
		}
	}
	return src, nil
}

func (api *API) paymentReceipt(r *http.Request) (pay.CommandReceipt, error) {
	var out pay.CommandReceipt
	id, key := r.PathValue("resultId"), r.PathValue("commandId")
	if !f.ValidID(id) || !f.ValidID(key) || r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		return out, f.Fail(400, "M14_REQUEST", "请核对结果及付款命令号")
	}
	entered := false
	var lookupErr error
	err := api.Runtime.Payroll.WithResult(r.Context(), credentials(r), id, "payment.reconcile", p.ReceiptResult, func(ctx context.Context, subject string, v p.Settlement, _ bool, _ func() error) error {
		entered = true
		out, lookupErr = api.Runtime.settlement.payments.ReadCommandReceipt(ctx, subject, key, pay.Source{Person: v.Person, Period: v.Period, Result: v.ID})
		return lookupErr
	})
	if err != nil {
		return pay.CommandReceipt{}, paymentReceiptError(err, entered, lookupErr)
	}
	return out, nil
}

func paymentReceiptError(err error, entered bool, lookupErr error) error {
	if !entered && paydb.IsResultHidden(err) || entered && bankdb.IsCommandUnbound(lookupErr) && bankdb.IsCommandUnbound(err) {
		return f.Fail(404, "M14_ORIGINAL", "未找到可见的付款命令")
	}
	if lookupErr == nil {
		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			if fault, ok := cause.(*f.Fault); ok && fault.Status == 401 && fault.Code == "AUTH_REQUIRED" {
				return f.Fail(401, "AUTH_REQUIRED", "请登录后继续")
			}
		}
	}
	return f.Fail(503, "M14_VERIFICATION", "付款原件暂时无法核实")
}

func (api *API) fulfillmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/payment/results/{resultId}/command-receipts/{commandId}", func(w http.ResponseWriter, r *http.Request) {
		out, err := api.paymentReceipt(r)
		respond(w, 200, out, err)
	})
	for _, kind := range []string{"payment", "cost"} {
		path := "/api/v1/" + kind + "/results/{resultId}"
		role := map[string]string{"payment": "payment.reconcile", "cost": "cost.post"}[kind]
		handle := func(w http.ResponseWriter, r *http.Request) {
			var bank pay.Command
			var journal cost.Command
			var action string
			write := r.Method == http.MethodPost
			if write {
				var err error
				if kind == "payment" {
					_, err = decode(r, &bank)
					action = bank.Action
				} else {
					_, err = decode(r, &journal)
					action = journal.Action
				}
				if err != nil {
					writeError(w, err)
					return
				}
			}
			var out any
			use := p.OriginalResult
			if kind == "payment" || action == "prepare" {
				use = p.CurrentResult
			}
			err := api.Runtime.Payroll.WithResult(r.Context(), credentials(r), r.PathValue("resultId"), role, use, func(ctx context.Context, subject string, v p.Settlement, current bool, check func() error) error {
				if err := checkFulfillmentLocation(r.URL.RawQuery, v); err != nil {
					return err
				}
				events, err := api.Runtime.Payroll.SettlementEvents(ctx, v.ID)
				if err != nil {
					return err
				}
				if len(events) == 0 || events[len(events)-1].Result.ID != v.ID {
					return fmt.Errorf("工资封存缺少对应的投递原件")
				}
				key := r.Header.Get("Idempotency-Key")
				if kind == "payment" {
					src, err := api.paymentBasis(ctx, events, current)
					if err != nil {
						return err
					}
					if action == "prepare" && !v.BonusOnly {
						fresh, e := api.Runtime.Payroll.PayableBonusCurrent(ctx, v)
						if e != nil {
							return e
						}
						src.BonusChanged = !fresh
					}
					if write {
						out, err = api.Runtime.settlement.payments.Apply(ctx, subject, key, src, bank, check)
					} else {
						out, err = api.Runtime.settlement.payments.Desk(ctx, src)
					}
					return err
				}
				src, err := api.costBasis(ctx, events, current)
				if err != nil {
					return err
				}
				if write {
					out, err = api.Runtime.settlement.costs.Apply(ctx, subject, key, src, journal, check)
				} else {
					out, err = api.Runtime.settlement.costs.History(ctx, src)
				}
				return err
			})
			if !write && kind == "cost" {
				out = map[string]any{"records": out}
			}
			respond(w, 200, out, err)
		}
		mux.HandleFunc("GET "+path, handle)
		mux.HandleFunc("POST "+path, handle)
	}
}

func checkFulfillmentLocation(query string, v p.Settlement) error {
	values, err := url.ParseQuery(query)
	if err != nil {
		return f.Fail(400, "FULFILLMENT_QUERY", "请核对工资办理入口")
	}
	for _, name := range []string{"assignmentId", "month", "periodId"} {
		entries, present := values[name]
		if !present {
			continue
		}
		if len(entries) != 1 || entries[0] == "" {
			return f.Fail(400, "FULFILLMENT_QUERY", "请核对工资办理入口")
		}
		value := entries[0]
		if name == "month" && value != v.Month || name == "periodId" && value != v.Period ||
			name == "assignmentId" && !slices.ContainsFunc(v.Trials, func(t p.Trial) bool { return t.Assignment == value }) {
			return f.Fail(404, "FULFILLMENT_ORIGINAL", "工资结果不可用")
		}
	}
	return nil
}
