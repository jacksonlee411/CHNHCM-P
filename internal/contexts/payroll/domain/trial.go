package domain

import (
	"math/big"
	"time"

	"chnhcm.local/chnhcm/internal/foundation"
)

const Rule = "BASIC-CNY-MONTH/HALF_UP-2/v1"
const GrossBeforeAllowance = "BASIC-GROSS-ALLOWANCE/v1"
const Calendar = "基本工资日历"

func MonthDays(month, basis string) ([]string, error) {
	first, e := time.Parse("2006-01", month)
	if e != nil || first.Year() < 1 || first.Year() >= 9999 || (basis != "WEEKDAYS" && basis != "CALENDAR") {
		return nil, foundation.Fail(422, "M10_CALENDAR", "请选择工资月份和计薪日规则")
	}
	days := []string{}
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		if basis == "CALENDAR" || d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			days = append(days, d.Format(time.DateOnly))
		}
	}
	return days, nil
}

func MappingIssue(currency, unit, frequency, mappedFrequency string, factor int) string {
	if currency != "CNY" || unit != "PER_"+frequency {
		return "币种或计量单位缺少允许的转换"
	}
	if frequency != mappedFrequency || frequency == "YEAR" && factor != 12 || (frequency == "MONTH" || frequency == "DAY") && factor != 1 || frequency != "MONTH" && frequency != "YEAR" && frequency != "DAY" {
		return "来源频率与计薪因子冲突"
	}
	return ""
}

// Round only at the earning line. The rational sum also covers mixed frequencies and date segments.
func Portion(quote string, factor, covered, denominator int) (*big.Rat, error) {
	amount, ok := new(big.Rat).SetString(quote)
	if !ok || amount.Sign() < 0 || factor < 1 || denominator < 1 || covered < 0 || covered > denominator {
		return nil, foundation.Fail(422, "M10_QUANTITY", "计薪数量或原金额无效")
	}
	return amount.Mul(amount, big.NewRat(int64(covered), int64(factor)*int64(denominator))), nil
}

func Daily(rate string, days int) (*big.Rat, error) {
	amount, ok := new(big.Rat).SetString(rate)
	if !ok || amount.Sign() < 0 || days < 0 {
		return nil, foundation.Fail(422, "M10_DAILY", "日单价或出勤天数无效")
	}
	return amount.Mul(amount, big.NewRat(int64(days), 1)), nil
}
