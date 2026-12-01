//go:build integration

package bootstrap_test

import (
	"context"
	"maps"
	"reflect"
	"testing"

	app "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Store the three scalar snapshots of a pre-cutover pair, including its
// independent resume data. Production entry points no longer issue pairs.
func legacyCatalogGap(t *testing.T, h *staffing307, kind d.Kind, object, stopDate, resumeDate, resumeName string) {
	t.Helper()
	if kind != d.Family && kind != d.Grade {
		t.Fatal("fixture requires a scalar catalog")
	}
	store := h.f.runtime.Staffing.(app.Service).Store
	creds := geoCredentials203(t, h.f, "admin", h.f.password)
	err := store.Within(h.f.ctx, creds, true, func(u app.Unit) error {
		ctx := context.Background()
		before, err := u.LockObject(ctx, kind, object, nil, nil, nil)
		if err != nil {
			return err
		}
		first := before.Records[0]
		stop, resume := first, first
		first.End, first.Revision = stopDate, foundation.NewID()
		stop.ID, stop.Revision, stop.Type, stop.Date, stop.End = foundation.NewID(), foundation.NewID(), "DEACTIVATE", stopDate, resumeDate
		resume.ID, resume.Revision, resume.Type, resume.Date = foundation.NewID(), foundation.NewID(), "REACTIVATE", resumeDate
		for _, r := range []*d.Record{&stop, &resume} {
			for code, label := range d.Reasons(kind, r.Type) {
				r.Reason, r.ReasonLabel = code, label
			}
		}
		resume.Data = maps.Clone(first.Data)
		resume.Data["name"] = resumeName
		after := before
		after.Number++
		after.Source = foundation.NewID()
		after.Records = []d.Record{first, stop, resume}
		operator, err := u.Access().OperatorSnapshot(ctx)
		if err != nil {
			return err
		}
		command := s.Command{Kind: s.Kind(kind), ObjectID: object, SubmissionID: foundation.NewID(), Digest: make([]byte, 32), Input: s.Input{Action: "INSERT_LIFECYCLE_PAIR", AnchorRecordID: first.ID, DeactivationDate: stopDate, ReactivationDate: resumeDate, ExpectedSourceVersion: before.Source}}
		return u.Save(ctx, d.Plan{Before: before, After: after, Changed: true, Selected: resume.ID}, command, operator)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStaffing408LegacyStopDeletion(t *testing.T) {
	h := staffingSetup307(t)
	family := h.create("jobfamily", "GAP408", "")
	id := family["id"].(string)
	legacyCatalogGap(t, h, d.Family, id, "2026-12-16", "2026-12-17", "十七日新名称")
	view := h.detail("jobfamily", id, "")
	records := view["timeline"].([]any)
	stop := records[1].(map[string]any)
	next := records[2].(map[string]any)
	path := base307("jobfamily") + "/" + id
	h.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(array_remove(read_fields,'operationType'),'status') WHERE principal_id=$1 AND action='jobfamily.read'", h.b.subject)
	restricted := h.detail("jobfamily", id, stop["recordId"].(string))
	fields := restricted["capabilities"].(map[string]any)["actionFields"].(map[string]any)["CORRECT"]
	if !reflect.DeepEqual(fields, []any{"effectiveDate"}) || rec307(restricted)["operationType"] != nil || rec307(restricted)["state"] != nil {
		t.Fatal("restricted stop offered a data correction or exposed its classification")
	}
	h.f.exec("UPDATE access.subject_grant SET read_fields=array_append(array_append(read_fields,'operationType'),'status') WHERE principal_id=$1 AND action='jobfamily.read'", h.b.subject)
	body := map[string]any{"expectedSourceVersion": view["headSourceVersion"], "expectedRecordRevision": stop["revision"]}
	key := foundation.NewID()
	url := path + "/records/" + stop["recordId"].(string) + "/delete"
	result := h.b.call("POST", url, body, key, 200)
	replay := h.b.call("POST", url, body, key, 200)
	if result["deletedRecordId"] != stop["recordId"] || result["deletedRecordRevision"] != stop["revision"] || result["originalSourceVersion"] != view["headSourceVersion"] || result["sourceVersion"] != replay["sourceVersion"] {
		t.Fatal("inexact deletion receipt")
	}
	old := h.b.call("GET", path+"?sourceVersion="+result["originalSourceVersion"].(string)+"&selectedRecordId="+stop["recordId"].(string), nil, "", 200)
	if rec307(old)["operationType"] != "DEACTIVATE" || rec307(old)["revision"] != stop["revision"] {
		t.Fatal("lost original stop")
	}
	current := h.detail("jobfamily", id, next["recordId"].(string))
	if len(current["timeline"].([]any)) != 2 || rec307(current)["name"] != "十七日新名称" || rec307(current)["effectiveDate"] != "2026-12-17" {
		t.Fatal("independent successor changed")
	}
}

func TestStaffing408JobOnlyAssignmentProtectsGradeAndJob(t *testing.T) {
	type M = map[string]any
	x := lifecycleSample{setupAssignment(t)}
	h := staffing307{t, x.h.f, x.h.b}
	grade := h.create("grade", "FUTURE408", "")
	job := h.detail("job", x.job, "")
	use := h.add("job", job, "ADD", "2027-04-01", M{"gradeIds": []string{grade["id"].(string)}}, 200)
	hire := x.hirePerson("未来任职合成样本", grade["id"].(string))
	assignment := hire["assignment"].(string)
	view := func() M { return x.view(assignment, "2027-06-01", "") }
	original := view()
	job = h.detail("job", x.job, use["selectedRecordId"].(string))
	h.correct("job", job, M{"name": "更正职务名称"}, nil, 200)
	job = h.detail("job", x.job, use["selectedRecordId"].(string))
	h.add("job", job, "DEACTIVATE", "2027-06-01", nil, 409)
	h.correct("job", job, M{"gradeIds": []string{}}, nil, 409)
	record := rec307(job)
	h.b.call("POST", base307("job")+"/"+x.job+"/records/"+record["recordId"].(string)+"/delete", M{"expectedSourceVersion": job["headSourceVersion"], "expectedRecordRevision": record["revision"]}, foundation.NewID(), 409)
	if job["headSourceVersion"] != h.refresh("job", job)["headSourceVersion"] || !reflect.DeepEqual(original["state"], view()["state"]) || original["sourceVersion"] != view()["sourceVersion"] {
		t.Fatal("rejected job changes affected original assignment or catalog")
	}
}
