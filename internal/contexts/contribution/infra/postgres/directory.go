package postgres

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ p.SourceService[access.Guard] = (*Store)(nil)

func (s *Store) Workspace(ctx context.Context, g access.Guard) (map[string]p.Capability, error) {
	enterprise, e := s.enterprise(ctx, g)
	if e != nil {
		return nil, e
	}
	caps := map[string]p.Capability{}
	for _, action := range []string{"contribution.setup.read", "contribution.read"} {
		allowed, e := access.StatutoryEntry(ctx, g, enterprise, action)
		if e != nil {
			return nil, accessFailure(e)
		}
		caps[action] = p.Capability{Allowed: allowed}
	}
	if !caps["contribution.setup.read"].Allowed && !caps["contribution.read"].Allowed {
		return nil, missing()
	}
	// Navigation only. Actual candidates and submitted records are checked
	// by exact target, person, period and current authority.
	grants := g.Grants()
	for _, write := range grants {
		var read string
		switch write.Action {
		case "contribution.setup":
			read = "contribution.setup.read"
		case "contribution.enroll":
			read = "contribution.read"
		default:
			continue
		}
		if !caps[read].Allowed || !ids(write.StatutoryTargetID) {
			continue
		}
		if slices.ContainsFunc(grants, func(v access.Grant) bool {
			return v.Action == read && v.StatutoryTargetID == write.StatutoryTargetID &&
				(v.StatutoryPersonID == "" || write.StatutoryPersonID == "" || write.StatutoryPersonID == v.StatutoryPersonID)
		}) {
			caps[write.Action] = p.Capability{Allowed: true}
		}
	}
	return caps, nil
}
func validBrowse(in p.Browse) bool {
	for _, id := range []string{in.Person, in.Account, in.Assignment} {
		if id != "" && !ids(id) {
			return false
		}
	}
	return in.Page >= 1 && in.Page <= 1000000 && len(in.Search) <= 200 && (in.BusinessAt == "" || f.ValidDate(in.BusinessAt))
}
func page[T any](rows []T, n int) p.Page[T] {
	start, end := min(len(rows), (n-1)*20), min(len(rows), n*20)
	return p.Page[T]{Items: append([]T{}, rows[start:end]...), Page: n, HasMore: end < len(rows)}
}
func matches(search string, fields ...string) bool {
	q := strings.ToLower(strings.TrimSpace(search))
	return slices.ContainsFunc(fields, func(v string) bool { return strings.Contains(strings.ToLower(v), q) })
}

func (s *Store) visible(ctx context.Context, g access.Guard, kind string, in p.Browse) ([]record, error) {
	if !category(kind) || !validBrowse(in) {
		return nil, invalid()
	}
	if _, e := s.enterprise(ctx, g); e != nil {
		return nil, e
	}
	tx, _ := dbtx.Require(ctx)
	rows, e := tx.Query(ctx, `SELECT r.revision::text FROM contribution.source_record r WHERE instance_id=$1 AND category=$2
 AND ($3::text='' OR r.period @> nullif($3,'')::date) AND ($4 OR (`+currentRecord+`)) ORDER BY lower(period),id,r.recorded_at DESC,r.revision`, s.Instance, kind, in.BusinessAt, in.History)
	if e != nil {
		return nil, e
	}
	revs, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, e
	}
	var list []record
	for _, rev := range revs {
		r, e := s.record(ctx, kind, "", rev)
		if e != nil {
			return nil, e
		}
		account := r.account
		if kind == "account" {
			account = r.ID
		}
		if in.Person != "" && in.Person != r.person || in.Account != "" && in.Account != account {
			continue
		}
		if in.Assignment != "" && (r.Enrollment == nil || r.Enrollment.Assignment != in.Assignment) {
			continue
		}
		v, e := s.sourceView(ctx, g, r)
		if unavailable(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		fields := []string{r.ID, r.Revision, r.Authority, r.person, r.account}
		switch kind {
		case "policy":
			fields = append(fields, r.Policy.Kind, r.Policy.Reference)
		case "account":
			fields = append(fields, r.Account.Code, r.Account.Name)
		case "enrollment":
			fields = append(fields, r.Enrollment.Kind, r.Enrollment.Assignment)
		case "proof":
			fields = append(fields, r.Proof.Event, r.Proof.Line)
		}
		if matches(in.Search, fields...) {
			r.Source = v
			list = append(list, r)
		}
	}
	return list, nil
}

