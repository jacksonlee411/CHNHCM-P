package postgres

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type InputPolicyScope struct {
	f.Period
	a.PayrollAttribution
}

// InputPolicy is supplied by the composition root. It decides on facts
// resolved by M10 in the same transaction, including dated original scopes.
type InputPolicy struct {
	Entry         func(context.Context, a.Guard, string, string, string) (a.Decision, error)
	Candidate     func(context.Context, a.Guard, string, string, InputPolicyFact) (a.Decision, error)
	PreviewSubmit func(context.Context, a.Guard, string, string, InputPolicyFact, []string) (a.Decision, error)
	Decide        func(context.Context, a.Guard, string, string, string, InputPolicyFact, *InputPolicyFact, []string) (a.Decision, error)
}

type InputPolicyFact struct {
	Input p.OnceInput
	Span  f.Period
	Scope []InputPolicyScope
}

func inputPolicyFact(record onceInputRecord) InputPolicyFact {
	value := InputPolicyFact{Input: record.OnceInput, Span: record.window, Scope: make([]InputPolicyScope, 0, len(record.scope))}
	for _, actual := range record.scope {
		value.Scope = append(value.Scope, InputPolicyScope{Period: actual.Period, PayrollAttribution: actual.PayrollAttribution})
	}
	return value
}

func (s *Store) inputEntry(ctx context.Context, u *unit, action string) (bool, error) {
	if s.InputPolicy.Entry == nil {
		return false, nil
	}
	d, err := s.InputPolicy.Entry(ctx, u.guard, s.Instance, u.enterprise, action)
	return d.Allowed, err
}

func (s *Store) authorizeInput(ctx context.Context, u *unit, operation string, old *onceInputRecord, record onceInputRecord, fields []string) (p.OnceInput, error) {
	if s.InputPolicy.Decide == nil {
		return p.OnceInput{}, forbidden()
	}
	value := inputPolicyFact(record)
	action, err := s.decideInputChange(ctx, u, operation, value, old, record.priorEffect, fields)
	if err != nil {
		return p.OnceInput{}, err
	}
	if !action.Allowed {
		if operation == "read" {
			return p.OnceInput{}, missing()
		}
		return p.OnceInput{}, forbidden()
	}
	read := action
	if operation != "read" {
		read, err = s.InputPolicy.Decide(ctx, u.guard, s.Instance, u.enterprise, "read", value, nil, nil)
		if err != nil {
			return p.OnceInput{}, err
		}
		if !read.Allowed {
			return p.OnceInput{ID: record.ID, Revision: record.Revision, Withdrawn: record.Withdrawn}, nil
		}
	}
	visible := projectOnceInput(record.OnceInput, read.ReadFields)
	if err := s.projectUnitProgram(ctx, u, record, &visible); err != nil {
		return p.OnceInput{}, err
	}
	if visible.Predecessor == "" {
		return visible, nil
	}
	if old == nil || old.Revision != visible.Predecessor {
		previous, err := s.onceInputRecord(ctx, u, record.ID, visible.Predecessor)
		if err != nil {
			return p.OnceInput{}, err
		}
		old = &previous
	}
	previousRead, err := s.InputPolicy.Decide(ctx, u.guard, s.Instance, u.enterprise, "read", inputPolicyFact(*old), nil, nil)
	if err != nil && !hidden(err) {
		return p.OnceInput{}, err
	}
	if err != nil || !previousRead.Allowed {
		visible.Predecessor = ""
	}
	return visible, nil
}

func projectOnceInput(input p.OnceInput, fields []string) p.OnceInput {
	if !slices.Contains(fields, "inputTarget") {
		input.Target = p.OnceInputTarget{}
		input.CalendarRevision, input.OverrideTarget, input.StopUntil = "", "", ""
	}
	if !slices.Contains(fields, "inputOperation") {
		input.Directive, input.Operator = "", ""
	}
	if input.Value != nil {
		value := *input.Value
		if !slices.Contains(fields, "inputAmount") {
			value.Amount = ""
		}
		if !slices.Contains(fields, "inputRate") {
			value.Rate = ""
		}
		if !slices.Contains(fields, "quantity") {
			value.Units = ""
		}
		if !slices.Contains(fields, "inputUnit") {
			value.Unit = ""
		}
		if value == (p.OnceInputValue{}) {
			input.Value = nil
		} else {
			input.Value = &value
		}
	}
	return input
}

