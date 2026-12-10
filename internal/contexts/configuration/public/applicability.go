// Package public exposes explicit applicability policies bound to the owning object's transaction.
package public

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// Directory kinds distinguish a direct HR service area from a named subarea.
const (
	HRServiceArea    = "hrServiceArea"
	HRServiceSubarea = "hrServiceSubarea"
)

type Choice struct {
	Group     string `json:"group,omitempty"`
	Dimension string `json:"dimension"`
	ID        string `json:"id"`
	Exclude   bool   `json:"exclude,omitempty"`
}

type Scope struct {
	Groups  []string `json:"groups,omitempty"`
	Mode    string   `json:"mode"`
	Choices []Choice `json:"choices,omitempty"`
}

type Member struct {
	Choice
	Code     string `json:"code,omitempty"`
	Name     string `json:"name"`
	Source   string `json:"sourceVersion"`
	Record   string `json:"recordId"`
	Revision string `json:"revision"`
}

type Policy struct {
	Version     string            `json:"version"`
	Mode        string            `json:"mode"`
	ObservedFor foundation.Period `json:"observedFor"`
	Members     []Member          `json:"members,omitempty"`
}

type Decision struct {
	Status        string   `json:"status"`
	MatchedGroups []string `json:"matchedGroups,omitempty"`
	Missing       []string `json:"missing,omitempty"`
	Exclusion     *Choice  `json:"exclusion,omitempty"`
}

type Applicability interface {
	Recommendations
	Normalize(Scope) (Scope, error)
	PermitsDimension(Scope, string, string) bool
	SavePlanScope(context.Context, string, string, Scope, foundation.Period, []Member) (Policy, error)
	ReadPlanScope(context.Context, string, string, string) (Policy, error)
	Evaluate(Policy, map[string]string) Decision
}
