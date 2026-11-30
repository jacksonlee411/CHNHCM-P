package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func (s *Store) BasePayRights(ctx context.Context, subject string, t access.QueryTerm) (out access.BasePayRights, err error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return out, errors.New("salary authorization requires guarded transaction")
	}
	g, err := queryGuard(ctx, tx, subject)
	if err != nil {
		return out, err
	}
	rules, err := g.queryRules(ctx)
	if err != nil {
		return out, err
	}
	var matched []queryRule
	for _, r := range rules {
		if strings.HasPrefix(r.action, "basepay.") && r.matches(t, false) {
			matched = append(matched, r)
		}
	}
	out = salaryRights(matched, g.now)
	out.Retain = func(action, plan string) {
		var used []queryRule
		for _, r := range matched {
			if r.action == "basepay."+action && (action != "use" || plan == "" || r.plan == "" || r.plan == plan) {
				used = append(used, r)
			}
		}
		g.rememberQuery(used, func(now time.Time) bool {
			for _, r := range used {
				if r.live(now) {
					return true
				}
			}
			return false
		})
	}

	return out, nil
}
