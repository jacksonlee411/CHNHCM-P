# 项目文档分类检索

本页由[唯一登记表](../registry.json)生成。编号文档按采纳与执行两个维度归类，同一项可以出现在两处。核对执行关闭原因、审阅角色或历史基线时，可按编号读取登记和报告。

[现行标准](#catalog-standards) · [在办计划](#catalog-in-progress) · [待启动计划](#catalog-not-started) · [待审文稿](#catalog-review) · [已关闭计划](#catalog-closed) · [已替代、废止或取消的其他文档](#catalog-history) · [已预留的编号](#catalog-reserved) · [验收记录](#catalog-evidence)

<a id="catalog-standards"></a>

## 现行标准

[按现行规范查标题与条款](standards/README.md)

<a id="catalog-in-progress"></a>

## 在办计划

| 编号与正文 | 文档状态 | 执行状态 | 保存位置 |
| --- | --- | --- | --- |
| [125 R6容量整改方案与实施计划](../../plans/125-r6-capacity-remediation.md) | active | in_progress | 原位 |
| [143 部门全选、业务单元导出与冷态保存实施方案](../../plans/143-department-selection-bu-export-and-cold-save.md) | active | in_progress | 原位 |
| [223 薪酬架构三阶段实施路线图](../../plans/223-compensation-payroll-roadmap.md) | active | in_progress | 原位 |
| [319 跨业务管理单元的 HR 服务移交、定薪与统计实施计划](../../plans/319-hr-service-transfer-and-pay.md) | active | in_progress | 原位 |
| [321 中国大陆薪酬 PeopleSoft 对标实施路线图](../../plans/321-mainland-payroll-peoplesoft-roadmap.md) | active | in_progress | 原位 |
| [327 D 统一实施与工资整组核算六阶段计划](../../plans/327-unified-delivery.md) | active | in_progress | 原位 |
| [328 工资第四批整组核算实施计划](../../plans/328-payroll-batch4.md) | active | in_progress | 原位 |

<a id="catalog-not-started"></a>

## 待启动计划

当前登记为零。

<a id="catalog-review"></a>

## 待审文稿

条款名称前标出送审稿中的原位置，链接直达承接该项规则的现行合同。空栏表示尚未登记单独采纳的条款。

| 编号与正文 | 文档状态 | 执行状态 | 保存位置 | 已单独采用的现行条款 |
| --- | --- | --- | --- | --- |
| [027 X03 本地账号与首批业务授权实施计划](../../archive/plans/027-x03-local-access-rollout.md) | in_review | completed | 物理归档 | [§3 主体与角色版本在业务事务内的加锁顺序 → 013 §6.1.2](../../specs/m02/013-m02-technical-design.md#612-守卫粒度与事务顺序) |
| [028 X03 客户管理员首批账号与授权合同](../../specs/x03/028-local-account-and-authorization.md) | in_review | — | 原位 | — |
| [031 薪酬经办职责与管理范围实施方案](../../archive/plans/031-assignment-base-pay-write-access.md) | in_review | completed | 物理归档 | — |
| [033 X03 权限管理静态原型图设计计划](../../archive/plans/033-access-management-prototype-design.md) | in_review | completed | 物理归档 | — |
| [034 业务角色与数据范围的组合授权](../../adr/034-business-role-and-data-scope.md) | in_review | — | 原位 | — |
| [035 HCM 受保护数据对象与访问范围合同](../../architecture/035-hcm-protected-data-and-access-scope.md) | in_review | — | 原位 | — |
| [132 交互查询与必要校验边界纠正决定](../../adr/132-query-and-validation-boundary.md) | in_review | — | 原位 | [§7.2 部门选择与固定身份草稿 → 120 §4.6](../../specs/m02/120-dated-maintenance-technical-contract.md#46-r133-m1部门选择游标与锚点协议) · [§7.3 单请求游标与读取一致性 → 120 §11](../../specs/m02/120-dated-maintenance-technical-contract.md#11-r133主线读取协议的实施输入) · [§10 BU 完整预览的削减期间检查 → 120 §12](../../specs/m02/120-dated-maintenance-technical-contract.md#12-r129共用边界与日志按页装配) · [§15 单对象 20 条验收场景与模型 5 → 017 §19](../../guides/017-local-bu-development.md#19-保留模型5及20条正式场景) · [§16 部门大范围写入的阶段目标 → 120](../../specs/m02/120-dated-maintenance-technical-contract.md#department-broad-write-stage-target) |
| [135 真实对象头产品接入与验收计划](../../archive/plans/135-real-head-product-integration.md) | in_review | completed | 物理归档 | [§8 单对象 20 条验收场景与模型 5 → 017 §19](../../guides/017-local-bu-development.md#19-保留模型5及20条正式场景) |
| [144 业务管理单元与HR管理范围业务规则](../../specs/m02/144-business-unit-and-hr-management-area.md) | in_review | — | 原位 | [§1 业务管理单元、HR管理范围和HR管理子范围的产品名称 → 015](../015-terminology-naming.md#m02-management-scope-names) · [M02-BR-144 范围身份、子范围固定上层、全期间可用与引用守卫 → 038](../../specs/m02/038-hr-management-area-catalog.md#catalog-identity) · [M02-BR-145 工作关系基础归属、具体任期限期例外、首次登记与移交 → 506](../../specs/m04/506-job-information-records.md#hr-service-responsibility) · [#hr-relationship-contract-access 从本人和工作关系定位首份或既有合同 → 512](../../specs/m04/512-employment-contracts.md#hr-service-contract) · [M02-BR-146 人事日常办理与按日交接的 M04 源事实 → 506](../../specs/m04/506-job-information-records.md#hr-service-responsibility) · [M02-BR-146 任职按报告日服务归属、办理日权限和去重人数统计 → 039](../../specs/x06/039-hr-service-attribution-report.md#report-population) · [M02-AC-144 同部门单人移交、限期例外恢复、同版冲突、历史披露与存量未登记 → 506](../../specs/m04/506-job-information-records.md#hr-service-responsibility) · [M02-AC-144 删除误停、保留原修订及保护未来指派 → 038](../../specs/m02/038-hr-management-area-catalog.md#catalog-maintenance) · [M02-AC-144 主兼岗、移交前历史、汇总和下载撤权 → 039](../../specs/x06/039-hr-service-attribution-report.md#report-access) |
| [329 整组工资核算业务规则](../../specs/m10/329-group-payroll-rules.md) | draft | — | 原位 | — |
| [330 整组工资核算实施技术规格](../../specs/m10/330-group-payroll-contract.md) | draft | — | 原位 | — |

<a id="catalog-closed"></a>

## 已关闭计划

| 编号与正文 | 文档状态 | 执行状态 | 保存位置 |
| --- | --- | --- | --- |
| [001 本地建仓交付记录](../../archive/plans/001-repository-bootstrap.md) | active | completed | 物理归档 |
| [008 下一步：M02 四份详细文档](../../archive/plans/008-next-steps.md) | active | completed | 物理归档 |
| [010 本版实施范围与计划](../../archive/plans/010-m02-scope-and-plan.md) | active | completed | 物理归档 |
| [019 CubeBox共享体验迁移与页面对比计划](../../archive/plans/019-cubebox-experience-migration.md) | active | completed | 物理归档 |
| [027 X03 本地账号与首批业务授权实施计划](../../archive/plans/027-x03-local-access-rollout.md) | in_review | completed | 物理归档 |
| [029 X03 授权页面优化方案](../../archive/plans/029-grant-management-experience.md) | active | completed | 物理归档 |
| [030 指定任期的个人基本工资查询授权实施方案](../../archive/plans/030-assignment-base-pay-access.md) | active | completed | 物理归档 |
| [031 薪酬经办职责与管理范围实施方案](../../archive/plans/031-assignment-base-pay-write-access.md) | in_review | completed | 物理归档 |
| [033 X03 权限管理静态原型图设计计划](../../archive/plans/033-access-management-prototype-design.md) | in_review | completed | 物理归档 |
| [036 工资核算员按主体、核算配置与工资组授权实施方案](../../archive/plans/036-payroll-group-authorization.md) | active | completed | 物理归档 |
| [037 授权与工资结算存量字段整改](../../archive/plans/037-access-payroll-column-remediation.md) | active | completed | 物理归档 |
| [100 页面体验优化实施计划](../../archive/plans/100-ui-experience-improvement.md) | active | completed | 物理归档 |
| [102 M02维护日志与专用表单体验修订](../../archive/plans/102-bu-maintenance-usability.md) | active | completed | 物理归档 |
| [104 统一更正记录入口实施](../../archive/plans/104-unified-record-correction.md) | active | completed | 物理归档 |
| [105 位置新增插入实施与更正覆盖补全](../../archive/plans/105-positioned-addition-and-coverage.md) | active | completed | 物理归档 |
| [108 M02维护改造多轮一致性复核](../../archive/plans/108-maintenance-consistency-review.md) | active | completed | 物理归档 |
| [109 启停期间专用维护与通用联合退出](../../archive/plans/109-lifecycle-pair-maintenance.md) | active | completed | 物理归档 |
| [111 BU列表体验改造实施计划](../../archive/plans/111-bu-list-experience-upgrade.md) | active | completed | 物理归档 |
| [115 BU全查询结果选择与导出实施计划](../../archive/plans/115-bu-query-selection-and-export.md) | active | completed | 物理归档 |
| [116 M02共用按日维护实现路线图](../../archive/plans/116-m02-shared-dated-maintenance-roadmap.md) | active | completed | 物理归档 |
| [122 BU资料操作摘要与变更日志表格化实施计划](../../archive/plans/122-bu-operation-summary-and-change-log.md) | active | completed | 物理归档 |
| [126 完整历史紧凑存储研究与实施](../../archive/plans/126-compact-history-storage-research.md) | active | completed | 物理归档 |
| [127 万科全量组织及历史验证](../../archive/plans/127-vanke-full-history-verification.md) | active | completed | 物理归档 |
| [129 业务单元去过度设计与部门合理实现对齐计划](../../archive/plans/129-bu-simplification-and-department-alignment.md) | active | completed | 物理归档 |
| [130 部门存储去重与索引收敛优化方案](../../archive/plans/130-department-storage-optimization.md) | active | completed | 物理归档 |
| [131 部门列表与父候选查询减负计划](../../archive/plans/131-department-query-reduction.md) | active | completed | 物理归档 |
| [133 过度防御与高成本处理整改路线图](../../archive/plans/133-overdefensive-processing-remediation.md) | active | completed | 物理归档 |
| [135 真实对象头产品接入与验收计划](../../archive/plans/135-real-head-product-integration.md) | in_review | completed | 物理归档 |
| [136 GitHub Actions节流实施计划](../../archive/plans/136-actions-cost-reduction.md) | active | completed | 物理归档 |
| [138 行政区划目录交互实施方案](../../archive/plans/138-geo-area-interactions.md) | active | completed | 物理归档 |
| [139 岗位列表、岗位关系与结构视图实施方案](../../archive/plans/139-position-workspace.md) | active | completed | 物理归档 |
| [140 模块边界、日期显示与实施登记收敛路线图](../../archive/plans/140-module-cohesion-roadmap.md) | active | completed | 物理归档 |
| [141 本地预检结果与生成物核对优化计划](../../archive/plans/141-local-preflight.md) | active | completed | 物理归档 |
| [142 桌面短屏与原生 400% 开发内容清理计划](../../archive/plans/142-retired-desktop-conditions.md) | active | completed | 物理归档 |
| [145 法律实体用途、职务系列与职类字段整改](../../archive/plans/145-purpose-and-job-classification-columns.md) | active | completed | 物理归档 |
| [200 国家地区行政区划与地点实施路线图](../../archive/plans/200-geography-and-location-roadmap.md) | active | completed | 物理归档 |
| [203 G3必要行政区划接入实施方案](../../archive/plans/203-g3-geo-area-admission.md) | active | completed | 物理归档 |
| [204 G4地点纵向交付实施方案](../../archive/plans/204-g4-location-implementation.md) | active | completed | 物理归档 |
| [205 G5地理联合验收与固定运行交付](../../archive/plans/205-g5-geography-acceptance-and-runtime.md) | active | completed | 物理归档 |
| [206 法律实体分阶段实施计划](../../archive/plans/206-legal-entity-implementation.md) | active | completed | 物理归档 |
| [210 薪酬体系配置实施路线图](../../archive/plans/210-compensation-configuration-roadmap.md) | active | completed | 物理归档 |
| [214 员工首次定薪与按日调薪实施计划](../../archive/plans/214-assignment-base-pay-rollout.md) | active | completed | 物理归档 |
| [217 员工基本年薪核定实施计划](../../archive/plans/217-assignment-pay-next-stage.md) | active | completed | 物理归档 |
| [218 任职工资核定生效日期与适用制度分段实施计划](../../archive/plans/218-assignment-pay-policy-periods.md) | active | completed | 物理归档 |
| [219 人员详情薪酬核定与统一变更日志实施方案](../../archive/plans/219-personnel-change-log-and-pay-decisions.md) | active | completed | 物理归档 |
| [225 双任职双日历试算与个人待遇实施方案](../../archive/plans/225-two-calendar-trial-and-allowances.md) | active | completed | 物理归档 |
| [226 出勤餐补、工资封存与更正履行实施计划](../../archive/plans/226-payroll-settlement.md) | active | completed | 物理归档 |
| [227 薪酬与适用配置二十五列关系化实施计划](../../archive/plans/227-compensation-relations.md) | active | completed | 物理归档 |
| [300 部门列表左侧部门树实施计划](../../archive/plans/300-department-tree-implementation.md) | active | completed | 物理归档 |
| [301 用户提示与异常恢复整改方案](../../archive/plans/301-user-feedback-and-recovery.md) | superseded | completed | 物理归档 |
| [302 详情对象导航位置与响应整改](../../archive/plans/302-detail-navigation.md) | active | completed | 物理归档 |
| [303 部门一级菜单调整](../../archive/plans/303-department-primary-navigation.md) | active | completed | 物理归档 |
| [304 企业完整按日维护](../../archive/plans/304-enterprise-maintenance.md) | active | completed | 物理归档 |
| [306 部门路径精简与案例集团根部门补全](../../archive/plans/306-department-path-simplification.md) | active | completed | 物理归档 |
| [307 M03职务基础实施方案](../../archive/plans/307-m03-job-foundation.md) | active | completed | 物理归档 |
| [309 M03职级与职级阶梯实施方案](../../archive/plans/309-m03-grade-ladder.md) | active | completed | 物理归档 |
| [311 M03岗位定义与岗位层级实施方案](../../archive/plans/311-m03-positions.md) | active | completed | 物理归档 |
| [314 M03 职类实施批次路线图](../../archive/plans/314-m03-job-function-roadmap.md) | active | completed | 物理归档 |
| [315 部门与岗位编制后台实施计划](../../archive/plans/315-staffing-quota-administration.md) | active | completed | 物理归档 |
| [317 个人资料地址类型配置实施方案](../../archive/plans/317-person-address-types.md) | active | completed | 物理归档 |
| [318 职级、职级阶梯及编制额度逐列整改](../../archive/plans/318-staffing-column-remediation.md) | active | completed | 物理归档 |
| [326 权限平台建设与业务接入](../../plans/326-access-platform.md) | active | completed | 暂缓归档 |
| [400 M04 T02 入职规则与准备实施方案](../../archive/plans/400-hire-readiness.md) | active | completed | 物理归档 |
| [404 T03 按岗位免占编首次入职实施方案](../../archive/plans/404-position-exempt-first-hire.md) | active | completed | 物理归档 |
| [405 人员名录交互、部门层级与验收样本整改](../../archive/plans/405-personnel-directory.md) | active | completed | 物理归档 |
| [406 全量详情对象实现情况调查计划](../../archive/plans/406-detail-object-survey.md) | active | completed | 物理归档 |
| [407 三套详情维护模板实施方案](../../archive/plans/407-detail-maintenance-templates.md) | active | completed | 物理归档 |
| [408 后台维护删除记录与目录单区间整改计划](../../archive/plans/408-catalog-maintenance.md) | active | completed | 物理归档 |
| [409 业务对象目录与持续登记实施计划](../../archive/plans/409-business-object-catalog.md) | active | completed | 物理归档 |
| [410 职务、岗位、管理汇报与占编规则字段整改](../../archive/plans/410-staffing-column-remediation.md) | active | completed | 物理归档 |
| [500 人员模块实施路线图](../../archive/plans/500-personnel-roadmap.md) | active | completed | 物理归档 |
| [504 M01 个人资料扩展实施方案](../../archive/plans/504-personal-profile-extension.md) | active | completed | 物理归档 |
| [508 人员职务信息评审问题修复实施方案](../../archive/plans/508-job-information-remediation.md) | active | completed | 物理归档 |
| [509 在职变动、结束与再聘复评问题修复方案](../../archive/plans/509-t04-remediation.md) | active | completed | 物理归档 |
| [510 人员页面二十项问题整改与验收](../../archive/plans/510-personnel-page-remediation.md) | active | completed | 物理归档 |
| [511 项目规范体系建设与文档治理方案](../../archive/plans/511-project-standards.md) | active | completed | 物理归档 |
| [513 生效日期查询与办理目标修复计划](../../archive/plans/513-effective-date-selection-remediation.md) | active | completed | 物理归档 |
| [515 四项优先跨对象交互问题实施方案](../../archive/plans/515-priority-cross-object-interactions.md) | active | completed | 物理归档 |
| [516 八项跨对象维护交互实施方案](../../archive/plans/516-cross-object-maintenance.md) | active | completed | 物理归档 |
| [517 存量 JSONB 字段逐列整改清单](../../archive/plans/517-jsonb-column-remediation.md) | active | completed | 物理归档 |
| [518 人员、任职、录用及出勤的原件字段整改](../../archive/plans/518-personnel-employment-publications.md) | active | completed | 物理归档 |

<a id="catalog-history"></a>

## 已替代、废止或取消的其他文档

| 编号与正文 | 文档状态 | 执行状态 | 保存位置 |
| --- | --- | --- | --- |
| [016 M02 生效记录与修订历史决策](../../archive/adr/016-m02-effective-record-history.md) | superseded | — | 物理归档 |
| [112 DataGrid Pro未转译源码接入](../../archive/adr/112-datagrid-pro-source-integration.md) | superseded | — | 物理归档 |
| [224 薪酬与工资全流程页面原型图册](../../archive/specs/m09/224-compensation-payroll-prototypes.md) | retired | — | 物理归档 |

<a id="catalog-reserved"></a>

## 已预留的编号

当前登记为零。

<a id="catalog-evidence"></a>

## 验收记录

按用途进入，或在页内查关联编号、对象及结论。每行只说明该批受测范围。定稿表示记录已写定，首败、复验及未测项可在原记录中查回。

证据位置标明本仓能读到什么。仅有摘要时，公开结论取自登记，逐项核对原报告和附件需要原仓权限。标有公开 CI 的记录可从报告打开运行结果。

[业务验收（148）](#evidence-acceptance) · [问题复验（103）](#evidence-retest) · [方案评审（163）](#evidence-review) · [实施评审与问题排查（16）](#evidence-assessment) · [技术验证（54）](#evidence-technical) · [环境与交付交接（27）](#evidence-handoff) · [治理检查（36）](#evidence-governance)

<a id="evidence-acceptance"></a>

### 业务验收

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 326、040、045、032 | [CHNHCM-326 工资、个税和参缴的业务对象目录](../../verification/326-payroll-catalog.md) | 2026-12-22 定稿 | 桌面走查通过。目录维护者只取得获权入口。 | 本仓报告 |
| 326、028、032、034、035 | [CHNHCM-326 权限平台与授权规则验证](../../verification/326-access-platform.md) | 2026-12-22 草稿 | 第一项方案三轮、实施后五轮独评通过。接续方案三轮、实施后六轮独评通过。032 整份采纳，本次核对四个业务入口和授予说明。第 10.1 节方案三轮通过，实测分档见第 12 节。 | 本仓报告 |
| 321、320、413、414、003 | [CHNHCM-321 第三批任职与参缴实施复验](../../verification/321-regular-contribution-implementation.md) | 2026-12-16 定稿 | 实施四轮十三重九普均独立核销，末两轮无重大。范围 2 提供方通过，联合版本按实际覆盖另列。 [后续记录](../../verification/321-regular-contribution-retest.md) | 本仓报告 |
| 044、045、321、322、323、043 | [主体资格覆盖、日历排除与首次工资菜单实测](../../verification/045-first-payroll-menus.md) | 2026-12-15 定稿 | 六份原试算查回一致。原库双档核回执、保存中撤读、历史范围、职级读五写四、日历重读和办理焦点。 | 本仓报告 |
| 044、045、321、322、323、310、308 | [空库首薪准备的主数据实测](../../verification/044-first-payroll-master-data.md) | 2026-12-15 定稿 | 无说明写权的职级首建、原版重送、受限反例和原址重启复验通过。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 读取中断后返回原行、规则重选与目录旧称](../../verification/042-043-input-workbench-seven-live.md) | 2026-12-14 定稿 | 修前企业 5 项过，8 项业务失败。修后首次 30/33，保留第 11、20、21 项首败。再次修订后同清单 33/33。首次远端浏览器 23 项失败。开发服务修后分段复核，补验 20/20 及 19/19。工时实撤固定版 11/11。福利合用版 7461cb7b 和 a2cb8a8d 分别首跑 7/7。固定构建分段去重后业务 65/67。另段原条件诊断含前置 9/9。三组双档补证另计 11/11。双页首窗 15/19。同一产品补两组双档及前置 9/9，首窗四项首败保留。 | 本仓报告 |
| 229、230、321、322、323 | [CHNHCM-229／230 工资规则、一次计薪输入与原件联验](../../verification/229-230-payroll-input-batch2.md) | 2026-12-13 草稿 | C 首段实施后第 22 轮整版重大 0、普通 0，第 21 轮普通 1 已核回，连续两轮无重大，达到 003 实施后独评条件。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 假勤撤回、原工资追溯及一次输入联验](../../verification/042-043-input-workbench-worktime.md) | 2026-12-13 定稿 | 前置 5 项及业务 22 项首跑全部通过。撤回后禁算，重确认不改变原采用和原工资。实撤出勤读后仅见通用提示。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 原件并读、拟填字段撤读、规则复权与工资历史返回](../../verification/042-043-input-workbench-six-live.md) | 2026-12-13 定稿 | 修前 5 项前置，9 项业务均在各自首败处停止。修后首段 25 项业务逐项完成，外层退出 124，尾段前置及业务共 15/15。按用例和倍率去重，修后 17 组 34 项均有完成实证。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 组合框停办、改组与原件现权复验](../../verification/042-043-input-workbench-scope-live.md) | 2026-12-13 定稿 | 修前复现三项。修后依次 17/19、19/21、5/7。核原页焦点及逐笔核新发请求两窗各过 7/7。保留三次来源双档失败和原版一次准备退出。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 期中换付款主体、覆盖期间和分币原行首验](../../verification/042-043-input-workbench-payer-initial.md) | 2026-12-13 定稿 | 13/15 通过。两档缩段均停在初开未填截止处，未执行送交。普通项目和两项取整分位双档未跑。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 单笔原键查回与缺标准补办复验](../../verification/042-043-input-workbench-lookup-live.md) | 2026-12-13 定稿 | 企业前置 5 和业务 4 首跑 9/9 通过。更正至 168 元仍可用本人首次键查回 142 元。补齐后只增一份工资与一笔缺勤采用。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 逐岗现权、换付款主体和工资分币复验](../../verification/042-043-input-workbench-history-live.md) | 2026-12-13 定稿 | 前三组共 15 项通过。末组 4 项因限时中断，未取得该组通过汇总。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 次月撤发、工资分币和同额附加复验](../../verification/042-043-input-workbench-allowance-live.md) | 2026-12-13 定稿 | 同版 13/13。含企业前置 5 和业务 8。旧津贴依据按权收回，分位差 0.01，双表单同额附加合计 240。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 固定附加和缺勤扣减复验](../../verification/042-043-input-workbench-absence-live.md) | 2026-12-13 定稿 | 同版 9/9。含企业前置 5 和业务 4。固定附加 30 元仍可合计，拒算不增缺勤采用，补标后毛薪 7,733.33 元。 | 本仓报告 |
| 321、506、403、221、003 | [CHNHCM-321 第 1 批 M04 任期来源实测](../../verification/321-m04-assignment-source.md) | 2026-12-11 定稿 | 现行 M04 通过任期、原件及现权实测，同一主岗原试算复读不变。实施后三轮无重大、四项普通均独立闭环，无产品改动。 | 本仓报告，部分原件需权限 |
| 228、215、216、221、225、321 | [CHNHCM-228 核定、逐人项目资格与日历试算实测](../../verification/228-payroll-element-eligibility.md) | 2026-12-11 定稿 | 方案三轮。实施修订后连续两轮无重大、发现全部销项。双岗折算、逐人资格、跨用途映射、原组授权、正常菜单及 4380 原试算均有原号与实测证据。 | 本仓报告，部分原件需权限 |
| 319、144、506、512 | [CHNHCM-319 工作关系、具体任期与原合同实测](../../verification/319-staffing-service.md) | 2026-12-09 草稿 | M04 定向及 F 实际授撤权联验通过。A 的真实目录双向并发、跨域同号和实施后独评待办。 | 本仓报告 |
| 319、216、211、028 | [CHNHCM-319 M09 指定制度原件查阅验证](../../verification/319-m09-pay-source-reads.md) | 2026-12-09 草稿 | 具名来源、旧停用修订及办理回执实库通过，两视口正常菜单通过。4519 的四月原行沿 #126 接续。 | 本仓报告 |
| 319、028、035、144 | [CHNHCM-319 按 HR 服务范围授予与收回职责](../../verification/319-hr-service-access.md) | 2026-12-09 草稿 | 三种范围和委派上限按预期匹配，撤回在先时拒绝保存，222 份存量授予升级后保留。跨域原件及固定 4386 待联验。 | 本仓报告 |
| 223、221、028 | [CHNHCM-223 按工资组封存与独立发布工资单](../../verification/223-payroll-group-settlement-wages.md) | 2026-12-09 定稿 | F、C 和 D 按同一笔工资的五个原号核实按组封存、独立发布和重送计数。三轮独评逐项销项，最近两轮无重大。最终工资版本十项实库及两档菜单连同前置九项首跑全部通过。4380、4420 原书签均查回原封存和工资单数。 | 本仓报告 |
| 223、028、032、034、036、221 | [CHNHCM-223 具名工资组封存与工资单发布职责的授权验证](../../verification/223-payroll-group-settlement-access.md) | 2026-12-09 定稿 | X03 实际发放、原件动作判定、旧库升级和两档正常菜单均已验证。三轮问题已销项，A 单独合入期间的工资写入边界已实测。 | 本仓报告 |
| 039、319、144、514 | [CHNHCM-039 HR 服务归属报告验证](../../verification/039-hr-service-report.md) | 2026-12-09 定稿 | Vivobook 两档正常菜单及实库通过，包括中断查回、未提交封存、原文件复核和非空升级。4519 两名具名账号在两档缩放下读回三日报告计数及五月快照。 | 本仓报告 |
| 038、319、144 | [038 HR管理范围与子范围目录原件](../../verification/038-hr-management-catalog.md) | 2026-12-09 定稿 | 总部、华东和上海三项已从正常菜单创建；父项、来源、记录、修订及可用期间已按原版读回。 | 本仓报告 |
| 514、316、222、226 | [CHNHCM-514 年度奖金拨付与会计期间产品验收](../../verification/514-funding-period-catalog.md) | 2026-12-08 定稿 | 方案首轮两项发现均已复核销项。两类登记、现权、业务样本及 4386 原址通过验收。E 在固定候选完成三轮实施后独评，各轮重大 0、普通 0，未结 0。 | 本仓报告 |
| 223、401、403 | [CHNHCM-223 接受报价与入职原件提供方验收](../../verification/223-accepted-offer-quote.md) | 2026-12-08 定稿 | A 在 ba887e19 完成提供方实施后三轮独评，最后连续两轮无重大，全部发现已销项，D 已核收。主兼岗两种视口和旧账本 96 个子例通过。C 续在包含该提供方的主线上正式联验。 | 本仓报告 |
| 223、216、221 | [CHNHCM-223 从接受录用到个人工资原行](../../verification/223-accepted-offer-pay.md) | 2026-12-08 草稿 | 在提供方合入后的主线上，两种浏览器缩放均由 2,500 元工资查回 5,000 元核定、+200 元确认及 4,800 元接受报价。撤销后旧原件依现权可读，新定薪被拒且六项零增量。4380 旧样本已独立复核。 | 本仓报告 |
| 518、517、226、004 | [CHNHCM-518 工时与缺勤发布原件验证](../../verification/518-worktime-publication.md) | 2026-12-05 定稿 | 00089 只退出 worktime.publication.fact；本轮 F 余 18 列。 | 本仓报告，部分原件需权限 |
| 518、517、004、505、403、506、226 | [CHNHCM-518 人员档案、任用任职及招聘录用原件验证](../../verification/518-personnel-employment-offer.md) | 2026-12-05 定稿 | 本批 18 列逐一退出；与工时合计 F 19 列均已整改。 | 本仓报告，部分原件需权限 |
| 410、517、312 | [CHNHCM-410 岗位管理汇报字段整改实测](../../verification/410-position-hierarchy-columns.md) | 2026-12-05 定稿 | 00098 的 3 列完成实库和原址复验。 | 本仓报告，部分原件需权限 |
| 410、517、308、312、315 | [CHNHCM-410 职务与岗位字段整改实测](../../verification/410-job-position-columns.md) | 2026-12-05 定稿 | 00105 的 18 列完成实库和原址复验。 | 本仓报告，部分原件需权限 |
| 410、517、313、401 | [CHNHCM-410 任职与占编规则字段整改实测](../../verification/410-assignment-policy-columns.md) | 2026-12-05 定稿 | 00093 完成任职与占编规则一列的实库整改，原固定库 36 条成员及原号可查。 | 本仓报告 |
| 318、517、313、315 | [CHNHCM-318 编制额度四列升级与验收](../../verification/318-staffing-quota-columns.md) | 2026-12-05 定稿 | 四个额度字段按完整业务键比对通过，151 次新旧 API 响应相同，004 清单由 131 降至 127。 | 本仓报告 |
| 318、517、309、310、313 | [CHNHCM-318 职级、职级阶梯十八列升级与验收](../../verification/318-staffing-grade-columns.md) | 2026-12-05 定稿 | 按十八个完整物理列逐项销项。D 树本轮合计 22 列。 | 本仓报告，部分原件需权限 |
| 003、004、025、037、221、517 | [CHNHCM-037 税务评估和参缴义务原件整改验证](../../verification/037-statutory-original-columns.md) | 2026-12-05 定稿 | 两列在 00092 退出，11 份保留税费原件两次完整相等，固定环境原书签可用。 | 本仓报告，部分原件需权限 |
| 003、004、025、028、037、221、517、518 | [CHNHCM-037 工资与逐份授权的原件对账](../../verification/037-payroll-access-original-columns.md) | 2026-12-05 定稿 | 198 份工资原件、81 份有值授权字段逐行对平。五种实库账本及两个原址升级重跑，14 个浏览器用例通过。 | 本仓报告，部分原件需权限 |
| 003、004、025、037、221、517 | [CHNHCM-037 付款与成本六列验证](../../verification/037-fulfillment-original-columns.md) | 2026-12-05 定稿 | 新装及旧库重跑对平 45 份原件，付款累计及过账前原回执可查。首败修复后两个 DB/API 和十个浏览器预检通过。 | 本仓报告，部分原件需权限 |
| 516、514、012、207、212、505 | [CHNHCM-516 八项跨对象维护交互验收](../../verification/516-cross-object-maintenance.md) | 2026-12-04 定稿 | 八项关闭。08、09 继续调查目录归属。 | 本仓报告 |
| 515、514、012、212、401、507 | [CHNHCM-515 四项跨对象交互验收](../../verification/515-priority-cross-object-acceptance.md) | 2026-12-04 定稿 | 514 的 01、10、12、19 已关闭。21 项浏览器、13 个定向集成根用例通过，末两轮无新增。 | 本仓报告 |
| 514、515、012、316 | [CHNHCM-514 目录与招聘录用五项候选验收](../../verification/514-catalog-and-recruiting-acceptance.md) | 2026-12-04 定稿 | 五项本地候选通过。连续两轮各通过 make check、目录实库集成和 32 个浏览器用例，均无新增问题。正式采纳后回写 514 台账。 [后续记录](../../verification/514-catalog-adoption.md) | 本仓报告 |
| 036、028、032、035、034、216、221 | [CHNHCM-036 工资组授权产品验证](../../verification/036-payroll-group-authorization.md) | 2026-12-04 定稿 | T01 至 T04 已完成。按组查询和试算、主线与两个固定库升级、原书签及最终 PR 作业均有实测。 [后续记录](../../verification/223-payroll-group-settlement-access.md) | 本仓报告 |
| 223、226、221 | [CHNHCM-223 二期后段整改复验](../../verification/223-settlement-reconciliation.md) | 2026-12-03 定稿 | 三个分项通过本地技术复验并更新固定 4380。全部 25 份旧试算、书签及回执保持一致。完整业务签收待地区核准和外部渠道原件。 | 本仓报告，部分原件需权限 |
| 223、226、221、220 | [CHNHCM-223 二期后段三分项实施评审与验收](../../verification/223-phase-two-settlement-review.md) | 2026-12-03 定稿 | 三个分项均待整改。出勤与缺勤冲突仍可封存，税费差额错归主体，连续更正后应补给员工的 300 元无法付款。封存事务事件亦待补齐。 [后续记录](../../verification/223-settlement-reconciliation.md) | 本仓报告，部分原件需权限 |
| 223、222、221、031 | [CHNHCM-223 年度奖金建册、授予与一次性工资复验](../../verification/223-annual-bonus.md) | 2026-12-03 定稿 | 4380 的月薪与年薪两笔试算和 4420 的年度奖金单发通过正常菜单复验，跨批次只产生一笔奖金应付。 | 本仓报告，部分原件需权限 |
| 031、028、032、034、035、215、216 | [CHNHCM-031 基本工资办理授权验证](../../verification/031-assignment-base-pay-write-access.md) | 2026-12-03 定稿 | A 的 T01、T02 已交付。C 在 4380 完成 T03、T04 独立复签，C 侧可关闭，交 wt-dev-a 按 014 汇总关闭及归档。 | 本仓报告 |
| 513、120、212、215、313 | [CHNHCM-513 生效记录定位、历史原件与办理目标复验](../../verification/513-effective-date-selection-acceptance.md) | 2026-12-02 定稿 | 十项发现关闭，46 项均有候选通过证据。跨批末轮零新增，两处固定环境已完成原库交接。 | 本仓报告 |
| 409、406、316、012、028、221 | [CHNHCM-409 业务对象目录实施与验收](../../verification/409-business-object-catalog.md) | 2026-12-02 定稿 | 目录与持续登记机制通过验收。51 类、33 个切片，最终浏览器 5/5，两处原地址保留运行。 [后续记录](../../verification/409-business-object-catalog-columns.md) | 本仓报告，部分原件需权限 |
| 408、406、213、316、012、120、121、505、313、403、211、216、028、402、014、003 | [CHNHCM-408 第五阶段各模块删除与完整复查](../../verification/408-catalog-maintenance-phase5.md) | 2026-12-02 定稿 | 五阶段实施验收通过。主线集成后的最终构建 45/45，两个固定环境已从用户地址交接。 | 本仓报告，部分原件需权限 |
| 033、028、032、224 | [CHNHCM-033 权限管理离线图册浏览验收](../../verification/033-access-management-gallery.md) | 2026-12-02 定稿 | 133 张原图可以检索和对照，47 条管理及 5 条业务记录可定位。九张核心样稿和原图浏览路径已离线复验，关键操作另测原生 200%。人工作业签收待办。 [后续记录](../../verification/033-grant-form-keyboard.md) | 本仓报告 |
| 408、406、213、316、012、120、121、211、212、215、216、028 | [CHNHCM-408 第四阶段薪酬制度验收](../../verification/408-catalog-maintenance-phase4.md) | 2026-12-01 定稿 | 第四阶段职级薪酬标准和薪酬计划 2/2 通过。末轮同一构建的两类完整复评无新增问题。 [后续记录](../../verification/408-catalog-maintenance-phase5.md) | 本仓报告，部分原件需权限 |
| 408、406、213、316、012、120、121、201、207、312、401、403、506 | [CHNHCM-408 第三阶段组织地点与法律实体验收](../../verification/408-catalog-maintenance-phase3.md) | 2026-12-01 定稿 | 第三阶段 location、legal 两类 2/2 通过，最终逐项完整复评无新增问题。 [后续记录](../../verification/408-catalog-maintenance-phase4.md) | 本仓报告，部分原件需权限 |
| 408、406、213、316、012、120、121、308、310、312、403、506 | [CHNHCM-408 第二阶段职务基础目录验收](../../verification/408-catalog-maintenance-phase2.md) | 2026-12-01 定稿 | 五类 5/5 通过。最后一轮逐项复评无新增问题。 [后续记录](../../verification/408-catalog-maintenance-phase3.md) | 本仓报告 |
| 408、213、505、201、012、316 | [CHNHCM-408 第一阶段目录维护验收](../../verification/408-catalog-maintenance-phase1.md) | 2026-12-01 定稿 | 第一阶段三类全部通过。末轮逐项核对实现和两个固定环境，未发现新增主要问题。 [后续记录](../../verification/408-catalog-maintenance-phase1-retest.md) | 本仓报告 |
| 407、406、012、316 | [CHNHCM-407 第三阶段与最终构建验收](../../verification/407-detail-templates-phase3.md) | 2026-12-01 定稿 | 第三阶段 9/9，按 406 唯一键累计 45/45，末轮完整复评没有新增主要问题。 [后续记录](../../verification/213-backoffice-maintenance-design-review.md) | 本仓报告 |
| 407 | [CHNHCM-407 三套详情维护模板第二阶段验收](../../verification/407-detail-templates-phase2.md) | 2026-12-01 定稿 | 第二阶段 30 类通过，累计 36/45。最终完整复评未发现新增主要问题，两个手工环境保留运行。 | 本仓报告 |
| 223、221、215、216 | [CHNHCM-223 个人基本工资下发、采用与试算实施验收](../../verification/223-basic-pay-trial.md) | 2026-12-01 定稿 | 基本工资试算第一阶段逐项通过，月薪 2,500.00 元、年薪 5,555.56 元可从 4380 工资工作台查回原核定。第二、三阶段待实施。 [后续记录](../../verification/223-basic-pay-delivery-design-assessment.md) | 本仓报告 |
| 407 | [CHNHCM-407 三套详情维护模板第一阶段验收](../../verification/407-detail-templates-phase1.md) | 2026-11-30 定稿 | 第一阶段通过。修订后完整复评未发现新增主要问题，六个入口和原记录返回可复查。 | 本仓报告 |
| 219、215、216、502、503、505、507、506、403、012、121 | [CHNHCM-219 人员变更日志与工资核定实施验收](../../verification/219-personnel-change-log-implementation.md) | 2026-11-30 定稿 | 四项原问题在实际人员名录、工资页与统一日志完成复核。固定环境的五份工资原件、回执与九张业务表核对一致。 [后续记录](../../verification/219-pay-effective-period-label.md) | 本仓报告 |
| 218、215、216、121、123 | [CHNHCM-218 任职工资生效日期与制度分段验收](../../verification/218-assignment-pay-policy-periods.md) | 2026-11-30 定稿 | 核定轴和制度分段通过开发验收，4380 保留原账本并完成双角色复查。 | 本仓报告 |
| 030、028、501、507、215、216 | [CHNHCM-030 指定任期的个人基本工资查询授权实施验证](../../verification/030-assignment-base-pay-access.md) | 2026-11-30 定稿 | 指定任期的查询授权及 T01 至 T04 本地交接完成，4627 原卷升级对账通过。 | 本仓报告 |
| 003、012、017、028、118、120、201、207、308、309、310、312、504、505 | [CHNHCM-012 仅国家/地区保留英文名称](../../verification/012-country-only-english-name.md) | 2026-11-30 定稿 | 国家/地区保留英文名与英文检索，其他 12 类对象撤下独立英文名，原来源可按现权查回。 | 本仓报告 |
| 217、215、216 | [CHNHCM-217 员工基本年薪核定实施与验证](../../verification/217-assignment-pay-implementation.md) | 2026-11-29 定稿 | 五项评审意见已复验。年薪、月薪、旧页升级、数据库并发及 4380 保留样本通过开发验收。 | 本仓报告 |
| 317、316、505 | [CHNHCM-317 个人资料地址类型验证](../../verification/317-person-address-types.md) | 2026-11-28 定稿 | 个人资料地址类型维护、员工选用和历史回显通过。20 并发下整页保留及改选的 P95 分别为 1241.89 和 995.46 毫秒，均在临时 1500 毫秒内。 [后续记录](../../verification/317-main-address-types.md) | 本仓报告 |
| 317、316、505 | [CHNHCM-317 地址类型单个启用区间实施与验证](../../verification/317-address-type-periods.md) | 2026-11-28 定稿 | 按日启停、误停更正、旧回执和原住址通过。整合薪酬主线后六种实库路径通过，45317 八组原事实相同。20 会话四条链路 P95 最高 1009.80 ms。 | 本仓报告 |
| 028、013 | [CHNHCM-028 内置 admin 安全管理权限验证](../../verification/028-builtin-security-admin.md) | 2026-11-28 定稿 | 内置 admin 的六项管理权限和四笔回执通过，4627 同卷重启对账通过。 | 本仓报告，部分原件需权限 |
| 027、028、013、118、313 | [CHNHCM-027 T05 开放前验收](../../verification/027-t05-opening-acceptance.md) | 2026-11-28 定稿 | 三组菜单场景和旧账号撤权后的同卷重启通过，11 张表的 906 行数据摘要一致。 | 本仓报告，部分原件需权限 |
| 210、211、212、213 | [CHNHCM-210 I2 薪酬计划与组成实施验证](../../verification/210-compensation-i2.md) | 2026-11-27 定稿 | 三份计划在 4521 录入，实库和浏览器验证共享标准、计划内津贴、目标比例和原采用。容量与八组联合场景见 I3。 [后续记录](../../verification/210-compensation-i3.md) | 本仓报告 |
| 210、211、212、213 | [CHNHCM-210 I1 职级薪酬标准实施验证](../../verification/210-compensation-i1.md) | 2026-11-27 定稿 | 定额、连续薪带、按日调整和原件现权读取经实库与浏览器验证，4521 可查 P5 月标和年标；跨计划引用留到 I2。 [后续记录](../../verification/210-compensation-i2.md) | 本仓报告 |
| 027、028、013 | [CHNHCM-027 T04 客户管理入口与受控恢复](../../verification/027-t04-access-management.md) | 2026-11-27 定稿 | 432 个 DB/API 根和 16 条浏览器用例分批通过。22 个 DB/API 根条件跳过，初次超时已留证。 | 本仓报告，部分原件需权限 |
| 027、028、119、313 | [CHNHCM-027 T03 部门与指定岗位的业务授权验收](../../verification/027-t03-department-and-position-access.md) | 2026-11-27 定稿 | 跨 BU、单岗历史及授权隔离通过。单岗首轮读权与观察时序失败，后续用原组和两类授权变更复验。 | 本仓报告，部分原件需权限 |
| 027、028、137 | [CHNHCM-027 公共 00057 升至逐份授予 00058](../../verification/027-public-00058-grant-upgrade.md) | 2026-11-26 定稿 | 00057 升至 00058 的 273 份授权逐值相符。录用提交前到期修复后返回 403，25 个实库根和 7 个浏览器专项通过，远程未跑。 | 本仓报告 |
| 106、313、400、401、403、500、506、507 | [CHNHCM-500 职务信息实施步骤与依赖复核](../../verification/500-job-information-delivery-review.md) | 2026-11-25 定稿 | 职务信息分阶段验了办理、旧单查回、4386 原库和各候选及主线门禁，范围限 500 第 6.3 节。 | 本仓报告及公开 CI |
| 003、012、502、504、505 | [CHNHCM-504 M01 教育经历与专业凭证实施验收](../../verification/504-personal-profile-third-batch.md) | 2026-11-24 定稿 | 教育和凭证首败修复后原仓 34 项浏览器通过，公共基线另过 17 个实库根及 12 项 Chromium，九栏容量另验。 | 本仓报告，部分原件需权限 |
| 003、012、502、504、505 | [CHNHCM-504 M01 银行账户、健康信息与九栏整页联验](../../verification/504-personal-profile-fourth-batch.md) | 2026-11-24 定稿 | 九栏联验覆盖万人底库、两档会话和 41 个实库根，4386 双角色复查通过，真实主兼岗共享归 T04。 | 本仓报告，部分原件需权限 |
| 027、028、013、137 | [CHNHCM-027 公共主线合流与逐份授予升级](../../verification/027-public-main-grant-upgrade.md) | 2026-11-24 定稿 | 从公共 00039 升级的 272 份授权及原提交查回相符，667 个浏览器用例分轮通过，客户管理和受控恢复后续验证。 | 本仓报告 |
| 027、028、013、137 | [CHNHCM-027 公共库逐份授予切换验收](../../verification/027-public-grant-cutover.md) | 2026-11-24 定稿 | 公共库 272 份授权及撤权重启核对通过，浏览器首败补验后 667 个唯一用例分轮通过。后续管理与恢复另验。 | 本仓报告 |
| 003、012、502、504、505 | [CHNHCM-504 M01 个人资料第二批实施与验收](../../verification/504-personal-profile-second-batch.md) | 2026-11-23 定稿 | 第二批两栏修复撤权及地区等反例后，通过实库、31 项菜单回归和固定地址复查，九栏整页容量另验。 | 本仓报告，部分原件需权限 |
| 003、012、501、504、505 | [CHNHCM-504 M01 个人资料第一批实施与验收](../../verification/504-personal-profile-first-batch.md) | 2026-11-23 定稿 | 首批三栏及身份证件、联系方式的六种弹框完成验收，窄屏边距问题已复测，完整九栏容量另验。 | 本仓报告，部分原件需权限 |
| 003、500、501、502、503 | [CHNHCM-500 主要证件号码防重实施与人事试办](../../verification/500-personnel-registration-trial.md) | 2026-11-23 定稿 | 主要证件防重、并发登记、补换证及旧库升级完成实库和人事试办，万人样本计时 2400 次，限本地交付。 | 本仓报告 |
| 012、500、501、502、503 | [CHNHCM-500 人员详情与变更日志改造验收](../../verification/500-personnel-change-log.md) | 2026-11-23 定稿 | 人员详情和日志通过 9 项实库及双角色固定入口复验，含键盘和窄屏，未做人工读屏或重跑万笔容量。 | 本仓报告，部分原件需权限 |
| 400、401、402、403、106 | [CHNHCM-400 直接入职办理负担与实施范围复核](../../verification/400-hire-simplification.md) | 2026-11-23 定稿 | T02 的主体用途和按职务规则可维护、可查回，修复后固定构建 8 项浏览器通过。人员供给为消费合同样本，首次入职保存归 T03。 [后续记录](../../verification/400-first-hire-integration.md) | 本仓报告，部分原件需权限 |
| 400、401、402、403、106、504 | [CHNHCM-400 T03 首笔直接入职开工核对](../../verification/400-first-hire-integration.md) | 2026-11-23 定稿 | T03 从无编号通知扩展到系统内任用决定，原单、行修订、双人竞争和撤销重送已验，按岗模式另行接入。 | 本仓报告，部分原件需权限 |
| 315、313、312、012 | [CHNHCM-315 部门额度与同日调剂](../../verification/315-department-quota-allocation.md) | 2026-11-23 定稿 | 部门分配和同日调剂、旧库升级及末编竞争通过验证，两入口在三种原生缩放下抽测 24 次，源域用量分批接入。 | 本仓报告，部分原件需权限 |
| 027、028、013、137 | [CHNHCM-027 X03 首批职责与版本化授予验证](../../verification/027-x03-grant-cutover.md) | 2026-11-23 定稿 | 逐主体授权切换、提交竞争与原业务查回通过，616 个唯一浏览器用例分批通过。管理页面与恢复另行验收。 | 本仓报告 |
| 500、501、502、503、012、026 | [CHNHCM-500 T01 人员名录与登记产品验收](../../verification/500-t01-personnel-registration.md) | 2026-11-22 定稿 | 人员登记十项条件、备份恢复及双角色 14 个视口组合获验，万人样本计时 2400 次，限合成客户环境。 | 本仓报告，部分原件需权限 |
| 315、313、312、314 | [CHNHCM-315 岗位核编实施与验证](../../verification/315-position-quota-implementation.md) | 2026-11-22 定稿 | 岗位核编的并发、丢响应、重启和升级通过定向验证，全量集成在部门测试处超时，部门总额归第二步。 | 本仓报告，部分原件需权限 |
| 313、312、308、314、026 | [CHNHCM-313 岗位核编首批实施验证](../../verification/313-quota-implementation.md) | 2026-11-22 定稿 | 首批岗位核编、历史、部门汇总和重启完成实测，11 项定向实库和 7 项浏览器通过，招聘和任职真实分支另验。 | 本仓报告，部分原件需权限 |
| 140、004、013、026、201、313、314 | [CHNHCM-140 授权、日期与实施登记的分项验证](../../verification/140-module-cohesion-implementation.md) | 2026-11-22 定稿 | A01 至 A05 完成分项实测，授权逐条翻页、实库和最终 16 项浏览器通过。T04 待下一次共用历史流程变更。 [后续记录](../../verification/140-history-receipt-closeout.md) | 本仓报告，部分原件需权限 |
| 314、308、313 | [CHNHCM-314 T05 职类分层验收与交接](../../verification/314-job-function-t05-acceptance.md) | 2026-11-21 定稿 | T05 同候选通过 27 项实库专项及分组浏览器。AC090 仅验 308 分支，313 独验和并存由编制交付接续。 | 本仓报告，部分原件需权限 |
| 314、308 | [CHNHCM-314 T04 职务双维查询、办理与导出](../../verification/314-job-function-t04-query-export.md) | 2026-11-21 定稿 | 双维查询和跨升级导出通过实库与 22 项 Chromium，字段撤权已验。本轮限 T04，T05 分层签收另行记录。 | 本仓报告，部分原件需权限 |
| 314、308 | [CHNHCM-314 T03 职务双维写入与存量升级](../../verification/314-job-function-t03-upgrade.md) | 2026-11-21 定稿 | T03 服务端双维写入、升级重试、旧号重送与双连接竞争通过，正常菜单、筛选和九列导出另验。 | 本仓报告，部分原件需权限 |
| 139、312、012 | [CHNHCM-139 岗位工作区实施验证](../../verification/139-position-workspace-implementation.md) | 2026-11-21 定稿 | 岗位工作区修复后通过 4 个定向测试根和 28 项浏览器，4390 双角色可读五个管理历史版本，独立容量未验。 | 本仓仅有摘要，原件需权限 |
| 314、308 | [CHNHCM-314 T02 职类目录实施与评审](../../verification/314-job-function-t02-directory.md) | 2026-11-20 定稿 | 职类目录在空库和 00023 原备份升级后通过限定实库及页面验证，44 行旧事实保留，双维写入和九列导出另验。 | 本仓报告，部分原件需权限 |
| 138、012、201、203 | [CHNHCM-138 行政区划目录交互评审与验证](../../verification/138-geo-area-interactions.md) | 2026-11-19 定稿 | 区划及地点消费者实库通过，最终构建 29 项、七组视口和双角色撤权完成验证，未跑全产品或远程 CI。 | 本仓仅有摘要，原件需权限 |
| 311、312、012、120 | [CHNHCM-311 岗位层级第二批实施与验收记录](../../verification/311-position-hierarchy.md) | 2026-11-18 定稿 | 岗位层级两种锁序、版本查回及双角色页面完成开发验证，业务签收另有记录，容量未验。 [后续记录](../../verification/311-position-hierarchy-signoff.md) | 本仓报告，部分原件需权限 |
| 311、312 | [CHNHCM-311 第二批岗位层级受托签收记录](../../verification/311-position-hierarchy-signoff.md) | 2026-11-18 定稿 | 岗位层级第二批受托签收通过，覆盖双管理员互设、同日旧版、停用与未来闭环，限 AC053 至 055。 | 本仓报告，部分原件需权限 |
| 311、312、310、012、120、121 | [CHNHCM-311 岗位定义第一批实施与验收记录](../../verification/311-position-definition.md) | 2026-11-18 定稿 | 岗位定义首批的期间引用、竞争、旧库升级和双角色缩放已验。此份为开发验证，业务签收另有记录。 [后续记录](../../verification/311-position-definition-signoff.md) | 本仓报告，部分原件需权限 |
| 311、312 | [CHNHCM-311 第一批岗位定义受托签收记录](../../verification/311-position-definition-signoff.md) | 2026-11-18 定稿 | 首批岗位定义按委托完成签收，双角色、冲突和两种写入顺序通过，保留外层命令首败。 | 本仓报告，部分原件需权限 |
| 012、120、121、137、309、310 | [CHNHCM-309 G2阶梯与职务职级实施记录](../../verification/309-grade-g2-implementation.md) | 2026-11-18 定稿 | G2 阶梯与职务关联已交付。后续复验 53 组中有 3 个 20 会话组超 500 ms，仅该轮获准非阻断，原超标保留。 | 本仓报告，部分原件需权限 |
| 012、121、137、309、310 | [CHNHCM-309 G1职级实施与验收](../../verification/309-grade-g1-implementation.md) | 2026-11-17 定稿 | G1 职级通过 14 个尺寸角色组合、1200 个容量样本及重启核对。整仓集成超时后分组验证，职级阶梯归 G2。 [后续记录](../../verification/309-grade-g2-implementation.md) | 本仓报告，部分原件需权限 |
| 012、013、026、137、307、308 | [CHNHCM-308 职务页面标准整改与实施验收](../../verification/308-job-page-standard-implementation.md) | 2026-11-17 定稿 | 职务页面 14 项验收、28 个尺寸角色组合和 6 个权限单元通过，4380 留存样本与原来源核对，未新增容量结论。 | 本仓仅有摘要，原件需权限 |
| 307、308、004、137 | [CHNHCM-307 M03职务基础实施与验证](../../verification/307-m03-job-foundation-implementation.md) | 2026-11-17 定稿 | 职务系列和职务首批完成 38 个实库根、29 项浏览器及 4380 双角色菜单核对。职级、岗位和跨域真实消费者另验。 [后续记录](../../verification/308-job-page-standard-implementation.md) | 本仓仅有摘要，原件需权限 |
| 306、118、119、120、121、123、304 | [CHNHCM-306 部门路径与集团案例实施验证](../../verification/306-department-path-simplification.md) | 2026-11-16 定稿 | 部门路径与集团案例通过 23 个实库根及 30 个浏览器用例的分轮验证，限本次受影响范围。 | 本仓仅有摘要，原件需权限 |
| 201、204、206 | [CHNHCM-204 地点所在地区选择优化](../../verification/204-location-region-picker.md) | 2026-11-16 定稿 | 地区选择、搜索及当前读权通过受影响验证，4383 原 46 表和来源保持，未重跑全套实库或浏览器。 | 本仓仅有摘要，原件需权限 |
| 304、010、120、121、202、005、017、204、205 | [CHNHCM-304 企业完整维护实施验证](../../verification/304-enterprise-maintenance.md) | 2026-11-15 定稿 | 企业维护限定范围内，255 个实库根分轮通过、6 个条件项跳过，首败和中断保留。 | 本仓仅有摘要，原件需权限 |
| 303、118、119、012 | [CHNHCM-303 部门一级菜单实施记录](../../verification/303-department-primary-navigation.md) | 2026-11-15 定稿 | 部门一级菜单、直达和未保存保护的 14 项浏览器分轮通过，未重跑全量实库或容量。 | 本仓报告，部分原件需权限 |
| 206、207、009、120、121、124 | [CHNHCM-206 法律实体第一阶段实施记录](../../verification/206-legal-entity-implementation.md) | 2026-11-15 定稿 | 法律实体 L1 有 259 个实库根、380 项浏览器分批通过。20 会话详情、保存和查回超 500 ms，本批限于基础维护。 | 本仓仅有摘要，原件需权限 |
| 205、200、201、203、204、017 | [CHNHCM-205 G5联合验收与运行交付记录](../../verification/205-g5-implementation.md) | 2026-11-15 定稿 | G5 联合验收中 4000 次请求正确，147 项固定 API 及双角色已验。地点及区划各 4 个 20 会话组仍超 500 ms，按当批决定保留。 | 本仓仅有摘要，原件需权限 |
| 201、204 | [CHNHCM-204 地址冗余字段简化](../../verification/204-location-address-simplification.md) | 2026-11-15 定稿 | 地址字段精简后 8 个实库根同轮通过，4383 双角色及重启已验。现场仅做草稿和取消，保存沿用同构建证据。 | 本仓仅有摘要，原件需权限 |
| 204、200、201、120、121、124 | [CHNHCM-204 G4地点实施与验收](../../verification/204-g4-implementation.md) | 2026-11-15 定稿 | 地点 G4 的 251 个实库根和 354 项浏览器分轮通过，8 组容量中 4 个 20 会话组超过 500 ms，按当批决定移交 G5。 | 本仓仅有摘要，原件需权限 |
| 301、012、119 | [CHNHCM-301 用户提示与异常恢复实施](../../verification/301-user-feedback-implementation.md) | 2026-11-14 定稿 | 17 项限定条件及 315 个浏览器场景分批复验，原超时和中断保留，完整数据库超时后只确认受影响用例。 | 本仓仅有摘要，原件需权限 |
| 300、134 | [CHNHCM-300 部门树实施进展](../../verification/300-department-tree-implementation.md) | 2026-11-14 草稿 | 部门树功能分轮通过，合成 19200 次请求含 851 次 503，完整历史的第 1496 行阻塞。后续阶段结果见 300 关闭记录。 [后续记录](../../verification/300-closeout.md) | 本仓仅有摘要，原件需权限 |
| 203、201、200 | [CHNHCM-203 G3实施与验收记录](../../verification/203-g3-implementation.md) | 2026-11-14 定稿 | G3 的 238 个实库根、298 项浏览器分轮通过，18 组达当批新容量标准，原 300 ms 失败与 6 个跳过项保留。 | 本仓仅有摘要，原件需权限 |
| 200、201、202 | [CHNHCM-200 G2国家地区目录实施](../../verification/200-g2-country-catalog.md) | 2026-11-14 定稿 | 251 条国家地区资料的装载、权限与历史完成当批验收，3 条原生缩放及国家列表正式容量留待补测。 | 本仓仅有摘要，原件需权限 |
| 200、201 | [CHNHCM-200 国家资料版本与来源资源精简验证](../../verification/200-country-resource-simplification.md) | 2026-11-14 定稿 | 251 条国家资料和离线版本核对通过，来源资源精简后的装载与恢复已验，正式容量和原生缩放待补。 [后续记录](../../verification/200-country-resource-runtime.md) | 本仓仅有摘要，原件需权限 |
| 200、202 | [CHNHCM-200 G1初始默认日期实施](../../verification/200-g1-default-date.md) | 2026-11-13 定稿 | 初始默认日期和边界获实测，231 个数据库测试根中 226 个通过、5 个条件项跳过，40 个浏览器场景分批复验。 | 本仓仅有摘要，原件需权限 |
| 131、118、119、120、121、125 | [CHNHCM-131 T03 父候选期间收敛实施与验证](../../verification/131-t03-parent-candidates.md) | 2026-11-09 定稿 | 父候选期间及并发屏障通过功能验证。完整输入下父候选仍约 5 秒，T04 容量及 125 的 P1 保留。 | 本仓仅有摘要，原件需权限 |
| 131、118、119、120、121、125 | [CHNHCM-131 T02选择与导出实施验证](../../verification/131-t02-selection-export.md) | 2026-11-09 定稿 | T02 选择与导出完成限定验证，整轮初次超时后分批复验。完整选择约 4.7 至 5.5 秒，未计作容量达标。 | 本仓仅有摘要，原件需权限 |
| 131、120、125 | [CHNHCM-131 T01正式列表减负实施验证](../../verification/131-t01-list-implementation.md) | 2026-11-09 定稿 | 正式列表首轮超时后修复，14 个测试根含 73 项通过。两种数据形状使用不同构建，未作同版完整容量验收。 | 本仓仅有摘要，原件需权限 |
| 128、125、126、127、120、013 | [CHNHCM-128 授权过程与关联跳转整改实施记录](../../verification/128-implementation.md) | 2026-11-08 定稿 | 授权过程存储及快捷跳转清理后业务历史可查，完整实库一轮 474 项通过、5 项跳过。部门列表和父候选容量仍失败。 | 本仓仅有摘要，原件需权限 |
| 127、126、011、120、013 | [CHNHCM-127 万科全量组织及历史验证记录](../../verification/127-vanke-full-history.md) | 2026-11-07 定稿 | 全量样本的原始字段、历史及冻结路径完成核对。部分类型扩展未实现，20 会话部门列表 40 次有 39 次失败。 | 本仓仅有摘要，原件需权限 |
| 116、119、120、121、122、118、023 | [CHNHCM-116 R5部门页面与双对象验收](../../verification/116-r5-department-pages-and-acceptance.md) | 2026-11-05 定稿 | R5 部门页面与双对象验收完成，整轮浏览器有 1 个等待失败，修正后 2 项专项通过，R6 容量另验。 | 本仓报告，部分原件需权限 |
| 116、118、119、120、121、023、122、123 | [CHNHCM-116 R4部门后端实施与分批复核](../../verification/116-r4-department-backend.md) | 2026-11-05 定稿 | 39 个部门案例和 24 组技术参数完成后端映射，149 个实库测试根通过，R5 页面和 R6 容量未验。 | 本仓报告，部分原件需权限 |
| 123、010、011、012、013、023、114、115、116、117、118、119、120、121、122、017、110、113、018、026、019、100 | [CHNHCM-123 今日列表与记录详情调整验证](../../verification/123-current-maintenance.md) | 2026-11-04 定稿 | 今日列表、记录详情和跨日选择共 174 项分批通过，保留首轮失败。部门当时仅有合同。 | 本仓报告，部分原件需权限 |
| 122、011、012、013、023、123 | [CHNHCM-122 操作摘要与变更日志实施验证](../../verification/122-operation-summary-implementation.md) | 2026-11-04 定稿 | 操作摘要和日志的 20 个案例完成实测映射，双角色菜单通过，首轮集成和浏览器失败与复验分别留存。 | 本仓报告，部分原件需权限 |
| 114、115、011、012、013、023、017 | [CHNHCM-115 全查询结果选择与导出实施验证](../../verification/115-query-selection-implementation.md) | 2026-11-03 定稿 | BU 全查询选择、跨页导出及七组视口完成验收。容量样本为 2021 个单来源 BU，未重跑复杂来源的 20 并发目标。 | 本仓报告，部分原件需权限 |
| 110、111、113、011、012、013、023、017 | [CHNHCM-111 单列条件实施与验收](../../verification/111-single-column-filter.md) | 2026-11-03 定稿 | 单列条件的 8 组新增和 10 组旧列表场景均有通过记录，组合首轮 17/18，余项定向复验。 | 本仓报告，部分原件需权限 |
| 002、010、011、012、013、017、023、100、110、111、113 | [CHNHCM-111 Community列表T03真实业务验证](../../verification/111-community-t03.md) | 2026-11-03 定稿 | T03 的 12 个列表案例、受影响维护路径和 7 组视口通过真实接口验证，含原生 200% 与 400%，限 Linux Chromium。 | 本仓报告，部分原件需权限 |
| 109、011、012、013、023 | [CHNHCM-109 启停期间专用维护实施与多轮检查](../../verification/109-lifecycle-pair-maintenance.md) | 2026-11-03 定稿 | 专用启停维护经真实数据库和浏览器复验，首轮含账号干扰，后续 132 项顺序通过。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、017、021、023 | [CHNHCM-021 单条启停末尾追加与表单一致性验证](../../verification/021-single-lifecycle-append.md) | 2026-11-03 定稿 | 单条启停追加、权限与恢复完成专项验证。45 项 Chromium 结果来自两轮，未验完整容量。 | 本仓报告，部分原件需权限 |
| 107、011、012、013、023 | [CHNHCM-107 首条通用维护验证](../../verification/107-first-record-maintenance.md) | 2026-11-02 定稿 | 首条维护和历史保护完成回归，修正旧标题匹配后 46 项复跑通过，未覆盖全部 306 个编号。 | 本仓报告，部分原件需权限 |
| 105、103、104、011、012、013、023 | [CHNHCM-105 位置新增插入与更正覆盖验证](../../verification/105-positioned-addition-and-coverage.md) | 2026-11-02 定稿 | 位置新增和插入完成受影响回归，首轮 130 项有 1 条旧断言失败，相关 17 项复跑通过，部分参数未穷举。 | 本仓报告，部分原件需权限 |
| 104、011、012、013、017、023 | [CHNHCM-104 统一更正记录实施验证](../../verification/104-unified-record-correction.md) | 2026-11-02 定稿 | 统一更正、页面能力、历史与恢复完成当批检查，7 个 BU 和原证据保留，位置新增未验。 | 本仓报告，部分原件需权限 |
| 102、012、101、017 | [CHNHCM-102 BU维护日志与专用表单验证](../../verification/102-bu-maintenance-usability.md) | 2026-11-02 定稿 | BU 日志、未保存保护及专用表单通过 6 项定向和完整 106 项 Chromium，独立容量和跨域消费者未验。 | 本仓报告，部分原件需权限 |
| 101、011、012、013、017、023 | [CHNHCM-101 全场景直接保存验证](../../verification/101-direct-save.md) | 2026-11-02 定稿 | 已接 M02 维护动作的直接保存和受影响路径完成回归，原中断留证，容量及物理网络故障未重跑。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、014、017、022、023、024、025 | [CHNHCM-022 T08有限联合修订实施与独立评审](../../verification/022-joint-implementation.md) | 2026-11-02 定稿 | 有限联合修订经独立评审及修复，末轮 86 条浏览器用例通过，首败保留。综合容量及跨域消费者未验。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、017、020、021、023、024、025 | [CHNHCM-020 T06全类别改日实施验证](../../verification/020-redate-implementation.md) | 2026-11-02 定稿 | T06 四类改日及完整集成复验通过，本批尚未执行独立评审或全容量。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、014、017、023、024、025 | [CHNHCM-010 T07综合验收与交接](../../verification/010-t07-acceptance.md) | 2026-11-02 定稿 | BU 本版通过 241 个整例及冷热容量目标，3 例仅本域参数通过，未接消费者仍未验。 | 本仓报告，部分原件需权限 |
| 100、012 | [CHNHCM-100 页面体验优化与多轮评审验证](../../verification/100-ui-experience-improvement.md) | 2026-11-01 定稿 | BU 创建和查询通过 32 项 Chromium 回归及 7 组页面矩阵，含原生 200% 和 400%，仅覆盖已接切片。 | 本仓报告，部分原件需权限 |
| 010、012、013、017、021、023 | [CHNHCM-021 main页面与T04整合验证](../../verification/021-main-ui-integration.md) | 2026-11-01 定稿 | 主线整合后 31 个 DB/API 测试根通过，容量 1 项显式跳过，覆盖已接创建、维护和启停。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、017、021、023、024、025 | [CHNHCM-021 停用与重新启用实施验证](../../verification/021-lifecycle-implementation.md) | 2026-11-01 定稿 | 停用、重新启用及已接动作通过受影响回归。删除、改日、联合及全容量未验。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、017、020、021、023、024、025 | [CHNHCM-020 T05分类删除及依赖保护实施验证](../../verification/020-delete-implementation.md) | 2026-11-01 定稿 | T05 分类删除及两种撤销日期读权场景复验通过，跨域真实下游引用和全容量未验。 | 本仓报告，部分原件需权限 |
| 006、012、017、019 | [CHNHCM-019 CubeBox共享体验迁移与页面对比验证](../../verification/019-cubebox-experience-migration.md) | 2026-11-01 定稿 | BU 创建和查询完成共享体验迁移及三种视口对比，保留菜单流程首败，其他维护动作未验。 | 本仓报告，部分原件需权限 |
| 010、012、013、017、023 | [CHNHCM-012 页面表达简化验证](../../verification/012-ui-expression-simplification.md) | 2026-11-01 定稿 | 新建、新增和更正页面的表达简化通过受影响回归，未覆盖全部 M02 场景或 Firefox。 | 本仓报告，部分原件需权限 |
| 010、012、013、017、023 | [CHNHCM-012 详情更多操作与查看日期验证](../../verification/012-detail-more-actions.md) | 2026-11-01 定稿 | 详情菜单、查看日期和编辑路径完成受影响回归，两类返回入口的区分留待后续。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、023、100 | [CHNHCM-010 记录维护批次实施与验证](../../verification/010-record-maintenance.md) | 2026-11-01 定稿 | 前向升级、新增记录和普通更正通过实库、竞争与跨午夜复验。启停、删除、改日及联合办理当时尚未开放。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、017、023、024、025 | [CHNHCM-010 M02第一批资料维护实施验证](../../verification/010-first-record-maintenance.md) | 2026-11-01 定稿 | BU 资料新增、普通更正及受影响的历史恢复通过回归，后续维护动作和完整容量未验。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、016、017 | [CHNHCM-010 BU首个垂直实施批次验证](../../verification/010-first-vertical-slice.md) | 2026-10-31 定稿 | BU 创建、查询、权限、并发及崩溃恢复通过实库验证。最终连续浏览器运行 6 项通过 5 项，余项遇主机时钟回拨。 | 本仓报告，部分原件需权限 |

