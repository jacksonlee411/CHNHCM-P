# CHNHCM-228 薪资组、逐人项目资格与日历试算业务规则

## 1 办理对象与来源

321 第 1 批由 C 维护本业务规格和 [221 第 9 节技术规格](221-award-delivery-adoption.md#batch1-eligibility)。HR 在具体任职上确认待遇，工资经办人选择其计薪归属、逐项核对本月资格并试算。M04 交任期，M09 交核定与个人待遇分配，M10 保存归组、日历、逐项判断和工资原行，X03 依当前身份授权。[批次派工](https://github.com/jacksonlee411/CHNHCM-P/issues/148)

联验按 E 的 M04-BR-015（506 第 6 节、403 第 9 节）取“321 联验许澄”：主岗自 2027-04-01 起，兼岗自 04-21 至 05-01 前，同一笔 04-22 生效的地点由乙更正为丙。四月覆盖仍为八个工作日；05-01 在结束前的 S0 有段，在结束后的 S1、地点更正后的 S2 均无段。F 的 X03-BR-009 核原组工资读权，010 核当期全部归属段的试算权，011 核按份撤权后旧页和原号的现权。M09 个人核定、待遇原件由 M09 读口判权。E 已交真实原号，主岗原试算 8,000.00 元及其原采用与兼岗两版分别复读；同候选复验另记。[E 最终规则](https://github.com/jacksonlee411/CHNHCM-P/blob/5f34911d4f2a945ce5686be84b0eba4270437e41/docs/specs/m04/506-job-information-records.md#m04-br-015) · [E 实测与原号](https://github.com/jacksonlee411/CHNHCM-P/issues/146#issuecomment-7608360016) · [F 授权交件](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7607905979)

2026-12-11 核对 Oracle HCM 当前目录为 9.2 Update Image 56。本机 HR91DMO 9.1 沿用已保存的中文 PIA 原件。本次重读 X1 保管的页面提取，并将 P01–09、P12、P13、P15 对到 CubeBox 固定提交 `2deaf927` 的 108 清单。P03 提取摘要 `87ec3848408d`，P04 成员 `6d5647cdca90`，日历 `bf53cd8b8f75`。下表的历史金额与当期手册分别取证。[本机任职和工资原件](../../verification/320-mainland-payroll-review.md#native) · [CubeBox 108 取证清单](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/reference/payroll-108-peoplesoft-evidence.json) · [Oracle HCM 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html)

| PeopleSoft 原件 | 实际办理与可证范围 | 项目名称与采用 | 辨别结果 |
| --- | --- | --- | --- |
| CORE-004/029，P01 支付实体、P02 `GP_PYGRP`，`JOB_DATA` 薪资页 | `K6CHNBI / K6CHNMONTH` 的 Defaults 含 `K6CMONTHLY`；`K6002/0` 的 2008-01-01 任职选此薪资组。9.2 允许个人采用另一资格组。 | M04 确定哪份任职。M10 薪资组给默认项目资格组，按日计薪归属可指定实际资格。 | 同一组内只改乙。主岗、兼岗各查自己的归属和日历。[Oracle 分组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html) |
| CORE-028/035，P03 `GP_ELIG_GROUP`「适用资格组」、P04 `GP_ELEMENT_GROUP`「元素组成员」 | `K6CMONTHLY` 含五个元素组。`CN EG EARNINGS` 共 19 项，首屏五项可见“按受款人／按适用资格组”。9.2 的 Eligibility Assignment 决定仅在逐人分配后纳入，或按组自动纳入。 | 对持续津贴采用逐人分配。M10 重用同一项目资格选择，按稳定的薪酬组成项区别不同津贴。M09 持有实际分配、发薪任职和有效段。本批沿用既有正常工资项目，不建立通用嵌套元素目录。 | 允许一项待遇仍需该人的有效分配，另一项待遇即使映到同一工资项目也可独立计入。[资格组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-eligibility-groups.html) · [元素组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-element-groups.html) |
| `GP_ED_PYE` 逐人分配，P15 日历「不包含的元素」，P05/P09 生成控制 | 008 的个人分配调查为组件详情，未取得该样本勾选 Apply 并完成当期核算的结果。9.2 说明 Apply、资格组和日历排除的顺序。本机 `MONTH SALARY` 采用 `CN GC ACTIVE`。 | 有效且发给本任职的 M09 分配对应 Apply；撤去、截止、改派按当期事实判定。M10 按本期在岗段、已发布日历和工资定义选规则。单次输入、日历逐项排除及生成控制覆盖的独立办理和数量解析由 321 第 2 批承接。 | 本批三人都在岗、日历允许、无单次覆盖、相同固定月额。本月乙仍有分配，丙没有分配，两种原因可辨。[Oracle 资格次序](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/element-eligibility.html) |
| CORE-005/020/022，任职「薪酬」、P06 费率代码、P05 收入、P07 舍入、P08 折算 | 2008 年 `K6CBS1` 年额 75,000、月额 6,250。`CN RC BASE SALARY` 引此代码，月薪另有生成条件。工作日折算样本分子、分母均取工作日。 | M09 按合同存元/月、元/年；M10 按共享映射版本、完整日历分母、实际覆盖及比例，用精确值累计并按人民币分舍入。 | 年额十二期仅换算一次。2,200 × 10/30 得 733.33 元，改为 8/22 得 800.00 元。[HR 基本薪酬](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-compensation-and-budgeting/salary-administration-plans.html) |
| P12/P13 工资处理清单与运行类型，期间、日历、日历组及 `GP_RSLT_CAL_RUN` | `K6CHNPAY` 指向 `CN PR PAYROLL`。2006 年第二本工资日历 `K6CM06M01JANPAY` 原收入为 3,409.09 和 2,727.27 元。 | M10 以所属期和具体组的成员日历试算，保留原结果修订；支付日期另存。 | 调支付日再次试算，上一版仍按原书签查看原支付日期。本次试算新增应付笔数为零。[Oracle 日历](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/creating-single-calendars.html) |

## 2 个人基本工资与普通误录

HR 打开「人员名录 → 任职 → 薪酬 → 更正本次核定」。原金额、原业务原因和采用依据带入，修改获权字段即可保存，普通更正表单撤下本次更正缘由。系统记录同一核定身份的前后修订、操作者和时刻。填写过的原业务原因和历史更正说明依当前读权查阅。真实调薪、撤去分别沿用其业务原因和撤去缘由；首次定薪与已接受报价金额或口径有差异时仍须按 216 显式确认差异并留原采用。已有报价人民币月薪 4,800 元，首次决定 5,000 元，缺差异确认须拒绝并且不产生核定，补确认后才能接受 5,000 元。[M09-BR-011](../m09/215-assignment-base-pay.md#m09-br-011) · [216 报价差异](../m09/216-assignment-base-pay-contract.md#accepted-offer)

<a id="m10-br-001"></a>

## 3 M10-BR-001 任职归组和当期实际资格

每份发薪任职按生效日及分摊份额从所属薪资组继承默认项目资格组。有归组权者可在该份额改选实际资格组，或恢复沿用默认。常规组纳入已核给待遇，基本工资组排除持续津贴。本批另允许选择“常规，除指定津贴”，用已登记映射的具体持续津贴确定排除项。相同组成项在多份归组中可复用同一资格组。无须另建薪资组、复制日历或撤去个人分配。同一份额只改比例或业务依据时保留原资格选择，恢复默认须由经办人明确选“沿用薪资组默认”。一个结果项目可汇入多种津贴，排除一项仍要计算其他符合条件的组成项。选项随薪资组、归属各自修订，生效日前采用原规则。

在「计薪归属」选择具体任职和生效记录，更正已有份额带出原值。普通误录直接改，原归组修订、实际任期和已试算版本可查。新任职按实际起日；正常后续转组按期首。既有生效段的误录从真实生效日更正，保留独立后继段。当业务要求另办真实聘用或调动时使用原办理依据。[按日归组及日历](221-award-delivery-adoption.md#pay-groups)

<a id="m10-br-002"></a>

## 4 M10-BR-002 逐项资格与原试算

实际资格组、个人对该组成项的分配、相应发薪任职及所属期均匹配，才计持续津贴。工作台和试算用同一判断。获权核算员可在工资来源或试算原件核对纳入、资格组排除、本期本任职无可采用分配。未计项无应得工资行；有分配被排除仍保留该次采用的分配依据，本任职没有匹配分配时只陈述本期本岗的结果。按人津贴可在另一岗发放，改派去向须另有读权。原试算按试算号和原行号读取当时的资格、分配、规则、日历及金额，读权按当前的原归属核验。

| 正常入口与合成样本 | 当期独立预期 |
| --- | --- |
| 人员薪酬核主岗 8,000，兼岗 2,200；四月兼岗从 2027-04-21 起。工资工作台按同人两任职试算，再只更正兼岗归组。 | 误入自然日组为 10/30、733.33，合计 8,733.33。改回工作日组为 8/22、800.00，合计 8,800.00，兼岗增 66.67；主岗仍为 8,000.00。单改支付日仍为 800.00。各版按原号查回。 |
| 同一薪资组的甲、乙前期均有效获分配固定月津贴 300.00 元；另一项 120.00 元作正对照。两人本月的金额、日历、映射及分配相同，只让乙本月改用排除前项的实际资格组。 | 前期分别 300.00 + 120.00。甲本月仍为 420.00；乙本月前项被资格组排除，后项仍为 120.00。两项可采用相同结果项目。前期各自原采用可查。 |
| 丙同组，采用允许该 300.00 元津贴的资格组，有基本工资且整个所属期在岗，仅缺此项个人分配。 | 能完成基本工资试算。以丙自己的待遇记录验证确未获该项分配。工作台显示“本期本任职无可采用分配”，不生成金额行。无须以另一人员的待遇填补空缺。 |
| 另用 225 的沈青，两岗均持续有效。按人津贴 300.00 元四月主岗发、五月起改派兼岗。 | 两期均只计一份。各期另一岗只显示本期本任职无可采用分配。单侧读者看不到另一岗的分配去向。 |
| 从试算原行回钻原核定、归组及当期资格；分别用原范围读者及已撤权读者打开同一书签。 | 获权者回同一原件、原期、原行。乙的分配更正后若撤历史来源读权，仍有原组工资读权者可查获权金额，看不到逐项历史依据及其链接；只读者不能试算。撤原组读权后，同号按 F 的矩阵拒绝。 |

同月内只在可计段要求有效映射。例如，四月自然日组上半月只计基本工资，下半月有资格且已有映射，300.00 元月津贴计 15/30，基本工资 8,000.00 元时合计 8,150.00 元。当前月的分配、资格与映射未变，仅下月撤回待遇或补齐前月映射使已排除项完成采用时，本月候选仍可确认。封存沿用候选所记的原金额、原行、下发及当时的收件、采用状态。本月分配确已变化则标待重算。

现有页面参照 224 的个人核定、计薪归属、成员日历、试算明细。归组每一份额显示薪资组、分配比例和实际资格组；试算详情在按需展开的依据中分别显示所用项目、分配状态和资格来源。编辑草稿取消后回原任职、生效日与选行。旧“工资组”、Pay Group 检索及跨入口返回由 A 接入。[224 原型](../m09/224-compensation-payroll-prototypes.md#hr-pay-groups) · [225 原试算](../../verification/225-payroll-product-acceptance.md) · [319 原行](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710)
