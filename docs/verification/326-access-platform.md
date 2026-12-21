# CHNHCM-326 权限平台第一项验证

[登记表](../governance/registry.json) · [计划](../plans/326-access-platform.md) · [D 专项](https://github.com/jacksonlee411/CHNHCM-P/issues/212)

## 1 基线及范围

D 在 wt-dev-d 以 a87124ec654bc11ee48042b7e714c02d49aaa6b2 为基线。核组织查询、任职、个人基本工资、现有工资和税款、缴费原件对授权的使用。计划后续阶段另核，不改变 321 原评审、原单及停办条件。

## 2 环境及前置

X1 Carbon，Go 1.26.8，PostgreSQL 18.6。由 D 使用测试自建的隔离容器及合成资料。原有持久环境、分支、验证地址和数据未用作本次试验。

## 3 独立评审

各轮由未参与编写、实施或整改的独立评审者 access_review 只读核对。方案以文件 SHA-256 前十位定位。首轮登记表 c47d91867c，目录 0fbd2eb5a4。

| 阶段及轮次 | 受评版与检查 | 首次发现及影响 | 整改与独立复核 | 连续无重大 |
| --- | --- | --- | --- | --- |
| 方案一 | 61a0d03678，按 013、028、120、216、519 对照组织、任职、工资和原件读取 | 两项重大。既有定向入口漏日期，直接补日可能增加人群权。组织以全部授予判断单项能力，代理失效会误阻。两项普通。未说明失败返回、同号结果和首拒，业务管理单元用语有误 | cd82bc93c2，逐项核准定向限制、管理日、按需投影、选择和导出、首拒、撤读、重送、失败清值与用语。保存点另列边界。四项关闭 | 0 |
| 方案二 | cd82bc93c2，另按 005、321 核企业与单个业务管理单元、历史、跨日、办理及重送 | 两项普通。税款、缴费指定修订读取误称工时，共用保存点误写成首聘专用 | 2a937350d9，按 settlement.go、worktime.go、hire_history.go、兼岗及职级调用复核，两项关闭 | 1 |
| 方案三 | 2a937350d9，重核整版的实际调用、时间、完整许可、拒绝、会话、原件及失败增量 | 无新增问题 | 前两轮已关闭，第一项方案可采纳 | 2 |

## 4 验证与限制

实施后另记实际结果。未合入的五月选人、正式容量及其余阶段均不在本项验收范围内。

## 5 授权业务规则的依据与取舍

### 5.1 本项目的依据

[005 第 6.2 节](../governance/005-branches-and-documents.md#access-delivery)规定接入时须逐项说明的业务内容。[014 第 8 节](../governance/014-document-management.md#81-新建及修订)规定采纳和验证的依据。基线登记表中，[028](../specs/x03/028-local-account-and-authorization.md)、[032](../specs/x03/032-cross-module-responsibility-scope-matrix.md)、[034](../adr/034-business-role-and-data-scope.md)、[035](../architecture/035-hcm-protected-data-and-access-scope.md)整份为评审中，已接受的具体范围按各自证据核对。[519](../specs/x03/519-payroll-group-access-contract.md)、[520](../specs/x03/520-payroll-input-access-contract.md)已采纳，分别约束薪资组与计薪输入等范围。本记录说明第一项如何验证，未更改上述文件的采纳范围。

### 5.2 逐项对标

2026-12-21 核对 Oracle PeopleSoft HCM 9.2 官方资料、行业控制标准及本仓 032 第 5 节既有本地 HR91 走查。本轮未在外部系统办理业务。下表只对照业务语义。

| 依据和适用条件 | 本次采用的规则与差异 | 可观察的反例 |
| --- | --- | --- |
| [PeopleSoft HCM 数据权限与未来生效记录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/application-fundamentals/implementing-data-permission-security.html)通常使用当前有效的安全数据。特定动作和访问类型都启用相应设置时，也可把未来行纳入权限 | 工资业务日决定采用哪份业务事实。按部门授权时，以查询所依据的北京时间当日有效任职确定管理关系。该取值日称为管理日。本次不新增未来部门提前查阅的能力 | 五月在甲、六月转乙，十二月查五月基本工资时保留五月原件。仅凭原甲部门资格不能取得当前部门权限。跨午夜若依赖旧部门且无独立完整许可须重查 |
| [PeopleSoft 安全视图](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/application-fundamentals.pdf#page=95)区分按人和按雇用记录检索。是否纳入未来行也因视图而异 | 任职按同一份实际任职核人、雇主、部门和职级。按部门和按指定任职是两种授予方式。工资核算及据工资权查税款、缴费指定修订时，仅补管理日，保留既有定向限制 | 兼岗乙不因甲岗符合条件而可查。仅持按部门不限级别的基本工资授权，在上述定向入口仍不能取得金额 |
| [Global Payroll 的人员与薪酬项目访问](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/hr-security.html)将人员安全应用到检索、组件和报表，项目选择另有条件 | 候选、原件、历史、调整和制度采用逐项判断。保留本项目制度及字段限制，不能从可见人员推导可调薪 | 只撤销办理权仍可按现有读权查原成功回执。再撤读权后原号仍在，不能取得内容 |
| [NIST SP 800-162](https://csrc.nist.gov/pubs/sp/800/162/upd2/final)按主体、对象、操作与环境属性作决定。[NIST SP 800-53 Rev. 5，AC-5、AC-6](https://nvlpubs.nist.gov/nistpubs/SpecialPublications/NIST.SP.800-53r5.pdf#page=63)要求职责分离和最小权限 | 区分管理授权、读取原件、业务办理和复核。X03 判定许可，源域提供事实。新接入不得仅凭主管身份、菜单、机房账号或历史回执取得业务权限 | 不把两份各缺一项的许可拼成整份写权。另有完整职责时，单独一份代理过期不应打断读取 |
| [OWASP 授权指南](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html)要求按请求复核、默认拒绝及覆盖授权测试 | 在此基础上按本项目 321 第 4.3.1 节，从实际用权到终检逐段核已锁定的授权期间。北京时间、逐段连续、同刻接替、回执及失败回滚均为本项目选择，未将其归于 Oracle 或 NIST | 代理到期后一秒才由本职接替，首尾都可办理仍须拒绝。本职在到期时刻立即完整接替则可继续。此前未动用该权的请求不受之前空档影响 |

## 6 第一项的首败和复验

- 改动前，在 a87124ec 实现上追加连续性用例。单项、批量、投影、名单选择各在一秒与一微秒空档后误通过，普通守卫在会话截止时仍通过。见 [连续性用例](../../internal/contexts/access/infra/postgres/continuity_test.go)。改动前隔离库的按部门查任职、按管理部门查历史工资、业务管理单元导出和代理到期四例均通过，原有四例没有覆盖中断后恢复。
- 首次修改后，原参缴费用的五个子例在被拒的事务中再次取数收到拒绝。保留本次事务失败不可恢复的约束，把原断言中的再次读取移至同一时段的新请求，仍分别验证原终检拒绝和新请求可用字段。另测中途刷新、嵌套、重复终检、同时接替、独立许可、末点、旧参数变化和跨午夜。
- [按部门及指定任职读取](../../internal/contexts/access/infra/postgres/directed_use_test.go)覆盖按部门、人群、独立完整许可、临时拒绝、个人额及核定历史字段、管理日和业务段的区别。使用固定业务日的原集成用例同步模拟该日的管理归属，授权时段和会话仍走真实数据库时钟。
- Go 的 [FuzzRetainUse](../../internal/contexts/access/domain/continuity_test.go) 用逐个时点枚举作为独立预期。首次限时 12 秒运行在 198427 次时报超时，无可重放反例。改用固定次数 `go test ./internal/contexts/access/domain -run '^$' -fuzz '^FuzzRetainUse$' -fuzztime=250000x -parallel=2`，完成 250000 次，通过。仅证明生成样本内分段与枚举一致。
- [调薪实库用例](../../internal/bootstrap/authorization_continuity_integration_test.go)通过正常管理和调薪接口发放代理和本职，在真实写权已允许后等待。一秒中断后恢复返回 403，无核定和回执。同刻接替返回 200，核定及成功回执各一份。只撤办理权同号重送仍为各一份，撤原件读取权后同号返回 404。该用例在首次实现通过，随后对照最终候选复验。
- 组织及工资按入口核对。仅带 integration 标签时未选中需 query131 标签的部门策略用例，另以两标签运行。全量选测预览为 27 个数据库及接口分片、48 个浏览器分片，预览本身不计入通过。
