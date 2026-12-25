//go:build integration && accesscapacity

package bootstrap_test

import (
	"fmt"
	"maps"
	"reflect"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
)

func TestDeskPair327(t *testing.T) {
	deskSample327(t, 100, func(x *payrollCase, n int) {
		if n != 87 && n != 100 {
			return
		}
		second := x.f.login("admin", x.f.password)
		if x.b.subject != second.subject {
			t.Fatal("两个独立会话须有相同授权主体")
		}
		store := x.f.runtime.Payroll.(*paydb.Store)
		posts := store.Assignments
		defer func() { store.Assignments = posts }()
		before := x.ledger("")
		type reply struct {
			kind    int
			status  int
			result  planBody
			elapsed time.Duration
			err     error
		}
		action := payrollAPI + "/workbench?pageSize="
		paths := []string{action + "20&sort=name&primary=primary", action + "100&sort=-name&primary=primary", action + "20&sort=name&primary=primary&page=5"}
		fetch := func(j int, b *browser) reply {
			start := time.Now()
			status, body, e := b.response("GET", paths[j], nil, "")
			return reply{j, status, body, time.Since(start), e}
		}
		var expected [3]planBody
		for run := 0; run < 4; run++ {
			for k := range 2 {
				arm := (k + run) % 2
				store.Assignments = posts
				if arm == 0 {
					store.Assignments = deskReference327{posts}
				}
				verify := func(r reply) {
					t.Helper()
					j := r.kind
					t.Logf("pair n=%d arm=%d round=%d kind=%d status=%d ms=%.3f", n, arm, run, j, r.status, float64(r.elapsed.Microseconds())/1000)
					if r.err != nil || r.status != 200 || r.elapsed >= 10*time.Second {
						t.Errorf("工作台取数失败 %d %d %v", r.status, j, r.err)
						return
					}
					terms, _ := r.result["terms"].([]any)
					if r.result["total"] != float64(n) || len(terms) != []int{20, n, n - 80}[j] {
						t.Fatal("总数或分页不符", n, j, len(terms))
					}
					for i, v := range terms {
						index := []int{i, n - 1 - i, i + 80}[j]
						if v.(planBody)["name"] != fmt.Sprintf("合成人员%04d", index) {
							t.Fatal("姓名、顺序或分页不符", n, j, i)
						}
					}
					if expected[j] == nil {
						expected[j] = r.result
					}
					if !reflect.DeepEqual(expected[j], r.result) {
						t.Fatal("结果发生变化", n, j, run)
					}
				}
				if run > 0 {
					ready := make(chan struct{})
					ch := make(chan reply, 2)
					go func() { <-ready; ch <- fetch(0, x.b) }()
					go func() { <-ready; ch <- fetch(1, second) }()
					close(ready)
					a, b := <-ch, <-ch
					verify(a)
					verify(b)
				} else {
					verify(fetch(0, x.b))
					verify(fetch(1, second))
				}
				if run == 0 || run == 3 {
					verify(fetch(2, x.b))
				}
			}
		}
		if !maps.Equal(before, x.ledger("")) {
			t.Fatal("只读工作台改变了工资资料")
		}
	})
}
