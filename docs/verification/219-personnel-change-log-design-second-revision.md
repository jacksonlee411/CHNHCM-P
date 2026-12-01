# CHNHCM-219 人员详情薪酬核定与统一变更日志第二轮修订核对

## 1 修订范围和送审版本

2026-11-30，按第二轮评审修订了个人工资的历史取值和升级时对旧窗口提交的处理。两项意见均已落实到负责的合同、办理规则和可判定的验收样本。方案再次送审，产品实施待启动。[219 方案](../archive/plans/219-personnel-change-log-and-pay-decisions.md) · [第二轮评审](219-personnel-change-log-design-rereview.md) · [登记表](../governance/registry.json)

工作树为 `wt-dev-c`，代码基线为 `004a0fc3a6e405f22ce0ad16087f5e938c5d53ae`。219 正文及前轮记录为基线外文档。修订前核对归档中的受评正文，其 SHA-256 为 `a61a4f1069c92883505293256883626ee57c27c7234b03eecc33ea18eb2d6a3a`。本次送审正文为 `64c37516f45fa22b8f42bb852b14aad93fdf1a4c0429746f41406f5ce5140076`。[第二轮受评原稿](data/219-personnel-change-log-design/rereview-input.zip)

## 2 两项意见的核对结果

| 评审意见 | 修订及验收依据 |
| --- | --- |
| 高 · 同一薪标下两份个人工资如何还原 | 对照 M09 的写入与读取，确认个人核定额保存在各自修订的 `amount`，与采用的薪带和指导值分开。验收样本用同一指导值 12,500 元/月和两个个人金额 12,100、12,000 元/月。仅撤计划、薪标历史读权后，查询者仍应看到这 100 元的更正，并可分别打开两份工资核定原件。受限的制度数值和制度原件链接从页面及响应中裁剪。[金额与权限](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-history-comparison) · [撤权前后验收](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-comparison-acceptance) |
| 中 · 已打开的旧窗口可跨期提交 | 对照原编辑器和路由，格式 2 的更正、撤去由独立的写入口接收。方案将新写入升至格式 4，回执读取和结果核实沿用格式 2。两张旧表单要在任期版本仍匹配时直接提交，并核对零个新修订、回执及事件。另测升级前已经受理的申请按原号取回原修订，以及延迟请求在确认未办理后才到达。[写入口与原号恢复](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-write-upgrade) · [跨版本验收](../archive/plans/219-personnel-change-log-and-pay-decisions.md#selected-pay-acceptance) |

## 3 实际验证与待验范围

从已保存的 4380 样本核对，十一月两份记录属于同一核定的不同修订，一月 13,000 元/月属于独立核定，三次办理的提交号均不同。两份原件引用同一薪标、两张旧表单各自直接发出写请求的浏览器观察沿用第二轮评审记录。[合成样本](data/214-assignment-base-pay/awards.json) · [第二轮浏览器记录](219-personnel-change-log-design-rereview.md#4-实测范围)

运行 `go test -tags=integration -count=1 -timeout=12m -v -run '^TestCompensation(Assignment|Annual)BasePayThroughHTTP$' ./internal/bootstrap`，两项均通过。月薪用例验证撤去计划及薪标历史读权后，原修订仍返回 12,100 元且省去制度依据，按原号确认未办理后仅相同输入可重送。年薪用例验证个人年额、撤去恢复前笔、按权读取回执，以及旧格式遭拒时回执和恢复记录均为零。两个 PostgreSQL 18.6 临时容器均已回收。[月薪实库断言](../../internal/bootstrap/compensation_award_integration_test.go) · [年薪实库断言](../../internal/bootstrap/compensation_annual_award_integration_test.go)

`make docs` 通过 205 项脚本测试及仓库结构检查，`git diff --check` 通过。另逐项核对两轮受评原稿、三份前轮报告的摘要、四份报告的接续关系，以及 219 正文、报告和目录入口的本地链接与章节锚点。

本轮实库结果对应现行产品。联合日志在制度撤权后的读数、候选写入口对格式 2 的拒绝、旧窗口刷新重选和跨版本原号恢复，均已列入 219 第 6 节，待实施候选实测。[候选验收条件](../archive/plans/219-personnel-change-log-and-pay-decisions.md#acceptance)
