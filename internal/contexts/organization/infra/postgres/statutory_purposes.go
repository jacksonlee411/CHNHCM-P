package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	app "chnhcm.local/chnhcm/internal/contexts/organization/application/legalentity"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"chnhcm.local/chnhcm/internal/platform/rulesource"
	"github.com/jackc/pgx/v5"
)

func statutoryRole(kind string, period f.Period) (string, error) {
	start, err := time.Parse(time.DateOnly, period.From)
	if err == nil && period.Valid() && (period.Until == start.AddDate(0, 0, 1).Format(time.DateOnly) || period.From == "9999-12-31" && period.Until == "") {
		switch kind {
		case "tax_principal":
			return "withholding", nil
		case "contribution_principal":
			return "contribution", nil
		}
	}
	return "", f.Fail(400, "M02_STATUTORY_TARGET", "请选择有效的税费主体用途与业务日")
}

func statutoryIDs(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// StatutoryTargets is the single-day directory used by X03 after its root
// management check. Only that lookup may list the dimension with a nil filter.
// Publication, grants and M11 labels for individually authorized principals
// pass explicit IDs and protect the selected sources until the caller commits.
func (s *Store) StatutoryTargets(ctx context.Context, kind string, ids []string, period f.Period) ([]access.Target, error) {
	role, err := statutoryRole(kind, period)
	if err != nil {
		return nil, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if ids != nil {
		if len(ids) == 0 {
			return []access.Target{}, nil
		}
		s.historyCatalog.Enter()
		defer s.historyCatalog.Leave()
		ids = statutoryIDs(ids)
		lu := legalentityUnit{unit: &unit{tx: tx, instance: s.Instance, catalog: &s.historyCatalog}}
		for _, id := range ids {
			if !f.ValidID(id) {
				return nil, f.Fail(400, "M02_STATUTORY_TARGET", "税费主体标识无效")
			}
			if err := lu.lockEntity(ctx, id, false); err != nil {
				return nil, err
			}
		}
	}
	// Choose the current source before testing role and day. Otherwise a
	// withdrawn declaration could still match through an older version.
	// Keep each dated lookup on (instance, object). With the optional ID
	// filter the planner can otherwise rescan all labels per selected ID.
	rows, err := tx.Query(ctx, `SELECT h.legal_entity_id::text,h.code,d.name
 FROM organization.legal_entity h
 JOIN LATERAL (SELECT name FROM organization.legal_entity_read
    WHERE (instance_id,object_id)=(h.instance_id,h.legal_entity_id)
    AND state='active' AND valid_period @> $3::date OFFSET 0) d ON true
 JOIN LATERAL (SELECT version FROM organization.legal_purpose_source
    WHERE instance_id=h.instance_id AND owner_id=h.legal_entity_id ORDER BY sequence DESC LIMIT 1) src ON true
 WHERE h.instance_id=$1 AND ($2::uuid[] IS NULL OR h.legal_entity_id=ANY($2))
 AND 1=(SELECT count(*) FROM organization.legal_purpose_member m
    WHERE (m.instance_id,m.owner_id,m.version)=(h.instance_id,h.legal_entity_id,src.version)
    AND m.member_kind='declaration' AND m.purpose_role=$4 AND m.period @> $3::date)
 ORDER BY h.code,h.legal_entity_id`, s.Instance, ids, period.From, role)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.Target, error) {
		t := access.Target{Kind: kind}
		err := r.Scan(&t.ID, &t.Code, &t.Name)
		return t, err
	})
}

func statutoryPurposeError(err error) error {
	var fault *f.Fault
	if errors.As(err, &fault) && (fault.Status == 403 || fault.Status == 404 || fault.Status == 409) {
		return f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "当前安排不满足办理条件")
	}
	return err
}

// CheckStatutoryPurpose is internal to the guarded M11/M12 operation. The
// caller authorizes the actual person, purpose and scope before calling it.
// No general directory privilege is granted and no entity label is returned.
func (s *Store) CheckStatutoryPurpose(ctx context.Context, guard access.Guard, entity string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
	return s.checkStatutory(ctx, guard, entity, in, false)
}

// CheckStatutoryPrincipal is only for the separately authorized configuration
// of the principal. The personal operation must use CheckStatutoryPurpose.
func (s *Store) CheckStatutoryPrincipal(ctx context.Context, guard access.Guard, entity string, in org.PurposeCheck) ([]org.LegalAdoption, error) {
	return s.checkStatutory(ctx, guard, entity, in, true)
}

// A guard failure cannot supply the qualification decision, even when a
// downstream adapter happens to preserve a nested purpose error.
func validateStatutoryGuard(guard access.Guard) error {
	err := guard.ValidateUse()
	if org.IsStatutoryPurposeInapplicable(err) {
		return statutoryPurposeError(err)
	}
	return err
}

func (s *Store) checkStatutory(ctx context.Context, guard access.Guard, entity string, in org.PurposeCheck, principalOnly bool) ([]org.LegalAdoption, error) {
	if in.Role != "withholding" && in.Role != "contribution" && !(principalOnly && in.Role == "employer") {
		return nil, f.Fail(400, "M02_STATUTORY_TARGET", "税费主体用途无效")
	}
	return s.guardedQualification(ctx, guard, entity, in, principalOnly)
}

