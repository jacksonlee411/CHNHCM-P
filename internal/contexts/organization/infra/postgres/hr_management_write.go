package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Store) catalogReceipt(ctx context.Context, u *unit, key string) (r org.HRManagementReceipt, digest []byte, err error) {
	if !f.ValidID(key) {
		err = d.HRManagementInvalid("办理请求号无效")
		return
	}
	err = u.tx.QueryRow(ctx, `SELECT item_id,request_id,version,record_id,revision,digest FROM organization.hr_management_publication
	 WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.guard.Principal().ID, key).Scan(&r.ID, &r.RequestID, &r.Version, &r.RecordID, &r.Revision, &digest)
	return
}
func (s *Store) HRManagementReceipt(ctx context.Context, c f.Credentials, key string) (out org.HRManagementReceipt, err error) {
	err = s.catalogTransaction(ctx, c, false, func(ctx context.Context, u *unit, ent string) error {
		r, _, e := s.catalogReceipt(ctx, u, key)
		if errors.Is(e, pgx.ErrNoRows) {
			return catalogMissing()
		}
		out = r
		return e
	})
	return
}
func (s *Store) lockHRManagementRequest(ctx context.Context, u *unit, key string) error {
	if !f.ValidID(key) {
		return d.HRManagementInvalid("办理请求号无效")
	}
	return dbtx.Lock(ctx, "hr-catalog/request/"+s.Instance+"/"+u.guard.Principal().ID+"/"+key)
}

// Confirmation and late delivery serialize on the original subject/request key.
func (s *Store) HRManagementConfirm(ctx context.Context, c f.Credentials, key string) (out org.HRManagementResolution, err error) {
	err = s.catalogWithPurpose(ctx, c, true, access.HRServiceCatalogRead, func(ctx context.Context, u *unit, ent string) error {
		if e := s.lockHRManagementRequest(ctx, u, key); e != nil {
			return e
		}
		r, _, e := s.catalogReceipt(ctx, u, key)
		if e == nil {
			out = org.HRManagementResolution{Outcome: "accepted", Receipt: &r}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var closed bool
		if e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization.hr_management_request_closure WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)`, s.Instance, u.guard.Principal().ID, key).Scan(&closed); e != nil {
			return e
		}
		if closed {
			out.Outcome = "not_applied"
			return nil
		}
		if e = access.RequireHRServiceCatalog(ctx, u.guard, ent, access.HRServiceCatalogMaintain); e != nil {
			return e
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO organization.hr_management_request_closure(instance_id,subject_id,request_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, s.Instance, u.guard.Principal().ID, key)
		out.Outcome = "not_applied"
		return e
	})
	return
}

