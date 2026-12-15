# CHNHCM-321 第二批首次登记与直接首聘验证及独评

## 1 受评范围

2026-12-15，P53 固定树 E 按 [#185](https://github.com/jacksonlee411/CHNHCM-P/issues/185) 从 `0e54270ca36b9380aaccea697544ab0dabab3141` 核[401 第 7 节](../specs/m04/401-direct-hire-requirements.md#first-hire-bootstrap)和[403 第 12 节](../specs/m04/403-hire-technical-contract.md#first-hire-bootstrap)。独立项目评审代理 `review185` 未参与编写、实施或整改。按 [003 第二批整版规则](../adr/003-implementation-stages.md#independent-review-rounds) 每轮重新核两份规格，定向复核不另计轮。

首版为 `85d11a4eb02535580faea677427513c57d759b1a`（先核工作稿，401、403 的 SHA-256 前八位分别为 dbb49b4a、9d7b5a82），修订版为 `b3ec6af0099b91ef17604053fdf04b8133577d96`。前次受评范围见 [#105 录用交接](223-accepted-offer-quote.md)及 [#146 任期来源](321-m04-assignment-source-plan-review.md)。

## 2 逐轮判断和整改

| 轮次与版本 | 独立核查及首次发现 | 处理与复核 | 连续无重大 |
| --- | --- | --- | --- |
| 1，首版 | 重大 1。只有 2027-04-01 起的首聘与客户规则，按当天部门选不到在任者。普通 1。组织及职务核对字段、原办理与回执读权未列清。 | 修订版将规则及 A 的全期前置提前至最早到岗日，分开当日、未来两人。补齐两项 rule 核对、目录当前及历史字段，单撤 history 和再撤任期读权分别核验。原评审者对两项逐一复核关闭。 | 0 |
| 2，修订版 | 重大 0，普通 0。重走空库至任期，含 [C 追加的个人职级](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7718163535)。核[逐段采用](../../internal/contexts/staffing/infra/postgres/hire.go)、[职务允许范围](../../internal/contexts/staffing/infra/postgres/promotion_grades.go)及[同级定薪](../../internal/contexts/compensation/infra/postgres/award_basis.go)。 | 有个人职级且匹配时可交 C 核定 8,000 元，无级不得推定。无整改项。 | 1 |
| 3，修订版 | 重大 0，普通 0。重新对照 501/503、401/403，核[拆分授予](../../internal/contexts/access/public/personnel.go)、[错人及身份](../../internal/contexts/staffing/application/hireprep/prepare.go)、[原件和回执](../../internal/contexts/staffing/infra/postgres/hire_history.go)、[当天与指定日任期](../../internal/contexts/staffing/infra/postgres/pay_assignment.go)。 | 受限人不得借他人授权办理，写权不等于原件读取权。无整改项。 | 2 |

## 3 结论及边界

方案通过。E 合入 [#186](https://github.com/jacksonlee411/CHNHCM-P/pull/186) 后核两份规格内容未变，与 [322 首办场景](../specs/m10/322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance)及 [323 交接](../specs/m10/323-payroll-input-batch2-integration-contract.md#first-payroll-integration)一致。9.1 只复用既有任职实物，人员新增与关系入口核对 Oracle 9.2 Image 56 文档。未以旧夹具证明正式授权。F 的政策与授权、A 的组织职务版本就绪后，另验独立持久库的正常办理、拒绝零新增、重启、两档浏览器与 C 的定薪和工资采用。实施后评审从第 1 轮起。

## 4 专用首聘动作的方案重审

[原方案已合入](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7718394196)后，[D 核定专用动作](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7718469380)。2026-12-15 由未参与编写、实施或整改的独立项目评审代理 `review185`，从 `b94f3770` 对 401、403 整版重新计数。公共合同以 F [11686d7f](https://github.com/jacksonlee411/CHNHCM-P/commit/11686d7fd1bb440ae927b91d80e4172451bbedc6) 的 032、520 及专用常量为准。

| 轮次、版本 | 独立核查与首次发现 | 整改和复核 | 连续无重大 |
| --- | --- | --- | --- |
| 1，4011bfa4 | 重大 1。已有任期读权和新原件权但无名录权时，可按原方案直达原件，违反 520 §7 的同任期双权。普通 1。403 撤权说明多空格。 | b58319bf 的 401 §7.3、403 §12.1 补同一任期两项权限及单缺、串任期对照，保留原通用权和同号回执，修正文句。评审者逐项复核关闭。 | 0 |
| 2，b58319bf | 重大 0，普通 0。重审两份规格及 X03，核[决定](../../internal/contexts/staffing/infra/postgres/appointment.go)、[录用](../../internal/contexts/staffing/infra/postgres/offer_hire.go)、再聘、岗位、跨段、目标及等锁失权。 | 无整改项。 | 1 |
| 3，b58319bf | 重大 0，普通 0。重审两份规格及 [00104](../../db/migrations/00104_staffing_employment_evidence.sql)、原号、异号复用、旧修订、分段、原部门、台账和[任期权限](../../internal/contexts/staffing/infra/postgres/query_terms.go)。 | 无整改项。 | 2 |

修订方案通过。未将公开声明视为 X03 授权实现。两端同版联测、持久库、浏览器及实施后独评另计。

## 5 单独配置客户首聘规则的方案重审

2026-12-15，按 [D 的脚本次序](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7718847407)，对照 [F 共享命令 c337c599](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7718964116)，由未参与编写、实施或整改的独立评审代理 `review185` 重新核 401、403 整版。

| 轮次、版本 | 独立核查与首次发现 | 整改和复核 | 连续无重大 |
| --- | --- | --- | --- |
| 1，04cdc5e6 | 重大 1，普通 0。仅迁移后中断仍可满足本机归属检查。普通 initialize 会补建企业、账号和管理资格。 | [报告原单](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719004861)后，d28554f5 补原库同事务核验、缺项回滚、仅写规则及禁止回退，abcfd7a8 同步初始化示例。评审者定向复核关闭。 | 0 |
| 2，abcfd7a8 | 重大 0，普通 0。重审环境选择和归属、锁、错库、原声明、账号轮换、临时环境、旧版、夹具、附带授予和诊断隔离。 | 无整改项。 | 1 |
| 3，abcfd7a8 | 重大 0，普通 0。对照 00035、[规则存储](../../internal/contexts/staffing/infra/postgres/hire_rule.go)和 TestHire400CustomerRule，重审期间边界、原件归属、冲突回滚、重送、撤权重启及两例首聘与个人职级交接。 | 无整改项。 | 2 |

方案通过。[F 负责专用升级器保护](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719024426)。旧版严格解码拒绝新字段，禁止去掉标记重试。实施与同版实库验证另计。

## 6 完整初始化与中断重试方案

2026-12-15，[D 核定原实例及中断验证](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719104819)后，E 按 [F 升级器 5007e3c2](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719290197) 和 [E 命令 2b9b47f8](https://github.com/jacksonlee411/CHNHCM-P/commit/2b9b47f8933b34502191e0a466312d5f98d7ac5f) 核实前置。独立评审代理 `review185` 未参与编写、实施或整改，对 `a8e110c8` 的 401、403 整版重新计轮。第 5 节首败及整改保留。

| 轮次 | 核查与证据 | 重大 | 普通 | 连续无重大 |
| --- | --- | --- | --- | --- |
| 1 | 对照同版命令、升级器入口及 Initialize，核实例和原声明、00001 至 00133 完整账本、只写规则与输入隔离。 | 0 | 0 | 1 |
| 2 | 对照 RequireInitializedOperator、企业及账号摘要与凭据轮换处理，核管理交接、缺项、错配、夹具及 c337c599 旧版拒绝与禁止降级。 | 0 | 0 | 2 |
| 3 | 对照 00035、规则存储和 TestFirstBusinessEmptyInstance、TestHire400CustomerRule 的源码，核重入、冲突、原件保留、两类中断和首聘交接。 | 0 | 0 | 3 |

方案通过。实测须在重试前分别核实提交前中断无新增、提交后回执中断已保留一份，再核重试后的原件。此处未计入实库、页面或实施后整版结论。

## 7 正常初始化、两份首聘和撤权

2026-12-15，[原单实测与两份合成原件](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719941713)及 [C、A 接验步骤](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7719950609)。E 在 P53 自有联测树将 [2a54ff4d](https://github.com/jacksonlee411/CHNHCM-P/commit/2a54ff4d5856a51d8914f4e6566cf14615ed0e79)（含 M04 c6d62fec、命令 2b9b47f8）与 F 8aab34d1、A 1ada1d07 和 ee713854 合为本机 28f38950c97b0f81c86cf2b92df152a0118476d9，树 1a37ec904072d5b54c1e59452da709a54affb246。工作区干净，定向 Go 九包 91 个顶层用例、边界及差异检查通过。合用候选独立于最终主线候选。

[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719679617)至[实还](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719916241)为北京时间 09:14:27 至 09:26:08。first185-e 使用 4685、8685、54685，固定构建启动至 09:15:15，授权准备从 09:15:10 开始，末次核对结束于 09:26:03，清场 5 秒。原有 6 个运行容器与 18 个监听地址前后逐项相同。仅本次容器停机留卷，E 保管至下一次同版复验前复查。[F 已接续](https://github.com/jacksonlee411/CHNHCM-P/issues/183#issuecomment-7719950555)。

### 7.1 正式前置与中断

安全管理另建普通账号并分别授权。管理、主数据走正式接口，部署命令只用于配置，数据库仅只读核证及等待锁。未用夹具。企业、主体账号、管理根、授予、地址类型、首聘规则依次核对。

| 操作与预期 | 实测 |
| --- | --- |
| 按 [403 §12.2](../specs/m04/403-hire-technical-contract.md#first-hire-command) 核错实例、夹具版本、额外夹具字段、空期间 | 四次拒绝，六项保持 1/5/1/30/4/0。旧版拒绝由 [F 实测](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7719567225)。 |
| 锁等待期间终止命令，先核零新增。重送原输入，丢弃输出模拟未收到回执，再核已落一份 | 终止退出 130，仍为 1/5/1/30/4/0。重送 T02-employee-1，2026-12-15 起无截止，命令成功，重试前即为 1/5/1/30/4/1。未模拟真实断网。 |
| 再送同版、改早一天，核原行不变 | 同版成功，异期拒绝，规则原行摘要不变。另行完成授权、负例及 API 重启后再验，六表 1/8/1/51/4/1，同版及异期各次比对全行摘要均相同。 |
| 无人员用途政策、无登记权、缺证件写权、限时授权过期 | 缺政策 409，零人。按独立合成值配置登记和首聘核对，普通与证据 240/360 天、材料 180/360 天、联系 120/240 天。其余三例均 403，人员数不变。 |
| 职级首建不授说明写权 | 省略可建，显式空串、空白和非空均 403，显式 null 为 400。 |

### 7.2 正常菜单、原件及业务反例

同版从「人员」登记姓名和主证件，经名录找到获权本人，按[分项授权](../specs/m04/403-hire-technical-contract.md#first-hire-bootstrap)办理入职。用人主体 CHA1、部门 CHD1、职务 CHJ1 和个人职级 CHG1 自 2026-12-01 起无截止，按职务、不占岗。原生浏览器键盘保存后，另授指定任期的名录及读取、原范围的历史读取，从职务信息打开入职原件。

| 视口与起日 | 任职、来源版本 | 原件与生效 |
| --- | --- | --- |
| 1440×900，100%，2026-12-15 | c9efb9f4-6a01-4d2a-a392-2721ac610f5a，da42f0ab-9089-461a-b784-151bba63ea9f | 当日已在任。原件于北京时间 09:22:32 办理。 |
| 1280×900 基准，原生 200%，内容 640×450，2027-04-01 | 28df7e06-c261-4596-a4cb-9de44b3cd1e1，5fbb30bb-6893-4c12-869f-4289ce710ebd | 今日部门候选无该未来任期，按本人范围指定可授。03-31 无日段，04-01 有。原件于北京时间 09:22:48 办理。 |

1. 两人已登记、尚未入职时，另用 CHJ2 与 CHG2 预览未来例。04-16 起该职务改为仅允许 CHG1。旧预览提交和重新预览均 409。另一人预览后撤直聘权，提交 403，重送原拒绝号 409。关系、任职、日段、动作、修订、出站事件均为零。未恢复被撤授权，当日例由另获该人直聘权的普通经办完成。
2. 两份成功登记与首聘起初仅回终态。授权后核对 0 号主岗、无截止、全期覆盖 2027-04，职级来源和修订、职务来源和修订与提交时一致。重启 API 后原号、原修订均可核回。互查对方原件均 403。当日例单撤历史权，原件 403，回执仍回原任职。再撤任期读权后，原号仅回提交号及成功终态，任职查询 403。
3. 登记和首聘均核同号同内容、改内容、封闭未执行号及两会话并发重送已成功号。原结果一致，异内容及封闭后提交 409。最终人员及上述六项各 2。未将已成功号的并发重送计作首次提交竞态验证。
4. 首次国家目录命令在启动完成前退出 1，未保留诊断，启动完成后同输入成功。职务变更额外传入未获权的原因字段返回 403，去掉该项重新办理成功。取证脚本改用一级标题定位人员菜单，未来任期直接打开已定位的生效日，撤权后重送按原拒绝号核 409。以上均未扩大业务授予。

本次覆盖 M04 交接，未在本库单独移除 M03 任职规则或客户首聘规则再试办。工资用途、定薪、归组与试算由 C 另验。最终主线候选的预检、远程门禁另核。

## 8 实施后整版独评

2026-12-15，未参与实施或整改的独立评审代理 `review185` 从第一轮重审第 7 节的 28f38950。每轮均核 E 整版，包括两份规格、M04、部署脚本及对接。评审者只读核源码及已有联测证据，未另行启动数据库或浏览器。

| 轮次 | 重点与证据 | E 重大 | E 普通 | 连续无重大 |
| --- | --- | --- | --- | --- |
| 1 | 核固定树 085160d7、脚本 2b9b47f8 与合用版的 10 个 M04 文件和两个脚本文件。逐项核 A、F 接线、双档实办、改级与撤权前后七项计数。 | 0 | 0 | 1 |
| 2 | 核候选、全期模式、权限、重复办理、历史和台账。四次错配预览发生在撤权后，另核两次交叉读取原件均被拒。四个 TestDirectHire 顶层测试通过，部分使用端口替身。发现 F 测试差异一项，见下文。 | 0 | 0 | 2 |
| 3 | 比对两人预览、提交期望、原件、任期与职级采用，核锁等待时中断、丢弃输出及重试，重启后重入前后六表摘要和实还资源。 | 0 | 0 | 3 |

E 范围三轮通过，无整改项。第 2 轮在 F 8aab34d1 的 TestFirstBusinessDirectHire 发现一项普通测试缺口，6a6da0b4 仍传 `rehire`，与[实际动作](../../internal/contexts/staffing/infra/postgres/direct_hire.go) `employment.rehire` 不一致。[已交 F 复核](https://github.com/jacksonlee411/CHNHCM-P/issues/183#issuecomment-7719987701)，不计作真实再聘拒绝证据。未发现产品越权。岗位、录用、再聘及调动全流程反例未在本次联合库逐项实跑。

### 8.1 再聘反例定向复核

2026-12-15，E 与原独立评审者 `review185` 核对 F 本机 6fe747a2 的 TestFirstBusinessDirectHire。精确目标与[仅指定人员的候选](../../internal/contexts/staffing/infra/postgres/hire_history.go)均改用 M04 实际动作 `employment.rehire`，保留 `transfer` 对照。E 固定树与联测版 28f38950 的两个调用文件一致。F 后续 0437f768 仅补验证记录。

[F 定向实库结果](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7720080910)及[独立复核](https://github.com/jacksonlee411/CHNHCM-P/issues/183#issuecomment-7720114227)与上述断言一致。F 报该用例耗时 51.05 秒。在直聘办理和历史均获权、仅余历史、两者全撤三种状态下，同人同单位同部门的再聘请求、仅按人查候选及调动均被拒绝。第 2 轮普通测试缺口关闭，定向复核不增轮。此项仅覆盖 X03 公共授权端口，E 未另跑再聘菜单。待 #189 合入后核对最终版本差异。

### 8.2 同步 #189 后的正式候选

2026-12-15，按 [D 的复验范围](https://github.com/jacksonlee411/CHNHCM-P/issues/185#issuecomment-7723447674)，固定树 dfcb7465 含 main 677679a3。E 的本地联测树移除 A 尚未合入的 1ada1d07、ee713854 后为 3e385052。两树工作区干净，Git 文件树同为 `1ad9d34ed3f9c325f49df4a8106bb016f6740479`。在后者原址重启 first185-e，验证 Web、API 归属后使用已有的职务及个人职级。第 7 节的最小写权首建职级及显式说明反例仅在合用版验证，未给经办补授说明字段。

| 合成人员及正常菜单 | 到岗日、0 号主岗任职 | 首聘来源版本 |
| --- | --- | --- |
| 丙，1440×900，100% | 2026-12-15，c4863898-27a7-4aa3-8b6e-fc0b01dbb39b | 947937a7-3de7-4351-b257-15d2e2564882 |
| 丁，1280×900 基准，原生 200% | 2027-04-01，89e84bf3-a8ed-4626-bcce-11d2d66d61b0 | ce7508a9-5af5-4dc6-8d90-a1b9e14f9c58 |

1. 未授登记、仅授姓名、登记权过期时，带证件登记均为 403，人员仍为 2。两档从人员菜单登记成功后，人员为 4。分别保留本人名录、精确直聘及其他人的核身权，缺所选人的核身权时预览均为 404。仅补该人核身权后同文预览 200，身份指向所选人。
2. 丙在菜单预览通过后撤直聘权，保存 403，原拒绝号重送 409。关系、任职、日段、动作、修订和出站事件仍各 2。另一个获权经办办结丙，原经办办结丁。两人经菜单查回入职原件，原件采用的身份、职务和职级与各自预览一致，交叉读取均为 403。登记和首聘同号重送核回原结果，改内容均为 409。
3. 丙单撤专用历史权，原件 403，任期和原号仍可查回原任职。再撤丙的任期授予，丁仅撤任期授予、保留专用历史权。两份任期授予各含名录及读取。两人原件与任期均为 403，原号查询和同文重送均只回提交号及成功终态。重启 API 后结果相同，第 7 节乙的原件仍与原记录一致。人员及上述六项最终各 4。
4. 原实例规则同版同期重入成功，异期拒绝。前后企业、账号、管理根、授权、地址类型及规则六表逐表摘要一致。停机留卷后容器、卷、网络、监听及环境登记与启动前相同。

取证首次把核身范围不符预期为 403，按 [M01 核身](../../internal/contexts/personnel/infra/postgres/hire.go)的防枚举约定改核 404 及 `PERSON_UNAVAILABLE`。原件首次误从动作取职级，按响应的 `sources.grade` 与预览逐项重核。两处均只调整仓外取证脚本。

独立评审者 `review185` 对照 28f38950 与 dfcb7465，复核 X03 独立登记、核身的授权筛选与锁内复验。M04 外层仍加载完整授权，不能推定整个事务只锁核身授权。三域生成模型与主线一致，两份规格、E 办理代码、页面、规则命令及升级器未变，沿用第 7 节规则中断重试和换级拒绝证据。评审者只读核对本节实测记录、提交期望、原件、授权变动及重启结果，整版确认重大 0、普通 0，原三轮连续无重大，定向复核不增轮。
