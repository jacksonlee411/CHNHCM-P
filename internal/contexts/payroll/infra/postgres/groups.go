package postgres

import (
	"bytes"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func field(name, msg string) error {
	return &f.Fault{Status: 422, Code: "M10_INPUT", Field: name, Message: msg}
}

// check the caller's current authority before replaying a committed command.
func setupWrite[T any](ctx context.Context, s *Store, cred f.Credentials, key, op, assignment string, input any, write func(context.Context, *unit, string) (T, string, error), deliver ...func(p.Membership) bool) (out T, err error) {
	if !f.ValidID(key) {
		return out, invalid("请使用有效申请号")
	}
	data, e := json.Marshal(input)
	if e != nil {
		return out, e
	}
	digest := sha256.Sum256(data)
	err = s.within(ctx, cred, op, func(ctx context.Context, u *unit) error {
		var targetGroup string
		switch v := input.(type) {
		case p.GroupInput:
			targetGroup = v.ID
		case p.CalendarInput:
			targetGroup = v.Group
		}
		action := map[string]string{"definition": "configure", "mapping": "configure", "membership": "assign", "calendar": "calendar", "group": "group"}[op]
		ok, e := u.permits(ctx, action, assignment, targetGroup)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
		var term st.PayAssignment
		if assignment != "" {
			if term, e = s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, assignment, u.today, u.today, false); e != nil {
				return e
			}
			if _, e = u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+s.Instance+"/"+assignment); e != nil {
				return e
			}
		}
		if op == "membership" {
			in, typed := any(input).(p.MembershipInput)
			if !typed || len(deliver) != 1 || deliver[0] == nil {
				return replayUnavailable()
			}
			reply, found, err := s.membershipReply(ctx, u, key, digest[:], term, in)
			if err != nil {
				return err
			}
			if found {
				u.replay = &membershipReplay{original: reply, term: term, deliver: deliver[0]}
				return nil
			}
		} else {
			var prevOp, prevTarget string
			var hash []byte
			e = u.tx.QueryRow(ctx, `SELECT operation,target::text,digest,
 CASE WHEN operation=$4 THEN payroll.setup_result(instance_id,subject_id,request_id) ELSE '{}'::jsonb END
 FROM payroll.setup_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key, op).Scan(&prevOp, &prevTarget, &hash, &out)
			if e == nil {
				if op != prevOp || assignment != "" && assignment != prevTarget || !bytes.Equal(hash, digest[:]) {
					return conflict("该申请号已用于其他办理")
				}
				return nil
			}
			if !errors.Is(e, pgx.ErrNoRows) {
				return e
			}
		}
		revision := f.NewID()
		var target string
		out, target, e = write(ctx, u, revision)
		if e != nil {
			return e
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.setup_receipt(instance_id,subject_id,request_id,operation,target,revision,digest,operator_name,
 group_result,membership_result,calendar_result,definition_result,mapping_result,calendar_unchanged,definition_expected,definition_rule_present,mapping_item_present)
 SELECT $1,$2,$3,$4,$5,$6,$7,$9,
 CASE WHEN $4='group' THEN rev END, CASE WHEN $4='membership' THEN rev END, CASE WHEN $4='calendar' THEN rev END,
 CASE WHEN $4='definition' THEN rev END, CASE WHEN $4='mapping' THEN rev END, ($8::jsonb->>'unchanged')::boolean,CASE WHEN $4='definition' THEN ($8::jsonb->>'expectedVersion')::uuid END,
 CASE WHEN $4='definition' THEN $8::jsonb ? 'rule' END, CASE WHEN $4='mapping' THEN $8::jsonb ? 'item' END
 FROM (SELECT ($8::jsonb->>'revision')::uuid AS rev) original`, s.Instance, u.subject, key, op, target, revision, digest[:], out, u.operator)
		return e
	})
	return committedResult(out, err)
}

const calendarQuery = `SELECT c.id::text,to_char(p.month,'YYYY-MM'),r.basis,cardinality(r.days),p.id::text,
 r.revision::text,c.group_id::text,r.group_revision::text,r.pay_date::text,r.adjustment,r.days::text[],r.deleted,
 ARRAY(SELECT e.element_id::text FROM payroll.calculation_calendar_exclusion e
 WHERE (e.instance_id,e.calendar_revision)=(r.instance_id,r.revision) ORDER BY e.element_id)
 FROM payroll.member_calendar c JOIN payroll.pay_period p ON (p.instance_id,p.id)=(c.instance_id,c.period_id)
 JOIN payroll.calendar_revision r ON (r.instance_id,r.calendar_id)=(c.instance_id,c.id)`

