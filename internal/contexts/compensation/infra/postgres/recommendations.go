package postgres

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func recommendationView(v cfg.Recommendation) c.Recommendation {
	entries := make([]c.PlanPreference, 0, len(v.Entries))
	for _, entry := range v.Entries {
		entries = append(entries, c.PlanPreference{PlanRankInput: c.PlanRankInput{Plan: entry.Plan, Priority: entry.Priority, PlanRevision: entry.PlanRevision}, Name: entry.Name, ScopeVersion: entry.ScopeVersion})
	}
	return c.Recommendation{From: v.From, Revision: v.Revision, Entries: entries, Deleted: v.Deleted, Operator: v.Operator, RecordedAt: v.RecordedAt}
}

func (u *unit) recommendationAccess(ctx context.Context) error {
	g, e := u.requireObjectRead(ctx, planCommands)
	if e == nil && (!has(g.ReadFields, "scope") || !has(g.ReadFields, "name")) {
		return denied()
	}
	return e
}
func (s *Store) Recommendations(ctx context.Context, cred f.Credentials, day string) (out c.RecommendationView, err error) {
	err = s.within(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if e := u.recommendationAccess(ctx); e != nil {
			return e
		}
		if day == "" {
			day = u.today
		}
		if !f.ValidDate(day) {
			return d.Invalid("businessAt", "请输入有效的业务日期")
		}
		out = c.RecommendationView{Day: day, DefaultDate: f.DefaultEffectiveDate, History: []c.Recommendation{}, Actions: []string{}}
		current, e := s.Scopes.RecommendationAt(ctx, u.enterprise.ID, day)
		if e != nil {
			return e
		}
		if current.Revision != "" {
			v := recommendationView(current)
			out.Current = &v
		}
		rows, e := u.tx.Query(ctx, `SELECT h.id::text,p.name,p.revision::text,r.fact#>>'{data,scopeVersion}' FROM compensation.plan h
   JOIN compensation.plan_period p ON (h.instance_id,h.id)=(p.instance_id,p.plan_id)
   JOIN compensation.plan_revision r ON (r.instance_id,r.plan_id,r.record_id,r.revision)=(p.instance_id,p.plan_id,p.record_id,p.revision)
   WHERE h.instance_id=$1 AND h.enterprise_id=$2 AND p.active AND p.valid_period @> $3::date ORDER BY h.code,h.id`, s.Instance, u.enterprise.ID, day)
		if e != nil {
			return e
		}
		out.Candidates, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v c.PlanPreference, e error) {
			e = r.Scan(&v.Plan, &v.Name, &v.PlanRevision, &v.ScopeVersion)
			return
		})
		if e != nil {
			return e
		}
		history, e := s.Scopes.RecommendationHistory(ctx, u.enterprise.ID)
		if e != nil {
			return e
		}
		if len(history) > 0 {
			out.Version = history[0].Revision
		}
		grant, e := u.decision(ctx, "compplan.history.read", nil)
		if e != nil {
			return e
		}
		if grant.Allowed && has(grant.ReadFields, "scope") && has(grant.ReadFields, "name") {
			for _, v := range history {
				out.History = append(out.History, recommendationView(v))
			}
		}
		if !grant.Allowed || !has(grant.ReadFields, "operator") {
			for i := range out.History {
				out.History[i].Operator = ""
			}
			if out.Current != nil {
				out.Current.Operator = ""
			}
		}
		for _, action := range []string{"create", "add", "correct", "delete"} {
			fields := []string{"scope", "effectiveDate"}
			if action == "delete" {
				fields = nil
			}
			g, e := u.decision(ctx, "compplan."+action, fields)
			if e != nil {
				return e
			}
			if g.Allowed {
				out.Actions = append(out.Actions, action)
			}
		}
		return nil
	})
	return
}
func (s *Store) SaveRecommendation(ctx context.Context, cred f.Credentials, key string, in c.RecommendationInput) (out c.Recommendation, err error) {
	if !f.ValidID(key) || !f.ValidDate(in.From) {
		return out, d.Invalid("from", "请输入有效的生效日期和申请号")
	}
	raw, _ := json.Marshal(in)
	digest := sha256.Sum256(raw)
	err = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		if e := u.recommendationAccess(ctx); e != nil {
			return e
		}
		if e := u.lock(ctx, "configuration/plan-recommendation/"+s.Instance+"/"+u.enterprise.ID); e != nil {
			return e
		}
		subject := u.guard.Principal()
		saved, e := s.Scopes.RecommendationReceipt(ctx, u.enterprise.ID, subject.ID, key, digest[:])
		if e != nil {
			return e
		}
		if saved.Revision != "" {
			current, e := s.Scopes.RecommendationAt(ctx, u.enterprise.ID, saved.From)
			if e != nil {
				return e
			}
			if current.Revision != saved.Revision {
				visibility, e := u.planView(ctx, true)
				if e != nil {
					return e
				}
				if !has(visibility.fields, "scope") || !has(visibility.fields, "name") {
					return denied()
				}
				if !has(visibility.fields, "operator") {
					saved.Operator = ""
				}
			}
			out = recommendationView(saved)
			return nil
		}
		history, e := s.Scopes.RecommendationHistory(ctx, u.enterprise.ID)
		if e != nil {
			return e
		}
		version := ""
		if len(history) > 0 {
			version = history[0].Revision
		}
		if version != in.Expected {
			return d.Conflict()
		}
		current, e := s.Scopes.RecommendationAt(ctx, u.enterprise.ID, in.From)
		if e != nil {
			return e
		}
		action := "add"
		fields := []string{"scope", "effectiveDate"}
		switch {
		case in.Delete:
			action = "delete"
			fields = nil
		case len(history) == 0:
			action = "create"
		case current.From == in.From:
			action = "correct"
		}
		if _, e = u.require(ctx, "compplan."+action, fields); e != nil {
			return e
		}
		next := cfg.Recommendation{From: in.From, Operator: subject.Login, Entries: []cfg.PlanPreference{}, Deleted: in.Delete}
		if in.Delete {
			if current.From != in.From || len(in.Entries) != 0 {
				return d.Invalid("from", "请选择要删除的已有生效记录")
			}
			next.Entries = current.Entries
		} else {
			if len(in.Entries) == 0 {
				return d.Invalid("entries", "请选择需要推荐的计划")
			}
			seen := map[string]bool{}
			// Acquire plan locks in stable order even when two administrators edit different dates.
			entries := slices.Clone(in.Entries)
			slices.SortFunc(entries, func(a, b c.PlanRankInput) int { return cmp.Compare(a.Plan, b.Plan) })
			for _, entry := range entries {
				if !f.ValidID(entry.Plan) || seen[entry.Plan] || entry.Priority < 1 {
					return d.Invalid("entries", "每份计划只能出现一次，推荐顺序须为正整数")
				}
				seen[entry.Plan] = true
				plan, e := s.loadPlan(ctx, u, entry.Plan, true)
				if e != nil {
					return e
				}
				i := plan.Records.At(in.From)
				if i < 0 || !plan.Records[i].Active {
					return d.Invalid("entries", "计划在所选生效日期不可用")
				}
				r := plan.Records[i]
				if entry.PlanRevision != r.Revision {
					return d.Conflict()
				}
				next.Entries = append(next.Entries, cfg.PlanPreference{RankedPlan: cfg.RankedPlan{Plan: entry.Plan, Priority: entry.Priority}, Name: r.Data.Name, PlanRevision: r.Revision, ScopeVersion: r.Data.ScopeVersion})
			}
			slices.SortStableFunc(next.Entries, func(a, b cfg.PlanPreference) int { return cmp.Compare(a.Priority, b.Priority) })
			if current.From == in.From && slices.Equal(next.Entries, current.Entries) {
				return d.Invalid("entries", "未检测到变更")
			}
		}
		saved, e = s.Scopes.AppendRecommendation(ctx, u.enterprise.ID, subject.ID, key, digest[:], next)
		out = recommendationView(saved)
		return e
	})
	return
}

func (s *Store) recommendationRanks(ctx context.Context, u *unit, day string) (map[string]int, error) {
	v, e := s.Scopes.RecommendationAt(ctx, u.enterprise.ID, day)
	if e != nil {
		return nil, e
	}
	ranks := make(map[string]int, len(v.Entries))
	for _, entry := range v.Entries {
		ranks[entry.Plan] = entry.Priority
	}
	return ranks, nil
}
func compareRank(a, b int) int {
	if a == 0 && b > 0 {
		return 1
	}
	if b == 0 && a > 0 {
		return -1
	}
	return cmp.Compare(a, b)
}
