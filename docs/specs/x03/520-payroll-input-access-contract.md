# CHNHCM-520 计薪输入、来源与工资结果授权技术合同

状态为方案草案。适用 [321 第 2 批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batches) 的 [#160](https://github.com/jacksonlee411/CHNHCM-P/issues/160)，现行核对 `main@a710b2c6`，对应 [032 §7](032-cross-module-responsibility-scope-matrix.md#x03-payroll-input-batch2)。不更换 [519 第 1 批读、试算与撤权](519-payroll-group-access-contract.md)。Go 接口、动作及字段名是候选，评审通过后按此合同发布，未接线时不得以目录动作代替实际数据权限。

<a id="x03-input-current-and-ownership"></a>

## 1 当前缺项与模块接入

本节对应 [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012) 至 [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015)。

| 当前事实 | 本批处理与唯一执行者 |
| --- | --- |
| X03 管理目录已有 `payroll.configure`（现行期与项目映射）、具名组 `payroll.read`、`run`、`seal` 和 `publish`。尚无一次输入及新规则的独立范围与字段规则，现行 Go 通用工资校验只容工资金额读权与空的写集合 | F 扩充动作目录、范围候选、角色与字段发布、实际授予和委派上限校验。使用安全管理当前菜单、同一角色／范围／字段及审计存储。候选使用服务端动作目录，字段与范围补中文显示及正反例。不通过原 `payroll.configure`、试算或金额读取授予新动作。 |
| M10 工作台用实际任职、个人基本工资读、具名 `PayrollAttribution` 等前置，老入口不能让无工资金额权限的录入人打开一次输入 | C 持有规则、日历、组成项、实际归属、一次输入、修订、采用和回执。一次输入菜单、查找、命令与结果页能力分开；C 以同一事务解析并锁定真实对象，调用 F 后再写入。A 消费 C 已裁剪的字段、行为和返回上下文。 |
| `PaySourceRead` 只覆盖薪酬计划、职级薪标、职级。Worktime GET 当前先试确认动作，再可回退到 `payroll.read` 和 `payrollTimeRead`；其 `Publications.Current/Original` 是源事实内部读取，不是用户鉴权 | E 持有出勤／缺勤确认与福利扣费，组合根按 E 源入口方案接现权。对本批 Worktime 现行同一确认量的 GET（含原修订）替换工资授权回退，避免页面隐藏后仍可通过旧 API 读取。原确认经办要求的权限、M04 任职及 M10 内部采用保持；新独立读角色回归原件。税费、参缴和既有 319 制度读口不在此替换中。 |
| M13 首个个人扣费事实由 E 建立，不能把工资行、付款人或日历当作其可读来源 | E 已定 411／412：参与按人，每笔确认的个人费用必须明示唯一给薪任职及其来源修订。传人员作一致性检查，不作读权兜底；C 持有采用，工资读取另按归属。F 不创建费用事实，不读 E/C 的私表。[E 的身份与接线](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7627720089) |

[X03 动作目录](../../../internal/contexts/access/application/management.go) · [X03 权限匹配](../../../internal/contexts/access/infra/postgres/access.go) · [现有 Worktime 原件 HTTP](../../../internal/bootstrap/worktime.go) · [Worktime 公开采用](../../../internal/contexts/worktime/public/publication.go) · [现有制度来源读](../../../internal/contexts/access/public/pay_source.go)

治理须同时满足 Go 和 DB。当前 `access.check_binding` 的 trigger 经 00058 调用 `access.valid_permission`，既有 00080、00114、00120 分别承接具名范围及后继动作。F 在方案通过、按全局登记簿取得编号后，用新增 goose 迁移扩展该函数，新动作使用闭合的允许范围／字段组合，旧动作委托上一版；不修改已交付迁移、不批改原授予。角色发布、候选选择、委派和实际授予同时使用同一限界。应用启动前由正式 upgrader 完成依赖；验证升级后旧授予和回执保留，未经治理的同名动作／目标直接写绑定也拒绝。F 的提供方候选不提前切 E/C 的业务路由。[现行绑定校验](../../../db/migrations/00058_access_grant_versions.sql) · [计薪归属校验](../../../db/migrations/00080_payroll_attribution_scope.sql) · [现行来源校验](../../../db/migrations/00120_access_pay_source_object_scope.sql) · [全局迁移登记](../../../db/migrations/README.md)

<a id="x03-input-intents"></a>

## 2 Go 判定、发放和最小字段

对应 [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012)、[X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) 及 [X03-BR-014](032-cross-module-responsibility-scope-matrix.md#x03-br-014)。候选在 `internal/contexts/access/public` 包发布下列应用函数，不扩展 `Guard` 接口或复制角色合并算法。函数最终调用同一个 `Guard.Decide`。新动作和事实类型须同时匹配，拒绝用通用 `payroll-target`、空事实或旧的企业权限绕过。

| 角色动作 | 公开 Go 候选和提供方 | 发放范围及最小字段 |
| --- | --- | --- |
| `payroll.rule.read`、`payroll.rule.maintain` | `PayrollRuleAccess(ctx, guard, action, fact PayrollRuleFact, changedFields []string) (Decision, error)`。M10 提供实例、企业、实际规则修订、日期范围和原新配置共同影响的归属段。 | 复用 `PayrollScope`。规则内容是同一份不可拆开授予的 `payrollRule`，读保留范围所需的识别字段；采用者、计算结果和原工资不在其中。不把内容的子项当成可独立授予。 |
| `payroll.input.read`、`payroll.input.submit`、`payroll.input.correct`、`payroll.input.withdraw` | `PayrollInputAccess(ctx, guard, action, fact PayrollInputFact, changedFields []string) (Decision, error)`。M10 提供实例、企业、精确任职、工资期、目标成员日历及修订、元素、本条确定的生效区间、处理指令和全部真实归属段。已存在的事实带输入号、原修订及原范围。 | 复用具名组作用域。候选可改字段为 `inputOperation`、`inputAmount`、`quantity`、`inputUnit`、`inputRate`，仅发布对象合同实际字段。`inputOperation` 是附加、覆盖、按实例算零、停止处理，不是送交、更正或撤行授权。`amount` 不属于输入。原目标任职、日历、元素、起止是此次输入定位，不在更正时重指；误置时撤旧另办。撤行不改字段，单列动作。 |
| 已确认出勤、无薪缺勤量及已确认个人扣费来源读 | `PayrollOriginAccess(ctx, guard, action, fact PayrollOriginFact) (Decision, error)`。E 提供实例、企业、事实种类、真实任职及原任职修订、实际人、业务日／期和原版本；Worktime 键是任职、月、类型，原号另核修订。M13 传个人费用键、原修订、给薪任职及其修订、所属期和个人实扣用途，且本人身份一致。 | 出勤 `worktime.attendance.read`、缺勤 `worktime.absence.read` 各授 `quantity`（整月总量和单位），独立 `workDates` 决定可见实际日期，`sourceAudit` 控制经办与记录细节。个人扣费 `benefits.deduction.read` 授 `deductionAmount` 等实际本体字段。复用指定实际计薪任职或明确的来源企业范围；不以同人另一岗、工资组或参与授权兜底。M09 制度继续用 `PaySourceRead`。 |
| 源端确认、更正与撤回 | E 在来源事务解析真实任职、期和原版本；Worktime 确认与更正继续使用各自既有 `worktime.attendance`／`worktime.absence`，不改其现有企业及 `quantity` 前置。新源端撤回及 M13 命令使用上面的来源事实形状，由 E 执行，F 登记动作隔离。 | 候选分别为 `worktime.attendance.withdraw`、`worktime.absence.withdraw` 及 `benefits.deduction.confirm/correct/withdraw`。角色按来源种类、实际对象和动作各授。撤回用确切原修订，不写数量；M13 确认／更正个人扣费仅该动作并覆盖 `deductionAmount` 写字段。读取权或 M10 撤行不授权源端撤回。E 在自己的原单确定发布编码及实际字段后在 #160 回写，未接入不声称已支持。 |
| 工资金额、原行及试算 | 原 `Intent{Kind:"payroll-target", Attribution:&actual, ...}`，保持 519。C 建立来源检查与结果检查的交集，不用 `payroll.read` 或 `run` 去取替代来源字段。 | 原有 `payroll.read`＋`amount` 和试算 `payroll.run` 各自发放。金额是获权结果，不是输入字段、原来源成本或费率。无来源权时不用比较结果、选择器、标签、隐藏字段或可还原数量的派生细节兜底。 |

技术上的目标 ID、日期或期来自服务端业务查询，浏览器提供的标识仅定位。空归属、重复／不相容的目标标识、无效客户或企业、用途或具体源事实不符时拒绝。原件以原修订定位，业务日决定读哪一份事实，而授权时刻始终取当前请求。当前来源读首先保护实际人、任职、期和来源种类；获权后原事实不存在才可返回「未确认」，不把缺权或原号错配写成缺确认。精确原件请求必核原修订。保持原有角色生效及代理期逻辑。授权委派必须由同一有效委派覆盖所发角色动作、字段、具名范围和有效期，沿用 028 按份发放和撤回。字段上限互不相容的动作分开发放，录入菜单同时要求明确的输入读以带原值，不由办理动作默认附送。不给现有角色自动加新动作或字段。

一次请求中的多组对象，对实际每组分别检查；各组返回的字段取交集，一个组的字段不能拿另一个组补足。每组完整写字段必须由同一份有效授予覆盖，不能把仅可写量的授权与仅可写值的授权拼出同一条命令。M10 对照原值解析真实变更，不能采用浏览器自报的变更清单。原号历史读取按原范围和查阅时现权，候选预览不能用来读旧记录。业务判定与权限分开。

| M10 解析范围的顺序 | 判定边界 |
| --- | --- |
| 先确认定位 | 工资期限定记录所属期，目标成员日历 ID 与采用时实际修订限定哪本日历。用 M10 持有的任职与实际在岗、组份额和日历有效段逐段交集，再核元素和输入指令。只改支付日不是切换目标日历、所属期或归属。两本同月日历不能互换。用于授权的每份事实含实际组、成员日历、修订及有效区间，不能简化成请求的某一天或仅看第一组。 |
| 再确认影响 | 缺结束日按 C 实际解析的所选目标日历范围处理，不代表对其他日历授权。显式区间或停止影响到多个有效段／目标日历时，必须先列出真实被影响的日历与实例及全部组（无工资行的有效段也列入）；无法确证范围就不办。合法同范围的覆盖 300、停止无行、撤止恢复 300 由 C 依据联合合同验证，F 只判范围。新办查实际目标，更正与撤行分别查原修订的和当次真实影响的范围并求交。 |
| 配置向下追引用 | 新建规则至少明确一个具体适用归属。公共规则变更由 C 追到直接、间接引用该版本的处理列表和原／新日期段内受影响组；读策略独立。未获 B 权不能修改覆盖 B 的规则，即使 B 尚无已算金额。新组以后采用同一规则时核新采用的真实组，不能从先前配置发布者的 A 权继承。已有明确旧采用保持原版本。 |

[现行逐段查归属](../../../internal/contexts/payroll/infra/postgres/attribution.go) · [221 日历、计薪归属与采用](../m10/221-award-delivery-adoption.md#pay-groups) · [D 采纳的联合顺序和反例](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7627694255)

<a id="x03-input-projection-and-transaction"></a>

## 3 在每个实际入口执行与验证持久结果

对应 [X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) 至 [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015)。

- M10 的输入列表、搜索、详情、修订和请求回执各读当前权限。录入端候选目录先按识别权与实际允许的任职、项目和日历裁剪，再计数与分页，结果原件不能作为输入查找的折中回显。加写动作不自动带出读取字段，录入菜单同时要求明确同范围读权。成功回应只含本次获权输入事实，不回显工资金额、差异、试算动作或来源提示。导航能力不替代对象或字段许可。
- E 按**已选任职和所属月**提供可读来源的正常「职务信息 → 工时与税费」入口。现行 `GET /api/v1/worktime/assignments/{assignmentId}/access` 中 `attendance`、`absence` 仍表示确认能力，新增独立 `attendanceRead`、`absenceRead` 和撤回能力。A 用读能力显示入口，表单动作只用同一岗月实际 GET 的 `canConfirm` 等，不把新只读授权映为 `u.write`。换月、还焦和确切旧修订均重新判当前权。只获来源读者以正常任职识别进入，无需工资、M09 金额或其历史许可。E 的两个 Worktime GET 对当期与确切原版独立按源权限，不留工资后备。税务、参缴的共用入口原合同不改。#036 先前的工资角色只读缺勤 200 是历史证据；E 切换的同一候选将旧用例改为工资角色的两个有效 GET 均 403，明确加该岗缺勤来源读权才 200 且无确认动作，其他分组和历史断言保留。
- Worktime 对外不直接返回整份 `Publication`。对同一确切岗、月、种类、原修订投影已获权的身份、数量与单位；实际日期、经办审计按字段裁剪。来源未授权不能得到“未确认”来猜是否有记录。前版只可查确实同类型且现权可读的对应修订，`absenceCoverage` 等跨类型引用要按那份确切缺勤原件的来源权限另查；仅有出勤读时不发送缺勤版本号或链接。旧确认经办仍读到本次确认／更正必需字段。M13 仅对实际给薪任职的个人费用返回授权字段，不从参与名单、单位份额或另一岗的等额费用推断。[Worktime 原路由](../../../internal/bootstrap/worktime.go) · [现行任职入口](../../../apps/web/src/features/payroll/AssignmentSettlementTasks.tsx) · [036 切换交接](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7627745308)
- C 在同一守卫事务读取不变的工资原稿，先用完整记录核算或重演（含原数量与单价），再在返回边界通过统一的实际白名单投影源事实。不得在 `replayGross` 或其他计算前删原数据，也不为展示改写存量。涉及 `/workbench` 和任职期详情的嵌套结果、`/trials/{id}`（含动作）、重演、试算和取消写响应、单／批回执、两版差异及导出，均走同一投影。获权的结果金额、归属范围、工资期和行号可回；未获权来源不带出 `attendanceRevision`、`absenceRevision`、`time`、对应来源号／版本、当次源单价、实际覆盖量、能还原受限数量的 `exact` 等中间组合及链接。原 561.00 元可读但不同时回本次源端 25.50 元和可反推 22 天的数据，省略不是零或“未确认”。E 自己在源端按现权读，A 只呈现 C/E 已投影内容。差异的两版须相关原工资金额均获权，来源还要分别核其具体版本。仅缺来源读权不阻止已经获权的 M10 内部采用或试算。[原稿读取与重演](../../../internal/contexts/payroll/infra/postgres/trial.go) · [原试算响应类型](../../../internal/contexts/payroll/public/trial.go) · [工资路由](../../../internal/bootstrap/payroll.go)
- C、E 的授权检查绑定当前请求的事务和同一客户、真实归属事实。提交前按守卫复核当前权限与期限，只保存原对象允许变更的列。重送已成功请求时先核当次权和目标，再按原成功事实回可读最小投影；只撤办理权但可读时同号写拒、仍可读。只撤该输入读权，重送所需的输入读前置不再成立，拒绝写并裁掉旧回执，不可借相同请求键绕过。C 负责同键异值与可否只办失败行。拒绝不写业务输入头、修订、撤行、采用、成功回执或试算；安全记录分开。F 不改 M10 的输入、历史表或去重键。源撤回后继先开放读取并由 C 验证按待补处理、保留旧采用，未验证前 E 不开放可改变计薪的源撤回命令。[D 已定切换次序](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7627799408)
- 不可办理的现权动作由服务端拒绝并适用当前域错误码。对象无权或不可用时用与同一入口缺失一致的响应，不带身份、金额、原号、源状态或可定位对象的细节；保留获权对象上动作拒绝的 403。向原页发送有效会话、CSRF、正确原件／版本和新的请求号，避免误把格式、版本冲突或会话问题当撤权命中。真实读、写、重放和回执均重查当前权。

<a id="x03-input-verification"></a>

## 4 实测设计与交接

使用可丢弃合成库、能从正常菜单办理的实际账号。第一阶段独评仅按下面的独立预期推演，不记为实测。F 单独核 X03 公共判定和角色发放，C/E 完成实际 API 后，F 与 A/C/E 用同一构建和角色执行菜单、直连 API、数据库原件对照。未接入的消费者不记为已验。用 [012 桌面和关键流程原生 200%](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)；不更改 4386 和 C/E 的验收原址。运行前 P53 重作业报 D 与 E 错峰。

| 规则 | 正向与可区分的反向证据 |
| --- | --- |
| [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012) | 具名 A 能更正仅影响 A 的规则；通过处理列表后续间接影响 B 且 B 无金额的共用规则，在只有 A 时合法写请求失败，齐权后保存后继，原版可查。通过正常安全菜单实际选岗组、发布角色、发放再生效；权限委派只有 A 或没有所改字段时拒绝。Go 和 DB 的不合规组合均拒，旧工资期、映射及角色回归。 |
| [X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) | 同期两本 A/B 工资日历。A 输入人从菜单在实际获权 A 日历送交 300.00、更正、撤行，不见 8,000.00 工资或试算。同一人另一岗或 B 日历原件不是 A 目标。以影响跨期 B 生效段的停止为反例，B 段无金额也要拒，原覆盖不变；齐权后按照联合合同得到覆盖 300、停止无行、撤止仍 300。无输入权的工资只读者不能送、改、撤。以两份同组授予分别只有量或输入值，实际同时修改两项须拒。 |
| [X03-BR-014](032-cross-module-responsibility-scope-matrix.md#x03-br-014) | 对同一真实任职和月份，Worktime 只读角色从职务信息进来源页读当前及原修订，不见确认、撤回和工资；工资只读角色仍可查对应工资，但用当前及原修订两个有效 GET 均被拒。补来源读才可回原件，不带异类引用。错岗、错期、错种类或无来源读的旧书签相同裁剪；源确认人可照原语义确认。C 验 561.00 已获权工资的详情、试算成功回应、回执、重演和差异，既不吐出 25.50 与可反推的 22 天，也不把出勤捏成零。M13 同人两任职的等额费用各按原岗，获权方 120 元确认、更正 100 元原件可查，不当作已扣工资。 |
| [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015) | 先使有效输入命令同号首送与重送 200 且只一件，明确真实原号和原版本。以两次独立授予复用：只撤动作同号写拒、原件读保持；只撤读权同号、旧原号、旧书签、回执不回显。另从仍开的旧表单以新有效请求号触发拒绝，区别于 CSRF、冲突及不存在。由未失权核对者按原号及计数查版本、回执、来源采用、工资及正式应付均不增；安全审计排除在业务写比较之外。另保留 #147 两组 8,000.00／800.00 及撤权回归。 |

C #158 持有规则、输入、结果、API 和整批资料。E #159 持有来源的原号及原入口；衔接前复核 M13 的真实范围和 Worktime 量读的授予方式。A #161 持有正常入口、焦点及既定中文词，按 C/E 服务实际输出核。B #162 的并发去重由其实际测量，沿同一授权矩阵造合法与应拒的组，不用输入维护人读取工资。联合决策、候选顺序和整批验收见 [#157](https://github.com/jacksonlee411/CHNHCM-P/issues/157)。
