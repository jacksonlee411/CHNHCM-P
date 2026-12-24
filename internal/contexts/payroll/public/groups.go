package public

import (
	"context"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type PayPeriod struct {
	ID    string `json:"id"`
	Month string `json:"month"`
}

type Definition struct {
	ID        string `json:"id,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Expected  string `json:"expectedVersion,omitempty"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	From      string `json:"from"`
	Frequency string `json:"frequency"`
	Currency  string `json:"currency"`
	RunType   string `json:"runType"`
	Rule      string `json:"rule,omitempty"`
	Delete    bool   `json:"delete,omitempty"`
}
type GroupInput struct {
	Definition  string `json:"definitionId,omitempty"`
	Eligibility string `json:"eligibility,omitempty"`
	ID          string `json:"id,omitempty"`
	Expected    string `json:"expectedVersion,omitempty"`
	From        string `json:"from"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Employer    string `json:"employerId"`
	BU          string `json:"bu,omitempty"`
	Location    string `json:"location,omitempty"`
	Basis       string `json:"basis"`
	PayDay      int    `json:"payDay"`
	Delete      bool   `json:"delete,omitempty"`
}

// PayerAdoption is M10's frozen reference to the M02 entity and purpose used for payment.
type PayerAdoption struct {
	f.Period
	EntityName     string   `json:"entityName,omitempty"`
	EntityVersion  string   `json:"entityVersion"`
	EntityRevision string   `json:"entityRevision"`
	PurposeVersion string   `json:"purposeVersion"`
	Declaration    string   `json:"declaration"`
	Bindings       []string `json:"bindings"`
}
type Group struct {
	GroupInput
	Revision           string          `json:"revision"`
	DefinitionName     string          `json:"definitionName"`
	DefinitionRevision string          `json:"definitionRevision"`
	EmployerName       string          `json:"employerName"`
	Legal              []PayerAdoption `json:"legal"`
}
type CalendarInput struct {
	Group            string    `json:"groupId"`
	Month            string    `json:"month"`
	PayDate          string    `json:"payDate"`
	Adjustment       string    `json:"adjustment,omitempty"`
	Expected         string    `json:"expectedVersion,omitempty"`
	Delete           bool      `json:"delete,omitempty"`
	ExcludedElements *[]string `json:"excludedElements,omitempty"`
}
type MemberCalendar struct {
	Unchanged bool `json:"unchanged,omitempty"`
	Calendar
	Period           string   `json:"periodId"`
	Revision         string   `json:"revision"`
	Group            string   `json:"groupId"`
	GroupRevision    string   `json:"groupRevision"`
	PayDate          string   `json:"payDate"`
	Adjustment       string   `json:"adjustment,omitempty"`
	Days             []string `json:"days,omitempty"`
	Deleted          bool     `json:"deleted,omitempty"`
	ExcludedElements []string `json:"excludedElements,omitempty"`
}
type EligibilityChoice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	From  string `json:"from,omitempty"`
	Until string `json:"until,omitempty"`
}

type Share struct {
	Eligibility string `json:"eligibility,omitempty"`
	Group       string `json:"groupId"`
	Percent     string `json:"percent"`
}
type MembershipInput struct {
	Expected string  `json:"expectedVersion,omitempty"`
	From     string  `json:"from"`
	Basis    string  `json:"basis,omitempty"`
	Correct  bool    `json:"correct,omitempty"`
	Shares   []Share `json:"shares"`
}
type AssignedShare struct {
	Share
	GroupRevision string          `json:"groupRevision"`
	Employer      string          `json:"employerId"`
	Legal         []PayerAdoption `json:"legal"`
}
type Membership struct {
	RecordNumber int             `json:"recordNumber"`
	Assignment   string          `json:"assignmentId"`
	Source       string          `json:"assignmentSource"`
	Revision     string          `json:"revision"`
	From         string          `json:"from"`
	Basis        string          `json:"basis"`
	Shares       []AssignedShare `json:"shares"`
}
type SetupChange struct {
	Operation  string `json:"operation"`
	Target     string `json:"target"`
	Revision   string `json:"revision"`
	Operator   string `json:"operator"`
	RecordedAt string `json:"recordedAt"`
}
type Setup struct {
	EligibilityChoices []EligibilityChoice `json:"eligibilityChoices"`
	Definitions        []Definition        `json:"definitions"`
	CreateGroup        bool                `json:"canCreateGroup"`
	ManageDefinitions  bool                `json:"manageDefinitions"`
	EditableGroups     []string            `json:"editableGroups"`
	CalendarGroups     []string            `json:"calendarGroups"`
	Changes            []SetupChange       `json:"changes"`
	DefaultDate        string              `json:"defaultEffectiveDate"`
	Groups             []Group             `json:"groups"`
	Calendars          []MemberCalendar    `json:"calendars"`
	Memberships        []Membership        `json:"memberships"`
	AssignmentFrom     string              `json:"assignmentFrom,omitempty"`
	Employer           string              `json:"employerId,omitempty"`
}
type MemberBasis struct {
	Processing       *Definition     `json:"processing,omitempty"`
	Membership       string          `json:"membershipRevision"`
	Reason           string          `json:"selectionBasis"`
	AssignmentSource string          `json:"assignmentSource"`
	Group            Group           `json:"group"`
	Calendar         MemberCalendar  `json:"calendar"`
	Percent          string          `json:"percent"`
	Legal            []PayerAdoption `json:"legal"`
}
type GroupService interface {
	SaveDefinition(context.Context, f.Credentials, string, Definition) (Definition, error)
	Setup(context.Context, f.Credentials, string) (Setup, error)
	SetupReceipt(context.Context, f.Credentials, string) (SetupChange, error)
	SaveGroup(context.Context, f.Credentials, string, GroupInput) (Group, error)
	PublishCalendar(context.Context, f.Credentials, string, CalendarInput) (MemberCalendar, error)
	// AssignGroup hands the immutable answer to a non-blocking application
	// receiver once after commit. A replay retains read protection at handoff.
	AssignGroup(context.Context, f.Credentials, string, string, MembershipInput, func(Membership) bool) error
}
