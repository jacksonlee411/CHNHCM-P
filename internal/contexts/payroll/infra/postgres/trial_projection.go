package postgres

import (
	"math/big"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

func describeTrialLines(trial *p.Trial) {
	for i := range trial.Lines {
		line := &trial.Lines[i]
		line.OriginalLine = i + 1
		if line.ResultItem == "" {
			line.ResultItem = line.Mapping.Item
		}
		if line.ResultItem == "" {
			switch {
			case line.Bonus != nil:
				line.ResultItem = "BONUS"
			case line.Allowance != nil:
				line.ResultItem = "ALLOWANCE"
			default:
				line.ResultItem = "BASIC"
			}
		}
		if line.ResultName == "" {
			switch {
			case line.ResultItem == "ABSENCE":
				line.ResultName = "无薪缺勤"
			case line.Bonus != nil && line.Bonus.Name != "":
				line.ResultName = line.Bonus.Name
			case line.Allowance != nil && line.Allowance.Name != "":
				line.ResultName = line.Allowance.Name
			case line.ResultItem == "BASIC":
				line.ResultName = "基本工资"
			case line.ResultItem == "BONUS":
				line.ResultName = "奖金"
			default:
				line.ResultName = line.ResultItem
			}
		}
		if line.DisplayAmount == "" {
			if exact, ok := new(big.Rat).SetString(line.Exact); ok {
				line.DisplayAmount = exact.FloatString(2)
			}
		}
	}
}

func describeTrialResults(trials []p.Trial) {
	for i := range trials {
		describeTrialLines(&trials[i])
	}
}