func (s *Store) guardedQualification(ctx context.Context, guard access.Guard, entity string, in org.PurposeCheck, principalOnly bool) ([]org.LegalAdoption, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if guard == nil || guard.Principal().InstanceID != s.Instance || !f.ValidID(guard.Principal().ID) {
		return nil, f.Fail(403, "ACCESS_DENIED", "当前操作不可用")
	}
	if err := validateStatutoryGuard(guard); err != nil {
		return nil, err
	}
	if !in.Period.Valid() ||
		!f.ValidID(entity) || in.BU != "" && !f.ValidID(in.BU) || in.Location != "" && !f.ValidID(in.Location) {
		return nil, f.Fail(400, "M02_STATUTORY_TARGET", "税费主体、作用段或绑定无效")
	}
	q := purposeQuery{entity, in.Role, in.BU, in.Location, in.Period, principalOnly}
	cache, _ := ctx.Value(payrollQualificationKey{}).(*qualifiedPayroll)
	save, child := tx.(purposeSavepoint)
	if cache != nil && (cache.store != s || (cache.tx != tx && (!child || !save.IsSavepointOf(cache.tx))) || in.Expected != "") {
		cache = nil
	}
	if cache != nil {
		if rows, ok := cache.locked[q]; ok {
			if err = validateStatutoryGuard(guard); err != nil {
				return nil, err
			}
			return statutoryResult(cloneLegalAdoptions(rows), false, in.Adopted)
		}
	}
	s.historyCatalog.Enter()
	defer s.historyCatalog.Leave()
	lu := &legalentityUnit{unit: &unit{tx: tx, instance: s.Instance, guard: guard, catalog: &s.historyCatalog}}
	if err := lu.lockEntity(ctx, entity, false); err != nil {
		return nil, statutoryPurposeError(err)
	}
	state, err := lu.Load(ctx, entity, "")
	if err != nil {
		return nil, statutoryPurposeError(err)
	}
	if state.Timeline.ID != entity {
		return nil, f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "当前安排不满足办理条件")
	}
	u := purposeUnit{legalentityUnit: lu, entity: state, Store: rulesource.Store[org.LegalPurpose]{
		SQL: purposeSQL, Tx: tx, Instance: s.Instance, Owner: entity,
	}}
	version, err := u.Head(ctx)
	if err != nil {
		return nil, statutoryPurposeError(err)
	}
	rows, err := u.Store.Load(ctx, version)
	if err != nil {
		return nil, statutoryPurposeError(err)
	}
	active := func(kind, target string, period f.Period) (bool, error) {
		records, err := u.purposeTargetRecords(ctx, kind, target, true, true)
		if err != nil {
			return false, err
		}
		return app.StatutoryTargetActive(period, records)
	}
	records, err := qualificationRecords(state.Timeline.Records, true)
	if err != nil {
		return nil, statutoryPurposeError(err)
	}
	var got []org.LegalAdoption
	var gap bool
	if in.Role == "payroll" {
		got, gap, err = app.CheckPayrollQualification(in, state.Timeline.Source, version, records, rows, active)
	} else {
		got, gap, err = app.CheckStatutoryQualification(in, state.Timeline.Source, version, records, rows, principalOnly, active)
	}
	if err != nil {
		return nil, statutoryPurposeError(err)
	}
	if err = validateStatutoryGuard(guard); err != nil {
		return nil, err
	}
	if cache != nil && !gap && len(got) > 0 {
		snapshot := cloneLegalAdoptions(got)
		publish := func() { cache.locked[q] = snapshot }
		if tx == cache.tx {
			publish()
		} else {
			save.OnRelease(publish)
		}
	}
	return statutoryResult(got, gap, in.Adopted)
}

func statutoryResult(got []org.LegalAdoption, gap bool, expected []org.LegalAdoption) ([]org.LegalAdoption, error) {
	if expected != nil && (gap || !reflect.DeepEqual(expected, got)) {
		return nil, f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "当前安排不满足办理条件")
	}
	if gap {
		return nil, org.StatutoryPurposeInapplicable()
	}
	return got, nil
}

type payrollQualificationKey struct{}
type purposeQuery struct {
	entity, role, bu, location string
	period                     f.Period
	principal                  bool
}
type qualifiedPayroll struct {
	store  *Store
	tx     pgx.Tx
	locked map[purposeQuery][]org.LegalAdoption
}

func (s *Store) PayrollQualificationReads(ctx context.Context) context.Context {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return ctx
	}
	return context.WithValue(ctx, payrollQualificationKey{}, &qualifiedPayroll{store: s, tx: tx, locked: map[purposeQuery][]org.LegalAdoption{}})
}

type purposeSavepoint interface {
	IsSavepointOf(pgx.Tx) bool
	OnRelease(func())
}

func cloneLegalAdoptions(v []org.LegalAdoption) []org.LegalAdoption {
	rows := slices.Clone(v)
	for i := range rows {
		rows[i].Bindings = slices.Clone(rows[i].Bindings)
	}
	return rows
}
