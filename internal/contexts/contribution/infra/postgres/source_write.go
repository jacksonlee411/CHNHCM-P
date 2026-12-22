package postgres

import (
	"context"
	"reflect"
	"slices"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/contribution/domain"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func nonempty(v ...string) bool {
	for _, s := range v {
		if len(s) > 500 || s == "" || strings.TrimSpace(s) != s || strings.ContainsRune(s, 0) {
			return false
		}
	}
	return true
}
func (r record) validate() error {
	if sourceAction(r.kind) == "setup" && !ids(r.PurposeVersion) || sourceAction(r.kind) != "setup" && r.PurposeVersion != "" {
		return invalid()
	}
	if !ids(r.Authority) || !r.Period.Valid() {
		return invalid()
	}
	n := 0
	for _, b := range []bool{r.Account != nil, r.Policy != nil, r.Enrollment != nil, r.Proof != nil} {
		if b {
			n++
		}
	}
	if n != 1 {
		return invalid()
	}
	switch r.kind {
	case "policy":
		v := r.Policy
		if v == nil || v.Lower == nil || v.Upper == nil || v.Employee == nil || v.Employer == nil || !nonempty(v.Reference) {
			return invalid()
		}
		return r.policy().Validate()
	case "account":
		v := r.Account
		if v == nil || !ids(v.Employer, v.EmployerPurposeVersion) || v.Region != "SH" || !nonempty(v.Name, v.Code) || v.Unit == nil ||
			!(v.Scheme == "social" && *v.Unit == 20 || v.Scheme == "housing" && *v.Unit == 500) {
			return invalid()
		}
	case "enrollment":
		v := r.Enrollment
		kinds := d.Kinds()
		if v == nil || !ids(v.Person, v.Assignment, v.AssignmentSource, v.Account, v.AccountVersion, v.IncomeSource) || (v.IncomeYear != 2024 && v.IncomeYear != 2025) ||
			!slices.Contains(kinds[:], v.Kind) || v.Declared == nil || *v.Declared <= 0 || v.Eligibility != "enrolled" || r.Until == "" {
			return invalid()
		}
	case "proof":
		v := r.Proof
		m, e := monthPeriod(r.From[:7])
		if v == nil || !ids(v.Enrollment, v.EnrollmentVersion) || !nonempty(v.Origin, v.Event, v.Line, v.Version) || !f.ValidDate(v.BusinessDay) || !r.Period.Includes(v.BusinessDay) || v.Amount == nil || e != nil || r.Period != m ||
			!(v.Status == "paid" && *v.Amount > 0 || v.Status == "unpaid" && *v.Amount == 0) {
			return invalid()
		}
	default:
		return invalid()
	}
	return nil
}
func sameIdentity(old, r record) bool {
	if old.Authority != r.Authority {
		return false
	}
	switch r.kind {
	case "policy":
		return old.Policy.Kind == r.Policy.Kind && old.Policy.Region == r.Policy.Region && old.Policy.Published <= r.Policy.Published
	case "account":
		return old.Account.Employer == r.Account.Employer && old.Account.Scheme == r.Account.Scheme
	case "enrollment":
		return old.account == r.account && old.person == r.person && old.Enrollment.Kind == r.Enrollment.Kind
	case "proof":
		a, b := old.Proof, r.Proof
		return old.Period == r.Period && a.Enrollment == b.Enrollment && a.Origin == b.Origin && a.Event == b.Event && a.Line == b.Line && a.Version != b.Version
	}
	return false
}

type use struct {
	post    st.StatutoryPeriod
	purpose org.LegalAdoption
}