func (s *Store) onceInputCommand(ctx context.Context, cred f.Credentials, key string, in onceInputCommand) (out p.OnceInput, err error) {
	err = s.within(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		allowed, err := s.inputEntry(ctx, u, in.Operation)
		if err != nil {
			return err
		}
		if !allowed {
			return forbidden()
		}
		out, err = s.saveOnceInputCommand(ctx, u, key, in, func(ctx context.Context, operation string, old *onceInputRecord, record onceInputRecord, fields []string) (p.OnceInput, error) {
			return s.authorizeInput(ctx, u, operation, old, record, fields)
		})
		return err
	})
	return committedResult(out, err)
}

func (s *Store) SubmitOnceInput(ctx context.Context, cred f.Credentials, key string, in p.OnceInputSubmission) (p.OnceInput, error) {
	return s.onceInputCommand(ctx, cred, key, submitOnceInputCommand(in))
}

func (s *Store) CorrectOnceInput(ctx context.Context, cred f.Credentials, id, key string, in p.OnceInputCorrection) (p.OnceInput, error) {
	return s.onceInputCommand(ctx, cred, key, onceInputCommand{Operation: "correct", ID: id, Expected: in.Expected, Data: in.OnceInputData})
}

func (s *Store) WithdrawOnceInput(ctx context.Context, cred f.Credentials, id, key, expected string) (p.OnceInput, error) {
	return s.onceInputCommand(ctx, cred, key, onceInputCommand{Operation: "withdraw", ID: id, Expected: expected})
}

func (s *Store) OnceInputRevision(ctx context.Context, cred f.Credentials, id, revision string) (out p.OnceInput, err error) {
	if !f.ValidID(id) || !f.ValidID(revision) {
		return out, missing()
	}
	err = s.within(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		record, err := s.onceInputRecord(ctx, u, id, revision)
		if err != nil {
			return err
		}
		out, err = s.authorizeInput(ctx, u, "read", nil, record, nil)
		return err
	})
	return committedResult(out, err)
}

func (s *Store) OnceInputReceipt(ctx context.Context, cred f.Credentials, operation, request string) (out p.OnceInput, err error) {
	if !f.ValidID(request) || operation != "submit" && operation != "correct" && operation != "withdraw" {
		return out, missing()
	}
	err = s.withinReceipt(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		var id, revision string
		e := u.tx.QueryRow(ctx, `SELECT input_id::text,revision::text FROM payroll.once_input_receipt
WHERE instance_id=$1 AND subject_id=$2 AND operation=$3 AND request_id=$4`, s.Instance, u.subject, operation, request).Scan(&id, &revision)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		record, e := s.onceInputRecord(ctx, u, id, revision)
		if e != nil {
			return e
		}
		out, e = s.authorizeInput(ctx, u, "read", nil, record, nil)
		return e
	})
	return committedResult(out, err)
}

