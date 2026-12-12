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
	"github.com/jackc/pgx/v5/pgtype"
	"slices"
	"time"
)

type Store struct{ Instance string }

var _ p.SourceRevisions = (*Store)(nil)

// The ordered days belong to this exact publication, including on request replay.
const publicationColumns = `
 p.status, p.revision, coalesce(p.previous_revision::text,''), p.version, p.kind, to_char(p.month,'YYYY-MM'),
 p.assignment_id, p.assignment_source, p.person_id, p.unit, p.days,
 ARRAY(SELECT d.actual_date::text FROM worktime.publication_date d
       WHERE (d.instance_id,d.revision)=(p.instance_id,p.revision) ORDER BY d.ordinal),
 ARRAY(SELECT c.period FROM worktime.publication_coverage c
       WHERE (c.instance_id,c.revision)=(p.instance_id,p.revision) ORDER BY lower(c.period)),
 coalesce(p.absence_revision::text,''), p.operator_name, p.published_second, p.published_nanosecond, p.digest`

func scanPublication(row pgx.Row) (v p.SourceRevision, digest []byte, err error) {
	var second time.Time
	var nanos int
	var coverage []pgtype.Range[pgtype.Date]
	err = row.Scan(&v.Status, &v.Revision, &v.Previous, &v.Version, &v.Kind, &v.Month, &v.Assignment,
		&v.AssignmentSource, &v.Person, &v.Unit, &v.Days, &v.Dates, &coverage, &v.AbsenceCoverage,
		&v.Operator, &second, &nanos, &digest)
	if err == nil {
		v.RecordedAt = second.UTC().Add(time.Duration(nanos)).Format(time.RFC3339Nano)
		for _, span := range coverage {
			v.Coverage = append(v.Coverage, f.Period{From: span.Lower.Time.Format(time.DateOnly), Until: span.Upper.Time.Format(time.DateOnly)})
		}
	}
	return v, digest, err
}

func (s *Store) Current(ctx context.Context, assignment, month, kind string) (*p.Publication, error) {
	current, err := s.CurrentRevision(ctx, assignment, month, kind)
	if err != nil || current.Status == p.SourceMissing {
		return nil, err
	}
	out, err := confirmed(current)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Store) CurrentRevision(ctx context.Context, assignment, month, kind string) (p.SourceRevision, error) {
	if !f.ValidID(assignment) || !f.ValidDate(month+"-01") || !sourceKind(kind) {
		return p.SourceRevision{}, f.Fail(422, "TIME_INPUT", "请选择任职、所属月和确认事项")
	}
	return s.head(ctx, assignment, month, kind, false)
}

// Readers pin the observed head, including its absence. Confirmation obtains
// the writer lock before looking up a predecessor or an idempotent receipt.
func (s *Store) head(ctx context.Context, assignment, month, kind string, confirm bool) (p.SourceRevision, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return p.SourceRevision{}, e
	}
	if e := s.lockSlot(ctx, tx, assignment, month, confirm); e != nil {
		return p.SourceRevision{}, e
	}
	v, _, e := scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND assignment_id=$2 AND month=$3 AND kind=$4 ORDER BY version DESC LIMIT 1", s.Instance, assignment, month+"-01", kind))
	if errors.Is(e, pgx.ErrNoRows) {
		return p.SourceRevision{Status: p.SourceMissing, Assignment: assignment, Month: month, Kind: kind}, nil
	}
	return v, e
}

func (s *Store) lockSlot(ctx context.Context, tx pgx.Tx, assignment, month string, write bool) error {
	key := "worktime/" + s.Instance + "/" + assignment + "/" + month
	if write {
		return dbtx.Lock(ctx, key)
	}
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", key)
	return err
}

func (s *Store) Original(ctx context.Context, assignment, revision string) (p.Publication, error) {
	v, err := s.original(ctx, assignment, revision)
	if err != nil {
		return p.Publication{}, err
	}
	return confirmed(v)
}

