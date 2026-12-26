package postgres

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ st.StatutorySources = (*Store)(nil)

// This census must not silently omit an assignment hidden from the HR browser.
// The consumer checks the purpose and access of the complete set before use.
func (s *Store) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	b, _ := ctx.Value(populationKey{}).(*payPopulation)
	tx, _ := dbtx.From(ctx)
	if b != nil && b.store == s && tx != nil && b.span == period && b.owns(tx) {
		if rows, ok := b.payroll[person]; ok {
			return slices.Clone(rows), nil
		}
	}
	if b != nil && (b.store != s || b.parent != tx || b.span != period || !b.individual || b.person != "" && b.person != person) {
		b = nil
	}
	// Publish only a complete census. A missing head or a gap on
	// the last assignment must not leave the first assignment reusable.
	var staged *payPopulation
	if b != nil {
		for _, id := range b.owned[person] {
			delete(b.placement, id)
			delete(b.segments, id)
			delete(b.identities, id)
		}
		delete(b.owned, person)
		staged = s.payBasis(ctx, period, b.today)
	}
	rows, err := s.statutoryPopulation(ctx, []string{person}, period, staged)
	if err != nil {
		return nil, err
	}
	if b != nil && rows[0].Err == nil {
		ids := make([]string, 0, len(staged.identities))
		for id := range staged.identities {
			ids = append(ids, id)
		}
		b.owned[person] = ids
		maps.Copy(b.identities, staged.identities)
		maps.Copy(b.segments, staged.segments)
		maps.Copy(b.placement, staged.placement)
	}
	return rows[0].Periods, rows[0].Err
}

