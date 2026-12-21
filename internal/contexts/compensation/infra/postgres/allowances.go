package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	app "chnhcm.local/chnhcm/internal/contexts/compensation/application"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) allowanceChoices(ctx context.Context, u *unit, plan app.PlanState, day string, subjects map[string]string, term *st.PayAssignment) ([]c.AllowanceChoice, error) {
	i := plan.Records.At(day)
	if i < 0 || !plan.Records[i].Active {
		return nil, nil
	}
	r := plan.Records[i]
	scope, e := s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, plan.ID, r.Data.ScopeVersion)
	if e != nil {
		return nil, e
	}
	if term != nil {
		subjects, _, e = s.planFactsAt(ctx, scope, *term, day)
		if e != nil {
			return nil, e
		}
	}
	if s.Scopes.Evaluate(scope, subjects).Status != "ELIGIBLE" {
		return nil, nil
	}
	var result []c.AllowanceChoice
	for _, part := range r.Data.Components {
		if part.Nature != "ALLOWANCE" || part.Method != "FIXED" {
			continue
		}
		entitlement := part.Entitlement
		if entitlement == "" {
			entitlement = "ASSIGNMENT"
		}
		result = append(result, c.AllowanceChoice{Plan: plan.ID, PlanName: r.Data.Name, PlanRevision: r.Revision, ScopeVersion: scope.Version,
			Component: part.ID, Name: part.Name, Entitlement: entitlement, PayMeasure: c.PayMeasure{Currency: part.Currency, Frequency: part.Frequency, Unit: part.Unit}, Standard: part.Amount})
	}
	return result, nil
}

func (s *Store) allowancePlanFields(ctx context.Context, u *unit) (bool, error) {
	g, e := u.decision(ctx, "compplan.read", nil)
	return g.Allowed && has(g.ReadFields, "scope") && has(g.ReadFields, "components") && has(g.ReadFields, "amount") && has(g.ReadFields, "name"), e
}

// This token tracks changes to the whole allowance without exposing the
// revision ID of a period that the operator may not have permission to read.
func allowanceEditVersion(lastRevision string) string {
	digest := sha256.Sum256([]byte(lastRevision))
	return hex.EncodeToString(digest[:])
}