<a id="evidence-retest"></a>

### 问题复验

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 321、320、413、414、003 | [CHNHCM-321 第三批参缴来源故障与原采用复验](../../verification/321-regular-contribution-sources.md) | 2026-12-16 定稿 | 原版把取证异常误判为变更，同人过保仍有残留。修后原任职与实时分别核验，五根通过。采用与目录连续无重大分别为两轮、四轮。真实工资组合另验。 | 本仓报告 |
| 321、320、413、414、003 | [CHNHCM-321 第三批参缴原件与重送异常复验](../../verification/321-regular-contribution-retest.md) | 2026-12-16 定稿 | 原头中途 401 误报 404，原件读失败带值。修复、独核及实库复验通过，末两轮无重大。工作台和后续会话守卫另验。 [后续记录](../../verification/321-regular-contribution-sources.md) | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 量价更正的行操作与迟到响应](../../verification/042-043-input-workbench-unit-actions.md) | 2026-12-13 定稿 | 前置 5 项和桌面、原生 200% 各 3 项均通过。同单位仅可改单位时没有更正入口，仅可改数量时可以办理。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 手工单位、量价受理和更正](../../verification/042-043-input-workbench-units.md) | 2026-12-12 定稿 | 首测 35/39。修正两处测试回包时序后同构建复验 4/4。真实业务 16 组、合成展示 1 组双档齐备，半月分位相邻 2/2。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 拟日来源、覆盖目标与规则更正](../../verification/042-043-input-workbench-source-runtime.md) | 2026-12-12 定稿 | 初组 35/37，空所属期由缺任职读取前置复现。原账号复核 2/2，同构建仅补用例前置及正反例后 2/2。 | 本仓报告 |
| 042、043、230、321、322 | [CHNHCM-042／043 计薪维护与试算原件实测](../../verification/042-043-input-workbench-runtime.md) | 2026-12-12 定稿 | 修订构建的规则、丢包、一次输入和数量更正双档 8 例通过。后续候选及独立评审按工单另行跟踪。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 第四轮试算重演、工资来源和规则维护实测](../../verification/042-043-input-workbench-round4.md) | 2026-12-12 定稿 | 初跑 34/35。原生 200% 同名筛选首败未复现，补监听 1/1，双档定向复验 2/2。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 第三轮更正、计价及两侧原件实测](../../verification/042-043-input-workbench-round3.md) | 2026-12-12 定稿 | 首跑 33/35，连续第二次返回失焦。修订后定向 6/6，两次类型检查通过。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 实施后第二轮复验](../../verification/042-043-input-workbench-round2.md) | 2026-12-12 定稿 | 首跑 23/33，保留五组双档首败。两组错序单独补验 4/4。取整、量价和明确零待后续定向补验。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 计薪规则采用天数及第二轮补验](../../verification/042-043-input-workbench-quantity.md) | 2026-12-12 定稿 | 五组双档与企业前置 15/15。替换前端后定向 8/8。日额补证 2/2 及独立目录实库 1/1 分列。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 多份核定额的覆盖和更正](../../verification/042-043-input-workbench-overrides.md) | 2026-12-12 定稿 | 独立维护员建样，同构建复验桌面和原生 200% 各 6 项通过，撤权和冲突均无新增。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 普通项目覆盖、金额读与手工单位修前复现](../../verification/042-043-input-workbench-ordinary.md) | 2026-12-12 定稿 | 5 项前置及 5 组双档通过，另 2 档确认旧版更正误删 DAY。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 新版规则、输入、原件与目录联验](../../verification/042-043-input-workbench-joint.md) | 2026-12-12 定稿 | 首建日期、退出竞态、费用原件及餐补均按受测版本完成双档复验。首败保留，合用撤回按 D 分段。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 月中核定覆盖与仅数量更正](../../verification/042-043-input-workbench-coverage.md) | 2026-12-12 定稿 | 5 项前置及 9 组双档 23/23 通过，类型检查通过。 | 本仓报告 |
| 143、125、120、114 | [CHNHCM-143 部门全选、业务单元导出与冷态保存复验](../../verification/143-selection-export-cold-save.md) | 2026-12-06 草稿 | 顺序 2 完成 82 组，11,600 次业务操作、17,400 次计时内 HTTP，通过 67 组、P95 超标 15 组、其他未通过 0 组，2,520 个正式冷首波逐波清零。冻结大子树和宽深合成树共 238 项待实测，125 整体容量 P1 在办。 | 本仓报告，部分原件需权限 |
| 003、004、505、517 | [CHNHCM-517 身份证件升级时限与旧备份复验](../../verification/517-m01-document-upgrade-retest.md) | 2026-12-04 定稿 | 两项复审问题已修复。120 万行正式升级和重跑、旧备份原表及回执、固定原址复验通过，实库余 129 列。 | 本仓报告，部分原件需权限 |
| 226、223、221、220、224、225 | [CHNHCM-226 工资封存、更正及履行验证](../../verification/226-payroll-settlement.md) | 2026-12-03 定稿 | 三个合成分项技术通过并交接。独立复评、业务方签收、真实地区参数和外部银行、总账回执待取得。 [后续记录](../../verification/223-phase-two-settlement-review.md) | 本仓报告 |
| 226、033、012、221 | [CHNHCM-226 开放会计期后继续用键盘生成成本凭证](../../verification/226-cost-action-keyboard.md) | 2026-12-03 定稿 | PR 首轮 226 成本办理失败。本地两档倍率重现焦点被抢回，整改后工资和授权六项通过。 | 本仓报告及公开 CI |
| 033、028、035、032、031、225、012 | [CHNHCM-033 授予表单键盘、用途及计划关闭复验](../../verification/033-grant-form-keyboard.md) | 2026-12-03 定稿 | 两档倍率通过键盘授予、重选用途和取消。028、035 已校正。用户免除核心稿具名签收，033 执行关闭。 [后续记录](../../verification/226-cost-action-keyboard.md) | 本仓报告 |
| 409、406、316、012、028 | [CHNHCM-409 业务对象目录补列复验](../../verification/409-business-object-catalog-columns.md) | 2026-12-02 定稿 | 已补齐跨环境治理列。管理员目录登记 51 类，浏览器 7/7 通过，两处原地址按本版逐行复查。 | 本仓报告，部分原件需权限 |
| 225、223、221、220、224 | [CHNHCM-225 产品实施与分项验收](../../verification/225-payroll-product-acceptance.md) | 2026-12-02 定稿 | 许澄三种双岗试算先签收。个人固定及随标、整版资格与基准、共享对应和 C28 分项通过。4380 完成恢复演练、原账核对和新老样本原址复查。M07 确认数量交 223 继续。 | 本仓报告 |
| 212、224、408、031、032、033、223 | [CHNHCM-224 制度维护、任职授权与双日历原型复验](../../verification/224-payroll-policy-access.md) | 2026-12-02 定稿 | 212 的 10 组交互走查通过，224 最终 199 张、14 条路径、201 页 PDF 和 95 项跨图复核通过。A14 的获权计划明细、031 的办理与保存竞态及二期双日历仍待产品实施。 | 本仓报告 |
| 212、224、408 | [CHNHCM-224 薪酬原型按 408 维护合同复验](../../verification/224-payroll-maintenance-alignment.md) | 2026-12-02 定稿 | 五项维护差异已按原型复验。212 既有和专项共 19 组交互通过，224 共 208 张、15 条路径、210 页 PDF。 | 本仓报告 |
| 211、220、221、222、223、224 | [CHNHCM-224 奖金授予、持续津贴、目标来源与调薪预算复验](../../verification/224-payroll-core-decisions.md) | 2026-12-02 定稿 | 四项业务缺口均按原型样本复验。207 张图、15 条路径、209 页 PDF 和 129 组来源或金额复核通过，产品实施沿 223 阶段验收。 | 本仓报告 |
| 211、212、123、003 | [CHNHCM-212 薪酬计划时间轴整改复验](../../verification/212-compensation-plan-timeline.md) | 2026-12-02 定稿 | 普通维护只按生效记录定位；按日书签只读、期间金额与准确原采用已在专项实库和浏览器复验。两个原固定环境完成更新和业务对账。 | 本仓报告，部分原件需权限 |
| 408、213、505、201、012、316 | [CHNHCM-408 第一阶段目录维护复验](../../verification/408-catalog-maintenance-phase1-retest.md) | 2026-12-01 定稿 | 408 第一阶段三类复验通过，最后一轮完整检查未发现新增问题。 [后续记录](../../verification/408-catalog-maintenance-phase2.md) | 本仓报告，部分原件需权限 |
| 407、012 | [CHNHCM-407 第二阶段分批复评与实页复验](../../verification/407-detail-templates-phase2-retest.md) | 2026-12-01 定稿 | 六轮复评及整改后，第二阶段 30/30，累计 36/45。两个固定地址更新后复查通过。 | 本仓报告 |
| 224、220、221、222、223 | [CHNHCM-224 薪酬与工资原型修订复验](../../verification/224-payroll-prototype-revision.md) | 2026-12-01 定稿 | 框架和经办路径在明确边界内成立。修订 24 张原图、新增 11 张，共 192 张。2,080 项逐图检查、85 组跨图复算、194 页 PDF 通过。224 提交业务审阅。 | 本仓报告，部分原件需权限 |
| 221、223、012、502 | [CHNHCM-223 工资工作台列表整改复验](../../verification/223-payroll-workbench-list.md) | 2026-12-01 定稿 | 工资期名单、主兼岗、23 份任职跨页排序、金额权限与原件返回通过。4380 已交接，16 张原表摘要一致。 | 本仓报告 |
| 223、221、213、012 | [CHNHCM-223 个人工资一次保存到试算整改复验](../../verification/223-basic-pay-save-retest.md) | 2026-12-01 定稿 | 核定一次保存可直接试算。五轮复核后阶段一出口通过，旧核定及回执按现权可读，4380 已交接。 | 本仓报告 |
| 406 | [CHNHCM-406 全量详情对象调查计划整改复评](../../verification/406-detail-object-survey-rereview.md) | 2026-11-30 定稿 | 406 修订稿四项整改复评通过，采纳调查计划。全量调查待启动。 [后续记录](../../verification/406-detail-object-survey-additional-review.md) | 本仓报告 |
| 406 | [CHNHCM-406 调查计划修订与多轮复评](../../verification/406-detail-object-survey-plan-acceptance.md) | 2026-11-30 定稿 | 第三轮完整复核未发现新增主要问题，调查方法采纳。 [后续记录](../../verification/406-detail-object-survey-results.md) | 本仓报告 |
| 219、502、503、507、215、012 | [CHNHCM-219 人员详情变更日志实施整改复验](../../verification/219-personnel-change-log-implementation-retest.md) | 2026-11-30 定稿 | 两项 P1 和两项 P2 均按原场景复验通过。固定 4380 已更新，工资及制度历史样本通过复查。 | 本仓报告 |
| 219、215、216 | [CHNHCM-219 人员详情薪酬核定与统一变更日志第二轮修订核对](../../verification/219-personnel-change-log-design-second-revision.md) | 2026-11-30 定稿 | 已修订个人工资历史的取值与授权、旧表单写入及原号恢复，月薪和年薪实库基线用例通过。方案再次送审，产品实施待启动。 [后续记录](../../verification/219-personnel-change-log-implementation.md) | 本仓报告 |
| 219、215、216、502、503、505、506、403、507、012、121 | [CHNHCM-219 人员详情薪酬核定与统一变更日志方案修订核对](../../verification/219-personnel-change-log-design-revision.md) | 2026-11-30 定稿 | 首审五项意见已落实到办理、读取和验收条款。已复算调薪与撤去的当次金额，并通过两项 M01 实库基线用例。修订稿已送复审，产品实施待启动。 [后续记录](../../verification/219-personnel-change-log-design-rereview.md) | 本仓报告 |
| 219、012、121、215 | [CHNHCM-219 薪酬页生效期间字段复验](../../verification/219-pay-effective-period-label.md) | 2026-11-30 定稿 | 月薪和年薪核定的起止范围显示为「生效期间」。4380 两类账号从名录及样本链接复核通过。 [后续记录](../../verification/219-personnel-change-log-implementation-review.md) | 本仓报告 |
| 137、134、014 | [CHNHCM-137 项目技能 CI 与规范入口复验](../../verification/137-project-skill-ci.md) | 2026-11-30 定稿 | 纯技能说明进入文档检查，配套脚本和可执行入口仍触发全量。验收交接和现行薪酬规格均可从公开入口定位。 [后续记录](../../verification/137-candidate-modes-and-handover.md) | 本仓报告 |
| 137 | [CHNHCM-137 PR 54 集成分片超时复验](../../verification/137-pr54-integration-shard-timings.md) | 2026-11-30 定稿 | 两次超时已定位到累计包耗时。校准后完整清单无遗漏、重复或空片。 [后续记录](../../verification/137-pr54-full-integration-capacity.md) | 本仓报告及公开 CI |
| 137、014、017、134、005 | [CHNHCM-137 候选选测与运行指南多轮复评](../../verification/137-candidate-multiround-review.md) | 2026-11-30 定稿 | 文档和受测输入的误判已复验，预检与正式选测读取同一候选，运行入口和历史章节可定位。 [后续记录](../../verification/137-pr54-integration-shard-timings.md) | 本仓报告 |
| 137、017、134、014 | [CHNHCM-137 候选文件模式与验收入口复验](../../verification/137-candidate-modes-and-handover.md) | 2026-11-30 定稿 | 两种 Git 执行位反例均已通过，4490 与原 4390 的责任可区分，仓内受限报告章节可查回。 [后续记录](../../verification/137-candidate-multiround-review.md) | 本仓报告 |
| 316、120、128、026、202、505、317、313、401、403、506、507 | [CHNHCM-316 日期、修订与原采用复评](../../verification/316-dates-and-original-adoption.md) | 2026-11-29 定稿 | 四项采纳及履职补录整改已实测并更新固定 4386。办理所需的岗位和实际日期可独立登记，辅助资料按需引用，满编差额和原修订可查。一次性要求按事项发生日、持续条件按适用期间的通用标准已采纳。 | 本仓报告，部分原件需权限 |
| 308、310 | [CHNHCM-308 重选职务菜单后的搜索草稿复验](../../verification/308-staffing-menu-search-draft.md) | 2026-11-29 定稿 | 首次 CI 丢失职务搜索编码。复现并修复同址菜单重入时的草稿覆盖，降速重现流程连续 12 轮通过，7 项浏览器专项通过。 | 本仓报告及公开 CI |
| 217、215、216、211、025 | [CHNHCM-217 员工基本年薪核定方案修订核对](../../verification/217-assignment-pay-design-revision.md) | 2026-11-29 定稿 | 首轮五项意见已进入办理规则及验收样本。已独立复算月薪、两种目标参考额与时间轴边界。修订稿待复审，产品实施尚未启动。 | 本仓报告 |
| 128、316 | [CHNHCM-128 审计与地址修订的旧库升级复验](../../verification/128-audit-address-upgrade.md) | 2026-11-29 定稿 | 先装审计的库只补 00065，连续 00065 库追加 00066。六项升级准入和五项 DB/API 回归通过，原账本、审计及地址修订保留。 | 本仓报告 |
| 027、028、029、012、137 | [CHNHCM-027 开户回执、账号返回和业务单元更正的 PR 复验](../../verification/027-pr-account-return-and-lifecycle.md) | 2026-11-29 定稿 | 开户回执绑定原身份，账号返回原查询，更正前核对所选记录。三个正式用例共六次通过。 | 本仓报告，部分原件需权限 |
| 027、028、029、142、214、215 | [CHNHCM-027 安全管理与任期基本月薪合流复验](../../verification/027-main-00063-00064.md) | 2026-11-29 定稿 | 00063 与 00064 在两种 4627 旧版合流，原 18 份安全管理回执保留。 | 本仓报告，部分原件需权限 |
| 002、004、025、214、216、505 | [CHNHCM-004 领域、接口与历史保护复验](../../verification/004-domain-contracts-and-replay.md) | 2026-11-29 定稿 | 定薪提交与查回、住址上级换版、旧库合流和浏览器两轮复验通过。旧事件退出条件经规范走查。 | 本仓报告 |
| 317、316、505 | [CHNHCM-317 个人资料地址类型主线容量复验](../../verification/317-main-address-types.md) | 2026-11-28 定稿 | 合并候选整页办理超限。批量读取后两轮通过，最终 20 并发保留、改选 P95 为 1383.20、1321.42 毫秒，3200 次 HTTP 零失败。 | 本仓报告及公开 CI |
| 210、211、212、012、003 | [CHNHCM-210 薪酬列表、按日来源及当日样本复验](../../verification/210-compensation-list-retest.md) | 2026-11-28 定稿 | 两个薪酬菜单的 15 项浏览器场景通过，短屏列恢复和来源按日返回均已复验。4521 七个对象的原件、回执和按日资料一致，人工签收另记。 [后续记录](../../verification/210-compensation-default-port.md) | 本仓报告 |
| 142、012、023、121、210、212、405 | [CHNHCM-142 桌面旧视口清理实施与复验](../../verification/142-retired-desktop-conditions.md) | 2026-11-28 定稿 | 移除薪酬原型及两份脚本的旧视口入口。标准桌面、原生 200%、九组参数反例及正式菜单四项复验通过，历史原件可追溯。 [后续记录](../../verification/142-main-sync.md) | 本仓报告 |
| 142、012、317、137 | [CHNHCM-142 主线同步及日期键盘复验](../../verification/142-main-sync.md) | 2026-11-28 定稿 | 修复共享日期条的延迟焦点回移。八项正式菜单同组复验通过，4490 读者核对地点键盘换日与历史返回。 | 本仓报告，部分原件需权限 |
| 029、028、012 | [CHNHCM-029 安全管理列表、详情与变更日志复核](../../verification/029-security-layout-recheck.md) | 2026-11-28 定稿 | 修复后可从已建立版本的日志核对准确新值。三类目录、历史、焦点和 4627 原样例通过。 | 本仓报告，部分原件需权限 |
| 029、028、012 | [CHNHCM-029 授权页面评审与实施复验](../../verification/029-grant-management-experience.md) | 2026-11-28 定稿 | 验证逐份撤销、角色换版、引用限制和查询返回。4627 三个账号的授权及管理记录摘要一致。 | 本仓报告，部分原件需权限 |
| 027、137、206 | [CHNHCM-027 法律实体变更日志筛选的 PR 复验](../../verification/027-pr-legal-entity-filter.md) | 2026-11-28 定稿 | 原鼠标流程与修订后的键盘流程分别完成三遍真实办理。 | 本仓报告，部分原件需权限 |
| 027、028、029、137 | [CHNHCM-027 策略版本状态的 PR 复验](../../verification/027-policy-version-pr-retest.md) | 2026-11-28 定稿 | 目标详情按策略名称、版本和状态逐项匹配，隔离库同一用例重复两遍通过。 | 本仓报告，部分原件需权限 |
| 027、028、029、142、137 | [CHNHCM-027 安全管理旧库与主线迁移合流复验](../../verification/027-main-00064-convergence.md) | 2026-11-28 定稿 | 完整旧库可前向升级并重试。原回执和逐份授权保留。4627 原卷更新后的管理与只读入口符合当前权限。 | 本仓报告，部分原件需权限 |
| 405、502、507、012、119 | [CHNHCM-405 人员名录整改问题记录、评审及复验](../../verification/405-personnel-directory.md) | 2026-11-27 定稿 | 人员名录七项问题复验通过。4496 原库保留原人员、办理和回执，并补验五级部门、在任及未来样本。实测业务日为 2026-11-27。 [后续记录](../../verification/405-list-standards-review.md) | 本仓报告，部分原件需权限 |
| 404、507、012、137 | [CHNHCM-404 PR #30 浏览器首败复验与 4496 更新](../../verification/404-pr30-browser-recheck.md) | 2026-11-27 定稿 | PR #30 远程首轮 4 项失败。修复后本地 5 项前置、8 项 Chromium 业务用例通过，4496 已更新。远程终验另查 PR。 | 本仓报告及公开 CI |
| 140、004、013、026、120、201、207、014 | [CHNHCM-140 地点与法律实体删除回执验证及计划交接](../../verification/140-history-receipt-closeout.md) | 2026-11-27 定稿 | 地点和法律实体的删除回执首轮均指错记录，修复后两对象、原号查回、升级前原件和 4490 菜单复验通过。原有回执按原样保留。 | 本仓报告，部分原件需权限 |
| 025、005、313、315 | [CHNHCM-025 岗位核编旧接口退出与历史查回复验](../../verification/025-position-quota-interface-retirement.md) | 2026-11-27 定稿 | 岗位核编旧地址返回 404，两版备份升级后可查原回执，4386 原表对账通过。仅验该接口及实际调用链。 | 本仓报告，部分原件需权限 |
| 004、002、025、313、505 | [CHNHCM-004 架构、技术栈与数据归属整改复验](../../verification/004-architecture-review-remediation.md) | 2026-11-27 定稿 | 越界 SQL 反例、录用与核编接口、七张架构图已复验。远期招聘需求和交接能力未在本批验收。 [后续记录](../../verification/004-domain-contracts-and-replay.md) | 本仓报告 |
| 012、123、500、502、507、510 | [CHNHCM-510 人员页面整改实施与实页复验](../../verification/510-personnel-page-remediation-implementation.md) | 2026-11-26 定稿 | 500 的 20 项页面问题逐项复验，4386 原 131 表对账相符。本地全量曾中断，按影响补验，后续固定版本已核对全量 CI 的产品输入。 [后续记录](../../verification/012-desktop-page-acceptance.md) | 本仓报告，部分原件需权限 |
| 404、400、401、402、403、500、137 | [CHNHCM-404 主线同步后直接入职复评](../../verification/404-main-sync-reassessment.md) | 2026-11-26 定稿 | 主线合入后 8 个实库根及 3 个首单页面场景复验，覆盖暂停竞争和旧岗升级，4496 原卷更新留给后续签收。 [后续记录](../../verification/404-4496-acceptance.md) | 本仓报告及公开 CI |
| 012、023、121、124、308、310、312、315、402、500、501、502、505、507 | [CHNHCM-012 桌面页面验收范围调整](../../verification/012-desktop-page-acceptance.md) | 2026-11-26 定稿 | 桌面和缩放调整后按用例名去重有 47 项实测通过。678 项为收集清单，全套浏览器及远程 CI 未运行。 [后续记录](../../verification/012-standard-desktop-validation.md) | 本仓报告及公开 CI |
| 012、403、500、506、507、508、509 | [CHNHCM-509 在职变动、结束与再聘产品修复验证](../../verification/509-t04-remediation-implementation.md) | 2026-11-25 定稿 | 27 项在职、结束与再聘整改完成验证，49 项实库回归及 4386 原库对账通过，原生 400% 未测。 | 本仓报告，部分原件需权限 |
| 403、500、506、507、508 | [CHNHCM-508 人员职务信息修复实施验证](../../verification/508-job-information-implementation.md) | 2026-11-25 定稿 | 六项职务信息反例完成修复，末轮 136 项菜单通过，固定 f 的 29 张表对账一致。首轮失败保留，原生 400% 未测。 | 本仓报告，部分原件需权限 |
| 140、004、013、201、207 | [CHNHCM-140 阶段评审修复与复验](../../verification/140-module-cohesion-review-fixes.md) | 2026-11-22 定稿 | SQL 归属漏报、误报及成对删除缺名称已复现修复，实库及窄屏名称专项通过，未验全量和容量。 [后续记录](../../verification/140-history-receipt-closeout.md) | 本仓报告，部分原件需权限 |
| 302、132、133、125、300、301 | [CHNHCM-302 详情导航位置与响应整改记录](../../verification/302-detail-navigation.md) | 2026-11-15 定稿 | 详情导航位置与授权统计通过 5 项定向实库及合并后 10 项浏览器，543 至 551 ms 仅为诊断观察。 | 本仓报告，部分原件需权限 |
| 133、012、023、114、131 | [CHNHCM-133 列表返回定位提示收敛](../../verification/133-list-return-notice.md) | 2026-11-14 定稿 | 列表返回定位和跨页勾选完成定向复验，首轮 35 项有 2 项脚本失败，未扩至容量验收。 | 本仓仅有摘要，原件需权限 |
| 133、012、023、300、301、005 | [CHNHCM-133 列表返回定位与最新main同步](../../verification/133-list-return-main-sync.md) | 2026-11-14 定稿 | 同步主线后 17 个受影响列表返回场景同轮通过。首次资源对比失败保留，本轮只验直接影响范围。 | 本仓仅有摘要，原件需权限 |
| 134、133 | [CHNHCM-134 远程CI生成物首失败与修复](../../verification/134-ci-generated-models.md) | 2026-11-13 定稿 | 远端生成差异首败已保留，本地再生成及受影响 Go 包通过，远程完整结果须查修复提交。 | 本仓仅有摘要，原件需权限 |
| 133、132、125 | [客户实库案例](../../verification/133-property-rename.md) | 2026-11-13 定稿 | 部门更名、历史及并发引用通过定向复验，恢复副本可查原回执。初轮实库失败保留，未新增容量结果。 | 本仓仅有摘要，原件需权限 |
| 133、132、129、125 | [CHNHCM-133 BU覆盖变化预览整改](../../verification/133-bu-coverage-preview.md) | 2026-11-13 定稿 | BU 覆盖变化预览通过分轮实库和 41 项受影响页面验证，原 948 次 503 保留，未扩大到全企业存储诊断。 | 本仓仅有摘要，原件需权限 |
| 131、120、125 | [CHNHCM-131 T01完成情况评审与验证](../../verification/131-t01-completion-review.md) | 2026-11-09 定稿 | T01 受测输入一致，14 个专项根共 73 项通过，补齐文档导航后检查通过，后续阶段和容量另验。 | 本仓仅有摘要，原件需权限 |
| 131、120、125、130 | [CHNHCM-131 T00完整性问题修复与复核](../../verification/131-t00-integrity-fix.md) | 2026-11-09 定稿 | 数组维度和下标漏检已复现，修复后 R01 通过复核，保留初版 DDL 失败及中断，T00 其他条件另验。 | 本仓仅有摘要，原件需权限 |
| 131、120、125、130 | [CHNHCM-131 T00完成情况评审与复核](../../verification/131-t00-completion-review.md) | 2026-11-09 定稿 | 原型四项测试可复跑，但二维数组反例两次重现漏拒绝，完整性 P1 重新打开，当轮未准进入 T01。 [后续记录](../../verification/131-t00-integrity-fix.md) | 本仓仅有摘要，原件需权限 |
| 116、119、120、121 | [CHNHCM-116 R5多轮评审与修复](../../verification/116-r5-multiround-review.md) | 2026-11-06 定稿 | 引用标签授权、关系补丁及表单回归分批完成。实库曾超过 4 秒上界，后续三次通过，原超时保留。 | 本仓报告，部分原件需权限 |
| 116、119、120、121 | [CHNHCM-116 R5关系候选与日志筛选授权复修](../../verification/116-r5-authorization-followup.md) | 2026-11-06 定稿 | 候选缓存和日志字段权反例完成修复，37 项与 28 项按不同输入分批复验，完整实库及容量未重跑。 | 本仓报告，部分原件需权限 |
| 116、119、120、121、023 | [CHNHCM-116 R5授权与根部门创建评审修复](../../verification/116-r5-review-fixes.md) | 2026-11-05 定稿 | 旧状态泄出和根部门创建遭拒两个反例修复，最终 29 项与 5 项分批复验，未重跑完整 205 项。 | 本仓报告，部分原件需权限 |
| 116、119、120、121 | [CHNHCM-116 R4实施评审修复与补验](../../verification/116-r4-implementation-review-fixes.md) | 2026-11-05 定稿 | 删除摘要投影及管理 BU 筛选反例修复后定向实库通过，整轮曾有一次守卫超时，原日志无法定因。 | 本仓报告，部分原件需权限 |
| 116、120、121、013 | [CHNHCM-116 R4守卫预算诊断与收尾复核](../../verification/116-r4-guard-budget-closeout.md) | 2026-11-05 定稿 | 同基线复现 4.226 秒守卫请求，延迟反例用于验证对象锁阶段的修复，原首败缺逐段计时，R6 容量未验。 | 本仓报告，部分原件需权限 |
| 116、120、121、023 | [CHNHCM-116 R3退出失败后草稿保护评审修复](../../verification/116-r3-review-fixes.md) | 2026-11-05 定稿 | 退出返回 503 后的取消与关闭保护失效已复现并修复，三类 BU 表单定向复验，原整套结果属修复前基线。 | 本仓报告，部分原件需权限 |
| 116、120、121 | [CHNHCM-116 R1资料与引用比较评审修复](../../verification/116-r1-review-fixes.md) | 2026-11-05 定稿 | R1 引用比较夹具先复现错误，修正后三类独立预期通过，未重跑数据库或浏览器。 | 本仓报告，部分原件需权限 |
| 122、011、012、013、023 | [CHNHCM-122 实施评审修复与补验](../../verification/122-operation-summary-review-fixes.md) | 2026-11-04 定稿 | 三项评审问题及日期空导航补验完成，实库专项和末轮 19 项浏览器通过，前四轮失败保留。 | 本仓报告，部分原件需权限 |
| 104、011、012、013、017、023 | [CHNHCM-104 分类单组字段优化验证](../../verification/104-classification-single-fields.md) | 2026-11-04 定稿 | 分类单组字段及部分读权、撤写权通过 39 项定向浏览器验证，未重跑此前 61 项。 | 本仓报告，部分原件需权限 |
| 104、011、012、013、017、023 | [CHNHCM-104 分类直接编辑整改验证](../../verification/104-classification-direct-edit.md) | 2026-11-04 定稿 | 分类直接编辑、动态权限及恢复有 61 个去重参数分批通过，最后一项旧断言单独复验，未跑完整套件。 | 本仓报告，部分原件需权限 |
| 110、111、112、012、013、017、023、025 | [CHNHCM-111 不必要限制与防御性设计清理](../../verification/111-defensive-design-cleanup.md) | 2026-11-03 定稿 | 前端构建与运行配置已分开，覆盖值冲突时构建通过，未执行完整缩放及实库业务验证。 | 本仓报告，部分原件需权限 |
| 111、112、013、017 | [CHNHCM-111 移除缺密钥列表阻断](../../verification/111-datagrid-pro-unblock.md) | 2026-11-03 定稿 | 移除缺密钥挂载阻断后 6 项返回钩子复验通过，真实鉴权和无水印运行未验。 | 本仓报告，部分原件需权限 |
| 111、005、017、012 | [Community完整CI运行与返回上下文补验](../../verification/111-ci-browser-budget.md) | 2026-11-03 定稿 | PR 浏览器原轮取消。本地修正异步前置后连续三轮共 6 项通过，原远程失败缺最终堆栈。 | 本仓报告，部分原件需权限 |
| 111、026、021、023、017、110、113 | [a/b列表、日期与启停合并复核](../../verification/111-a-b-integration.md) | 2026-11-03 定稿 | 列表、日期与启停合并后，154 项整轮通过，焦点断言修订后单项补验，远程结果按对应提交查证。 | 本仓报告，部分原件需权限 |
| 026、012、013、100 | [CHNHCM-026 日期格式统一验证](../../verification/026-date-display-and-input-format.md) | 2026-11-03 定稿 | 日期格式首轮浏览器 137 项有 1 项失败，修复后定向 8 项通过，其余沿用同输入结果。原生缩放未重跑。 | 本仓报告，部分原件需权限 |
| 021、023、026、105 | [发布前浏览器位置冲突补验](../../verification/021-publication-browser-conflict.md) | 2026-11-03 定稿 | 远程首轮 137 项有 1 项失败，本地两个确定冲突参数通过。该轮未重跑完整套件。 | 本仓报告，部分原件需权限 |
| 108、011、012、013、023、101、103、104、105、107 | [CHNHCM-108 M02维护改造多轮复核记录](../../verification/108-maintenance-consistency-review.md) | 2026-11-02 定稿 | 四轮发现已修复，11 个实库接口函数定向通过，未重跑完整数据库或容量。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、014、017、020、023、024、025 | [CHNHCM-020 T06独立评审与修复](../../verification/020-redate-independent-review.md) | 2026-11-02 定稿 | T06 独立评审发现两项 P2，修复后本轮定向复验 9 条 Chromium 用例，其他未改场景沿用原证据。 | 本仓报告，部分原件需权限 |
| 100、012 | [CHNHCM-100 原生缩放截图修复与补采验证](../../verification/100-ui-baseline-capture-fix.md) | 2026-11-01 定稿 | 修复原生缩放采图后补采 12 张完整视口图，400% 列表零高仍保留为页面问题。 [后续记录](../../verification/100-ui-experience-improvement.md) | 本仓报告，部分原件需权限 |
| 100、017 | [CHNHCM-100 运行隔离评审修复验证](../../verification/100-runtime-review-fixes.md) | 2026-11-01 定稿 | 不同地址监听及跨目录准备的两项反例修复后，17 项运行测试和 4 项跨目录测试通过，双树联运行未验。 | 本仓报告，部分原件需权限 |
| 010、012、013、017、021、023 | [CHNHCM-021 T04评审修复与复测](../../verification/021-lifecycle-review-fixes.md) | 2026-11-01 定稿 | 两项启停评审问题完成修复和回归，首轮数据库取消夹具竞态已留证，其他维护动作未验。 | 本仓报告，部分原件需权限 |
| 010、011、013、017、020、023 | [CHNHCM-020 T05评审修复与复测](../../verification/020-delete-review-fixes.md) | 2026-11-01 定稿 | 终态信息泄出反例已复现并修复，提交前取消、超时和约束失败已验，完整网络故障矩阵未执行。 | 本仓报告，部分原件需权限 |
| 010、012、013、023 | [CHNHCM-012 记录表单一致性调查与修复验证](../../verification/012-record-form-consistency.md) | 2026-11-01 定稿 | 表单外观差异已复现，新增及更正表单和受影响浏览器旅程已复验，未重跑独立数据库专项。 | 本仓报告，部分原件需权限 |
| 012、017、023 | [CHNHCM-012 PR浏览器滚动采样修正](../../verification/012-pr-scroll-test.md) | 2026-11-01 定稿 | PR 滚动采样首败复现，修正采样前置后专项连续三次通过，未在本地重跑完整浏览器。 | 本仓报告，部分原件需权限 |
| 004、010、011、012、013、017、023 | [CHNHCM-011 组织名称规则实施复测](../../verification/011-organization-name-policy.md) | 2026-11-01 定稿 | 创建、新增和普通更正的名称规则及相关页面通过复测，未作全部字形或外部交换合规验收。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、017、018 | [CHNHCM-018 多轮独立评审与修复验证](../../verification/018-multiround-review.md) | 2026-10-31 定稿 | 八轮独立评审完成，原有浏览器首败留存，修复后实库 11 项通过。权限时序另由受控注入和实库夹具验证。 | 本仓报告 |
| 010、011、012、013、017、018 | [CHNHCM-018 全面评审修复与复测](../../verification/018-comprehensive-review-fixes.md) | 2026-10-31 定稿 | BU 创建和查询修复后，9 项实库测试及 13 项浏览器测试通过，范围限当前切片和本地 Chromium。 | 本仓报告 |

<a id="evidence-review"></a>

### 方案评审

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 329、330、324、325、328、327、321、320、003、005、137 | [工资第四批整组核算取证与验收](../../verification/328-payroll-batch4.md) | 2026-12-25 草稿 | 正在核实原件与独立预期。 | 本仓报告 |
| 328、327、321、320、003、005、137 | [工资第四批实施计划核查](../../verification/328-payroll-batch4-plan-review.md) | 2026-12-25 定稿 | 328 推进计划及新会话入口首轮独评通过，文档检查通过。第四批产品实施与验收尚未开始。 | 本仓报告 |
| 321、320、413、414、003 | [CHNHCM-321 第三批任职与参缴方案独评](../../verification/321-regular-contribution-plan-review.md) | 2026-12-16 定稿 | 初案四轮，主体选择和申报增量再评三轮。七轮六重九普均独立核销，末两轮无重大，528e3c90 整版通过。 | 本仓报告 |
| 321、005 | [CHNHCM-321 后续实施分工及第三批方案评审](../../verification/321-payroll-delivery-plan-review.md) | 2026-12-15 定稿 | 321 改进方案、005 专项分工及原单模板实施后独评通过。预检初次遇换版，固定版本复验通过。D、B 职责不变，未启动第三批产品实施。 | 本仓报告，部分原件需权限 |
| 321、401、403、501、503、003 | [CHNHCM-321 第二批首次登记与直接首聘验证及独评](../../verification/321-m04-first-hire-bootstrap-review.md) | 2026-12-15 定稿 | 第 1 轮发现重大、普通各一项，修订并独立复核关闭。第 2、3 轮整版均无新增发现，方案通过。双档首聘完成，实施后 E 整版三轮通过。 | 本仓报告 |
| 321、324、325、003、320 | [321 第三批联合规格独立评审](../../verification/321-batch3-joint-review.md) | 2026-12-15 定稿 | 联合方案三轮，首轮四项普通、第二轮一项普通均已独立核销，末两轮无重大，第三轮整版通过。产品、原址和容量未验。 | 本仓报告，部分原件需权限 |
| 149、150、320、321、003 | [149、150 多期累计与参缴容量方案独立评审](../../verification/149-150-regular-pay-capacity-plan-review.md) | 2026-12-15 定稿 | 三范围方案各三轮无重大，七项普通均独立核销，同版整验通过。 | 本仓报告 |
| 044、045、321、322、323、003 | [首薪准备与资格覆盖方案独立评审](../../verification/044-first-payroll-plan-review.md) | 2026-12-15 定稿 | 方案三轮。首轮重大一项、普通四项，第二轮普通三项，均独立复核关闭。第三轮无新增，连续两轮无重大。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 工资工作台与一次输入实施后独评](../../verification/042-043-input-workbench-implementation-review.md) | 2026-12-14 定稿 | 第 9 轮含补充复核共 0 重大、5 普通，R73 至 R77 已独立核销。第 8、9 轮连续无重大，整版独评退出。正式预检与远端门禁另核。 | 本仓报告 |
| 229、230、321 | [CHNHCM-229／230 工资规则与一次计薪输入方案独评](../../verification/229-230-payroll-input-batch2-plan-review.md) | 2026-12-13 定稿 | 原六轮重大 17 项、普通 15 项。个人费用归属增补四轮重大 4 项、普通 2 项。月份判等和来源增补五轮重大 7 项、普通 2 项。联算同人判定和详情增补四轮重大 2 项、普通 3 项。一次输入计量单位及普通实例增补五轮重大 3 项、普通 7 项。多份原额覆盖增补三轮重大 1 项、普通 4 项。在任判定消费增补四轮重大 3 项、普通 4 项。旧作用段增补四轮重大 4 项、普通 4 项。各自均已独立复核，末两轮均无重大。 | 本仓报告 |
| 520、032、028、519、321 | [CHNHCM-520 计薪输入授权评审与验证记录](../../verification/520-payroll-input-access.md) | 2026-12-12 定稿 | 方案与实施分别满足独立评审退出条件。F 提供方和安全管理本地实库及 Chromium 验证通过；消费者与联合验收另记。 | 本仓报告 |
| 321、320、411、412、003 | [CHNHCM-321 第 2 批假勤与福利来源方案独评](../../verification/321-batch2-worktime-benefit-plan-review.md) | 2026-12-12 定稿 | 五轮首次发现重大 8 项、普通 11 项，逐项独立复核关闭。第 4、5 轮连续无重大，第 5 轮无新发现，方案满足独评退出条件交 D 核。不含产品实测。 | 本仓报告 |
| 321、322、323、003 | [CHNHCM-321 第 2 批联合方案独立评审](../../verification/321-batch2-coordination-review.md) | 2026-12-12 定稿 | 三轮独立评审，发现的重大三项、普通五项均完成独立复核，末两轮无重大，联合方案采纳。 | 本仓报告 |
| 147、148、321、322、323、003 | [147、148 大批计薪输入与去重方案独立评审](../../verification/147-148-payroll-bulk-input-plan-review.md) | 2026-12-12 定稿 | 四轮独评关闭 9 项重大、5 项普通问题，末两轮无重大，#162 方案达到 003 退出条件。 | 本仓报告 |
| 042、043、230、321、322、323 | [CHNHCM-042／043 一次输入单位增补方案独立评审](../../verification/042-043-input-workbench-unit-review.md) | 2026-12-12 定稿 | 第 6.1 至 6.3 节、第 6.4 节及其空白样本边界调整各三轮独立方案评审完成。各自末两轮无重大，全部发现均已整改并独立复核。 | 本仓报告 |
| 042、043、229、230、321、322、323 | [CHNHCM-042／043 工资规则来源选择及基准还原增补方案独评](../../verification/042-043-input-workbench-source-review.md) | 2026-12-12 定稿 | 增补方案独评三轮，首轮 1 重大、3 普通均已整改复核，最近两轮无重大。 | 本仓报告 |
| 042、043、321 | [CHNHCM-042／043 一次计薪输入与原行返回方案独评](../../verification/042-043-input-workbench-review.md) | 2026-12-12 定稿 | 两项重大、三项普通整改经独立复核，最后连续两轮无重大。 | 本仓报告，部分原件需权限 |
| 042、043、230、321、322、323、520 | [CHNHCM-043 同一项目多份覆盖对象方案独立评审](../../verification/042-043-input-workbench-override-review.md) | 2026-12-12 定稿 | 三轮完整评审共 1 重大、6 普通，均经整改及独立复核，末两轮连续无重大。 | 本仓报告 |
| 519、032、028、221、225、319、321 | [CHNHCM-519 321 第 1 批 F 薪资组授权评审与复验](../../verification/519-payroll-group-access.md) | 2026-12-11 定稿 | 方案和实施后各三轮均达标，基线实库 3/3。两次测试夹具首败保留，修后两档撤权 403、失读 404、试算及正式应付零新增。C 组合联验和正式门禁另在原单跟踪。 | 本仓报告 |
| 321、320、506、403、003 | [CHNHCM-321 第 1 批 M04 任期来源方案独评](../../verification/321-m04-assignment-source-plan-review.md) | 2026-12-11 定稿 | 方案独评三轮，先后发现重大 2 项、普通 5 项，全部独立复核关闭，末两轮无重大；不包含产品实测。 [后续记录](../../verification/321-m04-assignment-source.md) | 本仓报告 |
| 228、221、215、216、321 | [CHNHCM-228 逐人项目资格与日历试算方案评审](../../verification/228-element-eligibility-plan-review.md) | 2026-12-11 定稿 | 三轮共两项重大、四项普通均经独立复核关闭，最后连续两轮无重大。 | 本仓报告 |
| 040、041、320、321 | [321 第 1 批 A 薪资组入口评审与验证](../../verification/040-041-pay-group-entry-batch1.md) | 2026-12-11 定稿 | 方案三轮、实施七轮，分别连续末两轮无重大，实施 I1–I10 独立销项。A 桌面与原生放大实证已登记，C 联验和主线放行另记。 | 本仓报告，部分原件需权限 |
| 321、320、015、003、014、144、221 | [CHNHCM-321 薪资组更名与薪酬术语对照评审](../../verification/321-payroll-naming-review.md) | 2026-12-09 定稿 | 方案通过四轮独立评审。首次重大 2 项、普通 10 项均已关闭，最后连续两轮无重大。薪资组为现行首选名，其余候选随所在批次双规格评审。 文档交付独立审查三轮，首次重大 0、普通 1，已整改并独立复核。 | 本仓报告 |
| 321、320、003、005、014、015、213 | [CHNHCM-321 每批分支规格、最新 PeopleSoft 与办理必要性评审](../../verification/321-payroll-batch-specifications-review.md) | 2026-12-09 定稿 | 各批分支两份规格、最新 PeopleSoft 对照与必要办理要求通过三轮方案评审。重大 2 项、普通 2 项均已修复并独立复核，最后连续两轮无重大。十批新增业务待启动。 [后续记录](../../verification/321-payroll-naming-review.md) | 本仓报告 |
| 321、320、003、005、015、223、319、514 | [CHNHCM-321 大陆薪酬十批路线图与设计前对标评审](../../verification/321-mainland-payroll-roadmap-review.md) | 2026-12-09 定稿 | 320 设计前对标及命名规则与 321 十批路线图通过三轮方案评审。重大 1 项、普通 6 项均已修复并独立复核，连续两轮无重大。十批新增业务待启动。 [后续记录](../../verification/321-payroll-batch-specifications-review.md) | 本仓报告 |
| 320、003 | [CHNHCM-320 大陆薪酬对标的实物复核与独立评审](../../verification/320-mainland-payroll-review.md) | 2026-12-09 定稿 | 三轮方案独评，首发重大 1、普通 8，全部经独立复核关闭，末两轮无重大。九个本机组件为只读观察，三场景原型已复查。 | 本仓报告，部分原件需权限 |
| 319、211、215、216、221 | [CHNHCM-319 薪酬产品分批交付与独立评审](../../verification/319-pay-domain-delivery.md) | 2026-12-09 定稿 | 三轮独评均无重大。两项普通问题经修订独立复核关闭；末轮 65,536 组资格判断与独立预期一致。 | 本仓报告 |
| 319、144、146、223 | [CHNHCM-319 HR 服务移交、定薪与统计方案独立评审](../../verification/319-hr-service-transfer-plan-review.md) | 2026-12-09 定稿 | 三轮方案独评，首次发现重大一项、普通四项，全部经修复和独立复核关闭，最后连续两轮无重大。产品实施待启动。 [后续记录](../../verification/319-branch-dispatch.md) | 本仓报告 |
| 144、146、118、120、121、223、507、512 | [CHNHCM-144 业务管理单元与HR管理范围规范交付核对](../../verification/144-hr-management-area-delivery.md) | 2026-12-08 定稿 | 规范文档交付通过四轮独立评审。两项重大和五项普通问题已闭环。末两轮连续无重大。HR 服务与部门继承按目标规则另行实施。 | 本仓报告 |
| 316、015、118、506、035、221 | [CHNHCM-316 部门、业务管理单元与HR管理范围的规范及架构评估](../../verification/316-management-scope-architecture-assessment.md) | 2026-12-07 定稿 | 建议把归属建模准则归入 316，HR 服务目录和实际归属分别归 M02、M04。144 尚属独立候选，工资按组查询、试算已有证据，按组封存与发布另属建议。 [后续记录](../../verification/144-current-contract-alignment.md) | 本仓报告，部分原件需权限 |
| 146、144、117、118、119、120、121、035、506 | [CHNHCM-146 部门管理归属与 144 整改核对](../../verification/146-department-and-hr-scope-review.md) | 2026-12-07 定稿 | 动态沿用上级或独立指定且排除全部祖先，分别核对传播与冲突；144 四项审查问题已有明确合同预期。此次为文档修订。 [后续记录](../../verification/144-hr-management-area-delivery.md) | 本仓报告 |
| 144、316、015、118、403、506、028、032、035、036、221、223 | [CHNHCM-144 管理归属业务规则与现行合同对齐记录](../../verification/144-current-contract-alignment.md) | 2026-12-07 定稿 | 144 与现行分域合同对齐。目录、工作关系、任职例外、制度采用和当前授权各有唯一责任方。 [后续记录](../../verification/146-department-and-hr-scope-review.md) | 本仓报告 |
| 004、517 | [CHNHCM-517 同步主线后的 JSONB 整改方案评审](../../verification/517-jsonb-post-main-review.md) | 2026-12-04 定稿 | 已补齐 5 个调薪字段，修正证件姓名、档案来源以及授权范围的升级及启动条件。131 列均待整改，逐列授权为零。 | 本仓报告 |
| 144、015、011、118、035、506 | [CHNHCM-144 业务术语与管理归属规则核对](../../verification/144-hr-management-scope-review.md) | 2026-12-04 定稿 | 两种管理维度能独立变更。目录、实际归属和经办授予有各自的唯一事实来源。 [后续记录](../../verification/144-current-contract-alignment.md) | 本仓报告 |
| 036、028、032、034、035、221、225 | [CHNHCM-036 工资核算员按组授权实施方案评审](../../verification/036-payroll-group-authorization-plan-review.md) | 2026-12-04 定稿 | 六轮方案评审通过，产品实施尚未启动。既有 225 全权合计首跑缺失，同版本两次复验通过，原因待定位。 | 本仓报告 |
| 143、125、120、114 | [CHNHCM-143 实施方案评审](../../verification/143-capacity-plan-review.md) | 2026-12-03 定稿 | 两轮复核后方案通过，转实施，125 容量 P1 继续计入。 | 本仓报告 |
| 513、123、212、215、313 | [CHNHCM-513 生效日期与办理目标整改实施方案评审](../../verification/513-implementation-plan-review.md) | 2026-12-02 定稿 | 前三轮退回项已修订，第四轮未发现新增方案问题。十项实施方案通过，产品整改待启动。 | 本仓报告 |
| 409、316、406、028 | [CHNHCM-409 业务对象目录方案评审](../../verification/409-business-object-catalog-review.md) | 2026-12-02 定稿 | 采纳修订后的方案，可开始实施。 [后续记录](../../verification/409-business-object-catalog.md) | 本仓报告 |
| 225、223、221、224、316 | [CHNHCM-225 双任职双日历与个人待遇实施方案评审](../../verification/225-two-calendar-plan-review.md) | 2026-12-02 定稿 | 四轮方案评审通过。双岗首验、并行待遇和共享映射各有签收条件，产品执行待启动。 | 本仓报告 |
| 224、211、220、221、222、223 | [CHNHCM-224 薪酬管理原型的架构与功能对标评审](../../verification/224-compensation-management-review.md) | 2026-12-02 定稿 | 制度、个人核定和工资采用的责任清楚。年度奖金主路径有授予状态冲突，按人持续津贴、奖金目标来源、周期调薪预算计量尚缺可验收的决定。市场定位、经理规划和员工薪酬沟通与套件有差距。 [后续记录](../../verification/224-payroll-core-decisions.md) | 本仓报告 |
| 035、034、032、028、031、033、013 | [CHNHCM-035 角色与数据范围方案走读](../../verification/035-authorization-scope-design-review.md) | 2026-12-02 定稿 | 修订方案能分别表达角色、个人实际范围与业务归属变化，调薪反例可按同一任职和计划核对。 | 本仓报告 |
| 408、201、505、213、316 | [CHNHCM-408 分阶段维护方案评审](../../verification/408-maintenance-plan-review.md) | 2026-12-01 定稿 | 五阶段方案通过，第一阶段三类进入实施，后续四阶段按计划排期。 [后续记录](../../verification/408-catalog-maintenance-phase1.md) | 本仓报告 |
| 224 | [CHNHCM-224 薪酬与工资原型逐阶段复审记录](../../verification/224-payroll-prototype-rounds.md) | 2026-12-01 定稿 | 七阶段完成 181 张原型，1,850 项逐图检查及合册回归通过。33 组跨图样本和 183 页 PDF 通过。业务负责人签收及真实工资运行按实施记录。 [后续记录](../../verification/224-payroll-business-review.md) | 本仓报告，部分原件需权限 |
| 224、220、221、222、223 | [CHNHCM-224 薪酬与工资全流程分批设计评审](../../verification/224-payroll-business-review.md) | 2026-12-01 定稿 | 整体框架性和业务办理可行性均需修改方案。同法人双日历须裁决归组口径。正常奖金授予、逐项更正、机构归单与付款查证明细需补页。阶段一基本工资已有产品验收。 [后续记录](../../verification/224-payroll-prototype-revision.md) | 本仓报告，部分原件需权限 |
| 223、221、224、222 | [CHNHCM-223 双任职双日历首验与三阶段交付复核](../../verification/223-payroll-milestone-review.md) | 2026-12-01 定稿 | 二期先验同主体双岗双日历，待遇和渠道并行准备。三组毛薪与计划日及离线图册复核通过，二、三期产品待实施。 | 本仓报告 |
| 213、316、012、201、505、406、407 | [CHNHCM-213 后台维护、删除记录与多段启停评估](../../verification/213-backoffice-maintenance-design-review.md) | 2026-12-01 定稿 | 四项决定进入现行规范，45 类已评估。其他对象的建议与 407 已归档产品验收分别登记。 | 本仓报告 |
| 407、012、316 | [CHNHCM-407 实施方案与标准多轮评审](../../verification/407-detail-templates-review.md) | 2026-11-30 定稿 | 修订后方案与相关标准增补条款通过三轮评审。 | 本仓报告 |
| 406 | [CHNHCM-406 全量详情对象调查计划评审](../../verification/406-detail-object-survey-review.md) | 2026-11-30 定稿 | 要求修改对象计数、分项证据、变更来源和频率分母。09007 的传播实例成立，计划待启动。 [后续记录](../../verification/406-detail-object-survey-rereview.md) | 本仓报告 |
| 406 | [CHNHCM-406 全量详情对象调查计划再次评审](../../verification/406-detail-object-survey-additional-review.md) | 2026-11-30 定稿 | 原四项整改仍成立。新增三项要求修改，分别涉及同一子对象来源的两种路径读法、存量资料的历史未知和同笔业务按规则取日。全量调查待启动。 [后续记录](../../verification/406-detail-object-survey-plan-acceptance.md) | 本仓报告 |
| 220、221、222、223 | [CHNHCM-223 薪酬架构、两份合同与路线图设计评审](../../verification/223-compensation-design-review.md) | 2026-11-30 定稿 | 前两轮退修的六组问题均已复验，第三轮接受四份设计文档。三个产品阶段待实施。 | 本仓报告，部分原件需权限 |
| 219、215、216、502、503、505、506、403、012 | [CHNHCM-219 人员详情薪酬核定与统一变更日志方案评审](../../verification/219-personnel-change-log-design-review.md) | 2026-11-30 定稿 | 修改后复审。4380 两个日期及三笔修订已复核，统一日志的准入、个人资料披露、调薪及撤去的历史取值、共同办理原件和旧表退出验收需补齐。 [后续记录](../../verification/219-personnel-change-log-design-revision.md) | 本仓报告 |
| 219、215、216、502、503、505、506、403、507、012、121 | [CHNHCM-219 人员详情薪酬核定与统一变更日志方案复审](../../verification/219-personnel-change-log-design-rereview.md) | 2026-11-30 定稿 | 修改后复审。日志准入、505 历史披露及多原件分组已补齐。历史个人金额取值和旧窗口写入的升级处理仍需修订，产品实施待启动。 [后续记录](../../verification/219-personnel-change-log-design-second-revision.md) | 本仓报告 |
| 030、028、029、501、507、216、128 | [CHNHCM-030 指定任期的个人基本工资查询授权方案评审](../../verification/030-assignment-base-pay-access-review.md) | 2026-11-30 定稿 | 四轮要求修改，第五轮方案通过。当时两项既有单元与两项 DB/API 专项通过，后续产品结果见同号实施验证。 | 本仓报告 |
| 217、215、216、211、025 | [CHNHCM-217 员工基本年薪核定方案评审](../../verification/217-assignment-pay-design-review.md) | 2026-11-29 定稿 | 方案退回修改。两项高优先级问题为年转月取值、旧页面可能将年额显示为月额。另需补齐追溯更正、跨单位撤去和目标奖金的按日验收。产品实施待启动。 [后续记录](../../verification/217-assignment-pay-design-revision.md) | 本仓报告 |
| 213、009、015、401、501、502、313 | [CHNHCM-213 业务规则、术语与办理入口复审](../../verification/213-business-rules-and-terminology-review.md) | 2026-11-29 定稿 | 文档复审通过。对象合同及正常菜单可定位，4 项数据库与 HTTP 回归、9 项浏览器业务用例通过，覆盖未来生效、撤销、后继和原件查回。 | 本仓报告 |
| 214、215、216、211、213、506 | [CHNHCM-214 员工首次定薪与按日调薪方案评审](../../verification/214-assignment-base-pay-design-review.md) | 2026-11-28 定稿 | 二期方案评审通过。补齐更早决定及同日冲突处置，收敛候选重核范围。按 4380 留数复算薪带与七个日期预期，产品实施待启动。 | 本仓报告 |
| 316 | [CHNHCM-316 业务对象与配置数据建模规范评审记录](../../verification/316-object-and-configuration-review.md) | 2026-11-27 定稿 | 三轮评审通过，完成对象与配置选型、按日选用、并发维护及原采用的场景走查。 | 本仓报告 |
| 213、210、211、212、003、012 | [CHNHCM-213 管理员维护生效与薪酬首期范围核对](../../verification/213-administrator-maintenance-and-compensation.md) | 2026-11-27 定稿 | 阶段规范明确单人维护、按日生效；原型核实计划内津贴、定额及连续薪带。持久化和真实授权由产品阶段验证。 [后续记录](../../verification/210-compensation-i3.md) | 本仓报告 |
| 210、211、212 | [CHNHCM-210 薪酬体系业务方案与页面原型走查](../../verification/210-compensation-design-walkthrough.md) | 2026-11-27 定稿 | 两套合成制度完成桌面和键盘原型走查，记录金额、来源及日期切换；当时尚待业务决定和产品实测。 [后续记录](../../verification/210-compensation-design-review.md) | 本仓报告 |
| 210、211、212、213 | [CHNHCM-210 薪酬体系路线图与方案多轮评审](../../verification/210-compensation-design-review.md) | 2026-11-27 定稿 | 四轮核对项目规范和行业场景，修正新增与更正、比例基准、受限读及历史返回。修订后原型通过，业务签收另记。 [后续记录](../../verification/210-compensation-i1.md) | 本仓报告 |
| 511 | [CHNHCM-511 项目规范体系建设与文档治理方案评审](../../verification/511-project-standards-review.md) | 2026-11-26 定稿 | 初评核对 291 份定稿报告的直接引用，发现现行冲突、稳定 ID、组件交付及入口验收四项待修，限于方案。 [后续记录](../../verification/511-project-standards-rereview.md) | 本仓报告 |
| 511 | [CHNHCM-511 项目规范体系建设与文档治理方案复评](../../verification/511-project-standards-rereview.md) | 2026-11-26 定稿 | 复评确认四项初评问题的修订，仍用 135 复现部分承接路径缺口，方案尚需修订。 [后续记录](../../verification/511-project-standards-acceptance.md) | 本仓报告 |
| 511 | [CHNHCM-511 项目规范体系建设方案修订验收](../../verification/511-project-standards-acceptance.md) | 2026-11-26 定稿 | 511 方案经修订获采纳，135 可逐项交接，缺整份审阅时提升原文状态被拒。页面实测另验。 | 本仓报告 |
| 500、501、503、507、510 | [CHNHCM-510 人员页面整改方案评审](../../verification/510-personnel-page-remediation-review.md) | 2026-11-26 定稿 | 20 项人员页面整改方案初审未通过，修订后两组复审通过，产品结果另见实施复验。 [后续记录](../../verification/510-personnel-page-remediation-implementation.md) | 本仓报告 |
| 012、313、403、500、506、507、508、509 | [CHNHCM-509 在职变动、结束与再聘修复方案评审](../../verification/509-t04-remediation-review.md) | 2026-11-25 定稿 | 在职变动、结束与再聘方案首轮独立审查要求修改，分项回审和第二轮整案评审通过，产品另验。 [后续记录](../../verification/509-t04-remediation-implementation.md) | 本仓报告 |
| 012、106、403、500、506、507、508 | [CHNHCM-508 人员职务信息修复方案评审](../../verification/508-job-information-remediation-review.md) | 2026-11-25 定稿 | 六项职务信息反例的根因、处置和验收条件完成复核，修复后的实库与菜单另验。 [后续记录](../../verification/508-job-information-implementation.md) | 本仓报告 |
| 012、106、403、500、502、506、507 | [CHNHCM-507 人事事务办理列表设计复核](../../verification/507-personnel-action-register-design-review.md) | 2026-11-24 定稿 | 跨人办理列表的去重、日期与授权用两人四笔样本复算，真实跨人查询及页面另验。 | 本仓报告 |
| 012、106、310、312、313、401、403、500、506、507 | [CHNHCM-506 同日人事办理方案修订复核](../../verification/506-same-day-actions-design-review.md) | 2026-11-24 定稿 | 同日办理的五步状态、顺序互换及发生部门经复算，真实事务、授权和菜单另验。 | 本仓报告 |
| 012、106、313、401、402、403、500、506、507 | [CHNHCM-506 职务信息直接办理负担复核](../../verification/506-job-information-direct-entry-review.md) | 2026-11-24 定稿 | 地点更正、履职补录及同日次数等五项设计经算例互查，T04 数据库、页面和 API 未在本批运行。 | 本仓报告 |
| 012、106、401、402、403、500、502、505、506、507 | [CHNHCM-506 职务信息业务与页面设计复核](../../verification/506-job-information-design-review.md) | 2026-11-24 定稿 | 主岗编号、再聘、兼岗与页签权限通过方案样本复核，实际页面和运行时分权归产品批次。 | 本仓报告 |
| 404、400、401、402、403、313、106、137 | [CHNHCM-404 按岗位免占编首次入职方案评审](../../verification/404-position-exempt-first-hire-review.md) | 2026-11-24 定稿 | 按岗免占方案评审发现接管、原单岗位和反向竞争等缺口并修订，产品及 4496 更新未在本批执行。 [后续记录](../../verification/404-main-sync-reassessment.md) | 本仓报告及公开 CI |
| 012、500、501、502、503、504、505 | [CHNHCM-504 M01 个人资料扩展方案评审](../../verification/504-personal-profile-review.md) | 2026-11-23 定稿 | 九栏资料及 73 项去重标签完成合同对照，首稿缺项已记录，真实产品、菜单及容量未验。 | 本仓报告，部分原件需权限 |
| 012、502、504、505 | [CHNHCM-504 M01 个人资料弹框布局核对](../../verification/504-personal-profile-dialog-layout.md) | 2026-11-23 定稿 | 七类弹框 40 个样例在七种显示条件下取得 280 组原型布局，实际产品弹框当时未验。 | 本仓报告，部分原件需权限 |
| 400、401、402、403、106、206、313 | [CHNHCM-400 入职规则与准备多轮评审](../../verification/400-hire-readiness-review.md) | 2026-11-23 定稿 | 入职准备经过多轮评审，发现并细分身份依据、跨模式守卫及重办边界，本批未验真实数据库和菜单。 [后续记录](../../verification/400-hire-simplification.md) | 本仓报告，部分原件需权限 |
| 500、501、502、503、004、006、012、121、124 | [CHNHCM-500 T00 人员登记与名录规格评审](../../verification/500-t00-personnel-specifications.md) | 2026-11-22 定稿 | T00 四稿逐项核对，三份规格与第四稿一致。实际人员菜单、并发、升级、缩放和容量归 T01。 | 本仓报告，部分原件需权限 |
| 500、501、502、503 | [CHNHCM-500 人员登记取消同名提示的方案评审](../../verification/500-registration-without-name-prompts.md) | 2026-11-22 定稿 | 三种办理样例核对了取消同名提示、无证登记及同单重办，产品实施和人事试办留给后续。 [后续记录](../../verification/500-personnel-registration-trial.md) | 本仓报告，部分原件需权限 |
| 500、501、502、503 | [CHNHCM-500 人员登记与主要证件修订评审](../../verification/500-primary-document-registration-review.md) | 2026-11-22 定稿 | 人员登记与证件方案的五组场景通过复核，补登结果后文档检查通过，真实升级及页面另验。 [后续记录](../../verification/500-registration-without-name-prompts.md) | 本仓报告，部分原件需权限 |
| 500、004、012、106、121、124、206、308、313 | [CHNHCM-500 人员模块实施路线图评审](../../verification/500-personnel-roadmap-review.md) | 2026-11-22 定稿 | 路线图前四稿的问题经第五稿复核，覆盖七批和八个场景，产品实库及菜单当时未验。 [后续记录](../../verification/500-personnel-roadmap-closeout.md) | 本仓报告，部分原件需权限 |
| 315、313、314、308、312 | [CHNHCM-315 岗位核编实施计划架构复核](../../verification/315-staffing-quota-plan-architecture-review.md) | 2026-11-22 定稿 | 核编两步交付经 5 项架构复核，明确按日算例、读取结果和 AC090 出口，限于计划文本。 [后续记录](../../verification/315-position-quota-implementation.md) | 本仓报告，部分原件需权限 |
| 313、315、118、312、308、314 | [CHNHCM-315 部门与岗位编制后台方案复核](../../verification/315-staffing-quota-administration-review.md) | 2026-11-22 定稿 | 部门额度、岗位额度及分配顺序通过按日算例复核，产品和正常菜单尚未验证。 | 本仓报告，部分原件需权限 |
| 140、004、012、013、026、120、201、207、313、314 | [CHNHCM-140 模块边界、日期显示与实施登记收敛路线图评审](../../verification/140-module-cohesion-roadmap-review.md) | 2026-11-22 定稿 | 路线前四稿均要求修改，第五稿的四批任务和七组反例通过回读。A01 至 A07 的产品实测另行登记。 | 本仓报告，部分原件需权限 |
| 313 | [CHNHCM-313 编制与招聘办理复核](../../verification/313-staffing-procedure-review.md) | 2026-11-21 定稿 | 录用与入职交接、等价空缺和冲突提示完成文本修订，发现的到岗日用语失配保留，产品联验未运行。 | 本仓报告，部分原件需权限 |
| 313、312 | [CHNHCM-313 人员调动与两岗编制方案复核](../../verification/313-staff-transfer-review.md) | 2026-11-21 定稿 | 原岗和新岗的日期、缺口及满编对调算例经复算，调动实库和正常菜单未作联验。 | 本仓报告，部分原件需权限 |
| 313 | [CHNHCM-313 HR 编制办理复核](../../verification/313-hr-staffing-review.md) | 2026-11-21 定稿 | 两人报到顺序、在岗计算和名额归属经方案推演核对，真实招聘与任职产品未验。 | 本仓报告 |
| 313、312 | [CHNHCM-313 编制办理简化复核](../../verification/313-capacity-simplification.md) | 2026-11-21 定稿 | 单日录用、交接起止和实况差额完成合同与算例复核，真实数据库和菜单联验另行安排。 | 本仓报告，部分原件需权限 |
| 313、312 | [CHNHCM-313 提前补招与限期交接方案复核](../../verification/313-backfill-and-handover-review.md) | 2026-11-21 定稿 | 提前补招、交接和限期归还已按逐日算例复核，招聘、人事与编制的产品联验未运行。 | 本仓报告，部分原件需权限 |
| 314、308、313 | [CHNHCM-314 职类实施批次路线图评审](../../verification/314-job-function-roadmap-review.md) | 2026-11-20 定稿 | 职类路线图经三稿修订，明确升级、跨版本导出与分批签收责任。产品实测由 T01 至 T05 接续。 | 本仓报告，部分原件需权限 |
| 313、311、312、308 | [CHNHCM-313 编制管理合同调整评审](../../verification/313-staffing-establishment-review.md) | 2026-11-20 定稿 | 按岗位核定整数编制的算例完成核对，组织共享总额的归属和规则仍待确定，产品未验。 | 本仓报告 |
| 313、312、311、308、120、121 | [CHNHCM-313 编制管理合同独立评审](../../verification/313-staffing-establishment-independent-review.md) | 2026-11-20 定稿 | 编制分段占用、撤销与重送等问题经三轮独立评审，第三轮三方接受同一合同。真实数据库与办理签收另验。 | 本仓报告，部分原件需权限 |
| 139、312、311、119、012 | [CHNHCM-139 岗位列表、岗位关系与结构视图方案评审](../../verification/139-position-workspace-review.md) | 2026-11-20 定稿 | 岗位菜单、关系列表与视图完成四轮方案复核，仅验文本和桌面推演，产品样本未执行。 | 本仓仅有摘要，原件需权限 |
| 313、312、009 | [CHNHCM-313 岗位容量本地化与兼岗评审](../../verification/313-position-capacity-localization-review.md) | 2026-11-19 定稿 | 兼岗口径和分批边界按 13 项原断言、5 组本地化样本复算，产品及外部租户未实测。 | 本仓报告，部分原件需权限 |
| 313、311、312、120、121 | [CHNHCM-313 岗位容量与计量合同评审记录](../../verification/313-position-capacity-contract-review.md) | 2026-11-19 定稿 | 岗位容量的计量、事务、权限合同和逐日算例通过当次评审，实际并发与业务签收另验。 | 本仓报告，部分原件需权限 |
| 308、307、310、312、313 | [CHNHCM-308 独立职类合同评审](../../verification/308-job-function-contract-review.md) | 2026-11-19 定稿 | 职类合同三轮独立评审关闭前两轮 8 项发现，3 位评审者接受同一终稿，职类产品另行验收。 | 本仓报告，部分原件需权限 |
| 012、014、121、124、307、308、309、310 | [CHNHCM-309 职级与职级阶梯方案评审](../../verification/309-grade-ladder-plan-review.md) | 2026-11-17 定稿 | 职级与阶梯方案三轮复核关闭 5 项文档问题，30 个反例作桌面推演，18 项产品验收当时未执行。 [后续记录](../../verification/309-grade-g1-implementation.md) | 本仓报告，部分原件需权限 |
| 005、012、014、121、124、307、308 | [CHNHCM-308 职务页面继承与独立验收合同复核](../../verification/308-job-page-admission-contract.md) | 2026-11-17 定稿 | 职务页面确认 6 项差异和 7 项整改偏差，已定义 14 项验收与 28 个尺寸角色组合，本批未执行页面整改。 [后续记录](../../verification/308-job-page-standard-implementation.md) | 本仓报告，部分原件需权限 |
| 307、308、004、014、124、202、304 | [CHNHCM-307 M03职务基础方案与合同评审](../../verification/307-m03-job-foundation-plan-review.md) | 2026-11-16 定稿 | 职务基础方案第六轮按 26 个反例关闭 9 项发现，验收结论限合同，产品未在该批实施。 | 本仓报告，部分原件需权限 |
| 136、137、005、134 | [CHNHCM-136 Actions节流方案与规范验证](../../verification/136-actions-policy-validation.md) | 2026-11-16 定稿 | 61 项离线决策及 53 轮历史运行复算完成，形成 137 规范，远程工作流及实付节省当时未验。 [后续记录](../../verification/136-actions-implementation.md) | 本仓仅有摘要，原件需权限 |
| 206、207、009、120、121、124 | [CHNHCM-206 法律实体计划及合同评审](../../verification/206-legal-entity-plan-review.md) | 2026-11-15 定稿 | 法律实体阶段边界经两轮评审关闭两项 P2，导航首败修复，产品及后续用途当时未验。 [后续记录](../../verification/206-legal-entity-implementation.md) | 本仓仅有摘要，原件需权限 |
| 204、200、201、203、120、121、124 | [CHNHCM-204 G4方案制定、评审及项目状态同步](../../verification/204-g4-plan-review.md) | 2026-11-15 定稿 | 地点方案与原 G2 缩放证据完成复核，首轮语义问题保留，G4 产品及国家列表正式容量未执行。 | 本仓仅有摘要，原件需权限 |
| 301、012、119、133、300 | [CHNHCM-301 用户提示与异常恢复方案评审](../../verification/301-user-feedback-plan-review.md) | 2026-11-14 定稿 | 38 组提示与恢复动作经四轮评审，7 项文档问题关闭，17 个产品条件当时未实测。 | 本仓报告，部分原件需权限 |
| 203、201、200、124、132 | [CHNHCM-203 G3方案评审与修订](../../verification/203-g3-plan-review.md) | 2026-11-14 定稿 | 发布门槛、历史授权和游标设计首轮发现 2 项 P1、3 项 P2，修订仅覆盖文档，G3 产品未验。 | 本仓仅有摘要，原件需权限 |
| 203、200、201、005、134 | [203 G3方案制定与最新主线同步记录](../../verification/203-g3-plan-and-sync.md) | 2026-11-14 定稿 | G3 方案已核对，主线同步的编译首败修复后 5 个实库根通过，G3 产品未在该批实施。 | 本仓仅有摘要，原件需权限 |
| 135、132、120、121、124、125、133 | [CHNHCM-135 模型5与20条记录场景采纳记录](../../verification/135-model5-and-20-record-adoption.md) | 2026-11-14 定稿 | 正式采纳模型 5 和 20 条记录场景，沿用原 1206 次请求及重启证据。万个记录专项已撤销，原失败仍保留。 | 本仓仅有摘要，原件需权限 |
| 300、118、119、120、123、132、134 | [CHNHCM-300 部门树实施方案编制与核对](../../verification/300-department-tree-plan.md) | 2026-11-13 定稿 | 部门树方案与既有查询和固定选择合同核对通过，产品、浏览器和容量当时未验。 | 本仓仅有摘要，原件需权限 |
| 300、118、119、120、123、132、134 | [CHNHCM-300 部门树实施方案评审与修订](../../verification/300-department-tree-plan-review.md) | 2026-11-13 定稿 | 部门树方案 2 项 P1 和 5 项 P2 在文档层关闭，12 项产品验收条件及新容量目标未实测。 | 本仓报告，部分原件需权限 |
| 200、201、202、011、012、013、118、119、120、124 | [CHNHCM-200 地理与地点方案编制核对](../../verification/200-geography-plan.md) | 2026-11-13 定稿 | 20 份源资料及国家目录数据形状完成方案核对，当前完整沿革、澳门映射和产品实现尚未验。 | 本仓仅有摘要，原件需权限 |
| 200、201、202、124、132 | [CHNHCM-200 国家地区与地点方案精简及复用评审](../../verification/200-geography-design-review.md) | 2026-11-13 定稿 | 国家地区与地点方案首轮发现 1 项 P1、6 项 P2，核对范围为方案和复用边界，来源版次及澳门条目交 G0。 | 本仓报告，部分原件需权限 |
| 132、133、125、129、131、014 | [CHNHCM-133 整改路线图评审与提交范围核对](../../verification/133-roadmap-review.md) | 2026-11-12 定稿 | 路线图三轮评审关闭 3 项 P1 和 2 项 P2，限定于阶段与责任，原 2682 次 503 及容量遗留保留。 | 本仓仅有摘要，原件需权限 |
| 132、133、125、129、131 | [CHNHCM-133 过度防御纠正方案编制与核对](../../verification/133-remediation-plan.md) | 2026-11-12 定稿 | 过度防御整改方案完成调用和容量口径核对，产品、浏览器及新容量测试当时未运行。 | 本仓仅有摘要，原件需权限 |
| 132、133、125、129、130、131、014 | [CHNHCM-133 过度防御与高成本设计再调查](../../verification/133-comprehensive-design-assessment.md) | 2026-11-12 定稿 | 新增 14 项设计候选并核对调用链、反例和成本取舍，收益及产品实施尚待验证。 | 本仓报告，部分原件需权限 |
| 132、133、125、129、014、122 | [CHNHCM-133 追加九项整改评估范围核对](../../verification/133-additional-scope-assessment.md) | 2026-11-12 定稿 | 九项建议进入评估并明确阶段和验收映射，具体契约及收益当时尚未实测。 | 本仓仅有摘要，原件需权限 |
| 131、120、125 | [CHNHCM-131 T01评审修订与复核](../../verification/131-t01-review-fix.md) | 2026-11-09 定稿 | 按调用链复核后关闭 T01 合同范围问题，497 个输入无漂移并复用既有证据，未重跑完整实库。 | 本仓仅有摘要，原件需权限 |
| 131、118、119、120、121、125、130 | [CHNHCM-131 T00合同与可行读取设计冻结验证](../../verification/131-t00-design-freeze.md) | 2026-11-09 定稿 | T00 原型与长期读取合同完成冻结，产品 API、页面和完整容量不在本轮验收范围。 | 本仓仅有摘要，原件需权限 |
| 131、125、118、119、120、121 | [CHNHCM-131 部门查询减负计划编制与核对](../../verification/131-department-query-plan.md) | 2026-11-09 定稿 | 部门查询减负的授权、路径和候选期间设计已形成可评审方案，产品、SQL 原型及容量未运行。 | 本仓仅有摘要，原件需权限 |
| 131、125、118、120、121 | [CHNHCM-131 部门查询减负方案评审与定向验证](../../verification/131-department-query-plan-review.md) | 2026-11-09 定稿 | 查询减负方案的三项 P2 已修订，完整性仍有一项 P1，评审要求修改。简化 SQL 探针未验证产品容量。 | 本仓仅有摘要，原件需权限 |
| 130、125、126、128、129、120、013 | [CHNHCM-130 部门存储优化方案评审记录](../../verification/130-department-storage-plan-review.md) | 2026-11-08 定稿 | 部门存储方案三轮评审关闭 2 项 P1 和 2 项 P2。仅验证文档，产品空间与容量未测。 | 本仓仅有摘要，原件需权限 |
| 129、125、117 | [CHNHCM-129 业务单元去过度设计计划编制与核对](../../verification/129-bu-simplification-plan.md) | 2026-11-08 定稿 | BU 简化方案的顺序、历史保护与验收安排完成核对，关系分类、锁和容量目标未作产品验证。 | 本仓仅有摘要，原件需权限 |
| 128、118、119、120、125 | [CHNHCM-128 关联快捷跳转追加整改合同核验](../../verification/128-reference-link-removal.md) | 2026-11-08 定稿 | 关联快捷跳转的清理范围和验证条件已核对，减少的静态意图数未作性能或空间实测。 | 本仓仅有摘要，原件需权限 |
| 128、120、125、126、118、119、013、121 | [CHNHCM-128 清理范围完整性评审](../../verification/128-cleanup-completeness-review.md) | 2026-11-08 定稿 | 清理范围复核发现六类遗漏，修订后核对了依赖和保留边界，产品及容量尚未验。 | 本仓仅有摘要，原件需权限 |
| 128、126、127、013、120、121、114、125、011、023 | [CHNHCM-128 授权过程存储调查与整改合同核验](../../verification/128-authorization-evidence-investigation.md) | 2026-11-08 定稿 | 七份只读调查原件完成归档并形成授权过程存储删除合同，未改产品或迁移固定库。 | 本仓仅有摘要，原件需权限 |
| 125、116、120、121 | [CHNHCM-125 R6容量整改方案编制与核对](../../verification/125-r6-capacity-plan.md) | 2026-11-06 定稿 | 容量整改顺序、失败证据与验收安排通过方案自查，未实施产品或重测容量。 | 本仓报告，部分原件需权限 |
| 125、116、120、121 | [CHNHCM-125 R6容量整改方案评审修订记录](../../verification/125-r6-capacity-plan-review-fixes.md) | 2026-11-06 定稿 | 三项 P2 已落实到方案及验收参数，600 次上下文、判定器和连接恢复未实测，原容量 P1 保留。 | 本仓报告，部分原件需权限 |
| 116、119、120、121、023 | [CHNHCM-116 R4剩余评审问题修订](../../verification/116-r4-review-fixes.md) | 2026-11-05 定稿 | 上轮余下两项 R4 设计问题通过合同复核，39 例与技术参数保留，此轮未执行产品验证。 | 本仓报告，部分原件需权限 |
| 116、117、118、119、120、121 | [CHNHCM-116 R4关系版本简化复核](../../verification/116-r4-relation-simplification.md) | 2026-11-05 定稿 | 关系版本粒度简化通过 9 项合同复核，分类上下文与错误优先级两项意见在该轮未关闭。 | 本仓报告，部分原件需权限 |
| 116、117、118、119、120、121、013、023、122、123 | [CHNHCM-116 R4实施设计与合同评审](../../verification/116-r4-contract-review.md) | 2026-11-05 定稿 | 14 项 R4 合同语义及 62 项映射已核对，4 项编写问题关闭，真实部门后端仍待实施验收。 | 本仓报告，部分原件需权限 |
| 116、120、121、013、023、122、123 | [CHNHCM-116 R3前端流程合同增量评审](../../verification/116-r3-contract-review.md) | 2026-11-05 定稿 | R3 流程和类型适配合同通过复核，补齐登记后文档检查通过，部门真实运行未验。 | 本仓报告，部分原件需权限 |
| 116、120、121、013、023 | [CHNHCM-116 R2事务与恢复合同增量评审](../../verification/116-r2-contract-review.md) | 2026-11-05 定稿 | R2 事务提交及恢复合同通过语义评审，当次只确定两批实施边界。 | 本仓报告，部分原件需权限 |
| 122、011、012、013、023、123 | [CHNHCM-122 123实施后的合同复核与完善](../../verification/122-post123-contract-review.md) | 2026-11-04 定稿 | 123 实施后复核了操作摘要的两个合同边界，122 的 20 个案例当时未运行。 | 本仓报告，部分原件需权限 |
| 122、011、012、013、023、010、116 | [CHNHCM-122 BU操作摘要与日志表格化合同评审](../../verification/122-operation-summary-contract-review.md) | 2026-11-04 定稿 | 日志分权、分组筛选和链接的增量合同完成复核，产品及新增 20 例未验。 | 本仓报告，部分原件需权限 |
| 122、011、012、013、023 | [CHNHCM-122 操作摘要与日志合同评审修订](../../verification/122-operation-summary-contract-review-fixes.md) | 2026-11-04 定稿 | 三项操作摘要及日志的合同问题完成修订，20 个新增案例当时未运行。 | 本仓报告，部分原件需权限 |
| 116、117、118、119、120、121、011、012、013、023、110、010 | [CHNHCM-116 R0合同准备与状态称谓验证](../../verification/116-r0-contract-preparation.md) | 2026-11-04 定稿 | R0 登记 19 个独立预期并核验既有 BU 状态标题，未执行部门接入、路径和容量验收。 | 本仓报告，部分原件需权限 |
| 116、117、118、119、120、121 | [CHNHCM-116 R0授权与层级合同评审修订](../../verification/116-r0-authorization-and-hierarchy-review-fixes.md) | 2026-11-04 定稿 | 授权、层级及更正恢复的分类继承合同通过复核，部门产品和 R1 至 R6 当时未验。 | 本仓报告，部分原件需权限 |
| 114、115、010、011、012、013、023、110、111、113 | [CHNHCM-115 BU全查询结果选择与导出文档评审](../../verification/115-query-selection-docs.md) | 2026-11-03 定稿 | 全查询结果选择、权限和 CSV 合同完成文档评审，产品实现与容量未验。 | 本仓报告，部分原件需权限 |
| 113、110、111、012、013、017、023、100、014 | [CHNHCM-113 部门列表样板与列能力范围修订复核](../../verification/113-department-list-template-docs.md) | 2026-11-03 定稿 | 部门列表样板和列能力边界完成文档复核，首轮两项遗漏留存，浏览器和实库未验。 | 本仓报告，部分原件需权限 |
| 113、110、111、112、002、004、010、011、012、013、017、023、100、014 | [CHNHCM-113 Community采用文档多轮复核](../../verification/113-community-adoption-docs.md) | 2026-11-03 定稿 | Community 采用、替代关系及原件保护完成文档复核，首轮 3 项语义发现留存，真实接线未验。 | 本仓报告，部分原件需权限 |
| 110、111、113、012、013、023 | [CHNHCM-111 T04列筛选评估与复核](../../verification/111-column-filter-evaluation.md) | 2026-11-03 定稿 | 单列筛选评估完成，7 项合成组件实验通过，新增列条件和导出候选当时未作真实接口验收。 | 本仓报告，部分原件需权限 |
| 110、111、002、010、011、012、013、019、023、100、017 | [CHNHCM-111 BU列表实施前文档修订与多轮检查](../../verification/111-bu-list-preimplementation-docs.md) | 2026-11-03 定稿 | 列表实施前评审发现两项追踪与交接遗漏，登记和文档复核已完成，新增 12 例当时未执行。 | 本仓报告，部分原件需权限 |
| 103、010、011、012、013、017、023 | [CHNHCM-103 位置新增与插入规则同步记录](../../verification/103-positioned-record-addition.md) | 2026-11-02 定稿 | 位置新增的八项规则、案例映射和历史标识核对通过，本轮仅采纳文档，未运行产品。 | 本仓报告，部分原件需权限 |
| 003、004、010、011、012、013、018、020、021、022、023、024、025 | [CHNHCM-025 全新实施策略修订验证](../../verification/025-greenfield-implementation-policy.md) | 2026-11-01 定稿 | 全新实施策略及四个案例的退役依据核对通过，当批 253 个现行案例未运行。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、022、023、024 | [CHNHCM-024 时间轴方案与案例收敛验证](../../verification/024-timeline-simplification.md) | 2026-11-01 定稿 | 五项设计问题已在合同及案例分层中修订，257 个案例未运行，取消预算尚待实测。 | 本仓报告 |
| 010、011、012、013、022、023 | [CHNHCM-023 时间轴全面测试案例编写验证](../../verification/023-timeline-test-cases.md) | 2026-11-01 定稿 | 时间轴案例和合同映射通过静态复核，所列业务、故障和容量案例当次均未执行。 | 本仓报告 |
| 010、011、012、013、022 | [CHNHCM-022 时间线健壮性评审修订验证](../../verification/022-timeline-robustness-fixes.md) | 2026-11-01 定稿 | 事务失败、终态竞争和升级准入设计已核对，执行预算和受控升级未实测。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、022 | [CHNHCM-022 时间线完备性评审修订验证](../../verification/022-timeline-review-fixes.md) | 2026-11-01 定稿 | 时间线合同与验收条件的映射已经核对，AC016 至 024 当时未实现或运行。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、018、020、021、022 | [CHNHCM-022 有限联合修订与历史补全合同验证](../../verification/022-joint-timeline-revision.md) | 2026-11-01 定稿 | 单 BU 联合修订与历史补全通过合同核对，跨 BU 办理、消费者及运行测试未覆盖。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、020、021 | [CHNHCM-021 M02 多次启停与记录维护合同验证](../../verification/021-bu-lifecycle-and-record-maintenance.md) | 2026-11-01 定稿 | 多次启停与记录维护合同核对通过，真实消费者和联合修订留待后续。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、018、020 | [CHNHCM-020 M02 已生效记录删除与改日合同验证](../../verification/020-effective-record-delete-and-redate.md) | 2026-11-01 定稿 | 已生效记录删除与改日的合同和迁移设计通过静态核对，运行实现未验。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、018 | [CHNHCM-011 M02 追溯新增合同修订验证](../../verification/011-retroactive-record-addition.md) | 2026-11-01 定稿 | 追溯新增的四份合同与原有 41 个业务锚点核对通过，Go、数据库和页面未验。 | 本仓报告 |
| 016、012、010、011、008 | [CHNHCM-016 历史决策与 012 页面合同验证](../../verification/016-history-decision-and-012.md) | 2026-10-31 定稿 | 历史决策和 012 页面合同通过独立语义评审，本轮只核对文档。 | 本仓报告，部分原件需权限 |
| 013、010、011、012、016、008、002、004、006、007、009 | [CHNHCM-013 技术设计编写验证](../../verification/013-technical-design.md) | 2026-10-31 定稿 | 模型、历史、事务授权和恢复设计通过文本评审，候选工具和运行时尚未验证。 | 本仓报告，部分原件需权限 |
| 013、011、012、016、014 | [CHNHCM-013 表设计评审修订验证](../../verification/013-table-design-review-fixes.md) | 2026-10-31 定稿 | 来源、前驱约束和提交终态的表设计通过复核，未执行建表或事务测试。 | 本仓报告，部分原件需权限 |
| 013、011、012、009、010、016、014 | [CHNHCM-013 系列方案评审修订验证](../../verification/013-series-review-fixes.md) | 2026-10-31 定稿 | 无事实与未记录的显示隔离及 M04 交接通过独立复核，010 至 013 当时仍为草案。 | 本仓报告，部分原件需权限 |
| 010、011、012、013、016、014 | [CHNHCM-013 M02 多轮独立评审与修订验证](../../verification/013-multiround-review.md) | 2026-10-31 定稿 | 多轮复审关闭 X03 不可变授权依据的文档问题，数据库、API 和并发实现未验。 | 本仓报告，部分原件需权限 |
| 011、010 | [CHNHCM-011 术语修正与登记验证](../../verification/011-terminology-registration.md) | 2026-10-31 定稿 | 修订及新增词条通过独立复核并完成生成，草案的业务范围未在本批验收。 | 本仓报告，部分原件需权限 |
| 011、012、016、010、015 | [CHNHCM-011 记录分类与原因输入简化验证](../../verification/011-record-classification-simplification.md) | 2026-10-31 定稿 | 继承分类、自动留痕及请求字段边界通过独立语义复核，仅覆盖草案。 | 本仓报告，部分原件需权限 |
| 011、010、015 | [CHNHCM-011 操作类型、原因与日期修订验证](../../verification/011-operation-classification.md) | 2026-10-31 定稿 | 操作类型、原因和日期的文本及生成资料通过复核，新增验收条件当时尚待实现。 | 本仓报告，部分原件需权限 |
| 011、010、014 | [CHNHCM-011 生效日期用语修正验证](../../verification/011-effective-date-terminology.md) | 2026-10-31 定稿 | 生效日期用语、生成文本与修订链核对通过，未运行产品验证。 | 本仓报告，部分原件需权限 |
| 011、012、016、010、008、015 | [CHNHCM-011 删除记录用语与合同修订验证](../../verification/011-delete-record-terminology.md) | 2026-10-31 定稿 | 删除记录的术语、历史保护和生成文本通过复核，只覆盖草案合同。 | 本仓报告，部分原件需权限 |
| 011、010、008 | [CHNHCM-011 业务需求编写验证](../../verification/011-business-requirements-draft.md) | 2026-10-31 定稿 | 业务草案首轮独立复核发现两项 P2，报告保留修订和复核过程。本轮未运行业务。 | 本仓报告，部分原件需权限 |
| 010、008、014 | [CHNHCM-010 首批计划起草验证](../../verification/010-scope-draft.md) | 2026-10-31 定稿 | 首批范围草案与登记、入口一致。该轮只完成起草自查，业务尚未实施。 | 本仓报告，部分原件需权限 |
| 010 | [CHNHCM-010 方案评审修订验证](../../verification/010-review-fixes.md) | 2026-10-31 定稿 | 已保存记录改日、未来记录和真实引用边界通过文本复核，草案未作产品验收。 | 本仓报告，部分原件需权限 |
| 010、011、015 | [CHNHCM-010 当前日期用语修正验证](../../verification/010-current-date-terminology.md) | 2026-10-31 定稿 | 当前日期用语和词条生成一致，本轮未改日期规则或运行产品。 | 本仓报告，部分原件需权限 |
| 010、008 | [CHNHCM-010 后台操作范围修订验证](../../verification/010-backoffice-scope-revision.md) | 2026-10-31 定稿 | BU 后台入口、动作和返回路径已自查，010 当时仍为草案，未进入业务验收。 | 本仓报告，部分原件需权限 |
| 009 | [CHNHCM-009 M02 术语修订验证](../../verification/009-m02-terminology.md) | 2026-10-30 定稿 | 009 的术语、关联设计和五张图通过当次核对。迁移沿用原记录，未重验全部 R25 增量。 | 本仓报告 |

