package postgres

import (
	"bytes"
	p "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"time"
)

type Store struct{ Instance string }

// The ordered days belong to this exact publication, including on request replay.
const publicationColumns = `
 p.revision, coalesce(p.previous_revision::text,''), p.version, p.kind, to_char(p.month,'YYYY-MM'),
 p.assignment_id, p.assignment_source, p.person_id, p.unit, p.days,
 ARRAY(SELECT d.actual_date::text FROM worktime.publication_date d
       WHERE (d.instance_id,d.revision)=(p.instance_id,p.revision) ORDER BY d.ordinal),
 coalesce(p.absence_revision::text,''), p.operator_name, p.published_second, p.published_nanosecond, p.digest`

func scanPublication(row pgx.Row) (v p.Publication, digest []byte, err error) {
	var second time.Time
	var nanos int
	err = row.Scan(&v.Revision, &v.Previous, &v.Version, &v.Kind, &v.Month, &v.Assignment,
		&v.AssignmentSource, &v.Person, &v.Unit, &v.Days, &v.Dates, &v.AbsenceCoverage,
		&v.Operator, &second, &nanos, &digest)
	if err == nil {
		v.RecordedAt = second.UTC().Add(time.Duration(nanos)).Format(time.RFC3339Nano)
	}
	return v, digest, err
}

func (s *Store) Current(ctx context.Context, assignment, month, kind string) (*p.Publication, error) {
	return s.head(ctx, assignment, month, kind, false)
}

// Readers pin the observed head, including its absence. Confirmation obtains
// the writer lock before looking up a predecessor or an idempotent receipt.
func (s *Store) head(ctx context.Context, assignment, month, kind string, confirm bool) (*p.Publication, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	lock := "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))"
	if confirm {
		lock = "SELECT pg_advisory_xact_lock(hashtextextended($1,0))"
	}
	if _, e = tx.Exec(ctx, lock, "worktime/"+s.Instance+"/"+assignment+"/"+month); e != nil {
		return nil, e
	}
	v, _, e := scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND assignment_id=$2 AND month=$3 AND kind=$4 ORDER BY version DESC LIMIT 1", s.Instance, assignment, month+"-01", kind))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	return &v, e
}
func (s *Store) Original(ctx context.Context, assignment, revision string) (p.Publication, error) {
	var v p.Publication
	if !f.ValidID(revision) {
		return v, f.Fail(404, "TIME_ORIGINAL", "所选工时原件不可用")
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return v, e
	}
	v, _, e = scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND assignment_id=$2 AND revision=$3", s.Instance, assignment, revision))
	if errors.Is(e, pgx.ErrNoRows) {
		e = f.Fail(404, "TIME_ORIGINAL", "所选工时原件不可用")
	}
	return v, e
}
func (s *Store) Confirm(ctx context.Context, post p.Assignment, month, kind, subject, operator, key string, in p.Confirmation) (v p.Publication, err error) {
	_, e := time.Parse("2006-01", month)
	if e != nil || !f.ValidDate(month+"-01") || (kind != "attendance" && kind != "absence") || !f.ValidID(key) {
		return v, f.Fail(422, "TIME_INPUT", "请选择任职、所属月和确认事项")
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return v, e
	}
	head, e := s.head(ctx, post.ID, month, kind, true)
	if e != nil {
		return v, e
	}
	slices.Sort(in.Dates)
	raw, e := json.Marshal(in)
	if e != nil {
		return v, e
	}
	digest := sha256.Sum256(append([]byte(post.ID+"/"+month+"/"+kind+"/"), raw...))
	if e = dbtx.Lock(ctx, "worktime/request/"+s.Instance+"/"+subject+"/"+key); e != nil {
		return v, e
	}
	v, saved, e := scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, subject, key))
	if e == nil {
		if !bytes.Equal(digest[:], saved) {
			return p.Publication{}, f.Fail(409, "TIME_REQUEST", "原申请号已用于其他内容")
		}
		return v, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return v, e
	}
	capacity := 0
	for _, span := range post.Active {
		start, _ := time.Parse(time.DateOnly, span.From)
		end, _ := time.Parse(time.DateOnly, span.Until)
		capacity += int(end.Sub(start).Hours() / 24)
	}
	if capacity == 0 || in.Days == nil || *in.Days < 0 || *in.Days > capacity || (len(in.Dates) > 0 || kind == "absence") && len(in.Dates) != *in.Days {
		return v, f.Fail(422, "TIME_DAYS", "请填写任职期间内的实际天数，缺勤须逐日列明")
	}
	for i, day := range in.Dates {
		if !f.ValidDate(day) || !slices.ContainsFunc(post.Active, func(span f.Period) bool { return span.Includes(day) }) || i > 0 && day == in.Dates[i-1] {
			return v, f.Fail(422, "TIME_DATE", "实际日期重复或超出所选任职期间")
		}
	}
	previous := ""
	version := 1
	if head != nil {
		previous = head.Revision
		version = head.Version + 1
	}
	if in.Expected != previous {
		return v, f.Fail(409, "TIME_VERSION", "确认记录已变化，请重读原件")
	}
	coverage := ""
	if kind == "attendance" {
		absence, e := s.Current(ctx, post.ID, month, "absence")
		if e != nil {
			return v, e
		}
		if absence != nil {
			coverage = absence.Revision
			for _, day := range in.Dates {
				if slices.Contains(absence.Dates, day) {
					return v, f.Fail(422, "TIME_OVERLAP", "所列出勤日期与已确认缺勤重叠")
				}
			}
			if *in.Days+absence.Days > capacity {
				return v, f.Fail(422, "TIME_OVERLAP", "出勤与缺勤天数超过实际任期")
			}
		}
	}
	if head != nil && head.Days == *in.Days && slices.Equal(head.Dates, in.Dates) && head.AbsenceCoverage == coverage && head.AssignmentSource == post.Source {
		return v, f.Fail(422, "TIME_UNCHANGED", "未检测到变更")
	}
	published := time.Now().UTC()
	v = p.Publication{Revision: f.NewID(), Previous: previous, Version: version, Assignment: post.ID, Person: post.Person, AssignmentSource: post.Source, Month: month, Kind: kind, Unit: "DAY", Days: *in.Days, Dates: in.Dates, AbsenceCoverage: coverage, Operator: operator, RecordedAt: published.Format(time.RFC3339Nano)}
	_, e = tx.Exec(ctx, `WITH publication AS (
		INSERT INTO worktime.publication(instance_id,revision,assignment_id,month,kind,version,subject_id,request_id,digest,
			previous_revision,assignment_source,person_id,unit,days,absence_revision,operator_name,published_second,published_nanosecond,date_count)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,'')::uuid,$11,$12,$13,$14,nullif($15,'')::uuid,$16,$17,$18,
			nullif(cardinality($19::text[]),0))
		RETURNING instance_id,revision,date_count
	)
	INSERT INTO worktime.publication_date(instance_id,revision,date_count,ordinal,actual_date)
	SELECT instance_id,revision,date_count,ordinal,day::date FROM publication
	CROSS JOIN unnest($19::text[]) WITH ORDINALITY AS d(day,ordinal)`,
		s.Instance, v.Revision, post.ID, month+"-01", kind, version, subject, key, digest[:], previous,
		post.Source, post.Person, v.Unit, v.Days, coverage, operator, published.Truncate(time.Second), published.Nanosecond(), in.Dates)
	return v, e
}
