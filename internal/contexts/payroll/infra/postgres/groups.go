package postgres

import (
	"bytes"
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
func setupWrite[T any](ctx context.Context, s *Store, cred f.Credentials, key, op, assignment string, input any, write func(context.Context, *unit, string) (T, string, error)) (out T, err error) {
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
		if assignment != "" {
			if _, e = s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, assignment, u.today, u.today, false); e != nil {
				return e
			}
			if _, e = u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+s.Instance+"/"+assignment); e != nil {
				return e
			}
		}
		var prevOp, prevTarget string
		var hash []byte
		e = u.tx.QueryRow(ctx, `SELECT operation,target::text,digest,result FROM payroll.setup_receipt
 WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&prevOp, &prevTarget, &hash, &out)
		if e == nil {
			if op != prevOp || assignment != "" && assignment != prevTarget || !bytes.Equal(hash, digest[:]) {
				return conflict("该申请号已用于其他办理")
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		revision := f.NewID()
		var target string
		out, target, e = write(ctx, u, revision)
		if e != nil {
			return e
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.setup_receipt(instance_id,subject_id,request_id,operation,target,revision,digest,result,operator_name)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.Instance, u.subject, key, op, target, revision, digest[:], out, u.operator)
		return e
	})
	return
}

const calendarQuery = `SELECT c.id::text,to_char(p.month,'YYYY-MM'),r.basis,cardinality(r.days),p.id::text,
 r.revision::text,c.group_id::text,r.group_revision::text,r.pay_date::text,r.adjustment,r.days::text[],r.deleted
 FROM payroll.member_calendar c JOIN payroll.pay_period p ON (p.instance_id,p.id)=(c.instance_id,c.period_id)
 JOIN payroll.calendar_revision r ON (r.instance_id,r.calendar_id)=(c.instance_id,c.id)`

func scanCalendar(row pgx.Row) (v p.MemberCalendar, err error) {
	err = row.Scan(&v.ID, &v.Month, &v.Basis, &v.Denominator, &v.Period, &v.Revision, &v.Group, &v.GroupRevision, &v.PayDate, &v.Adjustment, &v.Days, &v.Deleted)
	return
}

const setupHistory = `SELECT operation,target::text,CASE WHEN operation='calendar' THEN result->>'revision' ELSE revision::text END,operator_name,recorded_at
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
	err = s.within(ctx, cred, "setup", func(ctx context.Context, u *unit) error {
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
	return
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
			rows, e := u.tx.Query(ctx, "SELECT details FROM payroll.membership_revision WHERE instance_id=$1 AND assignment_id=$2 ORDER BY ordinal DESC", s.Instance, assignment)
			if e != nil {
				return e
			}
			out.Memberships, e = pgx.CollectRows(rows, pgx.RowTo[p.Membership])
			if e != nil {
				return e
			}
		}
		rows, e := u.tx.Query(ctx, "SELECT details FROM payroll.group_revision WHERE instance_id=$1 ORDER BY ordinal DESC", s.Instance)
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
		rows, e = u.tx.Query(ctx, setupHistory+" AND NOT coalesce((result->>'unchanged')::boolean,false) AND (operation IN ('calendar','group') OR operation='definition' AND $3 OR operation='membership' AND target=nullif($2,'')::uuid) ORDER BY recorded_at DESC", s.Instance, assignment, u.access.Configure)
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
	return
}

func textField(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit
}
func (s *Store) groupAt(ctx context.Context, u *unit, id, day string) (v p.Group, err error) {
	err = u.tx.QueryRow(ctx, "SELECT details FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND period @> $3::date", s.Instance, id, day).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		err = field("groupId", day+" 起缺少有效工资组")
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
	rows, err := u.tx.Query(ctx, `SELECT details,lower(period * daterange($3,$4,'[)'))::text,upper(period * daterange($3,$4,'[)'))::text
 FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND period && daterange($3,$4,'[)') ORDER BY lower(period)`, s.Instance, group, span.From, span.Until)
	if err != nil {
		return
	}
	windows, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (w groupWindow, e error) {
		e = r.Scan(&w.group, &w.span.From, &w.span.Until)
		return
	})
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
		err = field("groupId", next+" 起缺少有效工资组")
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
			return v, "", field("name", "请输入工资组名称和编号")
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
				return v, "", conflict("新工资组没有前版")
			}
			id = f.NewID()
			tag, e := u.tx.Exec(ctx, "INSERT INTO payroll.pay_group VALUES($1,$2,$3) ON CONFLICT(instance_id,code) DO NOTHING", s.Instance, id, in.Code)
			if e != nil {
				return v, "", e
			}
			if tag.RowsAffected() == 0 {
				return v, "", field("code", "工资组编号已使用")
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
				return v, "", conflict("工资组已变化，请重新核对")
			}
			if code != in.Code {
				return v, "", field("code", "工资组编号须与原记录一致")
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
			e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.membership_period WHERE instance_id=$1 AND period && daterange($3,nullif($4,'')::date,'[)') AND details->'shares' @> jsonb_build_array(jsonb_build_object('groupId',$2::text)))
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
			if in.Eligibility != "" && in.Eligibility != "REGULAR" && in.Eligibility != "BASE_ONLY" {
				return v, "", field("eligibility", "请选择项目资格组")
			}
			if v.Eligibility == "" {
				v.Eligibility = "REGULAR"
			}

		}
		v.ID, v.Revision = id, revision
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.group_revision(instance_id,group_id,effective_date,revision,deleted,details,definition_revision,employer_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.Instance, id, in.From, revision, in.Delete, v, v.DefinitionRevision, v.Employer)
		if e == nil {
			_, e = u.tx.Exec(ctx, `UPDATE payroll.trial SET status='STALE' WHERE instance_id=$1 AND status='READY' AND EXISTS
 (SELECT FROM jsonb_array_elements(result->'lines') l WHERE l#>>'{member,group,id}'=$2 AND daterange((l->>'from')::date,(l->>'until')::date,'[)') && daterange($3,nullif($4,'')::date,'[)'))`, s.Instance, id, in.From, until)
		}
		return v, id, e
	})
}

