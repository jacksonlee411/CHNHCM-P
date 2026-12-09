package public

import (
	"context"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

const (
	HRServiceCatalogRead               = "hrservicecatalog.read"
	HRServiceCatalogMaintain           = "hrservicecatalog.maintain"
	HRServiceCatalogField              = "serviceCatalog"
	HRServiceScopeKind                 = "hr_service"
	HRServiceObjectRegister            = "hrserviceobject.register"
	HRServiceObjectTransfer            = "hrserviceobject.transfer"
	HRServiceObjectCorrect             = "hrserviceobject.correct"
	HRServiceAssignmentField           = "serviceAssignment"
	HRServiceRelationshipSourceRead    = "hrservice.relationship.service.read"
	HRServiceRelationshipSourceHistory = "hrservice.relationship.service.history"
	HRServiceAssignmentSourceRead      = "hrservice.assignment.service.read"
	HRServiceAssignmentSourceHistory   = "hrservice.assignment.service.history"
	HRServiceResponsibilityField       = "serviceResponsibility"
	HRServiceAssignmentRead            = "hrservice.assignment.read"
	HRServicePayRead                   = "hrservice.pay.read"
	HRServicePayMaintain               = "hrservice.pay.maintain"
	HRServiceReportPublish             = "hrservice.report.publish"
	HRServicePublicationField          = "servicePublication"
)

// HRServiceCatalogAllowed checks an M02 directory operation in the caller's guarded
// transaction. The enterprise comes from the instance, including on historical reads.
func HRServiceCatalogAllowed(ctx context.Context, guard Guard, enterprise, action string) (bool, error) {
	if !foundation.ValidID(enterprise) {
		return false, nil
	}
	intent := Intent{Kind: "hr-service-catalog", Action: action, EnterpriseID: enterprise}
	switch action {
	case HRServiceCatalogRead:
	case HRServiceCatalogMaintain:
		intent.Fields = []string{HRServiceCatalogField}
	default:
		return false, nil
	}
	decision, err := guard.Decide(ctx, intent)
	return decision.Allowed && slices.Contains(decision.ReadFields, HRServiceCatalogField), err
}

func RequireHRServiceCatalog(ctx context.Context, guard Guard, enterprise, action string) error {
	ok, err := HRServiceCatalogAllowed(ctx, guard, enterprise, action)
	if err != nil {
		return err
	}
	if !ok {
		return foundation.Fail(403, "ACCESS_DENIED", "当前权限不允许办理 HR 服务目录")
	}
	return nil
}

// HRServiceUnit identifies one dated M02 directory record. The original code,
// name and revision remain available on the grant after a catalog correction.
type HRServiceUnit struct {
	ID            string `json:"id"`
	SourceVersion string `json:"sourceVersion"`
	RecordID      string `json:"recordId"`
	Revision      string `json:"revision"`
	Code          string `json:"code"`
	Name          string `json:"name"`
}

type HRServiceSelection struct {
	Area            HRServiceUnit  `json:"area"`
	Subarea         *HRServiceUnit `json:"subarea,omitempty"`
	IncludeSubareas bool           `json:"includeSubareas,omitempty"`
}

// For a grant save AreaID is mandatory. The source holds that area's write
// guard before reading the exact parent or child revision. For selection,
// Children requests named children and the caller filters its mandate before
// counting or displaying candidates.
type HRServiceDirectoryQuery struct {
	Day, AreaID, SubareaID, Search string
	Children, Protect              bool
}
type HRServiceDirectory func(context.Context, HRServiceDirectoryQuery) ([]HRServiceSelection, error)

// HRServiceFact is constructed by the business domain from a guarded original.
// ObjectKind is relationship, assignment or target (one side of a transfer).
type HRServiceFact struct {
	InstanceID, EnterpriseID, ObjectKind, ObjectID, Revision string
	Day, AreaID, SubareaID                                   string
}

// ReferenceDay is the effective date for a transfer or the authorized report
// date. Daily reads, including reads of historical originals, leave it empty.
type HRServiceUse struct {
	Fact         HRServiceFact
	ReferenceDay string
}

// HRServiceUnregisteredReport carries the *current* M04 result and the real
// assignment original used by the ordinary employment read guard. The service
// directory has no original in this case.
type HRServiceUnregisteredReport struct {
	SourceKind string
	Object     HRServiceObject
	Term       QueryTerm
}

// HRServiceReportEntryAllowed gates a report operation before enumerating
// any rows, including when a query is empty. Every included row and any saved
// file are checked separately before the transaction or response completes.
// A current unregistered term may establish an intersection between a person
// and an employer when neither original grant contains the other.
func HRServiceReportEntryAllowed(ctx context.Context, guard Guard, enterprise, action, reportDay string, terms ...HRServiceUnregisteredReport) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "hr-service-report-entry", Action: action, EnterpriseID: enterprise, ReportDay: reportDay})
	if err != nil || d.Allowed || reportDay != "" {
		return d.Allowed, err
	}
	for _, term := range terms {
		if term.Object.EnterpriseID != enterprise {
			continue
		}
		ok, err := UnregisteredHRServiceReportAllowed(ctx, guard, action, term)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// UnregisteredHRServiceReportAllowed is only for daily visibility. It requires
// an employment read on this term and a separate object-scoped report duty.
// A grant for a named HR service area cannot authorize an unregistered row.
func UnregisteredHRServiceReportAllowed(ctx context.Context, guard Guard, action string, source HRServiceUnregisteredReport) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "hr-service-unregistered-report", Action: action,
		EnterpriseID: source.Object.EnterpriseID, UnregisteredService: &source})
	return d.Allowed, err
}

