package public

type RegularBrowse struct {
	Passive                                                                     bool
	Purpose, Day, Person, Payer, Assignment, Period, Proposal, Revision, Search string
	Page                                                                        int
}

type RegularChoice struct {
	PlannedDate      string                `json:"plannedPaymentDate,omitempty"`
	Order            int64                 `json:"plannedOrder,omitempty"`
	RecordedAt       string                `json:"recordedAt,omitempty"`
	ID               string                `json:"id"`
	Kind             string                `json:"kind"`
	Label            string                `json:"label,omitempty"`
	Code             string                `json:"code,omitempty"`
	Revision         string                `json:"revision,omitempty"`
	Source           string                `json:"sourceVersion,omitempty"`
	Person           string                `json:"personId,omitempty"`
	Payer            string                `json:"payerId,omitempty"`
	Assignment       string                `json:"assignmentId,omitempty"`
	Period           string                `json:"periodId,omitempty"`
	Proposal         string                `json:"proposalId,omitempty"`
	ProposalRevision string                `json:"proposalRevision,omitempty"`
	Member           string                `json:"memberId,omitempty"`
	Capabilities     map[string]Capability `json:"capabilities,omitempty"`
}
