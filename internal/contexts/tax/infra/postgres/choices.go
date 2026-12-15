package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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
	caps, err := op.Workspace(ctx)
	if err != nil {
		return empty, err
	}
	day := oneDay(q.BusinessAt)
	var list []p.Choice
	if q.Purpose == "principal" {
		if !caps["tax.setup.read"].Allowed || op.directory.Principals == nil {
			return empty, denied()
		}
		var ids []string
		for _, grant := range op.guard.Grants() {
			if grant.Action == "tax.setup.read" && f.ValidID(grant.StatutoryTargetID) {
				ids = append(ids, grant.StatutoryTargetID)
			}
		}
		slices.Sort(ids)
		owners, err := op.directory.Principals(ctx, "tax_principal", slices.Compact(ids), day)
		if err != nil {
			return empty, err
		}
		for _, o := range owners {
			uses, e := op.principalUses(ctx, o.ID, day, "")
			if unavailable(e) {
				continue
			}
			if e != nil {
				return empty, e
			}
			ref := uses[0].PurposeVersion
			v := p.Source{Kind: "registration", SourceValue: p.SourceValue{Authority: o.ID, Period: day}}
			if e = op.permit(ctx, v, ref, ""); unavailable(e) {
				continue
			} else if e != nil {
				return empty, e
			}
			create := op.permit(ctx, v, ref, "tax.setup")
			if create != nil && !unavailable(create) {
				return empty, create
			}
			list = append(list, p.Choice{Kind: q.Purpose, ID: o.ID, Authority: o.ID, Label: o.Name, Code: o.Code, SourceVersion: ref, Capabilities: map[string]p.Capability{"create": {Allowed: create == nil}}})
		}
	} else {
		if !caps["tax.read"].Allowed {
			return empty, denied()
		}
		var scopes []string
		for _, grant := range op.guard.Grants() {
			id := grant.StatutoryTargetID
			if grant.Action == "tax.read" && f.ValidID(id) && (q.Account == "" || q.Account == id) {
				scopes = append(scopes, id)
			}
		}
		slices.Sort(scopes)
		for _, scope := range slices.Compact(scopes) {
			selected, e := op.scopeChoices(ctx, q, scope)
			if unavailable(e) && q.Purpose != "ledger" {
				continue
			}
			if e != nil {
				return empty, e
			}
			list = append(list, selected...)
		}
	}
	list = slices.DeleteFunc(list, func(v p.Choice) bool { return !matches(q.Search, v.Label, v.Code, v.ID) })
	slices.SortFunc(list, func(a, b p.Choice) int { return strings.Compare(a.Label+a.ID, b.Label+b.ID) })
	return page(list, q.Page), nil
}

// A non-match is local to a ledger choice. Other conflicts, e.g.
// concurrent writes and unclassified guard failures, abort the page.
func skipTaxChoice(purpose string, err error) bool {
	if purpose != "ledger" {
		return unavailable(err)
	}
	var fault *f.Fault
	return errors.As(err, &fault) && (fault.Code == "M11_NO_EMPLOYMENT" || fault.Code == "M11_ACCESS")
}

func (op *Operator) scopeChoices(ctx context.Context, q p.Browse, scope string) ([]p.Choice, error) {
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
	if q.Purpose == "ledger" && errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, originalError(err)
	}
	day := oneDay(q.BusinessAt)
	people, err := op.directory.Posts.StatutoryCandidates(ctx, owner, day)
	if err != nil {
		return nil, err
	}
	var list []p.Choice
	scopeCaps := map[string]p.Capability{}
	for _, person := range people {
		if q.Person != "" && person != q.Person {
			continue
		}
		// Check the person on the actual registration before invoking M04
		// and M02. A different person's missing purpose must not leak via a
		// failed page. Matching entries still require their original spans.
		basis := p.Source{Kind: "identity", ID: id, Revision: revision, SourceValue: p.SourceValue{Person: person, Scope: scope, Period: day}}
		if e := op.permit(ctx, basis, revision, ""); skipTaxChoice(q.Purpose, e) {
			continue
		} else if e != nil {
			return nil, e
		}
		spans, e := op.employment(ctx, person, owner, day)
		if skipTaxChoice(q.Purpose, e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if q.Assignment != "" && !slices.ContainsFunc(spans, func(v p.SourceSlice) bool { return v.Assignment == q.Assignment }) {
			continue
		}
		if e = op.allowSpans(ctx, scope, person, revision, "", spans); skipTaxChoice(q.Purpose, e) {
			continue
		} else if e != nil {
			return nil, e
		}
		who, e := op.directory.People.StatutoryPerson(ctx, person)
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
			if e != nil && !skipTaxChoice(q.Purpose, e) {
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
			posts, e := op.directory.Posts.StatutoryPeriods(ctx, person, day)
			if e != nil {
				return nil, e
			}
			for _, post := range posts {
				if post.Employer != owner || q.Assignment != "" && post.Assignment != q.Assignment {
					continue
				}
				v := base
				v.ID, v.Assignment, v.SourceVersion = post.Assignment, post.Assignment, post.Source
				v.Label = fmt.Sprintf("%s · 任职 %d", who.Name, post.RecordNumber)
				list = append(list, v)
			}
		case "proposal":
			if op.directory.Proposals == nil {
				return nil, pending()
			}
			plans, e := op.directory.Proposals(ctx, person, owner, q.Assignment, q.BusinessAt)
			if e != nil {
				return nil, e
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
			ledger, err = op.ReadLedger(ctx, v.ID, 0)
			if err != nil {
				var fault *f.Fault
				if errors.As(err, &fault) && fault.Code == "STATUTORY_ORIGINAL" {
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