func (s *Store) Allowances(ctx context.Context, cred f.Credentials, id, day string) (out c.AllowanceView, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		out = c.AllowanceView{Choices: []c.AllowanceChoice{}, Records: []c.AllowanceDecision{}, Payers: []c.BenefitPost{}}
		if day == "" {
			day = u.today
		}
		term, rights, e := s.awardTerm(ctx, u, id, day, false)
		if e != nil {
			return e
		}
		fields, e := s.allowancePlanFields(ctx, u)
		if e != nil {
			return e
		}
		out.CanWrite = term.Active && fields && rights.MayWriteAllowance("")
		if out.CanWrite {
			posts, e := s.Assignments.PayPersonPosts(ctx, u.enterprise.ID, u.guard.Principal().ID, term.Person, day, u.today)
			if e != nil {
				return e
			}
			postRights := make(map[string]access.BasePayRights)
			for _, p := range posts {
				_, pr, allowed, e := s.ordinaryPayAccess(ctx, u, p.Assignment, day, false)
				if e == nil && !allowed {
					continue
				}
				if e != nil {
					return e
				}
				if pr.MayWriteAllowance("") {
					postRights[p.Assignment] = pr
				}
			}
			rows, e := u.tx.Query(ctx, activePlanIDsAt, s.Instance, u.enterprise.ID, day)
			if e != nil {
				return e
			}
			ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
			if e != nil {
				return e
			}
			ranks, e := s.recommendationRanks(ctx, u, day)
			if e != nil {
				return e
			}
			for _, planID := range ids {
				if !rights.MayWriteAllowance(planID) {
					continue
				}
				plan, e := s.loadPlan(ctx, u, planID, false)
				if e != nil {
					return e
				}
				options, e := s.allowanceChoices(ctx, u, plan, day, nil, &term)
				if e != nil {
					return e
				}
				if len(options) == 0 {
					continue
				}
				scope, e := s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, planID, options[0].ScopeVersion)
				if e != nil {
					return e
				}
				for i := range options {
					options[i].RecommendationRank = ranks[planID]
					options[i].Payers = []c.BenefitPost{}
				}
				for _, post := range posts {
					pr, ok := postRights[post.Assignment]
					if !ok || !pr.MayWriteAllowance(planID) {
						continue
					}
					if post.Assignment != id {
						if !slices.ContainsFunc(options, func(v c.AllowanceChoice) bool { return v.Entitlement == "PERSON" }) {
							continue
						}
						decision, err := s.planDecisionAt(ctx, scope, post, day)
						if err != nil {
							return err
						}
						if decision.Status != "ELIGIBLE" {
							continue
						}
					}
					payer := c.BenefitPost{ID: post.Assignment, RecordNumber: post.RecordNumber}
					for i := range options {
						if options[i].Entitlement == "PERSON" || post.Assignment == id {
							options[i].Payers = append(options[i].Payers, payer)
						}
					}
					if !slices.Contains(out.Payers, payer) {
						out.Payers = append(out.Payers, payer)
					}
				}
				out.Choices = append(out.Choices, options...)
			}
			slices.SortStableFunc(out.Choices, func(a, b c.AllowanceChoice) int { return compareRank(a.RecommendationRank, b.RecommendationRank) })
		}
		history := rights.CanRead("history")
		rows, e := u.tx.Query(ctx, `SELECT compensation.allowance_decision(r),
first_value(r.id) OVER (PARTITION BY r.source_id ORDER BY r.ordinal DESC)::text,
row_number() OVER (PARTITION BY r.source_id ORDER BY (r.from_date<=$4::date) DESC,r.from_date DESC,r.ordinal DESC)=1
FROM compensation.allowance_revision r JOIN compensation.allowance a ON (r.instance_id,r.source_id)=(a.instance_id,a.id)
WHERE a.instance_id=$1 AND a.person_id=$2 AND (a.term_id IS NULL OR a.term_id=$3)
ORDER BY r.ordinal DESC`, s.Instance, term.Person, id, day)
		if e != nil {
			return e
		}
		records, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c.AllowanceDecision, error) {
			var v c.AllowanceDecision
			var lastRevision string
			var selected bool
			err := row.Scan(&v, &lastRevision, &selected)
			v.EffectiveOnDate = selected && !v.Withdraw && v.Includes(day)
			v.EditVersion = allowanceEditVersion(lastRevision)
			return v, err
		})
		if e != nil {
			return e
		}
		for _, v := range records {
			if !history && !v.EffectiveOnDate {
				continue
			}
			payer, other, allowed, e := s.ordinaryPayAccess(ctx, u, v.PayAssignment, day, false)
			if e == nil && !allowed {
				continue
			}
			if e != nil {
				return e
			}
			if history && !other.CanRead("history") {
				continue
			}
			if !out.CanWrite || !rights.MayWriteAllowance(v.Quote.Plan) || !other.MayWriteAllowance(v.Quote.Plan) {
				v.EditVersion = ""
			}
			if !fields {
				v.Subjects = nil
				v.PlanSource = ""
				v.ScopeVersion = ""
				v.Quote.Plan = ""
				v.Quote.PlanRevision = ""
				v.Quote.ComponentName = ""
			}
			if fields && history {
				if err := s.projectAllowanceService(ctx, u, payer, &v); err != nil {
					return err
				}
			}
			out.Records = append(out.Records, v)
		}
		return nil
	})
	if err != nil {
		return c.AllowanceView{}, err
	}
	return
}

