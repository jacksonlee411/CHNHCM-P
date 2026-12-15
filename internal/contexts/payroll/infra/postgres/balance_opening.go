package postgres

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) balanceAssignments(ctx context.Context, u *unit, person, payer, month, action string) ([]string, error) {
	if !f.ValidID(person) || !f.ValidID(payer) || !f.ValidDate(month+"-01") || s.BalancePosts == nil {
		return nil, missing()
	}
	span := monthPeriod(month)
	posts, e := s.BalancePosts.StatutoryPeriods(ctx, person, span)
	if e != nil {
		return nil, e
	}
	var ids []string
	for _, post := range posts {
		if post.Person != person || !post.Overlaps(span) {
			return nil, missing()
		}
		if post.Employer != payer || slices.Contains(ids, post.Assignment) {
			continue
		}
		facts, e := s.attributions(ctx, u, post.Assignment, span)
		if e != nil {
			return nil, e
		}
		if !slices.ContainsFunc(facts, func(v a.PayrollAttribution) bool { return v.Payer == payer }) {
			return nil, missing()
		}
		ok, e := u.balancePermit(ctx, post.Assignment, action, facts)
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, missing()
		}
		ids = append(ids, post.Assignment)
	}
	if len(ids) == 0 {
		return nil, missing()
	}
	slices.Sort(ids)
	return ids, nil
}

type openingKey struct{ revision, post, source, member string }

func openingIndex(l p.OpeningBalanceLine) openingKey {
	return openingKey{l.Revision, l.Assignment, l.SourceLine, l.Member}
}
func addBalance(x, y int64) (int64, error) {
	if y > 0 && x > math.MaxInt64-y || y < 0 && x < math.MinInt64-y {
		return 0, balanceConflict()
	}
	return x + y, nil
}

