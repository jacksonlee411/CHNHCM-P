# CHNHCM-004 领域、接口与历史保护复验

2026-11-29，`wt-dev-c` 从 `e0814f764c75358245bab00b79f464b90394a8b0` 复核四项评审意见。该基线与评审时远端 `wt-dev-f` 相同。以下结果对应在此基线上的工作区修订。[登记表](../governance/registry.json) · [上次架构整改](004-architecture-review-remediation.md)

## 1 定薪提交号

薪酬经办人从人员名录选定实际任期，进入「薪酬」。第一次核定后遇到响应丢失，须能凭原提交号查回当次修订。格式无效的提交不得建立核定。基线的 OpenAPI 接受 `pay-001`，但 Go 的 `ConfirmAward` 返回 422、`M09_INVALID_CONFIGURATION`，错误字段为 `submissionId`。增加合同测试后，先在原声明上观察到失败，再令写入、回执查询、主动确认和两个响应中的原号共用同一格式定义。[定薪事务合同](../specs/m09/216-assignment-base-pay-contract.md#pay-commit) · [格式对照用例](../../api/award_submission_test.go) · [实际 HTTP 办理](../../internal/bootstrap/compensation_award_integration_test.go)

## 2 人员住址与已交付范围

人事经办人选了一个区县，管理员只更正其上级省份。国家端口接收并核对预期版本。行政区端口在 M01 的保存事务内返回含版本的完整路径，M01 将每级和原选择比对。旧路径须拒绝整笔保存。重选后，区县本身的版本相同，区县采用中的祖先更新，原住址上单独沿用的省份采用仍可按旧版本解释。实库用例还覆盖目录撤权、锁保持至人员保存和仅改电话时的原采用。[公开端口](../../internal/contexts/organization/public/country.go) · [人员采用](../../internal/contexts/personnel/infra/postgres/address_family.go) · [行政区及其祖先的实库用例](../../tests/integration/personnel_address_family_test.go)

M09 登记补入任期个人基本月薪核定，核对人员名录的薪酬页签、前端实际调用地址、Go 的事实写入以及 214 所验的实库与浏览器范围。214 中全仓集成超时和另行人工签收的原结论保留。[切片登记](../architecture/contexts.json) · [薪酬页签请求](../../apps/web/src/features/compensation/basePay.ts) · [214 原验收](214-assignment-base-pay-implementation.md)

## 3 事件退役与迁移

对 025 做设计走查时，假设同一客户实例和来源聚合下，一个消费者已连续处理至修订 8，旧格式的撤销事件 9 仍有缺口，修订 10 先到。按可靠投递合同，10 等待补齐。源域须能定位原事件 9，消费域按原事件身份处理并连同 Inbox 和水位提交，再处理 10。若处理 9 成功后确认丢失，重送 9 应读到原处理结果。同号内容不同则登记冲突。若仍有缺口且新版无法按原身份补拉，则须保留旧解码。M09 个人定薪本期实测至源域 Outbox，M10 消费另行接入。[025 退出条件](../adr/025-greenfield-implementation-policy.md#single-current-implementation) · [投递及去重](../architecture/target/10-ddd-and-state-contracts.md#6-唯一写者与可靠协作) · [定薪交付边界](../specs/m09/216-assignment-base-pay-contract.md#pay-commit)

004 的迁移入口指向已交付的两类 00061 库。地址类型和个人基本月薪各有原账本、实物和保护约束，前向升级核对原修订、原采用及回执。[旧库合流](../../db/migrations/README.md#assignment-base-pay-convergence) · [实库升级用例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

## 4 分轮执行

- 在原 OpenAPI 上运行新增的提交号回归用例，首败定位到写入请求头。修订后执行 `go test -count=1 -v ./api`，写入、两个查回操作及两个返回对象共五处通过。另用 JSON Schema 2020-12 验证五种版本与四种变体的 20 个组合及 8 个非法输入。再次独立生成的 TypeScript 声明与工作区逐字节相同，SHA-256 为 `923d6a996da474d36bf0dd188f2209fd8f632b4c9b8d6b924d8265ca52f3df12`。[OpenAPI 声明](../../api/openapi.yaml) · [生成客户端](../../packages/api-client/src/schema.d.ts)
- 实库定薪用例覆盖同号重送、同号改内容、响应丢失后查原修订和 Outbox 写入失败时的事务回滚。迁移部分运行 `TestCompensationUpgradeFromReleasedLedgers` 的八种旧账本和 `TestCompensationUpgradeFromSalary61`。八组均重跑升级并核对原账本行。薪酬 00061 库另核对原薪酬修订及其采用、回执、期间和源事件。关闭保护触发器的残缺库被拒绝。以上在任务隔离库通过。[定薪实库](../../internal/bootstrap/compensation_award_integration_test.go) · [已交付库升级](../../internal/bootstrap/t07_storage_admission_integration_test.go)
- 首轮以仓库的 20 分钟时限运行上述三项及 `TestPersonnelAddressDirectory`。住址用例在 M02 装载完整行政区目录时超时，尚未运行到住址业务断言。超时退出所留的该用例容器和匿名卷已回收。复验用 `go test -p 1 -tags=integration -timeout=45m -count=1 -run '^Test(CompensationAssignmentBasePayThroughHTTP|PersonnelAddressDirectory)$' ./internal/bootstrap ./tests/integration`，保留正式目录、真实会话和存储。最终定薪断言通过，非法提交得到 422、字段为 `submissionId`，原号重送只产生一条源事件。住址旧路径的 409 和原人员版本也符合预期。新加的重选断言误从人员详情读取祖先列表，第二轮在此处失败。核对公开响应及 M01 的字段投影后，改为从详情验证区县版本，从住址修订分别读取重选前、后的省份来源。第三轮单独运行 `go test -tags=integration -timeout=45m -count=1 -run '^TestPersonnelAddressDirectory$' ./tests/integration`，完整目录、权限撤回、写入期间的来源锁、旧路径拒绝、重选和原采用均通过，用时 17 分 19 秒。
- 浏览器首轮 `domain004-c-1129` 的 Web / API / DB 端口为 `57267 / 55841 / 58807`。upgrader 装载行政区目录时到达单次 20 分钟时限。该轮未启动浏览器，smoke 自动回收了临时资源。第二轮使用独立临时 profile `domain004-c-retest`（`55923 / 58703 / 56035`）启动同一固定构建。这次完整目录在单次初始化内装载完毕，Web 与 API 的工作树归属检查通过。
- 该构建的五项企业前置、1440×900 定薪和同省同名区县共七项通过。原生 200% 首次等待“已保存”提示 25 秒超时，隔离库中该任期只有一笔首次核定。单独复跑并记录请求时，浏览器收到金额错误 422，改正后服务端保存返回 200，回包被截断，随后按原号调用 `resolve` 返回 200，页面原件及返回焦点通过。原失败轮未取得网络轨迹。随后加强用例，明确等待金额错误响应，并逐项核对写入请求头、服务端回执、查回的原修订及页面显示的同一提交号。[定薪浏览器用例](../../tests/e2e/compensation214.spec.ts) · [同名区县](../../tests/e2e/personnel.spec.ts)
- 在同一固定构建、已通过企业前置的临时环境中执行 `corepack pnpm test:smoke compensation214.spec.ts personnel.spec.ts --project=chromium --no-deps --grep '214 (人员名录同级薪酬|同级薪酬键盘办理)|504 复核按服务业务日选择同省同名区县' --repeat-each=2 --workers=1`。1440×900 和原生 200% 的定薪、按服务业务日选同省同名区县连续两轮共 6/6 通过。四次断线查回均核对当次提交号与原修订，并从原件返回原核定和人员行。

`make check` 通过，涵盖 195 项 Python 检查、文档及链接、Go 依赖和静态 SQL 归属、32 项运行工具测试、Go 单元测试与 vet、前端类型和 `git diff --check`。两次浏览器临时 profile 的容器、网络、卷和私有配置均已回收，14 个实库用例专属容器逐一核对无遗留。此次按影响范围运行 DB/API 与浏览器用例。214 当批全仓集成超时的结果保留，用户人工签收另记。
