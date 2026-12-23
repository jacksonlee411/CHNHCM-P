package postgres

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"slices"
)

// Save only what cannot be recovered from the original sealed wage. The
// period duty can include groups outside the award day. They never inherit
// the duty to seal a separate payment.
func (s *Store) saveBonusReview(ctx context.Context, u *unit, revision string, prior, proposed p.Settlement) (int, error) {
	ids := make([]string, 0, len(prior.Trials)+len(proposed.Trials))
	for _, v := range []p.Settlement{prior, proposed} {
		for _, t := range v.Trials {
			ids = append(ids, t.Assignment)
		}
	}
	slices.Sort(ids)
	return s.saveReviewScope(ctx, u, "grant", revision, prior.ID, nil, prior.Month, slices.Compact(ids), proposed)
}

func (s *Store) saveWageReview(ctx context.Context, u *unit, action string, v p.Settlement) error {
	var result, candidate any
	switch action {
	case "prepare":
		candidate = v.ID
	case "confirm":
		result = v.ID
	default:
		return noEvidence()
	}
	_, err := s.saveReviewScope(ctx, u, action, v.ID, result, candidate, v.Month, u.bonusPeriodIDs, p.Settlement{})
	return err
}

func (s *Store) saveReviewScope(ctx context.Context, u *unit, kind, source string, result, candidate any, month string, ids []string, proposed p.Settlement) (int, error) {
	var records [][]any
	retain := func(id string, proposed bool, parts []a.PayrollAttribution) {
		if len(parts) == 0 {
			records = append(records, []any{s.Instance, kind, source, len(records) + 1, result, candidate, id, proposed, nil, nil, nil})
			return
		}
		seen := map[a.PayrollAttribution]bool{}
		for _, part := range parts {
			if seen[part] {
				continue
			}
			seen[part] = true
			records = append(records, []any{s.Instance, kind, source, len(records) + 1, result, candidate, id, proposed, part.Payer, part.Definition, part.Group})
		}
	}
	for _, id := range ids {
		parts, err := s.attributions(ctx, u, id, monthPeriod(month))
		if err != nil {
			return 0, err
		}
		retain(id, false, parts)
	}
	for _, t := range proposed.Trials {
		complete, err := s.originalGroupComplete(ctx, u, proposed, t)
		if err != nil {
			return 0, err
		}
		var parts []a.PayrollAttribution
		if complete {
			parts = originalAttributions(t, t.Attributions)
		}
		retain(t.Assignment, true, parts)
	}
	if len(records) == 0 {
		return 0, noEvidence()
	}
	count, err := u.tx.CopyFrom(ctx, pgx.Identifier{"payroll", "bonus_review_scope"}, []string{"instance_id", "source_kind", "source_id", "position", "original_result", "original_candidate", "assignment_id", "proposed", "payer_id", "definition_id", "group_id"}, pgx.CopyFromRows(records))
	if err != nil {
		return 0, err
	}
	if count != int64(len(records)) {
		return 0, noEvidence()
	}
	return len(records), nil
}

type reviewTarget struct {
	id       string
	proposed bool
}
type reviewScope struct {
	prior   p.Settlement
	objects map[reviewTarget][]a.PayrollAttribution
	order   []reviewTarget
}