// The journal stores signed increments, whereas the opening form displays
// the full unsigned source values as of the selected correction.
func (s *Store) openingAt(ctx context.Context, u *unit, id string) (p.OpeningBalance, bool, error) {
	var v p.OpeningBalance
	var at time.Time
	var current bool
	e := u.tx.QueryRow(ctx, `SELECT b.id::text,b.person_id::text,b.payer_id::text,to_char(b.month,'YYYY-MM'),b.sequence,b.kind,b.source_id::text,
 coalesce(b.previous::text,''),b.recorded_at,NOT EXISTS(SELECT FROM payroll.balance_batch n WHERE n.instance_id=b.instance_id AND n.previous=b.id)
 FROM payroll.balance_batch b WHERE b.instance_id=$1 AND b.id=$2 AND b.kind IN ('opening','correct')`, s.Instance, id).Scan(&v.ID, &v.Person, &v.Payer, &v.Month, &v.Sequence, &v.Action, &v.Source, &v.Previous, &at, &current)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, false, missing()
	}
	if e != nil {
		return v, false, e
	}
	v.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	rows, e := u.tx.Query(ctx, `WITH RECURSIVE chain AS (
 SELECT id,previous,sequence FROM payroll.balance_batch WHERE instance_id=$1 AND id=$2
 UNION ALL SELECT b.id,b.previous,b.sequence FROM payroll.balance_batch b JOIN chain c ON c.previous=b.id AND c.sequence>b.sequence
 WHERE b.instance_id=$1 AND b.person_id=$3 AND b.payer_id=$4 AND b.month=$5 AND b.kind IN ('opening','correct'))
 SELECT e.definition_revision::text,coalesce(e.assignment_id::text,''),e.source_line,e.member,sum(e.cents::numeric*m.sign)::bigint
 FROM chain c JOIN payroll.balance_entry e ON e.instance_id=$1 AND e.batch_id=c.id
 JOIN payroll.balance_member m ON (m.instance_id,m.revision,m.member)=(e.instance_id,e.definition_revision,e.member)
 GROUP BY e.definition_revision,e.assignment_id,e.source_line,e.member ORDER BY min(e.position),e.source_line,e.member`, s.Instance, id, v.Person, v.Payer, v.Month+"-01")
	if e != nil {
		return v, false, e
	}
	v.Lines, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.OpeningBalanceLine, error) {
		var l p.OpeningBalanceLine
		return l, r.Scan(&l.Revision, &l.Assignment, &l.SourceLine, &l.Member, &l.Amount)
	})
	return v, current, e
}
func (s *Store) visibleOpening(ctx context.Context, u *unit, id string) (p.OpeningBalance, error) {
	v, current, e := s.openingAt(ctx, u, id)
	if e != nil {
		return v, e
	}
	ids, e := s.balanceAssignments(ctx, u, v.Person, v.Payer, v.Month, "")
	if e != nil {
		return p.OpeningBalance{}, e
	}
	for _, l := range v.Lines {
		if l.Assignment != "" && !slices.Contains(ids, l.Assignment) {
			return p.OpeningBalance{}, missing()
		}
	}
	_, e = s.balanceAssignments(ctx, u, v.Person, v.Payer, v.Month, "correct")
	v.Capabilities = map[string]p.Capability{"correct": {Allowed: current && e == nil}}
	if hidden(e) {
		e = nil
	}
	return v, e
}
func (s *Store) OpeningBalance(ctx context.Context, cred f.Credentials, id string) (v p.OpeningBalance, err error) {
	if !f.ValidID(id) {
		return v, missing()
	}
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error { var e error; v, e = s.visibleOpening(ctx, u, id); return e })
	return
}
func (s *Store) OpeningBalances(ctx context.Context, cred f.Credentials, person, payer, month string, history bool, n int) (out p.RegularPage[p.OpeningBalance], err error) {
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		if _, e := s.balanceAssignments(ctx, u, person, payer, month, ""); e != nil {
			return e
		}
		rows, e := u.tx.Query(ctx, `SELECT b.id::text FROM payroll.balance_batch b WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3 AND b.month=$4
 AND b.kind IN ('opening','correct') AND ($5 OR NOT EXISTS(SELECT FROM payroll.balance_batch n WHERE n.instance_id=b.instance_id AND n.previous=b.id))
 ORDER BY b.sequence DESC`, s.Instance, person, payer, month+"-01", history)
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return e
		}
		var items []p.OpeningBalance
		for _, id := range ids {
			v, e := s.visibleOpening(ctx, u, id)
			if e != nil {
				return e
			}
			items = append(items, v)
		}
		out = pageOf(items, n)
		return nil
	})
	return
}
func (s *Store) OpenBalance(ctx context.Context, cred f.Credentials, key string, in p.OpeningBalanceCommand) (out p.OpeningBalance, err error) {
	if !f.ValidID(in.Source) || len(in.Lines) == 0 || in.Action != "opening" && in.Action != "correct" || in.Action == "opening" && in.Previous != "" || in.Action == "correct" && !f.ValidID(in.Previous) {
		return out, balanceConflict()
	}
	err = s.within(ctx, cred, "settlement", func(ctx context.Context, u *unit) error {
		assignments, e := s.balanceAssignments(ctx, u, in.Person, in.Payer, in.Month, in.Action)
		if e != nil {
			return e
		}
		id, _, e := s.balanceReceipt(ctx, u, key, "openingBalance", in.Action, in, func() (string, string, error) {
			seq, e := s.balanceLock(ctx, u, in.Person, in.Payer)
			if e != nil {
				return "", "", e
			}
			v := p.OpeningBalance{ID: f.NewID(), Sequence: seq + 1, OpeningBalanceCommand: in}
			if e = s.openingChanges(ctx, u, &v, assignments); e != nil {
				return "", "", e
			}
			return v.ID, v.ID, s.postLines(ctx, u, v)
		})
		if e != nil {
			return e
		}
		out, e = s.visibleOpening(ctx, u, id)
		return e
	})
	return
}

