package postgres

import (
	"bytes"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"slices"
)

// Use immutable revisions for candidate selection. No amounts, access or
// successful status are cached here. Replacement of a source with a new
// revision, including a reversion to the same amount, must be observable.
type inputMarks map[string][]byte
type checkedInputs map[string]inputMarks

func hashGroupInputs(v any) []byte {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return h[:]
}

func (m inputMarks) changes(prev inputMarks) []string {
	var changed []string
	for k, v := range m {
		if !bytes.Equal(v, prev[k]) {
			changed = append(changed, k)
		}
	}
	slices.Sort(changed)
	return changed
}

func (s *Store) groupInputs(ctx context.Context, u *unit, period, month string, members []p.RosterPerson) (checkedInputs, error) {
	span := monthPeriod(month)
	pay, ok := s.Feed.(c.PayrollRevisions)
	if !ok {
		return nil, missing()
	}
	timeFeed, ok := s.Times.(work.PayrollRevisions)
	if !ok {
		return nil, missing()
	}
	benefits, ok := s.Benefits.(b.PayrollRevisions)
	if !ok {
		return nil, missing()
	}
	withholding, ok := s.Tax.(tax.PayrollRevisions)
	if !ok {
		return nil, missing()
	}
	social, ok := s.Contributions.(contrib.PayrollRevisions)
	if !ok {
		return nil, missing()
	}
	catalog, err := s.allowanceComponents(ctx, u, span)
	if err != nil {
		return nil, err
	}
	posts := map[string]string{}
	refs := map[string]map[string][]string{}
	var people []string
	byYear := map[string][]string{}
	dates := map[string]string{}
	payers := map[string]map[string][]string{}
	var owners, definitions, starts, ends []string
	out := checkedInputs{}
	for _, m := range members {
		people = append(people, m.Person)
		payDay := span.From
		if len(m.Segments) > 0 && len(m.Segments[0].PayDate) == 10 {
			payDay = m.Segments[0].PayDate
		}
		year := payDay[:4]
		dates[year] = payDay
		byYear[year] = append(byYear[year], m.Person)
		who := map[string][]string{"ELIGIBILITY": nil, "WAGES": nil, "TIME": nil, "BENEFIT": nil, "RULE": nil, "PROGRAM": nil, "INPUT": nil, "TAX": nil, "CONTRIBUTION": nil, "PRIOR": nil}
		refs[m.Person] = who
		out[m.Person] = inputMarks{"ROSTER": hashGroupInputs(m.Segments)}

		for _, line := range m.Segments {
			if len(line.PayDate) == 10 && line.Payer != "" {
				if payers[line.PayDate] == nil {
					payers[line.PayDate] = map[string][]string{}
				}
				owners := payers[line.PayDate]
				if !slices.Contains(owners[m.Person], line.Payer) {
					owners[m.Person] = append(owners[m.Person], line.Payer)
				}
			}
			// The plan can shorten an unallocated allowance without sending a
			// personal delivery. Reuse the same dated catalog and qualification
			// windows as the original trial. Paid allocations are checked against
			// that trial before any replacement is ordered.
			for id, item := range catalog.components {
				if len(item.available) == 0 || len(item.mappings) == 0 {
					continue
				}
				for _, w := range item.qualificationWindows(line.Period, nil) {
					who["ELIGIBILITY"] = append(who["ELIGIBILITY"], line.Assignment+"/"+id+"/"+w.From+"/"+w.Until+"/"+w.mapping.Revision)
				}
			}
			if prev := posts[line.Assignment]; prev != "" && prev != m.Person {
				return nil, missing()
			}
			posts[line.Assignment] = m.Person
			if line.Definition != "" {
				starts = append(starts, line.From)
				ends = append(ends, line.Until)
				owners = append(owners, m.Person)
				definitions = append(definitions, line.Definition)
			}
		}
	}
	assignments := slices.Sorted(maps.Keys(posts))
	for _, step := range []struct {
		family string
		visit  func() (map[string][]string, error)
		post   bool
	}{
		{"TIME", func() (map[string][]string, error) { return timeFeed.WorkingTimeRevisions(ctx, assignments, span) }, true},
		{"WAGES", func() (map[string][]string, error) { return pay.CompensationRevisions(ctx, assignments, span) }, true},
		{"BENEFIT", func() (map[string][]string, error) { return benefits.BenefitRevisions(ctx, people, span) }, false},
		{"TAX", func() (map[string][]string, error) {
			// M11 owns the whole ledger, including outstanding commitments. A
			// subsequent-month payment can fall in a different tax year.
			result := map[string][]string{}
			for _, year := range slices.Sorted(maps.Keys(byYear)) {
				rows, e := withholding.WithholdingRevisions(ctx, byYear[year], dates[year], span.From)
				if e != nil {
					return nil, e
				}
				maps.Copy(result, rows)
			}
			// Several pay dates can fall in one tax year. Check the actual
			// first-to-pay-day interval for each set, not a year-end superset.
			for _, date := range slices.Sorted(maps.Keys(payers)) {
				marks, e := withholding.WithholdingEmploymentRevisions(ctx, payers[date], date)
				if e != nil {
					return nil, e
				}
				for person, posts := range marks {
					result[person] = append(result[person], posts...)
				}
			}
			return result, nil
		}, false},
		{"CONTRIBUTION", func() (map[string][]string, error) { return social.ContributionRevisions(ctx, people, span) }, false},
	} {
		marks, err := step.visit()
		if err != nil {
			return nil, err
		}
		for key, items := range marks {
			who := key
			if step.post {
				who = posts[key]
			}
			r := refs[who]
			if r == nil {
				return nil, missing()
			}
			for _, revision := range items {
				r[step.family] = append(r[step.family], key+"/"+revision)
			}
		}
	}
	rows, e := u.tx.Query(ctx, `WITH scope(person_id,definition_id,from_day,until_day) AS (SELECT * FROM unnest($3::uuid[],$4::uuid[],$9::text[],$10::text[]))
 SELECT t.person_id::text,'PROGRAM',p.revision::text FROM scope t JOIN payroll.calculation_program c ON c.instance_id=$1 AND c.definition_id=t.definition_id
 JOIN payroll.calculation_program_period p ON p.instance_id=c.instance_id AND p.program_id=c.id
 WHERE p.period && daterange(t.from_day::date,t.until_day::date,'[)')
 UNION ALL SELECT assignment_id::text,'INPUT',revision::text FROM payroll.once_input_revision WHERE instance_id=$1 AND assignment_id=ANY($2::uuid[]) AND (period_id=$5 OR applies && daterange($7::date,$6::date,'[)'))
 UNION ALL SELECT person_id::text,'PRIOR',id::text FROM payroll.sealed_result WHERE instance_id=$1 AND period_id=$5 AND person_id=ANY($8::uuid[])
 UNION ALL SELECT source_id::text,'WAGES',id::text FROM payroll.adoption WHERE instance_id=$1 AND source_id=ANY($2::uuid[])
 UNION ALL SELECT source_id::text,'WAGES',delivery_id::text FROM payroll.inbox WHERE instance_id=$1 AND source_id=ANY($2::uuid[])
 UNION ALL SELECT ''::text,'RULE',revision::text FROM payroll.mapping
 WHERE instance_id=$1 AND effective_date<$6::date AND purpose<>'BASE_PAY'
 UNION ALL SELECT a.assignment_id::text,'RULE',m.revision::text FROM (
 SELECT DISTINCT i.source_id AS assignment_id,c.component
 FROM payroll.inbox i JOIN payroll.received_delivery r USING(instance_id,delivery_id)
 CROSS JOIN LATERAL (VALUES(r.original_component_id),(r.effective_component_id)) c(component)
 WHERE i.instance_id=$1 AND i.source_id=ANY($2::uuid[]) AND r.purpose='BASE_PAY' AND c.component IS NOT NULL
 ) a JOIN payroll.mapping m ON m.instance_id=$1 AND m.purpose='BASE_PAY' AND m.component_id=a.component AND m.effective_date<$6::date`,
		s.Instance, assignments, owners, definitions, period, span.Until, span.From, people, starts, ends)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var common []string
	for rows.Next() {
		var id, key, revision string
		if e = rows.Scan(&id, &key, &revision); e != nil {
			return nil, e
		}
		if id == "" {
			common = append(common, revision)
			continue
		}
		who := id
		if key == "INPUT" || key == "WAGES" || key == "RULE" {
			who = posts[id]
		}
		if refs[who] == nil {
			return nil, missing()
		}
		refs[who][key] = append(refs[who][key], id+"/"+revision)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for person, r := range refs {
		r["RULE"] = append(r["RULE"], common...)
		for k, ids := range r {
			slices.Sort(ids)
			out[person][k] = hashGroupInputs(slices.Compact(ids))
		}
	}
	return out, nil
}

func (s *Store) rememberGroupInputs(ctx context.Context, u *unit, period, month string, attempts []groupAttempt) error {
	people := make([]p.RosterPerson, len(attempts))
	for i, v := range attempts {
		people[i] = v.item.RosterPerson
	}
	marks, e := s.groupInputs(ctx, u, period, month, people)
	if e != nil {
		return e
	}
	var ids, persons, families []string
	var hashes [][]byte
	for _, v := range attempts {
		for k, h := range marks[v.item.Person] {
			ids = append(ids, v.id)
			persons = append(persons, v.item.Person)
			families = append(families, k)
			hashes = append(hashes, h)
		}
	}
	tag, e := u.tx.Exec(ctx, `INSERT INTO payroll.group_input_check(instance_id,attempt,person_id,family,stamp)
 SELECT $1,t.* FROM unnest($2::uuid[],$3::uuid[],$4::text[],$5::bytea[]) AS t`, s.Instance, ids, persons, families, hashes)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != int64(len(ids)) {
		return staleTask()
	}
	return nil
}

// A cancellation changes the status of a specific adopted trial without
// creating an upstream event. Check only this revision's active adoptions.
// A canceled, unrelated trial, or an old attempt already replaced, must
// never invalidate another comparison or new calculation.
func (s *Store) adoptedInputs(ctx context.Context, u *unit, revision, period, month string, members []p.RosterPerson) (checkedInputs, error) {
	marks, e := s.groupInputs(ctx, u, period, month, members)
	if e != nil {
		return nil, e
	}
	// A small claim and a full review must both use the actual adoption keys.
	canceled := map[string][]string{}
	e = dbtx.IndexedRead(ctx, u.tx, func() error {
		rows, e := u.tx.Query(ctx, `SELECT d.person_id::text,t.id::text
 FROM (SELECT DISTINCT person_id FROM unnest($3::uuid[]) AS people(person_id)) p
 JOIN LATERAL (
   SELECT instance_id,person_id,attempt FROM payroll.group_adoption
   WHERE (instance_id,revision,person_id)=($1,$2,p.person_id) OFFSET 0
 ) d ON true
 JOIN LATERAL (
   SELECT instance_id,proposal_id FROM payroll.group_attempt
   WHERE (instance_id,person_id,attempt)=(d.instance_id,d.person_id,d.attempt) OFFSET 0
 ) a ON true
 JOIN LATERAL (
   SELECT instance_id,trial_id FROM payroll.income_trial
   WHERE (instance_id,proposal_id)=(a.instance_id,a.proposal_id) OFFSET 0
 ) i ON true
 JOIN LATERAL (
   -- Both keys are non-null. Use the trial ID to locate the row, and
   -- keep the instance check as a filter: other indexes share its prefix.
   SELECT id,status FROM payroll.trial
   WHERE id=i.trial_id AND instance_id IS NOT DISTINCT FROM i.instance_id OFFSET 0
 ) t ON t.status='CANCELLED'
 ORDER BY d.person_id,t.id`, s.Instance, revision, slices.Sorted(maps.Keys(marks)))
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var who, id string
			if e = rows.Scan(&who, &id); e != nil {
				return e
			}
			canceled[who] = append(canceled[who], id)
		}
		return rows.Err()
	})
	if e != nil {
		return nil, e
	}
	for id, ids := range canceled {
		marks[id]["TRIAL"] = hashGroupInputs(ids)
	}
	return marks, nil
}
