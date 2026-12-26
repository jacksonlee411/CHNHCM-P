package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type GroupRunScope struct {
	Period string `json:"periodId"`
	Payer  string `json:"payerId"`
	Group  string `json:"groupId"`
}
type GroupRunQuery struct {
	Evaluations bool
	Detail      string
	GroupRunScope
	Revision string
	Page     int
	Passive  bool
	History  bool
}
type GroupRunCommand struct {
	ReceiptOnly   bool `json:"receiptOnly,omitempty"`
	GroupRunScope `json:",inline"`
	Action        string `json:"action"`
	Expected      string `json:"expectedVersion,omitempty"`
	Preview       string `json:"preview,omitempty"`
}
type RunGroup struct {
	Payer     string `json:"payerId"`
	PayerName string `json:"payerName"`
	Group     string `json:"groupId"`
	GroupName string `json:"groupName"`
}
type RosterSegment struct {
	EntityVersion  string   `json:"entityVersion,omitempty"`
	EntityRevision string   `json:"entityRevision,omitempty"`
	PurposeVersion string   `json:"purposeVersion,omitempty"`
	Declaration    string   `json:"declaration,omitempty"`
	Bindings       []string `json:"bindings,omitempty"`
	f.Period
	Assignment         string `json:"assignmentId"`
	Source             string `json:"assignmentSource"`
	Record             int    `json:"recordNumber"`
	Membership         string `json:"membershipRevision,omitempty"`
	Payer              string `json:"payerId,omitempty"`
	Group              string `json:"groupId,omitempty"`
	GroupName          string `json:"groupName,omitempty"`
	GroupRevision      string `json:"groupRevision,omitempty"`
	Definition         string `json:"definitionId,omitempty"`
	DefinitionRevision string `json:"definitionRevision,omitempty"`
	Percent            string `json:"percent,omitempty"`
	PayerName          string `json:"payerName,omitempty"`
	PayDate            string `json:"payDate,omitempty"`
	Days               int    `json:"days,omitempty"`
	LastDay            string `json:"lastDay"`
	Calendar           string `json:"calendarRevision,omitempty"`
}
type RosterPerson struct {
	Evaluations []GroupSelection `json:"evaluations,omitempty"`
	Outcome     *GroupOutcome    `json:"outcome,omitempty"`
	Person      string           `json:"personId"`
	Name        string           `json:"name,omitempty"`
	Number      string           `json:"number,omitempty"`
	Issue       string           `json:"issue,omitempty"`
	Segments    []RosterSegment  `json:"segments"`
}
type RunVersion struct {
	Run        string `json:"runId"`
	Revision   string `json:"revision"`
	RecordedAt string `json:"recordedAt"`
	Cancelled  bool   `json:"cancelled"`
}
type RosterChange struct {
	Before *RosterPerson `json:"before,omitempty"`
	After  *RosterPerson `json:"after,omitempty"`
}
type GroupRoster struct {
	Task     *GroupTask `json:"task,omitempty"`
	CanStart bool       `json:"canStart,omitempty"`

	Periods []PayPeriod    `json:"periods,omitempty"`
	Changes []RosterChange `json:"changes,omitempty"`
	GroupRunScope
	Month       string         `json:"month"`
	Groups      []RunGroup     `json:"groups,omitempty"`
	Members     []RosterPerson `json:"members"`
	Visible     int            `json:"visible"`
	Assignments int            `json:"assignments"`
	Page        int            `json:"page"`
	Versions    []RunVersion   `json:"versions,omitempty"`
	Revision    string         `json:"revision,omitempty"`
	Current     string         `json:"current,omitempty"`
	Preview     string         `json:"preview,omitempty"`
	Changed     bool           `json:"changed,omitempty"`
	CanFreeze   bool           `json:"canFreeze,omitempty"`
	CanCancel   bool           `json:"canCancel,omitempty"`
}
type GroupRuns interface {
	GroupTasks
	GroupRoster(context.Context, f.Credentials, GroupRunQuery) (GroupRoster, error)
	ChangeRoster(context.Context, f.Credentials, string, GroupRunCommand) (RunVersion, error)
}
