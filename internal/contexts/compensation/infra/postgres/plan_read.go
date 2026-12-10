package postgres

import (
	"context"
	"encoding/json"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	app "chnhcm.local/chnhcm/internal/contexts/compensation/application"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"time"
)

func (u *unit) planOptions(ctx context.Context, fields []string) (c.PlanOptions, bool, error) {
	out := c.PlanOptions{ScopeDimensions: []string{}, Units: map[string]string{}}
	for _, f := range []string{"MONTH", "YEAR", "DAY", "HOUR", "ONCE"} {
		out.Units[f], _ = d.FrequencyUnit(f)
	}
	if has(fields, "scope") {
		for _, dim := range []string{"legalEntity", "jobFamily", "grade"} {
			g, err := u.decision(ctx, sourcePermission(dim), nil)
			if err != nil {
				return out, false, err
			}
			if g.Allowed && has(g.ReadFields, "name") {
				out.ScopeDimensions = append(out.ScopeDimensions, dim)
			}
		}
		ok, err := access.HRServiceCatalogAllowed(ctx, u.guard, u.enterprise.ID, access.HRServiceCatalogRead)
		if err != nil {
			return out, false, err
		}
		if ok {
			out.ScopeDimensions = append(out.ScopeDimensions, cfg.HRServiceArea, cfg.HRServiceSubarea)
		}
	}
	if !has(fields, "rates") {
		return out, false, nil
	}
	g, err := u.decision(ctx, "graderate.reference", nil)
	return out, g.Allowed && planRateFields(g.ReadFields), err
}

func planWriteFields(read, write []string, canReference bool) []string {
	fields := visibleWrites(read, write)
	return slices.DeleteFunc(fields, func(key string) bool {
		return key == "rates" && !canReference || key == "percentage" && !has(read, "amount")
	})
}

func (s *Store) PlanContext(ctx context.Context, cred foundation.Credentials) (out c.PlanContext, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		read, e := u.requireObjectRead(ctx, planCommands)
		if e != nil {
			return e
		}
		grant, e := u.require(ctx, "compplan.create", nil)
		if e != nil {
			return e
		}
		var canReference bool
		out.PlanOptions, canReference, e = u.planOptions(ctx, visibleWrites(read.ReadFields, grant.WriteFields))
		if e != nil {
			return e
		}
		out.Writable = maintenanceFields(planWriteFields(read.ReadFields, grant.WriteFields, canReference), "CREATE", true)
		out.DefaultDate = foundation.DefaultEffectiveDate
		return nil
	})
	return
}

type planListRow struct {
	id, head, code, source, until, status string
	record                                d.Record[d.PlanTerms]
	fields                                []string
}