func (s *Store) HRManagementSave(ctx context.Context, c f.Credentials, child bool, in org.HRManagementCommand) (out org.HRManagementReceipt, err error) {
	err = s.catalogTransaction(ctx, c, true, func(ctx context.Context, u *unit, ent string) error {
		if e := s.lockHRManagementRequest(ctx, u, in.RequestID); e != nil {
			return e
		}
		var closed bool
		if e := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization.hr_management_request_closure WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)`, s.Instance, u.guard.Principal().ID, in.RequestID).Scan(&closed); e != nil {
			return e
		}
		if closed {
			return f.Fail(409, "HR_CATALOG_NOT_APPLIED", "这笔目录请求已确认为未提交")
		}
		raw, e := json.Marshal(struct {
			Child   bool
			Command org.HRManagementCommand
		}{child, in})
		if e != nil {
			return e
		}
		hash := sha256.Sum256(raw)
		r, prior, e := s.catalogReceipt(ctx, u, in.RequestID)
		if e == nil {
			if !bytes.Equal(prior, hash[:]) {
				return f.Fail(409, "COMMAND_REUSE", "此请求号已用于其他目录办理")
			}
			out = r
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		item, old, e := s.catalogWriteBase(ctx, u, child, in)
		if e != nil {
			return e
		}
		next, changed, e := d.ChangeHRManagement(old, d.HRManagementChange{Action: in.Action, RecordID: in.RecordID, Revision: in.Revision, Day: in.Day, Name: in.Name})
		if e != nil {
			return e
		}
		if e = s.checkCatalogUses(ctx, u, item, old, next); e != nil {
			return e
		}
		version := f.NewID()
		if in.Action != "delete" {
			_, e = u.tx.Exec(ctx, `INSERT INTO organization.hr_management_revision(instance_id,item_id,record_id,revision,effective_on,name,active) VALUES($1,$2,$3,$4,$5::date,$6,$7)`,
				s.Instance, item.ID, changed.RecordID, changed.Revision, changed.From, changed.Name, changed.Active)
			if e != nil {
				return e
			}
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO organization.hr_management_publication(instance_id,item_id,version,previous_version,action,record_id,revision,subject_id,request_id,digest)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, s.Instance, item.ID, version, nullableCatalogID(item.Version), in.Action, changed.RecordID, changed.Revision, u.guard.Principal().ID, in.RequestID, hash[:])
		if e != nil {
			return e
		}
		for _, row := range next {
			_, e = u.tx.Exec(ctx, `INSERT INTO organization.hr_management_member(instance_id,item_id,version,record_id,revision,period) VALUES($1,$2,$3,$4,$5,daterange($6::date,nullif($7,'')::date,'[)'))`, s.Instance, item.ID, version, row.RecordID, row.Revision, row.From, row.Until)
			if e != nil {
				return e
			}
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO organization.hr_management_head(instance_id,item_id,version) VALUES($1,$2,$3)
		 ON CONFLICT(instance_id,item_id) DO UPDATE SET version=EXCLUDED.version`, s.Instance, item.ID, version)
		out = org.HRManagementReceipt{ID: item.ID, RequestID: in.RequestID, Version: version, RecordID: changed.RecordID, Revision: changed.Revision}
		return e
	})
	return
}
func (s *Store) catalogWriteBase(ctx context.Context, u *unit, child bool, in org.HRManagementCommand) (item org.HRManagementItem, rows []d.HRManagementRow, err error) {
	if in.Action == "create" {
		if in.ID != "" || in.Expected != "" || child != (in.ParentID != "") || child && !f.ValidID(in.ParentID) {
			return item, nil, d.HRManagementInvalid("请核对新建范围及其所属上层")
		}
		item.Code, err = d.NormalizeCode(in.Code)
		if err != nil {
			return
		}
		item.ID = f.NewID()
		item.ParentID = in.ParentID
	} else {
		item, err = catalogIdentity(ctx, u.tx, s.Instance, in.ID, "")
		if err != nil {
			return
		}
		if child != (item.ParentID != "") || in.ParentID != "" && in.ParentID != item.ParentID || in.Code != "" && in.Code != item.Code {
			return item, nil, d.HRManagementInvalid("已有目录项的编码及所属上层不能变更")
		}
	}
	root := item.ID
	if child {
		root = item.ParentID
	}
	if err = s.LockHRManagementAreas(ctx, []string{root}); err != nil {
		return
	}
	if in.Action == "create" {
		if child {
			parent, e := catalogIdentity(ctx, u.tx, s.Instance, root, "")
			if e != nil {
				return item, nil, e
			}
			if parent.ParentID != "" {
				return item, nil, catalogUnavailable()
			}
		}
		_, err = u.tx.Exec(ctx, `INSERT INTO organization.hr_management_item(instance_id,id,parent_id,code) VALUES($1,$2,$3,$4)`, s.Instance, item.ID, nullableCatalogID(item.ParentID), item.Code)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			err = f.Fail(409, "HR_CATALOG_CODE", "该范围内已有此编码")
		}
		return
	}
	item, err = catalogIdentity(ctx, u.tx, s.Instance, in.ID, "")
	if err != nil {
		return
	}
	if in.Expected != item.Version {
		return item, nil, d.HRManagementConflict()
	}
	rows, err = catalogRows(ctx, u.tx, s.Instance, item)
	return
}
func (s *Store) checkCatalogUses(ctx context.Context, u *unit, item org.HRManagementItem, old, next []d.HRManagementRow) error {
	target := org.HRManagementTarget{AreaID: item.ID}
	if item.ParentID != "" {
		target = org.HRManagementTarget{AreaID: item.ParentID, SubareaID: item.ID}
		for _, row := range next {
			if row.Active {
				if _, e := s.HRManagementCoverage(ctx, org.HRManagementTarget{AreaID: item.ParentID}, row.Period); e != nil {
					return e
				}
			}
		}
	}
	lost := d.HRManagementLost(old, next)
	if len(lost) == 0 {
		return nil
	}
	if item.ParentID == "" {
		for _, p := range lost {
			var used bool
			e := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization.hr_management_item i
			 JOIN organization.hr_management_head h ON (h.instance_id,h.item_id)=(i.instance_id,i.id)
			 JOIN organization.hr_management_member m ON (m.instance_id,m.item_id,m.version)=(h.instance_id,h.item_id,h.version)
			 JOIN organization.hr_management_revision r ON (r.instance_id,r.item_id,r.record_id,r.revision)=(m.instance_id,m.item_id,m.record_id,m.revision)
			 WHERE i.instance_id=$1 AND i.parent_id=$2 AND r.active AND m.period && daterange($3::date,nullif($4,'')::date,'[)'))`, s.Instance, item.ID, p.From, p.Until).Scan(&used)
			if e != nil {
				return e
			}
			if used {
				return f.Fail(409, "HR_CATALOG_CHILD_IN_USE", "该期间仍有启用的子范围")
			}
		}
	}
	if s.HRServiceUsage != nil {
		used, e := s.HRServiceUsage.HRManagementUsed(ctx, target, lost)
		if e != nil {
			return e
		}
		if used {
			return f.Fail(409, "HR_CATALOG_IN_USE", "该期间已有服务归属使用此范围")
		}
	}
	return nil
}
