package hireprep

import f "chnhcm.local/chnhcm/internal/foundation"

type DutyRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}
type DutyObservation struct {
	Dispatch        DecisionRef `json:"dispatch"`
	Issuer          string      `json:"issuer,omitempty"`
	Number          string      `json:"number,omitempty"`
	From            string      `json:"from"`
	LastDay         string      `json:"lastDay,omitempty"`
	ObservedThrough string      `json:"observedThrough,omitempty"`
	Previous        *DutyRef    `json:"previous,omitempty"`
}
type DutyEvidence struct {
	DutyRef
	f.Period
	Dispatch        DecisionRef `json:"dispatch"`
	DispatchNumber  string      `json:"dispatchNumber"`
	Number          string      `json:"number"`
	Issuer          string      `json:"issuer"`
	ObservedThrough string      `json:"observedThrough"`
	Position        string      `json:"position"`
	PositionName    string      `json:"positionName"`
}

// ActualDuty is the period the HR operator recorded on the assignment. Source
// fields stay flat so existing immutable transfer revisions retain their shape.
type ActualDuty struct {
	f.Period
	Position        string `json:"position"`
	PositionName    string `json:"positionName"`
	ObservedThrough string `json:"observedThrough"`
	*DutyRef
	Dispatch       *DecisionRef `json:"dispatch,omitempty"`
	DispatchNumber string       `json:"dispatchNumber,omitempty"`
	Issuer         string       `json:"issuer,omitempty"`
	Number         string       `json:"number,omitempty"`
}

type DutyDetails struct {
	Position string       `json:"position"`
	From     string       `json:"from"`
	LastDay  string       `json:"lastDay,omitempty"`
	Dispatch *DecisionRef `json:"dispatch,omitempty"`
}

type DutySources struct {
	Decisions    []DecisionOption `json:"decisions"`
	Observations []DutyEvidence   `json:"observations"`
}
type DutyCommand struct {
	Actual      *DutyDetails     `json:"actual,omitempty"`
	Expected    string           `json:"expectedSourceVersion"`
	Action      *ActionRef       `json:"action,omitempty"`
	Observation *DutyRef         `json:"observation,omitempty"`
	Paper       *DutyObservation `json:"paper,omitempty"`
}