// HRServiceAllowed checks a single action including all its required fields.
// The domain locks the source facts before writes and validates the guard at
// commit. A report-day check also needs the dated reporting duty on this record.
func HRServiceAllowed(ctx context.Context, guard Guard, action string, use HRServiceUse) (bool, error) {
	d, err := guard.Decide(ctx, Intent{
		Kind: "hr-service", EnterpriseID: use.Fact.EnterpriseID,
		Action: action, HRService: &use,
	})
	return d.Allowed, err
}

// HRServiceAssignmentReadable authorizes the arrangement of one actual M04 term.
// M04 supplies the server's current day and the registered service original for
// that day, including an inherited employment target resolved for this assignment.
func HRServiceAssignmentReadable(ctx context.Context, guard Guard, enterprise string, term QueryTerm, fact HRServiceFact) (bool, error) {
	if fact.InstanceID != guard.Principal().InstanceID || fact.EnterpriseID != enterprise ||
		fact.ObjectKind != "assignment" || fact.ObjectID != term.Assignment || fact.Day != term.CurrentDay {
		return false, nil
	}
	return HRServiceAllowed(ctx, guard, HRServiceAssignmentRead, HRServiceUse{Fact: fact})
}

func RequireHRService(ctx context.Context, guard Guard, action string, use HRServiceUse) error {
	ok, err := HRServiceAllowed(ctx, guard, action, use)
	if err != nil {
		return err
	}
	if !ok {
		return foundation.Fail(403, "ACCESS_DENIED", "当前职责未覆盖本次 HR 服务办理")
	}
	return nil
}

// HRServiceObject is resolved by M04 from the original employment and, for a
// term, its actual assignment. Its revision identifies the locked original
// even when no HR service responsibility has yet been registered.
type HRServiceObject struct {
	InstanceID, EnterpriseID, EmploymentID, AssignmentID, PersonID, EmployerID, Revision string
}

func (o HRServiceObject) Valid(instance string) bool {
	return foundation.ValidID(instance) && o.InstanceID == instance && foundation.ValidID(o.EnterpriseID) &&
		foundation.ValidID(o.EmploymentID) && (o.AssignmentID == "" || foundation.ValidID(o.AssignmentID)) &&
		foundation.ValidID(o.PersonID) && (o.EmployerID == "" || foundation.ValidID(o.EmployerID)) && foundation.ValidID(o.Revision)
}

// A registered point comes from the dated original. Unregistered is explicit:
// a missing directory or failed lookup cannot turn a transfer into a first assignment.
type HRServicePoint struct {
	Unregistered                bool
	AreaID, SubareaID, Revision string
}

func (p HRServicePoint) valid() bool {
	if p.Unregistered {
		return p.AreaID == "" && p.SubareaID == "" && p.Revision == ""
	}
	return foundation.ValidID(p.AreaID) && foundation.ValidID(p.Revision) &&
		(p.SubareaID == "" || foundation.ValidID(p.SubareaID) && p.SubareaID != p.AreaID)
}

// RequireHRServiceChange checks the original object and every actual party on
// one guard. M04 supplies its locked before/after facts for each affected
// effective segment, including the receiver after an exception is ended early.
// For delete-entry M04 has established the exact erroneous original and the
// successor after removal, including a confirmed unregistered outcome.
func RequireHRServiceChange(ctx context.Context, guard Guard, op, day string, object HRServiceObject, before, after HRServicePoint) error {
	denied := func() error {
		return foundation.Fail(403, "ACCESS_DENIED", "当前职责未覆盖该对象和本次 HR 服务指派或移交")
	}
	if !foundation.ValidDate(day) || !object.Valid(guard.Principal().InstanceID) || !before.valid() || !after.valid() {
		return denied()
	}
	objectAction, incoming := HRServiceObjectTransfer, "hrservice.transfer.in"
	switch op {
	case "first":
		if !before.Unregistered || after.Unregistered {
			return denied()
		}
		objectAction, incoming = HRServiceObjectRegister, "hrservice.assign"
	case "transfer":
		if before.Unregistered || after.Unregistered {
			return denied()
		}
	case "correct":
		if before.Unregistered && after.Unregistered {
			return denied()
		}
		objectAction = HRServiceObjectCorrect
		if before.Unregistered {
			incoming = "hrservice.assign"
		}
	case "end-exception":
		if before.Unregistered || object.AssignmentID == "" {
			return denied()
		}
	case "delete-entry":
		if before.Unregistered {
			return denied()
		}
	default:
		return denied()
	}
	d, err := guard.Decide(ctx, Intent{Kind: "hr-service-object", Action: objectAction,
		EnterpriseID: object.EnterpriseID, HRServiceObject: &object, Fields: []string{HRServiceAssignmentField}})
	if err != nil {
		return err
	}
	if !d.Allowed || !slices.Contains(d.ReadFields, HRServiceAssignmentField) {
		return denied()
	}
	check := func(action string, p HRServicePoint) error {
		id := p.AreaID
		if p.SubareaID != "" {
			id = p.SubareaID
		}
		return RequireHRService(ctx, guard, action, HRServiceUse{ReferenceDay: day, Fact: HRServiceFact{
			InstanceID: object.InstanceID, EnterpriseID: object.EnterpriseID, ObjectKind: "target", ObjectID: id,
			Revision: p.Revision, Day: day, AreaID: p.AreaID, SubareaID: p.SubareaID}})
	}
	if !before.Unregistered {
		if err := check("hrservice.transfer.out", before); err != nil {
			return err
		}
	}
	if !after.Unregistered {
		return check(incoming, after)
	}
	return nil
}
