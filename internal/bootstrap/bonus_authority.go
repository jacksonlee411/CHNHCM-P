package bootstrap

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The customer installs the register and signed originals out of band. No
// interactive operation or HTTP body can add an issuer or authorize a key.
type bonusAppointment struct {
	Instance, Person, Period, Month, Role string
	Posts                                 []string
	Office                                pay.BonusOffice
	Issuer, From, Until                   string
	PublicKey                             []byte
	RevokedAt                             string
}
type bonusDecision struct {
	Format, Instance, Role, Appointment, Original                string
	Version                                                      int
	Pair, Other, Statement, Kind, IssuedAt, ExpiresAt, Reference string
	GrossCents, AmountCents, EmployerCents                       *int64
	EmployerReference                                            string
}
type bonusSigned struct {
	Decision  bonusDecision
	Signature []byte
	RevokedAt string
}
type bonusWithdrawal struct {
	ID, RevokedAt string
}
type bonusRegister struct {
	Edition      int64
	Withdrawals  []bonusWithdrawal
	Appointments []bonusAppointment
	Originals    []bonusSigned
}
type bonusDirectory struct {
	book      bonusRegister
	issuers   []string
	offices   map[string][]bonusAppointment
	originals map[string][]bonusSigned
	appointed map[string]bonusAppointment
}

var errBonusRegister = errors.New("单发责任名册或签发原件无效")

func missingBonusEvidence() error {
	return f.Fail(409, "BONUS_AUTHORITY", "请核对原单发责任方、核定依据及其有效版本")
}

