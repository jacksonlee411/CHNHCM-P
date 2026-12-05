# CHNHCM-037 付款与成本六列验证

## 1 按原件核对

A 的受评方案为 94f1bae1，产品提交为 `eb64b878e987610d93d925b80a38035957cbd706`。公开号簿 00101 依赖 00079 的付款追收。以 PostgreSQL 18.6 和正式 upgrader 从 00088、含 00092 的账本及空库验证。下表将两份有存量的 00088 业务备份合计，另三份 00088 备份亦完成升级。[实施计划](../archive/plans/037-access-payroll-column-remediation.md) · [迁移](../../db/migrations/00101_settlement_fulfillment_columns.sql)

| 原列 | 旧份数 | 逐列对账及业务结果 |
| --- | ---: | --- |
| payment.attempt.lines | 3 | 按实例、请求及行 ID 对账，原任职、主体、名称、顺序与金额分完整保留。双付款主体中仅兼岗到账 2,000 元，主岗累计仍为零。 |
| payment.command_receipt.fact | 15 | 提交主体和申请号持有原响应。到账后重放准备命令仍返回原行累计和当时的观察清单。命令重用异内容返回 409。 |
| payment.settlement_inbox.payees | 6 | 按原封存事件查回当次应付，三份奖金样本与三份连续结算样本均保留原付方及行序。 |
| cost.journal.fact | 2 | 后次过账两行各指回原凭证及行，基本工资调增 200 元与津贴调减 200 元均可查回。 |
| cost.command_receipt.fact | 7 | 重放原建凭证命令返回当时分录，后续过账回执独立保留；期开关命令继续返回原会计月。异内容重送整笔拒绝。 |
| cost.settlement_inbox.amounts | 12 | 工资、税、参缴分别按来源、事件、结果和原修订查回。反例共用同一事件和修订、两个来源行序相反，逐行保持。单独比较 JSON null 和空数组。 |

## 2 四轮评审与实测

方案评审查封存向三域的投递、付款原请求和到账观察、成本账及命令回执。若用今天的到账或过账状态生成旧响应，经办会在旧提交上看到当时尚未发生的动作。设计将回执的观察成员、序号和各付款行原累计关联到该次提交；成本只在当次已经过账时引用真实过账回执。[消费组合根](../../internal/bootstrap/fulfillment.go)

实际差异评审检查六个旧列、同域外键、明细序号、运行准入、直接读库测试及三个 sqlc 模型。发现只按观察 ID 能引用其他付款请求的记录，产品提交补为实例、请求与观察三者的外键，并核对旧行的来源。约束按提交时固定的成员数阻止后补或漏写。付款和成本独立选取原件，共用办理锁、申请内容摘要及同号冲突处置。[付款读写](../../internal/contexts/payment/infra/postgres/originals.go) · [成本读写](../../internal/contexts/cost/infra/postgres/originals.go)

正式 upgrader 在五份合成旧库上分别升级并在同库重跑。年度奖金和连续结算已确认两份样本共 45 份有值原件，逐实例、来源、原行与业务键比较含全部旧列的完整原行，两次零差异。其余三份的六张表为空。第一次批量恢复使用宿主旧版 pg_restore，无法识别 1.16 归档头。改用隔离库的 PostgreSQL 18.6 客户端，从同一原备份重做恢复。另在 00092 基线注入两份未知字段，再注入仅漏一份来源的回填，均准确报列及行数，旧列、子表和账本整笔回滚。修复后原库连升两次，已封口来源不能追加；缺少付款原累计列时运行准入拒绝。独立空库两次运行后的 004 目录均为 123 列，对上一批 129 列的差集为表中六项。[迁移前目录](data/037-column-remediation/after-00092.tsv) · [迁移后目录](data/037-column-remediation/after-00101.tsv) · [故障与同库重试](../../internal/bootstrap/fulfillment_originals_integration_test.go)

```sh
go test -tags=integration -timeout=18m -count=1 -v -run '^(TestFulfillmentOriginalsUpgrade|TestContinuousSettlement226|TestDualPayerSeal226|TestPayrollSettlementUpgrade226|TestAnnualBonusToPayable)$' ./internal/bootstrap
make smoke SMOKE_PROFILE=fulfillment-037-a SMOKE_FIXED_WEB=1 SMOKE_ARGS='tests/e2e/payroll-history.spec.ts --grep 两份任职同额'
make check
git diff --check
```

五个顶层 DB/API 用例实际通过，连续结算含 confirmed 和 pending。撤去付款、成本职责后，原业务书签及原命令重试均为 403。浏览器实际通过 5 个企业前置用例和 1 个同额任职业务用例，从到账回执行及次月凭证行各自查回原任职。浏览器临时卷已回收。[业务用例](../../internal/bootstrap/payroll_settlement_integration_test.go) · [浏览器入口](../../tests/e2e/payroll-history.spec.ts)

两个用户原址各自备份程序、Web、配置及实库后，从备份恢复，先在副本执行正式升级和同库重跑。对 326 张表的原行哈希逐项比较，4627 的副本两次均为 17,472 行，4631 为 19,835 行，各只增加一条迁移账本。已在原址更新至 eb64b878。x03-manual-a 的 Web/API/DB 为 4627/8627/54627，x03-sample-031-a 为 4631/8631/54631。管理角色从原授权书签查回账号并键盘返回；036-both 从四月、六月原试算书签查回 733.33、8,000.00 元及原分摊。两个原址的切换前后书签结果逐项相等。固定环境在下次更新或用户结束验收时复查。[4627](http://127.0.0.1:4627) · [4631](http://127.0.0.1:4631)

最终候选须核对最新主线和其他批次的实物及账本。独立时的远端结果以本批 PR 及其最终检查为准。

在产品提交之后，最终候选的本地全量预检首次命中两个 DB 升级前置。它们在同一个 PostgreSQL 会话重建试库，00101 遇到上一次升级留下的临时校验函数，两个用例均失败。修复提交 `1f1085b3058519c86275f941041ec7f070318145` 在迁移结束清理该函数，并支持原会话重入。以 69c62463 为基线，在该提交执行 `make ci-preview` 选择 9 个 DB/API 和 16 个浏览器分片，`make ci-ready` 实跑的两个 DB 升级和十个浏览器前置全部通过。[预检入口](../../Makefile) · [修复位置](../../db/migrations/00101_settlement_fulfillment_columns.sql)
