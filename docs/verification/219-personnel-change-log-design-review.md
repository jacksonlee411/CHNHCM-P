# CHNHCM-219 人员详情薪酬核定与统一变更日志方案评审

## 1 受评版本与结论

**修改后复审。** 薪酬正文只呈现所选工资决定，更正记录进入人员详情共用的「变更日志」，这两项设计可以保留。进入实施前，需补齐第 2 节三项高优先和两项中优先问题，确保经办人只维护所选核定，查询者按当前权限查回每次办理的原件和差异。

2026-11-30，Codex 按用户委托评审 `wt-dev-c` 的未提交草案。代码基线为 `004a0fc3a6e405f22ce0ad16087f5e938c5d53ae`，受评正文 SHA-256 为 `7088e690fe7f5bb27952b5190a98cabcaa7a3ae7f3ed1efb9000157e47967b69`。基线外已有 219 正文、登记和导航。本次结论登记为 `changes_requested`，产品实施待启动。[受评方案](../archive/plans/219-personnel-change-log-and-pay-decisions.md) · [评审登记](../governance/registry.json)

## 2 需修订的条款与复审条件

### 2.1 高　仅有薪酬历史权时，联合日志需要独立的准入与返回合同

219 第 3.2 节要求历史获权但零笔时仍显示日志。设一份获权任职尚未定薪，甲有工资读权及薪酬历史权，乙只有工资读权，两人均无个人资料历史权。当前薪酬准入对两人都能返回 `available=true`，两人读到的薪酬历史行也都为空。原 M01 分页先核个人资料及历史权，成功响应必带本人的 `throughSourceVersion`。第 4 节拟扩展该接口，尚未约定联合模式在没有可披露的 M01 来源时返回什么。另一个边界是最后一类历史权撤回后，原日志标题也随页签消失。[219 读取方案](../archive/plans/219-personnel-change-log-and-pay-decisions.md#read-and-history) · [工资准入](../../internal/contexts/compensation/infra/postgres/award_read.go) · [个人资料准入](../../internal/contexts/personnel/infra/postgres/change_log.go) · [公开响应结构](../../api/openapi.yaml)

**复审条件。** 定义各域对该人、该任期可否列举历史的结果，集合准入与仅持准确原件的阅读资格分别判定。明确旧 M01 单源请求和联合请求的识别方式，联合上界由实际获权来源组成。用甲、乙走同一任职入口，甲见日志空态，乙仅见工资轴。来源未获权时省去该来源，已获权来源临时失败可重试。从原件返回时若仅失去一个来源，保留其余可读历史。最后一个来源失权时返回仍可读的业务页签并归焦。[原人员日志合同](../specs/m01/503-person-registration-design.md#m01-change-query) · [仅持原件的入口](../specs/m04/507-job-information-tab.md#personnel-action-register)

### 2.2 高　个人资料变更须显式继承 505 的历史披露范围

219 第 2 节列出 502、503，第 3.2 节承诺显示获权字段的前后值。现行 505 第 1 节另外限定，个人资料九栏中的新增栏目只开放当前维护，栏目名称、数量、正文及差异均不进入现有历史响应。当前能读银行账户或健康资料，并持有普通人员日志权，仍不足以查这些栏目过去的值。505 同节还保留了兼岗仅有职务信息的旧表述，需要与拟议页签矩阵对齐。[219 规范清单](../archive/plans/219-personnel-change-log-and-pay-decisions.md#standards-to-revise) · [505 适用范围](../specs/m01/505-personal-profile-contract.md#1-谁在什么入口办理) · [M01 现行日志字段](../../internal/contexts/personnel/infra/postgres/change_log.go)

**复审条件。** 将 505 纳入逐条核对，写明统一入口沿用 501–503 已开放的 M01 历史范围。用一次整页保存同时修改电话和银行账户，具备当次授权的读者可查电话差异。列表、来源明细、原件、筛选候选及计数均按现行历史投影，受限栏目的名称、值和条数没有展示入口。可以保留的办理摘要仍按 503 解释。[人员差异与遮罩规则](../specs/m01/503-person-registration-design.md#m01-change-query)

### 2.3 高　调薪与撤去的历史金额需要办理当时的依据

同日更正可以沿同一核定的前一修订还原。不同核定之间另有一层关系。现行 `previous` 外键指向同一 `awardId`。调薪时读取前笔用于校验，撤去修订保留被撤核定的金额，撤去预览从当前有效邻项取恢复金额。219 第 4 节处理了预览和更正配对，尚缺调薪及撤去在日志中展示哪项差异、如何按当次来源查回的约定。[219 办理与历史](../archive/plans/219-personnel-change-log-and-pay-decisions.md#read-and-history) · [工资修订与外键](../../db/migrations/00063_assignment_base_pay.sql) · [写入及相邻期间处理](../../internal/contexts/compensation/infra/postgres/award_write.go)

**复审条件。** 在 12,000 元/月的前笔之后插入 12,800 元/月，再撤去，撤去时恢复 12,000。随后把前笔更正为 12,200。查撤去日志应能核对当时被撤的 12,800 和当时恢复的 12,000，另查该生效日的工资才得到 12,200。明确新办理需要保留或可重放的准确前笔、恢复修订与各自单位。旧单只有处理结果可证时，展示已证实的处置和原件。另验调薪原件在前笔后来更正后仍按当时证据显示。[准确前后值规则](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-change-log-table) · [核定身份与历史](../specs/m09/216-assignment-base-pay-contract.md#3-核定身份期间和历史)

### 2.4 中　一次共同办理可能需要两个原件入口

219 第 3.2 节写了一次保存的多字段差异和组内的「查看当次资料」，第 6 节验证关系级转正去重。M04 另有相反的计数样本。「晋升并调动」一次保存、一个回执，同一任职当日有两笔独立业务事实及两份原件。两项可以采用不同通知。若整组只给一个原件，另一项的依据无从核对。[219 日志布局](../archive/plans/219-personnel-change-log-and-pay-decisions.md#page-and-actions) · [506 共同办理验收](../specs/m04/506-job-information-records.md#m04-ac-019) · [403 共同写入合同](../specs/m04/403-hire-technical-contract.md#same-day-action-write)

**复审条件。** 按共享日志的一次操作分组，组内逐项列示获权的晋升和调动，各链接其准确修订，按办理组分页。用共同保存、同日分别保存、同一关系转正从两个相关任职进入三组输入，分别验一组内两份原件、两组独立办理、同一笔转正。原件和筛选只计入当前可披露的事项。[012 多记录操作与链接](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-source-links)

### 2.5 中　原问题退出需要直接的反向验收

第 6 节前两行核对两个日期、三笔日志、表单带入原值。假设候选增加了统一日志和正确的「更多操作」菜单，同时仍渲染原有整表及跨期行按钮，上述数值和从新菜单进入的表单仍可全部满足。第 5 节虽要求撤表，验收用例还不能据此判出残留。[219 交付条件](../archive/plans/219-personnel-change-log-and-pay-decisions.md#delivery-order) · [219 验收用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#acceptance)

**复审条件。** 经办人分别选十一月、一月，只能从所选核定进入该笔更正或撤去。核对正文及键盘可达控件中均无另一日期的维护入口，也无全任期修订表。核对只切换工资日期时的详情响应不含全量 `items`，打开日志才读取分页历史。保留对只读者可查原件的正向验证。[现行取数](../../internal/contexts/compensation/infra/postgres/award_timeline.go) · [现行表行入口](../../apps/web/src/features/compensation/BasePayPanel.tsx)

## 3 本次核查与后续验收

在 4380 的原构建 `f4f1408` 上，用 Chromium 140.0.7339.186、1440×900，从「人员 → 人员名录」搜索「薪酬样本陈禾」进入 0 号主岗。经办与查询账号分别选 2026-11-30 和 2027-01-01，均见相同的三行修订，均可打开 12,100 元/月的首次原件，页头均无日志页签。经办人选中一月仍有两个更正入口，打开十一月表单并取消。查询者的更正入口为零。该次现场操作产生零笔工资提交。[样本入口](http://127.0.0.1:4380/personnel/employees/e8c55ee2-c12b-41c6-9bd6-d06546bb5e4c/assignments/d016b15e-d76b-45fa-aa78-cecceffbd3cb?assignmentDay=2026-11-01&tab=pay) · [原构建与样本](data/218-assignment-pay-policy-periods/4380.json)

在该代码基线用 Go 1.26.8、隔离的 PostgreSQL 18.6 复跑以下用例。

| 实库用例 | 实际结果 |
| --- | --- |
| `TestPersonnelLogPaginationAndFilters`、`TestPersonnelLogAuthorizedSourceDifferences` | 两项通过。现有个人日志按办理分页，翻页沿用同一来源上界，字段差异按当前授权和遮罩显示。[M01 日志用例](../../tests/integration/personnel_log_test.go) |
| `TestCompensationAssignmentBasePayThroughHTTP`、`TestCompensationAnnualBasePayThroughHTTP` | 两项通过。更正后仍能查原工资及回执，撤去后可恢复前笔，年薪和月薪保留各自单位。[月薪用例](../../internal/bootstrap/compensation_award_integration_test.go) · [年薪用例](../../internal/bootstrap/compensation_annual_award_integration_test.go) |
| `TestAssignmentPromotionUsesActualGradeAndOneDailySource/pair` | 通过。晋升与调动共用回执，两个办理身份可分别查回各自采用的原件。[共同办利用例](../../internal/bootstrap/assignment_promotion_integration_test.go) |

各用例已回收自建数据库容器。浏览器会话已关闭，`wt-dev-c` 负责的 default 环境（Web 4380、API 8380、DB 54370）继续供用户验收，结束时已复查原入口可达。用户验收结束或下次更新时再复查。[4380 环境交接](218-assignment-pay-policy-periods.md#3-固定环境对照)

这些结果用于确认受评方案需要继承的现行行为。第 2 节的五项条件用于下一版方案复审，统一视图的产品验收待实施候选交付。[219 当前登记](../governance/registry.json)
