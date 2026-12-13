package postgres

import (
	"context"
	"errors"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type EnrollmentCommand struct {
	Person, Option, Enrollment, Expected string
	Effective                            foundation.Period
	Delete                               bool
}

// ChangeEnrollment runs inside a caller-authorized transaction. The caller
// applies current read permissions to the returned original, including replay.
func (s *Store) ChangeEnrollment(ctx context.Context, actor CommandActor, in EnrollmentCommand) (public.Enrollment, error) {
	var empty public.Enrollment
	if !foundation.ValidID(in.Person) || !foundation.ValidID(in.Option) {
		return empty, unavailableEnrollment()
	}
	operation := "enroll"
	if in.Enrollment != "" {
		if !foundation.ValidID(in.Enrollment) || !foundation.ValidID(in.Expected) {
			return empty, unavailableEnrollment()
		}
		operation = "correct_enrollment"
		if in.Delete {
			operation = "delete_enrollment"
			in.Effective = foundation.Period{}
		}
	} else if in.Expected != "" || in.Delete {
		return empty, unavailableEnrollment()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	if err := dbtx.Lock(ctx, "benefits/person-option/"+s.Instance+"/"+in.Person+"/"+in.Option); err != nil {
		return empty, err
	}
	if in.Enrollment != "" {
		if err := s.lockEnrollment(ctx, in.Enrollment); err != nil {
			return empty, err
		}
	}
	query := generated.New(tx)
	receipt, err := s.loadCommand(ctx, query, actor, operation, in)
	if err != nil {
		return empty, err
	}
	if receipt.prior != nil {
		if receipt.prior.EnrollmentID == nil || receipt.prior.EnrollmentRevision == nil {
			return empty, errors.New("benefit enrollment receipt has no enrollment original")
		}
		return s.OriginalEnrollment(ctx, in.Person, *receipt.prior.EnrollmentID, *receipt.prior.EnrollmentRevision)
	}
	rows, err := s.CurrentEnrollments(ctx, in.Person)
	if err != nil {
		return empty, err
	}
	others := make([]domain.Enrollment, 0, len(rows))
	var current *domain.Enrollment
	for _, row := range rows {
		fact := enrollmentFact(row)
		if row.ID == in.Enrollment {
			current = &fact
		} else {
			others = append(others, fact)
		}
	}
	next := domain.Enrollment{
		ID: in.Enrollment, Revision: foundation.NewID(), Previous: in.Expected,
		Person: in.Person, Option: in.Option, Effective: in.Effective, Deleted: in.Delete,
	}
	var costs domain.EnrollmentCosts
	if in.Enrollment == "" {
		next.ID = foundation.NewID()
	} else {
		if current == nil || current.Option != in.Option {
			return empty, unavailableEnrollment()
		}
		if in.Delete {
			next.Effective = current.Effective
			costs.EverConfirmed, err = query.EnrollmentEverConfirmedCosts(ctx, generated.EnrollmentEverConfirmedCostsParams{
				InstanceID: s.Instance, EnrollmentID: next.ID,
			})
			if err != nil {
				return empty, err
			}
		} else {
			storedDates, err := query.CurrentEnrollmentCostDates(ctx, generated.CurrentEnrollmentCostDatesParams{
				InstanceID: s.Instance, EnrollmentID: next.ID,
			})
			if err != nil {
				return empty, err
			}
			for _, date := range storedDates {
				costs.CurrentDays = append(costs.CurrentDays, date.Time.Format(time.DateOnly))
			}
		}
	}
	if err := next.ValidateChange(current, others, costs); err != nil {
		return empty, err
	}
	from := dbBusinessDate(next.Effective.From)
	if in.Enrollment == "" {
		available, err := query.CanSelectPlanOption(ctx, generated.CanSelectPlanOptionParams{
			InstanceID: s.Instance, OptionID: next.Option, Day: from,
		})
		if err != nil {
			return empty, err
		}
		if !available {
			return empty, foundation.Fail(422, "BENEFIT_ENROLLMENT_OPTION", "请选择生效日可用的福利选项")
		}
		if err := query.InsertEnrollment(ctx, generated.InsertEnrollmentParams{
			InstanceID: s.Instance, ID: next.ID, PersonID: next.Person, OptionID: next.Option,
		}); err != nil {
			return empty, err
		}
	}
	if err := query.InsertEnrollmentRevision(ctx, generated.InsertEnrollmentRevisionParams{
		InstanceID: s.Instance, EnrollmentID: next.ID, Revision: next.Revision, PreviousRevision: optionalID(next.Previous),
		FromOn: from, UntilOn: dbBusinessDate(next.Effective.Until), Deleted: next.Deleted,
		SubjectID: actor.Subject, OperatorName: actor.Name,
	}); err != nil {
		return empty, err
	}
	if err := receipt.save(ctx, &next.Revision, nil); err != nil {
		return empty, err
	}
	return s.OriginalEnrollment(ctx, next.Person, next.ID, next.Revision)
}

func enrollmentFact(orig public.Enrollment) domain.Enrollment {
	return domain.Enrollment{
		ID: orig.ID, Revision: orig.Revision, Previous: orig.Previous, Person: orig.Person, Option: orig.Option,
		Effective: orig.Effective, Deleted: orig.Deleted,
	}
}
