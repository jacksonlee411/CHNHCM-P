# CHNHCM-224 薪酬与工资全流程分批设计评审

本报告记录 181 张受评原图的发现。当前工作区中的同名图片已修订，原图可用 `git show b37ab5f1:docs/assets/experience/224-payroll/screens/C02.png` 等同路径取回。后续发薪分组建议及七批整改另见本次复验。[薪酬设置与日常办理](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-configuration) · [192 张修订稿的复验](224-payroll-prototype-revision.md)

同一法人下两个工资组使用不同日历时，现稿无法唯一确定样例兼岗的四月毛薪为 800.00 元还是 733.33 元，也无法确定支付日为 2027-05-15 还是 2027-05-10。这项需要业务裁决。奖金首次授予、同额工资逐项更正、机构退款归单和银行查证等事项已有合同结论，各批表列出了经办人缺的字段、入口及复验样例。

[七批结论与实施条件](#overall) · [四月共享映射及 4380 原件](#shared-mapping) · [同法人两份任职与两本日历](#two-groups) · [连续更正、替代工资单和关账成本](#retro-chain)

## 1 受评版本与证据

2026-12-01，Codex 在本机固定工作树 `/home/jason/projects/CHNHCM-P-wt-dev-c` 评审分支 `wt-dev-c` 的 `b37ab5f1dc0a4b141a93ddd137be77fb49f4f2f6`。开始时工作区干净，无未跟踪文件，相对本地跟踪引用领先 10 个提交。保留一份 CHNHCM-208 暂存（原基线 `050a7f2`）。220 至 222 已采纳，223 处于执行中，224 为待审草稿。以下图号均指该提交的原图。业务日期用当地业务日，区间以起日含、止日不含计。带“合成”的变体是本轮验收输入。[文档登记](../governance/registry.json) · [三阶段路线图](../plans/223-compensation-payroll-roadmap.md#stages)

逐项比对正文图号、七份逐页源稿、PNG 和各轮最终 SHA-256，核到 A01–A22、B01–B24、C01–C24、D01–D38、E01–E22、F01–F28、G01–G23，共 181 张 1440×900 原型。独立核对覆盖表与 211、215、221、222 的 24 个 AC，以及 M09–M15 模块表的 3、14、9、8、6、6、4 组对象，所有指向均有对应图。另有 10 条图册路径、一张总图，PDF 实物 183 页，HTML、总图及 PDF 摘要与原记录相符。[图册正文及逐页索引](../archive/specs/m09/224-compensation-payroll-prototypes.md#plates) · [覆盖表](../archive/assets/experience/224-payroll/design/coverage.json) · [模块对象表](../architecture/target/data/business-modules.json)

复用上轮从 136 张初稿修订 86 张、新增 45 张后的逐图和合册结果。A 至 G 分别通过 233、248、241、384、226、278、240 项，共 1,850 项，另有 33 组跨页样本。上轮 Chromium 桌面和原生 200% 检查了原型字段、可达性和图册导航，PDFium 对过图题和位图。此次把检查放在“谁能作出哪个决定、改变输入后去了哪张原件”，保存入口和字段据实区分。各表末列给出本轮对同一基线的反查结果，未修事项可用原反例复验。[首败、修图与复验](224-payroll-prototype-rounds.md) · [逐图汇总](data/224-payroll-prototype-rounds/summary.json) · [跨页计算](data/224-payroll-prototype-rounds/samples.json) · [导出物](data/224-payroll-prototype-rounds/export.json)

角色、选择范围与金额预期取本仓合同，菜单、可编辑项和返回取实际画面及绘图源。桌面参照为同产品人员名录、职级标准与工资工作台。按日对象核对业务生效日、所选修订、原采用、现权及取消后的定位。静态图给出了哪些状态可以查回，实际按键、写入、并发及渠道结果须有相应产品记录。[012 列表与详情](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-list) · [012 动作](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-actions) · [012 历史](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-history) · [121 准入矩阵](../specs/m02/121-dated-object-admission-matrix.md) · [原件保留](../adr/025-greenfield-implementation-policy.md)

<a id="batch-a"></a>

## 2 A　制度与薪标

初判为共用月标能解释两份计划的变化。先按 211 推导六月末、七月首日及停用日的结果，再看计划和个人采用。对二期新增条件组，单独试办“把销售组从乙法人改为丙法人”。[211 共享薪标与八项验收](../specs/m09/211-compensation-configuration.md#design-cases) · [212 后台办理](../specs/m09/212-compensation-configuration-pages.md) · [220 适用与推荐](../architecture/220-compensation-payroll-architecture.md#applicability)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| A01–A06、A09–A10、A13、A17、A19–A20 | 制度管理员从设置 → 薪酬配置 → 职级薪酬标准，选 PRO-M、OPS-M 共用的 P5 人民币月标。合成沿用 211 一、七月样例，七月新增，再更正误录上限 | 六月末两计划推荐仍取 10,000–15,000，七月起取 11,000–16,000。七月同日将 16,500 更正为 16,000，只增修订。HR 按核定日从获权候选显式选计划，在薪带内核给个人金额。既有个人决定、已采用的标准修订、独立年标及计划津贴均能分别查回 | A06 可改薪带，列两份引用计划。A13 在同一七月记录列两版上限和 RT-JUL-01。A09 供 HR 选计划。A04 把专业津贴 300→350、运营 200、个人固定 300 分列。A03 整份草稿可取消 | 共用身份、有效日及后继成立 | 一个客户内按职级、币种、约定频率和单位识别共用标准。组成项编码只在本计划唯一，改名或重排保留身份。M03 岗位报价 A12 和制度目标 A15 各有用途 | 复看 A17 非法指导值、A20 同口径重复建标均有恢复位置。210 联验另有两计划实际取数和原采用。[A06](../archive/assets/experience/224-payroll/screens/A06.png)、[A13](../archive/assets/experience/224-payroll/screens/A13.png)、[联合验收](210-compensation-i3.md) |
| A12、A15、D06 | 岗位预算经办从岗位 → 岗位预算 → 薪酬报价，2027-01-01 取标准月额 8,000.25 和全职当量 0.58，另由 HR 决定是否采用该报价 | 岗位预算报价按原精度得 4,640.145，最后舍入 4,640.15。HR 采用时固定报价依据，工资不能再乘一次 0.58。岗位预算、制度目标与个人约定各有原件 | A12 可改全职当量、取数日期，列出两个计算步骤，能保存报价或取消。A15 另列管理年薪 180,000.04 按 12.5% 算得 22,500.005、舍入后目标奖金 22,500.01 | 在明确边界内成立 | M03 提供岗位预算与职级上下文，M09 作个人决定。二期需以同一报价核验工资原件的已折算标记 | A12 实图保留第三位 5 的中间数，最终为 4,640.15。[A12](../archive/assets/experience/224-payroll/screens/A12.png) · [223 折算样例](../plans/223-compensation-payroll-roadmap.md#stage-two) |
| A16、A21 | 制度管理员打开 2027-01-01 原津贴 300 的更正草稿，另一人已保存 350。查询者另遇“专业／有效”查询失败 | 旧草稿须重读已保存修订后再办。查询失败可以用原条件再查，不能误报零条计划 | A16 带回修订 2 及 PL-14，可重新读取或回原计划日志。A21 留原查询条件，提供重试及返回设置 | 成立 | 配置经办保留并发原回执，查询者只在现权内重查 | 对读两图，写冲突回原记录，读失败保留查询条件。[A16](../archive/assets/experience/224-payroll/screens/A16.png) · [A21](../archive/assets/experience/224-payroll/screens/A21.png) |
| A11、A14、A18、A22 | 仅结束 PRO-M 引用，拟于 2027-07-01 停用共用月标。另设两计划均已结束引用 | 仍有 OPS-M 时拒绝，引用影响按现权显示。全部结束且日期合法，才从停用日停止新推荐、新核定对该标准的采用，旧个人工资及其依据保留。取消回原标准，零写入 | A14 可打开仍引用的 OPS-M，确认停用禁用。A11 给出全部引用已结束的年标对照，日期、原因可填。A18 目录读者仅见职级。A22 重启可填新生效日和金额 | 成立 | 明确随标的个人待遇在二期按制度形成可查后继。制度负责人须给出是否随标和兼岗享受范围 | 月标反例与年标成功例分开核对。旧首败所缺停用日、原因现已呈现。[A14](../archive/assets/experience/224-payroll/screens/A14.png)、[A11](../archive/assets/experience/224-payroll/screens/A11.png) |
| A07–A09、A15、B03、E03 | 管理员于 2027-01-01 维护“甲研发或乙销售”，只将第二组的法人改为丙。HR 为丙销售选计划 | X02 保存条件组的稳定依据、适用期、全局排除与优先级。新判断应纳入丙销售，乙销售失去该组资格。若排除事实缺失且影响结论则待补。多计划合格由获权 HR 选择并在个人决定中固定所选计划及修订 | A08 允许组两行均为静态文字，只有全局排除和日期可改。A09 能选计划，却未画管理员在哪改推荐优先次序。A07 可填基准组名和比例，未画改变成员的入口 | 规则可推导，配置办理需修改方案 | M09、X02 补允许组成员、推荐顺序与具名基准成员的维护及取消，X03 核对动作权。影响 B 候选、E 建册。离散薪档、自动晋档、跨计划统一津贴标准由实际制度及责任方启动 | 回看 A08 原图与 A09 的角色，排除可改，允许组反例仍无法录入。既有“判定样例可见”检查继续成立。[A07](../archive/assets/experience/224-payroll/screens/A07.png)、[A08](../archive/assets/experience/224-payroll/screens/A08.png)、[A09](../archive/assets/experience/224-payroll/screens/A09.png) |

**批结论**　框架性在明确边界内成立，业务办理可行性需修改方案。一期共享薪带、计划单项组成、直接保存与原件有 210 联验和 4380 实页证据。二期条件组和具名基准可进入领域实现，配置页须补办理步骤。自动晋档等延期能力以 220 约定启动。[4380 制度留数](210-compensation-default-port.md) · [本批逐页源稿](../archive/assets/experience/224-payroll/design/a-policy.json)

<a id="batch-b"></a>

## 3 B　任职定薪与待遇

初判为基本工资在实际任期内独立连续，履历可以解释今天的工资和当时的决定。按 215、216 先区分人、雇用记录展示号、真实任期、核定身份和核定修订，再用同人两岗挑战只按人员查薪的办理方式。[215 正常入口](../specs/m09/215-assignment-base-pay.md#pay-page) · [216 身份与历史](../specs/m09/216-assignment-base-pay-contract.md) · [221 工资采用](../specs/m10/221-award-delivery-adoption.md#valuation)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| B01–B04、B08、B11–B14、B20–B22 | HR 从人员 → 人员名录选陈芮、实际主岗 → 薪酬，2027-02-15 有适用 P3 月带 4,500–6,000，选计划、填 5,000 元/月及首次定薪原因 | 一次保存生成 M09 决定和修订、原采用及回执，基本工资用途自动交付。HR 可离开。M10 按二月 10/20 试算 2,500。取消回原任职，零写入。响应未知按原申请查，同日另一个新号遇冲突应重读 | B03 有日期、计划、金额、原因。B20 → B11 查 AW-021，B21 显示竞争者未写入。D06 → B08 从工资行查原件并返回试算。B12、B22 分别隐藏个人额、来源。B13 可放弃或续编 | 核定、原号恢复和试算原件成立 | 图册“个人月薪”路径第一张 B01 实际只列林禾两岗，B03 已切到陈芮。图册维护者补陈芮搜索结果或标明重新查询，演示时按实际任职辨认。B11 从 HR 回薪酬，B08 从工资回试算，应保留各自来路 | 对读 B01、B03 的姓名和 B08 任职，样例入口有断点。现行工作台及 219 统一日志另有产品复验。[B01](../archive/assets/experience/224-payroll/screens/B01.png)、[B03](../archive/assets/experience/224-payroll/screens/B03.png)、[B08](../archive/assets/experience/224-payroll/screens/B08.png)、[219 复验](219-personnel-change-log-implementation-retest.md) |
| B05–B07、B16、B19、D03 | 合成主岗甲有一月决定甲1、四月决定甲4，再补二月甲2。兼岗乙自一月独立约定 3,000 元/月。在“更多操作”更正或撤去甲2 | 主岗按下表分段，乙始终取乙1。补录是真实决定，新核定号。误录只增甲2 的修订，撤去追加处置修订。工资只重评受影响且实际采用的段。锁定同任期工资序列，独立四月决定自身引用保留 | B05 显示 10,000、11,000、12,000。B06 可改为 11,200，原生效日带回、原日薪标只读。B07 明列撤去后恢复额与独立后继。B19 的十二月历史例能打开被撤原件。B02、B19 从人员变更日志进入，按现权查询 | 成立 | 下游核算员按同一用途连续接收更正、撤去。已封存进入影响判定，按原修订仍能解释原工资，详 D 批 | 复看 B07 实图中单位和后继起日，从 B19 对另一组日期反推得到同一规则。[B05](../archive/assets/experience/224-payroll/screens/B05.png)、[B06](../archive/assets/experience/224-payroll/screens/B06.png)、[B07](../archive/assets/experience/224-payroll/screens/B07.png)、[B19](../archive/assets/experience/224-payroll/screens/B19.png) |
| B09–B10、B15、B17–B18、B23–B24 | 旧任期止于 2027-03-31，同一雇用记录编号 05-01 再聘，新任期缺职级。另有已排 06-01 的首笔。固定津贴或餐补按选定任期办理 | 四月无任期，五月新任期无旧工资，M04 补真实职级后 HR 回新任期。未来首笔前仍可补更早独立决定。单价和资格归 M09，22 个确认日由 M07 给 M10，25.50 × 22 = 561。年薪改月薪由 HR 决定月额 | B15、B23 把空档、缺资料和未来首笔分开。B09 有固定或随标、起止，B10 有资格日和单价。B18 小时价另取确认工时。B24 参考额 10,000、实选 11,500 清楚 | 在明确边界内成立 | 二期须由制度负责人说明兼岗是否分别享有及随标条件，M07 提供确认数量。B15 核对“查看任职资料”后回原任期，产品需测返回及现权 | 同雇用记录号不能继承上份任期工资。基本月薪和年额切片有产品证据，津贴小时价仅图证。[B15](../archive/assets/experience/224-payroll/screens/B15.png)、[B23](../archive/assets/experience/224-payroll/screens/B23.png)、[217 实施验收](217-assignment-pay-implementation.md) |

合成金额单位均为元/月。更正分支只动甲2 的录入额，撤去分支对准甲2 的当前修订。兼岗乙的结果在四列均为 3,000。假定两份任期持续有效。

| 主岗工资所属段 | 补前 | 补入甲2 后 | 同日纠错后 | 撤去甲2 后 |
| --- | ---: | ---: | ---: | ---: |
| [2027-01-01, 2027-02-01) | 甲1 10,000 | 甲1 10,000 | 甲1 10,000 | 甲1 10,000 |
| [2027-02-01, 2027-04-01) | 甲1 10,000 | 甲2 修订1 11,000 | 甲2 修订2 11,200 | 甲1 10,000 |
| 自 2027-04-01 | 甲4 12,000 | 甲4 12,000 | 甲4 12,000 | 甲4 12,000 |

**批结论**　框架性成立。业务办理可行性在明确边界内成立，基本工资按任期可办理、可查回，跨图首次定薪样例应衔接同一人。二期新待遇仍需要制度和工时输入。214 已实测主兼岗隔离，217 产品提交 `d770908` 已实测年额及跨单位撤去，218、219 另验按日制度、原件和统一日志。[214 月薪办理](214-assignment-base-pay-implementation.md) · [218 期间与原件](218-assignment-pay-policy-periods.md) · [本批逐页源稿](../archive/assets/experience/224-payroll/design/b-awards.json)

<a id="batch-c"></a>

## 4 C　工资规则与日历

初判为单一工资定义内可预置规则。反例只把同一法人可用的月薪组从一个增加到两个。成员、定义、日历、实际分母和支付日都要能由独立人员复原。M10 的归属合同写有实际任职、计薪上下文、工资定义和有效期，组名没有出现在该身份合同内。[M10 对象及分配集合](../architecture/target/modules/m10.md) · [工资定义与计薪归属术语](../architecture/target/17-terminology-glossary.md#term-m10-payrollmembership) · [221 映射与采用](../specs/m10/221-award-delivery-adoption.md#receipt)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| C01–C03、C08、C13–C15、C20–C21、C24 | 工资配置管理员从工资 → 工资配置 → 核算基础维护甲公司月薪组，转计薪归属，为 2027-04 的两份实际任职分别登记 100%。再建两本日历并检查覆盖 | 法人来自组织主数据。M10 配置选择支付实体及按日组默认，按任职、用途及日期固定归属、付款责任和工资定义。资格组管项目资格。日历给期间、分母、运行类型及支付日，日历组列本次须协调的日历，按每一任职分别核足分配 | C02 有组名、实体、币种、频率、默认资格组和生效日，组默认写工作日。C08 可设适用组及资格起日。C03 的分配表内组名和付款主体是文字，仅两行比例可编辑。C14 的组与处理清单也是文字，分母按自然日。C15 可选成员日历，C21 分设“工资定义”和“工资组” | **需修改方案**。现有两个法人各用一组，归组缺口在增加第二组时出现 | C02 的“薪资组”与 C03、C14 的“工资组”样例同名，C21 又用简称。从图推测指同类配置，无法证明同一稳定引用或它与 definitionId 的基数。M10 产品负责人裁决关系和默认覆盖顺序，配置经办人须能选获权成员归属，页上显示日期和实际依据 | 复查 C03 实图，任职分配比例可编辑，换组无入口。C14“成员选择”页签和 C21 筛选均不能证明任职归属的写入。影响 D09、D10、F 的归集及 G 的应付，具体双解见 §10.2。[C02](../archive/assets/experience/224-payroll/screens/C02.png)、[C03](../archive/assets/experience/224-payroll/screens/C03.png)、[C14](../archive/assets/experience/224-payroll/screens/C14.png)、[C21](../archive/assets/experience/224-payroll/screens/C21.png) |
| C04–C07、C19、C21–C23 | 配置管理员从“工资项目对应”，选境内常规月薪、PRO-M 的稳定组成项、持续基本工资、目标 BASIC，2026-11-30 起按计薪覆盖段取版，币种人民币、元/月 | M09 提供计划、组成项身份、用途、频率和原件。M10 按客户、适用工资定义、稳定项与用途、声明业务日和有效区间匹配，校验输入种类及单位，固定映射修订。未命中待补。同日两条分别指 BASIC 和 BASIC-ALT 则阻断，获权者修正区间后按原来源恢复。取消草稿回原入口 | C06 可选定义、计划、稳定项、用途、目标项目、生效日及选版日。来源单位和系统确定的月额期数 1 可核对。C22 禁止确认，C19 提示年额不能月额直取。C07 列出候选重算、已封存待评及以前期间原采用。C23 复核两段共享 MAP-PRO-01 | 单定义内成立。跨定义使用同一项须先明确组取得的定义 | M10 持有唯一共享规则。阶段一数据库按客户、组成项、用途和日期查基本工资映射，当前写端口定 BASIC，不足以证明多定义选择。跨计划同名 BASIC 仍须认组成身份 | 将 PRO-M 换为 OPS-M 后，C21 运营项已有自己的覆盖。把唯一命中改成两条后，C22 列出冲突对象并阻止确认。现场取数见 §10.1。[C06](../archive/assets/experience/224-payroll/screens/C06.png)、[C21](../archive/assets/experience/224-payroll/screens/C21.png)、[C22](../archive/assets/experience/224-payroll/screens/C22.png)、[C23](../archive/assets/experience/224-payroll/screens/C23.png)、[一期读取与写入](../../internal/contexts/payroll/infra/postgres/configuration.go) |
| C09–C13、C16–C20、C24 | 规则管理员在计算与累计维护餐补数量、单价和工作日选版。只把确认数量从 0 改成缺失。日历管理员从工资日历建二月工作日期间。再把另一任职的分配改为 95% | 有资格且明确零，留零和来源。有资格缺确认数则待补，无资格跳过。5000 × 10/20 = 2500。任职同用途不足 100% 时依样例完整性规则拒绝。按生效日起启用规则，历史按原版重演 | C09 有数量依据，C11 有分母及舍入，C13 可排区段，C16 固定启动版本。C20 的预览为二月 20 天。C24 80%＋15% 阻断。C18 是预计扣收，封存实扣由 F28 查回 | 在已确定工资定义和日历时成立 | 完整规则组合、改序、资格与多组日历属二期，M07 提供已确认工时，M10 负责开放期和完整事件守卫 | C11 的年额按原精度得 5,555.56，C19 的年/月冲突未被默认放过。C24 的缺额按任职计，不能用另一份任职的比例补足。[C09](../archive/assets/experience/224-payroll/screens/C09.png)、[C11](../archive/assets/experience/224-payroll/screens/C11.png)、[C24](../archive/assets/experience/224-payroll/screens/C24.png) |

**批结论**　框架性、业务办理可行性均需修改方案。单日历阶段一的预置条件、映射和试算可复用。二期同法人多组的身份、归组办理及默认覆盖要先定清，单项规则、资格来源和冲突守卫可分别实施。C21、C23 的事前入口及跨期恢复已到原型走查。[一期工作台验收](223-payroll-workbench-list.md) · [本批逐页源稿](../archive/assets/experience/224-payroll/design/c-payroll-setup.json)

<a id="batch-d"></a>

## 5 D　核算、追溯与工资单

初判为试算、封存、发布和付款各有事实，连续更正可依前次确认值计算。把变体从“合计变化”扩为“合计相等而两个项目互抵”，再查核算员在按下确认前能看到什么。[221 封存及连续更正](../specs/m10/221-award-delivery-adoption.md#correction) · [完整项目向量与成本](../architecture/target/10-ddd-and-state-contracts.md#24-工资配置影响规则与连续更正) · [M20 工资单读权](../architecture/target/modules/m20.md)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| D01–D07、D19、D25–D28、D31、D35–D38 | 核算员从工资 → 工资核算 → 工资工作台，选 2027-02 陈芮主岗和获权的已核定月薪。另选四月顾宁兼岗年额 | 试算固定核定修订、映射、分段、同任职日历、分母与规则。5,000 × 10/20 = 2,500。100,000 ÷ 12 × 20/30，最后到分为 5,555.56。无税费承诺、应付、成本及付款。返回原件后回原试算。重发和取消都按原号 | D06 展示 AW-021、TR-FEB-01。D07 保留 50,000/9 再舍入。D19 取消后历史仍可查，D38 可按原申请查回。D04 一行关联 M09 单价与 M07 天数，D31 明确零与待补 | 一期基本工资成立 | 当前共享缺项由配置人员处理。小时工资、工时及缺勤按实际确认来源接入。个人核定只记已应用的全职当量，下游不能重复乘 | 数字、权限及历史查回有 223 实库与工作台验收。三月餐补、正式封存继续按二期验。[D06](../archive/assets/experience/224-payroll/screens/D06.png)、[D07](../archive/assets/experience/224-payroll/screens/D07.png)、[D19](../archive/assets/experience/224-payroll/screens/D19.png)、[223 整改复验](223-basic-pay-save-retest.md) |
| D08–D13、D24、D32–D33 | 核算员在运行与封存处理四月两岗 8,000、2,000，合成税 0，原预占 1,000。仅变更义务版本到 1,200，或缺 APR-B | 开放候选按变更后权威来源重新分段试算。缺日历或来源变动拒绝整项封存，候选重算不改旧账。齐备时同一短事务重读 M04/M09、M10 分配、M11 承诺和 M12 预占，确认一次。M10 发应付与成本变动 | D09 缺 APR-B 阻断。D10 主岗 7,000、兼岗 2,000。D11 给出 TX-APR-21 及 RES-APR-21。D24 同步失败显示未产生所得控制和实扣。D33 保留甲候选，只重算受影响乙单元，再回完整事件 | 在明确边界内成立 | C 的归属须先能确定应到的日历。二期需同候选验证并发封存、跨域失败全回滚和掉线查回 | 核对 F28 以同一预占追到封存实扣。D08 显示运行完成步骤不能作为银行到账凭据。[D10](../archive/assets/experience/224-payroll/screens/D10.png)、[D11](../archive/assets/experience/224-payroll/screens/D11.png)、[D24](../archive/assets/experience/224-payroll/screens/D24.png)、[F28](../archive/assets/experience/224-payroll/screens/F28.png) |
| D13–D16、D20、D27、D29、G03、G07、G12、G23 | 核算员从追溯与更正查 RT-015，原所属期 2027-04。分别给未封存候选、已封存未付、已付款相同的后继来源 | 候选重新计算即可。已封存按上一确认全量逐项求差，应付只动差额，未付占用须追平来源。已付查原结算，需要时补发或合法追收。重演用原冻结依赖，重算用新适用依赖。缺旧引擎只能解释。两条确认分支见 §10.3 | D14 与 D20 正确区分 +500、−200 和 +300。D15 原规则 10,200、新试算 10,000。D27 把历史执行资源缺失列为阻断。D16 已带原案、补发金额、运行类型及支付日，其任务还要求指定目标日历，画面未见该选择或确定的日历号 | 金额与历史框架成立，逐项确认及多日历补发页面需修改方案 | D14、D20、D29 的比较表只见毛薪，互抵时不能据此确认两份项目原件、税费与成本影响。M10 需提供可查的项目键、前后修订和逐项去向，D16 须让经办人确认实际补发日历。F、G 依这些来源核对 | 复看 D29“本次资金增减 0”仅覆盖同额同构成的示例，D14 的“下游影响”页签未给出互抵明细。断点仍在。[D14](../archive/assets/experience/224-payroll/screens/D14.png)、[D16](../archive/assets/experience/224-payroll/screens/D16.png)、[D20](../archive/assets/experience/224-payroll/screens/D20.png)、[D27](../archive/assets/experience/224-payroll/screens/D27.png)、[D29](../archive/assets/experience/224-payroll/screens/D29.png) |
| D23、B15、B18 | 核算员从运行与封存核对末次工资，原任期最后一天 2027-04-30，TM-430 夜班 22:00 至次日 06:00 | M04 提供真实任期边界，M07 保留完整八小时观察，原任期只覆盖两小时，其余六小时须核实。四月工资只采用确认片段。后续更正离职日，由 M07 出后继、M10 评估已采用结果 | D23 列两段实际起止、确认数量、待核及 TM-430，可返回工时来源或看末次工资 | 在明确边界内成立 | M04/M07/M10 二期提供真实跨午夜工时、离职日更正及原采用的联验 | 另用 B15 的再聘空档反查任期边界，六小时不能自动归给旧任期或另一次再聘。[D23](../archive/assets/experience/224-payroll/screens/D23.png) · [跨午夜验收](../architecture/target/10-ddd-and-state-contracts.md#ac03) |
| D17–D18、D22、D30、D34 | 工资单经办人选 PR-APR-A 原封存件、甲公司范围及 2027-05-10 可见时刻，安排发布。薪酬更正后发布后继 | 员工仅能按本人现权查看已到时的发布件。撤回或替代后旧链接关停，经办人可按版本查审计原件及当前替代件。取消发布草稿无新发布，资金账仍按实际回执 | D18 的 SL-APR-A 在员工端为应付 7,000、待到账。D22 给原版和替代版时间、目标版本和原件入口，D30 为旧链接不可读。D17 可选发布范围和结果 | 成立 | 二期验证 M10 发布与 M20 读投影、撤权和旧缓存，M14 提供付款进度 | 跨查 D11 待独立发布、D22 旧版关闭，未把实付当作员工可见的前置。[D17](../archive/assets/experience/224-payroll/screens/D17.png)、[D18](../archive/assets/experience/224-payroll/screens/D18.png)、[D22](../archive/assets/experience/224-payroll/screens/D22.png) |
| D05、D21、221、222 | 工资核算员在 APR-BON 选 M09 已指定主岗的授予 AW-BON-021，再尝试改为兼岗 | 一次性授予按客户、原授予、用途守卫唯一正式消费。M09 固定发薪任期，正常采用沿该任期。改派须引用原件并核查消费和履行进度 | D05 把发薪任职画成选择框并提供“保存指定”。图上只有主岗一个选项，未交代是否锁定原授予，也未标出改派的原件与守卫。D21 仅证明跨批消费互斥 | 页面需修改方案 | 若控件可另定任职，M10 会产生第二份发薪指派。若只核对上游唯一任职，应显示来源并让经办人选合法日历。影响 E 授予、F 主体和 G 应付。M09/M10 联合核对，E 批续验 | 221 的指定下发与 222 的名单、授予原件足以确定普通路径。无须经办人再决定归属。[D05](../archive/assets/experience/224-payroll/screens/D05.png)、[D21](../archive/assets/experience/224-payroll/screens/D21.png) |

**批结论**　框架性在明确边界内成立，业务办理可行性需修改方案。受控结果系列与项目差额合同已足够推导金额。多日历来源、互抵项目核对与改派入口影响二、三期办理。已交付的是阶段一基本工资试算、取消、原号恢复和历史查询。正式工资单、连续封存及补发均为桌面推演。[一期原验收](223-basic-pay-trial.md) · [本批逐页源稿](../archive/assets/experience/224-payroll/design/d-calculation.json)

<a id="batch-e"></a>

## 6 E　调薪与奖金周期

初判为预算预占、个人授予、工资消费、现金到账可以逐笔勾稽。从一个尚未授予的获权行出发，检查经理保存预占后，谁能完成首次授予。三个批次结果另按原行办理。[222 名单、预算与逐行确认](../specs/m09/222-compensation-cycle-allocation.md) · [221 一次性消费](../specs/m10/221-award-delivery-adoption.md#m10-ac-005)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| E01–E05、E13、E16–E17、D05 | 周期管理员从薪酬管理 → 调薪与奖金周期建年度奖金。2026-06-30 判资格、07-01 取任职，2027-04-01 授予。合成员工在两日之间从甲研发调到乙研发，只改资格判定日 | 按六月资格入选，改判七月才排除。兼岗也合格时按人一行，M09 指定唯一发薪任期。按任职调薪则有两行和各自后继。冻结后新绩效只重算未授予行，保留原名单、手工调整与采用后继的依据 | E02 分列日期，E03 已写林禾“0 号主岗”，该列不可选。E04 列旧预占 6,000 与拟分配 5,800。E17 两行任职，E13 有“确认本行调薪” | 名单身份成立，按人授予时选定发薪任职的办理需修改方案 | 客户给出唯一发放规则或可选任期范围，M09 在确定性规则下展示依据，需人工时让获权人选择并随原行留存。D05 只采用已指定的任期。改派已消费授予须查原消费和在途资金 | 回查 D05、E03、E14，D05 有任职选择控件，E03 的授予侧只展示既定结果。确认了 D 批同一根因。[E03](../archive/assets/experience/224-payroll/screens/E03.png)、[E04](../archive/assets/experience/224-payroll/screens/E04.png)、[E17](../archive/assets/experience/224-payroll/screens/E17.png)、[D05](../archive/assets/experience/224-payroll/screens/D05.png) |
| E05–E10、E14–E15、E18–E19 | 经理在分配工作表编辑本人获权行。基准 180,000 × 12.5% × 1.2 × 9/12，个人上限 20,000，硬池可用 19,000 | 测算 20,250，封顶建议 20,000，缺口 1,000。仅测算或取消时零占用。可说明理由改 19,000，或预算管理员按依据追加后授 20,000。预占转授予同事务写核定、预算、原回执和事件。另一竞争样例中余额 10,000，两人各申请占用 6,000，至多一笔成功，转授及重送后仍余 4,000 | E07 金额和理由可改，E08 阻断，E15 列竞争及父子退拨，E18 仅在预警超额授权下可办。E07 的主要动作止于“保存预占”。E10 打开已经是授予结果，只能查原申请或重办待处理行。E14 是额度充足的另一分支，确见 AW-BON-021 和 PM-BON-021 | 并发与预算规则成立，正常首次奖金确认缺页 | M09 应让有该行授予权的经理或薪酬经办人从已预占行确认最终金额和唯一任期，按原行取得回执。只有分配权者应见预占及移交，取消回原工作表。该缺项仅阻断正常奖金授予的页面交付。预警型、比例型另需客户参数，E09 的尾分样例总计 100.00 | 对读 E13 确有调薪确认，E10 只提供授予后恢复。E19 只释放未转授预占，可用 4,000→10,000。预算转用本身不产生现金。[E07](../archive/assets/experience/224-payroll/screens/E07.png)、[E10](../archive/assets/experience/224-payroll/screens/E10.png)、[E13](../archive/assets/experience/224-payroll/screens/E13.png)、[E15](../archive/assets/experience/224-payroll/screens/E15.png) |
| E10–E12、E14、E20–E22、D21 | GR-04 中 GR-01 已授、GR-02 缺绩效、GR-03 提交后未知。另将获授且已到账 20,000 的 GR-01 更正为 19,000 | GR-01 按原件查，GR-02 由 M17 补确认再办本行，GR-03 保留预占状态先查 REQ-GR-03。正式消费由封存事务竞争，两个候选最多一笔。不能再乘 9/12。更正后授予和正式预算各净减 1,000，工资按已确认基准评估 −1,000，已付仍 20,000，待追回 1,000（合成无其他扣项） | E21 查回 AW-BON-033、DEL-BON-033，已下发待工资采用。E14 对齐 GR-01、BD-021、BON-021、PM-BON-021。E22 独立 6,000 撤去例显示预算减少、工资待评、尚未收回。E12 待补或活动预占阻断关闭 | 在明确边界内成立 | M09 核权到行，响应未知时不可释放或再授。M10、M14 续办并回传实际采用与回款。若已归还部分，只核销有原回执的金额 | 回查 E21 禁止再次授予，D21 的 APR-REG 只能查 APR-BON 已消费的行。E20 关闭回执只覆盖已结的独立周期。[E11](../archive/assets/experience/224-payroll/screens/E11.png)、[E14](../archive/assets/experience/224-payroll/screens/E14.png)、[E21](../archive/assets/experience/224-payroll/screens/E21.png)、[E22](../archive/assets/experience/224-payroll/screens/E22.png) |

**批结论**　框架性在明确边界内成立，业务办理可行性需修改方案。阶段三可据 222 实现名单与池守卫，完整奖金出口先补首次确认、发薪任职和客户制度样本，依赖 M04 任期、M17 确认绩效、M10/M14 已验的消费与渠道。周期调薪另取实际制度。图中的到账回执属于合成设计，尚待真实双会话、逐行恢复及渠道验证。[阶段三出口](../plans/223-compensation-payroll-roadmap.md#stage-three) · [本批逐页源稿](../archive/assets/experience/224-payroll/design/e-cycles.json)

<a id="batch-f"></a>

## 7 F　税务、参缴与福利

初判为人的工资、扣缴、个人参缴、机构应付和现金各有明确责任。把同一人的一笔社保义务改为“两笔分别属于社保和公积金账户的义务”，检验经办人能否把回单分给正确的行。[M11 税务账及税款执行](../architecture/target/modules/m11.md) · [M12 参缴与机构资金](../architecture/target/modules/m12.md) · [M13 福利待遇与供应商账](../architecture/target/modules/m13.md)

本批采用演示地区甲、人民币、2027 税年居民样例、同一扣缴登记和同所得类别。D10/F04 明示本例税额为零。SOC-DEMO 修订 1 自样例适用日取基数 10,000，下限 6,000、上限 30,000，个人 10%、单位 15%。机构资金采用外部财务委托，个别直接执行分支另有专属授权。新增公积金金额仅为合成义务输入。实际地区、有效政策、缴费基数与扣收次序由客户税务及参缴负责人按期间核定。[F03](../archive/assets/experience/224-payroll/screens/F03.png)、[F04](../archive/assets/experience/224-payroll/screens/F04.png)、[F10](../archive/assets/experience/224-payroll/screens/F10.png)、[本地化责任主体](../architecture/target/04-china-localization.md)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| F01–F07、F19、F21–F23 | 税务经办人在税务 → 个税扣缴 → 扣缴管理维护有效登记及税收身份，核 2027-04 林禾两份任职。分段所得成员 1,000 只取得 600 证据 | M11 依人员、扣缴范围、税年、所得类与币种核评。四月 8,000＋2,000，同笔个人缴费 1,000 只采用一次。试算、封存承诺、所得确认、申报和税款实缴各有原件。分段只对 600 确认所得，400 待核。后项依实际锚点重评 | F04 有两岗及零税假设，F21 给 INC-APR-600。独立税债 TX-PAY-04 为 1,200，TX-MV-01 只核销 800，原指令 400 持续占用。F22 的另一笔 300 直接授权不能与委托并行，F23 按原税年分流 | 在明确边界内成立 | 客户税务负责人给出真实所得确认政策、地区、扣缴登记及跨年样例。资金经办查机构原号。F01 对两岗只写“按个案核定”，新组合须能追到各任职所用登记的依据 | 改为两扣缴登记时各自核对，不能沿同组工资合并推算。机构缴税回单和个人所得锚点各自查回。[F01](../archive/assets/experience/224-payroll/screens/F01.png)、[F07](../archive/assets/experience/224-payroll/screens/F07.png)、[F21](../archive/assets/experience/224-payroll/screens/F21.png)、[F22](../archive/assets/experience/224-payroll/screens/F22.png) |
| F08–F13、F20、F24、F26、F28、D10–D11 | 参缴经办人从参缴 → 社保与公积金 → 参缴管理选账户、登记、险种和起日，四月确认基数。林禾两岗共用同一养老义务 OB-APR-21，另有独立公积金登记 | M12 按客户、参缴上下文/险种、所属期、币种识别义务，保留人员/关系、经办账户、完整版本。社保个人 1,000、单位 1,500、机构应付 2,500。四月主岗封存消费 RES-APR-21 实扣 1,000，兼岗 0。单位额入 M15。仅新增同一义务下的任职不增加扣款。另有合法公积金义务时分别入账 | F08 两账户并列，F09 可选账户和险种并保存/取消。F11 重述到 1,200/1,800 只增 200/300。F12 的另笔 OB-PART-21 只实扣 800、余 200。F28 可回四月主岗原工资。F26 已收 100 改为 90，须按 COL-09 退或抵 10 | 成立 | 个人扣收优先落哪份工资依政策与预占分配，本例指定主岗。若须改分配，M12 重核个人余额和已有预占。无工资但有资格按 F20 照常形成义务 | 复查原先混列的回执。F13 是社保 SOC-F04，F24 是公积金 PF-F04/OB-PF-45。申报退回只更正该行。F12 的 800 不能用来解释 D11 的 1,000。[F12](../archive/assets/experience/224-payroll/screens/F12.png)、[F13](../archive/assets/experience/224-payroll/screens/F13.png)、[F24](../archive/assets/experience/224-payroll/screens/F24.png)、[F28](../archive/assets/experience/224-payroll/screens/F28.png) |
| F13–F14、F24、F26、G08 | 合成同人同期 SI 与 PF 各有义务，PF 个人 200、单位 200。收到 SI-PAY-04 的社保回单 A 2,500，先能匹配 2,400，再补证 100，后收到退款 B 200 | 只可向同一社保经办账户的获权义务行分配。先记现金一次 2,500、分配 2,400，未分配 100。取得匹配后分配到 2,500，现金仍 2,500。B 必须引用 A 的具体分配，在可退范围内净实缴为 2,300。PF 应付 400 须有自己的回单，义务重述另办 | F14 显示各金额和原指令，动作是“核销已查明金额”。页面没有目标经办登记、义务号/行、原实缴分配或本次可分配金额的选择。F13、F24 则展示的是申报回执 | 领域规则成立，核销办理需修改方案 | M12 给出同账户的匹配原行、币种、余量和原分配，唯一匹配可带入，多笔时限权选择并保留依据，取消不分配。影响 F14 的退款与 G08 的跨账对账 | 核对 F14 实图“资金核销”页签及已画页面，只有结果摘要，无法据图将后到的 100 指定给哪笔义务。严禁用 PF 退回或 SI 受理凭据作为实缴。[F14](../archive/assets/experience/224-payroll/screens/F14.png)、[F24](../archive/assets/experience/224-payroll/screens/F24.png) |
| F15–F18、F25、F27 | 福利经办人在福利 → 企业福利 → 待遇管理确认生活事件，2027-05-01 起选家庭保障，个人 60、单位 120，供应商账单 180 | 有效选项、家属资格和日期留在参与记录，取消草稿保留原保障。原指令仅实付 100，余 80 未知只查原号。单位费用由 M13 单一来源给 M15，个人部分给工资。企业承担报销与保险商直接理赔各按核准责任处理 | F16 可选事件和保障日期。F18、F25 对应 BEN-PM-045，已确认 BEN-MV-100。F17 企业承担 600 经工资形成应付。F27 独立 INS-R48 由保险商直接付 600，企业费用和工资应付均为零 | 在明确边界内成立 | M13 属二期相邻目标，启用需实际保障制度、家属授权、供应商合同及回执，与 223 二期法定结算出口分别排期 | 复查独立核准及保费账单，回单不会再增加 120 成本。供应商未决 80 保留占用。[F16](../archive/assets/experience/224-payroll/screens/F16.png)、[F25](../archive/assets/experience/224-payroll/screens/F25.png)、[F27](../archive/assets/experience/224-payroll/screens/F27.png) |

**批结论**　框架性在明确边界内成立，业务办理可行性需修改方案。责任和期间键足以推导是否重复扣缴，机构回单的逐义务分配需补画。M11、M12 可先实现唯一来源、互斥和核销守卫，再以适用政策和受控渠道实测。F 全批目前为原型走查。[本批逐页源稿](../archive/assets/experience/224-payroll/design/f-obligations.json)

<a id="batch-g"></a>

## 8 G　付款、人工成本与财务

初判为支付授权绑定冻结载荷，已付、待查及会计已过账各有独立依据。只改变银行对第二行的结论，检验同一“已查明金额”能否决定继续核销还是允许重办。[M14 应付、支付与追收](../architecture/target/modules/m14.md) · [M15 成本与会计基准](../architecture/target/modules/m15.md) · [资金未知的逐项处置](../architecture/target/10-ddd-and-state-contracts.md#33-unknown的运营处置)

| 图号或合同 | 角色、输入与业务日期 | 独立预期及依据 | 原型实际表达或运行证据 | 设计结论 | 影响范围、整改或待决 | 复验结果 |
| --- | --- | --- | --- | --- | --- | --- |
| G01–G06、G16、G23 | 支付经办从支付 → 工资支付 → 结算管理，四月 PAY-021-A 有已采用净应付 7,000。按现权分配两卡 80/20，核准人从指令核准确认 PM-APR-A/1 | M14 占用须追平 M10 源版本，冻结付款主体、账户、分配及 M11 实际所得锚点，授权只适用该载荷。取消未提交草稿回应付。01 银行到账 5,600 已结清，02 已受理 1,400 未知仍占用，此刻两行可重发金额均为 0 | G02 可改比例，G04 标明待核准和 TX-ANCH-21，G05 按行区分到账/受理。G06 有原号、回函凭据和已查明金额输入，却未画查证结论。G23 来源变成 6,800 而付款只收 7,000 版时不可领取 | 正常授权成立，异常查证页面需修改方案 | 同填 1,400，查证为“已执行”应结清。“明确未执行”才可按原业务身份、当前额度及渠道合同重办。“仍未知”继续占用。M14 补逐行结论或来自渠道的可核对状态，失败后回原行。G16 改分配要取消可取消的旧版本并重新授权 | G06 实图无法区分同额两种证据的含义。未据此推定可重发，G05 已到账行始终只查原流水。[G04](../archive/assets/experience/224-payroll/screens/G04.png)、[G05](../archive/assets/experience/224-payroll/screens/G05.png)、[G06](../archive/assets/experience/224-payroll/screens/G06.png)、[G23](../archive/assets/experience/224-payroll/screens/G23.png) |
| G07–G08、G15、G17、G20–G21、F19 | PM-APR-B 已领取后，09:11 请求停止，09:14 收到原渠道成功回执。另例原付 1,000、终止后银行退回 300。再核支付 7,000 更正为 6,800 | 停止请求后保留原占用，迟到成功只按原行和资金事件核销一次，重复通知查原流水，其他未知行仍待核。终止后退回只使净已付 700，按当前应付及占用判断后继。超付 200 由追收账户分配，员工归还 150 与下期合法非现金扣回 50 各记一次 | G15 给领取、停止、成功时序。G21 给 BK-TERM-7、RET-TERM-3。G07 区分两种收回。G17 另一例已收 250，仅在 F19 对 REC-021 明确认定用途后可返 50。G20 共享阻塞按 0101 和渠道移交原域 | 成立 | 支付/渠道负责人提供原行交易号、终态语义、退回及冲突证据。不同域共用账户时同一资金观察只归属一处 | 将“请求停止”变成“已有终止且发生退回”，G21 仍禁止重开原指令。G08 把非现金 RCV-015 排除在银行流水之外。[G07](../archive/assets/experience/224-payroll/screens/G07.png)、[G15](../archive/assets/experience/224-payroll/screens/G15.png)、[G17](../archive/assets/experience/224-payroll/screens/G17.png)、[G21](../archive/assets/experience/224-payroll/screens/G21.png) |
| G09–G14、G18–G19、G22 | 财务从成本 → 人工成本 → 财务衔接选成本来源，按原账簿、用途、币种分摊。独立 COST-021 为 100，四月已按 60/40 过账，五月开放，更正为 50/50 | M15 只认 M10 工资、M12 单位缴费、M13 单位福利的确切来源。分摊草稿 60＋35 欠 5，不能制证。JR-APR 已全部过账并关账后，五月以原成本、分摊和凭证为据，研发 −10、销售 +10，合计 0，四月原件可查。若外发状态未决须先查原请求 | G09 的 8,000＋1,500＋120 = 9,620。G10 可改比例、G14 可改借贷科目，G22 指明缺口。G11 仅 01 已过账，02、03 已接受仍待过账。G19 明示 JR-APR 全数确认和 CLOSE-APR 后，G12 才能确认后继期差额 | 逐行会计基准与后继调整成立 | 财务负责人确认允许的新会计期、账簿和科目，取得 ERP 行级回执。若另一个外部账套只回整单，按其实际交换能力验收，保留未决范围 | G18 的独立样例 JR-EX-06 中，01 不重办，02 退回修正后只办该行，03 先查原号。G13 未知时阻断最终关账。返回分摊或取消草稿不生成新凭证。[G10](../archive/assets/experience/224-payroll/screens/G10.png)、[G11](../archive/assets/experience/224-payroll/screens/G11.png)、[G12](../archive/assets/experience/224-payroll/screens/G12.png)、[G18](../archive/assets/experience/224-payroll/screens/G18.png)、[G19](../archive/assets/experience/224-payroll/screens/G19.png) |

**批结论**　框架性成立，业务办理可行性需修改方案。当前合同足以区分每笔可重办额度和会计期间。支付经办在 G06 登记核查仍缺决定性字段。二期可实施结算及成本守卫，银行、财务及 ERP 的原号查询、退回、重复和迟到回执需要受控渠道样本。三期奖金回查复用该路径。目前为原型走查。[本批逐页源稿](../archive/assets/experience/224-payroll/design/g-settlement.json)

## 9 上轮修图与参照的证据边界

用原先失败的动作重看同一成稿。A03 能录固定额、A11 能填停用日和原因，B06 可更正原决定、B07 恢复额带单位，C06 已有组成项和选版日期，D10 保留两岗实扣的不同去向，E07 可编辑分配额，F13 与 F24 分开社保与公积金回执，G04 将支付授权与所得确认锚点分列。再逐笔反查 E07 保存预占之后如何首次授予、F14 如何将同一回单的余款分给正确义务、G06 登记同额回函时怎样区分已付与未执行，原逐图通过的字段均不能回答。受评 PNG 摘要与七批初读时一致，首见与同版复验分别记在各表，原先已修项目沿用原轮次。[修图前后与跨章复验](224-payroll-prototype-rounds.md) · [逐页预期](../archive/assets/experience/224-payroll/design/checkpoints.json)

针对本轮问题，另在 Chromium 140 的 1440×900 桌面重新渲染 20 张图，逐张比对截图与受评 PNG 的 SHA-256，全部相同。留存了实画角色、可用按钮、可编辑字段和表头。例如 C03 全页可改用途、起日和两行比例，任职分配表没有组选择。E03 能冻结名单，E07 能保存预占，E10 只有查原申请和重办。F14 的画面有核销按钮、无金额或义务行输入。G06 可填回函依据和金额。其他页签的标题只能证明该入口被绘出，具体办理以图册实际给出的页面核对。[20 张问题相关画面的控件与截图摘要](data/224-payroll-business-review/controls.json)

本地 PeopleSoft HRMS 9.1 对照来自 CubeBox `2deaf9276086f68e07aaa0c2cf7f35025046a9ee` 的实机留存。此次核对 49 个组件的出处与全部 181 个图注。P01 GP_PYENT、P02 GP_PYGRP、P03 GP_ELIG_GROUP 有实体、组和资格配置详情，P20 SALARY_PLAN_TABLE、P21 SALARY_GRADE_TBL 有计划与薪级详情。P06 GP_RATE_CODE 的 K6CBS1 对应 CN RC BASE SALARY，样本勾选频率换算与缺项告警。P05 GP_EARNING 的 MONTH SALARY 在 2006-01-01 的定义采用此费率。P12 GP_PROCESS 的 CN PR PAYROLL 含 CN SE EARNINGS，P13 的 K6CHNPAY 运行类型进入 P15 的 K6CM06M01JANPAY 日历。另存的 GP_RSLT_CAL_RUN 结果显示 K6002 的该收入为 3,409.09，可查既有配置与结果。GP_PI_MNL_ERNDED 只到搜索页，GP_RUNCTL、GPCN_EFT_RNCTL 和税务报表运行控件仅见参数，GP_PMT_VIEW、GP_GL_MAP、GP_GL_VIEW 为留存详情。此次未在 PeopleSoft 新算工资、执行银行付款或过账。[组件、样本与观察深度](data/224-payroll-prototype-rounds/local-sources.json) · [图注复核](data/224-payroll-prototype-rounds/sources-final.json)

Oracle 官方 9.1 手册可核对工资组归支付实体、人员归组，以及区段进入处理清单、运行类型和日历的流程。P 仓合同按实际任职建计薪归属，同法人可有两套日历时仍须作出 §10.2 的项目裁决。9.2.055 手册提供建册、开放分配、装载已确认授予和关闭周期，以及分配资金的参照。222 决定本产品的预算锁定、未知恢复及逐行事务。福利手册支持按资格、员工与家属选择保障，M13 合同决定本产品的费用及理赔归属。[Oracle 工资组](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpy/htm/hgpy04.htm) · [人员归组](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hgpy/htm/hgpy05.htm) · [运行结构](https://docs.oracle.com/cd/E16071_01/hr91pbr0/eng/psbooks/hgpy/htm/hgpy16.htm) · [周期管理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-ecompensation-manager-desktop/understanding-cycle-administration.html) · [奖金资金](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-variable-compensation/understanding-variable-compensation-funding.html) · [福利资格与登记](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hbbn/htm/hbbn08.htm)

## 10 三条跨批业务链

<a id="shared-mapping"></a>

### 10.1 一次补配怎样接回四月原任职

2026-12-01 15:13:04（北京时间），经两个独立浏览器会话从「工资 → 工资核算 → 工资工作台」进入，再定位同一个四月工资期及 0 号主岗。在本树实际 `default` 环境（Web 4380 / API 8380 / DB 54370），管理员和查询者均看见以下两条缺项，分别见 2 个和 0 个“建立项目映射”。从来源读取两份指定修订，均返回 HTTP 200。相同的 PRO-M 组成项身份为 `92f2bb8c-56ef-465b-92f1-ab4f19170737`。现场记录含工资期、任职、信封、修订全号及已加载网页入口的摘要。此次只读。D25 的普通核算员另有试算职责，页面权限由原型推演，现场查询账号只证明其实际读权与按钮数。[本轮双角色与原件](data/224-payroll-business-review/4380.json) · [前轮相同样本](data/224-payroll-prototype-rounds/workbench.json) · [原工资期与任职](http://127.0.0.1:4380/payroll/workbench?period=9ae5e25f-7aa5-4cba-8f53-17e9b57fc43f&page=1&assignment=d016b15e-d76b-45fa-aa78-cecceffbd3cb)

| 顺序与角色 | 输入、原件及办理 | 可核对的结果与下一步 |
| --- | --- | --- |
| 1　HR／核算员，正常路径 | HR 在 B03 保存获权任职核定。规则事先齐全时，核算员在 D01 选工资期和任职试算，D06 能打开所用核定修订 | M09 拥有个人核定和交付，M10 持有共享映射、采用和试算。HR 完成本笔即可离开。现行基本工资正常路径有 223 实证。[B03](../archive/assets/experience/224-payroll/screens/B03.png)、[D01](../archive/assets/experience/224-payroll/screens/D01.png)、[D06](../archive/assets/experience/224-payroll/screens/D06.png)、[保存复验](223-basic-pay-save-retest.md) |
| 2　核算员定位现场缺项 | 最早未连续采用的是序号 1 CORRECT，原件 e81f5362… / 修订 22fd8d84…，有效段 [2026-11-30, 2027-01-01)。序号 2 ADJUST 的原件 c8ef897a… / 修订 051d1bc2… 于 2027-01-01 生效，四月截出的取数段为 [2027-04-01, 2027-05-01) | 两行分别检查前序与本期，两份原件共用稳定项。在当前界面按行看到两个入口，工资配置缺项归 M10。原型 D25 将日期和最早缺口并列，普通核算员可查获权依据、回名单办其他就绪任职。D02 的兼权人可进入共享定义，配置同事也可从 C01 进入。[D25](../archive/assets/experience/224-payroll/screens/D25.png)、[D02](../archive/assets/experience/224-payroll/screens/D02.png)、[C01](../archive/assets/experience/224-payroll/screens/C01.png)、[本期与前序的取数](../../internal/contexts/payroll/infra/postgres/desk.go) |
| 3　配置管理员预查、补配 | C21 选境内常规月薪、组及核对区间 2026-11-30 至 2027-04-30。C06 选 PRO-M 稳定组成项、持续基本工资、BASIC 及选版依据，核对带入的人民币元/月和自动采用的期数 1。只在该制度自 2026-11-30 已实际适用时从该日配置 | C23 的 MAP-PRO-01 同时覆盖前序和四月取数。只从一月或四月建规则，十一月前序仍缺。制度曾改则应据实分期，缺历史依据交回制度责任人。C19 单位冲突、C22 多重命中均阻断。取消不生成规则或采用。OPS-M 在 C21 有自己的 2026-09-01 起规则。[C06](../archive/assets/experience/224-payroll/screens/C06.png)、[C19](../archive/assets/experience/224-payroll/screens/C19.png)、[C21](../archive/assets/experience/224-payroll/screens/C21.png)、[C22](../archive/assets/experience/224-payroll/screens/C22.png)、[C23](../archive/assets/experience/224-payroll/screens/C23.png) |
| 4　M10 连续采用，核算员回原任务 | 经办人沿修复时带来的期和任职返回。D03 用原交付身份先续序号 1，再续序号 2，重到已成功序号查原回执。D28 重新检查原四月、原任职后发起试算 | 结果保留原核定修订和映射版本。相同客户、适用工资定义、组成项、用途、业务日且输入口径兼容的其他任职也可命中。同名异项、其他用途、未覆盖的定义或日期须各自检查。D28 的林禾和 D03 的 AW-022 是图册样本，4380 的两份原件另有其号。[D03](../archive/assets/experience/224-payroll/screens/D03.png)、[D28](../archive/assets/experience/224-payroll/screens/D28.png)、[连续接收合同](../specs/m10/221-award-delivery-adoption.md#delivery) |
| 5　配置管理员与追溯经办核历史 | C07 查实际引用规则的候选、封存结果及以前期间。对受影响未封存候选重算，已封存按其原采用和影响规则定是否建追溯案，后继更正见 D13–D15 | 生效日前或未实际采用该修订的结果保留原依据。已封存工资、旧试算、旧采用和原回执仍可查。4380 执行的是单一基本工资定义范围的读写实现。本轮未向持久库提交补配或试算，C21、C23、D28 的整条办理据图检查。[C07](../archive/assets/experience/224-payroll/screens/C07.png)、[D13](../archive/assets/experience/224-payroll/screens/D13.png)、[D15](../archive/assets/experience/224-payroll/screens/D15.png)、[一期映射实现](../../internal/contexts/payroll/infra/postgres/configuration.go) |

<a id="two-groups"></a>

### 10.2 同一法人、两组、两份任职，哪一天发多少钱

合成条件保持不变。甲法人为合法雇主，同一获权支付实体承担两岗人民币常规月薪。配置了自然日组 N（日历 N04，4 月 30 天，5 月 10 日支付）和工作日组 W（日历 W04，周一至周五无调休，4 月 22 天，5 月 15 日支付）。二者页面均可选同名常规月薪工资定义，假定该定义默认日历 N04。主岗甲0 整月 8,000 元/月。兼岗甲1 于 2027-04-21 起有效，2,200 元/月，本期至四月末共 10 个自然日、8 个工作日。两任职各只办一次 100% 的独立分配，期末到分舍入。希望甲0 随 N、甲1 随 W。

| 顺序 | 角色、页面与所需决定 | 结果、原件和传给下一步的依据 |
| --- | --- | --- |
| 1　建组和配置默认 | M10 配置管理员在 C02 选已有合法支付实体，维护组名、币种、频率、资格默认及生效日。C08 的资格组决定哪些工资项目适用。C13 处理清单决定计算顺序 | 同一法人、同一支付实体都不足以唯一确定 N 或 W。需要两份版本化组引用，以及算薪时采用哪个工资定义、哪套生效默认。C02 的甲公司月薪示例写工作日，C14 同名组样例写自然日，现稿没有说明日历能否覆盖默认及如何认定当时版本。[C02](../archive/assets/experience/224-payroll/screens/C02.png)、[C08](../archive/assets/experience/224-payroll/screens/C08.png)、[C13](../archive/assets/experience/224-payroll/screens/C13.png)、[C14](../archive/assets/experience/224-payroll/screens/C14.png) |
| 2　登记任职归属 | 具备计薪归属办理权的人在 C03 按 M04 实际任期指定生效日，主岗选择或按唯一规则取得 N，兼岗取得 W，各向对应计薪上下文分配 100%。选择限 X03 获权候选，保存带出来源、有效段、操作者及修订。无权时交获权同事，取消回原任职 | 合同的 PayrollMembership 固定任职、计薪上下文、工资定义和有效期。同任职、同用途按 PayrollAllocationSet 守卫总量。C03 的任职分配表目前仅能改比例，无法指定组或核对从哪份规则得组。C24 的 95% 守卫和 C21 的筛选都不能建立这笔关系。[C03](../archive/assets/experience/224-payroll/screens/C03.png)、[C21](../archive/assets/experience/224-payroll/screens/C21.png)、[C24](../archive/assets/experience/224-payroll/screens/C24.png)、[M10 对象身份](../architecture/target/modules/m10.md) |
| 3　建日历并核对覆盖 | 日历管理员在 C14 维护 N04、W04 的期间、运行类型、分母依据和支付日。C15 将两本日历纳入需要协调的日历组。核算员在 C21 分别过滤定义与工资组，核对两个任职、两个成员日历及待采用来源 | 日历上的默认与覆盖、所采版本及成员支付日都须可回查。C15 现在只见一个组支付日，若表示统一支付日须明确启用条件和与成员日期的关系。D09 缺 W04 时阻断需两本日历的完整事件，独立就绪对象仍可办理。D10 应能打开两岗各自的日历。[C14](../archive/assets/experience/224-payroll/screens/C14.png)、[C15](../archive/assets/experience/224-payroll/screens/C15.png)、[C21](../archive/assets/experience/224-payroll/screens/C21.png)、[D09](../archive/assets/experience/224-payroll/screens/D09.png)、[D10](../archive/assets/experience/224-payroll/screens/D10.png) |
| 4　计算两条可观察结果 | 核算员从工作台办四月。若甲1 采用 W04，2,200 × 8/22 = 800.00，5 月 15 日支付。若共用定义固定采用 N04，2,200 × 10/30 = 733.33，5 月 10 日支付 | 主岗两种均为 8,000.00。应计合计分别为 8,800.00 和 8,733.33。分母、行金额、预定支付日和采用的日历修订均是可验结果。资格组、同法人或两行百分比相同均不能消除 66.67 的差额。[C11](../archive/assets/experience/224-payroll/screens/C11.png)、[C20](../archive/assets/experience/224-payroll/screens/C20.png)、[取数和原精度](../specs/m10/221-award-delivery-adoption.md#valuation) |
| 5　扣缴、参缴及给付 | 在此样例另给有效登记。M11 取得同一人、同扣缴登记、税年和所得类，在相应政策及所得确认锚点下归集，本例税额零。M12 在同一社保账户、险种和所属期有一笔义务，主岗实扣 1,000、单位 1,500。另有独立公积金登记及义务，兼岗实扣 200、单位 200。两次个人扣收均有各自的预占、原工资和回执 | 采用 W 时主岗净 7,000、兼岗净 600、合计 7,600。若兼岗计入 N，兼岗净 533.33、合计 7,533.33。M14 依甲实体下两条净应付及授权各自给付。M12 社保应付 2,500、公积金应付 400 按不同账户核销。单位额进成本。单改任一扣缴登记时，M11 应按新的责任范围重评。组变化本身不选择税务登记、机构账户或收款卡。[F01](../archive/assets/experience/224-payroll/screens/F01.png)、[F04](../archive/assets/experience/224-payroll/screens/F04.png)、[F09](../archive/assets/experience/224-payroll/screens/F09.png)、[F14](../archive/assets/experience/224-payroll/screens/F14.png)、[F28](../archive/assets/experience/224-payroll/screens/F28.png)、[G02](../archive/assets/experience/224-payroll/screens/G02.png) |

**提请裁决的两种口径。** 甲把工资组作为可按日分给任职的业务对象，一个工资定义允许多组。按获权归属或唯一有据规则选 W 时，甲1 命中 W04、800.00 元。须补组身份、与定义的有效关系、组默认和具体日历的优先级，并在 C03 留存选择。乙把组作为工资定义的展示或预设，只以任职采用的工资定义决定日历。按本例已选共用定义的 N04，甲1 只有 733.33 元。要合法取得 W04，必须另立或选用明确对应 W04 的工资定义并登记到甲1。若同定义确有两个有效日历且无法唯一解析，须阻断并让授权人补定义或归属。两种都能解释当前单组图，选哪种会改变客户建档和工资。M10 产品负责人会同客户工资制度负责人裁决关系、基数、默认覆盖和有效日，X03 明确谁可办理，M11/M12 确认义务键。阻断的是多组归属、相关完整事件封存及其结算。单定义基本工资，以及已给定有效日历的分段算式，可独立实施或复验。[C02](../archive/assets/experience/224-payroll/screens/C02.png)、[C03](../archive/assets/experience/224-payroll/screens/C03.png)、[C14](../archive/assets/experience/224-payroll/screens/C14.png)、[C15](../archive/assets/experience/224-payroll/screens/C15.png)、[C21](../archive/assets/experience/224-payroll/screens/C21.png)、[工资定义与归属合同](../architecture/target/modules/m10.md)

<a id="retro-chain"></a>

### 10.3 同一原工资期连续更正，直至工资单、资金和关账成本

合成四月只有一人、一份实际任职、一项薪资责任、一种币种、一条固定结果系列。原四月已封存 10,000，已发布工资单第 0 版，费用已过到四月且四月已关账。本例工资项目均为企业工资费用，税、缴费、其他扣款均为零，故各分支的净工资和工资费用恰等于毛薪。每次均保留 M09 来源修订、M10 原所属期、项目与历次确认全量。五月为获准开放的会计期。原始确认记作 V0，后继编号只表示本例确认顺序。以下各行按同一分支从上往下查。[221 连续更正与验收](../specs/m10/221-award-delivery-adoption.md#m10-ac-004) · [稳定项目与确认基准](../architecture/target/10-ddd-and-state-contracts.md#24-工资配置影响规则与连续更正)

| 办理人、原件及动作 | 甲　首笔 10,500 已确认 | 乙　首笔 10,500 仅待办 |
| --- | --- | --- |
| HR 更正并保留原决定。追溯经办从 D13 打开原封存系列，D15 用原输入重演、按新适用来源重评 | 首次 V1 与 V0 比较 10,500 − 10,000 = +500。最终 V2 引用 V1，10,300 − 10,500 = −200。两笔有各自确认人与依据，累计 +300 | 10,500 只有待办及候选依据。最终直接确认 10,300，与 V0 比较只产生 +300。这一笔成为 V1。待办的失效或取消留痕，原封存仍为 10,000。[D13](../archive/assets/experience/224-payroll/screens/D13.png)、[D14](../archive/assets/experience/224-payroll/screens/D14.png)、[D15](../archive/assets/experience/224-payroll/screens/D15.png)、[D20](../archive/assets/experience/224-payroll/screens/D20.png) |
| 具备确认权的工资核算员核对依据和进度，确认更正或按案办理补发 | 两案并发争同一前版时，后到者按最新已确认全量重评。已确认 +500 若已有后继 −200，补发先核剩余额与已履行情况 | 待办无确认原件，不占据结果基准。取消待办不生成冲销 −500。D16 的单发须据已确认差额、原工资期、获权运行类型、实际补发日历和支付日办理。缺历史引擎按 D27 只解释留存原件，重演待补资源。[D16](../archive/assets/experience/224-payroll/screens/D16.png)、[D20](../archive/assets/experience/224-payroll/screens/D20.png)、[D27](../archive/assets/experience/224-payroll/screens/D27.png) |
| 工资单经办在 D17 控制发布，M20 按可见时刻和本人现权提供 D18 | 若 V1、V2 先后替代发布，经办可查 10,000 → 10,500 → 10,300 及各版可见时刻。若仅发布最终版，保留 V1 的核算原件及实际发生的两份发布 | 从 10,000 直接替代发布 10,300。10,500 没有可发布确认件。原单在替代生效前仍按原发布可见，之后员工旧链接关闭，经办从 D22 查旧版、替代件和原所属期。[D17](../archive/assets/experience/224-payroll/screens/D17.png)、[D18](../archive/assets/experience/224-payroll/screens/D18.png)、[D22](../archive/assets/experience/224-payroll/screens/D22.png)、[D30](../archive/assets/experience/224-payroll/screens/D30.png) |
| 结算经办在 G01、G03、G23 按原应付采用至最新确认版本，查领取、在途和实际流水 | 未付款且未占用时最终净应付 10,300。若已到员工账户 10,500，则待追收 200。若实际仅付原单 10,000，当前只余应付 300。每笔原差额均可查 | 未付款且未占用时应付 10,300。已付 10,000 时仅余 300。任一分支有未知行时继续原占用，G06 查原号。已冻结旧载荷先依实际状态停领、核实或撤销并重新授权，旧授权不得用于变动后的载荷。申请、已确认应付和银行资金事实分开查。[G01](../archive/assets/experience/224-payroll/screens/G01.png)、[G03](../archive/assets/experience/224-payroll/screens/G03.png)、[G06](../archive/assets/experience/224-payroll/screens/G06.png)、[G07](../archive/assets/experience/224-payroll/screens/G07.png)、[G16](../archive/assets/experience/224-payroll/screens/G16.png)、[G23](../archive/assets/experience/224-payroll/screens/G23.png) |
| 财务从 G09 打开原四月工资成本及过账凭证，在 G12 选择允许的开放期，查 G11 行回执 | 若两笔进入五月，按两份唯一工资变动确认 +500 和 −200，五月净 +300。若分别在允许的两个开放期确认，各保留本期差额。追收或补款到账不再产生一笔工资费用 | 五月只确认与最终 V1 对应的 +300。两分支四月原凭证和关账记录仍为 10,000。从后继分录能查回原系列、工资项目、分摊及凭证行。ERP 仅接受或仍未知的行继续原号核对。[G09](../archive/assets/experience/224-payroll/screens/G09.png)、[G11](../archive/assets/experience/224-payroll/screens/G11.png)、[G12](../archive/assets/experience/224-payroll/screens/G12.png)、[G18](../archive/assets/experience/224-payroll/screens/G18.png)、[G19](../archive/assets/experience/224-payroll/screens/G19.png) |

**再改一个条件。** 在已确认 10,300 的同一系列，原全量为 BASIC 8,000 ＋ ALLOW 2,300，新全量为 BASIC 8,200 ＋ ALLOW 2,100。预期两行稳定项目差额分别 +200、−200，要各固化 M09 来源、M10 映射及所用前后修订，保存新全量及未改变的资金合计。若两项适用相同税费待遇且两个工资费用科目各异，净应付差额 0，银行无新增给付，五月两科目分别 +200 和 −200，四月原行保留。工资单经办可发布行明细已变化的替代件，员工看到的两项金额与旧版不同。若改成不同税费分类，M11、M12 按各自规则重评，再决定净薪、义务和成本。D14、D20、D29 当前只给毛薪层级的比较，确认更正的核算员不能沿两行点回新旧来源。复验时用同一案例要求核算员见两行、工资单见两行、财务按两科目与原凭证勾稽，资金经办见零新增。这项有确定验收答案，可直接补办理页。[D14](../archive/assets/experience/224-payroll/screens/D14.png)、[D20](../archive/assets/experience/224-payroll/screens/D20.png)、[D29](../archive/assets/experience/224-payroll/screens/D29.png)、[D22](../archive/assets/experience/224-payroll/screens/D22.png)、[G12](../archive/assets/experience/224-payroll/screens/G12.png)、[工资更正合同](../specs/m10/221-award-delivery-adoption.md#correction)

<a id="overall"></a>

## 11 总结、实施条件与产品实证

**整体的框架性和业务办理可行性均为“需修改方案”。** 个人工资按实际任职和日期连续、共享项按用途和日期采用、更正按上一确认全量逐项求差、支付按原行核销、成本按原来源接续，均能推导所审变体。尚不能推导的是同法人有两本日历时一份任职究竟使用哪一本。按既有合同已有答案的事项也有页面断点，集中在条件与基准成员维护、差额明细、奖金首次授予、机构回单归单和付款终态登记。

| 批次 | 框架性 | 业务办理可行性 | 结论成立的范围及下次复验入口 |
| --- | --- | --- | --- |
| [A 制度与薪标](#batch-a) | 在明确边界内成立 | 需修改方案 | 同一薪标在两计划的未来调整和原件查回成立。二期管理员要能单改允许组法人、组成员和推荐顺序。 |
| [B 任职定薪与待遇](#batch-b) | 成立 | 在明确边界内成立 | 两岗和再聘各自取薪，插入再撤去只恢复到下一独立决定之前。基本工资已有实证。首次定薪图需串回同一人，其他待遇等制度和工时。 |
| [C 工资规则与日历](#batch-c) | 需修改方案 | 需修改方案 | 单定义映射及缺项处置可解释。同法人两组的成员身份、定义和日历优先顺序要裁决。见[两组对照](#two-groups)。 |
| [D 核算、追溯与工资单](#batch-d) | 在明确边界内成立 | 需修改方案 | 确认基准、工资单替代和资金状态可推导。互抵项目、补发日历和一次性发薪任职要补办理依据。见[两次更正](#retro-chain)。 |
| [E 调薪与奖金周期](#batch-e) | 在明确边界内成立 | 需修改方案 | 限额、预占、消费与逐行恢复成立。制度须指定唯一发薪任职或其选定办法，页面要能从工作表首次确认奖金。 |
| [F 税务、参缴与福利](#batch-f) | 在明确边界内成立 | 需修改方案 | 在给定扣缴登记、参缴登记、义务和政策时可推导实扣与实缴。核销余款与退款要落到具体账户、义务及原分配。 |
| [G 付款、人工成本与财务](#batch-g) | 成立 | 需修改方案 | 已付、在途、追收、成本及已关账差额各有独立原件。登记银行原号的核查结论时要能区分已执行、明确未执行和仍未知。 |

### 11.1 六类风险及验证责任

| 业务后果 | 本轮能确定的风险或守卫 | 下一次必须看到的结果及责任人 |
| --- | --- | --- |
| 错薪 | 同法人双组能算出相差 66.67 元、相差五天的两种结果。D29 只看总额会漏掉两个项目各 200 元的变化 | M10 产品负责人裁决归组，页面给出所选组、定义、日历版本和分母。核算员在 D14/D20/D29 逐项查来源，D16 见目标日历，M11/M12 复核分类变化。[两组样例](#two-groups) · [互抵样例](#retro-chain) |
| 重复扣收或支付 | 一人两岗共用社保义务只能实扣一次，F14 缺回款分配对象。G05 已付 5,600、未知 1,400 均不可再发，G06 同额回函仍缺查证结论 | M12 核同一预占只消费一次、退款只冲原分配。M14 用两种同额相反回函和停止后迟到成功验按行处置，明确未执行后也须重核当前应付和授权。一次性奖金由 M10 双会话最多消费一笔。[F14](../archive/assets/experience/224-payroll/screens/F14.png)、[F28](../archive/assets/experience/224-payroll/screens/F28.png)、[G06](../archive/assets/experience/224-payroll/screens/G06.png)、[G15](../archive/assets/experience/224-payroll/screens/G15.png)、[D21](../archive/assets/experience/224-payroll/screens/D21.png) |
| 历史被覆盖 | B 的插入、纠错、撤去能保住四月后继。D15、D27 区分按原资源重演与按新规则重算。四月已关账仍需后继分录 | M09 用 218 的旧原件作历史回归。M10、M15 在真实封存/结账候选上验两条确认分支，旧工资、旧单、旧凭证按现权查回，旧引擎缺失时如实提示。[218 历史回归](218-assignment-pay-policy-periods.md) · [D27](../archive/assets/experience/224-payroll/screens/D27.png)、[G12](../archive/assets/experience/224-payroll/screens/G12.png)、[G19](../archive/assets/experience/224-payroll/screens/G19.png) |
| 越权 | 4380 查询者在同一任职实际可看两个缺项，配置按钮为 0。B22 区分个人金额与来源权限，D30 关闭已替代的员工旧链接 | X03 及各域对提交、原号、原件和返回后的每次读取核现权。二三期用不同管理范围和办理中撤权的两会话验 C03 归组、E10 授予、G04/G06 核准及查证。员工旧链接与经办审计原件分权复核。[本轮角色记录](data/224-payroll-business-review/4380.json) · [B22](../archive/assets/experience/224-payroll/screens/B22.png)、[D30](../archive/assets/experience/224-payroll/screens/D30.png)、[G04](../archive/assets/experience/224-payroll/screens/G04.png) |
| 重复入账 | 封存、到账、机构核销和 ERP 已接受有不同凭据。G18 一行已过账、一行退回、一行未知，不能重办整单。福利供应商到账也不会再确认一笔单位费用 | M10/M12/M13 各自只发布自己的工资、单位缴费、福利费用，M15 按唯一成本来源和外部行回执处理。验五月 +200/−200 两个科目，双发同一回执只核销一次，原关账期的行数与金额可复核。[F25](../archive/assets/experience/224-payroll/screens/F25.png)、[G09](../archive/assets/experience/224-payroll/screens/G09.png)、[G12](../archive/assets/experience/224-payroll/screens/G12.png)、[G18](../archive/assets/experience/224-payroll/screens/G18.png) |
| 同一事实出现两个权威来源 | 正常奖金发薪任期归 M09，E03 只给既定结果，D05 又把发薪任职列为可选、可保存的字段。共享项目映射归 M10，4380 两个补救入口指向同一组成项 | M09 与制度负责人给出取任期依据或让获权人在授予前选择。M10 应用原授予，改派要有原授予修订及消费、资金进度。共享配置从 C01/C06 或 D02 到同一份规则，核对两次来源都采用该规则，各自仍能查到原件。[E03](../archive/assets/experience/224-payroll/screens/E03.png)、[D05](../archive/assets/experience/224-payroll/screens/D05.png)、[D21](../archive/assets/experience/224-payroll/screens/D21.png)、[共享映射实查](#shared-mapping) |

### 11.2 按 223 阶段处置

| 产品阶段与涉及批次 | 可进入实施或复用的范围 | 尚缺什么、谁提供、怎样证明 |
| --- | --- | --- |
| 一　基本工资试算，A、B、C、D 的一期切片 | 复用现行月薪与年薪核定、下发、连续采用与单日历试算。新图的事前映射维护、覆盖预查及返回恢复可按 221 实施 | M10 配置与体验维护者用 [4380 同一原件](#shared-mapping) 的合成副本验普通核算员、兼权人、配置同事三条入口，取消、改配、再检查均回原期原岗。已有一期出口与新图覆盖范围分别记账。 |
| 二　复杂待遇、多任职、核算及结算，A–D、F、G | 可实施已定的待遇起止、按项计算、计薪集合守卫、历史结果、税费义务、应付及成本唯一来源。M13 福利属相邻目标，有客户保障制度时另验 | 多组部分先由 M10 和工资负责人完成 §10.2 裁决。制度负责人给随标、兼岗及基准，M04/M07/M08 给有效任期和确认工时/缺勤，X02/X03 给适用与现权。M11/M12 给有期间的政策、主体和账户。M14/财务给可查原号的银行与 ERP 逐行受理、执行、拒绝、未知及退回样本。用 §10.3 同一候选验封存并发、故障全回滚、旧采用、替代工资单与开放期分录。[阶段二出口](../plans/223-compensation-payroll-roadmap.md#stage-two) |
| 三　完整奖金周期，E、D05/D21 及 F/G 履行 | 名单冻结、分配和并发预算可按 222 设计实施，逐行授予和失败恢复有确定验收预期 | M09 与客户周期负责人给资格、取数日、基准、预算硬上限或预警、唯一发薪任期和调整办法。M04/M17 给实际任期及已确认绩效。补 E07→首次确认→E10 的路径，再用二期已验工资、支付能力从工资单查回名单、授予、预算、一次消费及实际到账。周期调薪启用时补制度个案。[阶段三出口](../plans/223-compensation-payroll-roadmap.md#stage-three) |

### 11.3 哪些有产品验收记录

| 产品基线与正常入口 | 已有记录支持的范围 |
| --- | --- |
| 210 联验从 `fe164d0` 起，默认环境留数版本 `1b3a61a`。设置 → 薪酬配置 → 职级薪酬标准／计划 | 两计划共用月薪带、年标独立、单项津贴、同日更正、取消和重启后按原号查询。[联验](210-compensation-i3.md) · [4380 实页留数](210-compensation-default-port.md) |
| 214 复验 `9586806`、217 `d770908`、218 `f4f1408`。人员 → 人员名录 → 实际任期 → 薪酬、219 基线 `004a0fc`、受测树 `790e0ee`，同任期 → 变更日志 | 个人月薪和年额、主兼岗与权限、跨单位撤去、原件、同一核定内制度分期和统一历史入口。各报告分别给出真实 HTTP、PostgreSQL、浏览器或 4380 原件的覆盖。[214 月薪](214-assignment-base-pay-implementation.md) · [217 年薪](217-assignment-pay-implementation.md) · [218 分期](218-assignment-pay-policy-periods.md) · [219 日志](219-personnel-change-log-implementation-retest.md) |
| 223 基线 `7c9c009`，一次保存实现 `082e6e1`，工资工作台整改归入 `745fb7e`。人员名录保存个人核定 → 工资 → 工资核算 → 工资工作台 → 获权任职及其原件 | 单日历的月薪 2,500.00、年薪 5,555.56 是两份独立试算，实库及浏览器记录覆盖连续采用、乱序、重复、撤去、原号查回、权限和名单返回。本轮只读复查的是另一份有映射缺口的主岗，网页入口 SHA-256 与原 4380 清单相同。[一期实库](223-basic-pay-trial.md) · [保存复验](223-basic-pay-save-retest.md) · [工作台与 4380](223-payroll-workbench-list.md) · [本轮原件](data/224-payroll-business-review/4380.json) |

本轮运行 `python3 -B docs/verification/data/224-payroll-business-review/check_examples.py -v`，复核留存两份映射来源、两本日历的真实天数和净额、两条确认分支及同额逐项变化，四项通过。产品开发可在真实 Go、数据库、同构建桌面及原生 200% 浏览器中复用这些独立预期。阶段二、三在 223 仍未开始，正式工资单、税费、机构实缴、支付、过账和完整奖金周期在本轮均到桌面推演。224 保持设计草稿，记录为 Codex 要求修改。本次未取得业务负责人签收。4380 继续由本树保留供验收，复查点为用户验收结束或下次更新。[本轮可运行的验收算例](data/224-payroll-business-review/check_examples.py) · [223 进度](../plans/223-compensation-payroll-roadmap.md) · [224 的原设计评审记录](224-payroll-prototype-rounds.md)

交付前在仓根执行 `make docs` 和 `git diff --check`，文档检查与差异格式通过。图包核对、33 组跨页复算和 49 个组件图注复核均按本仓脚本重跑。20 张重点原型的桌面重新渲染见 §9。[图包核对脚本](../archive/assets/experience/224-payroll/design/verify-package.py) · [跨页复算脚本](../archive/assets/experience/224-payroll/design/reconcile-samples.py) · [图注核对脚本](../archive/assets/experience/224-payroll/design/verify-source-links.py)
