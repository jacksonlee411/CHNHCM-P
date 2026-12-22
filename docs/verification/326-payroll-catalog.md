# CHNHCM-326 工资、个税和参缴的业务对象目录

[登记表](../governance/registry.json) · [专项与独立评审](326-access-platform.md) · [目录用例](../../tests/e2e/payroll045.spec.ts) · [业务对象登记](../../internal/bootstrap/objectcatalog/register.json)

## 1 范围与独立预期

D 固定树，主线基线 266113196c0948f4c5b8a0766102b01f01966984 加本次工作区，2026-12-22。临时实例 d326-regular，Chromium，PostgreSQL 18.6，仅合成单岗、两类参缴账户和独立扣缴登记。依据 [040](../specs/m10/040-pay-group-entry-rules.md) 的查找与返回、[028](../specs/x03/028-local-account-and-authorization.md) 的管理员资格，以及下表各实际对象办理入口核对。查找词、目标名称和页面标题来自实施前的 045 验收表。每项从设置查询后进入，按原条件返回，核行焦点与原滚动位置。

| 对象键 | 查找词 | 目录名称 | 预期办理页 | 入口 |
| --- | --- | --- | --- | --- |
| balanceDefinition | 累计指标定义 | 累计指标定义 | 累计指标定义 | `/payroll/config/balance-definitions` |
| payrollOpening | 工资期初 | 工资累计期初 | 工资累计 | `/payroll/balances` |
| payrollOpeningLine | 工资累计期初行 | 工资累计期初行 | 工资累计 | `/payroll/balances` |
| payrollBalance | 工资累计 | 工资累计 | 工资累计 | `/payroll/balances` |
| payrollBalanceEntry | 工资累计流水 | 工资累计流水 | 工资累计 | `/payroll/balances` |
| incomeProposal | 拟发清单 | 拟发清单 | 工资工作台 | `/payroll/workbench` |
| contributionDeduction | 工资参缴实扣 | 工资参缴实扣 | 工资工作台 | `/payroll/workbench` |
| withholdingRegistration | 扣缴义务人登记 | 扣缴义务人登记 | 扣缴义务人登记 | `/tax/registrations` |
| taxPolicy | 税务规则 | 税务规则 | 税务规则 | `/tax/policies` |
| taxIdentity | 税收身份 | 税收身份 | 税收身份 | `/tax/identities` |
| taxDeduction | 个税扣除信息 | 个税扣除信息 | 个税扣除信息 | `/tax/deductions` |
| taxLedgerEntry | 税务累计流水 | 税务累计流水 | 税务累计账 | `/tax/ledgers` |
| taxOpening | 个税期初 | 税务期初 | 税务累计账 | `/tax/ledgers` |
| taxOpeningLine | 税务期初行 | 税务期初行 | 税务累计账 | `/tax/ledgers` |
| taxLedger | 税务累计账 | 税务累计账 | 税务累计账 | `/tax/ledgers` |
| taxAssessment | 适用税务评估 | 个税计算结果 | 税务评估 | `/tax/assessments` |
| taxCommitment | 工资税务承诺 | 所得确认控制记录 | 所得确认 | `/tax/commitments` |
| incomeItemPlan | 所得成员明细 | 所得明细处理计划 | 所得确认 | `/tax/commitments` |
| incomeRecognition | 所得确认 | 所得确认 | 所得确认 | `/tax/commitments` |
| agencyAccount | 经办账户 | 社保公积金经办账户 | 经办账户 | `/contribution/accounts` |
| contributionPolicy | 参缴规则 | 参缴规则 | 参缴规则 | `/contribution/policies` |
| contributionProof | 缴费证明 | 个人缴付证明 | 参保与缴存登记 | `/contribution/enrollments` |
| contributionEnrollment | 参保与缴存登记 | 参保与缴存登记 | 参保与缴存登记 | `/contribution/enrollments` |
| contributionObligation | 参缴义务 | 参缴义务 | 参缴义务 | `/contribution/obligations` |
| obligationVersion | 应缴义务版本 | 应缴义务版本 | 参缴义务 | `/contribution/obligations` |

## 2 首败及整改

首次在累计指标定义遇到 404，已有页面未登记为可用。按现有业务入口补齐对象、别名和实际读取判断，清除两处已替换的人员登记路径。再次测试向内置管理员发放受限业务职责返回 403。保留限制。在可丢弃实例先为具名工资经办人发业务职责，部署侧按原管理员身份交接，再以接替人的新会话查目录。每轮查看结束即交回，才由独立管理员撤权。

## 3 结果

桌面 1440×900 和原生 200% 通过。无目录权限的普通经办人逐项得到 403。只持目录资格可读说明，没有相应的业务链接。先授配置读取，个税累计和参缴义务仍不可进。补授具名人员和账户读取后逐项进入对应业务页。撤个税人员读取保留税务规则、参缴义务。撤参缴配置读保留获权个人证明。全部收回后累计、税务规则和缴付证明不再显示入口。

原生缩放先后触及十二和二十分钟的整例时限。再次走查进程中断，核对临时管理权并用部署管理工具交还原持有人后再测。重载后等到实际导航出现，再从当下可见的菜单进入。检查操作页已在前台，单步限二十五秒。原生放大下包含二十五个入口、逐项返回原行及最后收回授权的整例通过。再次核对管理权已归还。

## 4 限制

本记录只核已列的业务对象查找、授权与办理页面入口，静态说明不携带人员或薪资明细。真实结算、纠错、撤权、用户操作环境、主线及正式检查分别记录在专项。
