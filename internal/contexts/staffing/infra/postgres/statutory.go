package postgres

import (
	"context"
	"slices"
	"time"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ st.StatutorySources = (*Store)(nil)

// This census must not silently omit an assignment hidden from the HR browser.
// The consumer checks the purpose and access of the complete set before use.
func (s *Store) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	rows, err := s.statutoryPopulation(ctx, []string{person}, period, nil)
	if err != nil {
		return nil, err
	}
	return rows[0].Periods, rows[0].Err
}

type populationKey struct{}
type payPopulation struct {
	store      *Store
	parent     pgx.Tx
	today      string
	identities map[string]payIdentity
	placement  map[string]currentPlacement
}
type currentPlacement struct{ department, grade string }

// An optional candidate may read the census only within its own parent
// transaction. A re-bound context from a later transaction is never enough.
func (b *payPopulation) owns(tx pgx.Tx) bool {
	if b.parent == tx {
		return true
	}
	child, ok := tx.(interface{ IsSavepointOf(pgx.Tx) bool })
	return ok && child.IsSavepointOf(b.parent)
}

func (s *Store) PayPopulation(ctx context.Context, people []string, period f.Period, today string) (context.Context, []st.StatutoryEntry, error) {
	b := &payPopulation{store: s, today: today, identities: map[string]payIdentity{}, placement: map[string]currentPlacement{}}
	entries, err := s.statutoryPopulation(ctx, people, period, b)
	if err != nil {
		return ctx, nil, err
	}
	return context.WithValue(ctx, populationKey{}, b), entries, nil
}

