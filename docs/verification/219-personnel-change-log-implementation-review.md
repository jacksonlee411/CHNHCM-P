# CHNHCM-219 人员详情变更日志与薪酬核定实施评审

## 1 结论与受评版本

2026-11-30，评审结论为**需整改后复评**。薪酬页按生效日查看和维护所选决定，已撤下重复的「按日核定记录」表。「生效期间」及工资历史样本通过复查。统一日志仍有两项 P1 和两项 P2，影响职务历史的准确性、原件查阅和组合筛选。[219 采纳方案](../archive/plans/219-personnel-change-log-and-pay-decisions.md) · [原实施验收](219-personnel-change-log-implementation.md) · [期间字段复验](219-pay-effective-period-label.md)

受评对象为 `wt-dev-c` 在提交 `004a0fc3a6e405f22ce0ad16087f5e938c5d53ae` 上暂存的 77 个文件，Git 树为 `41edb05d2a60e059e6e917d15690f160a955f474`。固定构建清单的 2,097 个源文件与该树一致。4380 实际返回的网页入口 SHA-256 为 `66e03aea0c4d79d080cbd9af94a16d9e9227e3669d2cc928c505ffef0fe91f0a`，8380 监听进程的可执行文件 SHA-256 为 `dad3b0e4eb51914f44c164c828440f4cd9253dc7f1224d6c5d3c3e4d7e30c8a6`。

## 2 待整改问题

### 2.1 P1 地点更正和撤去显示错误的办理前后值

