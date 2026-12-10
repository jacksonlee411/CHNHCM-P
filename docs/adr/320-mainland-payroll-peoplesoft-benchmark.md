# CHNHCM-320 中国大陆薪酬与 PeopleSoft 的功能对标

## 1 决定与适用范围

自 2026-12-09 起，本项目薪酬功能以 **PeopleSoft 为对标产品，地域限中国大陆**。对标从企业怎样定薪、调薪、发奖金开始，直到核算员能解释每个人的实发工资，支付、参缴、税务和财务经办人能分别对账。大陆用工涉及非居民、跨年补发、异地参缴等情形时，按大陆义务分析；港澳台、其他国家的本地算薪和美国的 Payroll for North America 均在范围外。[用户决定登记](../governance/registry.json) · [逐项缺口与证据](../verification/320-mainland-payroll-gap-assessment.md)

基础薪酬参照 Human Resources 的基本薪酬、薪资管理和浮动薪酬，以及 eCompensation 的周期分配。核算参照 Global Payroll 共用引擎、Global Payroll for China，按接口需要查 Absence Management、ePay、Payroll Interface 和总账。外包接口、离散薪档、特定行业审计等按其业务触发条件分别评估。[Oracle 基本薪酬](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-compensation-and-budgeting/salary-administration-plans.html) · [Oracle 中国工资业务](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/global-payroll-china-business-processes.html)

## 2 取证和采用

1. 优先查本地 PeopleSoft。记录实例、组件、样本键、可见字段、采用结果与处理状态。菜单、参数页、已保存记录、历史结果和本次执行各有各的证明范围。
2. 用 CubeBox 在固定提交保存的实机调查、业务原型与算例补充反例。注明原型运行和客户自定义 PeopleSoft 实验各自的版本。CubeBox 的分期、暂缓数和验收结论只描述原项目。
3. 用 Oracle PeopleBooks 查清组件的业务语义、版本差异和本机缺样的能力。大陆法定口径再以适用于该地区和期间的主管部门文件核对。采用不同对象或交互时，以角色能办成的事、最后写入的事实和可复算结果作判断。

早期设计采用过 Fusion、SAP 等来源。220 第 4 节和 224 的图注保留原采用来历。自本决定起，新增功能的对齐判断依上列基准；原有业务合同、合成案例和已经验过的结果仍按各自版本引用。[220 历史采用说明](../architecture/220-compensation-payroll-architecture.md) · [224 逐页原型](../specs/m09/224-compensation-payroll-prototypes.md)

## 3 在本项目中的落点

M09 持有制度、个人核定及预算授予，M10 持有计薪采用、核算、工资累计、封存及工资单。M11 持有扣缴评估和所得确认，M12 持有参缴义务和工资实扣，M14 持有资金履行，M15 持有成本及过账。保留 Go 权威、显式适用范围、当前授权、准确原采用和不可变修订。PeopleSoft 的 SetID、维护审批、页面名称及客户扩展示例各按本项目已有合同判断。[领域合同](../architecture/220-compensation-payroll-architecture.md) · [后台维护](213-administrator-maintenance-and-effectivity.md) · [中国大陆责任与账本](../architecture/target/04-china-localization.md)

