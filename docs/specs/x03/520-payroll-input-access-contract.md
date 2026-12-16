# CHNHCM-520 计薪输入、来源与工资结果授权技术合同

方案独评已通过。适用 [321 第 2 批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batches) 的 [#160](https://github.com/jacksonlee411/CHNHCM-P/issues/160)，现行实现核对基线为 `main@a710b2c6`，联合合同使用 `main@fdd472e3` 的 [322](../m10/322-payroll-input-batch2-business-scenarios.md)／[323](../m10/323-payroll-input-batch2-integration-contract.md)，对应 [032 §7](032-cross-module-responsibility-scope-matrix.md#x03-payroll-input-batch2)。不更换 [519 第 1 批读、试算与撤权](519-payroll-group-access-contract.md)。未接线和实测时不得用目录动作证明数据权限。[逐轮证据](../../verification/520-payroll-input-access.md)

<a id="x03-input-current-and-ownership"></a>

## 1 当前缺项与模块接入

本节对应 [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012) 至 [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015)。

| 当前事实 | 本批处理与唯一执行者 |
| --- | --- |
| X03 管理目录已有 `payroll.configure`（现行期与项目映射）、具名组 `payroll.read`、`run`、`seal` 和 `publish`。尚无一次输入及新规则的独立范围与字段规则，现行 Go 通用工资校验只容工资金额读权与空的写集合 | F 扩充动作目录、范围候选、角色与字段发布、实际授予和委派上限校验。使用安全管理当前菜单、同一角色／范围／字段及审计存储。候选使用服务端动作目录，字段与范围补中文显示及正反例。不通过原 `payroll.configure`、试算或金额读取授予新动作。 |
| M10 工作台用实际任职、个人基本工资读、具名 `PayrollAttribution` 等前置，老入口不能让无工资金额权限的录入人打开一次输入 | C 持有规则、日历、组成项、实际归属、一次输入、修订、采用和回执。一次输入菜单、查找、命令与结果页能力分开；C 以同一事务解析并锁定真实对象，调用 F 后再写入。A 消费 C 已裁剪的字段、行为和返回上下文。 |
| `PaySourceRead` 只覆盖薪酬计划、职级薪标、职级。Worktime GET 当前先试确认动作，再可回退到 `payroll.read` 和 `payrollTimeRead`；其 `Publications.Current/Original` 是源事实内部读取，不是用户鉴权 | E 持有出勤／缺勤确认与福利扣费，组合根按 E 源入口方案接现权。对本批 Worktime 现行同一确认量的 GET（含原修订）替换工资授权回退，避免页面隐藏后仍可通过旧 API 读取。原确认经办要求的权限、M04 任职及 M10 内部采用保持；新独立读角色回归原件。税费、参缴和既有 319 制度读口不在此替换中。 |
| 安全管理的 `payroll_member` 候选从 M10 `membership_period` 取数，M04 通用目录只列岗位。只授一份未归工资组的真实任职不能走前者 | F 加仅供本批来源动作的独立任职范围 `payroll_source_assignment`。M04 通过公开的任职候选和按 ID 核实口提供真实任职、所在企业与必要识别字段；组合根接 X03。来源范围不要求已经归工资组，不让 X03 读 M04/M10 私表。 |
| M13 首个个人扣费事实由 E 建立，不能把工资行、付款人或日历当作其可读来源 | E 已定 411／412：参与按人，每笔确认的个人费用必须明示唯一给薪任职及其来源修订。传人员作一致性检查，不作读权兜底；C 持有采用，工资读取另按归属。F 不创建费用事实，不读 E/C 的私表。[E 的身份与接线](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7627720089) |

[X03 动作目录](../../../internal/contexts/access/application/management.go) · [X03 权限匹配](../../../internal/contexts/access/infra/postgres/access.go) · [现有 Worktime 原件 HTTP](../../../internal/bootstrap/worktime.go) · [Worktime 公开采用](../../../internal/contexts/worktime/public/publication.go) · [现有制度来源读](../../../internal/contexts/access/public/pay_source.go)

治理须同时满足 Go 和 DB。当前 `access.check_binding` 的 trigger 经 00058 调用 `access.valid_permission`，既有 00080、00114、00120 分别承接具名范围及后继动作。F 在方案通过、按全局登记簿取得编号后，用新增 goose 迁移增列 `scope_kind` 允许值并扩展该函数。新范围和动作使用闭合的允许组合，旧动作委托上一版，不改已交付迁移、不批改原授予。同步 upgrader 对明确约束的识别。SQL 校验动作、字段和范围形状；具体任职存在、企业、业务版本和委派语义由同事务的公开业务口与 X03 实查。应用启动前由正式 upgrader 完成依赖。验证旧授予、回执和已有的允许组合保留，伪造作用域类型或无效动作／字段的绑定拒绝。F 的提供方候选不提前切 E/C 的业务路由。[现行绑定校验](../../../db/migrations/00058_access_grant_versions.sql) · [计薪归属校验](../../../db/migrations/00080_payroll_attribution_scope.sql) · [现行来源校验](../../../db/migrations/00120_access_pay_source_object_scope.sql) · [全局迁移登记](../../../db/migrations/README.md)

<a id="x03-input-intents"></a>

## 2 Go 判定、发放和最小字段

对应 [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012)、[X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) 及 [X03-BR-014](032-cross-module-responsibility-scope-matrix.md#x03-br-014)。候选在 `internal/contexts/access/public` 包发布下列应用函数，不扩展 `Guard` 接口或复制角色合并算法。函数最终调用同一个 `Guard.Decide`。新动作和事实类型须同时匹配，拒绝用通用 `payroll-target`、空事实或旧的企业权限绕过。

| 角色动作 | 公开 Go 候选和提供方 | 发放范围及最小字段 |
| --- | --- | --- |
| `payroll.rule.read`、`payroll.rule.maintain` | `PayrollRuleAccess(ctx, guard, action, fact PayrollRuleFact, changedFields []string) (Decision, error)`。M10 提供实例、企业、实际规则修订、日期范围和原新配置共同影响的归属段。 | 复用 `PayrollScope`。规则内容是同一份不可拆开授予的 `payrollRule`，读保留范围所需的识别字段；采用者、计算结果和原工资不在其中。不把内容的子项当成可独立授予。 |
| 计薪规则导航 | `PayrollRuleEntry(ctx, guard, enterpriseID) (bool, error)` 从同一会话现权判断是否有具名 `payroll.rule.read`，供「工资 → 计薪规则」挂载。今日候选为空仍可进入换日。 | 仅布尔。实际规则定义、确切原件和动作由各服务入口继续判定。 |
| 工资定义选择与真实规则空态 | `PayrollRuleDefinitionReadAccess(ctx, guard, target PayrollRuleDefinitionTarget) (bool, error)`。M10 提供实例、企业、稳定定义、所选业务日及当天全部实际组段，含无当前成员的组。已有规则按确切原件及实际适用段读取。 | 每个真实组须具规则读及 `payrollRule`。X03 返布尔，M10 对获权定义提供 `definitionId/code/name` 并按裁后集合计数。 |
| 首次规则维护预览 | `PayrollRuleCreatePreviewAccess(ctx, guard, target PayrollRuleCreateTarget) (bool, error)`。M10 依最终拟起日推得作用区间并取所有实际组段，含期间换主体的同一稳定组。 | 每组段分别具当前规则读和维护，字段为 `payrollRule`。仅返布尔。正式写入重新求实际目标和原新范围。 [实施前独评固定合同](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7640174055) |
| 付款主体资格开关的缺省读 | `PayrollPayerEligibilityDefaultAccess(ctx, guard, target PayrollPayerEligibilityDefaultTarget) (bool, error)`。M10 提供实例、企业、实际付款主体、所选业务日以及当日完整的付款主体、工资定义、组及有效日期。每个实际组号在该日对应一项有效归属。 | 每一实际组均需现行 `payroll.rule.read` 与 `payrollRule`。判定只返可读结论。真实的默认关闭由 M10 在同一事务确认查无设置后返回。已存设置按实际号和修订走 `PayrollRuleAccess`。 |
| `payroll.input.read`、`payroll.input.submit`、`payroll.input.correct`、`payroll.input.withdraw` | `PayrollInputAccess(ctx, guard, action, fact PayrollInputFact, changedFields []string) (Decision, error)`。M10 提供实例、企业、精确任职、工资期、成员日历及修订、元素、适用区间、处理指令和全部真实归属段。已存在的事实带输入号、原修订及原范围。 | 复用具名组作用域。候选可改字段为 `inputOperation`、`inputAmount`、`quantity`、`inputUnit`、`inputRate`。由 M10 决定目标可否更改。允许移动时，实际变化的任职／期／日历／元素／适用段由定位字段 `inputTarget` 授权，另按原新归属双判。没有定位字段写权不影响用未改的原值定位。处理指令是附加、覆盖、按实例算零或停止处理，不等于送交、更正或撤行动作。`amount` 不属于输入。撤行不改字段，单列动作。 |
| 一次输入首次送交的完整字段候选 | `PayrollInputCandidateSubmitAccess(ctx, guard, instanceID, enterpriseID, target PayrollInputTarget, fields []string) (Decision, error)`。M10 交已解析的目标、各实际影响段及一种经其校验合法的完整录入形状。各段使用选定的同一工资期、成员日历号和确切修订。 | 每一实际组均需独立的 `payroll.input.read` 和一份覆盖整个形状的 `payroll.input.submit`。形状须含 `inputOperation`，其余字段限 `inputAmount`、`inputRate`、`quantity`、`inputUnit`，各键唯一。许可只返可办理和这一完整形状的 `WriteFields`。缺任一组权限时无可写字段。 |
| 已确认出勤、无薪缺勤量及已确认个人扣费来源读 | `PayrollOriginEntry(ctx, guard, action, target PayrollOriginTarget) (Decision, error)` 核 M04 已解析的岗、月和源种类可否在该目标查询；同事务内也用它核同一目标能否读真正的空态，不授任何源原件字段。`PayrollOriginAccess(ctx, guard, action, fact PayrollOriginFact, changedFields []string) (Decision, error)` 判存在的具体事实。E 供实例、企业、实际任职及任职修订、人员、对象、种类、业务日／期和源修订。Worktime 原键是任职、月、类型，确切原号另核修订。M13 带个人费用键、源修订、给薪任职及其修订、所属期和个人实扣用途。 | `worktime.attendance.read`、`worktime.absence.read` 必须授 `quantity`（量和单位），可另授权 `workDates` 及 `sourceAudit`，不能只授日期来反推无权数量。`benefits.deduction.read` 至少授 `deductionAmount`（个人金额和币种）。这些动作只配 `payroll_source_assignment` 或显式授同类型动作的来源企业范围，不按同人另一岗、工资组或参与授权兜底。M09 制度仍用 `PaySourceRead`。 |
| 源端确认、更正与撤回 | E 在来源事务解析真实任职、期和原版本。Worktime 确认与更正继续用旧 `worktime.attendance`／`worktime.absence`，保持原企业及 `quantity` 前置。新撤回及 M13 命令用 `PayrollOriginAccess` 和不可混用的动作事实。首次确认判已解析的候选及有效参与，不伪造已保存修订；更正或撤回必须核确切原件与修订。 | 候选为 `worktime.attendance.withdraw`、`worktime.absence.withdraw` 及 `benefits.deduction.confirm/correct/withdraw`。撤回不写数量或金额，M13 确认／更正须覆 `deductionAmount` 写字段。源类型、实际对象、动作各授。读取权和 M10 撤行不授源端撤回。E 将实际编码及字段回 #160，未接入不声称已支持。 |
| 工资金额、原行及试算 | 原 `Intent{Kind:"payroll-target", Attribution:&actual, ...}`，保持 519。C 建立来源检查与结果检查的交集，不用 `payroll.read` 或 `run` 去取替代来源字段。 | 原有 `payroll.read`＋`amount` 和试算 `payroll.run` 各自发放。金额是获权结果，不是输入字段、原来源成本或费率。无来源权时不用比较结果、选择器、标签、隐藏字段或可还原数量的派生细节兜底。 |

目标 ID、日期或期来自服务端业务查询，浏览器提供的标识仅定位。空归属、重复／不相容的目标标识、无效客户或企业、用途或源事实不符时拒绝。原件由原修订定位，业务日决定读哪份事实，授权时刻取当前请求。当前来源 GET 在同一事务按实际岗月种类先重新核目标现权，再查 `Current`。确认该目标获权且 `Current` 确实为空，才回「未确认」；有记录时再用该真实事实核其源版本和字段。精确原件、回执及工资引用一律按实际源版本判，不能沿用界面能力、空态许可或对另一原号的许可。错原号、同月另一类、无权与未确认各依实际入口语义处理。M10 导航从显式的 `payroll.input.read` 判断入口候选，实际对象和字段仍逐条判定；办理动作不附送输入读。

在「安全管理」发布、发放和委派时，`payroll_source_assignment` 绑定 M04 稳定任职号。选项只回姓名、人员编号、主兼岗记录号及该稳定任职标识，不回部门、任期、人员内部号或源修订。同一人离职后再聘会有两条 0 号主岗，主岗号不能充当任职身份。每份获管任职均显示其稳定标识，亦可按完整标识精确查找；角色详情和授予、撤销复用这个标识，不以标签暗示另一份无权候选。由本实例 M04 的任职候选与现行任职查证口供给和锁定任职归属，查询前应用管理员原有管理范围，先裁后计数。保存新的作用域、发放或委派均在同一管理事务复核同一个受覆盖的真实企业、任职和必要修订。直接交另岗 ID、跨企业或超出委派的任职不能凭旧候选通过。授予与委派固定所选角色配置，并贯穿其实际期间保留原任职。已有授予或委派后安排改岗，或者先排了另岗未来版再发穿过切点的授权，都要拒绝，不能随角色排期转岗或扩大到企业。实际改岗另建角色或按不跨界的期限发放。运行中即使遇到不一致记录，守卫也不采用换岗后的授权或委派。委派限同一有效上限覆盖角色、动作、字段、该任职与有效期，字段权限不能拼接。只在明确要求企业范围时另授相应源动作。正常来源页面保持 M04 任职识别，不附赠 M09 金额或工资权。已获权历史按真实原件判定，不在失效的当前事实里找替代。不向现有角色自动加新动作或字段。[现有工资候选](../../../internal/contexts/payroll/infra/postgres/management_targets.go) · [M04 任职候选基础](../../../internal/contexts/staffing/infra/postgres/query_terms.go) · [M04 再聘对象](../m04/506-job-information-records.md#m04-scn-003) · [实际授予的读取约束](../../../db/queries/access/queries.sql)

一次请求中的多组对象，对实际每组分别检查，各组返回字段取交集，不能用一个组的字段补足另一个组。每组完整写字段必须由同一份有效授予覆盖，不能把仅可写量与仅可写值的两份授予拼成一条命令。一次输入的送、改、撤还独立要求该组的输入读权，办理判定自身不披露任何字段；需要回显原值和结果时另调用读取。采用不同读写字段策略分开发放，不从工资动作附赠输入或来源。M10 对照原值解析真实变更，不能采用浏览器自报的变更清单。原号历史读取按原范围和查阅时现权，候选预览不能用来读旧记录。业务判定与权限分开。[Go 公共合同](../../../internal/contexts/access/public/payroll_access.go)

| M10 解析范围的顺序 | 判定边界 |
| --- | --- |
| 先确认定位 | 工资期限定记录所属期，目标成员日历 ID 与采用时实际修订限定哪本日历。用 M10 持有的任职与实际在岗、组份额和日历有效段逐段交集，再核元素和输入指令。只改支付日不是切换目标日历、所属期或归属。两本同月日历不能互换。用于授权的每份事实含实际组、成员日历、修订及有效区间，不能简化成请求的某一天或仅看第一组。 |
| 再确认影响 | 缺结束日按 C 解析的目标日历范围处理，不代表其他日历获权。C 先判可办理的目标及适用区间，解析覆盖所针对的确切常规实例。其许可的跨段或跨目标命令先列明实际日历、实例及全部受影响组（含没有工资行的有效段）；不能把业务不成立的参数当授权反例。更正与撤行核原修订和当次实际作用的原新范围。同范围覆盖 300、停止无行、撤止恢复 300 单独按 322／323 验证，由 C 实施规则、F 验实际作用范围。 |
| 配置向下追引用 | 新建规则至少明确一个具体适用归属。公共规则变更由 C 追到直接、间接引用该版本的处理列表和原／新日期段内受影响组；读策略独立。未获 B 权不能修改覆盖 B 的规则，即使 B 尚无已算金额。新组以后采用同一规则时核新采用的真实组，不能从先前配置发布者的 A 权继承。已有明确旧采用保持原版本。 |

[现行逐段查归属](../../../internal/contexts/payroll/infra/postgres/attribution.go) · [221 日历、计薪归属与采用](../m10/221-award-delivery-adoption.md#pay-groups) · [D 采纳的联合顺序和反例](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7627694255)

<a id="x03-input-projection-and-transaction"></a>

## 3 在每个实际入口执行与验证持久结果

对应 [X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) 至 [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015)。

- M10 的输入列表、搜索、详情、修订和请求回执各按当前权限。独立菜单的 `PayrollInputEntry` 不为候选或原件放行。尚无历史输入时，`PayrollInputCandidateAccess(ctx, guard, instanceID, enterpriseID, target)` 按 C 解析出的真实任职、项目、日历和对应处理指令判候选范围及获权字段提示，由 C 先裁剪再计数和分页。不要求造输入号和修订，也不授权输入值、原件、工资或回执。既存输入另用 `PayrollInputAccess` 加原号及确切修订。独立写动作不自动带出读取字段，录入同范围需输入读权。成功响应只含本次获权输入事实，不回显工资金额、差异、试算动作或来源提示。
- M10 候选入口先核输入读权，再对每个合法形状各调用一次首次送交判定。单撤送交时同一目标仍按其读权列出，办理形状清空。撤读时目标及计数按缺失口径处理。STOP 未选截止只展示获权的中性选择，明确无截止取实际日历全范围，选定截止则按业务日至截止日前的真实相交段重取能力。首次实际送交使用真实新原单，在业务事务内以实际录入值、全影响段和当前授权重判。已成功原单的恢复、确切查询和回执按各自的原号及现权读取。 [C 的同源解析与入口](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7632781745)
- 付款主体选择与确无资格开关设置的查询，由 M10 在同一配置事务内按该业务日取得所有符合实际用途的组三元归属。当天已生效但无成员的组仍纳入。每组实际付款用途均须核实，再由 X03 按完整范围核规则读。缺范围、无权主体与未知主体按入口的缺失口径返回。已存设置先按实际修订和既有规则读处理，显式关闭有原号。单撤维护后的合法旧表单不得写入设置、修订或成功回执，仍获读权者可重新查询。 [C 的配置锁和实际查询边界](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7632867121)
- E 按**已选实际任职、所属月和来源种类**接原「职务信息 → 工时与税费」。现行 `GET /api/v1/worktime/assignments/{assignmentId}/access` 中 `attendance`、`absence` 仍表示确认能力，新增独立 `attendanceRead`、`absenceRead` 和撤回能力。E 在 `AssignmentSettlementTasks.tsx`、`TimeRecord.tsx` 用所选岗月的能力，不沿用页面初始任职日期的月份。未经选月时，中性入口和月选择不因默认月无权而封死；选定后只展示该岗月实际 GET 授予的内容和 `canConfirm` 等，不把只读映成 `u.write`。默认七月无权者能在正常入口改选获权六月，切回七月不沿用六月原件、动作或空态。换月、还焦和旧书签均重判。只获来源读者保持 M04 正常任职识别，无需工资、M09 金额或其历史许可。两个 Worktime GET 不留工资读取后备。税务、参缴的正常返回及权限原合同不改。#036 先前的工资角色只读缺勤 200 是历史证据；E 切换的同一候选将旧用例改为工资角色两个有效 GET 均 403，另授该岗缺勤读才 200 且无确认，其他分组和历史断言保留。[D 核定 E 的实际入口](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7628237681)
- Worktime 的当前、精确原版、办理成功及其同号响应都不直接返回整份 `Publication`。对同一确切岗月、种类、原修订投影已获权的身份、量及单位。普通来源读的 `workDates` 不能脱离 `quantity`，日期条数就能反推量；经办审计按 `sourceAudit` 裁剪。保留旧确认职责在同类合法的确认／更正中带回当次必需数量、已填日期和预期修订的能力，不因此取得异类引用、非必需审计或工资。只有确切缺勤原件也获权才回 `absenceCoverage` 对应明细、版本号或链接。未授权不呈现源的「未确认」。M13 只对实际给薪任职的个人费用返回获权字段，不从参与、单位份额或另一岗的等额费用回显。[Worktime 原路由](../../../internal/bootstrap/worktime.go) · [现行任职入口](../../../apps/web/src/features/payroll/AssignmentSettlementTasks.tsx) · [036 切换交接](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7627745308)
- C 在同一守卫事务读取不变的工资原稿，先用完整记录核算或重演（含原数量与单价），再在返回边界经统一白名单投影。不得在 `replayGross` 前删数据或改写存量。获权的结果金额、真实工资项目、归属范围、工资期和行号可回。未获权来源不回 `attendanceRevision`、`absenceRevision`、`time`、对应来源号或版本、当次源单价、覆盖量、可还原受限数量的 `exact` 等组合及链接。原 561.00 元仍可读，不附带可推出 22 天的 25.50 元单价或等价中间值，不用零代替省略。结果名称取获权原工资项目，不依赖受裁剪的 `time.kind`；无薪缺勤扣减不误显为基本工资，也不为保名称补发受限来源字段。差异两版须各有相关工资金额读权，各来源按对应版本核。只缺来源读权不阻已获权的内部采用或试算。E 按现权读实际来源，A 只呈现服务端投影。[工资重演](../../../internal/contexts/payroll/infra/postgres/trial.go) · [工资响应类型](../../../internal/contexts/payroll/public/trial.go) · [现有工资项目显示](../../../apps/web/src/features/payroll/TrialFacts.tsx)
- C、E 的授权检查绑定当前请求事务、同一客户与真实事实。提交前复核当前权限与期限，只保存对象允许更改的列。重送已成功请求时先核当次权与目标，再回原成功事实的获权最小投影；只撤办理权时同号写拒、可读项照旧。只撤输入读权时不满足重送的前置，拒绝写并裁掉旧回执，不能借同一请求键绕过。按 323，已知失败行可单独补办并重验该行现权，结果未知先按原号查，成功行不重建。C 定义同键异值、事务和 API。拒绝不写业务输入头、修订、撤行、采用、成功回执或试算，安全记录分开。F 不改 M10 的输入、历史表或去重键。源撤回后继先开放读取并由 C 验证按待补处理、保留旧采用，未验证前 E 不开放能改变计薪的源撤回命令。[323 同号和补办](../m10/323-payroll-input-batch2-integration-contract.md) · [D 定的切换次序](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7627799408)
- 不可办理的现权动作由服务端拒绝并适用当前域错误码。对象无权或不可用时用与同一入口缺失一致的响应，不带身份、金额、原号、源状态或可定位对象的细节；保留获权对象上动作拒绝的 403。向原页发送有效会话、CSRF、正确原件／版本和新的请求号，避免误把格式、版本冲突或会话问题当撤权命中。真实读、写、重放和回执均重查当前权。

| 工资的实际响应边界 | 在返还前应保护的内容 |
| --- | --- |
| 工作台、任职期详情、试算及其重演和取消、单／批办理与回执、两版差异及导出 | 所有返回中的来源嵌套试算、原件及可反推的组合都用同一投影；不是只在 `/trials/{id}` 或前端遮链接。 |
| 已有 `GET /api/v1/payroll/assignments/{assignmentId}/settlement`，同路由的 `prepare`／`confirm`／`cancel` 及同号响应 | 已有封存候选和已封存结果都内嵌原 `Trials`。保留原工资与封存的范围校验、原号和已有应付，再对每个嵌套试算落实来源投影。不改正式封存或税费的业务条件。 |
| 工作台的来源提示、试算未完成响应及差异说明 | 未获来源权时只显示实际办理所需的「计薪依据待核」，不附受限来源的状态、费率、是哪种确认或哪份修订变化，不把「无权披露」伪装成「未确认」或「已确认 0」。对同一结果有具体来源读权并符合获权字段时，才回对应的明确状态及原件证据。 |

[工资 HTTP](../../../internal/bootstrap/payroll.go) · [封存 HTTP](../../../internal/bootstrap/settlement.go) · [封存嵌套事实](../../../internal/contexts/payroll/public/settlement.go) · [封存读取](../../../internal/contexts/payroll/infra/postgres/settlement_read.go) · [工资工作台](../../../internal/contexts/payroll/infra/postgres/desk.go) · [计薪待补原因](../../../internal/contexts/payroll/infra/postgres/time.go)

<a id="x03-input-verification"></a>

## 4 实测设计与交接

使用可丢弃合成库、能从正常菜单办理的实际账号。第一阶段独评仅按下面的独立预期推演，不记为实测。F 单独核 X03 公共判定和角色发放，C/E 完成实际 API 后，F 与 A/C/E 用同一构建和角色执行菜单、直连 API、数据库原件对照。未接入的消费者不记为已验。用 [012 桌面和关键流程原生 200%](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)；不更改 4386 和 C/E 的验收原址。运行前 P53 重作业报 D 与 E 错峰。

跨月和空态用独立对照。默认无权的七月仍能选获权六月，当月能力、正文、原号和动作按所选月重取，切回七月不保留六月内容。同一已获权岗月在未确认、显式零、已有确认及撤回四个状态各有实测，按真实旧修订还能回原版。相同岗月只有工资读权时无来源空态、无确切原件回显。

| 规则 | 正向与可区分的反向证据 |
| --- | --- |
| [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012) | 具名 A 能更正仅影响 A 的规则；通过处理列表后续间接影响 B 且 B 无金额的共用规则，在只有 A 时合法写请求失败，齐权后保存后继，原版可查。通过正常安全菜单实际选岗组、发布角色、发放再生效；权限委派只有 A 或没有所改字段时拒绝。Go 和 DB 的不合规组合均拒，旧工资期、映射及角色回归。 |
| [X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) | 同期两本 A/B 工资日历。获权者在实际 A 日历送交 300.00、更正、撤行，不见 8,000.00 工资或试算。用 M10 合法目标对照缺 B 权的原号、同人另一岗或实际跨段适用的操作，B 段无金额也不能省略。若 M10 定案支持更正移动，齐权方保持原号得一份后继，缺任一边或 `inputTarget` 即拒；已保存原件和采用保持。另按 322 用合法同范围场景验证覆盖 300、停止无行、撤止仍 300。无输入权的工资只读者不能送、改、撤。同组两份授予分别只可写量或值，不能同时改两项。 |
| [X03-BR-014](032-cross-module-responsibility-scope-matrix.md#x03-br-014) | 正常安全菜单能单授**未归组在岗任职**的来源读；只有该岗委派的管理员选不到另一岗，强交其 ID 也不获权。仅有 M04 识别和该岗出勤读的账号从正常入口读当前与原修订，不见确认、工资或异类引用。日期选项没有量不能发布。工资只读账户仍可查获权钱，但该工资任职的两个 Worktime GET 403，另授该岗来源读后查同一原件 200 且无确认。错岗、错期、错种类及撤读后复开旧书签。旧确认人保有同类处理，写入及同号返回不携无权跨源字段。C 用 561.00 跑详情、试算成功与待补、封存候选和已封存原件、办理及其重送、重演和差异，不回缺权人的来源号、可反推的 25.50／22 或实际源状态，且不减少获权金额。M13 同人两岗等额不并权，按 322 核实际给薪岗确认 120 元、更正 140 元及原版，来源确认不是已扣工资。 |
| [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015) | 先使有效输入命令同号首送与重送 200 且只一件，记录原号和原版本。以两次独立授予复用：只撤动作，同号写拒而原件读保持；只撤读权，同号及旧原号、书签、回执不回显。以合法新请求从旧表单提交，区分 CSRF、版本冲突或不存在。批录只重试已知失败行时重判每行现权，结果未知先查原号，成功不重建。由未失权者原号及计数查修订、回执、来源采用、工资及正式应付均不增，业务写不含安全审计。保留 #147 两组 8,000.00／800.00 及撤权回归。 |

C #158 持有规则、输入、结果、M10 API 和整批资料，按独立菜单验证零已有输入也能选合法目标。A #161 持有工资侧入口、焦点及已审中文词，消费 C/E 的获权结果。差异双侧获权才返回配对和两侧原号，仅一侧获权可查该侧普通原件，不提供差额。E #159 持有来源原号、来源页及源 API，含同人另一岗、跨月命中与拒绝、原税费入口的对照；共用 OpenAPI 及生成物先纳 E 的 Worktime 改动，C 同步后按两边实际口重新生成 M10 交付。B #162 在实际并发与去重验证沿同一授权矩阵造合法与应拒的组，不用输入维护人读取工资。[D 交 Worktime 文件与生成顺序](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7628237681) · [D 核双版差异](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7628236931) · [C 零已有输入的再核](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7628400941) · [#157 联验顺序](https://github.com/jacksonlee411/CHNHCM-P/issues/157)

<a id="benefit-enrollment-access"></a>

## 5 按人福利参与授权

`benefit_enrollment_person` 只引用同一实例的实际 M01 稳定人号。发布时在原事务核已选人员及保留边界。发放及委派使用当期角色配置和该稳定角色定义。已发授予的有效窗口须一直对应原作用域类型及实际人员。授权列表、详情、撤销确认与停用影响按实际适用的配置展示待生效授予，取起授日的角色、人员和策略。生效中取当日，已撤销、已过期保留授予时的原配置。管理上限也按同一角色定义、人员、动作和字段约束。[已采纳方案](https://github.com/jacksonlee411/CHNHCM-P/issues/160#issuecomment-7632782832)

| 入口 | X03 判定与投影 |
| --- | --- |
| 参与人员目录 | `BenefitEnrollmentPeople` 在同一实例及企业的守卫内取当前具名参与读授权，按人核完整读字段，再由 M01 按获权名单查姓名、编号及计数。无名单时直接回空页。结果只含 `id/name/number`。参与人可有零份任职及参与。 |
| 当前及确切原件 | `BenefitEnrollmentEntry` 核实际人员的参与读。`BenefitEnrollmentAccess` 以实际人、选项、原号、修订及有效段核同一事实。完整读须同时有 `enrollmentOption`、`enrollmentPeriod`，独立授权的 `enrollmentAudit` 允许看办理人和实际时刻。删除原件依确切版本重查。 |
| 可选及首次建立 | `BenefitEnrollmentCreateOptionsAccess` 核所选实人、拟起日和完整读、建权限。E 依真实选项及已有参与段裁候选。`BenefitEnrollmentCreateAccess` 另核所选真实选项、完整有效期及同一份 `benefits.enrollment.create` 的两项写字段。 |
| 更正、删除和回执 | 新命令经实际当前参与和现权判定。更正写 `enrollmentPeriod`，人和选项保持。删除用独立动作和空写字段。命令前置核同人完整读及对应动作。E 在实际范围和锁内先查原主体的成功回执并校摘要，再办新写。仅撤某动作后仍可按现读读取普通原件。 |

M13 持有选项、不可变参与及实际费用事实，组合根交 X03 真实人员和对象修订。M10 继续按实际给薪归属采用个人扣费。验收所需的无任职参与人、另一实际人员、旧修订、收回任一份授予及非空库迁移均使用真实隔离合成库。迁移 `00130` 依赖 `00127` 的权限约束和 `00128` 的参与事实。正常入口与实际回执在 E/F 同构建中验证。[E 来源合同](https://github.com/jacksonlee411/CHNHCM-P/blob/0831367f007d56741d092484877caf6339fbd0ea/docs/specs/m07/412-confirmed-worktime-benefit-source-contract.md) · [迁移登记](https://github.com/jacksonlee411/CHNHCM-P/commit/7d2afcae23e1f7fa8ee2f59fe3b3c55160352750)

<a id="benefit-employer-amount"></a>

## 6 福利费用单位额的现权与原修订

本节落实 [X03-BR-016](032-cross-module-responsibility-scope-matrix.md#x03-br-016) 及 [411、412](../m07/412-confirmed-worktime-benefit-source-contract.md)。在第 3 节个人费用授权基础上，补充 M13 经办的字段、确认及更正约束。适用 [#160 的 AC-010](https://github.com/jacksonlee411/CHNHCM-P/issues/160#issuecomment-7672466771)，对照 `b2ad9c2c` 与 F 的参与版 `0e002ef8`。参与合同及旧授权的字段不变。E 负责费用状态、原件、金额、锁与请求摘要，C 只采用个人额。

### 6.1 范围和字段

沿 `benefits.deduction.*`。同一客户、企业，限定费件实际给薪任职的 `payroll_source_assignment` 或显式授权的同动作企业范围。同人、同组、同额、其他费用、参与或工资授权均不能代替，普通任职识别也不授金额。X03 只接受 E 从同一事务取得的 M04 任职及其真实修订、人员、月、费用业务日、缴费用途、原费用号、参与及其修订、对应费用版本。E 在确认前用真实候选和已验证的参与，原号须由服务端确定。更正、撤回、撤后确认的前版须为该业务键锁内真实头。精确读按原业务日和实际修订，不依赖当前头是否有效。

表中的个人字段为 `deductionAmount`（个人额、人民币币种），单位字段为 `employerAmount`（福利单位承担金额），经办字段为 `sourceAudit`。范围、动作、所需字段必须来自匹配授权。读和各写动作可分授。费用读至少含个人，可加单位和经办。确认与更正写授权保留原个人字段，另可加单位。单位不能脱离个人单授，不能拼写字段，授权中不含异类字段。撤回不配金额字段。旧的个人确认授权可识别，但自身不能满足新确认的两额要求。已发授予的原配置、原件及回执保留。成员的现权按 [028](028-local-account-and-authorization.md) 随同一角色合法生效的动作和字段变化，迁移本身不改变任何现权。

指定来源任职沿用固定范围保护。对企业范围的费用读、确认、更正和撤回也固定稳定角色定义及当期配置。角色可选项、授予、代理和管理委派含转委派均按单份上限同时核管理归属、角色、实际范围、字段、动作和时限。前端随授权与委派提交服务端给出的当期 `configId`，服务端拒绝缺少或过时的配置。未授权的平行定义不能列选，也不能强交。检查发放窗口、角色新增生效记录、更正和删除后回退的配置，避免以非费用角色承载企业费用的跨类排期。期限左闭右开，恰在变更前到期不跨段。企业非费用角色不因本节一律锁定。反例为同企业两角色今日同为个人读，乙明日增加单位读。仅受甲委派者只能选甲，直接送乙的授予或委派都拒绝。另验今日先授后排与先排再授、同角色合法调版、撤销及旧配置重提。

| 请求 | 现行读 | 现行动作与所需写集合 |
| --- | --- | --- |
| 费用目录、当前及确切原件 | 个人必需，单位和经办按现权投影 | `read`，无写 |
| 首次确认、撤回后再确认 | 个人、单位 | 同一份 `confirm` 含个人和单位。两值均须显式，包括零。撤后仍沿费用原号 |
| 只改个人额 | 个人 | `correct` 含个人。仅个人有实变，单位未提交且依据不变，锁内从原修订保留原单位额 |
| 改单位额、两额、依据，或整份重提 | 个人、单位 | 同一份 `correct` 含个人和单位。单位值即使未变，只要提交也核双写。整份含两额，少一项或空值拒绝。没有实际变化由 E 拒绝 |
| 撤回 | 个人 | `withdraw`，空写集合，保留旧金额原件，不另授单位 |

### 6.2 调用与重送

- `PayrollOriginEntry` 核给薪任职、月、来源种类上的个人费用读及可读空态。对 M13 经办原件单独调用 `BenefitCostRead(ctx, guard, fact PayrollOriginFact) (Decision, error)`，按费用读动作和原件判定，只有返回的 `ReadFields` 中有单位，经办响应才可带该字段，操作人和时间另核经办权。M13 个人来源沿用 `PayrollOriginAccess(ctx, guard, DeductionRead, fact, nil)`，仅读个人额及获权的经办时刻。经办读和个人来源均在提交前重验实际使用的字段。命令前置只登记动作及所需字段的允许结果。
- M10 工资原行、历史及异常提示用 `PayrollDeductionAccess(ctx, guard, fact PayrollOriginFact) (Decision, error)`，固定 `DeductionRead`，复用同岗、同月、同人、任职修订、参与及费用原修订与个人实扣用途。X03 在构造返回及留存复判条件前仅取 `deductionAmount`。个人读持续但临时双额及经办读在事务内到期，工资仍可取个人额。只依赖个人读的单改、撤回和同号办理照常。实际返回过经办时刻的个人 GET 或经办原件、投影过单位额的经办读、依赖双额的命令应在提交前被拒。若个人读也到期，所有依赖它的在办读取均重判，重新查询按现权拒读或裁剪。不得从搜索、计数、旧页、差异、合计、错误、回执或日志带出被裁字段，拒绝优先于返回可区分的无权原件差异。
- 命令及同号重送先用 `BenefitCostCommandEntry(ctx, guard, action, target PayrollOriginTarget, fields []string) (bool, error)` 核当前范围、该动作及相应读写条件，不投影，也不能替代实际新写判定。字段由 E 按服务端解析的动作与提交形状决定，不信任浏览器声明。空值不能作为省略；个人单改请求不能带单位或改依据。费用业务键为实例、参与、月、个人缴费用途，用于锁定事实和防止另建。按 E 锁序，在 X03 许可后仅以实例、原办理人、原操作和申请号定位回执，取原件再核其实际范围及摘要。换参与或换月即使均获权，同号同操作也命中并报异内容冲突，不得按新业务键漏查。仅凭申请号查已有结果走原办理人和现行读投影，撤写后仍能读已获权结果，重送写另核动作与写字段。区分原始字段有无、零、两额及仅改个人，不因当前头变化重算原提交内容。已有成功时按当次原身份取成功修订，再按现读权投影，摘要不符冲突，不追加任何事实。无权响应不返回原摘要、原金额或冲突细节。重试沿原动作和当次提交字段复核，不用当前的更正或重新确认替代。
- 无成功回执才核现头与期望修订、实际变化及合法业务段，再用 `PayrollOriginAccess(ctx, guard, action, fact, fields)` 复判上表。首次确认无费用修订，撤后再确认携带真实撤回修订并设 `PayrollOriginFact.PreviouslyWithdrawn`，两者均用 `DeductionConfirm`。更正与撤回只能对已有有效确认版，用 `DeductionCorrect` 与 `DeductionWithdraw`。前版标记只用于撤后再确认，读、更正、撤回及假勤若携带该标记均拒绝。只改个人额时业务日、参与修订和任职依据均须保持。原件读以实际版本为准。写与读分判。个人单改与撤回的首次响应和同号成功响应都只通过原个人读口 `PayrollOriginAccess(ctx, guard, DeductionRead, fact, nil)` 投影必需个人结果及获准的经办信息，事务内不得为回显或保留单位值调用全额读。锁内保留的单位值属于 M13 原版，不送至个人命令的回包或错误。双额命令的成功响应和另一次独立的经办原件、申请号查回才使用 `BenefitCostRead` 按现读投影。分别在个人单改初办、同号重送及撤回的判定后、提交前令临时单位读到期，个人权持续时办理照常，不回单位额；独立查回按其请求时的现权裁剪。按原顺序在同一事务完成 `ValidateUse`，到期或撤权不得凭旧页面放行。
- [00131](https://github.com/jacksonlee411/CHNHCM-P/commit/0fe5354a7e75ffba75b7ca1d1b0b017573127ba8) 沿 00127 的来源动作、00128 的费用事实及 00130 的权限函数继续扩展。保留已交迁移和全部旧字段、快照、引用及回执。非空 00129 → 00130 → 00131 各验实际账本、已发授权内容、只应用一次及重复进入。错范围、单位单授、异类字段、错写集合均拒绝。测试按 [032 §7.3](032-cross-module-responsibility-scope-matrix.md#x03-br-016) 核两岗、撤复权、两个金额和拒办零增，实际 M13 与工资采用另在 E/F/C 联验记录。

### 6.3 首次确认与撤回后再确认的空表

M13 经办页按[现有费用读权](#61-范围和字段)决定能否保留本次手填的单位额。在同一请求内，E 先核当前参与、实际给薪任职及其来源修订、人员、所属月和个人读。首次空表只表示在当前获权岗月未查到该参与的费用。乙岗空表不得据此推断整个业务键为空、透露甲岗是否有费用或沿用甲岗草稿。撤回后再确认须按真实撤回修订另核原件。已确认的两额按 6.2 的原件判定，个人零元也属于已有金额。提交时再在锁内按真实业务键、原岗和当前修订判首次或撤后再确认，错岗拒办。

仅上述两种空表使用 `BenefitCostFormEmployerRead(ctx, guard, target PayrollOriginTarget, purpose string) (bool, error)`。M13 从服务端已解析的实例、企业、任职、来源修订、人员及实际月构造目标，种类为 `deduction`，用途为 `PersonalDeduction`。X03 校验目标形状、用途和当前授予，按同岗或显式本企业费用读权核个人与单位两字段。M13 校验月份与事实的对应关系，不能沿用其他月份或任职的判断。只返回是否可读，错误按原链返回。事务末复核已使用的双读，单位读到期即使个人仍可读也不能沿用先前的真值。仅确认写或经办审计读到期不影响双读判断。

| 当前授权变化 | M13 对原目标的空表处理 |
| --- | --- |
| 仅撤确认写，仍有双读 | 保留两额，禁止保存 |
| 仅撤单位读，仍有个人读 | 清单位稿，保留个人稿，禁止保存 |
| 失去个人读或切换人员、岗、月、参与 | 清原稿，按实际目标重核。复权、重进或迟到响应均不能带回已清值 |

此布尔值只供经办状态 `canReadEmployer` 裁剪草稿，不投金额、原号或经办字段。不得虚构费用事实。能否确认仍按 `BenefitCostCommandEntry` 独立判断，保存、重送、回执、原件按 6.2 重新核权。保持个人来源和 M10 的字段边界。拒办不增加费用、修订或成功回执。见[两类撤权反例](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7677306408)。

<a id="x03-first-implementation"></a>
## 7 第二批首次业务授权与人员用途

对应 [032 第 8 节](032-cross-module-responsibility-scope-matrix.md#x03-first-business)，基线 `36173140`，按 [323](../m10/323-payroll-input-batch2-integration-contract.md#first-payroll-integration) 交 A、E、C。以下为拟实施合同。X03 持有策略、角色、逐份授予及其历史，不代建业务事实。

### 7.1 角色和字段

沿 [028](028-local-account-and-authorization.md) 的日期角色和逐份授撤。表中同一对象的读与历史读可同授。新建和维护分别核实写字段。页面仅呈现服务端目录和选择，不在客户端拼授权。省略选填项不强加该字段。初始管理员不自授，不从实例直管推得国家目录权，不把普通账号升级成管理员。

| 业务规则 | 目标与实际判定 |
|---|---|
| X03-BR-017 | 本实例 `country.read / history.read / create`。选用读 name、state、effectiveDate，按需 code，固定包写 code、name、nameEn、phoneCode、effectiveDate、operationType、operationReason。普通经办在本实例正式升级器 country-catalog 用本人登录凭据办理，不传跳过无权参数。 |
| X03-BR-018 | 企业 `legalentity` 当前、历史读和新建。code、name、countryRegionId、subjectType、effectiveDate、operationType，读可含 status。企业 `legalpurpose`、`assignmentpolicy` 的 read、history.read、check 读 rule，maintain 读写 rule。核对另需相应对象可读。分别按 employer、payroll 完整期间核验。 |
| X03-BR-018 | 企业 bu、jobfunction、jobfamily、grade、job 的 read、history.read、create。基本字段 code、name、effectiveDate、operationType，BU 和首部门新建必写 operationReason，职务按实填。职务另用 jobFunctionId、jobFamilyId、gradeIds，独立反例 job.record.add 写 effectiveDate、operationType、gradeIds。引用职类、职务系列均须 read 含 name、effectiveDate、status，非当天（含 1900-01-01）另授 history.read 同三项，status 不写。分别撤两类当前及历史 status 验候选和保存。精确引用部门、职务及职级需当前和历史 name、status、effectiveDate，职务采用级别加 gradeIds。BU 状态由生效记录表达。首部门沿用 bu.reference.read、department.read、history.read、create，含 managementBuId。 |
| X03-BR-020 | `registration.register` 仅企业，向 Personnel 按 registration 用途投影 register 的写字段 name 或同份 name、document。按人 `hire.check` 仅核 name、document，按需附 missing.document、missing.expiryDate、missing.inspection。人员明文查询仍用 directory.read 及独立按人授权。 |
| X03-BR-020 | `direct_hire` 固定人、用人单位、部门。独立动作 `hire.direct`（DirectHire）和 `hire.direct.history`（DirectHireHistory）各含 arrangement、basis。E 按服务端真实来源、按职务及首次入职判别，从菜单、候选、职级、预览到办理、重送、原件及历史均向 EmploymentAllowed 传相应用途。新动作兼容原已覆盖该业务的 hire、history 授予，反向不通。验同三项下按岗位、再聘、录用转入职、调动及其原件均不可借用。能力查询仅可省略未选目标，正式办理三项必同份精确命中。原件路径另核实际任期 employment.directory、employment.read。 |
| X03-BR-021 | 企业 graderate.read、create 采用 gradeId、currency、frequency、unit、precision、effectiveDate、form、minimum、maximum，有指导值才要 guidance。grade.read 的 name 用于引用。graderate.reference 仅前五项，沿现有 compplan、basepay、具名对象原件和工资规则授权。主体开关核受影响的全部计薪归属，日历排除同时核按组日历及规则维护。 |

### 7.2 人员政策和事务

**X03-BR-019。** 受控 `upgrader -mode personnel-policy` 仅部署侧，通过标准输入给本实例 UUID、申请 UUID、预期前版、登记和首聘核身用途、明确的 UTC 偏移截止时刻、人员 ordinaryDays/evidenceDays、材料 materialDays/materialEvidenceDays、联系方式 contactDays/contactEvidenceDays。改号决定允许无截止日的 allowPermanentDecision 在新库为假，已有值随版原样保留，本命令不能设。保全资格沿 PersonAccess.EvidenceAllowed 按 hold.read、preservation、人、来源和字段判定，另核实际保全类别。登记、核身均不授保全和改号。每组正整数，证据天数不短于普通天数。样例 30/60、10/20、15/45 天，仅作验证。首次前版空，换版必须准确指向现行版，终止用独立 stop 命令。版本取本次申请号。锁实例后按实例及申请检查，同内容返回原版本，异内容、旧前版、错误实例、无效天数和首次即过期拒绝。不从环境猜期限。原有政策升级先留原值，变更与只追加的政策记录、数据库操作身份和时刻同事务。审计及当前政策各有具名列，受理版本不回写。终止使当前有效截止到达，不删历史，不覆盖人员已采用的期限。缺失、终止或到期时拒绝新登记与核身，M01 普通名录、原号、详情和普通历史关闭。验同号重送和查回的旧结果隐藏人员标识、姓名及号码，不重复登记。GrantPeople 仍按管理范围及原普通期限给姓名和现号。复配后验仅现权及原期限内可用。现有独立敏感用途不扩权。

**X03-BR-017 至 021。** [00133 领号](https://github.com/jacksonlee411/CHNHCM-P/commit/680d84c5d19240135e7a2e88432b7baad6fce3d3) 依赖 00132。仅 upgrader 迁移和检查安装前缀。复用 policy_version、grant_assignment、grant_revision 及按日角色，扩展合法组合检查。直接首聘范围版本用具名列或一对一明细存三项，范围身份固定，禁止角色后续换人、换部门、换单位或把核对改为办理。目录由本实例组织目标和 GrantPeople 提供，按当前用户授权缩窄，发布和授予时重查，未任职也可选。取消及普通查询不写事实。新增范围限根管理员，不透过管理委派扩大。既有实例来源、旧个人授予及其期限、否决、回执与撤权保持，不复制到另一套可改授予。

`Personnel` 和 `PersonnelDirectory` 在业务事务中先锁角色日程、主体策略。此时仅 `Personnel` 按用途和动作筛出登记与核身的管理授予，依次按种类和版本号排序锁定相关角色、范围及字段版本。国家目录、直接首聘及首聘历史等无关对象授权不参与这次锁定。保留各段起止时刻和原目标。

两个入口随后读取并锁定人员政策及各数据用途政策，取数据库时钟，再锁定向查询所需的版本，按所取时刻生成 PersonAccess。授权须在开始时刻及之后、截止前，未撤且各版本可用。登记和核身沿每份投影核字段，目录仅投影获准识别。核身按同一人读取，不泄露档案。M04 在同一事务以实际三项核权。等待后到提交前按数据库当前时刻重验使用过的限期判定。政策过期或已无整份有效授权覆盖所用字段则回滚。M04 借用事务须把核身复核交给外层授权守卫。旧页、重送、原号及历史按各入口当前权限投影。撤回一份不影响其他独立有效授予。

### 7.3 页面与验收

**X03-BR-017 至 021。** 复用安全管理角色的「范围策略 → 业务目标」。国家目录与企业分列。直接首聘依次选人员（姓名及现号）、用人单位、部门，三项必填，切换目标清旧值。沿现有字段策略、角色及授权页选择，查看时辨认原目标，失权显示受限。取消保持列表上下文，错误留表单。按 [012](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) 对照现有指定人员页，核正常菜单、键盘、滚动、100% 及原生 200%。用不同主体、不同实例、同名异人、错组织、拆字段、到期、撤权、同号重试、重启和 00132 前缀升级复核。记录发布、授撤与原凭据重登的结果和业务增量。F 验真实管理入口及授权端口，A 验固定包及组织职务，E 验登记、身份核对和直接首聘，C 验职级薪标、定薪至试算和手工库。不把目录、模拟或隔离结果记成固定入口通过。

### 7.4 本机部署命令

**X03-BR-017、019 补充。** 从当前交付树显式指定 CHNHCM_LOCAL_PROFILE，运行 python3 scripts/local-bu.py personnel-policy 或 country-catalog。在原生命周期锁内核本树容器、端口、卷和运行状态。标准输入仅一份 JSON，两者均带当前会话对应的 instanceId，拒绝跨实例。政策输入沿第 7.2 节，以部署通道调用配套升级器。国家包另带 login、password，去掉已核的实例字段，仅转交普通登录至原 country-catalog，使用 API 数据库角色，剥离部署及数据库管理凭据。不传跳过参数。复验旧启动、停机、重入、撤权及显式错实例。两命令均不启动或重建库、不改变原默认环境。

只给政策子进程当前实例和部署连接，不给 API 连接、业务登录、独立数据库口令或其他父进程配置。国家包子进程只得当前实例、API 连接和标准输入普通登录。用合成值核两者环境、参数及失败输出，避免回显连接或输入。即使有默认环境也须显式选择。停机和拒绝不拉起库，原号、同包重试分别核原政策版本和目录件数。

显式设置环境名后，先用原菜单核当前实例及经办登录。以下为政策标准输入示例，实例换为实际编号，申请号每项新操作单独生成，期限按客户配置。本次仅为合成验收值。

```json
{"instanceId":"实例 UUID","requestId":"申请 UUID","expectedVersion":"","operation":"set","registration":true,"hireCheck":true,"validUntil":"2027-05-01T00:00:00+08:00","ordinaryDays":30,"evidenceDays":60,"materialDays":10,"materialEvidenceDays":20,"contactDays":15,"contactEvidenceDays":45}
```

执行 `python3 scripts/local-bu.py personnel-policy`，由标准输入送入上例。成功返回申请号作为版本。续订、恢复时带上一版 expectedVersion，终止只送 instanceId、requestId、expectedVersion 及 operation 值 stop。原申请重送使用原报文。对同时获授国家读取、历史读取及新建的普通账号执行 `python3 scripts/local-bu.py country-catalog`，由受控输入提供仅含 instanceId、login、password 的 JSON。禁止在命令行、文件或日志记录口令。用另授的读权复查件数。

**X03-BR-020 部署边界。** [E 接脚本，F 接共享升级器](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719024426)。仅配置客户首聘规则时，initialize 入口显式给 FirstHireRuleOnly=true，同时给 CHNHCM_INSTANCE_ID 和原 Instance、EnterpriseCode、EnterpriseName、Start（原可省）、Login（原 admin）、Password 及 FirstHireRule。规则 Version、From 必填，Until 可省。与既有初始化共用事务锁，校验声明和原初始化身份。无企业或原账号须整笔回滚，错实例、非原声明、只读身份、夹具、历史样本版、空规则、不合法期间、同版异期均拒绝。跳过根管理员、目录及授权初始化，仅调用 M04 原正式规则端口，同版同期间重入只保留一份。原 up 不带此标志。回查角色、账号、目录和规则件数，核未经管理初始化的旧实例不补管理资格。M04 的版本、期间判定及脚本由 E 接验。

**X03-BR-018、019 补充。** 企业原 legalentity.read、grade.read 仅名称或名称加编码、legalpurpose.check 仅规则的既有委派沿旧上限，新增能力不得经委派授予。新政策三组证据天数按 validUntil 前一微秒所在北京时间自然日推算，超出 9999-12-31 拒绝整版。登记、核身及直接首聘的角色不得换目的，已用的核身和首聘目标即使已全部撤权也不允许替换。旧范围引用须重新查验，失效人员在管理页及选择数据中不得暴露原人员编号。

<a id="x03-net-pay-contract"></a>

## 8 一地常规净薪与累计的授权 · 321 第 3 批 C

与 [032 §9](032-cross-module-responsibility-scope-matrix.md#x03-net-pay-batch3)成对受评，基线 `08003ea6`。前七节的采纳和证据仍限原批次。[C 首件](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7738991494) · [显式范围](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739113985) · [D 的设计边界](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739033469)。范围 1 由 C 交 X03 兼容判定、管理和联验。[D 已核收本节设计及独立预期](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739471903)，[实施与验证记录](../../verification/520-payroll-input-access.md#x03-regular-evidence)按实测另列。

### 8.1 授权管理

对应 [X03-BR-022](032-cross-module-responsibility-scope-matrix.md#x03-br-022)。

1. 复用 `/api/v1/access/{area}`、`query-targets`、`commands` 及 `submissions/{id}`。F 单写 OpenAPI、客户端及生成类型，在 AccessDefinition 增可选 UUID `statutoryPersonId`。C 在 access/public.Definition 同名 JSON 字段接入，省略兼容既有操作。创建及换版均检查原始 JSON 中的显式空串、null、无关字段及非法 UUID，拒绝整笔。旧客户端不认识新字段时不能重发一个缺人的新策略，已发策略按不可变版本引用。受影响人员一律用 X03 的人员目录核实，不用当前登录账号代替。
2. [v2](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739301138) 替代首件拟扩 a.Targets 的方案。F 在 runtime.go 接独立的 access/infra/postgres.Store.StatutoryTargets 回调。[D 指定 F](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739185189)新增 M02 最小只读用途目录。按 2025 实际适用段核非雇主有用途、雇主无用途、同一主体多用途、部分覆盖、换版和撤权，不能只筛今天。M02 的实际扣缴和参缴用途法律实体分别给 `tax_principal`、`contribution_principal`，不能从雇主或付款方推断。M11 登记后由 F 提供 `tax_withholding` 稳定扣缴范围，M12 由 E 提供 `contribution_account` 稳定账户。回调签名 `func(ctx context.Context, kind string, ids []string, period foundation.Period) ([]access.Target,error)`，由 F/E 在本实例、同事务按单日有效段取 kind、ID、编码、简称，X03 将 _all 映射到原 kind。先核根管理员、实例和实际管理权限，再传 nil 取该类候选目录，空切片不查。同 UUID 不同 kind 分开。发布与发放复核目标和人员，目录缺失时无新授，旧号按原配对及现权判定，保留撤销。首次无个人行时，F/E 对 choices 先从 M04 实际任职版取各段责任主体，核 M02 对应声明和适用段，再与 M11 登记版或 M12 账户版求交。仅返回该人员、范围和用途都可读的候选。保存同事务重取，上述关联必须覆盖整段。指定及全员共测无个人行可首建、跨主体真实人员、同主体错人、仅一账户、部分期间和中途换版。原件读按原关系，改写再核新段。业务保存仍逐作用段核用途、BU、地点和声明版，目录不授业务权。

   POST `/api/v1/access/scope-candidates` 的 AccessScopeSearch.dimension 增四种原 kind，发布前 subject、role 固定空串，不接受其他授权草稿。F 给该结构和 AccessDefinition 各增可选 date 字段 statutoryAt，仅税费范围必填。C 按所选业务日期 d 取 [d,d+1)，最大日用开放终点。按可见名称、编码筛选后分页，改日期清目标，防迟到覆盖。发布、角色引用、发放在同事务用原日和单个目标 ID 重验，授予时刻另判。未接目录时隐藏候选且拒绝发放。
3. 个人策略要求目录原 kind 和 targetId、非空 statutoryPersonId。全范围须显式用 `tax_withholding_all` 或 `contribution_account_all`、同一目标 ID，且省略人员。配置主体、工资及其他策略禁带人员扩展字段。前端在既有角色的范围表单按类型和稳定 ID 区分选项，指定人员沿直接首聘的人员搜索，变目标清旧选。全员单列、无默认。编辑带原值，展示实际名称和“指定人员”或“范围内全部人员”。不显示内部标识。按 [012](../m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) 与 028 保护草稿、取消、失权清屏、保存定位和返回，角色按原生效记录维护。误增删除保留日志。既有按份撤销不删除历史。
4. C 已领 [00134](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739490104)，经 upgrader 接续 00133。扩 `access.policy_version` 的范围约束和 `access.valid_permission`，新动作或新范围不匹配时必拒，其他组合委托前版。所有税费范围的 scope_id 为策略版本 ID，不可变明细按实例、范围版本唯一，外键回 scope，具名列记原 kind、业务日期、真实目标 ID、按指定状态约束的人员 ID。明细与范围种类须一致，重读时还原真实目标，原授予和当前角色范围版本均核。禁止缺行回退全员。发放与读路径均校验首授范围、当前角色配置、动作、字段、来源、期限，已用角色不可跨新旧用途、换受管目标或由指定变全员。每份独立授权，不扩既有委派。管理界面仅根管理员可见新目标和配对，账号管理、历史授权、版本选择、迟到回包同样裁剪。旧库和新库、重复升级、失败回滚、旧授予原值及历史从原路径复验。

### 8.2 判定与实际调用

对应 [X03-BR-023](032-cross-module-responsibility-scope-matrix.md#x03-br-023)。

在 [access/public](../../../internal/contexts/access/public/contracts.go) 扩展同一个 Guard 的 Intent。业务入口不得从 JSON 转交下列事实。C 的接口不接收工资金额、税率或外部凭据。

```go
type StatutoryFact struct {
    InstanceID, EnterpriseID, ScopeKind, ScopeID, PersonID string
    RecordID, Revision, SourceVersion, BusinessAt string
    Period foundation.Period
}
func StatutoryEntry(ctx context.Context, guard Guard, enterpriseID, action string) (bool, error)
func StatutoryAccess(ctx context.Context, guard Guard, action string, fact StatutoryFact, changedFields []string) (Decision, error)
```

Entry 只给 tax.read、contribution.read、tax.setup.read、contribution.setup.read 导航，不证明原件存在。F 在各域 workspace 独立给出入口，choices 按实际目标及用途另核，均不借工资或人事读权。Access 先核守卫实例、企业与各 UUID。ScopeKind 只取四种目录原 kind。个人类即使全员授权也必带真实人员。配置类不得夹带人员。原号和修订须成对，只有无原件的候选或首次新建可以均无，不能据此返回存量原件。SourceVersion 为原采用或新稿所据的来源修订 UUID，每个作用段都给出有效 `[From,Until)`（末日可空）及 YYYY-MM-DD 业务取值日。所得日与义务所属期分别解析，不把拟支付日当成实付日。调用方负责验证其业务日期关系、期间完整覆盖、原归属和证据用途。事实缺失返回不允许，技术错误原样上交并终止事务。通用 Intent、批量读、无事实或跨企业请求均不得绕过专用判定。

| 所属范围 | 单独查询权限和可读字段 | 分别签发的操作及字段 |
|---|---|---|
| tax_principal、contribution_principal | `tax.setup.read` 读 taxSetup，`contribution.setup.read` 读 contributionSetup | `tax.setup`、`contribution.setup` 分别写本主体配置字段，首次无原件按真实主体和用途版本判 |
| tax_withholding × 人员 | `tax.read` 读 taxBasis，含本税账的期初与引用依据 | `tax.identity` 写 taxBasis，`tax.opening` 写 taxOpening，`tax.correct` 按实际改动写其中一项或两项。`tax.evaluate` 与 `tax.recognize` 只办动作 |
| contribution_account × 人员 | `contribution.read` 读 contributionBasis，可加 contributionEmployerAmount | `contribution.enroll` 写 contributionBasis，含个人缴付证明。`contribution.determine`、`contribution.reassess` 只办动作，涉及单位份额另核 contributionEmployerAmount 读 |
| payroll_attribution | 原 `payroll.read`，累计另验 `payroll.accumulator.read`，均读 amount | `payroll.reverse`、`payroll.accumulator.configure`、`payroll.accumulator.opening`、`payroll.accumulator.correct` 按组单授，沿 seal 的 amount 读、无字段写，输入限该动作定义的配置或金额，不能改原工资 |

M12 的 contributionEmployerAmount 只在 contribution.read 且同份含 contributionBasis 时可选，管理页字段选择、角色、授予详情均显示「参缴单位承担金额」。M13 employerAmount 保留「福利单位承担金额」和 00131 既有保护。跨域混选、单位独读、用福利读查参缴或反向查均须拒绝，升级后旧名、旧号和旧授予原值不变。税费读角色无写字段，办理角色仅授表中写字段，纯动作读写字段均空。Go 要求同一写动作一次所需全部字段被一份授权覆盖。原值未传且原样保留不算修改，清空计入实改，缺必填、伪造字段、无字段却调用写字段动作一律拒绝。调用域分别核对应读及办理，原件、原作用段及新稿逐项相交。X03 对办理时用过的事实和字段取快照，后续不能改指新对象。

- F 按 [519 §1](519-payroll-group-access-contract.md#x03-payroll-group-intents) 对 `payroll-target` 传实际 PayrollAttribution，逐段含无行、零行、旧组、新组、原成员和追加涉及成员。试算与拟发核 read、run，准备再核 seal，保留 requirePreparation 的任职历史及来源前置，confirm/cancel 仍经 authorizeSettlementCommand。反向核读和 reverse，不能用 seal 代替。累计写另判累计读和原工资读。存量企业职责仅旧动作旧边界。旧 tax.assess、contribution.assess 不授新读写，旧给定金额写口按 F 同版切换，旧原件走原合同。
- F 在税务评估、承诺、所得确认及重演核确切人员、范围、登记版和原清单。E 从参缴义务、关系、险种、缴费期、承担岗和证明取每份账户事实，U1 的社保 U1-S、公积金 U1-H 分别核。跨账户换版两侧都判。封存的内部用途只供 M11、M12 同事务使用，普通工资经办不因此获原账或外部办理权。用途、标识、金额及服务端原件必须匹配。F/E 仍负责原表和事务，A 只显示获准投影。

### 8.3 事务、恢复和联验

对应 [X03-BR-024](032-cross-module-responsibility-scope-matrix.md#x03-br-024)。

1. 按 [D 同因排查](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739276267)，管理命令沿角色日程锁、主体有序锁、必要版本锁和原提交回执。业务事务沿 Guard、Bind 和最终 ValidateUse，原子提交前复核每项动作、窗口和字段。管理变更与业务共用主体守卫。锁后取时钟，代理截止即失效，等待后回滚全部业务写入。会话活动更新后不再取业务锁。授权配置的截止与追溯业务日分开。

   同因排查覆盖代理、非根、委派、角色增改删、版本发布与停用、撤回、管理回执重投和恢复。代理与非根分配不走本职优化，保留委派依据与期限。改停须保留在用引用、实际停用版本排他锁及跨日重验，撤回按原授权和管理权核，恢复核旧新管理员，皆不套根首授优化。回执重投仍经同一管理命令锁序。以相同角色范围字段被锁、停版在前或在后、撤销和同号重发作对照，分别记录首败与实际阻塞对象。
2. 在同一主体持有不相干国家角色时，分别锁该角色、范围和字段版本，重验第 7 节人员登记与核身读。另持有无关账号策略锁验首授和办理，持相关范围锁验相反结果。管理首授在 lockManager 互斥及角色日程保护内，由已验会话身份与 management_root、初始化摘要核定根管理员，不能凭登录名或请求认定。保留发放人与目标的有序主体排他锁。根管理员 grant.issue 不依赖自身业务授予或委派，lockManagement 不扫该人的业务版本，按 kind、ID 有序锁定提交与生效日实际发放的角色配置、范围和字段版本并核一致，再按 noObjectGrants 验会话、管理权、目标及期限和提交终检。该限定同时覆盖 management.go 首次取锁与 assignment.go 的 changeAssignment 二次取锁，仅在已核根管理的本职首授内部传递，公开底层调用保持原锁。身份不符不得走简化分支。委派仍按原上限与必要锁。以发放人自己另兼国家职责，分别锁不相交的角色、范围、字段，首授须在释放前完成。改锁任一必要版本，首授必须等待，锁后失权拒绝。通用 Guard 当前经 ReadGrants 锁本主体全部版本，不把人员专项结论外推给工资。新增税费单域入口由 F 在组合根给同事务绑定 access/infra/postgres.Store.StatutoryGuard(ctx context.Context, tx pgx.Tx, c access.Credentials, actions []string) (access.Guard,error)，只接受本节税费动作的非空清单，先按用途和需要的动作限定授权，再按稳定次序共享锁定关联版本。多域联合入口取齐实际需要，保留原主体、原范围、所有有效时段及终检，不能用无锁快照避开竞争。
3. 列表先逐行授权再计数和聚合，详情、导出、历史、差额、链接目标、错误和回执重判。按 032 §9.4 同时裁掉能推回受限值的合计、净额、税、累计及标识。只给工资扣项不附来源。三域受限与不存在的原件或业务回执统一 404，已可见而缺动作 403，参数非法 400，获权后版本过期或同号异载 409。管理分别用 ACCESS_DENIED、ACCESS_INPUT、ACCESS_CONFLICT，工资拒绝用 M10_FORBIDDEN。拒绝不回敏感值。敏感响应禁共享缓存，失权重读、清返回栈受限内容，迟到响应不得恢复。
4. X03 管理 submissions 沿 canReadResult 验当前管理权，失权 403，未找到 404。已撤个人业务权仍允许获权管理员查原发放回执，grant.issue 原键同载只回原结果，不恢复授权，异载拒绝。M10/M11/M12 的 command-receipts 命令回执 GET 按原实例、主体、请求、原动作和原件读权判定，不重办。POST 同键先判现权，再按原动作、对象、版本和载荷查回；相同返回原回执，异载冲突，不得先按当前头误拒成功重送。未提交保持待核。只撤办理后原件 GET 仍可读，动作回执不可见，重送拒绝。撤读后旧号和旧页不泄露。已提交记录不能改归属。两种先后顺序和断联、重复、故障回滚均核三域、回执和事件净增。
5. 隔离库先按 032 §8 验首授权至原毛薪 8,561 元，再用 2025 年独立样本。分别撤试算、封存、反向、税评估、确认和单账户核定，复测错人、同号异类、双岗、撤一份留另一份、授权到期、跨组与单位金额反推。首笔 R07 预期 18,046.50 元，R08A 净增 1,828 元。须同版真实端口，夹具与菜单分列。管理页同构建对照直接首聘范围、按组授权，测 1440×900、原生 200%、键盘、取消和原行返回。C 在 D 窗口按 003 另验 4380，备份、旧构建、原卷、恢复和旧号回查单记，未实测不作已交结论。

## 9 兼岗与当日部门复核 · 321 第 3 批 C

### 9.1 管理与办理

对应 [X03-BR-025](032-cross-module-responsibility-scope-matrix.md#x03-br-025)。00139 仅在连续 00138 后由 upgrader 运行，复用 00133 的 direct_hire_scope 具名明细。保留 00134 的权限函数为旧组合校验。范围 additional_job，目标号等于范围版本号。同实例一人、一雇主、一部门，未提供、错号、缺失或歧义均拒。仅根管理员本职发放，不入委派、初始化或普通业务权限投影。按第 7 节角色、范围、字段和授撤入口，按姓名及现号辨人，切换类型清三项，授权与回执按现权显示。沿用 hirePersonId、hireEmployerId、hireDepartmentId，未新增请求字段。角色各时间段固定动作及范围身份，停用、空档及撤完仍不可改变，换目标另建。原修订和撤回日志保留。

| 动作常量与值 | 只读字段恰为 | E 传入事实 |
|---|---|---|
| AdditionalJob，assignment.additional.job | arrangement、basis、department、job | J1 原部门各段及拟任部门分别核 |
| AdditionalJobTarget，assignment.additional.target | arrangement、basis | 仅拟任部门，不能查询已建任职 |

两者写字段均为空，单动作角色。Store.EmploymentAllowed(ctx context.Context, tx pgx.Tx, actor, action, person, employer, department string, candidates bool, fields ...string) (bool, error) 沿同事务全 Guard 和 Bind，candidates=false。不得按空目标探测。按首授版本、实际角色各排期、范围、字段、会话和三项明细核整份。禁止拼接。仍有效的另一完整授予可接续。守卫错误中止，未获权与不存在同形，业务已可见但无办理权拒绝，旧版本或同号异载冲突。提交和交付前含嵌套守卫执行 ValidateUse。根首授按第 8.3 节取锁，办理全守卫仍锁本人其它职责，另一人不共享的版本不相关。

E 依服务端真实任期逐段核 JobOnly、无岗位、非并行、同工作关系和引用版。原岗及已建任职查 EmploymentQuery，候选逐件核后才计数。新成功摘要由固定动作和完整请求确定，旧件不回写。先核原号与摘要，再由原 J1、原版本、原作用段、目标实际采用和 J2 交叉核原通道。禁止按当前头补洞。换号同业务另核新办和原件，不重写。ResolveHire 读终态，原件另核历史。F 负责启动准入及共享生成，E 负责业务消费，C 负责授权端口及管理。

### 9.2 取值日和交付日

对应 [X03-BR-026](032-cross-module-responsibility-scope-matrix.md#x03-br-026)、[X03-BR-027](032-cross-module-responsibility-scope-matrix.md#x03-br-027)。服务端 QueryTerm.CurrentDay 是取 CurrentDepartment 事实的北京时间日，缓存沿原取值日。实际 department 范围的任职读与目录读、基本工资 read 和 history 分别登记终检，长期有效也登记。真实任期、归属和合法日期缺一不可。以交付时数据库北京时间日比对，不能用业务日或守卫创建日。跨日排除依赖该事实的允许，按动作、整份字段及有效窗复核独立允许。当日已匹配拒绝优先。对今日部门谓词另保留其它条件吻合的潜在拒绝，跨日仍生效则中止重读。直接导入拒绝在数据库不合法，故障模型另验。

- 工资 BasePayRights 中的导入部门也依当日事实。定向允许的整份字段须含 amount，正式历史另含 awardHistory，00069 旧导入历史沿原 amount，拒绝不因缺允许字段而失效。F 在工资 assignmentRights、考勤旧任职读及 legacyBasisVisible 一并传 CurrentDay 和 DirectedOnly=true，排除所有原先缺日不命中的人群，包括不限级别。非经办查原核定须同时有当前读和历史读。保留原管理日、人群和服务判断。
- E 仅在普通 PayAssignment 的 serviceRead 为空时设置 DepartmentIsCurrent=true，Department 与 CurrentDepartment 同源。此时 EmploymentQuery 的旧 instance 部门谓词也按当日复核。无任期限制的历史导入仍可指向真实任期。无部门谓词不增日期要求。原作用段和服务入口不设置该标志。两个标志均为内部事实，不接受浏览器输入。

### 9.3 管理会话收尾

对应 [X03-BR-028](032-cross-module-responsibility-scope-matrix.md#x03-br-028) 与 [013](../m02/013-m02-technical-design.md)。Manage 的新办和重送、ManagementResult、ResolveManagement 含封闭、ManagementView、QueryTargets、ScopeCandidates 含税费、HR 服务与工资，共六个公开方法九处成功收尾。入口沿原认证、跨站请求校验、管理锁、主体及必要版本锁。业务完成后在 manager.finish 以实例、管理员、会话锁定未撤销行，取本次触碰前空闲和绝对截止的较早者。活动仍记原认证时刻，取最大值且不超绝对截止。随后只做终检，不取业务锁。以最后等待后的数据库时刻严格小于上述截止为准，并保留管理有效期、代理截止和选择日复核。

无行、已撤、到期返回 401，数据库错误保留。任一错误清公开方法返回值，包括已读取旧回执、候选预填及提交失败。活动、业务、成功回执和审计同事务回滚，旧回执不变。不改变普通业务守卫、人员名录、导出、退出或运维恢复的会话处理。

### 9.4 事务内认证、会话终检和快照

对应 [X03-BR-029](032-cross-module-responsibility-scope-matrix.md#x03-br-029) 和 [N5 矩阵](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7746420935)。本节扩展 9.3 的适用范围，保留管理页自己的代理、日期和终检。普通读已提交的认证和管理预读在读行至取钟间仅有空闲期限越线时，按同凭据取新可见行再核一次，保持原身份、状态、撤销、绝对期限与请求校验。

- 活动在业务完成后锁本实例、主体、会话未撤行，取实际空闲与绝对截止的较早者。原认证时刻记活动，不倒退。事务局部参数只保留随机事务及守卫标记与按身份摘要区分的首次活动前截止，不放宽当前行期限。保存点释放保留，回滚取消。复用连接不得复用旧绑定。外层在活事务内复核仍生效的子决定。
- 被动验收不锁会话、不更新活动。按实际身份去重，一批取会话，随后取同一数据库时刻核全部会话与授权。若此间出现新的旧空闲截止，按身份及所见截止复读整批，未延则拒。受原请求期限约束。逐对象决策不逐行取会话。退出先锁排期再锁主体，按撤销前实际截止复验，保持原事件、策略号、活动时刻与提交后通知。
- 一致性快照内无法确认其它请求的合法续期，旧空闲在事务开始后越线且未见明确失效时，返回 ErrSessionSnapshotStale。原事务结束后，由外层域丢弃全部值，仅已核纯读按原期限、原请求和凭据重新认证、核权、组装一次，不再续期。含已有序列化重试合计最多两次。已撤、绝对到期、失权直接拒绝，数据库错误保持原分类。写入、草稿、审计、导出、封闭及提交未知都不重放。显式业务拒绝仍以原事务约定及终检成功为提交条件。

### 9.5 普通人事授权与个人核定读取边界

本节和第 9.4 节细化 [X03-BR-029](032-cross-module-responsibility-scope-matrix.md#x03-br-029)。第 9.3 节末句仅说明该节的管理调用边界。普通业务、名录、导出和退出适用第 9.4 节，运维恢复仍沿原约定。逐对象读取只按绑定计划核请求、作用日、目标与字段。父级认证时刻不能代替较晚的子级认证时刻。交付或提交前须以同一数据库末钟复判仍生效的父子决定。

- M04 经原 `EmploymentAllowed` 调用，传当前守卫绑定、实际事务及原目标。普通分支先核主体、实例、物理事务和认证成员。仅候选可忽略尚未选定的条件。具体目标未给某一维时，该维必须不限。每行须满足原动作、原三项目标、`arrangement`、`basis`、本次所有字段和动作必需字段。地点动作另需 `location`，调动、新增任职及并行关系另需 `department` 和 `job`。
- 只在上述完整匹配行中区分无行、存在永久权和最晚有限截止。初判及事务末验均须严格早于有限截止。不同调用各保留自己的必要决定。父守卫直接查询，即使换成保存点句柄，释放或回滚后都归父级末验。另认证的子守卫在释放后保留，回滚后连同子结果剔除。仍需交付的内容由 M04 经父守卫按原修订、目标和字段重核，拒绝或报错均不交付。直聘兼容、兼岗两权、录用及定向查询沿各自合同。
- 第 9.4 节的一致性快照重读在 M09 本次仅启用 `AwardOriginal` 和 `AwardReceipt`。按原请求时限和 15 秒取早，独立前置活动只做一次，失败不重试。两次读取各自新建可重复读事务，按原凭据重新认证、核企业、取时、按原修订及现权重建结果，均不续期。回执另限实例、主体和原提交号。每次仅在事务成功后交值。
- 仅前次事务已结束且明确因 `ErrSessionSnapshotStale` 或数据库 `40001` 失败时重读一次，两种竞争合计最多两次尝试，再遇竞争报版本冲突。失权、会话明确到期、业务冲突和提交未知不重试。失败清空金额、来源、比较、经办信息及提交号。其它查询不扩用，恢复、封闭、审计和写入不重放。
