package postgres

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Membership, not the presence of an award or the operator's search, is
// the starting population. Include the other jobs of each selected person.
// Configuration is protected by the same transaction as allocationWindows.
// Take the newest revision for each effective day before intersecting
// the month, exactly as in membership_period. Its inner join would also
// remove a missing original before we can detect it. Fetch originals and
// shares once per set of revisions. Even a planner which elects to scan
// a small table sequentially must not rescan it for each assignment.
const groupTerms = `WITH roster_current AS (
 SELECT DISTINCT ON(assignment_id,effective_date)
 instance_id,assignment_id,person_id,revision,assignment_source,effective_date
 FROM payroll.membership_revision WHERE instance_id=$1 AND purpose='REGULAR'
 ORDER BY assignment_id,effective_date,ordinal DESC
), dated AS (
 SELECT *,daterange(effective_date,lead(effective_date) OVER(PARTITION BY assignment_id ORDER BY effective_date),'[)') AS period
 FROM roster_current
), effective AS MATERIALIZED (
 SELECT * FROM dated WHERE period && daterange($2::date,$3::date,'[)')
), originals AS MATERIALIZED (
 SELECT revision,assignment_id,assignment_source,"from",shares_count FROM payroll.membership_original
 WHERE instance_id=$1 AND revision=ANY(ARRAY(SELECT revision FROM effective))
), shares AS MATERIALIZED (
 SELECT revision,position1,member_count,group_id,employer_id,percent,count(*) OVER(PARTITION BY revision) AS present
 FROM payroll.membership_share WHERE instance_id=$1 AND revision=ANY(ARRAY(SELECT revision FROM effective))
), portions AS (
 SELECT m.person_id,m.assignment_id,m.revision,m.assignment_source,m.period * daterange($2::date,$3::date,'[)') AS active,
 a.position1,a.member_count,a.group_id,a.employer_id,a.percent,
 (o.assignment_id=m.assignment_id AND o.assignment_source=m.assignment_source AND o."from"=m.effective_date
 AND o.shares_count=a.present AND o.shares_count=a.member_count
 AND a.group_id IS NOT NULL AND a.employer_id IS NOT NULL AND a.percent IS NOT NULL) IS TRUE AS complete
 -- Both lookups are limited to the exact set of selected revisions.
 -- Full joins expose a broken link and avoid a per-key nested scan
 -- even if the number of effective rows is badly underestimated.
 FROM effective m
 FULL JOIN originals o ON o.revision=m.revision
 FULL JOIN shares a ON a.revision=m.revision)
`

const groupPopulationQuery = groupTerms + `, allocations AS (
 SELECT *,bool_or(group_id=$4 AND employer_id=$5) OVER(PARTITION BY person_id) AS selected FROM portions)
 SELECT person_id::text,assignment_id::text,revision::text,assignment_source::text,lower(active)::text,upper(active)::text,
 coalesce(position1,0),coalesce(member_count,0),coalesce(group_id::text,''),coalesce(employer_id::text,''),coalesce(percent::text,''),complete
 FROM allocations WHERE selected OR NOT complete
 ORDER BY person_id,assignment_id,lower(active),position1`

type groupPopulation struct {
	terms     map[string]st.PayAssignment
	calendars map[string]p.MemberCalendar
	groups    map[choiceGroupKey][]groupWindow
	members   []p.RosterPerson
	ctx       context.Context
}

