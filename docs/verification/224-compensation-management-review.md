# CHNHCM-224 薪酬管理原型的架构与功能对标评审

**建议保留现有领域分工，补齐待遇身份、奖金依据和调薪预算后，再用年度薪酬评审场景验收。** 224 对“这笔钱依据哪项制度、由谁核定、在哪份工资中采用、最终付给谁”已有较完整的设计。经理在预算内决定“给哪些人调、为什么调这么多、对今年和以后各增加多少成本”，以及员工了解“自己的薪酬因何变化”，仍缺少完整路径。

## 1 受评对象和交付边界

2026-12-02 评审 `wt-dev-c` 已提交版本 `1a98db990a1b9c205c6015c1ea7392a2be5b1d8d`。重点为 A 制度与薪标、B 任职定薪与待遇、E 调薪与奖金周期。C、D、F、G 用于追查薪酬决定如何进入工资、税费、福利、支付与成本。对标分别采用 Oracle PeopleSoft HCM 9.2、SAP SuccessFactors Compensation 与 Variable Pay、Oracle Fusion Cloud HCM Compensation。224 留存的 PeopleSoft 9.1 工资配置观察可追查历史菜单，各套件能力以所引官方手册为据。[224 图册及参照范围](../archive/specs/m09/224-compensation-payroll-prototypes.md) · [登记表](../governance/registry.json)

