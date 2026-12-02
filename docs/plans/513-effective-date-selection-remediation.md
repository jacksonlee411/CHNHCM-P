# CHNHCM-513 生效日期查询与办理目标修复计划

经办人查某日的资料或查历史原件后，应能回到原先选中的生效记录。原记录已删除时，须重新选择才能对另一条办理。发起更正、撤去、暂停或恢复时，保存结果应对应本人选择的记录和动作。薪酬计划的普通维护与独立按日查询已完成整改。本计划另登记了该对象在变更日志旧书签上的问题。[项目登记](../governance/registry.json) · [日常维护与专项按日查询](../adr/123-current-maintenance-and-dated-query-boundary.md) · [已交付的薪酬计划行为](../verification/212-compensation-plan-timeline.md)

实施人员按[五批改动与接口合同](#delivery-design)定位代码与依赖，按[十项业务用例](#3-验收用例与关闭条件)逐项复验。评审轮次、退回项和通过的方案版本见[实施方案评审记录](../verification/513-implementation-plan-review.md)。

## 1 发现登记

2026-12-02 在 `wt-dev-f` 提交 `f968a5b` 累计确认十项待修发现。初查登记 513-01 至 513-04，按 406 逐项复核增加 513-05 至 513-07，多轮评审增加 513-08 至 513-10，并补充 513-06 的历史读取分支。406 的 45 个类型键全部纳入，部门总额和岗位额度分开核查，共 46 项。累计 25 项直接涉及已登记问题，10 项随父记录或父页受影响，11 项在已查路径未见同类问题。[初查证据](../verification/513-effective-date-selection-assessment.md) · [首轮 406 核查](../verification/513-406-object-date-selection.md) · [多轮评审与当前明细](../verification/513-date-selection-review-rounds.md)

| 编号与对象 | 触发条件和业务影响 | 处理次序与责任 |
| --- | --- | --- |
| [513-01 职级薪酬标准](#grade-rate) | 选七月薪标后查六月末，更正表单改为一月记录，返回也未恢复七月。旧停用薪标在独立按日查询中仍返回旧金额和更正动作，同期计划已识别该薪标失效。 | 第三批，M09 薪酬配置维护者 |
| [513-02 部门编制分配](#department-quota) | 从五月总额查四月末，只显示当日分配。查一月总额的生效首日，则可直接更正一月总额。查询日期成为进入另一条总额记录办理的入口。 | 第五批，M03 编制维护者 |
| [513-03 岗位补员](#replenishment) | 经办人点「暂停补员」并填写原因，将业务日期改到已暂停期间，同一草稿实际保存成「恢复补员」，补员状态随之改变。 | 第一批，M03 岗位维护者 |
| [513-04 个人基本工资旧书签](#pay-bookmark) | 原核定撤去后，打开原 `payDay` 书签会显示另一笔工资，并可更正该笔。原链接的经办人没有选择这笔核定。 | 第四批，M09 个人薪酬维护者 |
| [513-05 职务与岗位原件返回](#staff-record) | 职类、职务系列、职务、职级、职级阶梯、岗位六类详情均会在「返回当前资料」时丢掉仍存在的所选记录。经办人从七月原件返回，更正表单带出一月原值。 | 第二批，M03 职务与岗位维护者 |
| [513-06 职务与岗位失效书签](#staff-record) | 同六类对象在原节点删除后提示定位失效，但仍给默认记录提供更正。六类均已实际把更正保存到另一条记录。 | 第二批，M03 职务与岗位维护者 |
| [513-07 薪酬配置失效日志书签](#compensation-log) | 原节点删除后，职级薪酬标准和薪酬计划的变更日志书签会自动清除记录 ID。获权管理员能直接更正另一条薪标或计划，包括该计划的组成项与适用范围。 | 第三批，M09 薪酬配置维护者，X02 范围维护者参与复验 |
| [513-08 组织历史读取失败后的返回](#organization-return) | 七月记录当前仍在。按更早来源或不可用来源查看七月后点「返回当前资料」，业务单元更正实际写入一月。企业等七类组织主数据共用此返回逻辑。 | 第二批，M02 组织维护者 |
| [513-09 工资核定原件返回](#award-original) | 用复制的工资试算原件地址打开一月的 13,000 元，返回工资核定却可更正十一月的 12,000 元。两笔核定均存续。 | 第三批，M09 个人薪酬维护者 |
| [513-10 残缺的历史来源进入现行办理](#incomplete-source) | 来源参数显式为空或成对的核定原件标识缺一时，若干页面重新获取当前资料并显示办理动作。涉及人员、任职、规则、岗位、编制、招聘及薪酬。 | 第二批启动，各对象维护者按逐项表负责，薪酬配置和个人工资与各自批次合验 |

## 2 按对象实施

<a id="replenishment"></a>
### 2.1 岗位补员 · 513-03

岗位管理员从「设置 → 职务配置 → 岗位 → 查看补员安排」明确发起暂停或恢复。草稿保存该动作和岗位身份，表单显示正在办理的动作。允许调整办理日期，按新日期重读状态。新状态与原动作冲突时保留原因，提示改选日期或取消。只有经办人重新发起另一动作，才可按相反方向保存。沿用 Go 对岗位有效性、当日已有决定、原状态、版本和提交号的校验，关闭草稿及查回原提交均可回到原岗位。[暂停与恢复合同](../specs/m03/313-position-capacity-contract.md#m03-br-029) · [补员表单](../../apps/web/src/features/staffing/Replenishment.tsx) · [Go 写入校验](../../internal/contexts/staffing/infra/postgres/replenishment.go)

<a id="grade-rate"></a>
### 2.2 职级薪酬标准 · 513-01

薪酬管理员从「设置 → 薪酬配置 → 职级薪酬标准」选择生效节点。普通详情按记录 ID 定位，新增、插入、更正和删除继续遵循该节点的动作、修订和版本约束。「查看该日」进入独立只读查询，已有 `referenceDate` 书签也进入这一视图。由维护页查日时保存原选记录及发起控件，返回后恢复选择和焦点。原记录已失效时提示重新选择。直接打开日期书签时，须明确选择生效记录后才能办理。[职级标准页面合同](../specs/m09/212-compensation-configuration-pages.md) · [薪标详情](../../apps/web/src/features/compensation/RateDetail.tsx)

沿用薪酬计划的接口分工。普通薪标详情接受 `recordId`，拒绝 `businessAt`。独立按日接口只返回获权结果，使用 Go 已有的有效记录判定，覆盖适用末日、下一生效日、空档和旧停用段。日期读权、金额读权分别核对。记录维护和历史原件继续按原身份读取停用记录，计划与员工核定保留保存时采用的准确修订。实施时同步调整 211、212、OpenAPI 和生成客户端，保留 212 约定的按日核对能力。[制度生效与历史](../specs/m09/211-compensation-configuration.md#m09-br-005) · [Go 时间轴](../../internal/contexts/compensation/domain/timeline.go) · [薪标读取](../../internal/contexts/compensation/infra/postgres/rate_read.go)

<a id="pay-bookmark"></a>
### 2.3 个人基本工资旧书签 · 513-04

薪酬经办人从「人员 → 人员名录 → 所选任职 → 薪酬」使用工资轴。普通入口同时带有合法 `selectedAwardId` 和旧日期时按 ID 定位。仅含旧 `payDay` 的链接，只有在现权下能用保留的修订确认该日始终属于同一笔、且当前仍有该起日时才转换为其 ID。日期落在两节点之间或原节点已撤去时，提示重新选择，提供获权时间轴。撤去后同日另办的核定有新的 ID，单凭旧日期已无法确认原笔，也由经办人重新选择。解析期间及失效状态均不展示默认核定的金额或办理动作。未指定核定的普通入口继续按 215 选择今日适用或首笔未来核定。历史原件仍由日志按准确修订、当前权限打开。[工资页面合同](../specs/m09/215-assignment-base-pay.md#pay-page) · [核定身份与修订](../specs/m09/216-assignment-base-pay-contract.md) · [旧书签处理](../../apps/web/src/features/compensation/BasePayPanel.tsx)

<a id="department-quota"></a>
### 2.4 部门编制分配 · 513-02

编制管理员从「设置 → 职务配置 → 部门编制分配」进入部门详情。保留「查看指定日」及列出总额、岗位额度和岗位归属变化的时间轴，按日统计照常展示。统计请求即使命中总额起日，Go 返回获权的当日分配，总额记录的更正、改日和删除动作留到显式选中该条时提供。需要更正、改日或删除时，经办人明确选中具体部门总额节点，服务端按记录 ID、版本、动作权限及首条约束提供办理。即使统计日已与节点日期相同，仍能显式选中。只有岗位变化的节点不能借用更早的总额进入更正。[部门分配合同](../specs/m03/313-position-capacity-contract.md#m03-br-040) · [部门详情](../../apps/web/src/features/staffing/QuotaDepartment.tsx) · [服务端记录动作](../../internal/contexts/staffing/application/allocation.go)

「调整编制」仍从独立表单发起，可承接统计日期，按明确的办理生效日重读部门总额及岗位原值并联合校验。列表、岗位明细和历史原件的返回分别还原部门、统计日和来源。实施时在 313 写清统计、整笔调整与单条总额维护的入口差异。[编制读取](../../internal/contexts/staffing/application/quota_reads.go) · [整笔调整表单](../../apps/web/src/features/staffing/AllocationEditor.tsx)

<a id="staff-record"></a>
### 2.5 职务与岗位主数据 · 513-05、513-06

职务配置管理员在六类对象上查看原件后，「返回当前资料」应带原记录 ID，以当前授权重读该记录。记录仍存续时，按其当前日期、原值及最新修订进入维护。记录已删除、身份不可用或已失去读权时，按现有权限合同提示重选或限制访问。对显式失效的记录，Go 读取和前端都须阻止办理其他记录；有权者可以查看时间轴并主动选中另一条。只输入对象身份的正常入口继续按今日适用或首条未来记录选择。[普通维护与来源返回](../adr/123-current-maintenance-and-dated-query-boundary.md) · [六类共用详情](../../apps/web/src/features/staffing/Detail.tsx) · [记录与动作读取](../../internal/contexts/staffing/application/reads.go) · [组织详情对照](../../apps/web/src/features/organization/DatedPages.tsx)

<a id="compensation-log"></a>
### 2.6 职级薪酬标准及薪酬计划的变更日志 · 513-07

薪酬管理员重开带明确记录的日志书签时，保留所选身份。该记录仍存在，可在当前授权下对它办理。原节点已删除时，保留查看获权日志与准确原件的入口，提示原记录不可定位，在经办人主动选中另一条前关闭记录办理动作。即使没有存续记录，仍按日志权限提供原件和返回路径。计划更正沿用父记录 ID 校验组成项与范围，薪标更正同样校验所选节点。删除回执已有的后继定位、普通书签的失效反馈、计划的独立只读查日分别回归。[薪酬配置页面合同](../specs/m09/212-compensation-configuration-pages.md) · [薪标日志](../../apps/web/src/features/compensation/RateDetail.tsx) · [计划日志](../../apps/web/src/features/compensation/PlanDetail.tsx) · [计划提交](../../apps/web/src/features/compensation/PlanEditor.tsx)

<a id="organization-return"></a>
### 2.7 组织资料返回当前记录 · 513-08

覆盖企业、业务单元、部门、国家／地区、行政区划、企业地点和法律实体。「返回当前资料」从原地址提取明确指定的记录 ID，以当前权限在当前来源重读。旧来源没有该节点、来源已不可用时也执行同一定位。若当前仍有该 ID，使用当前修订；若当前也缺失，显示重选入口。对已经明确办理成功的删除，保留回执指定的返回行为。[共用组织详情](../../apps/web/src/features/organization/DatedPages.tsx) · [普通维护定位](../adr/123-current-maintenance-and-dated-query-boundary.md)

<a id="award-original"></a>
### 2.8 工资核定原件返回 · 513-09

从试算页在原标签查看原件后仍能返回原试算，从日志进入仍能返回原日志。复制到新标签等没有发起页上下文的有效原件，点「返回工资核定」时按原件的核定 ID 在同一任职重读。若原入口另外保存了明确的返回核定，优先恢复原选择。目标撤去、任职不符或失权时须提示或重选。工资旧日期书签的转换也须区分当前唯一命中与撤去后同日另办；只读当前时间轴不足以判定后者，无法由 Go 在现权下证明原笔时转入重选。[工资页面](../specs/m09/215-assignment-base-pay.md) · [工资原件返回](../../apps/web/src/features/compensation/BasePayPanel.tsx)

<a id="incomplete-source"></a>
### 2.9 识别残缺历史链接 · 513-10

各对象按自己生成的原件链接区分正常入口、完整来源和残缺来源。来源键显式为空、同一单值来源有冲突值，或工资 `award` 与 `awardRevision` 只剩一个时，停止读取现行可办详情，显示修复链接或明确返回的入口。姓名、金额、期间及可办动作按当前授权重读。对于本来就允许按来源查看整版的地址，只校验该合同要求的字段。组织共享详情对损坏来源的拒绝可作对照。底层 API 和页面分别按各对象的合法输入验证，保留既有正常缺省入口。[当前影响与证据层次](../verification/data/513-406-object-date-selection/review-rounds.csv) · [历史与返回](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-history)

## 3 验收用例与关闭条件

| 对应发现 | 候选构建必须得到的结果 |
| --- | --- |
| 513-03 | 准备自 `2027-02-01` 暂停的岗位。在 `2027-01-15` 发起暂停并填原因，改到 `2027-02-02` 后，页面指出当日已暂停，原填原因仍在草稿中，新增决定数为零。反向以恢复草稿改到允许补员日，结果同样受保护。另在合法日期各保存一次暂停与恢复，核对回读状态、原因、日志及同号重送。 |
| 513-01 | 在 P408-P5 选择 `2027-07-01`，月薪上限 16,000 元。查 `2027-06-30` 只读显示 15,000 元，返回后更正仍带七月及 16,000 元。刷新日期书签、到期次日和旧停用段的查询都保持只读，空档返回没有适用版本。停用前一日仍可按日查到年额 180,000 元，停用首日起至下一有效版前按日查询均为空档，旧金额仍可从获权原件及原采用查回。查询者全程只有读取能力，查日和取消产生零修订。 |
| 513-04 | 准备同一任职 `2026-11-30` 月薪 12,000 元、`2027-01-01` 月薪 13,000 元。一月旧书签原可定位第二笔，撤去后重开须提示重选。经办人主动选择十一月才可更正 12,000 元，撤去前的 13,000 元仍可凭权限从日志读取。撤去后同日另办一笔，再开日期书签须重新选择。另测区间内日期、显式 ID 与日期同时存在、无核定的正常入口和失去该任职读权。 |
| 513-02 | 准备 `2027-01-01` 总额 10、`2027-05-01` 总额 12。由五月查 `2027-04-30` 和一月首日均显示 10，统计结果均无总额记录的写动作。主动选择一月总额后更正带入 10，五月仍为 12。再验证只变岗位额度的日期、首条删除保护、按统计日另办整笔调整、取消，以及从岗位明细返回时恢复原部门和统计日。 |
| 513-05 | 六类对象各建一月、七月两条。选七月，从该条日志打开确切原件，再返回当前资料，确认仍选七月同一 ID、使用当前修订、更正带七月原值。当前记录另行改日时也按身份返回。取消回到原节点。 |
| 513-06 | 各保存七月书签，再删除该条。重开时显示定位失效，服务端和页面均不提供针对一月的更正，存续记录修订无变化。主动选择一月后才可更正。另将仍有效的七月 ID 配上尚无七月节点的一月来源，返回明确的空选中或不可用，不能将一月名称、日期或金额当作所选原件。检查只读用户、无权访问、有效旧来源以及普通无记录参数入口。 |
| 513-07 | 在两类对象的七月节点分别保存基本资料和变更日志书签，再删七月。重开两个入口均不能直接写一月；日志及获权原件仍可读。经办人明确选择一月后可更正。计划同时核对一月津贴和范围在重选前的原值、原版本，核对空时间轴、只读用户及按日查询。 |
| 513-08 | 准备一月和仍有效的七月记录。分别用不含七月节点的早期来源和已无法读取的来源打开七月，再返回。七类组织详情均定位到七月同一 ID，未修改一月。再覆盖当前也缺失、无权、合法删除回执和合法历史返回。 |
| 513-09 | 复制一月 13,000 元的准确核定原件到新标签，返回并更正时 ID 和原值仍为一月，十一月 12,000 元及其修订保持原值。另验原件仍可查但核定已撤去、显式返回核定、日志返回及同标签试算返回。 |
| 513-10 | 对逐项表列出的入口分别测正常无来源、有效来源、空来源及冲突来源，对工资原件另测只带核定 ID、只带修订。残缺状态下零现行写动作、零业务提交；完整原件只读，正常维护依当前权开放。逐个追到实际承载更正的父页。 |

每项先用同一合成样本重现第 1 节结果，再在候选构建运行针对性的 PostgreSQL/API 和浏览器回归。记录受测提交、角色、原选记录、实际请求及修订或办理记录增量。验证者以同构建的薪酬计划只读查日及业务单元的记录返回为对照，在 1440×900、100% 从正常菜单检查日期切换、键盘、返回焦点和草稿保护，关键流程另测原生 200%。编制和薪标由查询者复核可见字段。涉及写入、删除的复验均使用隔离库。[共享页面验收](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) · [项目验证入口](../../Makefile)

## 4 实施进度与交接

2026-12-02 已完成初查、406 逐项复核及多轮评审，十项均待修。按第 1 节的批次先处理会写入相反决定的岗位补员，再处理六类主数据共用的记录定位和两类薪酬配置的办理入口，随后处理个人工资书签及部门总额。组织返回及各域历史定位按第二批推进，工资原件返回纳入第三批。领域维护者随各项修订对象合同与实现，验证维护者按发现编号填写实际复验结果。每项关闭以新候选满足第 3 节、既有历史原件和回执可查为准。[初查基线](../verification/513-effective-date-selection-assessment.md) · [406 补充基线](../verification/513-406-object-date-selection.md) · [登记与归档](../governance/014-document-management.md)

产品复验通过后，按 003 由 F 维护 4386、E 维护 4497。更新前备份原库，保留原卷与授权，按各自已有样本复查。4497 可用固定薪标书签，4386 按实际角色和人员入口核对。记录实际端口、样本、结果及限制，回收专项临时环境，再登记完成与归档。[固定环境交接](../verification/212-compensation-plan-timeline.md) · [验收环境更新](../adr/003-implementation-stages.md#acceptance-environment-update) · [临时资源收尾](../adr/003-implementation-stages.md#development-environment-cleanup)

<a id="delivery-design"></a>
## 5 五批改动与接口合同

已有生效记录及其期间是唯一时间轴。查询日只回答“该日适用哪一版”，进入维护须确定记录 ID，保存还须核验该记录的当前版本。原件以保存时的来源和修订定位，独立发起的业务决定保留经办人选择的办理日期和动作。薪标、计划确有期限的记录继续保存本版真实末日，Go 取该版期限与后继起日中较早的期间边界。五批沿用各域现有记录，查询日不写回主数据。[按日维护合同](../specs/m02/120-dated-maintenance-technical-contract.md) · [普通维护与查询分工](../adr/123-current-maintenance-and-dated-query-boundary.md)

### 5.1 第一批 · 固定补员草稿的动作（513-03）

在岗位补员页点「暂停补员」或「恢复补员」时，把岗位 ID 和目标 `paused` 写入草稿。办理日和原因可编辑。改日后以岗位、日期为键重新读取额度与补员状态；只有最后一次请求与当前输入一致、当前用户有权且当日允许所选动作时才开放保存。已暂停的日期不能再办暂停，原因留在原草稿，用户可改回合法日期或取消。提交用草稿内的动作和该次读取的版本。Go 在同一写事务内重验日期、岗位、权限、预期版本和原状态。版本冲突后再次核对原动作；提交结果未知时走原提交号的查回路径。验收同时比对请求中的布尔值、决定行数、回执和回读状态。[补员页面](../../apps/web/src/features/staffing/Replenishment.tsx) · [Go 状态及写入](../../internal/contexts/staffing/infra/postgres/replenishment.go)

### 5.2 第二批 · 选行、来源与各对象入口（513-05、513-06、513-08、513-10）

**职务与岗位。** 在 Go 的 `detailView` 中先解析显式 ID，在请求指定的来源内定位。命中时构造该行的详情和维护上下文；显式未命中时返回 `selectionMissing=true`、`selectedRecord=null`、获权时间轴，省略新增锚点、停启用及区间插入等依赖该行的上下文，关闭行级办理，保留独立授权的历史读取。空选中分支须先于索引访问，标题、未来标记和关联资料也不能使用默认行。无显式 ID 的正常详情沿用原默认选择。整份来源不存在或不可读仍走原访问错误。修改 OpenAPI 的共用及各对象详情响应，使必有的 `selectedRecord` 可以为 null，重新生成客户端，逐个核查选中摘要、详情、编辑、冲突重读、日期导航和岗位关联入口的空值处理。准确历史缺行时只允许在该份来源内继续选择。当前记录失效时，用户主动点选存续节点，才以新 ID 启用办理。[Go 共用详情](../../internal/contexts/staffing/application/reads.go) · [详情与返回](../../apps/web/src/features/staffing/Detail.tsx) · [编辑与冲突重读](../../apps/web/src/features/staffing/Editor.tsx) · [API 合同](../../api/openapi.yaml)

**返回当前。** 先解析原地址中唯一且合法的记录 ID。M03 六类详情以及 M02 七类组织详情，切出原件时移除来源，带该 ID 重新读取当前资料。若原地址没有指定 ID，可保留合法原件中实际选中的存续记录。旧来源请求返回空选中或错误时，仍按地址里的合法 ID 重读；非法或歧义 ID 则提示重新选择。加载中、失败时清除前一视图的写控件。删除回执明确指定的后继或已删原件继续走回执路径。覆盖来源失权、对象失权和同日另建新 ID 三种情况，保存始终携带新读取的修订。已打开的编辑器如收到失效或权限变化，保留原草稿和目标供核对，禁用提交；切换目标须经过既有未保存保护。[组织共用详情](../../apps/web/src/features/organization/DatedPages.tsx) · [合法删除回执对照](../../tests/e2e/delete.spec.ts)

**历史参数逐入口接入。** 页面先判定来源字段是否出现以及出现次数，再发请求。Go 的 HTTP 入口按各端点允许的参数校验；`queryValues` 已拒绝未知键、重复单值及错误编码，仍需在取 `Get` 前区别显式空值与缺席。前端和 Go 共用各自层内的解析方式，各对象声明自己的合法组合。对损坏的历史输入，页面显示不可用和可选返回入口，禁止发出缺省的可办详情请求。生成普通链接与回执时省略无值的来源键，保留合同允许为空的列表检索条件。下表列出第二批应覆盖的四组入口，薪酬入口在第三、四批随实际调用方再验。十项随父页受影响的数据均追到实际承载办理的父页。[路由核查明细](../verification/data/513-406-object-date-selection/review-rounds.csv) · [Go 查询解析](../../internal/bootstrap/api.go)

| 对象及入口 | 区分的输入与验收样本 |
| --- | --- |
| 人员档案、任职与人事办理 | 区分档案 `source`、任职 `sourceVersion`、办理明细 `adoptedRef` 及该入口支持的来源。空来源不得打开档案更正、任职新增或恢复现行合同办理入口。七类人员行随档案复验。人员日志只带 `logAction` 时，允许展示获权日志列表，不能把列表宣称为一笔原件。 |
| 职务与岗位六类、汇报结构、部门总额与岗位额度 | 核对 `sourceVersion` 和节点下钻的 `structureVersion`。结构日期可以保留，失效原件不能拼成现行节点链接。分别验证菜单里的更正、调整上级、调整编制及调编。 |
| 法律实体用途、任职与占编规则、招聘录用 | 规则的 `ruleVersion` 与筛选日期、行 ID 分别解析。录用的来源损坏时不得打开登记接受；同一通知的完整原件仍按原修订和当前权限读取。 |
| 薪标、薪酬计划、个人核定 | 区分配置原件的 `sourceVersion` 与普通生效记录 ID；工资原件要求 `award` 和 `awardRevision` 成对且合法。计划组成和 X02 范围随父记录验证。日志、试算和比较原件已有的返回上下文分别保留。 |

### 5.3 第三批 · 薪标查询、配置日志和核定原件（513-01、513-07、513-09）

**薪标。** 将普通 `GET /api/v1/compensation/grade-rates/{id}` 收窄到可选 `recordId`。新增与计划同形的只读 `GET /api/v1/compensation/grade-rates/{id}/on-date?businessAt=YYYY-MM-DD`。Go 先检查对象、日期读权，再用 `ApplicableAt` 找有效段，按金额字段授权投影。无有效段按计划的 `M09_NO_APPLICABLE_VERSION` 回应；查询响应仅含获权资料。普通详情继续接受停用记录 ID 以办理合法维护。编辑器的冲突重读和插入时的前条读取继续使用原记录 ID；按日结果不提供动作、维护窗口或时间轴写入口。从维护页查日时保留原选 ID 与触发控件；直接打开旧 `referenceDate` 书签进入只读查日。计划组成、个人核定依据已有明确薪标 ID／来源的链接保留精确语义，仅携带业务日的链接走查日入口。切换公开接口、客户端、Go 读取及浏览器调用在同一候选完成。[薪标路由](../../internal/bootstrap/compensation.go) · [计划查日对照](../../internal/contexts/compensation/infra/postgres/plan_read.go) · [薪标调用方](../../apps/web/src/features/compensation/rates.ts) · [计划引用](../../apps/web/src/features/compensation/PlanFacts.tsx) · [工资依据](../../apps/web/src/features/compensation/BasePayFacts.tsx)

**薪标与计划日志。** 移除两页收到 404 后自动删除 `selectedRecordId` 的逻辑。日志页根据对象 ID 独立调用现有 `/{id}/history`，Go 按当前历史权限裁剪；确切原件仍带 `sourceVersion` 读取。普通详情失败只使该条的办理不可用。用户可留在日志或明确进入选择界面，后者只展示获权的生效节点，点选后才重读选中记录及动作。无存续节点时仍可读获权日志；对象或历史失权时按该入口现有授权合同返回。日志页外壳、页签及内容区由独立历史请求驱动，表头动作和编辑器仍要求当前选定记录读取成功；详情缺行不能遮住日志。分别验证时间轴已空、只有普通读权、普通与历史均获权、失去对象读权四种情况。沿用薪标和计划既有日志授权，并按当前对象读权与历史读权的字段交集展示原件。按会话、对象、记录和来源丢弃过期响应，切换后不得沿用前一条的按钮。损坏来源先报错；有效查日链接附带的返回 ID 只用于返回，查日期间保持只读。选择界面从现有获权详情投影日期和 ID，用户点选前不渲染默认金额或办理。[计划详情](../../apps/web/src/features/compensation/PlanDetail.tsx) · [薪标详情](../../apps/web/src/features/compensation/RateDetail.tsx) · [薪标历史读取](../../internal/contexts/compensation/infra/postgres/rate_read.go)

**工资原件。** 正常试算、日志或比较原件的在页返回优先恢复有效的发起上下文。独立新标签没有发起上下文时，「返回工资核定」取明确的返回核定 ID，缺省取所看原件的 `award`。校验原件确属当前任职，再以该任职和目标 ID 读现行核定。已撤去时提供获权节点供重选；任职或工资失权时按访问错误处理。原件模式独立调用现有准确修订接口（格式头 2），解除页面对默认工资读取成功的依赖，返回响应中的任职须与地址一致；损坏、无权或跨任职的原件均不显示金额和办理。若独立标签的原件未能校验，只允许明确回日志或获权重选。当前核定存在且有更正权时，更正提交所选 ID 及当前修订。以十一月和一月工资各自的 ID、金额、修订及原件回读判定结果。[工资原件返回](../../apps/web/src/features/compensation/BasePayPanel.tsx) · [试算来源链接](../../apps/web/src/features/payroll/TrialFacts.tsx) · [Go 写入目标](../../internal/contexts/compensation/infra/postgres/award_write.go)

**核定重选。** 第三批在 M09 公开读合同增加 `GET /api/v1/compensation/assignments/{assignmentId}/base-pay/selection`，与工资页一样收发 `X-Base-Pay-Format: 4`。沿用 `readSalary`、`awardTerm` 和普通轴的同一段当前节点取数，按租户、任职范围、任职撤销及当前读权裁剪。返回 `dates`，元素复用 `AwardDate` 的 `effectiveDate`、`awardId`；此投影无需默认选中行，不返回工资、历史笔数或写能力。目标不可用但任职仍可读时供主动重选；任职不可读时沿用普通工资的不可用响应，无节点时显示空选择。普通入口仍由现有 `AwardTimeline` 提供。版本冲突或服务失败保留原身份供重试，不能据此判断记录已撤去。[公开合同](../../internal/contexts/compensation/public/awards.go) · [同一事务内读取和授权](../../internal/contexts/compensation/infra/postgres/award_read.go) · [工资客户端](../../apps/web/src/features/compensation/basePay.ts)

### 5.4 第四批 · 旧工资日期书签（513-04）

给第三批的同一选择接口增加可选的 `legacyDay`。先判定原件参数组合是否合法，残缺原件即使另带合法选中 ID 也停止读取。正常核定入口有明确合法 `selectedAwardId` 时按 ID 读；仅有旧日期时校验并传给选择接口，显式空值、非法日期或重复值均属输入错误。ID 显式为空、格式不合法或重复时同样报错，保留失效状态，不能改走日期转换。结果可确定时在节点列表外返回 `resolvedAwardId`，用它替换旧日期并重读普通核定。无法确认时返回获权节点且省略该 ID，前端保留重选状态。两次请求之间发生撤去或失权时，以第二次读取为准，禁止改读无 ID 的默认核定。[现有普通读取](../../internal/contexts/compensation/infra/postgres/award_timeline.go) · [工资 HTTP 入口](../../internal/bootstrap/compensation_awards.go)

Go 在同一授权读取事务内，以实例、任职及完整日期限定范围。先确认 `award_period` 有可读核定的精确起日，并且具备该任职的现行历史读权，才查不可变的 `award_revision` 中曾使用该日的不同 `award_id`。只有现行读权而无历史读权时，对旧日期统一要求从获权节点重选。同笔多次更正仍只有一个身份；旧笔撤去再同日另办会出现不同身份。只有唯一身份与当前节点一致才允许转换。遇到无法判明的存量证据也要求重选。接口仅返回获权当前节点、可选的确定 ID 和重选状态，不输出旧金额、历史数量或撤去原因。沿用工资读取的任职、字段及版本保护，复用同一份时间轴取数，实施时同步 OpenAPI 与生成客户端。[不可变核定与当前期间](../../db/migrations/00063_assignment_base_pay.sql) · [保留修订的写入](../../internal/contexts/compensation/infra/postgres/award_write.go)

### 5.5 第五批 · 部门总额统计和维护（513-02）

沿用 `GET /api/v1/staffing-quotas/departments/{departmentId}`。单独 `businessAt` 表示统计，默认进入也按统计处理；总额起日、岗位额度变化日和任意段中日都只给当日统计及独立整笔调整资格。把原响应 `DepartmentAllocation.allocationDates` 的元素从日期字符串改为含 `date` 和可选 `departmentTotalRecordId` 的对象，维持日期升序、去重；Go、OpenAPI、生成客户端和所有消费者同步切换。统计和总额定位共用这一列时间轴。部门总额与岗位同日变化时仍只有一个日期。只有岗位变化或无权定位总额时省略该 ID。保留现有统计日集合的授权裁剪，返回标识前核对该总额可定位权。点总额节点传 `selectedRecordId`，Go 按记录 ID 解析真实日期、检查归属与版本，再给单条更正、改日、删除资格。已有历史及回执地址中 ID 和日期共存时，按该来源及 ID 解析，缺失返回重选。按钮「查看指定日」即使输入当前节点日期也应切回统计；点同日的总额节点也必须能从统计进入维护。整笔「调整编制」分别按当日获权的总额和岗位动作控制，以显式办理日重读原值并联合保存。单条维护与整笔调整沿用各自的版本校验与回执，统计选日及取消不会改写额度。[部门读取与动作](../../internal/contexts/staffing/application/allocation.go) · [部门时间轴](../../apps/web/src/features/staffing/QuotaDepartment.tsx) · [整笔提交](../../apps/web/src/features/staffing/AllocationEditor.tsx)

### 5.6 合同、集成及交付

46 项沿用逐项表的分类。25 项直接核对受影响入口，10 项在实际办理的父页核对原版本及明细；其余 11 项作为对照，涉及共用路由或组件时复跑其既有正常、只读或历史用例。每批将结果回填到对应发现和对象，保留未测角色及样本边界。[46 项逐项对应](../verification/data/513-406-object-date-selection/review-rounds.csv)

五批在 `wt-dev-f` 按第 1 节次序集成。第一批独立。第二批先交付来源解析、空选中合同和对应页面，再由第三批的薪酬页面接入。第四批复用第三批按明确核定 ID 返回的逻辑，第五批复用第二批对编制来源的保护。每批把 Go、OpenAPI、生成客户端、全部受影响调用方及回归用例放入同一候选。领域按各自现行合同更新说明，主要涉及 M02 的 012／120、M03 的 308／310／312／313 和 M09 的 211／212／215／216。人员、任职与招聘的书签输入条款补在各自对象合同。[逐对象合同索引](../verification/data/513-406-object-date-selection/objects.csv) · [模块合同入口](../specs/README.md)

候选按批运行 `make docs`、`make boundaries`、`make check` 及受影响的真实 PostgreSQL／HTTP 用例；OpenAPI 变更重新生成客户端并做类型检查。按第 3 节在独立库从菜单实测，再用复制地址、刷新和新标签比对。每次保存记下发起及实际请求的动作、记录 ID、修订、回执和两条记录的回读；只读、重选前和取消路径核对零业务写入。历史原件、原采用、同号重试和仅查询角色均保留专门用例。达到各批验收条件后按第 4 节交接固定环境。此次方案全部复用既有持久事实，不迁移工资、编制或薪标数据。候选若需回退，成对回退 Web 和 API 构建，沿用原库并复查更新期间的回执、原件及新写入。[构建和分层检查](../../Makefile) · [修复前复现](../verification/513-date-selection-review-rounds.md)

### 5.7 实施时增补的回归

以下为候选应增补的断言。链接指向已有测试落点或可复用的样本。页面断言同时检查请求、回读和未选记录的修订；无法取得字段的角色按授权结果核验。

| 编号 | 测试落点 | 复验判据 |
| --- | --- | --- |
| 513-01 | [薪标 HTTP](../../internal/bootstrap/compensation_grade_rate_integration_test.go)、[薪标页面](../../tests/e2e/compensation210.spec.ts) | 同一记录分别从按日、维护与原采用进入。旧停用首日至后继生效前返回业务空档，编辑器按 ID 重读七月；无金额权的查询响应不含金额。 |
| 513-02 | [部门分配 HTTP](../../internal/bootstrap/staffing315_allocation_integration_test.go)、[总额与岗位页面](../../tests/e2e/staffing315-allocation.spec.ts) | 同一天「查看指定日→选总额→查看指定日」的单条动作依次为无、有、无；岗位单独变化日无总额 ID。整笔调整仍按原权限联合保存。 |
| 513-03 | [岗位补员实库](../../internal/bootstrap/position_hire_integration_test.go)、[岗位页面](../../tests/e2e/staffing312.spec.ts) | 双向改日、快速切日及另一会话先办同日决定。检查冲突不增加决定，合法保存与重送只有一条，记录的动作、原因与发起时一致。 |
| 513-04 | [核定 HTTP](../../internal/bootstrap/compensation_award_integration_test.go)、[工资页面](../../tests/e2e/compensation214.spec.ts) | 同笔多修订仍可唯一匹配；不同 ID 同日起、无历史读权、解析后撤去、失权均不能替换成其他工资。两租户或任职的同日样本互不参与判定。 |
| 513-05 | [职务共用详情](../../internal/bootstrap/staffing308_page_contract_integration_test.go)、[职务页面](../../tests/e2e/staffing308.spec.ts) | 六类逐一从当前七月进入原件，原件返回含原 ID。另测仅凭有效来源打开原件、成功显示所选记录后返回，以及当前记录合法改日。 |
| 513-06 | [职务共用详情](../../internal/bootstrap/staffing308_page_contract_integration_test.go)、[删除与历史页面](../../tests/e2e/delete.spec.ts) | 分别断言当前已删、旧来源尚无指定节点时的空选中、可见时间轴与行级动作。六类重选前一月记录均无新修订。 |
| 513-07 | [薪标页面](../../tests/e2e/compensation210.spec.ts)、[计划页面](../../tests/e2e/compensation-plans210.spec.ts) | 选中节点删除后仍可按权查看日志和准确原件。刷新、切基本资料、日志晚到、时间轴为空及历史失权均不误开写动作；保存后核对计划组成和范围。 |
| 513-08 | [组织详情](../../tests/e2e/bu.spec.ts)、[合法删除回执](../../tests/e2e/delete.spec.ts) | 七类对象分别以准确旧来源缺行、来源不可用但当前仍存续、当前也已删除返回。用两条记录 ID 核对更正原值和写入对象。 |
| 513-09 | [核定 HTTP](../../internal/bootstrap/compensation_award_integration_test.go)、[工资页面](../../tests/e2e/compensation214.spec.ts)、[试算页面](../../tests/e2e/payroll223.spec.ts) | 原标签回试算或日志，复制到新标签回原核定。授权范围变化时禁止带出上一笔金额。更正后分别读回两笔和原件。 |
| 513-10 | [人员档案](../../tests/e2e/personnel.spec.ts)、[任职规则](../../tests/e2e/hire400.spec.ts)、[岗位结构](../../tests/e2e/staffing312-hierarchy.spec.ts)、[逐对象入口](../verification/data/513-406-object-date-selection/review-rounds.csv) | 按 5.2 四组逐条测正常、完整、空、重复、残缺；逐个直调受影响的 HTTP 端点。完整来源仅可读，损坏时无缺省维护请求或提交，允许缺省的合法菜单、整版原件、日志列表及七类人员明细各自保留。 |

实施第四、五批可用以下命令分别复跑工资、总额关键样本；其他批次按上表选择。HTTP 合同变更执行 `make generate` 后核对生成差异。合并候选运行 `make check`、`make integration`，浏览器按适用的专项及桌面比例复验。[验证入口和隔离环境](../guides/017-local-bu-development.md)

```bash
go test -tags=integration -count=1 -timeout=20m ./internal/bootstrap \
  -run '^(TestCompensationAssignmentBasePayThroughHTTP|TestStaffing315DepartmentAllocation)$'
make smoke SMOKE_ARGS='tests/e2e/compensation214.spec.ts tests/e2e/staffing315-allocation.spec.ts'
```
