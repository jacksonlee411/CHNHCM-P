# CHNHCM-321 中国大陆薪酬 PeopleSoft 对标实施路线图

## 1 交付目标和起点

工资经办人应能说明一个人为何入本期名单、每笔工资从哪里来、税费依据哪个地区和期间计算、更正后应补多少，以及钱付给了谁。HR 应能说明员工待遇为什么变化、谁授予、何时进入工资。十批从已具备的基本工资试算出发，覆盖 320 的 G01–G20。每批交一项能从正常菜单办理并按原号复查的结果。国内委外、特定行业报送及依企业制度启用的能力有各自触发条件。[320 对标与命名决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md#before-design) · [20 组差距](../verification/320-mainland-payroll-gap-assessment.md) · [217 项来源索引](../reference/320-mainland-payroll-coverage.csv)

基线为 `main@5c81caa4df234f3f01323e384578cc222467c49c`。223 持有原三阶段交付和分项实测，225 已验双日历，319 的 C 工单继续负责服务范围用于定薪及工资采用。321 负责后续差距、顺序和跨域交付。已有切片在相关批次作为回归，复用时记原证据及剩余差异。224 的逐页原型及 320 的三个交互样例提供设计材料。十批新增交付在本计划编制时均为待启动。方案采纳、各批开工和产品实测分别登记。[223 实际进度](223-compensation-payroll-roadmap.md#milestone-evidence) · [225 双日历](../verification/225-payroll-product-acceptance.md) · [319 定薪原单 #126](https://github.com/jacksonlee411/CHNHCM-P/issues/126) · [224 原型](../specs/m09/224-compensation-payroll-prototypes.md)

<a id="design-entry"></a>

## 2 每批如何从原件走到项目设计

D 开单时从 217 项按 G 编号选取本批原能力 ID。经办任务还涉及基础薪酬、周期分配或总报酬时，另列对应的 HR/eCompensation 章节。所属域先完成 [320 第 4、5 节](../adr/320-mainland-payroll-peoplesoft-benchmark.md#before-design)的对照，再画本期原型、确定项目字段及编写 Go。下表是第一批的起始材料。更名以[第 2.2 节](#name-plan)的决定和批次安排为准。后续批次也须补齐对应页面、原字段和办理后果。第 3 节给的是查证入口及预期，不能据此把未查的页面登记为已查。

| 实际组件、页面和字段 | 源系统怎样办理 | 项目名称、权责与采用 | 为什么保留差异，如何复查 |
| --- | --- | --- | --- |
| `GP_PYGRP`，PeopleBooks 的 Pay Group Name、Defaults 页。中文 PIA 的 `JOB_DATA`「薪资」页字段「薪资组」，`K6002/0` 的值为 `K6CHNMONTH` | 查支付实体下的组、发薪安排和默认规则，再查任职实际归组 | 项目首选名为「薪资组」，`Pay Group` 和「工资组」可检索到同一词条。M10 持有按日的计薪归属，M04 提供具体任职 | 同一人两份任职可采不同组。改兼岗归属仅影响兼岗。制度显式引用 HR 服务范围时沿 #126 取适用依据。[薪资组词条](../architecture/target/17-terminology-glossary.md#term-m10-payrollgroup) · [Oracle 分组字段](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html) |
| `GP_CALENDAR_PERIOD / GP_CALENDAR / GP_CALENDAR_RUN`，期间、日历及日历组，样本 `K6CM06M01JANPAY` | 工资日历选薪资组、期间及运行类型，日历组可含缺勤日历与工资日历 | M10 用「工资日历」表达组的所属期、折算及计划支付，工资行固定当次日历修订 | 仅改计划支付日时，8/22 的覆盖及 800 元不变。原单仍能读回原支付日。一次日历组可含多本日历，每本工资日历分别指向所属薪资组。[221 双日历合同](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial) |
| `JOB_DATA`「薪酬」的「薪酬代码」「频率」，`GP_RATE_CODE` 的 Definition 页，`GP_EARNING` 的 Calculation 页 | 2008-01-01 任职行的 `K6CBS1` 年额 75,000、月额 6,250。`CN RC BASE SALARY` 引用该代码。`MONTH SALARY` 的计算定义引用该费率，有生成条件 `CN GC ACTIVE` 和金额调整公式 | M09 持有个人基本工资核定。M10 持有「工资项目」、共享映射和运行时采用。用项目词条与原中英文回查同一条款 | 共享映射影响所有适用任职，个人改薪影响本份核定。把本机以金额和频率表达的「薪酬比率」同市场比较中的百分比区分开。缺必要来源与显式零分别显示。[实机记录](../verification/320-mainland-payroll-review.md#native) · [公开采用合同](../specs/m10/221-award-delivery-adoption.md) |
| `GP_PROCESS` 的 Definition 与 `GP_RSLT_CAL_RUN`「收入和扣减」 | `CN PR PAYROLL` 引用 `CN SE EARNINGS`。2006 年历史工资在第二本日历，月薪 3,409.09 加住房津贴 2,727.27 得毛薪 6,136.36，净薪 5,062.41 | M10 用已发布日历和本次规则试算，保存来源与结果。开始试算、封存工资、发布工资单分别受权 | 2008 年任职与 2006 年工资分别取证。试算不生成应付，历史净额不作当期税法预期。[224 实物链](../specs/m09/224-compensation-payroll-prototypes.md#21-本地-peoplesoft-91-的实际路径) · [本地样本与观察层级](../verification/data/224-payroll-prototype-rounds/local-sources.json) |

各批在原对象合同维护项目首选名与可检索的 PeopleSoft 中英文原名，已有词条沿用稳定 ID。字段记录金额、比例、频率、人员或任职等辨别条件。动作记录谁可点、保存单位、是否产生或撤销一笔正式业务。A 用同一概念核对目录、菜单、表单、历史、权限提示和回归用语。以「薪资组」「工资组」「Pay Group」检索术语索引，三种写法应定位同一稳定词条。跨对象共性回 012/514，特有动作留在对象合同。D 核每项沿用、改变、理由和独立预期。实机样本不足时按 134 建可辨认的合成样本，9.1 原件与 9.2 手册、CubeBox 原型、当前 P 仓运行分列。仅某条设计依据未明时标明该条待查，其他已厘清的对象可继续。[命名与保留别名](../governance/015-terminology-naming.md) · [跨对象标准化](../governance/514-cross-object-standardization.md) · [实机授权](../guides/134-parallel-development-baseline.md#local-peoplesoft-validation)

<a id="branch-specs"></a>

### 2.1 每批各分支怎样交付两份规格

第 4 节分工表每一个已承接的格子均适用 [320 第 6 节](../adr/320-mainland-payroll-peoplesoft-benchmark.md#batch-specs)。D 在原工单列出批次、分支与交付对象，分支回填业务规则和实施技术规格各自的文件、条款及受评提交。若更新现有两份权威文档，分别标出本批负责的内容。新建的依 014 归入所属模块。多个分支共同使用一份现行规格时，各自建立并维护自己负责的条款，跨域消费者引用提供方的规则 ID。可以用同一评审记录覆盖两份规格及相关分支，逐项写明范围和结论。[014 文档分类](../governance/014-document-management.md) · [005 分支领号](../governance/005-branches-and-documents.md)

| 文档 | 本批最少要回答的问题 | 可参照的本项目原件 |
| --- | --- | --- |
| 业务规则 `business_spec` | 谁对哪个对象做什么，当时生效的是哪一版，保存后发生什么。记录本地与最新 PeopleSoft 原名、字段及选项、项目首选名、沿用或改变的原因，给一个正常办理和一个能区别错误设计的结果。 | [M09 个人核定与生效](../specs/m09/215-assignment-base-pay.md) · [业务规则模板](../templates/business-requirements.md) |
| 实施技术规格 `technical_design` | 逐条引用同一业务规则 ID，写出本分支实际改动的入口、事实所有者、字段与量纲、Go 判定、读写接口和检查样例。涉及跨域、持久化、授权、更正、并发或重试时，补相应的原件、读权、事务或防重条件。只编写本批实际涉及的部分。 | [M09 个人核定技术合同](../specs/m09/216-assignment-base-pay-contract.md) · [M10 采用合同](../specs/m10/221-award-delivery-adoption.md) · [技术规格模板](../templates/technical-design.md) |

**怎样检查概念完整性。** 在业务规则中从本批源能力追到提供方、消费方和最终去向，核对人或任职、所属期或支付日、金额或比例、同一动作的状态后果及唯一写入者。逐项给出含义相同、条件采用、项目改动或尚缺的去向，并在技术规格用同一规则 ID 追到实现与反例。以批 3 为例，即使个人应缴、工资采用及机构实缴均为 800 元，三者也有不同原号、日期和状态。M12 持有个人义务及机构实缴，M10 保存本期对原义务的工资采用。只封存工资而机构尚未付款时，工资已采用 800 元，机构新增实缴为零。评审直接检查两份文档的这些条款。

**查到哪一版。** 2026-12-09 核查，Oracle HCM 官方当前目录为 **9.2 Update Image 56**。本机为 9.1。后续各批从当前目录重查并在业务规则记核对日、实际 Image、相应章节和影响，不固定沿用 56。例如批 2 的单次覆盖与日历排除，008 在一次性人工输入处仅见搜索，而第 3.1 节列出了 9.2.056 已说明的选项和三个可复算结果，实施方须在本机补核可操作的部分。旧版本、CubeBox 和新手册各保留来源。[Oracle HCM 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [Image 56 版本目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/index.html)

**何时可以实施。** 先完成第 2 节原件对照，再写两份规格，形成待评的原型及字段设计。按 003 至少三轮独立评审，逐轮解决发现项，末两轮均无重大且全部独立复核后才按该版本实现。不同对象的两份规格可同时送评。评审者用同一合成样本从经办入口推到 Go 判定、保存结果和更正后可查的历史。若两份文档对同一对象、金额、权限或动作给出两种答案，修订后再据以实现。源接口已定即可推进消费方设计，同一样本再核双方的名称、金额、修订与办理结果。对象负责人在既有工单和项目评审中完成交接。实施后按各批真实入口从第一轮重新评审。[003 评审条件](../adr/003-implementation-stages.md#independent-review-rounds)

**经办人需要提供什么。** 工程上的出处、设计差异、独立算例及验证结果由项目团队维护。薪资组更正直接选原记录和新值，系统留变更日志。批 5 登记线下已付，有对应业务记录就选原付款。支付发生在系统外时，采用原支付记录可定位的标识、金额与支付日，例如银行流水号或支票号。能据原号查明的信息直接带出，经办人无需再次上传凭证。普通维护由有权经办人一次保存，无须理由、证明、签字或审批待办。对外付款按款项用途核权。工资及普通第三方扣款划转归 M14。缴税、参缴和福利供应商款分别由 M11、M12、M13 持有义务、结算授权、回盘与核销，复用 M14 机构付款账户、X03 访问判定和 X05 交换。只有工资付款权限的出纳尝试缴税，服务端拒绝且新增税款指令为零。开发期以具名合成样本及当前实际接口判定功能，真实银行或生产回执待相应渠道实际启用时记录。[维护与生效](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)

**已存在的额外要求也随本批处理。** 例如基线的个人基本工资编辑页要求每次更正填写「更正缘由」，215 也记有相应条款。批 1 由 C 在业务规则中区分普通误录更正、真实调薪、撤去核定、与已接受录用报价有差异的首次定薪。普通误录更正能从原单、原值和变化辨认时，修订 215 的对应条款，在技术规格中同步核页面、API、Go 与存储约束，移除无关缘由的必填和展示。验不填缘由也能保存且可按权查回原修订。216 明确要求的录用差额或口径判断仍随实际采用保存，原记录里的理由继续按现权可读。依据当前产品、旧合同与本批规则逐项处理已存在的附件或审批，不把“曾经必填”当成继续保留的理由。[基线的核定编辑页](https://github.com/jacksonlee411/CHNHCM-P/blob/5c81caa4df234f3f01323e384578cc222467c49c/apps/web/src/features/compensation/BasePayEditor.tsx#L490-L496) · [基线的 Go 缘由检查](https://github.com/jacksonlee411/CHNHCM-P/blob/5c81caa4df234f3f01323e384578cc222467c49c/internal/contexts/compensation/infra/postgres/award_write.go#L109-L111) · [215 业务规则](../specs/m09/215-assignment-base-pay.md) · [216 录用报价](../specs/m09/216-assignment-base-pay-contract.md#accepted-offer)

<a id="name-plan"></a>

### 2.2 薪资组更名与其他 PeopleSoft 用语的分批取舍

**已决定。** 「薪资组」是 Pay Group 在本项目的首选中文名。本机 9.1 的 `GP_PYGRP` 用「薪资组名称」，`JOB_DATA` 的「薪资」页和 `GP_RSLT_CAL_RUN` 的日历信息都用「薪资组」。三处能沿同一实际任职、同一组及其日历查到工资。项目词条仍为 `m10-payrollgroup`，英文模型 `PayrollGroup`、来源英文 `Pay Group` 和旧称「工资组」均能定位它。「工资组成项」说的是工资的组成，继续用原称。[320 命名决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md#source-names) · [薪资组词条](../architecture/target/17-terminology-glossary.md#term-m10-payrollgroup) · [Oracle Pay Group](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html)

下表列出值得更名的**下一批候选**。除薪资组外，涉及已有项目首选名的建议，在所属批两份规格评审通过后才变更。只涉及新配置对象的，优先采用已核的原名。中文取自本地 9.1 和 CubeBox 固定提交的 108/008 中文 PIA 记录，英文和办理结果核 Oracle HCM 9.2 Update Image 56。108 的 P 编号可回到组件页，008 的观察号可定位实际可见文字。本批没有取得的新版官方中文，留待对象实施时补查。[108 配置页索引](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/reference/payroll-108-peoplesoft-evidence.json) · [008 办理页观察](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/reference/peoplesoft-payroll-008-local-evidence.json) · [Oracle HCM 当前版本](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html)

| 批次和现有用语 | PeopleSoft 原件及原名 | 建议名称、对象与判别条件 |
| --- | --- | --- |
| 1–2 · 资格组、默认资格组 | P03 `GP_ELIG_GROUP`，**适用资格组**（Eligibility Group）。P04 `GP_ELEMENT_GROUP` 是元素组 | 建议将 M10 决定哪些工资元素可计的配置统一为**适用资格组**。元素组组织可复用元素，薪资组安排谁按哪本日历计薪，M09 薪酬计划资格另判。两人同组仍可仅一人有津贴资格。[Oracle 资格组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-eligibility-groups.html) |
| 2 · 舍入规则、取整 | P07 `GP_ROUNDING`，**取整规则**（Rounding Rule），有小数精度和取整方法 | 建议具名、可复用的配置对象统一用**取整规则**。结果仍按规则规定的小数位、方法和计算环节表达，例如 1.235 按四舍五入保留两位得 1.24。「取整」不隐含变为整数。[Oracle 取整](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-rounding-rule-elements.html) |
| 2 · 生成条件 | P09 `GP_GCTL_CONDITION`、P05 收入的「生成控制」（Generation Control） | 建议具名规则对象叫**生成控制**，其中需要满足的判断仍叫「生成条件」。在同一津贴上查常规条件未满足、一次覆盖 300 元、日历排除三种结果。[Oracle 生成控制](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-generation-control-elements.html) |
| 2 建规则、4 跑整组 · 处理清单、运行清单 | P12 `GP_PROCESS` 的「处理列表名称」「处理列表成员」（Process List），P13 运行类型引用该配置 | 建议将有顺序的区段配置统一为**处理列表**。改规则顺序影响计算，调整应算人员影响名单，前次核算批次仍能查回原配置。**核算名单**、**工资核算批次**各用原名。[Oracle 处理列表](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/setting-process-lists.html) |
| 6 · 工资单、已发布工资单 | `GPCN_PSLP_SETUP`（008 `cn-payslip-template`）显示「薪资单设置」，`GP_SS_EE_PSLP`（`epay-view-payslip`）显示「查看所有薪资单」（Payslip）。该自助样本列表为空 | 建议将员工可读的每期明细文件命名为**薪资单**，并同步「已发布薪资单」、发布记录与本人视图。旧称保留检索。已发布但银行尚未到账仍可看单，原单被替代后按权限回读。批 6 以实际发布、撤回及本人读取验收。[现有工资单词条](../architecture/target/17-terminology-glossary.md#term-m10-payslip) · [Oracle 薪资单模板](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/creating-payslip-templates.html) |

**有相同字样、不同保存对象的用语。** 下列取舍随相应批次进入两份规格；原名可以做对照，只有同一概念才登记为该词条别名。

| 批次 | 对照名称及办理差异 | 项目安排 |
| --- | --- | --- |
| 1、4 · 期间、日历、日历组、运行类型 | P14–P16 `GP_CALENDAR_PERIOD / GP_CALENDAR / GP_CALENDAR_RUN` 的期间定起止，日历连薪资组与运行类型，日历组可含多本日历。P13 的 Run Type 引用处理列表 | **工资期间、工资日历、工资核算类型**已有首选名。项目采用协调多本日历的配置时用**日历组**。给兼岗换日历只重算受影响工资，日历组、工资归并组和已有工资核算批次各按原身份核对。[Oracle 日历组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-calendar-groups.html) |
| 1、8 · 薪资管理计划、薪等、薪级、薪酬代码 | `JOB_DATA` 的薪资计划页及 P20/P21 对应 Salary Administration Plan、Salary Grade、Salary Step。本机同一任职可以没有薪等、薪级但有金额。`JOB_DATA` 的「薪酬代码」与 `GP_RATE_CODE` 的「比率代码名称」可沿引用取到金额与频率 | **薪酬计划、职级、职级薪酬标准、工资项目**各有更广或不同的职责。企业启用离散级内档次时，优先比较「薪档」与来源**薪级**，再定该对象名称。市场比较的薪酬比率是百分比，本机薪酬页的同形字样可表示金额及频率。[Oracle 薪资计划](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-compensation-and-budgeting/salary-administration-plans.html) |
| 2、3 · 收入、扣减、累加器、累计 | `GP_EARNING / GP_DEDUCTION` 的元素类型及 `GP_RSLT_CAL_RUN` 的「收入和扣减」对应 Earnings / Deductions。P11 `GP_ACCUMULATOR` 定义哪些元素加减；结果页另列「累计」 | 与源元素类别等义的新配置可用**收入、扣减**。员工本期扣款、个税专项扣除各有自己的金额。首次提供可配成员的对象时评估采用**累加器**，已有「工资累计」继续指已算金额；另核与既有「累计指标定义」的粒度后再决定是否共用名称。[本机配置与结果原件](../verification/320-mainland-payroll-review.md#native) |
| 4、5 · 冻结、完成、已偿还金额 | `GP_RUNCTL` 的 Freeze、Finalize 分别可见「冻结」「完成」，008 只证运行控制。扣减欠款页 Third Party Transfer 的 Amount Taken 在本机显示「已偿还金额」，指本次实扣的应转口径 | 保留正式动作**封存工资**，另查冻结、发布、实际付款的后果。转款仍写**按本期实扣额转**和**按应扣额转，付款方垫付差额**。本期应扣 600、可扣 400，次期仅回收 200，两种约定两期分别应转 400/200 和 600/0。[Oracle 欠款选项](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-deduction-elements.html) |
| 3、6、7 · 支付实体、纳税报告、总帐 | P01 `GP_PYENT` 的 Pay Entity 在一套工资配置下可有多个薪资组。`GPCN_TAX_DATA_RC`（008 `cn-tax-report`）是纳税报告运行控制，`GP_GL_MAP` 原页用「总帐」 | 按实际责任保留**薪资责任主体、扣缴义务人/扣缴主体、参缴单位、付款主体**，即使同一法人担任多种角色也分别判。报告、正式申报和实缴分别命名，项目写**总账**。工资出纳权限不能据此发起缴税。[各域责任](../architecture/target/04-china-localization.md) |
| 8–10 · 分配、授予、总报酬、委外 | eCompensation 的周期分配、Total Rewards Statement 与中国 Payroll Budget Control 分属不同对象。Payroll Interface 的文件输出和结果采用分开。本机本轮未核这些页面完整的官方中文字样 | 保留**薪酬授予、工资总额预算、已付现金、单位福利、总报酬**的现有含义。批 9 核授予与已付工资去重，批 10 在具名地区、供应商或行业格式启用时补采词形，分别验证送达和采用。公开英文先作检索线索。[Oracle 工资预算](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/understanding-payroll-budget-control.html) · [Oracle 委外交换](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-payroll-interface/understanding-data-exchanges.html) |

**首批更名怎样交付。** A 查对象目录、入口、帮助和返回提示，C 改 M10 组设置、任职归组、日历、试算结果以及服务端用语，F 同步 X03 范围选择、授权摘要及错误提示。E 核人事任职的来源标签，D 按六分支矩阵联验，B 只在既有条件触发时做容量。首批技术规格须覆盖目录与 API 说明、Go 返回的文字、前端、生成客户端和按文字断言的回归。用同一具名组的原号、新旧修订及已有授予从这三个入口核对，仍为同一组，撤权后旧链接仍按现权读取。保存的业务编码、`groupId`、表名、授权键或历史回执均不因改中文显示名而另立身份，用户自取的组名称保持原值。原型图题、既往验收和原始界面的原文按版本留存。其他已确认采用的名称按所在批次做同样的交接。[薪资组与任职合同](../specs/m10/221-award-delivery-adoption.md#pay-groups) · [逐组授权](../specs/x03/028-local-account-and-authorization.md#8-发放工资核算职责)

<a id="batches"></a>

## 3 十批业务交付及依赖

下表的前置指实际联验所需的**具体成果**。同一批内可分别交付和合入没有依赖的子项。设计取证、词条盘点、提供方合同和独立预期可在前置实现完成前并行。每批的源名称从 [224 组件记录](../verification/data/224-payroll-prototype-rounds/local-sources.json)、[320 分项证据](../verification/320-mainland-payroll-gap-assessment.md#sources)及列出的 PeopleBooks 定位。

| 批次、主责领域及差距 | 先查哪些 PeopleSoft 设计 | 实施路径及前置 | 可独立复算的交付出口 |
| --- | --- | --- | --- |
| **1 薪资组、日历、基本工资试算** · M09/M10，G02、G04 | 第 2 节四行，从任职「薪资组」到日历、费率代码、收入计算、结果页。查资格组与元素组、按人分配、日历排除及生成条件（CORE-028/035） | 从 221/225 已验链盘点词义与行为差异，只实施已确认缺项。#126 承接制度显式使用服务范围的增量，其他归组继续按 221 | 主岗 8,000、兼岗 2,200 × 8/22 ＝ 800，总毛薪 8,800。兼岗误入自然日组得 733.33，更正后仅差 66.67。核算员按原号可复读两版。同组两人只给一人分配的津贴分别可办、无资格。批 2 接资格具备而数量待补的样本，详见下文。 |
| **2 工资规则、一次输入与假勤** · M07/M08/M09/M10/M13，G04–G06 | `GP_ROUNDING`、`GP_PRORATION`、`GP_GCTL_CONDITION`、`GP_PI_MNL_ERNDED`、`GP_ABS_EVENT`。核对顺序、舍入点、一次性输入与持续项、实休与额度。008 的手工输入仅见搜索 | 用批 1 工资行接确认数量及原版。先固定金额、比例、分档、上下限、折算和舍入，遇具名制度不能表达再扩展规则。明确多来源优先级、停止/撤行和缺值 | 25.50 × 22 得 561。两笔同人同日同项不同来源均采用，重送同一笔新增零。接批 1 的逐人资格，缺数量待补，显式零可算零。一次输入、日历排除和生成条件分别验证。规则循环拒绝，原版仍可重演。 |
| **3 一地常规净薪与累计** · M10/M11/M12，G09、G11、G12 | `GP_ACCUMULATOR` 成员/期间，`GPCN_TAX_REG` 税区，`GPCN_PHFSI_REG` 险种、地区、起日及账户。分别核所用基数、限额、个人与单位份额 | 批 1 任职、批 2 所需收入齐备后贯通。建议上海先行。M12 出个人与单位义务，M11 按扣缴主体、税年和所得类别评估，M10 保存采用。区分试算、封存承诺、依法确认所得及机构实缴 | 同一居民连续两月再同月补发，逐行核毛薪到净薪。双岗同一参缴义务只扣一次。换扣缴主体单独验累计。年中期初重送无重复。先封存 2025-07、08，再处理 09-18 公布且 07-01 起生效的上海基数上下限，两名样本一人触界、一人处于共同区间，分别核补差和零差，原账可读。[上海通知](https://rsj.sh.gov.cn/tgsgg_17341/20250918/t0035_1435637.html) · [累计预扣](https://fgk.chinatax.gov.cn/zcfgk/c100012/c5194838/content.html) |
| **4 整组识别、重算及封存** · M10/X03，G07、G18、G20 | `GP_RUNCTL` 的 Identify、Calculate、Recalculate All、Finalize 及 `GP_CALRUN_STAT`。本机现有运行控制证据待补整批执行 | 选人、异常行与批次恢复可用批 1 工资开展。正式封存联验接批 3 税费承诺。名单修订、冻结后的变化、全组读权和可重算人员分别判定 | 100 人中 1 人缺来源，展示 99 份结果和 1 人待补。只补该人仅重算 1 人，改多人共用规则时重新列出全部受影响人。最终核齐应算名单，双会话只生一份正式结果，撤权后合计不泄漏。[Oracle 核算步骤](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/processing-concepts.html) |
| **5 追溯、离职、非周期与欠款** · M04/M08/M10/M11/M12，G08、G10、G11 | `GP_TRGR_SETUP`、`GP_RTO_PRC_DEFN`、`GP_OFFCYCLE_REQ`、`GP_DEDUCTION` 的欠款页与收款人页。区分线下已付登记、更正、额外支付、预发。对照部分扣与整扣、两种第三方转款 | 用批 3 原期累计及批 4 正式结果定位受影响期间。离职接结束日及假期余额，按给付条件分项核定。年度奖金核两种计税方法及原年次数。税后承诺触发净转毛，只有收敛的候选可采用。M10 按受款约定记录原扣款、结欠、应转及回收，交批 6 办资金、批 7 核垫付 | 已确认 10,000 → 10,500 → 10,300，第二次对外差额 −200。普通扣款应扣 600、可扣 400，在允许部分扣时，按实扣转的两期应转 400/200，付款方垫付时为 600/0。线下已付 1,000 元凭原支付凭据登记一次，重复提交仍为同一件。按实际日期办理适用的所得及成本采用，批 6 新增可付额和银行指令均为零。另验尚未支付的同额追加、只准整扣、预发抵扣、离职零项和跨年更正。[Oracle 非周期四类](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/types-off-cycle-transactions.html) · [扣款原型](../specs/m09/prototype/320-mainland-payroll.html#deduction) |
| **6 工资单、自助与逐笔付款** · M01/M10/M14/M20，G13、G14 | `GPCN_PSLP_SETUP` 模板、`GP_SS_EE_PSLP` 本人查看、`GP_NET_DIST` 净薪分配、`GP_PMT_PREPARE`、`GP_BNK_RCN_EXCP`。中国 EFT 依具名格式查 | 批 4 封存件供发布和付款分别采用。M01 管账户身份，M14 管支付用途、拆分及回盘，M20 按本人当前权限展示 M10 的发布件。替代工资单及后继付款接批 5 差额。M14 接经授权的普通扣款应转，按具名受款人和原义务发指令、追踪逐笔回盘 | 已封存未发布时员工不可读，已发布未到账时可读工资单。两行一行退回只重发该行，未知先查原号，重收回盘新增到账零。撤权后旧链接无法取得金额。对批 5 的 1,000 元，凭据证明线下已付时新增指令零，尚未支付的同额追加经授权可付一次。垫付例按原指令实付 600，次期收回 200 时第三方新增实付为零。 |
| **7 申报、机构缴付、成本与总账** · M11/M12/M14/M15/X05，G12、G15、G17 | `GPCN_TAX_DATA_RC` 税报、`GPCN_CR_RPT_DTA_RC` 封存后抽取、`GPCN_PHFSI_DATA_RC` 社保/公积金报表，以及 `GP_GL_MAP / GP_GL_VIEW`。本地税报只见运行控制，险金报表实机待查。`GPCN_PHFSI_SET` 是个人参缴选择页，归批 3 | 与批 6 并行，用批 3 义务和批 4 工资结果编制各自应付、申报行及分摊凭证。补退依批 5 原期差额，相应资金状态按 M14 公共协议与所属域结算账核对。X05 保全交换文件和回执身份，各域写本域受理、应付或过账结果 | 两行申报一行拒绝，仅该行修报，受理与实缴各有金额。部门改分摊可在开放期分别 +200、−200，净薪新增应付零。M15 按批 6 原资金流及次期扣回复核垫付 200 到结清，新增工资成本为零。原期关闭后原凭证、差额及外部回执均可复查。[Oracle 险金报表](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/generating-public-housing-fund-social-insurance-reports.html) |
| **8 薪标、市场参照和周期授予** · M03/M09/M10/M17，G01、G02、G03 | `SALARY_PLAN_TABLE / SALARY_GRADE_TBL` 的 Plan、Grade、可选 Step，Administer Cycle 的造册、开放、写回，Allocate Compensation 的建议与部门资金。市场调查另查地区、报价矩阵及职务匹配。108 的美国计划只供查通用结构 | 与批 2–4 的专项并行预研。用批 1 核定及 222 已有名单、拨付、授予完成合同联验。接真实 M17 绩效来源、部门以下预算。离散晋档、佣金、十三薪、资金同比压缩按制度分别启用 | 同口径月薪 9,000 对内部中点 10,000 为 90%。只更换同职务的外部调查地区或报价日期，应能读回两次报价及差额，内部比率仍为 90%。缺内部中点留明原因。绩效改版可定位原名单及后继授予，已发奖金多付只追原差额，常规与单发只正式消费一次。[222 现有合同](../specs/m09/222-compensation-cycle-allocation.md) · [Oracle 周期办理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-ecompensation-manager-desktop/understanding-cycle-administration.html) |
| **9 工资总额预算、总报酬及分析** · M03/M09/M10/M12/M13/M14/M15/M20/X06，G01、G16、G18、G20 | Payroll Budget Control 的预算科目、累计成员、组织节点、预算期与工资期，Total Rewards Statement 的现金和非现金项目。核工资差异、异常阈值和可下钻原件 | 预算定义可先与批 8 比对。执行数联批 7 已确认成本，员工年度展示联批 6 授权和批 8 授予。先在对象合同明确企业工资总额的编制主责、科目与期间，再建账。M03 编制预测、M09 授予池、M15 实际和 X06 只读报告各守原事实 | 总预算 100 万，成本 92 万已含奖金 8 万，执行数 92 万。本例按年内已付现金展示。M14 原资金行定支付年度，M10 已付工资 12 万中含原奖金 1 万，M09 同一授予不再加，另笔已授予未支付的奖金不计当年现金。M20 加上单位福利 1.2 万后展示 13.2 万，能从奖金回到原授予和支付日。撤权同时裁剪明细和可反推的汇总。[Oracle 中国工资预算](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/understanding-payroll-budget-control.html) |
| **10 第二地区、特殊人群与条件接口** · 各原责任域，G08、G10–G12、G14、G17–G20 | 优先选与首地基数、取整或政策起日确有差别的第二地区。重查中国税与参缴页。具体渠道对照 `GPCN_EFT_RNCTL`、CNAO 的 `GPCN_CNAO_RPT`、委外 `PI_RUNCTL_PNL` 的全量/变更导出与结果导入 | 常规地区扩展依批 3，跨年与非居民分类/更正依批 5，具名交换依批 6/7。CNAO 按适用单位和格式，委外按国内供应商与客户制度。工作中心、助手或移动自助有独立适用任务时再接。旧实例税表仅用于历史期间 | 相同薪资切换适用期间或人员类别能解释差额。委外重送同一行不重复计薪，独立区分送达、供应商完成及结果采用。第二地区的本地预期、无适用条件的去向和已覆盖的渠道分别登记。[Oracle 委外交换](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-payroll-interface/understanding-data-exchanges.html) |

**按缺口找主批。** G01、G03 查批 8，G02 查批 1，G04–G06 查批 2，G07、G18、G20 查批 4，G08、G10 查批 5，G09、G11、G12 查批 3，G13、G14 查批 6，G15、G17 查批 7，G16 查批 9，G19 查批 10。同一项的后继去向见表内交叉编号。例如批 2 固定规则版本和依赖，批 4 交规则差异、脱敏计算追踪、原版本归档恢复及工资异常清单，批 9 才把可披露的合计供集团分析。批 10 以后按同一方法逐地、逐期间登记已支持的人群、规则和渠道，第二地区样本只代表其实际覆盖。

### 3.1 三项容易混淆的办理结果

- **批 1、2 的元素资格与金额。** C 先从本机 P03/P04 记录追到元素组、资格组、工资日历的 Excluded Elements、个人分配的 Apply 和生成条件。按人分配的合成津贴，甲乙同属一薪资组，只有甲获分配。批 1 验甲具资格、乙无资格。批 2 区分 M07 已确认的常规数量与核算员获权录入的单次覆盖（Positive Input 的 Override）。对甲的同一津贴分别核三次。在日历允许、其他资格满足时，只给常规数量而该项生成条件不满足，本次无该项。在相同条件下给有效单次覆盖 300 元，按源设计越过该实例的生成控制，本次计 300 元。在工资日历明确排除该项后，即使仍有这笔覆盖，本次也不计该项。另验常规资格及生成条件均满足的情形，撤回必要数量为待补，显式零可算零。项目如改变覆盖或停止顺序，先在合同写出理由与不同预期。[Oracle 元素资格与日历排除](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/element-eligibility.html) · [Oracle 一次输入与生成控制](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/using-generation-control-multiple-resolutions.html)
- **批 5–7 的普通第三方扣款。** 对照欠款页 `GP_ERN_DED_ARR` 的 Third Party Transfer 两项 `Amount Taken / Amount Calculated`，再查 `GP_RCP_DED` 的受款人。批 5 的 M10 按原债、受款约定和所属期区分实扣、欠额、应转与次期扣回。批 6 的 M14 按普通第三方付款用途关联该义务、受款人、指令和资金原号，员工净薪、税险机构缴付分别核对。当期应扣 600、实扣 400，次期仅扣回 200，没有新增应扣。按实扣转时两期各有 400、200 的资金行。按应扣转且首期付款成功时，第三方首期收到 600，次期无需新增指令。首期回盘重复或未知时先据原号核对。批 7 的 M15 依同一垫付核对首期 200 与次期清偿 200，保留现金和工资扣回的不同来源。只有工资扣回时，第三方新增资金流水为零。[Oracle 欠款与受款人](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-deduction-elements.html)
- **批 8 的市场报价与内部薪带。** C 在 M09 核 `GEOGRAPHY_TBL` 的地区与有效日、`WCS_LK_TBL_DEFN` 的调查矩阵和 `JOBCD_MP_SAL_SURV` 的职务匹配。保存调查来源、样本职务、地区、参考日、币种和频率。合成同职务月度基本工资市场中位值在两个地区分别为 10,000、12,000 元，个人 9,000 元对市场的差额分别为 −1,000、−3,000 元。只换地区，内部中点、核定工资、授予及本期计薪都不变。调查缺失时可显示来源待补。[Oracle 市场调查矩阵](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/setting-geographical-areas-market-pay-matrices.html) · [职务匹配页](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/classifying-jobs.html)

跨域条款依各自的目标合同细化。[个人所得税](../architecture/target/modules/m11.md) · [社保与公积金](../architecture/target/modules/m12.md) · [支付与对账](../architecture/target/modules/m14.md) · [工资成本](../architecture/target/modules/m15.md) · [编制预算](../architecture/target/modules/m03.md) · [绩效来源](../architecture/target/modules/m17.md) · [员工工资单视图](../architecture/target/modules/m20.md)

<a id="branch-work"></a>

## 4 六分支并行与交接次序

D 负责全线统筹，开单时按下表拆到**每项交付一个牵头分支**，写明领域写入者、提供方、消费者、候选基线和实际联验样本。C 牵头第 1–8、10 批的工资链联验，A 牵头第 9 批预算与展示联验。表内分支各自牵头本格交付。为使第 3、7 批的税和参缴能分头实施，拟由 E 交付新增 M12 参缴规则及机构账，C 交付 M10/M11 和 M15。E 也牵头列明的人员、假勤、福利与绩效来源增量。A 牵头跨对象用语、共用表达及列明的 M03 预算、M20/X06 只读视图。F 专责 X03 公共授权，各域在自己的读写处执行。以上分配限于本路线的新任务，已在原单办理的修复、4380 保管及原采用仍归原负责人。[005 固定分工](../governance/005-branches-and-documents.md) · [领域边界](../architecture/contexts.json)

| 批次 | A · 目录、共用体验及指定视图 | B · 容量候选 | C · 薪酬及结算 | D · 统筹集成 | E · 人事及指定来源 | F · X03 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | 从目录、任职和结果核薪资组同义词及返回 | 归组查询 | 核定、归组及逐人项目资格到日历试算，回归 #126 | 定基线，先接原任职及授权，再集成消费 | 提供兼岗、起止与更正版本 | 分组读、试算和撤权矩阵 |
| 2 | 对齐输入、撤行、差异定位与规则名称 | 大批输入及去重 | M10 规则、优先级及输入采用 | 锁定同日多来源的身份与次序 | M07/M08 实际量、M13 福利参与/扣费事实 | 分离输入维护和工资金额读权 |
| 3 | 核税区、参缴地、义务/实扣标签与证据展开 | 多期累计、参缴批量 | M10 毛到净、M11 评估/确认与税务累计 | 统一两个相邻月份、支付日、人员及对账键 | M12 地区政策、基数、义务、个人与单位份额 | 分开税务、参缴、薪资组的动作与读权 |
| 4 | 核名单、错误定位、过滤和返回原行 | 名单识别、增量/全量重算 | M10 批次和封存恢复 | 排规则变更、并发撤权的联合窗口 | 新聘、调动、离职来源及其影响范围 | 组级封存/读取、代理到期和汇总裁剪 |
| 5 | 对齐更正、额外支付、预发及收回用语 | 跨期影响名单、并发重跑 | 追溯、普通扣款/垫付原债与应转、所得分类及非周期 | 协调原期/支付期、已付/未付合成原号 | 结束任职、未休余额、M12 原义务重核 | 原件/后继读权，分开办理及资金执行 |
| 6 | M20 本人工资单视图及撤权返回 | 集中查看工资单、回盘匹配 | M10 发布、M14 员工与第三方各自的指令、未知及退回 | 协调具名文件、原请求及独立发布 | M01 账户身份、所属人和历史版 | 发布权、本人授权与出纳职责分离 |
| 7 | 检查报送、受理、实缴、过账的词义和下钻 | 批量报送、更正和凭证查询 | M11 税报/应付、M15 分摊/过账与垫付核对、M14 端口及 X05 交换设施 | 先确定交换键及格式提供者，再联验行级回执 | M12 申报、机构应付和补退回执 | 报送、付款和财务使用各自的授权范围 |
| 8 | 职级/薪带/薪档、经理分配与既有配置对照 | 周期名单和预算并发 | M09 薪标、市场报价、授予与 M10 唯一采用 | 先接绩效、再接授予，协调与常规工资并行 | M17 已确认绩效、M04 任期及其采用的 M03 职级 | 经理范围、预算可读与授予权 |
| 9 | M03 编制预算与 X06 执行分析、M20 本人年度视图 | 预算实际比较、授权汇总 | M09 授予、M10 工资、M14 实付日及 M15 成本原件 | 裁定总额预算新增对象归属、归属期及唯一写入者 | M12/M13 单位缴费和福利事实、M04 任职所采用的历史归属 | 汇总下钻与历史撤权防反推 |
| 10 | 行业格式和第二地区的术语/入口取舍 | 按已启用的渠道选容量基线 | 地区税务、委外核算采用、银行适配 | 按触发条件开单，协调格式/版本及各地证据 | 第二地 M12，M01/M04 提供 M11 判断税籍所需的人事事实 | 供应商最小数据范围、授权及撤回 |

**六分支怎样写到各自的两份文档。** A 写经办术语、入口/返回与共享实现，C 写计薪、现金或成本规则及其对应的 Go/采用，E 写人事或参缴事实与版本接口，F 写可办/可见边界及 X03 判定和接入。D 每批写联合场景的业务出口和提供方/消费方联验技术规格，用原规则 ID 对齐各域，在原工单关联两份文档。B 在 005 允许并实际承接容量专项时，业务规则写该负载下仍须成立的金额、人数或防重结果及其原规则，技术规格写负载、分母、并发及测量办法。D 先确认 A 无任务，再给 B 安排专项。B 接单后建立两份规格并完成方案评审，再做容量实测。布局、容量和集成等专项可引用本批已核的 PeopleSoft 业务操作，项目专有的技术机制说明实现依据及适用边界。各分支对自己承接的条款负责，避免重复定义同一笔工资。

**哪些工作可以同时做。** 第一批取证就可由 A 查术语与参照页、E 查任职和地区来源、F 查授权、C 查工资元素及日历，D 整理公共端口和样本。批 1 的核定和工资行合同可用后，批 2 的假勤输入、批 3 的两套政策取证、批 4 的名单设计与批 8 的周期来源可并行。批 3 的 C 税评估和 E 参缴义务分别出公开结果，再用同一人联验。批 4 完成常规封存后，批 5 的更正、批 6 的员工本人视图和付款、批 7 的申报与成本可按子项前置推进。批 9 先定预算口径，等实际成本与已授予原件齐备再比执行。批 10 的地区或渠道样本可提前核对，按第 3 节指定的原件接入。一个分支同一工作树按优先级顺序交付，同一接口只有其所属域改写。

**怎样使用三台主机。** A、B 共用 Vivobook。表内 B 栏是各批可选的容量专项。只有 D 查清 A 无任何在办、等检查、评审或联验任务，且已排入该容量题目的独占窗口时，B 才启动。其余时间 B 待命。A 接新单时 B 保留已发样本、安全收尾让机。#98 仍按原容量题目办理，新增薪酬容量另列样本量、分母、耗时与同条件复查。C、D 共用 X1，D 为本机 PeopleSoft 操作、C 的重型回归及原址更新错峰。D 的文档、工单和远程检查可同时推进。E、F 共用 P53，可并行核对合同和编码，重型构建、实库和浏览器按 D 排定的窗口交错。每个固定工作区保持独立 profile，不占用其他分支的持久环境。[B 原单 #98](https://github.com/jacksonlee411/CHNHCM-P/issues/98) · [三机与容量条件](../governance/005-branches-and-documents.md#6-并行开发与跨主机协作)

**交接时交什么。** 提供方交业务身份、所属域、业务日/有效段、原修订、金额及单位、可读范围以及缺失/失效的行为。消费者回交实际采用的原号和结果。D 按提供方 → 消费方 → 同样本联验排合入次序。需要同一短事务保护的封存、税承诺及个人义务采用，共同验证并发、回滚及重试，避免分支各自以模拟端口宣告完成。原有 319 的 [A #124](https://github.com/jacksonlee411/CHNHCM-P/issues/124)、[部门 #125](https://github.com/jacksonlee411/CHNHCM-P/issues/125)、[C #126](https://github.com/jacksonlee411/CHNHCM-P/issues/126)、[E #127](https://github.com/jacksonlee411/CHNHCM-P/issues/127)、[F #128](https://github.com/jacksonlee411/CHNHCM-P/issues/128) 继续在原单交接。D 在 [#103](https://github.com/jacksonlee411/CHNHCM-P/issues/103) 统筹获派子项，开单时核同源开放 PR、迁移领号与共同基线，源分支各自向 main 交付。

<a id="exit"></a>

## 5 各批验收、未决事项和关闭

1. **方案阶段。** 独立评审者逐分支核本批两份规格及其互引，对照本机、最新 PeopleSoft 章节、已有项目词条与正常菜单，核每一个沿用和差异的业务后果。对同名异义、一项源功能由多域承接、仅有运行控制等逐项核实。每批在其对象合同列一个正常样例和一个足以辨别错误设计的反例，并标哪些沿用 223 原件、哪些待本批补证。[003 两阶段评审](../adr/003-implementation-stages.md#independent-review-rounds)
2. **实施阶段。** 进入所属域的真实 Go 入口和隔离实库，按正常桌面菜单复算金额、状态、原修订、当前读权、取消、更正、重复提交和并发。页面按 012 在同一构建的 1440×900 正常视口核对列表/详情、键盘及返回，受影响关键路径另验原生 200%。更正能核原值，删除误增记录保留日志。已封存件读回当时采用。每批实施后重新起算独立评审。按 137 选本地检查和 PR 检查，按 003 记录首败、复验和未覆盖项。[共享交互](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [后台维护](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) · [质量门禁](../governance/137-actions-and-validation.md)
3. **原址与外部证据。** 自动回归使用合成样本及自有可丢弃环境，完成后核对回收。C 依实际改动在保管的 4380 等原址保留既有工资与卷、升级并复查，其他固定原址由其保管分支办理。本机 PeopleSoft 样本注明保管及恢复点，截图、客户登记和真实凭据留在受限环境。银行、申报与总账可先用合成文件及回执验证字段、恢复和逐笔金额。具名外部接入后另记真实覆盖。开发阶段按项目验收证据推进。[原址更新](../adr/003-implementation-stages.md#acceptance-environment-update) · [固定环境与临时资源](../guides/017-local-bu-development.md#local-runtime-cleanup)
4. **条件能力与计划关闭。** 工资总额编制、机构渠道格式、自动晋档、净转毛、委外及 CNAO 等分别按第 3 节的责任方和触发条件复核。若该企业/地区未启用，记录源 ID、适用边界、责任方和再次评估的事件。D 逐批由 G01–G20 追到 217 项原 ID 以及补充的 HR 能力，登记已验、待改或有条件暂缓的具体出口。正式产物归术语表和对象合同，UI 共性归 012/514，完成或转交过的事项附原单与受测候选，按 014 办理归档。[登记与归档](../governance/014-document-management.md) · [登记表](../governance/registry.json)
