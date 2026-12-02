# CHNHCM-513 生效日期查询与办理目标调查记录

## 1 受测基线与调查范围

2026-12-02 调查 `wt-dev-f` 提交 `f968a5bc45a852699346611cd65b358f543d090b`。受测产品工作区干净。按共享规范追踪查日后更正或删除指向的记录，也核对办理中改日后实际写入的动作。上一批已验收的薪酬计划提供对照。[维护定位与查日边界](../adr/123-current-maintenance-and-dated-query-boundary.md) · [薪酬计划复验](212-compensation-plan-timeline.md) · [发现与修复计划](../archive/plans/513-effective-date-selection-remediation.md)

盘点 OpenAPI 的 412 个路径模板，逐项追踪显式接受 `businessAt` 的 17 个 GET，同时检查表单日期、统计日、工资期、旧书签及其写入路径。覆盖已实现的人员、组织、职务岗位与编制、任职、招聘、薪酬、工资工作台和授权配置。下列四项有复现样本，其余按对象合同、页面与 Go 读取和写入逻辑核对。[API 合同](../../api/openapi.yaml) · [已实现的领域切片](../architecture/contexts.json)

## 2 四项发现与复现证据

| 发现 | 角色、数据与操作 | 实际结果与判定 |
| --- | --- | --- |
| 513-01 职级薪标 | 在 4497 从「设置 → 薪酬配置 → 职级薪酬标准」打开 P408-P5 月标。管理员先选 `2027-07-01`，再查 `2027-06-30`，打开「更正记录」。取消后点「返回当前记录」。查询者重复查日。 | 更正表单带出 `2027-01-01` 和上限 15,000 元。返回仍在一月，原选七月上限为 16,000 元。查询者也换到一月，未出现办理动作。两角色均无薪标业务提交。查询清除了原记录 ID，更正命令使用查日返回的记录 ID。[4497 合成样本](http://127.0.0.1:4497/settings/compensation/grade-rates/2c2a7a9d-0407-4e0f-a21e-4d41e78e8b86) · [查询和返回](../../apps/web/src/features/compensation/RateDetail.tsx) · [更正命令](../../apps/web/src/features/compensation/RateEditor.tsx) |
| 513-01 旧停用薪标 | 在隔离 PostgreSQL 使用已有年标夹具，年额 180,000 元，`2027-02-01` 起有旧式停用记录。补充断言，直接请求同一薪标详情并传 `businessAt=2027-02-12`，同时核对原计划的分段引用。 | 独立薪标接口返回 HTTP 200、`INACTIVE`、旧年额和 `CORRECT` 动作。计划已从停用首日起按无适用薪标处理。独立查询取时间段时使用 `At`，现有 `ApplicableAt` 还会检查该段是否启用。[读取逻辑](../../internal/contexts/compensation/infra/postgres/rate_read.go) · [领域判定](../../internal/contexts/compensation/domain/timeline.go) · [旧式停用样本](../../internal/bootstrap/compensation_plan_integration_test.go) |
| 513-02 部门编制分配 | 在隔离库给同一部门设 `2027-01-01` 总额 10、`2027-05-01` 总额 12。管理员从五月详情用「查看指定日」先查 `2027-04-30`，再查一月首日。 | 两次均正确显示 10。四月末没有总额更正动作，一月首日可直接打开值为 10 的「更正部门总额」表单。Go 比较统计日与总额起日，前端的查日操作与点时间轴都清除原选记录 ID。风险限于命中另一条总额的起日。[部门页](../../apps/web/src/features/staffing/QuotaDepartment.tsx) · [总额动作判定](../../internal/contexts/staffing/application/allocation.go) |
| 513-03 岗位补员 | 在隔离库准备自 `2027-02-01` 起暂停的岗位。管理员在 `2027-01-15` 点击「暂停补员」，填写暂停原因，改查 `2027-02-02` 后点击「保存」。 | 草稿保留原原因，实际请求却携带 `paused=false`。服务端接受写入，回读该日已恢复，补员记录显示「2027-02-02 · 恢复补员」。保存时页面按新日期的状态重新计算了动作。[补员表单](../../apps/web/src/features/staffing/Replenishment.tsx) · [补员决定写入](../../internal/contexts/staffing/infra/postgres/replenishment.go) |
| 513-04 个人基本工资旧书签 | 在隔离库给同一任职先核定 `2026-11-30` 月薪 12,000 元，再核定 `2027-01-01` 月薪 13,000 元。获权经办人用旧书签 `payDay=2027-01-01` 命中第二笔，撤去它，再打开原书签。 | 页面移除日期参数，未提示原笔失效。打开「更正本次核定」显示十一月的 12,000 元。普通工资接口收到显式失效 ID 时会拒绝，旧日期转换未命中时页面转入默认选择。[书签转换](../../apps/web/src/features/compensation/BasePayPanel.tsx) · [Go 核定选择](../../internal/contexts/compensation/infra/postgres/award_timeline.go) |

## 3 对照结果与限制

业务单元、部门等组织主数据，职务、职级、岗位及岗位编制的普通维护均按选中记录定位。任职职务信息和地址类型能识别显式日期已离开时间轴。岗位汇报的结构日期服务于关系查询，工作关系合同的签订日描述合同事实，工资期定位试算期间。此次检查在这些路径未发现相同的双重维护入口。[按日对象接入矩阵](../specs/m02/121-dated-object-admission-matrix.md) · [岗位关系](../specs/m03/312-position-contract.md) · [任职详情](../../apps/web/src/features/hire/AssignmentPage.tsx) · [地址类型](../../apps/web/src/features/personnel/AddressTypes.tsx)

四项现有实库测试通过，分别覆盖普通维护的未来记录选择、地址类型删除所选停用条、岗位核编和部门分配。其中部门用例包含仅有岗位变化的日期。隔离浏览器的三项断言分别复现工资书签、补员和部门总额的问题。旧停用年标经专项实库断言复现。4497 首次探针因日期输入的必填标记未命中控件，调整定位后用两种角色重跑。未统计真实业务误办笔数，其余对象未逐一实测浏览器。[普通维护用例](../../internal/bootstrap/current_maintenance_integration_test.go) · [地址类型用例](../../internal/bootstrap/person_address_type_upgrade_integration_test.go) · [岗位编制用例](../../internal/bootstrap/staffing315_quota_integration_test.go) · [部门分配用例](../../internal/bootstrap/staffing315_allocation_integration_test.go)

以下命令可在当前基线上重跑四项实库对照。第 2 节的三个浏览器复现和独立薪标停用日断言使用了临时专项用例。

```bash
go test -tags=integration -count=1 ./internal/bootstrap \
  -run '^(TestCurrentMaintenanceFutureRecordsAndMidnightSelection|TestAddressType408DeleteSelectedStop|TestStaffing315Quota|TestStaffing315DepartmentAllocation)$'
```

## 4 环境与证据保存

固定环境 `details-407-e`（Web 4497、API 8497、DB 54497）只读走查薪标，保留原库。工资撤去、补员写入和编制样本使用临时 profile `date-axis-review-gjrztasb`。浏览器结束后已回收该环境及卷，Go 测试用库亦已回收。4386 与 4497 继续由各自责任工作树保留供用户验收。[固定样本及责任](212-compensation-plan-timeline.md)

第 2 节保留复现所需的角色、输入、可见原值和实际写入。非敏感本机原始输出存于 `.local/date-axis-review-gJRztasB/` 的 `run.log`、`legacy.log`、`controls.log` 及 `.local/date-axis-audit-quota.log`。调查结论归本报告，实施后的实际结果按相同发现编号另作复验登记。[文档登记](../governance/registry.json) · [修复验收用例](../archive/plans/513-effective-date-selection-remediation.md#3-验收用例与关闭条件)
