package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type Access struct {
	Read      bool `json:"read"`
	History   bool `json:"history,omitempty"`
	Run       bool `json:"run"`
	Configure bool `json:"configure"`
}
type Calendar struct {
	ID          string `json:"id"`
	Month       string `json:"month"`
	Basis       string `json:"basis"`
	Denominator int    `json:"denominator"`
}
type CalendarCommand struct {
	Month string `json:"month"`
	Basis string `json:"basis"`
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
	RecordNumber int            `json:"recordNumber"`
	Primary      bool           `json:"primary"`
	CanRun       bool           `json:"canRun"`
	History      bool           `json:"history"`
	Issue        string         `json:"issue,omitempty"`
	Latest       *TrialSummary  `json:"latest,omitempty"`
	Sources      []Source       `json:"sources,omitempty"`
	Trials       []TrialSummary `json:"trials,omitempty"`
	Blocker      *Source        `json:"blocker,omitempty"`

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
	Terms       []Term     `json:"terms"`
	Calendars   []Calendar `json:"calendars"`
	DefaultDate string     `json:"defaultEffectiveDate"`
}
type Mapping struct {
	Revision  string `json:"revision"`
	From      string `json:"from"`
	Frequency string `json:"frequency"`
	Factor    int    `json:"factor"`
}
type MappingCommand struct {
	Version   int64  `json:"version"`
	From      string `json:"from"`
	Frequency string `json:"frequency"`
	Factor    int    `json:"factor"`
	Expected  string `json:"expectedRevision"`
}
type Source struct {
	Mappings []Mapping `json:"mappings"`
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
	Head     int64      `json:"head"`
	Received int64      `json:"received"`
	Adopted  int64      `json:"adopted"`
	Sources  []Source   `json:"sources"`
	Trials   []TrialRef `json:"trials"`
	History  bool       `json:"history"`
}
type TrialRef struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Month  string `json:"month"`
}
type Line struct {
	foundation.Period
	Award     string   `json:"awardId"`
	Revision  string   `json:"revision"`
	Delivery  string   `json:"deliveryId"`
	Adoption  string   `json:"adoptionId"`
	Version   int64    `json:"version"`
	Component string   `json:"componentId"`
	Currency  string   `json:"currency"`
	Unit      string   `json:"unit"`
	Frequency string   `json:"frequency"`
	Amount    string   `json:"amount"`
	Applied   []string `json:"appliedSteps"`
	Mapping   Mapping  `json:"mapping"`
	Covered   int      `json:"covered"`
	Exact     string   `json:"exact"`
}
type Trial struct {
	CalendarID string `json:"calendarId"`
	Item       string `json:"item"`
	Submission string `json:"submissionId"`
	Watermark  int64  `json:"watermark"`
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
	Version  int64  `json:"version"`
	Delivery string `json:"deliveryId"`
}
type Service interface {
	Menu(context.Context, foundation.Credentials, string) (Access, error)
	Desk(context.Context, foundation.Credentials, DeskQuery) (Desk, error)
	Calendar(context.Context, foundation.Credentials, CalendarCommand) (Calendar, error)
	Map(context.Context, foundation.Credentials, string, MappingCommand) (Mapping, error)
	State(context.Context, foundation.Credentials, string) (TermState, error)
	Receive(context.Context, foundation.Credentials, string, *Receive) (TermState, error)
	Run(context.Context, foundation.Credentials, string, string, string) (Trial, error)
	ReadTrial(context.Context, foundation.Credentials, string, bool) (Trial, error)
	TrialReceipt(context.Context, foundation.Credentials, string) (Trial, error)
}