// Filtering, ordering, counts and navigation all consume the same projected columns.
func (s *Store) visiblePlans(ctx context.Context, u *unit, q c.RateQuery) ([]planListRow, []string, error) {
	if e := u.sourceEntry(ctx, "compplan"); e != nil {
		return nil, nil, e
	}
	base, e := u.decision(ctx, "compplan.read", nil)
	if e != nil {
		return nil, nil, e
	}
	rows, e := u.tx.Query(ctx, `SELECT h.id::text,h.head::text,h.code,coalesce(pub.id,CASE WHEN NOT p.active THEN h.head END)::text,p.record_id::text,p.revision::text,p.start_date::text,p.name,coalesce(p.until_date::text,''),
	CASE WHEN p.start_date>$3 THEN 'FUTURE' WHEN p.active AND p.valid_period @> $3::date THEN 'ACTIVE' ELSE 'INACTIVE' END
	FROM compensation.plan h JOIN LATERAL (SELECT p.* FROM compensation.plan_period p WHERE p.instance_id=h.instance_id AND p.plan_id=h.id
	ORDER BY (p.start_date <= $3::date) DESC, CASE WHEN p.start_date <= $3::date THEN p.start_date END DESC, p.start_date LIMIT 1) p ON true
	LEFT JOIN compensation.plan_version pub ON (pub.instance_id,pub.plan_id,pub.record_id,pub.revision)=(p.instance_id,p.plan_id,p.record_id,p.revision) AND pub.action<>'DELETE'
	WHERE h.instance_id=$1 AND h.enterprise_id=$2`, s.Instance, u.enterprise.ID, u.today)
	if e != nil {
		return nil, nil, e
	}
	found, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (x planListRow, err error) {
		err = row.Scan(&x.id, &x.head, &x.code, &x.source, &x.record.ID, &x.record.Revision, &x.record.Start, &x.record.Data.Name, &x.until, &x.status)
		return
	})
	if e != nil {
		return nil, nil, e
	}
	fields := slices.Clone(base.ReadFields)
	var visible []planListRow
	query := strings.ToLower(strings.TrimSpace(q.Q))
	for _, x := range found {
		read, e := u.sourceRead(ctx, u.sourceFact("compplan", x.id, x.record.Start, x.source, x.record.ID, x.record.Revision), false)
		if e != nil {
			return nil, nil, e
		}
		if !read.Allowed {
			continue
		}
		x.fields = read.ReadFields
		fields = includeFields(fields, x.fields)
		if !has(x.fields, "code") {
			x.code = ""
		}
		if q.Status != "" && (!has(x.fields, "status") || x.status != q.Status) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(x.code), query) && !(has(x.fields, "name") && strings.Contains(strings.ToLower(x.record.Data.Name), query)) {
			continue
		}
		visible = append(visible, x)
	}
	if q.Status != "" && !has(fields, "status") {
		return nil, nil, denied()
	}
	slices.SortFunc(visible, func(a, b planListRow) int {
		if cmp := strings.Compare(a.code, b.code); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.id, b.id)
	})
	return visible, fields, nil
}

func (s *Store) NavigatePlan(ctx context.Context, cred foundation.Credentials, id, direction string, q c.RateQuery) (out c.PlanNavigation, err error) {
	offset, ok := map[string]int{"current": 0, "next": 1, "previous": -1}[direction]
	if !ok {
		return out, d.Invalid("direction", "请选择有效的浏览方向")
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		found, _, e := s.visiblePlans(ctx, u, q)
		if e != nil {
			return e
		}
		index := slices.IndexFunc(found, func(x planListRow) bool { return x.id == id })
		if index < 0 {
			return foundation.Fail(409, "M09_PLAN_OUTSIDE_QUERY", "当前记录不在查询结果中")
		}
		pos := index + offset
		if pos >= 0 && pos < len(found) {
			out.Target, out.Position, out.Count = &found[pos].id, pos+1, len(found)
			if pos > 0 {
				out.Previous = &found[pos-1].id
			}
			if pos+1 < len(found) {
				out.Next = &found[pos+1].id
			}
		}
		return nil
	})
	return
}

