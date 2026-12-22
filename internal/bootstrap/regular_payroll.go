package bootstrap

import (
	"context"
	"github.com/jackc/pgx/v5"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	payment "chnhcm.local/chnhcm/internal/contexts/payment/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type regularServices struct {
	guard         func(context.Context, pgx.Tx, f.Credentials, []string) (a.Guard, error)
	payroll       *paydb.Store
	contributions *contribdb.Store
	taxes         *taxdb.Store
	directory     taxdb.Directory
	payments      payment.EvidenceReader
}

func (r regularServices) taxOperator(ctx context.Context, g a.Guard) (*taxdb.Operator, error) {
	social := r.contributions.WithGuard(g)
	base := taxdb.RegularStore{Store: r.taxes, Payments: r.payments, Plan: r.payroll.ProtectedIncome, PlanMatches: r.payroll.IncomePlanMatches}
	base.Contributions = func(ctx context.Context, plan t.Plan) (taxdb.ContributionBasis, error) {
		payerErr := r.payroll.CheckPlanPayers(ctx, g, plan)
		if payerErr != nil && !paydb.IsIncomeSourceChanged(payerErr) {
			return taxdb.ContributionBasis{}, payerErr
		}
		if e := r.payroll.CheckIncomeCollection(ctx, social, plan); e != nil {
			return taxdb.ContributionBasis{}, e
		}
		basis, e := protectedProofs(ctx, social, plan)
		if e != nil {
			return taxdb.ContributionBasis{}, e
		}
		if payerErr != nil {
			return taxdb.ContributionBasis{}, t.AdoptionChanged()
		}
		return basis, nil
	}
	base.CheckSources = func(ctx context.Context, result string, reversing bool) error {
		check := r.payroll.CheckIncomeAdoption
		if reversing {
			check = r.payroll.CheckIncomeReversal
		}
		err := check(ctx, g, result)
		if err != nil && !paydb.IsIncomeSourceChanged(err) {
			if paydb.IsIncomeBusy(err) {
				return err
			}
			return taxdb.VerificationFailure(err)
		}
		socialErr := social.CheckAdoption(ctx, result)
		if socialErr != nil && !c.IsAdoptionChanged(socialErr) {
			return taxdb.VerificationFailure(socialErr)
		}
		if err != nil || socialErr != nil {
			return t.AdoptionChanged()
		}
		return nil
	}
	return r.directory.Bind(ctx, g, base)
}

func (r regularServices) wire() {
	r.payroll.BalancePosts = r.directory.Posts
	r.payroll.RegularTax = func(ctx context.Context, g a.Guard) (t.RegularService, error) {
		return r.taxOperator(ctx, g)
	}
	r.payroll.RegularObligations = r.contributions.IsRegular
	r.payroll.RegularContributions = func(g a.Guard) c.RegularService { return r.contributions.WithGuard(g) }
}

func protectedProofs(ctx context.Context, s c.RegularService, plan t.Plan) (taxdb.ContributionBasis, error) {
	out := taxdb.ContributionBasis{Expected: []string{}}
	q, err := s.Quote(ctx, c.QuoteRequest{Person: plan.Person, Assignments: plan.Assignments, Month: plan.Month, Expected: plan.ContributionRevision, Purpose: "tax"})
	if err != nil {
		return taxdb.ContributionBasis{}, err
	}
	b := q.Obligation
	conflict := func() error { return f.Fail(409, "M11_PENDING", "请核对参缴义务和缴付原件") }
	if b.Revision != plan.ContributionRevision || b.Person != plan.Person || b.Month != plan.Month || len(q.Lines) == 0 {
		return taxdb.ContributionBasis{}, conflict()
	}
	out.Revision = b.Revision
	// Carry forward only positive, active allocations, never a release row.
	// A release of the first issue has no remaining active allocation.
	carried := map[string]c.Allocation{}
	if plan.Previous != "" {
		prev, e := s.Adoption(ctx, plan.Previous)
		if e != nil {
			return taxdb.ContributionBasis{}, e
		}
		if prev.Result != plan.Previous {
			return taxdb.ContributionBasis{}, conflict()
		}
		for _, line := range prev.Lines {
			if line.Original == "" && line.Cents > 0 {
				if _, ok := carried[line.Obligation]; ok {
					return taxdb.ContributionBasis{}, conflict()
				}
				carried[line.Obligation] = line
			}
		}
	}
	left := b.AmountCents
	for _, l := range q.Lines {
		if l.EmployeeCents < 0 || l.EmployeeCents > left {
			return taxdb.ContributionBasis{}, conflict()
		}
		if l.EmployeeCents == 0 {
			continue
		}
		left -= l.EmployeeCents
		if row, ok := carried[l.ID]; ok {
			if row.Revision != l.Revision || row.Cents != l.EmployeeCents {
				return taxdb.ContributionBasis{}, conflict()
			}
			delete(carried, l.ID)
			continue
		}
		proof := l.Proof
		out.Expected = append(out.Expected, l.Kind+"/"+plan.Month)
		out.Proofs = append(out.Proofs, taxdb.ContributionProof{Person: b.Person, Month: b.Month, Account: l.Account, Kind: l.Kind, Obligation: l.ID, Revision: l.Revision, ProofRevision: proof.Revision, Origin: proof.Origin, Event: proof.Event, Line: proof.Line, SourceVersion: proof.SourceVersion, Status: proof.Status, PaidOn: proof.PaidOn, BusinessDay: proof.BusinessDay, Paid: proof.AmountCents, Limit: l.EmployeeCents})
	}
	if len(carried) != 0 || left != 0 {
		return taxdb.ContributionBasis{}, conflict()
	}
	return out, nil
}