// Lock every person's assignment namespace before opening a new statement
// snapshot. An inner join by itself cannot prove the absence of a lost head.
func (s *Store) statutoryPopulation(ctx context.Context, people []string, period f.Period, basis *payPopulation) ([]st.StatutoryEntry, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if !f.ValidID(s.Instance) || !period.Valid() || period.Until == "" && period.From != "9999-12-31" {
		return nil, f.Fail(400, "STATUTORY_PERIOD", "人员或任职期间无效")
	}
	keys := make([]int64, len(people))
	for i, person := range people {
		if !f.ValidID(person) {
			return nil, f.Fail(400, "STATUTORY_PERIOD", "人员或任职期间无效")
		}
		keys[i] = lockKey("staffing.hire.person", s.Instance, person)
	}
	out := make([]st.StatutoryEntry, len(people))
	if len(people) == 0 {
		return out, nil
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(k) FROM unnest($1::bigint[]) WITH ORDINALITY AS locks(k,pos) ORDER BY pos`, keys); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT person_id::text,id::text FROM staffing.assignment
 WHERE instance_id=$1 AND person_id=ANY($2::uuid[]) AND period && daterange($3::date,nullif($4,'')::date,'[)') ORDER BY person_id,id`, s.Instance, people, period.From, period.Until)
	if err != nil {
		return nil, err
	}
	byPerson := map[string][]string{}
	ids, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
		var person, id string
		err := r.Scan(&person, &id)
		byPerson[person] = append(byPerson[person], id)
		return id, err
	})
	if err != nil || len(ids) == 0 {
		return out, err
	}
	rows, err = tx.Query(ctx, payIdentitySQL+`AND t.id=ANY($2::uuid[]) ORDER BY t.person_id,t.id FOR SHARE OF h`, s.Instance, ids)
	if err != nil {
		return nil, err
	}
	type entry struct {
		identity  payIdentity
		periods   []st.StatutoryPeriod
		duplicate bool
	}
	entries := map[string]*entry{}
	_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
		v, e := scanPayIdentity(row)
		entries[v.Assignment] = &entry{identity: v, duplicate: entries[v.Assignment] != nil}
		return struct{}{}, e
	})
	if err != nil {
		return nil, err
	}
	// Share the immutable current placement, never its authorization or
	// the job publication. Read a job only after the individual decision.
	if basis != nil {
		basis.parent = tx
		rows, err = tx.Query(ctx, `SELECT seg.assignment_id::text,seg.department_id::text,coalesce(seg.published_grade->>'id','')
 FROM staffing.assignment_placement_details seg JOIN staffing.assignment_head h USING(instance_id,assignment_id,version)
 WHERE seg.instance_id=$1 AND seg.assignment_id=ANY($2::uuid[]) AND seg.period @> $3::date`, s.Instance, ids, basis.today)
		if err != nil {
			return nil, err
		}
		_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
			var id string
			var p currentPlacement
			if e := row.Scan(&id, &p.department, &p.grade); e != nil {
				return struct{}{}, e
			}
			if _, found := basis.placement[id]; found {
				return struct{}{}, assignmentConflict()
			}
			basis.placement[id] = p
			return struct{}{}, nil
		})
		if err != nil {
			return nil, err
		}
	}
	rows, err = tx.Query(ctx, `SELECT seg.assignment_id::text,seg.version::text,lower(p)::text,coalesce(upper(p)::text,''),coalesce(seg.location_id::text,'')
 FROM staffing.assignment_placement_details seg JOIN staffing.assignment_head h USING(instance_id,assignment_id,version)
 CROSS JOIN LATERAL (SELECT seg.period * daterange($3::date,nullif($4,'')::date,'[)') p) clipped
 WHERE seg.instance_id=$1 AND seg.assignment_id=ANY($2::uuid[]) AND NOT isempty(p)
 ORDER BY seg.assignment_id,lower(p)`, s.Instance, ids, period.From, period.Until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var part st.StatutoryPeriod
		if err = rows.Scan(&part.Assignment, &part.Source, &part.From, &part.Until, &part.Location); err != nil {
			return nil, err
		}
		if head := entries[part.Assignment]; head != nil && part.Source == head.identity.SourceVersion {
			head.periods = append(head.periods, part)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for i, person := range people {
		for _, id := range byPerson[person] {
			head := entries[id]
			if head == nil || head.duplicate || head.identity.Person != person || head.identity.SourceVersion == "" {
				out[i].Err = assignmentConflict()
				break
			}
			a := head.identity
			if basis != nil {
				basis.identities[id] = a
			}
			if a.Cancelled || !a.Period.Overlaps(period) {
				continue
			}
			first, last := max(period.From, a.From), period.Until
			if a.Until != "" && (last == "" || a.Until < last) {
				last = a.Until
			}
			for _, v := range head.periods {
				if !v.Period.Overlaps(a.Period) {
					continue
				}
				v.From = max(v.From, a.From)
				if a.Until != "" && (v.Until == "" || a.Until < v.Until) {
					v.Until = a.Until
				}
				if v.From != first || !v.Period.Valid() || v.Until == "" && last != "" {
					out[i].Err = assignmentConflict()
					break
				}
				v.RecordNumber, v.BU = a.RecordNumber, a.BU
				v.Person, v.Employer, v.Employment = person, a.Employer, a.Employment
				v.TermFrom, v.TermUntil = a.From, a.Until
				first = v.Until
				out[i].Periods = append(out[i].Periods, v)
			}
			if first != last {
				out[i].Err = assignmentConflict()
			}
			if out[i].Err != nil {
				break
			}
		}
		if out[i].Err != nil {
			out[i].Periods = nil
		}
	}
	return out, nil
}

var _ st.StatutoryCandidates = (*Store)(nil)

func (s *Store) StatutoryCandidates(ctx context.Context, employer string, period f.Period) ([]string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	if !f.ValidID(s.Instance) || !f.ValidID(employer) || !period.Valid() || period.Until == "" && period.From != "9999-12-31" {
		return nil, f.Fail(400, "STATUTORY_PERIOD", "单位或任职期间无效")
	}
	rows, e := tx.Query(ctx, `SELECT DISTINCT e.person_id::text FROM staffing.employment e
 JOIN staffing.assignment a ON a.instance_id=e.instance_id AND a.employment_id=e.id AND a.person_id=e.person_id
 WHERE e.instance_id=$1 AND e.employer_id=$2 AND e.period && daterange($3::date,nullif($4,'')::date,'[)')
 AND a.period && daterange($3::date,nullif($4,'')::date,'[)') ORDER BY 1`, s.Instance, employer, period.From, period.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

var _ st.OriginalStatutorySources = (*Store)(nil)

// OriginalStatutoryPeriod uses only immutable membership and placement data.
// An exit on a later version must not shorten this adoption. A shared leave
// belongs to every assignment closed by the action, even after a revision.
func (s *Store) OriginalStatutoryPeriod(ctx context.Context, v st.StatutoryPeriod) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	for _, id := range []string{s.Instance, v.Person, v.Assignment, v.Employment, v.Employer, v.Source} {
		if !f.ValidID(id) {
			return false, nil
		}
	}
	if !v.Period.Valid() || v.Until == "" || v.BU != "" && !f.ValidID(v.BU) || v.Location != "" && !f.ValidID(v.Location) {
		return false, nil
	}
	var ok bool
	err = tx.QueryRow(ctx, `WITH members AS (
 SELECT a.id,a.kind,a.employment_id,a.assignment_id
 FROM staffing.assignment_member m
 JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
 WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.version=$3
 ), adopted AS (SELECT daterange($9::date,$10::date,'[)') AS span)
 SELECT EXISTS(
 SELECT FROM staffing.assignment_publication p
 JOIN staffing.assignment_placement_details d USING(instance_id,assignment_id,version)
 JOIN staffing.assignment t ON (t.instance_id,t.id)=(p.instance_id,p.assignment_id)
 JOIN staffing.employment e ON (e.instance_id,e.id)=(t.instance_id,t.employment_id)
 CROSS JOIN adopted
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.version=$3
 AND t.person_id=$4 AND e.person_id=$4 AND t.employment_id=$5 AND e.employer_id=$6
 AND t.bu_id IS NOT DISTINCT FROM nullif($7,'')::uuid
 AND d.location_id IS NOT DISTINCT FROM nullif($8,'')::uuid
 AND t.period @> adopted.span AND d.period @> adopted.span
 AND EXISTS (SELECT FROM members WHERE kind IN ('Hire','AdditionalAssignment','ParallelEmployment','Rehire')
 AND assignment_id=$2 AND employment_id=$5)
 AND NOT EXISTS(SELECT FROM members WHERE kind='CancelHire')
 AND NOT EXISTS(SELECT FROM members m LEFT JOIN staffing.assignment_exit x
 ON x.instance_id=$1 AND x.assignment_id=$2 AND x.action_id=m.id
 WHERE m.kind IN ('Leave','EndAssignment') AND (x.first_inactive IS NULL OR x.first_inactive<upper(adopted.span)))
 )`, s.Instance, v.Assignment, v.Source, v.Person, v.Employment, v.Employer, v.BU, v.Location, v.From, v.Until).Scan(&ok)
	if err != nil {
		return false, err
	}
	return ok, nil
}

var _ st.StatutoryVacancies = (*Store)(nil)

// StatutoryMonthVacant verifies an empty census independently. Check all
// assignments whose original terms intersect the month, including those
// never present in either adoption. A missing head is not an exit.
func (s *Store) StatutoryMonthVacant(ctx context.Context, person string, period f.Period, assignments []string) (bool, error) {
	return s.confirmVacancy(ctx, person, period, assignments, true)
}

func (s *Store) ConfirmInactiveAssignments(ctx context.Context, person string, period f.Period, assignments []string) (bool, error) {
	return s.confirmVacancy(ctx, person, period, assignments, false)
}

func (s *Store) confirmVacancy(ctx context.Context, person string, period f.Period, assignments []string, wholeMonth bool) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if !f.ValidID(s.Instance) || !f.ValidID(person) || !period.Valid() || period.Until == "" || len(assignments) == 0 {
		return false, nil
	}
	month, err := time.Parse("2006-01-02", period.From)
	if err != nil || month.Day() != 1 || month.AddDate(0, 1, 0).Format("2006-01-02") != period.Until {
		return false, nil
	}
	if err = lock(ctx, tx, true, "staffing.hire.person", s.Instance, person); err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text FROM staffing.assignment
 WHERE instance_id=$1 AND person_id=$2 AND
 (period && daterange($3::date,$4::date,'[)') OR (NOT $5::bool AND id=ANY($6::uuid[])))
 ORDER BY id`, s.Instance, person, period.From, period.Until, wholeMonth, assignments)
	if err != nil {
		return false, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range assignments {
		if _, ok := slices.BinarySearch(all, id); !ok {
			return false, nil
		}
	}
	if !wholeMonth {
		all = assignments
	}
	for _, id := range all {
		// A published version contains the original membership and its current
		// cancellation or exit, including a shared exit for multiple posts.
		a, e := scanHireAction(tx.QueryRow(ctx, assignmentIdentitySQL+" FOR SHARE OF h", s.Instance, id))
		if e != nil {
			return false, e
		}
		if a.Person != person || a.Assignment != id || !f.ValidID(a.SourceVersion) || !a.Period.Valid() {
			return false, assignmentConflict()
		}
		// The identity row establishes the lock, not completeness of the
		// current publication. Bind the exit, publishing action and placements
		// to that same head, including an exit shared by several posts.
		var cancelled bool
		var active *bool
		if err = tx.QueryRow(ctx, activePayDaySQL, s.Instance, id, a.SourceVersion, period.From, period.Until).Scan(&cancelled, &active); err != nil {
			return false, err
		}
		if cancelled != a.Cancelled || !cancelled && (active == nil || *active || a.Period.Overlaps(period)) {
			return false, nil
		}
		var matches bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
   SELECT FROM staffing.assignment_head h
   JOIN staffing.assignment t ON (t.instance_id,t.id)=(h.instance_id,h.assignment_id)
   LEFT JOIN staffing.assignment_exit x ON (x.instance_id,x.assignment_id)=(h.instance_id,h.assignment_id)
   WHERE h.instance_id=$1 AND h.assignment_id=$2 AND h.version=$3 AND t.person_id=$4
    AND t.employment_id=$5 AND ($6 OR (
    t.period * daterange(NULL,x.first_inactive,'[)')=daterange($7::date,nullif($8,'')::date,'[)')
    AND (SELECT range_agg(seg.period) FROM staffing.assignment_placement_details seg
     WHERE (seg.instance_id,seg.assignment_id,seg.version)=(h.instance_id,h.assignment_id,h.version))
     @> daterange($7::date,nullif($8,'')::date,'[)'))))`, s.Instance, id, a.SourceVersion, person, a.Employment, cancelled, a.From, a.Until).Scan(&matches)
		if err != nil {
			return false, err
		}
		if !matches {
			return false, nil
		}
	}
	return true, nil
}
