package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	app "chnhcm.local/chnhcm/internal/contexts/analytics/application"
	r "chnhcm.local/chnhcm/internal/contexts/analytics/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type header struct {
	r.Receipt
	q                r.Filter
	metric           string
	size, scopeCount int
}

func (u *inquiry) load(key string, byRequest bool) (h header, err error) {
	stmt := `SELECT h.report_id,receipt.request_id,h.published_at,h.reported_on::text,h.use_mode,h.person_filter,
		h.bu_filter,h.area_filter,h.subarea_filter,h.scope_filter,h.metric_version,h.member_count,h.scope_count
		FROM analytics.hr_report h JOIN analytics.hr_report_receipt receipt USING(instance_id,report_id)
		WHERE h.instance_id=$1`
	args := []any{u.instance, key}
	if byRequest {
		stmt += " AND receipt.request_id=$2 AND receipt.actor=$3"
		args = append(args, u.guard.Principal().ID)
	} else {
		stmt += " AND h.report_id=$2"
	}
	err = u.tx.QueryRow(u.ctx, stmt, args...).Scan(&h.ID, &h.Request, &h.At, &h.q.ReportDay, &h.q.Mode, &h.q.Person, &h.q.BU, &h.q.Area, &h.q.Subarea, &h.q.Scope, &h.metric, &h.size, &h.scopeCount)
	return
}
func missingOriginal(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return missing()
	}
	return err
}

// An opaque original ID carries no authority to learn whether the object exists.
// Actor-scoped request lookups retain their separate not-found behavior.
func unreadableOriginal(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return denied()
	}
	return err
}

// The same unique row serializes an original write and a confirmation which
// arrives first. Repeatable-read transactions retry the resulting serialization
// conflict. A rejected write rolls back its provisional true value.
func (u *inquiry) requestOutcome(kind, key string, apply bool) (bool, error) {
	actor := u.guard.Principal().ID
	_, err := u.tx.Exec(u.ctx, `INSERT INTO analytics.hr_report_request_outcome
		(instance_id,actor,request_kind,request_id,applied) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (instance_id,actor,request_kind,request_id) DO NOTHING`, u.instance, actor, kind, key, apply)
	if err != nil {
		return false, err
	}
	return u.readOutcome(kind, key)
}
func (u *inquiry) readOutcome(kind, key string) (bool, error) {
	var applied bool
	err := u.tx.QueryRow(u.ctx, `SELECT applied FROM analytics.hr_report_request_outcome
		WHERE instance_id=$1 AND actor=$2 AND request_kind=$3 AND request_id=$4`, u.instance, u.guard.Principal().ID, kind, key).Scan(&applied)
	return applied, err
}

func requestPurposes(kind string) (handling, reading string) {
	if kind == "export" {
		return export, download
	}
	return publish, original
}

func (u *inquiry) mayReadClosedRequest(kind string) error {
	handling, reading := requestPurposes(kind)
	allowed, err := u.entry(handling, "")
	if err != nil || allowed {
		return err
	}
	return u.require(reading, "")
}

func (u *inquiry) requireOpenRequest(kind, key string) error {
	applied, err := u.requestOutcome(kind, key, true)
	if err != nil {
		return err
	}
	if !applied {
		if err := u.mayReadClosedRequest(kind); err != nil {
			return err
		}
		return f.Fail(409, "REPORT_REQUEST_CLOSED", "本次请求已确认为未提交，请重新办理")
	}
	return nil
}

func (s *Store) Confirm(ctx context.Context, c f.Credentials, key string, in r.ConfirmInput) (r.Confirmation, error) {
	if err := validRequest(key); err != nil {
		return r.Confirmation{}, err
	}
	if in.Kind != "publish" && in.Kind != "export" {
		return r.Confirmation{}, f.Fail(422, "REPORT_REQUEST", "请选择发布或导出请求")
	}
	return run(ctx, s, c, true, func(u *inquiry) (r.Confirmation, error) {
		applied, err := u.readOutcome(in.Kind, key)
		if errors.Is(err, pgx.ErrNoRows) {
			// A previously unknown identity would create an immutable row.
			handle, _ := requestPurposes(in.Kind)
			if err := u.require(handle, ""); err != nil {
				return r.Confirmation{}, err
			}
			applied, err = u.requestOutcome(in.Kind, key, false)
		} else if err == nil && !applied {
			err = u.mayReadClosedRequest(in.Kind)
		}
		if err == nil && applied {
			if in.Kind == "publish" {
				var h header
				h, err = u.load(key, true)
				if err == nil {
					err = u.checkReceipt(h, publish, original)
				}
			} else {
				_, err = u.exportReceipt(key)
			}
		}
		return r.Confirmation{RequestID: key, Applied: applied}, err
	})
}