<a id="evidence-assessment"></a>

### 实施评审与问题排查

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 320、220、221、222、223、224 | [CHNHCM-320 中国大陆薪酬与 PeopleSoft 功能缺口分析](../../verification/320-mainland-payroll-gap-assessment.md) | 2026-12-09 定稿 | 9 个组件现场复核并映射 217 项源目录条目。现有定薪、工资归组及封存有分项实证，优先补大陆税费自动计算、整组运行和逐笔履行对账。 | 本仓报告，部分原件需权限 |
| 514、012、015、316 | [CHNHCM-514 业务对象标准化十一轮检查记录](../../verification/514-cross-object-standardization-rounds.md) | 2026-12-04 定稿 | 十一轮新增 10 项待统一和 5 项保留差异。累计 17 项待统一、2 项目录归属候选、9 项应保留。合入最新主线后，第十、十一轮连续零新增。 | 本仓报告 |
| 514、316、012、015 | [CHNHCM-514 业务对象目录与跨对象页面标准化首轮调查](../../verification/514-cross-object-ui-assessment.md) | 2026-12-03 定稿 | 75 类登记中有 21 条沿用旧人员入口。复现明细弹窗退出保护、列筛选应用和详情连续浏览的差异，另有两项可独立办理的事实需确认目录归属。 [后续记录](../../verification/514-cross-object-standardization-rounds.md) | 本仓报告 |
| 513、316、221、225、226 | [CHNHCM-513 工资对象的业务日期与历史原件续查](../../verification/513-payroll-date-history-assessment.md) | 2026-12-03 定稿 | 26 类逐项核查，既有 16 项实库及 25 项浏览器回归通过，专项复现六项待处理问题。优先处理五月页面可确认四月工资。 [后续记录](../../verification/223-annual-bonus.md) | 本仓报告 |
| 513、123、211、212、215、216、313 | [CHNHCM-513 生效日期查询与办理目标调查记录](../../verification/513-effective-date-selection-assessment.md) | 2026-12-02 定稿 | 四项已复现。职级薪标查询会换更正目标且能返回旧停用金额，部门总额限起日可切到另一笔，补员草稿能反向保存，旧工资书签失效后会打开另一笔。 | 本仓报告 |
| 513、406、123、013、212、215、308 | [CHNHCM-513 生效日期与办理目标多轮评审](../../verification/513-date-selection-review-rounds.md) | 2026-12-02 定稿 | 增列 513-08 至 513-10，补充 513-06 的只读历史分支。后续复核未发现独立新问题。十项待修。 | 本仓报告 |
| 513、406、123、121、212、308、310、312、313、316 | [CHNHCM-513 406 详情对象的日期与办理目标逐项复核](../../verification/513-406-object-date-selection.md) | 2026-12-02 定稿 | 既有四项和新增三项共七项待修。新发现涉及六类职务与岗位资料，以及薪标和薪酬计划。计划组成和适用范围随父记录受影响。 | 本仓报告 |
| 223、221、213、012 | [CHNHCM-223 基本工资首次下发与回执的交互评估](../../verification/223-basic-pay-delivery-design-assessment.md) | 2026-12-01 定稿 | 首次手工送交多出一道业务前置。4380 中一份已有核定在工作台不可选，另一份已有下发回执却仍未收到。提出自动接续及按业务结果验收的建议。 [后续记录](../../verification/223-basic-pay-save-retest.md) | 本仓报告 |
| 406 | [CHNHCM-406 全量详情对象调查结果](../../verification/406-detail-object-survey-results.md) | 2026-11-30 定稿 | 45 类对象及关键字段调查完成。最后一轮完整复评未发现新增主要问题；受控目录纠错及维护简化建议已交付。 | 本仓报告 |
| 219、502、503、507、215、216、012 | [CHNHCM-219 人员详情变更日志与薪酬核定实施评审](../../verification/219-personnel-change-log-implementation-review.md) | 2026-11-30 定稿 | 需整改后复评。薪酬主流程通过。职务更正与撤去的前后值、无列举权时的原件链接、同部门换职务的差异、来源与操作者组合筛选四项待修。 [后续记录](../../verification/219-personnel-change-log-implementation-retest.md) | 本仓报告 |
| 217、210、214、216、028 | [CHNHCM-217 任期工资授权与管理年薪现状核查](../../verification/217-assignment-pay-baseline.md) | 2026-11-29 定稿 | 五项既有 DB/API 及三项浏览器业务回归通过。同一 P5 任期可选月薪带而不能选年定额。后续分工为 wt-dev-c 推进 M09 年薪核定，wt-dev-a 负责 X03 授权管理。 [后续记录](../../verification/217-assignment-pay-design-review.md) | 本仓报告 |
| 012、028、118、120、201、207、308、310、312、505 | [CHNHCM-012 中国大陆 HCM 英文名称字段评估](../../verification/012-mainland-english-name-fields.md) | 2026-11-29 定稿 | 12 类主数据和个人基本信息各有独立的可选英文名。建议保留全球国家目录的英文检索，优先调整职务配置的默认列，并将员工惯用名与证件原文分开使用。 | 本仓报告 |
| 012、121、402、500、501、502、505、506、507、509 | [CHNHCM-500 人员页面布局与交互问题登记](../../verification/500-personnel-page-review.md) | 2026-11-26 定稿 | 首轮实页评审发现 500-UI-01 至 11 共 11 项问题，保留截图与关闭条件，后续逐项复验见 510。 [后续记录](../../verification/510-personnel-page-remediation-implementation.md) | 本仓报告 |
| 012、121、123、124、313、402、500、501、502、506、507、509 | [CHNHCM-500 人员入口、职务信息与日期交互补充评审](../../verification/500-personnel-entry-and-date-review.md) | 2026-11-26 定稿 | 第二轮实页评审发现 500-UI-12 至 20 共 9 项问题，限已有样本的浏览与取消，后续逐项复验见 510。 [后续记录](../../verification/510-personnel-page-remediation-implementation.md) | 本仓报告 |
| 012、026、106、121、313、401、403、500、506、507、508 | [CHNHCM-500 T04 在职变动、结束与再聘实施复评](../../verification/500-t04-implementation-rereview.md) | 2026-11-25 定稿 | 在职变动、结束与再聘的复评复现跨任职、并发和导航等问题，末轮去重新发现为零。原生 400% 未执行，修复另查 509。 [后续记录](../../verification/509-t04-remediation-implementation.md) | 本仓报告 |
| 012、119、133、300 | [CHNHCM-133 用户可见提示语排查](../../verification/133-user-facing-message-audit.md) | 2026-11-14 定稿 | 对 235 份源码核对可见提示和异常传播，补查四轮，此次为静态排查，未逐条在浏览器复现。 | 本仓报告，部分原件需权限 |

