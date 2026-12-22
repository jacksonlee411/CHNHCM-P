//go:build integration && accesscapacity

package bootstrap_test

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// Use the existing query131 137-department boundary. Walk every page once
// against the independently created identities before timing the final
// partial page and the fixed all-matching export.
func TestDepartmentCapacity326(t *testing.T) {
	db := fresh(t)
	writer, reader := db.login("admin", db.password), db.login("admin", db.password)
	units := make([]string, 2)
	for i := range units {
		units[i] = writer.call("POST", "/api/v1/business-units", createBody(fmt.Sprintf("ORG326_%d", i), "2026-01-01"), f.NewID(), 201)["buId"].(string)
	}
	const n = 137
	const path = "/api/v1/departments"
	type row struct{ unit, code, full string }
	expected := map[string]row{}
	codes := map[string]bool{}
	var parent string
	var names []string
	for i := range n {
		if i%10 == 0 {
			parent = ""
			names = nil
		}
		code := fmt.Sprintf("ACCESS326_%03d", i)
		// Designate the other unit once. Descendants inherit it, since
		// re-designating a unit already used by an ancestor is invalid.
		unit := units[(i/10)%2]
		if i%10 > 0 {
			unit = units[(i/10+1)%2]
		}
		input := departmentCreateBody(code, unit)
		input["name"] = "合成部门" + strconv.Itoa(i)
		if parent != "" {
			input["parentDepartmentId"] = parent
			if i%10 == 1 {
				input["managementMode"] = "designated"
			} else {
				input["managementMode"] = "inherit"
				delete(input, "managementBuId")
			}
		}
		parent = writer.call("POST", path, input, f.NewID(), 201)["departmentId"].(string)
		names = append(names, input["name"].(string))
		expected[parent] = row{unit, code, strings.Join(names, " / ")}
		codes[code] = true
	}
	const last = (n + 19) / 20
	readPage := func(page int) []string {
		t.Helper()
		data := reader.call("GET", path+"?page="+strconv.Itoa(page)+"&pageSize=20", nil, "", 200)
		items := data["items"].([]any)
		if data["count"] != float64(n) || len(items) != min(20, n-20*(page-1)) {
			t.Fatal("部门分页错误", page, len(items), data["count"])
		}
		ids := []string{}
		for _, item := range items {
			v := item.(planBody)
			id := v["id"].(string)
			want, ok := expected[id]
			if !ok || v["managementBu"].(planBody)["id"] != want.unit || v["path"].(planBody)["departmentPath"] != want.full || v["code"] != want.code {
				t.Fatal("部门主体、编码或层级不符", id, want, v)
			}
			ids = append(ids, id)
		}
		return ids
	}
	seen := map[string]bool{}
	var finalPage []string
	for page := 1; page <= last; page++ {
		finalPage = readPage(page)
		for _, id := range finalPage {
			if seen[id] {
				t.Fatal("跨页重复", id)
			}
			seen[id] = true
		}
	}
	if len(seen) != n {
		t.Fatal("跨页遗漏", len(seen))
	}
	first := reader.call("POST", path+"/selection/start", planBody{"query": planBody{}, "selection": planBody{"mode": "allMatching", "excludedIds": []string{}}, "page": 1, "pageSize": 20}, "", 200)
	summary := first["summary"].(planBody)
	if summary["selectedCount"] != float64(n) {
		t.Fatal("导出范围不完整", summary)
	}
	export := planBody{"query": planBody{}, "draftId": summary["draftId"], "expectedRevision": summary["revision"]}
	operations := []struct {
		name string
		run  func()
	}{
		{"lastPage", func() {
			if !slices.Equal(readPage(last), finalPage) {
				t.Fatal("末页身份不稳定")
			}
		}},
		{"allCSV", func() {
			r := selection131HTTP(db.ctx, reader, path+"/export", export)
			must(t, r.err)
			if r.status != 200 || r.headers.Get("X-Selected-Count") != strconv.Itoa(n) || !strings.Contains(r.headers.Get("Content-Type"), "text/csv") {
				t.Fatal("导出失败", r.status)
			}
			rows, err := csv.NewReader(bytes.NewReader(r.data)).ReadAll()
			must(t, err)
			if len(rows) != n+1 {
				t.Fatal("导出行数不符", len(rows))
			}
			found := map[string]bool{}
			for _, values := range rows[1:] {
				for _, v := range values {
					if codes[v] {
						found[v] = true
					}
				}
			}
			if len(found) != n {
				t.Fatal("导出部门编码不全", len(found), rows[0], rows[1])
			}
		}},
	}
	for _, op := range operations {
		times := []float64{}
		var total float64
		for i := 0; i < 11; i++ {
			if i > 0 {
				time.Sleep(100 * time.Millisecond)
			}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			cpu := cpu326()
			start := time.Now()
			op.run()
			ms := float64(time.Since(start).Microseconds()) / 1000
			used := cpu326() - cpu
			runtime.ReadMemStats(&after)
			t.Logf("operation=%s sample=%d ms=%.3f cpu_us=%d alloc_B=%d", op.name, i, ms, used, after.TotalAlloc-before.TotalAlloc)
			if i > 0 {
				times = append(times, ms)
				total += ms
			}
		}
		slices.Sort(times)
		q := func(p float64) float64 { return times[int(math.Ceil(float64(len(times))*p))-1] }
		t.Logf("operation=%s units=2 depth=10 departments=%d ok=11 p50=%.3f p95=%.3f p99=%.3f rps=%.3f", op.name, n, q(.50), q(.95), q(.99), 10000/total)
	}
}
