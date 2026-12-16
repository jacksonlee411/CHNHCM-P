# CHNHCM-041 薪资组入口、同义检索与准确返回技术规格

登记信息：[文档登记](../../governance/registry.json)。范围为 321 第 1 批 `wt-dev-a`；不代替 [040 业务规则](040-pay-group-entry-rules.md)、[221 M10 判定](221-award-delivery-adoption.md)及 [X03 授权](../x03/028-local-account-and-authorization.md)。本期界面原型可点选，不调用接口或模拟授权实现。[返回原型](prototype/041-pay-group-entry.html)

## 1 实施映射

| 规则 | 实现位置与字段 | 明确不变的权威事实 |
| --- | --- | --- |
| [M10-BR-040](040-pay-group-entry-rules.md#m10-br-040) | Go 目录 `objectcatalog/register.json` 的 `payGroup.name/aliases`、`payCalendar.name/aliases` 及各对象的现行表述。目录页使用既有受权列表，精确识别这一个稳定类型或其别名，保留模块和类别过滤。其他类型的部分匹配及视图分页语义不变。配置、历史、试算、X03 授予及相关错误文字同步；旧名仅作为查询词或历史原值。 | 目录接口、可见项目权、`payGroup`、`payCalendar`、`payroll.group` 及 `payroll_group` 等标识不改。M10 配置持久值、数据、能力、路由不改。 |
| [M10-BR-041](040-pay-group-entry-rules.md#m10-br-041) | M04 可读当前任期的浏览态复用不带任职的 `GET /api/v1/payroll/access` 菜单权合同，打开和返回职务信息时均取得新结果再显示入口，不复用应用壳旧值。禁止用不带组或期的定向 `access?assignmentId=` 筛掉仅按计薪归属获权的查询者。链接只带实际任职 ID；打开时 `GET /api/v1/payroll/workbench` 负责逐期、逐段和实际任职的结果与动作授权，成功后把实际 `period` 固定在 URL。 | 任职身份、日期由 M04 供给；本期、可用来源、试算权和金额由 M10/X03 给出；页面不推算日历、规则、归组或读取范围，不根据链接可见性或 URL 倒推权限。 |
| [M10-BR-042](040-pay-group-entry-rules.md#m10-br-042) | `Workbench`、`TrialFacts` 和工作台列表。结果以 `assignment + period + trial` 验明身份，明细链接按试算号、原序号和来源种类标识。归组沿 `membershipRevision/memberLine` 旧书签，核定沿 M09 准确的 `award/awardRevision`。返回使用同标签历史条目、允许的查询参数和共用焦点恢复。 | M10 使用当前动作权、历史权及原采用校验，M09 核来源的当前读权。仅在各域确认后展示其获权结果；路由、快照、缓存、显示权限与返回状态均不能代替 Go。 |

## 2 页面、定位与权限

- 目录查询的精确类型优先只对薪资组词条生效。比较首选名称或该项已登记别名，英文大小写和相邻空白可归一；先定位稳定项，再应用合法列筛选。被筛掉时是空结果，不拿别项冒充它。查询「薪资组成员日历」及其旧全称仍匹配 `payCalendar`。现有查询、列组、触发链接和返回做法沿目录，不改共用表格协议。
- 职务信息沿公共页面的内容区与 `rememberDetailOpener`。用固定单段任职 ID 表示同标签来路，只在由该入口实际导航后显示返回职务信息。工作台在该来路上的选择与试算成功回执保持来路和原工作台条目，这样单次返回能回到原职务信息及原 URL。新标签或粘贴地址无同标签来路，走工作台常规返回。当前任职仍可读但入口失权时聚焦职务信息可用区域，旧动作不闪现。历史任期来源本身不据此展示现行工资入口。实际月份由工作台显示，尚未发布本期或该任职无本期内容时保留同一任职并反馈不可用，不读另一岗或期。
- 任职入口未带工资期时，先把 Go 确认的期写入地址，待带期的新读取通过才呈现试算链接、来源和办理控件。等待读取不妨碍返回。试算链接使用已确认的岗、期和原号。
- 试算向来源下钻及返回时，对当前访问重新读取工作台可见任职和所选试算。结果、下钻及返回期间未确认权限时不复用上一次内容，迟到的旧访问响应也不得恢复。保留 `memberLine` 为零基书签参数；业务原行号 `试算号/行序号` 为一基。焦点标识由试算号、原行和来源种类共同确定，同一采用拆成两行也不混淆。旧归组地址无唯一采用时不选最新；同一工作台中的直达归组书签能去掉源参数回到原试算。M09 独立核定书签没有试算身份则按 M09 本域返回，不能由同一工资核定猜所属期或试算。回到工资页只聚焦当前仍存在的原来源链接，且不得抢走用户等待时已主动移动的焦点。失权用获权结果标题或实际错误。不展示撤权试算的内容及联算合计，允许返回原合法列表。
- 定向工作台 404 只表示本期任职工作台不可读。若书签明确给出唯一的 `assignment`、`period`、`trial`，该次访问另读既有 `GET /api/v1/payroll/trials/{id}`，只有返回的三项身份全部一致才显示裁剪后的可读原结果。工作台没有可读任职时不显示本期输入、合计、历史来源入口或办理动作；不会使用早先的工作台结果拼凑。403、401、无精确书签、原试算被拒或身份不符均不猜原件。仍可读的独立原试算随工作台既有刷新机制复核当前权限。
- 包含试算号的书签若重复提供任职、期或试算号，普通获权与上述原号分支均拒绝歧义，返回工作台时不带重复原号，也不从两份身份中选一份。归组链接以 Go 已确认的 `assignmentId/periodId/id` 填入三项身份，并使用实际原行的归属修订和行位次。两次试算金额及归属修订相同、仅支付日不同也不能串原件。
- 工作台列表只用已经应用的 `ref`、`primary`、`sort`、`page`、`pageSize` 和工资 `period`。切换到新工资期等待读取时，虚拟表格在新地址下不得显示或打开上一期的行；读回后，行链接使用本次确认的工资期和任职。真实切期使旧页面尚未完成的人员检索和原号查看失效，原地址再次出现不恢复这些请求。浏览器快速返回若取消了尚未呈现的切期，按实际回到的地址重新核权读取，保留此前已经应用的查询和页码；再次选择同一期应正常生效，返回后才输入的搜索草稿不由旧响应覆盖。工作台返回保留这些值并让当前获权目标行浮现、还焦；无权行按现权丢弃，页越界沿服务端有效页夹定。夹定只校正页码，同一次还焦跨地址校正保留，不重置期间内用户主动选择的焦点。当列表重新读取失败时原合法条件继续可重试。已存在的正文独立滚动、键盘导航、移动/桌面分支及离开保护均沿 [012](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)；按日对象身份及历史沿 [121](../m02/121-dated-object-admission-matrix.md#payroll-dated-admission)。
- 按原提交号确认已受理的结果不自动覆盖当前的非同岗同一期职务来路或归组原件。用同标签、分主体的导航引用在离开源页后保留「查看已确认的试算」，不保留金额、权限或试算回执内容。控件不带工资原号。主动打开先读确切原试算，只有 Go 确认获权且岗、期、试算一致时才打开；失权停在原页及安全可用控件，不生成含撤权原号的地址。工作台若已因整体读权退出而收到 401 或 403，旧原号读取即使较早成功也不得导航。单个当期任职的 404 不替代原号的独立授权。此次打开和返回不重复提交。看过核定原件再返回仍能回原查回控件与职务信息。

## 3 运行、持久化与验证

本批不加数据库迁移、事件、业务字段或 API，新旧数据使用同一现行实现。目录只读、原件及导航都不写业务；执行、取消试算及任何后续更正沿现有接口、幂等与现权规则。相同候选以真实 Go/API、PostgreSQL 合成样本、实际菜单及键盘运行，不用 mock 或健康检查替代。

| 规则 | 核对步骤及独立预期 |
| --- | --- |
| M10-BR-040 | 从目录正常菜单按四词查回同一个对象键。与排除 M10 的现有列筛选组合应为空集。成员日历旧全名另命中；核薪资组配置入口、公开错误和原件字段标题，无「工资组成项」误替换。桌面 1440×900、原生 200% 查与返回。 |
| M10-BR-041 | 从「人员」列表正常进入合成人员的兼岗，按真实本期及任职进入工作台，执行或查获权试算后返回。用仅薪资组 A 授权的只读者走本组可读岗，不能执行；同一人 B 岗须拒绝且能回可读职务信息，不泄露工资字段。不在任、无本期输入和撤权均不换岗。核原 URL、可见焦点及与同构建参考页的控制区和滚动。 |
| M10-BR-042 | 用 225 双岗、319 两期工资原行，在 1440×900 与有界面 Chromium 原生 200% 从原行用 Enter 钻归组或核定。同标签页面返回按钮、浏览器后退分开验。加第二工资行、旧 `memberLine=1` 书签及没有工资来路的核定直达。第二归组行打开期间由另一会话撤该期读权，再用浏览器后退；在新响应确认前不显示旧金额、合计或链接，不被迟到响应覆盖。检查真实响应、原岗原期原行、原筛选查询和焦点。撤权前后的原件、列表和旧书签分别读，保留 404/403 或许可后一期 200 的证据。 |
| M10-BR-042 | 原 A 组仍可读但当前 B 组不可读、未授 M09 历史的 C 角色，用同一任职同一月的真实原书签检查当前工作台 404、原号 200、B 原号 404，不显示当前信息或动作。交换书签中的岗或期，不接受原试算的 200 为错误身份；随后撤 A 组并复核开放页面也不再显示原结果。 |

采用 `make docs`、边界及通用检查，另选 225/319 DB/API 和浏览器用例。记录首败、复验、候选 SHA、浏览器倍率、两档实际内容尺寸和所用临时环境。交 #149 及 C 联验。C、E、F 本批新增资格、任职原版本和范围权接入的联编与 4380 原址回归，由保管方另发同候选回执。[原单 #149](https://github.com/jacksonlee411/CHNHCM-P/issues/149)

<a id="net-pay-entry"></a>

## 4 第三批获权工作台和原件返回

本节落实 M10-BR-054。A 在 `08003ea6` 上承接 [040 §4](040-pay-group-entry-rules.md#m10-br-054-entry) 与 [#197 范围 5](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738951627)。下文为拟接合同，含[独立实付原行核对](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739185189)。[F 类型约定](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739156407) 与 [E 修订](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7739189250) 优先于各自首稿的重复入口。先交共用交互，F 单写共用 API、OpenAPI 和客户端生成，C 单写授权管理，E 提供 M12。实口、授权和旧口切换依 [321 §4.3](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batch3-plan) 同版验证。A 不领迁移、不接表、不加本地许可或算薪逻辑。

### 4.1 入口和保存单位

[目录登记](../../../internal/bootstrap/objectcatalog/register.json)和 [App 导航](../../../apps/web/src/app/App.tsx) 同步修改。原 `/payroll/workbench` 和 `/payroll/settlement` 保留。进入「工资」时按当前实例及主体读取各域导航能力，入口互相独立。导航失败只给可重试反馈，不借人事读权、其他域成功或上一身份的缓存展示。配置或业务动作均取对应对象的最新能力。产品目录按 [514 保 4](../../governance/514-cross-object-standardization.md) 单独判权。

| 菜单及现有稳定键 | 保存单位和定位 | 页面与读写 |
| --- | --- | --- |
| 工资核算 → 工资工作台，`settlementCandidate`、`sealedPayroll`、`payableLine` | 一份拟发清单、一份候选、一个封存结果分别按原号和版本。应付行归结果，按原行定位 | Workbench → Settlements。选定岗期后送试算原号、日历、发放日、用途及必要前件。不得以所选岗冒充全人集合。候选、正式结果分区，原件只读 |
| 工资核算 → 工资累计，工资配置 → 累计指标定义 | 一项定义按生效记录和独立修订。成员随整版。期初按批和行。账序归实例内人员与薪资责任主体，按指标、任职或期间筛选不缩小前缀授权，不重排账序 | 读、配置、期初及更正各自判权。查看原定义、采用、入账时点与调整。已入账不能就地改额 |
| 个税扣缴 → 扣缴义务人登记、税务规则、税收身份、个税扣除信息、税务累计账、税务评估、所得确认 | 登记按稳定扣缴范围，个人资料按人及适用段。评估按清单和计算版，控制记录按承诺号，成员随计划，确认按独立锚点 | Assessment 沿 `taxAssessment` 查个税计算结果，`taxCommitment` 查所得确认控制记录，旧名留作检索。办理与读原件分开。本人仅税务读时可选有权原件，无评估和确认按钮 |
| 参缴 → 经办账户、参缴规则、参保与缴存登记、参缴义务 | 账户按稳定号。参加和证明按人员、账户、作用段或原事件行及修订，义务按账户、险种、原月与版本，实扣按分配号 | Assessment 和任职内 AssignmentSettlementTasks 复用同一详情。保留 `contributionObligation`、`contributionDeduction`。证明从对应登记进入，重核回原版 |
| 已确认工资 → 付款与到账，`paymentRequest` → `paymentLine` | 一份原付款请求的行与到账、退回各保留原标识，按结果及原请求读取 | Fulfillment 查付款原件。所得确认端只取获准证据，不复制支付动作，不新增渠道 |

按 [316 §7](../../architecture/316-object-and-configuration-models.md#business-object-register) 和 [514 §4](../../governance/514-cross-object-standardization.md) 补登记。以下为拟用设计键。箭头左为父类型，未列父类型者可独立定位。保留旧键、旧证据与历史别名。设计行用 design，获权正常入口和实测证据核验后才转 delivered，既有证据不作新增验收。

| 模块 | 设计键与单位 | 归属和日期 |
| --- | --- | --- |
| M10 | `incomeProposal` 一次拟发及其清单；`balanceDefinition` 一项累计指标及版；`payrollOpening` → `payrollOpeningLine` 一批期初及可追溯原行；`payrollBalance` → `payrollBalanceEntry` 一维度账和每笔变动 | 拟发按发放次序及拟支付日，成员和试算引用随清单。定义及成员按整版生效，期初按批保存，累计流水随原交易，反向沿 sealedPayroll 后继 |
| M11 | `withholdingRegistration` 一项登记；`taxPolicy` 一版规则；`taxIdentity` 一人一段身份；`taxDeduction` 一项扣除选择；`taxOpening` → `taxOpeningLine` 一批及原行；`taxLedger` → `taxLedgerEntry` 一税年一范围账及逐笔采用 | 登记、政策、身份、扣除依作用段及原版。期初按批保存。流水按确认或更正交易及原所得日 |
| M11 | `taxCommitment` → `incomeItemPlan` 每个承诺成员；`incomeRecognition` 一次整笔所得确认，关联原控制记录及成员 | 成员随承诺保存，已确认流水随确认写入。独立扣缴证据与付款行按源引用，不能另作本页手填事实 |
| M12 | `agencyAccount` 一项经办账户；`contributionPolicy` 一项政策及版本；`contributionEnrollment` 一份参保与缴存登记；`contributionProof` 一项实际缴付证明；`contributionObligation` → `obligationVersion` 一个稳定义务的原月险种版本 | 账户、政策、登记按作用段，证明按原事件行、版及实缴日。核定按账户及原期保存，重核追加版本。扣收分配沿 contributionDeduction 按原分配号查，不重复登记同一事实 |
| M14 | `paymentRequest` → `paymentLine` 沿用原类型，原事件及回执在获权行中展开 | 原行随原请求形成，到账、撤回分别按原行留证。渠道回执、技术请求号、状态枚举、同一原件另一入口不新建类型 |

未接入能力不开空菜单。没有人事或工资读的专员从本域选人、账户或主体，返回本域列表。

### 4.2 投影、原号与拒绝

路径相对 `/api/v1`。按 [523 §4](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455) 和提供方生成合同对接。按域 GET `/{domain}/workspace`，`domain` 为 payroll、tax、contribution。GET 同域 `choices` 传 purpose、businessAt、q、page，按需另传 accountId。选择由服务端按当次用途和作用段筛选的真实对象，首次主体不以雇主或未建账户替代。目录只导航。列表、详情、展开、保存、恢复和重新打开均按现权读。

| 提供方 | A 消费的接口与字段 | 独立判据 |
| --- | --- | --- |
| F M10 | GET/POST `payroll/balance-definitions`、`opening-balances` 及 GET `payroll/balances`（后两项沿 payroll 前缀）。`fromMonth/toMonth/throughSequence/complete/posted` 和维度随附。POST `payroll/assignments/{assignmentId}/income-proposals`，GET 其 `/{id}?revision=…`，核 proposalId、revision、plannedPaymentDate | 不完整期间不可展示为完整年累计。旧试算和旧候选不能直接转为可确认清单。只有试算权执行 prepare 为 403，候选、试算和成功回执零增 |
| F M10 接 C/E/M11 | 同一任职下 GET settlement，分别 POST prepare、confirm、cancel。反向 POST `payroll/results/{resultId}/reverse`。按 current、month 分列 grossCents、personalCents、taxCents、netCents，按行取 originalLine、source、adoptedRef | 保留未授权字段缺省与明确零的区别。投影先裁再汇总，合计、差额、计数、导出、状态文案和链接均不能反推。无原件权不发起明细读取。旧单发及全组、前版、零行回归 |
| F M11 | tax 下 registrations、policies、identities、deductions、opening-balances 分别 GET/POST，GET ledgers/{id}。GET/POST `tax/assignments/{assignmentId}/assessment`。GET `tax/commitments/{id}`，POST 其 recognitions，GET `tax/recognitions/{id}` | 核税区、稳定扣缴范围、人员、评估版、commitmentId、memberId、recognitionId 和 incomeDate。评估的拟发收入只引用原清单及修订，另按 §4.2.1 绑定税务累计账、账序和期初修订。确认只选证据原行与原版。T1 查 T2 受限，无实际证据不回填所得日 |
| E M12 | contribution 下 policies、accounts、enrollments、proofs 各自 GET/POST。GET `accounts/{accountId}/obligations` 按 personId、month 查，指定 `/{id}?revision=…` 读原版。GET/POST `assignments/{assignmentId}/assessment` 仅按权接本域选择，常规核定送登记、月、预期版，重核另指前版 | 逐行 id、revision、previous、kind、from、until、status。employeeCents、payrollCents、collectedCents、reservedCents、availableCents、deltaCents 不互代。contributionEmployerAmount 权另限单位额、差额、比率和关联证据。proofs 按 id、revision、paidOn、amountCents、status 查，paid、unpaid、unknown 分开。无机构原件显示未核实 |

金额取服务端有符号人民币整数分，按元展示两位。超出 JS 安全整数的数值禁止近似展示或回传，要求提供方交无损表示。费率按接口标明的单位展示。业务日 YYYY-MM-DD，期间左闭右开，记录时刻由 recordedTime 显示北京时间并保留原时刻。按日配置带原记录、原修订及预期版本，未传、清空、显式零分别送。更正、误增删除、冲突和原采用查回按 [121 §25](../m02/121-dated-object-admission-matrix.md) 与 [213](../../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) 的适用部分。

按 `capabilities` 分看试算、准备、确认、取消、反向、核定、重核、评估、确认所得等。没有授权不呈现动作。有权但暂不能办时只显示获准原因。ready、pending、invalid、confirmed 是业务状态，不能推断权限。冲突或失效立即收起原确认能力，重读并提示核对，不能只替换 expectedRevision。受限查询 404、可知对象缺动作 403、参数错误 400、冲突 409，依服务端错误类型区别字段及整体拒绝。撤权限后重送必须拒绝，先提交成功的按权保留合法历史。

依 [C v2](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739301138) 和 [D 同因排查](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739276267)，仅授 M13 employerAmount 不授 M12 单位额，反向只授 M12 单位额也不能读 M13。两边分别核金额、差额、费率、原件和可反推合计。即使显式全范围也不等于任意人员。按 E/F 所取真实任职、责任主体、用途、作用段及源版逐项验证选择、历史原版及新旧稿。以无账户首次办理、同实例无关人、转出后原件与转入后新稿分别查。切换主体、人员、账户、日期或权限后清除旧候选、页码、计数及可反推结果，再查 choices。不能凭已有个人行或上次选择认定范围。独立导航并发取各域，不因某一域挂起阻塞其他获权入口。联合 C/E/F 用同账号按角色、范围、字段版本分别锁无关与必要授权，前者能继续，后者等待终检，撤权先提交时不得复现原件或新增办理。

按 [E 同因](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7739387619) 和 [F 接收](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7739418586)，旧按岗 assessment 的当前读取和指定原号分别验证。以旧 assess 单权、新本域单权、两者兼有和逐项撤权从工作台、职务信息、独立菜单及旧书签重开。在同岗同月常规版已存在时，旧权不能借 Current 或 Original 读常规版，查当前失败不得回退旧头。准确旧号按旧原件现权独立读回。M11 查指定拟发清单评估，M12 常规读取只走获权投影。R08 和 R08A 共用义务版及分配号，按结果经 Adoption 区分新扣 155,000 分与结转 155,000 分、本次零分；按结果重验依据，不能凭汇总版或同月定位。

#### 4.2.1 选定期初修订随评估提交

按 [D 核准的最小差异](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7746454093) 落实 [040 §4.3.1](040-pay-group-entry-rules.md#m10-br-054-entry)。F 单写 M11、OpenAPI 和生成端，A 只消费该合同。取代仅凭账号和账序定位评估依据的做法。

1. A 从获权税务选择项 ledger 的 id、revision 固定账与期初修订。账读取核 id、personId、scopeId、year、openingRevision 和正安全整数 throughSequence。所选 revision 与 openingRevision 必须非空且相等，缺版、错版、迟到旧响应均不能交。选定后可核期初修订与账序。重读选项有变化时保留失效提示并要求重选，不以新值填回旧稿。
2. 首评 POST 保留 proposalId、proposalRevision、ledgerId、expectedVersion，另必传 openingRevision，取所选 revision 的原始 UUID。重送仅用原请求号及原包。F 在原事务锁内复判所选期初修订，摘要含本次原版。版本冲突后不自动重新提交。已明确失败的旧稿必须重选才可新办。原请求未明时按 §4.3 只恢复最小引用，核原号后再办理。
3. 双档分别核 O1 选择后切窗、旧账迟回、同账序 O2、提交遇冲突、重选和断联。核同号同载、异载拒绝及旧版读权，F 另证并发两序、承诺复判与零新增。保留已交付历史原请求的原采用和摘要语义，不以现版补造以前的输入。
4. 按 [F 同账序专项](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7746557001)，四字段历史请求不补造第五字段。已承诺的后续处理和旧号独读保留。未承诺的旧评估由服务端拒绝新准备、确认和承诺，页面不凭金额或账序恢复操作。期初原号形状错误、非正账序为 400，账版变更或同号异载为 409。回执查询未见、他人、撤读或撤动作均为 404，非法号为 400，认证失效或服务错误单独处理。

### 4.3 共享交互、返回和断联

1. [SettlementForm](../../../apps/web/src/features/payroll/SettlementForm.tsx) 和 [Settlements](../../../apps/web/src/features/payroll/Settlements.tsx) 严格解析本次动作必需的唯一参数。岗、期、月、任务、候选、结果、原号、行与修订有歧义或不符时停在安全的错误页，不能自动取第一项、当前头或同人另岗。合法旧原号按原口独立重读，无依据的历史不倒填。真实链接保留修饰键与新标签行为。仅传受控路径及定位引用，不在地址或持久缓存附加人名、金额、证据正文或权限。
2. 原件查看用链接，按权展开用相邻按钮，关联展开区并标 aria-expanded。整组按结果或候选、原采用行、源域、修订和用途唯一定位。返回按钮和浏览器后退均重读原岗期、所选原版、原已应用 ref、primary、sort、page、pageSize。页面就绪才恢复滚动、展开及可读原链接焦点。目标消失聚焦标题，失败聚焦错误。条件失效按 [012](../m02/012-m02-functional-and-interaction-design.md#m02-ui-link-return) 回合法页。新标签直达无同标签来路则回本域获权列表。
3. 以实例、经办人、会话、导航访问代次、完整查询及请求次序隔离读写。重读先清旧敏感区域。切岗、切期、后退、会话变化、撤权或更新原版使在途旧响应失效，即使 A→B→A 也不恢复旧内容。用户主动移焦、输入或翻页立即结束本次自动定位。不能在提交函数返回前直接改选行。表单以初值比对，离页、历史切换、刷新、错误摘要与焦点按 [012 §4–5](../m02/012-m02-functional-and-interaction-design.md#m02-ui-protection) 处理。
4. 首次 POST 前以当前实例、主体和域隔离最小待查引用。客户端生成 Idempotency-Key，每个动作独立，同键异载 409。仅内存保留原重送包。未明时禁重复办理，原请求结束自动 GET 一次 `/{domain}/command-receipts/{requestId}`。手动「查看保存结果」与同号同载重送互斥。重入、刷新及存储事件只恢复引用，不自动提交或查回。离开提示「留在此页／离开此页」。引用不能安全保存时须明确提示并在送出前阻止失去恢复路径。
5. 只读 GET 核 CommandReceipt 的 requestId、action、original.kind/id/revision 和获权归属，再重读准确业务原件。已确定成功时原件暂不可读也不重送，不覆盖新岗或后来选择。404 或网络故障不证明失败，仍待查。撤动作后原件按读权重取，命令回执依本批专约另核动作与读权，优先于 012 通用撤写后查终态。撤读或权限不明即清受限正文、缓存、标题、链接、错误和重送包，保留隔离的最小待查引用。只读查询业务与成功回执零增，失败回滚、在途、已提交丢包、同号并发与重送分别核。成功者三域及事件只一套，故障回滚零增。

### 4.4 验收与对账

按 [040 §§4.3–4.4](040-pay-group-entry-rules.md#m10-br-054-entry) 逐例先写期望。记录实例、候选、角色、样本、原号/行/版、请求号、HTTP 状态、实际数字及零新增核验。用原件和授权投影对照 DOM、标题、链接及恢复。模拟断联、迟到和异常只能说明该交互，另验同版真实投影。撤权先提交、办理先提交都验。旧给定额普通写入拒绝，旧凭据查回、批 2 毛薪、单发、出勤撤回和原试算书签继续回归。

实付原行独立核 M10-AC-051/053。沿 [Fulfillment](../../../apps/web/src/features/payroll/Fulfillment.tsx) 的付款查询按结果取原请求。F 投影获权支付事件、原请求号、逐行原号、付款方、任职、金额、到账回执、实际业务日、记录时刻、退回和未知，测试渠道标模拟。另从 M11 所得确认核同次事件、原成员、扣缴凭据及对应行，缺证挂待核。查 R07、R08 各两行及 R08A 仅 J1 一行，另测同日不同事件、异日、缺行、退回及撤读，不持有原件权时只见获准状态。单账户和双账户分别核原月与追加。A 逐行记实，F 核事务内排他、证据消费及付款增量，页面不以应付减到账推算可付或可确认。

在同一构建对照工作台试算、职务信息、共用对象详情，按 [012 双档](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) 用 1440×900 正常视口，关键路径另用有界面 Chromium 在 1280×900 校准后原生 200%。实测主题、顶栏、操作区、正文和末行、Tab/Shift+Tab、Enter/Escape、滚轮、原行可见焦点及继续编辑。先经普通菜单走首授至 R07，再查两期、追加、两个账户及实付行。切走前后注入迟到回包，验主动移焦、断联恢复、反复返回和无权重开。各档保留实际尺寸、版本、首败及复验。授权管理归 C，真实联合事务归 F，原址另验。

按 [F 交接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7739343241) 及 [D 对撤回的核准](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739360907) 分开三条路径，均待 F 实口。

1. 付款原件只读 GET `payment/results/{resultId}`，按 payment.reconcile 及原工资范围核对 records 的 id、resultId、status，lines 的 id、assignmentId、payerId、cents、creditedCents、returnedCents，以及 history 的 id、lineId、reference、cents、recordedAt 和可选 paymentEventId、paidOn。按[基线字段核对](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739472784)保留 PaymentLine.id，限定同一结果、原请求，以 history[].lineId 对准 lines[].id。两行同额且返回倒序也对准各自回执号，无行号的请求级观察不挂到具体行。撤回事件、金额及日期按原行另列。无日期不显示已核实，不能用记录时刻代替。
2. 同一路径 POST 的 query 在原人期锁内同步 LOCAL_TEST 独立撤回事件，原事件、原行、金额、日期及证据由渠道给出。验撤回先于确认、确认先于撤回和 R08 确认后撤 R07 阻断 R08A。重放不再冲减，异载拒绝，故障后原号重查。既有 return 仅超额追收，足额到账可追收为零，不拿该动作验渠道撤回。无新退款命令。
3. M11 GET `tax/commitments/{id}` 的 recognitionPreview 展示 memberId、status、获证 incomeDate、grossCents、taxCents、netCents 及本域成员行标识、净额和状态。还须获付款原件读才给事件、请求、付款行及链接。撤付款读后无链接，撤税读后控制记录和预览均 404。核对异日时无新确认，缺证仍未决。A 用独立浏览器文件，原 payroll223、payroll226、payroll-history、raise-cycle 的联合前置交 F 同步。

### 4.5 工资累计预测的查询和回程

依 [040 §4.5](040-pay-group-entry-rules.md#m10-br-054-entry) 和 [D 的查询边界](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7746887486) 追加。沿用现有工作台、封存与更正、拟发清单和工资累计，不新增目录对象、授权、业务写入或共享权限判断。

1. A 的 ProposalDesk 提供查已存清单入口，SavedWage 也可从已查回的清单及修订带入。Settlements 从本期明选的待确认工资带入候选号。二者都重新核对来源所在的任职、人员和工资期，工作台入口的任职不能替代拟发任职。上游只提供定位，不带金额和授权结论。工资累计直入默认查已入账，预测从工作台按原件进入。普通查询原有账序和历史行为不变。缺权不暴露来源及入口，直接请求复判归 F。
2. 沿 GET payroll/balances 对接。按 [F 字段草案](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7746944926)，预测仅查当前一致快照。原 personId、payerId、fromMonth、toMonth 和可选 assignmentId、code 保留，月份闭区间。只允许成对的 proposalId、proposalRevision 或唯一 candidateId，禁带 throughSequence，终月等于原件所属月。任职筛选不能缩小完整授权要求。无定位沿原查询。页面不得拆读拼装预测，不按金额差自行补个人扣减、个税、净薪、合计或完整性。F 负责完整岗组、权限、原定义与版本、变动、节点、未决及原账序认定。
3. 人、责任主体、任职、期间、指标、候选及拟发原版任一变化都废弃旧请求。查询条件编辑、导航、切窗、切岗、重新登录、原件失效、取消及封存后，立即清旧预测，再按权读。核对回包身份、原版、月、维度、节点和覆盖，歧义、无权、无效、出错、超出安全整数表示时不展示误导性金额。旧响应、旧地址、同额替代、A→B→A 和并发封存不能重建过期预测。当前原件不可用时不自动换件。旧四字段的未承诺评估不预测候选。
4. 查询不提交事务动作。预测已入账后只在新读的已入账状态显示。不会改变封存、扣缴、所得确认或权限动作。来源展开只展示获权字段；离开前保留未保存保护。返回按 §4.3 重读，恢复原岗、期、筛选、原行、展开、滚动和焦点。撤读清敏感上下文，用户先操作则不抢焦。双档实测清单、候选、原件返回、失效与单项撤权，F 按原号与账序验连续查询零新增、锁序和封存仅入一次。

#### 4.5.1 预测取件与回程

- [F 的独立选择用途](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747096773) 随本差异复评。工作台按原任职与期进入拟发清单，选择「查已存清单」。有编辑时先按未保存保护办理。GET payroll/choices 传 purpose=forecastProposal、businessAt（拟发日）、assignmentId、periodId 及页码 page，不走准备选择或从历史请求凑列表。依据工资读、金额、累计读和完整岗组 run 授权，不能借 seal 权过滤。候选同样按预测权限独立重判，不能凭 canConfirm 推测。
- 每行校验 kind、id、revision、personId、assignmentId、periodId、plannedPaymentDate、plannedOrder、recordedAt 及 capabilities.forecast.allowed。按原日、顺序、原号稳定分页。只显示获权定位字段和北京时间记录时刻。无金额，不默认第一行，只有一行也须明确选取。已存清单的 id、revision 原样作 proposalId、proposalRevision。候选用当前获权待确认列表原号明选，不自动换新候选。按 [D 明确的字段位置](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747687865)，只在同一常规待确认候选的 `regular.capabilities.forecast.allowed` 明确为 true 时提供预测入口。缺键、假值、旧响应关闭该入口，不影响仍获权的原件查询。工作区不同范围的能力、确认或取消资格均不能替代逐件授权。入口仅供发起查询，GET balances 重判该件全部权限、版本和前件。来源不可见、选择列表无权、拟发顺序或版本不符均清选择。
- 从累计返回，重读原工作台任职、工资期、已存清单的拟发日、页码、原清单号与修订或待确认候选号。按当前权和当前性定位原行，页内同日同序两笔验证返回第一笔，不能还焦第二笔。清单、候选各测页面返回和浏览器后退。重读成功但目标不在当前获权结果时保留合法条件，只显示获权列表或空列表，不自动换页、改筛选或追加原件缺失提示及入口，聚焦列表标题。重读失败才显示错误及重试并聚焦错误区。用户已主动移焦时均不抢焦。只有确认权而缺必要试算权的对照账号不能查看预测。

#### 4.5.2 预测字段和反例

- 顶层 throughSequence 表示当前人及付款方基准账序，可为零。posted、complete、totals、lines 只指已入账。预测成功才有 forecast。核 mode（proposal 或 candidate）、proposalId、proposalRevision 和候选专有 candidateId。按 [F 节点补充](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747164960)，condition 为 awaitingAssessment 时只说明毛薪预测及继续前要核前笔所得、税费和封存条件，不推断已指定税账或可执行；awaitingSeal 说明尚待封存，前件冲突时不能返回候选预测。原件需经服务端准确读取，返回少件、错件或多件均清预测与合计。保留普通查询的原定义、来源与成员，不给预测生成批号。
- rows 按 code、assignmentId、definitionId 稳定排序。上下文内以 definitionId 和 assignmentId 为键，人员级不带任职。逐行核 definitionRevision、dimension（person 或 assignment）、stage（gross、personal、tax、net）和 reached。已入账金额取 postedCents，缺省不显示零。postedMissingMonths 为窗口内升序缺月。reached=true 必有当次分录及 currentCents、projectedCents 与 projectedMissingMonths，明确零保留。reached=false 三项均缺省，必有 unavailableReason，notReached 表示未到节点，noMember 表示已到节点但本次无该成员分录。异常组合整体拒显。两组缺月分别展示，空数组才是对应指标窗口全覆盖。独立预期见 040 §4.5，缺月不能从另一栏补全。
- 参数错误 400、认证失效 401、缺动作 403、不可见或错件 404、前置或版本冲突及已封存 409。覆盖同名人员、部分岗组、换责任主体、错修订、混用两个来源、终月不符、同号跨人、同额不同来源、带历史账序、缺月和并发封存的原请求。执行按服务端获权原件复判，拒绝时无部分预测、旧合计和新增业务事实。

### 4.6 税务累计账逐笔采用

落实 [040 §4.6](040-pay-group-entry-rules.md#m10-br-054-ledger) 和 [F 逐笔合同](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748523989)，范围限税账原件及原行返回。既有期初换版、评估和所得确认语义不变。

1. 沿 `GET /api/v1/tax/ledgers/{id}` 与可选 `throughSequence`，F 单写税域及生成件。A 用同版 TaxLedger，在 RegularInquiry 的 TaxLedger 中展示截至账序、当前状态、累计与期初原件，再按原账序逐笔展开。顶层累计、openingTotals、entries 每笔的 current 和 cumulative 各读独立八项。依次为 incomeCents 收入、exemptCents 免税收入、expensesCents 减除费用、specialCents 专项扣除、additionalCents 专项附加扣除、otherCents 其他扣除、reliefCents 减免税额、withheldCents 已预扣税额。只按原整数分排版，保留零、符号和各项差异。期初只在序 1 列原修订及原数。本笔只取 current，原累计只取 cumulative。本例另三项免税收入、其他扣除及减免税额均为零，另以分项非零的对照查是否错位。
2. 按整段当前读权取回，任一必要行受限由服务端拒整段。响应须与人员、扣缴范围、税年、账、期初修订及请求账序吻合。核安全正整数账序，entries 从 2 连续到 throughSequence，逐行有唯一 recognitionId、commitmentId 和 assessmentRevision，实际所得日 incomeDate 与同日顺序 incomeOrder 分列。按 [D 补充](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748535536) 将记账时刻 recordedAt 独立按 026 转北京时间显示，保留原始时刻，不能由它推算所得日或顺序。核日历日期有效并属于所选税年，日期不得倒退，同日按正整数顺序严格递增。顶层 incomeDate 在序 1 必须为空，其他账序与末笔所得日一致。待确认只出现于当前账，不出现在指定账序的已确认前缀，均服从服务端的失效标记。核金额可准确显示及末笔原累计（序 1 用期初）与总计逐项相同，缺行、错号、重复、串序、金额不可显示或字段缺失则整段停止展示，保留重试。页面不判适用、金额成因或写入资格。pending 只显示已确认前缀及待确认提示，invalid 显示失效状态并将获准内容标为历史。无付款字段，不增付款入口或写入。
3. 保留截至账序输入与已应用条件的区别。业务日、人员、扣缴范围、税账、期初版、已应用账序或登录身份改变，撤销旧读及展开，重读失败不沿用缓存。切窗、重试和返回按现权读。以同一账、原期初、已应用条件、确认号和账序认回原行，不按列表位置恢复。原号消失、原版变化或失权则清旧值，按 §4.3 定位在仍可见的查询区或错误，主动移焦后不抢焦。付款和所得原件各走原入口。逐笔只在本页用相邻按钮展开和收起，按键后焦点留在该按钮，不发账外请求。展开序 2、沿页头「个税期初」同标签进入 /tax/opening-balances，经有本页来路才显示的「返回税务累计账」或浏览器后退回到 /tax/ledgers。两者均重读、恢复已应用账序和原序 2 展开，滚动及焦点回到仍获权的页头发起链接。原行失效按前述规则降级。新标签或从菜单重新进入不自动复用以前的展开。
4. 当前账选择和准确旧号读取分验。A 复验原选择后再读指定序的前缀，若原账已从当前可选范围消失，停止查账并清原定位。直接从菜单进入只显示当前可选范围。F 另在原 GET 按指定账序、原号及前缀逐笔现权验证，旧序受权不授予查当前账或取后件的能力。页面不增加手输账号或绕开选择的入口。
5. 逐笔核 [040 §4.6.1](040-pay-group-entry-rules.md#m10-br-054-ledger-check)，另测同日异序、待确认、实际失效、原账同序期初换版、迟到响应、切换范围、撤读、恢复读、空行断序、跨人错号、缺列、错误后重读及手动移焦。由 A 留同构建普通菜单、键盘、1440×900 和原生 200% 证据，F 核原行现权、并发、事务结果以及重复读取零新增。模拟只证交互，真实口及目录另证。taxLedgerEntry 沿 taxLedger 为父，核过正常入口与实测后才对外登记。

### 4.7 清值、独立回执和未决付款

按 [040 §4.7](040-pay-group-entry-rules.md) 复核。范围 5 的封存、菜单和查回，实付原行与两账户范围的重新核验、未决到账分别记发现与核销。已有逐笔、期初和预测结论仅沿用未变部分。

- 入口由应用层按实例、登录主体、域和本次访问发起。菜单与正文消费同一轮工作区读取，重新展开、回到前台和重读先作废前轮。只接受所需能力明确为布尔真。限制覆盖独立查询、来源查看与编辑、试算工作台相关入口、拟发、封存准备、封存、累计和税务账。等待时暂停显示，不丢未提交输入。明确撤权清对应选择、读结果和返回点。权限恢复后重新取业务件，不能复用撤权前的结果。
- 封存将正文、独立候选选择、结果与工资单以及动作放在同一读条件下。视图失效或尚不能核实，错误优先于空集合和缺号提示。旧版过渡只保留本身按原权可读且没有任何常规候选和结果的旧业务，正式三域入口接通后撤销工作区缺口分支。不能把通用 409 当作多份评估或来源变化，只有明确业务信号可走该分支。确定失效仍按 Go 返回的历史查看权。
- 指定修订不依赖当前核定的成功。按原号查回期间隔离编辑器与当前结果，旧草稿保存在原访问内。原件端独立按本次命令回执、动作、人员、岗月、拟发及修订取件，失败只给错误、重读和关闭。关闭后使当前件过期并复读。切号、离开与重新登录都丢弃前一轮尚未返回的数据和焦点意图。
- 本节未决恢复仅适用于 §4.7.1 的同结果付款动作。原付款动作沿 payment/results 的原结果与行提交。登记到账写前持久保存实例、主体、动作、结果和命令号的最小待查引用，金额、凭据和待发载荷不落持久存储。按结果阻断重复办理，查询和同号同载重送互斥。提交失联或无法确定结局时作废旧付款视图，保留待查状态，重读失败、撤权和换号均不恢复旧金额。按 §4.3 的恢复边界，独立查询命令结果，按 §4.7.1 核对已记录的原命令与原结果、适用的请求及原行后才解锁。仅在原载荷仍在内存且合同确认可安全重送时显式同号重送。重入不自动提交，未确认不销号。成本与过账不共用付款待查引用。
- [付款回执依赖](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7749792529) 由 F 核服务端合同、幂等结果与现权。现有按工资结果的 GET 和 BankCommand.requestId 分别定位工资结果及原付款请求，均不能作为命令回执。端口未核定不臆造路径。仅在获准合同和生成件齐备后接通，分别报告模拟与真实核验。

双档分别核 040 §4.7.1。记录每组的两次请求次序、回执号、读条件、返回位置、焦点、可见金额、动作数和命令数。逐处翻转一项许可、单边断联和延迟旧包。保留双账户、同额行、旧修订、跨页回程和键盘回归。

#### 4.7.1 联合复核及恢复边界

1. [F 与 E 联合依赖](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7749562919) 按 522 §6.7、523 §8.14 检查最后一个消费者。分别在同一任职锁冲突、参缴采用未知故障、确证变更及先变后错时查承诺、确认所得、当前封存、税账与选择。故障不得以成功状态包装成 invalid 或 needsReview 并返回部分值。F、E 验原 HTTP 和事务，A 以同版响应及 DOM 另验。A 不从成功历史载荷推断冲突原因。
2. M11_PENDING 不能证明可见件数。保留当前评估冲突，独立调用 choices 的 assessment 用途，先明选评估号 id 与评估修订 revision 相同的记录，保留 sourceVersion 作为拟发修订。再按该评估修订取原件核对拟发修订，清单号取核对通过的原件 proposalId。不得以评估号替代清单号。列举失败不沿用上次记录。导航重新核权时，即使域入口允许值没变，仍使业务投影和选择过期，复读后仅取获权行及字段。拒绝后不得从合计、差额或来源链接反推不可见分项。
3. [M14 原命令](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7749818850) 的只读查回以实例、本人、结果、命令号和现时付款对账权为准。先核已持久化的本命令与结果，再核其原快照归属。待查引用追加已存在的原付款请求号，credit 另带原行号。prepare 无既有付款请求，核返回的原请求属于该结果。unknown、query、accepted 逐一核原请求，credit 另核其下唯一原行。原包在内存时比对原动作、结果、原请求及原行，重新进入只确认该命令已被记录，重新读取现权投影。引用只用于定位和交叉核对，不能证明原动作、到账行或本次金额。现有回执未独立存动作，不从快照推导本次变动。
4. 查无、无权、尚未提交、回滚、核对不符及只读故障均不能凭查询断言未提交。保留待查和明确提示，原载荷仍在且服务端授权允许时，可显式同号同载重送并提示可能首次执行。丢失原包则仅能再次只读查询，不能重建载荷、解锁新办或丢弃原号。已登记状态未知时，credit 保存渠道回复不等于生成到账观察。query 是写命令，不能拿来被动查询。跨结果 return 须独立核对归还目标与原付款结果，沿既有合同，不用本次同结果查回口证明已归还。成本与过账沿原读写权和原处理。

### 4.8 同结果付款命令的只读查回

依据 [D 授权](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750185661) 和 F 00427b11 的 522 §6.8、523 §8.15。仅补 §4.7.1 的付款读口。F 负责 M14 证据链与生成件，A 只用同版生成客户端。按实际生成类型再核字段，能力及是否已记录由 Go 决定。

1. 本地待查按实例、主体、工资结果隔离。在命令发送前独占同一结果，保护最小引用和已知冲突标记，身份和原号不可替换。存储失败或已有未决时阻止新办。不把金额、渠道凭据、摘要或完整载荷持久化。仅同标签当前访问的内存可留原包。切登录、失权、切号、退出时清除内存原包。跨标签收到变化立即清旧视图，重读原引用，不代查或代办。
2. 断联后自动一次或显式重查只调用 GET `/api/v1/payment/results/{resultId}/command-receipts/{commandId}`。不带其他参数。查回、写入、同号重送互斥。重登或切换后仅以原身份、原结果手动查。未知、404、权限拒绝、引用损坏或不一致、重复命令和已知冲突均不销号。过期回包无权解除未决、恢复金额或改变新一轮办理。
3. 只接受约定 UUID。命令号与结果号都须一致。prepare 必须得到原付款请求号且无行号。unknown、query、accepted 须对上既有付款请求号且无行号，credit 再核原行号。回执不证明具体动作或金额相同，若有已知冲突或归属歧义，标识命中也保留待查。原件已核清后只提示该命令已有记录，当前付款原件另按现权读取，当前读取失败不展示旧金额。跨结果归还和成本均不走此口。
4. 首办、受理、登记状态未知、显式查询、逐行到账仅送各动作必需字段。显式重送使用原幂等键、结果和原包，遵从当前授权与归属。未决后的同号异载冲突持久保留，切回、刷新或改查旧件不解锁。由 F 验锁内顺序、摘要、归还两条路径、未知渠道观察与实际事务零新增。A 用 [040 §4.8](040-pay-group-entry-rules.md) 及双档实测核命令数、账项、付款原号、动作可见性和成本隔离。
5. 分类按命令和尝试次序。初次发送收到明确业务拒绝（如超出原行的 M14_PAYMENT）且确证本次未写入，允许清除该次引用并更正。COMMAND_REUSE 或已知原号冲突持久保留。重送再遭业务拒绝不能解除此前的未明。不得仅凭 HTTP 409 分类。
6. 只读回执的 404 同时可能表示未落库或已无权。按 §4.3 另以当前身份对精确原结果重新核对付款权限和可办理目标。仅当现权核实、无重用或冲突且原标签仍有相符原包时，允许显式同号重送。不因查回 404 单独丢弃原包。现权明确拒绝、核验失败或原行不再匹配立即清原包并锁新办，仅留原引用再查。命令核准后重新读取工作台失败只允许重读，不能重送已记录的命令。

### 4.9 参缴义务的承担任职与扣收原件

按 [D 定界](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752035079)、E 的[字段矩阵](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752066023)、[二稿](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752110847)和[反向前件](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752183675)和 [040 §4.9](040-pay-group-entry-rules.md)。E 拥有 M12 的授权、核定、采用顺序、扣收和证明。F 拥有接口、参数解析与生成件。A 只读同版生成投影。沿用 §4.2 与 §4.3 的路由、原件和回程。

1. ContributionItems 所有获权险种行均展示该行 assignmentId，不能用入口任职补空，不查其他人员目录。ObligationOriginal 仅在账户、人员、缴费月、义务号、修订唯一且格式正确时调用 GET `/api/v1/contribution/accounts/{accountId}/obligations/{id}`，查询 personId、month、revision 和 includePayrollCollections=true。账户列表、按岗核定、提交和重送均不请求附组，不把参数带进普通链接。单件独立核现权，返回项须唯一且匹配该账户、人员、月、号和版。
2. payrollCollections 缺省时不渲染任何相关内容或触发补查，获权空数组才说明没有扣收。非空按服务次序列 eventId、assessmentRevision、可选 previousEventId、reversal、status、deltaCents 和 monthCents。首笔无前件，续办只指同人月采用链紧前的 M12 事件，含反向，不含转账。status 只表示此刻对该次采用的查证结果，valid 显示核验通过，invalid 显示已失效。不得以 reversal 推断状态，缺失或未知状态按无法核验处理。按原件展开 lines 中的 kind、obligationId、revision、assignmentId、carried、deltaCents、monthCents 和有值的 allocationId、originalAllocationId。区分当次事件、当次核定、承继的正行与反向指向的正行。不得用当前核定替换历史核定，不能按原号、金额、界面行序或时间猜所属及先后。仅展示 M12 给出的记录和承担任职，不带工资结果、付款、税账原号。
3. 无指定修订的账户当前列表按本次查询结果显示。指定修订的义务原件将 payrollCents、collectedCents、reservedCents、availableCents 和 excessCents 标为核定时的状态，勿以附组或今日余额覆盖。义务变化用义务行 deltaCents。扣收事件和各险种的该次实扣、该次后全月实扣分别用各自 deltaCents、monthCents。仅作分到元的无损格式化，负数和零照显。不得用差额重建、跨页拼账或自行判权。Go 核原链、完整性、金额、反向及并发授权。查有无事件前先核同月两账所有核定版（含无事件版）、各险种行和原登记全段的 contribution.read、contributionBasis 与单位字段 contributionEmployerAmount 分验。不得拼接授权，仅缺单位字段不影响个人扣收原件。历史只含所选核定及其前件的获权采用。核验前后错件、断链、孤行、后置失败或无法确认的状态一律整件失败。目标可读但附组所需范围不足返回 200 且省略附组，目标失权或定位不符返回 404，认证失效 401，缺损或未知失败整件无值。界面无法核对定位或读件失败时整件清除，仅留安全错误、合法返回与重读。授权省略、无分配和失败分列。
4. 以当前访问、工作区读取代次、账户、人员、月、原号和修订隔离取件。换页、重查、换登录及菜单复核期间撤下旧值和展开内容，晚到回包不得恢复。关闭详情回到同一筛选及原行，只在新读获权且用户未主动移焦时还焦。对照 040 §4.9.1 分测两档，逐次核原请求、响应、显示、无关号缺席及键盘回程。E、F 负责实账前后义务、行、回执、扣收、采用、事件、工资、付款和税账均无新增，A 逐次核对只读 GET 无写请求、无越权补读。E、F 另在原核定或重核操作者失去必要整份授权后，验证原号重送不交付原双账结果、查回动作回执不可见、零新增，与单件资料获权重读分列。

### 4.10 任职评估的选择提示与旧依据

依 [040 §4.10](040-pay-group-entry-rules.md) 及 [F 的 522 §6.12、523 §§8.19–20](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7756889606)，细化 §4.3、§4.7。以下仅涉及税务评估和旧人月当前依据。工作区读取的会话活动由 F 处理。

1. 仅本次 GET `/api/v1/tax/assignments/{assignmentId}/assessment` 以原 month、不带 revision 查询，且返回 409 和 `M11_ASSESSMENT_SELECTION`，才将当前件视为已核实、须明选。F 从已完整核实最新原件及其现权的单一领域决定，在会话终检和事务提交均成功后产生此码，同码私错、复合故障及最新件不可见不得转换。保留提示及独立的 assessment 选择列表，不取件数、文案或列表成功作为新办条件。M11_PENDING、其他 409、不同状态同码、失权或故障均不能走此例外。精确修订及回执只按原号取，禁止回落到当前件。
2. 正常当前读取和上述明确信号均须本轮 tax.read、tax.evaluate 的 allowed 严格为真才给评估入口。编辑器不得将选择提示当作新表单读取失败。重新明选各项并按 §4.2.1 复核原岗、人员、扣缴范围、拟发号和修订、累计账、账序、期初修订及逐件能力。切换访问、工作区重取、撤权及未决原号依 §4.3、§4.7 清值、停办和查回。历史查询与新办互不代授权。离开和取消沿用未保存保护。
3. 税和参缴仅旧 record、无 regular 且不指定修订时，实际 assignmentId 可与来路不同。原人员与承担岗、来路岗的有效性和权限由 Go 在同人月查询中核实，[同人查证](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7756823335)须由 F 明确核对来路人员、记录人员、承担任职及其所属人员，双岗可读不足以证明同人。不得仅按月初在岗判断历史，无此保证不得启用跨岗展示。页面不另查人员。检查人员号、承担岗号、修订格式、月份和业务类别，在旧件显示实际承担岗，地址和返回目标保留原岗。指定修订再核同岗同号。任一不符或响应混有两类记录均不展示。常规评估、义务、扣收及原请求回执沿各自原合同，不扩展此例外。
4. 旧人月当前件仅在原读口独立成功且有合法旧 record 时按原权显示。新工作区确认缺读权（税 403、参缴 404），或工作区成功但仅有设置读权，此时只读展示该旧件，不授予业务动作。指定异岗修订 404、同人查证结构矛盾 503，均无值。空件不能借旧路径越过工作区读权，认证失效、工作区未知失败或仍在重读期间不显示当前件。指定修订独立核原读权。同人同月另一岗已有常规记录时，Go 不回退旧头，前端也不改岗重查或补旧值。
5. 同一候选在正常视口和原生 200% 逐项验证 040 §4.10.1。另分列 Go 的受限原版、混合错误来源、权限变更和无新增，页面的真实请求及模拟反例，保留首败和修复后证据。
