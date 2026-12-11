# CHNHCM-040 薪资组目录、任职与工资原件入口业务规则

登记信息：[文档登记](../../governance/registry.json)。范围为 321 第 1 批 A 的既有入口及往返，派工基线 `main@96be6916`。[原工单 #149](https://github.com/jacksonlee411/CHNHCM-P/issues/149) · [041 实施技术规格](041-pay-group-entry-contract.md)

## 1 原件、含义与采用

本批从 G02 的 CORE-004、CORE-029 查任职入组与按期结果。对照日为 2026-12-11。Oracle 官方目录在该日列的是 HCM 9.2 Update Image 56。9.1 中文演示站的原件、公开资料、CubeBox 和 P 仓分别记证据。任职行与早期工资历史是两个不同业务时点，不能把较晚任职行当作原工资所采的任期修订。[能力索引](../../reference/320-mainland-payroll-coverage.csv) · [Oracle 版本目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [原件记录](../../verification/320-mainland-payroll-review.md#native)

| 原件 | 实际办理及结果 | P 仓采用与取舍 |
| --- | --- | --- |
| 本地 9.1 `GP_PYGRP`（薪资组名称、默认值），`K6CHNMONTH`。CubeBox 固定来源 `2deaf927` 的 P02 有详情及默认值的独立快照。9.2.056 对应 `GP_PYGRP_NAME`、`GP_PYGRP_DFLT`。 | 设置经办人查同一组的支付实体 `K6CHNBI`、默认资格组 `K6CMONTHLY`，默认页另有舍入和折算；读取已保存数据不改变配置。一本日历、一个资格组都不是该组的别名。 | 采用「薪资组」的一致名词。P 仓 M10 持有组和组内日历；组默认与实际任职归组、逐人项目资格不同。A 不把 PeopleSoft 的条件或默认值变成新计算规则。[Oracle 定义薪资组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html) |
| 本地 9.1「员工团队管理 → 职务信息 → 职务数据」`JOB_DATA` 的「薪资」页，`K6002/0`。9.2.056 `Job Data - Payroll`。 | 2008-01-01 的演示任职薪资页指向 `K6CHNMONTH`。PeopleBooks 说明先选择 Global Payroll，再按对应薪资系统选组，个别默认可覆盖；不能把整个员工或另一个任职认作已入组。 | M04 供实际任职及任期；M10 按实际任职、用途和有效期给出本期工资。任职页仅提供该任职的应权入口，不维护第二份组事实，也不照搬工资系统选择。[Oracle 任职薪资](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/understanding-payroll-system-pay-group-assignments-payee.html) |
| 本地 9.1「按日历组检查结果」`GP_RSLT_CAL_RUN`，`K6002/0`、`K6CM06M01`。9.2.056 `GP_RSLT_RUN_SEG`、`GP_RSLT_RUN_ED` 及段明细。 | 从第一本缺勤日历翻到第二本 `K6CM06M01JANPAY`，原工资收入合计 6,136.36、净值 5,062.41。查看段与元素细目仍是读取具体历史结果。CubeBox 的工资结果演练从已选人员及版本打开来源，返回同一人员及 opener；原型不证明产品权责或金额。 | P 仓从同一任职、工资期、试算号和原行到该行所采用的归组、日历或核定修订。采用返回上下文，沿用项目自己的工资期与 current read 权限，不复制日历组、源工资结果或计算规则。[Oracle 日历组结果](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/viewing-results-calendar-group.html) · [CubeBox 源件与原型范围](../../verification/320-mainland-payroll-gap-assessment.md#22-cubebox-原型具体采用什么) |

## 2 业务规则

<a id="m10-br-040"></a>

### 2.1 M10-BR-040 一个概念、同一检索结果

获权目录维护者从设置打开业务对象目录。「薪资组」「工资组」「Pay Group」和 `PayrollGroup` 的精确搜索均落到同一现行目录项 `payGroup`，对应稳定词条 `m10-payrollgroup`。搜索别名不显示为当前对象名称。成员日历原全称仍可找回独立目录项；精确查询组不混入成员日历、薪酬计划组成项或工资项目对应等相近对象。「工资组成项」保持原业务含义，不为它另建目录条目。普通部分词查询继续按已选模块、类别和分页工作。

工资正常菜单、配置、任职读回、工资结果、历史字段标题及相关权限提示，对发薪分组统一显示「薪资组」；成员日历的完整名称为「薪资组成员日历」。不改工资期、工资定义、工资组成项等名称。组编码、用户保存的名称、原修订内容、历史书签、对象键、权限编码、API 与结果原号不变。旧名既可检索，也可在历史原值中原样读取；旧名不新建第二个组。[稳定词条](../../architecture/target/17-terminology-glossary.md#term-m10-payrollgroup) · [命名决定](../../adr/320-mainland-payroll-peoplesoft-benchmark.md#source-names)

<a id="m10-br-041"></a>

### 2.2 M10-BR-041 从本任职查看本期试算

能进入工资工作台的经办人从「人员」列表进入「职务信息」，选定可读任职，再走该任职的工资工作台入口。入口只表达查阅路径，不表示该岗已获当前期读权。本期由 M10 既有工作台口径提供，实际工资期要可见，不从任职所选生效日或今日月份推算。组范围读者能读本组当期获权岗。先选兼岗再查看，不能切到此人的主岗，也不能因本期无此人或权限不符，自动换岗、换期或显示最近历史金额。有权查看不意味着有权执行试算；已有执行入口仍按 Go 返回的本期动作，打开与返回不提交任何业务动作。由该任职进入时提供返回原职务信息，恢复原任职、生效节点、列表来路和原链接焦点；新标签、书签没有原职务信息来路时保留工作台常规返回，不伪造前序页。

<a id="m10-br-042"></a>

### 2.3 M10-BR-042 原行下钻、返回及现权

从工资工作台通过姓名或编号、主兼岗条件及分页查工资，在选定任职和工资期打开原试算。打开归组或核定原件只读当次采用，以试算原号与原行序号辨认来源。返回保留岗、期、试算及原行并让打开的源链接获得焦点。再返回列表保留已应用查询、排序和分页，焦点回到仍可读的原行链接。原行不再可读、已不在页或过滤后不匹配，不替换成同人的另一岗，不移除筛选去寻找它；按 012 聚焦获权页标题，失败聚焦错误区。仅来源被撤权时不回退当前核定或最新归组，按当下可读的工资结果定位原行或安全可用控件；工资原件也失权时不显示原号、金额、来源及可反推合计。原书签、页面返回和直接读取同样重核当前权限。[221 采用及读取](221-award-delivery-adoption.md#pay-groups) · [012 返回契约](../m02/012-m02-functional-and-interaction-design.md#m02-ui-link-return)

当前计薪归属与原试算分别判权。同一任职在同一期改归 B 后，经办人仍具原 A 组原试算读权时，可从带同一岗、期、试算号的原书签查看获权原结果。B 的本期任职不可读不使 A 原试算失效，也不因此授予 B、历史归组或核定来源、联算合计以及任何办理动作。无精确原号的本期任职入口仍按本期权限。原号被拒、身份不符或书签给出重复身份时，不猜任何一份原试算。[519 现权合同](../x03/519-payroll-group-access-contract.md#x03-payroll-group-revocation)

## 3 验收样本与依赖

| 样本 | 从正常菜单验什么 | 能区别错误设计的结果 |
| --- | --- | --- |
| 目录管理员 | 四种写法逐个搜索，打开同一 `payGroup`，进办理入口后返回；另查成员日历与相似项「工资项目对应」。 | 不能从原叫法打开另一个组、子项或错误办理入口。 |
| 225 双岗，获权核算员及查询者 | 主岗与兼岗逐笔查本期并从任职往返；获权者读归组及核定。沿许澄的两本日历读 8,000.00 与 800.00，错误归组历史兼岗 733.33，旧新试算都回原位。 | 同一人不等于同一任职；只改支付日不改变 800.00；归组和核定原件不改原试算。工作台查询从计划中两种桌面视口验。 |
| 319 两期两版及撤权角色 | 用同一兼岗四月 20/20、5,000.00 和五月 23/23、5,500.00；各按本实例原试算号与原行 1 查回对应核定。从已开原件撤读权再返回，并重开原书签。 | 已撤权的早期来源或工资行不从页内缓存恢复。仅允许后一期的角色仍读后一期，不显示旧一期金额或同人隐岗合计。不重算或产生正式应付。 |
| 321 C 原组仍读的书签 | 具原 A 组工资金额、任职与现行基本工资读权，无 M09 历史、B 组读与办理权。同一任职四月由 A 改归 B；打开改归前的书签。 | 当前任职工作台、B 原试算均 404，A 原号 200、8,000.00，仅显示该已授权原试算，原筛选仍可返回。岗或期不符不展示，撤最后一组立即按重新读取裁剪。 |

225/319 的历史实测、A 隔离库复验和 C 在 4380 原址及新增资格联验分别登记。C 持有工资和资格判定，E 持有任职原件，F 持有按组读、试算和撤权；相同新入口和候选待三方公开件后交 C 联验。历史结果不因本批标签或导航更改而重写。[225 原址证据](../../verification/225-payroll-product-acceptance.md) · [319 原行及撤权证据](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710) · [C 联验 #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148)