本版有 199 张图、14 条走查路径。图册列出的 51 组对象来自 M09 至 M15，其中 M09 有 3 组，周期、名单和分配预算另由 222 说明。这个数字回答了项目蓝图中的对象能在哪里看到，套件对标还须检查各角色能否完成一整项工作。已有产品验收覆盖计划、薪标、个人基本月薪或年薪核定，以及到工资工作台的单日历试算。二期多待遇、多日历、正式封存和履行，三期完整年度奖金仍待实施。本文的产品状态取自既有验收，本轮操作在离线图册进行。[蓝图对象与场景对照](../archive/assets/experience/224-payroll/design/coverage.json) · [M09 对象与规则](../architecture/target/modules/m09.md) · [一期实库与工作台验收](223-basic-pay-save-retest.md) · [223 阶段进度](../plans/223-compensation-payroll-roadmap.md#milestone-evidence)

## 2 概念、架构与内聚性

| 维度 | 判断 | 从业务结果核对 |
| --- | --- | --- |
| 概念完整性 | 现金薪酬的制度、个人决定和履行较完整。年度分配的建议依据、持续增资的预算计量、员工沟通覆盖较浅。 | 年基薪 180,000 元乘目标比例 12.5% 是目标 22,500 元。绩效 1.2、服务期 9/12 得 20,250 元，个人封顶后的 20,000 元仍是建议。经理预占、经办人确认授予、工资正式消费和银行到账各有记录。按既有额度 19,000 元，建议可保留，预占还差 1,000 元。[奖金计算 E05](../archive/assets/experience/224-payroll/screens/E05.png) · [预算与授予合同](../specs/m09/222-compensation-cycle-allocation.md#funding) |
| 架构统一性 | 核心事实各有负责人。日常和周期决定复用个人核定，M09 下发原约定，M10 持有映射、分段、采用与结果。 | 工时域确认 22 天，薪酬核给 25.50 元/天，核算得到餐补 561 元。年度奖金在授予前已经折算服务期，到工资时只消费一次。已封存的项目更正沿上一确认结果逐项求差，到账由 M14、成本由 M15 核对。[220 的职责和金额口径](../architecture/220-compensation-payroll-architecture.md#components) · [221 的采用与恢复](../specs/m10/221-award-delivery-adoption.md#receipt) |
| 内聚一致性 | 单个对象的历史、更正和授权设计较强。跨图使用同一人、同一项目或同一比例时，仍有下节列出的身份、状态和版本缺口。 | 制度版本、个人生效日和办理时刻可分别追溯。B02 同一份个人决定可以经历制度空档。C26 的两个任职各有日历，C28 收窄到主岗后也收起能反推出兼岗金额的合计。此处细分授权与双日历属于目标设计。[制度、任职及双日历复验](224-payroll-policy-access.md) |

共享工资配置的归属也值得保留。遇到某人缺映射时，D25 告知核算员由谁处理，C06 让配置管理员按稳定组成项维护共用规则，再回原工资期与任职。这样既能消除多人的同源缺口，也能保留历史采用。4380 一期有从个人输入补正映射的入口，常规的共享菜单及跨期覆盖检查仍是原型设计。[224 对现有入口和目标路径的对照](../archive/specs/m09/224-compensation-payroll-prototypes.md#shared-mapping-path)

## 3 四处会改变业务判断的缺口

### 3.1 同一笔奖金在主路径上先已授予，后又待首次预占

从图册选择「从年度名单到实际发放」。周期管理员在 E04 看到名单第 1 版的林禾“已授予”，操作指向原核定。沿同一路径到 E07，分配经理在名单第 2 版看到林禾的 GR-01 待预占 20,000 元。E23 又以 GR-01 确认首次授予。该路径注明 E21 是另一人的独立恢复分支，E04 的这笔已授予记录没有对应的分支说明。按 222，刷新名单后，已授予行的变动只能沿原核定处理。现图给同一参与人两种互斥的后续动作，无法据此验收首次授予的唯一性。[路径顺序](../archive/assets/experience/224-payroll/design/coverage.json) · [E04 名单变化](../archive/assets/experience/224-payroll/screens/E04.png) · [E07 待预占](../archive/assets/experience/224-payroll/screens/E07.png) · [E23 首次授予](../archive/assets/experience/224-payroll/screens/E23.png) · [222 原行处理](../specs/m09/222-compensation-cycle-allocation.md#grant)

建议让 GR-01 在首次授予前始终处于未授予状态，另用一行或独立分支呈现已授予后调岗的情形。用名单行、预占号、授予号串联复验，两条分支各有唯一的下一步。

### 3.2 按人发放的持续津贴缺少跨任职的唯一依据

224 承诺同一项目可按人或按任职享受。B09 的固定津贴和 B10 的餐补都落在具体任职，221 的持续待遇来源序列也以任期为键。按人年度奖金已有唯一发薪任职及跨日历消费约束。对于逐月发放的按人津贴，现有页面和下发合同尚未说明两份合格任职如何认出同一份待遇、哪份任职负责发薪、次月如何继续。两个日历分别取得各自合法的任职来源时，仅按各自来源去重仍可能多发一份。[224 待遇份数](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-configuration) · [B09 个人津贴](../archive/assets/experience/224-payroll/screens/B09.png) · [221 下发身份](../specs/m10/221-award-delivery-adoption.md#delivery)

二期可用同一人两份整月合格任职、两本不同支付日的日历验收。若制度定为每人每月 300 元，两岗合计应为 300 元，次月仍可领 300 元。切换为每岗每月 300 元，则当月合计 600 元。还要能从工资行追到当期承担发薪的任职。若企业允许换岗后继续享受，应由 M09 保留同一待遇及归属变更，M10 沿原件核对各期采用。

### 3.3 计划目标比例与年度奖金制度的关系需要写明

A15 的计划组成可以维护目标奖金的基准与目标比例，E16 的年度奖金制度也可以维护基准和目标比例。222 规定周期采用制度版本，E05 用 12.5% 解释奖金建议。图册没有交代两张图用于同一企业激励时，E16 引用哪一版组成项、是否允许覆盖，或两者是否代表独立待遇。两个样例数值相同，只能说明在该输入下计算相容。[A15 计划目标](../archive/assets/experience/224-payroll/screens/A15.png) · [E16 奖金制度](../archive/assets/experience/224-payroll/screens/E16.png) · [222 周期与名单](../specs/m09/222-compensation-cycle-allocation.md#roster)

用一笔未封顶的 100,000 元年基薪、全期服务、绩效系数 1 做反例。若同一奖金的计划比例变成 10%，周期仍显示 12.5%，两个候选目标分别是 10,000 元和 12,500 元。建议为同一待遇固定采用的条款版本，允许周期特例时写明适用期间和优先规则。若为两项独立待遇，分别保留项目身份。既有名单与授予应能解释当时实际用了哪一项。

### 3.4 周期调薪有个人结果，缺少经理作出决定的预算口径

E17 能按任职建册，E13 能把沈妍的月薪由 10,000 元调至 10,500 元并生成后继核定。工作表给出 5% 建议，尚未呈现该建议如何由绩效和薪带位置产生，也没有说明部门池应为这次调薪预占多少。假定 4 月 1 日生效、当年 12 月结、每年 12 个等额工资期且全期在岗，月增额为 500 元，本年增资为 4,500 元，年化增资为 6,000 元。池只剩 5,000 元时，按本年增资可以通过，按年化增资应提示缺 1,000 元。一次性奖金按授予额直接占池。持续调薪需要先约定用哪一种增资金额扣减余额。[E13 调薪决定](../archive/assets/experience/224-payroll/screens/E13.png) · [E17 任职名单](../archive/assets/experience/224-payroll/screens/E17.png) · [222 分配预算](../specs/m09/222-compensation-cycle-allocation.md#funding)

建议在周期上固定增资的计量口径，在经理工作表列出建议区间、例外、两种成本影响和本池实际占用。经理比较方案时只记录模拟结果。选定方案后，按周期口径预占额度，确认本行调薪时转为正式占用并形成后继基本工资。这样可以沿用 M09 的个人核定、预算及 M10 的持续采用。

同一生效日若既有绩效加薪 300 元又有普调 200 元，两项可以有不同的预算来源。按 215，一份任职当天只能有一份有效基本工资。可用同一份 10,500 元后继核定保留两项增资构成，分别查回其依据。Fusion 的工作表可将多项调薪合计写入工资并保留组成明细，可用来检验这种场景。[215 个人基本工资](../specs/m09/215-assignment-base-pay.md) · [Fusion 调薪组成与回写](https://docs.oracle.com/en/cloud/saas/human-resources/faiwc/implementing-compensation.pdf#page=324)

## 4 主要功能与主流套件对照

以下以经办人能完成的工作为比较单位。已确认的共享薪标和管理员直接维护按本项目口径评价。套件提供的地区差异、规划层级和股票激励，适用性取决于目标客户。

| 经办任务 | 224 已表达的深度 | 对照主流产品后的判断 |
| --- | --- | --- |
| 建薪酬结构、定位员工薪资 | 有职级定额、连续薪带、可选指导值、按日版本及计划共享。 | 共享月标适合统一薪带的企业。PeopleSoft 支持职级和可选薪档，Fusion 可配置地区差异，SuccessFactors 的薪资矩阵为薪资相对中点的比率及区间位置提供基准。对有市场定价需求的客户，还缺岗位匹配市场调查、分位数与内部薪带的比较。指导值可选，计算薪资比率前应明确中点定义。[211 已确认取舍](../specs/m09/211-compensation-configuration.md#policy-decisions) · [PeopleSoft 职级与薪档](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-base-compensation-and-budgeting/understanding-salary-grades-steps.html) · [SAP 薪资矩阵](https://help.sap.com/docs/successfactors-compensation/implementing-and-managing-compensation/creating-salary-pay-matrixes) · [Fusion 薪带差异](https://docs.oracle.com/en/cloud/saas/human-resources/faiwc/overview-of-salary-range-differentials.html)及[市场调查数据](https://docs.oracle.com/en/cloud/saas/human-resources/faohb/Compensation-Market-Data-Real-Time-SA-307.html) |
| 任职定调薪、津贴与周期外奖励 | 首次定薪、调薪、补录、更正、撤去、再聘和原件查询较深。B09、B10、B18 扩展到固定额、出勤单价和小时单价。 | 基本工资具备产品实绩。周期外专项奖励较弱。Fusion 允许经理在周期外独立授予即时奖。224 的 D05 消费已有授予，D16 处理非周期补发。若客户要发签约奖或即时奖，仍需能从人员或团队入口新办个人授予，自该笔追到工资。[B 类任职原型源稿](../archive/assets/experience/224-payroll/design/b-awards.json) · [D05 一次性输入](../archive/assets/experience/224-payroll/screens/D05.png) · [D16 非周期补发](../archive/assets/experience/224-payroll/screens/D16.png) · [Fusion 个人薪酬](https://docs.oracle.com/en/cloud/saas/human-resources/faucf/overview-of-individual-compensation.html) |
| 进行年度普调、绩效调薪和经理校准 | 有名单、授权分配、预占及落个人决定。团队工资结构、建议幅度、横向比较与可选方案的成本尚无完整走查。 | 这是最影响薪酬负责人和经理的差距。PeopleSoft 允许比较预算方案、套用调薪矩阵并调整个人建议。SAP 可按绩效和薪资位置设置指南，再由经理查看工作表。Fusion 可模拟团队分配、查看汇总并选用方案。先让经理按现权比较两套方案，再由有权人直接确认，符合 213 的办理约定。[PeopleSoft 预算比较](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-base-compensation-and-budgeting/base-compensation-budgets-plans.html)及[周期矩阵](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-ecompensation-manager-desktop/salary-plans-compensation-cycles.html) · [SAP 调薪指南](https://help.sap.com/docs/successfactors-compensation/implementing-and-managing-compensation/editing-guidelines) · [Fusion 方案模拟](https://docs.oracle.com/en/cloud/saas/human-resources/faiwc/overview-of-modeling-in-workforce-compensation-plan-worksheets.html) · [213 管理员维护](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) |
| 计算年度奖金及管理预算 | 单项目标、已确认绩效、服务折算、封顶、父子池、并发预占和未知提交恢复已有相应设计。 | 单一现金奖金的分配逻辑较完整。PeopleSoft 可按组织、团队、个人目标加权，SAP Variable Pay 可按年内任职历史、不同奖金基准和目标计算。可用上、下半年两岗验证适用边界。假设各占半年，年基薪分别为 120,000 和 144,000 元，目标分别为 10% 和 15%，系数均为 1 且无封顶，则应为 6,000＋10,800＝16,800 元。E05 的一组年基准乘 9/12 未覆盖这类制度。[E05 奖金建议](../archive/assets/experience/224-payroll/screens/E05.png) · [PeopleSoft 加权目标](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-variable-compensation/weighted-goal-levels.html) · [SAP Variable Pay 计算设置](https://help.sap.com/doc/9c2bad452e304745863e572cee884480/2611/en-US/SF_VarPay_Impl_EN.pdf#page=122) |
| 核算、追溯并对账 | 基本工资能从核定到试算。正式封存、逐项差额、工资单、个税、社保公积金、福利、资金和成本均有目标图。 | 薪酬交付工资的边界清楚，与 Fusion 按工资元素承接、PeopleSoft Global Payroll 按元素和日历处理的职责可对照。下游覆盖广，二、三期的完整性仍取决于实库、银行和总账回执。工资期试算回答本期如何计薪，经理的预算模拟回答选哪套调薪方案，两个结果有各自的用途。[221 核算与封存](../specs/m10/221-award-delivery-adoption.md#correction) · [PeopleSoft 处理结构](https://docs.oracle.com/cd/E16071_01/hr91pbr0/eng/psbooks/hgpy/htm/hgpy16.htm) · [Fusion 薪酬与工资元素](https://docs.oracle.com/en/cloud/saas/human-resources/faiwc/how-compensation-uses-payroll-elements.html) |
| 向员工解释薪酬、向负责人解释分配 | 目标页面允许员工查已发布的工资单及替代件，周期管理员可逆查一笔奖金的预算和到账依据。 | 工资单解释实际计发。要向员工解释新的基本工资、奖金及生效日，还缺调薪通知。解释年度雇主投入则需要汇总现金、福利和雇主缴费的总报酬说明。负责人也缺团队涨幅分布和例外比较。PeopleSoft 有 Total Rewards Statement，SAP 有奖金说明，Fusion 有经理沟通工作表和员工总薪酬说明。两类受众需分别授权。[224 的员工与管理员入口](../archive/specs/m09/224-compensation-payroll-prototypes.md) · [PeopleSoft 总报酬说明](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-administer-compensation/understanding-administer-compensation-total-rewards-statement.html) · [SAP 奖金说明](https://help.sap.com/docs/successfactors-compensation/implementing-and-managing-variable-pay/displaying-bonus-assignment-statements-in-people-profile) · [Fusion 经理工作表](https://docs.oracle.com/en/cloud/saas/human-resources/faqah/overview-of-workforce-compensation-plan-worksheets.html)及[员工薪酬信息](https://docs.oracle.com/en/cloud/saas/human-resources/facmc/view-my-compensation-information.html) |

离散薪档、自动晋档和跨计划统一津贴标准在 220 中已有启动条件。同一客户、职级、币种、频率、单位的同日共享薪标是已确认决定。地区薪带、跨币种预算、股权及长期激励可列入目标客户选型问题。若需要股权，首先要区分授予数量、归属日期和现金收入金额，再确定记录及结算的责任方。[220 范围](../architecture/220-compensation-payroll-architecture.md#components) · [Fusion 基本工资、晋档与个人激励](https://docs.oracle.com/en/cloud/saas/human-resources/faiwc/overview-of-compensation-setup.html) · [Fusion 股票授予信息](https://docs.oracle.com/en/cloud/saas/human-resources/faiwc/how-compensation-uses-payroll-elements.html)

## 5 复核结果和采用顺序

本轮在 Chromium 140.0.7339.186、1440×900，从离线图册选择年度奖金路径，逐站打开 14 个位置，对照 E04、E07、E23 的角色、图面状态与 E14 的到账记录。重跑 `python3 -B docs/assets/experience/224-payroll/design/reconcile-samples.py`，95 组来源或金额复核通过。重跑同目录的 `verify-package.py`，199 张交付图与留存的 2,237 项逐图检查记录相符。既有检查核对了预算缺口、授予号与工资消费。本次逐站检查发现了 E04 至 E07 的状态冲突。本轮产品行为以既有一期验收为据，竞品能力来自官方文档，未在竞品租户做同例交易。[跨图算例](../archive/assets/experience/224-payroll/design/reconcile-samples.py) · [逐图留存记录](data/224-payroll-policy-access/summary.json) · [原型与产品证据边界](224-payroll-policy-access.md)

1. **当前图册评审**将已授予分支与 GR-01 的首次授予分开。沿同一行验证首次、撤销草稿、重试和原授予更正，各步都能回到正确原件。
2. **二期待遇实施前**核清按人持续津贴的待遇身份、发薪任职和每期采用，用每月 300 元的双岗样本给出唯一结果。双日历基本工资首验继续按 221 办理。[二期首验](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial)
3. **三期奖金实施前**确定计划目标与周期制度的引用和版本，分别验冻结前调整、冻结后重算未授予行、已授予后按原件更正。与客户核实是否需要按年内岗位分段及多层绩效。
4. **年度调薪专项**优先补一轮可比较的部门调薪。两人分别处在薪带较低、接近上限的位置，经理对两种方案比较绩效建议、越带处理、本年与年化成本。确认后，预算占用可按既定口径复算，任职只新增一笔后继基本工资，员工能按权看到自己的通知。此场景宜作为对标薪酬管理的独立验收项。