func (s *Store) openingChanges(ctx context.Context, u *unit, v *p.OpeningBalance, assignments []string) error {
	prior := map[openingKey]int64{}
	if v.Action == "correct" {
		old, head, e := s.openingAt(ctx, u, v.Previous)
		if e != nil {
			return e
		}
		if !head || old.Payer != v.Payer || old.Person != v.Person || old.Month != v.Month {
			return balanceConflict()
		}
		for _, l := range old.Lines {
			prior[openingIndex(l)] = l.Amount
		}
	} else {
		var clash bool
		e := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.balance_batch b WHERE b.instance_id=$1 AND b.person_id=$2 AND b.payer_id=$3
 AND ((b.kind='seal' AND b.month<=$4) OR (b.kind='opening' AND b.month=$4)))`, s.Instance, v.Person, v.Payer, v.Month+"-01").Scan(&clash)
		if e != nil {
			return e
		}
		if clash {
			return balanceConflict()
		}
	}
	signed := slices.Clone(v.Lines)
	type dimension struct{ rev, post string }
	totals := map[dimension]int64{}
	missingMembers := map[dimension]map[string]bool{}
	seen := map[[3]string]bool{}
	changed := false
	for i, l := range signed {
		if !f.ValidID(l.Revision) || strings.TrimSpace(l.SourceLine) == "" || strings.TrimSpace(l.SourceLine) != l.SourceLine || l.Amount < 0 {
			return balanceConflict()
		}
		d, head, _, e := s.definitionAt(ctx, u, l.Revision)
		if e != nil {
			return e
		}
		if !d.Includes(v.Month+"-01") || !head && v.Action != "correct" || d.Dimension == "assignment" && !slices.Contains(assignments, l.Assignment) || d.Dimension == "person" && l.Assignment != "" {
			return balanceConflict()
		}
		identity := [3]string{l.Revision, l.SourceLine, l.Member}
		if seen[identity] {
			return balanceConflict()
		}
		seen[identity] = true
		k := dimension{l.Revision, l.Assignment}
		if missingMembers[k] == nil {
			missingMembers[k] = map[string]bool{}
			for _, m := range d.Members {
				missingMembers[k][m.Member] = true
			}
		}
		idx := slices.IndexFunc(d.Members, func(m p.BalanceMember) bool { return m.Member == l.Member })
		if idx < 0 {
			return balanceConflict()
		}
		delete(missingMembers[k], l.Member)
		sign := d.Members[idx].Sign
		totals[k], e = addBalance(totals[k], l.Amount*sign)
		if e != nil {
			return e
		}
		old, ok := prior[openingIndex(l)]
		if !ok && v.Action == "correct" {
			return balanceConflict()
		}
		delete(prior, openingIndex(l))
		signed[i].Amount = (l.Amount - old) * sign
		changed = changed || l.Amount != old
	}
	if len(prior) > 0 || v.Action == "correct" && !changed {
		return balanceConflict()
	}
	for k, n := range totals {
		if n < 0 || len(missingMembers[k]) != 0 {
			return balanceConflict()
		}
	}
	if e := reconcileOpening(v.Lines); e != nil {
		return e
	}
	v.Lines = signed
	return nil
}

// Multiple indicators may independently represent the same monetary
// component. Check the common base before applying correction differences.
func reconcileOpening(lines []p.OpeningBalanceLine) error {
	type part struct{ post, rev, member string }
	sums := map[part]int64{}
	for _, l := range lines {
		k := part{l.Assignment, l.Revision, l.Member}
		total, e := addBalance(sums[k], l.Amount)
		if e != nil {
			return e
		}
		sums[k] = total
	}
	byPost := map[string]map[string]int64{}
	for k, n := range sums {
		if byPost[k.post] == nil {
			byPost[k.post] = map[string]int64{}
		}
		totals := byPost[k.post]
		if prior, ok := totals[k.member]; ok && prior != n {
			return balanceConflict()
		}
		totals[k.member] = n
	}
	for _, totals := range byPost {
		gross, g := totals["GROSS"]
		personal, p := totals["PERSONAL"]
		tax, t := totals["TAX"]
		net, n := totals["NET"]
		if g && (personal > gross || tax > gross-personal || net > gross-personal-tax || n && p && t && net != gross-personal-tax) {
			return balanceConflict()
		}
	}
	return nil
}
