package public

import (
	"context"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// BonusStatement is an authorized projection of earnings before either
// authority makes its decision. It never contains tax or contribution amounts.
type BonusStatement struct {
	Instance             string              `json:"instance"`
	Person               string              `json:"person"`
	Period               string              `json:"period"`
	Month                string              `json:"month"`
	Previous             string              `json:"previous"`
	AdoptedTax           string              `json:"adoptedTax"`
	AdoptedContribution  string              `json:"adoptedContribution"`
	TaxHead              string              `json:"taxHead"`
	ContributionHead     string              `json:"contributionHead"`
	TaxOriginal          string              `json:"taxOriginal"`
	ContributionOriginal string              `json:"contributionOriginal"`
	Withholding          BonusResponsibility `json:"withholding"`
	Contribution         BonusResponsibility `json:"contribution"`
	Before               []BonusEarning      `json:"before,omitempty"`
	After                []BonusEarning      `json:"after,omitempty"`
	PreviousSegments     []BonusSegment      `json:"previousSegments,omitempty"`
	Segments             []BonusSegment      `json:"segments,omitempty"`
	GrossCents           int64               `json:"grossCents"`
}
type BonusEarning struct {
	Assignment       string          `json:"assignment"`
	MembershipSource string          `json:"membershipSource"`
	From             string          `json:"from"`
	Until            string          `json:"until"`
	Group            string          `json:"group"`
	Calendar         string          `json:"calendar"`
	Membership       string          `json:"membership"`
	Payer            string          `json:"payer"`
	PayerUses        []PayerAdoption `json:"payerUses"`
	Mapping          string          `json:"mapping"`
	Share            string          `json:"share"`
	Item             string          `json:"item"`
	Component        string          `json:"component"`
	Award            string          `json:"award"`
	Revision         string          `json:"revision"`
	Exact            string          `json:"exact"`
	Grant            string          `json:"grant"`
	Line             string          `json:"line"`
	Cycle            string          `json:"cycle"`
	CarriedFrom      string          `json:"carriedFrom"`
	RosterVersion    int             `json:"rosterVersion"`
	Version          int64           `json:"version"`
	Cents            int64           `json:"cents"`
	Withdrawn        bool            `json:"withdrawn"`
}
type BonusSegment struct {
	RecordNumber     int      `json:"recordNumber"`
	Assignment       string   `json:"assignment"`
	Source           string   `json:"source"`
	From             string   `json:"from"`
	Until            string   `json:"until"`
	BU               string   `json:"bu"`
	Location         string   `json:"location"`
	TaxUses          []string `json:"taxUses,omitempty"`
	ContributionUses []string `json:"contributionUses,omitempty"`
}
type BonusResponsibility struct {
	Appointment string   `json:"appointment"`
	Authority   string   `json:"authority"`
	Assignment  string   `json:"assignment"`
	Region      string   `json:"region"`
	Uses        []string `json:"uses,omitempty"`
}
type BonusStatementResult struct {
	Facts  BonusStatement `json:"facts"`
	Digest string         `json:"digest"`
}
type BonusStatementReader interface {
	BonusStatement(context.Context, f.Credentials, string, string) (BonusStatementResult, error)
}

// Only the deployment adapter supplies independent decisions. HTTP commands
// can request a statement, never a signature, a public key or statutory amounts.
type BonusOffice struct {
	Appointment, Authority, Assignment, Region string
}
type BonusDocument struct {
	Seal                                    f.Attestation
	Pair, Other, Statement, Kind, Reference string
	Gross, Amount                           int64
	EmployerReference                       string
	Employer                                int64
}

// BonusWindow is the closed interval checked by the access guard.
type BonusWindow struct{ At, Through time.Time }

type BonusAuthority interface {
	VerifyOriginal(instance, role string, document BonusDocument) bool
	Offices(person, period, month string, assignments []string, window BonusWindow) (BonusOffice, BonusOffice, error)
	Decisions(statement string, window BonusWindow) (BonusDocument, BonusDocument, error)
}
