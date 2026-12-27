package postgres

import p "chnhcm.local/chnhcm/internal/contexts/payroll/public"

// Derive the diagnostic projection only from an already authorized detail.
// Never copy source values, original references, notes or raw errors.
func groupSteps(v *p.GroupOutcome) []p.GroupStep {
	if v == nil {
		return nil
	}
	if v.State == "CALCULATED" && v.Amounts != nil && len(v.Trials) > 0 && v.Proposal != "" && v.Contribution != "" && v.Assessment != "" {
		return []p.GroupStep{
			{Step: "试算工资", Unit: "任职", Reason: "工资项目", State: "已核算"},
			{Step: "核对拟发收入", Unit: "人", Reason: "个人收入", State: "已核算"},
			{Step: "核对个人缴费", Unit: "人", Reason: "参缴义务", State: "已核算"},
			{Step: "核对个人所得税", Unit: "人", Reason: "扣缴评估", State: "已核算"},
			{Step: "计算实发工资", Unit: "人", Reason: "个人实发", State: "已核算"},
		}
	}
	if v.State != "INCOMPLETE" {
		return nil
	}
	var step, unit, why string
	switch v.IssueKind {
	case "ROSTER":
		step, unit, why = "清点名单", "任职", "计薪归属"
	case "PREVIOUS":
		step, unit, why = "核对已封存工资", "人", "正式结果"
	case "WAGE":
		step, unit, why = "试算工资", "任职", "工资项目"
	case "INCOME":
		step, unit, why = "核对拟发收入", "人", "个人收入"
	case "CONTRIBUTION":
		step, unit, why = "核对个人缴费", "人", "参缴义务"
	case "TAX":
		step, unit, why = "核对个人所得税", "人", "扣缴评估"
	default:
		return nil
	}
	return []p.GroupStep{{Step: step, Unit: unit, Reason: why, State: "待补"}}
}
