# CHNHCM-224 制度维护、任职授权与双日历原型复验

## 1 评审范围

2026-12-02 在 `wt-dev-c` 的 `4305e2c` 上修订并复验 212 可点击表单和 224 图册。原 192 张中重画 16 张，另增 7 张。最终 199 张原型、14 条走查路径、201 页 PDF 通过本轮设计复验。212 使用预置结果的合成表单，224 为可按路径翻阅的逐页原图。[212 离线表单](../specs/m09/prototype/compensation-configuration.html) · [224 图册](../archive/assets/experience/224-payroll/index.html) · [PDF](../archive/assets/experience/224-payroll/payroll-atlas.pdf) · [原图摘要、图号及各章检查数](data/224-payroll-policy-access/summary.json)

## 2 角色、日期与独立预期

| 从正常菜单办什么 | 评审结果和适用范围 |
| --- | --- |
| 设置 → 薪酬配置 → 管理人员年薪计划 → P5 年标 | 管理计划引用截至 `2027-12-31`。年标更正同一末日后能读回，`2028-04-01` 的独立后继与前版之间有三个月空档。两类制度表单填业务字段。个人调薪及撤去保留各自原因。七月薪标和十月计划各走一遍删除和取消，各自在独立副本核对原日由一月版本接管、前版自身已到期两种结果。原件可按权打开。A25 展示已验的全期引用保护与统一反馈，A14 按权列出当前及预排计划的缺口明细属于后续设计。[408 实际验收](408-catalog-maintenance-phase4.md#2-两类验收矩阵) · [212 浏览器走查](data/224-payroll-policy-access/configuration.json) |
| 人员名录 → 林禾 0 号主岗 → 薪酬 | B02 在个人轴选中 `2027-01-01` 的决定。原额为 13,000.00 元/月，「适用制度」中 `2027-01-10` 至 `2027-01-19` 空档单列，后版自 `2027-01-20` 起生效。陈芮样本的 B08 从试算核对核定时的原薪标，B11 由原经办人查本人回执。[408 同一核定的空档复验](408-catalog-maintenance-phase5.md#7-与主线集成后的复验及最终交接) · [216 回执与原件](../specs/m09/216-assignment-base-pay-contract.md#pay-commit) |
| 人员名录 → 陈禾 1 号兼岗 → 薪酬 | 拟调薪日两个计划都合格，运营部经办人的一份完整职责只准用 A 调薪，候选只有 A。另授 B 首次定薪仍不能用 B 调薪。研发主岗单独核权。先撤最后一份办理权，旧单给出明确拒绝，预期零笔新核定、零张成功回执。仍有工资读权时保留 8,000.00 元/月。只余职务读权时回到同一兼岗的职务信息。先合法保存，或只撤代理且本职仍完整，两例都预期一笔 8,500.00 元核定、一张成功回执。实际保存结果未知时沿原号恢复。030 已验指定任期查询，031 的组织范围办理和两会话保存顺序待实测。[030 已验范围](030-assignment-base-pay-access.md) · [031 联合验收](../archive/plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果) · [033 权限样例](../archive/plans/033-access-management-prototype-design.md#review-19a) |
| 工资工作台 → 许澄四月工资期 | HR 保存核定即记录计薪来源。D25 的核算员查缺项，D02 的配置经办人可修共享项目映射。C26 两岗获权时主岗为 8,000.00 元（5 月 10 日），兼岗按 8/22 工作日为 800.00 元（5 月 15 日），共 8,800.00 元。C28 只获主岗时保留同一主岗行和归组原件，移除兼岗及跨岗合计。工作台已有企业范围的查看、试算和配置动作。逐份计薪归属授权是 032 设计，双岗双日历是二期首验。[032 已接入范围](../specs/x03/032-cross-module-responsibility-scope-matrix.md#4-路线图接入与验收) · [221 双日历样本](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial) |

## 3 首败、整改与同样本复验

1. 对照 408、030 和 033 重走制度与任职入口。旧 A11、A22 提供启停，A13 缺少原日无接管分支，B08 核算员原件上带有 HR 的回执号。改为含当日的末日与后继、两种删除回执、按角色分开的原件和本人回执。B12 对照图 19b 保留同一兼岗的岗位、职务及返回位置。复核 A13、A14、B02、B08、B12、C28 的最终原尺寸图，并对新旧样本分别检查可见字段、候选和动作。[制度逐图检查](data/224-payroll-policy-access/A-final.json) · [任职逐图检查](data/224-payroll-policy-access/B-final.json) · [日历逐图检查](data/224-payroll-policy-access/C-final.json)
2. 在 212 从「前版已到期」的薪标样本退出，再从设置进入普通计划，首轮发现空档条件串入另一对象。复走发现带样本参数的链接使「取消」丢失焦点，而从十月计划打开薪标再返回时会丢失计划样本。为两类对象分别保留样本来路，返回后核对原焦点、计划仍有空档，以及同路径上的薪标仍由前版接管。另按产品状态改为「适用」，给年薪计划明确引用末日，再从该计划进入年标办理，核对草稿、只读旧链接与返回原计划的焦点。[同一入口的浏览器用例](data/224-payroll-policy-access/verify-configuration.mjs) · [十组成品走查](data/224-payroll-policy-access/configuration.json)
3. 新增第 14 条办理权限路径后，首轮打印检测发现目录超出第二页。调整单页目录的间距，防止条目跨栏截断。独立 PDF 阅读器从两栏分别读取完整路径名称和全部图号，核对所有章节起始页、199 个图题与页码，并解码总图及 199 张页面图逐像素比对。[导出核对](data/224-payroll-policy-access/export.json)

## 4 最终检查与产品交接边界

| 检查 | 本轮结果 |
| --- | --- |
| Chromium 桌面 1440×900、原生 200% | 七章 199 张均按逐图预期重新渲染，并与交付 PNG 比对。2,237 项通过。离线图册逐张打开，14 条有序路径、深链、键盘翻页和返回通过。原生 200% 下另在图册核对 38 个关键视图，1280×900 窗口对应 640×450 CSS 视口。212 的 10 组走查包括双向切换定额与薪带、草稿保留、取消及只读角色，另从入口遍历了 315 个管理员页面及来路组合。[逐图汇总](data/224-payroll-policy-access/summary.json) · [图册浏览器](data/224-payroll-policy-access/gallery.json) · [212 浏览器](data/224-payroll-policy-access/configuration.json) |
| 跨页金额、业务日期及参照 | 95 项跨图比对通过，涉及十天空档、原额、调薪结果及同一主岗可见行。核对 49 个本地留存的参考组件、199 张图注和各图的本仓合同链接。既有分批设计和验收原件按原摘要保存。[样本](data/224-payroll-policy-access/samples.json) · [参照](data/224-payroll-policy-access/sources.json) · [上一版复验](224-payroll-prototype-revision.md) |
| 仓库检查 | `make docs` 的 217 项检查器用例及仓库校验通过。`git diff --check` 通过。`go test ./internal/contexts/compensation/domain -run '^TestNextPolicyBoundaryAcrossGap$' -count=1` 通过，重验制度空档的下一边界。 |

本次交付原型及其验证证据。固定验收环境沿用已有版本，实页与数据库结论引用 408 和 030。031 的组织或责任人群办理及保存竞态、032 的细分核算权限、二期双日历产品试算分别按各自计划实施和签收。[031](../archive/plans/031-assignment-base-pay-write-access.md) · [032](../specs/x03/032-cross-module-responsibility-scope-matrix.md) · [223 二期首验](../plans/223-compensation-payroll-roadmap.md#stage-two)