<a id="evidence-technical"></a>

### 技术验证

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 147、148、321、322、323、003 | [147、148 大批计薪输入与并发去重实测](../../verification/147-148-payroll-bulk-input-verification.md) | 2026-12-13 定稿 | 两版分别完成六档两遍，各 6480 次计时请求。第 19 轮补验混批及并发，重送业务零增。保留首败，耗时限实测版本。 | 本仓报告，部分原件需权限 |
| 004、227、517 | [CHNHCM-227 调薪五列整改实测](../../verification/227-raise-relations.md) | 2026-12-05 定稿 | 调薪新装、旧库、失败回滚、原版逐行对账、五项业务及迁移用例、固定原址通过。 [后续记录](../../verification/227-pay-relations.md) | 本仓报告，部分原件需权限 |
| 004、211、216、221、227、517 | [CHNHCM-227 薪标、计划、工资原件、待遇及奖金二十列实测](../../verification/227-pay-relations.md) | 2026-12-05 定稿 | 20 列逐项通过旧库、新装、异常回滚、同库重试及原身份业务读取，两组固定原址保持可验。 | 本仓报告，部分原件需权限 |
| 145、517、207、308、025、004 | [CHNHCM-145 用途绑定、职务系列与职类字段整改验证](../../verification/145-field-migration.md) | 2026-12-05 定稿 | B 的 19 列全部退出，两个 PR 已合入。合并后主线新装、重跑及四项实库回归通过。 | 本仓报告 |
| 004、505、517 | [CHNHCM-517 首批 M01 身份证件具名列验证](../../verification/517-m01-document-columns.md) | 2026-12-04 定稿 | 已整改 2 列，131 列实测余 129 列，固定原库和旧档案、原回执核对通过。 [后续记录](../../verification/517-m01-document-upgrade-retest.md) | 本仓报告，部分原件需权限 |
| 137 | [CHNHCM-137 完整 DB/API 分片容量复验](../../verification/137-pr54-full-integration-capacity.md) | 2026-11-30 定稿 | 仅校准权重仍触及包预算。九片方案按逐根耗时回放进入 15 分钟目标范围，清单覆盖全部根。 | 本仓报告及公开 CI |
| 012、023、124、137 | [CHNHCM-012 标准桌面与关键流程放大验收](../../verification/012-standard-desktop-validation.md) | 2026-11-28 定稿 | 已取消短屏和 400% 专项。标准桌面与关键流程原生 200% 分批实测，18 项去重通过，4490 只读历史往返通过。 [后续记录](../../verification/142-retired-desktop-conditions.md) | 本仓报告，部分原件需权限 |
| 141、137、136 | [CHNHCM-141 本地预检设施验证](../../verification/141-local-preflight.md) | 2026-11-23 定稿 | 本地预检能区分候选、首败与复验，空分片和目标遮蔽反例保留。远程门禁及托管成本未验。 | 本仓报告，部分原件需权限 |
| 136、137 | [CHNHCM-136 正常交付的 Actions 成本观察](../../verification/136-actions-observation.md) | 2026-11-23 定稿 | 10 次交付、34 次运行共估算 5693 runner 分钟。可比业务样本不足以确认整体节省 25% 至 33%，无实付账单。 | 本仓报告，部分原件需权限 |
| 136、137 | [CHNHCM-136 一次性 runner 与 GitHub 托管分钟试点](../../verification/136-hosted-minutes-pilot.md) | 2026-11-22 草稿 | 试点分区和逐片复用以历史运行回放核对，保留当轮未选中的一次偶发失败。80% 目标仍待自然交付测量。 [后续记录](../../verification/136-206-plan-archive.md) | 本仓报告，部分原件需权限 |
| 314、308 | [CHNHCM-314 T01 职类升级基线实施与评审](../../verification/314-job-function-t01-baseline.md) | 2026-11-20 定稿 | T01 旧库基线、原采用、丢响应和八列下载核对通过，跨升级原选择受同会话、业务日和有效期限制。 | 本仓仅有摘要，原件需权限 |
| 136、137、005、134 | [CHNHCM-136 按影响选择CI与限定结果复用](../../verification/136-impact-selection.md) | 2026-11-16 定稿 | 41 项 CI 专项及 19 组测试清单验证了本地选择与复用，远程生效和实际节省另验。 | 本仓仅有摘要，原件需权限 |
| 136、137、017 | [CHNHCM-136 发布前本地收口](../../verification/136-actions-prepublication.md) | 2026-11-16 定稿 | 主线合入后，本地静态、构建及受影响实库页面通过复验，远程发布和固定环境更新不在本批。 [后续记录](../../verification/136-actions-publication.md) | 本仓仅有摘要，原件需权限 |
| 136、137、005、134 | [CHNHCM-136 Actions节流工作流本地实施](../../verification/136-actions-implementation.md) | 2026-11-16 定稿 | 工作流选择、汇总、复用反例及实际清单在本地通过，远程事件、门禁与节省率未验。 [后续记录](../../verification/136-actions-prepublication.md) | 本仓报告，部分原件需权限 |
| 125、120、306、206 | [CHNHCM-125 暖态阶段目标采纳与当前构建限定验证](../../verification/125-target-adoption-and-current-validation.md) | 2026-11-16 定稿 | 查询、20 条保存和法律实体在当批范围内 62 组阶段通过。查询按原判据过 21/36、长期过 18/36，125 容量 P1 保留。 | 本仓仅有摘要，原件需权限 |
| 125、120、132、300 | [CHNHCM-125 部门范围查询接续](../../verification/125-query-scope-continuation.md) | 2026-11-16 定稿 | 两种输入 144 组、28800 次请求零错误，137 组达阶段目标。其余 7 组及长期目标仍待整改。 | 本仓仅有摘要，原件需权限 |
| 125、120、132、300 | [CHNHCM-125 部门大范围写入与树容量整改](../../verification/125-tree-write-remediation.md) | 2026-11-15 定稿 | 大范围保存 200 次，P95 为 1520.479 ms，达到阶段 2000 ms，未达长期 500 ms，另有 44 个查询时延组仍超标。 | 本仓仅有摘要，原件需权限 |
| 125、129、131、133 | [CHNHCM-125 当前版本查询容量接续](../../verification/125-query-capacity-continuation.md) | 2026-11-15 定稿 | 7200 次查询操作、9600 次请求零错误，仅 12/176 个查询单元取得本批容量结果，两组路径仍超长期目标。 | 本仓仅有摘要，原件需权限 |
| 125、120、300 | [CHNHCM-125 部门路径阶段目标采纳与同样本复评](../../verification/125-path-stage-target-adoption.md) | 2026-11-15 定稿 | 按新旧目标复算 1600 个原路径样本，4 个 20 会话组仍超 1000 ms 阶段目标，本轮无新增容量请求。 | 本仓报告，部分原件需权限 |
| 125、120、300、302 | [CHNHCM-125 同步main与性能复查](../../verification/125-main-sync-performance.md) | 2026-11-15 定稿 | 同步后 3000 次正式请求零错误，导航 API 约改善 15% 至 16%，列表和路径无明显改善，长期目标未达。 | 本仓仅有摘要，原件需权限 |
| 135、132、120、125 | [CHNHCM-135 真实对象头产品接入验证](../../verification/135-real-head-product-integration.md) | 2026-11-14 定稿 | 模型 6 在完整合成样本占用扩大至 48.646 倍，读取和维护退化，评估不建议采纳。最终 20 条样本仅测单会话。 | 本仓仅有摘要，原件需权限 |
| 135、132、133、125、005、134 | [CHNHCM-135 模型5与20条场景集成前验证](../../verification/135-model5-publication.md) | 2026-11-14 定稿 | 模型 5 的完整默认实库和显式 20 条专项已在本地验证，跳过项单列，未增加性能样本或远程结论。 | 本仓仅有摘要，原件需权限 |
| 200、201、202、007 | [CHNHCM-200 G0范围与固定来源准入](../../verification/200-g0-source-admission.md) | 2026-11-13 定稿 | G0 离线来源和结构通过核对，澳门 8 条区划因名称未核实而隔离，仅准入基础地址，产品未验。 | 本仓报告，部分原件需权限 |
| 134、005、127 | [CHNHCM-134 共同基线与组织来源共享检查](../../verification/134-parallel-baseline.md) | 2026-11-13 定稿 | 组织来源完整性、可移植准备和账本保护通过本地检查，未在其他物理主机重跑。 | 本仓仅有摘要，原件需权限 |
| 133、132、125 | [CHNHCM-133 共同基线后的保存性能整改](../../verification/133-performance-continuation.md) | 2026-11-13 定稿 | 暖保存与独立混合各 1200 次通过，600 次冷态中三个保存组未达 500 ms，实库超时后采取分批复验。 | 本仓仅有摘要，原件需权限 |
| 133、132、125 | [客户实库案例](../../verification/133-cold-save-and-storage-design.md) | 2026-11-13 定稿 | 冷态部门普通和期间保存仍超 500 ms，存储协议原型未采纳，125 容量 P1 保留。 | 本仓仅有摘要，原件需权限 |
| 133、132、125 | [CHNHCM-133 冷态保存发布阶段整改](../../verification/133-cold-publication.md) | 2026-11-13 定稿 | 暖保存和独立混合各 1200 次通过，600 次冷态请求中两个部门组超标，万个记录样本尚无 P95。 | 本仓仅有摘要，原件需权限 |
| 133、132、125 | [CHNHCM-133 部门普通保存与真实头验证](../../verification/133-cold-ordinary-and-head-proof.md) | 2026-11-13 定稿 | 3000 次保存的 HTTP 和语义零错误，普通及期间部门冷态分别为 500.240、520.450 ms，仍超 500 ms。 | 本仓仅有摘要，原件需权限 |
| 132、133、125、129、120 | [CHNHCM-133 第三批M2实施与验证](../../verification/133-m2-implementation.md) | 2026-11-12 定稿 | M2 最终 8760 次操作零语义错误，82 组中 72 组通过、10 个冷态组超标，用户只接受本阶段。 | 本仓仅有摘要，原件需权限 |
| 132、133、125、120 | [CHNHCM-133 第二批M1实施与验证](../../verification/133-m1-implementation.md) | 2026-11-12 定稿 | M1 最终 6400 次业务操作、8000 次请求零错误，达到追加阶段目标，原目标和整体容量仍开放。 | 本仓仅有摘要，原件需权限 |
| 132、133、125、014 | [CHNHCM-133 第一批M0实施与评审](../../verification/133-m0-implementation.md) | 2026-11-12 定稿 | M0 的 2 项 P1 和 3 项 P2 已关闭，事务和解码取消反例留存，M1 正式容量未运行。 | 本仓仅有摘要，原件需权限 |
| 133、132、125、120 | [CHNHCM-133 长当前时间线保存减负补验](../../verification/133-long-save-overhead.md) | 2026-11-12 定稿 | 受影响的 3000 次容量分区已测，本轮获阶段接受。万个记录的 500 ms 目标及 3 个冷态期间保存组未通过。 | 本仓仅有摘要，原件需权限 |
| 131、120、125 | [CHNHCM-131 T01存储与授权基础阶段验证](../../verification/131-t01-foundation.md) | 2026-11-09 定稿 | 模型准入、事务投影及授权计划的定向实库与 Go 测试通过。普通列表和路径端口当时未接通。 | 本仓仅有摘要，原件需权限 |
| 131、125、120、130 | [CHNHCM-131 T00部门查询完整性原型](../../verification/131-department-query-integrity-prototype.md) | 2026-11-09 定稿 | 完整性原型在 26 类损坏和 5 类查询形状下通过本轮检查，仅关闭当次 R01，T00 其余出口未验。 [后续记录](../../verification/131-t00-completion-review.md) | 本仓仅有摘要，原件需权限 |
| 130、125、013、120、121 | [CHNHCM-130 部门存储优化实施记录](../../verification/130-implementation.md) | 2026-11-09 定稿 | V01 至 V12 的功能、历史、空间和增长完成限定验收，多组列表、候选及保存仍超标并交回 125。 | 本仓仅有摘要，原件需权限 |
| 125、120、121、128 | [CHNHCM-125 容量整改恢复与完整验收记录](../../verification/125-capacity-resumption.md) | 2026-11-08 定稿 | 冷暖及独立混合样本语义无误，部分列表与冷保存超标，4390 父候选首次 20 次均超时，容量 P1 未关闭。 | 本仓仅有摘要，原件需权限 |
| 126、125、120、013 | [CHNHCM-126 完整历史存储可行性实验](../../verification/126-storage-feasibility.md) | 2026-11-07 定稿 | 存储原型重启后约 192 MB 并能还原历史，未接产品迁移、授权及并发验证，容量 P1 保留。 | 本仓报告，部分原件需权限 |
| 126、125、013、120、122 | [CHNHCM-126 紧凑历史存储实施与验证](../../verification/126-compact-history-implementation.md) | 2026-11-07 定稿 | 紧凑历史保留完整案例及 36490 条审计，列表和集中写入延迟仍超标，完整冷启动与长期增长未验。 | 本仓仅有摘要，原件需权限 |
| 125、116、120、121 | [CHNHCM-125 R6容量整改实施记录](../../verification/125-implementation.md) | 2026-11-06 定稿 | 功能回归通过。旧版 4800 次暖态有真实超标，候选完整容量与 600 次上下文测试未运行，P01、P02 保留。 [后续记录](../../verification/125-capacity-resumption.md) | 本仓仅有摘要，原件需权限 |
| 116、120、121、124 | [CHNHCM-116 R6接入标准与容量交接](../../verification/116-r6-standards-and-capacity.md) | 2026-11-06 定稿 | 双对象接入标准和规定规模测量完成。列表、冷启动和混合写入未达标，容量问题转入整改。 [后续记录](../../verification/125-implementation.md) | 本仓报告，部分原件需权限 |
| 116、120、121、013、023、122、123 | [CHNHCM-116 R3前端流程与BU接入实施记录](../../verification/116-r3-frontend-workflow.md) | 2026-11-05 定稿 | R3 共用提交流程的 9 项独立预期通过，完成 BU 接入复验，39 项部门样本及显式容量未验。 | 本仓报告，部分原件需权限 |
| 116、120、121、013、023、122、123 | [CHNHCM-116 R2事务与恢复提炼实施记录](../../verification/116-r2-transaction-and-recovery.md) | 2026-11-05 定稿 | R2 事务、结果恢复与 BU 接入完成复核，双角色只读补验通过，39 个部门产品样本未运行。 | 本仓报告，部分原件需权限 |
| 116、117、120、121、122、123、011、012、013、023 | [CHNHCM-116 R1共用内核与分类目录分批实施验证](../../verification/116-r1-kernel-and-directory.md) | 2026-11-05 定稿 | R1 的共用 Go 内核和 BU 适配通过分批核对，2634 份原资产保留，39 个部门产品样本未运行。 | 本仓报告，部分原件需权限 |
| 111、012 | [CHNHCM-111 桌面列表行高调整复核](../../verification/111-desktop-row-height.md) | 2026-11-03 定稿 | 桌面行高、长文和窄屏对照通过，10 项实际网格回归使用合成行，真实业务及全缩放未验。 | 本仓报告，部分原件需权限 |
| 110、111、112、012、013、017、023 | [CHNHCM-111 T02基础页面接线与定向检查](../../verification/111-datagrid-pro-t02.md) | 2026-11-03 定稿 | 列表基础接线在修正日期定位和焦点问题后通过类型检查及构建，有效许可和真实 BU 路径未验。 | 本仓报告，部分原件需权限 |
| 110、111、112、002、004、012、013、017 | [CHNHCM-111 T01源码依赖与许可接线检查](../../verification/111-datagrid-pro-t01.md) | 2026-11-03 定稿 | Pro 源码依赖、构建及缺密钥保护已核对，有效密钥下的无水印运行未验。 | 本仓报告，部分原件需权限 |
| 111、012 | [CHNHCM-111 CubeBox样板桌面行高复核](../../verification/111-cubebox-desktop-row-height.md) | 2026-11-03 定稿 | 按 CubeBox 样板核对桌面行高，10 项网格返回及尺寸切换通过，仅覆盖组件与合成数据。 | 本仓报告，部分原件需权限 |
| 111、113、110、112、002、004、010、011、012、013、017、023、100 | [CHNHCM-111 Community T01与T02实施及定向验证](../../verification/111-community-t01-t02.md) | 2026-11-03 定稿 | Community 离线依赖、构建及 T02 定向组件适配已验。模拟分页和钩子结果未计入 T03 真实业务。 | 本仓报告，部分原件需权限 |
| 003、017 | [CHNHCM-017 Docker地址池与临时验收环境验证](../../verification/017-docker-runtime-lifecycle.md) | 2026-11-03 定稿 | Docker 地址池、临时网络和环境回收路径已验证，取消用例仅用于检查回收，远程 CI 未运行。 | 本仓报告，部分原件需权限 |
| 100、012 | [CHNHCM-100 页面问题基线与 012 修订验证](../../verification/100-ui-baseline.md) | 2026-11-01 定稿 | R01 至 R09 的页面基线已采集，复核发现 200% 与 400% 的 12 张原图不完整，本批未修复页面问题。 [后续记录](../../verification/100-ui-baseline-capture-fix.md) | 本仓报告，部分原件需权限 |
| 100、017、005 | [CHNHCM-100 b运行隔离验证](../../verification/100-b-runtime-isolation.md) | 2026-11-01 定稿 | b 环境独立启动、创建查询、数据保留和停止边界已验，a 与 b 同时在线留待补验。 | 本仓报告，部分原件需权限 |
| 007、008、010、011、012、013、016、017、018 | [CHNHCM-018 来源历史简化验证](../../verification/018-source-history-simplification.md) | 2026-10-31 定稿 | 来源历史简化后 7 项实库集成通过，旧库 50 个 BU 的八表数据保留，容量只覆盖单来源。 | 本仓报告 |
| 005、017、018 | [CHNHCM-005 GitHub CI 发布准备验证](../../verification/005-github-ci-preparation.md) | 2026-10-31 定稿 | CI 定义、构建和生成检查在本地通过。该轮远程 PR 检查及合并尚未执行。 | 本仓报告 |
| 001 | [建仓验证](../../verification/bootstrap.md) | 2026-10-30 定稿 | 建仓时资料、构建、健康接口和导航经原报告检查通过。精确提交及工作区差异未知，迁移时未重跑。 | 本仓报告 |

