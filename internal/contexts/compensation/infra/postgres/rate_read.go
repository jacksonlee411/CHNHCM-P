package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	app "chnhcm.local/chnhcm/internal/contexts/compensation/application"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"time"
)

type visibility struct {
	fields                                        []string
	gradeName, gradeCode, gradeHistory, gradeDate bool
}

func (u *unit) visibility(ctx context.Context, history bool) (visibility, error) {
	var v visibility
	read, err := u.requireRateRead(ctx)
	if err != nil {
		return v, err
	}
	v.fields = read.ReadFields
	if history {
		h, err := u.require(ctx, "graderate.history.read", nil)
		if err != nil {
			return v, err
		}
		v.fields = slices.DeleteFunc(slices.Clone(v.fields), func(field string) bool { return !has(h.ReadFields, field) })
	}
	if has(v.fields, "gradeId") {
		g, err := u.decision(ctx, "grade.read", nil)
		if err != nil {
			return v, err
		}
		v.gradeName = g.Allowed && has(g.ReadFields, "name")
		v.gradeCode = g.Allowed && has(g.ReadFields, "code")
		if v.gradeName {
			source, e := u.decision(ctx, "grade.history.read", nil)
			if e != nil {
				return v, e
			}
			v.gradeHistory = source.Allowed && has(source.ReadFields, "name")
		}
	}
	return v, nil
}
func (u *unit) rateView(ctx context.Context, fields []string, grade string, original d.GradeTerms, history bool) (visibility, error) {
	v := visibility{fields: fields}
	if !has(fields, "gradeId") {
		return v, nil
	}
	fact := u.sourceFact("grade", grade, original.BusinessAt, original.Source, original.Record, original.Revision)
	g, e := u.sourceRead(ctx, fact, history)
	if e != nil {
		return v, e
	}
	v.gradeName = has(g.ReadFields, "name")
	v.gradeCode = has(g.ReadFields, "code")
	if v.gradeName || v.gradeCode {
		h, e := u.sourceRead(ctx, fact, true)
		if e != nil {
			return v, e
		}
		v.gradeHistory = has(h.ReadFields, "name") || has(h.ReadFields, "code")
		v.gradeDate = has(h.ReadFields, "effectiveDate") && has(fields, "effectiveDate")
	}
	return v, nil
}
func (v visibility) value(key, value string) string {
	if has(v.fields, key) {
		return value
	}
	return ""
}
func lastApplicableDay(until, declaredEnd string) string {
	if until == "" {
		return declaredEnd
	}
	date, _ := time.Parse(time.DateOnly, until)
	return date.AddDate(0, 0, -1).Format(time.DateOnly)
}

func (v visibility) record(key d.RateKey, r d.Record[d.RateTerms], until string) c.RateRecord {
	a := r.Data.Amounts
	result := c.RateRecord{ID: r.ID, Revision: r.Revision, Start: v.value("effectiveDate", r.Start), ValidThrough: v.value("effectiveDate", r.ValidThrough), Until: v.value("effectiveDate", until), EndInclusive: v.value("effectiveDate", lastApplicableDay(until, r.ValidThrough)), Reason: v.value("reason", r.Reason), Operation: v.value("reason", r.Operation), Form: v.value("form", a.Form), Amount: v.value("amount", a.Amount), Minimum: v.value("minimum", a.Minimum), Guidance: v.value("guidance", a.Guidance), Maximum: v.value("maximum", a.Maximum)}
	if has(v.fields, "status") {
		result.Status = "ACTIVE"
		if !r.Active {
			result.Status = "INACTIVE"
		}
	}
	if v.gradeName || v.gradeCode {
		g := r.Data.Grade
		result.Grade = &c.GradeLabel{ID: key.GradeID}
		if v.gradeName {
			result.Grade.Name = g.Name
		}
		if v.gradeCode {
			result.Grade.Code = g.Code
		}
		if v.gradeHistory {
			result.Adopted = &c.Reference{Open: true, SourceVersion: g.Source, RecordID: g.Record, Revision: g.Revision}
			if v.gradeDate {
				result.Adopted.BusinessAt = g.BusinessAt
			}
		}
	}
	return result
}
func (v visibility) rate(s app.RateState, rec d.Record[d.RateTerms], until string) c.Rate {
	r := c.Rate{ID: s.ID, Version: s.Version, Currency: v.value("currency", s.Key.Currency), Frequency: v.value("frequency", s.Key.Frequency), Unit: v.value("unit", s.Key.Unit), Record: v.record(s.Key, rec, until)}
	if has(v.fields, "precision") {
		r.Precision = &s.Places
	}
	return r
}
func (s *Store) loadRate(ctx context.Context, u *unit, id string, lock bool) (app.RateState, error) {
	var state app.RateState
	if !foundation.ValidID(id) {
		return state, unavailable()
	}
	query := `SELECT id::text,enterprise_id::text,head::text,grade_id::text,currency,frequency,unit,places FROM compensation.grade_rate WHERE instance_id=$1 AND enterprise_id=$2 AND id=$3`
	if lock {
		query += " FOR UPDATE"
	}
	err := u.tx.QueryRow(ctx, query, s.Instance, u.enterprise.ID, id).Scan(&state.ID, &state.Enterprise, &state.Version, &state.Key.GradeID, &state.Key.Currency, &state.Key.Frequency, &state.Key.Unit, &state.Places)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, unavailable()
	}
	if err != nil {
		return state, err
	}
	rows, err := u.tx.Query(ctx, `SELECT compensation.grade_rate_record(r) FROM compensation.grade_rate_period p JOIN compensation.grade_rate_revision r USING(instance_id,rate_id,record_id,revision) WHERE p.instance_id=$1 AND p.rate_id=$2 ORDER BY p.start_date`, s.Instance, id)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var r d.Record[d.RateTerms]
		if err = rows.Scan(&raw); err != nil {
			return state, err
		}
		if err = json.Unmarshal(raw, &r); err != nil {
			return state, err
		}
		state.Records = append(state.Records, r)
	}
	if err = rows.Err(); err != nil {
		return state, err
	}
	if len(state.Records) == 0 {
		return state, unavailable()
	}
	return state, nil
}