func (s *Store) runPopulation(ctx context.Context, u *unit, q p.GroupRunScope, month string) (groupPopulation, error) {
	span := monthPeriod(month)
	rows, err := u.tx.Query(ctx, groupPopulationQuery, s.Instance, span.From, span.Until, q.Group, q.Payer)
	if err != nil {
		return groupPopulation{}, err
	}
	defer rows.Close()
	type allocation struct {
		person  string
		windows []membershipWindow
	}
	byJob := map[string]*allocation{}
	candidates := map[string]bool{}
	// No per-person lookup of membership originals. This projection contains
	// just the exact fields consumed by allocationWindows during a census.
	expected := 0
	for rows.Next() {
		var person, id string
		var w membershipWindow
		var pos, count int
		var complete bool
		var a p.AssignedShare
		if err = rows.Scan(&person, &id, &w.m.Revision, &w.m.Source, &w.span.From, &w.span.Until, &pos, &count, &a.Group, &a.Employer, &a.Percent, &complete); err != nil {
			return groupPopulation{}, err
		}
		if !complete {
			return groupPopulation{}, missing()
		}
		if byJob[id] == nil {
			byJob[id] = &allocation{person: person}
		}
		job := byJob[id]
		if job.person != person || !f.ValidID(w.m.Revision) || pos < 1 || pos > count {
			return groupPopulation{}, missing()
		}
		if pos == 1 {
			if expected != 0 {
				return groupPopulation{}, missing()
			}
			w.m.Assignment = id
			job.windows = append(job.windows, w)
			expected = count
		}
		if len(job.windows) == 0 || expected != count-pos+1 {
			return groupPopulation{}, missing()
		}
		last := &job.windows[len(job.windows)-1]
		if last.m.Revision != w.m.Revision || last.span != w.span || len(last.m.Shares) != pos-1 {
			return groupPopulation{}, missing()
		}
		last.m.Shares = append(last.m.Shares, a)
		expected--
		candidates[person] = true
	}
	if expected != 0 {
		return groupPopulation{}, missing()
	}
	if err = rows.Err(); err != nil {
		return groupPopulation{}, err
	}
	ids := slices.Sorted(maps.Keys(candidates))
	out := groupPopulation{ctx: ctx}
	if len(ids) == 0 {
		return out, nil
	}
	source, ok := s.BalancePosts.(st.PayrollCensus)
	if !ok {
		return out, missing()
	}
	ctx, all, err := source.PayrollPopulation(ctx, ids, span, u.today)
	if err != nil {
		return out, rightsFailure(err)
	}
	if len(all) != len(ids) {
		return out, missing()
	}
	out.ctx = ctx
	ctx = withDeskPeriods(ctx, u)
	cache := lockedDeskPeriods(ctx, u)
	// The calendar check depends on the group and wage month, never on which
	// of the selected people happened to be visited first.
	calendars := map[string]p.MemberCalendar{}
	out.calendars, out.groups = calendars, cache.groups
	type purposeKey struct {
		payer, bu, location string
		period              f.Period
	}
	purposes := map[purposeKey][]p.PayerAdoption{}
	for i, entry := range all {
		if entry.Err != nil {
			return out, rightsFailure(entry.Err)
		}
		person := p.RosterPerson{Person: ids[i]}
		included := false
		for _, post := range entry.Periods {
			if post.Person != person.Person || !post.Valid() || post.Until == "" || post.From < span.From || post.Until > span.Until || !f.ValidID(post.Source) {
				return out, missing()
			}
			key := choiceGroupKey{post.Assignment, post.Period}
			var windows []membershipWindow
			if a := byJob[post.Assignment]; a != nil {
				if a.person != person.Person {
					return out, missing()
				}
				for _, w := range a.windows {
					if !post.Overlaps(w.span) {
						continue
					}
					w.span.From = max(w.span.From, post.From)
					w.span.Until = min(w.span.Until, post.Until)
					windows = append(windows, w)
					for _, share := range w.m.Shares {
						if share.Group == q.Group && share.Employer == q.Payer {
							included = true
						}
					}
				}
			}
			cache.memberships[key] = windows
			// Do not drop somebody just because their other assignment has a gap.
			// A gap carries no implied group authority.
			next := post.From
			addGap := func(until string) {
				if next >= until {
					return
				}
				person.Issue = "请补齐在岗期间的计薪归属"
				person.Segments = append(person.Segments, p.RosterSegment{Period: f.Period{From: next, Until: until}, Assignment: post.Assignment, Source: post.Source, Record: post.RecordNumber})
			}
			for _, w := range windows {
				addGap(w.span.From)
				next = w.span.Until
				cache.memberships[choiceGroupKey{post.Assignment, w.span}] = []membershipWindow{w}
				parts, e := s.allocationWindows(ctx, u, post.Assignment, w.span)
				if e != nil {
					if localCode(e) != "M10_CONFLICT" {
						return out, e
					}
					person.Issue = "请核实本期计薪归属及分摊比例"
					person.Segments = append(person.Segments, p.RosterSegment{Period: w.span, Assignment: post.Assignment, Source: post.Source, Record: post.RecordNumber, Membership: w.m.Revision})
					continue
				}
				for _, piece := range parts {
					b := piece.basis
					group := b.Group
					if _, seen := calendars[group.ID]; !seen {
						verified, e := s.membersWithCalendars(ctx, u, q.Period, []memberWindow{piece})
						if e != nil && localCode(e) != "M10_CONFLICT" {
							return out, e
						}
						calendars[group.ID] = p.MemberCalendar{}
						if e == nil {
							calendars[group.ID] = verified[0].basis.Calendar
						}
					}
					cal := calendars[group.ID]
					if cal.Revision == "" && person.Issue == "" {
						person.Issue = "请核实并发布本期成员日历"
					}
					segment := p.RosterSegment{Period: piece.span, Assignment: post.Assignment, Source: post.Source, Record: post.RecordNumber,
						Membership: b.Membership, Payer: group.Employer, Group: group.ID, GroupName: group.Name, GroupRevision: group.Revision, Definition: group.Definition, DefinitionRevision: group.DefinitionRevision, Percent: b.Percent, PayerName: group.EmployerName, PayDate: cal.PayDate, Days: cal.Denominator, Calendar: cal.Revision}
					// Resolve the legal role over the actual job's BU, location and dates.
					// Equal keys share only facts protected by this transaction.
					k := purposeKey{group.Employer, post.BU, post.Location, piece.span}
					if _, seen := purposes[k]; !seen {
						refs, e := s.PayrollPurpose(ctx, u.guard, k.payer, org.PurposeCheck{Role: "payroll", Period: k.period, BU: k.bu, Location: k.location})
						if org.IsStatutoryPurposeInapplicable(e) {
							purposes[k] = nil
						} else if e != nil {
							return out, e
						} else {
							uses := payerAdoptions(refs)
							if !completePayerWindow(k.period, uses) {
								return out, unverifiedPayer()
							}
							purposes[k] = uses
						}
					}
					if len(purposes[k]) == 0 {
						person.Issue = "请核实任职期间的薪资责任主体和适用范围"
						person.Segments = append(person.Segments, segment)
					}
					for _, use := range purposes[k] {
						part := segment
						part.Period = use.Period
						part.PayerName = use.EntityName
						part.EntityVersion, part.EntityRevision, part.PurposeVersion, part.Declaration = use.EntityVersion, use.EntityRevision, use.PurposeVersion, use.Declaration
						part.Bindings = slices.Clone(use.Bindings)
						person.Segments = append(person.Segments, part)
					}
				}
			}
			addGap(post.Until)
		}
		if included {
			slices.SortFunc(person.Segments, func(a, b p.RosterSegment) int {
				return cmp.Or(cmp.Compare(a.Assignment, b.Assignment), cmp.Compare(a.From, b.From), cmp.Compare(a.Until, b.Until), cmp.Compare(a.Group, b.Group), cmp.Compare(a.Membership, b.Membership))
			})
			payDate := ""
			for j, part := range person.Segments {
				person.Segments[j].LastDay = rosterLastDay(part.Until)
				if part.PayDate == "" {
					continue
				}
				if payDate != "" && part.PayDate != payDate && person.Issue == "" {
					person.Issue = "请核实各薪资组不一致的发薪日"
				}
				payDate = part.PayDate
			}
			out.members = append(out.members, person)
		}
	}
	return out, nil
}

func rosterLastDay(until string) string {
	end, _ := time.Parse(time.DateOnly, until)
	return end.AddDate(0, 0, -1).Format(time.DateOnly)
}