<a id="evidence-handoff"></a>

### 环境与交付交接

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 321、017 | [CHNHCM-321 第 2 批薪酬验收入口交接](../../verification/321-batch2-4380-handoff.md) | 2026-12-15 定稿 | 原库首次复启遇端口占用，释放后原址 26 项通过。新库接管 4380 后按号查回三列共 33 项，撤权与隔离复验通过。两库停机留卷。 | 本仓报告，部分原件需权限 |
| 005、319、321 | [CHNHCM-005 A 的 X1 Carbon 工作树与 Vivobook 交接](../../verification/005-a-x1-host-handoff.md) | 2026-12-11 定稿 | A 的 X1 工作树及独立 profile 已备妥，B 的 Vivobook 窗口已在原单登记。新端收单以实际切换回执为准。 | 本仓报告 |
| 319、005、003 | [CHNHCM-319 六分支启动派工与治理实施复核](../../verification/319-branch-dispatch.md) | 2026-12-09 定稿 | 已发布五张产品工单并在 #103 落实 D 的责任。治理实施后三轮独评发现普通问题一项，M09 下发与 M10 采用的工单措辞已修正并复核，连续三轮无重大。各产品单分别收集实收与交付。 | 本仓报告 |
| 514、515、012、316 | [CHNHCM-514 五项正式采纳与 F 手工验收交接](../../verification/514-catalog-adoption.md) | 2026-12-04 定稿 | 五项按原编号关闭。F 上 32 个专项浏览器用例各实跑两次通过，两个原址与原有数据已复查。台账余 8 项待统一、2 项待判定目录归属。 | 本仓报告 |
| 214、215、216、507 | [CHNHCM-214 员工薪酬页签与基本月薪实施验证](../../verification/214-assignment-base-pay-implementation.md) | 2026-11-28 定稿 | 员工详情同级薪酬页签按实际任期办理。实库、三个视口、两角色正常菜单及 4380 重启比对通过。 | 本仓报告 |
| 210、211、212、213、017 | [CHNHCM-210 默认端口薪酬配置实页维护与留数验收](../../verification/210-compensation-default-port.md) | 2026-11-28 定稿 | 管理员从网页完成 12 次保存。重启整套服务后，三份计划的 12 个按日页面结果、八份薪酬原修订和八份原回执均与重启前一致。4380 保留运行供试用。 [后续记录](../../verification/142-retired-desktop-conditions.md) | 本仓报告 |
| 210、211、212、213 | [CHNHCM-210 I3 薪酬体系联合验收与交接](../../verification/210-compensation-i3.md) | 2026-11-27 定稿 | 八组业务场景联验，768 次容量请求零错误，重启后 408 份原修订及回执一致。4521 已交接，业务签收及客户容量另记。 [后续记录](../../verification/210-compensation-list-retest.md) | 本仓报告 |
| 400、401、402、403、404、137 | [CHNHCM-404　4496 原库升级与首单签收](../../verification/404-4496-acceptance.md) | 2026-11-26 定稿 | 4496 原库 162 表还原并升级至 00057，固定构建上完成限定日期的合成首单。占编竞争使用独立实库证据。 [后续记录](../../verification/404-pr30-browser-recheck.md) | 本仓报告，部分原件需权限 |
| 005、014、307、308 | [CHNHCM-005 三份M03历史stash处置](../../verification/005-stash-disposition.md) | 2026-11-17 定稿 | 三份历史 stash 的 24 个差异路径逐项核对并保留仓外恢复副本，本轮未重验产品或数据库。 | 本仓报告，部分原件需权限 |
| 005、014、012 | [CHNHCM-005 AGENTS入口精简与暂存交接](../../verification/005-agents-entry-simplification.md) | 2026-11-17 定稿 | 318 项暂存改动与精简前入口核对一致，4380 可达。职务页面整改及业务回归未执行。 [后续记录](../../verification/005-stash-disposition.md) | 本仓仅有摘要，原件需权限 |
| 136、137、017 | [CHNHCM-136 Actions发布与4390固定交接](../../verification/136-actions-publication.md) | 2026-11-16 定稿 | PR #19 最终 22 项成功并合并，主线复用及 4390 双角色交接通过。598 runner 分钟为含首败估算，非账单。 [后续记录](../../verification/136-actions-observation.md) | 本仓仅有摘要，原件需权限 |
| 125、017、120、132 | [CHNHCM-125 部门整改后的4390固定更新](../../verification/125-4390-runtime-refresh.md) | 2026-11-16 定稿 | 4390 固定构建与实返文件相符，原 30 张组织表及来源、授权保持。未重测容量或实际演练备份恢复。 | 本仓仅有摘要，原件需权限 |
| 300、125、301 | [CHNHCM-300 关闭接续与完整万科验证](../../verification/300-closeout.md) | 2026-11-15 定稿 | 部门树阶段关闭，完整样本的 60 组、12000 次请求零语义错误。9 组时延失败和 36 个共用待验项交 125。 | 本仓仅有摘要，原件需权限 |
| 205、200、201、204、302、005 | [CHNHCM-205 性能登记与主线集成核验](../../verification/205-g5-publication.md) | 2026-11-15 定稿 | 14 个并发子组原值已登记，4383 合入后通过 147 项 API 与双角色导航，原 38 表保持。未新增容量测量。 | 本仓仅有摘要，原件需权限 |
| 203、134、127 | [CHNHCM-203 万科组织固定环境初始化](../../verification/203-vanke-fixed-runtime.md) | 2026-11-14 定稿 | 固定组织样本的 132302 行全部处理并可查回，首轮 9 次 503 及分批恢复留证，未作容量验收。 | 本仓仅有摘要，原件需权限 |
| 203、200 | [CHNHCM-203 G3固定环境更新验证](../../verification/203-g3-runtime.md) | 2026-11-14 定稿 | 固定环境更新后，双角色可读 251 个国家地区及 3620 个区划，原表保持。现场只读及取消，未重跑容量。 | 本仓仅有摘要，原件需权限 |
| 200、201、202 | [CHNHCM-200 G2默认端口运行验证](../../verification/200-g2-default-port-verification.md) | 2026-11-14 定稿 | 在默认端口核验了迁移、251 条国家初始化、双角色菜单和旧事实，正式容量与原生缩放另验。 | 本仓仅有摘要，原件需权限 |
| 200、201 | [CHNHCM-200 来源资料精简版运行验证](../../verification/200-country-resource-runtime.md) | 2026-11-14 定稿 | 固定构建迁移后原 23 张业务表保持，双角色菜单与来源资料退出已验，正式容量和原生缩放后补。 | 本仓仅有摘要，原件需权限 |
| 135、017、132、125 | [CHNHCM-135 固定4390模型5更新验证](../../verification/135-4390-model5-refresh.md) | 2026-11-14 定稿 | 4390 模型 5 更新后双角色四条菜单及历史路径通过，17 表原行和来源保持，未新增恢复演练或容量样本。 | 本仓仅有摘要，原件需权限 |
| 134、005、014 | [CHNHCM-134 Jason主机d工作树创建核验](../../verification/134-jason-dev-d-worktree.md) | 2026-11-13 定稿 | d 工作树、固定引用、号段及共同基线核对通过，未启动产品或运行容量验收。 | 本仓仅有摘要，原件需权限 |
| 133、132、129、125 | [CHNHCM-133 M3与M4实施及交接](../../verification/133-m3-m4-implementation.md) | 2026-11-13 定稿 | M3 与 M4 完成阶段交接，覆盖变化预览仍有 503，四个冷态组及万个记录保存目标未达。 | 本仓仅有摘要，原件需权限 |
| 131、120、121、125 | [CHNHCM-131 T04 容量验证与 T05 交接](../../verification/131-t04-capacity-and-handoff.md) | 2026-11-12 定稿 | T05 完成阶段交接。6400 次中保留 2682 次 503，19400 次容量和 1827 次观察后置，由 125 接续。 | 本仓仅有摘要，原件需权限 |
| 131、017、125 | [CHNHCM-131 4390模型5更新与运行验证](../../verification/131-4390-model5-refresh.md) | 2026-11-12 定稿 | 4390 切换模型 5 后，18 张原表、来源和持久复制核对通过。单次父候选耗时只作观察，未验容量。 | 本仓仅有摘要，原件需权限 |
| 130、017、125、131 | [CHNHCM-130 4390模型4更新与重启验证](../../verification/130-4390-model4-refresh.md) | 2026-11-09 定稿 | 4390 模型 4 转换后，18 张原表及全部来源逐值核对，双角色入口和重启已验，完整容量未重跑。 | 本仓仅有摘要，原件需权限 |
| 125、017 | [CHNHCM-125 4390基准采纳与核验](../../verification/125-4390-baseline-adoption.md) | 2026-11-08 定稿 | 4390 构建、模型、数据量及双角色读取核对一致并采作基准。原两套环境保留，125 容量 P1 未关闭。 [后续记录](../../verification/125-4390-runtime-refresh.md) | 本仓仅有摘要，原件需权限 |
| 116、017、120、121、122、123 | [CHNHCM-116 R4本地部门验证样本](../../verification/116-r4-local-department-samples.md) | 2026-11-05 定稿 | 五个合成部门的创建、历史、停用及原提交可查，修正脚本预期后沿用落库样本，未验部门页面。 | 本仓报告，部分原件需权限 |
| 111、110、113、012、013、023、017 | [CHNHCM-111 Community列表T05交付与收尾](../../verification/111-community-t05-delivery.md) | 2026-11-03 定稿 | Community 列表五阶段及单列增量完成交接，双角色只读入口补验通过。原筛选组合首败及专项复验分开保留。 | 本仓报告，部分原件需权限 |

