package public

import (
	"context"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type GroupTasks interface {
	ChangeTask(context.Context, f.Credentials, string, GroupTaskCommand) (GroupTask, error)
}

type GroupTaskCommand struct {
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
type GroupOutcome struct {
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
