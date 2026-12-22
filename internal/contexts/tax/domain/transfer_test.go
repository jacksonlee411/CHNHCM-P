package domain

import "testing"

func TestTransferHousingLimit326(t *testing.T) {
	const day = "2025-08-25"
	for _, tc := range []struct {
		name, paidOn                  string
		average, employee, paid, want int64
	}{
		{"covered", day, 1000000, 110000, 110000, 120000},
		{"above limit", day, 740000, 110000, 110000, 0},
		{"missing", day, 0, 110000, 110000, 0},
		{"outside coverage", day, 3692101, 110000, 110000, 0},
		{"not paid in full", day, 1000000, 110000, 109999, 0},
		{"early", "2025-08-23", 1000000, 110000, 110000, 0},
		{"late", "2025-08-26", 1000000, 110000, 110000, 0},
		{"at limit", day, 740000, 88800, 88800, 88800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TransferHousingLimit("SH", "2025-08", day, tc.paidOn, tc.average, tc.employee, tc.paid)
			if got != tc.want || (err == nil) != (tc.want > 0) {
				t.Fatal(got, err)
			}
		})
	}
}
