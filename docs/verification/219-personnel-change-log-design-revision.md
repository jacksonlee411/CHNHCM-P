# CHNHCM-219 人员详情薪酬核定与统一变更日志方案修订核对

## 1 版本与结论

2026-11-30，Codex 按首审意见修订 219，并逐项核对办理规则、源域责任和验收样本。三项高优先级、两项中优先级意见均已落实到方案。修订稿进入复审，产品实施待启动。[修订稿](../archive/plans/219-personnel-change-log-and-pay-decisions.md) · [首审意见及现场证据](219-personnel-change-log-design-review.md)

工作树为 `wt-dev-c`，代码基线为 `004a0fc3a6e405f22ce0ad16087f5e938c5d53ae`。首审草案原为未提交文件，修订前已按仓内相对路径保存，解包后 SHA-256 为 `7088e690fe7f5bb27952b5190a98cabcaa7a3ae7f3ed1efb9000157e47967b69`，与首审报告一致。此次送审稿 SHA-256 为 `a61a4f1069c92883505293256883626ee57c27c7234b03eecc33ea18eb2d6a3a`。[首审原稿](data/219-personnel-change-log-design/before-revision.zip) · [登记表](../governance/registry.json)

## 2 五项意见的修订位置

| 首审条款 | 修订后的判定依据 |
| --- | --- |
| 2.1 无个人资料历史权时的日志准入 | 保留 M01 原响应，另明确查询来源权限与联合分页的请求、响应及错误。验收让两名权限不同的读者进入同一份尚未定薪的任职，并检查仅持原件、旧模式、来源暂时失败、部分及全部历史权撤回时的可读范围和键盘焦点。[读取合同](../archive/plans/219-personnel-change-log-and-pay-decisions.md#history-access-response) · [角色及撤权用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#access-and-disclosure-acceptance) |
| 2.2 九栏扩展资料的历史披露 | 505 进入规范清单与交付顺序。电话和银行账户一起保存时，只按 503 返回获权电话差异。仅改账户的办理可以显示摘要，受限字段的名称、正文及数量须从所有历史入口裁剪。[披露范围](../archive/plans/219-personnel-change-log-and-pay-decisions.md#personal-history-projection) · [混合保存用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#access-and-disclosure-acceptance) |
| 2.3 调薪与撤去的当次工资 | 新办理由 M09 在同一事务内固定比较两侧的修订及单位。撤去以后再更正前笔，用当次日志和重新查日两个入口核对不同答案。另验明确无前笔、年薪接月薪、旧单缺少依据和撤权。[工资比较依据](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-history-comparison) · [历史金额用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-comparison-acceptance) |
| 2.4 一次职务办理有多份原件 | 共同保存的晋升和调动为一组、两份原件，分别保存为两组。同一关系转正从两份任职查到同一原件。组内标题、可筛内容和链接均按逐项权限生成。[分组及逐项原件](../archive/plans/219-personnel-change-log-and-pay-decisions.md#job-log-originals) · [三种办理样本](../archive/plans/219-personnel-change-log-and-pay-decisions.md#group-originals-acceptance) |
| 2.5 验证旧表和跨日期入口退出 | 在两个日期分别检查正文、键盘可达入口和表单目标，记录选日详情与首次打开日志的请求。任一日期仍有可达的跨期写入口、全任期修订表或选日时读取全量修订，即可判出整改失败。只读者仍可从日志查回两个同日原件。[选日与反向验收](../archive/plans/219-personnel-change-log-and-pay-decisions.md#selected-pay-acceptance) |

## 3 样本与核对范围

读取 4380 已保存的合成工资快照，十一月的 12,100 和 12,000 元/月属同一核定的两份修订，一月的 13,000 元/月属另一核定，三笔各有自己的回执。另核对工资轴两日和十一月核定内的两段制度。以这些数值为前置，在内存中按生效日复算隔离用例的独立预期。插入和撤去的两次办理分别是 12,000 → 12,800、12,800 → 12,000 元/月。前笔后来更正后，按日查 2026-12-15 和 2026-12-31 均为 12,200，2027-01-01 仍为 13,000。[原核定与回执样本](data/214-assignment-base-pay/awards.json) · [原按日工资](data/214-assignment-base-pay/after-restart.json) · [4380 日期与制度段](data/218-assignment-pay-policy-periods/4380.json)

核对现有 OpenAPI 的 M01 必填上界、M09 同笔前修订外键，以及 M04 回执分别指向两项办理的用例。首审的 4380 经办与查询角色实测作为旧页面基线。新联合接口、薪酬写入证据、菜单与键盘的实际结果，待实施候选依第 6 节验证。[OpenAPI](../../api/openapi.yaml) · [M09 修订表](../../db/migrations/00063_assignment_base_pay.sql) · [M04 共同办利用例](../../internal/bootstrap/assignment_promotion_integration_test.go) · [产品验收条件](../archive/plans/219-personnel-change-log-and-pay-decisions.md#acceptance)

在隔离 PostgreSQL 18.6 上运行 `go test -tags=integration -count=1 -run '^(TestPersonnelBankHealth|TestPersonnelLogAuthorizedSourceDifferences)$' ./tests/integration`，两项通过。当前 M01 普通原件排除银行和健康扩展资料，日志按权匹配电话差异，无可披露差异时仍可保留办理摘要。测试自建的两个数据库容器均已回收。[银行及健康资料用例](../../tests/integration/personnel_bank_health_test.go) · [日志授权差异用例](../../tests/integration/personnel_log_test.go)

`make docs` 的 205 项脚本测试及仓库结构检查通过，`git diff --check` 通过。另行校验了三份 219 文档和总索引中 219 入口的 121 处本地链接及章节锚点、首审原稿的解包摘要，以及登记中首审与修订核对的接续关系。
