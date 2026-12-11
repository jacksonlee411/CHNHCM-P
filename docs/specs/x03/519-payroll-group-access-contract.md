# CHNHCM-519 薪资组读取、试算与撤权技术合同

登记信息见[文档登记表](../../governance/registry.json)。适用范围是 321 第 1 批 F。业务规则、原厂证据层级及独立期望以 [032 第 6 节](032-cross-module-responsibility-scope-matrix.md#x03-payroll-group-batch1)为准。既有授权发放及存储仍按 028、035、037，计薪准备、正式封存和发单按 221 工资采用合同办理。本批复用现有 Go 授权，不引入接口、动作码、策略类别、存储列、迁移或历史授权快照。在基线中找到行为偏差，才由事实及入口的所有域按本规格整改。候选尚未采纳前只用于方案评审。[321](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#branch-specs) · [#147](https://github.com/jacksonlee411/CHNHCM-P/issues/147)

<a id="x03-payroll-group-intents"></a>

## 1 公共 Go 读法

本节落实 X03-BR-009、X03-BR-010。

| 使用位置 | 事实提供方及输入 | 授权输出与消费者职责 |
| --- | --- | --- |
| 安全管理角色和具名授予 | X03 复用 028 的「按计薪归属」。`PayrollScope` 保存同一责任主体、工资定义和一组具名组的稳定 ID，连同授出时的描述、编码及修订。起授日候选由 M10 和 M02 提供，经 X03 核委派上限、角色、期限和用途 | `payroll.read`、`payroll.run` 分开。读角色包含「工资金额」(`amount`)。角色期、授予期及重叠代理沿现行规则。企业和指定任职授予保留，组日历和组维护不暗含金额读权 |
| 工作台导航与行 | M10 分别请求 `payroll-entry` 和具名目标。可用 `payroll-attribution-entry` 预筛组授权，这两种入口决策只供准入，不等于任何原行有权 | 在业务查询事务中，M10 按任职、工资期间及有效归组构建目标。调用 `Guard.Decide(ctx, Intent{Kind: "payroll-target", EnterpriseID, Action, PayrollAssignment, Attribution})`，其中 `Attribution` 传 `PayrollAttribution{Payer, Definition, Group}`。这是三个稳定 ID，不传显示名替代身份，不从 HTTP、客户端授予缓存或当前人名推定 |
| 按当期试算或读原件 | M04 提供具体任职，M02 持有责任主体的用途，M10 负责由业务事实解析归属。当期用有效覆盖的每组，原件用已持久化的原区段和原工资行上的确切采用。原数据证据不足，具名组职责不猜组、不回退今日归属 | `payroll.read` 判定允许且本次字段含 `amount`，才继续现有任职、个人原核定历史与各来源读法。`payroll.run` 另求判定。期内分摊跨组要核齐全部参与组，合法企业及定向任职授权沿用原合同。已保存历史不因后来调组改换归属 |
| 来源及期间 | M09 的计划／薪标、M03 的职级等由来源域解析 `PaySourceFact`，带 `BusinessAt`、`SourceVersion`、`RecordID`、`Revision`。M09 保留个人核定；M10 持有下发采用和原工资行 | 来源域按当前 `PaySourceRead` 及原核定读口裁剪。工资结果获准并不授予独立读来源的所有字段，旧链接也不扩大获权。归属和资格的取数日期不拿来复活经办人的旧授权 |

**保持独立前置。** M10 的 `assignmentRights` 先由 M04 的 `PayAssignment` 核实际任职，再要求 `BasePayRights.CanRead("read")`。工作台中的历史、旧输入和确切原件另按 `history` 及原采用过滤。M09 的 `HRServiceBasePayRights` 或 319 的 `PaySourceRead` 不是这些前置的替代授予。合成角色对两岗均具备所需任职、个人基本工资与历史、姓名识别及主体用途前置，仅改变 M10 的具名组授权。不混入企业或指定任职的 M10 查询及运行职责。

角色和权限用 [X03 公共类型](../../../internal/contexts/access/public/payroll_scope.go)、[`Guard.Decide` 接口](../../../internal/contexts/access/public/contracts.go)及[原来源判定](../../../internal/contexts/access/public/pay_source.go)。具名组匹配在 [X03 判权](../../../internal/contexts/access/infra/postgres/access.go)，业务事实、每组求交和原件回读在 [M10 归属](../../../internal/contexts/payroll/infra/postgres/attribution.go)、[试算](../../../internal/contexts/payroll/infra/postgres/trial.go)、[工作台](../../../internal/contexts/payroll/infra/postgres/desk.go)。不从 X03 反向依赖 M04 或 M10 的 infra，组合根保持原接线。业务日为 ISO 日期，计薪分母取当次日历，审计时刻保存原时刻，回执以北京时间显示。

<a id="x03-payroll-group-revocation"></a>

## 2 入口裁剪与提交

本节落实 X03-BR-009、X03-BR-011。

- 同一真实会话的 `GET /api/v1/payroll/access` 是能力探测，无金额读权仍可返回 200，但 `read` 和 `run` 为 false，其他配置职责另判。该接口的 `assignmentId` 参数不带工资期，不能代替具名组数据判定。无金额读权时，数据接口 `GET /api/v1/payroll/workbench` 与试算原件返回 403 `M10_FORBIDDEN`。保有 A 的入口权但不具 B 读权时，列表返回 200 及可读的 A，带 B `assignment` 的详情与 B 原件、重放返回 404 `M10_UNAVAILABLE`。不返回目标对象提示、金额、原号或状态。服务端先按现权确定行和字段，再算合计、筛选、计数及分页。单岗详情与同一期列表不能在合计上给出矛盾侧证。可试算成员列表与读合计分别按动作覆盖决定。
- 原号使用 `GET /api/v1/payroll/trials/{id}`（含 `actions=true`、重放）、会话本人的 `trial-receipts/{submissionId}`，以及需要时的 `trial-batches/{submissionId}`。原工资行在获权试算的 `lines` 内，用界面显示的 `试算ID/原行位次`（从 1 起）查对。试算书签为 `/payroll/workbench?period=…&assignment=…&trial=…`。「查看归组原件」在同一路由增加 `membershipRevision` 和 `memberLine`（从 0 起），不能当作另一笔工资。按正常菜单实际复制两个链接，先核打开的是确切工资原行/归组再撤 B，不用手造无效链接。A 依服务端结果保留可见的期间、查询、分页及返回焦点，失权时不得继续显示旧原行、金额或旧可办动作。
- 单岗是 `POST /api/v1/payroll/assignments/{assignmentId}/trials`，多岗是 `POST /api/v1/payroll/trial-batches`。同一写事务绑定 X03 守卫及业务原件。授权先于采用及试算写入，按业务需要持锁，提交前复核守卫的权限有效期。授撤、角色发布与业务请求沿当前角色日程／主体共享守卫及授权策略锁序，不更换锁或计时。撤试算成功再送合法请求（有读权、有效会话及 CSRF、正确期间和新幂等号）应为 403 `M10_FORBIDDEN`，不是 CSRF 的 `AUTH_REQUEST_VALIDATION_FAILED`。即使旧页按钮仍可点也不落库。本人的被拒请求号无成功回执。撤读后的请求不给出相关原件，同号命中也不能复活旧的读或办理权。
- 检查授权拒绝前后不变的不是页面提示，而是业务持久事实。比较该任职和该请求的试算头、原件/工资行、批回执及输入收取/采用账本，并复查 B 和无关可读 A 原件。另计封存、工资单及财务或支付命令的存量。正常获权试算只允许试算事实和必要业务采用增量，不能形成正式应付。授权修改自己的原授予修订、命令回执和安全事件按 028 保存，不等同于一次试算。

原接口及响应参照 [OpenAPI](../../../api/openapi.yaml) 和 [业务路由](../../../internal/bootstrap/payroll.go)。浏览器沿原工作台、原查询和动作。按 [012 视口和键盘](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)、[历史与撤权](../m02/012-m02-functional-and-interaction-design.md#m02-ui-history)及 [121](../m02/121-dated-object-admission-matrix.md)核查，F 不重画对象页，专业术语和跨页返回由 A 按 #149 核。从[薪资组入口与原件返回](../m10/041-pay-group-entry-contract.md)进入，撤权结果见[实测](../../verification/519-payroll-group-access.md)。

<a id="x03-payroll-group-checks"></a>

## 3 验证矩阵与消费者接续

| 规则 | 同一候选中的检查 | 证据及接续 |
| --- | --- | --- |
| X03-BR-009 | 两组各自已成原件。有 A 金额权的只读者走菜单、按期筛选、打开 A 原件，B 的直接原号和旧书签拒绝。再撤 B 读、保留 A 读，复查带期和不带期的入口、原号、重放和本人的原请求回执。必须先由同一个提交者以 B 成功试算，并凭自己的成功请求号读到 200，再用同号验证撤权读取。用仅有 A 读的查询者验证最后撤去 A 读后，菜单布尔和数据拒绝如上。无权对象不进入响应、列表计数或合计 | 既有 [225 双岗](../../verification/225-payroll-product-acceptance.md)、[319 历史来源](../../verification/319-pay-domain-delivery.md)和 [036 分组](../../verification/036-payroll-group-authorization.md)是旧基线。新增证据记录实际账号、任职、责任主体、定义、组、期、试算号、行号及请求号，供 A #149 和 C #148 重放 |
| X03-BR-010 | A 只读、A 读办、两组可读但 B 不能试算、两组齐权。A 读办不可借 B 范围执行。用真实已结条件回算 8,000.00、800.00 和 8,800.00 元。另核成功试算前后正式应付不增 | [实库归属及并发用例](../../../internal/bootstrap/payroll_attribution_integration_test.go)与 [共用双岗浏览器样本](../../../tests/e2e/payroll225.spec.ts)。以实际相关数据计数和原行核金额，不按成功提示认定 |
| X03-BR-011 | 正常浏览器打开 A 的可办详情，待真实权限结果到达后才控制此浏览器后台 GET 的交付顺序。独立管理员会话收回 A 的运行授权，查回原授予的撤回结果后，从未换账号的旧 A 页用键盘触发实际单岗 POST。保持 B 的读与办理权，确认 A 拒绝不是全局运行入口被撤或请求格式有误。记录撤回请求/回执/落库时刻、提交号、HTTP 及成功回执重查，核试算、原行、业务采用与财务记录零变更。以已能实际新增工资采用的备验请求或待采用输入为对照。解除后台交付控制后正常重查。只撤 B 读后，从菜单回列表、重开两份已取证书签和原号查 B，同时核 A 的原行和返回保持 | 在 F 隔离库复用正常授权命令，不模拟服务端响应，不禁用产品权限刷新。桌面 1440×900 和关键流程原生 200%。整批跨分支联验由 C 持有，不把 F 样本当 C/E 的新任期、更正或逐人资格验收 |

给 C 的公共调用边界仍是 X03 按当前权限裁决，而 M09/M10 负责逐人分配、工资项目资格和准确采用。给 A 的读取边界是现权工作台及试算原件响应，不复用旧金额或根据可见金额猜合计。C 的固定 4380 原址与 E 的 4519 由原保管方查回，不在 F 的合成业务验证中写入。F 的固定原址只在实际影响到其交付构建时按保管规则更新及复验。

F 另复用现有用例核三个独立反例。036 核旧 A 原件及现 B 的读写分别走 `originalPermit`、`periodPermit`，核无金额有效段或分摊组仍按整份归属段覆盖。225 核只改计划支付日仍为原工资期、8／22 和 800.00 元，两份原号保留各自日历修订和支付日。036 的归组改动或日历变动令旧原稿不再就绪时，合计不以旧工资或部分可读成员补算。C 在实际批次组合另按 E 的任期原件和 C 的工资输入回归，不将 F 的旧用例当作 C 的新业务结果。[当期与原件边界](../m10/221-award-delivery-adoption.md#two-calendar-trial) · [036 事务与原件](../../verification/036-payroll-group-authorization.md#3-提交次序及其他整改)
