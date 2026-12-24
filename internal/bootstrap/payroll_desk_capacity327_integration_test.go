//go:build integration && accesscapacity

package bootstrap_test

import (
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"fmt"
	"reflect"
	"runtime"
	"testing"
	"time"
)

// Single process, no SQL tracing. Interleave the original release and
// current behavior on the same payroll, using real HTTP for both paths.
func TestPayrollDeskCapacity327(t *testing.T) {
	deskSample327(t, 87, func(x *payrollCase, n int) {
		if n != 1 && n != 20 && n != 50 && n != 87 {
			return
		}
		store := x.f.runtime.Payroll.(*paydb.Store)
		posts := store.Assignments
		defer func() { store.Assignments = posts }()
		for _, size := range []int{20, 100} {
			path := fmt.Sprintf("%s/workbench?pageSize=%d", payrollAPI, size)
			var expected planBody
			samples := 2
			if n == 87 {
				samples = 11
			}
			counts := [2]int{}
			defer func() {
				t.Log("工作台预定、完成、未核完", n, size, samples*2, counts, samples*2-counts[0]-counts[1])
			}()
			for repeat := range samples {
				for k := range 2 {
					arm := (k + repeat) % 2
					store.Assignments = posts
					if arm == 0 {
						store.Assignments = deskReference327{posts}
					}
					var before, after runtime.MemStats
					runtime.ReadMemStats(&before)
					pool := store.Pool.Stat()
					cpu := cpu326()
					start := time.Now()
					status, body, e := x.b.response("GET", path, nil, "")
					elapsed := time.Since(start)
					used := cpu326() - cpu
					runtime.ReadMemStats(&after)
					done := store.Pool.Stat()
					rows, _ := body["terms"].([]any)
					t.Logf("desk n=%d size=%d repeat=%d arm=%d status=%d ms=%.3f cpu_us=%d alloc_B=%d heap_B=%d pool=%d waits=%d pool_us=%d", n, size, repeat, arm, status, float64(elapsed.Microseconds())/1000, used, after.TotalAlloc-before.TotalAlloc, after.HeapAlloc, done.TotalConns(), done.EmptyAcquireCount()-pool.EmptyAcquireCount(), (done.AcquireDuration() - pool.AcquireDuration()).Microseconds())
					if e != nil || status != 200 || elapsed >= 10*time.Second || body["total"] != float64(n) || len(rows) != min(n, size) {
						t.Errorf("工作台请求失败 %d %d %d %v", n, size, status, e)
						continue
					}
					if expected == nil {
						expected = body
					}
					if !reflect.DeepEqual(expected, body) {
						t.Error("同样本整页结果不同", n, size, repeat)
						continue
					}
					counts[arm]++
				}
			}
		}
	})
}