type populationKey struct{}
type payPopulation struct {
	payroll    map[string][]st.StatutoryPeriod
	store      *Store
	parent     pgx.Tx
	today      string
	identities map[string]payIdentity
	placement  map[string]currentPlacement
	segments   map[string][]payPlacement
	jobs       map[[2]string]d.Timeline
	span       f.Period
	owned      map[string][]string
	individual bool
	person     string
}
type payPlacement struct {
	f.Period
	source, department, job, location string
	grade                             []byte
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

func (s *Store) payBasis(ctx context.Context, period f.Period, today string) *payPopulation {
	tx, _ := dbtx.From(ctx)
	return &payPopulation{store: s, parent: tx, today: today, span: period, identities: map[string]payIdentity{}, placement: map[string]currentPlacement{}, segments: map[string][]payPlacement{}, jobs: map[[2]string]d.Timeline{}}
}

// Each call still locks and queries one person's complete census. Only
// this request's subsequent PayAssignment calls may reuse the evidence.
func (s *Store) IndividualPayReads(ctx context.Context, period f.Period, today, person string) context.Context {
	b := s.payBasis(ctx, period, today)
	b.individual = true
	b.owned = make(map[string][]string)
	b.person = person
	return context.WithValue(ctx, populationKey{}, b)
}

func (s *Store) PayPopulation(ctx context.Context, people []string, period f.Period, today string) (context.Context, []st.StatutoryEntry, error) {
	b := s.payBasis(ctx, period, today)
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
	// One transport batch, separate statements. The advisory lock must
	// finish before PostgreSQL takes the assignment statement snapshot.
	// Keep the independent census: missing founding actions are errors.
	byPerson := map[string][]string{}
	type entry struct {
		identity  payIdentity
		periods   []st.StatutoryPeriod
		duplicate bool
	}
	entries := map[string]*entry{}
	var batch pgx.Batch
	batch.Queue(`SELECT pg_advisory_xact_lock_shared(k) FROM unnest($1::bigint[]) WITH ORDINALITY AS locks(k,pos) ORDER BY pos`, keys)
	const selected = `t.person_id=ANY($2::uuid[]) AND t.period && daterange($3::date,nullif($4,'')::date,'[)')`
	args := []any{s.Instance, people, period.From, period.Until}
	batch.Queue(`SELECT t.person_id::text,t.id::text FROM staffing.assignment t WHERE t.instance_id=$1 AND `+selected+` ORDER BY t.person_id,t.id`, args...).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var person, id string
			if err := rows.Scan(&person, &id); err != nil {
				return err
			}
			byPerson[person] = append(byPerson[person], id)
		}
		return rows.Err()
	})
	batch.Queue(payIdentitySQL+`AND `+selected+` ORDER BY t.person_id,t.id FOR SHARE OF h`, args...).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			v, e := scanPayIdentity(rows)
			if e != nil {
				return e
			}
			entries[v.Assignment] = &entry{identity: v, duplicate: entries[v.Assignment] != nil}
		}
		return rows.Err()
	})
	// Placement IDs are locked roster facts. Do not load the job itself,
	// or grant access to it, until the individual employment check.
	today := ""
	if basis != nil {
		today = basis.today
	}
	batch.Queue(`SELECT seg.assignment_id::text,seg.version::text,lower(seg.period)::text,coalesce(upper(seg.period)::text,''),
 coalesce(seg.location_id::text,''),seg.department_id::text,seg.job_id::text,
 CASE WHEN $5::text<>'' THEN seg.published_grade END, coalesce(seg.period @> nullif($5,'')::date,false)
 FROM staffing.assignment t JOIN staffing.assignment_head h ON (t.instance_id,t.id)=(h.instance_id,h.assignment_id)
 JOIN staffing.assignment_placement_details seg ON (seg.instance_id,seg.assignment_id,seg.version)=(h.instance_id,h.assignment_id,h.version)
 WHERE t.instance_id=$1 AND `+selected+`
 AND (seg.period && daterange($3::date,nullif($4,'')::date,'[)') OR seg.period @> nullif($5,'')::date)
 ORDER BY seg.assignment_id,lower(seg.period)`, append(args, today)...).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var id string
			var v payPlacement
			var current bool
			if err := rows.Scan(&id, &v.source, &v.From, &v.Until, &v.location, &v.department, &v.job, &v.grade, &current); err != nil {
				return err
			}
			head := entries[id]
			if head == nil || head.identity.SourceVersion != v.source {
				continue
			}
			if basis != nil {
				if current {
					var grade struct{ ID string }
					if len(v.grade) > 0 {
						if err := json.Unmarshal(v.grade, &grade); err != nil {
							return err
						}
					}
					if _, found := basis.placement[id]; found {
						return assignmentConflict()
					}
					basis.placement[id] = currentPlacement{v.department, grade.ID}
				}
				basis.segments[id] = append(basis.segments[id], v)
			}
			if !v.Overlaps(period) {
				continue
			}
			part := st.StatutoryPeriod{Assignment: id, Source: v.source, Location: v.location, Period: v.Period}
			part.From = max(v.From, period.From)
			if period.Until != "" && (v.Until == "" || v.Until > period.Until) {
				part.Until = period.Until
			}
			head.periods = append(head.periods, part)
		}
		return rows.Err()
	})
	if err = tx.SendBatch(ctx, &batch).Close(); err != nil {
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

var _ st.StatutoryTransfers = (*Store)(nil)

// TransferredEmployment requires the actual rehire link. Never infer a
// transfer just from a new post, or from two jobs sharing a boundary.
// The caller's StatutoryPeriods retains the same person lock even for an
// empty current month. Resolve the new job at the supplied publication.
func (s *Store) TransferredEmployment(ctx context.Context, v st.StatutoryPeriod, start string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	for _, id := range []string{s.Instance, v.Person, v.Assignment, v.Employment, v.Employer, v.Source} {
		if !f.ValidID(id) {
			return false, nil
		}
	}
	if !f.ValidDate(start) || v.RecordNumber != 0 {
		return false, nil
	}
	// Resolve the published entry first. A known first hire is different
	// from a rehire whose recorded predecessor cannot be established.
	var kind, action, revision string
	var linked, begins bool
	err = tx.QueryRow(ctx, `SELECT a.kind,coalesce(r.entry_rehire_of_action::text,''),coalesce(r.entry_rehire_of_revision::text,''),
 coalesce(r.entry_rehire_of_is_object,false),lower(t.period)=$7::date AND lower(e.period)=$7::date AND r.business_date=$7::date
 FROM staffing.assignment t
 JOIN staffing.employment e ON (e.instance_id,e.id,e.person_id)=(t.instance_id,t.employment_id,t.person_id)
 JOIN staffing.assignment_member m ON (m.instance_id,m.assignment_id,m.version)=(t.instance_id,t.id,$3)
 JOIN staffing.employment_action a ON (a.instance_id,a.id,a.assignment_id,a.employment_id)=(m.instance_id,m.action_id,t.id,e.id)
 JOIN staffing.employment_revision_details r ON (r.instance_id,r.action_id,r.revision)=(m.instance_id,m.action_id,m.revision)
 WHERE t.instance_id=$1 AND t.id=$2 AND t.person_id=$4 AND e.id=$5 AND e.employer_id=$6 AND t.record_number=0
 AND a.kind IN ('Hire','Rehire')`, s.Instance, v.Assignment, v.Source, v.Person, v.Employment, v.Employer, start).Scan(&kind, &action, &revision, &linked, &begins)
	if err != nil || kind != "Rehire" || !begins {
		return false, err
	}
	if !linked || !f.ValidID(action) || !f.ValidID(revision) {
		return false, pgx.ErrNoRows
	}
	// Replaying an earlier department change can publish a different
	// Leave revision. Require the referenced publication and current
	// member to establish the same exit, without equating their IDs.
	var ok bool
	err = tx.QueryRow(ctx, `SELECT old.employer_id<>$5 AND x.first_inactive=$6::date
 FROM staffing.employment_action a
 JOIN staffing.employment old ON (old.instance_id,old.id)=(a.instance_id,a.employment_id)
 JOIN staffing.employment_exit x ON (x.instance_id,x.action_id,x.employment_id)=(a.instance_id,a.id,old.id)
 JOIN staffing.assignment_exit stop ON (stop.instance_id,stop.assignment_id,stop.action_id,stop.first_inactive)=(a.instance_id,a.assignment_id,a.id,x.first_inactive)
 JOIN staffing.employment_revision_publication pub ON (pub.instance_id,pub.assignment_id,pub.action_id,pub.revision)=(a.instance_id,a.assignment_id,a.id,$3)
 JOIN staffing.assignment_member original ON (original.instance_id,original.assignment_id,original.version,original.action_id,original.revision)
    =(pub.instance_id,pub.assignment_id,pub.version,pub.action_id,pub.revision)
 JOIN staffing.assignment_head h ON (h.instance_id,h.assignment_id)=(a.instance_id,a.assignment_id)
 JOIN staffing.assignment_member active ON (active.instance_id,active.assignment_id,active.version,active.action_id)
    =(h.instance_id,h.assignment_id,h.version,a.id)
 JOIN staffing.action_exit_evidence saved ON (saved.instance_id,saved.action_id,saved.revision,saved.fact_first_inactive)=(a.instance_id,a.id,pub.revision,x.first_inactive)
 JOIN staffing.action_exit_evidence current_exit ON (current_exit.instance_id,current_exit.action_id,current_exit.revision,current_exit.fact_first_inactive)
    =(a.instance_id,a.id,active.revision,x.first_inactive)
 WHERE a.instance_id=$1 AND a.id=$2 AND a.kind='Leave' AND old.person_id=$4
 AND lower(old.period)<x.first_inactive AND saved.is_object AND current_exit.is_object`, s.Instance, action, revision, v.Person, v.Employer, start).Scan(&ok)
	return ok, err
}

// The same hire namespace and head locks cover all item savepoints.
// Publish only after a complete census. No use outside the parent tx.
func (s *Store) PayrollPopulation(ctx context.Context, people []string, period f.Period, today string) (context.Context, []st.StatutoryEntry, error) {
	inner, entries, err := s.PayPopulation(ctx, people, period, today)
	if err != nil {
		return ctx, nil, err
	}
	facts := make(map[string][]st.StatutoryPeriod, len(people))
	for i, v := range entries {
		if v.Err != nil {
			return ctx, entries, nil
		}
		facts[people[i]] = slices.Clone(v.Periods)
	}
	inner.Value(populationKey{}).(*payPopulation).payroll = facts
	return inner, entries, nil
}

func (s *Store) StatutoryBatch(ctx context.Context, people []string, window f.Period) ([]st.StatutoryEntry, error) {
	return s.statutoryPopulation(ctx, people, window, nil)
}
