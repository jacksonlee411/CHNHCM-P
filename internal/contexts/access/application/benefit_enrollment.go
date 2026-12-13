package application

import (
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

var benefitEnrollmentFields = []string{access.BenefitEnrollmentOptionField, access.BenefitEnrollmentPeriodField}

func benefitEnrollmentBinding(scope, action string, read, write []string) bool {
	if scope != access.BenefitEnrollmentScope {
		return false
	}
	switch action {
	case access.BenefitEnrollmentRead:
		return len(write) == 0 && (sameFieldSet(benefitEnrollmentFields, read) ||
			sameFieldSet(append(slices.Clone(benefitEnrollmentFields), access.BenefitEnrollmentAuditField), read))
	case access.BenefitEnrollmentCreate:
		return len(read) == 0 && sameFieldSet(benefitEnrollmentFields, write)
	case access.BenefitEnrollmentCorrect:
		return len(read) == 0 && slices.Equal(write, []string{access.BenefitEnrollmentPeriodField})
	case access.BenefitEnrollmentDelete:
		return len(read) == 0 && len(write) == 0
	}
	return false
}

func benefitEnrollmentIntentShape(in access.Intent) bool {
	return !access.PayrollAccessIntent(in) && in.PaySource == nil && in.Attribution == nil && in.HRService == nil &&
		in.HRServiceObject == nil && in.ReportScope == nil && in.UnregisteredService == nil && in.ReportDay == "" &&
		in.PayrollAssignment == "" && in.PayrollGroup == "" && in.PositionID == "" && in.DepartmentTarget == nil &&
		in.AffectedScope == nil && len(in.Requirements) == 0 && in.ItemID == "" && in.BUID == ""
}

func DecideBenefitEnrollment(grants []access.Grant, instance, enterprise string, in access.Intent) access.Decision {
	use := in.BenefitEnrollment
	if use == nil || in.EnterpriseID != enterprise || !use.Person.Valid(instance, enterprise) ||
		!access.IsBenefitEnrollmentAction(in.Action) || !benefitEnrollmentIntentShape(in) {
		return access.Decision{}
	}
	canRead, canAudit, canWrite := false, false, false
	for _, grant := range grants {
		if grant.ScopeID != use.Person.PersonID || grant.Attribution != nil || grant.HRService != nil ||
			!benefitEnrollmentBinding(grant.ScopeKind, grant.Action, grant.ReadFields, grant.WriteFields) {
			continue
		}
		if grant.Action == access.BenefitEnrollmentRead {
			canRead = true
			canAudit = canAudit || slices.Contains(grant.ReadFields, access.BenefitEnrollmentAuditField)
		} else if grant.Action == in.Action {
			canWrite = true
		}
	}
	if !canRead {
		return access.Decision{}
	}
	if in.PermissionOnly {
		return access.Decision{Allowed: benefitEnrollmentCapabilityAllowed(in, canWrite)}
	}
	if use.StartOn != "" {
		return access.Decision{}
	}
	if in.Kind == "benefit-enrollment-create" && in.Action == access.BenefitEnrollmentCreate && len(in.Fields) == 0 &&
		use.Fact == nil && use.Target != nil && use.Target.BenefitEnrollmentPerson == use.Person && use.Target.Valid(instance, enterprise) && canWrite {
		return access.Decision{Allowed: true, WriteFields: slices.Clone(benefitEnrollmentFields)}
	}
	if in.Kind == "benefit-enrollment-access" && use.Target == nil && use.Fact != nil && use.Fact.BenefitEnrollmentPerson == use.Person {
		return benefitEnrollmentFactDecision(in, canAudit, canWrite)
	}
	return access.Decision{}
}

func benefitEnrollmentCapabilityAllowed(in access.Intent, canWrite bool) bool {
	use := in.BenefitEnrollment
	if len(in.Fields) != 0 || use.Fact != nil || use.Target != nil {
		return false
	}
	switch in.Kind {
	case "benefit-enrollment-entry":
		return in.Action == access.BenefitEnrollmentRead && use.StartOn == ""
	case "benefit-enrollment-command-entry":
		return canWrite && use.StartOn == ""
	case "benefit-enrollment-options":
		return canWrite && in.Action == access.BenefitEnrollmentCreate && foundation.ValidDate(use.StartOn)
	}
	return false
}

func benefitEnrollmentFactDecision(in access.Intent, canAudit, canWrite bool) access.Decision {
	fact := in.BenefitEnrollment.Fact
	if !fact.Valid(fact.InstanceID, fact.EnterpriseID) || !foundation.ValidID(fact.EnrollmentID) || !foundation.ValidID(fact.Revision) ||
		!foundation.ValidDate(fact.BusinessAt) || !fact.Effective.Includes(fact.BusinessAt) || fact.Deleted && !fact.Original {
		return access.Decision{}
	}
	switch in.Action {
	case access.BenefitEnrollmentRead:
		if fact.Proposed == nil && len(in.Fields) == 0 {
			fields := slices.Clone(benefitEnrollmentFields)
			if canAudit {
				fields = append(fields, access.BenefitEnrollmentAuditField)
			}
			return access.Decision{Allowed: true, ReadFields: fields}
		}
	case access.BenefitEnrollmentCorrect:
		if next := fact.Proposed; canWrite && !fact.Original && next != nil && next.BenefitEnrollmentPerson == fact.BenefitEnrollmentPerson &&
			next.OptionID == fact.OptionID && next.Effective.Valid() && next.Effective != fact.Effective &&
			slices.Equal(in.Fields, []string{access.BenefitEnrollmentPeriodField}) {
			return access.Decision{Allowed: true, WriteFields: []string{access.BenefitEnrollmentPeriodField}}
		}
	case access.BenefitEnrollmentDelete:
		if canWrite && !fact.Original && fact.Proposed == nil && len(in.Fields) == 0 {
			return access.Decision{Allowed: true}
		}
	}
	return access.Decision{}
}
