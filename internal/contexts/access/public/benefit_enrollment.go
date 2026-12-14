package public

import (
	"context"
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/foundation"
)

const (
	BenefitEnrollmentScope       = "benefit_enrollment_person"
	BenefitEnrollmentScopeQuery  = "benefit-enrollment-person-scope"
	BenefitEnrollmentRead        = "benefits.enrollment.read"
	BenefitEnrollmentCreate      = "benefits.enrollment.create"
	BenefitEnrollmentCorrect     = "benefits.enrollment.correct"
	BenefitEnrollmentDelete      = "benefits.enrollment.delete"
	BenefitEnrollmentOptionField = "enrollmentOption"
	BenefitEnrollmentPeriodField = "enrollmentPeriod"
	BenefitEnrollmentAuditField  = "enrollmentAudit"
)

// BenefitEnrollmentPerson is the verified M01 identity of the participant.
type BenefitEnrollmentPerson struct {
	InstanceID, EnterpriseID, PersonID string
}

func (p BenefitEnrollmentPerson) Valid(instance, enterprise string) bool {
	return p.InstanceID == instance && p.EnterpriseID == enterprise &&
		foundation.ValidID(instance) && foundation.ValidID(enterprise) && foundation.ValidID(p.PersonID)
}

type BenefitEnrollmentTarget struct {
	BenefitEnrollmentPerson
	OptionID  string
	Effective foundation.Period
}

func (t BenefitEnrollmentTarget) Valid(instance, enterprise string) bool {
	return t.BenefitEnrollmentPerson.Valid(instance, enterprise) && foundation.ValidID(t.OptionID) && t.Effective.Valid()
}

// BenefitEnrollmentFact names an M13 revision resolved under the business
// transaction. A correction also supplies the proposed, verified target.
type BenefitEnrollmentFact struct {
	BenefitEnrollmentTarget
	EnrollmentID, Revision, BusinessAt string
	Original, Deleted                  bool
	Proposed                           *BenefitEnrollmentTarget
}

type BenefitEnrollmentUse struct {
	Person  BenefitEnrollmentPerson
	StartOn string
	Target  *BenefitEnrollmentTarget
	Fact    *BenefitEnrollmentFact
}

type BenefitEnrollmentPersonOption struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Number string `json:"number"`
}

type BenefitEnrollmentPeoplePage struct {
	Rows  []BenefitEnrollmentPersonOption `json:"rows"`
	Page  int                             `json:"page"`
	Total int                             `json:"total"`
}

func BenefitEnrollmentEntry(ctx context.Context, guard Guard, person BenefitEnrollmentPerson) (bool, error) {
	return benefitEnrollmentCapability(ctx, guard, "benefit-enrollment-entry", BenefitEnrollmentRead, BenefitEnrollmentUse{Person: person})
}

// BenefitEnrollmentCommandEntry checks the current person's command duties
// before resolving any successful receipt or authorizing a new write.
func BenefitEnrollmentCommandEntry(ctx context.Context, guard Guard, action string, person BenefitEnrollmentPerson) (bool, error) {
	return benefitEnrollmentCapability(ctx, guard, "benefit-enrollment-command-entry", action, BenefitEnrollmentUse{Person: person})
}

func BenefitEnrollmentCreateOptionsAccess(ctx context.Context, guard Guard, person BenefitEnrollmentPerson, startOn string) (bool, error) {
	return benefitEnrollmentCapability(ctx, guard, "benefit-enrollment-options", BenefitEnrollmentCreate, BenefitEnrollmentUse{Person: person, StartOn: startOn})
}

func benefitEnrollmentCapability(ctx context.Context, guard Guard, kind, action string, use BenefitEnrollmentUse) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: kind, Action: action, EnterpriseID: use.Person.EnterpriseID,
		BenefitEnrollment: &use, PermissionOnly: true})
	return d.Allowed, err
}

func BenefitEnrollmentCreateAccess(ctx context.Context, guard Guard, target BenefitEnrollmentTarget) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "benefit-enrollment-create", Action: BenefitEnrollmentCreate, EnterpriseID: target.EnterpriseID,
		BenefitEnrollment: &BenefitEnrollmentUse{Person: target.BenefitEnrollmentPerson, Target: &target}})
}

func BenefitEnrollmentAccess(ctx context.Context, guard Guard, action string, fact BenefitEnrollmentFact, changedFields []string) (Decision, error) {
	return guard.Decide(ctx, Intent{Kind: "benefit-enrollment-access", Action: action, EnterpriseID: fact.EnterpriseID,
		BenefitEnrollment: &BenefitEnrollmentUse{Person: fact.BenefitEnrollmentPerson, Fact: &fact}, Fields: changedFields})
}

func IsBenefitEnrollmentAction(action string) bool {
	switch action {
	case BenefitEnrollmentRead, BenefitEnrollmentCreate, BenefitEnrollmentCorrect, BenefitEnrollmentDelete:
		return true
	}
	return false
}

func BenefitEnrollmentIntent(in Intent) bool {
	return in.BenefitEnrollment != nil || strings.HasPrefix(in.Kind, "benefit-enrollment-") || strings.HasPrefix(in.Action, "benefits.enrollment.")
}

// SnapshotBenefitEnrollmentIntent retains the exact targets and fields for the
// transaction guard's final permission-window verification.
func SnapshotBenefitEnrollmentIntent(in Intent) Intent {
	in.Fields = slices.Clone(in.Fields)
	if in.BenefitEnrollment == nil {
		return in
	}
	use := *in.BenefitEnrollment
	if use.Target != nil {
		target := *use.Target
		use.Target = &target
	}
	if use.Fact != nil {
		fact := *use.Fact
		if fact.Proposed != nil {
			proposed := *fact.Proposed
			fact.Proposed = &proposed
		}
		use.Fact = &fact
	}
	in.BenefitEnrollment = &use
	return in
}
