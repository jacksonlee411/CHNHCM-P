package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

type CalculationRounding struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Stage     string `json:"stage"`
	Direction string `json:"direction"`
	Places    int    `json:"places"`
}

type CalculationBand struct {
	From  string `json:"from"`
	Until string `json:"until,omitempty"`
	Rate  string `json:"rate"`
}

type CalculationReference struct {
	Element string `json:"elementId"`
	Scope   string `json:"scope"`
}

// CalculationElement is ordered by its position in the program's Elements.
type CalculationElement struct {
	ID              string                 `json:"id"`
	Code            string                 `json:"code"`
	Name            string                 `json:"name"`
	Method          string                 `json:"method"`
	SourceComponent string                 `json:"sourceComponentId,omitempty"`
	Unit            string                 `json:"unit,omitempty"`
	QuantityKind    string                 `json:"quantityKind,omitempty"`
	Proration       string                 `json:"proration"`
	Amount          string                 `json:"amount,omitempty"`
	Rate            string                 `json:"rate,omitempty"`
	Percent         string                 `json:"percent,omitempty"`
	Minimum         string                 `json:"minimum,omitempty"`
	Maximum         string                 `json:"maximum,omitempty"`
	Months          []int                  `json:"months,omitempty"`
	Rounding        string                 `json:"roundingId,omitempty"`
	Bases           []CalculationReference `json:"bases,omitempty"`
	Bands           []CalculationBand      `json:"bands,omitempty"`
}

type CalculationProgramData struct {
	Definition string                `json:"definitionId"`
	From       string                `json:"from,omitempty"`
	Elements   []CalculationElement  `json:"elements,omitempty"`
	Rounding   []CalculationRounding `json:"roundingRules,omitempty"`
}

type CalculationProgram struct {
	SourceRevision string `json:"sourceRevision,omitempty"`
	Operator       string `json:"operator,omitempty"`
	ID             string `json:"id"`
	Revision       string `json:"revision"`
	Predecessor    string `json:"previousRevision,omitempty"`
	Until          string `json:"until,omitempty"`
	Deleted        bool   `json:"deleted,omitempty"`
	RecordedAt     string `json:"recordedAt"`
	CalculationProgramData
}

type CalculationProgramCommand struct {
	ID                     string `json:"id,omitempty"`
	Expected               string `json:"expectedRevision,omitempty"`
	Action                 string `json:"action"`
	SourceRevision         string `json:"sourceRevision,omitempty"`
	CalculationProgramData `json:",inline"`
	// LegacyDelete is only for comparing a previously accepted request.
	LegacyDelete *bool `json:"-"`
}

type CalculationDefinitionQuery struct {
	BusinessAt, Search string
	Page, Size         int
}

type CalculationDefinitionOption struct {
	Definition string `json:"definitionId"`
	Code       string `json:"code"`
	Name       string `json:"name"`
}

type CalculationDefinitionOptions struct {
	Items []CalculationDefinitionOption `json:"items"`
	Page  int                           `json:"page"`
	Total int                           `json:"total"`
}

type CalculationRuleActionQuery struct {
	Definition, BusinessAt, From, Action, SourceRevision string
}

type RuleSourceComponent struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	PlanCode string `json:"planCode"`
	Purpose  string `json:"purpose"`
}

type CalculationRuleActionPreview struct {
	SourceComponents *[]RuleSourceComponent `json:"sourceComponents,omitempty"`
	Allowed          bool                   `json:"allowed"`
	DefaultDate      string                 `json:"defaultEffectiveDate,omitempty"`
	ProgramID        string                 `json:"programId,omitempty"`
	ExpectedRevision string                 `json:"expectedRevision,omitempty"`
}

type CalculationRuleReceipt struct {
	Request string             `json:"requestId"`
	Result  CalculationProgram `json:"result"`
}

type PayerCalculationPreview struct {
	Target        PayerCalculationOption `json:"target"`
	Allowed       bool                   `json:"allowed"`
	AllowedValues []bool                 `json:"allowedValues,omitempty"`
	Expected      string                 `json:"expectedRevision,omitempty"`
	DefaultDate   string                 `json:"defaultEffectiveDate,omitempty"`
}

type PayerCalculationChanges struct {
	Items []PayerCalculationOption `json:"items"`
}

type PayerCalculationReceipt struct {
	Request string                 `json:"requestId"`
	Result  PayerCalculationOption `json:"result"`
}

type CalendarExclusionChoice struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Program  string `json:"programId"`
	Revision string `json:"revision"`
	From     string `json:"from"`
	Until    string `json:"until"`
	Editable bool   `json:"editable"`
}

