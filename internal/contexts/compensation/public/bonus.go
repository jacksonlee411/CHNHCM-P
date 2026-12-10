package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"time"
)

type BonusPolicy struct {
	Participation   string `json:"participation,omitempty"`
	PersonLimit     *int64 `json:"personLimitCents,omitempty"`
	DepartmentPools bool   `json:"departmentPools,omitempty"`
	Name            string `json:"name"`
	Plan            string `json:"planId"`
	Component       string `json:"componentId"`
	Start           string `json:"periodFrom"`
	End             string `json:"periodThrough"`
	Census          string `json:"censusDate"`
	Qualification   string `json:"qualificationDate"`
	Target          string `json:"targetDate"`
	Effective       string `json:"effectiveDate"`
	Open            string `json:"openDate"`
	Close           string `json:"closeDate"`
	Cap             int64  `json:"capCents"`
	Synthetic       bool   `json:"synthetic"`
}
type BonusPost struct {
	Department   string   `json:"departmentId,omitempty"`
	Assignment   string   `json:"assignmentId"`
	Number       int      `json:"recordNumber"`
	Source       string   `json:"qualificationSource"`
	CensusSource string   `json:"censusSource"`
	Status       string   `json:"status"`
	Groups       []string `json:"matchedGroups,omitempty"`
}
type BonusServiceMonth struct {
	Day        string `json:"day"`
	Assignment string `json:"assignmentId"`
	Source     string `json:"sourceVersion"`
}
type BonusServiceOriginal struct {
	Purpose      string               `json:"purpose"`
	Day          string               `json:"day"`
	RecordNumber int                  `json:"recordNumber"`
	Fact         AwardServiceOriginal `json:"fact"`
}

type BonusBasis struct {
	HRSources         []BonusServiceOriginal `json:"hrServiceSources,omitempty"`
	ServiceBasisToken string                 `json:"serviceBasisToken,omitempty"`
	Service           []BonusServiceMonth    `json:"service,omitempty"`
	Posts             []BonusPost            `json:"posts"`
	Selected          string                 `json:"assignmentId,omitempty"`
	PlanRevision      string                 `json:"planRevision"`
	ScopeVersion      string                 `json:"scopeVersion"`
	TargetRevision    string                 `json:"targetRevision"`
	BaseAward         string                 `json:"baseAwardId,omitempty"`
	BaseRevision      string                 `json:"baseRevision,omitempty"`
	Base              string                 `json:"base,omitempty"`
	Percent           string                 `json:"percent"`
	Coefficient       string                 `json:"coefficient,omitempty"`
	PerformanceRef    string                 `json:"performanceRef,omitempty"`
	Months            int                    `json:"serviceMonths"`
	Total             int                    `json:"totalMonths"`
	Uncapped          int64                  `json:"uncappedCents"`
	Suggested         int64                  `json:"suggestedCents"`
	Issue             string                 `json:"issue,omitempty"`
}

// WorksheetGrant adds the employment record number from the authorized assignment
// to the original grant fact when reading the worksheet.
type WorksheetGrant struct {
	BonusGrant
	RecordNumber int `json:"recordNumber"`
}

type GrantChange struct {
	Grant      WorksheetGrant `json:"grant"`
	Reason     string         `json:"reason"`
	RecordedAt string         `json:"recordedAt"`
}
type BonusImpact struct {
	Status string `json:"status"`
}
type BonusPayAssignment struct {
	Assignment string `json:"assignmentId"`
	Number     int    `json:"recordNumber"`
}

type BonusLine struct {
	CloseIssue     string               `json:"closeIssue,omitempty"`
	PayAssignments []BonusPayAssignment `json:"payAssignments,omitempty"`
	Impact         *BonusImpact         `json:"impact,omitempty"`
	Changes        []GrantChange        `json:"changes,omitempty"`
	Participant    string               `json:"participantAssignment,omitempty"`
	Pool           string               `json:"departmentPool,omitempty"`
	CurrentGrant   *WorksheetGrant      `json:"currentGrant,omitempty"`
	ID             string               `json:"id"`
	Person         string               `json:"personId"`
	Name           string               `json:"name,omitempty"`
	Version        int                  `json:"rosterVersion"`
	Basis          BonusBasis           `json:"basis"`
	Allocation     int                  `json:"allocationVersion"`
	State          string               `json:"state"`
	Amount         int64                `json:"amountCents"`
	Reason         string               `json:"reason,omitempty"`
	Grant          string               `json:"grantId,omitempty"`
}
type BonusCycle struct {
	ClosedAt *time.Time `json:"closedAt,omitempty"`
	ID       string     `json:"id"`
	BonusPolicy
}
type BonusPool struct {
	Name       string `json:"name,omitempty"`
	Department string `json:"departmentId"`
	Available  int64  `json:"availableCents"`
}

type BonusWorksheet struct {
	Pools     []BonusPool `json:"pools,omitempty"`
	Cycle     BonusCycle  `json:"cycle"`
	Lines     []BonusLine `json:"lines"`
	Actions   []string    `json:"actions"`
	Available *int64      `json:"availableCents,omitempty"`
}
type BonusCommand struct {
	Pool               string       `json:"departmentPool,omitempty"`
	Preview            *BonusBasis  `json:"preview,omitempty"`
	Action             string       `json:"action"`
	Policy             *BonusPolicy `json:"policy,omitempty"`
	Line               string       `json:"lineId,omitempty"`
	Person             string       `json:"personId,omitempty"`
	Selected           string       `json:"assignmentId,omitempty"`
	Coefficient        string       `json:"coefficient,omitempty"`
	PerformanceRef     string       `json:"performanceRef,omitempty"`
	ExpectedRoster     int          `json:"expectedRoster,omitempty"`
	ExpectedAllocation int          `json:"expectedAllocation,omitempty"`
	Amount             int64        `json:"amountCents,omitempty"`
	Reason             string       `json:"reason,omitempty"`
	Reference          string       `json:"reference,omitempty"`
}
type BonusReceipt struct {
	Revision string `json:"revisionId,omitempty"`
	Cycle    string `json:"cycleId"`
	Line     string `json:"lineId,omitempty"`
	Version  int    `json:"rosterVersion,omitempty"`
	Grant    string `json:"grantId,omitempty"`
	Action   string `json:"action"`
}
type BonusGrant struct {
	Revision      string `json:"revisionId,omitempty"`
	Version       int    `json:"version,omitempty"`
	Withdrawn     bool   `json:"withdrawn,omitempty"`
	ID            string `json:"grantId"`
	Cycle         string `json:"cycleId"`
	Line          string `json:"lineId"`
	RosterVersion int    `json:"rosterVersion"`
	Assignment    string `json:"assignmentId"`
	Person        string `json:"personId"`
	Effective     string `json:"effectiveDate"`
	Component     string `json:"componentId"`
	Name          string `json:"name"`
	Cents         int64  `json:"amountCents"`
}
type BonusService interface {
	BonusCycles(context.Context, f.Credentials) ([]BonusCycle, error)
	BonusSheet(context.Context, f.Credentials, string, bool) (BonusWorksheet, error)
	BonusHistory(context.Context, f.Credentials, string, string) ([]BonusBasis, error)
	BonusPreview(context.Context, f.Credentials, string, BonusCommand) (BonusBasis, error)
	BonusAction(context.Context, f.Credentials, string, string, BonusCommand) (BonusReceipt, error)
	BonusReceipt(context.Context, f.Credentials, string) (BonusReceipt, error)
}