func officeKey(person, period, month, role string, posts []string) string {
	return strings.Join([]string{person, period, month, role, strings.Join(posts, ",")}, "/")
}
func validInstant(v string) bool {
	at, err := time.Parse(time.RFC3339, v)
	return err == nil && at.Year() > 0 && at.UTC().Format(time.RFC3339) == v
}
func validIDs(values ...string) bool {
	for _, v := range values {
		if !f.ValidID(v) {
			return false
		}
	}
	return true
}
func validSource(s string, n int) bool {
	return !strings.ContainsRune(s, 0) && strings.TrimSpace(s) != "" && len(s) <= n
}
func validCharge(n *int64) bool { return n != nil && *n >= 0 && *n < 1e14 }
func loadBonusDirectory(instance, path string) (*bonusDirectory, error) {
	d := &bonusDirectory{offices: map[string][]bonusAppointment{}, originals: map[string][]bonusSigned{}, appointed: map[string]bonusAppointment{}}
	if path == "" {
		return d, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errBonusRegister
	}
	var book bonusRegister
	// Canonical objects disallow duplicate keys, unknown fields, omitted zeroes
	// and differently named fields that might mean different things to an issuer.
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil || json.Unmarshal(raw, &book) != nil {
		return nil, errBonusRegister
	}
	canonical, err := json.Marshal(book)
	if err != nil || !bytes.Equal(canonical, compact.Bytes()) {
		return nil, errBonusRegister
	}
	if book.Edition < 1 || len(book.Appointments) == 0 {
		return nil, errBonusRegister
	}
	d.book = book
	withdrawn := map[string]string{}
	for _, r := range book.Withdrawals {
		if !f.ValidID(r.ID) || !validInstant(r.RevokedAt) || withdrawn[r.ID] != "" {
			return nil, errBonusRegister
		}
		withdrawn[r.ID] = r.RevokedAt
	}
	keys, officers := map[string]string{}, map[string]string{}
	for _, a := range book.Appointments {
		o := a.Office
		if a.RevokedAt != "" {
			return nil, errBonusRegister
		}
		a.RevokedAt = withdrawn[o.Appointment]
		delete(withdrawn, o.Appointment)
		if a.Instance != instance || !validIDs(a.Person, a.Period, a.Issuer, o.Appointment, o.Authority, o.Assignment) || !f.ValidDate(a.Month+"-01") || !validSource(o.Region, 100) || len(a.Posts) == 0 || !validIDs(a.Posts...) || !slices.IsSorted(a.Posts) || len(slices.Compact(slices.Clone(a.Posts))) != len(a.Posts) || !slices.Contains(a.Posts, o.Assignment) ||
			(a.Role != "withholding" && a.Role != "contribution") || !validInstant(a.From) || !validInstant(a.Until) || a.From >= a.Until || (a.RevokedAt != "" && !validInstant(a.RevokedAt)) || len(a.PublicKey) != ed25519.PublicKeySize {
			return nil, errBonusRegister
		}
		if _, ok := d.appointed[o.Appointment]; ok {
			return nil, errBonusRegister
		}
		k := string(a.PublicKey)
		if keys[k] != "" && keys[k] != a.Role || officers[a.Issuer] != "" && officers[a.Issuer] != a.Role {
			return nil, errBonusRegister
		}
		if officers[a.Issuer] == "" {
			d.issuers = append(d.issuers, a.Issuer)
		}
		keys[k], officers[a.Issuer] = a.Role, a.Role
		d.appointed[o.Appointment] = a
		idx := officeKey(a.Person, a.Period, a.Month, a.Role, a.Posts)
		d.offices[idx] = append(d.offices[idx], a)
	}
	ids := map[string]bool{}
	pairs := map[string]bonusDecision{}
	for _, signed := range book.Originals {
		v := signed.Decision
		if signed.RevokedAt != "" || d.appointed[v.Original].Issuer != "" {
			return nil, errBonusRegister
		}
		signed.RevokedAt = withdrawn[v.Original]
		delete(withdrawn, v.Original)
		a, ok := d.appointed[v.Appointment]
		digest, e := hex.DecodeString(v.Statement)
		if !ok || a.Role != v.Role || v.Instance != instance || v.Format != "CHNHCM-separate-1" || !validIDs(v.Original, v.Pair, v.Other) || v.Version <= 0 || v.Version > 2147483647 || ids[v.Original] || v.Original == v.Other || e != nil || len(digest) != 32 || hex.EncodeToString(digest) != v.Statement ||
			!validInstant(v.IssuedAt) || !validInstant(v.ExpiresAt) || v.IssuedAt < a.From || v.IssuedAt >= v.ExpiresAt || v.ExpiresAt > a.Until || (signed.RevokedAt != "" && !validInstant(signed.RevokedAt)) ||
			!validSource(v.Reference, 500) || (v.Kind != "APPROVED" && v.Kind != "SYNTHETIC") || !validCharge(v.AmountCents) {
			return nil, errBonusRegister
		}
		if v.Role == "withholding" {
			if !validCharge(v.GrossCents) || *v.AmountCents > *v.GrossCents || v.EmployerCents != nil || v.EmployerReference != "" {
				return nil, errBonusRegister
			}
		} else if v.GrossCents != nil || !validCharge(v.EmployerCents) || !validSource(v.EmployerReference, 500) {
			return nil, errBonusRegister
		}
		msg, e := json.Marshal(v)
		if e != nil || !ed25519.Verify(a.PublicKey, msg, signed.Signature) {
			return nil, errBonusRegister
		}
		if first, found := pairs[v.Pair]; found {
			if first.Role == v.Role || first.Other != v.Original || first.Original != v.Other || first.Statement != v.Statement || first.Kind != v.Kind {
				return nil, errBonusRegister
			}
		} else {
			pairs[v.Pair] = v
		}
		ids[v.Original] = true
		d.originals[v.Statement] = append(d.originals[v.Statement], signed)
	}
	if len(withdrawn) > 0 || len(pairs)*2 != len(d.book.Originals) {
		return nil, errBonusRegister
	}
	return d, nil
}

// The previous counts come from the instance, never from the new file.
// Re-encode the exact prefix so a subsequent edition can only append.
func (d *bonusDirectory) prefix(edition int64, appointments, originals, withdrawals int) []byte {
	b := d.book
	if appointments > len(b.Appointments) || originals > len(b.Originals) || withdrawals > len(b.Withdrawals) {
		return nil
	}
	b.Edition = edition
	b.Appointments = b.Appointments[:appointments]
	b.Originals = b.Originals[:originals]
	b.Withdrawals = b.Withdrawals[:withdrawals]
	if originals == 0 {
		b.Originals = nil
	}
	if withdrawals == 0 {
		b.Withdrawals = nil
	}
	raw, e := json.Marshal(b)
	if e != nil {
		return nil
	}
	sum := sha256.Sum256(raw)
	return sum[:]
}

// Directory instants are canonical UTC seconds. A partial intersection
// includes a competing appointment that began and ended during the wait.
type bonusInterval struct{ start, end string }

