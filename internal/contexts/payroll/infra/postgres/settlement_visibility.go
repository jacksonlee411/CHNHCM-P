package postgres

import (
	"context"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Match the legacy revision GET: the responsible officer or an enterprise
// wage reader with both base-pay permissions, on the actual bearer.
func (s *Store) legacyBasisVisible(ctx context.Context, u *unit, person, month, action string, b p.StatutoryBasis) (bool, error) {
	if !f.ValidID(b.Assignment) || !f.ValidID(b.Revision) || !f.ValidDate(month+"-01") {
		return false, nil
	}
	if action == "tax.assess" {
		// The legacy port rejects regular assessments, including offsets.
		if _, err := s.legacyTaxOriginal(ctx, u, person, month, b.Revision); err != nil {
			return false, err
		}
	}
	if action == "contribution.assess" && s.RegularObligations != nil {
		regular, err := s.RegularObligations(ctx, person, month, b.Revision)
		if err != nil || regular {
			return false, err
		}
	}
	can := func(op string) (bool, error) {
		d, err := u.guard.Decide(ctx, a.Intent{Action: op, Kind: "payroll-target", EnterpriseID: u.enterprise, PayrollAssignment: b.Assignment})
		return d.Allowed && slices.Contains(d.ReadFields, "amount"), rightsFailure(err)
	}
	officer, err := can(action)
	if err != nil {
		return false, err
	}
	if !officer {
		allowed, err := can("payroll.read")
		if err != nil || !allowed {
			return false, err
		}
	}
	post, err := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, b.Assignment, month+"-01", u.today, false)
	if err != nil || post.Person != person || post.Assignment != b.Assignment {
		return false, rightsFailure(err)
	}
	if officer {
		return true, nil
	}
	rights, err := s.PayAccess.BasePayRights(ctx, u.subject, a.QueryTerm{Assignment: b.Assignment, Person: person, Employer: post.Employer, Department: post.CurrentDepartment, CurrentDepartment: post.CurrentDepartment, CurrentDay: u.today, DirectedOnly: true})
	return rights.CanRead("read") && rights.CanRead("history"), rightsFailure(err)
}

func restrictBasis(b p.StatutoryBasis, canRead bool) p.StatutoryBasis {
	if !canRead {
		return p.StatutoryBasis{Amount: b.Amount}
	}
	b.CanReadOriginal = true
	return b
}

// sortedBalances also carries keys from older versions. Show a zero
// balance only for an actual current earning or a change in this version.
// The original is immutable and remains available under its own scope.
func projectBonusBalances(v *p.Settlement) {
	zero := func(b p.ItemBalance) bool { return b.Cents == 0 && b.Delta == 0 }
	if !slices.ContainsFunc(v.Earnings, zero) && !slices.ContainsFunc(v.Net, zero) {
		return
	}
	type key struct{ assignment, payer, item string }
	earned, net := map[key]bool{}, map[key]bool{}
	for _, trial := range v.Trials {
		ids := trialEarningMappings(trial)
		for _, line := range trial.Lines {
			if !includedInGross(line) || line.Member == nil {
				continue
			}
			_, item := ids.identify(line)
			earned[key{trial.Assignment, line.Member.Group.Employer, item}] = true
			net[key{trial.Assignment, line.Member.Group.Employer, "NET"}] = true
		}
	}
	filter := func(lines []p.ItemBalance, current map[key]bool) []p.ItemBalance {
		return slices.DeleteFunc(slices.Clone(lines), func(b p.ItemBalance) bool {
			return zero(b) && !current[key{b.Assignment, b.Payer, b.Item}]
		})
	}
	v.Earnings = filter(v.Earnings, earned)
	v.Net = filter(v.Net, net)
}

// Call only on response copies, after comparisons, storage and adoption.
func (s *Store) projectSettlement(ctx context.Context, u *unit, v *p.Settlement) error {
	if v.BonusOnly {
		projectBonusBalances(v)
	}
	if regular, err := s.regularProjection(ctx, u, v); err != nil {
		return err
	} else if regular {
		return s.projectSettlementTrials(ctx, u, v.Trials)
	}
	for _, item := range []struct {
		action string
		basis  *p.StatutoryBasis
	}{
		{"tax.assess", &v.Tax}, {"contribution.assess", &v.Contribution},
	} {
		allowed, err := s.legacyBasisVisible(ctx, u, v.Person, v.Month, item.action, *item.basis)
		if err != nil && !hidden(err) {
			return err
		}
		*item.basis = restrictBasis(*item.basis, allowed && err == nil)
	}
	return s.projectSettlementTrials(ctx, u, v.Trials)
}
