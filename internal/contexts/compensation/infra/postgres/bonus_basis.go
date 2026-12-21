package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

var bonusActions = []string{"read", "manage", "allocate", "grant", "budget", "performance"}

func (u *unit) bonusAllowed(ctx context.Context, action string) (bool, error) {
	grant, e := u.decision(ctx, "bonus."+action, nil)
	return grant.Allowed && has(grant.ReadFields, "amount"), e
}
func (u *unit) requireBonus(ctx context.Context, action string) error {
	ok, e := u.bonusAllowed(ctx, action)
	if e != nil {
		return e
	}
	if !ok {
		return denied()
	}
	return nil
}

func checkBonusPolicy(p c.BonusPolicy) error {
	if p.Participation != "" && p.Participation != "PERSON" && p.Participation != "ASSIGNMENT" {
		return d.Invalid("participation", "请选择按人或按任职参与")
	}
	if p.PersonLimit != nil && (p.Participation != "ASSIGNMENT" || *p.PersonLimit < 0 || *p.PersonLimit > 1e14) {
		return d.Invalid("personLimitCents", "请核对跨任职总上限")
	}
	if strings.TrimSpace(p.Name) == "" || len([]rune(p.Name)) > 120 || !f.ValidID(p.Plan) || !f.ValidID(p.Component) || p.Cap < 0 || p.Cap > 1e14 {
		return d.Invalid("policy", "请核对周期名称、计划、奖金组成及个人封顶")
	}
	for _, v := range []string{p.Start, p.End, p.Census, p.Qualification, p.Target, p.Effective, p.Open, p.Close} {
		if !f.ValidDate(v) {
			return d.Invalid("date", "请填写完整的周期业务日期")
		}
	}
	start, _ := time.Parse(time.DateOnly, p.Start)
	if start.Day() != 1 || start.AddDate(1, 0, -1).Format(time.DateOnly) != p.End || p.Open > p.Close {
		return d.Invalid("period", "年度奖金按十二个完整月考核，请核对考核期间与分配开放期间")
	}
	return nil
}

type bonusRules struct {
	percent, base, planRevision, targetRevision string
	scope                                       cfg.Policy
}

func (s *Store) bonusRules(ctx context.Context, u *unit, p c.BonusPolicy) (r bonusRules, e error) {
	fields, e := u.decision(ctx, "compplan.read", nil)
	if e != nil {
		return r, e
	}
	for _, key := range []string{"scope", "components", "percentage", "amount"} {
		if !fields.Allowed || !has(fields.ReadFields, key) {
			return r, denied()
		}
	}
	plan, e := s.loadPlan(ctx, u, p.Plan, false)
	if e != nil {
		return r, e
	}
	qi, ti := plan.Records.ApplicableAt(p.Qualification), plan.Records.ApplicableAt(p.Target)
	if qi < 0 || ti < 0 {
		return r, d.Invalid("planId", "资格日或目标取值日缺有效计划")
	}
	qr, tr := plan.Records[qi], plan.Records[ti]
	for _, item := range tr.Data.Components {
		if item.ID == p.Component && (item.Nature == "BONUS" || item.Nature == "PERFORMANCE") && item.Method == "PERCENT" && item.Frequency == "YEAR" && item.Currency == "CNY" && item.BaseID != "" && item.Rounding == "HALF_UP" {
			if slices.ContainsFunc(tr.Data.Components, func(b d.Component) bool {
				return b.ID == item.BaseID && b.Nature == "BASIC" && b.Frequency == "YEAR" && b.Currency == "CNY"
			}) {
				r.percent, r.base = item.Percent, item.BaseID
			}
		}
	}
	if r.base == "" {
		return r, d.Invalid("componentId", "请选择按人民币个人年基薪计算、四舍五入的年度奖金组成项")
	}
	r.planRevision, r.targetRevision = qr.Revision, tr.Revision
	r.scope, e = s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, plan.ID, qr.Data.ScopeVersion)
	return r, e
}

func (s *Store) bonusBasis(ctx context.Context, u *unit, cycle c.BonusCycle, in c.BonusCommand, adopted *bonusServiceSources) (b c.BonusBasis, e error) {
	b, e = s.findBonusBasis(ctx, u, cycle, in, adopted)
	if e == nil && len(b.Posts) == 0 {
		return c.BonusBasis{}, unavailable()
	}
	return
}

