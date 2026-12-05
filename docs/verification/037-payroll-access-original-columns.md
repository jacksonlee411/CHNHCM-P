# CHNHCM-037 工资与逐份授权的原件对账

## 1 逐列证据

本批包含工资 11 列、授权基线 3 列，另列两个计薪归属增项。方案为 `94f1bae1d910b763f3ca109d1f73520d9518e15a`，第一份完整产品提交为 `dd4db1fdf7f05250ec28fe44449790b13629bf02`。表中数量来自 PostgreSQL 18.6 上五份独立的 00088 合成业务备份。每份都保留迁移前的列集合，以完整业务键排序，分别在正式升级和同库重跑后逐行比对。授权数量计有值原件，该列原为 SQL 空的整行也参与比较。[逐列合同、消费方与预期](../plans/037-access-payroll-column-remediation.md) · [各列根类型与空值](data/037-column-remediation/opening-shapes-summary.tsv) · [各原键的类型、缺省及集合](data/037-column-remediation/opening-shapes-paths.tsv)

| 完整原列 | 迁移 | 有值原件 | 属于谁、怎样取回当时结果 |
| --- | --- | ---: | --- |
| payroll.inbox.envelope | 00106 | 10 | 按实例、来源序列、版本、下发号核对承办任职、前驱、原报价、分段及段内重复步骤。 |
| payroll.adoption.mappings | 00106 | 10 | 按原采用号取回实际成员、映射修订、日期、原频率、因子和顺序。 |
| payroll.bonus_adoption.fact | 00106 | 7 | 原授予、采用号与授予修订共同约束唯一采用。首版、后继版和撤回沿原标识读取。 |
| payroll.group_revision.details | 00107 | 8 | 配置保存的组修订持有主体、工资定义、实际采用的用途段及其绑定成员。 |
| payroll.membership_revision.details | 00107 | 16 | 任职归属修订持有各组原修订、顺序和份额。改组后仍可查回旧段。 |
| payroll.setup_receipt.result | 00107 | 44 | 按原主体、提交号及动作读取定义、组、日历、归属或映射，保留该次期望修订与未变化标志。 |
| payroll.trial.result | 00108 | 31 | 原试算持有金额、分段、折算分子分母、输入水位、整岗及组内份额。历史投影仍经过当前授权。 |
| payroll.settlement_candidate.fact | 00108 | 17 | 各候选持有自己的试算清单和行序；每个成员指向该份原试算。税费采用、津贴奖金、差额和当时状态逐项对平。 |
| payroll.sealed_result.fact | 00108 | 14 | 封存引用准确候选与前序封存，保留原经办、确认时刻、纳秒与时区，原号及更正号分别对账。 |
| payroll.payslip.fact | 00108 | 5 | 按工资单号回取当时封存、渠道、签发人、时刻与前工资单。 |
| payroll.settlement_receipt.fact | 00108 | 36 | 准备、确认、取消、签发分别按原主体和提交号查询冻结的结果和该次响应状态。 |
| access.grant_revision.command | 00109 | 57 | 命令持有原授予、请求、输入绑定、当时范围和有效时刻。收回后重送，仍按原请求和当时内容判断。 |
| access.query_target.pay_scope | 00109 | 5 | 部门、职级、计划成员归各自授予，成员按原序保存；同修订、不同授予可有不同顺序。 |
| access.management_mandate.pay_scope | 00109 | 1 | 原管理委派持有独立选择，收回或后继委派不能改写本份。 |
| access.grant_assignment.attribution | 00109 增项 | 16 | 按单份工资授权保留原主体、定义、工资组修订及组序，撤权后原工资按当前范围裁剪。 |
| access.management_mandate.attribution | 00109 增项 | 2 | 工资管理委派逐份绑定其支付主体、定义、组和顺序；本份收回不改写另一份委派。 |

每份库单独统计。逐键表的 `rows_without_path` 是有值原件中完整路径没有出现的行数，一行中多个数组成员按出现次数另计。整列 SQL 空、JSON 空、空对象和空数组分列。仅输出路径和计数。合成旧库分别来自原主线的年度奖金、基本工资职责委派、连续结算已确认及待处理、计薪归属五种场景。各表都有存量的用例数不同，例如基本工资委派样本的工资核算表为空。[开工目录](data/037-column-remediation/before-00088.tsv)

