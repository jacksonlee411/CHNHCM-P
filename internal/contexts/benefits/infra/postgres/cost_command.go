package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type CostConfirmation struct {
	Person, Enrollment, EnrollmentRevision string
	Assignment, Month, BusinessAt          string
	Cost, Expected                         string
	Shares                                 domain.CostShares
}

// ConfirmCost runs inside an authorized transaction. The assignment basis is
// read from M04 in that transaction, and replay uses the actual saved revision.
// The caller applies current permissions to that result before disclosure.
func (s *Store) ConfirmCost(ctx context.Context, actor CommandActor, in CostConfirmation, basis domain.AssignmentBasis) (public.PersonalCost, error) {
	return s.confirmCost(ctx, actor, in, basis, nil)
}

// CostSubmission preserves the actual submitted fields independently of any
// employer amount retained under the business-key lock.
type CostSubmission struct {
	Source                string
	Correct, PersonalOnly bool
	Authorize             func(actual public.PersonalCost, replay bool) error
}

func (s *Store) SubmitCost(ctx context.Context, actor CommandActor, in CostConfirmation, basis domain.AssignmentBasis, cmd CostSubmission) (public.PersonalCost, error) {
	if cmd.Authorize == nil || !foundation.ValidID(cmd.Source) || cmd.PersonalOnly && !cmd.Correct || cmd.Correct && in.Cost == "" {
		return public.PersonalCost{}, unavailableCost()
	}
	return s.confirmCost(ctx, actor, in, basis, &cmd)
}

func (s *Store) confirmCost(ctx context.Context, actor CommandActor, in CostConfirmation, basis domain.AssignmentBasis, cmd *CostSubmission) (public.PersonalCost, error) {
	var empty public.PersonalCost
	month, err := costMonth(in.Assignment, in.Month)
	if err != nil {
		return empty, err
	}
	if !foundation.ValidID(in.Person) || !foundation.ValidID(in.Enrollment) || !foundation.ValidID(in.EnrollmentRevision) {
		return empty, unavailableEnrollment()
	}
	operation := "confirm_cost"
	if in.Cost != "" {
		if !foundation.ValidID(in.Cost) || !foundation.ValidID(in.Expected) {
			return empty, unavailableCost()
		}
		if cmd == nil || cmd.Correct {
			operation = "correct_cost"
		}
	} else if in.Expected != "" {
		return empty, unavailableCost()
	}
	query, err := s.lockCostCommand(ctx, in.Assignment, in.Month, in.Enrollment)
	if err != nil {
		return empty, err
	}
	purpose := domain.PersonalDeductionPurpose
	var input any = in
	if cmd != nil {
		input = struct {
			Operation, Purpose, Source string
			PersonalOnly               bool
			CostConfirmation
		}{operation, purpose, cmd.Source, cmd.PersonalOnly, in}
	}
	receipt, err := s.lookupCommand(ctx, query, actor, operation, RequestTarget{ID: in.Assignment, Enrollment: in.Enrollment, Month: in.Month}, input)
	if err != nil {
		return empty, err
	}
	if receipt.prior != nil {
		if receipt.prior.CostID == nil || receipt.prior.CostRevision == nil {
			return empty, errors.New("benefit cost receipt has no cost original")
		}
		saved, err := s.CostOriginal(ctx, *receipt.prior.CostID, *receipt.prior.CostRevision)
		if err != nil {
			return empty, err
		}
		if cmd != nil {
			if err := cmd.Authorize(saved.PersonalCost, true); err != nil {
				return empty, err
			}
		}
		if err := receipt.checkDigest(); err != nil {
			return empty, err
		}
		return saved.PersonalCost, nil
	}
	rows, err := s.CurrentEnrollments(ctx, in.Person)
	if err != nil {
		return empty, err
	}
	var enrollment domain.Enrollment
	for _, row := range rows {
		if row.ID == in.Enrollment {
			enrollment = enrollmentFact(row)
			break
		}
	}
	if enrollment.ID == "" {
		return empty, unavailableEnrollment()
	}
	row, err := query.CostByBusinessKey(ctx, generated.CostByBusinessKeyParams{
		InstanceID: s.Instance, EnrollmentID: in.Enrollment, Month: month, Purpose: purpose,
	})
	var previous *domain.Cost
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if in.Cost != "" {
			return empty, unavailableCost()
		}
	case err != nil:
		return empty, err
	default:
		previous = priorCost(row.BenefitsCost, row.BenefitsCostRevision)
	}
	if cmd != nil {
		if previous != nil && (previous.ID != in.Cost || previous.Revision != in.Expected ||
			previous.Assignment != in.Assignment || cmd.Correct != (previous.Status == domain.CostConfirmed)) {
			return empty, foundation.Fail(409, "BENEFIT_COST_CHANGED", "请重新选择有效的费用及任职")
		}
		if cmd.Source != basis.Source {
			return empty, foundation.Fail(409, "BENEFIT_COST_BASIS", "任职依据已变化，请重新选择")
		}
		if cmd.PersonalOnly {
			if previous == nil || previous.Shares == nil || previous.BusinessAt != in.BusinessAt ||
				previous.AssignmentSource != cmd.Source || previous.EnrollmentRevision != in.EnrollmentRevision {
				return empty, foundation.Fail(409, "BENEFIT_COST_BASIS", "个人更正须保留原件依据")
			}
			in.Shares.EmployerCents = previous.Shares.EmployerCents
		}
	}
	next := domain.Cost{
		ID: in.Cost, Revision: foundation.NewID(), Previous: in.Expected,
		Key:                domain.CostKey{Enrollment: in.Enrollment, Month: in.Month, Purpose: purpose},
		EnrollmentRevision: in.EnrollmentRevision, Person: in.Person, Option: enrollment.Option,
		Assignment: in.Assignment, AssignmentSource: basis.Source, BusinessAt: in.BusinessAt,
		Status: domain.CostConfirmed, Shares: &in.Shares,
	}
	if next.ID == "" {
		next.ID = foundation.NewID()
	}
	if err := next.ValidateConfirmation(previous, enrollment, basis); err != nil {
		return empty, err
	}
	if cmd != nil {
		actual := public.PersonalCost{ID: next.ID, Person: next.Person, Enrollment: in.Enrollment, EnrollmentSource: in.EnrollmentRevision,
			Assignment: next.Assignment, AssignmentSource: next.AssignmentSource, Month: in.Month, Purpose: purpose, BusinessAt: in.BusinessAt}
		if previous != nil {
			actual = personalCost(row.BenefitsCost, row.BenefitsCostRevision, in.Person, enrollment.Option)
		}
		if err := cmd.Authorize(actual, false); err != nil {
			return empty, err
		}
	}
	if previous == nil {
		if err := query.InsertCost(ctx, generated.InsertCostParams{
			InstanceID: s.Instance, ID: next.ID, EnrollmentID: in.Enrollment, Month: month,
			Purpose: purpose, AssignmentID: in.Assignment,
		}); err != nil {
			return empty, err
		}
	}
	if err := query.InsertConfirmedCostRevision(ctx, generated.InsertConfirmedCostRevisionParams{
		InstanceID: s.Instance, CostID: next.ID, Revision: next.Revision, PreviousRevision: optionalID(next.Previous),
		EnrollmentID: in.Enrollment, EnrollmentRevision: in.EnrollmentRevision, AssignmentSource: basis.Source,
		BusinessAt: dbBusinessDate(next.BusinessAt), PersonalCents: &next.Shares.PersonalCents, EmployerCents: &next.Shares.EmployerCents,
		SubjectID: actor.Subject, OperatorName: actor.Name,
	}); err != nil {
		return empty, err
	}
	if err := receipt.save(ctx, nil, &next.Revision); err != nil {
		return empty, err
	}
	return s.OriginalPersonalCost(ctx, in.Assignment, in.Month, next.ID, next.Revision)
}

