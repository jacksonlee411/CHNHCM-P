package postgres

import (
	"context"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func (s *Store) payerHead(ctx context.Context, u *unit, payer string) (head string, err error) {
	err = u.tx.QueryRow(ctx, `SELECT coalesce((SELECT revision::text FROM payroll.calculation_payer_option
 WHERE instance_id=$1 AND payer_id=$2 ORDER BY ordinal DESC LIMIT 1),'')`, s.Instance, payer).Scan(&head)
	return
}

func firstPayerDefault(v p.PayerCalculationOption) bool {
	return v.From == f.DefaultEffectiveDate && v.Predecessor == "" && !v.Deleted
}

// No revision exists in a gap. Check each distinct first affected day
// through the default read policy with all actual groups on that day.
func (s *Store) readPayerGap(ctx context.Context, u *unit, next p.PayerCalculationOption, fact CalculationPolicyFact) error {
	days := map[string]bool{}
	if !firstPayerDefault(next) {
		days[next.From] = true
	}
	for _, span := range fact.Scope {
		if span.Group == "" {
			return forbidden()
		}
		days[span.From] = true
	}
	for day := range days {
		if err := s.readDefaultPayerOption(ctx, u, p.PayerCalculationOption{Payer: next.Payer, From: day}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) authorizePayerChange(ctx context.Context, u *unit, prior, next p.PayerCalculationOption) error {
	fact, err := s.payerOptionScope(ctx, u, next)
	if err != nil {
		return err
	}
	var original *CalculationPolicyFact
	if prior.Revision != "" {
		prev, e := s.storedPayerScope(ctx, u, prior)
		if e != nil {
			return e
		}
		if e = s.requireCalculationPolicy(ctx, u, "read", prev, nil, nil); e != nil {
			return e
		}
		original = &prev
	} else if err = s.readPayerGap(ctx, u, next, fact); err != nil {
		return err
	}
	if next.Predecessor != "" && next.Predecessor != prior.Revision {
		head, e := s.payerOptionOriginal(ctx, u, next.Payer, next.Predecessor)
		if e != nil {
			return e
		}
		if e = s.readPayerOption(ctx, u, head); e != nil {
			return e
		}
	}
	var fields []string
	if prior.Revision == "" || prior.From != next.From || next.Deleted {
		fields = append(fields, "ruleEffectiveDate")
	}
	if !next.Deleted && (prior.Revision == "" || prior.EligibilityOverride != next.EligibilityOverride) {
		fields = append(fields, "ruleEligibilityOverride")
	}
	if err = s.requireCalculationPolicy(ctx, u, "maintain", fact, original, fields); err != nil {
		return err
	}
	if next.Deleted && prior.Revision != "" && prior.From == next.From {
		var start string
		err = u.tx.QueryRow(ctx, `SELECT coalesce(max(lower(period))::text,'') FROM payroll.calculation_payer_period
 WHERE instance_id=$1 AND payer_id=$2 AND lower(period)<$3::date`, s.Instance, next.Payer, next.From).Scan(&start)
		if err != nil || start == "" {
			return err
		}
		restored, e := s.payerOptionAt(ctx, u, next.Payer, start)
		if e != nil {
			return e
		}
		prev, e := s.storedPayerScope(ctx, u, restored)
		if e != nil {
			return e
		}
		if e = s.requireCalculationPolicy(ctx, u, "read", prev, nil, nil); e != nil {
			return e
		}
		return s.requireCalculationPolicy(ctx, u, "maintain", fact, &prev, fields)
	}
	if !next.Deleted && fact.Scope[0].Group == "" {
		return s.checkCalculationPayer(ctx, u, next)
	}
	return nil
}

func (s *Store) PreviewPayerCalculation(ctx context.Context, cred f.Credentials, payer, from, action string) (out p.PayerCalculationPreview, err error) {
	if !f.ValidID(payer) || !f.ValidDate(from) || (action != "save" && action != "delete") {
		return out, invalid("请选择实际薪资责任主体、生效日及办理动作")
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		prior, e := s.payerOptionAt(ctx, u, payer, from)
		if e != nil {
			return e
		}
		head, e := s.payerHead(ctx, u, payer)
		if e != nil {
			return e
		}
		next := p.PayerCalculationOption{Payer: payer, From: from, Predecessor: head, Deleted: action == "delete"}
		if !next.Deleted {
			next.EligibilityOverride = !prior.EligibilityOverride
		}
		read := s.readPayerOption(ctx, u, prior)
		if read != nil && (!hidden(read) || !firstPayerDefault(next)) {
			if hidden(read) {
				return missing()
			}
			return read
		}
		out.Target = prior
		if e = s.payerAudit(ctx, u, &out.Target); e != nil {
			return e
		}
		exact := prior.Revision != "" && prior.From == from
		if next.Deleted && !exact {
			return nil
		}
		// Both switch values use the same indivisible payrollRule grant. Only
		// an exact-date correction must differ from the value already stored.
		if e = s.authorizePayerChange(ctx, u, prior, next); e != nil {
			if !hidden(e) {
				return e
			}
			if read != nil {
				return missing()
			}
			return nil
		}
		out.Allowed = true
		out.Expected = head
		if !next.Deleted {
			out.AllowedValues = []bool{false, true}
			if exact {
				out.AllowedValues = []bool{next.EligibilityOverride}
			}
			if head == "" {
				out.DefaultDate = f.DefaultEffectiveDate
			}
		}
		return nil
	})
	return committedResult(out, err)
}
