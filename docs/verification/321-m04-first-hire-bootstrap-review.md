# CHNHCM-321 第二批首次登记与直接首聘方案独评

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
