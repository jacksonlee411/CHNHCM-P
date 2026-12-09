package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var _ org.HRManagementDirectory = (*Store)(nil)
var _ org.HRManagementChoiceDirectory = (*Store)(nil)
var _ org.HRManagementCatalog = (*Store)(nil)

func catalogMissing() error {
	return f.Fail(404, "HR_CATALOG_MISSING", "该目录项或所选版本不存在")
}
func catalogUnavailable() error {
	return f.Fail(422, "HR_CATALOG_COVERAGE", "所选范围未覆盖整个使用期间")
}

func (s *Store) catalogTransaction(ctx context.Context, c f.Credentials, write bool, fn func(context.Context, *unit, string) error) error {
	action := access.HRServiceCatalogRead
	if write {
		action = access.HRServiceCatalogMaintain
	}
	return s.catalogWithPurpose(ctx, c, write, action, fn)
}
func (s *Store) catalogWithPurpose(ctx context.Context, c f.Credentials, write bool, action string, fn func(context.Context, *unit, string) error) error {
	return s.withUnit(ctx, c, write, func(u *unit) error {
		ctx = dbtx.With(u.guard.Bind(ctx), u.tx)
		ent, err := s.ManagementEnterpriseID(ctx)
		if err != nil {
			return err
		}
		if err = access.RequireHRServiceCatalog(ctx, u.guard, ent, action); err != nil {
			return err
		}
		if err = fn(ctx, u, ent); err != nil {
			return err
		}
		if err = u.guard.ValidateUse(); err != nil {
			return err
		}
		if write {
			u.Confirm()
		}
		return nil
	})
}

func (s *Store) HRManagementContext(ctx context.Context, c f.Credentials) (out org.HRManagementContext, err error) {
	err = s.withUnit(ctx, c, false, func(u *unit) error {
		ctx = dbtx.With(u.guard.Bind(ctx), u.tx)
		ent, e := s.ManagementEnterpriseID(ctx)
		if e != nil {
			return e
		}
		out.CanRead, e = access.HRServiceCatalogAllowed(ctx, u.guard, ent, access.HRServiceCatalogRead)
		if e != nil {
			return e
		}
		if out.CanRead {
			out.CanMaintain, e = access.HRServiceCatalogAllowed(ctx, u.guard, ent, access.HRServiceCatalogMaintain)
			if e != nil {
				return e
			}
			out.DefaultFirstDay = f.DefaultEffectiveDate
			out.BusinessAt, e = catalogDay(ctx, u, "")
			if e != nil {
				return e
			}
		}
		return u.guard.ValidateUse()
	})
	return
}

func catalogDay(ctx context.Context, u *unit, day string) (string, error) {
	if day == "" {
		now, err := u.Now(ctx)
		return now.In(f.Shanghai).Format(time.DateOnly), err
	}
	if !f.ValidDate(day) {
		return "", d.HRManagementInvalid("报告或查询日期无效")
	}
	return day, nil
}

func catalogIdentity(ctx context.Context, tx pgx.Tx, instance, id, version string) (org.HRManagementItem, error) {
	var item org.HRManagementItem
	if !f.ValidID(id) || version != "" && !f.ValidID(version) {
		return item, catalogMissing()
	}
	err := tx.QueryRow(ctx, `SELECT i.id,i.code,coalesce(i.parent_id::text,''),coalesce(p.code,''),v.version
		FROM organization.hr_management_item i
		JOIN organization.hr_management_head h ON (h.instance_id,h.item_id)=(i.instance_id,i.id)
		JOIN organization.hr_management_publication v ON (v.instance_id,v.item_id,v.version)=(i.instance_id,i.id,coalesce(nullif($3,'')::uuid,h.version))
		LEFT JOIN organization.hr_management_item p ON (p.instance_id,p.id)=(i.instance_id,i.parent_id)
		WHERE i.instance_id=$1 AND i.id=$2`, instance, id, version).Scan(&item.ID, &item.Code, &item.ParentID, &item.ParentCode, &item.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, catalogMissing()
	}
	return item, err
}
func catalogRows(ctx context.Context, tx pgx.Tx, instance string, item org.HRManagementItem) ([]d.HRManagementRow, error) {
	rows, err := tx.Query(ctx, `SELECT m.record_id,m.revision,lower(m.period)::text,coalesce(upper(m.period)::text,''),coalesce((upper(m.period)-1)::text,''),r.name,r.active
	FROM organization.hr_management_member m JOIN organization.hr_management_revision r USING(instance_id,item_id,record_id,revision)
	WHERE m.instance_id=$1 AND m.item_id=$2 AND m.version=$3 ORDER BY lower(m.period)`, instance, item.ID, item.Version)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v d.HRManagementRow, e error) {
		e = r.Scan(&v.RecordID, &v.Revision, &v.From, &v.Until, &v.LastDay, &v.Name, &v.Active)
		return
	})
}

