package postgres

import (
	"context"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

const catalogChoiceSize = 50

func (s *Store) HRManagementChoices(ctx context.Context, q org.HRManagementChoiceQuery) ([]org.HRManagementChoice, bool, error) {
	return s.catalogChoices(ctx, q, q.Children || q.AreaID != "", q.Children)
}

// Both the selected child and its parent must have a covering active row on
// the same day. Names and original identities come from those very rows.
func (s *Store) catalogChoices(ctx context.Context, q org.HRManagementChoiceQuery, children, searchGrantLabel bool) ([]org.HRManagementChoice, bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, false, err
	}
	if !f.ValidDate(q.BusinessAt) || q.AreaID != "" && !f.ValidID(q.AreaID) || q.Page < 1 || q.Page > 1000000 {
		return nil, false, d.HRManagementInvalid("目录候选查询无效")
	}
	for _, id := range q.IDs {
		if !f.ValidID(id) {
			return nil, false, d.HRManagementInvalid("目录身份无效")
		}
	}
	rows, err := tx.Query(ctx, `WITH active AS (
	 SELECT i.id,i.parent_id,i.code,m.version,m.record_id,m.revision,r.name FROM organization.hr_management_item i
	 JOIN organization.hr_management_head h ON (h.instance_id,h.item_id)=(i.instance_id,i.id)
	 JOIN organization.hr_management_member m ON (m.instance_id,m.item_id,m.version)=(h.instance_id,h.item_id,h.version) AND m.period @> $2::date
	 JOIN organization.hr_management_revision r ON (r.instance_id,r.item_id,r.record_id,r.revision)=(m.instance_id,m.item_id,m.record_id,m.revision)
	 WHERE i.instance_id=$1 AND r.active)
	SELECT x.id,x.code,x.name,x.version,x.record_id,x.revision,coalesce(p.id::text,''),coalesce(p.code,''),coalesce(p.name,''),
	 coalesce(p.version::text,''),coalesce(p.record_id::text,''),coalesce(p.revision::text,'') FROM active x LEFT JOIN active p ON p.id=x.parent_id
	 WHERE (x.parent_id IS NOT NULL)=$3 AND (x.parent_id IS NULL OR p.id IS NOT NULL)
	 AND ($4::uuid IS NULL OR x.parent_id=$4) AND ($5::uuid[] IS NULL OR x.id=ANY($5))
	 AND (strpos(lower(x.code),lower($6))>0 OR strpos(lower(x.name),lower($6))>0
	      OR ($9 AND strpos(lower(concat_ws(' ',p.code,p.name,x.code,x.name)),lower($6))>0))
	 ORDER BY coalesce(p.code,''),x.code,x.id LIMIT $7 OFFSET $8`, s.Instance, q.BusinessAt, children, nullableCatalogID(q.AreaID), q.IDs, strings.TrimSpace(q.Search), catalogChoiceSize+1, (q.Page-1)*catalogChoiceSize, searchGrantLabel)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	choices := []org.HRManagementChoice{}
	for rows.Next() {
		var c org.HRManagementChoice
		var own, parent org.HRManagementOriginal
		if err = rows.Scan(&own.ID, &c.Code, &c.Name, &own.SourceVersion, &own.RecordID, &own.Revision, &parent.ID, &c.ParentCode, &c.ParentName, &parent.SourceVersion, &parent.RecordID, &parent.Revision); err != nil {
			return nil, false, err
		}
		if parent.ID == "" {
			c.Area = own
			c.Target.AreaID = own.ID
		} else {
			c.Area = parent
			c.Subarea = &own
			c.Target = org.HRManagementTarget{AreaID: parent.ID, SubareaID: own.ID}
		}
		choices = append(choices, c)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	if len(choices) > catalogChoiceSize {
		return choices[:catalogChoiceSize], true, nil
	}
	return choices, false, nil
}
func nullableCatalogID(id string) any {
	if id == "" {
		return nil
	}
	return id
}

func (s *Store) HRServiceGrantDirectory(ctx context.Context, q access.HRServiceDirectoryQuery) ([]access.HRServiceSelection, error) {
	if q.Protect {
		if err := s.LockHRManagementAreas(ctx, []string{q.AreaID}); err != nil {
			return nil, err
		}
	}
	query := org.HRManagementChoiceQuery{BusinessAt: q.Day, Search: q.Search}
	if q.Children {
		query.AreaID = q.AreaID
		if q.SubareaID != "" {
			query.IDs = []string{q.SubareaID}
		}
	} else if q.AreaID != "" {
		query.IDs = []string{q.AreaID}
	}
	asUnit := func(r org.HRManagementOriginal, code, name string) access.HRServiceUnit {
		return access.HRServiceUnit{ID: r.ID, SourceVersion: r.SourceVersion, RecordID: r.RecordID, Revision: r.Revision, Code: code, Name: name}
	}
	out := []access.HRServiceSelection{}
	for query.Page = 1; ; query.Page++ {
		page, more, err := s.catalogChoices(ctx, query, q.Children, true)
		if err != nil {
			return nil, err
		}
		for _, v := range page {
			selection := access.HRServiceSelection{Area: asUnit(v.Area, v.Code, v.Name)}
			if v.Subarea != nil {
				selection.Area = asUnit(v.Area, v.ParentCode, v.ParentName)
				child := asUnit(*v.Subarea, v.Code, v.Name)
				selection.Subarea = &child
			}
			out = append(out, selection)
		}
		if !more {
			return out, nil
		}
	}
}