func (s *Store) allowanceOriginal(ctx context.Context, u *unit, source, rev string, history bool) (out c.AllowanceDecision, err error) {
	if !f.ValidID(source) || !f.ValidID(rev) {
		return out, unavailable()
	}
	err = u.tx.QueryRow(ctx, "SELECT compensation.allowance_decision(r) FROM compensation.allowance_revision r WHERE instance_id=$1 AND source_id=$2 AND id=$3", s.Instance, source, rev).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, unavailable()
	}
	if err != nil {
		return out, err
	}
	payer, r, err := s.awardTerm(ctx, u, out.PayAssignment, out.From, false)
	if err == nil && history && !r.CanRead("history") {
		return out, unavailable()
	}
	if err != nil {
		return out, err
	}
	fields, err := s.allowancePlanFields(ctx, u)
	if !fields {
		out.Subjects = nil
		out.PlanSource = ""
		out.ScopeVersion = ""
		out.Quote.Plan = ""
		out.Quote.PlanRevision = ""
		out.Quote.ComponentName = ""
	} else if err == nil && r.CanRead("history") {
		err = s.projectAllowanceService(ctx, u, payer, &out)
	}
	return out, err
}

func (s *Store) AllowanceOriginal(ctx context.Context, cred f.Credentials, source, rev string) (out c.AllowanceDecision, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		var e error
		out, e = s.allowanceOriginal(ctx, u, source, rev, true)
		return e
	})
	if err != nil {
		return c.AllowanceDecision{}, err
	}
	return
}