func (s *Store) OnceInputs(ctx context.Context, cred f.Credentials, query p.OnceInputQuery) (out p.OnceInputs, err error) {
	for _, id := range []string{query.Input, query.Period, query.Assignment, query.Calendar, query.Element} {
		if id != "" && !f.ValidID(id) {
			return out, invalid("请选择实际筛选项目")
		}
	}
	err = s.within(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		allowed, e := s.inputEntry(ctx, u, "read")
		if e != nil {
			return e
		}
		if !allowed {
			return forbidden()
		}
		rows, e := u.tx.Query(ctx, `SELECT input_id::text,revision::text FROM payroll.once_input_current
WHERE instance_id=$1 AND ($2='' OR period_id=nullif($2,'')::uuid) AND ($3='' OR assignment_id=nullif($3,'')::uuid)
  AND ($4='' OR calendar_id=nullif($4,'')::uuid) AND ($5='' OR element_id=nullif($5,'')::uuid)
  AND ($6='' OR input_id=nullif($6,'')::uuid)
ORDER BY input_id`, s.Instance, query.Period, query.Assignment, query.Calendar, query.Element, query.Input)
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ids [2]string, err error) {
			err = row.Scan(&ids[0], &ids[1])
			return
		})
		if e != nil {
			return e
		}
		filterByTarget := query.Period != "" || query.Assignment != "" || query.Calendar != "" || query.Element != ""
		visible := make([]p.OnceInput, 0)
		records := make(map[string]onceInputRecord)
		for _, keys := range ids {
			record, e := s.onceInputRecord(ctx, u, keys[0], keys[1])
			if e != nil {
				return e
			}
			item, e := s.authorizeInput(ctx, u, "read", nil, record, nil)
			if hidden(e) {
				continue
			}
			if e != nil {
				return e
			}
			// The SQL filter narrows candidates only. A hidden target cannot
			// match a target filter or affect the resulting page counts.
			if filterByTarget && item.Target.Assignment == "" {
				continue
			}
			records[record.ID] = record
			visible = append(visible, item)
		}
		// Sort on readable dates. Equal or hidden dates retain input ID order.
		slices.SortStableFunc(visible, func(a, b p.OnceInput) int {
			return strings.Compare(b.Target.BusinessAt, a.Target.BusinessAt)
		})
		out.Total = len(visible)
		out.Items, out.Page = inputPage(visible, query.Page, query.Size)
		var assignments []string
		var indexes []int
		for i, item := range out.Items {
			if !item.Withdrawn && item.Target.Assignment != "" && item.Directive != "" {
				assignments = append(assignments, item.Target.Assignment)
				indexes = append(indexes, i)
			}
		}
		order, e := s.inputReadOrder(ctx, u, assignments)
		if e != nil {
			return e
		}
		for _, pos := range order {
			item := &out.Items[indexes[pos]]
			item.Actions, e = s.onceInputActions(ctx, u, records[item.ID], *item)
			if e != nil {
				return e
			}
		}
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) onceInputActions(ctx context.Context, u *unit, record onceInputRecord, visible p.OnceInput) ([]string, error) {
	if record.Withdrawn || visible.Target.Assignment == "" || visible.Directive == "" || s.InputPolicy.Decide == nil {
		return nil, nil
	}
	fact := inputPolicyFact(record)
	var actions []string
	cal, err := s.priorInputCalendar(ctx, u, record)
	if err != nil {
		return nil, err
	}
	effect, err := s.currentInputEffect(ctx, u, record, cal)
	if inputTargetUnavailable(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	src := inputCorrectionSource{original: record, visible: visible, effect: effect}
	if !src.partialValue() {
		move, err := s.decideInputChange(ctx, u, "correct", fact, &record, effect, []string{"inputTarget"})
		if err != nil {
			return nil, err
		}
		if move.Allowed {
			actions = append(actions, "correct")
		}
	}
	if len(actions) == 0 && (record.Directive == "ZERO" || visible.Value != nil) {
		allowed, err := s.canCorrectInputInPlace(ctx, u, src)
		if err != nil {
			return nil, err
		}
		if allowed {
			actions = append(actions, "correct")
		}
	}
	withdraw, err := s.decideInputChange(ctx, u, "withdraw", fact, &record, effect, nil)
	if err != nil {
		return nil, err
	}
	if withdraw.Allowed {
		actions = append(actions, "withdraw")
	}
	return actions, nil
}

// With no target change available, resolve the same real position as a
// draft. A STOP change needs a new span or end date, and ZERO can become
// an ADD here only if the operator can supply its entire new value.
func (s *Store) canCorrectInputInPlace(ctx context.Context, u *unit, src inputCorrectionSource) (bool, error) {
	prior := src.original
	data := prior.OnceInputData
	data.Value = nil
	if data.Directive == "ZERO" {
		data.Directive = "ADD"
	}
	next, err := s.resolveOnceInput(ctx, u, data, true, &src)
	if inputTargetUnavailable(err) {
		return false, nil
	}
	if err != nil || !prior.sameLocation(next) || prior.OverrideTarget != next.OverrideTarget {
		return false, err
	}
	next.ID = prior.ID
	read, err := s.inputTargetRead(ctx, u, next)
	if err != nil || len(read) == 0 {
		return false, err
	}
	var option p.OnceInputTargetOption
	if err := s.previewOnceInputCorrection(ctx, u, src, next, next.availableUnit, nil, read, &option); err != nil {
		return false, err
	}
	for _, fields := range src.inPlaceChanges(next.availableUnit, option.AvailableForms) {
		decision, err := s.decideInputChange(ctx, u, "correct", inputPolicyFact(next), &prior, src.effect, fields)
		if err != nil || decision.Allowed {
			return decision.Allowed, err
		}
	}
	return false, nil
}

type datedInputAssignment struct {
	period, month, assignment, day string
}

const inputAssignmentsAt = `SELECT DISTINCT m.assignment_id::text FROM payroll.membership_period m
JOIN payroll.membership_share s ON (m.instance_id,m.revision)=(s.instance_id,s.revision)
JOIN payroll.member_calendar c ON (m.instance_id,s.group_id)=(c.instance_id,c.group_id)
WHERE m.instance_id=$1 AND c.period_id=$2 AND m.period @> $3::date ORDER BY m.assignment_id::text`

func (s *Store) OnceInputAccess(ctx context.Context, cred f.Credentials) (out p.OnceInputAccess, err error) {
	err = s.within(ctx, cred, "", func(ctx context.Context, u *unit) error {
		out.Read, err = s.inputEntry(ctx, u, "read")
		if err != nil {
			return err
		}
		out.Periods = []p.PayPeriod{}
		out.Submit, err = s.inputEntry(ctx, u, "submit")
		if err != nil || !out.Read && !out.Submit {
			return err
		}
		rows, err := u.tx.Query(ctx, `SELECT DISTINCT p.id::text,to_char(p.month,'YYYY-MM'),m.assignment_id::text,
greatest(p.month,lower(m.period),lower(g.period),lower(r.period))::text
FROM payroll.pay_period p JOIN payroll.member_calendar c ON (p.instance_id,p.id)=(c.instance_id,c.period_id)
JOIN payroll.membership_share s ON (c.instance_id,c.group_id)=(s.instance_id,s.group_id)
JOIN payroll.membership_period m ON (s.instance_id,s.revision)=(m.instance_id,m.revision)
JOIN payroll.group_period g ON (c.instance_id,c.group_id)=(g.instance_id,g.group_id)
JOIN payroll.pay_definition d ON (g.instance_id,g.definition_revision)=(d.instance_id,d.revision)
JOIN payroll.calculation_program x ON (d.instance_id,d.id)=(x.instance_id,x.definition_id)
JOIN payroll.calculation_program_period r ON (x.instance_id,x.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND NOT isempty(m.period * g.period * r.period * daterange(p.month,(p.month+interval '1 month')::date,'[)'))
ORDER BY 2 DESC,3,4`, s.Instance)
		if err != nil {
			return err
		}
		possible, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (target datedInputAssignment, err error) {
			err = r.Scan(&target.period, &target.month, &target.assignment, &target.day)
			return
		})
		if err != nil {
			return err
		}
		assignments := make([]string, len(possible))
		for i, candidate := range possible {
			assignments[i] = candidate.assignment
		}
		order, err := s.inputReadOrder(ctx, u, assignments)
		if err != nil {
			return err
		}
		included := map[string]bool{}
		for _, pos := range order {
			candidate := possible[pos]
			if included[candidate.period] {
				continue
			}
			query := p.OnceInputTargetQuery{Period: candidate.period, BusinessAt: candidate.day, Directive: "ADD"}
			items, err := s.inputTargetsForAssignment(ctx, u, candidate.assignment, query, nil)
			if err != nil {
				return err
			}
			if len(items) > 0 {
				included[candidate.period] = true
				out.Periods = append(out.Periods, p.PayPeriod{ID: candidate.period, Month: candidate.month})
			}
		}
		slices.SortFunc(out.Periods, func(a, b p.PayPeriod) int { return strings.Compare(b.Month, a.Month) })
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) OnceInputTargets(ctx context.Context, cred f.Credentials, query p.OnceInputTargetQuery) (out p.OnceInputTargets, err error) {
	if !f.ValidID(query.Period) || !f.ValidDate(query.BusinessAt) || !slices.Contains([]string{"ADD", "OVERRIDE", "ZERO", "STOP"}, query.Directive) {
		return out, invalid("请选择所属期、业务日和一次计薪指令")
	}
	if (query.Input != "" || query.Expected != "" || query.Draft != nil) && (!f.ValidID(query.Input) || !f.ValidID(query.Expected)) {
		return out, invalid("更正候选须同时提供输入号和当前修订")
	}
	if query.StopUntil != nil && (query.Directive != "STOP" || *query.StopUntil != "" && (!f.ValidDate(*query.StopUntil) || *query.StopUntil <= query.BusinessAt)) {
		return out, field("stopUntil", "停止的截止日须晚于业务日")
	}
	err = s.within(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		allowed, e := s.inputEntry(ctx, u, "read")
		if e != nil {
			return e
		}
		if !allowed {
			return forbidden()
		}
		var original *inputCorrectionSource
		if query.Input != "" {
			original, e = s.inputCorrectionOriginal(ctx, u, query.Input, query.Expected)
			if e != nil {
				return e
			}
		}
		rows, e := u.tx.Query(ctx, inputAssignmentsAt, s.Instance, query.Period, query.BusinessAt)
		if e != nil {
			return e
		}
		assignments, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return e
		}
		if e = s.prepareInputChange(ctx, u, original, assignments); e != nil {
			if hidden(e) {
				out.Items = []p.OnceInputTargetOption{}
				out.Page = 1
				return nil
			}
			return e
		}
		search := strings.ToLower(strings.TrimSpace(query.Search))
		items := make([]p.OnceInputTargetOption, 0)
		for _, assignment := range assignments {
			options, e := s.inputTargetsForAssignment(ctx, u, assignment, query, original)
			if e != nil {
				return e
			}
			if len(options) == 0 {
				continue
			}
			name, e := s.inputAssignmentName(ctx, u, assignment, query.BusinessAt)
			if e != nil {
				return e
			}
			for _, item := range options {
				item.AssignmentName = name
				if search == "" || strings.Contains(strings.ToLower(item.AssignmentName+" "+item.Assignment+" "+item.ElementName+" "+item.CalendarName), search) {
					items = append(items, item)
				}
			}
		}
		out.Total = len(items)
		out.Items, out.Page = inputPage(items, query.Page, query.Size)
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) inputTargetsForAssignment(ctx context.Context, u *unit, assignment string, query p.OnceInputTargetQuery, original *inputCorrectionSource) ([]p.OnceInputTargetOption, error) {
	if s.InputPolicy.Candidate == nil {
		return nil, nil
	}
	period, day, directive := query.Period, query.BusinessAt, query.Directive
	neutralStop := directive == "STOP" && query.StopUntil == nil
	parts, err := s.inputAllocationWindows(ctx, u, assignment, dayPeriod(day))
	if inputTargetUnavailable(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []p.OnceInputTargetOption
	for _, part := range parts {
		withCalendar, err := s.membersWithCalendars(ctx, u, period, []memberWindow{part})
		if inputTargetUnavailable(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		part = withCalendar[0]
		program, found, err := s.calculationProgramAt(ctx, u, part.basis.Group.Definition, day)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		for _, element := range program.Elements {
			target := p.OnceInputTarget{Assignment: assignment, Period: period, Calendar: part.basis.Calendar.ID, Element: element.ID, BusinessAt: day}
			data := p.OnceInputData{Target: target, Directive: directive}
			if original == nil && (directive == "ADD" || directive == "OVERRIDE") {
				data.Value = &p.OnceInputValue{Amount: "0"}
			}
			if neutralStop {
				data.StopUntil = dayPeriod(day).Until
			} else if query.StopUntil != nil {
				data.StopUntil = *query.StopUntil
			}
			record, err := s.resolveOnceInput(ctx, u, data, true, original)
			if inputTargetUnavailable(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			record, read, err := s.visibleInputChoice(ctx, u, record, query, original)
			if err != nil {
				return nil, err
			}
			if len(read) == 0 {
				continue
			}
			option := p.OnceInputTargetOption{OnceInputTarget: target, CalendarRevision: record.CalendarRevision,
				ElementName: element.Name, CalendarName: part.basis.Group.Name, Directives: []string{}, OverrideTargets: record.overrideOptions}
			unitName := record.availableUnit
			multiple := len(record.overrideOptions) > 1
			if multiple {
				if err := s.previewOverrides(ctx, u, record, unitName, original == nil, &option); err != nil {
					return nil, err
				}
			}
			if !neutralStop && original != nil {
				if err := s.previewOnceInputCorrection(ctx, u, *original, record, unitName, query.Draft, read, &option); err != nil {
					return nil, err
				}
			} else if !neutralStop && !multiple {
				if err := s.previewOnceInputSubmit(ctx, u, record, unitName, &option); err != nil {
					return nil, err
				}
			}
			out = append(out, option)
		}
	}
	return out, nil
}

func (s *Store) inputAssignmentName(ctx context.Context, u *unit, assignment, day string) (string, error) {
	fallback := "任职 " + assignment
	if s.People == nil {
		return fallback, nil
	}
	post, err := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, assignment, day, u.today, false)
	if hidden(err) {
		return fallback, nil
	}
	if err != nil {
		return "", err
	}
	people, _, err := s.People(ctx, u.cred, []string{post.Person}, "")
	if hidden(err) || err == nil && len(people) == 0 {
		return fallback, nil
	}
	if err != nil {
		return "", err
	}
	role := "主岗"
	if post.RecordNumber != 0 {
		role = "兼岗 " + strconv.Itoa(post.RecordNumber)
	}
	name := strings.TrimSpace(people[0].Name + " " + people[0].Number)
	return name + " · " + role, nil
}

// A single item can refer to several quotes with different live spans.
// Only target-readable locations reach this point. Never infer submission
// permission for one quote from the first (or any other) visible quote.
func (s *Store) previewOverrides(ctx context.Context, u *unit, record onceInputRecord, unitName string, submit bool, option *p.OnceInputTargetOption) error {
	for i, id := range record.overrideOptions {
		loc := record.overrideLocations[id]
		choice := p.OnceInputOverrideOption{OverrideTarget: id, Purpose: loc.purpose, Period: loc.window}
		if submit {
			preview := p.OnceInputTargetOption{ValueForms: []string{}}
			if err := s.previewOnceInputSubmit(ctx, u, record.forOverride(id), unitName, &preview); err != nil {
				return err
			}
			choice.ValueForms, choice.Units = preview.ValueForms, preview.Units
			if len(preview.Directives) > 0 {
				option.Directives = preview.Directives
			}
			// Keep the item-level fields safe before an original is chosen.
			if i == 0 {
				option.ValueForms = slices.Clone(choice.ValueForms)
				option.Units = slices.Clone(choice.Units)
			} else {
				option.ValueForms = slices.DeleteFunc(option.ValueForms, func(form string) bool { return !slices.Contains(choice.ValueForms, form) })
				option.Units = slices.DeleteFunc(option.Units, func(unit string) bool { return !slices.Contains(choice.Units, unit) })
			}
		}
		option.OverrideOptions = append(option.OverrideOptions, choice)
	}
	return nil
}

func (s *Store) previewOnceInputSubmit(ctx context.Context, u *unit, record onceInputRecord, unitName string, option *p.OnceInputTargetOption) error {
	if s.InputPolicy.PreviewSubmit == nil {
		return nil
	}
	can := func(value *p.OnceInputValue) (bool, error) {
		record.Value = value
		if _, err := onceInputValue(record.OnceInputData, unitName); err != nil {
			return false, err
		}
		decision, err := s.InputPolicy.PreviewSubmit(ctx, u.guard, s.Instance, u.enterprise, inputPolicyFact(record), changedOnceInputFields(nil, record))
		return decision.Allowed, err
	}
	if record.Value == nil {
		allowed, err := can(nil)
		if allowed {
			option.Directives = []string{record.Directive}
		}
		return err
	}
	amount, err := can(record.Value)
	if err != nil {
		return err
	}
	if amount {
		option.ValueForms = append(option.ValueForms, "AMOUNT")
	}
	if unitName != "" {
		measured, err := can(&p.OnceInputValue{Rate: "0", Units: "0", Unit: unitName})
		if err != nil {
			return err
		}
		if measured {
			option.ValueForms = append(option.ValueForms, "RATE_UNITS")
			option.Units = []string{unitName}
		}
	}
	if len(option.ValueForms) > 0 {
		option.Directives = []string{record.Directive}
	}
	return nil
}

func inputTargetUnavailable(err error) bool {
	var fault *f.Fault
	return errors.As(err, &fault) && fault.Status >= 400 && fault.Status < 500
}

func inputPage[T any](items []T, page, size int) ([]T, int) {
	if size < 1 || size > 100 {
		size = 20
	}
	page = min(max(page, 1), max((len(items)+size-1)/size, 1))
	start := (page - 1) * size
	return items[start:min(start+size, len(items))], page
}

// An input read grant for another field does not make a target selectable.
// Use the exact same scope for discovery and for a fresh override submission.
func (s *Store) inputTargetRead(ctx context.Context, u *unit, record onceInputRecord) ([]string, error) {
	if s.InputPolicy.Candidate == nil {
		return nil, nil
	}
	decision, err := s.InputPolicy.Candidate(ctx, u.guard, s.Instance, u.enterprise, inputPolicyFact(record))
	if err != nil || !decision.Allowed || !slices.Contains(decision.ReadFields, "inputTarget") {
		return nil, err
	}
	return decision.ReadFields, nil
}

// Resolve access on each offered span, and use the exact selected span
// for a correction even when another quote sorts first.
func (s *Store) visibleInputChoice(ctx context.Context, u *unit, record onceInputRecord, query p.OnceInputTargetQuery, original *inputCorrectionSource) (onceInputRecord, []string, error) {
	preferred := ""
	if original != nil {
		preferred = original.original.OverrideTarget
	}
	if query.Draft != nil && query.Draft.OverrideTarget != "" {
		preferred = query.Draft.OverrideTarget
	}
	choices := record.overrideOptions
	if len(choices) == 0 {
		choices = []string{""}
	}
	var selected onceInputRecord
	var read, visible []string
	for _, id := range choices {
		candidate := record.forOverride(id)
		fields, err := s.inputTargetRead(ctx, u, candidate)
		if err != nil {
			return selected, nil, err
		}
		if len(fields) == 0 {
			continue
		}
		if id != "" {
			visible = append(visible, id)
		}
		if read == nil || id == preferred {
			selected, read = candidate, fields
		}
	}
	selected.overrideOptions = visible
	return selected, read, nil
}

// The accepted rule is independent of the current rule and of any wage
// adoption. Never re-resolve by date, including for receipts and withdrawals.
func (s *Store) projectUnitProgram(ctx context.Context, u *unit, record onceInputRecord, visible *p.OnceInput) error {
	if record.unitProgramRevision == "" || visible.Target.Element == "" || visible.Value == nil || visible.Value.Unit == "" {
		return nil
	}
	var programID string
	err := u.tx.QueryRow(ctx, `SELECT program_id::text FROM payroll.calculation_program_revision
WHERE instance_id=$1 AND revision=$2`, s.Instance, record.unitProgramRevision).Scan(&programID)
	if err != nil {
		return err
	}
	original, err := s.readRuleOriginal(ctx, u, programID, record.unitProgramRevision)
	if hidden(err) {
		return nil
	}
	if err != nil {
		return err
	}
	visible.UnitProgramID, visible.UnitProgramRevision = original.ID, original.Revision
	return nil
}
