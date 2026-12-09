package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// HRServiceReportScope is the original extent of an empty report. ScopeID is
// the area, enterprise, person, employer or witness assignment respectively.
// ReportDay is empty for daily authorization.
type HRServiceReportScope struct {
	InstanceID, EnterpriseID, ReportDay string
	Kind, ScopeID, SubareaID            string
	IncludeSubareas                     bool
	PersonID, EmployerID                string
}

func (s HRServiceReportScope) Valid(instance string) bool {
	if s.InstanceID != instance || !foundation.ValidID(instance) || !foundation.ValidID(s.EnterpriseID) ||
		!foundation.ValidID(s.ScopeID) || s.ReportDay != "" && !foundation.ValidDate(s.ReportDay) {
		return false
	}
	if s.Kind == HRServiceScopeKind {
		return s.PersonID == "" && s.EmployerID == "" && (s.SubareaID == "" ||
			foundation.ValidID(s.SubareaID) && s.SubareaID != s.ScopeID && !s.IncludeSubareas)
	}
	if s.ReportDay != "" || s.SubareaID != "" || s.IncludeSubareas {
		return false
	}
	if s.Kind == "assignment" {
		return foundation.ValidID(s.PersonID) && foundation.ValidID(s.EmployerID)
	}
	return s.PersonID == "" && s.EmployerID == "" && (s.Kind == "person" || s.Kind == "employer" ||
		s.Kind == "enterprise" && s.ScopeID == s.EnterpriseID)
}

// HRServiceReportScopeAllowed rechecks one saved extent for the requested
// output. The owner checks every saved extent before disclosing its filters.
// A cross-object witness requires the same currently unregistered M04 term.
func HRServiceReportScopeAllowed(ctx context.Context, guard Guard, action string, scope HRServiceReportScope, terms ...HRServiceUnregisteredReport) (bool, error) {
	if !scope.Valid(guard.Principal().InstanceID) {
		return false, nil
	}
	if scope.Kind == "assignment" {
		for _, term := range terms {
			o := term.Object
			if o.AssignmentID == scope.ScopeID && o.EnterpriseID == scope.EnterpriseID &&
				o.PersonID == scope.PersonID && o.EmployerID == scope.EmployerID {
				ok, err := UnregisteredHRServiceReportAllowed(ctx, guard, action, term)
				if err != nil || ok {
					return ok, err
				}
			}
		}
		return false, nil
	}
	d, err := guard.Decide(ctx, Intent{Kind: "hr-service-report-scope", Action: action, EnterpriseID: scope.EnterpriseID, ReportScope: &scope})
	return d.Allowed, err
}
