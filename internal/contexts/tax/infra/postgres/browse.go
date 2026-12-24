package postgres

import (
	"context"
	"slices"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func validBrowse(q p.Browse) bool {
	for _, id := range []string{q.Account, q.Person, q.Assignment} {
		if id != "" && !f.ValidID(id) {
			return false
		}
	}
	return q.Page > 0 && q.Page <= 1000000 && len(q.Search) <= 200 && f.ValidDate(q.BusinessAt)
}

func page[T any](list []T, n int) p.Page[T] {
	start, end := min((n-1)*20, len(list)), min(n*20, len(list))
	return p.Page[T]{Page: n, Items: append([]T{}, list[start:end]...), HasMore: end < len(list)}
}

func matches(q string, fields ...string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return slices.ContainsFunc(fields, func(v string) bool { return strings.Contains(strings.ToLower(v), q) })
}

func (op *Operator) Sources(ctx context.Context, kind string, q p.Browse) (p.Page[p.Source], error) {
	var empty p.Page[p.Source]
	if !validBrowse(q) {
		return empty, pending()
	}
	caps, grants, err := op.workspace(ctx)
	if err != nil {
		return empty, err
	}
	if setup(kind) && !caps["tax.setup.read"].Allowed || !setup(kind) && !caps["tax.read"].Allowed {
		return empty, denied()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	var targets, people []string
	for _, grant := range grants {
		if taxReader(grant, setup(kind)) {
			targets = append(targets, grant.StatutoryTargetID)
			people = append(people, grant.StatutoryPersonID)
		}
	}
	rows, err := tx.Query(ctx, `SELECT r.id::text,r.revision::text FROM tax.source_record r
 JOIN tax.withholding_scope w ON (w.instance_id,w.id)=(r.instance_id,r.scope_id)
 WHERE EXISTS (SELECT FROM unnest($8::uuid[], $9::text[]) g(target,person)
   WHERE g.target=CASE WHEN r.person_id IS NULL THEN w.authority_id ELSE r.scope_id END
     AND (g.person='' OR r.person_id=nullif(g.person,'')::uuid)) AND r.instance_id=$1 AND r.kind=$2 AND ($3 OR (r.action<>'delete' AND r.period @> $4::date
 AND NOT EXISTS(SELECT FROM tax.source_record n WHERE (n.instance_id,n.id,n.previous)=(r.instance_id,r.id,r.revision) OFFSET 0)))
 AND ($5='' OR r.scope_id=nullif($5,'')::uuid) AND ($6='' OR r.person_id=nullif($6,'')::uuid)
 AND ($7='' OR EXISTS (SELECT FROM tax.tax_identity i WHERE i.instance_id=r.instance_id AND i.revision=CASE WHEN r.action='delete' THEN r.previous ELSE r.revision END AND i.assignment_id=nullif($7,'')::uuid))
 ORDER BY r.ordinal DESC`, op.Instance, kind, q.History, q.BusinessAt, q.Account, q.Person, q.Assignment, targets, people)
	if err != nil {
		return empty, err
	}
	type ref struct{ ID, Revision string }
	refs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ref])
	if err != nil {
		return empty, err
	}
	var visible []p.Source
	for _, r := range refs {
		v, err := op.original(ctx, kind, r.ID, r.Revision)
		if unavailable(err) {
			continue
		}
		if err != nil {
			return empty, err
		}
		fields := []string{v.ID, v.Revision, v.From, v.Until}
		switch {
		case v.Registration != nil:
			fields = append(fields, v.Registration.Number, v.Registration.Region)
		case v.Policy != nil:
			fields = append(fields, v.Policy.Reference, v.Policy.Region)
		case v.Identity != nil:
			fields = append(fields, v.Identity.Evidence)
		case v.Opening != nil:
			fields = append(fields, v.Opening.Origin)
		case v.Deduction != nil:
			fields = append(fields, v.Deduction.Item, v.Deduction.Proof)
		}
		if matches(q.Search, fields...) {
			visible = append(visible, v)
		}
		if len(visible) > 20*q.Page {
			break
		}
	}
	if err = op.guard.ValidateUse(); err != nil {
		return empty, guardFailure(err)
	}
	return page(visible, q.Page), nil
}

func (op *Operator) Receipt(ctx context.Context, key string) (p.Receipt, error) {
	if !f.ValidID(key) {
		return p.Receipt{}, f.Fail(400, "M11_REQUEST", "请核对请求号")
	}
	v, err := op.visibleReceipt(ctx, key)
	if err != nil {
		if err == pgx.ErrNoRows || unavailable(err) || decisionOf(err) == noBasis {
			return p.Receipt{}, f.Fail(404, "M11_RECEIPT", "未找到可见的请求回执")
		}
		return p.Receipt{}, err
	}
	return v, nil
}

func (op *Operator) visibleReceipt(ctx context.Context, key string) (p.Receipt, error) {
	var r p.Receipt
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return r, err
	}
	if err = dbtx.Lock(ctx, "tax/request/"+op.Instance+"/"+op.guard.Principal().ID+"/"+key); err != nil {
		return r, err
	}
	r.RequestID = key
	err = tx.QueryRow(ctx, `SELECT action,kind,original_id::text,revision::text FROM tax.command_receipt
 WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, op.Instance, op.guard.Principal().ID, key).Scan(&r.Action, &r.Original.Kind, &r.Original.ID, &r.Original.Revision)
	if err != nil {
		return p.Receipt{}, originalError(err)
	}
	return op.checkReceipt(ctx, r)
}

// Both passive reads and replay of a command require the permissions
// attached to its original action, regardless of the new request body.
func (op *Operator) checkReceipt(ctx context.Context, r p.Receipt) (p.Receipt, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return p.Receipt{}, err
	}
	switch r.Original.Kind {
	case "assessment", "recognition":
		if r.Original.Kind == "assessment" && r.Action != "evaluate" || r.Original.Kind == "recognition" && r.Action != "recognize" {
			return p.Receipt{}, pending()
		}
		action := "tax.evaluate"
		if r.Original.Kind == "recognition" {
			action = "tax.recognize"
		}
		if err = op.allowAssessment(ctx, r.Original.Revision, action); err != nil {
			return p.Receipt{}, err
		}
		err = tx.QueryRow(ctx, `SELECT assignment_id::text,to_char(month,'YYYY-MM') FROM tax.assessment
 WHERE instance_id=$1 AND revision=$2`, op.Instance, r.Original.Revision).Scan(&r.Assignment, &r.Month)
		if err != nil {
			return p.Receipt{}, originalError(err)
		}
	case "registration", "policy", "opening", "identity", "deduction":
		v, err := op.Source(ctx, r.Original.Kind, r.Original.ID, r.Original.Revision)
		if err != nil {
			return p.Receipt{}, err
		}
		if v.Action != r.Action {
			return p.Receipt{}, pending()
		}
		if r.Action == "correct" {
			before, e := op.Source(ctx, r.Original.Kind, r.Original.ID, v.Previous)
			if e != nil {
				return p.Receipt{}, e
			}
			if e = op.priorAccess(ctx, before, r.Action); e != nil {
				return p.Receipt{}, e
			}
		}
		if err = op.priorAccess(ctx, v, r.Action); err != nil {
			return p.Receipt{}, err
		}
	default:
		return p.Receipt{}, denied()
	}
	return r, nil
}