func (s *Store) Sources(ctx context.Context, g access.Guard, kind string, in p.Browse) (p.Page[p.Source], error) {
	records, e := s.visible(ctx, g, kind, in)
	if e != nil {
		return p.Page[p.Source]{}, e
	}
	var list []p.Source
	for _, r := range records {
		list = append(list, r.Source)
	}
	return page(list, in.Page), nil
}
func (s *Store) Choices(ctx context.Context, g access.Guard, in p.Browse) (p.Page[p.Choice], error) {
	s = s.checkIdentities()
	var zero p.Page[p.Choice]
	day, e := time.Parse(time.DateOnly, in.BusinessAt)
	if e != nil || !validBrowse(in) || in.History {
		return zero, invalid()
	}
	if _, e = s.enterprise(ctx, g); e != nil {
		return zero, e
	}
	span := daySpan(day)
	var list []p.Choice
	accountPeople := map[string][]string{}
	switch in.Purpose {
	case "principal", "employer":
		var owners []string
		for _, grant := range g.Grants() {
			if grant.Action == "contribution.setup.read" && grant.ScopeKind == "contribution_principal" && ids(grant.StatutoryTargetID) {
				owners = append(owners, grant.StatutoryTargetID)
			}
		}
		slices.Sort(owners)
		for _, owner := range slices.Compact(owners) {
			fact := scope{owner: owner, version: owner, period: span}
			if _, err := s.check(ctx, g, fact, ""); err != nil {
				if unavailable(err) {
					continue
				}
				return zero, err
			}
			refs, err := s.principalUses(ctx, g, owner, "contribution", span, "")
			if err != nil {
				if inapplicable(err) {
					continue
				}
				return zero, err
			}
			fact.version = refs[0].PurposeVersion
			if _, err = s.check(ctx, g, fact, ""); err != nil {
				if unavailable(err) {
					continue
				}
				return zero, err
			}
			if in.Purpose == "employer" {
				refs, err = s.principalUses(ctx, g, owner, "employer", span, "")
				if err != nil {
					if inapplicable(err) {
						continue
					}
					return zero, err
				}
				fact.version = refs[0].PurposeVersion
				if _, err = s.check(ctx, g, fact, ""); err != nil {
					if unavailable(err) {
						continue
					}
					return zero, err
				}
				if matches(in.Search, owner) {
					list = append(list, p.Choice{Kind: in.Purpose, ID: owner, SourceVersion: fact.version})
				}
				continue
			}
			if matches(in.Search, owner) {
				write, err := s.authorize(ctx, g, fact, "setup")
				if err != nil {
					return zero, err
				}
				list = append(list, p.Choice{Kind: in.Purpose, ID: owner, SourceVersion: fact.version, Authority: owner, Capabilities: createCap(write.Allowed)})
			}
		}
	case "account":
		// A personal grant may identify its account without reading configuration.
		var accounts []string
		for _, grant := range g.Grants() {
			if grant.Action == "contribution.read" && ids(grant.StatutoryTargetID) {
				accounts = append(accounts, grant.StatutoryTargetID)
			}
		}
		slices.Sort(accounts)
		for _, key := range slices.Compact(accounts) {
			if in.Account != "" && in.Account != key {
				continue
			}
			account, err := s.record(ctx, "account", key, "")
			if unavailable(err) {
				continue
			}
			if err != nil {
				return zero, err
			}
			if !covers(account.Period, span) {
				continue
			}
			probe := in
			probe.Account = key
			probe.Search = ""
			probe.Purpose = "person"
			people, err := s.personChoices(ctx, g, probe, span)
			if unavailable(err) {
				continue
			}
			if err != nil {
				return zero, err
			}
			if len(people) == 0 {
				continue
			}
			choice := p.Choice{ID: key, Kind: in.Purpose, Account: key, Revision: account.Revision, SourceVersion: account.Revision, Authority: account.Authority}
			// Never search private setup labels before authorizing that projection.
			if err := s.checkSource(ctx, g, account, ""); err == nil {
				choice.Label, choice.Code = account.Account.Name, account.Account.Code
			} else if !unavailable(err) {
				return zero, err
			}
			if matches(in.Search, key, choice.Label, choice.Code) {
				for _, person := range people {
					accountPeople[key] = append(accountPeople[key], person.Person)
				}
				list = append(list, choice)
			}
		}
	case "person", "assignment":
		list, e = s.personChoices(ctx, g, in, span)
		if e != nil {
			return zero, e
		}
	case "enrollment":
		if !ids(in.Account, in.Person) {
			return zero, invalid()
		}
		rows, e := s.visible(ctx, g, "enrollment", in)
		if e != nil {
			return zero, e
		}
		month, err := monthPeriod(in.BusinessAt[:7])
		if err != nil {
			if e = accessFailure(g.ValidateUse()); e != nil {
				return zero, e
			}
			return page(list, in.Page), nil
		}
		for _, r := range rows {
			if !covers(r.Period, month) {
				continue
			}
			// The source itself requires its original scope. The evidence being
			// prepared uses only this contribution month, not later months.
			selected := r
			selected.Period = month
			if err := s.validateParent(ctx, g, &selected); err != nil {
				if e := capabilityError(err); e != nil {
					return zero, e
				}
				continue
			}
			write, err := s.authorize(ctx, g, r.scope(), "enroll")
			if err != nil {
				return zero, err
			}
			allowed := write.Allowed && r.Enrollment.Kind != "injury" && r.Enrollment.Eligibility == "enrolled" && r.Action != "delete"
			list = append(list, p.Choice{ID: r.ID, Kind: in.Purpose, Authority: r.Authority, Capabilities: createCap(allowed), Label: r.Enrollment.Kind, Person: r.person, Account: r.account, Assignment: r.Enrollment.Assignment, Revision: r.Revision, SourceVersion: r.Enrollment.AssignmentSource})
		}
	default:
		return zero, invalid()
	}
	// A person can expire while another job or account is being
	// checked. Resolve all witnesses before retaining any of their rows.
	if len(list) > 0 && in.Purpose != "principal" && in.Purpose != "employer" {
		identities, ok := s.People.(*checkedIdentities)
		if !ok {
			return zero, verificationFailure{}
		}
		witnesses := func(v p.Choice) []string {
			if in.Purpose == "account" {
				return accountPeople[v.Account]
			}
			return []string{v.Person}
		}
		for _, v := range list {
			for _, person := range witnesses(v) {
				if identities.expired[person] {
					continue
				}
				if err := s.retained(ctx, person, identities.versions[person]); err != nil && !unavailable(err) {
					return zero, err
				}
			}
		}
		list = slices.DeleteFunc(list, func(v p.Choice) bool {
			return !slices.ContainsFunc(witnesses(v), func(id string) bool { return !identities.expired[id] })
		})
	}
	if e = accessFailure(g.ValidateUse()); e != nil {
		return zero, e
	}
	return page(list, in.Page), nil
}

