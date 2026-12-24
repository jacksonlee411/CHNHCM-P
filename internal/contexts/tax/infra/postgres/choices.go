package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (op *Operator) Choices(ctx context.Context, q p.Browse) (p.Page[p.Choice], error) {
	var empty p.Page[p.Choice]
	if !validBrowse(q) || !slices.Contains([]string{"principal", "withholding", "registration", "person", "assignment", "ledger", "commitment", "proposal", "assessment"}, q.Purpose) {
		return empty, pending()
	}
	caps, grants, err := op.workspace(ctx)
	if err != nil {
		return empty, err
	}
	day := oneDay(q.BusinessAt)
	var list []p.Choice
	if q.Purpose == "principal" {
		if !caps["tax.setup.read"].Allowed || op.directory.Principals == nil {
			return empty, denied()
		}
		list, err = op.principalChoices(ctx, day, grants)
		if err != nil {
			return empty, err
		}
	} else {
		if !caps["tax.read"].Allowed {
			return empty, denied()
		}
		scopes := make(map[string]map[string]bool)
		var ids []string
		for _, grant := range grants {
			id, person := grant.StatutoryTargetID, grant.StatutoryPersonID
			if !taxReader(grant, false) || q.Account != "" && id != q.Account ||
				q.Person != "" && person != "" && person != q.Person {
				continue
			}
			if scopes[id] == nil {
				scopes[id] = map[string]bool{}
				ids = append(ids, id)
			}
			scopes[id][person] = true
		}
		slices.Sort(ids)
		for _, scope := range ids {
			selected, e := op.scopeChoices(ctx, q, scope, scopes[scope])
			if e != nil {
				return empty, e
			}
			list = append(list, selected...)
		}
	}
	if err := op.guard.ValidateUse(); err != nil {
		return empty, guardFailure(err)
	}
	list = slices.DeleteFunc(list, func(v p.Choice) bool { return !matches(q.Search, v.Label, v.Code, v.ID) })
	slices.SortFunc(list, func(a, b p.Choice) int { return strings.Compare(a.Label+a.ID, b.Label+b.ID) })
	return page(list, q.Page), nil
}

// The initial guard projection bounds both source lists and choices.
// An all-person replacement may keep a read valid, never add a new row.
func taxReader(g a.Grant, configuration bool) bool {
	if !f.ValidID(g.ScopeID) || !f.ValidID(g.StatutoryTargetID) {
		return false
	}
	if configuration {
		return g.Action == "tax.setup.read" && g.ScopeKind == "tax_principal" &&
			g.StatutoryPersonID == "" && slices.Contains(g.ReadFields, "taxSetup")
	}
	return g.Action == "tax.read" && slices.Contains(g.ReadFields, "taxBasis") &&
		(g.ScopeKind == "tax_withholding" && f.ValidID(g.StatutoryPersonID) ||
			g.ScopeKind == "tax_withholding_all" && g.StatutoryPersonID == "")
}

