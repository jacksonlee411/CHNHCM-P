package foundation

// Attestation is a detached, versioned signature over an original document.
// The consumer owns its contents, trust policy and business interpretation.
type Attestation struct {
	Original                                   string
	Version                                    int
	Issuer, Appointment                        string
	ValidFrom, ValidUntil, IssuedAt, ExpiresAt string
	PublicKey, Signature                       []byte
}

// PairedOriginal identifies both decisions made on one immutable statement.
type PairedOriginal struct {
	Seal                   Attestation
	Pair, Other, Statement string
}