func (s *Store) personChoices(ctx context.Context, g access.Guard, in p.Browse, span f.Period) ([]p.Choice, error) {
	candidates, ok := s.Posts.(st.StatutoryCandidates)
	if !ok || s.People == nil {
		return nil, verificationFailure{}
	}
	if !ids(in.Account) {
		return nil, invalid()
	}
	if !slices.ContainsFunc(g.Grants(), func(grant access.Grant) bool {
		return grant.Action == "contribution.read" && grant.StatutoryTargetID == in.Account &&
			((grant.ScopeKind == "contribution_account_all" && grant.StatutoryPersonID == "") ||
				(grant.ScopeKind == "contribution_account" && ids(grant.StatutoryPersonID) && (in.Person == "" || grant.StatutoryPersonID == in.Person)))
	}) {
		return nil, missing()
	}
	account, e := s.record(ctx, "account", in.Account, "")
	if e != nil {
		return nil, e
	}
	if !covers(account.Period, span) {
		return nil, missing()
	}
	var people []string
	for _, grant := range g.Grants() {
		if grant.Action != "contribution.read" || grant.StatutoryTargetID != account.ID {
			continue
		}
		if grant.ScopeKind == "contribution_account" && ids(grant.StatutoryPersonID) {
			people = append(people, grant.StatutoryPersonID)
		} else if grant.ScopeKind == "contribution_account_all" && grant.StatutoryPersonID == "" {
			people, e = candidates.StatutoryCandidates(ctx, account.Account.Employer, span)
			if e != nil {
				return nil, dependencyFailure(e)
			}
			break
		}
	}
	slices.Sort(people)
	var list []p.Choice
	for _, person := range slices.Compact(people) {
		if !ids(person) {
			return nil, verificationFailure{}
		}
		if in.Person != "" && in.Person != person {
			continue
		}
		fact := scope{account.ID, person, account.ID, account.Revision, account.Revision, span}
		if _, err := s.check(ctx, g, fact, ""); err != nil {
			if unavailable(err) {
				continue
			}
			return nil, err
		}
		posts, err := s.Posts.StatutoryPeriods(ctx, person, span)
		if err != nil {
			return nil, dependencyFailure(err)
		}
		for _, post := range posts {
			if post.Person != person || !ids(post.Assignment, post.Employment, post.Employer, post.Source) {
				return nil, verificationFailure{}
			}
		}
		if len(posts) == 0 {
			continue
		}
		version, _, err := s.checkedEmployments(ctx, g, account.Authority, account.Account.Employer, person, posts[0].Assignment, span, posts)
		if err != nil {
			if !inapplicable(err) {
				return nil, err
			}
			continue
		}
		who, err := s.People.StatutoryPerson(ctx, person)
		if err != nil {
			if err = personFailure(err); !unavailable(err) {
				return nil, err
			}
			continue
		}
		if who.ID != person || who.SourceVersion != version {
			return nil, verificationFailure{}
		}
		for _, post := range posts {
			if in.Assignment != "" && in.Assignment != post.Assignment {
				continue
			}
			fact.id, fact.revision, fact.version = post.Assignment, post.Source, post.Source
			if _, err = s.check(ctx, g, fact, ""); err != nil {
				if unavailable(err) {
					continue
				}
				return nil, err
			}
			label := who.Name
			if in.Purpose == "assignment" {
				label += " · 任职记录 " + strconv.Itoa(post.RecordNumber)
			}
			if !matches(in.Search, who.ID, label, who.Number, post.Assignment) {
				continue
			}
			write, err := s.authorize(ctx, g, fact, "enroll")
			if err != nil {
				return nil, err
			}
			v := p.Choice{ID: person, Kind: in.Purpose, Authority: account.Authority, Capabilities: createCap(write.Allowed), Label: label, Code: who.Number, Person: person, Account: account.ID, SourceVersion: who.SourceVersion}
			if in.Purpose == "assignment" {
				v.ID, v.Assignment, v.SourceVersion = post.Assignment, post.Assignment, post.Source
				allowed, err := s.canDetermine(ctx, g, v, in.BusinessAt[:7])
				if err != nil {
					return nil, err
				}
				v.Capabilities["determine"] = p.Capability{Allowed: allowed}
				if write.Allowed && !supportsDeclaredYear(post, 2024) {
					canCreate, err := s.canEnrollTransfer(ctx, g, account, post, fact)
					if err != nil {
						return nil, err
					}
					v.Capabilities["create"] = p.Capability{Allowed: canCreate}
				}
			}
			list = append(list, v)
			if in.Purpose == "person" {
				break
			}
		}
	}
	return list, nil
}

