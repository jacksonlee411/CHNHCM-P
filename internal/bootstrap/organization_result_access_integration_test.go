//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/organization/application/department"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
)

type rejectedDepartmentRead struct {
	department.Store
	failure error
}

func (s rejectedDepartmentRead) WithinDepartment(ctx context.Context, cred a.Credentials, fn func(department.Unit) error) error {
	return s.Store.WithinDepartment(ctx, cred, func(u department.Unit) error {
		if err := fn(u); err != nil {
			return err
		}
		return s.failure
	})
}

func TestOrganizationAndAssignmentFinalCheck(t *testing.T) {
	const day = "2026-11-01"
	x := setupDatedAssignment(t, day, "授权复核合成人员")
	ctx := x.h.f.ctx
	cred := resultCredentials(t, x.h.b)
	fail := errors.New("final read check rejected")
	dept := x.h.f.runtime.Department.(department.Service)
	parents, e := dept.Parents(ctx, cred, org.DepartmentParentQuery{PageSize: 3})
	checkNoResult(t, parents, e, nil)
	query := org.DepartmentReferenceQuery{Context: org.DepartmentReferenceContext{Mode: "filter"}, Page: 1, PageSize: 20, SelectedID: x.bu}
	ok, e := dept.References(ctx, cred, "bu", query)
	must(t, e)
	if len(ok.Items) == 0 || ok.SelectedReference == nil {
		t.Fatal("missing reference fixture")
	}
	dept.Store = rejectedDepartmentRead{dept.Store, fail}
	refs, e := dept.References(ctx, cred, "bu", query)
	checkNoResult(t, refs, e, fail)
	list, e := dept.List(ctx, cred, org.DepartmentListInput{Page: 1, PageSize: 20})
	checkNoResult(t, list, e, fail)
	detail, e := dept.Detail(ctx, cred, org.DepartmentDetailInput{DepartmentID: x.dep})
	checkNoResult(t, detail, e, fail)
	staffing := *x.h.f.runtime.Hires.(*staffdb.Store)
	staffing.Guard = stopResult(staffing.Guard, fail, false)
	view, e := staffing.AssignmentInfo(ctx, cred, x.hire["assignment"].(string), day, "")
	checkNoResult(t, view, e, fail)
}