func scanCalendar(row pgx.Row) (v p.MemberCalendar, err error) {
	err = row.Scan(&v.ID, &v.Month, &v.Basis, &v.Denominator, &v.Period, &v.Revision, &v.Group, &v.GroupRevision, &v.PayDate, &v.Adjustment, &v.Days, &v.Deleted, &v.ExcludedElements)
	return
}

const setupHistory = `SELECT operation,target::text,coalesce(calendar_result,revision)::text,operator_name,recorded_at
 FROM payroll.setup_receipt WHERE instance_id=$1`

func scanChange(r pgx.Row) (v p.SetupChange, err error) {
	var recorded time.Time
	err = r.Scan(&v.Operation, &v.Target, &v.Revision, &v.Operator, &recorded)
	v.RecordedAt = recorded.UTC().Format(time.RFC3339Nano)
	return
}
func (s *Store) SetupReceipt(ctx context.Context, cred f.Credentials, key string) (out p.SetupChange, err error) {
	if !f.ValidID(key) {
		return out, missing()
	}
	err = s.withinReceipt(ctx, cred, "setup", func(ctx context.Context, u *unit) error {
		v, e := scanChange(u.tx.QueryRow(ctx, setupHistory+" AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key))
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		action := map[string]string{"definition": "configure", "mapping": "configure", "membership": "assign", "calendar": "calendar", "group": "group"}[v.Operation]
		group := v.Target
		if v.Operation == "calendar" {
			if e = u.tx.QueryRow(ctx, "SELECT group_id::text FROM payroll.member_calendar WHERE instance_id=$1 AND id=$2", s.Instance, v.Target).Scan(&group); e != nil {
				return e
			}
		}
		ok, e := u.permits(ctx, action, v.Target, group)
		if e != nil {
			return e
		}
		if !ok {
			return missing()
		}
		if v.Operation == "membership" {
			if _, e = s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, v.Target, u.today, u.today, false); e != nil {
				return e
			}
		}
		out = v
		return nil
	})
	return committedResult(out, err)
}
func (s *Store) Setup(ctx context.Context, cred f.Credentials, assignment string) (out p.Setup, err error) {
	out.DefaultDate = f.DefaultEffectiveDate
	err = s.within(ctx, cred, "setup", func(ctx context.Context, u *unit) error {
		var err error
		out.CreateGroup, err = u.permits(ctx, "group", "", "")
		if err != nil {
			return err
		}
		out.ManageDefinitions = u.access.Configure
		out.EditableGroups = []string{}
		out.CalendarGroups = []string{}
		out.Definitions, err = s.definitions(ctx, u)
		if err != nil {
			return err
		}
		out.EligibilityChoices, err = s.eligibilityChoices(ctx, u)
		if err != nil {
			return err
		}
		out.Memberships = []p.Membership{}
		if assignment != "" {
			allowed, e := u.permits(ctx, "assign", assignment, "")
			if e != nil {
				return e
			}
			if !allowed {
				return missing()
			}
			term, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, assignment, u.today, u.today, false)
			if e != nil {
				return e
			}
			out.AssignmentFrom, out.Employer = term.From, term.Employer
			rows, e := u.tx.Query(ctx, "SELECT payroll.membership_original_value(instance_id,revision) FROM payroll.membership_revision WHERE instance_id=$1 AND assignment_id=$2 ORDER BY ordinal DESC", s.Instance, assignment)
			if e != nil {
				return e
			}
			out.Memberships, e = pgx.CollectRows(rows, pgx.RowTo[p.Membership])
			if e != nil {
				return e
			}
		}
		rows, e := u.tx.Query(ctx, "SELECT payroll.group_original_value(instance_id,revision) FROM payroll.group_revision WHERE instance_id=$1 ORDER BY ordinal DESC", s.Instance)
		if e != nil {
			return e
		}
		out.Groups, e = pgx.CollectRows(rows, pgx.RowTo[p.Group])
		if e != nil {
			return e
		}
		rows, e = u.tx.Query(ctx, calendarQuery+" WHERE c.instance_id=$1 ORDER BY r.ordinal DESC", s.Instance)
		if e != nil {
			return e
		}
		out.Calendars, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.MemberCalendar, error) { return scanCalendar(r) })
		if e != nil {
			return e
		}
		rows, e = u.tx.Query(ctx, setupHistory+" AND NOT coalesce(calendar_unchanged,false) AND (operation IN ('calendar','group') OR operation='definition' AND $3 OR operation='membership' AND target=nullif($2,'')::uuid) ORDER BY recorded_at DESC", s.Instance, assignment, u.access.Configure)
		if e != nil {
			return e
		}
		out.Changes, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.SetupChange, error) { return scanChange(r) })

		if e != nil {
			return e
		}
		visibleGroups := map[string]bool{}
		editableGroups := map[string]bool{}
		visibleCalendars := map[string]bool{}
		for _, group := range out.Groups {
			if _, ok := visibleGroups[group.ID]; ok {
				continue
			}
			g, e := u.permits(ctx, "group", "", group.ID)
			if e != nil {
				return e
			}
			c, e := u.permits(ctx, "calendar", "", group.ID)
			if e != nil {
				return e
			}
			if g {
				out.EditableGroups = append(out.EditableGroups, group.ID)
			}
			if c {
				out.CalendarGroups = append(out.CalendarGroups, group.ID)
			}
			editableGroups[group.ID] = g
			visibleGroups[group.ID] = g || c || assignment != "" && u.access.Assign
		}
		if !out.ManageDefinitions && !out.CreateGroup {
			out.Definitions = slices.DeleteFunc(out.Definitions, func(d p.Definition) bool {
				return !slices.ContainsFunc(out.Groups, func(g p.Group) bool { return visibleGroups[g.ID] && g.Definition == d.ID })
			})
		}
		out.Groups = slices.DeleteFunc(out.Groups, func(g p.Group) bool { return !visibleGroups[g.ID] })
		for _, cal := range out.Calendars {
			ok, e := u.permits(ctx, "calendar", "", cal.Group)
			if e != nil {
				return e
			}
			visibleCalendars[cal.ID] = ok
		}
		out.Calendars = slices.DeleteFunc(out.Calendars, func(c p.MemberCalendar) bool { return !visibleCalendars[c.ID] })
		out.Changes = slices.DeleteFunc(out.Changes, func(c p.SetupChange) bool {
			return c.Operation == "group" && !editableGroups[c.Target] || c.Operation == "calendar" && !visibleCalendars[c.Target]
		})

		return e
	})
	return committedResult(out, err)
}

