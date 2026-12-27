package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type rosterVersion struct {
	last     bool
	manifest []byte
	records  int
	p.RunVersion
	current          bool
	digest           []byte
	people, segments int
}

func rosterDigest(scope p.GroupRunScope, people []p.RosterPerson) []byte {
	// This is always calculated on the ordered census, before enrichment or filtering.
	data, _ := json.Marshal(struct {
		Scope   p.GroupRunScope
		Members []p.RosterPerson
	}{scope, people})
	sum := sha256.Sum256(data)
	return sum[:]
}

func (s *Store) rosterVersions(ctx context.Context, u *unit, q p.GroupRunScope) ([]rosterVersion, error) {
	rows, e := u.tx.Query(ctx, `SELECT g.id::text,r.revision::text,g.cancelled,r.recorded_at,g.current_revision=r.revision AND NOT g.cancelled,r.digest,r.people,r.segments,g.current_revision=r.revision,
 coalesce(a.archived,false),coalesce(a.version::text,''),a.original_hash,coalesce(a.records,0),coalesce(seal.id::text,'')
 FROM payroll.group_run g JOIN payroll.group_roster r ON (g.instance_id,g.id)=(r.instance_id,r.run_id)
 LEFT JOIN payroll.group_seal seal ON (seal.instance_id,seal.revision)=(r.instance_id,r.revision)
 LEFT JOIN LATERAL (
 SELECT a.archived,a.version,a.original_hash,a.records FROM payroll.group_archive a
 WHERE (a.instance_id,a.run_id)=(g.instance_id,g.id) AND NOT EXISTS(
 SELECT FROM payroll.group_archive b WHERE (b.instance_id,b.run_id,b.previous)=(a.instance_id,a.run_id,a.version))
 ) a ON true
 WHERE g.instance_id=$1 AND g.payer_id=$2 AND g.group_id=$3 AND g.period_id=$4
 ORDER BY g.cancelled,(g.current_revision=r.revision) DESC,r.recorded_at DESC,r.revision`, s.Instance, q.Payer, q.Group, q.Period)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v rosterVersion, err error) {
		var t time.Time
		err = r.Scan(&v.Run, &v.Revision, &v.Cancelled, &t, &v.current, &v.digest, &v.people, &v.segments, &v.last, &v.Archived, &v.ArchiveVersion, &v.manifest, &v.records, &v.Seal)
		v.RecordedAt = t.UTC().Format(time.RFC3339Nano)
		return
	})
}

func (s *Store) originalRoster(ctx context.Context, u *unit, q p.GroupRunScope, v rosterVersion) (groupPopulation, error) {
	// The header is immutable. Send both ordered range reads together.
	// An underestimated join on a new database previously rescanned the
	// entire set of employees once for every segment.
	var batch pgx.Batch
	var members []p.RosterPerson
	count := 0
	batch.Queue(`SELECT person_id::text,issue FROM payroll.group_roster_member
 WHERE instance_id=$1 AND revision=$2 ORDER BY person_id`, s.Instance, v.Revision).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var m p.RosterPerson
			if e := rows.Scan(&m.Person, &m.Issue); e != nil {
				return e
			}
			members = append(members, m)
		}
		return rows.Err()
	})
	batch.Queue(`SELECT b.person_id::text,b.position1,b.assignment_id::text,b.assignment_source::text,b.record_number,lower(b.period)::text,upper(b.period)::text,
 coalesce(b.membership_revision::text,''),coalesce(b.payer_id::text,''),coalesce(b.group_id::text,''),coalesce(b.group_revision::text,''),
 coalesce(b.definition_id::text,''),coalesce(b.definition_revision::text,''),b.group_name,b.percent,coalesce(b.calendar_revision::text,''),b.payer_name,coalesce(b.pay_date::text,''),b.denominator,b.entity_version,b.entity_revision,b.purpose_version,b.declaration,b.bindings
 FROM payroll.group_roster_segment b
 WHERE b.instance_id=$1 AND b.revision=$2 ORDER BY b.person_id,b.position1`, s.Instance, v.Revision).Query(func(rows pgx.Rows) error {
		i := 0
		for rows.Next() {
			var id string
			var n int
			var b p.RosterSegment
			if e := rows.Scan(&id, &n, &b.Assignment, &b.Source, &b.Record, &b.From, &b.Until, &b.Membership, &b.Payer, &b.Group, &b.GroupRevision, &b.Definition, &b.DefinitionRevision, &b.GroupName, &b.Percent, &b.Calendar, &b.PayerName, &b.PayDate, &b.Days, &b.EntityVersion, &b.EntityRevision, &b.PurposeVersion, &b.Declaration, &b.Bindings); e != nil {
				return e
			}
			if i < len(members) && members[i].Person != id && len(members[i].Segments) > 0 {
				i++
			}
			if i >= len(members) || members[i].Person != id || n != len(members[i].Segments)+1 {
				return missing()
			}
			b.LastDay = rosterLastDay(b.Until)
			if len(b.Bindings) == 0 {
				b.Bindings = nil
			}
			members[i].Segments = append(members[i].Segments, b)
			count++
		}
		return rows.Err()
	})
	if e := u.tx.SendBatch(ctx, &batch).Close(); e != nil {
		return groupPopulation{}, e
	}
	if len(members) == 0 || len(members[len(members)-1].Segments) == 0 {
		return groupPopulation{}, missing()
	}
	if count != v.segments || len(members) != v.people || !bytes.Equal(v.digest, rosterDigest(q, members)) {
		return groupPopulation{}, missing()
	}
	return groupPopulation{ctx: ctx, members: members}, nil
}

