# CHNHCM-045 首薪准备与资格覆盖接入合同

[登记信息](../../governance/registry.json) · [业务规则](044-first-payroll-preparation.md) · [323 首次办理](323-payroll-input-batch2-integration-contract.md) · [043 既有工作台](043-single-input-workbench-contract.md)

A 维护组织职务路径与两项工资菜单，X03 由 F 实施，E 接登记及首聘，C 维护 M10 的 Go、OpenAPI、生成客户端和最终联验。以下接口以 `/api/v1` 为根。候选、维护许可及回执按 [C 的读口交接](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7718396008)约定，接线用同版生成物。无新增 A 表、迁移、授权决策或第二套计算。实现与实测分别留证。

<a id="preparation"></a>

## 1 [M10-BR-046](044-first-payroll-preparation.md#m10-br-046) 普通账号首次办理

### 1.1 国家目录

在本次独立空库按 [017](../../guides/017-local-bu-development.md) 核实例、企业、构建和端口。正常初始化，关闭开发、首聘及烟测夹具。初始化管理员无业务权时启动日志应显示国家包跳过。从「设置 → 安全管理」按 [028](../x03/028-local-account-and-authorization.md) 发布角色、字段、范围并授给不同的具名普通账号。重启不能复授。

1. 来源账号授权仅限本实例国家目录。授 `country.read`、`country.history.read` 读 code、name、nameEn、phoneCode、state、effectiveDate、operationType、operationReason，`country.create` 写同组去掉 state。沿用 [201](../m02/201-country-region-geo-area-and-location-maintenance-contract.md) 的受控来源，禁止自由创建国家。
2. 由环境保管人在该实例已核对的运行环境中调用同构建 `upgrader -mode country-catalog`，从标准输入读普通来源经办的登录 JSON（login、password），不带跳过参数。凭据不得写入命令参数、日志、仓库或验证记录。沿用 [InitializeCountryCatalog](../../../internal/bootstrap/country_catalog.go) 登录和退出，检查[包来源、动作及重入](../../../internal/contexts/organization/application/country/catalog.go)。由 Go 逐项装载，按版本和摘要核完整发布。中断后同包重试，既有来源保留。已完整发布也须重核当前权。撤去 create 时重跑应拒绝。
3. 从 `/country-regions` 分页核 251 个来源身份、中国代码及名称，按 `/country-regions/{id}` 读取具体记录、修订，核重入前后身份、修订和来源，不能以命令成功替代可见性。法人经办只选用，另按需授国家当前读和历史读 code、name、state、effectiveDate。按拟生效日从 `/legal-entities/reference-context` 取同一国家身份。按[实际记录](../../../internal/contexts/organization/application/country/reference.go)核权限。中国只有一条起于 1900-01-01 的记录时，12 月 1 日和 15 日命中同一条，单撤历史读仍可选用和保存。code 只用于辨选。不同记录另作 Go 引用回归，传入两条有效期相邻的合成记录，使拟日与当日命中不同记录，再撤历史读，早期记录不得被采用。此项单列，不扩来源经办权限，也不计入空库实测。另独立撤 name、state 或 effectiveDate 分别核拒绝。原采用名称投影另核历史读。

### 1.2 组织和职务