func textField(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit
}
func (s *Store) groupAt(ctx context.Context, u *unit, id, day string) (v p.Group, err error) {
	err = u.tx.QueryRow(ctx, "SELECT payroll.group_original_value(instance_id,revision) FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND period @> $3::date", s.Instance, id, day).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		err = field("groupId", day+" 起缺少有效薪资组")
	}
	return
}

type groupWindow struct {
	group p.Group
	span  f.Period
}

// The calendar has one full-period denominator. Each dated group contributes its own pay days.
func (s *Store) calendarRules(ctx context.Context, u *unit, group, month string) (windows []groupWindow, basis string, days []string, err error) {
	span := monthPeriod(month)
	windows, err = s.groupWindows(ctx, u, group, span)
	if err != nil {
		return
	}
	next := span.From
	for _, w := range windows {
		if w.span.From != next {
			break
		}
		next = w.span.Until
		if basis == "" {
			basis = w.group.Basis
		} else if basis != w.group.Basis {
			basis = "MIXED"
		}
		var all []string
		all, err = d.MonthDays(month, w.group.Basis)
		if err != nil {
			return
		}
		for _, day := range all {
			if w.span.Includes(day) {
				days = append(days, day)
			}
		}
	}
	if next != span.Until {
		err = field("groupId", next+" 起缺少有效薪资组")
	}
	return
}