func (s *Store) freezeRoster(ctx context.Context, u *unit, q p.GroupRunScope, head rosterVersion, people []p.RosterPerson, digest []byte) (p.RunVersion, error) {
	run := head.Run
	rev := f.NewID()
	if run == "" {
		run = f.NewID()
		if _, err := u.tx.Exec(ctx, `INSERT INTO payroll.group_run(instance_id,id,payer_id,group_id,period_id,current_revision)
 VALUES ($1,$2,$3,$4,$5,$6)`, s.Instance, run, q.Payer, q.Group, q.Period, rev); err != nil {
			return p.RunVersion{}, err
		}
	} else {
		cmd, err := u.tx.Exec(ctx, `UPDATE payroll.group_run SET current_revision=$4 WHERE instance_id=$1 AND id=$2 AND current_revision=$3 AND NOT cancelled`, s.Instance, run, head.Revision, rev)
		if err != nil {
			return p.RunVersion{}, err
		}
		if cmd.RowsAffected() != 1 {
			return p.RunVersion{}, conflict("名单已更新，请重新核对")
		}
	}
	ids, issues := make([]string, 0, len(people)), make([]string, 0, len(people))
	segments := make([][]any, 0, len(people))
	for _, m := range people {
		ids = append(ids, m.Person)
		issues = append(issues, m.Issue)
		for i, b := range m.Segments {
			segments = append(segments, []any{s.Instance, rev, m.Person, i + 1, b.Assignment, b.Source, b.Record, b.From, b.Until, b.Membership, b.Payer, b.Group, b.GroupRevision, b.Definition, b.DefinitionRevision, b.GroupName, b.Percent, b.Calendar, b.PayerName, b.PayDate, b.Days, b.EntityVersion, b.EntityRevision, b.PurposeVersion, b.Declaration, b.Bindings})
		}
	}
	var t time.Time
	err := u.tx.QueryRow(ctx, `INSERT INTO payroll.group_roster(instance_id,run_id,revision,previous,digest,people,segments,subject_id)
 VALUES($1,$2,$3,nullif($4,'')::uuid,$5,$6,$7,$8) RETURNING recorded_at`, s.Instance, run, rev, head.Revision, digest, len(people), len(segments), u.subject).Scan(&t)
	if err != nil {
		return p.RunVersion{}, err
	}
	if _, err = u.tx.Exec(ctx, `INSERT INTO payroll.group_roster_member(instance_id,revision,person_id,issue)
 SELECT $1,$2,id::uuid,issue FROM unnest($3::text[],$4::text[]) AS m(id,issue)`, s.Instance, rev, ids, issues); err != nil {
		return p.RunVersion{}, err
	}
	// Use one batch for all segment inserts. Empty references denote missing
	// prerequisites and are never replaced by a guessed group or calendar.
	var batch pgx.Batch
	for _, args := range segments {
		batch.Queue(`INSERT INTO payroll.group_roster_segment(instance_id,revision,person_id,position1,assignment_id,assignment_source,record_number,period,membership_revision,payer_id,group_id,group_revision,definition_id,definition_revision,group_name,percent,calendar_revision,payer_name,pay_date,denominator,entity_version,entity_revision,purpose_version,declaration,bindings)
 VALUES($1,$2,$3,$4,$5,$6,$7,daterange($8::date,$9::date,'[)'),nullif($10,'')::uuid,nullif($11,'')::uuid,nullif($12,'')::uuid,nullif($13,'')::uuid,nullif($14,'')::uuid,nullif($15,'')::uuid,$16,$17,nullif($18,'')::uuid,$19,nullif($20,'')::date,$21,$22,$23,$24,$25,coalesce($26::text[],'{}'))`, args...)
	}
	if err = u.tx.SendBatch(ctx, &batch).Close(); err != nil {
		return p.RunVersion{}, err
	}
	return p.RunVersion{Run: run, Revision: rev, RecordedAt: t.UTC().Format(time.RFC3339Nano)}, nil
}

func (s *Store) rosterReceipt(ctx context.Context, u *unit, key string) (string, []byte, error) {
	var rev string
	var digest []byte
	err := u.tx.QueryRow(ctx, "SELECT revision::text,payload FROM payroll.group_roster_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&rev, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	return rev, digest, err
}
