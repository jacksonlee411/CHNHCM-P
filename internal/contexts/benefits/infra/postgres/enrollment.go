package postgres

import (
	"context"
	"errors"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ public.Enrollments = (*Store)(nil)

func (s *Store) EnrollmentOptions(ctx context.Context, person, startOn string) ([]public.EnrollmentOption, error) {
	if !foundation.ValidID(person) || !foundation.ValidDate(startOn) {
		return nil, foundation.Fail(422, "BENEFIT_ENROLLMENT_INPUT", "请选择人员和有效的参与起日")
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := generated.New(tx).EnrollmentOptionsAt(ctx, generated.EnrollmentOptionsAtParams{
		InstanceID: s.Instance, PersonID: person, StartOn: dbBusinessDate(startOn),
	})
	if err != nil {
		return nil, err
	}
	options := make([]public.EnrollmentOption, 0, len(rows))
	for _, row := range rows {
		options = append(options, public.EnrollmentOption{ID: row.ID, Name: row.Name})
	}
	return options, nil
}

func (s *Store) CurrentEnrollments(ctx context.Context, person string) ([]public.Enrollment, error) {
	if !foundation.ValidID(person) {
		return nil, foundation.Fail(422, "BENEFIT_ENROLLMENT_PERSON", "请选择人员")
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := generated.New(tx).CurrentEnrollmentsForPerson(ctx, generated.CurrentEnrollmentsForPersonParams{
		InstanceID: s.Instance, PersonID: person,
	})
	if err != nil {
		return nil, err
	}
	out := make([]public.Enrollment, 0, len(rows))
	for _, row := range rows {
		out = append(out, enrollmentSource(row.BenefitsEnrollment, row.BenefitsEnrollmentRevision, row.OptionName))
	}
	return out, nil
}

func (s *Store) OriginalEnrollment(ctx context.Context, person, enrollment, revision string) (public.Enrollment, error) {
	if !foundation.ValidID(person) || !foundation.ValidID(enrollment) || !foundation.ValidID(revision) {
		return public.Enrollment{}, unavailableEnrollment()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return public.Enrollment{}, err
	}
	row, err := generated.New(tx).OriginalEnrollmentForPerson(ctx, generated.OriginalEnrollmentForPersonParams{
		InstanceID: s.Instance, PersonID: person, EnrollmentID: enrollment, Revision: revision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return public.Enrollment{}, unavailableEnrollment()
	}
	if err != nil {
		return public.Enrollment{}, err
	}
	return enrollmentSource(row.BenefitsEnrollment, row.BenefitsEnrollmentRevision, row.OptionName), nil
}

func unavailableEnrollment() error {
	return foundation.Fail(404, "BENEFIT_ENROLLMENT_ORIGINAL", "所选福利参与原件不可用")
}

func enrollmentSource(record generated.BenefitsEnrollment, version generated.BenefitsEnrollmentRevision, optionName string) public.Enrollment {
	out := public.Enrollment{
		ID: record.ID, Revision: version.Revision, Person: record.PersonID, Option: record.OptionID, OptionName: optionName,
		Effective: foundation.Period{From: version.Period.Lower.Time.Format(time.DateOnly)}, Deleted: version.Deleted,
		Operator: version.OperatorName, RecordedAt: version.RecordedAt.Time.UTC(),
	}
	if version.Period.Upper.Valid {
		out.Effective.Until = version.Period.Upper.Time.Format(time.DateOnly)
	}
	if version.PreviousRevision != nil {
		out.Previous = *version.PreviousRevision
	}
	return out
}
