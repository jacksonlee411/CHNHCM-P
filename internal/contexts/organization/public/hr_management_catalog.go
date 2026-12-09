package public

import (
	"context"
	"time"

	"chnhcm.local/chnhcm/internal/foundation"
)

type HRManagementRow struct {
	foundation.Period
	LastDay  string `json:"lastDay,omitempty"`
	RecordID string `json:"recordId"`
	Revision string `json:"revision"`
	Name     string `json:"name"`
	Active   bool   `json:"active"`
}

type HRManagementItem struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	ParentID   string `json:"parentId,omitempty"`
	ParentCode string `json:"parentCode,omitempty"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
	Effective  bool   `json:"effective"`
	Version    string `json:"sourceVersion"`
}

type HRManagementEvent struct {
	Version    string    `json:"sourceVersion"`
	Previous   string    `json:"previousVersion,omitempty"`
	Action     string    `json:"action"`
	RecordID   string    `json:"recordId"`
	Revision   string    `json:"revision"`
	Subject    string    `json:"subjectId"`
	RecordedAt time.Time `json:"recordedAt"`
}

type HRManagementDetail struct {
	HRManagementItem
	SelectedRecordID string              `json:"selectedRecordId,omitempty"`
	Rows             []HRManagementRow   `json:"rows"`
	History          []HRManagementEvent `json:"history"`
	CanMaintain      bool                `json:"canMaintain"`
}
type HRManagementList struct {
	Items           []HRManagementItem `json:"items"`
	Total           int                `json:"total"`
	BusinessAt      string             `json:"businessAt"`
	DefaultFirstDay string             `json:"defaultFirstDay"`
	CanMaintain     bool               `json:"canMaintain"`
}
type HRManagementCommand struct {
	RequestID string `json:"requestId"`
	ID        string `json:"id,omitempty"`
	ParentID  string `json:"parentId,omitempty"`
	Expected  string `json:"expectedVersion,omitempty"`
	Action    string `json:"action"`
	RecordID  string `json:"recordId,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Code      string `json:"code,omitempty"`
	Name      string `json:"name,omitempty"`
	Day       string `json:"effectiveDate,omitempty"`
}
type HRManagementReceipt struct {
	ID        string `json:"id"`
	RequestID string `json:"requestId"`
	Version   string `json:"sourceVersion"`
	RecordID  string `json:"recordId"`
	Revision  string `json:"revision"`
}
type HRManagementListQuery struct {
	Day, Search string
	Children    bool
	Page, Size  int
}
type HRManagementResolution struct {
	Outcome string               `json:"outcome"`
	Receipt *HRManagementReceipt `json:"receipt,omitempty"`
}

type HRManagementContext struct {
	CanRead         bool   `json:"canRead"`
	CanMaintain     bool   `json:"canMaintain"`
	DefaultFirstDay string `json:"defaultFirstDay"`
	BusinessAt      string `json:"businessAt"`
}

type HRManagementCatalog interface {
	HRManagementContext(context.Context, foundation.Credentials) (HRManagementContext, error)
	HRManagementList(context.Context, foundation.Credentials, HRManagementListQuery) (HRManagementList, error)
	HRManagementDetail(context.Context, foundation.Credentials, string, string, string) (HRManagementDetail, error)
	HRManagementSave(context.Context, foundation.Credentials, bool, HRManagementCommand) (HRManagementReceipt, error)
	HRManagementReceipt(context.Context, foundation.Credentials, string) (HRManagementReceipt, error)
	HRManagementConfirm(context.Context, foundation.Credentials, string) (HRManagementResolution, error)
}