func (s *Store) HRManagementDetail(ctx context.Context, c f.Credentials, id, version, day string) (out org.HRManagementDetail, err error) {
	err = s.catalogTransaction(ctx, c, false, func(ctx context.Context, u *unit, ent string) error {
		day, e := catalogDay(ctx, u, day)
		if e != nil {
			return e
		}
		out.HRManagementItem, e = catalogIdentity(ctx, u.tx, s.Instance, id, version)
		if e != nil {
			return e
		}
		rowsNow, e := catalogRows(ctx, u.tx, s.Instance, out.HRManagementItem)
		if e != nil {
			return e
		}
		out.Rows = make([]org.HRManagementRow, len(rowsNow))
		for i, row := range rowsNow {
			out.Rows[i] = org.HRManagementRow(row)
		}
		if row, ok := d.HRManagementAt(rowsNow, day); ok {
			out.SelectedRecordID = row.RecordID
			out.Name = row.Name
			out.Active = row.Active
			out.Effective = true
		}
		rows, e := u.tx.Query(ctx, `WITH RECURSIVE lineage AS (
 SELECT p.*,0 AS depth FROM organization.hr_management_publication p WHERE instance_id=$1 AND item_id=$2 AND version=$3
 UNION ALL SELECT p.*,child.depth+1 FROM lineage child JOIN organization.hr_management_publication p
 ON (p.instance_id,p.item_id,p.version)=(child.instance_id,child.item_id,child.previous_version))
 SELECT version,coalesce(previous_version::text,''),action,record_id,revision,subject_id,recorded_at FROM lineage ORDER BY depth`, s.Instance, id, out.Version)
		if e != nil {
			return e
		}
		out.History, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v org.HRManagementEvent, e error) {
			e = r.Scan(&v.Version, &v.Previous, &v.Action, &v.RecordID, &v.Revision, &v.Subject, &v.RecordedAt)
			return
		})
		if e != nil {
			return e
		}
		if version == "" {
			out.CanMaintain, e = access.HRServiceCatalogAllowed(ctx, u.guard, ent, access.HRServiceCatalogMaintain)
		}
		return e
	})
	return
}
func (s *Store) HRManagementList(ctx context.Context, c f.Credentials, q org.HRManagementListQuery) (out org.HRManagementList, err error) {
	err = s.catalogTransaction(ctx, c, false, func(ctx context.Context, u *unit, ent string) error {
		day, e := catalogDay(ctx, u, q.Day)
		if e != nil {
			return e
		}
		if q.Page < 1 || q.Page > 1000000 || q.Size < 1 || q.Size > 100 {
			return d.HRManagementInvalid("分页范围无效")
		}
		out.BusinessAt = day
		out.DefaultFirstDay = f.DefaultEffectiveDate
		out.CanMaintain, e = access.HRServiceCatalogAllowed(ctx, u.guard, ent, access.HRServiceCatalogMaintain)
		if e != nil {
			return e
		}
		const view = `WITH listed AS (
			SELECT i.id,i.code,coalesce(i.parent_id::text,'') parent,coalesce(p.code,'') pcode,h.version,r.name,
			       m.period @> $2::date AS effective,r.active AND m.period @> $2::date AS active
			FROM organization.hr_management_item i JOIN organization.hr_management_head h ON (h.instance_id,h.item_id)=(i.instance_id,i.id)
			LEFT JOIN organization.hr_management_item p ON (p.instance_id,p.id)=(i.instance_id,i.parent_id)
			JOIN LATERAL (SELECT v.* FROM organization.hr_management_member v WHERE (v.instance_id,v.item_id,v.version)=(h.instance_id,h.item_id,h.version)
				ORDER BY (v.period @> $2::date) DESC,lower(v.period) LIMIT 1) m ON true
			JOIN organization.hr_management_revision r ON (r.instance_id,r.item_id,r.record_id,r.revision)=(m.instance_id,m.item_id,m.record_id,m.revision)
			WHERE i.instance_id=$1 AND (i.parent_id IS NOT NULL)=$3 AND (strpos(lower(i.code),lower($4))>0 OR strpos(lower(r.name),lower($4))>0)) `
		// The count and requested page share one statement, including an empty final page.
		rows, e := u.tx.Query(ctx, view+`SELECT c.total,x.id::text,x.code,x.parent,x.pcode,x.version::text,x.name,x.effective,x.active
			FROM (SELECT count(*) total FROM listed) c LEFT JOIN LATERAL
			(SELECT * FROM listed ORDER BY pcode,code,id LIMIT $5 OFFSET $6) x ON true ORDER BY x.pcode,x.code,x.id`, s.Instance, day, q.Children, strings.TrimSpace(q.Search), q.Size, (q.Page-1)*q.Size)
		if e != nil {
			return e
		}
		defer rows.Close()
		out.Items = []org.HRManagementItem{}
		for rows.Next() {
			var id, code, parent, pcode, version, name *string
			var effective, active *bool
			if e = rows.Scan(&out.Total, &id, &code, &parent, &pcode, &version, &name, &effective, &active); e != nil {
				return e
			}
			if id != nil {
				out.Items = append(out.Items, org.HRManagementItem{ID: *id, Code: *code, ParentID: *parent, ParentCode: *pcode, Version: *version, Name: *name, Effective: *effective, Active: *active})
			}
		}
		return rows.Err()
	})
	return
}