type CalendarExclusionChoices struct {
	Expected string                    `json:"expectedVersion,omitempty"`
	Excluded []string                  `json:"excludedElements"`
	Items    []CalendarExclusionChoice `json:"items"`
}

type PayerCalculationOption struct {
	Operator            string `json:"operator,omitempty"`
	Action              string `json:"action,omitempty"`
	SourceRevision      string `json:"sourceRevision,omitempty"`
	Payer               string `json:"payerId"`
	From                string `json:"from"`
	Revision            string `json:"revision,omitempty"`
	Predecessor         string `json:"previousRevision,omitempty"`
	RecordedAt          string `json:"recordedAt,omitempty"`
	EligibilityOverride bool   `json:"eligibilityOverride"`
	Deleted             bool   `json:"deleted,omitempty"`
}

type PayerCalculationCommand struct {
	From                string `json:"from,omitempty"`
	Expected            string `json:"expectedRevision,omitempty"`
	EligibilityOverride *bool  `json:"eligibilityOverride,omitempty"`
	Delete              bool   `json:"delete,omitempty"`
}

type PayerCalculationChoiceQuery struct {
	BusinessAt, Payer, Search string
	Page, Size                int
}

type PayerCalculationChoice struct {
	Payer string `json:"payerId"`
	Name  string `json:"name"`
}

type PayerCalculationChoices struct {
	Items []PayerCalculationChoice `json:"items"`
	Page  int                      `json:"page"`
	Total int                      `json:"total"`
}

type OnceInputTarget struct {
	Assignment string `json:"assignmentId"`
	Period     string `json:"periodId"`
	Calendar   string `json:"calendarId"`
	Element    string `json:"elementId"`
	BusinessAt string `json:"businessAt"`
}

type OnceInputValue struct {
	Amount string `json:"amount,omitempty"`
	Rate   string `json:"rate,omitempty"`
	Units  string `json:"units,omitempty"`
	Unit   string `json:"unit,omitempty"`
}

type OnceInputData struct {
	Target         OnceInputTarget `json:"target,omitzero"`
	Directive      string          `json:"directive,omitempty"`
	Value          *OnceInputValue `json:"value,omitempty"`
	OverrideTarget string          `json:"overrideTarget,omitempty"`
	StopUntil      string          `json:"stopUntil,omitempty"`
}

type OnceInputSubmission struct {
	EntryKey      string `json:"entryKey"`
	OnceInputData `json:",inline"`
}

type OnceInputCorrection struct {
	Expected      string `json:"expectedRevision"`
	OnceInputData `json:",inline"`
}

type OnceInput struct {
	ID                  string   `json:"id"`
	Revision            string   `json:"revision"`
	Predecessor         string   `json:"previousRevision,omitempty"`
	CalendarRevision    string   `json:"calendarRevision,omitempty"`
	UnitProgramID       string   `json:"unitProgramId,omitempty"`
	UnitProgramRevision string   `json:"unitProgramRevision,omitempty"`
	Withdrawn           bool     `json:"withdrawn"`
	Operator            string   `json:"operator,omitempty"`
	RecordedAt          string   `json:"recordedAt,omitempty"`
	Actions             []string `json:"actions,omitempty"`
	OnceInputData
}

type OnceInputQuery struct {
	Input, Period, Assignment, Calendar, Element string
	Page, Size                                   int
}

type OnceInputs struct {
	Items []OnceInput `json:"items"`
	Page  int         `json:"page"`
	Total int         `json:"total"`
}

type OnceInputAccess struct {
	Read    bool        `json:"read"`
	Submit  bool        `json:"submit"`
	Periods []PayPeriod `json:"periods"`
}

type OnceInputTargetQuery struct {
	Draft      *OnceInputCorrectionDraft `json:"draft,omitempty"`
	Input      string                    `json:"inputId,omitempty"`
	Expected   string                    `json:"expectedRevision,omitempty"`
	Period     string                    `json:"periodId"`
	BusinessAt string                    `json:"businessAt"`
	Directive  string                    `json:"directive"`
	StopUntil  *string                   `json:"stopUntil,omitempty"`
	Search     string                    `json:"search,omitempty"`
	Page       int                       `json:"page,omitempty"`
	Size       int                       `json:"pageSize,omitempty"`
}

type OnceInputCorrectionDraft struct {
	Value          *OnceInputValue `json:"value,omitempty"`
	OverrideTarget string          `json:"overrideTarget,omitempty"`
}

