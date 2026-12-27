package public

import (
	"context"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type GroupTasks interface {
	CompareGroup(context.Context, f.Credentials, string, ComparisonRequest) (ComparisonProgress, error)
	ChangeTask(context.Context, f.Credentials, string, GroupTaskCommand) (GroupTask, error)
}

type GroupTaskCommand struct {
	RetryPerson   string `json:"retryPerson,omitempty"`
	Proof         string `json:"proof,omitempty"`
	GroupRunScope `json:",inline"`
	Action        string           `json:"action"`
	Revision      string           `json:"revision"`
	Task          string           `json:"taskId,omitempty"`
	Step          string           `json:"step,omitempty"`
	Selections    []GroupSelection `json:"selections,omitempty"`
}
type GroupSelection struct {
	Person     string `json:"personId"`
	Proposal   string `json:"proposalId"`
	Revision   string `json:"proposalRevision"`
	Assessment string `json:"assessmentRevision"`
	Member     string `json:"memberId"`
}
type GroupTask struct {
	CanCheck   bool   `json:"canCheck,omitempty"`
	Task       string `json:"taskId"`
	Step       string `json:"step,omitempty"`
	State      string `json:"state"`
	Waiting    int    `json:"waiting"`
	Processing int    `json:"processing"`
	Incomplete int    `json:"incomplete"`
	Calculated int    `json:"calculated"`
	CanAdvance bool   `json:"canAdvance,omitempty"`
	CanResume  bool   `json:"canResume,omitempty"`
	CanPause   bool   `json:"canPause,omitempty"`
}
type GroupStep struct {
	Step   string `json:"step"`
	Unit   string `json:"unit"`
	Reason string `json:"reason"`
	State  string `json:"state"`
}
type GroupOutcome struct {
	Result       string        `json:"resultId,omitempty"`
	CanRetryTax  bool          `json:"canRetryTax,omitempty"`
	Diagnostics  []GroupStep   `json:"diagnostics,omitempty"`
	Net          []ItemBalance `json:"net,omitempty"`
	IssueKind    string        `json:"issueKind,omitempty"`
	State        string        `json:"state"`
	Issue        string        `json:"issue,omitempty"`
	Attempt      string        `json:"attempt,omitempty"`
	Proposal     string        `json:"proposalId,omitempty"`
	Revision     string        `json:"proposalRevision,omitempty"`
	Assessment   string        `json:"assessmentRevision,omitempty"`
	Member       string        `json:"memberId,omitempty"`
	Contribution string        `json:"contributionRevision,omitempty"`
	Trials       []Trial       `json:"trials,omitempty"`
	Amounts      *GroupAmounts `json:"amounts,omitempty"`
}
type GroupAmounts struct {
	Gross    int64 `json:"grossCents"`
	Personal int64 `json:"personalCents"`
	Tax      int64 `json:"taxCents"`
	Net      int64 `json:"netCents"`
}

type GroupImpact struct {
	RetryPerson string `json:"retryPerson,omitempty"`
	Proof       string `json:"proof"`
	Count       int    `json:"count"`
}

type GroupDifference struct {
	Before  GroupOutcome     `json:"before"`
	Reasons []string         `json:"reasons"`
	Delta   *GroupAmounts    `json:"delta,omitempty"`
	Pairs   []GroupTrialPair `json:"pairs,omitempty"`
}
type GroupTrialPair struct {
	Assignment string `json:"assignmentId"`
	Previous   string `json:"previousTrialId"`
	Current    string `json:"currentTrialId"`
}

type ComparisonRequest struct {
	GroupRunScope `json:",inline"`
	Revision      string `json:"revision"`
	Task          string `json:"taskId"`
	Step          string `json:"step"`
	Proof         string `json:"proof"`
	Previous      string `json:"previous,omitempty"`
}
type ComparisonProgress struct {
	Checked  int    `json:"checked"`
	Total    int    `json:"total"`
	Request  string `json:"requestId"`
	Proof    string `json:"proof"`
	Matched  bool   `json:"matched"`
	Complete bool   `json:"complete"`
}
