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