func (s *Store) LockHRManagementAreas(ctx context.Context, ids []string) error {
	ordered := slices.Clone(ids)
	slices.Sort(ordered)
	for _, id := range slices.Compact(ordered) {
		if !f.ValidID(id) {
			return d.HRManagementInvalid("范围身份无效")
		}
		if err := dbtx.Lock(ctx, fmt.Sprintf("organization/hr-management/%s/%s", s.Instance, id)); err != nil {
			return err
		}
	}
	return nil
}
func hrOriginal(item org.HRManagementItem, row d.HRManagementRow) org.HRManagementOriginal {
	return org.HRManagementOriginal{ID: item.ID, SourceVersion: item.Version, RecordID: row.RecordID, Revision: row.Revision}
}

func (s *Store) HRManagementCoverage(ctx context.Context, t org.HRManagementTarget, span f.Period) ([]org.HRManagementSegment, error) {
	if !span.Valid() {
		return nil, catalogUnavailable()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if err = s.LockHRManagementAreas(ctx, []string{t.AreaID}); err != nil {
		return nil, err
	}
	area, err := catalogIdentity(ctx, tx, s.Instance, t.AreaID, "")
	if err != nil {
		return nil, err
	}
	if area.ParentID != "" {
		return nil, catalogUnavailable()
	}
	ar, err := catalogRows(ctx, tx, s.Instance, area)
	if err != nil {
		return nil, err
	}
	var child org.HRManagementItem
	var cr []d.HRManagementRow
	if t.SubareaID != "" {
		child, err = catalogIdentity(ctx, tx, s.Instance, t.SubareaID, "")
		if err != nil {
			return nil, err
		}
		if child.ParentID != area.ID {
			return nil, catalogUnavailable()
		}
		cr, err = catalogRows(ctx, tx, s.Instance, child)
		if err != nil {
			return nil, err
		}
	}
	days := make([]string, 0, len(ar)+len(cr))
	for _, r := range ar {
		days = append(days, r.From)
	}
	for _, r := range cr {
		days = append(days, r.From)
	}
	var segments []org.HRManagementSegment
	for _, p := range span.Split(days) {
		row, ok := d.HRManagementAt(ar, p.From)
		if !ok || !row.Active {
			return nil, catalogUnavailable()
		}
		seg := org.HRManagementSegment{Period: p, Area: hrOriginal(area, row)}
		if t.SubareaID != "" {
			r, ok := d.HRManagementAt(cr, p.From)
			if !ok || !r.Active {
				return nil, catalogUnavailable()
			}
			ref := hrOriginal(child, r)
			seg.Subarea = &ref
		}
		segments = append(segments, seg)
	}
	return segments, nil
}