// Only roster creation can omit a person with no visible qualifying posts.
// A missing publication, even when externally hidden as a 404, is a failure.
func (s *Store) findBonusBasis(ctx context.Context, u *unit, cycle c.BonusCycle, in c.BonusCommand, adopted *bonusServiceSources) (b c.BonusBasis, e error) {
	var sources bonusServiceSources
	defer func() {
		if e == nil && len(sources) > 0 {
			b.ServiceBasisToken = sources.token()
		}
		if adopted != nil {
			*adopted = sources
		}
	}()
	if !f.ValidID(in.Person) {
		return b, d.Invalid("personId", "请选择参评员工")
	}
	rules, e := s.bonusRules(ctx, u, cycle.BonusPolicy)
	if e != nil {
		return b, e
	}
	posts, e := s.Assignments.PayPersonPosts(ctx, u.enterprise.ID, u.guard.Principal().ID, in.Person, cycle.Qualification, u.today)
	if e != nil {
		return b, e
	}
	b = c.BonusBasis{Posts: []c.BonusPost{}, PlanRevision: rules.planRevision, TargetRevision: rules.targetRevision, ScopeVersion: rules.scope.Version, Percent: rules.percent, Total: 12}
	var eligible []st.PayAssignment
	var pendingQualification bool
	for _, post := range posts {
		if cycle.Participation == "ASSIGNMENT" && in.Selected != "" && in.Selected != post.Assignment {
			continue
		}
		_, _, allowed, err := s.ordinaryPayAccess(ctx, u, post.Assignment, cycle.Qualification, false)
		if err == nil && !allowed {
			continue
		}
		if err != nil {
			return b, err
		}
		census, err := s.Assignments.PayAssignment(ctx, u.enterprise.ID, u.guard.Principal().ID, post.Assignment, cycle.Census, u.today, false)
		if err != nil {
			return b, err
		}
		decision, err := sources.evaluate(ctx, s, rules.scope, post, cycle.Qualification, "qualification")
		if err != nil {
			return b, err
		}
		var department string
		if cycle.DepartmentPools {
			department = post.Department
		}
		b.Posts = append(b.Posts, c.BonusPost{Department: department, Assignment: post.Assignment, Number: post.RecordNumber, Source: post.Source, CensusSource: census.Source, Status: decision.Status, Groups: decision.MatchedGroups})
		if decision.Status == "ELIGIBLE" {
			eligible = append(eligible, post)
		} else if decision.Status == "NEEDS_INFO" && (in.Selected == "" || in.Selected == post.Assignment) {
			pendingQualification = true
		}
	}
	if len(b.Posts) == 0 {
		return b, nil
	}
	if !cycle.Synthetic && (in.Coefficient != "" || in.PerformanceRef != "") {
		return b, d.Invalid("performanceRef", "正式周期只接受绩效域已确认结果")
	}
	if (in.Coefficient == "") != (strings.TrimSpace(in.PerformanceRef) == "") || len(in.PerformanceRef) > 160 {
		return b, d.Invalid("performanceRef", "合成系数应同时标明样本来源和版本")
	}
	if in.Coefficient != "" && !d.ValidBonusCoefficient(in.Coefficient) {
		return b, d.Invalid("coefficient", "请输入有效的非负绩效系数")
	}
	b.Coefficient, b.PerformanceRef = in.Coefficient, in.PerformanceRef
	if pendingQualification && (in.Selected != "" || len(eligible) == 0) {
		b.Issue = "待补资格日的任职适用条件"
		return b, nil
	}
	if len(eligible) == 0 {
		b.Issue = "资格日无合格任职"
		return b, nil
	}
	chosen := in.Selected
	if chosen == "" && len(eligible) == 1 && !pendingQualification {
		chosen = eligible[0].Assignment
	}
	if chosen == "" {
		b.Issue = "请选择唯一发薪任职"
		return b, nil
	}
	if !slices.ContainsFunc(eligible, func(p st.PayAssignment) bool { return p.Assignment == chosen }) {
		return b, d.Invalid("assignmentId", "所选任职未满足资格条件")
	}
	b.Selected = chosen
	award, err := scanAward(u.tx.QueryRow(ctx, awardSelect+`JOIN compensation.award_period p USING(instance_id,award_id,revision)
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.valid_period @> $3::date`, s.Instance, chosen, cycle.Target))
	if errors.Is(err, pgx.ErrNoRows) {
		b.Issue = "待补目标日已核个人年基薪"
		return b, nil
	}
	if err != nil {
		return b, err
	}
	if award.Frequency != "YEAR" || award.Currency != "CNY" || award.adoption.Basis.ComponentID != rules.base {
		b.Issue = "个人基薪与奖金基准组成或单位不匹配"
		return b, nil
	}
	b.Base, b.BaseAward, b.BaseRevision = award.Amount, award.ID, award.Revision
	// The annual plan measures a service month once if any qualifying post is
	// active at month end. Multiple simultaneous posts do not double the months.
	start, _ := time.Parse(time.DateOnly, cycle.Start)
	incompleteService := false
	for m := 1; m <= 12; m++ {
		day := start.AddDate(0, m, -1).Format(time.DateOnly)
		monthPosts, err := s.Assignments.PayPersonPosts(ctx, u.enterprise.ID, u.guard.Principal().ID, in.Person, day, u.today)
		if err != nil {
			return b, err
		}
		pendingMonth := false
		for _, post := range monthPosts {
			if cycle.Participation == "ASSIGNMENT" && post.Assignment != chosen {
				continue
			}
			if !slices.ContainsFunc(b.Posts, func(v c.BonusPost) bool { return v.Assignment == post.Assignment }) {
				_, _, allowed, authErr := s.ordinaryPayAccess(ctx, u, post.Assignment, day, false)
				if authErr == nil && !allowed {
					continue
				}
				if authErr != nil {
					return b, authErr
				}
			}
			decision, err := sources.evaluate(ctx, s, rules.scope, post, day, "month_end")
			if err != nil {
				return b, err
			}
			if decision.Status == "ELIGIBLE" {
				pendingMonth = false
				b.Months++
				b.Service = append(b.Service, c.BonusServiceMonth{Day: day, Assignment: post.Assignment, Source: post.Source})
				break
			}
			if decision.Status == "NEEDS_INFO" {
				pendingMonth = true
			}
		}
		incompleteService = incompleteService || pendingMonth
	}
	if incompleteService {
		b.Issue = "待补月末任职适用条件，服务月数尚未确定"
		return b, nil
	}
	if b.Coefficient == "" {
		b.Issue = "待补已确认绩效"
		return b, nil
	}
	b.Uncapped, b.Suggested, e = d.BonusSuggestion(b.Base, b.Percent, b.Coefficient, b.Months, b.Total, cycle.Cap)
	return b, e
}
