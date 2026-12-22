package public

import (
	"context"
	"time"
)

type Target struct {
	Options []string `json:"options,omitempty"`
	Kind    string   `json:"kind"`
	ID      string   `json:"id"`
	Code    string   `json:"code"`
	Name    string   `json:"name"`
}

// TargetDirectory resolves stable business identities using the owning domains in the current transaction.
// A nil ID set requests the instance's complete candidate directory. An empty set requests no objects.
type TargetDirectory func(context.Context, []string) ([]Target, error)

type Definition struct {
	StatutoryAt       OptionalText `json:"statutoryAt,omitempty"`
	StatutoryPersonID OptionalText `json:"statutoryPersonId,omitempty"`
	HirePersonID      string       `json:"hirePersonId,omitempty"`
	HireEmployerID    string       `json:"hireEmployerId,omitempty"`
	HireDepartmentID  string       `json:"hireDepartmentId,omitempty"`
	ConfigID          string       `json:"configId,omitempty"`
	PayDuty           bool         `json:"payDuty,omitempty"`
	EffectiveOn       string       `json:"effectiveOn,omitempty"`
	RecordID          string       `json:"recordId,omitempty"`
	Inactive          bool         `json:"inactive,omitempty"`

	ActionNames  []string `json:"actionNames,omitempty"`
	Options      []string `json:"options,omitempty"`
	Kind         string   `json:"kind"`
	Name         string   `json:"name"`
	ID           string   `json:"id,omitempty"`
	DefinitionID string   `json:"definitionId,omitempty"`
	Number       int64    `json:"number,omitempty"`
	Actions      []string `json:"actions,omitempty"`
	TargetKind   string   `json:"targetKind,omitempty"`
	TargetID     string   `json:"targetId,omitempty"`
	Read         []string `json:"readFields,omitempty"`
	Write        []string `json:"writeFields,omitempty"`
	Scope        string   `json:"scope,omitempty"`
	Fields       string   `json:"fields,omitempty"`
	Disabled     bool     `json:"disabled,omitempty"`
}

type ManagementLimit struct {
	HRService    *HRServiceSelection `json:"hrService,omitempty"`
	Attribution  *PayrollScope       `json:"attribution,omitempty"`
	ConfigID     string              `json:"configId,omitempty"`
	PayScope     *PayScope           `json:"payScope,omitempty"`
	Owner        string              `json:"owner"`
	Rights       []string            `json:"rights"`
	Role         string              `json:"role"`
	Scope        string              `json:"scope"`
	Fields       string              `json:"fields"`
	MaxProxyDays int                 `json:"maxProxyDays"`
	Until        *time.Time          `json:"until,omitempty"`
}
type Mandate struct {
	IssuedAt  *time.Time      `json:"issuedAt,omitempty"`
	State     string          `json:"state"`
	CanRevoke bool            `json:"canRevoke,omitempty"`
	ID        string          `json:"id"`
	Limit     ManagementLimit `json:"limit"`
	Revoked   bool            `json:"revoked"`
}

type ManagedAccount struct {
	GrantReadable        bool     `json:"grantReadable,omitempty"`
	ActiveGrants         *int     `json:"activeGrants,omitempty"`
	BuiltinSecurityAdmin bool     `json:"builtinSecurityAdmin,omitempty"`
	ID                   string   `json:"id"`
	Login                string   `json:"login"`
	Display              string   `json:"displayName"`
	Owner                string   `json:"owner"`
	State                string   `json:"state"`
	Revision             int64    `json:"revision"`
	Options              []string `json:"options,omitempty"`
}

