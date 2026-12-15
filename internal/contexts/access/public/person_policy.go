package public

import "time"

// PersonPolicyCommand is accepted only by the deployment upgrader. The
// initial package is for ordinary registration and hire identity checks.
type PersonPolicyCommand struct {
	InstanceID           string    `json:"instanceId"`
	RequestID            string    `json:"requestId"`
	Expected             string    `json:"expectedVersion"`
	Operation            string    `json:"operation"`
	Registration         bool      `json:"registration"`
	HireCheck            bool      `json:"hireCheck"`
	ValidUntil           time.Time `json:"validUntil"`
	OrdinaryDays         int       `json:"ordinaryDays"`
	EvidenceDays         int       `json:"evidenceDays"`
	MaterialDays         int       `json:"materialDays"`
	MaterialEvidenceDays int       `json:"materialEvidenceDays"`
	ContactDays          int       `json:"contactDays"`
	ContactEvidenceDays  int       `json:"contactEvidenceDays"`
}
