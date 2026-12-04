package domain

import (
	"math/big"
	"regexp"
)

var bonusDecimal = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,4})?$`)

func ValidBonusCoefficient(value string) bool { return bonusDecimal.MatchString(value) }

// BonusSuggestion applies the service fraction once and rounds HALF_UP to a cent.
func BonusSuggestion(base, percent, coefficient string, months, total int, capCents int64) (int64, int64, error) {
	if months < 0 || total < 1 || months > total || capCents < 0 {
		return 0, 0, Invalid("period", "奖金服务期或个人上限无效")
	}
	value := big.NewRat(int64(months), int64(total))
	for _, field := range []string{base, percent, coefficient} {
		if !bonusDecimal.MatchString(field) {
			return 0, 0, Invalid("amount", "请输入有效的奖金金额、目标比例及绩效系数")
		}
		factor, _ := new(big.Rat).SetString(field)
		value.Mul(value, factor)
	}
	// Converting yuan to cents cancels the division by 100 for the percentage.
	rounded, ok := new(big.Int).SetString(value.FloatString(0), 10)
	if !ok || !rounded.IsInt64() {
		return 0, 0, Invalid("amount", "奖金超出支持范围")
	}
	gross := rounded.Int64()
	return gross, min(gross, capCents), nil
}

// BonusCloseIssue checks the recorded disposition, including the grant or exit evidence.
func BonusCloseIssue(state, grant, reason, issue string) string {
	switch state {
	case "GRANTED":
		if grant != "" {
			return ""
		}
	case "WITHDRAWN":
		if grant != "" && reason != "" {
			return ""
		}
	case "EXITED":
		if reason != "" {
			return ""
		}
	case "RESERVED":
		return "预占尚未转授或释放"
	case "DRAFT", "RELEASED":
		if issue != "" {
			return issue
		}
		return "尚待授予或登记退出"
	}
	return "结果待查明"
}
