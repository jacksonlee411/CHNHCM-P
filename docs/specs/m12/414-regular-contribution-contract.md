# CHNHCM-414 上海常规工资的任职与参缴实施合同

[登记表](../../governance/registry.json) · [413 业务规则及独立预期](413-regular-contribution-rules.md) · [责任与顺序](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739185189) · [321 第三批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batch3-plan)

E 范围 2 在 08003ea6 增量交付 M01、M04、M12，接 C 的 [X03 判定](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739113985)，给 F 的 [523 与生成约定](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739156407)及 [A 的工作台](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7739121904)。[四轮方案独评](../../verification/321-regular-contribution-plan-review.md)已由 [D 核收](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7739727622)。三域联合封存、旧入口切换及真实授权未齐时，独立端口只供隔离验证。未启用的命令拒绝，不回退给定金额。

## 1 人和原件

对应 [M12-BR-001](413-regular-contribution-rules.md#m12-br-001)。

M04 的 [PayPersonPosts](../../../internal/contexts/staffing/infra/postgres/pay_assignment.go)忽略无权岗位，仅作可见候选。新增 staffing/public 的 StatutoryPeriods(ctx context.Context, person string, period foundation.Period) ([]StatutoryPeriod,error) 在调用事务中按实例和有限期间取实际全部在岗段。只供核过具体动作和范围的服务端查证，不能直接作为用户可见结果。先按 staffing.hire.person 与人事写互斥，按任职号稳定顺序锁头后重取已发布修订，按原关系、任职起止、离岗首日、撤销及安置段求交，缺头、丢段、重叠、来源不符均失败。返回 Person、Employment、Employer、Assignment、Source、BU、Location、[From, Until)。M01 按实例与人员号锁定当前人员版，由 personnel/public 的 StatutoryPerson(ctx context.Context, person string) (Summary,error) 提供稳定号、版及最小姓名编号。读和提交同事务核普通保留截至时刻 ordinary_until，过期不列姓名编号或建立新采用。已存原义务按自身现权读，不补回过期人员资料。核所属单位时先从服务端取经办账户的适用单位和真实期间，不从外部参数认定人员归属。M01、M04 仅返回判断所需原件。独立路径不走 EmploymentQuery、OpenDirectory 或通用 Guard。按当前授权过滤后才投影。旧人事采用由 M12 逐岗核原月覆盖，使用同实例原核定修订的人员号和 assignment_use 的各段副本，调用 staffing/public.OriginalStatutorySources 的 OriginalStatutoryPeriod(context.Context, StatutoryPeriod) (bool, error)。M04 按已发布原任职版、原人、雇佣、雇主、BU、地点和当版实际任期核对，每个采用段须落在同一原安置段内。允许用途切出的子段。后续调动、离岗不缩短原版。对本次取回的有限任职段按本次发布版逐段复验，目录初取与重取须一致。缺件、错引或故障不能确证原采用已变。该口仅供已获权事务核验。

每次操作以锁下人员头为准，各次 StatutoryPerson 仍须返回同一真实来源版并独立核保留期。人员版与核定保存版不同时，M12 调 M01 的 SameStatutoryIdentity(ctx, person, adopted, head)。同一实例和人员从 head 追溯到 adopted，逐版核动作、编号、基本身份具名列、证件原行及修订。仅允许身份均一致的更正。完整变动判已变，人员头不符、断链、缺身份或过保均不得判为已变或未变。其他独立栏目不参与核验，其保全不延长本项使用期限。对外只返回判断和错误。M12 原扣收和最新核定各核本版，同操作、同人、同版对至多一次追加查询，届期和现权按原流程复核。见 [327 第 7.28 节](../../plans/327-unified-delivery.md#728-个人收款账户变更与参缴原采用)。

联验用真实首聘及兼岗。M12 逐段匹配本单位参加关系、参缴地和用途，首版仅处理同一单位连续整月、承担岗全期在岗。M10 逐段双向比对全人清单、薪资组和承担行，不得以客户端岗位列表确定全集。M04 逐段返回真实任期 TermFrom、TermUntil（含离职首个无效日或空），调动日按安置段切分，任职与声明不得跨断点合并。M11 从年初至所得日按真实扣缴主体取各段月份并集，7 月两岗只能算一个月，T2 仅新段。源变化后旧采用可读，新采用须重核。真实换主体缺独立基数或资格时拒绝，不将受控税例硬编码进人事。

## 2 入口与授权

对应 [M12-BR-002](413-regular-contribution-rules.md#m12-br-002)。

前缀 `/api/v1/contribution`。F 单写共用路由、组合根、OpenAPI 和客户端，E 交本域服务、具名 DTO 及独立接线。JSON 业务日用 YYYY-MM-DD，月用 YYYY-MM，记录时刻保留原值并按北京时间显示。内部 UUID 由服务端生成，按实例隔离。参数缺失、空值和显式零分别解析，未知字段、客户端自填计算结果、非法日期或重复行拒绝。

| 入口 | 参数、输出与权限 |
| --- | --- |
| GET workspace、choices | 前者按 StatutoryEntry 返回导航。后者按 purpose、businessAt、accountId、q、page 枚举主体、账户、人员和原件，先过滤再分页。人员按所选账户和真实作用段核验。新建前也可选，无需已有个人参保记录 |
| GET、POST policies、accounts、enrollments、proofs | GET 按授权列表或 /{id}?revision= 取确切版。POST 传请求号、动作、原号和预期版（首次无原号）。建改传生效段及当前类别全稿，更正带原值并由服务端识别变动。删除只传请求、动作、原号与预期版，拒破坏已用关系。回原号、修订、前版及动作。原配置按 contribution.setup.read 与 setup、contributionSetup；人员参加和证明按 contribution.read 与 enroll、contributionBasis |
| GET accounts/{accountId}/obligations | personId、month 定位单账户，/{id}?revision= 复读指定版。ContributionView 仅回可见账户、人员、月、capabilities 和 items，不发另一账户、全月号、可推算计数或链接 |
| assignments/{assignmentId}/assessment | GET 保留已有原版读，常规新件 POST 只传月、登记引用、请求号、核定或重核及预期原版。按两账户和每项原件、目标核 read 加 determine 或 reassess。核定、重核含零差逐账户须在同一份 read 覆盖 contributionBasis 和 contributionEmployerAmount，不得拼接两份授权。capabilities、提交、回执及重送都核。缺 U1-H 单位字段时即使 U1-S 两字段齐全也整笔拒，个人行仍按现权查。单账户可独读，缺任一不准合并核定。按岗入口沿原人事读，独立工作台通过本域 choices 取获权岗，常规办理按本域事实核，不借人事或工资目录权 |
| GET command-receipts/{requestId} | 按经办主体、实例和键查询，先等原事务结束，按原动作、原范围和现权读。200 返 action、requestId 和 original 的 kind/id/revision，未见、越权或撤办后统一 404。零写入，不调用执行命令的重放函数。原件按独立读权查 |

**原月定位。** 321 第 3 批 E，对应 [413 第 3.2 节 M12-BR-002](413-regular-contribution-rules.md#m12-br-002)。上述回执 GET 仅对 assessment 提供可选顶层 month，格式 YYYY-MM。同事务按实例、原经办、原请求、承担任职和确切修订取原义务月。按原动作核原登记全段、整件各行、重核的直接前件和终检，通过后才可返回。无权、异账号、异实例或缺件均为 404，不返部分数据。事务错误照常上交。其余件省略月份。提交结果、历史读、重送、余额和持久结构不变。按七八月双岗例换岗、换月、重核后复读，另验分撤单账、仅前件、仅动作、交付前失权以及非核定件，核定、明细、回执、收占和结算事件均不增加。[方案及独立预期](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7744519679)

独立路径使用 C 的 StatutoryGuard 和 StatutoryAccess。原件与新稿各传真实 ScopeKind、ScopeID、PersonID、RecordID、Revision、SourceVersion、Period 和 BusinessAt。按 X03 原策略锁及版本复核，只锁本动作必要授权。未接、无决策或不完整均拒。根管理员首次授权使用 F 的 M02 contribution_principal 目录，按真实适用段读取具参缴用途的法律实体。非根配置员从本域 choices 先按 setup.read 获得限定主体号，按业务日以真实用途版验证，只回获权主体原号和用途版本，主体代码、简称仅在另有获权标签来源时展示，缺省不返。核验引用不带名称，不能调用根管理目录或要求通读。配置首建不带人员，参加首办才逐人核 M04。[F 的组织域内部口](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739360907)只在同事务已通过 X03 具体动作、真实归属后调用，复用 resolvePurpose 和必要锁，逐段核实体、期间、版本和所需 BU、地点，只回必要采用引用。签名为 CheckStatutoryPurpose(ctx context.Context, guard access.Guard, entity string, in organization.PurposeCheck) ([]organization.LegalAdoption,error)，Role 为 contribution，已采用的个人来源重验比对 Expected 和 Adopted 或在同一锁内逐段比较完整原引用，首次判断可无。配置专用口为同签名 CheckStatutoryPrincipal。禁止嵌套调用通用 CheckPurpose → withPurposeUnit → Guard 或另索 legalpurpose.check 与 legalentity.read。保存主体版、用途版、声明和绑定，不从雇主角色推参缴。配置无人员，登记后 E 的 StatutoryTargets(ctx, kind, ids, period) 只供 X03 已验根管理员按 statutoryAt 单日段查询、发布、引用及首授重验，返回该日有效的 contribution_account 稳定号、代码、简称，nil 全目录、空集零，历史身份可重判。

[账户首办增量](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7741657057)细化以上配置路径。仅在本域按当前 contribution.setup.read、contributionSetup 和所选全段授权取具体主体。先经 CheckStatutoryPrincipal 核 contribution。choices 的 purpose=principal 回责任主体，purpose=employer 在同一获权集合中再按 employer 独立筛选，分别以 id、sourceVersion 选择。雇主作为被引用的对象只需配置读，不要求其配置办理权。账户建改的顶层 authorityId、purposeVersion 属责任主体，account.employerId、account.employerPurposeVersion 属用人单位。两项版本均必传，值可相等。政策仅取责任主体。更正按原限核原件，按新限核新稿。拒绝改指。服务端按实例及所选主体稳定次序锁定，分角色取实际声明，核 Expected、作用段和逐段连续性，不传个人绑定。账户读、更正、删除和成功回执均复核双方现读权，写另核责任主体 setup。重送回原版，不从当前声明重建历史。个人授权仍依账户，不增加配置读要求，账户选项另核双方配置读后才允许按代码、名称搜索和展示。多岗在已获权 label 中按任职记录号区分，未获权职务或岗位名称不出。

source_purpose_use 以实例、配置修订、purpose_role、期间为键，分别保留 contribution 和 employer 的实体版本、实体修订、用途版本、声明修订。账户两套，政策仅前一套，原号从同版 source_record 和 agency_account 取。仅限未交付 00135，已用临时库沿原版保留证据。既有个人办理仍从获权账户取用人单位，按 M04 真实任职对应雇主，逐段核参缴声明、BU、地点。配置用途口不扩大到个人选人或 X03 授权管理。

独立预期以 A 为仅参缴、B 为参缴兼雇主、C 为仅雇主、D 为有两声明但未获权。获 A、B 配置读及 A 办理时，责任主体选择包含 A 和 B，雇主仅 B，A 配 B 可建且只选 B 的适期人员，B 配 B 另需 B 办理。缺一用途、越权猜号、跨版错传、任一方中途缺段或用途换版在先均不得提交。选择按主体身份和各自用途版定位。实体基础档案独立换版而用途版不变时，两方在锁内按新实体档重核全段，实体不可用或缺段即拒。仍全段适用可提交，按实际分段保存锁定时的实体和声明。提交在先后换版，按原号、原段及双方当前配置读查双份采用。仅撤责任主体办理权时原件仍可查，原请求回执与重送均拒。撤 B 配置读后原件、回执、重送和标签均受限。单账户个人可见性不得外扩。

指定人员须与账户成对，显式全员授权只对该账户实际适用人员有效。首次选择、首建和提交从真实 M04 关系取主体和期间，逐段核对账户登记对应的适用单位、M02 声明和绑定、当前 M01 版。仅有同实例人号或工资权限不能获得参缴读。历史重放以原作用段和保存的归属为准，按当前权限判原范围，不因今天离岗失去原件。新动作同时核新范围。服务内部按获权工资封存或税务用途只传最小必要项，不向工资调用人泄露账户或证明。取消、反向、证明失效也遵守同一守卫，撤权先提交则后写零增，写先提交则保留合法采用。锁无关职责不应阻断。

登记的 enrollment.incomeSource 由 Go 在受理时按本次不可变修订赋值，来源归属与登记一致。首次传入任意源号均拒绝。更正仅可省略或带所选旧版的原号，服务端在对比实际变更后发新号。原请求重送返回原登记及申报来源。年度、金额和参加资格均必填，登记本身不等于免缴资格。本批只办理 enrolled，缺合格原件的 exempt、零申报、跨人移用来源号均拒。工伤个人零仍须留单位份额。证明与申报原件独立，同一登记换版后重核，原外部凭据仅在原人、关系、账户、险种、原月和有效参加均匹配时适用，不改其版本或金额。缺失或不能匹配时按 unknown 阻新扣，仍可重核应缴。外部凭据确有修订时，以同一来源事件行和新来源版更正。当前月外业务日不能作为该月已缴或未缴的确证，M11 按原业务日另核判断时点。未缴不构造实缴日。

单行 id、revision、previous、kind、status、from、until、employeeCents、payrollCents、collectedCents（其他收款）、reservedCents、availableCents、deltaCents、proofs 和可见 source、adoptedRef 按读权投影。contributionEmployerAmount 与 M13 的 employerAmount 隔离，另裁单位额、单位差额、单位比例、基数等可反推明细和派生合计。证明只在获准范围给原行、版、paidOn、金额和状态。机构无回执显示未核实。capabilities 分动作回 allowed 及允许公开的 reasonCode，pending、invalid、ready、confirmed 与授权分开。拒绝体无敏感标识。400 非法，403 可见无动作，404 不可见，409 已过期、余额不足、同键异载或前置冲突。断联按原请求查，未明不换号。

[回执核验](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7751744698)在请求锁内按实例、经办、请求号、完整动作、摘要、原件号及版查证。核定按原办理绑定的人月与承担岗取五项，首版无前件，重核各行按稳定号、账户及直接前版逐一核等。两版可由不同经办或不同承担岗办理。配置、登记及证明核原经办、原动作和真实版本关系。按原动作复验权限，重送沿用已验原件并另算今日可办性。明确缺件或失权隐藏为 404，同键异载且有权才回 409。同号跨经办独立。能力探测缺少已核原件、查询中止或多因故障均整件清空，保留内部原因和重试信号。

**申报原件与办理资格。** 本期只允许两种组合。收入年度 2024 要求承担岗在该单位覆盖上一完整年度。2025 只与上海 2025 年七月或八月单月配对，必须是原单位离职后的首个整月，按 413 第 3.2 节核实。检查日期以月初为起、次月初为止，任职候选另核整月，不能用选择当天代替。StatutoryTransfers 由 M04 在人员锁内核查实际再聘动作所指离职修订、人员、原雇佣、不同用人单位、主岗、实际到岗日和原任期首个失效日。只向 M12 返回匹配结果。登记、证明、核定、追溯和采用验证同一发布。整月退出后须用原发布重新核实。后续扩到其他地区、年份或多种首月口径时另定方式及其版本。

**核税取证。** M12 由登记修订导出首月标识，向税务用途提供时保留该标识和个人原缴费凭据。公积金双方应缴须同额且大于零，由 M12 核两方原额，失配时不返回部分凭据。单位金额及其余受限字段仍不投影。M11 以新单位纳税身份原修订的本人上年工资证明逐方核限，同一上限分别适用于已证实等额的双方。追加按已用原件结转，不在追加日重新计算首次缴付。见 [325](../m10/325-regular-net-pay-integration-contract.md)。

### 2.1 工资扣收历史

[单件差异](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752110847)仅适用账户义务确切版详情。行上 assignmentId 取该项原承担岗。GET 单件要求 accountId、id、personId、month、revision，可选 includePayrollCollections=true 或 false。列表、按岗、核定、原号重送不接此参数。已获权基础行仍按参缴基数与单位字段原权投影。先判目标，锁定本人当月和主体，再按固定范围核同月全部核定及登记全段的 contribution.read 和 contributionBasis，含无事件及后继版。双账获权才查组，交付前重验。

只查所选核定及其前版的 adopted，排除 transfer。沿 previous_result 排序，按 settlement_outbox.event_id 给 eventId 和紧邻 previousEventId。按事件给 assessmentRevision、reversal、status、deltaCents、monthCents、lines。按养老、医疗、失业、工伤、住房给 kind、obligationId、revision、assignmentId、carried、当次和全月分。allocationId 仅在有个人分配时给，originalAllocationId 只在负行指原正号。核对五类原件双向完整及逐项实值，状态依 CheckAdoption 的当前查证，确证已变用 invalid，正常用 valid，无法确证则整件失败。不外传工资结果号、付款号、工资行或税账号。权限省略与空数组分别验证，示例见 413 §3.6。

先按实例、责任主体、人和月核实所有核定原登记、与当月重叠的现登记及该月证明引用的登记。各取真实完整作用段，包括仅在两次更正之间被证明引用的版本。缩短或分段后的现登记不套新办的整月齐项前提。取得扣收组之前及交付前逐项复核，未获全权不探查扣收、有无事件均省组。历史原件在授权完整时仍可读。

## 3 计算和保存

对应 [M12-BR-003](413-regular-contribution-rules.md#m12-br-003)。

[现有表](../../../db/migrations/00075_payroll_settlement.sql)及[后继与事件](../../../db/migrations/00077_settlement_reconciliation.sql)保留。按 D 次序在 C 迁移后、F 三笔前用登记工具领取一笔。只新增 contribution 具名表、不可变修订和明细。主外键含 instance_id，各版独立 UUID，来源域、原号、行、修订、作用段和采用号可复查。只追加和唯一后继，按日用非空 daterange 左闭右开，写入保留经办主体和真实时刻。旧行不虚构险种、缴付或占用。按 [004](../../architecture/004-repository-layout.md#jsonb) 只在本域 infra 使用 SQL。[按 D 的次序](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739472826)，C 交回后由 E 单写 runtime.go 的 checkStorage 本笔序列、前缀与具名结构检查，再交 F，其他共用接线和生成归 F。

| 事实 | 区分身份与业务约束 |
| --- | --- |
| policy、agency_account | 政策按参缴地、险种、适用段、公布日、已知版本和被替代版。存上下限、双方比例、基数方法、精度和原文引用。单位账户按主体、地区、类别、登记号唯一，另存适用单位、实际单位选项和用途采用。重叠歧义拒绝 |
| enrollment、base_assessment、proof | 人、关系、任职来源及真实参加段关联账户和险种，存资格、承担任职、年度申报工资及来源版。评估留申报值、上下限、选中值及原因。每条独立证明限同人、原账户、险种和月，外部来源系统、事件、行稳定唯一，修订不可移作他项 |
| obligation 与明细 | 沿一人一月不可变汇总，每版引用固定五项。稳定项按主体、属地、人员、险种、月、币种唯一，固定经办账户归属，换岗不另起。明细版固定政策、账户、登记、基数及全部来源，前版、双方全量和有符号差分列。证明可独立换版，封存另固定实际所用证明版 |
| allocation、receipt | 分配按稳定项、原义务版、来源业务事件与行、类型、分配号保存。冲销指原分配且最多一次。汇总 deduction 和 settlement_outbox 沿同结果各一份。请求号统一守卫，兼查旧 obligation 键，不允许跨动作重用 |

Go 逐险核资格和政策。先按缴费月筛适用期，再按本次已知版本和明确替代链选唯一版本，历史按原采用。社保限额变动不能触发住房改额。合成配置依 413 §3 明确单位、险种、比例和有效年月。取 min(上限,max(下限,申报分))，正整数分乘基点除 10000，防乘法与加总溢出。要求本次可证精度（社保分、公积金元），余数未证即拒。只接受已核单位和个人选择，免缴和个人工伤零必须有明细。缺政策、重叠、来源不齐、重复参加或不支持的部分月均待补。发布新政策只更新规则，影响原月的新操作须按新依据重核，不能靠跳过零行续用。

现行政策按 [共享取证方案](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752143994) 执行。一次关联查询核所选原号、头版、政策明细版、当前性、主体、地区、险种、实际作用段与北京时间公布界。再核原用途、政策原文引用及 Go 允许的上下限和费率。全部命中项须可信，非唯一才按业务不可办处理。查询、扫描或用途返回混合故障时，保留内部原因，对外投 CONTRIBUTION_VERIFICATION。只按历史原号查件不取现行政策。当前余额只查所选账户。

任职目录先核承担岗、登记、选账、双账原件现权及尚未核定。须实际判断核定能力才取同主体源共享锁。等锁后重核上述条件，逐险比对登记号、修订和账户，用本次已验五项计算。政策更正等源写入持排他锁。甲从旧住房账户 H1 换到未获权 H2 且同期更正原不足月的养老政策时，旧权不得与新政策拼出可办能力。

## 4 扣收与证明

对应 [M12-BR-004](413-regular-contribution-rules.md#m12-br-004)。

同一调用者事务，E 在 contribution/public 增 RegularService。下列方法首参均 context.Context，不在域内另行提交。旧 Service 的 Original、SettlementEvent 沿原签名回汇总。新常规件不能由旧 Confirm 给定金额或 Adopt 总额调用绕过。原单发、历史和旧回执按原约定保留。每个新汇总在同事务写入不可变常规标识和完整行集。按人月锁后核整链。存在无明细旧义务或未厘清旧扣收时禁止从零开新账。新链禁旧命令，旧链只允许获权历史和服务器确认的原单发，不允许客户端自报单发。F 在 settlement.go 分流，旧 contribution.assess 的 GET、重送均不得直接序列化新 Current 或 Original。新件走逐账户现权投影，旧权不可见时统一 404，禁止回退旧头。内部消费者按用途取汇总，不将其透传。F 以 IsRegular(ctx,person,month,revision) 在同一锁内分流，E 的 OperatorService.Assessment(ctx,guard,AssessmentQuery) 按岗、月、可选账户和确切版返回 ContributionView，Determine(ctx,guard,DetermineRequest) 按原登记引用、选岗、月、请求和预期版核定。旧路径在返回前核同版及类型，防止分流后换头。[交接签名](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739476377)来源和用途由服务器组装。

| 方法 | 输入和结果 |
| --- | --- |
| Quote(QuoteRequest) (QuoteResult,error) | 人、月、任职集合、用途和预期汇总版，回原 Obligation、承担岗和五条带版明细。逐项列最新应缴、工资净扣、其他已收、在途占用、可用、待退、证明。计划仅取当前有效且已核的原件，不预占 |
| OriginalQuote(person,month,revision string) (QuoteResult,error) | 指定原版及当时来源，余额按该版核定快照，工资实际采用按结果分配复读，当前结余另查。不能以今日余额替换历史，老件缺明细保持原貌 |
| ReserveAndApply(ApplyRequest) (AllocationResult,error) | 结果、前结果、清单、确切义务和证明版、原分配、承担岗和工资行、月累计和本次增量。复核逐险原件和余额后同事务扣收。回逐项分配引用、实增量和原采用。零增量只引用仍有效分配 |
| Adoption(result string) (AllocationResult,error) | 按实例和工资结果复读该次完整采用，含清单、承担行、确切义务版、证明行及版、分配号、当次与月累计。R08 和 R08A 分别固定，原分配不重建。权限由调用方按用途及真实归属核验 |
| CheckAdoption(result string) error | 同事务锁后回查原采用，比较当前全部来源、证明、分配有效性和待核状态。正常后继保留的有效原分配不因多一条引用而过期。失效拒绝新执行，历史仍可读 |
| Reverse(ReverseRequest) (AllocationResult,error) | 仅限已授权且有履行排他守卫的反向。核原结果、后继、原汇总及明细版、原分配及当次增量。只冲原结果新增分配，零增量追加反向不冲前笔。已确认所得、有执行或后件、证据未知均拒 |

[反向后的续办](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7742155425)分开核对真实链尾和有效分配。Previous 为当前反向结果号，Prior 为剩余有效正向分配的完整原号集合。先全额反向再办时，原四项已核销，Prior 为空，按有效新报价只新扣一次。若零增量追加被反向，原四项仍在，后续再追加仅引用四笔且本次增量零。反向的负数行不进 Prior，原采用和反向仍按各自原号读。新执行不得使用反向或已被反向的原结果。验错前件、少行、来源失效、履行或已确认、两并发仅一份、失败回滚及原请求重送。M10、M11、履行方分别核链、承诺、排他，M12 不推定排他已成立。

工资先核 X03 原范围与新范围、请求和人事、用途、工资人期、M11 选择及税账，随后进入 M12 人月和稳定项，之后工资累计及履行。相同类别按稳定键升序。M12 与 [Current](../../../internal/contexts/contribution/infra/postgres/obligation.go) 共用人月锁。资格、政策、账户和证明变更与使用共用来源守卫或期望版交换，先取守卫再读。首次无行以稳定键互斥并由数据库唯一约束兜底。所有调用均在绑定事务内，回执、事件或后续域失败整体回滚。死锁或序列化失败按原请求有限重试。不得从交易外预查推定仍可扣。

同一实例的外部事件号与行号共同定位一笔外收或占用，类别、目标人月、险种、金额不能派生新身份。先外收 40 再把同一事件行改作占用 40，后件拒，应收 100 仍可用 60。反序同理。并发、换人、换账户、换月只准一份，原载重送复读原号。释放必须用独立事件行、精确原号和反向等额，已释放不能借原事件再消费。工资一条承担行分摊四项另以工资结果与义务原件追踪。

按[差额合同](../../architecture/target/10-ddd-and-state-contracts.md)每项个人余额为当前应缴减净实收，净实收含工资和其他已收扣除核销。只有该余额负数才列待退，不自动跨期冲抵。可用额取余额减有效占用与零的较大者。更正锁内对超额未消费占用追加待核状态，禁止消费和新封存，按原号确认释放后重查。机构应付另计双方全额差分减机构净实缴，无资金来源不得推已付。外收或未决冲突不得挪为工资已扣。新工资须核全月承担额、前序累计、真实本次行和剩余，未清且冲突时拒整笔。预留和消费在同一短事务，试算不建持久占用。来源可分配余额及目标余额均锁后核对，不得重复消费。R08A 的全月 155000 分、当次 0，回 R08 的四个个人分配号并写新结果的完整采用与事件。单位费用按当版及前件对差交 M15。

证明 paid、unpaid 必须有相应独立来源和业务日期，只有 paid 给实缴日，四项全未缴和仅养老未缴分开核，unknown 无足够证明。M11 按实际缴付及原行排他判断，未知不得确认，重用或已失效拒绝。工资扣收本身不能把证明改为 paid。实扣与 M11 承诺同次写入，所得确认另以真实原行复核，F 在封存前锁后比较完整 Quote（含证明和可用余额），不能只用 settlement_read.go 的汇总版。所得确认、后继、发布、付款和成本前查 CheckAdoption。执行前后原件失效分别阻止新增或保留原件转待核。仅改证明版也须验证两序，按 Adoption 复读同义务不同结果的引用。

**来源错误及历史。** 依据 [321 来源专项](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7749368046)，仅对 CheckAdoption 原错调用 contribution/public.IsAdoptionChanged。单因包装可识别，多因、泛 409、同名码及未完成核实一律不能判已变。先核五项原采用、人员月、原岗位段和用途顺序、准确证明、原分配与反向，再与当期完整取证结果比较并终验。零增量反向保留原扣，全额反向可在换证后另收，旧正负行与新正行各有归属。新执行仍须全部核验通过。

M01 仅约定的人员不可用可作过保隐藏。M04 成功空岗、跨雇主、未足月区别于任职取件冲突。M02 两个用途口由组合根向 Store.PurposeInapplicable 提供[确证不适用判定](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7749439634)，未接或泛不可用不得筛项。来源不明整件失败，内部保留原因，对外使用 CONTRIBUTION_VERIFICATION，不回依赖私有明细。认证、范围、原拒绝与数据库错误分开处理。验两账户及两人顺序、任职重复取件、人员展示与末验、可选能力、重送及按号复读，任一次未知失败均不带部分值。

**原采用遇整月无任职。** [413 第 3.5 节](413-regular-contribution-rules.md)与[专项方案](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7751765613)。仅 CheckAdoption 在原月任职取件成功且为零段时使用 staffing/public.StatutoryVacancies。按原版和当前核定版分别取验一次原任职，用去重排序的原号并集调用 StatutoryMonthVacant。M04 在同事务人锁下独立核查每个原岗当前发布、撤销或实际任期，再核全月无任何其他岗。伪空、漏头、短段、再入职有岗均不得按全退确认。由 OriginalPayPeriods 按已核归属的承担岗原发布版证实 2024 全年安置段连续覆盖。逐段按原 BU、地点核用途，五项现登记各验人、承担岗、雇佣、发布版、账户、雇主、年度。政策、证明、收占、原扣、反向、保留期和守卫末验齐全后，全退本身即为确证变化。未接、缺证、混合错或后置故障须整件失败。原号、履行和账项不改。F 继续核原付款和所得，分别验足权、撤权和后置错误。

[逐项核验原采用](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7753066245)适用于首次读、查证和执行。采用的核定、逐项义务、登记、政策、结果、提案、承担行、前件、事件、分配与反向标志同持久原件比对。证明核稳定号、修订、所属登记、作用段、来源种类、事件、行、来源版、业务日、状态、金额和实缴日。明确未缴有业务日且实缴日为空。当前核定按人月锁下最新版本另核，不能用当前值替代错投的原件。反向末次报价与原采用同版同证，反向前按已扣足额、其他收款和占用为零核余额。全反向后新办可用新证，前件仍须是本人当月真实链尾。紧邻反向按实际采用及事件复核，排除转移记录。

## 5 重核

对应 [M12-BR-005](413-regular-contribution-rules.md#m12-br-005)。

同事务先核读与动作、同键回执，再判前件。规范摘要覆盖动作、原件、版本、作用段、成员和业务载荷，同键同载回原件，同键异载 409。另号重复以业务原件和唯一前版防重。每人每月独立重核，状态未改变且来源完全相同不新增版本。两项政策分别出判断，乙社保只新增每月 630／1542 分，原公积金与甲均零差，旧账按原号复读。跨主体、换账户、无依据退回均不自动转移余额。

## 6 验收

对应 [M12-AC-001](413-regular-contribution-rules.md#m12-ac-001)。

以 [413 §4](413-regular-contribution-rules.md) 的手算向量作判据，分别验参缴域独立事务和 F 真实联验。全流程记录实例、构建、原号和别名，普通菜单与管理预置分开。缺前置写明未验。

年度反例以实际承担岗在原单位 2024 年全年连续为前提。甲 2025 年新增的 J2 兼岗不重复参保，也不能用它代替原承担岗来证明上年。年度错填、换年沿用旧年、转入后借前单位旧号或跨人复用均拒。另在住房已扣、原证明 500 的独立样本更正申报 10,000 为 11,000。原月重核双方各 500 变 550，各增 50，原证明和原实扣仍为 500，机构实缴和所得零新增。关系不匹配时凭据 unknown 阻新扣，依据齐全仍可重核应缴。拒绝及事务失败不得增加来源、核定、占用、扣收、证明、所得、成功回执或事件。

1. 空库从首次授权、任职、账户和登记走到两期。双岗、漏岗、缺项、明零、撤销、旧号、政策更正前后、已知未缴和未知证明逐一验。只给 U1-S 不能读 U1-H 或推全月，去单位字段再测，错人、全员错主体、非雇主缺用途、撤权两序和不相关锁分别试。独立动作分别锁同账号无关角色、范围、字段版本应不阻塞，实际依赖三版分别须串行和终检，包含调用组织口的嵌套路径。反序撤权和版本变化均测，不外推工资事务。
2. 两岗并发、同版异号、同键同载和异载，成功断联重送仅一份。100 已收 40 改 120 可用 80，另占 30 可用 50，另例 100 收 40 占 50 改至 70 时应收 30、待退 0、占用待核、禁止封存，原号确认释放后可用 30，100 全收改 90 待退 10。旧版拒扣。故障逐点核分配、汇总、成功回执和事件零新增，原余额恢复。重核无新实扣、所得和实缴。反向另验无履行和先履行两序。
3. 升级前后查旧汇总、回执、用途和原事件，混合人月禁止重开，旧权请求新明细或汇总均不可见，原单发保留，模拟中断重入。不改已交付迁移。按 [137](../../governance/137-actions-and-validation.md) 做本地预检。实际联合封存、三域回滚、首薪及下游由 F 在同一实例同版接验，A 复验桌面和原生 200%。D 核收前不启用写入口。
