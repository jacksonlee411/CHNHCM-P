package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"encoding/json"
)

type Access struct {
	RuleRead  bool `json:"ruleRead"`
	Group     bool `json:"group"`
	Assign    bool `json:"assign"`
	Calendar  bool `json:"calendar"`
	Read      bool `json:"read"`
	History   bool `json:"history,omitempty"`
	Run       bool `json:"run"`
	Configure bool `json:"configure"`
}
type Calendar struct {
	ID          string `json:"id"`
	Month       string `json:"month"`
	Basis       string `json:"basis"`
	Denominator int    `json:"denominator,omitempty"`
}
type CalendarCommand struct {
	Month string `json:"month"`
}
type DeskQuery struct {
	Passive                                bool
	Period, Assignment, Ref, Sort, Primary string
	Page, Size                             int
}
type TrialSummary struct {
	TrialRef
	Gross      string `json:"gross"`
	RecordedAt string `json:"recordedAt"`
}
type Term struct {
	Eligibility   []ElementDecision `json:"eligibility,omitempty"`
	PeriodOnly    bool              `json:"periodOnly,omitempty"`
	RunMembers    []string          `json:"runMembers,omitempty"`
	RunAllowed    bool              `json:"runAllowed"`
	CanAssign     bool              `json:"canAssign"`
	CombinedGross string            `json:"combinedGross,omitempty"`
	RecordNumber  int               `json:"recordNumber"`
	Primary       bool              `json:"primary"`
	CanRun        bool              `json:"canRun"`
	History       bool              `json:"history"`
	Issue         string            `json:"issue,omitempty"`
	Latest        *TrialSummary     `json:"latest,omitempty"`
	Sources       []Source          `json:"sources,omitempty"`
	Trials        []TrialSummary    `json:"trials,omitempty"`
	Blocker       *Source           `json:"blocker,omitempty"`

	Assignment string `json:"assignmentId"`
	Person     string `json:"personId"`
	Name       string `json:"name"`
	Number     string `json:"number"`
}
type Desk struct {
	Searchable  bool   `json:"searchable"`
	ShowHistory bool   `json:"showHistory"`
	Period      string `json:"period"`
	Page        int    `json:"page"`
	Total       int    `json:"total"`
	Keyword     string `json:"keyword"`

	Access
	Terms       []Term      `json:"terms"`
	Calendars   []PayPeriod `json:"calendars"`
	DefaultDate string      `json:"defaultEffectiveDate"`
}
type Mapping struct {
	Item      string `json:"item,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
	Revision  string `json:"revision"`
	From      string `json:"from"`
	Frequency string `json:"frequency"`
	Factor    int    `json:"factor"`
}
type MappingCommand struct {
	Component string `json:"componentId"`
	Purpose   string `json:"purpose"`
	Item      string `json:"item"`
	Delete    bool   `json:"delete,omitempty"`
	From      string `json:"from"`
	Frequency string `json:"frequency"`
	Factor    int    `json:"factor"`
	Expected  string `json:"expectedRevision"`
}
type MapComponent struct {
	PlanCode  string `json:"planCode"`
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Frequency string `json:"frequency"`
	Purpose   string `json:"purpose"`
}
type MappingWindow struct {
	Day     string   `json:"businessAt"`
	Mapping *Mapping `json:"mapping,omitempty"`
}
type MappingSetup struct {
	DefaultDate string          `json:"defaultEffectiveDate"`
	Components  []MapComponent  `json:"components"`
	Records     []Mapping       `json:"records"`
	History     []Mapping       `json:"history"`
	Changes     []SetupChange   `json:"changes"`
	Coverage    []MappingWindow `json:"coverage"`
}
type Source struct {
	Bonus        *BonusBasis `json:"bonus,omitempty"`
	Stream       string      `json:"sourceId,omitempty"`
	Name         string      `json:"name,omitempty"`
	OriginalFrom string      `json:"originalFrom"`
	Component    string      `json:"componentId"`
	Purpose      string      `json:"purpose"`
	Mappings     []Mapping   `json:"mappings"`
	foundation.Period
	Version   int64    `json:"version"`
	ID        string   `json:"deliveryId"`
	Award     string   `json:"awardId"`
	Revision  string   `json:"revision"`
	Frequency string   `json:"frequency"`
	Amount    string   `json:"amount"`
	Action    string   `json:"action"`
	State     string   `json:"state"`
	Issue     string   `json:"issue,omitempty"`
	Adoption  string   `json:"adoptionId,omitempty"`
	Mapping   *Mapping `json:"mapping,omitempty"`
}
type TermState struct {
	Head     int64 `json:"head"`
	Received int64 `json:"received"`
	Adopted  int64 `json:"adopted"`
	PeriodSources
}
type PeriodSources struct {
	Sources []Source   `json:"sources"`
	Trials  []TrialRef `json:"trials"`
	History bool       `json:"history"`
}
type TrialRef struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Month  string `json:"month"`
}
type AllowanceBasis struct {
	Source           string `json:"sourceId"`
	Name             string `json:"name"`
	Mode             string `json:"mode"`
	Entitlement      string `json:"entitlement"`
	Month            string `json:"entitlementMonth"`
	PlanRevision     string `json:"planRevision"`
	PlanSource       string `json:"planSource"`
	ScopeVersion     string `json:"scopeVersion"`
	AssignmentSource string `json:"assignmentSource"`
}
type TimeBasis struct {
	Revision string `json:"revision"`
	Adoption string `json:"adoptionId"`
	Kind     string `json:"kind"`
	Days     int    `json:"days"`
}

// BonusBasis identifies the M09 grant adopted by this immutable payroll line.
type BonusBasis struct {
	Revision      string `json:"revisionId,omitempty"`
	Withdrawn     bool   `json:"withdrawn,omitempty"`
	Assignment    string `json:"assignmentId"`
	ID            string `json:"grantId"`
	Cycle         string `json:"cycleId"`
	Line          string `json:"lineId"`
	RosterVersion int    `json:"rosterVersion"`
	Name          string `json:"name"`
	Cents         int64  `json:"amountCents"`
}

type CalculationOriginal struct {
	// Derived from the exact input and original entitlement for internal
	// processing only. It is neither a new adoption nor a response field.
	OverriddenAllowance string `json:"-"`
	ProgramRevision     string `json:"programRevision"`
	Element             string `json:"elementId"`
	Instance            string `json:"instanceId"`
	InputRevision       string `json:"inputRevision,omitempty"`
	FullQuantity        string `json:"fullQuantity,omitempty"`
	Quantity            string `json:"quantity,omitempty"`
	FullBasis           string `json:"fullBasis,omitempty"`
	PartBasis           string `json:"partBasis,omitempty"`
	Coverage            string `json:"coverage,omitempty"`
	Unrounded           string `json:"unrounded"`
	BasisOriginalLines  []int  `json:"basisOriginalLines,omitempty"`
}

// The original reader supplies this link from immutable revisions.
func (v *CalculationOriginal) UnmarshalJSON(data []byte) error {
	type original CalculationOriginal
	var stored struct {
		original
		Allowance string `json:"overriddenAllowance"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return err
	}
	*v = CalculationOriginal(stored.original)
	v.OverriddenAllowance = stored.Allowance
	return nil
}