func (s *Store) SaveGroup(ctx context.Context, cred f.Credentials, key string, in p.GroupInput) (p.Group, error) {
	return setupWrite(ctx, s, cred, key, "group", "", in, func(ctx context.Context, u *unit, revision string) (v p.Group, target string, err error) {
		if !f.ValidDate(in.From) {
			return v, "", field("from", "请选择生效日期")
		}
		if in.Basis != "WEEKDAYS" && in.Basis != "CALENDAR" {
			return v, "", field("basis", "请选择折算规则")
		}
		if !textField(in.Name, 100) || !textField(in.Code, 40) {
			return v, "", field("name", "请输入薪资组名称和编号")
		}
		if !f.ValidID(in.Employer) {
			return v, "", field("employerId", "请选择支付主体")
		}
		if in.PayDay < 1 || in.PayDay > 31 {
			return v, "", field("payDay", "次月发薪日须介于 1 至 31")
		}
		id := in.ID
		var original p.Group
		if id == "" {
			if in.Delete || in.Expected != "" {
				return v, "", conflict("新薪资组没有前版")
			}
			id = f.NewID()
			tag, e := u.tx.Exec(ctx, "INSERT INTO payroll.pay_group VALUES($1,$2,$3) ON CONFLICT(instance_id,code) DO NOTHING", s.Instance, id, in.Code)
			if e != nil {
				return v, "", e
			}
			if tag.RowsAffected() == 0 {
				return v, "", field("code", "薪资组编号已使用")
			}
		} else {
			if !f.ValidID(id) {
				return v, "", missing()
			}
			var head, code string
			e := u.tx.QueryRow(ctx, `SELECT r.revision::text,g.code FROM payroll.pay_group g JOIN payroll.group_revision r ON (r.instance_id,r.group_id)=(g.instance_id,g.id)
 WHERE r.instance_id=$1 AND r.group_id=$2 ORDER BY r.ordinal DESC LIMIT 1`, s.Instance, id).Scan(&head, &code)
			if errors.Is(e, pgx.ErrNoRows) {
				return v, "", missing()
			}
			if e != nil {
				return v, "", e
			}
			if head != in.Expected {
				return v, "", conflict("薪资组已变化，请重新核对")
			}
			if code != in.Code {
				return v, "", field("code", "薪资组编号须与原记录一致")
			}
		}
		var until string
		e := u.tx.QueryRow(ctx, "SELECT coalesce(min(lower(period))::text,'') FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND lower(period)>$3", s.Instance, id, in.From).Scan(&until)
		if e != nil {
			return v, "", e
		}
		span := f.Period{From: in.From, Until: until}
		if in.Delete {
			original, e = s.groupAt(ctx, u, id, in.From)
			if e != nil {
				return v, "", e
			}
			if original.From != in.From {
				return v, "", conflict("请选择实际生效记录")
			}
			var used bool
			e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.membership_period m JOIN payroll.membership_share s USING(instance_id,revision) WHERE m.instance_id=$1 AND m.period && daterange($3,nullif($4,'')::date,'[)') AND s.group_id=$2::uuid)
 OR EXISTS(SELECT FROM payroll.member_calendar c JOIN payroll.pay_period m ON (m.instance_id,m.id)=(c.instance_id,c.period_id)
 WHERE c.instance_id=$1 AND c.group_id=$2::uuid AND daterange(m.month,(m.month+interval '1 month')::date,'[)') && daterange($3,nullif($4,'')::date,'[)')
 AND NOT (SELECT deleted FROM payroll.calendar_revision r WHERE (r.instance_id,r.calendar_id)=(c.instance_id,c.id) ORDER BY ordinal DESC LIMIT 1))`, s.Instance, id, in.From, until).Scan(&used)
			if e != nil {
				return v, "", e
			}
			if used {
				return v, "", conflict("所选生效记录仍有归组或已发布日历引用")
			}
			v = original
			v.Delete = true
			v.Expected = in.Expected
		} else {
			legal, e := s.Purposes.CheckPurpose(ctx, cred, in.Employer, org.PurposeCheck{Role: "payroll", BU: in.BU, Location: in.Location, Period: span})
			if e != nil {
				return v, "", e
			}
			v = p.Group{GroupInput: in, Legal: payerAdoptions(legal), EmployerName: legal[0].EntityName}
			definition, e := s.resolveDefinition(ctx, u, in.Definition, in.From)
			if e != nil {
				return v, "", e
			}
			v.Definition, v.DefinitionRevision, v.DefinitionName = definition.ID, definition.Revision, definition.Name
			if in.Eligibility == "" {
				v.Eligibility = regularEligibility
				if in.ID != "" {
					var prior string
					e = u.tx.QueryRow(ctx, "SELECT coalesce((SELECT o.eligibility FROM payroll.group_period p JOIN payroll.group_original o USING(instance_id,revision) WHERE p.instance_id=$1 AND p.group_id=$2 AND p.period @> $3::date),'')", s.Instance, id, in.From).Scan(&prior)
					if e != nil {
						return v, "", e
					}
					if prior != "" {
						v.Eligibility = prior
					}
				}
			} else if e = s.validateEligibility(ctx, u, in.Eligibility, in.From); e != nil {
				return v, "", e
			}

		}
		v.ID, v.Revision = id, revision
		_, e = u.tx.Exec(ctx, `WITH head AS (INSERT INTO payroll.group_revision(instance_id,group_id,effective_date,revision,deleted,definition_revision,employer_id)
 VALUES($1,$2,$3,$4,$5,$7,$8) RETURNING instance_id,revision) SELECT payroll.group_original_store(instance_id,revision,$6::jsonb) FROM head`, s.Instance, id, in.From, revision, in.Delete, v, v.DefinitionRevision, v.Employer)
		if e == nil {
			_, e = u.tx.Exec(ctx, `UPDATE payroll.trial SET status='STALE' WHERE instance_id=$1 AND status='READY' AND (
 EXISTS (SELECT FROM payroll.trial_attribution_segment a WHERE (a.instance_id,a.trial_id)=(payroll.trial.instance_id,payroll.trial.id)
    AND a.group_id=$2::uuid AND daterange(a."from",a.until,'[)') && daterange($3,nullif($4,'')::date,'[)'))
 OR EXISTS (SELECT FROM payroll.trial_earning_line l JOIN payroll.group_revision g ON (g.instance_id,g.revision)=(l.instance_id,l.member_group_revision)
    WHERE (l.instance_id,l.trial_id)=(payroll.trial.instance_id,payroll.trial.id) AND g.group_id=$2::uuid AND daterange(l."from",l.until,'[)') && daterange($3,nullif($4,'')::date,'[)')))`, s.Instance, id, in.From, until)
		}
		return v, id, e
	})
}

func (s *Store) PublishCalendar(ctx context.Context, cred f.Credentials, key string, in p.CalendarInput) (p.MemberCalendar, error) {
	return setupWrite(ctx, s, cred, key, "calendar", "", in, func(ctx context.Context, u *unit, revision string) (v p.MemberCalendar, target string, err error) {
		if !f.ValidID(in.Group) {
			return v, "", field("groupId", "请选择薪资组")
		}
		period, e := s.payPeriod(ctx, u, in.Month)
		if e != nil {
			return v, "", e
		}
		span := monthPeriod(in.Month)
		windows, basis, days, e := s.calendarRules(ctx, u, in.Group, in.Month)
		if e != nil {
			return v, "", e
		}
		group := windows[len(windows)-1].group
		prev, e := scanCalendar(u.tx.QueryRow(ctx, calendarQuery+" WHERE c.instance_id=$1 AND c.group_id=$2 AND c.period_id=$3 AND c.run_type='REGULAR' ORDER BY r.ordinal DESC LIMIT 1", s.Instance, in.Group, period.ID))
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return v, "", e
		}
		if in.Expected != prev.Revision {
			return v, "", conflict("日历已变化，请重新核对")
		}
		if in.Delete && (prev.ID == "" || prev.Deleted) {
			return v, "", conflict("请选择可删除的日历")
		}
		next, _ := time.Parse(time.DateOnly, span.Until)
		normal := next.AddDate(0, 0, min(group.PayDay, next.AddDate(0, 1, -1).Day())-1).Format(time.DateOnly)
		if in.PayDate == "" {
			in.PayDate = normal
		}
		if !f.ValidDate(in.PayDate) || in.PayDate < span.From {
			return v, "", field("payDate", "计划支付日无效")
		}
		if !in.Delete && (in.PayDate != normal || prev.ID != "" && !prev.Deleted && in.PayDate != prev.PayDate) && !textField(in.Adjustment, 500) {
			return v, "", field("adjustment", "请填写调整本期支付日的依据")
		}
		v = p.MemberCalendar{Calendar: p.Calendar{ID: prev.ID, Month: in.Month, Basis: basis, Denominator: len(days)}, Period: period.ID, Revision: revision, Group: in.Group, GroupRevision: group.Revision, PayDate: in.PayDate, Adjustment: in.Adjustment, Days: days}
		v.ExcludedElements = prev.ExcludedElements
		if !in.Delete && in.ExcludedElements != nil {
			excluded := slices.Sorted(slices.Values(*in.ExcludedElements))
			if len(slices.Compact(slices.Clone(excluded))) != len(excluded) {
				return v, "", field("excludedElements", "日历排除的工资项目不能重复")
			}
			if e = s.checkCalendarExclusions(ctx, u, windows, prev.ExcludedElements, excluded); e != nil {
				return v, "", e
			}
			v.ExcludedElements = excluded
		}
		if !in.Delete && prev.ID != "" && !prev.Deleted && prev.Basis == v.Basis && slices.Equal(prev.Days, v.Days) && prev.PayDate == v.PayDate && prev.Adjustment == v.Adjustment && slices.Equal(v.ExcludedElements, prev.ExcludedElements) {
			same, e := s.calendarPayDayMatches(ctx, u, prev, group)
			if e != nil {
				return v, "", e
			}
			if same {
				prev.Unchanged = true
				return prev, prev.ID, nil
			}
		}
		if in.Delete {
			v = prev
			v.Deleted = true
			v.Revision = revision
		}
		if v.ID == "" {
			v.ID = f.NewID()
			_, e = u.tx.Exec(ctx, "INSERT INTO payroll.member_calendar VALUES($1,$2,$3,$4,'REGULAR')", s.Instance, v.ID, in.Group, period.ID)
			if e != nil {
				return v, "", e
			}
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.calendar_revision(instance_id,calendar_id,revision,group_revision,deleted,basis,days,pay_date,adjustment)
 VALUES($1,$2,$3,$4,$5,$6,$7::text[]::date[],$8,$9)`, s.Instance, v.ID, revision, v.GroupRevision, v.Deleted, v.Basis, v.Days, v.PayDate, v.Adjustment)
		if e == nil && len(v.ExcludedElements) != 0 {
			_, e = u.tx.Exec(ctx, `INSERT INTO payroll.calculation_calendar_exclusion (instance_id,calendar_revision,element_id)
SELECT $1,$2,id::uuid FROM unnest($3::text[]) exclusions(id)`, s.Instance, revision, v.ExcludedElements)
		}
		if e == nil && prev.ID != "" {
			_, e = u.tx.Exec(ctx, `UPDATE payroll.trial SET status='STALE' WHERE instance_id=$1 AND period_id=$2 AND status='READY'
 AND CASE WHEN EXISTS(SELECT FROM payroll.trial_attribution_segment a WHERE (a.instance_id,a.trial_id)=(payroll.trial.instance_id,payroll.trial.id)) THEN
  EXISTS(SELECT FROM payroll.trial_attribution_segment a WHERE (a.instance_id,a.trial_id)=(payroll.trial.instance_id,payroll.trial.id) AND a.group_id=$4::uuid
    AND (a.bonus_grant_id IS NOT NULL OR NOT EXISTS(SELECT FROM payroll.trial_attribution_segment b WHERE (b.instance_id,b.trial_id)=(a.instance_id,a.trial_id) AND b.bonus_grant_id IS NOT NULL)))
 ELSE EXISTS(SELECT FROM payroll.trial_earning_line l JOIN payroll.calendar_revision c ON (c.instance_id,c.revision)=(l.instance_id,l.member_calendar_revision)
    WHERE (l.instance_id,l.trial_id)=(payroll.trial.instance_id,payroll.trial.id) AND c.calendar_id=$3::uuid) END`, s.Instance, period.ID, v.ID, in.Group)
		}
		return v, v.ID, e
	})
}

var percentPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,2})(\.[0-9]{1,4})?$`)

func shareTotal(shares []p.Share) (*big.Rat, error) {
	total := new(big.Rat)
	seen := map[string]bool{}
	if len(shares) == 0 {
		return nil, field("shares", "请选择薪资组")
	}
	for _, v := range shares {
		if !f.ValidID(v.Group) || seen[v.Group] {
			return nil, field("shares", "薪资组无效或重复")
		}
		seen[v.Group] = true
		if !percentPattern.MatchString(v.Percent) {
			return nil, field("percent", "分配比例最多四位小数")
		}
		n, _ := new(big.Rat).SetString(v.Percent)
		if n.Sign() <= 0 {
			return nil, field("percent", "分配比例须大于零")
		}
		total.Add(total, n)
	}
	if total.Cmp(big.NewRat(100, 1)) > 0 {
		return nil, field("percent", "同一任职、同一用途的分配合计超过 100%")
	}
	return total, nil
}

func (s *Store) AssignGroup(ctx context.Context, cred f.Credentials, id, key string, in p.MembershipInput, accept func(p.Membership) bool) error {
	if accept == nil {
		return replayUnavailable()
	}
	handed := false
	deliver := func(v p.Membership) bool { handed = accept(v); return handed }
	value, err := setupWrite(ctx, s, cred, key, "membership", id, in, func(ctx context.Context, u *unit, revision string) (v p.Membership, target string, err error) {
		if !f.ValidDate(in.From) {
			return v, "", field("from", "请选择归组生效日期")
		}
		if _, e := shareTotal(in.Shares); e != nil {
			return v, "", e
		}
		term, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, in.From, u.today, true)
		if e != nil {
			return v, "", e
		}
		if !term.Active {
			return v, "", field("from", "生效日须在实际任期内")
		}
		var head, until string
		var sameDay bool
		e = u.tx.QueryRow(ctx, `SELECT coalesce((SELECT revision::text FROM payroll.membership_revision WHERE instance_id=$1 AND assignment_id=$2 ORDER BY ordinal DESC LIMIT 1),''),
 coalesce(min(lower(period)) FILTER(WHERE lower(period)>$3)::text,''),coalesce(bool_or(lower(period)=$3),false) FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2`, s.Instance, id, in.From).Scan(&head, &until, &sameDay)
		if e != nil {
			return v, "", e
		}
		if in.Expected != head {
			return v, "", conflict("本任职的计薪分配已变化，请重新核对")
		}
		var prior p.Membership
		if head != "" {
			e = u.tx.QueryRow(ctx, "SELECT payroll.membership_original_value(instance_id,revision) FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2 AND purpose='REGULAR' AND period @> $3::date", s.Instance, id, in.From).Scan(&prior)
			if e != nil && !errors.Is(e, pgx.ErrNoRows) {
				return v, "", e
			}
		}
		if in.Correct && prior.Revision == "" {
			return v, "", field("from", "请选择已有计薪归属覆盖的实际更正日期")
		}
		if in.Basis == "" && (in.Correct || sameDay || sameAllocation(prior.Shares, in.Shares)) {
			in.Basis = prior.Basis
		}
		if !textField(in.Basis, 500) {
			return v, "", field("basis", "请填写本次归组的聘用或调动依据")
		}
		if head != "" && !in.Correct && !sameDay && in.From != term.From && !strings.HasSuffix(in.From, "-01") {
			return v, "", field("from", "后续转组从工资期首生效")
		}
		if term.Until != "" && (until == "" || term.Until < until) {
			until = term.Until
		}
		span := f.Period{From: in.From, Until: until}
		v = p.Membership{RecordNumber: term.RecordNumber, Revision: revision, Assignment: id, Source: term.Source, Basis: in.Basis, From: in.From}
		for _, share := range in.Shares {
			group, e := s.groupAt(ctx, u, share.Group, in.From)
			if e != nil {
				return v, "", e
			}
			switch share.Eligibility {
			case "":
				for _, old := range prior.Shares {
					if old.Group == share.Group {
						share.Eligibility = old.Eligibility
						break
					}
				}
			case "INHERIT":
				share.Eligibility = ""
			default:
				if e = s.validateEligibility(ctx, u, share.Eligibility, in.From); e != nil {
					return v, "", e
				}
			}
			// M10 records the selected payer. M04 supplies this post's actual BU and location.
			legal, e := s.payerForAssignment(ctx, u, term, group.Employer, span)
			if e != nil {
				return v, "", e
			}
			v.Shares = append(v.Shares, p.AssignedShare{Share: share, GroupRevision: group.Revision, Employer: group.Employer, Legal: legal})
		}
		_, e = u.tx.Exec(ctx, `WITH head AS (INSERT INTO payroll.membership_revision(instance_id,assignment_id,purpose,person_id,assignment_source,effective_date,revision)
 VALUES($1,$2,'REGULAR',$3,$4,$5,$6) RETURNING instance_id,revision) SELECT payroll.membership_original_store(instance_id,revision,$7::jsonb) FROM head`, s.Instance, id, term.Person, term.Source, in.From, revision, v)
		if e == nil {
			e = s.markAffected(ctx, u, id, span)
		}
		return v, id, e
	}, deliver)
	if err == nil && !handed && !deliver(value) {
		return replayUnavailable()
	}
	return err
}

// Eligibility changes do not change the appointment or transfer behind the allocation.
func sameAllocation(previous []p.AssignedShare, next []p.Share) bool {
	if len(previous) == 0 || len(previous) != len(next) {
		return false
	}
	previousPercent := make(map[string]*big.Rat, len(previous))
	for _, share := range previous {
		previousPercent[share.Group], _ = new(big.Rat).SetString(share.Percent)
	}
	for _, share := range next {
		percent, ok := new(big.Rat).SetString(share.Percent)
		prior := previousPercent[share.Group]
		if !ok || prior == nil || prior.Cmp(percent) != 0 {
			return false
		}
	}
	return true
}
func (s *Store) payerForAssignment(ctx context.Context, u *unit, term st.PayAssignment, payer string, span f.Period) (out []p.PayerAdoption, err error) {
	// Do not extend today's work location across a later dated transfer.
	for day := span.From; ; {
		state, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, term.Assignment, day, u.today, false)
		if e != nil {
			return nil, e
		}
		end := span.Until
		if state.NextChange > day && (end == "" || state.NextChange < end) {
			end = state.NextChange
		}
		if state.Active {
			facts, e := s.checkPaymentPurpose(ctx, u, payer, org.PurposeCheck{Period: f.Period{From: day, Until: end}, Role: "payroll", BU: state.BU, Location: state.Location})
			if e != nil {
				return nil, e
			}
			out = append(out, payerAdoptions(facts)...)
		}
		if end == span.Until {
			break
		}
		day = end
	}
	return
}

func (s *Store) calendarPayDayMatches(ctx context.Context, u *unit, cal p.MemberCalendar, group p.Group) (bool, error) {
	if cal.GroupRevision == group.Revision {
		return true, nil
	}
	var payDay int
	e := u.tx.QueryRow(ctx, "SELECT pay_day FROM payroll.group_original WHERE instance_id=$1 AND revision=$2", s.Instance, cal.GroupRevision).Scan(&payDay)
	return payDay == group.PayDay, e
}

func (s *Store) memberWindows(ctx context.Context, u *unit, id, periodID string, span f.Period) ([]memberWindow, error) {
	parts, err := s.allocationWindows(ctx, u, id, span)
	if err != nil {
		return nil, err
	}
	return s.membersWithCalendars(ctx, u, periodID, parts)
}

func (s *Store) membersWithCalendars(ctx context.Context, u *unit, periodID string, parts []memberWindow) ([]memberWindow, error) {
	calendars := make(map[string]p.MemberCalendar)
	for i := range parts {
		group := parts[i].basis.Group.ID
		cal, ok := calendars[group]
		if !ok && u.segment != nil && periodID == u.segment.period {
			cal, ok = u.segment.calendars[group]
			if ok && cal.Revision == "" {
				return nil, conflict("请重新核准成员日历")
			}
		}
		if !ok {
			var err error
			cal, err = scanCalendar(u.tx.QueryRow(ctx, calendarQuery+" WHERE c.instance_id=$1 AND c.group_id=$2 AND c.period_id=$3 AND c.run_type='REGULAR' ORDER BY r.ordinal DESC LIMIT 1", s.Instance, group, periodID))
			if errors.Is(err, pgx.ErrNoRows) || err == nil && cal.Deleted {
				return nil, conflict(parts[i].span.From + " 起缺少所选薪资组的已发布日历")
			}
			if err != nil {
				return nil, err
			}
			windows, basis, days, e := s.calendarRules(ctx, u, group, cal.Month)
			if e != nil {
				return nil, e
			}
			same, e := s.calendarPayDayMatches(ctx, u, cal, windows[len(windows)-1].group)
			if e != nil {
				return nil, e
			}
			if !same || basis != cal.Basis || !slices.Equal(days, cal.Days) {
				return nil, conflict("薪资组的计薪或支付规则已变化，请重新发布本期日历")
			}
			calendars[group] = cal
		}
		parts[i].basis.Calendar = cal
	}
	return parts, nil
}

type memberWindow struct {
	sharePosition       int
	shareLegal          []p.PayerAdoption
	override            string
	span                f.Period
	basis               p.MemberBasis
	calculationRevision string
}

func coveredDays(days []string, part f.Period) int {
	lo, _ := slices.BinarySearch(days, part.From)
	hi, _ := slices.BinarySearch(days, part.Until)
	return hi - lo
}

func payerAdoptions(sources []org.LegalAdoption) []p.PayerAdoption {
	out := make([]p.PayerAdoption, 0, len(sources))
	for _, v := range sources {
		out = append(out, p.PayerAdoption(v))
	}
	return out
}

// groupPurposeChecks repeats a legal-purpose check on behalf of the
// authenticated payroll operation. This still checks both the entity
// and each dated target against the caller's permissions.
type groupPurposeChecks interface {
	CheckGroupPurpose(context.Context, access.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error)
}

func (s *Store) checkPaymentPurpose(ctx context.Context, u *unit, payer string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
	if u.segment != nil {
		if reader, ok := s.Purposes.(groupPurposeChecks); ok {
			return reader.CheckGroupPurpose(ctx, u.guard, payer, in)
		}
	}
	return s.Purposes.CheckPurpose(ctx, u.cred, payer, in)
}