func (s *Store) purposes(ctx context.Context, g access.Guard, authority string, period f.Period, bu, location string) ([]org.LegalAdoption, error) {
	if s.Purpose == nil || g == nil {
		return nil, verificationFailure{}
	}
	refs, e := s.Purpose(ctx, g, authority, org.PurposeCheck{Period: period, BU: bu, Location: location, Role: "contribution"})
	if e != nil {
		return nil, s.purposeFailure(e)
	}
	cursor := period.From
	for _, v := range refs {
		if !v.Period.Valid() || !covers(period, v.Period) || v.EntityVersion != refs[0].EntityVersion || v.PurposeVersion != refs[0].PurposeVersion || v.From != cursor || !ids(v.EntityVersion, v.EntityRevision, v.PurposeVersion, v.Declaration) || !ids(v.Bindings...) {
			return nil, verificationFailure{}
		}
		cursor = v.Until
	}
	if len(refs) == 0 || cursor != period.Until {
		return nil, verificationFailure{}
	}
	if err := s.checkPurposeVersion(authority, refs[0]); err != nil {
		return nil, err
	}
	return refs, nil
}
func (s *Store) employments(ctx context.Context, g access.Guard, authority, employer, person, assignment string, period f.Period) (string, []use, error) {
	return s.checkedEmployments(ctx, g, authority, employer, person, assignment, period, nil)
}

// Directory labels and role numbers must come from the exact terms just
// verified for the same person. Both reads run under one identity lock.
func (s *Store) checkedEmployments(ctx context.Context, g access.Guard, authority, employer, person, assignment string, period f.Period, expected []st.StatutoryPeriod) (string, []use, error) {
	return s.resolveEmployments(ctx, g, authority, employer, person, assignment, period, expected, nil)
}

func (s *Store) resolveEmployments(ctx context.Context, g access.Guard, authority, employer, person, assignment string, period f.Period, expected []st.StatutoryPeriod, saved *adoptionPosts) (string, []use, error) {
	if s.People == nil || s.Posts == nil || g == nil {
		return "", nil, verificationFailure{}
	}
	who, e := s.People.StatutoryPerson(ctx, person)
	if e != nil {
		return "", nil, personFailure(e)
	}
	if who.ID != person || !ids(who.SourceVersion) {
		return "", nil, verificationFailure{}
	}
	posts, e := s.Posts.StatutoryPeriods(ctx, person, period)
	if e != nil {
		return "", nil, dependencyFailure(e)
	}
	if expected != nil && !slices.Equal(posts, expected) {
		return "", nil, verificationFailure{}
	}
	// Compare the actual post to its own publication before treating a
	// difference from the saved adoption as an established change.
	if len(posts) > 0 && period.Until != "" {
		originals, ok := s.Posts.(st.OriginalStatutorySources)
		if !ok {
			return "", nil, verificationFailure{}
		}
		for _, post := range posts {
			valid, err := originals.OriginalStatutoryPeriod(ctx, post)
			if err != nil {
				return "", nil, dependencyFailure(err)
			}
			if !valid {
				return "", nil, verificationFailure{}
			}
		}
	}
	if len(posts) == 0 && saved != nil {
		if err := s.verifyVacancy(ctx, g, authority, employer, person, assignment, period, saved); err != nil {
			return "", nil, err
		}
		if err := s.retained(ctx, person, who.SourceVersion); err != nil {
			return "", nil, err
		}
		return who.SourceVersion, nil, nil
	}
	if err := eligiblePosts(posts, period, person, employer, assignment); err != nil {
		return "", nil, err
	}
	var uses []use
	var gap bool
	for _, a := range posts {
		refs, e := s.purposes(ctx, g, authority, a.Period, a.BU, a.Location)
		if inapplicable(e) {
			gap = true
			continue
		}
		if e != nil {
			return "", nil, e
		}
		for _, v := range refs {
			b := a
			b.Period = v.Period
			uses = append(uses, use{b, v})
		}
	}
	if gap {
		return "", nil, conflict()
	}
	if e = s.retained(ctx, person, who.SourceVersion); e != nil {
		return "", nil, e
	}
	return who.SourceVersion, uses, nil
}
func (s *Store) validateParent(ctx context.Context, g access.Guard, r *record) error {
	if r.Account != nil || r.Policy != nil {
		return s.adoptConfiguration(ctx, g, r)
	}
	v := r.Enrollment
	if r.Proof != nil {
		reg, e := s.record(ctx, "enrollment", r.Proof.Enrollment, "")
		if e != nil {
			return sourceFailure(e, missing())
		}
		if reg.Revision != r.Proof.EnrollmentVersion || !covers(reg.Period, r.Period) || reg.Authority != r.Authority {
			return missing()
		}
		v = reg.Enrollment
		if v.Kind == d.Injury || v.Eligibility != "enrolled" {
			return conflict()
		}
		if _, e = s.check(ctx, g, reg.scope(), "enroll"); e != nil {
			return e
		}
	}
	account, e := s.record(ctx, "account", v.Account, "")
	if e != nil {
		return sourceFailure(e, missing())
	}
	if account.Revision != v.AccountVersion || account.Authority != r.Authority ||
		!covers(account.Period, r.Period) || (account.Account.Scheme == "housing") != (v.Kind == d.Housing) {
		return missing()
	}
	_, uses, e := s.employments(ctx, g, r.Authority, account.Account.Employer, v.Person, v.Assignment, r.Period)
	if e != nil {
		return e
	}
	for _, u := range uses {
		if u.post.Assignment != v.Assignment {
			continue
		}
		ok, err := s.supportsDeclaration(ctx, u.post, r.Period, v.IncomeYear)
		if err != nil {
			return err
		}
		if !ok || u.post.Source != v.AssignmentSource || r.employment != "" && u.post.Employment != r.employment {
			return conflict()
		}
		r.employment = u.post.Employment
	}
	if r.employment == "" {
		return conflict()
	}
	return nil
}