type OnceInputOverrideOption struct {
	OverrideTarget string `json:"overrideTarget"`
	Purpose        string `json:"purpose"`
	foundation.Period
	ValueForms []string `json:"valueForms,omitzero"`
	Units      []string `json:"units,omitempty"`
}

type OnceInputTargetOption struct {
	OverrideOptions []OnceInputOverrideOption `json:"overrideOptions,omitempty"`
	AvailableForms  []string                  `json:"availableForms,omitempty"`
	ChangedFields   []string                  `json:"changedFields,omitempty"`
	OnceInputTarget
	CalendarRevision string   `json:"calendarRevision"`
	AssignmentName   string   `json:"assignmentName"`
	CalendarName     string   `json:"calendarName"`
	ElementName      string   `json:"elementName"`
	Directives       []string `json:"directives"`
	ValueForms       []string `json:"valueForms,omitempty"`
	Units            []string `json:"units,omitempty"`
	OverrideTargets  []string `json:"overrideTargets,omitempty"`
}

type OnceInputTargets struct {
	Items []OnceInputTargetOption `json:"items"`
	Page  int                     `json:"page"`
	Total int                     `json:"total"`
}

type OnceInputBatchEntry struct {
	RequestID           string `json:"requestId"`
	OnceInputSubmission `json:",inline"`
}

type OnceInputBatch struct {
	Entries []OnceInputBatchEntry `json:"entries"`
}

type OnceInputBatchItem struct {
	RequestID string     `json:"requestId"`
	State     string     `json:"state"`
	Input     *OnceInput `json:"input,omitempty"`
	Code      string     `json:"code,omitempty"`
}

type OnceInputBatchReceipt struct {
	RequestID string               `json:"requestId"`
	Items     []OnceInputBatchItem `json:"items"`
}

type CalculationService interface {
	PreviewPayerCalculation(context.Context, foundation.Credentials, string, string, string) (PayerCalculationPreview, error)
	PayerCalculationChanges(context.Context, foundation.Credentials, string) (PayerCalculationChanges, error)
	PayerCalculationReceipt(context.Context, foundation.Credentials, string, string) (PayerCalculationReceipt, error)
	CalendarExclusionChoices(context.Context, foundation.Credentials, string, string) (CalendarExclusionChoices, error)
	CalculationDefinitionOptions(context.Context, foundation.Credentials, CalculationDefinitionQuery) (CalculationDefinitionOptions, error)
	PreviewCalculationRuleAction(context.Context, foundation.Credentials, CalculationRuleActionQuery) (CalculationRuleActionPreview, error)
	CalculationPrograms(context.Context, foundation.Credentials, string, string) ([]CalculationProgram, error)
	CalculationProgramRevision(context.Context, foundation.Credentials, string, string) (CalculationProgram, error)
	CalculationRuleReceipt(context.Context, foundation.Credentials, string) (CalculationRuleReceipt, error)
	SaveCalculationProgram(context.Context, foundation.Credentials, string, CalculationProgramCommand) (CalculationProgram, error)
	PayerCalculationChoices(context.Context, foundation.Credentials, PayerCalculationChoiceQuery) (PayerCalculationChoices, error)
	PayerCalculationOption(context.Context, foundation.Credentials, string, string) (PayerCalculationOption, error)
	PayerCalculationRevision(context.Context, foundation.Credentials, string, string) (PayerCalculationOption, error)
	SavePayerCalculationOption(context.Context, foundation.Credentials, string, string, PayerCalculationCommand) (PayerCalculationOption, error)
}

type OnceInputService interface {
	OnceInputAccess(context.Context, foundation.Credentials) (OnceInputAccess, error)
	OnceInputTargets(context.Context, foundation.Credentials, OnceInputTargetQuery) (OnceInputTargets, error)
	OnceInputs(context.Context, foundation.Credentials, OnceInputQuery) (OnceInputs, error)
	SubmitOnceInput(context.Context, foundation.Credentials, string, OnceInputSubmission) (OnceInput, error)
	CorrectOnceInput(context.Context, foundation.Credentials, string, string, OnceInputCorrection) (OnceInput, error)
	WithdrawOnceInput(context.Context, foundation.Credentials, string, string, string) (OnceInput, error)
	OnceInputRevision(context.Context, foundation.Credentials, string, string) (OnceInput, error)
	OnceInputReceipt(context.Context, foundation.Credentials, string, string) (OnceInput, error)
	SubmitOnceInputBatch(context.Context, foundation.Credentials, string, OnceInputBatch) (OnceInputBatchReceipt, error)
	OnceInputBatchReceipt(context.Context, foundation.Credentials, string) (OnceInputBatchReceipt, error)
}
