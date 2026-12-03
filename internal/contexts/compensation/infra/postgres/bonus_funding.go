package postgres

import (
	"context"
	"fmt"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

const currentBonusAllocations = `SELECT DISTINCT ON (a.line_id) l.person_id,a.line_id,a.department_pool,a.cents
 FROM compensation.bonus_allocation a JOIN compensation.bonus_line l ON (l.instance_id,l.id)=(a.instance_id,a.line_id)
 WHERE l.instance_id=$1 AND l.cycle_id=$2 ORDER BY a.line_id,a.version DESC`

func (s *Store) bonusAvailable(ctx context.Context, u *unit, cycle, pool string) (int64, error) {
	var available int64
	err := u.tx.QueryRow(ctx, `WITH current AS (`+currentBonusAllocations+`),
 transfers AS (SELECT coalesce(sum(cents),0) AS total FROM compensation.bonus_pool_transfer WHERE instance_id=$1 AND cycle_id=$2
 AND ($3::text='' OR department_id=nullif($3,'')::uuid))
 SELECT CASE WHEN $3='' THEN (SELECT coalesce(sum(cents),0) FROM compensation.bonus_funding WHERE instance_id=$1 AND cycle_id=$2)-total
 ELSE total END - (SELECT coalesce(sum(cents),0) FROM current WHERE department_pool IS NOT DISTINCT FROM nullif($3,'')::uuid) FROM transfers`, s.Instance, cycle, pool).Scan(&available)
	return available, err
}

func (s *Store) transferBonusPool(ctx context.Context, u *unit, cycle c.BonusCycle, in c.BonusCommand) error {
	if !cycle.DepartmentPools || !f.ValidID(in.Pool) || in.Amount <= 0 || in.Amount > 1e14 || strings.TrimSpace(in.Reference) == "" || len(in.Reference) > 160 {
		return d.Invalid("departmentPool", "请选择本周期部门并填写正数额度与拨付原号")
	}
	var known bool
	err := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM compensation.bonus_roster r JOIN compensation.bonus_line l ON (l.instance_id,l.id)=(r.instance_id,r.line_id),
 jsonb_array_elements(r.basis->'posts') post WHERE l.instance_id=$1 AND l.cycle_id=$2 AND post->>'departmentId'=$3)`, s.Instance, cycle.ID, in.Pool).Scan(&known)
	if err != nil {
		return err
	}
	if !known {
		return d.Invalid("departmentPool", "请选择周期名单中的部门")
	}
	source, delta := "", in.Amount
	if in.Action == "RETURN" {
		source, delta = in.Pool, -in.Amount
	}
	balance, err := s.bonusAvailable(ctx, u, cycle.ID, source)
	if err != nil {
		return err
	}
	if balance < in.Amount {
		return f.Fail(409, "BONUS_BUDGET", fmt.Sprintf("可调拨额度为 %d.%02d 元", balance/100, balance%100))
	}
	tag, err := u.tx.Exec(ctx, `INSERT INTO compensation.bonus_pool_transfer(instance_id,id,cycle_id,department_id,cents,reference,operator_id)
 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(instance_id,reference) DO NOTHING`, s.Instance, f.NewID(), cycle.ID, in.Pool, delta, strings.TrimSpace(in.Reference), u.guard.Principal().ID)
	if err == nil && tag.RowsAffected() != 1 {
		return f.Fail(409, "BONUS_FUNDING", "调拨原号已经使用")
	}
	return err
}

func (s *Store) checkBonusAmount(ctx context.Context, u *unit, cycle c.BonusCycle, line c.BonusLine, pool string, amount int64) error {
	if pool != "" {
		valid := false
		for _, post := range line.Basis.Posts {
			if post.Assignment == line.Basis.Selected && post.Department == pool {
				valid = true
			}
		}
		if !cycle.DepartmentPools || !valid {
			return d.Invalid("departmentPool", "请选择本行承接任职的部门预算池")
		}
	}
	balance, err := s.bonusAvailable(ctx, u, cycle.ID, pool)
	if err != nil {
		return err
	}
	used := int64(0)
	if pool == line.Pool {
		used = line.Amount
	}
	if deficit := amount - used - balance; deficit > 0 {
		allowed, err := u.bonusAllowed(ctx, "budget")
		if err != nil {
			return err
		}
		message := "本周期可用预算不足"
		if allowed {
			message = fmt.Sprintf("预算缺口 %d.%02d 元", deficit/100, deficit%100)
		}
		return f.Fail(409, "BONUS_BUDGET", message)
	}
	if cycle.PersonLimit != nil {
		var others int64
		err = u.tx.QueryRow(ctx, `WITH current AS (`+currentBonusAllocations+`) SELECT coalesce(sum(cents),0) FROM current WHERE person_id=$3 AND line_id<>$4`, s.Instance, cycle.ID, line.Person, line.ID).Scan(&others)
		if err != nil {
			return err
		}
		if amount > *cycle.PersonLimit-others {
			return f.Fail(409, "BONUS_PERSON_LIMIT", "本人的跨任职奖金合计超过制度上限")
		}
	}
	return nil
}