func (s *Store) SaveAllowance(ctx context.Context, cred f.Credentials, id, key string, in c.AllowanceCommand) (out c.AllowanceDecision, err error) {
	if !f.ValidID(key) || !f.ValidID(in.Plan) || !f.ValidID(in.Component) || !f.ValidID(in.PayAssignment) || !f.ValidDate(in.From) ||
		(in.Source != "" && !f.ValidID(in.Source)) || (in.Through != "" && (!f.ValidDate(in.Through) || in.Through < in.From)) {
		return out, d.Invalid("from", "请核对待遇、发薪任职及有效期间")
	}
	raw, _ := json.Marshal(struct {
		Assignment string
		Command    c.AllowanceCommand
	}{id, in})
	digest := sha256.Sum256(raw)
	err = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		subject := u.guard.Principal().ID
		if e := u.lock(ctx, "allowance/receipt/"+s.Instance+"/"+subject+"/"+key); e != nil {
			return e
		}
		var saved []byte
		var sid, rid string
		var needsHistory bool
		// Only the submitting subject can recover a receipt. A superseded,
		// expired or withdrawn decision additionally requires salary history.
		e := u.tx.QueryRow(ctx, `SELECT t.digest,r.source_id::text,r.id::text,
		    coalesce(r.withdraw,false) OR coalesce(r.until_date <= $4::date,false) OR EXISTS (
		        SELECT FROM compensation.allowance_revision newer
		        WHERE newer.instance_id=r.instance_id AND newer.source_id=r.source_id
		          AND (newer.from_date,newer.ordinal)>(r.from_date,r.ordinal)
		          AND newer.from_date<=greatest(r.from_date,$4::date))
		    FROM compensation.allowance_receipt t JOIN compensation.allowance_revision r
		    ON (t.instance_id,t.revision)=(r.instance_id,r.id)
		    WHERE t.instance_id=$1 AND t.subject_id=$2 AND t.request_id=$3`, s.Instance, subject, key, u.today).Scan(&saved, &sid, &rid, &needsHistory)
		if e == nil {
			if !bytes.Equal(saved, digest[:]) {
				return d.Conflict()
			}
			out, e = s.allowanceOriginal(ctx, u, sid, rid, needsHistory)
			return e
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if in.Withdraw && in.Through != "" {
			return d.Invalid("validThrough", "撤回从生效日起停发，如需恢复请新增生效记录")
		}
		plan, e := s.loadPlan(ctx, u, in.Plan, true)
		if e != nil {
			return e
		}
		term, rights, e := s.awardTerm(ctx, u, id, in.From, true)
		if e != nil {
			return e
		}
		payer, pr, e := s.awardTerm(ctx, u, in.PayAssignment, in.From, true)
		if e != nil {
			return e
		}
		if payer.Person != term.Person || !payer.Active || !term.Active {
			return d.Invalid("payAssignment", "发薪任职须属于本人并在当日有效")
		}
		fields, e := s.allowancePlanFields(ctx, u)
		if e != nil {
			return e
		}
		if !fields || !rights.MayWriteAllowance(in.Plan) || !pr.MayWriteAllowance(in.Plan) {
			return denied()
		}
		options, e := s.allowanceChoices(ctx, u, plan, in.From, nil, &term)
		if e != nil {
			return e
		}
		i := slices.IndexFunc(options, func(v c.AllowanceChoice) bool { return v.Component == in.Component })
		if i < 0 && !in.Withdraw {
			return d.Invalid("componentId", "待遇在所选日期不适用")
		}
		var choice c.AllowanceChoice
		if i >= 0 {
			choice = options[i]
			if !in.Withdraw && choice.PlanRevision != in.PlanRevision {
				return d.Conflict()
			}
		}
		if e := u.lock(ctx, "allowance/entitlement/"+s.Instance+"/"+term.Person+"/"+in.Component); e != nil {
			return e
		}
		var previous c.AllowanceDecision
		if in.Source != "" {
			var lastRevision string
			// Use the segment in effect on the requested date for the original
			// payer and amount. A first backfill uses the earliest known segment.
			e = u.tx.QueryRow(ctx, `SELECT compensation.allowance_decision(r),
first_value(r.id) OVER (ORDER BY r.ordinal DESC)::text
FROM compensation.allowance a JOIN compensation.allowance_revision r ON (a.instance_id,a.id)=(r.instance_id,r.source_id)
WHERE a.instance_id=$1 AND a.id=$2 AND a.person_id=$3 AND a.component_id=$4 AND (a.term_id IS NULL OR a.term_id=$5)
ORDER BY (r.from_date<=$6::date) DESC,
CASE WHEN r.from_date<=$6::date THEN r.from_date END DESC,
r.from_date ASC,r.ordinal DESC LIMIT 1`, s.Instance, in.Source, term.Person, in.Component, id, in.From).Scan(&previous, &lastRevision)
			if errors.Is(e, pgx.ErrNoRows) {
				return unavailable()
			}
			if e != nil {
				return e
			}
			if in.Expected != lastRevision && in.Expected != allowanceEditVersion(lastRevision) {
				return d.Conflict()
			}
			if in.Withdraw && (previous.Withdraw || !previous.Includes(in.From) || previous.PayAssignment != in.PayAssignment) {
				return d.Invalid("payAssignment", "请按撤回生效日核对原待遇及发薪任职")
			}
			if i < 0 || in.Withdraw {
				choice = c.AllowanceChoice{Entitlement: previous.Entitlement, Component: in.Component, Plan: previous.Quote.Plan, PayMeasure: previous.Quote.PayMeasure, Name: previous.Quote.ComponentName, PlanRevision: previous.Quote.PlanRevision, ScopeVersion: previous.ScopeVersion}
			}
		}
		action := "first"
		if in.Withdraw {
			action = "withdraw"
			if in.Source == "" {
				return d.Invalid("allowanceId", "请选择需撤回的待遇")
			}
		} else if in.Source != "" {
			var exists bool
			if e = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM compensation.allowance_revision WHERE instance_id=$1 AND source_id=$2 AND from_date=$3)", s.Instance, in.Source, in.From).Scan(&exists); e != nil {
				return e
			}
			if exists {
				action = "correct"
			} else {
				action = "adjust"
			}
		}
		if !rights.WriteAllowance(action, in.Plan, true) || !pr.WriteAllowance(action, in.Plan, true) {
			return denied()
		}
		if previous.Source != "" {
			if previous.Entitlement != choice.Entitlement || previous.Quote.Plan != in.Plan {
				return d.Invalid("componentId", "享受口径和计划须与原待遇一致")
			}
			_, old, e := s.awardTerm(ctx, u, previous.PayAssignment, in.From, true)
			if e != nil {
				return e
			}
			if !old.WriteAllowance(action, in.Plan, false) {
				return denied()
			}
		}
		if choice.Entitlement == "ASSIGNMENT" && payer.Assignment != term.Assignment {
			return d.Invalid("payAssignment", "按任职享受的待遇由本任职发薪")
		}
		var adoptedService *st.HRServiceFact
		if !in.Withdraw {
			scope, e := s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, in.Plan, choice.ScopeVersion)
			if e != nil {
				return e
			}
			var facts map[string]string
			facts, adoptedService, e = s.planFactsAt(ctx, scope, payer, in.From)
			if e != nil {
				return e
			}
			if s.Scopes.Evaluate(scope, facts).Status != "ELIGIBLE" {
				return d.Invalid("payAssignment", "发薪任职不符合所选日期的计划适用条件")
			}
		}
		amount := choice.Standard
		switch {
		case in.Withdraw:
			amount = previous.Quote.Amount
			in.Mode = previous.Mode
		case in.Mode == "FIXED":
			amount, _, e = d.Decimal("amount", in.Amount, 2)
			if e != nil {
				return e
			}
		case in.Mode == "FOLLOW" && in.Amount == "":
		default:
			return d.Invalid("mode", "请选择个人固定额或随计划标准")
		}
		sid = in.Source
		if sid == "" {
			if in.Expected != "" {
				return d.Conflict()
			}
			var designated any
			if choice.Entitlement == "ASSIGNMENT" {
				designated = id
			}
			sid = f.NewID()
			tag, e := u.tx.Exec(ctx, "INSERT INTO compensation.allowance(instance_id,id,person_id,component_id,entitlement,term_id) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING", s.Instance, sid, term.Person, in.Component, choice.Entitlement, designated)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return d.Conflict()
			}
		}
		span := f.Period{From: in.From, Until: payer.Until}
		if in.Through != "" && in.Through != "9999-12-31" {
			day, _ := time.Parse(time.DateOnly, in.Through)
			end := day.AddDate(0, 0, 1).Format(time.DateOnly)
			if span.Until != "" && end > span.Until {
				return d.Invalid("validThrough", "期间超过发薪任职有效期")
			}
			span.Until = end
		}
		rev := f.NewID()
		out = c.AllowanceDecision{Period: span, Source: sid, Revision: rev, Entitlement: choice.Entitlement, Mode: in.Mode, PayAssignment: in.PayAssignment, TermSource: payer.Source, ScopeVersion: choice.ScopeVersion,
			Subjects: payPlanSubjects(payer), Quote: c.Quote{AwardRevisionRef: c.AwardRevisionRef{ID: sid, Revision: rev}, PayMeasure: choice.PayMeasure, Amount: amount, Plan: in.Plan, PlanRevision: choice.PlanRevision, Component: in.Component, ComponentName: choice.Name, Applied: []string{}}, Withdraw: in.Withdraw, Operator: u.guard.Principal().Login}
		var stamp time.Time
		if e = u.tx.QueryRow(ctx, "SELECT id::text,transaction_timestamp() FROM compensation.plan_version WHERE instance_id=$1 AND plan_id=$2 AND revision=$3 AND action<>'DELETE' ORDER BY recorded_at DESC LIMIT 1", s.Instance, in.Plan, choice.PlanRevision).Scan(&out.PlanSource, &stamp); e != nil {
			return e
		}
		out.RecordedAt = stamp.UTC().Format(time.RFC3339Nano)
		if _, e = u.tx.Exec(ctx, "SELECT compensation.insert_allowance_decision($1,$2,$3,$4,$5,$6,$7)", s.Instance, sid, rev, in.From, in.Plan, in.PayAssignment, out); e != nil {
			return e
		}
		if adoptedService != nil {
			if e = s.recordAllowanceService(ctx, u, rev, *adoptedService); e != nil {
				return e
			}
		}
		if !in.Withdraw {
			overlaps, e := s.allowanceOverlap(ctx, sid, in.PayAssignment, span, in.From)
			if e != nil {
				return e
			}
			if overlaps {
				return d.Invalid("from", "请先核对原待遇截止日，按人和按任职待遇的有效期间重叠")
			}
		}
		if e = s.publishAllowance(ctx, u, sid, out, in.From); e != nil {
			return e
		}
		_, e = u.tx.Exec(ctx, "INSERT INTO compensation.allowance_receipt(instance_id,subject_id,request_id,digest,revision) VALUES($1,$2,$3,$4,$5)", s.Instance, subject, key, digest[:], rev)
		if e != nil {
			return e
		}
		out, e = s.allowanceOriginal(ctx, u, sid, rev, false)
		return e
	})
	if err != nil {
		return c.AllowanceDecision{}, err
	}
	return
}

