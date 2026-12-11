# CHNHCM-320 中国大陆薪酬与 PeopleSoft 功能缺口分析

## 1 哪些能力最影响下一次发薪

**本项目已经能把员工待遇办到一份有来源、能更正的工资。离覆盖大陆企业常规发薪，差距最大的是从事实自动算出本期各项税费、对全组安全地重算，以及把每笔扣付同外部结果对清。** 以员工工资单上的两个数字为例，现有 M09/M10 能说明基本工资采自哪份任职核定。现有 M11/M12 切片能说明封存采自哪份已登记税额或缴费义务。要解释“这个月为什么扣这么多”，还须还原本人的累计、地区参数、上限、取值日期和原期差额。[核定至工资的实测](223-accepted-offer-pay.md) · [税费及结算实测](223-settlement-reconciliation.md) · [M11 所得税目标](../architecture/target/modules/m11.md) · [M12 参缴目标](../architecture/target/modules/m12.md)

**规划的强项是工资事实的责任划分。** 已有职级定额与薪带、固定及随标津贴、年度奖金、周期调薪、多任职分组和按组分别授权封存与发布。应在这些能力上接入真实规则。把薪标重建一遍、把兼岗同人合并成一条工资，都会丢失已经可以验证的区别。[225 双日历验收](225-payroll-product-acceptance.md) · [年度奖与周期调薪](223-annual-bonus.md) · [工资组封存与独立发布](223-payroll-group-settlement-wages.md)