// Writers take the same guards in order, then lock the request in lookupCommand.
func (s *Store) lockCostCommand(ctx context.Context, assignment, month, enrollment string) (*generated.Queries, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if err := dbtx.Lock(ctx, s.costScopeLockKey(month)); err != nil {
		return nil, err
	}
	if err := dbtx.Lock(ctx, s.costMonthLockKey(assignment, month)); err != nil {
		return nil, err
	}
	if err := s.lockEnrollment(ctx, enrollment); err != nil {
		return nil, err
	}
	if err := dbtx.Lock(ctx, "benefits/cost/"+s.Instance+"/"+enrollment+"/"+month+"/"+domain.PersonalDeductionPurpose); err != nil {
		return nil, err
	}
	return generated.New(tx), nil
}

func priorCost(record generated.BenefitsCost, version generated.BenefitsCostRevision) *domain.Cost {
	out := &domain.Cost{
		ID: record.ID, Revision: version.Revision, Status: domain.CostStatus(version.Status),
		Key:                domain.CostKey{Enrollment: record.EnrollmentID, Month: record.Month.Time.Format("2006-01"), Purpose: record.Purpose},
		EnrollmentRevision: version.EnrollmentRevision, Assignment: record.AssignmentID, AssignmentSource: version.AssignmentSource,
		BusinessAt: version.BusinessAt.Time.Format("2006-01-02"),
	}
	if version.PersonalCents != nil && version.EmployerCents != nil {
		out.Shares = &domain.CostShares{PersonalCents: *version.PersonalCents, EmployerCents: *version.EmployerCents}
	}
	return out
}