type BenefitDeduction struct {
	Cost               string `json:"costId"`
	SourceRevision     string `json:"sourceRevision"`
	Enrollment         string `json:"enrollmentId"`
	EnrollmentRevision string `json:"enrollmentRevision"`
	Assignment         string `json:"assignmentId"`
	AssignmentSource   string `json:"assignmentSource"`
	Person             string `json:"personId"`
	Month              string `json:"month"`
	Purpose            string `json:"purpose"`
	BusinessAt         string `json:"businessAt"`
	Cents              int64  `json:"personalCents"`
	Receipt            string `json:"sourceReceiptId"`
	Adoption           string `json:"adoptionId"`
}

type Line struct {
	Bonus         *BonusBasis          `json:"bonus,omitempty"`
	DisplayAmount string               `json:"displayAmount,omitempty"`
	Time          *TimeBasis           `json:"time,omitempty"`
	ResultItem    string               `json:"resultItem,omitempty"`
	ResultName    string               `json:"resultItemName,omitempty"`
	OriginalLine  int                  `json:"originalLine,omitempty"`
	Calculation   *CalculationOriginal `json:"calculation,omitempty"`
	Benefit       *BenefitDeduction    `json:"benefit,omitempty"`
	Allowance     *AllowanceBasis      `json:"allowance,omitempty"`
	Member        *MemberBasis         `json:"member,omitempty"`
	foundation.Period
	Award            string   `json:"awardId"`
	Revision         string   `json:"revision"`
	Delivery         string   `json:"deliveryId"`
	Adoption         string   `json:"adoptionId"`
	Version          int64    `json:"version"`
	Component        string   `json:"componentId"`
	Currency         string   `json:"currency"`
	Unit             string   `json:"unit"`
	Frequency        string   `json:"frequency"`
	Amount           string   `json:"amount"`
	Applied          []string `json:"appliedSteps"`
	Mapping          Mapping  `json:"mapping"`
	Covered          int      `json:"covered"`
	Exact            string   `json:"exact"`
	sourceRestricted bool
}