func (s *Store) RateContext(ctx context.Context, cred foundation.Credentials) (out c.RateContext, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		v, e := u.visibility(ctx, false)
		if e != nil {
			return e
		}
		grant, e := u.require(ctx, "graderate.create", nil)
		if e != nil {
			return e
		}
		out.Units = map[string]string{}
		for _, frequency := range []string{"MONTH", "YEAR", "HOUR", "ONCE"} {
			out.Units[frequency], _ = d.FrequencyUnit(frequency)
		}
		if !v.gradeName {
			return denied()
		}
		out.DefaultDate, out.Writable = foundation.DefaultEffectiveDate, maintenanceFields(visibleWrites(v.fields, grant.WriteFields), "CREATE", true)
		return nil
	})
	return
}

func (s *Store) ListRates(ctx context.Context, cred foundation.Credentials, q c.RateQuery) (out c.RateList, err error) {
	out.Items = []c.Rate{}
	if q.Page < 1 || q.Size < 1 || q.Size > 100 || q.Page > 1000000 {
		return out, d.Invalid("page", "页码或每页条数无效")
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "graderate"); e != nil {
			return e
		}
		base, e := u.decision(ctx, "graderate.read", nil)
		if e != nil {
			return e
		}
		grade, e := u.decision(ctx, "grade.read", nil)
		if e != nil {
			return e
		}
		create, e := u.decision(ctx, "graderate.create", nil)
		if e != nil {
			return e
		}
		out.Create, out.Today = create.Allowed && has(base.ReadFields, "gradeId") && has(grade.ReadFields, "name"), u.today
		out.Readable = slices.Clone(base.ReadFields)
		if !has(grade.ReadFields, "name") && !has(grade.ReadFields, "code") {
			out.Readable = slices.DeleteFunc(out.Readable, func(key string) bool { return key == "gradeId" })
		}
		if q.GradeID != "" && !foundation.ValidID(q.GradeID) {
			return d.Invalid("gradeId", "请选择有效职级")
		}
		rows, e := u.tx.Query(ctx, `SELECT r.id::text,r.head::text,r.grade_id::text,r.currency,r.frequency,r.unit,r.places,coalesce(pub.id,CASE WHEN NOT p.active THEN r.head END)::text,p.record_id::text,p.revision::text,p.start_date::text,
		v.form,v.grade_business_at::text,v.grade_source_version::text,v.grade_record_id::text,v.grade_revision::text,v.grade_name,v.grade_code,coalesce(p.until_date::text,''),
		CASE WHEN p.start_date>$3 THEN 'FUTURE' WHEN p.active AND p.valid_period @> $3::date THEN 'ACTIVE' ELSE 'INACTIVE' END
		FROM compensation.grade_rate r JOIN LATERAL (SELECT p.* FROM compensation.grade_rate_period p WHERE p.instance_id=r.instance_id AND p.rate_id=r.id ORDER BY (p.start_date <= $3::date) DESC, CASE WHEN p.start_date <= $3::date THEN p.start_date END DESC, p.start_date LIMIT 1) p ON true
		JOIN compensation.grade_rate_revision v ON (v.instance_id,v.rate_id,v.record_id,v.revision)=(p.instance_id,p.rate_id,p.record_id,p.revision)
		LEFT JOIN compensation.grade_rate_version pub ON (pub.instance_id,pub.rate_id,pub.record_id,pub.revision)=(p.instance_id,p.rate_id,p.record_id,p.revision) AND pub.action<>'DELETE'
		WHERE r.instance_id=$1 AND r.enterprise_id=$2 ORDER BY r.id`, s.Instance, u.enterprise.ID, u.today)
		if e != nil {
			return e
		}
		type entry struct {
			state                 app.RateState
			rec                   d.Record[d.RateTerms]
			source, until, status string
		}
		entries, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (x entry, err error) {
			k, g := &x.state.Key, &x.rec.Data.Grade
			err = r.Scan(&x.state.ID, &x.state.Version, &k.GradeID, &k.Currency, &k.Frequency, &k.Unit, &x.state.Places, &x.source, &x.rec.ID, &x.rec.Revision, &x.rec.Start, &x.rec.Data.Amounts.Form, &g.BusinessAt, &g.Source, &g.Record, &g.Revision, &g.Name, &g.Code, &x.until, &x.status)
			return
		})
		if e != nil {
			return e
		}
		query := strings.ToLower(strings.TrimSpace(q.Q))
		for _, x := range entries {
			g, e := u.sourceRead(ctx, u.sourceFact("graderate", x.state.ID, x.rec.Start, x.source, x.rec.ID, x.rec.Revision), false)
			if e != nil {
				return e
			}
			if !g.Allowed {
				continue
			}
			v, e := u.rateView(ctx, g.ReadFields, x.state.Key.GradeID, x.rec.Data.Grade, false)
			if e != nil {
				return e
			}
			fields := slices.Clone(v.fields)
			if !v.gradeName && !v.gradeCode {
				fields = slices.DeleteFunc(fields, func(key string) bool { return key == "gradeId" })
			}
			out.Readable = includeFields(out.Readable, fields)
			rate := v.rate(x.state, x.rec, x.until)
			if has(fields, "status") {
				rate.Record.Status = x.status
			}
			if q.Status != "" && rate.Record.Status != q.Status || q.Currency != "" && rate.Currency != q.Currency || q.Frequency != "" && rate.Frequency != q.Frequency || q.Form != "" && rate.Record.Form != q.Form {
				continue
			}
			if q.GradeID != "" && (!(v.gradeName || v.gradeCode) || q.GradeID != x.state.Key.GradeID) {
				continue
			}
			if query != "" && !(v.gradeName && strings.Contains(strings.ToLower(x.rec.Data.Grade.Name), query) || v.gradeCode && strings.Contains(strings.ToLower(x.rec.Data.Grade.Code), query)) {
				continue
			}
			out.Total++
			if out.Total > (q.Page-1)*q.Size && out.Total <= q.Page*q.Size {
				var raw []byte
				e = u.tx.QueryRow(ctx, `SELECT compensation.grade_rate_record(r) FROM compensation.grade_rate_revision r WHERE instance_id=$1 AND rate_id=$2 AND record_id=$3 AND revision=$4`, s.Instance, x.state.ID, x.rec.ID, x.rec.Revision).Scan(&raw)
				if e != nil {
					return e
				}
				if e = json.Unmarshal(raw, &x.rec); e != nil {
					return e
				}
				rate = v.rate(x.state, x.rec, x.until)
				if has(fields, "status") {
					rate.Record.Status = x.status
				}
				out.Items = append(out.Items, rate)
			}
		}
		for _, filter := range []struct{ key, value string }{{"gradeId", q.GradeID}, {"currency", q.Currency}, {"frequency", q.Frequency}, {"form", q.Form}, {"status", q.Status}} {
			if filter.value != "" && !has(out.Readable, filter.key) {
				return denied()
			}
		}
		return nil
	})
	return
}

