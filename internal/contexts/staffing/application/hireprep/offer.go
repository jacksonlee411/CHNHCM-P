package hireprep

import f "chnhcm.local/chnhcm/internal/foundation"

type OfferGradePeriod struct {
	f.Period `json:",inline"`
	Grade    GradeRef `json:"grade"`
}

type OfferGradeSearch struct {
	Version string `json:"version"`
	Search  string `json:"search,omitempty"`
	Page    int    `json:"page"`
}

type OfferGradePage struct {
	Items   []OfferGradeOption `json:"items"`
	HasMore bool               `json:"hasMore"`
}

type OfferGradeOption struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Code          string `json:"code,omitempty"`
	DuplicateName bool   `json:"duplicateName,omitempty"`
}

type OfferHireCommand struct {
	Expected     *Adoption          `json:"expected,omitempty"`
	Version      string             `json:"version"`
	Person       string             `json:"person"`
	Employer     string             `json:"employer"`
	Arrival      string             `json:"arrival"`
	LastDay      string             `json:"lastDay,omitempty"`
	Department   string             `json:"department"`
	Job          string             `json:"job"`
	Position     string             `json:"position,omitempty"`
	Grade        string             `json:"grade,omitempty"`
	GradePeriods []OfferGradePeriod `json:"gradePeriods,omitempty"`
}
type OfferHireState struct {
	SelectedGrade  *OfferGradeOption `json:"selectedGrade,omitempty"`
	Missing        []string          `json:"missing,omitempty"`
	CanChooseGrade bool              `json:"canChooseGrade,omitempty"`
	GradeIssue     string            `json:"gradeIssue,omitempty"`
	CanHire        bool              `json:"canHire"`
	Binding        *OfferHireCommand `json:"binding,omitempty"`
	Result         *ActionRef        `json:"result,omitempty"`
	Assignment     string            `json:"assignment,omitempty"`
}