// A single indexed read per command. The count in the immutable M10 receipt
// distinguishes older commands from missing or incomplete period references.
func (s *Store) readReviewScope(ctx context.Context, u *unit, kind, source string, size int) (out reviewScope, err error) {
	rows, err := u.tx.Query(ctx, `SELECT o.position,o.assignment_id::text,o.proposed,
 coalesce(o.payer_id::text,''),coalesce(o.definition_id::text,''),coalesce(o.group_id::text,''),
 coalesce(r.id::text,''),coalesce(r.person_id::text,''),coalesce(r.period_id::text,'')
 FROM payroll.bonus_review_scope o LEFT JOIN payroll.sealed_result r
 ON o.source_kind='grant' AND (r.instance_id,r.id)=(o.instance_id,o.original_result)
 WHERE o.instance_id=$1 AND o.source_kind=$2 AND o.source_id=$3 ORDER BY o.position`, s.Instance, kind, source)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.objects = map[reviewTarget][]a.PayrollAttribution{}
	n := 0
	for rows.Next() {
		n++
		var prior string
		var pos int
		var k reviewTarget
		var part a.PayrollAttribution
		if err = rows.Scan(&pos, &k.id, &k.proposed, &part.Payer, &part.Definition, &part.Group, &prior, &out.prior.Person, &out.prior.Period); err != nil {
			return out, err
		}
		if pos != n || kind == "grant" && (prior == "" || n > 1 && out.prior.Previous != prior) {
			return out, missing()
		}
		out.prior.Previous = prior
		parts := out.objects[k]
		if len(parts) == 0 {
			out.order = append(out.order, k)
		} else if parts[0].Group == "" || part.Group == "" || slices.Contains(parts, part) {
			return out, missing()
		}
		out.objects[k] = append(parts, part)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if size != n || kind != "grant" && size <= 0 {
		return out, missing()
	}
	return out, nil
}
func (s *Store) checkWageReview(ctx context.Context, u *unit, action, id string, size int) error {
	if action != "prepare" && action != "confirm" {
		return missing()
	}
	scope, err := s.readReviewScope(ctx, u, action, id, size)
	if err != nil {
		return err
	}
	return s.requireReviewScope(ctx, u, scope, false)
}

// Recheck the original action before comparing its payload, including for
// a replay submitted as a different action. No current head or new decision
// is a substitute for the authority over this specific historical change.
func (s *Store) RecheckBonusChange(ctx context.Context, g a.Guard, cred f.Credentials, enterprise, today, revision string, size int) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	u := &unit{tx: tx, guard: g, cred: cred, subject: g.Principal().ID, operator: g.Principal().Login, enterprise: enterprise, today: today, action: "receipt"}
	scope, err := s.readReviewScope(ctx, u, "grant", revision, size)
	if err != nil {
		return err
	}
	// M09-only commands did not rely on a prior wage decision.
	if len(scope.order) == 0 {
		return nil
	}
	if err = u.requireSeparateAccess(ctx); err != nil {
		return err
	}
	u.reviewHistory = map[string]p.Settlement{}
	prior, err := s.previousSettlement(ctx, u, scope.prior)
	if err != nil {
		return err
	}
	if err = s.authorizeSettlementTrials(ctx, u, prior.Trials, true); err != nil {
		return err
	}
	if err = s.requireSettlementScope(ctx, u, "seal", prior); err != nil {
		return err
	}
	return s.requireReviewScope(ctx, u, scope, true)
}
func (s *Store) requireReviewScope(ctx context.Context, u *unit, scope reviewScope, grant bool) error {
	var seal bool
	if grant {
		var err error
		seal, err = u.statutoryPermission(ctx, "payroll.seal")
		if err != nil {
			return err
		}
	}
	for _, k := range scope.order {
		if !k.proposed {
			_, rights, e := s.assignmentRights(ctx, u, k.id, false)
			if e != nil {
				return e
			}
			if !rights.CanRead("history") {
				return forbidden()
			}
		}
		for _, action := range []string{"read", "run", "seal"} {
			if action == "seal" {
				if !k.proposed || seal {
					continue
				}
			} else {
				ok, e := u.permits(ctx, action, k.id, "")
				if e != nil {
					return e
				}
				if ok {
					continue
				}
				if !k.proposed {
					d, e := u.guard.Decide(ctx, a.Intent{Kind: "payroll-attribution-entry", EnterpriseID: u.enterprise, Action: "payroll." + action})
					if e != nil {
						return rightsFailure(e)
					}
					if !d.Allowed {
						return forbidden()
					}
				}
			}
			ok, e := u.permitsAttributions(ctx, action, k.id, scope.objects[k])
			if e != nil {
				return e
			}
			if !ok {
				return forbidden()
			}
		}
	}
	return nil
}