按 [F 的范围表](https://github.com/jacksonlee411/CHNHCM-P/issues/183#issuecomment-7718326025)和[字段补项](https://github.com/jacksonlee411/CHNHCM-P/issues/183#issuecomment-7718374747)从普通菜单办理。表内目录新建需各自 create，查回按 read、history.read 的实际可读交集。基础读为 code、name、effectiveDate、operationType，基础写同四项，另列实需字段。授权依企业或所选管理单元，既有首建上下文和服务端引用校验不变。

| 正式入口与事实所有者 | 本样本增加的字段或动作 | 保存与查回 |
| --- | --- | --- |
| M02 [法律实体](../m02/207-legal-entity-design.md) `/legal-entities` | legalentity 另读 status，读写 countryRegionId、subjectType。 | 分别建甲、乙，核各自有效版和国家来源。 |
| M02 `/legal-entities/{id}/purposes` | legalpurpose 的 read、history.read 和 maintain 读 rule，maintain 另写 rule，读主体名。 | 以 declaration 分别保存 employer、payroll 和另一个主体的 payment。分别带真实样本依据、起止和限定条件，核各自记录、修订及整份版本。 |
| M02 `/business-units`、`/departments` | bu、department 创建另写 operationReason，读相应分类。bu.reference.read 读获权引用，部门另读 status、读写 managementBuId。 | 选管理业务单元，根部门不传上级。核两项创建、部门原件和批准范围内的引用。 |
| M03 `/job-functions`、`/job-families`、`/grades`、`/jobs` | jobfunction、jobfamily、grade、job 另读 status，职务另读写 jobFunctionId、jobFamilyId、gradeIds。 | 职务从 function-reference-context、reference-context 和 grade-reference-context 按拟段选用。联验另授独立职务的 job.record.add 写 effectiveDate、operationType、gradeIds。 |
| M03 `/assignment-policies` | assignmentpolicy 的 read、history.read、maintain 同上项规则字段。 | 选 Employee、hire、JobOnly。用途和任职规则换版都带预期版本，原记录号和原修订精确查回。 |

F 的人员用途和留存政策、E 的客户首聘规则 T02-employee-1（示例自 2026-12-15 覆盖两例）、M03 的任职规则分别配置和核版。逐项缺失时保持其余条件齐全，分别验证受影响的登记或首聘不能办成。消费方按需授 legalpurpose.check、assignmentpolicy.check 的 rule 和主体名称。E 的直接首聘与原件历史用 [F、E 专用授权](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7718469380)，不能扩给录用转入。E 按 [403](../m04/403-hire-technical-contract.md#first-hire-bootstrap) 另核部门、职务、职级当前与历史的 name、status、effectiveDate，职务另读 gradeIds。C 按同一职级、实际任职与归属定薪和建组。交接业务日、有效期、对象号、来源版本、记录与修订、实际采用，不以同名重查。每步独立提交号，同号同内容重送核原回执和单一生效结果，异内容按对象合同拒绝。撤单项读写、旧版本冲突、取消、引用中途失效分别查结果，失败不得新增业务记录、修订或下游采用。受理记录与业务成功分开核。

<a id="payer"></a>

## 2 [M10-BR-047](044-first-payroll-preparation.md#m10-br-047) 主体资格覆盖

在 `CalculationRules` 的正常计薪规则入口独立进入，沿用 ruleRead。主体和排除均按 [F 现行判定](../../../internal/bootstrap/payroll_access.go) 核实际计薪归属及 payroll.rule.read、payroll.rule.maintain 对应的 payrollRule 字段，独立核读、维护及组日历权。前缀 `/payroll/payers`。按以下顺序取数，不从定义、薪资组列表或页面缓存拼装主体。

1. `GET /eligibility-override/candidates` 按 businessAt、search、page、pageSize 查获权主体，按 payerId 精查。仅显示命中的名称、编号和总数。选中后以 `GET /{payer}/eligibility-override` 按 businessAt 读有效设置。无 revision 表示未登记的默认状态。按同路径下 `/revisions/{revision}` 取不可变原件，previousRevision 仅在获权返回时开放。
2. 同路径下 `GET /maintenance-context` 带拟起日 from 和 save 或 delete。先以所选日探查，首次创建取服务给的 defaultEffectiveDate，再按实际拟起日重取。后续不套默认日。target 是该日原值，allowed 只对本次办理有效。[可选值](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7718430602)按 save 的 allowedValues 展示，原值仍可见。不能用真假取反推断许可。delete 只核该动作的 allowed。默认日没有有效组或引用时保留已获权的查询上下文，允许换日重取，不静默改日。首次默认仅初始化一次。即使 1900-01-01 无实际组而返回不可用，拟起日仍可改为 2027-04-01 重取，不恢复旧许可，也不重置用户输入。修改日期、主体、动作或换会话，立即废弃旧许可、候选和迟到响应。可读不能维护时不依赖登记头。撤读清相关内容，撤维护保留仍可读的正文与草稿、禁止提交。
3. POST 到主体设置路径，显式传 from、布尔 eligibilityOverride 及获权 expectedRevision。初建确实无头才省略预期号。例：四月有效版 T，五月另登记 H，再更正四月，按 T 带原值，按 H 防并发。删除独立取许可，传确切起日、预期号和 delete=true，省略开关。删后重建须用更新后的头。由 C 在事务内核受影响原新作用段、动作、规则写权、登记头及请求摘要。冲突后保留仍获权草稿并要求重核，不自动改用新头提交。
4. 保存后显示受理版和原号，另读当日结果。丢包用同主体路径下 `GET /receipts/{requestId}` 按本人请求号查原结果，保留不含正文的号供再次输入。撤读后拒绝查询，登记后继再恢复读权仍取首次受理版。不得改读最新有效版冒充回执。
5. 按 [213](../../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) 从主体详情独立读取[现权日志](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7718520958)。同路径下 `GET /changes` 返回按登记倒序的 items，含 action（create、insert、correct、delete）、operator、recordedAt、from、revision，仅列有权读取的原件，不显示受限条数。四月 T、五月 H 后追溯删四月，删除版 D 的上次登记是 H，被删原件是 T。前者只作登记导航，后者用服务端明确给出的 sourceRevision。写回、原键重送、回执、详情、日志及原件查询分别按现权裁剪两种号。追溯更正同理。删后重建、另一获权人查询、单撤原件读权分别验证，不能从列表相邻顺序推导，受限目标不出号或链接。

<a id="calendar"></a>

## 3 [M10-BR-048](044-first-payroll-preparation.md#m10-br-048) 日历排除

由 `GroupSetup`、`GroupFields` 沿用 `GET /payroll/setup` 的组、日历、现权及变更记录。按日期、组和原修订定位，原件显示当版排除编号，当前候选名称不得当作旧版名称。

- 组和月份明确后，`GET /payroll/member-calendars/exclusion-candidates` 传 groupId、month（YYYY-MM）。核 expectedVersion 与编辑原版一致。R1 表单遇到 R2 时整表重读，提示重核并保护仍获权的未存修改，不得把 R2 号配给旧支付日、依据或排除。展示 items 的 code、name、id、programId、revision、from、until。按稳定 id 组织可读段，使用 Go 对全部相关段给出的 editable。换组月立即清旧选择和许可。跨月同名同码不继承上一月的勾选。
- 以服务给的 excludedElements 全集带原值。只允许更改明确可改的项目，无候选、不可改或已离开处理列表的原项须保留。读取失败或版本不符不允许提交过时的排除变动。未动排除时从命令省略该字段，不能把读取失败当空集。其他日历修改可独立办理，不能静默丢弃已有草稿。
- `POST /payroll/member-calendars` 带原有 groupId、month、payDate、适用的 adjustment 及既有版 expectedVersion。排除改变才传最终完整 UUID 数组，显式 [] 只在原项均可撤时表示清空。Go 在保存时核实际组月日历权和涉及处理列表各段规则权，防重复、过时和漏删不可改项。删除日历选择确切日历修订，带 delete=true、原组月、支付日与 expectedVersion，省略排除。删除与发布、更正同样在提交前保留本人请求号。删除 R1 成功但回包丢失时，先查原号，未确认不得换键重删。同键同内容重送须返回原结果。删除后同组月重建使用删除头并带出保留的原排除，未改省略字段，原删除版及被删 R1 仍可查。通过 `GET /payroll/setup-receipts/{id}` 以本人请求号取 target、revision，按两号查 setup 中同版原件。
- 构造月中规则切换、同名异号、前后段同号、单段撤权、旧排除已退出处理列表的样本。只改支付日须保留排除。另改可改项，核受限项原样保留。越权增删、旧版及非法项目拒绝，核无新增日历修订。单撤规则读权不显示受限名称和来源，单撤组日历权另核表单与回执。

## 4 联验与回程

沿用 [012](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)、[121](../m02/121-dated-object-admission-matrix.md)、[026](../../adr/026-date-display-and-input-format.md)。各写请求使用本会话 CSRF 与独立请求号，工资命令用 Idempotency-Key，同内容同键重试，内容变化另取号。处理中禁重复提交。返回、取消和跨页沿用未保存保护，放弃后焦点回触发控件，保留筛选、选行、页码和滚动。读权变化或切会话时清除不再可读的原件、候选和草稿，不能让旧响应恢复。重获权限重新查询。记录时刻显示北京时间并保留原值。

同构建正常账号和受限账号从菜单分别办理，真实 Go/API 与隔离 PostgreSQL。桌面 1440×900、100% 对照同构建计薪规则和原日历。关键流程另以有界面 Chromium 校准内容区 1280×900，固定外框原生 200%。核键盘、滚动、日期重选、取消、旧表单撤权及拒绝后零新增、保存丢包、重启不复授、查原号与回程。按 [044 第 4 节](044-first-payroll-preparation.md#m10-br-048) 查三个试算及原采用，核实际归属 BASE_ONLY 和差额 300 元。无行时核页面的项目、作用段和原因，另按获权试算 calculationDecisions 核 elementId、programRevision、calendarId、calendarRevision、payerId 和 outcome。开关修订另以办理原件为证，不从无行原因推断。生成行时核原输入修订、采用号和金额。记录候选、实号、首败、整改、复验及未覆盖项。接口直调、正常菜单和 C 的最终验收各自列证。
