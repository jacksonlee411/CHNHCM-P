package bootstrap

import (
	"context"
	"errors"
	"net/http"

	"chnhcm.local/chnhcm/internal/bootstrap/objectcatalog"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type catalogDescription struct {
	Object           objectcatalog.Object `json:"object"`
	ParentName       string               `json:"parentName,omitempty"`
	EntryPath        string               `json:"entryPath,omitempty"`
	EntryUnavailable bool                 `json:"entryUnavailable,omitempty"`
}

func (a *API) objectCatalogRoutes(mux *http.ServeMux) {
	read := func(w http.ResponseWriter, r *http.Request) {
		ctx, c := r.Context(), credentials(r)
		v, err := a.Runtime.Management.ManagementView(ctx, c, access.ManagementQuery{Area: "context"})
		if err != nil {
			writeError(w, err)
			return
		}
		if !v.CanReadObjectCatalog {
			writeError(w, foundation.Fail(403, "ACCESS_DENIED", "无权查看业务对象目录"))
			return
		}
		key := r.PathValue("key")
		if key == "" {
			writeJSON(w, 200, objectcatalog.Published())
			return
		}
		o, entry, path, ok := objectcatalog.Lookup(key)
		if !ok {
			writeError(w, foundation.Fail(404, "OBJECT_TYPE_UNKNOWN", "未找到该业务对象类型"))
			return
		}
		result := catalogDescription{Object: o}
		if parent, _, _, ok := objectcatalog.Lookup(o.Parent); ok {
			result.ParentName = parent.Name
		}
		allowed, err := a.Runtime.catalogEntry(ctx, c, entry)
		var fault *foundation.Fault
		switch {
		case err == nil && allowed:
			result.EntryPath = path
		case err == nil:
		case errors.As(err, &fault) && fault.Status == 401:
			writeError(w, err)
			return
		case errors.As(err, &fault) && (fault.Status == 403 || fault.Status == 404):
		default:
			result.EntryUnavailable = true
		}
		writeJSON(w, 200, result)
	}
	mux.HandleFunc("GET /api/v1/object-catalog", read)
	mux.HandleFunc("GET /api/v1/object-catalog/{key}", read)
}

// Ask the same owning service as the destination menu. No instance data is projected.
func (rt *Runtime) catalogEntry(ctx context.Context, c foundation.Credentials, entry string) (bool, error) {
	switch entry {
	case "hrServiceReport":
		v, e := rt.HRReports.Entry(ctx, c, "")
		return v.Available(), e
	case "hrManagementArea", "hrManagementSubarea":
		v, e := rt.HRCatalog.HRManagementContext(ctx, c)
		return v.CanRead, e
	case "person", "addrtype":
		v, e := rt.Personnel.Entry(ctx, c)
		if entry == "addrtype" {
			return v.CanReadAddressTypes, e
		}
		return v.CanRead || v.CanRegister, e
	case "action":
		return rt.Hires.CanListRegister(ctx, c)
	case "offer":
		v, e := rt.Offers.Entry(ctx, c, "")
		return v.CanRead, e
	case "balanceDefinition", "payrollBalance":
		caps, err := rt.regular.payroll.RegularWorkspaceEntry(ctx, c)
		return caps["payroll.accumulator.read"].Allowed, err
	case "withholdingRegistration", "taxPolicy", "taxIdentity", "taxDeduction", "taxLedger", "taxAssessment", "incomeRecognition":
		caps, err := rt.statutoryWorkspace(ctx, c, "tax")
		if entry == "withholdingRegistration" || entry == "taxPolicy" {
			return caps["tax.setup.read"], err
		}
		return caps["tax.read"], err
	case "agencyAccount", "contributionPolicy", "contributionEnrollment", "contributionObligation":
		caps, err := rt.statutoryWorkspace(ctx, c, "contribution")
		if entry == "agencyAccount" || entry == "contributionPolicy" {
			return caps["contribution.setup.read"], err
		}
		return caps["contribution.read"], err
	case "payInput":
		v, e := rt.Payroll.OnceInputAccess(ctx, c)
		return v.Read || v.Submit, e
	case "payroll", "payRule", "payGroup", "payDefinition", "payCalendar", "payMembership", "payMapping":
		v, e := rt.Payroll.Menu(ctx, c, "")
		switch entry {
		case "payRule":
			return v.RuleRead, e
		case "payGroup":
			return v.Group || v.Configure, e
		case "payDefinition", "payMapping":
			return v.Configure, e
		case "payCalendar":
			return v.Calendar, e
		case "payMembership":
			return v.Assign, e
		}
		return v.Read, e
	case "plan", "rate", "planRecommendation", "bonusCycle":
		v, e := rt.Compensation.Menu(ctx, c)
		if entry == "bonusCycle" {
			return v.Bonus, e
		}
		if entry == "planRecommendation" {
			return v.Recommendations, e
		}
		if entry == "plan" {
			return v.Plans, e
		}
		return v.GradeRates, e
	case "account", "grant", "role":
		return true, nil // Customer administrators can open each X03 management menu.
	case "quota":
		_, e := rt.Staffing.Quotas(ctx, c, staff.QuotaQuery{Statistics: true, Page: 1, PageSize: 1})
		return e == nil, e
	case "staffrule":
		_, e := rt.AssignmentPolicies.Policies(ctx, c, "")
		return e == nil, e
	case "enterprise":
		_, e := rt.Enterprise.Context(ctx, c)
		return e == nil, e
	case "bu":
		_, e := rt.Organization.Context(ctx, c)
		return e == nil, e
	case "dept":
		_, e := rt.Department.Context(ctx, c)
		return e == nil, e
	case "country":
		_, e := rt.Country.Context(ctx, c)
		return e == nil, e
	case "geo":
		_, e := rt.GeoArea.Context(ctx, c)
		return e == nil, e
	case "location":
		_, e := rt.Location.Context(ctx, c)
		return e == nil, e
	case "legal":
		_, e := rt.LegalEntity.Context(ctx, c)
		return e == nil, e
	}
	kind, ok := catalogStaffingKinds[entry]
	if !ok {
		return false, foundation.Fail(500, "OBJECT_ENTRY_UNKNOWN", "办理入口暂不可用")
	}
	_, err := rt.Staffing.Context(ctx, c, kind)
	return err == nil, err
}

var catalogStaffingKinds = map[string]staff.Kind{
	"function": staff.JobFunction,
	"family":   staff.Family,
	"job":      staff.Job,
	"grade":    staff.Grade,
	"ladder":   staff.Ladder,
	"position": staff.Position,
}
