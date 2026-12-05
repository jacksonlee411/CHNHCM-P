# CHNHCM-410 岗位管理汇报字段整改实测

## 1 方案与办理合同

E 的 00098 依赖已经交付的 00028，覆盖 `staffing.position_hierarchy_version.operator`、`staffing.position_hierarchy_outbox.event`、`staffing.position_hierarchy_terminal.result`。方案基线为 `f3f355f7af0045f8077f0aecdd4e823f8daed7e2`。经办人从岗位详情发布管理上级，查询者按日期和指定版本看当时的节点。两版在同一天可指向不同的上级。成环冲突不得部分更新。旧办理人证据和真实错误回执应随原标识读回，访问旧关系仍须当前读权。[312 岗位合同](../specs/m03/312-position-contract.md) · [逐列方案](../archive/plans/410-staffing-column-remediation.md)

第一轮核对岗位发布、汇报结构、旧岗位采用和原提交恢复。较早的管理汇报发布只留空对象或报告用途。原经办人的姓名、登录名存在缺省、显式空值及空串三种状态。版本分别保存身份属性及姓名、登录名的出现标记，事件以原层级和来源关联不可变版本，终态按实例、主体和提交号保留动作、来源和实际失败字段。标准新事件的版本号来自唯一的原发布。

## 2 迁移、所有读写与复审

第二轮审查受评实现 `67730346cccbadb73d38bd94e05dd1a1033e9ce0`。查过发布事务、终态读取和落库、Go 的成环与日期判定、节点所采用的岗位原来源、变更前的管理汇报与职能协作迁移、实物准入，以及三份 sqlc 模型。原通用 Store 在层级对象上仍会读取旧 result，现将该对象交给具名回执读写。原始实现对含多个未映射键的旧对象只给出整个文档的失败计数，复审改为按完整字段及原行身份计数。早期账本用例仍构造原来的报告用途和空办理证据，升级后的断言由实际列重现原件。[层级写入](../../internal/contexts/staffing/infra/postgres/hierarchy.go) · [按号查回](../../internal/contexts/staffing/infra/postgres/hierarchy_receipt.go) · [前向迁移](../../db/migrations/00098_position_hierarchy_columns.sql)

## 3 实库及业务验证

在 E 独立 PostgreSQL 18.6 上，原构建通过经办人 API 将岗位从原上级改到另一岗位，又分别提交同一关系、相交期间成环、未收到提交的查明请求。原账本为 00001–00088 加 00093。保存原角色在同一业务日期的两版结构和全部原回执。

从迁移前导出的 2 份办理人、2 份事件和 5 份终态逐行展开旧键。分布表记录类型、命中行、缺省可由总行数与命中行相减。显式空值、空集合和空串另行计数。形态表不含业务值。[00098 开工旧值形态](data/410-position-hierarchy/shape-before-00098.tsv)

| 入口 | 实际验证及结果 |
| --- | --- |
| 正式 upgrader | 新装库及同库重跑通过。另从 00093 历史库把两条事件加入未映射空数组，升级返回非零并报告 `staffing.position_hierarchy_outbox.event.unmapped410=2`。查得 00098 账本 0、新事件列 0、含故障键的旧事件仍有 2 条。只修复这两条合成值后，同库连续升级两次通过。 |
| 独立逐行还原 | 以原实例、层级、来源、岗位、期间和提交身份排序，对比 1 个根、2 份版本、2 份事件、5 份终态、9 个版本岗位节点、3 条按日边，全部值相同。[原表逐行摘要](data/410-position-hierarchy/row-comparison.tsv) 004 实库清单从 130 到 127，三个完整列名正好为本批三列。[00098 目录清单](data/410-position-hierarchy/after-00098.tsv) |
| 真实 HTTP | 经办人和只读者按原两份 sourceVersion 查询同一天，得到各自原来的上级。按四个原提交号分别读回接受、无变化、成环拒绝及未执行。原内容重送与原办理相符，异内容返回 409 和 `M03_SUBMISSION_MISMATCH`。 |
| 定向集成 | `go test -tags=integration ./internal/bootstrap -run '^(TestStaffing312Hierarchy\|TestStaffing312HierarchyMigration\|TestReportingOnlyMigration\|TestPersonnelMainlinePrefixes\|TestStaffing312HierarchyColumnUpgrade)$' -v -count=1` 命中五个根用例，含报告、职能及混合前身、冻结原版、撤去历史权限、拒绝成环、停止岗位与发布的两种顺序、姓名三态和回滚重跑。实跑 143.851 秒，通过。存储准入另命中 hierarchy_legacy_receipt 和 hierarchy_missing_actor_presence，API、就绪、离线及迁移准入均拒绝错误布局，修复后通过。[升级反例](../../internal/bootstrap/hierarchy_columns_integration_test.go) · [汇报办理](../../internal/bootstrap/staffing312_hierarchy_integration_test.go) |

## 4 E 固定原址

从 details-407-e 保存 00093 原构建和全库备份。仓外私有目录为 `~/.local/state/chnhcm-410-hierarchy-e-JLadIhMr`，库备份的 SHA-256 为 `2113a2f84691ee1c6ea53e7e86e0b40a336e500ce8f63f4d3a560e1792d770f2`。原件在独立库还原成功，正式升级两次后，1 个根、1 份版本、1 份事件、1 份回执、3 个节点和 1 条关系按原键比较一致。原结构书签由 admin 和 reader 从 Chromium 1440×900 打开，三岗位中一岗有管理上级，admin 取回原提交 `5911cbc9-c0ce-5a25-bbd6-92c1059e45ca`。浏览器首轮定位“历史版本”未命中，按页面实际按钮“返回当前结构”复验，并核对有版本号的结构请求及角色响应。[固定原书签](http://127.0.0.1:4497/settings/staffing/position-hierarchies?businessAt=2027-04-18&sourceVersion=96ebab1a-36f9-464c-928e-37302391e189)


首批合入后，固定分支产品 `8b41f160048f1f535d7aa48f27d15d2d32d621af` 已在原址复验。更新前新做全库备份并在独立库还原成功，升级两次后，再更新原地址。admin 和 reader 从同一旧书签读回 3 个节点和 1 条管理上级关系，admin 取回原接受回执。原库 1 个根、1 份版本、1 份事件、1 份终态、3 个节点及 1 条关系逐值相同。两种角色还各自查回 8 份旧占编规则。Web 4497、API 8497、DB 54497 的 profile 为 details-407-e，保留运行至用户下次验收或更新。[此次完整备份与原址结果](410-job-position-columns.md#4-e-固定原址)

## 5 最新主线和直接消费者

在主线 `13d652313d32636c2877066675d13bb580900749` 复核了源版本封口、冻结岗位节点、原回执和现权读取。独立的 00098、00105 在同一 PR 验收，分别保留逐列迁移及对账。F 的工时发布、拟合流的任职来源及 D 的编制额度都对照实际候选实测。更正后旧节点仍按其自己的岗位来源和版本读回。该分支与职务岗位共用的存储分派、额度并发首败及修复、生成物、真实旧发行和浏览器实跑载于[共同候选第四轮复审](410-job-position-columns.md#5-最新主线上的共同候选)。