func (op *Operator) principalChoices(ctx context.Context, day f.Period, grants []a.Grant) ([]p.Choice, error) {
	var ids []string
	for _, grant := range grants {
		if taxReader(grant, true) {
			ids = append(ids, grant.StatutoryTargetID)
		}
	}
	slices.Sort(ids)
	var allowed []string
	choices := make(map[string]p.Choice)
	for _, id := range slices.Compact(ids) {
		uses, err := op.principalUses(ctx, id, day, "")
		if cause := op.guard.UseError(); cause != nil {
			return nil, guardFailure(cause)
		}
		if org.IsStatutoryPurposeInapplicable(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		ref := uses[0].PurposeVersion
		v := p.Source{Kind: "registration", SourceValue: p.SourceValue{Authority: id, Period: day}}
		if err = op.permit(ctx, v, ref, ""); unavailable(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		create := op.permit(ctx, v, ref, "tax.setup")
		if create != nil && !unavailable(create) {
			return nil, create
		}
		choices[id] = p.Choice{Kind: "principal", ID: id, Authority: id, SourceVersion: ref, Capabilities: map[string]p.Capability{"create": {Allowed: create == nil}}}
		allowed = append(allowed, id)
	}
	if len(allowed) == 0 {
		return nil, nil // nil at the M02 directory means the entire instance.
	}
	if err := op.guard.ValidateUse(); err != nil {
		return nil, guardFailure(err)
	}
	owners, err := op.directory.Principals(ctx, "tax_principal", allowed, day)
	if err != nil {
		return nil, VerificationFailure(err)
	}
	if len(owners) != len(choices) {
		return nil, VerificationFailure(errors.New("incomplete tax principal directory"))
	}
	list := make([]p.Choice, 0, len(owners))
	for _, o := range owners {
		v, ok := choices[o.ID]
		if !ok || o.Kind != "tax_principal" || strings.TrimSpace(o.Name) == "" || strings.TrimSpace(o.Code) == "" {
			return nil, VerificationFailure(errors.New("invalid tax principal directory"))
		}
		delete(choices, o.ID)
		v.Label, v.Code = o.Name, o.Code
		list = append(list, v)
	}
	return list, nil
}

func (op *Operator) scopeChoices(ctx context.Context, q p.Browse, scope string, allowed map[string]bool) ([]p.Choice, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if q.Purpose == "assessment" {
		if !f.ValidID(q.Assignment) {
			return nil, pending()
		}
		rows, err := tx.Query(ctx, `SELECT a.revision::text,a.person_id::text,r.proposal_revision::text,to_char(r.planned_date,'YYYY-MM-DD'),r.planned_order
 FROM tax.assessment a JOIN tax.regular_assessment r USING(instance_id,revision)
 JOIN tax.ledger l ON (l.instance_id,l.id)=(r.instance_id,r.ledger_id)
 WHERE a.instance_id=$1 AND l.scope_id=$2 AND a.assignment_id=$3 AND a.month=$4
 AND ($5::text='' OR a.person_id=nullif($5,'')::uuid) ORDER BY a.ordinal`, op.Instance, scope, q.Assignment, q.BusinessAt[:7]+"-01", q.Person)
		if err != nil {
			return nil, err
		}
		entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.Choice, error) {
			v := p.Choice{Kind: q.Purpose, Account: scope, Assignment: q.Assignment}
			var date string
			var order int64
			e := row.Scan(&v.Revision, &v.Person, &v.SourceVersion, &date, &order)
			v.ID, v.Code = v.Revision, v.Revision
			v.Label = fmt.Sprintf("%s · 第 %d 笔 · %s", date, order, v.Revision)
			return v, e
		})
		if err != nil {
			return nil, err
		}
		var visible []p.Choice
		for _, v := range entries {
			if !allowed[""] && !allowed[v.Person] {
				continue
			}
			err = op.allowAssessment(ctx, v.Revision, "")
			if unavailable(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			visible = append(visible, v)
		}
		return visible, nil
	}
	owner, err := op.owner(ctx, scope)
	if err != nil {
		return nil, err
	}
	var id, revision string
	err = tx.QueryRow(ctx, `SELECT r.id::text,r.revision::text FROM tax.source_record r WHERE r.instance_id=$1 AND r.scope_id=$2
 AND r.kind='registration' AND r.action<>'delete' AND r.period @> $3::date
 AND NOT EXISTS(SELECT FROM tax.source_record newer WHERE newer.instance_id=r.instance_id AND newer.previous=r.revision)`, op.Instance, scope, q.BusinessAt).Scan(&id, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, originalError(err)
	}
	day := oneDay(q.BusinessAt)
	people, err := op.directory.Posts.StatutoryCandidates(ctx, owner, day)
	if err != nil {
		return nil, VerificationFailure(err)
	}
	var list []p.Choice
	scopeCaps := map[string]p.Capability{}
	for _, person := range people {
		if !allowed[""] && !allowed[person] || q.Person != "" && person != q.Person {
			continue
		}
		// Check the person on the actual registration before invoking M04
		// and M02. A different person's missing purpose must not leak via a
		// failed page. Matching entries still require their original spans.
		basis := p.Source{Kind: "identity", ID: id, Revision: revision, SourceValue: p.SourceValue{Person: person, Scope: scope, Period: day}}
		if e := op.permit(ctx, basis, revision, ""); unavailable(e) {
			continue
		} else if e != nil {
			return nil, e
		}
		numbers := map[string]int{}
		spans, e := op.employmentAt(ctx, person, owner, day, numbers)
		if unavailable(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if q.Assignment != "" && !slices.ContainsFunc(spans, func(v p.SourceSlice) bool { return v.Assignment == q.Assignment }) {
			continue
		}
		if e = op.allowSpans(ctx, scope, person, revision, "", spans); unavailable(e) {
			continue
		} else if e != nil {
			return nil, e
		}
		who, e := op.person(ctx, person)
		if unavailable(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		caps := map[string]p.Capability{}
		for key, action := range map[string]string{"create": "tax.identity", "opening": "tax.opening", "evaluate": "tax.evaluate", "recognize": "tax.recognize"} {
			v := p.Source{Kind: "identity", SourceValue: p.SourceValue{Person: person, Scope: scope, Period: day}}
			if key == "opening" {
				v.Kind = "opening"
			}
			e := op.permit(ctx, v, spans[0].Source, action)
			if e != nil && !unavailable(e) {
				return nil, e
			}
			caps[key] = p.Capability{Allowed: e == nil}
			if e == nil {
				scopeCaps[key] = caps[key]
			}
		}
		base := p.Choice{Kind: q.Purpose, ID: person, Person: person, Account: scope, Authority: owner, Label: who.Name, Code: who.Number, SourceVersion: who.SourceVersion, Capabilities: caps}
		switch q.Purpose {
		case "withholding", "registration":
			if len(list) == 0 {
				v := p.Choice{Kind: q.Purpose, ID: scope, Account: scope, Authority: owner, Revision: revision, SourceVersion: revision, Label: "扣缴范围 " + scope, Capabilities: scopeCaps}
				if q.Purpose == "registration" {
					v.ID = id
					v.Label = "扣缴登记 " + id
				}
				list = append(list, v)
			}
		case "person":
			list = append(list, base)
		case "assignment":
			for _, post := range spans {
				if post.Employer != owner || q.Assignment != "" && post.Assignment != q.Assignment {
					continue
				}
				v := base
				v.ID, v.Assignment, v.SourceVersion = post.Assignment, post.Assignment, post.Source
				v.Label = fmt.Sprintf("%s · 任职 %d", who.Name, numbers[post.Assignment])
				list = append(list, v)
			}
		case "proposal":
			if op.directory.Proposals == nil {
				return nil, pending()
			}
			plans, e := op.directory.Proposals(ctx, person, owner, q.Assignment, q.BusinessAt)
			if e != nil {
				return nil, VerificationFailure(e)
			}
			for _, v := range plans {
				if !slices.ContainsFunc(spans, func(x p.SourceSlice) bool { return x.Assignment == v.Assignment }) {
					continue
				}
				v.Account, v.Capabilities = scope, caps
				list = append(list, v)
			}
		case "ledger", "commitment":
			rows, e := op.ledgerChoices(ctx, tx, base, q)
			if e != nil {
				return nil, e
			}
			list = append(list, rows...)
		}
	}
	return list, nil
}

func (op *Operator) ledgerChoices(ctx context.Context, tx pgx.Tx, base p.Choice, q p.Browse) ([]p.Choice, error) {
	sql := `SELECT l.id::text,o.revision::text,l.income_year::text FROM tax.ledger l JOIN tax.opening o ON (o.instance_id,o.ledger_id)=(l.instance_id,l.id)
 WHERE l.instance_id=$1 AND l.scope_id=$2 AND l.person_id=$3 AND l.income_year=$4::text::integer
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE n.instance_id=o.instance_id AND n.previous=o.revision)`
	if q.Purpose == "commitment" {
		sql = `SELECT c.id::text,c.revision::text,to_char(r.planned_date,'YYYY-MM-DD') FROM tax.promise c JOIN tax.regular_assessment r USING(instance_id,revision)
 JOIN tax.ledger l ON (l.instance_id,l.id)=(r.instance_id,r.ledger_id)
 WHERE l.instance_id=$1 AND l.scope_id=$2 AND l.person_id=$3 AND l.income_year=$4::text::integer`
	}
	rows, err := tx.Query(ctx, sql, op.Instance, base.Account, base.Person, q.BusinessAt[:4])
	if err != nil {
		return nil, err
	}
	choices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.Choice, error) {
		v := base
		var date string
		e := row.Scan(&v.ID, &v.Revision, &date)
		v.Label += " · " + date
		v.Code = v.ID
		return v, e
	})
	if err != nil {
		return nil, err
	}
	var list []p.Choice
	for _, v := range choices {
		if q.Purpose == "commitment" {
			ref, e := op.OriginalAssessment(ctx, v.Revision)
			if e != nil {
				return nil, e
			}
			if q.Assignment != "" && q.Assignment != ref.Assignment {
				continue
			}
			v.Assignment = ref.Assignment
			err = op.allowAssessment(ctx, v.Revision, "")
		} else {
			var ledger p.LedgerView
			ledger, err = op.readLedger(ctx, v.ID, 0)
			if err != nil {
				if unavailable(err) {
					continue
				}
				return nil, err
			}
			v.Revision = ledger.Opening
		}
		if unavailable(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, nil
}