func (s *Store) ReadRate(ctx context.Context, cred foundation.Credentials, id, record string) (out c.RateDetail, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "graderate"); e != nil {
			return e
		}
		state, e := s.loadRate(ctx, u, id, false)
		if e != nil {
			return e
		}
		pos := state.Records.MaintenanceIndex(u.today)
		if record != "" {
			pos = slices.IndexFunc(state.Records, func(r d.Record[d.RateTerms]) bool { return r.ID == record })
		}
		if pos < 0 {
			return unavailable()
		}
		r := state.Records[pos]
		read, e := u.requireRecord(ctx, "graderate", id, r.Start, r.ID, r.Revision, false)
		if e != nil {
			return e
		}
		v, e := u.rateView(ctx, read.ReadFields, state.Key.GradeID, r.Data.Grade, false)
		if e != nil {
			return e
		}
		out.Rate = v.rate(state, r, state.Records.Period(pos).Until)
		out.Today = u.today
		out.Dates = []c.DateNode{}
		if has(v.fields, "effectiveDate") {
			for _, item := range state.Records {
				out.Dates = append(out.Dates, c.DateNode{ID: item.ID, Start: item.Start, Active: has(v.fields, "status") && item.Active})
			}
		}
		h, e := u.recordFields(ctx, "graderate", id, r.Start, r.ID, r.Revision, true)
		if e != nil {
			return e
		}
		out.History = h.Allowed
		out.Actions = map[string][]string{}
		out.Windows = map[string]c.Window{}
		for _, action := range app.RateActions {
			if action == "DELETE" && pos == 0 {
				continue
			}
			grant, e := u.decision(ctx, "graderate."+strings.ToLower(action), nil)
			if e != nil {
				return e
			}
			if grant.Allowed {
				out.Actions[action] = maintenanceFields(visibleWrites(v.fields, grant.WriteFields), action, r.Active)
				if has(v.fields, "effectiveDate") && action != "DELETE" {
					out.Windows[action] = app.MaintenanceWindow(state.Records, pos, action, u.today, u.enterprise.ValidFrom)
				}
			}
		}
		if _, canDelete := out.Actions["DELETE"]; canDelete && has(v.fields, "effectiveDate") {
			if prev := state.Records.ApplicableAfterDelete(pos); prev != nil {
				out.AfterDeleteRecordID = prev.ID
			}
		}
		return nil
	})
	return
}

