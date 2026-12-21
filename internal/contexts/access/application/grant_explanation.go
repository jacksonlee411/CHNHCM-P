package application

import access "chnhcm.local/chnhcm/internal/contexts/access/public"

// GrantExplanation describes the already visible grant. It never evaluates a
// transaction for the subject or looks up other grants and protected targets.
func GrantExplanation(accountState string, grant access.ManagedGrant) string {
	account := "账号已启用。"
	if accountState != "active" {
		account = "账号当前不可用，无法凭此账号办理业务。"
	}
	switch grant.State {
	case "revoked":
		return account + "此份授予已撤销，其他授予仍各自判断。"
	case "expired":
		return account + "此份授予已到期，从到期时刻起不再适用。"
	case "disabled":
		return account + "适用日期的角色、范围或字段配置不可用，此份授予无法使用。"
	case "future":
		return account + "此份授予尚未生效，所列配置按授予开始日选取。办理时仍须重新核对。"
	case "active":
	default:
		return account + "无法确认此份授予的状态。"
	}
	if grant.Denied {
		return account + "此条拒绝生效中。匹配的读取请求受限，其他许可不能覆盖相同范围的拒绝。"
	}
	const active = "此份许可生效中。"
	var condition string
	switch {
	case grant.HRService != nil:
		condition = "办理时还须核对服务归属、服务事项和本次操作所需的字段。"
	case grant.Attribution != nil:
		condition = "办理时还须核对原件的计薪主体、工资定义、薪资组和所需的专项权限。"
	case grant.Purpose == "basepay" || grant.Purpose == "employment" || grant.PayScope != nil:
		condition = "办理时逐份核对任职和所需字段。按部门管理时，以办理当天的实际任职归属为准。"
	default:
		condition = "办理时还须核对具体对象、业务动作、所需字段和适用的限制。"
	}
	return account + active + condition
}