## 2 四轮评审与复验

方案评审沿 M09 下发、F 的任职及工时、B 的支付主体用途、工资配置、试算封存和 X03 授撤追到各自原修订。核算结果和历史授权都需要原输入及当前权限。若两个候选共同采用同一试算，成员序号归各自候选；若原税费修订被更正，旧候选仍取形成时的数值。方案逐列列出写入者、键、直接读者、预期及反例。付款和成本回执与工资封存共同验证，分别保留 00101 及四个后继迁移的独立证据，在同一候选交付。[工资采用合同](../specs/m10/221-award-delivery-adoption.md) · [X03 合同](../specs/x03/028-local-account-and-authorization.md) · [付款成本验证](037-fulfillment-original-columns.md)

差异评审核对 Go 领域金额与职责、SQL/sqlc、所有者与明细复合键、唯一与封口约束、配置期间视图、历史回执和直接读库的测试。发现旧设置历史仍取 `result.unchanged`、00079 奖金键有入向外键以及授权期间视图依赖原 `StartsOnIssue`。新读写保留原设置回执，原处移除生成表达式继续保护奖金物理身份，授权期间从发放时原命令读取。00106 约束确保工资原下发的来源、版本与接收头相同。00108 写入与对账均逐个比对源试算。[输入](../../db/migrations/00106_payroll_input_original_columns.sql) · [设置](../../db/migrations/00107_payroll_configuration_original_columns.sql) · [试算与封存](../../db/migrations/00108_payroll_settlement_original_columns.sql) · [授权](../../db/migrations/00109_access_grant_original_columns.sql)

实库首败包括工资原输入回填后仍有未执行的外键检查，和升级后转储恢复时查询范围早于明细插入。前者在对账后结清事务内约束，后者在事务提交时核对本份范围及成员。用含实际成员的授权库转储、还原后，309 条授权修订的原命令摘要相同。进一步给一份有效旧命令补入显式空的选择、移去原起日，dd4db1fd 确实报告 `access.grant_revision.command=1` 并回滚。修复 `2fea75ad6d32c979b8c4537a2fd81469d65c6466` 分别记录两个日期和两个选择是否出现，在原失败库连续升级两次成功。同修订的两份部门选择分别取回自己的顺序，原回执亦可保留与授予不同的当时选择。跨授予的引用由提交时约束拒绝。[原命令与读者](../../internal/contexts/access/infra/postgres/assignment.go) · [故障与重送测试](../../internal/bootstrap/payroll_scope_columns_integration_test.go)

在同一份 00101 旧库预先放入四种未知键。原输入、设置回执、试算、授权选择分别触发对应迁移回滚，检查受影响行数及旧行包含的原值。在一份含重复步骤的合法来件只跳过第二个步骤，00106 精确报告 `payroll.inbox.envelope=1`，新明细表和新账本均未留下。修复输入后两次运行正式 upgrader，对比了分制工资、同源不同序、相同成员出现两次、空值和带九位小数及原时区的日期时刻。一次有效的 00058 撤权和原 00059 管理恢复也用各自的旧形态造数，升级后按原字段全量比较，含旧登录、授撤状态与原恢复回执。[00058 撤权及部署恢复](../../internal/bootstrap/access_management_integration_test.go) · [原 00059 有效账本](../../internal/bootstrap/access_management_lineage_integration_test.go)

A 独立路径逐笔 004 目录为 123 → 120 → 117 → 112 → 107。五个阶段分别退出 6、3、3、5、5 列，最后 5 列中 2 列为独立增项。F 的 00089 合并后，A 的独立目录及 F 的历史证据均予保留。最终合并树的实际目录按完整列名另行核验。[00101](data/037-column-remediation/after-00101.tsv) · [00106](data/037-column-remediation/after-00106.tsv) · [00107](data/037-column-remediation/after-00107.tsv) · [00108](data/037-column-remediation/after-00108.tsv) · [00109](data/037-column-remediation/after-00109.tsv)

## 3 跨已交付账本与正常办理