func (s *Store) recordAllowanceService(ctx context.Context, u *unit, revision string, a st.HRServiceFact) error {
	_, err := u.tx.Exec(ctx, `INSERT INTO compensation.allowance_hr_service_subject
        (instance_id,allowance_revision,employment_id,assignment_id,source_kind,period,publication,record_id,revision,
         area_id,area_source,area_record,area_revision,subarea_id,subarea_source,subarea_record,subarea_revision,area_name,subarea_name)
        VALUES($1,$2,$3,$4,$5,daterange($6::date,$7::date,'[)'),$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
		s.Instance, revision, a.Employment, a.Assignment, a.SourceKind, a.From, optional(a.Until), optional(a.Publication), optional(a.Record), optional(a.Revision),
		optional(a.Area), optional(a.AreaSource), optional(a.AreaRecord), optional(a.AreaRevision), optional(a.Subarea), optional(a.ChildSource), optional(a.ChildRecord), optional(a.ChildRevision), optional(a.AreaName), optional(a.SubareaName))
	return err
}

func (s *Store) projectAllowanceService(ctx context.Context, u *unit, payer st.PayAssignment, out *c.AllowanceDecision) error {
	var a c.AwardServiceOriginal
	err := u.tx.QueryRow(ctx, `SELECT employment_id::text, assignment_id::text, source_kind, lower(period)::text, coalesce(upper(period)::text,''),
	    coalesce(publication::text,''), coalesce(record_id::text,''), coalesce(revision::text,''),
	    coalesce(area_id::text,''), coalesce(area_name,''), coalesce(area_source::text,''), coalesce(area_record::text,''), coalesce(area_revision::text,''),
	    coalesce(subarea_id::text,''), coalesce(subarea_name,''), coalesce(subarea_source::text,''), coalesce(subarea_record::text,''), coalesce(subarea_revision::text,'')
	    FROM compensation.allowance_hr_service_subject WHERE instance_id=$1 AND allowance_revision=$2 AND assignment_id=$3`, s.Instance, out.Revision, payer.Assignment).Scan(
		&a.Employment, &a.Assignment, &a.SourceKind, &a.From, &a.Until, &a.Publication, &a.Record, &a.Revision,
		&a.Area, &a.AreaName, &a.AreaSource, &a.AreaRecord, &a.AreaRevision, &a.Subarea, &a.SubareaName, &a.ChildSource, &a.ChildRecord, &a.ChildRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	visible, err := u.mayReadServiceOriginal(ctx, payer, out.From, true)
	if visible {
		out.HRService = &a
	}
	return err
}
