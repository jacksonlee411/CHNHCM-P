//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	opg "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// M02 component fixture: authenticate real sessions and supply just the
// catalogue decisions normally provided by the independently delivered X03.
type catalogTestGuard struct {
	access.Guard
	writer   string
	readOnly bool
}

func (g catalogTestGuard) Decide(ctx context.Context, intent access.Intent) (access.Decision, error) {
	if intent.Kind != "hr-service-catalog" {
		return g.Guard.Decide(ctx, intent)
	}
	if g.Principal().ID != g.writer || intent.Action == access.HRServiceCatalogMaintain && g.readOnly {
		return access.Decision{}, nil
	}
	return access.Decision{Allowed: true, ReadFields: []string{access.HRServiceCatalogField}, WriteFields: []string{access.HRServiceCatalogField}}, nil
}

type catalogTestUses struct {
	target org.HRManagementTarget
	future f.Period
}

func (u *catalogTestUses) HRManagementUsed(ctx context.Context, target org.HRManagementTarget, lost []f.Period) (bool, error) {
	if _, err := dbtx.Require(ctx); err != nil {
		return false, err
	}
	for _, p := range lost {
		if target == u.target && p.Overlaps(u.future) {
			return true, nil
		}
	}
	return false, nil
}

func TestHRManagementCatalogOriginalsAndUsage(t *testing.T) {
	fx := fresh(t)
	operator := fx.login("admin", fx.password)
	reader := fx.login("reader", fx.readPassword)
	service := fx.runtime.HRCatalog.(*opg.Store)
	readOnly := false
	authenticate := service.Guard
	service.Guard = func(ctx context.Context, tx pgx.Tx, c access.Credentials) (access.Guard, error) {
		g, e := authenticate(ctx, tx, c)
		if e != nil {
			return nil, e
		}
		return catalogTestGuard{g, operator.subject, readOnly}, nil
	}
	origin, e := url.Parse(fx.server.URL)
	must(t, e)
	credential := func(b *browser, write bool) f.Credentials {
		return f.Credentials{Token: b.client.Jar.Cookies(origin)[0].Value, CSRF: b.csrf, Write: write}
	}
	save := func(child bool, c org.HRManagementCommand) org.HRManagementReceipt {
		t.Helper()
		r, e := service.HRManagementSave(fx.ctx, credential(operator, true), child, c)
		must(t, e)
		return r
	}
	rejected := func(err error, status int) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != status {
			t.Fatalf("want HTTP %d, got %v", status, err)
		}
	}
	makeCmd := func(code, name, parent string) org.HRManagementCommand {
		return org.HRManagementCommand{Action: "create", Code: code, Name: name, ParentID: parent, Day: "1900-01-01", RequestID: f.NewID()}
	}
	badName := makeCmd("FIX", "错误", "")
	badName.Name = strings.Repeat("名", 201)
	_, e = service.HRManagementSave(fx.ctx, credential(operator, true), false, badName)
	var inputFault *f.Fault
	if !errors.As(e, &inputFault) || inputFault.Status < 400 || inputFault.Status >= 500 || inputFault.Field != "name" {
		t.Fatalf("姓名错误应可修正 %v", e)
	}
	_, e = service.HRManagementReceipt(fx.ctx, credential(operator, false), badName.RequestID)
	rejected(e, 404)
	badName.Name = "修正后"
	save(false, badName)
	east := save(false, makeCmd("EAST", "华东", ""))
	hq := save(false, makeCmd("HQ", "总部", ""))
	cmd := makeCmd("SH", "上海", east.ID)
	city := save(true, cmd)
	confirmed, e := service.HRManagementConfirm(fx.ctx, credential(operator, true), cmd.RequestID)
	must(t, e)
	if confirmed.Outcome != "accepted" || confirmed.Receipt == nil || *confirmed.Receipt != city {
		t.Fatal(confirmed)
	}
	readOnly = true
	confirmed, e = service.HRManagementConfirm(fx.ctx, credential(operator, true), cmd.RequestID)
	must(t, e)
	if confirmed.Receipt == nil || *confirmed.Receipt != city {
		t.Fatal("撤维护权后仍应读到自己的成功原件")
	}
	_, e = service.HRManagementConfirm(fx.ctx, credential(reader, true), cmd.RequestID)
	rejected(e, 403)
	readOnly = false
	late := makeCmd("LATE", "迟到请求", "")
	closed, e := service.HRManagementConfirm(fx.ctx, credential(operator, true), late.RequestID)
	must(t, e)
	if closed.Outcome != "not_applied" || closed.Receipt != nil {
		t.Fatal(closed)
	}
	_, e = service.HRManagementSave(fx.ctx, credential(operator, true), false, late)
	rejected(e, 409)
	confirmed, e = service.HRManagementConfirm(fx.ctx, credential(operator, true), late.RequestID)
	must(t, e)
	if confirmed.Outcome != "not_applied" {
		t.Fatal(confirmed)
	}
	if replay := save(true, cmd); replay != city {
		t.Fatal("重试改变了原回执")
	}
	changed := cmd
	changed.Name = "其他"
	_, e = service.HRManagementSave(fx.ctx, credential(operator, true), true, changed)
	rejected(e, 409)
	_, e = service.HRManagementDetail(fx.ctx, credential(reader, false), city.ID, city.Version, "2027-02-01")
	rejected(e, 403)
	_, e = service.HRManagementSave(fx.ctx, credential(reader, true), false, makeCmd("NONE", "无权", ""))
	rejected(e, 403)
	list, e := service.HRManagementList(fx.ctx, credential(operator, false), org.HRManagementListQuery{Children: true, Page: 1, Size: 1})
	must(t, e)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ParentID != east.ID {
		t.Fatal(list)
	}
	directive := func(row org.HRManagementReceipt, action, day string) org.HRManagementCommand {
		return org.HRManagementCommand{Action: action, Day: day, ID: row.ID, Expected: row.Version, RequestID: f.NewID()}
	}
	remaining := directive(east, "deactivate", "2027-02-01")
	_, e = service.HRManagementSave(fx.ctx, credential(operator, true), false, remaining)
	rejected(e, 409)
	uses := &catalogTestUses{target: org.HRManagementTarget{AreaID: east.ID, SubareaID: city.ID}, future: f.Period{From: "2028-01-01"}}
	service.HRServiceUsage = uses
	del := directive(city, "delete", "")
	del.RecordID, del.Revision = city.RecordID, city.Revision
	_, e = service.HRManagementSave(fx.ctx, credential(operator, true), true, del)
	rejected(e, 409)
	_, e = service.HRManagementReceipt(fx.ctx, credential(operator, false), del.RequestID)
	rejected(e, 404)
	uses.target = org.HRManagementTarget{}
	stopped := save(true, directive(city, "deactivate", "2027-04-01"))
	tx, e := service.Pool.Begin(fx.ctx)
	must(t, e)
	bound := dbtx.With(fx.ctx, tx)
	_, e = service.HRManagementCoverage(bound, org.HRManagementTarget{AreaID: hq.ID, SubareaID: city.ID}, f.Period{From: "2027-01-01"})
	rejected(e, 422)
	_, e = service.HRManagementCoverage(bound, org.HRManagementTarget{AreaID: east.ID, SubareaID: city.ID}, f.Period{From: "2027-01-01"})
	rejected(e, 422)
	seg, e := service.HRManagementCoverage(bound, org.HRManagementTarget{AreaID: east.ID, SubareaID: city.ID}, f.Period{From: "2027-01-01", Until: "2027-04-01"})
	must(t, e)
	if len(seg) != 1 || seg[0].Subarea.Revision != city.Revision || seg[0].Area.RecordID != east.RecordID {
		t.Fatal(seg)
	}
	choices, next, e := service.HRManagementChoices(bound, org.HRManagementChoiceQuery{AreaID: east.ID, Page: 1, BusinessAt: "2027-03-31"})
	must(t, e)
	if next || len(choices) != 1 || choices[0].Area.ID != east.ID || choices[0].Subarea.ID != city.ID {
		t.Fatal(choices)
	}
	for _, term := range []string{"east", "华东", "华东 sh", "上海"} {
		rows, err := service.HRServiceGrantDirectory(bound, access.HRServiceDirectoryQuery{Day: "2027-03-31", Children: true, Search: term})
		must(t, err)
		if len(rows) != 1 || rows[0].Area.ID != east.ID || rows[0].Subarea == nil || rows[0].Subarea.Revision != city.Revision {
			t.Fatalf("grant search %q: %v", term, rows)
		}
	}
	for _, query := range []access.HRServiceDirectoryQuery{
		{Day: "2027-03-31", Children: true, Search: "总部"},
		{Day: "2027-04-01", Children: true, Search: "华东"},
	} {
		rows, err := service.HRServiceGrantDirectory(bound, query)
		must(t, err)
		if len(rows) != 0 {
			t.Fatalf("unexpected grant candidates for %v: %v", query, rows)
		}
	}
	must(t, tx.Rollback(fx.ctx))
	undo := directive(stopped, "delete", "")
	undo.RecordID, undo.Revision = stopped.RecordID, stopped.Revision
	final := save(true, undo)
	detail, e := service.HRManagementDetail(fx.ctx, credential(operator, false), city.ID, final.Version, "2028-04-01")
	must(t, e)
	if !detail.Active || detail.Rows[0].Revision != city.Revision || detail.Rows[0].Until != "" || detail.History[0].Revision != stopped.Revision {
		t.Fatal(detail)
	}
	prior, e := service.HRManagementDetail(fx.ctx, credential(operator, false), city.ID, stopped.Version, "2028-04-01")
	must(t, e)
	if len(prior.History) != 2 || prior.Active || len(prior.Rows) != 2 || prior.Rows[0].LastDay != "2027-03-31" || prior.Rows[1].Revision != stopped.Revision {
		t.Fatal(prior)
	}
}