F 的 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 已进入本批。在 `0a3f56c81c8f574e4bac0b8f70fcacb5482727ac` 上分别还原五份旧业务库，用各自真实版本的 upgrader 建出下列账本，再用汇合版升两次。下表是逐张表按完整原行校验的结果，排除本地凭据、活动会话和授权锁计数。两份固定库采用各自的原备份，两个库的实例和业务记录分别计算。

| 业务样本 | 00088 之上的原版本 | 原表数 | 原行数 | 升级后与两次对账 |
| --- | --- | ---: | ---: | --- |
| 年度奖金 | 无 | 324 | 3,088 | 3,095 行，只增加 7 条迁移账本 |
| 基本工资与委派 | 00089 | 325 | 2,796 | 2,802 行，只增加 6 条账本 |
| 连续结算已确认 | 00092、00101 | 332 | 2,717 | 2,722 行，只增加 5 条账本 |
| 连续结算待办理 | 00089、00092 | 327 | 2,614 | 2,619 行，只增加 5 条账本 |
| 双岗工资与分权 | 00092 | 326 | 3,160 | 3,166 行，只增加 6 条账本 |
| 4627 原库副本 | 00092、00101 | 332 | 17,478 | 17,483 行，只增加 5 条账本 |
| 4631 原库副本 | 00092、00101 | 332 | 19,843 | 19,848 行，只增加 5 条账本 |

以上路径均未出现旧行缺失或变值。独立空库两次安装后的目录为 106 列，相对 00089 加 00092 的 128 列恰好退出本次的 22 个完整列名。原先另外两列税费归前一批。对修复版 `8daa6156d0fbd7854295e09d02e52e3a29e8e586`，又用双岗工资旧库完成两次正式升级，转储后另建数据库恢复。恢复前后 370 张表共 3,382 行，逐表摘要相等，恢复库再次执行正式 upgrader 成功。[128 列目录](data/037-column-remediation/after-00089-00092.tsv) · [106 列目录](data/037-column-remediation/after-00089-00109.tsv)

旧授权无计薪归属时曾逐行执行完整投影。以同一份备份的 306 条授予在一个事务先后执行相同的计数查询，显式声明空引用直接返回 SQL 空后，单次实测执行时间为 151.606 毫秒与 0.308 毫秒。结果均为零个已选归属。该测量只用于定位空范围路径。旧命令的有效期边界通过 00058、原 00059 升级及正式 109 的正常受理共同核对。[空引用读取](../../db/migrations/00109_access_grant_original_columns.sql)

036 双岗代理首轮按测试进程休眠后释放业务锁，意外得到 HTTP 200、两份试算和一条批回执，当次未记录释放时该授权是否已真正到期。提交 `ddbc04fd0cf4bdb9792598bbb1d887705ff67d8f` 采用库内该份授权的实际截止时刻，保持原业务锁至到期。复验时截止为北京时间 10:21:00.732987，数据库释放前为 10:21:00.740722，服务端为 10:21:00.741158，返回 403、新增试算及批回执均为零；同场先保存的合法操作得到两份试算和一条回执。00058 测试曾用新授权写入器构造旧库，原 00059 测试在升到当前后曾读取已退出的归属列，修复后均保留原撤权和恢复回执。旧各独立账本根另实际运行 55 个子情形。[并发与撤权](../../internal/bootstrap/payroll_attribution_integration_test.go) · [旧账本矩阵](../../internal/bootstrap/t07_storage_admission_integration_test.go)

```sh
go test -tags=integration -count=1 -timeout=25m -run '^TestCompensationUpgradeFromReleasedLedgers$' -v ./internal/bootstrap
go test -tags=integration -count=1 -timeout=15m -run '^(TestPayrollScopeColumnRecovery037|TestPayrollSettlementUpgrade226|TestAccessManagementUpgradeRetainsRevokedAssignments|TestWorktimePublicationColumnsUpgrade)$' -v ./internal/bootstrap
go test -tags=integration -count=1 -timeout=12m -run '^TestAccessManagementUpgradeFromOriginal59$' -v ./internal/bootstrap
go test -tags=integration -count=1 -timeout=15m -run '^TestPayrollAttribution036$' -v ./internal/bootstrap
```