func (s *Store) OriginalRevision(ctx context.Context, assignment, month, kind, revision string) (p.SourceRevision, error) {
	if !f.ValidDate(month+"-01") || !sourceKind(kind) {
		return p.SourceRevision{}, unavailableOriginal()
	}
	v, err := s.original(ctx, assignment, revision)
	if err != nil {
		return p.SourceRevision{}, err
	}
	if v.Month != month || v.Kind != kind {
		return p.SourceRevision{}, unavailableOriginal()
	}
	return v, nil
}

func (s *Store) original(ctx context.Context, assignment, revision string) (p.SourceRevision, error) {
	var v p.SourceRevision
	if !f.ValidID(assignment) || !f.ValidID(revision) {
		return v, unavailableOriginal()
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return v, e
	}
	v, _, e = scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND assignment_id=$2 AND revision=$3", s.Instance, assignment, revision))
	if errors.Is(e, pgx.ErrNoRows) {
		e = unavailableOriginal()
	}
	return v, e
}

func unavailableOriginal() error {
	return f.Fail(404, "TIME_ORIGINAL", "所选工时原件不可用")
}

func sourceKind(kind string) bool {
	return kind == "attendance" || kind == "absence"
}

func validConfirmationTarget(assignment, month, kind, request string) bool {
	return f.ValidID(assignment) && f.ValidDate(month+"-01") && sourceKind(kind) && f.ValidID(request)
}

func normalizeConfirmation(assignment, month, kind string, in p.Confirmation) (p.Confirmation, [sha256.Size]byte, error) {
	in.Dates = slices.Clone(in.Dates)
	slices.Sort(in.Dates)
	raw, err := json.Marshal(in)
	if err != nil {
		return in, [sha256.Size]byte{}, err
	}
	return in, sha256.Sum256(append([]byte(assignment+"/"+month+"/"+kind+"/"), raw...)), nil
}

// ConfirmationReceipt finds the original produced by this exact request. A
// caller must check that original's current read permission before disclosure.
func (s *Store) ConfirmationReceipt(ctx context.Context, assignment, month, kind, subject, key string, in p.Confirmation) (p.SourceRevision, error) {
	if !validConfirmationTarget(assignment, month, kind, key) {
		return p.SourceRevision{}, f.Fail(422, "TIME_INPUT", "请选择任职、所属月和确认事项")
	}
	_, digest, err := normalizeConfirmation(assignment, month, kind, in)
	if err != nil {
		return p.SourceRevision{}, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return p.SourceRevision{}, err
	}
	if err := s.lockSlot(ctx, tx, assignment, month, true); err != nil {
		return p.SourceRevision{}, err
	}
	return s.confirmationReceipt(ctx, tx, subject, key, digest)
}

func (s *Store) confirmationReceipt(ctx context.Context, tx pgx.Tx, subject, key string, digest [sha256.Size]byte) (p.SourceRevision, error) {
	if err := dbtx.Lock(ctx, "worktime/request/"+s.Instance+"/"+subject+"/"+key); err != nil {
		return p.SourceRevision{}, err
	}
	receipt, saved, err := scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, subject, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return p.SourceRevision{Status: p.SourceMissing}, nil
	}
	if err != nil {
		return p.SourceRevision{}, err
	}
	if !bytes.Equal(digest[:], saved) {
		return p.SourceRevision{}, f.Fail(409, "TIME_REQUEST", "原申请号已用于其他内容")
	}
	return receipt, nil
}

// Callers of the confirmation-only contract cannot treat a withdrawn amount as zero.
func confirmed(v p.SourceRevision) (p.Publication, error) {
	if v.Status != p.SourceConfirmed || v.Days == nil {
		return p.Publication{}, f.Fail(409, "TIME_SOURCE_STATE", "请按当前来源状态读取所选工时原件")
	}
	return p.Publication{
		Revision: v.Revision, Previous: v.Previous, Version: v.Version, Kind: v.Kind, Month: v.Month,
		Assignment: v.Assignment, AssignmentSource: v.AssignmentSource, Person: v.Person, Unit: v.Unit,
		Days: *v.Days, Dates: v.Dates, AbsenceCoverage: v.AbsenceCoverage, Operator: v.Operator, RecordedAt: v.RecordedAt,
	}, nil
}