func (s *Store) PublishCalendar(ctx context.Context, cred f.Credentials, key string, in p.CalendarInput) (p.MemberCalendar, error) {
	return setupWrite(ctx, s, cred, key, "calendar", "", in, func(ctx context.Context, u *unit, revision string) (v p.MemberCalendar, target string, err error) {
		if !f.ValidID(in.Group) {
			return v, "", field("groupId", "请选择工资组")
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
		if !in.Delete && prev.ID != "" && !prev.Deleted && prev.Basis == v.Basis && slices.Equal(prev.Days, v.Days) && prev.PayDate == v.PayDate && prev.Adjustment == v.Adjustment {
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
		if e == nil && prev.ID != "" {
			_, e = u.tx.Exec(ctx, `UPDATE payroll.trial SET status='STALE' WHERE instance_id=$1 AND period_id=$2 AND status='READY' AND EXISTS(SELECT FROM jsonb_array_elements(result->'lines') l WHERE l#>>'{member,calendar,id}'=$3)`, s.Instance, period.ID, v.ID)
		}
		return v, v.ID, e
	})
}

var percentPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,2})(\.[0-9]{1,4})?$`)

func shareTotal(shares []p.Share) (*big.Rat, error) {
	total := new(big.Rat)
	seen := map[string]bool{}
	if len(shares) == 0 {
		return nil, field("shares", "请选择工资组")
	}
	for _, v := range shares {
		if !f.ValidID(v.Group) || seen[v.Group] {
			return nil, field("shares", "工资组无效或重复")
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

func (s *Store) AssignGroup(ctx context.Context, cred f.Credentials, id, key string, in p.MembershipInput) (p.Membership, error) {
	return setupWrite(ctx, s, cred, key, "membership", id, in, func(ctx context.Context, u *unit, revision string) (v p.Membership, target string, err error) {
		if !f.ValidDate(in.From) {
			return v, "", field("from", "请选择归组生效日期")
		}
		if !textField(in.Basis, 500) {
			return v, "", field("basis", "请填写本次归组的聘用或调动依据")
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
		if head != "" && !sameDay && in.From != term.From && !strings.HasSuffix(in.From, "-01") {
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
			// M10 records the selected payer. M04 supplies this post's actual BU and location.
			legal, e := s.payerForAssignment(ctx, u, term, group.Employer, span)
			if e != nil {
				return v, "", e
			}
			v.Shares = append(v.Shares, p.AssignedShare{Share: share, GroupRevision: group.Revision, Employer: group.Employer, Legal: legal})
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.membership_revision(instance_id,assignment_id,purpose,person_id,assignment_source,effective_date,revision,details)
 VALUES($1,$2,'REGULAR',$3,$4,$5,$6,$7)`, s.Instance, id, term.Person, term.Source, in.From, revision, v)
		if e == nil {
			e = s.markAffected(ctx, u, id, span)
		}
		return v, id, e
	})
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
			facts, e := s.Purposes.CheckPurpose(ctx, u.cred, payer, org.PurposeCheck{Period: f.Period{From: day, Until: end}, Role: "payroll", BU: state.BU, Location: state.Location})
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
	e := u.tx.QueryRow(ctx, "SELECT (details->>'payDay')::int FROM payroll.group_revision WHERE instance_id=$1 AND revision=$2", s.Instance, cal.GroupRevision).Scan(&payDay)
	return payDay == group.PayDay, e
}

