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
	RetryPerson  string
	Threshold    string
	Archives     bool
	CheckChanges bool
	Evaluations  bool
	Detail       string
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
type GroupAttemptHistory struct {
	RecordedAt string       `json:"recordedAt"`
	Outcome    GroupOutcome `json:"outcome"`
}
type RosterPerson struct {
	History     []GroupAttemptHistory `json:"history,omitempty"`
	Variance    *GroupVariance        `json:"variance,omitempty"`
	Difference  *GroupDifference      `json:"difference,omitempty"`
	Causes      []string              `json:"causes,omitempty"`
	Evaluations []GroupSelection      `json:"evaluations,omitempty"`
	Outcome     *GroupOutcome         `json:"outcome,omitempty"`
	Person      string                `json:"personId"`
	Name        string                `json:"name,omitempty"`
	Number      string                `json:"number,omitempty"`
	Issue       string                `json:"issue,omitempty"`
	Segments    []RosterSegment       `json:"segments"`
}
type RunVersion struct {
	Seal           string `json:"sealId,omitempty"`
	Archived       bool   `json:"archived,omitempty"`
	CanArchive     bool   `json:"canArchive,omitempty"`
	CanRestore     bool   `json:"canRestore,omitempty"`
	ArchiveVersion string `json:"archiveVersion,omitempty"`
	Run            string `json:"runId"`
	Revision       string `json:"revision"`
	RecordedAt     string `json:"recordedAt"`
	Cancelled      bool   `json:"cancelled"`
}
type RosterChange struct {
	Before *RosterPerson `json:"before,omitempty"`
	After  *RosterPerson `json:"after,omitempty"`
}
type GroupRoster struct {
	CanSeal       bool         `json:"canSeal,omitempty"`
	PreviousMonth string       `json:"previousMonth,omitempty"`
	Impact        *GroupImpact `json:"impact,omitempty"`
	Task          *GroupTask   `json:"task,omitempty"`
	CanStart      bool         `json:"canStart,omitempty"`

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
	SealGroup(context.Context, f.Credentials, string, GroupSealCommand) (GroupSealReceipt, error)
	ChangeArchive(context.Context, f.Credentials, string, GroupArchiveCommand) (GroupArchiveReceipt, error)
	GroupTasks
	GroupRoster(context.Context, f.Credentials, GroupRunQuery) (GroupRoster, error)
	ChangeRoster(context.Context, f.Credentials, string, GroupRunCommand) (RunVersion, error)
}

type GroupVariance struct {
	PreviousSegments []RosterSegment `json:"previousSegments,omitempty"`
	Kind             string          `json:"kind"`
	Previous         *GroupOutcome   `json:"previous,omitempty"`
	Current          *GroupOutcome   `json:"current,omitempty"`
	Net              *int64          `json:"netCents,omitempty"`
}

type GroupArchiveCommand struct {
	GroupRunScope `json:",inline"`
	Run           string `json:"runId"`
	Revision      string `json:"revision"`
	Action        string `json:"action"`
	Expected      string `json:"expected,omitempty"`
}
type GroupArchiveReceipt struct {
	Version    string `json:"archiveVersion"`
	Run        string `json:"runId"`
	Records    int    `json:"records"`
	Archived   bool   `json:"archived"`
	RecordedAt string `json:"recordedAt"`
}

type GroupSealCommand struct {
	GroupRunScope `json:",inline"`
	Revision      string `json:"revision"`
	Task          string `json:"taskId"`
	Step          string `json:"step"`
	Proof         string `json:"proof"`
	ReceiptOnly   bool   `json:"receiptOnly,omitempty"`
}
type GroupSealReceipt struct {
	ID         string `json:"sealId"`
	Run        string `json:"runId"`
	Revision   string `json:"revision"`
	RecordedAt string `json:"recordedAt"`
	People     int    `json:"people"`
}

type GroupSealLink struct {
	GroupRunScope
	ID       string `json:"sealId"`
	Run      string `json:"runId"`
	Revision string `json:"revision"`
}
