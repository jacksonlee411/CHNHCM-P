# CHNHCM

| 要完成的任务 | 从哪里进入 |
| --- | --- |
| 查业务规则、页面布局、交互、组件或工程标准 | [检索现行规范](governance/catalog/standards/README.md) · [按问题查规范与对象差异](governance/README.md) · [按模块查规格](specs/README.md) |
| 编写、实施或评审方案 | [在办计划](governance/catalog/README.md#catalog-in-progress) · [待启动计划](governance/catalog/README.md#catalog-not-started) · [待审文稿](governance/catalog/README.md#catalog-review) · [文档模板](templates/README.md) |
| 核验某批做过什么，找到受测版本及遗留项 | [按用途、关联编号查验收结论与证据](governance/catalog/README.md#catalog-evidence) · [验证专题](verification/README.md) |
| 查历史计划或办理归档 | [已关闭计划和保存位置](governance/catalog/README.md#catalog-closed) · [已替代等历史文档](governance/catalog/README.md#catalog-history) · [归档前逐项提炼与状态判定](governance/014-document-management.md#82-归档) |

## 当前规则

[人员主兼岗入口](specs/m04/507-job-information-tab.md#job-tab-layout) · [普通页面桌面视口及原生缩放](specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) · [共享页签](specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-tabs) · [交付阶段](adr/003-implementation-stages.md) · [候选预检](governance/137-actions-and-validation.md#13-减少正式候选的全量启动次数) · [文档类型与状态](governance/014-document-management.md)

## 当前交付与规格

F 分支持续按对象、责任方和证据跟踪目录完整性及页面差异。首批四项已关闭，组成项退出保护、录用查询与历史条件恢复、薪酬计划翻页均已按实际菜单复验。[514 长期跟踪台账](governance/514-cross-object-standardization.md) · [515 四项验收及手工入口](verification/515-priority-cross-object-acceptance.md) · [归档方案](archive/plans/515-priority-cross-object-interactions.md)

生效日期与办理目标的五批修复已完成。46 项逐项复验，十项发现关闭；4386 和 4497 均已沿用原库更新。[实施验收](verification/513-effective-date-selection-acceptance.md) · [46 项复验结果](verification/data/513-candidate/coverage.csv) · [513 归档方案](archive/plans/513-effective-date-selection-remediation.md#delivery-design) · [方案评审](verification/513-implementation-plan-review.md)

F 在 `ccbe494` 核查原清单外的 26 类工资对象，其中 14 类在该次同步时新增。六项发现的原始读数与修复后的验收分别见[513 工资对象续查](verification/513-payroll-date-history-assessment.md)和[223 工资历史原件复验](verification/223-annual-bonus.md#5-工资历史原件奖金撤改和部门额度)。

薪酬工作分为基本工资试算、复杂待遇及结算、完整奖金周期三个产品阶段。第一阶段已在 4380 交付，原始证据见[基本工资试算实施验收](verification/223-basic-pay-trial.md)。从核定保存直接试算的复验见[一次保存到试算](verification/223-basic-pay-save-retest.md)。按工资期查找主兼岗、补正映射及查回试算的验收见[工资工作台列表复验](verification/223-payroll-workbench-list.md)。二期双岗试算、个人待遇、具名资格、共享对应及主岗权限已在 4380 交接。餐补、双主体正式封存与连续更正履行在首次独立验收后整改，三个分项已用合成资料在 4380 通过本地技术复验。地区参数核准、外部渠道回执和业务方签收仍待完成。[二期后段整改复验](verification/223-settlement-reconciliation.md) · [首次独立验收](verification/223-phase-two-settlement-review.md) · [226 固定样本](verification/226-payroll-settlement.md)。年度奖金归三期。[225 产品验收与操作入口](verification/225-payroll-product-acceptance.md) · [225 双任职双日历与个人待遇实施方案](archive/plans/225-two-calendar-trial-and-allowances.md) · [方案逐轮评审](verification/225-two-calendar-plan-review.md) · [二期首个验收样本](specs/m10/221-award-delivery-adoption.md#two-calendar-trial) · [本次路线图复核](verification/223-payroll-milestone-review.md)。按角色评审全流程、核对 PeopleSoft 参照及工资映射入口，见[薪酬与工资页面原型图册](specs/m09/224-compensation-payroll-prototypes.md)。制度到期与删除、任职授权和双日历权限对照见[212 与 224 原型复验](verification/224-payroll-policy-access.md)。制度、个人授予和工资结果的责任及验收样例从以下入口查询。[总体架构](architecture/220-compensation-payroll-architecture.md) · [下发与采用](specs/m10/221-award-delivery-adoption.md) · [周期名单与分配预算](specs/m09/222-compensation-cycle-allocation.md) · [五项设计与三阶段路线图](plans/223-compensation-payroll-roadmap.md#matrix) · [设计评审](verification/223-compensation-design-review.md) · [七阶段原型复审证据](verification/224-payroll-prototype-rounds.md)

制度、个人待遇和年度分配能否支持经理作出薪酬决定，可查四个反例及与 PeopleSoft、SAP SuccessFactors、Oracle Fusion 的功能对照。[224 薪酬管理原型评估](verification/224-compensation-management-review.md) 四项整改后的业务结果见[图册走查入口](specs/m09/224-compensation-payroll-prototypes.md#core-decisions)及[逐项复验](verification/224-payroll-core-decisions.md)。 212 与 224 对照 408 的删除、整版计划、全期薪标、映射维护和职级入口见[维护对齐复验](verification/224-payroll-maintenance-alignment.md)。

人员详情 219 的四项实施评审问题已整改并复验。职务更正和撤去显示当次前后值，持有原件阅读权的人员可打开准确修订，同部门换职务可按字段查回。固定 4380 已复核操作者与来源的组合筛选、薪酬日期轴、所选核定和「生效期间」，保留原库供用户验收。[整改复验](verification/219-personnel-change-log-implementation-retest.md) · [原实施评审](verification/219-personnel-change-log-implementation-review.md) · [字段复验](verification/219-pay-effective-period-label.md) · [原实施验收](verification/219-personnel-change-log-implementation.md) · [归档方案](archive/plans/219-personnel-change-log-and-pay-decisions.md)

薪酬专员从人员名录的所选任职办理基本月薪和职级基本年薪，按核定生效日期查看个人工资、期间内各版制度、核定时依据及原回执。4380 已保留可复查的主岗月薪、兼岗年薪和按日调薪样本。[业务与页面](specs/m09/215-assignment-base-pay.md) · [月薪验收](verification/214-assignment-base-pay-implementation.md) · [年薪验收与固定环境](verification/217-assignment-pay-implementation.md) · [核定生效日期与制度分段方案](archive/plans/218-assignment-pay-policy-periods.md) · [218 验收与样本](verification/218-assignment-pay-policy-periods.md) · [217 归档计划](archive/plans/217-assignment-pay-next-stage.md)

薪酬管理员从「设置 → 薪酬配置」维护薪酬计划和职级标准。管理员与查询者可查看当日有效的企业通用月薪计划，再按日期核对专业月薪、运营月薪和管理年薪。[业务方案](specs/m09/211-compensation-configuration.md) · [后台页面](specs/m09/212-compensation-configuration-pages.md) · [已归档的实施路线图](archive/plans/210-compensation-configuration-roadmap.md) · [八组联合验收](verification/210-compensation-i3.md) · [固定环境当日样例](verification/210-compensation-list-retest.md)

按[在办计划](governance/catalog/README.md#catalog-in-progress)查询交付，按[模块规格](specs/README.md)查业务边界与验收条件。设计决策、采用范围及替代关系见[编号登记](governance/registry.json)。跨域开发从[模块化单体与领域边界](architecture/004-repository-layout.md)、[上下文登记](architecture/contexts.json)及[目标架构](architecture/target/README.md)进入。

本地账号、部门授权与指定岗位核编的办理规则见 [028 客户管理员合同](specs/x03/028-local-account-and-authorization.md)。从管理页面授权到业务办理、共享角色停用及旧库账号同卷重启后的结果见 [T05 开放前验收](verification/027-t05-opening-acceptance.md)。[027 实施计划](archive/plans/027-x03-local-access-rollout.md) · [T04 管理入口及恢复](verification/027-t04-access-management.md) · [00058 存量授权升级](verification/027-public-00058-grant-upgrade.md)

客户安全管理员可逐份授撤指定任期的个人基本工资查询。固定 4627 入口和已验范围见 [030 实施验证](verification/030-assignment-base-pay-access.md)。设计业务角色并分配任职和专业范围，查 [034 组合授权](adr/034-business-role-and-data-scope.md)、[032 HCM 业务角色目录](specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)和 [035 受保护对象与访问范围](architecture/035-hcm-protected-data-and-access-scope.md#scope-dimensions)。[031 薪酬经办实施方案](archive/plans/031-assignment-base-pay-write-access.md)接续定向查询，已接入逐份薪酬办理范围。A 的 4627、4631 授权样本和 C 的 4380 工资端复签，以及两会话保存结果见 [031 实施验证](verification/031-assignment-base-pay-write-access.md)。

工资核算员按薪资责任主体、工资定义和具名组办理各岗工资。036 的 T04 已完成。三处升级对账、工资反例和实际远程分片见[T04 验收](verification/036-payroll-group-authorization.md#t04-acceptance)。许澄的两种合计、撤权与保存顺序以及 A 的 4627、4631 原址见[产品验证](verification/036-payroll-group-authorization.md)、[036 归档方案](archive/plans/036-payroll-group-authorization.md)和[方案评审记录](verification/036-payroll-group-authorization-plan-review.md)。

HR 评审权限管理时，可先体验按生效日期调整角色的九张核心参考稿，再按「账号、角色、授权」查看原图和 47 条逐页或逐态对标记录。[九张核心参考稿](specs/x03/prototype/033-core-pages/index.html) · [033 权限管理原型图册](specs/x03/prototype/033-access-management/index.html) · [033 权限管理功能核对表](archive/plans/033-access-management-prototype-design.md#x03-functional-coverage)

## 验证与历史批次

跨对象调查定稿保留当时的受测版本、逐轮新增和浏览器观察值。[514 首轮调查](verification/514-cross-object-ui-assessment.md) · [514 十一轮检查](verification/514-cross-object-standardization-rounds.md)

后台维护的五阶段复评、最终构建 45 行结果、两个固定用户入口与长期规则承接见[408 完整验收](verification/408-catalog-maintenance-phase5.md)和[归档计划](archive/plans/408-catalog-maintenance.md)。

[已关闭计划](governance/catalog/README.md#catalog-closed)保留各份的执行及采纳状态，可按原编号打开归档正文。[全部验证记录](governance/catalog/README.md#catalog-evidence)可按关联编号查找原评审、实施和复验。归档依据见[511 首轮逐份评估](verification/511-project-standards-implementation.md#plan-dispositions)、[首批物理归档与交接](verification/511-physical-archive.md)、[500 人员场景交接](verification/500-personnel-roadmap-closeout.md)及[136 节流观察与 206 法律实体验收交接](verification/136-206-plan-archive.md)。

## 本地运行

[本地开发与运行](guides/017-local-bu-development.md) · [并行环境与数据保护](guides/134-parallel-development-baseline.md) · [手工环境更新](adr/003-implementation-stages.md#acceptance-environment-update) · [自动资源收尾](guides/017-local-bu-development.md#local-runtime-cleanup)

## 来源与历史资产

[来源与历史版本](reference/README.md) · [三类资产合同](assets/006-preservation-contract.md) · [资产登记](assets/inventory.json) · [体验](assets/experience/README.md) · [业务](assets/business/README.md) · [验证](assets/verification/README.md)

## 待评审草案

[待审文稿](governance/catalog/README.md#catalog-review)按文稿状态检索，计划是否已关闭另见执行状态。

## 历次设计与实施记录

[验证专题](verification/README.md) · [4496 入职原单与岗位验收](verification/404-4496-acceptance.md) · [已关闭计划](governance/catalog/README.md#catalog-closed) · [全部编号与原始登记](governance/registry.json)