在隔离任职上，经办人登记 2027-05-01 地点变更，随后更正同笔，再撤去。每次保存前后均独立查询该任职同一生效日的地点，再按该次准确修订核对「变更日志 → 职务信息」。三次办理各有一组。[219 办理组约定](../archive/plans/219-personnel-change-log-and-pay-decisions.md#job-log-originals) · [职务日志取值](../../internal/contexts/staffing/infra/postgres/assignment_changes.go)

| 办理 | 保存前后查询到的地点 | 该组日志的原值 → 新值 |
| --- | --- | --- |
| 登记地点变更 | A42 → B42 | A42 → B42 |
| 更正地点变更 | B42 → C42 | A42 → C42 |
| 撤去地点变更 | C42 → A42 | A42 → C42 |

`AssignmentChanges` 对三种操作都从当前所读原件的地点安排取两侧。更正丢掉了上次记录的 B42，撤去把恢复方向写反。复验应逐次读回同一生效日的状态，核准三组各自的原值、新值及原修订链接。

### 2.2 P1 保留职务原件读权时，复制的链接跳回职务页

经办人从任职的变更日志复制一笔地点变更的「查看当次资料」。随后保留该人任职及准确原件的读权，撤去日志列举权。重新登录后，准入返回 `sources: []`，对同一办理及修订的原件请求返回 200。用同一构建的浏览器打开复制的链接，却落在「职务信息」页签，地址中的办理和修订被移除，原件请求次数为 0。[219 专项原件验收](../archive/plans/219-personnel-change-log-and-pay-decisions.md#access-and-disclosure-acceptance) · [日志生成的链接](../../apps/web/src/features/personnel/ChangeLog.tsx) · [任职详情路由](../../apps/web/src/features/hire/AssignmentPage.tsx)

任职详情先按整个日志的列举权决定跳转，准确原件的读取因此没有执行。复验时，复制的链接应显示原修订，联合日志继续不可列举，撤去原件本身的阅读权后该链接也应变为不可用。

### 2.3 P2 同部门调动只换职务时，日志遗漏唯一变更

经办人为同一任职在原部门登记调动。对照准确原件，原职务是「资料 J42」，新职务是「资料 R219J」，两侧对该账号均可读。统一日志有一组「调动」，但该组 `diffs` 为空，本样本职务来源的 `readFields` 也为空。经办人无法在日志中看出改了哪项，也无法按职务字段找回这次办理。[职务办理原件合同](../specs/m04/507-job-information-tab.md#personnel-action-register) · [调动差异投影](../../internal/contexts/staffing/infra/postgres/assignment_changes.go)

调动分支只比较两侧部门名称。复验应让同部门换职务产生一条获权的职务差异，核对按该字段筛选能命中一组，并以单侧授权账号复查可见字段。

### 2.4 P2 切换来源会清除仍有效的操作者条件

在 4380 用 `reader` 从「人员 → 人员名录 → 薪酬样本陈禾 → 主岗 → 变更日志」进入。先将「操作者」设为「等于 reader」，再选「来源 → 薪酬」。两种操作顺序的实际结果如下。[219 组合筛选验收](../archive/plans/219-personnel-change-log-and-pay-decisions.md#group-originals-acceptance) · [日志来源选择器](../../apps/web/src/features/personnel/ChangeLog.tsx)

| 操作 | 发出的联合查询 | 办理组数 |
| --- | --- | --- |
| 先应用操作者条件 | 操作者等于 reader | 0 |
| 再选薪酬 | 仅含薪酬来源，页面上的操作者条件同时消失 | 3 |
| 在薪酬来源上重新应用同一操作者条件 | 薪酬、操作者等于 reader | 0 |

来源选择器重建查询时遗漏列筛选。复验应按两种顺序应用条件，均保留来源和操作者，均返回 0 组。仅清除操作者时再显示三组。

## 3 已复核通过的范围

| 范围 | 本轮实际结果 |
| --- | --- |
| 薪酬页与更正 | 经办和只读账号从名录及用户书签进入。主岗十一月为 12,000.00 元/月，「生效期间」为 2026-11-30 至 2026-12-31，制度分两段。一月为 13,000.00 元/月，自 2027-01-01 生效。兼岗自 2027-02-01 起为 180,000.00 元/年。 |
| 读取、原件与返回 | 两个账号在薪酬页选日时，联合日志及逐笔原件请求均为 0。进入日志后均看到三组薪酬办理，可从更正原件查回原核定 12,100.00 元/月。原环境的 12 项按日查值、8 份制度原件及回执、5 份工资原件及回执与既有样本一致。 |
| 桌面和键盘 | 1440×900、100% 下对照同构建职务日期轴。只读账号在原生 200% 下选日、打开原件并返回，640×450 CSS 视口下页面宽度为 640。 |
| 实际 Go、PostgreSQL | 月薪与年薪 HTTP、个人日志分页与授权差异、晋升并调动共同保存均通过。另以独立建档和经办账号验证两字段个人更正一组、职务地点一组、薪酬三组。服务端按同一经办人再筛薪酬得到三组。 |
| 仓库检查 | `make check` 通过，覆盖文档、领域边界、Go 单元测试与静态检查、网页类型检查。受评暂存树通过 `git diff --cached --check`。 |

期间命名按业务决定起止范围 `EffectiveRange` 核对。M10 的 `PayrollPeriod` 词条仍以「工资期间」指工资计算及报告周期。[共享期间命名](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-date-display) · [工资计算周期词条](../architecture/target/17-terminology-glossary.md#term-m10-payrollperiod)

## 4 验证边界与接续

固定环境为 `default`，Web 4380、API 8380、DB 54370。此次业务写入、撤去和权限调整均在一次性 PostgreSQL 18.6 测试库执行。固定环境九张工资及制度业务表的行数、内容摘要与原验收逐表一致。临时测试库已回收。4380 由 `wt-dev-c` 保留供用户验收，在验收结束或下次更新时复查。[固定环境原样本](data/219-personnel-change-log-implementation/4380.json) · [用户薪酬页](http://127.0.0.1:4380/personnel/employees/e8c55ee2-c12b-41c6-9bd6-d06546bb5e4c/assignments/d016b15e-d76b-45fa-aa78-cecceffbd3cb?assignmentDay=2026-11-01&tab=pay)

本轮使用既有实施记录中的旧窗口升级证据，未重跑四条跨版本流程、全仓集成、全量浏览器及远程 CI。四项问题以本报告的角色、输入和实测值交接。整改后按第 2 节逐项复验，并保留第 3 节的薪酬与原件回归结果。[前次升级验收](219-personnel-change-log-implementation.md) · [月薪集成用例](../../internal/bootstrap/compensation_award_integration_test.go) · [年薪集成用例](../../internal/bootstrap/compensation_annual_award_integration_test.go) · [个人日志用例](../../tests/integration/personnel_log_test.go)