// Serialize competing originals in the same authority, including the
// no-previous-row case. Assessments use the shared side of the same lock.
func (s *Store) sourceLock(ctx context.Context, authority string, write bool) error {
	key := "contribution/sources/" + s.Instance + "/" + authority
	if write {
		return dbtx.Lock(ctx, key)
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", key)
	return e
}
func (s *Store) ensureUnique(ctx context.Context, r record) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	args := []any{s.Instance, r.ID, r.From, r.Until, r.Authority}
	var condition string
	switch r.kind {
	case "policy":
		condition = "r.authority_id=$5 AND p.kind=$6 AND p.region=$7"
		args = append(args, r.Policy.Kind, r.Policy.Region)
	case "account":
		condition = "r.authority_id=$5 AND a.region=$6 AND (a.scheme=$7 OR a.code=$8)"
		args = append(args, r.Account.Region, r.Account.Scheme, r.Account.Code)
	case "enrollment":
		condition = "r.authority_id=$5 AND e.person_id=$6 AND e.kind=$7"
		args = append(args, r.person, r.Enrollment.Kind)
	case "proof":
		v := r.Proof
		condition = "r.authority_id=$5 AND q.enrollment_id=$6"
		args = append(args, v.Enrollment)
		if e = dbtx.Lock(ctx, "contribution/proof/"+s.Instance+"/"+v.Origin+"/"+v.Event+"/"+v.Line); e != nil {
			return e
		}
		var duplicate bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.proof q JOIN contribution.source_record r USING(instance_id,revision)
 WHERE q.instance_id=$1 AND origin=$2 AND event_id=$3 AND line_id=$4 AND (r.id<>$5 OR source_version=$6))`, s.Instance, v.Origin, v.Event, v.Line, r.ID, v.Version).Scan(&duplicate)
		if e != nil {
			return e
		}
		if duplicate {
			return conflict()
		}
	}
	var found bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.source_record r
 LEFT JOIN contribution.policy p USING(instance_id,revision)
 LEFT JOIN contribution.agency_account a USING(instance_id,revision)
 LEFT JOIN contribution.enrollment e USING(instance_id,revision)
 LEFT JOIN contribution.proof q USING(instance_id,revision)
 WHERE r.instance_id=$1 AND r.id<>$2 AND r.period && daterange($3::date,nullif($4,'')::date,'[)') AND `+currentRecord+" AND "+condition+")", args...).Scan(&found)
	if e != nil {
		return e
	}
	if found {
		return conflict()
	}
	return nil
}
func (s *Store) canRemove(ctx context.Context, r record) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	var used bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.source_record a WHERE instance_id=$1 AND id=$2 AND (
 EXISTS(SELECT FROM contribution.enrollment e JOIN contribution.source_record r USING(instance_id,revision) WHERE e.instance_id=a.instance_id AND e.account_id=a.id AND `+currentRecord+`)
 OR EXISTS(SELECT FROM contribution.proof q JOIN contribution.source_record r USING(instance_id,revision) WHERE q.instance_id=a.instance_id AND q.enrollment_id=a.id AND `+currentRecord+`)
 OR EXISTS(SELECT FROM contribution.obligation_line l WHERE l.instance_id=a.instance_id AND a.revision IN(l.policy_version,l.enrollment_version,l.proof_version))
 OR EXISTS(SELECT FROM contribution.adoption_line l WHERE l.instance_id=a.instance_id AND l.proof_version=a.revision)))`, s.Instance, r.ID).Scan(&used)
	if e != nil {
		return dependencyFailure(e)
	}
	if used {
		return conflict()
	}
	return nil
}

func (s *Store) Maintain(ctx context.Context, g access.Guard, kind string, in p.SourceCommand) (p.Source, error) {
	s = s.checkIdentities()
	var zero p.Source
	if !category(kind) || !slices.Contains([]string{"create", "correct", "delete"}, in.Action) {
		return zero, invalid()
	}
	if in.Action == "create" && (in.ID != "" || in.Expected != "") || in.Action != "create" && !ids(in.ID, in.Expected) {
		return zero, invalid()
	}
	receipt, digest, e := s.request(ctx, g, in.RequestID, kind, in.Action, in)
	if e != nil {
		return zero, e
	}
	if receipt != nil {
		v, err := s.sourceView(ctx, g, receipt.source)
		if err != nil {
			return zero, receiptFailure(err)
		}
		return checkedReplay(g, v)
	}
	r := record{Source: p.Source{ID: in.ID, Revision: f.NewID(), Previous: in.Expected, Action: in.Action, SourceValue: in.SourceValue}, kind: kind}
	var old record
	action := sourceAction(kind)
	if in.Action != "create" {
		old, e = s.record(ctx, kind, in.ID, in.Expected)
		if e != nil {
			return zero, e
		}
		if e = s.checkSource(ctx, g, old, action); e != nil {
			return zero, e
		}
		if in.Action == "delete" {
			if in.SourceValue != (p.SourceValue{}) {
				return zero, invalid()
			}
			r.SourceValue, r.person, r.account = old.SourceValue, old.person, old.account
		}
	} else {
		r.ID = f.NewID()
	}
	// The authorized declaration is this enrollment revision, not an
	// identifier supplied by the browser. Preserve the original value for
	// comparison so omitting an unchanged identifier cannot mint a revision.
	if kind == "enrollment" && r.Enrollment != nil && in.Action != "delete" {
		v := *r.Enrollment
		if v.IncomeSource != "" && (old.Enrollment == nil || old.Enrollment.IncomeSource != v.IncomeSource) {
			return zero, invalid()
		}
		v.IncomeSource = r.Revision
		if old.Enrollment != nil {
			v.IncomeSource = old.Enrollment.IncomeSource
		}
		r.Enrollment = &v
	}
	if e = r.validate(); e != nil {
		return zero, e
	}
	if v := r.Enrollment; v != nil {
		r.person, r.account = v.Person, v.Account
	}
	if v := r.Proof; v != nil {
		reg, err := s.record(ctx, "enrollment", v.Enrollment, v.EnrollmentVersion)
		if err != nil {
			return zero, err
		}
		r.person, r.account = reg.person, reg.account
	}
	if e = s.checkSource(ctx, g, r, action); e != nil {
		return zero, e
	}
	if kind == "account" {
		if e = s.accountLock(ctx, r.ID, true); e != nil {
			return zero, e
		}
	}
	if e = s.sourceLock(ctx, r.Authority, true); e != nil {
		return zero, e
	}
	if in.Action != "create" {
		head, err := s.record(ctx, kind, in.ID, "")
		if err != nil {
			return zero, sourceFailure(err, conflict())
		}
		if head.Revision != in.Expected {
			return zero, conflict()
		}
		if in.Action == "correct" && (!sameIdentity(old, r) || reflect.DeepEqual(old.SourceValue, r.SourceValue)) {
			return zero, conflict()
		}
	}
	if in.Action == "delete" {
		e = s.canRemove(ctx, r)
	} else {
		if r.Enrollment != nil {
			r.Enrollment.IncomeSource = r.Revision
		}
		if e = s.validateParent(ctx, g, &r); e == nil {
			e = s.ensureUnique(ctx, r)
		}
	}
	if e != nil {
		return zero, e
	}
	if r.person != "" && in.Action != "delete" {
		if e = s.retained(ctx, r.person, ""); e != nil {
			return zero, e
		}
	}
	if e = s.insertRecord(ctx, r, g.Principal().ID); e != nil {
		return zero, e
	}
	if e = s.saveReceipt(ctx, g, in.RequestID, kind, r.Action, r.ID, r.Revision, digest); e != nil {
		return zero, e
	}
	return s.Source(ctx, g, kind, r.ID, r.Revision)
}
func (s *Store) insertRecord(ctx context.Context, r record, subject string) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO contribution.source_record(instance_id,id,revision,previous,category,operation,authority_id,period,subject_id)
 VALUES($1,$2,$3,nullif($4,'')::uuid,$5,$6,$7,daterange($8::date,nullif($9,'')::date,'[)'),$10)`, s.Instance, r.ID, r.Revision, r.Previous, r.kind, r.Action, r.Authority, r.From, r.Until, subject)
	if e != nil || r.Action == "delete" {
		return e
	}
	for _, adoption := range []struct {
		role string
		uses []org.LegalAdoption
	}{{"contribution", r.adopted}, {"employer", r.employerUses}} {
		for _, ref := range adoption.uses {
			_, e = tx.Exec(ctx, `INSERT INTO contribution.source_purpose_use(instance_id,revision,purpose_role,period,entity_version,entity_revision,purpose_version,declaration_revision)
      VALUES($1,$2,$3,daterange($4::date,nullif($5,'')::date,'[)'),$6,$7,$8,$9)`, s.Instance, r.Revision, adoption.role, ref.From, ref.Until, ref.EntityVersion, ref.EntityRevision, ref.PurposeVersion, ref.Declaration)
			if e != nil {
				return e
			}
		}
	}
	switch r.kind {
	case "account":
		v := r.Account
		_, e = tx.Exec(ctx, "INSERT INTO contribution.agency_account VALUES($1,$2,$3,$4,$5,$6,$7,$8)", s.Instance, r.Revision, v.Employer, v.Region, v.Scheme, v.Code, v.Name, *v.Unit)
	case "policy":
		v := r.Policy
		_, e = tx.Exec(ctx, "INSERT INTO contribution.policy VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", s.Instance, r.Revision, v.Kind, v.Region, v.Published, v.Reference, *v.Lower, *v.Upper, *v.Employee, *v.Employer)
	case "enrollment":
		v := r.Enrollment
		_, e = tx.Exec(ctx, "INSERT INTO contribution.enrollment VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)", s.Instance, r.Revision, v.Account, v.AccountVersion, v.Person, r.employment, v.Assignment, v.AssignmentSource, v.Kind, v.Eligibility, v.IncomeSource, v.IncomeYear, *v.Declared)
	case "proof":
		v := r.Proof
		_, e = tx.Exec(ctx, "INSERT INTO contribution.proof VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", s.Instance, r.Revision, v.Enrollment, v.EnrollmentVersion, v.Origin, v.Event, v.Line, v.Version, v.Status, v.BusinessDay, *v.Amount)
	}
	return e
}

