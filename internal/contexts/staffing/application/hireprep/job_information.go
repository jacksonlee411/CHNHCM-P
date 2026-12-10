package hireprep

import (
	"context"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type LocationRef struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Source   string `json:"sourceVersion,omitempty"`
	Revision string `json:"revision,omitempty"`
}

type LeaveImpact struct {
	RelationSummary
	Contracts          []LeaveContract `json:"contracts,omitempty"`
	CanManageContracts bool            `json:"canManageContracts,omitempty"`
}

type LeaveContract struct {
	ContractRef
	Number string `json:"number"`
}

type LocationChange struct {
	BusinessDate     string        `json:"businessDate"`
	Location         string        `json:"location"`
	ExpectedSource   string        `json:"expectedSourceVersion"`
	ExpectedRevision string        `json:"expectedRevision,omitempty"`
	Insert           bool          `json:"insert,omitempty"`
	Requires         *RequiredFact `json:"requires,omitempty"`
}

type LocationEvidence struct {
	Replaced *LocationRef        `json:"replaced,omitempty"`
	Reason   string              `json:"reason"`
	Before   *LocationRef        `json:"before,omitempty"`
	After    LocationRef         `json:"after"`
	Legal    []org.LegalAdoption `json:"legal"`
}

type Revision struct {
	Operator   string `json:"operator"`
	ID         string `json:"id"`
	Actor      string `json:"actor"`
	RecordedAt string `json:"recordedAt"`
}

type State struct {
	Handover     bool      `json:"handover,omitempty"`
	Position     string    `json:"position,omitempty"`
	PositionName string    `json:"positionName,omitempty"`
	Grade        *GradeRef `json:"grade,omitempty"`
	DepartmentID string    `json:"departmentId"`
	JobID        string    `json:"jobId"`
	f.Period
	Department string       `json:"department"`
	Job        string       `json:"job"`
	Location   *LocationRef `json:"location,omitempty"`
	Seats      int          `json:"seats"`
}