func (s *Store) RateOnDate(ctx context.Context, cred foundation.Credentials, id, day string) (out c.Rate, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "graderate"); e != nil {
			return e
		}
		if !foundation.ValidDate(day) {
			return d.Invalid("businessAt", "请提供有效的制度业务日")
		}
		state, e := s.loadRate(ctx, u, id, false)
		if e != nil {
			return e
		}
		i := state.Records.ApplicableAt(day)
		probe := i
		if probe < 0 {
			probe = state.Records.MaintenanceIndex(day)
		}
		r := state.Records[probe]
		read, e := u.requireRecord(ctx, "graderate", id, day, r.ID, r.Revision, false)
		if e != nil {
			return e
		}
		if !has(read.ReadFields, "effectiveDate") {
			return denied()
		}
		v, e := u.rateView(ctx, read.ReadFields, state.Key.GradeID, r.Data.Grade, false)
		if e != nil {
			return e
		}
		if i < 0 {
			return foundation.Fail(404, "M09_NO_APPLICABLE_VERSION", "所查业务日没有适用版本")
		}
		out = v.rate(state, state.Records[i], state.Records.Period(i).Until)
		return nil
	})
	return
}

func (s *Store) RateHistory(ctx context.Context, cred foundation.Credentials, id, version string) (out []c.Change, err error) {
	out = []c.Change{}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "graderate"); e != nil {
			return e
		}
		if !foundation.ValidID(id) || version != "" && !foundation.ValidID(version) {
			return unavailable()
		}
		rows, e := u.tx.Query(ctx, `SELECT h.id::text,coalesce(h.predecessor::text,''),h.action,h.recorded_at,coalesce(h.operator_name,h.operator_login,''),r.grade_id::text,r.currency,r.frequency,r.unit,r.places,compensation.grade_rate_record(a),compensation.grade_rate_record(b),coalesce(h.until_date::text,''),coalesce(h.previous_until::text,'')
		FROM compensation.grade_rate r JOIN compensation.grade_rate_version h ON r.instance_id=h.instance_id AND r.id=h.rate_id
		JOIN compensation.grade_rate_revision a ON (a.instance_id,a.rate_id,a.record_id,a.revision)=(h.instance_id,h.rate_id,h.record_id,h.revision)
		LEFT JOIN compensation.grade_rate_revision b ON (b.instance_id,b.rate_id,b.record_id,b.revision)=(h.instance_id,h.rate_id,h.previous_record_id,h.previous_revision)
		WHERE r.instance_id=$1 AND r.enterprise_id=$2 AND r.id=$3 AND ($4::uuid IS NULL OR h.id=$4)
		ORDER BY h.recorded_at DESC,h.id`, s.Instance, u.enterprise.ID, id, optional(version))
		if e != nil {
			return e
		}
		type entry struct {
			change           c.Change
			key              d.RateKey
			recorded         time.Time
			op, end, prevEnd string
			places           int
			after, before    []byte
		}
		entries, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (x entry, err error) {
			err = r.Scan(&x.change.Version, &x.change.Previous, &x.change.Action, &x.recorded, &x.op, &x.key.GradeID, &x.key.Currency, &x.key.Frequency, &x.key.Unit, &x.places, &x.after, &x.before, &x.end, &x.prevEnd)
			return
		})
		if e != nil {
			return e
		}
		for _, x := range entries {
			change, key := x.change, x.key
			var selected d.Record[d.RateTerms]
			if e = json.Unmarshal(x.after, &selected); e != nil {
				return e
			}
			read, e := u.requireRecord(ctx, "graderate", id, selected.Start, selected.ID, selected.Revision, true)
			if e != nil {
				return e
			}
			v := visibility{fields: read.ReadFields}
			change.Currency, change.Frequency, change.Unit = v.value("currency", key.Currency), v.value("frequency", key.Frequency), v.value("unit", key.Unit)
			if has(v.fields, "precision") {
				change.Precision = &x.places
			}
			change.RecordedAt = x.recorded.UTC().Format(time.RFC3339Nano)
			if has(v.fields, "operator") {
				change.Operator = x.op
			}
			project := func(raw []byte, until string) (*c.RateRecord, error) {
				if raw == nil {
					return nil, nil
				}
				var fact d.Record[d.RateTerms]
				if e := json.Unmarshal(raw, &fact); e != nil {
					return nil, e
				}
				read, e := u.requireRecord(ctx, "graderate", id, fact.Start, fact.ID, fact.Revision, true)
				if e != nil {
					return nil, e
				}
				view, e := u.rateView(ctx, read.ReadFields, key.GradeID, fact.Data.Grade, true)
				if e != nil {
					return nil, e
				}
				rec := view.record(key, fact, until)
				return &rec, nil
			}
			if change.Action != "DELETE" {
				if change.After, e = project(x.after, x.end); e != nil {
					return e
				}
			}
			if change.Before, e = project(x.before, x.prevEnd); e != nil {
				return e
			}
			out = append(out, change)
		}
		if len(out) == 0 {
			return unavailable()
		}
		return nil
	})
	return
}