func (s *Store) ListPlans(ctx context.Context, cred foundation.Credentials, q c.RateQuery) (out c.PlanList, err error) {
	out.Items = []c.Plan{}
	if q.Page < 1 || q.Size < 1 || q.Size > 100 || q.Page > 1000000 {
		return out, d.Invalid("page", "页码或每页条数无效")
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		found, fields, e := s.visiblePlans(ctx, u, q)
		if e != nil {
			return e
		}
		create, e := u.decision(ctx, "compplan.create", nil)
		if e != nil {
			return e
		}
		out.Today, out.Create, out.Readable, out.Total = u.today, create.Allowed, fields, len(found)
		for _, x := range found[min((q.Page-1)*q.Size, len(found)):min(q.Page*q.Size, len(found))] {
			var raw []byte
			e = u.tx.QueryRow(ctx, `SELECT compensation.plan_record(r) FROM compensation.plan_revision r WHERE instance_id=$1 AND plan_id=$2 AND record_id=$3 AND revision=$4`, s.Instance, x.id, x.record.ID, x.record.Revision).Scan(&raw)
			if e != nil {
				return e
			}
			if e = json.Unmarshal(raw, &x.record); e != nil {
				return e
			}
			record, e := s.projectPlan(ctx, u, x.id, planView{fields: x.fields}, x.record, x.until, u.today, planList)
			if e != nil {
				return e
			}
			if has(x.fields, "status") {
				record.Status = x.status
			}
			out.Items = append(out.Items, c.Plan{ID: x.id, Version: x.head, Code: x.code, Record: record})
		}
		return nil
	})
	return
}
func (s *Store) ReadPlan(ctx context.Context, cred foundation.Credentials, id, record string) (out c.PlanDetail, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "compplan"); e != nil {
			return e
		}
		state, e := s.loadPlan(ctx, u, id, false)
		if e != nil {
			return e
		}
		pos := state.Records.MaintenanceIndex(u.today)
		if record != "" {
			pos = slices.IndexFunc(state.Records, func(r d.Record[d.PlanTerms]) bool { return r.ID == record })
		}
		if pos < 0 || pos >= len(state.Records) {
			return unavailable()
		}
		r := state.Records[pos]
		read, e := u.requireRecord(ctx, "compplan", id, r.Start, r.ID, r.Revision, false)
		if e != nil {
			return e
		}
		v, e := u.planViewFields(ctx, read.ReadFields)
		if e != nil {
			return e
		}
		out.ID, out.Version, out.Today, out.Readable = id, state.Version, u.today, v.fields
		if has(v.fields, "code") {
			out.Code = state.Code
		}
		out.Record, e = s.projectPlan(ctx, u, id, v, r, state.Records.Period(pos).Until, r.Start, planMaintenance)
		if e != nil {
			return e
		}
		out.SelectedRecordIsFuture = has(v.fields, "effectiveDate") && r.Start > u.today
		out.Dates = []c.DateNode{}
		if has(v.fields, "effectiveDate") {
			for _, rr := range state.Records {
				out.Dates = append(out.Dates, c.DateNode{ID: rr.ID, Start: rr.Start, Active: has(v.fields, "status") && rr.Active})
			}
		}
		h, e := u.recordFields(ctx, "compplan", id, r.Start, r.ID, r.Revision, true)
		if e != nil {
			return e
		}
		out.History = h.Allowed
		var canReference bool
		out.PlanOptions, canReference, e = u.planOptions(ctx, v.fields)
		if e != nil {
			return e
		}
		out.Actions = map[string][]string{}
		out.Windows = map[string]c.Window{}
		for _, action := range app.RateActions {
			if action == "DELETE" && pos == 0 {
				continue
			}
			g, e := u.decision(ctx, "compplan."+strings.ToLower(action), nil)
			if e != nil {
				return e
			}
			if !g.Allowed {
				continue
			}
			fields := planWriteFields(v.fields, g.WriteFields, canReference)
			if out.Record.Scope != nil && out.Record.Scope.Restricted {
				fields = slices.DeleteFunc(fields, func(k string) bool { return k == "scope" })
			}
			out.Actions[action] = maintenanceFields(fields, action, r.Active)
			if action != "DELETE" {
				if has(v.fields, "effectiveDate") {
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

// PlanOnDate explains a caller-supplied business day without granting a maintenance context.
func (s *Store) PlanOnDate(ctx context.Context, cred foundation.Credentials, id, day string) (out c.Plan, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "compplan"); e != nil {
			return e
		}
		if !foundation.ValidDate(day) {
			return d.Invalid("businessAt", "请提供有效的制度业务日")
		}
		state, e := s.loadPlan(ctx, u, id, false)
		if e != nil {
			return e
		}
		pos := state.Records.ApplicableAt(day)
		probe := pos
		if probe < 0 {
			probe = state.Records.MaintenanceIndex(day)
		}
		r := state.Records[probe]
		read, e := u.requireRecord(ctx, "compplan", id, day, r.ID, r.Revision, false)
		if e != nil {
			return e
		}
		if !has(read.ReadFields, "effectiveDate") {
			return denied()
		}
		v, e := u.planViewFields(ctx, read.ReadFields)
		if e != nil {
			return e
		}
		if pos < 0 {
			return foundation.Fail(404, "M09_NO_APPLICABLE_VERSION", "所查业务日没有适用版本")
		}
		out.ID, out.Version = id, state.Version
		if has(v.fields, "code") {
			out.Code = state.Code
		}
		out.Record, e = s.projectPlan(ctx, u, id, v, state.Records[pos], state.Records.Period(pos).Until, day, planDay)
		return e
	})
	return
}