用户决定的对标范围见 [320 决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md)。本次以 2026-12-09 获取的主线 `e21faf353e8957021a88738f15f2f218e49cb4d3` 为界。223 正在执行，224 的 208 张图表达设计，319 的服务范围与薪酬交接已开工。三者分别按已验切片、原型和在办任务引用。[223 进度表](../plans/223-compensation-payroll-roadmap.md#milestone-evidence) · [224 全流程图册](../archive/assets/experience/224-payroll/index.html) · [319 现有派工](../plans/319-hr-service-transfer-and-pay.md)

<a id="sources"></a>

## 2 参照系与可信范围

| 依据 | 本次用它回答的问题 | 证据边界 |
| --- | --- | --- |
| 本地 HRMS 9.1，HR91DMO，部署登记 PeopleTools 8.52.11 | 费率、收入元素、工资组、运行清单如何连接；历史日历里有哪些结果；税务与参缴登记用什么键 | 配置字段、历史结果与批处理执行分开计。本机补丁水平未经重新核定。逐组件层级及本轮访问见[实物复核](#local-observations)。 |
| CubeBox 固定提交 `2deaf9276086f68e07aaa0c2cf7f35025046a9ee` | 108 的 24 个配置组件和 48 份详情快照；008 的 217 项能力和 91 次观察、66 个不同组件；013、017/018 与 K1–K5 原型如何办理反例 | 008 实机调查和 108 的观察有重叠，主机也有区别。217 是源目录条目数。K4、K5 的阶段通过标记属于 CubeBox 原型。按 [217 项逐条索引](../reference/320-mainland-payroll-coverage.csv)查原编号、对应业务主题、本地观察层级和本项目结论。 |
| CubeBox 210/212 对另一套 PeopleSoft 客户规则的原生实验 | 检验一次性奖金资格、跨任职累计和更正能否用具体工资单解释 | 客户改造实验与 Oracle 原装交付分列。可查 `CB23A2601` 原生运行和 V1R1 结果；真实付款、申报和当前 P 仓产品验收均另有责任方。[实验资产登记](../assets/inventory.json) |
| Oracle PeopleBooks 9.2.056 及 9.2.055 | 确认本地 9.1 没样本的功能、产品归属和较新版本差异，尤其是周期、资金、非周期、国内预算和银行 | 采用章节正文的操作语义。公共手册的税表、EFT 示例和地区清单各有适用范围。[中国工资](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/global-payroll-china-business-processes.html) · [周期管理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-ecompensation-manager-desktop/understanding-cycle-administration.html) |
| 本项目 211、215、216、220–224、目标架构、Go 与实库验收 | 判断“有规划”“有受测切片”“仅有设计样例”“现行合同待补” | 逐项采用含受测版本的报告和正常入口。原件、接口守卫和测试渠道可证明相应环节。工资全链结果须逐段查证。[领域与受测范围](../architecture/contexts.json) · [实施路线](../plans/223-compensation-payroll-roadmap.md#milestone-evidence) |

<a id="local-observations"></a>

### 2.1 从本地部署追一笔工资

沿「设置 HRMS → 产品相关设置 → 全球薪资和缺勤管理」查配置，再从「全球薪资和缺勤管理 → 缺勤和薪资处理 → 检查缺勤/薪资信息 → 按日历组检查结果」查工资。下表列可重复定位的演示键。原始系统截图和登录资料留在原受限环境。[本地组件、快照散列及演示结果](data/224-payroll-prototype-rounds/local-sources.json) · [逐页参照](../archive/specs/m09/224-compensation-payroll-prototypes.md#21-本地-peoplesoft-91-的实际路径)

| 查什么 | 组件和样本 | 在本项目中能发现的差别 |
| --- | --- | --- |
| 组织及资格 | `GP_PYENT/K6CHNBI` → `GP_PYGRP/K6CHNMONTH` → `GP_ELIG_GROUP/K6CMONTHLY`；资格组再引用收入、保险、缺勤等元素组 | 任职归工资组、该人有某待遇、某元素在本次生成，各需自己的依据。按人发的津贴还要识别实际发薪任职。 |
| 工资从哪里取 | `GP_RATE_CODE/CN RC BASE SALARY` 对应 HR 代码 `K6CBS1`，`GP_EARNING/MONTH SALARY` 的金额引用前一代码；`GP_PROCESS/CN PR PAYROLL` 采用 `CN SE EARNINGS` | HR 改个人核定、管理员改共享映射、核算员修某次输入的影响范围不同。当前 M10 共享映射已验，工资项目间可复用生成条件和顺序另查。 |
| 在哪期支付及如何列结果 | 演示人员 `K6002`、日历组 `K6CM06M01` 的第二本日历 `K6CM06M01JANPAY`，结果 1/1/1 的月薪 3,409.09、住房津贴 2,727.27、总值 6,136.36、净值 5,062.41 元 | 两笔收入之和等于总值；个人、单位公积金分行。总值与净值之差 1,073.95 元不能据此全部归为个税。识别演示资料所属年对解释结果很重要。 |
| 累计和扣减不足 | `GP_ACCUMULATOR/CHN GROSS` 的期间、成员、累计级别，`GP_DEDUCTION/TERM DED` 的扣减欠款设置 | 108 的扣减样本上净额验证、部分扣减等开关未启用。字段说明功能可配置；执行不足扣、还款上限和受款人应转另设独立案例。[Oracle 欠款设置](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-arrears.html) |
| 大陆登记和运行控制 | `GPCN_TAX_REG` 与 `GPCN_PHFSI_REG` 按支付实体查询，再按税区或保险类型/地区查看起日；008 的中国 EFT 与 CNAO 都只到运行控制 | 地区、险种、责任主体和期间须进入业务键。能打开生成按钮，尚不足以确认输出文件、回盘或外部受理。 |

2026-12-09 在本机中文 PIA 登录后重新打开了上表中的费率、月薪、处理清单、累计、扣减、参缴登记、税务登记及工资结果八个工资组件，另从「员工团队管理 → 职务信息 → 职务数据」查同一人员的薪资、薪资计划及薪酬三页。2008-01-01 的任职 `K6002/0` 中，薪资计划、薪等及薪级为空，薪酬代码 `K6CBS1` 年额 75,000 元，换为任职月额 6,250 元，工资组为 `K6CHNMONTH`。2008 年任职行与 2006 年工资分别按各自日期取证。月薪除了引用 `CN RC BASE SALARY`，还列有生成条件 `CN GC ACTIVE` 和金额调整公式 `CN FM REDUCE SALRY`。`CHN GROSS` 的成员列表显示 15 项，含 `MONTH SALARY` 和 `TERM DED`。`K6CHNBI` 的参缴登记显示第 1/30 项（北京工伤），税务登记另显示第 1/4 项（北京）。最后从同组第一本缺勤日历翻到第二本工资日历，核对了上述 6,136.36 元和 5,062.41 元。此次读取已有配置和 2006 年历史工资。[逐件复核、快照校验与执行边界](320-mainland-payroll-review.md#native)

### 2.2 CubeBox 原型具体采用什么

| 原仓入口与文件（相对固定提交） | 借用的反例及本项目的用法 |
| --- | --- |
| 008 调查和 108 实机差距；`docs/reference/peoplesoft-payroll-008-capabilities.json`、`payroll-108-peoplesoft-evidence.json` | 从能力 ID 回到组件和手册。两份清单分别按工资行为和配置详情编排。108 所列原型早于 012 退役决策，应以 017/018、213–215、217 查后续原型。 |
| K1 取数、K2/K3 假勤与复杂核算；`apps/prototype/src/operations/payroll-input-batch-page.tsx`、`payroll-debt-evidence.tsx`、`payroll-net-gross-page.tsx` | 查批量输入的失败行、应扣与未扣余额、仅收敛后的净转毛候选能否采用。前两项适合复用在 M10 设计，净转毛须有税后承诺制度才启用。 |
| K4 中国规则；`payroll-china-bonus-method-page.tsx`、`payroll-china-contribution-adjustments.tsx`（同一 operations 目录） | 已付奖金计税方法更正可比较原方法、有效所得和原期差额；社保更正可区分基数、原实扣和后续资金。把这些分支列入 M11/M12 的验收。 |
| K5 支付、申报与会计；同目录 `payroll-banking-reissue.tsx`、`payroll-gl-corrective-summary.tsx` | 退回按原请求查证后重发，更正凭证保留原期与开放期。复用状态与对账用例，由 P 仓 Go 判定。 |

本次按固定提交复核 108 登记的 48 份页面提取和 48 张截图，并打开 CubeBox 的离线构建。原期缴费调整页能区分员工收退、单位义务与机构缴款，净转毛页列出迭代上限和容差；直接进入已付奖金更正而未指定原奖金时，界面要求从原奖金进入。另在原仓复跑欠款、净转毛、原期参缴、奖金方法更正、银行重发五组测试，24 个合成用例通过。这些结果支持选取反例，P 仓各项业务进度以第 3 节列出的本仓产品证据为准。[固定来源与复核方法](320-mainland-payroll-review.md#cubebox)

## 3 业务差距逐项判断

“分项有证”只指所列切片。“目标待细化”指已有权威域或目标对象，仍缺能实施和验收的细则或相应的产品结果。“合同缺口”指本轮查到的现行合同不足以决定该项业务结果。“条件采用”按企业制度、接口或适用主体启用。表中 G01–G20 是报表行号，便于与源目录互查。217 项主要覆盖工资核算及相邻系统；基础与浮动薪酬另补查 PeopleBooks，不能以该目录代表整个薪酬范围。

### 3.1 定薪、调薪和授予

| 编号及办理人 | PeopleSoft 的做法 | 本项目已有及差距 | 可观察的结果 |
| --- | --- | --- | --- |
| G01 制度管理员、HR | Salary Plan → Grade → 可选 Step，任职带入费率代码，支持人工或自动晋档及薪酬比率。本机中国演示任职 `K6002/0` 在薪档留空时仍有年额组成和月额工资。108 的 KU01/001 是美国演示计划，仅支持观察通用结构。 | **分项有证。** M09 定额、连续薪带、指导值、月/年核定和录用差额到工资已有实测。211/220 将离散薪档及自动晋档列为制度触发项。薪酬比率、市场参照日、超带调整建议缺可复核口径。 | 在同币种、同频率、同工作量口径下，月薪 9,000、中点 10,000 比率为 90%；缺中点时应可说明。采用薪档的企业另验晋档起日、资格时长和后继核定。[211 薪标](../specs/m09/211-compensation-configuration.md#m09-br-002) · [Oracle 薪资计划](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-compensation-and-budgeting/salary-administration-plans.html) · [薪酬比率](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-compensation-and-budgeting/viewing-compa-ratios.html) |
| G02 HR、工资经办人 | 支付实体、薪资组、资格组、元素组、个人分配、生成条件分层。 | **分项有证。** M09/X02 组合资格、显式排除；M10 可按任职归组并采用两本日历。给不同元素设置生效日、覆盖优先级、缺资料时逐项待补仍待细化。319 限服务范围的计划按其本批证据跟踪。 | 同一人兼岗分别发薪，按人津贴只消费一份；个人已具资格但本期无确认数量时，显示缺项。仅待补的任职不妨碍核查其他已具备的结果。[221 归组](../specs/m10/221-award-delivery-adoption.md#pay-groups) · [225 实测](225-payroll-product-acceptance.md) |
| G03 周期管理员、经理 | eCompensation 按周期造册、开放分配、写回；Variable Compensation 有目标、资金和缺资调整因子。 | **分项有证。** 按人/任职建册、部门拨付、硬预算并发、奖金撤改、调薪形成唯一后继已验。还缺真实 M17 绩效输入、部门以下预算池；缺资按比例调整、佣金、十三薪、团队指标先有制度再定。 | 已验 20,250 封顶 20,000，硬预算不足时拒绝；如采用同比压缩，还要逐人证明保底与尾差，再核总额。授予预算和 G16 的工资总额有不同分母。[222 周期合同](../specs/m09/222-compensation-cycle-allocation.md) · [奖金验收](223-annual-bonus.md) · [Oracle 资金](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-variable-compensation/understanding-variable-compensation-funding.html) |

**基础薪酬还要区分市场薪资与个人总报酬。** 市场报价须标明调查来源、样本职务、地区、参考日期和工资口径，再与内部薪带比较。PeopleSoft 的 Total Rewards Statement 将现金收入、非现金待遇和单位负担福利按员工汇总。本项目可按企业启用条件，由 M09 提供已核待遇或授予，M10 提供依法可披露的已确认工资，M12/M13 提供单位缴费、福利事实；同一授予已入工资时按来源去重，M20 负责本人展示。年内已付现金 120,000、单位福利成本 12,000 时，符合所选口径的年度总报酬为 132,000，员工实发不能据此增加 12,000。当前未查到完整市场数据或年度总报酬单交付。[Oracle 总报酬单](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-administer-compensation/understanding-administer-compensation-total-rewards-statement.html) · [M20 员工视图](../architecture/target/modules/m20.md)

### 3.2 从计薪输入到封存

| 编号及办理人 | 参照对象 | 本项目已有及差距 | 为什么影响发薪、怎样复查 |
| --- | --- | --- | --- |
| G04 规则管理员 | 收入/扣减、公式、查表分档、舍入及折算、运行清单；本地 P05–P13。 | **目标待细化。** 有共享映射、具名基准、精确计算与当次规则证据。Go 当前月/年/日映射、年 12 期及具名计算路径可定位。通用规则取值日、表格版本、条件依赖、处理次序及配置错误定位尚缺同等产品交付。 | 将津贴从 10% 基薪改为 10% 双项基准，同额单价不能重复折算；新组合拒绝循环。改版后应可查旧次序、舍入点与原额。[M10 技术目标](../architecture/target/modules/m10.md) · [当前计算内核](../../internal/contexts/payroll/domain/trial.go) |
| G05 核算员、福利经办人 | Positive Input、持续项、同项多实例、个人覆盖和扣款。008 的一次性手工输入仅有搜索证据。 | **分项有证。** 固定/随标、按出勤餐补与一次性奖金有独立来源。通用批量录入、撤行或停止、同人同日两笔同项来源、优先级和跨批重送需细则。福利参与及扣费由 M13 给确认事实。 | 导入两笔不同来源的同项奖励均可计，重送一笔新增为零；只有失败的行可重办，取消草稿不入工资。[221 采用](../specs/m10/221-award-delivery-adoption.md) · [M13 权责](../architecture/target/modules/m13.md) |
| G06 考勤、休假、工资经办人 | 班次、法定假日、缺勤额度和实休，传给工资生成收入或扣减。 | **分项有证。** M07 已确认出勤、M08 已确认无薪缺勤与更正可阻断旧试算。排班、带薪假、加班类型、调休及额度不足跨期还缺相应验例。计算时须区分实际班表、月平均制度工作日和折算日工资的月计薪天数。 | 餐补 25.50 × 22 天为 561.00，月结后新增同日缺勤先待核。另测调休与加班工资互斥的适用条件；人社部通知列明月平均制度工作日为 20.67 天，折算日工资时月计薪天数为 21.75 天。入离职等具体折算另查适用制度。[原例与整改](223-settlement-reconciliation.md) · [人社部工时及工资折算通知](https://app.www.gov.cn/govdata/gov/202501/02/523227/article.html) |
| G07 工资核算主管 | 日历组选择人员、Identify、Calculate、重算、暂停、Finalize，分步骤看异常人员。 | **分项有证。** 现有工作台支持按期、按组、逐人试算、整笔封存、独立发布；缺全批应算/实算名册、批次运行实例、部分失败恢复、批次比较及大批量实测。 | 同组 100 人，1 人缺来源，给出 99 人结果及 1 人待补；修复后按原批次补算，封存时复核名册完整性。此为建议用例，不是容量测量。[工作台实测](223-payroll-workbench-list.md) · [Oracle 运行阶段](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/processing-concepts.html) |
| G08 核算员、离职经办人 <a id="gap-g08"></a> | 字段触发、整期/元素分段、前推/更正、非周期的手工付款、更正、追加和预发。 | **分项有证。** 已能按来源分段、更正封存向量、单发奖金并防重复消费；目标有变更影响策略。欠缺跨人影响清单、跨年月路由和四类非周期的分别办理。 | 10,000 → 10,500 已确认，再到 10,300，仅产生 −200；若中间版只试算，则差 +300。预发须能指回未来常规工资抵扣，手工已付须避免再次付款。原预发判例已由[321 关于 Advance 的勘误](321-payroll-naming-review.md#advance-period)修正，批 5 按已办区段核对剩余工资。[221 更正](../specs/m10/221-award-delivery-adoption.md#correction) · [Oracle 触发](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/trigger-generation.html) · [四类非周期](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/types-off-cycle-transactions.html) |
| G09 工资累计维护人 | 累加器的期段、成员加减、日期和人员/任职等键，期初及回溯调整。 | **目标待细化。** M10 有 BalanceDefinition/流水，M11 另持税务累计。当前切片能展示原工资与差额，通用月、年、滚动累计、年中导入、校正重演须补。 | 同人两岗、两个薪资责任主体各发 10,000 和 2,000。M10 以薪资责任主体为维度的工资指标应分别为 10,000 和 2,000；M11 在同一扣缴主体、税年及相应所得口径均成立时才归集 12,000。导入期初后重送避免翻倍，更正原期只追加准确差额。需要能区分本期、年初至今和仅预测值。[累计与版本目标](../architecture/target/modules/m10.md) |
| G10 扣款经办人 | 净额验证、扣减优先级、部分扣、欠款/还款、第三方受款和净转毛。 | **合同缺口。** 已有奖金多发后的资金追收，另需定义普通扣款在净额不足时的本期实扣、下期欠款和受款人应转。税后承诺才引入净转毛的迭代、上限和失败出口。 | 本期可扣 400、应扣 600，部分扣时欠 200；只准整笔扣时欠 600。在允许部分扣的情形，按实扣转款时本期应转 400，下期回收时再转 200。若受款协议要求按应扣额转款，付款方本期垫付 200 并应转 600，次期回收垫付时新增应转为零。[偿还与实扣参照](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-deduction-elements.html) · [交互样例](../specs/m09/prototype/320-mainland-payroll.html#deduction) |

### 3.3 大陆义务、支付、财务与自助

| 编号及办理人 | PeopleSoft 对照 | 本项目已有及差距 | 业务出口 |
| --- | --- | --- | --- |
| G11 税务经办人 | 国内税区、居民累计预扣、专项附加、奖金两种计税方法及离职特殊所得。 | **目标待细化，优先。** M11 已持评估、原件、扣缴主体、封存承诺。现有确认入口接收给定金额。缺按支付/所得时点推导税籍、所得分类、扣除、累计、年度次数及跨年更正的产品证据。 | 验居民普通工资和奖金，同月追加、换任职、换扣缴主体、同年重复、次年更正；另验国内离职日。M04 给离职事实，M08 给未休假天数，有权责任域依据劳动关系、适用地区和制度核给适用的补偿、通知期给付或应休未休工资，M10 合并常规工资和终止给付，M11 分别判断所得分类，M14 按结果付款。对无相应给付条件者验零项及原因。个人年度汇算与企业代扣分开留据。[M11 现行入口实现](../../internal/contexts/tax/infra/postgres/assessment.go) · [累计预扣办法](https://fgk.chinatax.gov.cn/zcfgk/c100012/c5194838/content.html) · [Oracle 奖金两法](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/annual-bonus-tax-calculation.html) |
| G12 参缴经办人 | 中国 SI/PHF 注册、不同地区/险种的单位和个人基数、费率、缴费账户及年度报表。 | **目标待细化，优先。** M12 可确认个人/单位义务，工资按原件实扣且同一人不重复扣。缺属地期间参数、上下限、年度调基、增减员、补退缴和机构对账的自动流程。 | 两个发薪任职，一份参缴义务只扣一次；原期重核后分列个人实扣、单位费用、申报和机构实缴。工作地点和工资组均不足以确定参缴账户。[M12 义务实现](../../internal/contexts/contribution/infra/postgres/obligation.go) · [上海 2025 社保基数](https://rsj.sh.gov.cn/tgsgg_17341/20250918/t0035_1435637.html) · [上海 2026 公积金调整](https://www.shanghai.gov.cn/gwk/affairs/content/0064%40f3d788ec72e9404ebcbf3d27fda98435) |
| G13 工资发布员、员工 | 中国工资单模板、消息、生成/重印，ePay 查看本人结果。 | **分项有证。** M10 有独立发布、按整笔原归属授权和金额历史读权；M20 目标是受控展示。员工本人定时可见、撤回/替代后旧链接、模板与凭据化重印缺完整验收。 | 封存后未发布的员工不可见；已发布但未到账时能查看工资单。替代件指向对应工资版，无权限的旧链接不能泄露金额。[封存与发布实测](223-payroll-group-settlement-wages.md) · [M20 目标](../architecture/target/modules/m20.md) |
| G14 出纳、资金经办人 | 来源银行、员工账户及净薪分配、支付编号、准备与核销，中国示例 EFT 适用于建行上海分行格式。 | **分项有证。** M14 本地渠道可办原请求、未知查证、部分到账和追收。M01 已维护银行账户身份、所属人及历史修订；M14 拥有支付用途、净薪分配和付款采用快照，M20 承接员工自助。缺具名银行版本、拆账优先级、行级退回、替代指令、回盘匹配及对账样本。 | 两人仅一行退回，只重发该行；状态未知先查原号。受理、到账与冲退金额各能与工资应付对平。[505 个人银行账户](../specs/m01/505-personal-profile-contract.md) · [M14 付款](../../internal/contexts/payment/infra/postgres/payments.go) · [Oracle 中国银行范围](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/understanding-banking.html) |
| G15 成本会计 | 工资项目对应科目/维度，成本分摊、过账、回传。 | **分项有证。** M15 有开放期差额凭证与本地回执。缺客户科目、跨部门分摊、外部总账文件/接口及异常回写。单位缴费单列费用。 | 净薪不变仍可因成本归属变化在开放期分别 +200、−200；按原行对账、不重付净薪。关账期和科目缺失按原请求恢复。[M15 过账实现](../../internal/contexts/cost/infra/postgres/journal.go) · [整改实测](223-settlement-reconciliation.md) |
| G16 薪酬预算负责人、财务 | 中国 Payroll Budget Control 支持按组织、预算科目及期间分配、调整、监控预算和工资实际支出。 | **合同缺口。** M03 的目标编制计划持有人数、预算和预测并可采用 M15 确认成本；M09 的奖金/调薪池控制授予，M15 持有实际成本，X06 汇总。企业工资总额的编制方、预算科目对应、调整版和实际数归属期还需落定。 | 同一部门获批工资预算 100 万，本期计入成本 92 万，其中奖金 8 万，执行数为 92 万。补记成本后更新差额；奖金池占用不能再次计入。[M03 编制预算与实际数](../architecture/target/modules/m03.md) · [222 预算口径](../specs/m09/222-compensation-cycle-allocation.md#funding) · [Oracle 工资预算](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-global-payroll-for-china/understanding-payroll-budget-control.html) |
| G17 税务、参缴经办人与审计人员 | 中国税务和 PHF/SI 报表、CNAO 共享/人事/薪资映射与输出；历史运行控制仅证实参数入口。 | **目标待细化。** 工资、税费原件可定位，尚需按期报送包、逐笔拒绝/接受、修正版和金额对账。CNAO 只按适用单位、格式版本和接收要求启用。 | 原报送两行一行拒绝，修报定位原行且不重复申报；受理后须另核实缴。报表按本人及组织现权裁剪。可先在本地以合成回执验状态与对账。[中国工资报表范围](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/global-payroll-china-business-processes.html) · [大陆账本设计](../architecture/target/04-china-localization.md) |

### 3.4 控制及按需能力

| 编号 | 参照与判断 | 本项目取舍和复核条件 |
| --- | --- | --- |
| G18 权限、配置生命周期、诊断 | PeopleSoft 的元素归属、访问范围、计算追踪、法规包/版本、归档以及中国工资审批分别解决不同问题。当前已有 X03、原件、按组封存及发布；缺规则版本差异、脱敏追踪和归档恢复的同等验例。 | 配置直接保存、生效日与操作授权沿 213。关键工资动作分权。历史输出撤权后遮蔽金额，包括可反推的累计与导出；新规则生效时旧工资仍能解释。工资差异报告可独立建设。[按组及当前权限](223-payroll-group-settlement-wages.md) · [后台维护合同](../adr/213-administrator-maintenance-and-effectivity.md) |
| G19 国内委外算薪 | Oracle Payroll Interface 有供应商映射、增量/停止输出、结果导入、错误历史及第三方自助。通用接口的存在不能证明中国客户已使用某个供应商。 | **条件采用。** 先明确客户有大陆委外算薪及事实归属。交换要区分发送成功与外部核算成功，重送、止付、改派及返回工资单按同一委托追查。内部 M09→M10 下发继续按 221。[Oracle 委外数据交换](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-payroll-interface/understanding-data-exchanges.html) |
| G20 运行分析和相邻体验 | 9.2 工作中心、异常任务、阈值比较和趋势分析，以及缺勤助手、移动自助等。 | **部分有目标、按需扩展。** 优先让工资主管按本期与上期、同口径名单定位新增/缺算/异常大额并下钻原件。集团分析归 X06，助手、移动端和完整缺勤自助随各自项目。授权范围不同的两人查同一批次不应因汇总推回他人工资。[X06 报表与分析](../architecture/target/modules/x06.md) · [逐项映射](../reference/320-mainland-payroll-coverage.csv) |

<a id="cases"></a>

## 4 三份可以独立复算的办理样例

打开[大陆工资核对原型](../specs/m09/prototype/320-mainland-payroll.html)。三个入口分别切换计税方法、原期/更正义务，以及扣款不足时的扣收方式和对第三方的转款约定。页面展示固定案例，无须账号。当时用于走查配置、授予和工资工作台的图稿已归档；后续办理以 [321 各批规格](../plans/321-mainland-payroll-peoplesoft-roadmap.md#branch-specs) 为准。

| 样例 | 可重复的输入与预期（人民币元） | 守卫与来源 |
| --- | --- | --- |
| 单独计税或并入 | 同一居民、同一扣缴主体、一月首次支付工资 30,000，符合条件的全年一次性奖金 36,000，累计减除费用 5,000，其他扣除及已预扣为零。单独时工资预扣 750、奖金税 1,080、实发 64,170。并入时合计应税 61,000，预扣 61,000 × 10% − 2,520 ＝ 3,580，实发 62,420。 | 单独计税按奖金除 12 选档，税额用整笔奖金计算。客户实验 212 的 R01、R02 两支均有原生计算、重算与封存证据，本次按相同前提独立复算。R03 另显示奖金为 36,000.00 和 36,000.01 时历史实验税额分别为 1,080.00 和 3,390.00，选档前保留商数精度。换任职、同月追加或撤销候选分别核验已用次数、确认累计和原结果。当前延续政策适用于符合条件的居民个人，执行至 2027-12-31。[奖金公告](https://tianjin.chinatax.gov.cn/11200000000/0300/030004/03000418/20230829143229845.shtml) · [上海税务问答](https://shanghai.chinatax.gov.cn/zcfw/rdwd/202501/t474844.html) · [累计预扣](https://fgk.chinatax.gov.cn/zcfgk/c100012/c5194838/content.html) |
| 原期调基、个人与单位分账 | 上海 2025-08，同一账户和险种，合成基数由 8,000 调至 8,500。演示个人 8%、单位 16%。原个人 640、单位 1,280；更正为 680、1,360。个人应补 40、单位应补 80，单纯确认义务新增机构实缴为零。 | 该年度上海社保基数自 2025-07-01 起上下限为 37,302 和 7,460，两份输入均在区间内。费率是样例输入。公积金另选适用年度、基数、比例和取整。原期若已单独收取差额，后期工资的再次实扣应为零。[上海人社历史通知](https://rsj.sh.gov.cn/tgsgg_17341/20250918/t0035_1435637.html) · [参缴义务](../architecture/target/modules/m12.md) |
| 扣款不足及次期回收 | 经授权的普通扣款 600，处理前净额 3,000，示例企业保留额 2,600。部分扣可扣 400，净发 2,600，结转 200，次期有余额 300 时可清偿。只准整笔扣，则本期实扣 0、净发 3,000，次期余额 300 仍结转 600。 | 保留额是该项合成合同参数。另选受款协议核对第三方应转。允许部分扣时，按实扣转的本期/次期为 400/200；按应扣转并由付款方垫付的本期/次期为 600/0。仅准整笔扣且按应扣转时，垫付 600，次期仍未收回。两岗、重跑与退回另验防重。达成顺序为资格、净额、实扣、余额、回收与划转。[Oracle 扣减及欠款](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-arrears.html) |

<a id="priorities"></a>

## 5 优先次序与退出条件

| 建议次序 | 谁负责、依赖什么 | 怎样判断这一项已补齐 |
| --- | --- | --- |
| 第一批　让一份大陆常规工资可以从头复算 | M10 先把选人、实际输入、规则次序、取值日、分段、累计及舍入固定到结果。M07/M08 提供确认数量，M11/M12 分别持有税籍、政策与参缴地版本，M09 复用现有核定下发。 | 同一个人在一地完成连续两期及同月追加，须从毛薪复算到净薪。缺地区规则或必要输入应阻断相应的正式工资。按 G04–G12 检查期初、只扣一次、已封存件、并发及重跑。可先用合成参数贯通，再核验一个具名地区和期间。 |
| 第二批　支撑整组运行、跨期更正及履行对账 | M10 牵头批次名单、例外、追溯和工资单。M14 持有付款编号，M15 持有凭证；M11/M12 持有申报或参缴包，M20 只读本人可见原件。 | 整组部分失败可恢复，更正只出增量，离职结算、未知回执、单行退回、关账期调整和工资单替代各自闭环。开发阶段用具名格式及合成回盘核金额、去重及来源；真实渠道回执随相应接入阶段留证。 |
| 第三批　补企业制度、预算和特定渠道 | M09 接 M17 的有效绩效和已存在的预算授予；工资总额预算先核 M03 编制预算、预测和实际采用，再明确总额预算科目、调整与执行的事实主责，再由 M15 提供实际成本、X06 提供有权限的比较。按企业制度选晋档、佣金或净转毛，按业务启用 CNAO 或委外。 | 用同一部门核对预算、拨付、授予、财务实际和差额。给同一个月薪样本换档或冻结绩效，逐笔查到制度与后继核定。G16/G19 的所有者、适用条件及拒绝/更正结果写入对象合同后再排实施。 |

本次未用功能项数量计算“对标完成率”。例如日历、名单与封存支持同一条工资链，而欠缺一项法定输入就可能无法出具正确净薪。可分别跟踪每个地区、每类人员和每个完整工资事件的复算结果。[三阶段已验事实](../plans/223-compensation-payroll-roadmap.md#milestone-evidence) · [逐项复查索引](../reference/320-mainland-payroll-coverage.csv)
