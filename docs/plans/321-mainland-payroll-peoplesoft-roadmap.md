# CHNHCM-321 中国大陆薪酬 PeopleSoft 对标实施路线图

**2026-12-25 接续。** 第二、四阶段[性能专项已分项交付](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-8064801783)。第四批按 [328 整组核算实施计划](328-payroll-batch4.md)执行，属于 327 第五阶段。

**第四批进展。** [#234](https://github.com/jacksonlee411/CHNHCM-P/pull/234) 已合入整组正式封存。百人正常和一人待补、共同规则变化、补算和并发结果见[第四批验收](../verification/328-payroll-batch4.md)。[原库复验](../verification/328-payroll-batch4.md#105-保留两套原库分别更新和重查)与[四档实测](../verification/328-payroll-batch4.md#11-第六步整版实测)分开。既有累计查询的部分授权曾超时，两千人原参数下封存曾失败，保留首败和实测条件。

## 1 交付目标和起点

**2026-12-24 进度。** 工资前三批功能已交付。第三批的[验收结果和保留事项](../verification/327-unified-delivery.md#182-第三批功能核对)按适用条件分别记录。性能专项后续单办，第四批未开始。

**2026-12-23 起的实施顺序。** 按 [005 统一实施](../governance/005-branches-and-documents.md#d-delivery) 和 [327 六阶段计划](327-unified-delivery.md)，由 D 独立承担第 2、4、5 节原各支的实施与交付，原列保留作业务范围清单。工作树、独占主机和原址不随分工自动转交。第三批由 D 在 [#197](https://github.com/jacksonlee411/CHNHCM-P/issues/197) 单独结案。第四批可先做对标、样本和方案，正式实施等第三批结案。此顺序优先于第 3 节允许提前实施子项的一般约定，产品依赖、成对规格、按范围独评及整版验收继续适用。

工资经办人应能说明一个人为何入本期名单、每笔工资从哪里来、税费依据哪个地区和期间计算、更正后应补多少，以及钱付给了谁。HR 应能说明员工待遇为什么变化、谁授予、何时进入工资。十批从已具备的基本工资试算出发，覆盖 320 的 G01–G20。每批交一项能从正常菜单办理并按原号复查的结果。国内委外、特定行业报送及依企业制度启用的能力有各自触发条件。[320 对标与命名决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md#before-design) · [20 组差距](../verification/320-mainland-payroll-gap-assessment.md) · [217 项来源索引](../reference/320-mainland-payroll-coverage.csv)

基线为 `main@5c81caa4df234f3f01323e384578cc222467c49c`。223 持有原三阶段交付和分项实测，225 已验双日历，319 的 C 工单继续负责服务范围用于定薪及工资采用。自 2026-12-11 起，本路线图是薪酬模块后续实施的唯一依据，统一确定范围、优先次序、依赖、派工和验收出口。各批规则及实现细节由第 2.1 节规定的两份规格持有，页面遵循 012 和相应对象合同。已有切片在相关批次作为回归，复用时记原证据及剩余差异。320 的三个交互样例随对应批次查证。第 1 批已于 2026-12-11 在主线完成联验，见[首批结单与原址复查](https://github.com/jacksonlee411/CHNHCM-P/issues/149#issuecomment-7620553501)。方案采纳、各批开工和产品实测分别登记。[223 实际进度](223-compensation-payroll-roadmap.md#milestone-evidence) · [225 双日历](../verification/225-payroll-product-acceptance.md) · [319 定薪原单 #126](https://github.com/jacksonlee411/CHNHCM-P/issues/126)

<a id="design-entry"></a>

## 2 每批如何从原件走到项目设计

D 开单时从 217 项按 G 编号选取本批原能力 ID。经办任务还涉及基础薪酬、周期分配或总报酬时，另列对应的 HR/eCompensation 章节。所属域先完成 [320 第 4、5 节](../adr/320-mainland-payroll-peoplesoft-benchmark.md#before-design)的对照，再画本期原型、确定项目字段及编写 Go。下表是第一批的起始材料。更名以[第 2.2 节](#name-plan)的决定和批次安排为准。后续批次也须补齐对应页面、原字段和办理后果。第 3 节给的是查证入口及预期，不能据此把未查的页面登记为已查。

| 实际组件、页面和字段 | 源系统怎样办理 | 项目名称、权责与采用 | 为什么保留差异，如何复查 |
| --- | --- | --- | --- |
| `GP_PYGRP`，PeopleBooks 的 Pay Group Name、Defaults 页。中文 PIA 的 `JOB_DATA`「薪资」页字段「薪资组」，`K6002/0` 的值为 `K6CHNMONTH` | 查支付实体下的组、发薪安排和默认规则，再查任职实际归组 | 项目首选名为「薪资组」，`Pay Group` 和「工资组」可检索到同一词条。M10 持有按日的计薪归属，M04 提供具体任职 | 同一人两份任职可采不同组。改兼岗归属仅影响兼岗。制度显式引用 HR 服务范围时沿 #126 取适用依据。[薪资组词条](../architecture/target/17-terminology-glossary.md#term-m10-payrollgroup) · [Oracle 分组字段](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html) |
| `GP_CALENDAR_PERIOD / GP_CALENDAR / GP_CALENDAR_RUN`，期间、日历及日历组，样本 `K6CM06M01JANPAY` | 工资日历选薪资组、期间及运行类型，日历组可含缺勤日历与工资日历 | M10 用「工资日历」表达组的所属期、折算及计划支付，工资行固定当次日历修订 | 仅改计划支付日时，8/22 的覆盖及 800 元不变。原单仍能读回原支付日。一次日历组可含多本日历，每本工资日历分别指向所属薪资组。[221 双日历合同](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial) |
| `JOB_DATA`「薪酬」的「薪酬代码」「频率」，`GP_RATE_CODE` 的 Definition 页，`GP_EARNING` 的 Calculation 页 | 2008-01-01 任职行的 `K6CBS1` 年额 75,000、月额 6,250。`CN RC BASE SALARY` 引用该代码。`MONTH SALARY` 的计算定义引用该费率，有生成条件 `CN GC ACTIVE` 和金额调整公式 | M09 持有个人基本工资核定。M10 持有「工资项目」、共享映射和运行时采用。用项目词条与原中英文回查同一条款 | 共享映射影响所有适用任职，个人改薪影响本份核定。把本机以金额和频率表达的「薪酬比率」同市场比较中的百分比区分开。缺必要来源与显式零分别显示。[实机记录](../verification/320-mainland-payroll-review.md#native) · [公开采用合同](../specs/m10/221-award-delivery-adoption.md) |
| `GP_PROCESS` 的 Definition 与 `GP_RSLT_CAL_RUN`「收入和扣减」 | `CN PR PAYROLL` 引用 `CN SE EARNINGS`。2006 年历史工资在第二本日历，月薪 3,409.09 加住房津贴 2,727.27 得毛薪 6,136.36，净薪 5,062.41 | M10 用已发布日历和本次规则试算，保存来源与结果。开始试算、封存工资、发布工资单分别受权 | 2008 年任职与 2006 年工资分别取证。试算不生成应付，历史净额不作当期税法预期。[320 本机组件、样本与历史结果](../verification/320-mainland-payroll-review.md#native) |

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

**何时可以实施。** 先完成第 2 节原件对照，再写两份规格，形成待评的原型及字段设计。两份规格按 003 成对独评，先核业务前提，再用 SOC 判断整改取舍。方案通过后才按受评版本实现。不同对象的两份规格可同时送评。评审者用同一合成样本从经办入口推到 Go 判定、保存结果和更正后可查的历史。若两份文档对同一对象、金额、权限或动作给出两种答案，修订后再据以实现。源接口已定即可推进消费方设计，同一样本再核双方的名称、金额、修订与办理结果。对象负责人在既有工单和项目评审中完成交接。实施后按各批真实入口核对最终候选，性能优化不限轮次，其他范围与方案共用五轮上限。[003 评审条件](../adr/003-implementation-stages.md#independent-review-rounds)

**怎样组织评审。** 第 2 批保留整版计数，执行[同因排查、整改验证和证据复用](../adr/003-implementation-stages.md#payroll-review-evidence)。第 3 批起按[003 的业务范围与整版确认规则](../adr/003-implementation-stages.md#payroll-review-scope)办理。沿用已采纳的方案结论，按[005](../governance/005-branches-and-documents.md#payroll-review-coordination)在原单组织交件和复审。例如参缴义务改变时，沿原号追查个人扣减、税务依据、工资采用与封存，逐项判断哪些结论须重评。

第 2 批于 2026-12-12 启动。[322 业务规则](../specs/m10/322-payroll-input-batch2-business-scenarios.md)持有跨域业务规则和联验预期，[323 技术规格](../specs/m10/323-payroll-input-batch2-integration-contract.md)持有来源交接、采用身份、处理顺序和联验要求。各责任分支在原工单登记本域两份规格、实际实施和独立评审。[联合方案评审](../verification/321-batch2-coordination-review.md)

2026-12-15，C 在 `main@46e28326` 的[独立持久库](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7732862150)联验工资规则、一次输入与假勤。公开 API、普通菜单 100% 和原生 200% 各办 11 项。新库接管 4380 后，三列共 33 个试算号均按原号查回，撤权和两库隔离复验通过。[#158 原址实证](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733406531) · [017 复启及旧档查阅](../guides/017-local-bu-development.md#payroll-4380) · [D 在总单 #157 核收五项业务出口](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7733485716)

**经办人需要提供什么。** 工程上的出处、设计差异、独立算例及验证结果由项目团队维护。薪资组更正直接选原记录和新值，系统留变更日志。批 5 登记线下已付，有对应业务记录就选原付款。支付发生在系统外时，采用原支付记录可定位的标识、金额与支付日，例如银行流水号或支票号。能据原号查明的信息直接带出，经办人无需再次上传凭证。普通维护由有权经办人一次保存，无须理由、证明、签字或审批待办。对外付款按款项用途核权。工资及普通第三方扣款划转归 M14。缴税、参缴和福利供应商款分别由 M11、M12、M13 持有义务、结算授权、回盘与核销，复用 M14 机构付款账户、X03 访问判定和 X05 交换。只有工资付款权限的出纳尝试缴税，服务端拒绝且新增税款指令为零。开发期以具名合成样本及当前实际接口判定功能，真实银行或生产回执待相应渠道实际启用时记录。[维护与生效](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)

**已存在的额外要求也随本批处理。** 例如基线的个人基本工资编辑页要求每次更正填写「更正缘由」，215 也记有相应条款。批 1 由 C 在业务规则中区分普通误录更正、真实调薪、撤去核定、与已接受录用报价有差异的首次定薪。普通误录更正能从原单、原值和变化辨认时，修订 215 的对应条款，在技术规格中同步核页面、API、Go 与存储约束，移除无关缘由的必填和展示。验不填缘由也能保存且可按权查回原修订。216 明确要求的录用差额或口径判断仍随实际采用保存，原记录里的理由继续按现权可读。依据当前产品、旧合同与本批规则逐项处理已存在的附件或审批，不把“曾经必填”当成继续保留的理由。[基线的核定编辑页](https://github.com/jacksonlee411/CHNHCM-P/blob/5c81caa4df234f3f01323e384578cc222467c49c/apps/web/src/features/compensation/BasePayEditor.tsx#L490-L496) · [基线的 Go 缘由检查](https://github.com/jacksonlee411/CHNHCM-P/blob/5c81caa4df234f3f01323e384578cc222467c49c/internal/contexts/compensation/infra/postgres/award_write.go#L109-L111) · [215 业务规则](../specs/m09/215-assignment-base-pay.md) · [216 录用报价](../specs/m09/216-assignment-base-pay-contract.md#accepted-offer)

<a id="name-plan"></a>

### 2.2 薪资组更名与其他 PeopleSoft 用语的分批取舍

**已决定。** 「薪资组」是 Pay Group 在本项目的首选中文名。本机 9.1 的 `GP_PYGRP` 用「薪资组名称」，`JOB_DATA` 的「薪资」页和 `GP_RSLT_CAL_RUN` 的日历信息都用「薪资组」。三处能沿同一实际任职、同一组及其日历查到工资。项目词条仍为 `m10-payrollgroup`，英文模型 `PayrollGroup`、来源英文 `Pay Group` 和旧称「工资组」均能定位它。「工资组成员日历」随组更名为「薪资组成员日历」。「工资组成项」说的是工资的组成，继续用原称。[320 命名决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md#source-names) · [薪资组词条](../architecture/target/17-terminology-glossary.md#term-m10-payrollgroup) · [Oracle Pay Group](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html)

下表列出值得更名的**下一批候选**。除薪资组外，涉及已有项目首选名的建议，在所属批两份规格评审通过后才变更。只涉及新配置对象的，优先采用已核的原名。中文取自本地 9.1 和 CubeBox 固定提交的 108/008 中文 PIA 记录，英文和办理结果核 Oracle HCM 9.2 Update Image 56。108 的 P 编号可回到组件页，008 的观察号可定位实际可见文字。本批没有取得的新版官方中文，留待对象实施时补查。[108 配置页索引](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/reference/payroll-108-peoplesoft-evidence.json) · [008 办理页观察](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/reference/peoplesoft-payroll-008-local-evidence.json) · [Oracle HCM 当前版本](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html)

| 批次和现有用语 | PeopleSoft 原件及原名 | 建议名称、对象与判别条件 |
| --- | --- | --- |
| 1–2 · 资格组、默认资格组 | P03 `GP_ELIG_GROUP` 为**适用资格组**（Eligibility Group），P04 为元素组。P02「受款人职务数据默认值」保存资格组引用。本地 `JOB_DATA` 可见「使用薪资组适用资格」「适用资格组」，受查任职使用组默认值 | 建议 M10 将规定可计元素的配置称为**适用资格组**。组上字段称**默认适用资格组**，任职记录是否沿用组默认值及**实际采用的适用资格组**。元素组组织可复用元素，M09 薪酬计划资格另判。两人同一薪资组且都通过常规分配取得同一津贴，无单次输入。乙自本月起按日改用排除该项的资格组，甲计、乙不计，前期仍依原采用。这一覆盖后果据新版手册，分支实施时补测。[Oracle 组默认及任职覆盖](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html) · [Oracle 资格组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-eligibility-groups.html) |
| 2 · 舍入规则、取整 | P07 `GP_ROUNDING`，**取整规则**（Rounding Rule），有小数精度和取整方法 | 建议具名、可复用的配置对象统一用**取整规则**。结果仍按规则规定的小数位、方法和计算环节表达，例如 1.235 按四舍五入保留两位得 1.24。「取整」不隐含变为整数。[Oracle 取整](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-rounding-rule-elements.html) |
| 2 · 生成条件 | P09 `GP_GCTL_CONDITION`、P05 收入的「生成控制」（Generation Control） | 建议具名规则对象叫**生成控制**，其中需要满足的判断仍叫「生成条件」。在同一津贴上查常规条件未满足、一次覆盖 300 元、日历排除三种结果。[Oracle 生成控制](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-generation-control-elements.html) |
| 2 建规则、4 跑整组 · 处理清单、运行清单 | P12 `GP_PROCESS` 的「处理列表名称」「处理列表成员」（Process List），P13 运行类型引用该配置 | 建议将有顺序的区段配置统一为**处理列表**。改规则顺序影响计算，调整应算人员影响名单，前次核算批次仍能查回原配置。**核算名单**、**工资核算批次**各用原名。[Oracle 处理列表](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/setting-process-lists.html) |
| 6 · 工资单、已发布工资单 | `GPCN_PSLP_SETUP`（008 `cn-payslip-template`）显示「薪资单设置」，`GP_SS_EE_PSLP`（`epay-view-payslip`）显示「查看所有薪资单」（Payslip）。该自助样本列表为空 | 建议将员工可读的每期明细文件命名为**薪资单**，并同步「已发布薪资单」、发布记录与本人视图。旧称保留检索。已发布但银行尚未到账仍可看单，原单被替代后按权限回读。批 6 以实际发布、撤回及本人读取验收。[现有工资单词条](../architecture/target/17-terminology-glossary.md#term-m10-payslip) · [Oracle 薪资单模板](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/creating-payslip-templates.html) |

**有相同字样、不同保存对象的用语。** 下列取舍随相应批次进入两份规格；原名可以做对照，只有同一概念才登记为该词条别名。

| 批次 | 对照名称及办理差异 | 项目安排 |
| --- | --- | --- |
| 1、4 · 期间、日历、日历组、运行类型 | P14–P16 `GP_CALENDAR_PERIOD / GP_CALENDAR / GP_CALENDAR_RUN` 的期间定起止，日历连薪资组与运行类型，日历组可含多本日历。P13 的 Run Type 引用处理列表 | **工资期间、工资日历、工资核算类型**已有首选名。项目采用协调多本日历的配置时用**日历组**。给兼岗换日历只重算受影响工资，日历组、工资归并组和已有工资核算批次各按原身份核对。[Oracle 日历组](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-calendar-groups.html) |
| 1、2 · 折算、期间分摊、分段 | P08 `GP_PRORATION` 的「分段计算规则」（Proration Rule）以分子元素和分母元素求比例。P18 `GP_SEG_EVENT` 的「分段类型」决定按期间还是元素切段 | **期间分摊**沿用既有词条。兼岗 2,200 × 8/22 得 800 元是覆盖比例。有效日变化导致分成两段是另一件事。上位「计薪换算与分摊规则」还管频率换算、取整，不整体改叫分段。[期间分摊词条](../architecture/target/17-terminology-glossary.md#term-m10-proration) |
| 2、5 · 计薪输入、一次性输入 | P01 页面有「允许用实际输入进行适用资格覆盖」，008 的 `GP_PI_MNL_ERNDED` 入口为「一次性（实际输入）」，仅见搜索页。9.2.056 的 One Time (Positive Input) 按动作处理单次输入 | **计薪输入**继续作上位名。其四个操作为 Add、Override、Do Not Process、Resolve to Zero。对这类由核算员办理的单次输入，将**实际输入**列作原中文用词待比较，补核中文编辑页再定首选名。M07 提供的已确认工时仍按来源命名。把单次输入选项、薪资责任主体是否允许越过任职资格、元素的生成控制分别验，300 元的例子见第 3.1 节。[Oracle 单次输入](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/entering-positive-input.html) |
| 1、8 · 薪资管理计划、薪等、薪级、薪酬代码 | `JOB_DATA` 的薪资计划页及 P20/P21 对应 Salary Administration Plan、Salary Grade、Salary Step。本机同一任职可以没有薪等、薪级但有金额。`JOB_DATA` 的「薪酬代码」与 `GP_RATE_CODE` 的「比率代码名称」可沿引用取到金额与频率 | **薪酬计划、职级、职级薪酬标准、工资项目**各有更广或不同的职责。企业启用离散级内档次时，优先比较「薪档」与来源**薪级**，再定该对象名称。市场比较的薪酬比率是百分比，本机薪酬页的同形字样可表示金额及频率。[Oracle 薪资计划](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-compensation-and-budgeting/salary-administration-plans.html) |
| 2、3 · 收入、扣减、累加器、累计 | `GP_EARNING / GP_DEDUCTION` 的元素类型及 `GP_RSLT_CAL_RUN` 的「收入和扣减」对应 Earnings / Deductions。P11 `GP_ACCUMULATOR` 定义哪些元素加减；结果页另列「累计」 | 与源元素类别等义的新配置可用**收入、扣减**。员工本期扣款、个税专项扣除各有自己的金额。首次提供可配成员的对象时评估采用**累加器**，已有「工资累计」继续指已算金额；另核与既有「累计指标定义」的粒度后再决定是否共用名称。[本机配置与结果原件](../verification/320-mainland-payroll-review.md#native) |
| 3、6 · 毛薪、净薪、到账 | P12 的「总薪资元素」「净薪资元素」指定规则取用的元素。本地工资结果 `GP_RSLT_CAL_RUN` 的「结果总值」「结果净值」与 008 本人页的「净薪资」分别是结果字段与自助展示 | 项目计算结果沿用**应计毛薪、净薪合计**。受查历史日历结果分别为 6,136.36 元和 5,062.41 元。批 6 另用具名合成工资验即使净薪已封存、已发单，银行尚未确认时，实际到账仍按付款回盘读取。[本机工资结果](../verification/320-mainland-payroll-review.md#native) |
| 4、5 · 冻结、完成、已偿还金额 | `GP_RUNCTL` 的 Freeze、Finalize 分别可见「冻结」「完成」，008 只证运行控制。扣减欠款页 Third Party Transfer 的 Amount Taken 在本机显示「已偿还金额」，指本次实扣的应转口径 | 保留正式动作**封存工资**，另查冻结、发布、实际付款的后果。转款仍写**按本期实扣额转**和**按应扣额转，付款方垫付差额**。本期应扣 600、可扣 400，次期仅回收 200，两种约定两期分别应转 400/200 和 600/0。[Oracle 欠款选项](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-deduction-elements.html) |
| 5 · 非周期、已付登记、更正、额外支付、预发 | `GP_OFFCYCLE_REQ` 的 008 `ops-offcycle` 显示「不定期请求」「要记录的手工支付」「要更正的日历」「追加支付」「预付」。该通用页面的样本属 CYM，只取用其界面原名。新版 Global Payroll 说明 Manual Payments、Corrections、Additional Payments、Advances 的处理差异 | 保留**非周期**为上位名。登记线下已付的 1,000 元，新增可付额为零。尚未支付的额外 1,000 元可按权发起一次。更正引用原已封存结果。**预发**提前办理同一常规日历的全部或部分期间。某段已按工资支付 1,000 元，正常发薪时只算尚未处理的期间，同一段新增毛薪、扣款和可付额均为零。企业借支及按原债回收另办。四种办理各保留原名供检索。[Oracle 预发日历及分段](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/processing-advances.html) · [Oracle 非周期办理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/types-off-cycle-transactions.html) |
| 3、7 · 税区、参缴地 | 大陆 `GPCN_TAX_REG` 的「纳税区域」与 `GPCN_PHFSI_REG` 的「保险缴纳区域」在本机样本都为 `BEIJING`，分别属于税务和险金登记 | **税区**与**参缴地**分别保留为项目用语，原中文归入各自对象对照。M11 按扣缴业务取纳税区域，M12 按参缴登记选地区。只更正参缴地时，核受影响的义务、险金采用和申报；税务登记的地区及历史原值保持可读。[大陆本机原页](../verification/320-mainland-payroll-review.md#native) |
| 1、3、6、7 · 支付主体、支付实体、纳税报告、总帐 | P01 `GP_PYENT` 的 Pay Entity 在一套工资配置下可有多个薪资组。`GPCN_TAX_DATA_RC`（008 `cn-tax-report`）是纳税报告运行控制，`GP_GL_MAP` 原页用「总帐」 | 批 1 建组页目前对同一选择器分别显示「支付主体」和「薪资责任主体」。按 144 的既有定义，建议该字段及缺项提示统一为**薪资责任主体**，用「支付实体」索引 PS 原页。**扣缴主体、参缴单位、实际付款主体**另按各自责任判定。集中代发即使由乙付款，甲负薪资责任时仍在甲下归组。报告、正式申报和实缴分别命名，项目写**总账**。工资出纳权限不能据此发起缴税。[144 计薪及主体用语](../specs/m02/144-business-unit-and-hr-management-area.md#logical-sets) · [各域责任](../architecture/target/04-china-localization.md) |
| 8–10 · 分配、授予、总报酬、委外 | eCompensation 的周期分配、Total Rewards Statement 与中国 Payroll Budget Control 分属不同对象。Payroll Interface 的文件输出和结果采用分开。本机本轮未核这些页面完整的官方中文字样 | 保留**薪酬授予、工资总额预算、已付现金、单位福利、总报酬**的现有含义。批 9 核授予与已付工资去重，批 10 在具名地区、供应商或行业格式启用时补采词形，分别验证送达和采用。公开英文先作检索线索。[Oracle 工资预算](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/understanding-payroll-budget-control.html) · [Oracle 委外交换](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-payroll-interface/understanding-data-exchanges.html) |

**首批更名怎样交付。** A 查对象目录、入口、帮助和返回提示，C 改 M10 组设置（含主体选择）、任职归组、日历、试算结果以及服务端用语，F 同步 X03 范围选择、授权摘要及错误提示。E 核人事任职的来源标签，D 按六分支矩阵联验，B 只在既有条件触发时做容量。首批技术规格须覆盖目录与 API 说明、Go 返回的文字、前端、生成客户端和按文字断言的回归。用同一具名组的原号、新旧修订及已有授予从这三个入口核对，仍为同一组，撤权后旧链接仍按现权读取。保存的业务编码、`groupId`、表名、授权键或历史回执均不因改中文显示名而另立身份，用户自取的组名称保持原值。已验证切片「工资组、成员日历与多来源试算」的全称目前也是八个目录条目的关联键。此键与其历史验证继续按原名查回。首批改可见名称时联验这八个对象的已交付归属。原型图题、既往验收和原始界面的原文按版本留存。其他已确认采用的名称按所在批次做同样的交接。[薪资组与任职合同](../specs/m10/221-award-delivery-adoption.md#pay-groups) · [逐组授权](../specs/x03/028-local-account-and-authorization.md#8-发放工资核算职责)

<a id="batches"></a>

## 3 十批业务交付及依赖

下表的前置指实际联验所需的**具体成果**。同一批内可分别交付和合入没有依赖的子项。设计取证、词条盘点、提供方合同和独立预期可在前置实现完成前并行。每批的源名称从 [320 本机组件记录](../verification/320-mainland-payroll-review.md#native)、[320 分项证据](../verification/320-mainland-payroll-gap-assessment.md#sources)及列出的 PeopleBooks 定位。

| 批次、主责领域及差距 | 先查哪些 PeopleSoft 设计 | 实施路径及前置 | 可独立复算的交付出口 |
| --- | --- | --- | --- |
| **1 薪资组、日历、基本工资试算** · M09/M10，G02、G04 | 第 2 节四行，从任职「薪资组」到日历、费率代码、收入计算、结果页。查资格组与元素组、按人分配、日历排除及生成条件（CORE-028/035） | 从 221/225 已验链盘点词义与行为差异，只实施已确认缺项。#126 承接制度显式使用服务范围的增量，其他归组继续按 221 | 主岗 8,000、兼岗 2,200 × 8/22 ＝ 800，总毛薪 8,800。兼岗误入自然日组得 733.33，更正后仅差 66.67。核算员按原号可复读两版。同组两人都获同一津贴分配，仅乙从本月起改用排除该项的适用资格组，甲可计、乙不可计，前期仍按原采用。另核个人未获分配的情形。批 2 接资格具备而数量待补的样本，详见下文。 |
| **2 工资规则、一次输入与假勤** · M07/M08/M09/M10/M13，G04–G06 | `GP_ROUNDING`、`GP_PRORATION`、`GP_GCTL_CONDITION`、`GP_PI_MNL_ERNDED`、`GP_ABS_EVENT`。核对顺序、舍入点、一次性输入与持续项、实休与额度。008 的手工输入仅见搜索 | 用批 1 工资行接确认数量及原版。先固定金额、比例、分档、上下限、折算和舍入，遇具名制度不能表达再扩展规则。明确多来源优先级、停止/撤行和缺值 | 25.50 × 22 得 561。两笔同人同日同项不同来源均采用，重送同一笔新增零。接批 1 的逐人资格，缺数量待补，显式零可算零。一次输入、日历排除和生成条件分别验证。规则循环拒绝，原版仍可重演。 |
| **3 一地常规净薪与累计** · M10/M11/M12，G09、G11、G12 | `GP_ACCUMULATOR` 成员/期间，`GPCN_TAX_REG` 税区，`GPCN_PHFSI_REG` 险种、地区、起日及账户。分别核所用基数、限额、个人与单位份额 | 批 1 任职、批 2 所需收入齐备后贯通。按[第 4.3 节](#batch3-plan)先用上海合成样本。M12 出个人与单位义务，M11 按扣缴主体、税年和所得类别评估，M10 保存采用。区分试算、封存承诺、依法确认所得及机构实缴 | 同一居民连续两月再同月补发，逐行核毛薪到净薪。双岗同一参缴义务只扣一次。换扣缴主体单独验累计。年中期初重送无重复。先封存 2025-07、08，再处理 09-18 公布且 07-01 起生效的上海基数上下限，两名样本一人触界、一人处于共同区间，分别核补差和零差，原账可读。[上海通知](https://rsj.sh.gov.cn/tgsgg_17341/20250918/t0035_1435637.html) · [累计预扣](https://fgk.chinatax.gov.cn/zcfgk/c100012/c5194838/content.html) |
| **4 整组识别、重算及封存** · M10/X03，G07、G18、G20 | `GP_RUNCTL` 的 Identify、Calculate、Recalculate All、Finalize 及 `GP_CALRUN_STAT`。本机现有运行控制证据待补整批执行 | 选人、异常行与批次恢复可用批 1 工资开展。正式封存联验接批 3 税费承诺。名单修订、冻结后的变化、全组读权和可重算人员分别判定 | 100 人中 1 人缺来源，展示 99 份结果和 1 人待补。只补该人仅重算 1 人，改多人共用规则时重新列出全部受影响人。最终核齐应算名单，双会话只生一份正式结果，撤权后合计不泄漏。[Oracle 核算步骤](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/processing-concepts.html) |
| **5 追溯、离职、非周期与欠款** · M04/M08/M10/M11/M12，G08、G10、G11 | `GP_TRGR_SETUP`、`GP_RTO_PRC_DEFN`、`GP_OFFCYCLE_REQ`、`GP_DEDUCTION` 的欠款页与收款人页。区分线下已付登记、更正、额外支付、预发。对照部分扣与整扣、两种第三方转款 | 用批 3 原期累计及批 4 正式结果定位受影响期间。离职接结束日及假期余额，按给付条件分项核定。年度奖金核两种计税方法及原年次数。税后承诺触发净转毛，只有收敛的候选可采用。M10 按受款约定记录原扣款、结欠、应转及回收，交批 6 办资金、批 7 核垫付 | 已确认 10,000 → 10,500 → 10,300，第二次对外差额 −200。普通扣款应扣 600、可扣 400，在允许部分扣时，按实扣转的两期应转 400/200，付款方垫付时为 600/0。线下已付 1,000 元凭原支付凭据登记一次，重复提交仍为同一件。按实际日期办理适用的所得及成本采用，批 6 新增可付额和银行指令均为零。另验尚未支付的同额追加、只准整扣、预发后常规日历只办剩余段、离职零项和跨年更正。[Oracle 非周期四类](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/types-off-cycle-transactions.html) · [扣款原型](../specs/m09/prototype/320-mainland-payroll.html#deduction) |
| **6 工资单、自助与逐笔付款** · M01/M10/M14/M20，G13、G14 | `GPCN_PSLP_SETUP` 模板、`GP_SS_EE_PSLP` 本人查看、`GP_NET_DIST` 净薪分配、`GP_PMT_PREPARE`、`GP_BNK_RCN_EXCP`。中国 EFT 依具名格式查 | 批 4 封存件供发布和付款分别采用。M01 管账户身份，M14 管支付用途、拆分及回盘，M20 按本人当前权限展示 M10 的发布件。替代工资单及后继付款接批 5 差额。M14 接经授权的普通扣款应转，按具名受款人和原义务发指令、追踪逐笔回盘 | 已封存未发布时员工不可读，已发布未到账时可读工资单。两行一行退回只重发该行，未知先查原号，重收回盘新增到账零。撤权后旧链接无法取得金额。对批 5 的 1,000 元，凭据证明线下已付时新增指令零，尚未支付的同额追加经授权可付一次。垫付例按原指令实付 600，次期收回 200 时第三方新增实付为零。 |
| **7 申报、机构缴付、成本与总账** · M11/M12/M14/M15/X05，G12、G15、G17 | `GPCN_TAX_DATA_RC` 税报、`GPCN_CR_RPT_DTA_RC` 封存后抽取、`GPCN_PHFSI_DATA_RC` 社保/公积金报表，以及 `GP_GL_MAP / GP_GL_VIEW`。本地税报只见运行控制，险金报表实机待查。`GPCN_PHFSI_SET` 是个人参缴选择页，归批 3 | 与批 6 并行，用批 3 义务和批 4 工资结果编制各自应付、申报行及分摊凭证。补退依批 5 原期差额，相应资金状态按 M14 公共协议与所属域结算账核对。X05 保全交换文件和回执身份，各域写本域受理、应付或过账结果 | 两行申报一行拒绝，仅该行修报，受理与实缴各有金额。部门改分摊可在开放期分别 +200、−200，净薪新增应付零。M15 按批 6 原资金流及次期扣回复核垫付 200 到结清，新增工资成本为零。原期关闭后原凭证、差额及外部回执均可复查。[Oracle 险金报表](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/generating-public-housing-fund-social-insurance-reports.html) |
| **8 薪标、市场参照和周期授予** · M03/M09/M10/M17，G01、G02、G03 | `SALARY_PLAN_TABLE / SALARY_GRADE_TBL` 的 Plan、Grade、可选 Step，Administer Cycle 的造册、开放、写回，Allocate Compensation 的建议与部门资金。市场调查另查地区、报价矩阵及职务匹配。108 的美国计划只供查通用结构 | 与批 2–4 的专项并行预研。用批 1 核定及 222 已有名单、拨付、授予完成合同联验。接真实 M17 绩效来源、部门以下预算。离散晋档、佣金、十三薪、资金同比压缩按制度分别启用 | 同口径月薪 9,000 对内部中点 10,000 为 90%。只更换同职务的外部调查地区或报价日期，应能读回两次报价及差额，内部比率仍为 90%。缺内部中点留明原因。绩效改版可定位原名单及后继授予，已发奖金多付只追原差额，常规与单发只正式消费一次。[222 现有合同](../specs/m09/222-compensation-cycle-allocation.md) · [Oracle 周期办理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-ecompensation-manager-desktop/understanding-cycle-administration.html) |
| **9 工资总额预算、总报酬及分析** · M03/M09/M10/M12/M13/M14/M15/M20/X06，G01、G16、G18、G20 | Payroll Budget Control 的预算科目、累计成员、组织节点、预算期与工资期，Total Rewards Statement 的现金和非现金项目。核工资差异、异常阈值和可下钻原件 | 预算定义可先与批 8 比对。执行数联批 7 已确认成本，员工年度展示联批 6 授权和批 8 授予。先在对象合同明确企业工资总额的编制主责、科目与期间，再建账。M03 编制预测、M09 授予池、M15 实际和 X06 只读报告各守原事实 | 总预算 100 万，成本 92 万已含奖金 8 万，执行数 92 万。本例按年内已付现金展示。M14 原资金行定支付年度，M10 已付工资 12 万中含原奖金 1 万，M09 同一授予不再加，另笔已授予未支付的奖金不计当年现金。M20 加上单位福利 1.2 万后展示 13.2 万，能从奖金回到原授予和支付日。撤权同时裁剪明细和可反推的汇总。[Oracle 中国工资预算](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/understanding-payroll-budget-control.html) |
| **10 第二地区、特殊人群与条件接口** · 各原责任域，G08、G10–G12、G14、G17–G20 | 优先选与首地基数、取整或政策起日确有差别的第二地区。重查中国税与参缴页。具体渠道对照 `GPCN_EFT_RNCTL`、CNAO 的 `GPCN_CNAO_RPT`、委外 `PI_RUNCTL_PNL` 的全量/变更导出与结果导入 | 常规地区扩展依批 3，跨年与非居民分类/更正依批 5，具名交换依批 6/7。CNAO 按适用单位和格式，委外按国内供应商与客户制度。工作中心、助手或移动自助有独立适用任务时再接。旧实例税表仅用于历史期间 | 相同薪资切换适用期间或人员类别能解释差额。委外重送同一行不重复计薪，独立区分送达、供应商完成及结果采用。第二地区的本地预期、无适用条件的去向和已覆盖的渠道分别登记。[Oracle 委外交换](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-payroll-interface/understanding-data-exchanges.html) |

**按缺口找主批。** G01、G03 查批 8，G02 查批 1，G04–G06 查批 2，G07、G18、G20 查批 4，G08、G10 查批 5，G09、G11、G12 查批 3，G13、G14 查批 6，G15、G17 查批 7，G16 查批 9，G19 查批 10。同一项的后继去向见表内交叉编号。例如批 2 固定规则版本和依赖，批 4 交规则差异、脱敏计算追踪、原版本归档恢复及工资异常清单，批 9 才把可披露的合计供集团分析。批 10 以后按同一方法逐地、逐期间登记已支持的人群、规则和渠道，第二地区样本只代表其实际覆盖。

### 3.1 三项容易混淆的办理结果

- **批 1、2 的元素资格与金额。** C 先从本机 P03/P04 记录追到元素组、资格组、工资日历的 Excluded Elements、个人分配的 Apply 和生成条件。按人分配的合成津贴，甲乙同属一薪资组，实际资格组均规定该津贴须逐人输入。本例无单次输入，只有甲有勾选 Apply 的个人分配。批 1 验甲具资格、乙无资格。批 2 区分 M07 已确认的常规数量与核算员获权录入的单次覆盖（Positive Input 的 Override）。对甲的同一津贴分别核三次。在日历允许、其他资格满足时，只给常规数量而该项生成条件不满足，本次无该项。在相同条件下给有效单次覆盖 300 元，按源设计越过该实例的生成控制，本次计 300 元。在工资日历明确排除该项后，即使仍有这笔覆盖，本次也不计该项。另用同一笔 300 元单次覆盖单独验**资格覆盖**。设津贴在有效处理列表内、日历允许、其余条件满足且无停算输入，任职实际资格组排除该项。只改薪资责任主体处理明细里的「允许用实际输入进行适用资格覆盖」，关闭时无该项，开启时计 300 元。即使开启，日历明确排除后仍无该项。本地 P01 样本该项未勾选，开启后的结果是按新版规则制定的实施预期。[Oracle 主体的资格覆盖选项](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-entities.html)

  常规资格及生成条件均满足时，撤回必要数量为待补，显式零可算零。另给同一人员、日历和元素两个单次输入实例，均无结束日。第一笔选 Resolve to Zero，第二笔有效覆盖 300 元，结果写第一笔为零、第二笔为 300 元。只将第一笔改成 Do Not Process，该元素两笔均停止，结果不写行。动作的本机编辑页中文待查。[Oracle 单次输入动作后果](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/action-types-processing-rules.html)项目如改变覆盖或停止顺序，先在合同写出理由与不同预期。[Oracle 元素资格与日历排除](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/element-eligibility.html) · [Oracle 一次输入与生成控制](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/using-generation-control-multiple-resolutions.html)
- **批 5–7 的普通第三方扣款。** 对照欠款页 `GP_ERN_DED_ARR` 的 Third Party Transfer 两项 `Amount Taken / Amount Calculated`，再查 `GP_RCP_DED` 的受款人。批 5 的 M10 按原债、受款约定和所属期区分实扣、欠额、应转与次期扣回。批 6 的 M14 按普通第三方付款用途关联该义务、受款人、指令和资金原号，员工净薪、税险机构缴付分别核对。当期应扣 600、实扣 400，次期仅扣回 200，没有新增应扣。按实扣转时两期各有 400、200 的资金行。按应扣转且首期付款成功时，第三方首期收到 600，次期无需新增指令。首期回盘重复或未知时先据原号核对。批 7 的 M15 依同一垫付核对首期 200 与次期清偿 200，保留现金和工资扣回的不同来源。只有工资扣回时，第三方新增资金流水为零。[Oracle 欠款与受款人](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-deduction-elements.html)
- **批 8 的市场报价与内部薪带。** F 在 M09 核 `GEOGRAPHY_TBL` 的地区与有效日、`WCS_LK_TBL_DEFN` 的调查矩阵和 `JOBCD_MP_SAL_SURV` 的职务匹配。保存调查来源、样本职务、地区、参考日、币种和频率。合成同职务月度基本工资市场中位值在两个地区分别为 10,000、12,000 元，个人 9,000 元对市场的差额分别为 −1,000、−3,000 元。只换地区，内部中点、核定工资、授予及本期计薪都不变。调查缺失时可显示来源待补。[Oracle 市场调查矩阵](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/setting-geographical-areas-market-pay-matrices.html) · [职务匹配页](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/classifying-jobs.html)

跨域条款依各自的目标合同细化。[个人所得税](../architecture/target/modules/m11.md) · [社保与公积金](../architecture/target/modules/m12.md) · [支付与对账](../architecture/target/modules/m14.md) · [工资成本](../architecture/target/modules/m15.md) · [编制预算](../architecture/target/modules/m03.md) · [绩效来源](../architecture/target/modules/m17.md) · [员工工资单视图](../architecture/target/modules/m20.md)

<a id="branch-work"></a>

## 4 六分支并行与交接次序

下列各分支、时间估算和换手安排保留原义，执行按第 1 节。原来的提供方和接收方改按业务域核对，D 逐项核实唯一写入者、来源修订、实际采用与联合结果。各列均不得作为复工依据。

D 在原工单按[派工与接验模板](../templates/payroll-delivery.md)登记交件、换手、首办及独评结果。已有证据直接引用，按本批范围补差。

**调整边界。** 第 1、2 批保留原分工与结案证据。第 3 批落实 [#169 已采纳的分工](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747)。第 4–10 批是本次新增安排，由 D 逐批派单确认。仅限 321 指定交件。旧方停写、D 记录新方实接和基线后切换写入权，关闭时带版本交回。D 可在原单预先确认范围内返修连续办理。超出授权或改变写入方时，由 D 另行确认或重新交接。详见 [005 连续交付](../governance/005-branches-and-documents.md#parallel-delivery)。任务外仍按 [005 长期分工](../governance/005-branches-and-documents.md#21-固定分支主线分工)。不转交在办原单、其他业务、固定树或持久环境。不凭本计划启动实施、领迁移号或变更验收入口。涉及同一文件的其他任务，D 先排清交接版本和唯一写入者，交接前仍由原单负责。

D 仍是唯一派工、统筹及集成入口。B 仍独用 Vivobook 做受派的容量专项。第 3 批起将主要业务实现放在 ThinkPad P53。E 交来源、参缴和指定的资金结果，F 交工资与个税核心，牵头第 3–8、10 批工资联验。X1 Carbon 的 A 交实际经办页面、共用体验及列明的业务结果，牵头第 9 批预算与展示联验。C 交本路线的 X03 公共授权、跨域权限联验及指定的成本结果，继续保管 4380。各域负责自身事实、判定所需输入和调用，每格由该列分支唯一牵头。表头主机指调整后的安排。A 第 1 批使用 Vivobook，第 2 批已迁 X1，见[迁机记录 #155](https://github.com/jacksonlee411/CHNHCM-P/issues/155)。圈号是第 4.2 节的初估权重。

| 批次 | A · X1 | B · 容量候选 | C · X1 | D · 统筹集成 | E · P53 | F · P53 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | 从目录、任职和结果核薪资组同义词及返回 | 归组查询 | 核定、归组及逐人项目资格到日历试算，回归 #126 | 定基线，先接原任职及授权，再集成消费 | 提供兼岗、起止与更正版本 | 分组读、试算和撤权矩阵 |
| 2 | 对齐输入、撤行、差异定位与规则名称 | 大批输入及去重 | M10 规则、优先级及输入采用 | 锁定同日多来源的身份与次序 | M07/M08 实际量、M13 福利参与/扣费事实 | 分离输入维护和工资金额读权 |
| 3 | 目录用语与路由①、税区与参缴工作台③、工资投影及返回②、迟到响应和双档操作② | 多期累计、参缴批量 | X03 授撤和管理页③、现权判定与字段③、撤权联验②、4380 原号回查① | 统一两个相邻月份、支付日、人员及对账键 | 人事任职版②、参缴政策与账户③、M12 义务及扣收③、调基与凭据对账② | M11 评估与确认③、M10 净薪与累计③、组合接线与生成②、联合封存与回滚③ |
| 4 | 名单与过滤②、错行定位及返回②、操作和恢复交互③、差异回看② | 名单识别、增量/全量重算 | X03 组权和代理到期③、汇总裁剪②、并发撤权②、原址回查① | 排规则变更、并发撤权的联合窗口 | 入职与调动版③、离职及更正影响③、人员变化清单②、百人样本对照② | M10 名单冻结③、重算和追踪③、封存恢复③、工资联验① |
| 5 | 更正与预发入口③、离职明细②、追溯差额回看②、返回及重送② | 跨期影响名单、并发重跑 | X03 原件与后继③、办理和执行分权②、负例联验②、原址回查① | 协调原期/支付期、已付/未付合成原号 | 结束任职②、未休余额②、M12 原债重核③、跨期来源更正③ | M10 追溯和非周期③、扣款原债和应转③、M11 所得分类与更正③、工资联验① |
| 6 | M20 本人工资单③、发布与撤权返回②、分笔状态视图②、旧链接及恢复② | 集中查看工资单、回盘匹配 | X03 本人授权③、出纳和发布分离②、撤权联验②、原址回查① | 协调具名文件、原请求及独立发布 | M01 账户版②、M14 用途和指令③、回盘与退回③、第三方逐笔核账② | M10 发布与替换③、差额与支付采用交接③、第三方应转衔接②、工资联验② |
| 7 | 报送和纠错②、受理与实缴②、成本下钻②、回执返回② | 批量报送、更正和凭证查询 | X03 分权③、M15 分摊与过账③、垫付核对②、原址回查① | 先确定交换键及格式提供者，再联验行级回执 | M12 申报和补退③、机构应付③、M14 资金端口②、回执核账② | M11 税报与应付③、X05 交换设施③、工资与成本交接②、行级联验② |
| 8 | M03 职级目录②、薪带薪档入口②、经理分配③、参照与返回② | 周期名单和预算并发 | X03 经理范围③、预算与授予分权②、撤权联验②、原址回查① | 先接绩效、再接授予，协调与常规工资并行 | M17 已确认绩效③、M04 任期与所采职级②、历史版影响③、周期来源核对② | M09 薪标和市场参照③、周期授予③、M10 唯一采用③、工资联验① |
| 9 | M03 编制预算③、X06 执行分析③、M20 本人年度视图②、预算与展示联验② | 预算实际比较、授权汇总 | X03 汇总和下钻③、防反推②、M15 成本原件③、原址回查① | 裁定总额预算新增对象归属、归属期及唯一写入者 | M12 单位缴费②、M13 福利②、M04 历史归属②、M14 实付行与日期③ | M09 授予原件③、M10 工资原件③、奖金与工资去重依据②、跨期核账② |
| 10 | 地区差异入口②、CNAO 格式与用语②、委外受限投影②、跨地对照② | 按已启用的渠道选容量基线 | X03 最小授权与隔离②、供应商撤权②、CNAO 映射与生成③、原址回查① | 按触发条件开单，协调格式/版本及各地证据 | 第二地 M12③、M01/M04 人事事实②、M14 银行适配③、银行回执核对② | M11 地区税务③、委外全量与变更导出②、M10 委外导入及采用③、特殊人群核算② |

**第二批首次业务初始化与授权。** [总单 #157](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7717952861) 补充第 2 批分工。F [#183](https://github.com/jacksonlee411/CHNHCM-P/issues/183) 唯一提供 X03 人员用途与留存政策、最小授撤、范围和字段。A [#184](https://github.com/jacksonlee411/CHNHCM-P/issues/184) 牵头国家目录、法人用途、组织、职务与任职规则。E [#185](https://github.com/jacksonlee411/CHNHCM-P/issues/185) 采用 X03 政策，牵头人员登记和直接首聘。C [#158](https://github.com/jacksonlee411/CHNHCM-P/issues/158) 负责定薪至工资试算的正式入口联验及固定入口保管。D 按 [005](../governance/005-branches-and-documents.md#standing-delegation) 统筹，B 的已验结果保留。独立部分并行，F 的公共合同先合，E 依赖 A 的部分在 A 后合，最后由 C 接验。按 [322 首办结果](../specs/m10/322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance) 和 [323 接验步骤](../specs/m10/323-payroll-input-batch2-integration-contract.md#first-payroll-integration) 核收。

**两份规格。** 第 3 批起按表内实际交件写。A 写经办后果与共享交互，C 写可办可见边界与 X03 判定，E 写来源与公开端口，F 写计薪及税账采用。其他列明业务由对应分支补足各自规则和实现。D 每批写联合场景的业务出口和提供方/消费方联验技术规格，用原规则 ID 对齐各域，在原工单关联两份文档。B 在 005 允许并实际承接容量专项时，业务规则写该负载下仍须成立的金额、人数或防重结果及其原规则，技术规格写负载、分母、并发及测量办法。D 按可独占的 Vivobook 时段给 B 安排专项。B 接单后建立两份规格并完成方案评审，再做容量实测。布局、容量和集成等专项可引用本批已核的 PeopleSoft 业务操作，项目专有的技术机制说明实现依据及适用边界。各分支对自己承接的条款负责，避免重复定义同一笔工资。

<a id="payroll-efficiency"></a>

### 4.1 把容易拖到最后的事提前

第 1 批合用菜单通过后至结单占 42.6%。第 2 批从开单到结单 91 小时 18 分 06 秒，[#179](https://github.com/jacksonlee411/CHNHCM-P/pull/179) 后的联验与首薪收尾占 21 小时 45 分 07 秒，含等待。原 C 的首段 22 个评审观察窗中 18 个有重大问题。按主要问题归类，多域合验、金额与作用期、权限与历史合计约占这段窗口时长的 73.5%。据此先处理以下四处。数据口径和验算见[本次方案评审](../verification/321-payroll-delivery-plan-review.md)，日历时长不折算人时。

| 暴露的问题 | 第 3 批起首次送联合验收前做到什么 | 到哪里止步 |
| --- | --- | --- |
| 首次进系统才发现不能授权、找不到人或缺映射 | 在隔离新库用正式入口从最小授予、组织和任职走到首个真实业务结果。C 验授权，A 验菜单，E 验来源，工资链由 F 对数。把接口预置、人工办理和未覆盖步骤分列 | 复用批 2 [首办路径](../specs/m10/323-payroll-input-batch2-integration-contract.md#first-payroll-integration)，旧库升级及原号回看独立保留。遇缺件先定哪一域补，不把全链改成管理员代办 |
| 权限问题散落在多处 | C 沿用 032、519、520 及批 2 首授权。用同一张表核动作、对象、作用段、允许字段、首次授予、撤回及拒绝。各域 Go 从原件、实际作用段和新稿构造事实，列表、预览、写入、旧号和重送按各自动作核权，写时同事务重判 | [#189](https://github.com/jacksonlee411/CHNHCM-P/pull/189) 的无关锁由 X03 复验。[#192](https://github.com/jacksonlee411/CHNHCM-P/pull/192) 的未传、显式空值与真实改写由业务域区分。夹具失效另修。不得放宽授权或再建一套权限模型 |
| 跨期、重复采用和异步操作反复回归 | 先固定一份原件，每次只变作用段、来源版、撤权时点或请求内容之一。核缺值、明确零、撤回、更正前后、断联查回与并发。A 以 [#175](https://github.com/jacksonlee411/CHNHCM-P/pull/175) 和 #192 的迟到回包、主动移焦、键盘返回作对照 | 不同金额、权利、状态、历史、并发后果或独立入口风险各留反例。仅数据排列不同且已证明后果相同的组合下移到领域测试，注明代表例。合同要求的实库、接口及浏览器两档照验 |
| 上游合入后重新送验 | D 先画提供方与使用方顺序。各支在最新主线试合，按 137 预检并留首败，等直接前置落定再送依赖的增量。独立项并行。D 核最终 head、base、合并树、pr-title、quality、integration、browser 与所选分片，再核主线 | 版本变化重新核对。仅依 [137](../governance/137-actions-and-validation.md) 复用合资格结果。每源通常一个开放 PR 含草稿，各支直交 main。旧绿灯、局部样例均不替代最终整版确认 |

已有合同和高后果反例优先。只有新场景改变可办理结果、法定或合同义务、资金、权限、历史或恢复行为，才在本批增加相应验证。只为未启用地区、未来渠道、旧演示样本或通用公式语言的设想，D 在原单记适用事件、归属批次和责任方。相同语义在多个真实入口重复时，先共用算例与本域最小函数，再看是否确需公共接口。人员、计薪、税费的有效期及版本各归本域。

<a id="payroll-allocation"></a>

### 4.2 以交件和占机时间校正分工

**怎样估。** 从第 3 批试用。每个具名交件按包含规格、实现与验证的主要难点估一次。① 沿用已有路径核查或小改，② 单一职责的改造和回归，③ 涉及多状态、多来源或事务一致性的实现及验证。按列相加，同一件拆成数步仍只计一次。只比较 A、C、E、F，D 和 B 的职责固定，另记实占。分值供排程，无工时换算关系，也不假设 P53 更快。第 10 批为所列条件全部触发的情形，没启用的项删去重算。

| 批次 | A | C | E | F | P53 实施分值 / 四支合计 | 最易排队处 |
| --- | --- | --- | --- | --- | --- | --- |
| 3 | 8 | 9 | 10 | 11 | 21 / 38 | F 的公共接线与三域联验 |
| 4、5、6、8 各批 | 9 | 8 | 10 | 10 | 20 / 37 | 重算、跨期、回盘、授予分别与原事实同版 |
| 7 | 8 | 9 | 10 | 10 | 20 / 37 | 账务和回执须有同一原号 |
| 9 | 10 | 9 | 9 | 10 | 19 / 38 | A 合用视图依赖支付、成本与授予 |
| 10 | 8 | 8 | 10 | 10 | 20 / 36 | 第二地与具名渠道按需拆开 |

第 10 批按实际触发重算。第二地取 A 地区入口及对照、E 参缴及人事、F 税务。特殊人群取 F 分类和受影响的人事事实。银行取 E 两项。CNAO 取 A 格式与 C 按源域公开口映射、生成和校验文件。委外取 A 投影、C 供应商撤权、F 全量与变更导出和结果导入采用。F 负责沿用批 7 的 X05 交换和差异联验，随相应交件核算。公共授权、原址和人事等共用工作只计实际增量一次。同一格式新增独立交换改造或新增自助任务时，D 先单列提供方、条件和估分，不能借用原分。

全触发时，A、C、E、F 分别为 70、67、79、81，P53 合计 160 / 297，约 53.9%。这是假设各交件均需动工的初排。只计第 3–9 批，P53 为 140 / 261，约 53.6%。

**重排触发。** 领单、提供方初交、首笔联合结果、结案各核一次。以可并行交件的实际剩余难度和可用时段重估。整批初排力争四支各在均值的 80%–120% 内，P53 在第 3–10 批合计过半，每批力争至少一半，并承担主要业务写入。偏离、同机争用、前置到点未交或某支连续等待时，D 在原单写明原因和新时段。先错峰，再移交未开工且可独验的材料准备、专属用例或回看，记录新旧责任与接收版本。原域、联合用例及公共文件不拆成多人同时改。第三批若新增一项两分的支付原行人工对照，起初拟由 F 准备，原分配变为 8/9/10/13，可由 A 承接两分的独立页面原行对照及证据整理，F 保留接口、联合用例和最终校验，重估 10/9/10/11。仅在确可独立时这样转。不可分的接口等待、条件未触发或主机不可用，保留偏差并重排，禁止凑数。

**怎样排机器。** D 按实际可用时间在原单写明交件、接测者、基线、预期、预计北京时间、实接和实还。X1 的 PeopleSoft、C 实库、A 双档浏览器、C 原址依次错峰，P53 的 E 实库、F 实库、F 联合构建及实跑错峰。两机可并行，同机轻量编码、审查及远程 CI 可并行。各树独立 profile、库和卷，先验基线、实占与恢复点，冲突停排后窗，原机保管者恢复。D 统一合成别名，各机按本实例原号核对，只交换获准的脱敏结果，不拼接两机的事务证据。B 按 [#98](https://github.com/jacksonlee411/CHNHCM-P/issues/98) 和 [005](../governance/005-branches-and-documents.md#21-固定分支主线分工) 单独排窗，实接前查独占，容量候选不阻塞功能验收。

**如何判效。** 在原单复用现有时刻，另标首笔同版净薪、首次授权失败和同因复发。D 分开算开单至首个可复算结果、最后业务前置合入至关闭、同因首败至跨域复验通过、正式送验次数及因换基线重跑次数。各支另记实作、等待、准备、实跑与清场区间，分支或同主机并行区间按所求口径取并集，缺失记未知。第 3 批先建可比基线。目标为首轮送联合验收前首办阻塞清零、无已知同因漏查、无可避免的换版复跑。第 4 批起按同类交件比较，时间下降但仍有错薪、越权、历史或并发缺口视为不通过。保留必要重跑并说明原因，不将第 2 批尾段全算作可节省时间。
<a id="batch3-plan"></a>

### 4.3 第三批实施方案同步调整

**采用关系。** 本节与第 3 节第 3 行共同构成调整后的实施计划。按 [#169 的 521、522、523 全文](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455)及 [D 核收补充](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747) 执行。521 §1 的 C、F 互换限第 3 批，批 2 优先事项已结，后续分工另据第 4 节。521 §2、§4 的交件顺序细化如下，§3 保留。522 §2–5 与 523 §1–7 的规则、原件、异常和验收不删减。F 原稿以 `543d7c82` 为基础，评审版 `945ea04f`，登记版 `21cf1376` 在 [P53 单独保管](https://github.com/jacksonlee411/CHNHCM-P/issues/195#issuecomment-7735162806)。联合定版前 D 与 F 对读原文件、登记、[分支同步结果](https://github.com/jacksonlee411/CHNHCM-P/issues/195)及届时 main 的全部差异。不得把工单全文当作已合入的文件。

**第三批结案前的分项核验。** 2026-12-23 已分项实测单发授予已付后更正、部分归还、同额换岗、撤回、月中变组及旧件升级。原经办从 159 升级至 160 后按原权查回，撤权后拒绝，获权经办完成 2,000 元实退。[复验](../verification/327-unified-delivery.md#1115-旧经办续办兼岗和工作台首测)使用独立合成原件和隔离环境。双岗两月和追加在[联合实库](../verification/327-unified-delivery.md#125-联合流程及全期付款原件)合计实付 37,921 元，[错事件号拒绝和菜单追加首败](../verification/327-unified-delivery.md#126-联合实库复测与追加菜单首败)另记，菜单两档和原址复验单列。七范围的最新证据、尚缺的同版核验与原址交接见 [327 验证](../verification/327-unified-delivery.md#8-工资第三批核证)。[双岗菜单与真实调入复验](../verification/327-unified-delivery.md#1415-双岗两月菜单及授权等待复验)已核三次实付，实际调入预扣 347.70 元与受控同税 403.50 元条件分列。[年奖正常菜单](../verification/327-unified-delivery.md#1418-工作表迟答及整月追溯复核)已核实降额、实际归还、换岗、撤回及原号，整月退出与工作表撤权分别完成独评。归组同号取答、断连及权限截止的[实库复验](../verification/327-unified-delivery.md#151-归组原号和授权复验)已完成首轮整改，保留既有迟交失败。第三批仍在办理，第四批未开始。

**第三批工资来源复核。** 常规工资定额、实际追加及错误来源拒绝已通过三轮。离职补偿和劳务仍以现有入口范围为限。两组调薪与同号封存结果见[分项记录](../verification/327-unified-delivery.md#164-工资来源同号并发和调薪对照)，已补核独立付款和所得经办人、原件及跨权拒绝，见[调薪复验](../verification/327-unified-delivery.md#167-更号原件和调薪复验)。

**第三批整版确认前的复核。** 年奖已付后更正的领域实施经第十三、十四轮连续无重大，原 159 已付已改与仅取消未封存两类样本均升级至 161 续办。新旧件分别按原权和现权查回。参缴登记和核定撤权复验完成三轮。详见[第 15 节](../verification/327-unified-delivery.md#15-第三批整版确认前的分项对照)。兼岗选择与重核、试用至转正的养老计提、仅调社保及两单位专项附加扣除分别完成独评。见[第 16 节](../verification/327-unified-delivery.md#16-十六项业务对照及实施补验)。登记更号及全批菜单仍按 327 补验，尚未结案。

**2026-12-24 补验。** [七月兼岗退出及主岗重办](../verification/327-unified-delivery.md#1614-七月重办核销与更号读取首改)实库已核三次取消、追溯退出、重新核税核费、原号、独立发单与撤读。[调入及授权](../verification/327-unified-delivery.md#1616-调入全员经办与非首版登记)已核新单位内指定人员、社保户全员与其他账户的区别。真实调入预扣 347.70 元，旧同税 403.50 元限于受控条件。更号续办与各档读取见[期初专项记录](../verification/327-unified-delivery.md#1624-期初专项结论空库三笔过账和权限首轮)。按用户新决定先做[第三批功能收尾](../verification/327-unified-delivery.md#17-第三批功能收尾)，性能问题在下一步专项处理。[两档工资菜单](../verification/327-unified-delivery.md#174-同版联合办理和交付预检)已核三笔合计 37,921 元。一次整版独立确认、主线及 4380 原址复验按 [327 第 7.42 节](327-unified-delivery.md#742-第三批整版交付核对)分列，由 D 统一交接。没有恢复其他分支派工。

**第三批功能交接状态。** 2026-12-24 由 D 完成[第三批功能结案](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-8022261115)，详见 [#197](https://github.com/jacksonlee411/CHNHCM-P/issues/197) 和[七范围及原址复验](../verification/327-unified-delivery.md#18-第三批功能交付与原址复验)。用户特批的[一次整版独立确认](../verification/327-unified-delivery.md#175-整版结论和提交后检查)已完成。保留[首轮全量检查失败](../verification/327-unified-delivery.md#176-第三批全量分片首次结果)。其后只按用户决定局部修复离岗和移除工资项目并发时的提示并补验，不加评。[参缴登记人为缺明细](327-unified-delivery.md#745-参缴登记缺明细按边缘场景登记)暂缓。PR #221 最终 79 项检查通过，主线 `838f49a66` 检查通过。4380 旧档 26 项及日常库 34 份试算均已核回。实际调入预扣 347.70 元通过，原 403.50 元等额扣除附加条件仍按 325 另验。性能由 327 另办，未开展第四批。

**开工与追溯。** 2026-12-15，用户已通知开工，[D 已转达](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7738338547)。[总单 #197](https://github.com/jacksonlee411/CHNHCM-P/issues/197) 跟踪实际交接与联验。[324 联合业务规则](../specs/m10/324-regular-net-pay-joint-scenarios.md)和 [325 联验技术规格](../specs/m10/325-regular-net-pay-integration-contract.md) 已完成[方案独评](../verification/321-batch3-joint-review.md)。D 协调 X1 补查 9.1 中国年累计实例、已有参缴行和结果关键字及完整明细，分记看到、保存和执行，按第 2 节重查当时最新手册。G09 为 CORE-025 至 027，G11 为 CN-015、016、023 及 CN92-004 至 007，G12 为 CN-012 至 014 及 CN92-001 至 003。共 16 项，逐项保留当期采用或后批去向。D 写两份联合规格，各支按第 2.1 节完成本支两份规格和独评。沿用已采纳结论，实质变化先复评。D 核定相关范围、独立预期、版本及授权后才据此实施。

| 交接次序 | 交出什么，谁接 | 放行条件与失败时的去向 |
| --- | --- | --- |
| 一，先排两项可能阻断整批的差异 | F 给 D 逐源列出批 2 计薪行、旧候选与前版的封存资格。再从 M14 查当笔全套原始行、退回、实际支付业务日的独立证据及排他性，并核 M15 成本依据。E 同时核参缴、政策与凭据，C 核动作，A 核入口 | [原封存限制](../../internal/contexts/payroll/infra/postgres/settlement.go) `openOnlyBatch2` 不得整体移除。仅新生成、已列明受支持、来源齐全且同版可核的常规结果可进入新封存。旧候选不能升级直认，未支持来源继续拒绝，原单发回归。缺 M14、M15 公共结果时 F 单列最小接口、影响和验证交 D 另核。缺支付证据保持未决，其他独立项可继续 |
| 二，首版并行交付 | C 交兼容的 X03 判定与授权管理。F 交共享类型和生成配置。E 在真实任职上交 M12 义务、证明及可用余额，F 交 M11 评估与承诺能力。A 先交正常、无权、待核、失效四种交互 | C、E 先给 F 签名、路径、拒绝例及生成差异。合成输入只供隔离验证。先接兼容提供方，未就绪的新写口关闭，旧业务照常。A 随可用接口接正式页面 |
| 三，先跑到第一笔 | C 在 X1 的隔离库牵头首授权及撤回，A 核正常菜单，E 查人事和义务，F 在同一可定位候选上接真实端口，牵头工资联验。先回归批 2 毛薪 8,561 元路径，再另建 2025 年合成任职，走通甲七月双岗净薪与确认 | 不沿用不相交的任期和旧候选。逐实例登记前置、角色、原号和失败点。首办不通就定位并复核同因，不能用预填结果替代。授权、采用和旧口切换同版完成，再跑完整两期 |
| 四，接续并收口 | F 接八月、追加、换主体、故障及下游勾稽，E 核乙调基与甲零差，C 联验现权，A 交双档菜单。D 核各范围与整版、合并及主线，C 依第 5 节保管和复验原址 | 三域须在同一实例、同一构建、同一业务链验真，缺一项不得以其他主机的局部通过补齐。故障时停止受影响切换、保留原件和首败，修复后同条件重验。分别登记合入、隔离联验、原址。专项 B 仅按实接另验 |

**唯一修改方。** C 写 `access` 及授权管理专页。E 写 `contribution` 与 M01/M04 人事源。F 写 `payroll`、`tax`、共用工资与法定入口、`internal/bootstrap/api.go`、`internal/bootstrap/fulfillment.go`、`api/openapi.yaml`、`packages/api-client/src/index.ts`、生成的 `schema.d.ts`、共享 `sqlc.yaml`、跨域生成物和联合用例。各支各写本域公开口、SQL、域内生成、独立接线及专属回归。A 写 `internal/bootstrap/objectcatalog/register.json`、目录路由、共用 UI 和工作台含 `Assessment.tsx`、`Settlements.tsx`。D 排共同登记、迁移及冲突次序。B 仅写受派专项数据和测量脚本。不得跨域直查表。新增 M14、M15 改动仅在另核后由 F 交付。

**首轮按哪些结果查。** 以下按 522、523 的合成预期列出关键反例，金额单位为元。D 将这些结果及各支独立新增的结果按 003 登记，联合结果须另有完整判断。现权和页面贯穿每项。F、E 的独立端口结果可先验，联合结果取实际采用。若接入改变原结论，一并复评。

| 可独立判断的结果及牵头 | 入口、提供方和去向 | 最小可辨别结果 |
| --- | --- | --- |
| 首次授予及撤回 · C | 授权管理 → E、F 的具名动作与字段 → A 菜单、直达、历史和 API。M10-BR-054、M10-AC-053 | 分别撤读、试算、封存、评估、确认。仅撤办理保留获准读取，撤读后无旧链接和合计反推。撤办理后旧页及重送三域零新增 |
| 义务与重核 · E | M01/M04 → M12 参缴账户 → M10-BR-053 和 M11。M10-AC-052 | 乙在原单位持续任职。先封存两人两月，社保 2025-09-18 公布、2025-07-01 起适用，乙 7,400 调至 7,460，两期个人差 12.60、单位差 30.84，甲零差。公积金另核。重核不改原账，不新增实扣、所得或实缴 |
| 选账、评估及确认 · F | E 交任职和缴付证明，M10 给清单，M11 税务入口。M11-BR-051、052、053 与 M11-AC-051 | 核期初重送和同号异额。另从七月已确认副本换八月主体 T2，重新取得任职、义务、扣除及授权，追加税 60、净增 1,940，较 T1 差 112。按 [324 第 4.2 节](../specs/m10/324-regular-net-pay-joint-scenarios.md#42-选账与确认)单列上海实际调入和等额扣除对照。旧 523 第 7 节的 403.50 元同税条件保留未过，真实同额扣除依据齐备时由 D 重验两笔支付。另核 36,000 与 36,001 所中档位，倒序、重用证据和未决前驱 |
| 工资、采用与确认联验 · F | M10 试算与累计接 C、E、M11 和旧下游。M10-BR-051、052、053、054 与 M10-AC-051、053 | 甲 T1 期初收入 48,000、费用 30,000、专项 9,300、税 261。2025-07-25 与 2025-08-25 每月 12,000 加 8,000，个人 1,550 含养老 800 仅 J1 扣，税各 403.50，净各 18,046.50。2025-08-29 追加 2,000，税 172，净增 1,828。三笔净额 37,921 |
| 受权办理与原行返回 · A | 从工作台依 C 的权限，按 E、F 的真实输出查原件和差额。M10-BR-054 与 M10-AC-053 | 区分参缴地和税区、应缴和实扣、封存和所得确认。核迟到回包、断联按原请求查回、主动移焦与返回原行。正常菜单 1440×900、键盘及关键操作原生 200% |

**不能省的交易证据。** 封存同一短事务完成 M10 工资及累计、M11 承诺、M12 实扣及相应回执和事件。逐处注错须整体回滚。并发和同号重试最多一份有效结果，异载拒绝。另测所得确认中断回滚。每笔封存后用既有 M14 测试渠道逐行核清实付与扣缴原件再确认，确认后才续下一笔。[`RecordedAt`](../../internal/contexts/payment/public/payments.go) 不能证明所得日。八月 J1 已付 10,046.50，追加版全额 11,874.50，J2 保持 8,000。扣除原占用后只能再付 1,828。未知、在途或证据不齐不新增执行，不得用单测证明代替。M15 成本不得重复计。另在未缴副本验个人养老扣收 800、机构新增实缴零，税前可扣按独立证明重评。保留原件变更前后、同次与分次舍入、反向、旧账升级及 523 全部回归。组级运行留批 4，复杂更正留批 5，新付款、申报及过账分别留批 6、7。

**怎样结束评审。** 依[003](../adr/003-implementation-stages.md#payroll-review-scope)和[005](../governance/005-branches-and-documents.md#payroll-review-coordination)逐范围核对累计变化、跨域影响与联合结果。按 003，性能优化不限轮次，其他范围方案及实施后合计最多五轮，最终候选的整版确认纳入适用轮次。D 按 SOC 和主线影响决定本次解决或登记待办。核实既定修复条件和沿用有效证据不加轮。

<a id="batch3-payroll-selection"></a>

#### 4.3.1 从工资专员选人到第一笔净薪

本节细化第 4.3 节的第二至四步。保留第一步封存资格及支付、成本依据的核对，保留第 2 节逐项对标和成对规格。各支按[同一候选清单](../governance/005-branches-and-documents.md#parallel-delivery)交接。先把两个人的办理结果核准，再比较成批查询。选人通过只能证明本场景可办。

| 先验什么 | 谁交给谁 | 必须能区分的结果 |
| --- | --- | --- |
| 五月查工资累计 | C 给授权边界，E 给实际任职，F 从工资入口查询，A 在正常菜单确认 | 同一专员有权查甲。乙从六月提前到五月归组，若按合同乙可独立排除，两种人员顺序均只见甲。分别测无乙任职查阅权、有任职和工资查阅权但无累计查阅权。缺登记权时仍可按读权查询。不得从姓名、提示、人数、差额或旧页反推乙。查询不新增工资业务记录 |
| 有人不能直接略过 | E 提供分段、归属及完整性，F 核应报异常，C 和 A 核对获准披露的内容 | 区分无适用任职、应有修订缺失、资料矛盾、必要份额不全和无权。保留无金额兼岗、月中变化和按任职指定的授权。涉及多份任职的合计不得只取获权的一部分。受限与不存在的原件按 520 对外同形，内部须按各自原因处理 |
| 办理期间权限变化 | C 与 E、F 分别核任职、工资、累计和登记动作，A 核旧页和迟到答复 | 第一次拒绝登记，后来获权也不能在本次补办。已用的查阅权中断一秒后恢复仍须停。同刻由完整授权无缝接替或另有独立完整许可全程有效，在无有效拒绝且其他条件不变时应继续。撤办理与撤查阅分别核，失答只查原号 |
| 首办和接续 | C 核首授，E 核首聘和参缴，F 核工资、税款和实际支付，A 核菜单和原件 | 新隔离库从首授首聘开始。毛薪 8,561 元仅回归。另建甲的两份任职，分属两个薪资组。2025 年七、八月每月每组各一本日历。按[324](../specs/m10/324-regular-net-pay-joint-scenarios.md)办七月首笔。养老 800 元只扣一次，净薪 18,046.50 元。七月、八月和八月追加共三笔，净额合计 37,921 元。换主体另做对照。调基、未缴、并发、撤权、下游和原账升级仍按第 4.3 节逐项核 |

**授权与事务的技术核对。** 按[005 权限接入](../governance/005-branches-and-documents.md#access-delivery)、[520 第 8 节](../specs/x03/520-payroll-input-access-contract.md)及[325](../specs/m10/325-regular-net-pay-integration-contract.md)从正式调用查到实际传值。组织归属以合同规定的管理日取值，另核业务日、跨日和当日标志。每个独立动作和对象按真实首次判定起算。已用权从该时刻到终检逐段覆盖，含最后时点，核角色换日、拒绝、代理和会话截止。最后一次等待后，在同一事务内按实际时刻核授权、会话及业务版本。回到保存点时同步清理该段临时判定，保留此前仍使用的依赖。失败不得交出失权结果，写入须整体回滚。工资封存、实付证据和所得确认的顺序仍按上文执行。

**成批查询与容量分开判断。** F 先以真实逐人入口和独立预期核对办理顺序及首个应报错误。C 提供只读条件和待核事实，E 与 F 各自在本域批量取数。仅提前排除已证明可独立略过且不掩盖异常的记录。不能安全缩小范围时继续逐项核对。按获权结果计数、翻页和汇总，实测仅末人可见、21 人跨页和完整计数。成批与逐人结果须在人员、字段、顺序、首错、最终复核和业务零新增上相符。B 获正式授权后，固定可见 20 人，改变不可见人数、历史及授权数量，分列首访、重复、冷热和观察开销。少量请求不得推为容量结论。

### 4.4 后续批次和交接

批 4 完成常规封存后，批 5 的更正、批 6 的员工本人视图和付款、批 7 的申报与成本可按子项前置推进。批 9 先定预算口径，等实际成本与已授予原件齐备再比执行。批 10 的地区或渠道样本可提前核对，按第 3 节指定的原件接入。一个分支同一工作树按优先级顺序交付，同一接口只有其所属域改写。

**交接时交什么。** 提供方交业务身份、所属域、业务日/有效段、原修订、金额及单位、可读范围以及缺失/失效的行为。消费者回交实际采用的原号和结果。D 按提供方 → 消费方 → 同样本联验排合入次序。需要同一短事务保护的封存、税承诺及个人义务采用，共同验证并发、回滚及重试，避免分支各自以模拟端口宣告完成。原有 319 的 [A #124](https://github.com/jacksonlee411/CHNHCM-P/issues/124)、[部门 #125](https://github.com/jacksonlee411/CHNHCM-P/issues/125)、[C #126](https://github.com/jacksonlee411/CHNHCM-P/issues/126)、[E #127](https://github.com/jacksonlee411/CHNHCM-P/issues/127)、[F #128](https://github.com/jacksonlee411/CHNHCM-P/issues/128) 继续在原单交接。D 在 [#103](https://github.com/jacksonlee411/CHNHCM-P/issues/103) 统筹获派子项，开单时核同源开放 PR、迁移领号与共同基线，源分支各自向 main 交付。

<a id="exit"></a>

## 5 各批验收、未决事项和关闭

1. **方案阶段。** 独立评审者逐分支核本批两份规格及其互引，对照本机、最新 PeopleSoft 章节、已有项目词条与正常菜单，核每一个沿用和差异的业务后果。对同名异义、一项源功能由多域承接、仅有运行控制等逐项核实。每批在其对象合同列一个正常样例和一个足以辨别错误设计的反例，并标哪些沿用 223 原件、哪些待本批补证。[003 两阶段评审](../adr/003-implementation-stages.md#independent-review-rounds)
2. **实施阶段。** 进入所属域的真实 Go 入口和隔离实库，按正常桌面菜单复算金额、状态、原修订、当前读权、取消、更正、重复提交和并发。页面按 012 在同一构建的 1440×900 正常视口核对列表/详情、键盘及返回，受影响关键路径另验原生 200%。更正能核原值，删除误增记录保留日志。已封存件读回当时采用。实施后沿用方案已计轮次，核实本批结果。按 137 选本地检查和 PR 检查，按 003 记录首败、复验和未覆盖项。[共享交互](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [后台维护](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) · [质量门禁](../governance/137-actions-and-validation.md)
3. **原址与外部证据。** 自动回归使用合成样本及自有可丢弃环境，完成后核对回收。C 依实际改动在保管的 4380 等原址保留既有工资与卷、升级并复查，其他固定原址由其保管分支办理。本机 PeopleSoft 样本注明保管及恢复点，截图、客户登记和真实凭据留在受限环境。银行、申报与总账可先用合成文件及回执验证字段、恢复和逐笔金额。具名外部接入后另记真实覆盖。开发阶段按项目验收证据推进。[原址更新](../adr/003-implementation-stages.md#acceptance-environment-update) · [固定环境与临时资源](../guides/017-local-bu-development.md#local-runtime-cleanup)
4. **条件能力与计划关闭。** 工资总额编制、机构渠道格式、自动晋档、净转毛、委外及 CNAO 等分别按第 3 节的责任方和触发条件复核。若该企业/地区未启用，记录源 ID、适用边界、责任方和再次评估的事件。D 逐批由 G01–G20 追到 217 项原 ID 以及补充的 HR 能力，登记已验、待改或有条件暂缓的具体出口。正式产物归术语表和对象合同，UI 共性归 012/514，完成或转交过的事项附原单与受测候选，按 014 办理归档。[登记与归档](../governance/014-document-management.md) · [登记表](../governance/registry.json)