type ManagedGrant struct {
	Actions     []string            `json:"actions,omitempty"`
	ActionNames []string            `json:"actionNames,omitempty"`
	Diagnosis   []string            `json:"diagnosis,omitempty"`
	Explanation string              `json:"explanation,omitempty"`
	ConfigID    string              `json:"configId,omitempty"`
	HRService   *HRServiceSelection `json:"hrService,omitempty"`
	Attribution *PayrollScope       `json:"attribution,omitempty"`
	PayScope    *PayScope           `json:"payScope,omitempty"`
	BoundTarget string              `json:"-"`
	QueryTarget string              `json:"queryTarget,omitempty"`
	TargetLabel string              `json:"targetLabel,omitempty"`
	Denied      bool                `json:"denied"`
	Read        []string            `json:"readFields,omitempty"`
	Write       []string            `json:"writeFields,omitempty"`
	Distinguish bool                `json:"distinguish,omitempty"`
	CanRevoke   bool                `json:"canRevoke,omitempty"`

	ID       string     `json:"id"`
	Subject  string     `json:"subject"`
	Role     string     `json:"role"`
	Scope    string     `json:"scope"`
	Fields   string     `json:"fields"`
	Revision int64      `json:"revision"`
	Source   string     `json:"source"`
	Purpose  string     `json:"purpose"`
	From     *time.Time `json:"from,omitempty"`
	Until    *time.Time `json:"until,omitempty"`
	State    string     `json:"state"`
}
type CatalogAction struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Menu string `json:"menu"`
	API  string `json:"api"`
}
type ManagementEvent struct {
	Summary string `json:"summary,omitempty"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`

	PreviousOwner string    `json:"previousOwner,omitempty"`
	AssignedOwner string    `json:"assignedOwner,omitempty"`
	ID            string    `json:"id"`
	Actor         string    `json:"actor"`
	Target        string    `json:"target"`
	Operation     string    `json:"operation"`
	Reason        string    `json:"reason"`
	At            time.Time `json:"at"`
	Request       string    `json:"request"`
}
type VersionReference struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Account string `json:"account"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	State   string `json:"state"`
}
type VersionImpact struct {
	References []VersionReference `json:"references,omitempty"`
	Accounts   int                `json:"accounts"`
	Grants     int                `json:"grants"`
	Mandates   int                `json:"mandates"`
	Token      string             `json:"token,omitempty"`
}
type ManagementView struct {
	Inquiry              []QueryCandidate `json:"inquiry,omitempty"`
	Diagnosis            string           `json:"diagnosis,omitempty"`
	CanReadObjectCatalog bool             `json:"canReadObjectCatalog,omitempty"`
	RoleRecords          []Definition     `json:"roleRecords,omitempty"`
	Today                string           `json:"today,omitempty"`

	ProxyDays int            `json:"proxyDays,omitempty"`
	Panel     string         `json:"panel,omitempty"`
	Panels    []string       `json:"panels,omitempty"`
	Page      int            `json:"page"`
	Impact    *VersionImpact `json:"impact,omitempty"`

	SuggestedProxyDays int               `json:"suggestedProxyDays,omitempty"`
	Total              int               `json:"total"`
	Rights             []string          `json:"rights,omitempty"`
	Owners             []Target          `json:"owners,omitempty"`
	Targets            []Target          `json:"targets,omitempty"`
	Actions            []CatalogAction   `json:"actions,omitempty"`
	Read               []string          `json:"readFields,omitempty"`
	Write              []string          `json:"writeFields,omitempty"`
	Accounts           []ManagedAccount  `json:"accounts,omitempty"`
	Versions           []Definition      `json:"versions,omitempty"`
	Grants             []ManagedGrant    `json:"grants,omitempty"`
	Mandates           []Mandate         `json:"mandates,omitempty"`
	Events             []ManagementEvent `json:"events,omitempty"`
}
type ManagementQuery struct {
	Area, Subject, Search, Owner, State, Object string
	Panel, Source, Version, Record, Request     string
	VersionKind, LogField                       string
	Choices, Filters                            bool
	Page, PageSize                              int
}

type ManagementCommand struct {
	HRService     *HRServiceSelection `json:"hrService,omitempty"`
	Attribution   *PayrollScope       `json:"attribution,omitempty"`
	ConfigID      string              `json:"configId,omitempty"`
	PayScope      *PayScope           `json:"payScope,omitempty"`
	QueryTarget   string              `json:"queryTarget,omitempty"`
	TargetVersion string              `json:"targetVersion,omitempty"`
	ImpactToken   string              `json:"impactToken,omitempty"`
	Request       string              `json:"requestId"`
	Instance      string              `json:"instanceId"`
	Operation     string              `json:"operation"`
	Subject       string              `json:"subject,omitempty"`
	ID            string              `json:"id,omitempty"`
	Revision      int64               `json:"revision,omitempty"`
	Login         string              `json:"login,omitempty"`
	Display       string              `json:"displayName,omitempty"`
	Password      string              `json:"password,omitempty"`
	Owner         string              `json:"owner,omitempty"`
	Reason        string              `json:"reason,omitempty"`
	Version       *Definition         `json:"version,omitempty"`
	NewScope      *Definition         `json:"newScope,omitempty"`
	NewFields     *Definition         `json:"newFields,omitempty"`
	Role          string              `json:"role,omitempty"`
	Scope         string              `json:"scope,omitempty"`
	Fields        string              `json:"fields,omitempty"`
	Source        string              `json:"source,omitempty"`
	Purpose       string              `json:"purpose,omitempty"`
	From          *time.Time          `json:"from,omitempty"`
	Until         *time.Time          `json:"until,omitempty"`
	Limit         *ManagementLimit    `json:"limit,omitempty"`
}
type ManagementResult struct {
	Request   string    `json:"requestId"`
	Operation string    `json:"operation"`
	Target    string    `json:"target"`
	Subject   string    `json:"subject,omitempty"`
	At        time.Time `json:"at"`
}
type ManagementPreview struct {
	Changes []string `json:"changes"`
	Notes   []string `json:"notes,omitempty"`
}

type Management interface {
	PreviewManagement(context.Context, Credentials, ManagementCommand) (ManagementPreview, error)
	ScopeCandidates(context.Context, Credentials, ScopeSearch) (ScopePage, error)
	QueryTargets(context.Context, Credentials, string, string, string, string, string, int) (QueryCandidates, error)
	ManagementView(context.Context, Credentials, ManagementQuery) (ManagementView, error)
	Manage(context.Context, Credentials, ManagementCommand) (ManagementResult, error)
	ManagementResult(context.Context, Credentials, string) (ManagementResult, error)
	ResolveManagement(context.Context, Credentials, string) (ManagementResult, error)
}
type RecoveryCommand struct {
	Instance      string `json:"instanceId"`
	Request       string `json:"requestId"`
	Operation     string `json:"operation"`
	ExpectedAdmin string `json:"expectedAdmin,omitempty"`
	Login         string `json:"login"`
	Password      string `json:"password,omitempty"`
	Reason        string `json:"reason"`
	Operator      string `json:"operator"`
	MaxProxyDays  *int   `json:"maxProxyDays,omitempty"`
}

// TermIdentity contains only the identification needed to distinguish a grant target.
type TermIdentity struct {
	MissingPlacement bool   `json:"-"`
	CurrentGrade     string `json:"-"`
	ID               string `json:"id"`
	Person           string `json:"person,omitempty"`
	Employer         string `json:"-"`
	Version          string `json:"version,omitempty"`
	Record           int    `json:"record"`
	Department       string `json:"-"`
	DepartmentName   string `json:"departmentName,omitempty"`
	From             string `json:"from,omitempty"`
	Last             string `json:"last,omitempty"`
}
type QueryCandidate struct {
	TermIdentity
	// A reference directory may use just one of several loaded labels.
	OrdinaryUntil *time.Time `json:"-"`
	Name          string     `json:"name"`
	Number        string     `json:"number"`
}
type QueryCandidates struct {
	// Earliest finite retention deadline among all matches contributing to
	// Total and page order. Internal only, including when Rows is empty.
	OrdinaryUntil *time.Time       `json:"-"`
	Rows          []QueryCandidate `json:"rows"`
	Total         int              `json:"total"`
	Page          int              `json:"page"`
}
type GrantPeople func(ctx context.Context, instance string, ids []string, search string, offset, limit int, protect bool) (QueryCandidates, error)
type GrantTerms func(ctx context.Context, kind, scope, id, day string, protect bool) ([]TermIdentity, error)
