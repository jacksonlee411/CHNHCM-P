package postgres

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const benefitResultItem = "BENEFIT_DEDUCTION"

type BenefitCostObservation struct {
	State string
	p.BenefitDeduction
}

type benefitKey struct{ assignment, month string }

func (s *Store) benefitCosts(ctx context.Context, u *unit, assignment, month string) ([]p.BenefitDeduction, error) {
	if s.Benefits == nil {
		return nil, nil
	}
	key := benefitKey{assignment, month}
	if costs, ok := u.benefits[key]; ok {
		return costs, nil
	}
	observed, err := s.Benefits.CurrentPersonalCosts(ctx, assignment, month)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]BenefitCostObservation, len(observed))
	var costs []p.BenefitDeduction
	for _, source := range observed {
		value, err := observeBenefitCost(source)
		if err != nil {
			return nil, err
		}
		cost := value.BenefitDeduction
		if cost.Assignment != assignment || cost.Month != month || cost.Purpose != a.PersonalDeduction || !f.ValidID(cost.Cost) || !f.ValidID(cost.SourceRevision) {
			return nil, conflict("个人扣费与实际发薪任职或所属期不一致")
		}
		if duplicate, ok := seen[cost.Cost]; ok {
			if duplicate != value {
				return nil, conflict("同一福利费用有不一致的当期原件")
			}
			continue
		}
		seen[cost.Cost] = value
		if value.State != "confirmed" || cost.Cents == 0 {
			continue
		}
		if cost.Cents < 0 || !monthPeriod(month).Includes(cost.BusinessAt) || !f.ValidID(cost.Enrollment) || !f.ValidID(cost.EnrollmentRevision) ||
			!f.ValidID(cost.Person) || !f.ValidID(cost.AssignmentSource) {
			return nil, conflict("个人扣费缺少真实参保与金额依据")
		}
		cost.Receipt, cost.Adoption = "", ""
		costs = append(costs, cost)
	}
	slices.SortFunc(costs, func(a, b p.BenefitDeduction) int { return strings.Compare(a.Cost, b.Cost) })
	if u.benefits == nil {
		u.benefits = make(map[benefitKey][]p.BenefitDeduction)
	}
	u.benefits[key] = costs
	return costs, nil
}

func observeBenefitCost(source b.PersonalCost) (BenefitCostObservation, error) {
	cost := p.BenefitDeduction{Cost: source.ID, SourceRevision: source.Revision, Enrollment: source.Enrollment,
		EnrollmentRevision: source.EnrollmentSource, Assignment: source.Assignment, AssignmentSource: source.AssignmentSource,
		Person: source.Person, Month: source.Month, Purpose: source.Purpose, BusinessAt: source.BusinessAt}
	switch source.Status {
	case b.CostConfirmed:
		if source.PersonalCents == nil || source.Currency != "CNY" {
			return BenefitCostObservation{}, conflict("个人扣费缺少已确认的人民币金额")
		}
		cost.Cents = *source.PersonalCents
	case b.CostWithdrawn:
		if source.PersonalCents != nil {
			return BenefitCostObservation{}, conflict("已撤回的个人扣费存在确认金额")
		}
	default:
		return BenefitCostObservation{}, conflict("个人扣费来源状态不可用")
	}
	return BenefitCostObservation{State: string(source.Status), BenefitDeduction: cost}, nil
}

func (s *Store) verifyBenefitOriginals(ctx context.Context, trial p.Trial) error {
	for _, line := range trial.Lines {
		if line.Benefit == nil {
			continue
		}
		old := *line.Benefit
		record, err := s.Benefits.OriginalPersonalCost(ctx, old.Assignment, old.Month, old.Cost, old.SourceRevision)
		if err != nil {
			return err
		}
		original, err := observeBenefitCost(record)
		if err != nil {
			return err
		}
		old.Receipt, old.Adoption = "", ""
		if original.State != string(b.CostConfirmed) || original.BenefitDeduction != old {
			return conflict("福利扣费与确切源修订不一致")
		}
	}
	return nil
}

func benefitMember(cost p.BenefitDeduction, members []memberWindow) (*p.MemberBasis, error) {
	var actual *p.MemberBasis
	for i := range members {
		member := &members[i]
		if !member.span.Includes(cost.BusinessAt) {
			continue
		}
		if actual != nil {
			return nil, conflict("个人扣费业务日有多份实际发薪归属，请核对其承接")
		}
		actual = &member.basis
	}
	return actual, nil
}

func (s *Store) appendBenefitDeductions(ctx context.Context, u *unit, trial *p.Trial, members []memberWindow, persist bool) error {
	costs, err := s.benefitCosts(ctx, u, trial.Assignment, trial.Month)
	if err != nil {
		return err
	}
	for _, cost := range costs {
		if cost.Person != trial.Person {
			return conflict("个人扣费的人事原件与工资任职不一致")
		}
		member, err := benefitMember(cost, members)
		if err != nil {
			// A failed calculation rolls back without the usual commit check.
			// Revalidate the fields used for the warning before returning it.
			issue := s.projectBenefitIssue(ctx, u, cost, err)
			if check := u.guard.ValidateUse(); check != nil {
				return check
			}
			return issue
		}
		if member == nil {
			continue
		}
		if err := s.adoptBenefitDeduction(ctx, u, &cost, *member, trial.PeriodID, persist); err != nil {
			return err
		}
		amount := big.NewRat(-cost.Cents, 100)
		trial.Lines = append(trial.Lines, p.Line{Benefit: &cost, Component: cost.Cost, Currency: "CNY", Adoption: cost.Adoption,
			ResultItem: benefitResultItem, ResultName: "福利个人扣费", Period: dayPeriod(cost.BusinessAt), Member: member,
			DisplayAmount: amount.FloatString(2), Exact: amount.RatString(), Applied: []string{}})
	}
	return nil
}

