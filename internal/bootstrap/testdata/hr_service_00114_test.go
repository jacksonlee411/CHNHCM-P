//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// This fixture runs inside the actual release before HR service existed.
func TestBuildOriginalHRServiceContractFixture(t *testing.T) {
	type M = map[string]any
	dir := os.Getenv("CHNHCM_HR_SERVICE_DUMP_DIR")
	if dir == "" {
		t.Fatal("缺少旧库副本私有目录")
	}
	x := setupAssignment(t)
	b := x.h.b
	business := createBody("HR319HQ", "2026-01-01")
	business["name"] = "总部"
	bu := b.call("POST", "/api/v1/business-units", business, f.NewID(), 201)["buId"]
	deptIn := departmentCreateBody("HR319D", bu.(string))
	deptIn["name"] = "总部"
	department := b.call("POST", "/api/v1/departments", deptIn, f.NewID(), 201)["departmentId"]
	person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": "历史合同合成林禾", "primaryDocument": M{"kind": "passport", "number": "SYN-319-OLD"}}, "", 200)["id"]
	oldHire := b.call("POST", "/api/v1/hires", M{"person": person, "employer": x.entity, "bu": bu, "department": department, "job": x.job, "arrival": "2027-04-01", "notice": "迁移前合成入职"}, f.NewID(), 200)
	term := oldHire["assignment"].(string)
	path := "/api/v1/assignments/" + term
	source := b.call("GET", path+"?businessAt=2027-05-01", nil, "", 200)["sourceVersion"]
	key := f.NewID()
	cmd := M{"operation": "sign", "number": "319-旧合同", "from": "2027-04-01", "signed": "2027-04-01", "expectedSourceVersion": source}
	receipt := b.call("POST", path+"/contracts", cmd, key, 200)
	before := b.call("GET", path+"/contracts?businessAt=2027-05-01", nil, "", 200)["items"]
	if receipt["outcome"] != "accepted" || len(before.([]any)) != 1 {
		t.Fatal("旧程序未实际订立并读回合同")
	}
	data := M{"instance": x.h.f.instance, "password": x.h.f.password, "person": person, "employer": x.entity, "department": department, "bu": bu, "relation": oldHire["employment"], "term": term, "action": oldHire["action"], "source": source, "revision": oldHire["revision"], "contract": receipt["id"], "key": key, "receipt": receipt, "command": cmd, "items": before}
	meta, err := json.Marshal(data)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "fixture.json"), meta, 0600))
	file, err := os.OpenFile(filepath.Join(dir, "legacy.dump"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(t, err)
	dump := exec.Command("docker", "exec", x.h.f.container.GetContainerID(), "pg_dump", "-U", "postgres", "-d", "chnhcm", "-Fc")
	dump.Stdout = file
	err = dump.Run()
	closeErr := file.Close()
	must(t, err)
	must(t, closeErr)
}