// HideSource removes the quantities and other operands from a response copy.
// The complete line used by persistence and replay never calls this method.
func (line Line) SourceRestricted() bool { return line.sourceRestricted }

func (line *Line) HideSource() {
	line.sourceRestricted = true
	line.Time = nil
	line.Calculation = nil
	line.Benefit = nil
	line.Allowance = nil
	line.Award, line.Revision, line.Delivery, line.Adoption, line.Component = "", "", "", "", ""
	if line.Member != nil {
		member := *line.Member
		member.Calendar.Calendar.Denominator = 0
		member.Calendar.Days = nil
		member.Calendar.ExcludedElements = nil
		line.Member = &member
	}
}

func (line Line) MarshalJSON() ([]byte, error) {
	type originalLine Line
	if !line.sourceRestricted {
		return json.Marshal(originalLine(line))
	}
	return json.Marshal(struct {
		originalLine
		Amount    *string  `json:"amount,omitempty"`
		Exact     *string  `json:"exact,omitempty"`
		Days      *int     `json:"covered,omitempty"`
		Steps     []string `json:"appliedSteps,omitempty"`
		Map       *Mapping `json:"mapping,omitempty"`
		Award     *string  `json:"awardId,omitempty"`
		Revision  *string  `json:"revision,omitempty"`
		Delivery  *string  `json:"deliveryId,omitempty"`
		Adoption  *string  `json:"adoptionId,omitempty"`
		Version   *int64   `json:"version,omitempty"`
		Unit      *string  `json:"unit,omitempty"`
		Frequency *string  `json:"frequency,omitempty"`
		Component *string  `json:"componentId,omitempty"`
	}{originalLine: originalLine(line)})
}

// AttributionSegment records every applicable share, including intervals without an earning line.
type AttributionSegment struct {
	BonusGrant       string `json:"bonusGrantId,omitempty"`
	CalendarRevision string `json:"calendarRevision,omitempty"`
	foundation.Period
	Payer              string `json:"payerId"`
	Definition         string `json:"definitionId"`
	Group              string `json:"groupId"`
	Membership         string `json:"membershipRevision"`
	GroupRevision      string `json:"groupRevision"`
	DefinitionRevision string `json:"definitionRevision"`
	Percent            string `json:"percent"`
}

// ElementDecision is the original qualification of one recurring component on one pay share.
type ElementDecision struct {
	foundation.Period
	Membership       string `json:"membershipRevision"`
	GroupRevision    string `json:"groupRevision"`
	Group            string `json:"groupId"`
	CalendarRevision string `json:"calendarRevision"`
	Selection        string `json:"selection"`
	SelectionName    string `json:"selectionName"`
	Inherited        bool   `json:"inherited"`
	Component        string `json:"componentId"`
	Name             string `json:"name"`
	Mapping          string `json:"mappingRevision,omitempty"`
	Outcome          string `json:"outcome"`
	Source           string `json:"sourceId,omitempty"`
	Award            string `json:"awardId,omitempty"`
	Revision         string `json:"revision,omitempty"`
	Delivery         string `json:"deliveryId,omitempty"`
	Version          int64  `json:"version,omitempty"`
	Received         bool   `json:"received,omitempty"`
	Adoption         string `json:"adoptionId,omitempty"`
}

type CalculationDecision struct {
	foundation.Period
	ProgramRevision       string `json:"programRevision"`
	Element               string `json:"elementId"`
	ResultItem            string `json:"resultItem"`
	ResultName            string `json:"resultItemName"`
	Calendar              string `json:"calendarId"`
	CalendarRevision      string `json:"calendarRevision"`
	Payer                 string `json:"payerId"`
	Definition            string `json:"definitionId"`
	Group                 string `json:"groupId"`
	GroupRevision         string `json:"-"`
	Input                 string `json:"inputId,omitempty"`
	InputRevision         string `json:"inputRevision,omitempty"`
	Outcome               string `json:"outcome"`
	AdoptedAmountAffected bool   `json:"adoptedAmountAffected,omitempty"`
}