<a id="evidence-governance"></a>

### 治理检查

| 关联编号 | 记录 | 日期与稿态 | 本次结论及限制 | 证据位置 |
| --- | --- | --- | --- | --- |
| 327、003、005、137、321、326、324、325 | [D 统一实施与交付核查](../../verification/327-unified-delivery.md) | 2026-12-25 草稿 | 第二阶段按第 19 节分列已整改、保留与未覆盖场景。第四阶段按分档、业务条件、响应时限分列结论，不外推至整组核算或五千人。 | 本仓报告 |
| 003、005、014、137、148、319、320、321、326、327、412 | [CHNHCM-003 业务风险、防范代价与两轮评审核查](../../verification/003-soc-review.md) | 2026-12-24 定稿 | 普通交付保留两轮上限。纯性能优化不限轮次，边缘场景登记，互联网调研无须逐次申请。 | 本仓报告 |
| 321、005、003、034、035、324、325 | [CHNHCM-321 跨分支交付和工资权限接入核查](../../verification/321-branch-access-review.md) | 2026-12-20 定稿 | 方案首轮一项普通问题修订后经独立复核关闭。方案及实施后各三轮，整版通过。仅核治理交付。 | 本仓报告 |
| 014 | [CHNHCM-014 进度报告、业务规格和派工说明的中文用语核查](../../verification/014-business-language.md) | 2026-12-19 定稿 | 方案和文档修订各通过三轮独立评审。各分支以自然的中文说明业务，另列技术细节。 | 本仓报告 |
| 149、150、320、321、003 | [149、150 容量专项文档实施后独立评审](../../verification/149-150-regular-pay-capacity-document-review.md) | 2026-12-15 定稿 | 三范围文档实施后独评和整版确认通过。 | 本仓报告 |
| 321、322、323、003、005、017 | [CHNHCM-005 项目常设授权与第二批收尾分工核查](../../verification/005-standing-delegation.md) | 2026-12-15 定稿 | 方案和实施后各三轮独评通过。两项重大和三项普通均修正并独立复核。D 按效率和质量直接决定项目授权。 | 本仓报告 |
| 003、005、017、025 | [CHNHCM-003 未上线阶段最新功能与手工验收规则核查](../../verification/003-latest-feature-acceptance.md) | 2026-12-15 定稿 | 方案和实施后各三轮独评通过。建库与切换授权、实际挂载核对两项普通问题已分别修正并独立复核。 | 本仓报告 |
| 003、005、321 | [CHNHCM-003 薪酬评审范围与整版确认核查](../../verification/003-payroll-review-scope.md) | 2026-12-13 定稿 | 方案和实施后独评各三轮通过。方案两项普通和实施后一项普通均已独立复核关闭。第二批保持整版计数，第三批起新阶段按范围评审。 | 本仓报告 |
| 005、514、223 | [CHNHCM-005 授权与跨对象标准化分工复核](../../verification/005-x03-and-standardization-handoff.md) | 2026-12-09 定稿 | A、F 完成双向交接。E 独立评审三轮，旧标题书签的一个普通问题已复核关闭，连续三轮无重大。005 和 514 登记长期分工。 | 本仓报告 |
| 003、005、017 | [CHNHCM-003 未上线阶段原址升级约定复核](../../verification/003-local-acceptance-upgrades.md) | 2026-12-09 定稿 | 保管分支可按需升级原库，备份可复用、恢复演练按需。E 三轮独评通过，首轮开发环境适用范围已对齐并复核，未结零项。 | 本仓报告 |
| 003、005、014 | [CHNHCM-003 计划方案与实施后独立评审规范验证](../../verification/003-independent-review-rounds.md) | 2026-12-08 定稿 | 方案和实施后各完成三轮独立评审，两个阶段各有一项普通问题已整改并独立复核，均连续三轮无重大、未结零项。 | 本仓报告 |
| 517、004、014、025 | [CHNHCM-517 合并主线 133 项字段销项核对](../../verification/517-main-column-closure.md) | 2026-12-07 定稿 | 133 项按名全部退出，实存与例外均为零。两次主线新装均重跑成功，旧库按各域已覆盖的样本核回。 | 本仓报告，部分原件需权限 |
| 004、517 | [CHNHCM-517 存量 JSONB 整改清单复核](../../verification/517-jsonb-remediation-register-review.md) | 2026-12-04 定稿 | 126 个完整列名与基线实库逐一相符，全部待整改，已整改和逐列授权均为零。数据库迁移尚未启动。 [后续记录](../../verification/517-jsonb-post-main-review.md) | 本仓报告 |
| 004、013、025、316 | [CHNHCM-004 JSONB 字段选型与存量核对](../../verification/004-jsonb-column-review.md) | 2026-12-04 定稿 | 基线有 126 个 JSONB 物理列。004 本次授权清单为空，存量按所属对象逐步迁出。 [后续记录](../../verification/517-jsonb-remediation-register-review.md) | 本仓报告 |
| 005 | [CHNHCM-005 固定分支主线分工登记复核](../../verification/005-fixed-branch-workstreams.md) | 2026-12-03 定稿 | 已登记 A 的 X03 主线，B 至 F 的长期分工待确认。 | 本仓报告 |
| 014、005、006、134 | [CHNHCM-014 文档、来源与变更治理复核](../../verification/014-document-and-asset-governance.md) | 2026-11-29 定稿 | 五项初评问题及后续同类问题已修复。四轮自审核对了合同、来源、采用范围及历史证据，末轮未发现新增问题。私有附件按对象元数据查证。 | 本仓报告，部分原件需权限 |
| 405、012、119、003、502、124 | [CHNHCM-405 从人员名录提炼列表标准的评审与复验](../../verification/405-list-standards-review.md) | 2026-11-27 定稿 | 从人员名录提炼列表、部门树和验收样本标准。勾选时序及跨页返回两轮首败均保留。第 21 人及第 21 份任职返回经隔离实库复验，4496 已更新。 [后续记录](../../verification/142-retired-desktop-conditions.md) | 本仓报告，部分原件需权限 |
| 400、404、401、402、403、313、014 | [CHNHCM-400、CHNHCM-404 首次入职计划归档与主线复验](../../verification/400-404-plan-archive.md) | 2026-11-27 定稿 | 400、404 归档后条款与责任可追溯，主线 5 项实库测试通过。4496 持久卷与页面沿用原签收基线。 | 本仓报告 |
| 014 | [CHNHCM-014 验收记录目录与历史接续复验](../../verification/014-verification-catalog.md) | 2026-11-27 定稿 | 312 份原记录已补齐用途、结论及证据位置，原报告和原有字段保留。默认检索仍仅命中现行规范，本轮只验文档。 | 本仓报告 |
| 014、308、310、312、313、012、026、121、123 | [CHNHCM-014 M03 模块合同与共享条款导航复核](../../verification/014-m03-shared-clause-navigation.md) | 2026-11-27 定稿 | 5 类办理对象可从 M03 入口查到 4 份对象合同及共享条款。41 处链接均可定位，默认检索仍为 55 份现行规范。本次只验文档。 | 本仓报告 |
| 014 | [CHNHCM-014 现行规范默认检索复验](../../verification/014-current-standards-search.md) | 2026-11-27 定稿 | 默认检索与登记的 55 份规范逐份一致，“未保存”命中 23 份，“再聘”命中 8 份。部分替代范围须核对正文。 [后续记录](../../verification/014-verification-catalog.md) | 本仓报告 |
| 014、110、113、114、123、132、120、018、022、011、109、027、135 | [CHNHCM-014 部分替代与单项采纳导航复核](../../verification/014-clause-catalog.md) | 2026-11-27 定稿 | 21 份现行规范的 65 项后继关系均可按问题定位，7 项在审文稿条款可进入现行合同。默认全文检索与登记逐文件匹配 55 份规范。 | 本仓报告 |
| 014、011、013、023、114、118、119、120、121、128 | [CHNHCM-014 现行适用范围与 128 部分替代核对](../../verification/014-128-scope-and-replacement.md) | 2026-11-27 定稿 | 8 份原规范可查到 128 的部分替代，114 同时保留 123。默认全文检索覆盖相同的 55 份现行规范，历史产品结果按原批次查证。 | 本仓报告 |
| 511、014、008、011、012、013、118、119、120、121、131、138、203、204、205、301、306、308、500、502、507 | [CHNHCM-511 项目规范实施、归档评估与验收](../../verification/511-project-standards-implementation.md) | 2026-11-26 定稿 | 43 份存量逐份评估交接，301 的 17 项规则核到唯一现行定义。该批 6 份暂缓物理归档，另有后续迁移记录。 [后续记录](../../verification/511-physical-archive.md) | 本仓报告，部分原件需权限 |
| 511、014、016、017、112、120、124、125、127、129、130、135、139、300、301、304、307、308 | [CHNHCM-511 文档物理归档与历史引用迁移](../../verification/511-physical-archive.md) | 2026-11-26 定稿 | 46 份编号文档完成物理归档，六份原暂缓计划的规则及遗留工作已交接，产品结果沿用各自受测版本。 | 本仓报告，部分原件需权限 |
| 500、014、401、501、506、512、313、511 | [CHNHCM-500 人员模块实施路线图关闭与场景交接](../../verification/500-personnel-roadmap-closeout.md) | 2026-11-26 定稿 | 500 归档时逐项核对 8 个场景去向，合同与录用入职 4 项实库通过，浏览器和容量沿用各批原证据。 | 本仓报告 |
| 136、206、137、207、014、121、124、125、401、403 | [CHNHCM-136、CHNHCM-206 计划关闭与归档交接](../../verification/136-206-plan-archive.md) | 2026-11-26 定稿 | 136、206 的计划已关闭并移交，两类成本窗口完成复算，法律实体四项实库用例通过。80% 试点仍待 137 的自然交付样本。 | 本仓报告，部分原件需权限 |
| 116、125、131、133 | [CHNHCM-125 统一收口与116/131/133执行关闭](../../verification/125-roadmap-consolidation.md) | 2026-11-15 定稿 | 116、131、133 依责任移交关闭执行，六项目标汇入 125。该批未增加容量结果，原 P1 继续跟踪。 [后续记录](../../verification/125-target-adoption-and-current-validation.md) | 本仓报告，部分原件需权限 |
| 125、129、131、132、133、135 | [CHNHCM-133 容量收口准备与129/133状态核对](../../verification/133-capacity-closeout-preparation.md) | 2026-11-14 定稿 | 核对 16 组验收、121 份日志及容量分母，明确 129、133 的阶段边界，本轮未增加容量请求。 | 本仓仅有摘要，原件需权限 |
| 023、021、014 | [并行时间轴案例编号消歧记录](../../verification/023-parallel-case-identifiers.md) | 2026-11-03 定稿 | 并行案例编号与验收映射完成消歧，73 项治理回归和原件摘要核对通过，本轮未新增业务验收。 | 本仓报告，部分原件需权限 |
| 003、013、014、017、025 | [CHNHCM-003 开发测试环境收尾规范验证](../../verification/003-development-environment-cleanup.md) | 2026-11-02 定稿 | 环境收尾规则、模板和保留入口已核对，本次只读检查，未重新启停容器或运行业务。 | 本仓报告，部分原件需权限 |
| 015 | [CHNHCM-015 中文命名原则登记验证](../../verification/015-terminology-naming.md) | 2026-10-31 定稿 | 中文命名原则及生成结果已核对，存量词条未逐项认定合规。 | 本仓报告，部分原件需权限 |
| 001、002、003、006、008、014 | [CHNHCM-014 项目文档逐项修订与评审](../../verification/014-repository-document-revisions.md) | 2026-10-30 定稿 | 94 份原有 Markdown 逐项复核，3 处事实或来源问题及 32 项完善建议已处理，未重验产品。 | 本仓报告，部分原件需权限 |
| 001、002、003、004、005、006、007、008、009、014 | [CHNHCM-014 编号文档统一格式修订与评审](../../verification/014-numbered-format-migration.md) | 2026-10-30 定稿 | 001 至 009 的格式和审阅门禁经反例修复，44 项回归通过，原领域结论沿用。 | 本仓报告，部分原件需权限 |
| 014 | [CHNHCM-014 文档治理实施验证](../../verification/014-document-management.md) | 2026-10-30 定稿 | 文档登记、模板和检查器通过 36 项回归，未验证 M02 业务。 | 本仓报告，部分原件需权限 |
| 014 | [CHNHCM-014 文档治理评审修复验证](../../verification/014-document-management-review-fixes.md) | 2026-10-30 定稿 | 稳定 ID、历史定义和标题引用修复后通过 41 项治理回归，只核对文档。 | 本仓报告，部分原件需权限 |
