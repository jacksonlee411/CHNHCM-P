# CHNHCM-520 计薪输入、来源与工资结果授权技术合同

状态为方案草案。适用 [321 第 2 批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batches) 的 [#160](https://github.com/jacksonlee411/CHNHCM-P/issues/160)，现行核对 `main@a710b2c6`，对应 [032 §7](032-cross-module-responsibility-scope-matrix.md#x03-payroll-input-batch2)。不更换 [519 第 1 批读、试算与撤权](519-payroll-group-access-contract.md)。Go 接口、动作及字段名是候选，评审通过后按此合同发布，未接线时不得以目录动作代替实际数据权限。

<a id="x03-input-current-and-ownership"></a>

## 1 当前缺项与模块接入

本节对应 [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012) 至 [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015)。

| 当前事实 | 本批处理与唯一执行者 |
| --- | --- |
| X03 管理目录已有 `payroll.configure`（现行期与项目映射）、具名组 `payroll.read`、`run`、`seal` 和 `publish`。尚无一次输入及新规则的独立范围与字段规则 | F 延展 X03 的动作目录、角色－范围－字段发布校验、发放与撤权后的公共判定，继续使用安全管理当前入口、同一角色/范围/字段及审计存储。不能通过原 `payroll.configure`、试算或金额读取授予新动作。 |
| M10 工作台用实际任职、个人基本工资读、具名 `PayrollAttribution` 等前置，老入口不能让无工资金额权限的录入人打开一次输入 | C 持有规则、日历、组成项、实际归属、一次输入、修订、采用和回执。一次输入菜单、查找、命令与结果页能力分开；C 以同一事务解析并锁定真实对象，调用 F 后再写入。A 消费 C 已裁剪的字段、行为和返回上下文。 |
| `PaySourceRead` 只覆盖薪酬计划、职级薪标、职级。Worktime GET 当前先试确认动作，再可回退到 `payroll.read` 和 `payrollTimeRead`；其 `Publications.Current/Original` 是源事实内部读取，不是用户鉴权 | E 持有出勤／缺勤确认与福利扣费，组合根按 E 源入口方案接现权。对本批 Worktime 现行同一确认量的 GET（含原修订）替换工资授权回退，避免页面隐藏后仍可通过旧 API 读取。原确认经办要求的权限、M04 任职及 M10 内部采用保持；新独立读角色回归原件。税费、参缴和既有 319 制度读口不在此替换中。 |
| M13 首个个人扣费事实由 E 建立，不能把工资行、付款人或日历当作其可读来源 | E 给出对象的真正人员／任职粒度、确认日期和原修订；C 只持采用引用，工资读取另按归属。F 不创建福利事实或公共人事工资引擎，不直接读 E/C 领域私表。 |

[X03 动作目录](../../../internal/contexts/access/application/management.go) · [X03 权限匹配](../../../internal/contexts/access/infra/postgres/access.go) · [现有 Worktime 原件 HTTP](../../../internal/bootstrap/worktime.go) · [Worktime 公开采用](../../../internal/contexts/worktime/public/publication.go) · [现有制度来源读](../../../internal/contexts/access/public/pay_source.go)

<a id="x03-input-intents"></a>

## 2 Go 判定、发放和最小字段

对应 [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012)、[X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) 及 [X03-BR-014](032-cross-module-responsibility-scope-matrix.md#x03-br-014)。候选在 `internal/contexts/access/public` 包发布下列应用函数，不扩展 `Guard` 接口或复制角色合并算法。函数最终调用同一个 `Guard.Decide`。新动作和事实类型须同时匹配，拒绝用通用 `payroll-target`、空事实或旧的企业权限绕过。

| 角色动作 | 公开 Go 候选和提供方 | 发放范围及最小字段 |
| --- | --- | --- |
| `payroll.rule.read`、`payroll.rule.maintain` | `PayrollRuleAccess(ctx, guard, action, fact PayrollRuleFact, changedFields []string) (Decision, error)`。M10 提供客户实例、企业、规则业务日、主体／定义及实际影响的完整具名归属集；已有规则带稳定号及版本。 | 复用 `PayrollScope` 的具名作用域。候选读字段为规则标识、类型及获权规则内容（`rule`），写候选为实际规则内容（`rule`），对象号、适用岗期或归属作为服务端目标核验。公共规则影响两个组时两组皆须允许，不能用首组、空组或名字替代。 |
| `payroll.input.read`、`payroll.input.submit`、`payroll.input.correct`、`payroll.input.withdraw` | `PayrollInputAccess(ctx, guard, action, fact PayrollInputFact, changedFields []string) (Decision, error)`。M10 提供客户实例、企业、确切任职、期、日历、元素、业务日及全部对应 `PayrollAttribution`。已存在的事实带原输入号及修订。 | 复用具名组作用域。候选字段为 `inputOperation`、`inputAmount`、`quantity`、`inputUnit`、`inputRate`，仅发布对象合同中实际出现的字段，`amount` 不属于输入权限。人员必要识别走独立 M04 识别，所述输入范围内才投影期、项目、版本及操作状态。撤行动作不改字段，单列办理权限。 |
| 已确认出勤、无薪缺勤量及已确认个人扣费来源读 | `PayrollOriginAccess(ctx, guard, action, fact PayrollOriginFact) (Decision, error)`。由来源所有者解析客户、企业、事实种类、实际任职或人、所属业务日／期和原版本；Worktime 用任职、月、种类和原修订定位。M13 的精确身份以 #159 原件为准，不无条件假定人员事实已经归到某岗。 | 出勤 `worktime.attendance.read`、缺勤 `worktime.absence.read`、个人扣费 `benefits.deduction.read` 按来源种类各授，分别只接受 `quantity` 或 `deductionAmount`。实际任职来源按既有指向指定任职的范围或该来源的既有企业范围发放，人员级原件若确无任职时按源端人员身份核，不降格为全企业。确认动作保留其同源、已有字段的必要回读，不赋其他类型。M09 制度继续用 `PaySourceRead`。 |
| 源端确认、更正与撤回 | E 在来源事务解析真实任职、期和原版本；Worktime 确认与更正继续使用各自既有 `worktime.attendance`／`worktime.absence`，不改其现有企业及 `quantity` 前置。新源端撤回及 M13 命令使用上面的来源事实形状，由 E 执行，F 登记动作隔离。 | 候选分别为 `worktime.attendance.withdraw`、`worktime.absence.withdraw` 及 `benefits.deduction.confirm/correct/withdraw`。角色按来源种类、实际对象和动作各授。撤回用确切原修订，不写数量；M13 确认／更正个人扣费仅该动作并覆盖 `deductionAmount` 写字段。读取权或 M10 撤行不授权源端撤回。E 在自己的原单确定发布编码及实际字段后在 #160 回写，未接入不声称已支持。 |
| 工资金额、原行及试算 | 原 `Intent{Kind:"payroll-target", Attribution:&actual, ...}`，保持 519。C 建立来源检查与结果检查的交集，不用 `payroll.read` 或 `run` 去取替代来源字段。 | 原有 `payroll.read`＋`amount` 和试算 `payroll.run` 各自发放。金额是获权结果，不是输入字段、原来源成本或费率。无来源权时不用比较结果、选择器、标签、隐藏字段或可还原数量的派生细节兜底。 |

技术上的目标 ID、日期或期来自服务端业务查询，浏览器提供的标识仅定位。空归属、重复／不相容的目标标识、无效客户或企业、用途或具体源事实不符时拒绝。原件以原修订定位，业务日决定读哪一份事实，而授权时刻始终取当前请求。当前来源读首先保护实际人、任职、期和来源种类；获权后原事实不存在才可返回「未确认」，不把缺权或原号错配写成缺确认。精确原件请求必核原修订。保持原有角色生效及代理期逻辑。授权委派必须由同一有效委派覆盖所发角色动作、字段、具名范围和有效期，沿用 028 按份发放和撤回。字段上限互不相容的动作分开发放，录入菜单同时要求明确的输入读以带原值，不由办理动作默认附送。不给现有角色自动加新动作或字段。

一次请求中的多组对象，对实际每组分别检查；各组返回可投影字段取交集，一个组的字段不能拿另一个组补足。每组实际写字段由 M10 对照原值解析，不使用浏览器声称的变更列。每一组内完整实际写字段应被同一份可用授予覆盖，沿用 `Intent.Fields` 的写入语义。创建核目标，更新同时对原人与新对象的全部受影响组核权，撤行核原修订与消除该输入实际涉及的归属。确切历史读取按原范围和查阅时的授权，不以当期归组解释旧输入。无原件编号的候选预览不能用来读旧记录。作用域解析与业务状态、项目资格、覆盖优先级和算术判定分别进行。

<a id="x03-input-projection-and-transaction"></a>

## 3 在每个实际入口执行与验证持久结果

对应 [X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) 至 [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015)。

- M10 的输入列表、搜索、详情、修订和请求回执各读当前权限。录入端候选目录先按识别权与实际允许的任职、项目和日历裁剪，再计数与分页，结果原件不能作为输入查找的折中回显。成功回应只含本次获权输入事实；不能回显工资金额、差异、试算动作或来源提示。仅导航能力不替代对象或字段许可。
- 真实来源链接需要来源现权同时满足原关联，工资原件也须可读。M10 从已保存采用的确切键调用来源拥有者作决定，仍按旧修订而非“最新同名”。不能把未展开的无权字段塞进 DOM、API 或客户端缓存。导出、批回执及局部汇总如有消费也要按同一读法。两版差异要求两边全部相关原工资金额可读，源明细按对应原件另外裁剪。合法查看工资金额本身不是对源事实读取的授权。
- C、E 的授权检查绑定当前请求的事务和同一客户、真实归属事实。提交前按守卫复核当前权限与期限，只保存原对象允许变更的列。重送已成功请求时先核当次权和目标，再按原成功事实回可读最小投影；同键异值与可否只办失败行归 C 的事务和原号防重约束。拒绝不写入业务输入头、修订、撤行、采用、成功回执或试算。用于拒绝审计的安全记录与这些业务事实分开。F 不改 M10 的输入、历史表或去重键，不预领迁移。
- 不可办理的现权动作由服务端拒绝并适用当前域错误码。对象无权或不可用时用与同一入口缺失一致的响应，不带身份、金额、原号、源状态或可定位对象的细节；保留获权对象上动作拒绝的 403。向原页发送有效会话、CSRF、正确原件／版本和新的请求号，避免误把格式、版本冲突或会话问题当撤权命中。真实读、写、重放和回执均重查当前权。

<a id="x03-input-verification"></a>

## 4 实测设计与交接

使用可丢弃合成库、能从正常菜单办理的实际账号。第一阶段独评仅按下面的独立预期推演，不记为实测。F 单独核 X03 公共判定和角色发放，C/E 完成实际 API 后，F 与 A/C/E 用同一构建和角色执行菜单、直连 API、数据库原件对照。未接入的消费者不记为已验。用 [012 桌面和关键流程原生 200%](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)；不更改 4386 和 C/E 的验收原址。运行前 P53 重作业报 D 与 E 错峰。

| 规则 | 正向与可区分的反向证据 |
| --- | --- |
| [X03-BR-012](032-cross-module-responsibility-scope-matrix.md#x03-br-012) | 具名 A 能更正仅影响 A 的规则。共用 A/B 在只有 A 时直接写失败，齐权可保存原版本和后继；没有输入、工资或运行可见字段。改一项无权设置也拒绝。核原配置版本、规则和业务回执数量。旧工资期、映射职责回归。 |
| [X03-BR-013](032-cross-module-responsibility-scope-matrix.md#x03-br-013) | A-only 输入经办人真实菜单提交 300.00 元、更正并撤行，原号和原版可读，不见 8,000.00 工资、合计或试算。真实工资只读者能看工资旧号但不能送交、更正或撤行。B 同名同额的另一笔不泄漏。更正迁出 A、迁入 B 或额外分摊 B 时，缺对应组或一个拟写字段即拒。 |
| [X03-BR-014](032-cross-module-responsibility-scope-matrix.md#x03-br-014) | 核算人有真正可读的 A 工资旧号及已确认 22 天出勤，但无扣费来源权限；先有一个完整角色证实原来源链接确实可用，再让受限角色从同一结果和来源端按原号对照。旧 Worktime GET 不再借工资权返回受限资料，原确认经办和明确获量读者仍能在现行菜单读。同额双原件、旧岗位的按原归属读、双版差额不同权、#147 两组 8,000.00／800.00 回归分开核对。 |
| [X03-BR-015](032-cross-module-responsibility-scope-matrix.md#x03-br-015) | 正常打开有权表单，另一真实账号成功撤对应权，旧表单以同会话合法 POST 服务端拒绝。对送、改、撤各有正向，撤销后比较输入、修订、业务回执、源采用及工资表前后零变更；再试本人的同号重送。撤读后重开已取证的旧书签、直接原号及列表，只有仍获权信息留下。 |

C #158 持有规则、输入、结果、API 和整批资料。E #159 持有来源的原号及原入口；衔接前复核 M13 的真实范围和 Worktime 量读的授予方式。A #161 持有正常入口、焦点及既定中文词，按 C/E 服务实际输出核。B #162 的并发去重由其实际测量，沿同一授权矩阵造合法与应拒的组，不用输入维护人读取工资。联合决策、候选顺序和整批验收见 [#157](https://github.com/jacksonlee411/CHNHCM-P/issues/157)。
