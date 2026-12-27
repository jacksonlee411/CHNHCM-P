package postgres

import (
	"bytes"
	"context"
	"errors"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) ChangeArchive(ctx context.Context, cred f.Credentials, key string, in p.GroupArchiveCommand) (out p.GroupArchiveReceipt, err error) {
	if !validGroupScope(in.GroupRunScope) || !f.ValidID(in.Run) || !f.ValidID(in.Revision) || !f.ValidID(key) ||
		in.Expected != "" && !f.ValidID(in.Expected) || in.Action != "archive" && in.Action != "restore" {
		return out, invalid("请核对归档批次、版本和操作")
	}
	archived := in.Action == "archive"
	payload := hashGroupInputs(in)
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		if e := dbtx.Lock(ctx, "payroll/group-request/"+s.Instance+"/"+u.subject+"/"+key); e != nil {
			return e
		}
		if e := s.lockGroup(ctx, in.GroupRunScope); e != nil {
			return e
		}
		month, e := s.periodMonth(ctx, u, in.Period)
		if e != nil {
			return e
		}
		versions, e := s.rosterVersions(ctx, u, in.GroupRunScope)
		if e != nil {
			return e
		}
		var head rosterVersion
		var history []rosterVersion
		for _, v := range versions {
			if v.Run != in.Run {
				continue
			}
			if v.last {
				head = v
			}
			history = append(history, v)
		}
		if head.Revision != in.Revision {
			return missing()
		}
		if !head.Cancelled && head.Seal == "" {
			// A clerk with access to only part of a previously known batch
			// must get the same refusal whether or not a colleague sealed it.
			orig, e := s.checkOriginal(ctx, u, in.GroupRunScope, month, head)
			if e != nil {
				return e
			}
			if !orig.run || !orig.complete() {
				return forbidden()
			}
			return missing()
		}
		n, manifest, e := s.archiveOriginals(ctx, u, in.GroupRunScope, month, history)
		if e != nil {
			return e
		}
		if head.ArchiveVersion != "" && (head.records != n || !bytes.Equal(head.manifest, manifest)) {
			return conflict("原批资料与归档时不符，无法核实原件")
		}
		var at time.Time
		var request []byte
		e = u.tx.QueryRow(ctx, `SELECT run_id::text,version::text,archived,records,recorded_at,request_hash
 FROM payroll.group_archive WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).
			Scan(&out.Run, &out.Version, &out.Archived, &out.Records, &at, &request)
		if e == nil {
			if !bytes.Equal(payload, request) {
				return conflict("请求号已用于其他归档操作")
			}
		} else {
			if !errors.Is(e, pgx.ErrNoRows) {
				return e
			}
			if head.Archived == archived || in.Expected != head.ArchiveVersion {
				return conflict("归档状态已变化，请重新核对")
			}
			out = p.GroupArchiveReceipt{Version: f.NewID(), Run: in.Run, Archived: archived, Records: n}
			e = u.tx.QueryRow(ctx, `INSERT INTO payroll.group_archive(instance_id,run_id,revision,version,previous,subject_id,request_id,archived,records,original_hash,request_hash)
     VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,$9,$10,$11) RETURNING recorded_at`,
				s.Instance, in.Run, in.Revision, out.Version, in.Expected, u.subject, key, archived, n, manifest, payload).Scan(&at)
			if e != nil {
				return e
			}
		}
		out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) archiveOriginals(ctx context.Context, u *unit, scope p.GroupRunScope, month string, history []rosterVersion) (int, []byte, error) {
	var refs []string
	for _, version := range history {
		orig, e := s.checkOriginal(ctx, u, scope, month, version)
		if e != nil {
			return 0, nil, e
		}
		if !orig.run || !orig.complete() {
			return 0, nil, forbidden()
		}
		byID := make(map[string]p.RosterPerson, len(orig.visible))
		for _, m := range orig.visible {
			byID[m.Person] = m
		}
		refs = append(refs, version.Revision)
		if version.Seal != "" {
			ids := make([]string, len(orig.visible))
			for i, row := range orig.visible {
				ids[i] = row.Person
			}
			results, e := s.originalSeals(ctx, u, version, scope.Period, ids)
			if e != nil {
				return 0, nil, e
			}
			if e = s.checkSealCandidates(ctx, u, version.Seal, len(ids)); e != nil {
				return 0, nil, e
			}
			refs = append(refs, version.Seal)
			for _, id := range ids {
				refs = append(refs, results[id])
			}
		}
		rows, e := u.tx.Query(ctx, `SELECT a.task_id::text,a.person_id::text,a.attempt::text,a.issue,coalesce(a.proposal_id::text,''),coalesce(a.proposal_revision::text,''),
  coalesce(a.tax_revision::text,''),coalesce(a.tax_member::text,'')
  FROM payroll.group_attempt a JOIN payroll.group_task t ON (t.instance_id,t.id)=(a.instance_id,a.task_id)
  WHERE t.instance_id=$1 AND t.revision=$2 ORDER BY 1,2`, s.Instance, version.Revision)
		if e != nil {
			return 0, nil, e
		}
		type original struct {
			task, person string
			value        p.GroupOutcome
		}
		attempts, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item original, err error) {
			v := &item.value
			err = r.Scan(&item.task, &item.person, &v.Attempt, &v.IssueKind, &v.Proposal, &v.Revision, &v.Assessment, &v.Member)
			return
		})
		if e != nil {
			return 0, nil, e
		}
		// Read in sets per task. Repeated attempts for one person can have
		// different adopted trials and assessments even at the same amount.
		for len(attempts) > 0 {
			ledger := p.GroupRoster{GroupRunScope: scope, Month: month}
			task := attempts[0].task
			for len(attempts) > 0 && attempts[0].task == task {
				item := attempts[0]
				attempts = attempts[1:]
				m, ok := byID[item.person]
				if !ok {
					return 0, nil, missing()
				}
				refs = append(refs, task, item.person, item.value.Attempt)
				if item.value.IssueKind != "" {
					continue
				}
				m.Outcome = &item.value
				m.Outcome.State = "CALCULATED"
				ledger.Members = append(ledger.Members, m)
			}
			if e = s.pageOriginals(orig.raw.ctx, u, &ledger, "", orig.raw); e != nil {
				return 0, nil, e
			}
			for _, m := range ledger.Members {
				v := m.Outcome
				if v.Amounts == nil {
					return 0, nil, forbidden()
				}
				quote, err := s.RegularContributions(u.guard).OriginalQuote(orig.raw.ctx, m.Person, month, v.Contribution)
				if err != nil {
					return 0, nil, err
				}
				if quote.Obligation.Revision != v.Contribution || quote.Obligation.Person != m.Person || quote.Obligation.Month != month {
					return 0, nil, missing()
				}
				refs = append(refs, v.Proposal, v.Revision, v.Assessment, v.Member, v.Contribution)
			}
		}
	}
	rows, e := u.tx.Query(ctx, `WITH rosters AS (SELECT revision FROM payroll.group_roster WHERE instance_id=$1 AND run_id=$2),
 tasks AS (SELECT id,step,state FROM payroll.group_task WHERE instance_id=$1 AND run_id=$2)
 SELECT 'roster:'||request_id::text FROM payroll.group_roster_receipt WHERE instance_id=$1 AND revision IN (SELECT revision FROM rosters)
 UNION ALL SELECT 'task:'||id::text||step::text||state FROM tasks
 UNION ALL SELECT 'item:'||task_id::text||person_id::text||state FROM payroll.group_task_item WHERE instance_id=$1 AND task_id IN(SELECT id FROM tasks)
 UNION ALL SELECT 'receipt:'||request_id::text FROM payroll.group_task_receipt WHERE instance_id=$1 AND task_id IN(SELECT id FROM tasks)
 UNION ALL SELECT 'adoption:'||revision::text||person_id::text||attempt::text FROM payroll.group_adoption WHERE instance_id=$1 AND revision IN(SELECT revision FROM rosters)
 UNION ALL SELECT 'change:'||task_id::text||person_id::text||previous_attempt::text||encode(input_stamp,'hex') FROM payroll.group_change WHERE instance_id=$1 AND task_id IN(SELECT id FROM tasks)
 UNION ALL SELECT 'cause:'||task_id::text||person_id::text||family FROM payroll.group_change_cause WHERE instance_id=$1 AND task_id IN(SELECT id FROM tasks)
 UNION ALL SELECT 'comparison:'||request_id::text FROM payroll.group_comparison WHERE instance_id=$1 AND task_id IN(SELECT id FROM tasks)
 ORDER BY 1`, s.Instance, history[0].Run)
	if e != nil {
		return 0, nil, e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return 0, nil, e
	}
	refs = append(refs, ids...)
	return len(refs), hashGroupInputs(refs), nil
}