func (s *Store) Confirm(ctx context.Context, post p.Assignment, month, kind, subject, operator, key string, in p.Confirmation) (v p.Publication, err error) {
	if !validConfirmationTarget(post.ID, month, kind, key) {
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
	in, digest, e := normalizeConfirmation(post.ID, month, kind, in)
	if e != nil {
		return v, e
	}
	receipt, e := s.confirmationReceipt(ctx, tx, subject, key, digest)
	if e != nil {
		return v, e
	}
	if receipt.Status != p.SourceMissing {
		return confirmed(receipt)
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
	if head.Status != p.SourceMissing {
		previous = head.Revision
		version = head.Version + 1
	}
	if in.Expected != previous {
		return v, f.Fail(409, "TIME_VERSION", "确认记录已变化，请重读原件")
	}
	coverage := ""
	if kind == "attendance" {
		absence, e := s.CurrentRevision(ctx, post.ID, month, "absence")
		if e != nil {
			return v, e
		}
		coverage = absence.Revision
		if absence.Status == p.SourceConfirmed && absence.Days != nil {
			for _, day := range in.Dates {
				if slices.Contains(absence.Dates, day) {
					return v, f.Fail(422, "TIME_OVERLAP", "所列出勤日期与已确认缺勤重叠")
				}
			}
			if *in.Days+*absence.Days > capacity {
				return v, f.Fail(422, "TIME_OVERLAP", "出勤与缺勤天数超过实际任期")
			}
		}
	}
	previousCoverage := head.Coverage
	if len(previousCoverage) == 0 {
		previousCoverage = post.LegacyCoverage
	}
	if head.Status == p.SourceConfirmed && head.Days != nil && *head.Days == *in.Days && slices.Equal(head.Dates, in.Dates) &&
		head.AbsenceCoverage == coverage && head.AssignmentSource == post.Source && slices.Equal(previousCoverage, post.Active) {
		return v, f.Fail(422, "TIME_UNCHANGED", "未检测到变更")
	}
	published := time.Now().UTC()
	v = p.Publication{Revision: f.NewID(), Previous: previous, Version: version, Assignment: post.ID, Person: post.Person, AssignmentSource: post.Source, Month: month, Kind: kind, Unit: "DAY", Days: *in.Days, Dates: in.Dates, AbsenceCoverage: coverage, Operator: operator, RecordedAt: published.Format(time.RFC3339Nano)}
	starts := make([]string, 0, len(post.Active))
	ends := make([]string, 0, len(post.Active))
	for _, span := range post.Active {
		starts = append(starts, span.From)
		ends = append(ends, span.Until)
	}
	_, e = tx.Exec(ctx, `WITH publication AS (
		INSERT INTO worktime.publication(instance_id,revision,assignment_id,month,kind,version,subject_id,request_id,digest,
			previous_revision,assignment_source,person_id,unit,days,absence_revision,operator_name,published_second,published_nanosecond,date_count)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,'')::uuid,$11,$12,$13,$14,nullif($15,'')::uuid,$16,$17,$18,
			nullif(cardinality($19::text[]),0))
		RETURNING instance_id,revision,month,date_count
	), dates AS (
		INSERT INTO worktime.publication_date(instance_id,revision,date_count,ordinal,actual_date)
		SELECT instance_id,revision,date_count,ordinal,day::date FROM publication
		CROSS JOIN unnest($19::text[]) WITH ORDINALITY AS d(day,ordinal)
	)
	INSERT INTO worktime.publication_coverage(instance_id,revision,month,period)
	SELECT instance_id,revision,month,daterange(span.from_day::date,span.until_day::date,'[)') FROM publication
	CROSS JOIN unnest($20::text[],$21::text[]) AS span(from_day,until_day)`,
		s.Instance, v.Revision, post.ID, month+"-01", kind, version, subject, key, digest[:], previous,
		post.Source, post.Person, v.Unit, v.Days, coverage, operator, published.Truncate(time.Second), published.Nanosecond(), in.Dates, starts, ends)
	return v, e
}