// The supported annual basis is the previous full calendar year with this
// employer on the bearing assignment. A new concurrent job does not reset it.
func supportsDeclaredYear(post st.StatutoryPeriod, year int) bool {
	return year == 2024 && f.ValidDate(post.TermFrom) && post.TermFrom <= "2024-01-01" && (post.TermUntil == "" || post.TermUntil >= "2025-01-01")
}

// In the two supported Shanghai months the year and registration span
// identify exactly one basis. Require the entire first calendar month.
func (s *Store) supportsDeclaration(ctx context.Context, post st.StatutoryPeriod, period f.Period, year int) (bool, error) {
	if year == 2024 {
		return supportsDeclaredYear(post, year), nil
	}
	if year != 2025 || post.RecordNumber != 0 || post.TermFrom != period.From ||
		post.TermUntil != "" && post.TermUntil < period.Until {
		return false, nil
	}
	return s.checkTransfer(ctx, post, period)
}

func (s *Store) checkTransfer(ctx context.Context, post st.StatutoryPeriod, period f.Period) (bool, error) {
	july := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	august := f.Period{From: july.Until, Until: "2025-09-01"}
	if period != july && period != august {
		return false, nil
	}
	source, ok := s.Posts.(st.StatutoryTransfers)
	if !ok {
		return false, verificationFailure{}
	}
	eligible, err := source.TransferredEmployment(ctx, post, period.From)
	if err != nil {
		return false, dependencyFailure(err)
	}
	return eligible, nil
}

