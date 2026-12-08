package domain

import (
	"math/big"
	"strings"
)

// OfferDifference compares an accepted quote with the actual individual award.
// Different currencies or frequencies require a decision without a numeric gap.
func OfferDifference(amount, currency, frequency, quoted, quoteCurrency, quoteFrequency string) (difference string, needsConfirmation bool, err error) {
	if currency != quoteCurrency || frequency != quoteFrequency {
		return "", true, nil
	}
	normalized, _, err := Decimal("amount", amount, 2)
	if err != nil {
		return "", false, err
	}
	if strings.Trim(quoted, "0123456789.") != "" {
		return "", false, Invalid("quote", "无法核对接受修订的报价金额")
	}
	offered, ok := new(big.Rat).SetString(quoted)
	if !ok {
		return "", false, Invalid("quote", "无法核对接受修订的报价金额")
	}
	actual, _ := new(big.Rat).SetString(normalized)
	gap := actual.Sub(actual, offered)
	_, fraction, _ := strings.Cut(quoted, ".")
	places := max(2, len(strings.TrimRight(fraction, "0")))
	return gap.FloatString(places), gap.Sign() != 0, nil
}

// PartTimeAmount applies the contractual FTE once, at the award. Salary bands
// apply to the full-time monthly amount before this multiplication.
func PartTimeAmount(full, factor string) (string, string, error) {
	normalized, units, err := Decimal("fullTimeFactor", factor, 6)
	if err != nil || units.Sign() <= 0 || units.Cmp(big.NewInt(1000000)) > 0 {
		return "", "", Invalid("fullTimeFactor", "全职当量须大于零且不超过一，最多六位小数")
	}
	amount, ok := new(big.Rat).SetString(full)
	if !ok {
		return "", "", Invalid("amount", "请填写全职基本月薪")
	}
	amount.Mul(amount, new(big.Rat).SetFrac(units, big.NewInt(1000000)))
	return roundReference(amount, 2), strings.TrimRight(strings.TrimRight(normalized, "0"), "."), nil
}

// MonthlyEquivalent compares an agreed annual amount over twelve equal months.
func MonthlyEquivalent(annual string) string {
	value, ok := new(big.Rat).SetString(annual)
	if !ok {
		return ""
	}
	return roundReference(value.Quo(value, big.NewRat(12, 1)), 2)
}

func AwardAmount(input *string, standard Amounts) (string, error) {
	if standard.Form == "FIXED" {
		if input != nil {
			confirmed, _, err := Decimal("amount", *input, 2)
			if err != nil {
				return "", err
			}
			if confirmed != standard.Amount {
				return "", Invalid("amount", "基本年薪须等于生效日职级定额")
			}
		}
		return standard.Amount, nil
	}
	if input == nil {
		return "", Invalid("amount", "请填写个人基本月薪")
	}
	return monthlyAwardAmount(*input, standard)
}

// A monthly award uses the exact contract amount on its effective day.
func monthlyAwardAmount(input string, band Amounts) (string, error) {
	amount, value, err := Decimal("amount", input, 2)
	if err != nil {
		return "", err
	}
	if band.Form != "RANGE" {
		return "", Invalid("planId", "请选择人民币月额连续薪带")
	}
	_, low, err := Decimal("minimum", band.Minimum, 2)
	if err != nil {
		return "", err
	}
	_, high, err := Decimal("maximum", band.Maximum, 2)
	if err != nil {
		return "", err
	}
	if value.Cmp(low) < 0 || value.Cmp(high) > 0 {
		return "", Invalid("amount", "基本月薪须在生效日薪带上下限内")
	}
	return amount, nil
}
func AwardBasic(rows []Component, grade string) (Component, string, bool) {
	var basic *Component
	for i := range rows {
		if rows[i].Nature == "BASIC" {
			if basic != nil {
				return Component{}, "", false
			}
			basic = &rows[i]
		}
	}
	if basic == nil || basic.Method != "GRADE_RATE" || basic.Currency != "CNY" || basic.Precision != 2 {
		return Component{}, "", false
	}
	unit, ok := FrequencyUnit(basic.Frequency)
	if !ok || basic.Unit != unit || (basic.Frequency != "MONTH" && basic.Frequency != "YEAR") {
		return Component{}, "", false
	}
	for _, r := range basic.Rates {
		if r.GradeID == grade {
			return *basic, r.RateID, true
		}
	}
	return Component{}, "", false
}
