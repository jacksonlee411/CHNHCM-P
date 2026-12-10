package hireprep

import (
	"context"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type HRServiceCommand struct {
	Assignment        string `json:"assignmentId,omitempty"`
	Operation         string `json:"operation"`
	ObjectVersion     string `json:"objectVersion"`
	EmploymentVersion string `json:"employmentVersion"`
	TermVersion       string `json:"termVersion"`
	Record            string `json:"recordId,omitempty"`
	Original          string `json:"originalRevision,omitempty"`
	From              string `json:"from,omitempty"`
	LastDay           string `json:"lastDay,omitempty"`
	FirstInherited    string `json:"firstInherited,omitempty"`
	AreaID            string `json:"areaId,omitempty"`
	SubareaID         string `json:"subareaId,omitempty"`
	AreaSource        string `json:"areaSource,omitempty"`
	SubareaSource     string `json:"subareaSource,omitempty"`
	AreaRevision      string `json:"areaRevision,omitempty"`
	SubareaRevision   string `json:"subareaRevision,omitempty"`
}

type HRServiceReceipt struct {
	SubmissionID string `json:"submissionId"`
	Outcome      string `json:"outcome"`
	Record       string `json:"recordId,omitempty"`
	Revision     string `json:"revision,omitempty"`
}

type HRServiceView struct {
	Person            string             `json:"personId"`
	BusinessAt        string             `json:"businessAt"`
	Fact              st.HRServiceFact   `json:"fact"`
	ObjectVersion     string             `json:"objectVersion"`
	EmploymentVersion string             `json:"employmentVersion"`
	TermVersion       string             `json:"termVersion"`
	Direct            []st.HRServiceFact `json:"direct"`
	Actions           []string           `json:"actions"`
}

type HRServiceHistoryItem struct {
	st.HRServiceFact
	Previous   string `json:"previousRevision,omitempty"`
	Operation  string `json:"operation"`
	Operator   string `json:"operator"`
	RecordedAt string `json:"recordedAt"`
}

type HRServiceOperations interface {
	HRServiceChoices(context.Context, f.Credentials, string, HRServiceSearch) ([]org.HRManagementChoice, error)
	ViewHRService(context.Context, f.Credentials, string, string, string) (HRServiceView, error)
	ChangeHRService(context.Context, f.Credentials, string, string, HRServiceCommand) (HRServiceReceipt, error)
	HRServiceHistory(context.Context, f.Credentials, string, string) ([]HRServiceHistoryItem, error)
	ResolveHRService(context.Context, f.Credentials, string) (HRServiceReceipt, error)
}

type HRServiceSearch struct {
	Operation  string `json:"operation,omitempty"`
	Assignment string `json:"assignmentId,omitempty"`
	BusinessAt string `json:"businessAt"`
	Search     string `json:"search,omitempty"`
	Area       string `json:"areaId,omitempty"`
	Page       int    `json:"page"`
}