func (s *Store) retained(ctx context.Context, person, expected string) error {
	if s.People == nil {
		return verificationFailure{}
	}
	who, e := s.People.StatutoryPerson(ctx, person)
	if e != nil {
		return personFailure(e)
	}
	if who.ID != person || !ids(who.SourceVersion) || expected != "" && expected != who.SourceVersion {
		return verificationFailure{}
	}
	return nil
}

// Incomplete provider data cannot be treated as a legitimate short term.
func eligiblePosts(posts []st.StatutoryPeriod, period f.Period, person, employer, assignment string) error {
	seen := map[string]st.StatutoryPeriod{}
	eligible := true
	for _, a := range posts {
		term := f.Period{From: a.TermFrom, Until: a.TermUntil}
		if a.Person != person || !ids(a.Employment, a.Employer, a.Assignment, a.Source) || !a.Period.Valid() || !term.Valid() || !covers(period, a.Period) || !covers(term, a.Period) {
			return verificationFailure{}
		}
		start := max(period.From, a.TermFrom)
		if last, ok := seen[a.Assignment]; ok {
			if a.Source != last.Source || a.Employer != last.Employer || a.Employment != last.Employment || a.TermFrom != last.TermFrom || a.TermUntil != last.TermUntil {
				return verificationFailure{}
			}
			start = last.Until
		}
		if start != a.From {
			return verificationFailure{}
		}
		seen[a.Assignment] = a
		if a.Employer != employer || !covers(term, period) {
			eligible = false
		}
	}
	for _, a := range seen {
		end := period.Until
		if a.TermUntil != "" && (end == "" || a.TermUntil < end) {
			end = a.TermUntil
		}
		if a.Until != end {
			return verificationFailure{}
		}
	}
	if _, ok := seen[assignment]; !ok || !eligible {
		return conflict()
	}
	return nil
}