func null(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// All ordinal slots 1..member_count are filled in the publication transaction.
// The foreign key, bounds and unique ordinal then prevent appending to this original.
func (u *inquiry) publish(key string, q r.Filter) (r.Receipt, error) {
	if err := dbtx.Lock(u.ctx, "hr-report/"+u.instance+"/"+u.guard.Principal().ID+"/"+key); err != nil {
		return r.Receipt{}, err
	}
	if err := u.requireOpenRequest("publish", key); err != nil {
		return r.Receipt{}, err
	}
	h, err := u.load(key, true)
	if err == nil {
		if err = u.checkReceipt(h, publish, original); err != nil {
			return r.Receipt{}, err
		}
		if h.q != q {
			return r.Receipt{}, requestConflict()
		}
		return h.Receipt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return r.Receipt{}, err
	}
	members, err := u.members(q, publish)
	if err != nil {
		return r.Receipt{}, err
	}
	var scopes []a.HRServiceReportScope
	if len(members) == 0 {
		scopes, err = u.publicationScopes(q)
		if err != nil {
			return r.Receipt{}, err
		}
	}
	out := r.Receipt{ID: f.NewID(), Request: key}
	actor := u.guard.Principal().ID
	err = u.tx.QueryRow(u.ctx, `INSERT INTO analytics.hr_report
		(instance_id,report_id,publisher,reported_on,use_mode,person_filter,bu_filter,area_filter,subarea_filter,scope_filter,metric_version,member_count,scope_count)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING published_at`,
		u.instance, out.ID, actor, q.ReportDay, q.Mode, q.Person, q.BU, q.Area, q.Subarea, q.Scope, r.MetricVersion, len(members), len(scopes)).Scan(&out.At)
	if err != nil {
		return r.Receipt{}, err
	}
	for i, scope := range scopes {
		_, err = u.tx.Exec(u.ctx, `INSERT INTO analytics.hr_report_scope
			(instance_id,report_id,scope_count,ordinal,enterprise_id,scope_kind,scope_id,subarea_id,include_subareas,person_id,employer_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, u.instance, out.ID, len(scopes), i+1, scope.EnterpriseID, scope.Kind, scope.ScopeID,
			null(scope.SubareaID), scope.IncludeSubareas, null(scope.PersonID), null(scope.EmployerID))
		if err != nil {
			return r.Receipt{}, err
		}
	}
	for i, m := range members {
		_, err = u.tx.Exec(u.ctx, `INSERT INTO analytics.hr_report_member
			(instance_id,report_id,member_count,ordinal,person_id,person_name,person_number,employment_id,assignment_id,adopted_bu,bu_code,term_version,founding_action,founding_revision,
			 source_kind,service_record,service_revision,service_version,area_id,area_name,area_version,area_record,area_revision,subarea_id,subarea_name,child_version,child_record,child_revision)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28)`,
			u.instance, out.ID, len(members), i+1, m.Person, m.Name, m.Number, m.Employment, m.Assignment, null(m.BU), m.BUCode, m.TermVersion, m.Action, m.TermRevision,
			m.Kind, null(m.Record), null(m.Revision), null(m.Version), null(m.Area), null(m.AreaName), null(m.AreaVersion), null(m.AreaRecord), null(m.AreaRevision), null(m.Subarea), null(m.SubareaName), null(m.ChildVersion), null(m.ChildRecord), null(m.ChildRevision))
		if err != nil {
			return r.Receipt{}, err
		}
	}
	_, err = u.tx.Exec(u.ctx, `INSERT INTO analytics.hr_report_receipt(instance_id,actor,request_id,report_id) VALUES ($1,$2,$3,$4)`, u.instance, actor, key, out.ID)
	return out, err
}
func (s *Store) Publish(ctx context.Context, c f.Credentials, key string, q r.Filter) (r.Receipt, error) {
	if err := validRequest(key); err != nil {
		return r.Receipt{}, err
	}
	q, err := app.Normalize(q)
	if err != nil {
		return r.Receipt{}, err
	}
	return run(ctx, s, c, true, func(u *inquiry) (r.Receipt, error) { return u.publish(key, q) })
}
func (s *Store) Resolve(ctx context.Context, c f.Credentials, key string) (r.Receipt, error) {
	if err := validRequest(key); err != nil {
		return r.Receipt{}, err
	}
	return run(ctx, s, c, false, func(u *inquiry) (r.Receipt, error) {
		h, err := u.load(key, true)
		if err != nil {
			return r.Receipt{}, missingOriginal(err)
		}
		return h.Receipt, u.checkReceipt(h, publish, original)
	})
}

// Terminal receipts can be recovered with either the original handling right or
// the corresponding current read right. Dependency errors terminate the request.
func (u *inquiry) checkReceipt(h header, handling, read string) error {
	_, err := u.checkedRows(h, handling)
	var fault *f.Fault
	if errors.As(err, &fault) && fault.Code == "REPORT_DENIED" {
		_, err = u.checkedRows(h, read)
	}
	return err
}

func (u *inquiry) checkedRows(h header, actions ...string) ([]r.Member, error) {
	for _, action := range actions {
		if err := u.require(action, reference(h.q)); err != nil {
			return nil, err
		}
	}
	if h.size == 0 {
		return nil, u.checkEmptyScopes(h, actions)
	}
	rows, err := u.tx.Query(u.ctx, `SELECT person_id,person_name,person_number,employment_id,assignment_id,coalesce(adopted_bu::text,''),bu_code,
		term_version,founding_action,founding_revision,source_kind,coalesce(service_record::text,''),coalesce(service_revision::text,''),coalesce(service_version::text,''),
		coalesce(area_id::text,''),coalesce(area_name,''),coalesce(area_version::text,''),coalesce(area_record::text,''),coalesce(area_revision::text,''),
		coalesce(subarea_id::text,''),coalesce(subarea_name,''),coalesce(child_version::text,''),coalesce(child_record::text,''),coalesce(child_revision::text,'')
		FROM analytics.hr_report_member WHERE instance_id=$1 AND report_id=$2 ORDER BY ordinal`, u.instance, h.ID)
	if err != nil {
		return nil, err
	}
	members, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m r.Member, e error) {
		e = row.Scan(&m.Person, &m.Name, &m.Number, &m.Employment, &m.Assignment, &m.BU, &m.BUCode, &m.TermVersion, &m.Action, &m.TermRevision,
			&m.Kind, &m.Record, &m.Revision, &m.Version, &m.Area, &m.AreaName, &m.AreaVersion, &m.AreaRecord, &m.AreaRevision, &m.Subarea, &m.SubareaName, &m.ChildVersion, &m.ChildRecord, &m.ChildRevision)
		return
	})
	if err != nil {
		return nil, err
	}
	if len(members) != h.size {
		return nil, errors.New("incomplete HR report original")
	}
	for _, m := range members {
		for _, action := range actions {
			ok, e := u.visible(action, h.q, m)
			if e != nil {
				return nil, e
			}
			if !ok {
				return nil, denied()
			}
		}
	}
	return members, nil
}
func (s *Store) Original(ctx context.Context, c f.Credentials, id string, withDetails bool, assignment string) (r.Snapshot, error) {
	if !f.ValidID(id) || assignment != "" && !f.ValidID(assignment) {
		return r.Snapshot{}, missing()
	}
	return run(ctx, s, c, false, func(u *inquiry) (r.Snapshot, error) {
		action := summary
		if withDetails {
			action = detail
		}
		// Opening an original requires both purposes, before resolving an identifier.
		for _, purpose := range []string{original, action} {
			if err := u.require(purpose, ""); err != nil {
				return r.Snapshot{}, err
			}
		}
		h, err := u.load(id, false)
		if err != nil {
			return r.Snapshot{}, unreadableOriginal(err)
		}
		rows, err := u.checkedRows(h, original, action)
		if err != nil {
			return r.Snapshot{}, err
		}
		if assignment != "" {
			idx := slices.IndexFunc(rows, func(m r.Member) bool { return m.Assignment == assignment })
			if idx < 0 {
				return r.Snapshot{}, missing()
			}
			rows = rows[idx : idx+1]
		}
		for i := range rows {
			rows[i].ReportDay = h.q.ReportDay
		}
		out := app.Summarize(h.q, rows, withDetails)
		out.Metric = h.metric
		return r.Snapshot{Receipt: h.Receipt, Result: out}, nil
	})
}

const csvVersion = "hr-service-csv-v1"

var csvFields = []string{"人员编号", "姓名", "人员原号", "工作关系原号", "任期原号", "任职业务管理单元", "服务范围", "子范围", "归属来源", "归属记录", "归属修订", "报告日期"}

func csvText(value string) string {
	first := strings.TrimLeftFunc(value, func(ch rune) bool { return unicode.IsSpace(ch) || unicode.IsControl(ch) })
	ch, _ := utf8.DecodeRuneInString(first)
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") || strings.ContainsRune("=+-@", ch) {
		return "'" + value
	}
	return value
}
func renderCSV(h header, rows []r.Member) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	if e := w.Write(csvFields); e != nil {
		return nil, e
	}
	kind := map[string]string{"employment": "工作关系", "assignment": "任职例外", "unregistered": "未登记"}
	for _, m := range rows {
		fields := []string{m.Number, m.Name, m.Person, m.Employment, m.Assignment, m.BUCode, m.AreaName, m.SubareaName, kind[m.Kind], m.Record, m.Revision, h.q.ReportDay}
		for i, v := range fields {
			fields[i] = csvText(v)
		}
		if e := w.Write(fields); e != nil {
			return nil, e
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
func (u *inquiry) exportReceipt(key string) (r.Export, error) {
	var out r.Export
	err := u.tx.QueryRow(u.ctx, `SELECT export_id,report_id,purpose,request_id FROM analytics.hr_report_export
		WHERE instance_id=$1 AND actor=$2 AND request_id=$3`, u.instance, u.guard.Principal().ID, key).Scan(&out.ID, &out.Snapshot, &out.Purpose, &out.Request)
	if err != nil {
		return out, err
	}
	h, err := u.load(out.Snapshot, false)
	if err != nil {
		return out, err
	}
	return out, u.checkReceipt(h, export, download)
}

func (s *Store) ResolveExport(ctx context.Context, c f.Credentials, key string) (r.Export, error) {
	if err := validRequest(key); err != nil {
		return r.Export{}, err
	}
	return run(ctx, s, c, false, func(u *inquiry) (r.Export, error) {
		result, err := u.exportReceipt(key)
		return result, missingOriginal(err)
	})
}

func (s *Store) Export(ctx context.Context, c f.Credentials, id, key string, in r.ExportInput) (r.Export, error) {
	if err := validRequest(key); err != nil {
		return r.Export{}, err
	}
	in.Purpose = strings.TrimSpace(in.Purpose)
	if !f.ValidID(id) || in.Purpose == "" || utf8.RuneCountInString(in.Purpose) > 160 {
		return r.Export{}, f.Fail(422, "REPORT_EXPORT", "请选择报告并填写导出用途")
	}
	return run(ctx, s, c, true, func(u *inquiry) (r.Export, error) {
		actor := u.guard.Principal().ID
		if err := dbtx.Lock(u.ctx, "hr-report-export/"+u.instance+"/"+actor+"/"+key); err != nil {
			return r.Export{}, err
		}
		if err := u.requireOpenRequest("export", key); err != nil {
			return r.Export{}, err
		}
		out, err := u.exportReceipt(key)
		if err == nil {
			if out.Snapshot != id || out.Purpose != in.Purpose {
				return r.Export{}, requestConflict()
			}
			return out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return out, err
		}
		if err := u.require(export, ""); err != nil {
			return r.Export{}, err
		}
		h, err := u.load(id, false)
		if err != nil {
			return r.Export{}, unreadableOriginal(err)
		}
		rows, err := u.checkedRows(h, export)
		if err != nil {
			return r.Export{}, err
		}
		data, err := renderCSV(h, rows)
		if err != nil {
			return out, err
		}
		digest := sha256.Sum256(data)
		out = r.Export{ID: f.NewID(), Snapshot: id, Request: key, Purpose: in.Purpose}
		_, err = u.tx.Exec(u.ctx, `INSERT INTO analytics.hr_report_export(instance_id,export_id,actor,request_id,report_id,purpose,format_version,content_digest) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, u.instance, out.ID, actor, key, id, in.Purpose, csvVersion, digest[:])
		if err == nil {
			err = u.guard.RecordExport(u.ctx, out.ID, export, "hr-service-report", csvFields, len(rows))
		}
		return out, err
	})
}
func (s *Store) Download(ctx context.Context, c f.Credentials, id string) ([]byte, error) {
	if !f.ValidID(id) {
		return nil, missing()
	}
	return run(ctx, s, c, false, func(u *inquiry) ([]byte, error) {
		if err := u.require(download, ""); err != nil {
			return nil, err
		}
		var snapshot, format string
		var digest []byte
		err := u.tx.QueryRow(u.ctx, `SELECT report_id,format_version,content_digest FROM analytics.hr_report_export WHERE instance_id=$1 AND export_id=$2`, u.instance, id).Scan(&snapshot, &format, &digest)
		if err != nil {
			return nil, unreadableOriginal(err)
		}
		h, err := u.load(snapshot, false)
		if err != nil {
			return nil, unreadableOriginal(err)
		}
		rows, err := u.checkedRows(h, download)
		if err != nil {
			return nil, err
		}
		data, err := renderCSV(h, rows)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		if format != csvVersion || !bytes.Equal(sum[:], digest) {
			return nil, errors.New("report file original does not match")
		}
		return data, nil
	})
}