type Trial struct {
	Eligibility          []ElementDecision     `json:"eligibility,omitzero"`
	CalculationDecisions []CalculationDecision `json:"calculationDecisions,omitempty"`
	CalculationDigest    string                `json:"calculationDigest,omitempty"`
	// CanCancel is a current capability on a requested detail view. It is never stored in an original.
	CanCancel          bool                 `json:"canCancel,omitempty"`
	Attributions       []AttributionSegment `json:"attributions,omitempty"`
	AttendanceRevision string               `json:"attendanceRevision,omitempty"`
	AbsenceRevision    string               `json:"absenceRevision,omitempty"`
	AllowanceWindows   *[]foundation.Period `json:"allowanceWindows,omitempty"`
	AllowanceVersions  map[string]int64     `json:"allowanceVersions,omitempty"`
	PeriodID           string               `json:"periodId"`
	CalendarID         string               `json:"calendarId"`
	Item               string               `json:"item"`
	Submission         string               `json:"submissionId"`
	Watermark          int64                `json:"watermark"`
	TrialRef
	Assignment       string   `json:"assignmentId"`
	Person           string   `json:"personId"`
	Allocation       string   `json:"allocationId"`
	AssignmentSource string   `json:"assignmentSource"`
	Employer         string   `json:"employerId"`
	Calendar         Calendar `json:"calendar"`
	CalendarName     string   `json:"calendarName"`
	Rule             string   `json:"rule"`
	Lines            []Line   `json:"lines"`
	Gross            string   `json:"gross"`
}
type Receive struct {
	Source   string `json:"sourceId,omitempty"`
	Version  int64  `json:"version"`
	Delivery string `json:"deliveryId"`
}
type TrialBatch struct {
	Period      string   `json:"periodId"`
	Assignments []string `json:"assignments"`
}

type ComparedPayrollLine struct {
	Trial         string `json:"trialId"`
	OriginalLine  int    `json:"originalLine"`
	ResultItem    string `json:"resultItem"`
	ResultName    string `json:"resultItemName"`
	DisplayAmount string `json:"displayAmount"`
	Adoption      string `json:"adoptionId,omitempty"`
	Input         string `json:"inputId,omitempty"`
	InputRevision string `json:"inputRevision,omitempty"`
}

type PayrollLineDifference struct {
	Change     string               `json:"change"`
	Before     *ComparedPayrollLine `json:"before,omitempty"`
	Current    *ComparedPayrollLine `json:"current,omitempty"`
	Difference string               `json:"difference,omitempty"`
}

type PayrollTrialComparison struct {
	Previous   string                  `json:"previousTrialId"`
	Current    string                  `json:"currentTrialId"`
	Rows       []PayrollLineDifference `json:"rows"`
	Difference string                  `json:"difference,omitempty"`
}
type TrialLookup uint8

const (
	OriginalTrial TrialLookup = iota
	TrialWithActions
	RefreshTrialActions
	CancelTrial
	TrialByRequest
)

type Service interface {
	GroupRuns
	Settlements
	OnceInputService
	CalculationService
	BatchReceipt(context.Context, foundation.Credentials, string) ([]Trial, error)
	RunBatch(context.Context, foundation.Credentials, TrialBatch, string) ([]Trial, error)
	GroupService
	Menu(context.Context, foundation.Credentials, string) (Access, error)
	Desk(context.Context, foundation.Credentials, DeskQuery) (Desk, error)
	Calendar(context.Context, foundation.Credentials, CalendarCommand) (PayPeriod, error)
	MappingSetup(context.Context, foundation.Credentials, string, string, []string) (MappingSetup, error)
	Map(context.Context, foundation.Credentials, string, MappingCommand) (Mapping, error)
	State(context.Context, foundation.Credentials, string, string) (TermState, error)
	Receive(context.Context, foundation.Credentials, string, *Receive) (TermState, error)
	Run(context.Context, foundation.Credentials, string, string, string) (Trial, error)
	ReplayTrial(context.Context, foundation.Credentials, string) (Trial, error)
	ReadTrial(context.Context, foundation.Credentials, string, TrialLookup) (Trial, error)
	TrialReceipt(context.Context, foundation.Credentials, string) (Trial, error)
	CompareTrials(context.Context, foundation.Credentials, string, string) (PayrollTrialComparison, *Trial, error)
}