func (s *Store) benefitIssue(ctx context.Context, u *unit, id, month string, members []memberWindow) (string, error) {
	costs, err := s.benefitCosts(ctx, u, id, month)
	if err != nil {
		return "", err
	}
	for _, cost := range costs {
		if _, err := benefitMember(cost, members); err != nil {
			err = s.projectBenefitIssue(ctx, u, cost, err)
			var fault *f.Fault
			if errors.As(err, &fault) && fault.Status < 500 {
				return fault.Message, nil
			}
			return "", err
		}
	}
	return "", nil
}

func (s *Store) projectBenefitIssue(ctx context.Context, u *unit, cost p.BenefitDeduction, issue error) error {
	allowed, err := s.readBenefitOriginal(ctx, u, cost)
	if err != nil {
		return err
	}
	if !allowed {
		return conflict(payrollSourcesPending)
	}
	return issue
}

func (s *Store) adoptBenefitDeduction(ctx context.Context, u *unit, cost *p.BenefitDeduction, member p.MemberBasis, period string, persist bool) error {
	args := []any{s.Instance, cost.Cost, cost.Month + "-01", cost.Purpose, cost.SourceRevision, cost.Enrollment, cost.EnrollmentRevision,
		cost.Assignment, cost.AssignmentSource, cost.Person, cost.BusinessAt, cost.Cents}
	if persist {
		_, err := u.tx.Exec(ctx, `INSERT INTO payroll.benefit_deduction_receipt
(instance_id,cost_id,month,purpose,source_revision,enrollment_id,enrollment_revision,assignment_id,assignment_source,person_id,business_at,personal_cents,id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT (instance_id,cost_id,month,purpose,source_revision) DO NOTHING`, append(args, f.NewID())...)
		if err != nil {
			return err
		}
	}
	var exact bool
	err := u.tx.QueryRow(ctx, `SELECT id::text, (enrollment_id,enrollment_revision,assignment_id,assignment_source,person_id,business_at,personal_cents)=
($6::uuid,$7::uuid,$8::uuid,$9::uuid,$10::uuid,$11::date,$12::bigint) FROM payroll.benefit_deduction_receipt
WHERE instance_id=$1 AND cost_id=$2 AND month=$3 AND purpose=$4 AND source_revision=$5`, args...).Scan(&cost.Receipt, &exact)
	if errors.Is(err, pgx.ErrNoRows) && !persist {
		return nil
	}
	if err != nil {
		return err
	}
	if !exact {
		return conflict("个人扣费与已接收的确切源修订不一致")
	}
	args = []any{s.Instance, cost.Receipt, period, member.Membership, member.Group.Revision, member.Calendar.Revision}
	if persist {
		_, err := u.tx.Exec(ctx, `INSERT INTO payroll.benefit_deduction_adoption
(instance_id,receipt_id,period_id,membership_revision,group_revision,calendar_revision,id)
VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (instance_id,receipt_id,period_id,membership_revision,group_revision,calendar_revision) DO NOTHING`, append(args, f.NewID())...)
		if err != nil {
			return err
		}
	}
	err = u.tx.QueryRow(ctx, `SELECT id::text FROM payroll.benefit_deduction_adoption
WHERE instance_id=$1 AND receipt_id=$2 AND period_id=$3 AND membership_revision=$4 AND group_revision=$5 AND calendar_revision=$6`, args...).Scan(&cost.Adoption)
	if errors.Is(err, pgx.ErrNoRows) && !persist {
		return nil
	}
	return err
}

func (s *Store) benefitSourcesChanged(ctx context.Context, u *unit, trial p.Trial) (bool, error) {
	if s.Benefits == nil {
		return false, nil
	}
	costs, err := s.benefitCosts(ctx, u, trial.Assignment, trial.Month)
	if err != nil {
		return false, err
	}
	old := map[string]p.Line{}
	for _, line := range trial.Lines {
		if line.Benefit != nil {
			old[line.Benefit.Cost] = line
		}
	}
	for _, cost := range costs {
		span := dayPeriod(cost.BusinessAt)
		active, err := s.activeWindows(ctx, u, trial.Assignment, span)
		if err != nil {
			return false, err
		}
		if len(active) == 0 {
			continue
		}
		members, err := s.memberWindows(ctx, u, trial.Assignment, trial.PeriodID, span)
		if inputTargetUnavailable(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		member, err := benefitMember(cost, members)
		line, found := old[cost.Cost]
		if err != nil || !found || member == nil || line.Member == nil || line.Benefit.SourceRevision != cost.SourceRevision ||
			line.Member.Group.ID != member.Group.ID || line.Member.Group.Employer != member.Group.Employer || line.Member.Calendar.ID != member.Calendar.ID {
			return true, nil
		}
		delete(old, cost.Cost)
	}
	return len(old) > 0, nil
}