func (s *Store) PlanHistory(ctx context.Context, cred foundation.Credentials, id, version string) (out []c.PlanChange, err error) {
	if !foundation.ValidID(id) || version != "" && !foundation.ValidID(version) {
		return nil, unavailable()
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "compplan"); e != nil {
			return e
		}
		rows, e := u.tx.Query(ctx, `SELECT h.id::text,h.action,h.recorded_at,coalesce(h.operator_name,h.operator_login,''),p.code,compensation.plan_record(a),compensation.plan_record(b),coalesce(h.until_date::text,''),coalesce(h.previous_until::text,'')
		FROM compensation.plan p JOIN compensation.plan_version h ON (p.instance_id,p.id)=(h.instance_id,h.plan_id)
		JOIN compensation.plan_revision a ON (a.instance_id,a.plan_id,a.record_id,a.revision)=(h.instance_id,h.plan_id,h.record_id,h.revision)
		LEFT JOIN compensation.plan_revision b ON (b.instance_id,b.plan_id,b.record_id,b.revision)=(h.instance_id,h.plan_id,h.previous_record_id,h.previous_revision)
		WHERE p.instance_id=$1 AND p.enterprise_id=$2 AND p.id=$3 AND ($4::text='' OR h.id::text=$4) ORDER BY h.recorded_at DESC,h.id`, s.Instance, u.enterprise.ID, id, version)
		if e != nil {
			return e
		}
		type entry struct {
			change           c.PlanChange
			after, before    []byte
			until, prevUntil string
		}
		var found []entry
		for rows.Next() {
			var v entry
			var recorded time.Time
			var actor string
			if e = rows.Scan(&v.change.Version, &v.change.Action, &recorded, &actor, &v.change.Code, &v.after, &v.before, &v.until, &v.prevUntil); e != nil {
				rows.Close()
				return e
			}
			v.change.RecordedAt = recorded.UTC().Format(time.RFC3339Nano)
			v.change.Operator = actor
			found = append(found, v)
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return e
		}
		if len(found) == 0 {
			return unavailable()
		}
		for _, x := range found {
			var selected d.Record[d.PlanTerms]
			if e = json.Unmarshal(x.after, &selected); e != nil {
				return e
			}
			read, e := u.requireRecord(ctx, "compplan", id, selected.Start, selected.ID, selected.Revision, true)
			if e != nil {
				return e
			}
			if !has(read.ReadFields, "code") {
				x.change.Code = ""
			}
			if !has(read.ReadFields, "operator") {
				x.change.Operator = ""
			}
			project := func(raw []byte, end string) (*c.PlanRecord, error) {
				if len(raw) == 0 {
					return nil, nil
				}
				var r d.Record[d.PlanTerms]
				if e := json.Unmarshal(raw, &r); e != nil {
					return nil, e
				}
				g, e := u.requireRecord(ctx, "compplan", id, r.Start, r.ID, r.Revision, true)
				if e != nil {
					return nil, e
				}
				v, e := u.planViewFields(ctx, g.ReadFields)
				if e != nil {
					return nil, e
				}
				p, e := s.projectPlan(ctx, u, id, v, r, end, r.Start, planOriginal)
				return &p, e
			}
			if x.change.Action != "DELETE" {
				x.change.After, e = project(x.after, x.until)
				if e != nil {
					return e
				}
			}
			x.change.Before, e = project(x.before, x.prevUntil)
			if e != nil {
				return e
			}
			out = append(out, x.change)
		}
		return nil
	})
	return
}

