package postgres

import (
	"context"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	people "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type purposeLookup func(context.Context, a.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error)
type Directory struct {
	WagePeriods  func(context.Context, p.Plan, string) ([]p.WagePeriod, error)
	Originals    st.OriginalPayrollSources
	Principals   func(context.Context, string, []string, f.Period) ([]a.Target, error)
	Proposals    func(context.Context, string, string, string, string) ([]p.Choice, error)
	EnterpriseID func(context.Context) (string, error)
	People       people.StatutoryIdentities
	Posts        interface {
		st.StatutorySources
		st.StatutoryCandidates
	}
	Principal, Purpose purposeLookup
}

// An Operator lives only for the transaction to which the guard is bound.
type Operator struct {
	*RegularStore
	directory  Directory
	guard      a.Guard
	enterprise string
}

func (d Directory) Bind(ctx context.Context, g a.Guard, base RegularStore) (*Operator, error) {
	if _, err := dbtx.Require(ctx); err != nil {
		return nil, err
	}
	if g == nil || base.Store == nil || base.Instance != g.Principal().InstanceID || !f.ValidID(g.Principal().ID) || d.EnterpriseID == nil || d.People == nil || d.Posts == nil || d.Purpose == nil || d.Principal == nil {
		return nil, denied()
	}
	if err := g.ValidateUse(); err != nil {
		return nil, err
	}
	ent, err := d.EnterpriseID(ctx)
	if err != nil {
		return nil, VerificationFailure(err)
	}
	if !f.ValidID(ent) {
		return nil, denied()
	}
	op := &Operator{RegularStore: &base, directory: d, guard: g, enterprise: ent}
	base.authorizeReceipt = op.checkReceipt
	base.Principal = op.principalUses
	base.Employment = op.employment
	base.Posts = d.Posts
	base.WageUse = op.wageUse
	return op, nil
}
func (op *Operator) principalUses(ctx context.Context, owner string, period f.Period, expected string) ([]p.PrincipalUse, error) {
	spans, err := op.directory.Principal(ctx, op.guard, owner, org.PurposeCheck{Role: "withholding", Period: period, Expected: expected})
	if org.IsStatutoryPurposeInapplicable(err) {
		return nil, err
	}
	if err != nil {
		return nil, VerificationFailure(err)
	}
	var out []p.PrincipalUse
	for _, span := range spans {
		if len(span.Bindings) != 0 {
			return nil, pending()
		}
		out = append(out, p.PrincipalUse{Period: span.Period, EntityVersion: span.EntityVersion, EntityRevision: span.EntityRevision, PurposeVersion: span.PurposeVersion, Declaration: span.Declaration})
	}
	if len(out) == 0 {
		return nil, pending()
	}
	if expected == "" {
		expected = out[0].PurposeVersion
	}
	return out, validatePrincipal(period, expected, out)
}

// RequireAssessmentEntry rejects callers with no assessment read
// authority before processing identifiers. The ledger, opening and proposal
// still require all of the concrete read and evaluation decisions.
func (op *Operator) RequireAssessmentEntry(ctx context.Context) error {
	ok, e := a.StatutoryEntry(ctx, op.guard, op.enterprise, "tax.read")
	if e != nil {
		return VerificationFailure(e)
	}
	if !ok {
		return denied()
	}
	return nil
}

func (op *Operator) Workspace(ctx context.Context) (map[string]p.Capability, error) {
	caps, _, err := op.workspace(ctx)
	return caps, err
}

func (op *Operator) workspace(ctx context.Context) (map[string]p.Capability, []a.Grant, error) {
	caps := map[string]p.Capability{}
	for _, read := range []string{"tax.read", "tax.setup.read"} {
		ok, err := a.StatutoryEntry(ctx, op.guard, op.enterprise, read)
		if err != nil {
			return nil, nil, guardFailure(err)
		}
		caps[read] = p.Capability{Allowed: ok}
	}
	if !caps["tax.read"].Allowed && !caps["tax.setup.read"].Allowed {
		return nil, nil, denied()
	}
	// Navigation does not grant access to any object.
	grants := op.guard.Grants()
	if err := op.guard.UseError(); err != nil {
		return nil, nil, guardFailure(err)
	}
	for _, write := range grants {
		read := "tax.read"
		switch write.Action {
		case "tax.setup":
			read = "tax.setup.read"
		case "tax.identity", "tax.opening", "tax.correct", "tax.evaluate", "tax.recognize":
		default:
			continue
		}
		if caps[read].Allowed && f.ValidID(write.StatutoryTargetID) && slices.ContainsFunc(grants, func(g a.Grant) bool {
			return g.Action == read && g.StatutoryTargetID == write.StatutoryTargetID && (write.StatutoryPersonID == "" || g.StatutoryPersonID == "" || g.StatutoryPersonID == write.StatutoryPersonID)
		}) {
			caps[write.Action] = p.Capability{Allowed: true}
		}
	}
	return caps, grants, nil
}

func setup(kind string) bool { return kind == "registration" || kind == "policy" }
func actionFor(kind, verb string) string {
	if verb == "" {
		return ""
	}
	if setup(kind) {
		return "tax.setup"
	}
	if verb != "create" {
		return "tax.correct"
	}
	if kind == "opening" {
		return "tax.opening"
	}
	return "tax.identity"
}

func (op *Operator) permit(ctx context.Context, v p.Source, source, action string) error {
	fact := a.StatutoryFact{InstanceID: op.Instance, EnterpriseID: op.enterprise, Period: v.Period, BusinessAt: v.From, RecordID: v.ID, Revision: v.Revision, SourceVersion: source,
		ScopeKind: "tax_withholding", ScopeID: v.Scope, PersonID: v.Person}
	read, field := "tax.read", "taxBasis"
	var fields []string
	if setup(v.Kind) {
		fact.ScopeKind, fact.ScopeID = "tax_principal", v.Authority
		read, field = "tax.setup.read", "taxSetup"
	}
	switch action {
	case "tax.identity", "tax.correct", "tax.opening", "tax.setup":
		if v.Kind == "opening" {
			fields = []string{"taxOpening"}
		} else {
			fields = []string{field}
		}
	}
	d, err := a.StatutoryAccess(ctx, op.guard, read, fact, nil)
	if err != nil {
		return VerificationFailure(err)
	}
	if !d.Allowed || !slices.Contains(d.ReadFields, field) {
		return denied()
	}
	if action != "" {
		d, err = a.StatutoryAccess(ctx, op.guard, action, fact, fields)
		if err != nil {
			return VerificationFailure(err)
		}
		if !d.Allowed || !slices.Equal(d.WriteFields, fields) {
			return denied()
		}
	}
	return nil
}

func oneDay(day string) f.Period {
	v := f.Period{From: day}
	if t, e := time.Parse(time.DateOnly, day); e == nil && day != "9999-12-31" {
		v.Until = t.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	return v
}

// The employer of each segment is resolved by M04. Do not count months
// worked under a different withholding relationship as months for this one.
func (op *Operator) employment(ctx context.Context, person, owner string, window f.Period) ([]p.SourceSlice, error) {
	return op.employmentAt(ctx, person, owner, window, nil)
}

// For a one-day selector keep the record numbers belonging to the same
// authorized periods. A second census might include ineligible assignments.
func (op *Operator) employmentAt(ctx context.Context, person, owner string, window f.Period, numbers map[string]int) ([]p.SourceSlice, error) {
	if !window.Valid() || !f.ValidID(person) || !f.ValidID(owner) {
		return nil, pending()
	}
	// M04 accepts an unbounded window only for the last representable day.
	// Ask for that day separately so a future post cannot escape authorization.
	query := window
	tail := window.Until == "" && window.From != "9999-12-31"
	if tail {
		query.Until = "9999-12-31"
	}
	posts, err := op.directory.Posts.StatutoryPeriods(ctx, person, query)
	if err == nil && tail {
		var more []st.StatutoryPeriod
		more, err = op.directory.Posts.StatutoryPeriods(ctx, person, f.Period{From: query.Until})
		posts = append(posts, more...)
	}
	if err != nil {
		return nil, VerificationFailure(err)
	}
	var out []p.SourceSlice
	for _, post := range posts {
		if post.Person != person || !post.Period.Valid() || post.From < window.From ||
			window.Until != "" && (post.Until == "" || post.Until > window.Until) ||
			!f.ValidID(post.Employment) || !f.ValidID(post.Assignment) || !f.ValidID(post.Employer) || !f.ValidID(post.Source) ||
			post.BU != "" && !f.ValidID(post.BU) || post.Location != "" && !f.ValidID(post.Location) {
			return nil, pending()
		}
		if post.Employer != owner {
			continue
		}
		local, err := op.resolveWithholding(ctx, owner, post)
		if err != nil {
			return nil, err
		}
		if len(local) == 0 {
			continue
		}
		if numbers != nil {
			if _, duplicate := numbers[post.Assignment]; duplicate {
				return nil, pending()
			}
			numbers[post.Assignment] = post.RecordNumber
		}
		out = append(out, local...)
	}
	if len(out) == 0 {
		return nil, NoEmployment()
	}
	return out, nil
}

// A purpose gap can exclude a post from the annual directory. Callers
// checking adopted wage periods require complete coverage instead.
func (op *Operator) resolveWithholding(ctx context.Context, owner string, post st.StatutoryPeriod) ([]p.SourceSlice, error) {
	var out []p.SourceSlice
	refs, err := op.directory.Purpose(ctx, op.guard, owner, org.PurposeCheck{Role: "withholding", Period: post.Period, BU: post.BU, Location: post.Location})
	if org.IsStatutoryPurposeInapplicable(err) {
		return nil, nil
	}
	if err != nil {
		return nil, VerificationFailure(err)
	}
	start := post.From
	for _, use := range refs {
		if !use.Valid() || use.From != start || post.Until != "" && (use.Until == "" || use.Until > post.Until) || !f.ValidID(use.EntityVersion) || !f.ValidID(use.EntityRevision) ||
			use.EntityVersion != refs[0].EntityVersion || !f.ValidID(use.PurposeVersion) || use.PurposeVersion != refs[0].PurposeVersion ||
			!f.ValidID(use.Declaration) || len(use.Bindings) > 2 || slices.ContainsFunc(use.Bindings, func(v string) bool { return !f.ValidID(v) }) ||
			len(use.Bindings) == 2 && use.Bindings[0] == use.Bindings[1] {
			return nil, pending()
		}
		start = use.Until
		out = append(out, p.SourceSlice{Period: use.Period, Assignment: post.Assignment, Employer: post.Employer, Source: post.Source, PurposeVersion: use.PurposeVersion, Declaration: use.Declaration,
			EntityVersion: use.EntityVersion, EntityRevision: use.EntityRevision, BU: post.BU, Location: post.Location, Bindings: slices.Clone(use.Bindings)})
	}
	if len(refs) == 0 || start != post.Until {
		return nil, pending()
	}
	return out, nil
}
