package application

import (
	"slices"
	"strings"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func TestFirstBusinessPublication(t *testing.T) {
	actions := map[string]bool{}
	for _, d := range ManagementCatalog() {
		if d.Key == "" || d.Menu == "" || d.API == "" || d.Name == "" || actions[d.Key] {
			t.Fatalf("incomplete or repeated catalog action %q", d.Key)
		}
		actions[d.Key] = true
	}
	for _, v := range []struct {
		kind, ops, read, write string
		allowed                bool
	}{
		{"instance", "country.read country.history.read", "code name state effectiveDate", "", true},
		{"instance", "country.create", "", "code name nameEn phoneCode effectiveDate operationType operationReason", true},
		{"instance", "country.read payroll.run", "name", "", false},
		{"instance", "department.read", "name", "", false},
		{"enterprise", "country.read", "name", "", false},
		{"enterprise", "legalentity.read", "code name status countryRegionId subjectType", "", true},
		{"enterprise", "legalpurpose.maintain", "rule", "rule", true},
		{"enterprise", "assignmentpolicy.check", "rule", "rule", false},
		{"enterprise", "job.read job.history.read", "jobFamilyId jobFunctionId gradeIds status name effectiveDate", "", true},
		{"enterprise", "job.record.add", "gradeIds", "gradeIds operationType effectiveDate", true},
		{"enterprise", "grade.read grade.history.read", "status effectiveDate name", "", true},
		{"enterprise", "grade.create", "", "code name effectiveDate operationType operationReason", true},
		{"enterprise", "grade.create", "", "code name effectiveDate operationType operationReason description", false},
		{"enterprise", "grade.create", "", "code name effectiveDate operationType status", false},
		{"grade", "grade.create", "", "name", false},
		{"enterprise", "graderate.create", "", "gradeId currency frequency unit precision effectiveDate form minimum maximum", true},
		{"enterprise", "graderate.reference", "gradeId currency frequency unit precision minimum", "", false},
		{"enterprise", "registration.register", "", "name", true},
		{"enterprise", "registration.register", "", "document name", true},
		{"enterprise", "registration.register", "", "document document", false},
		{"enterprise", "registration.register", "document", "name", false},
		{"person", "registration.register", "", "name", false},
		{"person", "hire.check", "document name missing.expiryDate", "", true},
		{"person", "hire.check", "document", "", false},
		{"enterprise", "hire.check", "name document", "", false},
		{"direct_hire", "hire.direct", "arrangement basis", "", true},
		{"direct_hire", "hire.direct.history", "basis arrangement", "", true},
		{"direct_hire", "hire.direct hire.direct.history", "basis arrangement", "", false},
		{"direct_hire", "hire.direct", "basis", "", false},
		{"direct_hire", "hire", "basis arrangement", "", false},
		{"enterprise", "hire.direct", "basis arrangement", "", false},
		{"direct_hire", "employment.read", "basis arrangement", "", false},
		{"enterprise", "payroll.run registration.register", "amount", "name", false},
	} {
		role := access.Definition{Actions: strings.Fields(v.ops)}
		fields := access.Definition{Read: strings.Fields(v.read), Write: strings.Fields(v.write)}
		if ValidPublication(role, access.Definition{TargetKind: v.kind}, fields) != v.allowed {
			t.Errorf("wrong decision for %+v", v)
		}
		if !v.allowed {
			continue
		}
		for _, a := range role.Actions {
			if !actions[a] {
				t.Errorf("no action %q", a)
			}
		}
		for _, k := range fields.Read {
			if !slices.Contains(DelegableReadFields(), k) {
				t.Errorf("no read field %q", k)
			}
		}
		for _, k := range fields.Write {
			if !slices.Contains(DelegableWriteFields(), k) {
				t.Errorf("no write field %q", k)
			}
		}
	}
}