type AssignmentView struct {
	EffectiveDates      []string       `json:"effectiveDates"`
	CanAddRecord        bool           `json:"canAddRecord"`
	CanInsertRecord     bool           `json:"canInsertRecord"`
	FutureTerm          bool           `json:"futureTerm,omitempty"`
	CanReadContracts    bool           `json:"canReadContracts"`
	CanReadHRService    bool           `json:"canReadHrService,omitempty"`
	CanRecordDuty       bool           `json:"canRecordDuty"`
	CanVerifyDuty       bool           `json:"canVerifyDuty"`
	CanHandover         bool           `json:"canHandover"`
	LastActive          string         `json:"lastActive,omitempty"`
	CanEnd              bool           `json:"canEnd"`
	CanLeave            bool           `json:"canLeave"`
	Managers            []ManagerFact  `json:"managers"`
	CanSetManager       bool           `json:"canSetManager"`
	CanRecordGrade      bool           `json:"canRecordGrade"`
	CanPromote          bool           `json:"canPromote"`
	Probation           ProbationState `json:"probation"`
	CanStartProbation   bool           `json:"canStartProbation"`
	CanConfirm          bool           `json:"canConfirm"`
	CanAddSecondary     bool           `json:"canAddSecondary"`
	CanAddParallel      bool           `json:"canAddParallel"`
	RelationshipPrimary bool           `json:"relationshipPrimary"`
	f.Period
	EmployerName      string   `json:"employerName"`
	Relationship      string   `json:"relationship"`
	Name              string   `json:"name"`
	Number            string   `json:"number"`
	Person            string   `json:"person"`
	Assignment        string   `json:"assignment"`
	Employment        string   `json:"employment"`
	RecordNumber      int      `json:"recordNumber"`
	PrimaryJob        bool     `json:"primaryJob"`
	SourceVersion     string   `json:"sourceVersion"`
	BusinessAt        string   `json:"businessAt"`
	State             *State   `json:"state,omitempty"`
	Actions           []Action `json:"actions"`
	CanTransfer       bool     `json:"canTransfer"`
	CanChangeLocation bool     `json:"canChangeLocation"`
}
type LocationSearch struct {
	BusinessDate string `json:"businessDate"`
	Search       string `json:"search,omitempty"`
	Page         int    `json:"page"`
}
type AssignmentQuery struct {
	Anchor     string `json:"anchor,omitempty"`
	BusinessAt string `json:"businessAt,omitempty"`
	Department string `json:"department,omitempty"`
	Person     string `json:"person,omitempty"`
	Ref        string `json:"ref,omitempty"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	Sort       string `json:"sort,omitempty"`
}
type DirectorySelection struct {
	All     bool     `json:"all"`
	IDs     []string `json:"ids"`
	Version string   `json:"version,omitempty"`
}
type DirectorySelectionResult struct {
	Version string `json:"version"`
	Count   int    `json:"count"`
	Changed bool   `json:"changed"`
}
type PersonnelQuery struct {
	DirectOnly bool                `json:"directOnly,omitempty"`
	Selection  *DirectorySelection `json:"selection,omitempty"`
	Anchor     string              `json:"anchor,omitempty"`
	Department string              `json:"department,omitempty"`
	Primary    string              `json:"primary,omitempty"`
	Ref        string              `json:"ref,omitempty"`
	Page       int                 `json:"page"`
	PageSize   int                 `json:"pageSize"`
	Sort       string              `json:"sort,omitempty"`
}
type PersonnelRow struct {
	ID         string       `json:"id"`
	Person     string       `json:"person"`
	Name       string       `json:"name"`
	Number     string       `json:"number"`
	Historical bool         `json:"historical,omitempty"`
	Assignment *EmployeeRow `json:"assignment,omitempty"`
	Future     bool         `json:"future,omitempty"`
}
type PersonnelDirectory struct {
	CanListAssignments bool                      `json:"canListAssignments"`
	Selection          *DirectorySelectionResult `json:"selection,omitempty"`
	Navigation         *AssignmentNav            `json:"navigation,omitempty"`
	Rows               []PersonnelRow            `json:"rows"`
	Departments        []EmployeeDepartment      `json:"departments"`
	People             int                       `json:"people"`
	Assignments        int                       `json:"assignments"`
	Total              int                       `json:"total"`
	Keyword            string                    `json:"keyword"`
}
type EmployeeRow struct {
	PersonVersion  string `json:"-"`
	SourceVersion  string `json:"-"`
	Historical     bool   `json:"-"`
	ID             string `json:"id"`
	Person         string `json:"person"`
	Employment     string `json:"employment"`
	Name           string `json:"name"`
	Number         string `json:"number"`
	RecordNumber   int    `json:"recordNumber"`
	PrimaryJob     bool   `json:"primaryJob"`
	Department     string `json:"department"`
	DepartmentName string `json:"departmentName"`
	JobName        string `json:"jobName"`
	PositionName   string `json:"positionName,omitempty"`
	f.Period
}
type EmployeeDepartment struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}
type AssignmentLink struct {
	Person     string `json:"person"`
	Assignment string `json:"assignment,omitempty"`
}
type AssignmentNav struct {
	Position int             `json:"position"`
	Previous *AssignmentLink `json:"previous,omitempty"`
	Next     *AssignmentLink `json:"next,omitempty"`
}
type EmployeeDirectory struct {
	CanListAssignments bool                      `json:"-"`
	Selection          *DirectorySelectionResult `json:"-"`
	Navigation         *AssignmentNav            `json:"navigation,omitempty"`
	Rows               []EmployeeRow             `json:"rows"`
	Departments        []EmployeeDepartment      `json:"departments"`
	Assignments        int                       `json:"-"`
	People             int                       `json:"people"`
	Total              int                       `json:"total"`
	BusinessAt         string                    `json:"businessAt"`
	Keyword            string                    `json:"keyword"`
}
type TransferArrangementQuery struct {
	BusinessDate string `json:"businessDate"`
	Position     string `json:"position,omitempty"`
}
type TransferSearch struct {
	Job          string `json:"job,omitempty"`
	BusinessDate string `json:"businessDate"`
	Page         int    `json:"page"`
	Search       string `json:"search,omitempty"`
	Kind         string `json:"kind"`
	Department   string `json:"department,omitempty"`
}
type JobInformation interface {
	DutySources(context.Context, f.Credentials, string) (DutySources, error)
	ReceiveDuty(context.Context, f.Credentials, string, string, DutyObservation) (DutyEvidence, error)
	RecordDuty(context.Context, f.Credentials, string, string, DutyCommand) (Receipt, error)
	SuccessionOptions(context.Context, f.Credentials, string, SuccessionSearch) ([]SuccessionOption, error)
	TransferArrangement(context.Context, f.Credentials, string, TransferArrangementQuery) (ArrangementMode, error)
	ExitAssignment(context.Context, f.Credentials, string, string, bool, ExitCommand) (Receipt, error)
	LeaveImpact(context.Context, f.Credentials, string, string, string) (LeaveImpact, error)
	SetManager(context.Context, f.Credentials, string, string, ManagerCommand) (Receipt, error)
	RecordPromotion(context.Context, f.Credentials, string, string, string, string, PromotionCommand) (Receipt, error)
	GradeOptions(context.Context, f.Credentials, string, GradeSearch) ([]GradeRef, error)
	ReconcileProbation(context.Context, f.Credentials, bool) (ProbationRepairReport, error)
	ReconcileT04(context.Context, f.Credentials, bool) (ProbationRepairReport, error)
	RecordProbation(context.Context, f.Credentials, string, string, string, ProbationCommand) (Receipt, error)
	ProbationDepartments(context.Context, f.Credentials, string, LocationSearch) ([]org.EligibleEntity, error)
	ProbationPredecessors(context.Context, f.Credentials, string, string) ([]PrecedingOption, error)
	AddSecondary(context.Context, f.Credentials, string, string, Secondary) (Receipt, error)
	SecondaryArrangement(context.Context, f.Credentials, string, SecondaryArrangementQuery) (ArrangementMode, error)
	SecondaryOptions(context.Context, f.Credentials, string, SecondaryOption) ([]org.EligibleEntity, error)
	TransferOptions(context.Context, f.Credentials, string, TransferSearch) ([]org.EligibleEntity, error)
	MaintainRecord(context.Context, f.Credentials, string, string, string, string, RecordMaintenance) (Receipt, error)
	CanListRegister(context.Context, f.Credentials) (bool, error)
	ListRegister(context.Context, f.Credentials, RegisterQuery) (RegisterResult, error)
	PersonnelDirectory(context.Context, f.Credentials, PersonnelQuery) (PersonnelDirectory, error)
	CanListAssignments(context.Context, f.Credentials) (bool, error)
	ListAssignments(context.Context, f.Credentials, AssignmentQuery) (EmployeeDirectory, error)
	AssignmentInfo(context.Context, f.Credentials, string, string, string) (AssignmentView, error)
	LocationOptions(context.Context, f.Credentials, string, LocationSearch) ([]LocationRef, error)
	ChangeLocation(context.Context, f.Credentials, string, string, string, LocationChange) (Receipt, error)
}