func (s *Store) memberWindows(ctx context.Context, u *unit, id, periodID string, span f.Period) ([]memberWindow, error) {
	rows, e := u.tx.Query(ctx, `SELECT details,lower(period * daterange($3,$4,'[)'))::text,upper(period * daterange($3,$4,'[)'))::text
 FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2 AND purpose='REGULAR' AND period && daterange($3,$4,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	type record struct {
		m    p.Membership
		span f.Period
	}
	recs, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v record, err error) {
		err = r.Scan(&v.m, &v.span.From, &v.span.Until)
		return
	})
	if e != nil {
		return nil, e
	}
	result := []memberWindow{}
	next := span.From
	for _, r := range recs {
		if r.span.From != next {
			return nil, conflict(next + " 起缺少任职计薪归属")
		}
		next = r.span.Until
		total := new(big.Rat)
		for _, a := range r.m.Shares {
			n, ok := new(big.Rat).SetString(a.Percent)
			if !ok {
				return nil, invalid("归组比例无效")
			}
			total.Add(total, n)
			cal, e := scanCalendar(u.tx.QueryRow(ctx, calendarQuery+" WHERE c.instance_id=$1 AND c.group_id=$2 AND c.period_id=$3 AND c.run_type='REGULAR' ORDER BY r.ordinal DESC LIMIT 1", s.Instance, a.Group, periodID))
			if errors.Is(e, pgx.ErrNoRows) || e == nil && cal.Deleted {
				return nil, conflict(r.span.From + " 起缺少所选工资组的已发布日历")
			}
			if e != nil {
				return nil, e
			}
			windows, basis, days, e := s.calendarRules(ctx, u, a.Group, cal.Month)
			if e != nil {
				return nil, e
			}
			same, e := s.calendarPayDayMatches(ctx, u, cal, windows[len(windows)-1].group)
			if e != nil {
				return nil, e
			}
			if !same || basis != cal.Basis || !slices.Equal(days, cal.Days) {
				return nil, conflict("工资组的计薪或支付规则已变化，请重新发布本期日历")
			}
			for _, w := range windows {
				if !w.span.Overlaps(r.span) {
					continue
				}
				segment := f.Period{From: max(w.span.From, r.span.From), Until: min(w.span.Until, r.span.Until)}
				if a.Employer != w.group.Employer {
					return nil, conflict(segment.From + " 起支付主体已变化，请复核计薪归属")
				}
				result = append(result, memberWindow{segment, p.MemberBasis{Membership: r.m.Revision, Reason: r.m.Basis, AssignmentSource: r.m.Source, Group: w.group, Calendar: cal, Percent: a.Percent, Legal: a.Legal}})
			}
		}
		if total.Cmp(big.NewRat(100, 1)) != 0 {
			return nil, conflict(r.span.From + " 起本任职分配未达 100%")
		}
	}
	if next != span.Until {
		return nil, conflict(next + " 起缺少任职计薪归属")
	}
	return result, nil
}

type memberWindow struct {
	span  f.Period
	basis p.MemberBasis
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