func (s *Store) RateCandidates(ctx context.Context, cred foundation.Credentials, day, query, currency, frequency string, limit int) (items []c.RateCandidate, err error) {
	items = []c.RateCandidate{}
	if !foundation.ValidDate(day) || limit < 1 || limit > 100 {
		return items, d.Invalid("businessAt", "请填写有效的适用日期和候选条数")
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		read, e := u.requireObjectRead(ctx, planCommands)
		if e != nil {
			return e
		}
		if !has(read.ReadFields, "components") || !has(read.ReadFields, "rates") {
			return denied()
		}
		allowed := false
		for _, op := range []string{"create", "add", "correct", "reactivate"} {
			g, e := u.decision(ctx, "compplan."+op, []string{"components", "rates"})
			if e != nil {
				return e
			}
			if g.Allowed {
				allowed = true
				break
			}
		}
		if !allowed {
			return denied()
		}
		ref, e := u.require(ctx, "graderate.reference", nil)
		if e != nil {
			return e
		}
		if !planRateFields(ref.ReadFields) {
			return denied()
		}
		rows, e := u.tx.Query(ctx, `SELECT r.id::text,r.grade_id::text,v.grade_name,v.grade_code,r.currency,r.frequency,r.unit,r.places,p.start_date::text,coalesce(p.until_date::text,'')
		FROM compensation.grade_rate r JOIN compensation.grade_rate_period p ON r.instance_id=p.instance_id AND r.id=p.rate_id
		JOIN compensation.grade_rate_revision v ON (v.instance_id,v.rate_id,v.record_id,v.revision)=(p.instance_id,p.rate_id,p.record_id,p.revision)
		WHERE r.instance_id=$1 AND r.enterprise_id=$2 AND p.active AND p.valid_period @> $3::date AND ($4='' OR strpos(lower((v.grade_code)||' '||(v.grade_name)),lower($4))>0) AND ($5='' OR r.currency=$5) AND ($6='' OR r.frequency=$6)
		ORDER BY v.grade_code,r.id LIMIT $7`, s.Instance, u.enterprise.ID, day, strings.TrimSpace(query), currency, frequency, limit)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var x c.RateCandidate
			if e = rows.Scan(&x.RateID, &x.GradeID, &x.Name, &x.Code, &x.Currency, &x.Frequency, &x.Unit, &x.Precision, &x.From, &x.Until); e != nil {
				return e
			}
			if !has(ref.ReadFields, "effectiveDate") {
				x.From, x.Until = "", ""
			}
			items = append(items, x)
		}
		return rows.Err()
	})
	return
}
func (s *Store) PlanApplicable(ctx context.Context, cred foundation.Credentials, id, day string, values map[string]string) (result c.Eligibility, err error) {
	result.Status, result.BusinessAt = "EXCLUDED", day
	if !foundation.ValidDate(day) {
		return result, d.Invalid("businessAt", "请填写有效的适用日期")
	}
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, "compplan"); e != nil {
			return e
		}
		st, e := s.loadPlan(ctx, u, id, false)
		if e != nil {
			return e
		}
		pos := st.Records.ApplicableAt(day)
		probe := st.Records.MaintenanceIndex(day)
		r := st.Records[probe]
		g, e := u.requireRecord(ctx, "compplan", id, day, r.ID, r.Revision, false)
		if e != nil {
			return e
		}
		if !has(g.ReadFields, "scope") {
			return denied()
		}
		if pos < 0 {
			return nil
		}
		p, e := s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, id, st.Records[pos].Data.ScopeVersion)
		if e != nil {
			return e
		}
		view, e := s.scopeView(ctx, u, p, false)
		if e != nil {
			return e
		}
		if view.Restricted {
			return denied()
		}
		result.UsesHRService = slices.ContainsFunc(p.Members, func(m cfg.Member) bool { return serviceDimension(m.Dimension) })
		decision := s.Scopes.Evaluate(p, values)
		result.Status, result.Applicable = decision.Status, decision.Status == "ELIGIBLE"
		result.ScopeVersion, result.MatchedGroups, result.Missing = p.Version, decision.MatchedGroups, decision.Missing
		if decision.Exclusion != nil {
			for _, m := range p.Members {
				if m.Choice == *decision.Exclusion {
					result.Exclusion = &c.ScopeMember{Dimension: m.Dimension, ID: m.ID, Name: m.Name, Exclude: true}
					break
				}
			}
		}
		return nil
	})
	return
}