// A selector is dated to one day. A transfer declaration needs the
// entire month, with the same authorized publication as the selector.
func (s *Store) canEnrollTransfer(ctx context.Context, g access.Guard, account record, post st.StatutoryPeriod, fact scope) (bool, error) {
	period, err := monthPeriod(fact.period.From[:7])
	if err != nil || !covers(account.Period, period) || post.RecordNumber != 0 || post.TermFrom != period.From {
		return false, nil
	}
	fact.period = period
	if _, err := s.check(ctx, g, fact, "enroll"); err != nil {
		return false, capabilityError(err)
	}
	_, uses, err := s.employments(ctx, g, account.Authority, account.Account.Employer, post.Person, post.Assignment, period)
	if err != nil {
		return false, capabilityError(err)
	}
	for _, u := range uses {
		if u.post.Assignment == post.Assignment {
			if u.post.Source != post.Source || u.post.Employment != post.Employment {
				return false, verificationFailure{}
			}
			return s.supportsDeclaration(ctx, u.post, period, 2025)
		}
	}
	return false, verificationFailure{}
}

func daySpan(day time.Time) f.Period {
	p := f.Period{From: day.Format(time.DateOnly)}
	if p.From != "9999-12-31" {
		p.Until = day.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	return p
}

func createCap(allowed bool) map[string]p.Capability {
	return map[string]p.Capability{"create": {Allowed: allowed}}
}

func (s *Store) canDetermine(ctx context.Context, g access.Guard, v p.Choice, month string) (bool, error) {
	period, e := monthPeriod(month)
	if e != nil || month < "2025-07" || month > "2025-08" {
		return false, nil
	}
	eligible := func() ([]record, error) {
		regs, e := s.applicable(ctx, v.Authority, v.Person, period)
		if e != nil {
			return nil, e
		}
		selected := false
		for _, r := range regs {
			if r.Enrollment.Assignment != v.Assignment || r.Enrollment.AssignmentSource != v.SourceVersion {
				return nil, nil
			}
			selected = selected || r.account == v.Account
			if _, err := s.check(ctx, g, r.scope(), "determine"); err != nil {
				return nil, err
			}
		}
		if !selected {
			return nil, nil
		}
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return nil, e
		}
		var existing bool
		e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM contribution.obligation WHERE instance_id=$1 AND person_id=$2 AND month=$3)", s.Instance, v.Person, period.From).Scan(&existing)
		if e != nil || existing {
			return nil, e
		}
		return regs, nil
	}
	// Avoid taking a policy lock for unrelated or unauthorized choices.
	regs, e := eligible()
	if e != nil || len(regs) == 0 {
		return false, capabilityError(e)
	}
	if e = s.sourceLock(ctx, v.Authority, false); e != nil {
		return false, dependencyFailure(e)
	}
	// During the wait another writer could replace an enrollment, even
	// changing the account. Recheck all scopes and the original selection.
	locked, e := eligible()
	if e != nil || len(locked) == 0 {
		return false, capabilityError(e)
	}
	for i, r := range locked {
		if r.Revision != regs[i].Revision || r.ID != regs[i].ID || r.account != regs[i].account {
			return false, nil
		}
	}
	_, e = s.calculateRegistered(ctx, g, p.Obligation{Month: month, Region: "SH", Authority: v.Authority, Person: v.Person, Assignment: v.Assignment}, nil, nil, period, locked)
	return e == nil, capabilityError(e)
}
func capabilityError(e error) error {
	if inapplicable(e) {
		return nil
	}
	return e
}
