# D 统一实施与交付核查

## 1 基线

2026-12-23，D 固定树与 GitHub 主线同为 `7ae1dea8017109a1cfc81c9e2542b152f6c165e1`，工作区原无改动。两份 C 的暂存保留。核对 [327 计划](../plans/327-unified-delivery.md)、[总单](https://github.com/jacksonlee411/CHNHCM-P/issues/218)和[第三批](https://github.com/jacksonlee411/CHNHCM-P/issues/197)。初查 8 个在办工单、2 个未合入 PR。固定分支、试验及交付引用、迁移登记和原址环境不变。

## 2 六阶段及首件方案评审

评审代理 review327 未参与编写、实施或整改。受评版本为计划文件的 Git 对象。首版可由修订版删去第 4.1 节最后两段及相邻空行还原。

| 轮次 | 版本 | 核查、首次发现及独立复核 | 重大 / 普通 | 连续无重大 |
| --- | --- | --- | --- | --- |
| 1 | `dda2528ea4fa8325df41f7e598a31eefb573eba0` | 核阶段、分工、第三批及性能回归。新增批量入口静态漏报时，原版未说清谁据何清单退回。修订后由独评逐项核完整差异、检查登记、实库判上限、D 核实际选片。独立复核已关，不另计轮 | 0 / 1 | 1 |
| 2 | `7f5b89135dcd5643627f88a75b6ba06fca870b59` | 对照 035、选人实际入口及 TestPayrollRosterPlan326，核漏报、沿用、84 人越界、末位异常、保存点和两千人失败分母 | 0 / 0 | 2 |
| 3 | 同第二轮 | 按 321、324、325 整版核第三批各范围、同税差异与原址、第四批应算和可见名单、并发撤权及扩档条件。方案通过，未结 0 | 0 / 0 | 3 |

## 3 GitHub 接续

D 核过各原单及两份 PR 的源版本。原协调单 [#103](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7976456635) 及下列五支派工以取消关闭。未合并的 PR 关闭送审，保留源引用。原单结论可按下表查回。D 在 #197 正文前补结案清单，原 63,283 字符逐字比对相同。没有恢复自动收单或计时。

| 原任务 | D 继续负责的结果 |
| --- | --- |
| [A #200](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7976458582)、[C #198](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7976460597) | #197 核普通授权、页面、历史、原号、双档及原址；保留未交规格和评审意见 |
| [E #199](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7976462497)、[F #169](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7976465334) | #197 核人事及义务、税款、累计和封存，保留各原件及版本差异 |
| [B #98](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7976471046)、[PR #145](https://github.com/jacksonlee411/CHNHCM-P/pull/145#issuecomment-7976467221) | #218 第二阶段分开核验第 159～161 行和状态全选。保留 `c9995d39` 及原 3、6、9 片超时。主线仍缺该差异，不能记已修 |
| [PR #209](https://github.com/jacksonlee411/CHNHCM-P/pull/209#issuecomment-7976469244) | 保留 `7781b281` 浏览器第 44 片失败与隔离诊断。现行脚本与原两件有差异，#218 跟踪验证，#197 核对实际受影响的工资入口 |

## 4 首个数据库检查样本

本次改动只涉及规则、登记和文档工具。业务查询、SQL、迁移和浏览器消费均未改。实际入口是工资累计选人，M10 取名单、M04 读取任职当前版本，X03 核权。用[原隔离库记录](326-access-platform.md#122-名册的重复访问)核定 `assignment_head` 的访问量。计每节点循环数乘每轮返回和滤除行数之和，每轮至少一次。上限仅适用该组合成样本，每人 64 次。

| 候选 | 访问量 / 上限 | 原始证据 |
| --- | --- | --- |
| 84 | 84 / 5,376 | [常规入口和计划断言](../../internal/bootstrap/payroll_roster326_integration_test.go#L156)，原 614,040 次必须被拒绝 |
| 1,000 | 1,000 / 64,000 | [独占验证调用同一检查](../../internal/bootstrap/payroll_capacity326_integration_test.go#L410)及[两种拒读的实测](326-access-platform.md#L1555) |

原千人基本组 SQL 和驱动调用、事务、内存、锁采样、各档分母及未发见[补充实测](https://github.com/jacksonlee411/CHNHCM-P/issues/212#issuecomment-7970213630)。未逐包测网络往返。登记检查仅核适用记录，不能推断所有入口性能达标。新增入口即使无扫描提示，也须从本次差异重核。

[权限交接 #212](https://github.com/jacksonlee411/CHNHCM-P/issues/212#issuecomment-7976619339) 已核对并关闭集中建设，执行跟踪归 #218，工资第三批归 #197。325、413 仍引用 326 第 10.4 节，留待 #197 核清承接条款再归档。回查已无旧开放 PR。

2026-12-23 在未改动业务实现的工作树用隔离 PostgreSQL 复跑 `go test -tags=integration -count=1 -timeout=20m -run '^TestPayrollRosterPlan326$' -v ./internal/bootstrap`，实际命中并通过，129.88 秒含制样及回收。84 人对应 84 次任职当前版本访问。89 份授予的两种计划各访问 95 次。容器清单无新增。本次未重跑千人计时。

## 5 第一阶段实施后独立评审与检查

review327 继续作为未参与编写、实施或整改的独立评审者，从第一轮重新核实相对 `7ae1dea80` 的完整候选。

| 轮次及提交 | 本轮核查和独立复核 | 重大 / 普通 | 连续无重大 |
| --- | --- | --- | --- |
| 1 · `a421659d7` | 核全部 15 件、权限与工资分工、原址、访问量和实库证据。入口“只推”可能阻碍迁移登记。修订版限定产品分支，005 保留获授权的工具领号，独立核对迁移说明后关闭。未操作登记分支 | 0 / 1 | 1 |
| 2 · `109b96839` | 复查 003、137、项目技能及登记。独立注入入口、来源、证据、用例、指标和观察量错误，均被拒绝，正确样本通过 | 0 / 0 | 2 |
| 3 · `109b96839` | 重查全部 15 件及方案版本，回查 GitHub 关闭原因、未合并状态、两件在办和原址保管，核第三与第四批顺序、扩档和暂缓归档。整版未结 0 | 0 / 0 | 3 |

首次预检 `a421659d7` 的生成物核对通过。执行 `make check`，317 项脚本、820 份 Markdown、边界、运行脚本、Go 测试与静态检查、前端类型及差异检查通过。运行末段修订了两处文档，最终候选另行预检。业务实库回归见第 4 节，未据此认定业务整版通过。受评后只补评审证据、登记及生成目录。最终 PR 和主线记录归 [#218](https://github.com/jacksonlee411/CHNHCM-P/issues/218)。

## 6 第一阶段合入

[PR #219](https://github.com/jacksonlee411/CHNHCM-P/pull/219) 从 `7ae1dea80` 合入 `7a453e530`。末版 `d2119dcd8`、预合并提交及合入版树均为 `1c3e11ab1c9748f873415ac9ddf5fc7d757b8276`。[本地预检及两次正式检查](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7976916468)均通过。PR 与主线的 quality、integration、browser 汇总成功，按文档和工具变更选中 0 个 DB/API 分片和 0 个浏览器分片。第一阶段完成。其后 D 源分支已快进到同一主线，其余固定分支未动。

## 7 第二阶段首轮排查

### 7.1 口径与复跑

以 `7a453e530` 核对[领域登记](../architecture/contexts.json)、[模块矩阵](../specs/x03/032-cross-module-responsibility-scope-matrix.md)和实际入口。按[工具及逐项记录](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7977196810)复跑。只读工具分析 git 跟踪的 internal 和 db/queries。排除 `*_test.go`、`testdata` 和有标准生成标记的 Go 文件。不按编译标签筛选，保留集成测试专用实现。共 818 份 Go、11 份 sqlc 原文件的 68 个具名语句、11 个内部 SQL 片段及 11 处嵌入。共享目录只计一次。

| 静态线索 | 数量及解释 |
| --- | --- |
| 数据库方法名 | Go 语法树 1,653 处，其中循环内 193 处。没有推断接收者类型，含同名调用、脚本和重试 |
| 循环内的指定用权及人员调用 | 20 处。未分析跨函数和动态调用链 |
| 至少四个 JOIN | 单个 Go 字符串 66 处、具名 SQL 3 处、嵌入片段 6 处。含注释和原型。分段计数不反映拼接后执行计划 |
| 保存点 | 6 处文字，含回退、释放、迁移和观测器 |

这些数字不能相加作为故障数。实库核验先查影响第三批的入口，按 [137](../governance/137-actions-and-validation.md#query-evidence) 分规模核实际计划、循环、过滤、缓冲区、访问行数、事务、锁、内存、SQL、驱动调用和实际往返。未实测的项目不作通过判断。

| 模块 | 入口与初查 | D 下一项核验 |
| --- | --- | --- |
| M01 人员与名录 | StatutoryPerson 先锁人员，再按留存到期时刻读取 | 连同 M12 对照人数、等待后到期及改号，保留现权 |
| M02 组织与基础资料 | 部门路径全选。嵌入式 SQL 选取片段 12 个 JOIN、上级游标 21 个 | #145 已复现，见下。#98 第 159～161 行另测计划、锁和整表路径 |
| M03 职务、岗位与编制 | ChangeStaffingQuota 变动前复核用权，与 M04 共用 staffing | 核批量编制变动和单次重试，按实际事务计，不把重试当逐岗查询 |
| M04 任职与人事事务 | StatutoryPeriods 可按单人进入任职集合，亦有预载路径 | 比较 M11、M12 调用方有无预载、长历史和兼岗，核调入月边界 |
| M05 招聘录用 | AcceptedQuoteForHire 读岗位预留，store.append 写入 | 核多版录用及重试，逐次取预留、写入和锁分开计 |
| M06 排班 | worktime 共用目录未见独立排班实现 | 不套用出勤的结果，首次排班时补人员班次矩阵 |
| M07 出勤 | worktime 确认月结、撤回和回执 | 核多岗、月份与旧回执对访问量的影响 |
| M08 缺勤 | 随已确认无薪缺勤给工资采用 | 查跨月更正及旧采用，分离出勤发布和工资读取 |
| M09 薪酬 | ListPlans 和 ListRates 页内逐笔取指定修订 | 按实际页大小、历史深度分档，核隐藏项目与分页顺序 |
| M10 工资核算 | 工资累计选人按人进入 ReadCandidate。任职当前版 84 人已验 84 次，原千人 1,000 次 | 拆开每人用权、保存点、分摊、分页及驱动调用。此结论不覆盖整组核算 |
| M11 个人所得税 | Choices 逐扣缴范围及人员核 employmentAt，汇齐后过滤与分页 | 比较指定人员与整范围，核跨期任职、稀疏可见和无权末人 |
| M12 社保与公积金 | personChoices 按整账户取候选，再查任职、身份及权限 | 先核一人和多人真实调用量，再查人员锁、重算与授权失效 |
| M13 福利 | 上下文标计划，实际有登记、费用、撤回、回执及 4 份 SQL | 追 sqlc 生成调用、ReceiptForTarget 关联与跨岗费用，不能因直接调用为零排除 |
| M14 资金执行 | [付款](../../internal/contexts/payment/infra/postgres/payments.go#L128)及[实付证据](../../internal/contexts/payment/infra/postgres/evidence.go#L78)另核。[本地回执](../../internal/contexts/payment/infra/postgres/integration_channel.go#L1)仅在隔离集成测试按行锁引用、重送比原行 | 核实办理和重送的访问量与争用，区分入口。外部渠道未验 |
| M15 成本 | journal.History、Apply 和原件读取 | 比较工资差额更正前后版本、行数与重试防重 |
| M16 资格与能力档案 | 未见独立业务查询 | 首次接入查人员资格历史 |
| M17 绩效 | 未见独立业务查询 | 首次接入查评价范围、分页和汇总 |
| M18 学习与发展 | 未见独立业务查询 | 首次接入查课程与人员关系 |
| M19 盘点与继任 | 未见独立业务查询 | 首次接入查候选人及可见范围 |
| M20 员工服务 | 未见独立业务查询 | 首次接入查跨域待办列表 |
| X01 共享值与协议 | foundation 不拥有独立业务 SQL | 独立数据库访问不适用，公共函数的开销归调用方 |
| X02 业务配置 | RecommendationAt、RecommendationHistory | 查薪酬逐笔采用与历史长度关系 |
| X03 账号与授权 | candidate.go 建立、释放或回退保存点，另有会话复核 | 对照逐人和批量，核拒绝、撤权、等待、回退后的锁及依赖 |
| X04 技术调度 | 未见独立调度器。共用 dbtx、rulesource 计设施 | 沿调用方核事务、锁和原命令回执 |
| X05 渠道适配 | 未见独立适配器。M14 本地通道单列 | 按实际渠道接入查重投及原号，设施只计一次 |
| X06 分析与报表 | report.run 有界重试，snapshots.publish 逐项写入 | 分开统计每次重试和每条快照，核分页与导出 |

### 7.2 先复验的访问路径

- [参缴选人](../../internal/contexts/contribution/infra/postgres/directory.go#L378)整账户取得候选后逐人核[任职](../../internal/contexts/staffing/infra/postgres/statutory.go#L20)和[人员](../../internal/contexts/personnel/infra/postgres/statutory.go#L18)。[扣缴选人](../../internal/contexts/tax/infra/postgres/choices.go#L146)也会逐人核[任职](../../internal/contexts/tax/infra/postgres/operator.go#L214)。按指定一人、整范围、跨月多岗和仅末人可见对照，先辨别已有预载。人员改号与资料留存到期须在等待后重核。
- [工资选人](../../internal/contexts/payroll/infra/postgres/regular_choices.go#L497)逐人调用[试读](../../internal/contexts/access/infra/postgres/candidate.go#L41)。名册索引已有上限，会话、授权及保存点的开销仍需核查。核拒读后是否正确释放依赖，末人资料错误不得因满页漏报。
- [薪酬计划](../../internal/contexts/compensation/infra/postgres/plan_read.go#L191)和[职级标准](../../internal/contexts/compensation/infra/postgres/rate_read.go#L274)按页内修订逐笔取值。分开测页大小与总候选数，维持原顺序和可见字段。[福利回执](../../db/queries/benefits/recovery.sql#L11)须沿生成调用回查。

### 7.3 两份已停送审的遗留

**部门状态。** 用 `c9995d3919` 的部门路径集成测试经 Go overlay 单独补入 TestDepartmentPath133ExplicitStatusCompleteSelection。当前[路径全选](../../internal/contexts/organization/application/department/query.go#L261)未按日准备可读状态。六个子项中四个失败。三种明确状态均选出 0 个部门，预期为 2、1、1。显式选择应成功却返回 400 M02_INVALID_SELECTION。全部状态及无状态读权通过。在本版产品文件上仅叠加原四行取状态逻辑，六项通过。两次含制样和回收分别用时 42.42、51.29 秒。对照未改主线，正式修复、选片验证与 #98 容量问题分列。

**业务单元。** 原 [#209 首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/50132966462/job/154594937953) 第 44 片 29 过 2 败，保留原结论。两题在[丢失响应重试](../../tests/e2e/lifecycle-pair.spec.ts#L35)及[保存校验与撤权](../../tests/e2e/lifecycle-pair.spec.ts#L42)的准备步骤失败。当前按题名和实际清单复查，两题已在第 48 片第 32、33 项。旧版与当前用例及其 bu-support.ts 文件对象相同。[同版产品正式记录](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/51192163566/job/158122723011)分别用时 12.5、20.6 秒，整片 39/39。旧脚本未引入。此两题不能证明工资菜单已验。

### 7.4 首轮排查的独立评审

review327 未参与编制、实施或整改。方案和实施各重新计轮，以下范围仅为静态清单、复跑工具及部门对照。两项工具测试通过，独立复跑的清单逐字节相同，SHA-256 为 `18bc8579386716cb7c19831b0eac51a19654aa5bcc2e7f8c7f49a28a25531276`。

| 轮次 | 方案核查 | 实施后核查 |
| --- | --- | --- |
| 一 | 普通 1，补内部嵌入 SQL、重复引用、未关联提示及反例，复核关闭 | 普通 1，原报告 `6e1651c5` 将首次执行计入重试。[报表](../../internal/contexts/analytics/infra/postgres/report.go#L85)总计最多四次，首次后最多三次重试，修订后复核关闭 |
| 二 | 核共享目录、M13、权限试读、保存点，未新增 | 核录用、预载、税费、回执及授权实际入口，未新增 |
| 三 | 核部门列表与全选、状态、显式选择、撤读及旧候选，未结 0 | 重核工具 `ea684c1cb9e5`、报告 `d574910ec95f`、清单及两次隔离日志，未结 0 |

两阶段各连续三轮无重大，整改复核不另计。第二阶段整体仍在进行。

## 8 工资第三批核证

### 8.1 七个范围

[第三批 #197](https://github.com/jacksonlee411/CHNHCM-P/issues/197)达到 2,500 条评论上限，D 在原正文顶部保留结案清单和证据入口。[原件对照](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7976941066)核过 521～523 受评稿的三份摘要与后续改动。16 项取舍见 [324 第 2 节](../specs/m10/324-regular-net-pay-joint-scenarios.md)。原方案独评、原题 25 项与七个范围的实施后确认分开。此处仍为待结案记录。

[同版正式日志](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7977345105)核对 #217 末版至 `7a453e530` 的全部差异，产品、测试和分片脚本未变。12 个作业中的 16 个指定实库用例逐项通过。下表省略 Go 用例名前缀 `Test`，列已有证据及还需核实的内容。同一主线的不同用例各有隔离实例，不跨库拼接成同一次发放。

| [325 第 4 节](../specs/m10/325-regular-net-pay-integration-contract.md)范围 | 已有用例或记录 | 结案前核实 |
| --- | --- | --- |
| 主体目录 | RegularSourceCommandsHTTP 等原件办理 | 主体用途、首授、无账户、历史及撤权 |
| 授撤及现权 | RegularPayrollFirstGrantLocks、RegularPayrollStatutory、RegularPayrollGroupMatrix | 原 [#198](https://github.com/jacksonlee411/CHNHCM-P/issues/198) 未通过意见、逐项撤读及原号 |
| 义务与调基 | RegularPayrollSingle7400、RegularPayrollUnchanged10000、RegularPayrollUnpaidPension | 两账户分列，重核并发与同号重送分开 |
| 个税 | RegularPayrollTransfer326、RegularPayrollAgency326、RegularRepeatAssessment | 实际调入 347.70 元与受控同税 403.50 元分别判断，保留未通过项，另核期初、倒序及扣除不重享 |
| 工资及累计 | PayrollDirectedOriginals326、RegularPayrollFreeze、RegularPayrollProofSwap | 双岗四历、旧候选、旧单发及原采用 |
| 联合结果 | RegularPayrollJoint、PaymentLocalCreditEvidence、PayrollCostComparison321 | 核异号争用、实付、所得和成本在同一业务链的对应关系 |
| 页面 | [实口单岗](../../tests/e2e/payroll045.spec.ts#L480)及[模拟双岗](../../tests/e2e/payroll-entry040.spec.ts#L2109) | 同版真实原号核双岗、两账户、实付差额、双档及返回 |

### 8.2 影响结案的差异

- **原单发的已付更正。** 按 [原裁定](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7757084569)及[复核](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7757338721)，已付欠证无合法更正路径、或者能新建无法办结的授予，均影响切换。[授予修订](../../internal/contexts/compensation/infra/postgres/bonus_revision.go#L72)对原付款在途和已付的处理不同。[原用例](../../internal/bootstrap/annual_bonus_revision_integration_test.go#L130)更正 18,000 元为 16,000 元后，调用含历史资料写入的 `seal`，另在[换岗](../../internal/bootstrap/annual_bonus_revision_integration_test.go#L165)后导入依据。须先保留已付原件，按真实获权流程核实新税费依据和更正资格，再核原行追收 2,000 元、同额换岗零差、撤回 −16,000 元、单一消费及历史。仅阻止新提交仍需交代已有记录的处理。此项不得随扩大范围的提案一起递延。
- **并发和跨期。** 受评稿 522 另列同人不同候选、两请求争同一承诺，523 另列同一候选不同号、两岗同一义务、两请求同一证据。异号重送、撤权两序和重核不能互相代替。[同一承诺的原号重取](../../internal/contexts/tax/infra/postgres/recognition.go#L246)允许不同请求各有回执，须核唯一所得确认、账序和支付行占用。另查倒序追加、换主体同项换凭据、十二月工资移至次年一月无政策时的拒绝及零新增。
- **后续影响。** 按 [325](../specs/m10/325-regular-net-pay-integration-contract.md#31-封存与所得确认的联合判据)核八月已确认后撤回七月仍阻止追加、追收与撤回合计不超到账，以及成本未办、未回执、已回执的三种前件。保留[调薪三期原分案](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7762250688)的真实办理和历史恢复两种结果。[原 141、142 限定核收](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7765574978)的隔离版本不在本版迁移序列内。
- **换扣缴主体。** 按[现行规则](../specs/m10/324-regular-net-pay-joint-scenarios.md#42-选账与确认)核实际调入和等额扣除两组条件。实际调入当月收入 22,000 元、个人缴费 3,410 元，首发预扣 347.70 元，追加税 60 元、净增 1,940 元。不能代替旧题个人缴费 1,550 元、同税 403.50 元的受控对照。后者仍未通过。

### 8.3 原址

两个 4380 实例只核对状态。工资库 `m10-c-321-b2`（`46e28326`、00133）和旧 `default`（`a3c7c20e`、00132）均停机留卷。保留[第二批旧号](321-batch2-4380-handoff.md)。未升级、切换或用独立库代替原址。待各范围核清并完成独立整版确认，按[原址说明](../guides/017-local-bu-development.md#payroll-4380)核备份及恢复条件。第四批不在此处验收。

## 9 原单发付款及责任原件

2026-12-23 D 核远端 main、wt-dev-d、当前 HEAD 同为 `52f8cd58384a35cfa56040411cf73d3d0f2aa3de`。原工作区干净，两份 C 暂存未动。PR #219、#220 已合入，主线运行 51236719431 成功。下载目录 CHNHCM-P-327-20261223 的 SHA256SUMS 校验通过。沿 [#218 原失败](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7977708573)、[来源清单](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7977971373)和[付款首复验](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-7978539639)追踪。#197 仍开，未改固定环境。

| 原件 | 已核范围 | D 取舍 |
| --- | --- | --- |
| [F 原单发定界](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7784096115)、[新旧号对照](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7784499924) | b12b99df8 的 521～523，首发、拟改、已落、追收。旧 4420 八月已封未付与合成九月分开 | 保留 18,000 元已付、改至 16,000 元后两次 409 的首次失败。原测试以历史补写后才追收，不列足证。核当月其他授予及真实零行 |
| [联合职责原案](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7786966632)与 [F 反向核对](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7791415353) | 8bc17ff7 所涉实际经办、原件和双档唯一性，联合方案 R1、R2 有重大且已销，R3、R4 无重大；隔离件有受控守卫、预置头和签发替身 | 采纳直接前件、三种路径同时验、失答重送及双域回滚判据。旧隔离实施未证明正式责任原件，也未交付当前主线 |
| [E 的 M12 后继原案](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7790136795) | cb9f6392 方案 R1 两重大已销，R2 和 R3 无重大；f47c41dc 等隔离件的任命及真实连续用权未齐 | 个人和单位各自查证，明零与缺失分开，不接模拟签发和旧存储写口 |
| [C 的 X03 原单](https://github.com/jacksonlee411/CHNHCM-P/issues/198) | f8307f9a8、ba2fb4e63 以及 9109edd91、5a70db826 的四项申请和当时用权 | 保留用途、旧新岗、历史和字段约束。本次外部机构出具，企业旧动作不得签发。旧 00141 不接 00159，不恢复派工 |

本地缺失的隔离 Git 对象只核原单所附差异与评审，不将评论当作完整提交或已部署证据。三路配对方案均须按现行合同重审。

### 9.1 独立方案评审

| 范围和评审者 | 受评稿及逐轮发现 | 同轮复核及后续轮 |
| --- | --- | --- |
| M10-BR-055，payments_review | 324/325 首稿 d29d50f1、da1325d5。R1 同刻指令错配原行重大 1，原行完整性和访问预算普通 1。R2 等锁失权仍暴露在途重大 1 | R1 0e8b470f、46aac60a 和 R2 b2e44105、11eb3abf 分别复核销项。R3 查部分到账、未观察、撤回、单结果所得和余额，R4 累计复核同刻两岗、重送和性能，均无新增。连续 0、0、1、2 |
| M10-BR-056 及 032、520，source_review | 324/325 首稿 ce7f7911、33f195e7。R1 取件可达、取消和失效后继、历史证据、旧权限界线及逆序取锁共重大 5，性能上限普通 1 | 7cd13a13、650e1a02、368946e7 复核后又明确无头取件和各域原回执。末版 51a9cf8b、afcd5bbf、650e1a02、9893ea0d 全销。R2 核首发、双岗、三千元追加、取消及续办。R3 累计核 055、锁序、两域前件、失答及访问量。连续 0、1、2。非零对照应按实际净款 17,800 减 15,840 得 1,960，单位另增 20 不抵个人 |
| 区划初始化，db_review | 327 计划 966ad996，R1 重大 0、普通 1，授权偏斜及零命中漏报 | 9e0c8b62 同轮复核销项。R2 核两会话续号、坏件及时效和字段。R3 核升级器四包、重送及偏斜。连续 1、2、3 |

仅上述子项方案通过。实施及联合交付重新计轮。

### 9.2 付款首败及整改

TestPaymentHistory327 沿 M14 Apply 的真实存储办理，工资源为隔离合成输入。旧版两处应在途却得 SEALED。按 1、12 笔同人期指令并含 35 次查回，工作台驱动调用分别 4、26，首版修改后均为 3。工作台时间由 12.19、51.48 毫秒变为 7.27、6.36 毫秒，进程分配 32,192、70,184 变为 37,200、63,744 字节。非独占短时样本，不据此判容量。首版两项 54.48、61.99 秒通过。

实施独评 R1 找出后继在途影响换号取旧件及撤回后旧税账断言冲突。改为先取已办再判新付，保留渠道撤回优先。TestRegularIncomeLedger、Transfer、Legacy 首次修复后均通过。原等锁反例首设 4 秒晚于 M09 的 3 秒锁超时，实得 55P03 和 503，未证明会话过期。改用 2 秒授权和会话期限，保留原产品时限。另一次坏件注入替换序号后遗漏列别名，事务提交报回滚，保留首败，修复注入后重跑。

付款回查复验使用应用角色、同一事务且含无关人员和期间。TestPaymentHistory327 注入破损和撤回查询错误时检查不返回临时值，修正列名后 81.20 秒通过。无探针工作台 1、12 笔各 9.34、14.60 毫秒，进程分配 41,784、69,096 字节，与首版制样差异含增加的后继在途原号。两档原指令、行、观察、归还的 EXPLAIN ANALYZE 含过滤及循环访问分别 2/1/36/1、24/12/47/1。同库表行 10/10/45/2、21/21/56/2。上限为各自表行数两倍。包括撤回查询的指令访问。只读状态与工作台的空集各 2 次，有记录各 3 次，单语句、顺序驱动、无批量调用，分别有 2 或 3 个必须等候的请求响应。未逐包统计网络，未计应用授权、历史采用、提交或连接首次预编译。写入状态另加一次人期锁。第二轮 6 项合计 516.302 秒通过，含跨年、旧件及调动。M09 经真实 HTTP 等付款锁，核 pg_blocking_pids，2 秒窗口下持续有效、会话过期、授权到期分别为 409、401、403，约 135、2,009、1,872 毫秒。授予、分配、事件及回执无新增。原年度奖金用例含历史准备，只采信此处等候与拒绝。

payments_review 独立实施 R1 最终按 2d7af6ab、61797a34、34db4262、e853ff12 及测试 f78db212、0d617da5、d0341f6a、796c42da 复核首轮问题全部关闭，连续 0。R2 重核原请求、两行部分到款、晚查、当前权限及回滚，连续 1。R3 从基线累计核已付 100 再付 20、退 4 后应得降到 95 时先追新 16 再追旧 5，另核等额换岗、撤回和故障，连续 2。TestAnnualBonusToPayable 全例 262.69 秒通过，范围限制同上。055 付款子项独评通过。后续规模另核无关渠道撤回偏斜及 HTTP 历版采用，不以此替代 056 和第三批整版。

## 10 行政区划初始化

### 10.1 原因及同规模实测

D 按同一 PostgreSQL 18.6 应用角色、企业、四个固定包、281 份授权和 843 份策略复核。旧版以 52f8cd583 的三个区划业务文件覆盖编译，复现 [原排查](../plans/327-unified-delivery.md#71-第二阶段首项整改方案) 的 4,980,444 行。首个对照仅 277 份授权，保留在原观察内，不合并到下表。按实际新增条数在第 3,000 条提交后和四包均发布及登出后采样。末段含 630 条 CREATE、两个包首查、三次发布、一次登出。授权分配、授权修订、策略版本均无写入，三表本段索引取行增量均为 0。

| 3,000 至 3,630 条区间 | 原版 | 合并重复查号后 |
| --- | ---: | ---: |
| 读整套授权 ReadGrants | 1,266 | 636 |
| grant_assignment 顺序扫描次数及行 | 2,532 / 711,492 | 1,272 / 357,432 |
| grant_revision 顺序扫描次数及行 | 3,798 / 1,067,238 | 1,908 / 536,148 |
| policy_version 顺序扫描次数及行 | 3,798 / 3,201,714 | 1,908 / 1,608,444 |
| 三表累计顺序读行 | 4,980,444 | 2,502,024 |
| 会话表顺扫次数及行 | 5,066 / 10,132 | 2,546 / 5,092 |
| 驱动调用 / SQL 语句 | 37,259 / 41,054 | 28,415 / 30,320 |
| 事务 / 保存点 / 咨询锁调用 | 1,266 / 630 / 2,526 | 636 / 630 / 1,896 |
| Go 进程分配字节 | 782,908,864 | 422,499,008 |
| 含观察器墙钟秒 | 116.168 | 111.661 |

从 InitializeGeoAreaCatalog 到 geoarea.InitializeCatalog，原每条先独立开事务查提交号，再开写事务，二者都走组织 withUnit、X03 Guard、ReadGrants。新路径只在写事务取原号锁及 Lookup。每条核 read、history.read 和完整十个结构及维护字段，原号明示 not_applied 才确认并换确定续号。每份受理仍单独提交，最后原子发布。未放宽授权或修改授权 SQL。国家目录仍有逐项既有映射核对，未列本项收益。

调用数为 pgx QueryTracer，未走批处理。多条 SET LOCAL 按四句，扣除区间起点统计刷盘的一次驱动和 SQL。未按驱动调用推定物理网络包。锁调用含共享与排他，未按锁次数推算等待。墙钟和进程分配受并行任务影响。空库至 21 条授权读取 44 → 23 次，至 3,000 条 6,003 → 3,003 次，至 3,630 条 7,269 → 3,639 次。完成后同包重送均只读授权 5 次，四包各一次并含登出。

按原 checks/geo-inner.json、geo-plan2.json 和本轮实参 EXPLAIN ANALYZE BUFFERS，外层排序、两次哈希连接、函数扫描取 227 行，再顺扫授权修订 281 和策略 843（保留 281）。内层授权分配两扫各 281，修订两扫各 281，策略两扫各 843，含过滤行。合计每次 3,934 行，新旧版各自末段的调用数乘以 3,934 均与表统计吻合，冷启动早期有索引取行。新外层共享缓冲命中 776、读 0，函数内缓冲已包含。访问放大来自同一授权重复装载。暂不新增索引，授权表本身规模扩大后的计划另核。

### 10.2 回归

TestGeoArea203HongKongFocused 隔离容器注入中断、重启数据库及双会话续办 199.18 秒通过。TestGeoAreaAuthorization327 首轮 326.03 秒通过，但首组无旧号且偏斜组增加了路径会使用的国家读权，提交失效只核到进入业务回调。独评 R1 普通 2 项。修订后两组均从 1/21 条和下一号已确认关闭开始，224、234 份当前授权各用 23 次，含 20 次新增、1 次确认旧号、首查、整包发布，重送各 1 次。另 10 份为无关国家更正。补读权、历史权、两份不完整创建权不得拼接、坏收据不续号，实际 Persist 成功后等到会话过期，401、行及来源维持一份、零发布。236.08 秒通过。禁止按样本秒数推断无探针吞吐。

区划子项实施独评 R1 两项已复核关闭，R2、R3 累计复核无新增，连续三轮无重大。回归在 internal/bootstrap/geoarea327_integration_test.go。另记既有 X03 风险，Logout 先锁主体再取排期，角色维护按逆序，须另测并发和登出失败，尚未判定实际死锁。全阶段仍需核其余入口、无探针时延及等待。