每项差距记录对照对象、项目已有行为、缺少的办理结果、后果、主责及可复查的样例。优先级用于讨论投入顺序；实施范围、迁移和派工仍按现行路线图与各批授权办理。对照清单将核算与相邻系统、按需能力分别定位，便于以后按原编号复查。[缺口分析与复验条件](../verification/320-mainland-payroll-gap-assessment.md#priorities) · [逐项来源索引](../reference/320-mainland-payroll-coverage.csv) · [三阶段进度](../plans/223-compensation-payroll-roadmap.md#milestone-evidence)

<a id="before-design"></a>

## 4 每批在设计前对照实物

每个批次在**画原型、确定项目字段、编写 Go 逻辑之前**，先从本地 PeopleSoft 的正常菜单追到本次涉及的组件、页面、字段及选项。用同一个样本查明谁可办、对象身份和所属范围、默认与生效条件、保存或运行改变了哪条事实、取消或更正后谁能查到原件。项目域维护者在现有对象合同的相应条款留以下四列，原型、实现及回归引用同一条款。跨域交接各自列出提供和采用的原件。[各批次及首批示例](../plans/321-mainland-payroll-peoplesoft-roadmap.md) · [业务对象与保存单位](../architecture/316-object-and-configuration-models.md#business-object-register)

| PeopleSoft 原件 | 实际办理 | 项目采用 | 差异与辨别样例 |
| --- | --- | --- | --- |
| 版本、菜单、组件/页面、原字段和选项的中英文名、合成样本键、来源位置 | 角色、前置、单位或粒度、取值日、动作、结果与证据层级 | 已有词条或拟用首选名、领域及正常入口、沿用的对象关系和行为 | 逐项说明沿用什么、改变什么、为什么，给出能区别两种做法的预期结果及复验去向 |

实机只见搜索或运行控制页时，先补查有权限的合成样本，分别记录页面所见、实际保存和运行结果。版本没有该能力或本机不能复现时，写明已查的最近组件、具体缺项、对应版本的 PeopleBooks 章节及可证明的范围。未取得的原文字样标待查。CubeBox 提供既有对照和反例，地区和期间的税费口径取自相应主管部门。评审者据此逐项检查设计，实施后再从项目正常入口查实际结果。[本机实查授权](../guides/134-parallel-development-baseline.md#local-peoplesoft-validation) · [已有实物证据](../verification/320-mainland-payroll-review.md#native)

<a id="source-names"></a>

## 5 首选名称与来源原名

**业务含义一致、原名符合项目规范且项目尚无首选名时，优先沿用 PeopleSoft 原名。已有首选名时统一使用项目名称，并保留 PeopleSoft 中英文原名供检索。** 若项目尚无首选名且原名不符合 015，按 015 选定首选中文名，在同一条款保留原名并说明改名原因。官方中文未取得时标待查，保留已核英文及组件标识供检索。同一个词若指向不同对象、金额或动作，在各自对象合同写明定义、单位、保存者和办理后果。一项源功能由多个域承接时逐项映射，现有词条改名保留稳定 ID、历史别名及原引用。[015 命名规则](../governance/015-terminology-naming.md) · [17 术语表](../architecture/target/17-terminology-glossary.md)

2026-12-09，用户决定将 M10 的「工资组」更名为**薪资组**。本机中文 `GP_PYGRP`、`JOB_DATA` 任职薪资页及工资结果页都可定位到同一发薪分组。首选名从现行术语、合同到后续产品入口统一为「薪资组」，「工资组」保留为历史别名，`Pay Group` 保留为来源英文。稳定词条 `m10-payrollgroup`、组身份和按日归属沿用。其他术语按对象逐项判断，建议与已决定的名称在路线图分别标明。[逐批命名计划](../plans/321-mainland-payroll-peoplesoft-roadmap.md#name-plan)

扣款的「按本期实扣额转」与「按应扣额转，付款方垫付差额」须分别解释当期和次期应转。菜单、按钮及提示按 012/514 对齐同一动作的后果，字段与对象的特有差异写回所属合同。产品金额、日期、状态和权限由 Go 按本项目合同判断。[薪资组词条](../architecture/target/17-terminology-glossary.md#term-m10-payrollgroup) · [扣款样例](../specs/m09/prototype/320-mainland-payroll.html#deduction) · [共享动作](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-actions) · [跨对象差异](../governance/514-cross-object-standardization.md)

<a id="batch-specs"></a>

## 6 各批分支的业务规则与实施技术规格

十批中的每一批，A–F 各分支须就自己承接的工作建立并维护相互对应的业务规则文档（`business_spec`）和实施技术规格文档（`technical_design`），两份分别维护。所属对象已有同类型现行规格时，在两份原文分别建立本批可定位的条款并保留稳定 ID。缺哪一份就按 005、014 登记建立哪一份。两份都写明本批、责任分支和对应条款。领域规则以所属域的业务规格为准，同一规则在接口、页面、工资结果和更正历史中沿用同一对象、金额口径和动作含义。批次工单引用这两个位置及受评版本。待命分支在实际承接该批工作时履行同一要求。[业务规则模板](../templates/business-requirements.md) · [技术规格模板](../templates/technical-design.md) · [分支和领域分工](../plans/321-mainland-payroll-peoplesoft-roadmap.md#branch-work)

每批取证同时查本机和**编制时最新公开的 PeopleSoft HCM**。从 Oracle HCM 官方入口确认 Update Image 与核对日期，打开本对象对应版本的 PeopleBook，核同一组件、页面、字段、选项和结果。业务规则区分原厂交付能力、可选配置、当前样本所选值及客户自定义，说明本机所见、最新资料所述、项目采用及其理由。例如本机 `GP_DEDUCTION / TERM DED` 显示部分扣减和欠款选项，样本未勾选相应设置。CubeBox 的 212 奖金规则是原生环境中的客户实验。两者各按可证明的范围使用。官方中文待核的保留原英文。国内法定参数另核所属地区和生效期间。原件只见搜索页或新旧版结果尚不能判断时，写明可证范围及受影响条款。评审或研发期间若相关新版改变本批行为，依 003 复评两份规格中受影响的条款并更新反例。既有工资保留当时实际采用的规则、地区和期间。[Oracle HCM 当前文档入口](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [本机实查及取证边界](../verification/320-mainland-payroll-review.md#native)

业务规则写清采用的名称、对象和动作、事实由谁保存、实际办理的结果及反例。技术规格按同一规则 ID 写清本项目怎样实现和复验。源件对照先于原型、项目字段及 Go。两份规格作为同一交付的方案共同接受至少三轮独立评审，末两轮均无重大且发现项全部整改并独立复核，方可据以实施。实现后对实际交付按 003 重新起算独立评审。工程团队可在同一轮核多分支的交接，两份规格均须能查到所评条款和结论。已核对的原件按版本与条款复用，分支只补本次新增的选项、差异及验收结果。[003 两阶段评审](003-implementation-stages.md#independent-review-rounds) · [014 登记及修订](../governance/014-document-management.md#81-新建及修订)

只要求完成功能本身所需的业务事实。例如更正待遇直接选原核定并保存变更值，原值、操作者、时刻和差异由系统记录。线下已付登记按原支付身份防重，已有来源直接引用。对本批已有及拟增的字段、材料或办理步骤，用具体后果判断缺少它会算错哪笔钱、写错哪条事实或放行哪项未获授权的动作。发现无关要求时，在本批两份规格定位旧条款，同步移除页面、接口与 Go 的强制条件，保留已发生的业务、历史修订和当前读权。普通维护由有权经办人一次办理，不增理由码、证明附件或二次审批。PeopleSoft 中的审批流、项目多轮评审及外部投产回执均不转为经办前置。付款权限、已发生的资金事实及真实渠道应答依相应对象合同分别处理。[213 后台维护及直接生效](213-administrator-maintenance-and-effectivity.md#maintenance-actions) · [128 授权核验](128-authorization-evidence-removal.md)
