package domain

import (
	"math"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func shanghai(i int, changed bool) Policy {
	p := Policy{Kind: Kinds()[i], Region: "SH", Period: f.Period{From: "2025-07-01", Until: "2025-09-01"}, Published: "2025-07-01", Lower: 738400, Upper: 3692100, EmployeeBPS: [5]int{800, 200, 50, 0, 500}[i], EmployerBPS: [5]int{1600, 900, 50, 20, 500}[i]}
	if changed {
		p.Published = "2025-09-18"
		p.Lower = 746000
		p.Upper = 3730200
	}
	if i == 4 {
		p.Lower = 269000
	}
	return p
}
func TestTwoMonths(t *testing.T) {
	for _, person := range []struct {
		name          string
		declared      int64
		before, after [5][2]int64
		delta         [2]int64
	}{
		{"P1", 1000000, [5][2]int64{{80000, 160000}, {20000, 90000}, {5000, 5000}, {0, 2000}, {50000, 50000}}, [5][2]int64{{80000, 160000}, {20000, 90000}, {5000, 5000}, {0, 2000}, {50000, 50000}}, [2]int64{}},
		{"P2", 740000, [5][2]int64{{59200, 118400}, {14800, 66600}, {3700, 3700}, {0, 1480}, {37000, 37000}}, [5][2]int64{{59680, 119360}, {14920, 67140}, {3730, 3730}, {0, 1492}, {37000, 37000}}, [2]int64{1260, 3084}},
	} {
		t.Run(person.name, func(t *testing.T) {
			var delta [2]int64
			for _, month := range []string{"2025-07", "2025-08"} {
				for i, kind := range Kinds() {
					for j, want := range [][5][2]int64{person.before, person.after} {
						got, err := shanghai(i, j == 1).Evaluate(month, person.declared, "enrolled")
						if err != nil || [2]int64{got.Employee, got.Employer} != want[i] {
							t.Fatalf("%s %s %v %v", month, kind, got, err)
						}
						sign := int64(2*j - 1)
						delta[0] += sign * got.Employee
						delta[1] += sign * got.Employer
					}
				}
			}
			if delta != person.delta {
				t.Fatalf("two months: %v", delta)
			}
		})
	}
}
func TestUnsupportedInputs(t *testing.T) {
	p := shanghai(0, false)
	for _, x := range []struct {
		month string
		base  int64
		state string
	}{{"2025-09", 1000000, "enrolled"}, {"2025-07", 0, "enrolled"}, {"2025-07", 1000000, ""}, {"2025-07", 1000001, "enrolled"}} {
		if _, err := p.Evaluate(x.month, x.base, x.state); err == nil {
			t.Fatal(x)
		}
	}
	if _, e := p.Evaluate("2025-07", 1000000, "exempt"); e == nil {
		t.Fatal("unverified exemption")
	}
	if _, e := shanghai(4, true).Evaluate("2025-08", 746100, "enrolled"); e == nil {
		t.Fatal("unverified housing rounding")
	}
	p.EmployeeBPS = 801
	if _, e := p.Evaluate("2025-07", 1000000, "enrolled"); e == nil {
		t.Fatal("incorrect unit rate accepted")
	}
}
func TestAvailableBalance(t *testing.T) {
	for _, x := range []struct {
		input Account
		want  Balance
	}{
		{Account{120, 100, 0, 0}, Balance{20, 20, 0, false}},
		{Account{90, 100, 0, 0}, Balance{0, 0, 10, false}},
		{Account{120, 20, 20, 30}, Balance{80, 50, 0, false}},
		{Account{70, 40, 0, 50}, Balance{30, 0, 0, true}},
		{Account{70, 40, 0, 0}, Balance{30, 30, 0, false}},
		{Account{70, 40, 30, 0}, Balance{}},
	} {
		if got, e := x.input.Balance(); e != nil || got != x.want {
			t.Fatal(x, got, e)
		}
	}
	if _, e := (Account{1, math.MaxInt64, 1, 0}).Balance(); e == nil {
		t.Fatal("overflow")
	}
}