func (s *Store) Menu(ctx context.Context, cred foundation.Credentials) (out c.MenuAccess, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		var e error
		out.GradeRates, e = access.PaySourceEntry(ctx, u.guard, u.enterprise.ID, "graderate")
		if e != nil {
			return e
		}
		out.Plans, e = access.PaySourceEntry(ctx, u.guard, u.enterprise.ID, "compplan")
		if e != nil {
			return e
		}
		out.Raise, e = u.raiseAllowed(ctx, "read")
		if e != nil {
			return e
		}
		out.RaiseManage, e = u.raiseAllowed(ctx, "manage")
		if e != nil {
			return e
		}
		budget, e := u.raiseAllowed(ctx, "budget")
		if e != nil {
			return e
		}
		out.RaiseManage = out.Raise && out.RaiseManage && budget
		out.Bonus, e = u.bonusAllowed(ctx, "read")
		if e != nil {
			return e
		}
		out.BonusManage, e = u.bonusAllowed(ctx, "manage")
		if e != nil {
			return e
		}
		plan, e := u.decision(ctx, "compplan.read", nil)

		out.Recommendations = plan.Allowed && has(plan.ReadFields, "name") && has(plan.ReadFields, "scope")
		return e
	})
	return
}

func visibleWrites(readable, writable []string) []string {
	fields := []string{}
	for _, field := range writable {
		if field != "reason" && has(readable, field) {
			fields = append(fields, field)
		}
	}
	return fields
}

// The start and end share the date grant. A legacy inactive row is a boundary,
// so correcting that row can only move its start.
func maintenanceFields(fields []string, action string, active bool) []string {
	if action == "DELETE" {
		return []string{}
	}
	if action == "CORRECT" && !active {
		if has(fields, "effectiveDate") {
			return []string{"effectiveDate"}
		}
		return []string{}
	}
	if has(fields, "effectiveDate") {
		fields = append(fields, "validThrough")
	}
	return fields
}