func intervalOf(a bonusAppointment) bonusInterval {
	return bonusInterval{a.From, earlierCutoff(a.Until, a.RevokedAt)}
}
func earlierCutoff(end, revoked string) string {
	if revoked != "" {
		return min(end, revoked)
	}
	return end
}
func (i bonusInterval) intersects(first, last string) bool {
	return i.start < i.end && i.start <= last && first < i.end
}
func (i bonusInterval) covers(first, last string) bool {
	return i.start <= first && last < i.end
}

func (d *bonusDirectory) Offices(person, period, month string, posts []string, window pay.BonusWindow) (tax, fee pay.BonusOffice, err error) {
	if window.At.IsZero() || window.Through.Before(window.At) {
		return tax, fee, missingBonusEvidence()
	}
	first, last := window.At.UTC().Format(time.RFC3339), window.Through.UTC().Format(time.RFC3339)
	for role, out := range map[string]*pay.BonusOffice{"withholding": &tax, "contribution": &fee} {
		for _, a := range d.offices[officeKey(person, period, month, role, posts)] {
			when := intervalOf(a)
			if !when.intersects(first, last) {
				continue
			}
			if !when.covers(first, last) || out.Appointment != "" {
				return tax, fee, missingBonusEvidence()
			}
			*out = a.Office
		}
		if out.Appointment == "" {
			return tax, fee, missingBonusEvidence()
		}
	}
	return tax, fee, nil
}
func (d *bonusDirectory) Decisions(statement string, window pay.BonusWindow) (tax, fee pay.BonusDocument, err error) {
	if window.At.IsZero() || window.Through.Before(window.At) {
		return tax, fee, missingBonusEvidence()
	}
	first, last := window.At.UTC().Format(time.RFC3339), window.Through.UTC().Format(time.RFC3339)
	for _, s := range d.originals[statement] {
		v := s.Decision
		a := d.appointed[v.Appointment]
		when := intervalOf(a)
		when.start = max(when.start, v.IssuedAt)
		when.end = min(when.end, earlierCutoff(v.ExpiresAt, s.RevokedAt))
		if !when.intersects(first, last) {
			continue
		}
		out := &tax
		if v.Role == "contribution" {
			out = &fee
		}
		if !when.covers(first, last) || out.Seal.Original != "" {
			return tax, fee, missingBonusEvidence()
		}
		*out = pay.BonusDocument{Seal: f.Attestation{Original: v.Original, Version: v.Version, Issuer: a.Issuer, Appointment: v.Appointment, ValidFrom: a.From, ValidUntil: a.Until, IssuedAt: v.IssuedAt, ExpiresAt: v.ExpiresAt, PublicKey: slices.Clone(a.PublicKey), Signature: slices.Clone(s.Signature)},
			Pair: v.Pair, Other: v.Other, Statement: v.Statement, Kind: v.Kind, Reference: v.Reference, Amount: *v.AmountCents, EmployerReference: v.EmployerReference}
		if v.GrossCents != nil {
			out.Gross = *v.GrossCents
		}
		if v.EmployerCents != nil {
			out.Employer = *v.EmployerCents
		}
	}
	if tax.Pair == "" || tax.Pair != fee.Pair || tax.Other != fee.Seal.Original || fee.Other != tax.Seal.Original || tax.Kind != fee.Kind {
		return tax, fee, missingBonusEvidence()
	}
	return tax, fee, nil
}

// Historical verification uses only the exact archived document, including
// the associated key. It does not authorize a new use or consult the live book.
func (*bonusDirectory) VerifyOriginal(instance, role string, b pay.BonusDocument) bool {
	v := bonusDecision{Format: "CHNHCM-separate-1", Instance: instance, Role: role, Appointment: b.Seal.Appointment, Original: b.Seal.Original,
		Version: b.Seal.Version, Pair: b.Pair, Other: b.Other, Statement: b.Statement, Kind: b.Kind, IssuedAt: b.Seal.IssuedAt, ExpiresAt: b.Seal.ExpiresAt,
		Reference: b.Reference, AmountCents: &b.Amount, EmployerReference: b.EmployerReference}
	switch role {
	case "withholding":
		v.GrossCents = &b.Gross
	case "contribution":
		v.EmployerCents = &b.Employer
	default:
		return false
	}
	data, err := json.Marshal(v)
	return err == nil && len(b.Seal.PublicKey) == ed25519.PublicKeySize && ed25519.Verify(b.Seal.PublicKey, data, b.Seal.Signature)
}
