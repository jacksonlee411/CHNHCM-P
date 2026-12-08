package domain

import "testing"

func TestAcceptedOfferComparedWithActualPay(t *testing.T) {
	partTime, _, err := PartTimeAmount("6000.00", "0.8")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		amount, quote, currency, frequency, difference string
		confirm                                        bool
	}{
		{"5000.00", "4800", "CNY", "MONTH", "200.00", true},
		{partTime, "4800", "CNY", "MONTH", "0.00", false},
		{"4800", "5000.01", "CNY", "MONTH", "-200.01", true},
		{"4800", "4800.0001", "CNY", "MONTH", "-0.0001", true},
		{partTime, "4800.0000", "CNY", "MONTH", "0.00", false},
		{"5000", "5000", "USD", "MONTH", "", true},
		{"5000", "60000", "CNY", "YEAR", "", true},
	} {
		got, confirm, err := OfferDifference(tc.amount, "CNY", "MONTH", tc.quote, tc.currency, tc.frequency)
		if err != nil || got != tc.difference || confirm != tc.confirm {
			t.Errorf("compare %s with %s %s/%s: got %q, %t, %v", tc.amount, tc.quote, tc.currency, tc.frequency, got, confirm, err)
		}
	}
}

func TestAnnualReferenceAndAgreedAward(t *testing.T) {
	for input, want := range map[string]string{"180000.00": "15000.00", "10.02": "0.84", "0.00": "0.00"} {
		if got := MonthlyEquivalent(input); got != want {
			t.Errorf("%s 按十二个等额月比较 = %s，希望 %s", input, got, want)
		}
	}
	annual := Amounts{Form: "FIXED", Amount: "180000.00"}
	equal, different := "180000", "15000"
	if amount, e := AwardAmount(&equal, annual); e != nil || amount != "180000.00" {
		t.Fatal(amount, e)
	}
	if _, e := AwardAmount(&different, annual); e == nil {
		t.Fatal("未拒绝与年定额不符的月均额")
	}
	band := Amounts{Form: "RANGE", Minimum: "11000.00", Maximum: "16000.00", Guidance: "15000.00"}
	if _, e := AwardAmount(nil, band); e == nil {
		t.Fatal("缺少个人月薪时采用了建议值")
	}
	for _, input := range []string{"11000.00", "13200.00", "16000.00"} {
		if got, e := AwardAmount(&input, band); e != nil || got != input {
			t.Fatal(got, e)
		}
	}
}
