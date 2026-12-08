# CHNHCM-037 工资与逐份授权的原件对账

## 1 逐列证据

本批包含工资 11 列、授权基线 3 列，另列两个计薪归属增项。方案为 `94f1bae1d910b763f3ca109d1f73520d9518e15a`，第一份完整产品提交为 `dd4db1fdf7f05250ec28fe44449790b13629bf02`。表中数量来自 PostgreSQL 18.6 上五份独立的 00088 合成业务备份。每份都保留迁移前的列集合，以完整业务键排序，分别在正式升级和同库重跑后逐行比对。授权数量计有值原件，该列原为 SQL 空的整行也参与比较。[逐列合同、消费方与预期](../archive/plans/037-access-payroll-column-remediation.md) · [各列根类型与空值](data/037-column-remediation/opening-shapes-summary.tsv) · [各原键的类型、缺省及集合](data/037-column-remediation/opening-shapes-paths.tsv)

| 完整原列 | 迁移 | 有值原件 | 属于谁、怎样取回当时结果 |
| --- | --- | ---: | --- |
| payroll.inbox.envelope | 00106 | 10 | 按实例、来源序列、版本、下发号核对承办任职、前驱、原报价、分段及段内重复步骤。 |
| payroll.adoption.mappings | 00106 | 10 | 按原采用号取回实际成员、映射修订、日期、原频率、因子和顺序。 |
| payroll.bonus_adoption.fact | 00106 | 7 | 原授予、采用号与授予修订共同约束唯一采用。首版、后继版和撤回沿原标识读取。 |
| payroll.group_revision.details | 00107 | 8 | 配置保存的组修订持有主体、工资定义、实际采用的用途段及其绑定成员。 |
| payroll.membership_revision.details | 00107 | 16 | 任职归属修订持有各组原修订、顺序和份额。改组后仍可查回旧段。 |
| payroll.setup_receipt.result | 00107 | 44 | 按原主体、提交号及动作读取定义、组、日历、归属或映射，保留该次期望修订与未变化标志。 |
| payroll.trial.result | 00108 | 31 | 原试算持有金额、分段、折算分子分母、输入水位、整岗及组内份额。历史投影仍经过当前授权。 |
| payroll.settlement_candidate.fact | 00108 | 17 | 各候选持有自己的试算清单和行序。每个成员指向该份原试算。税费采用、津贴奖金、差额和当时状态逐项对平。 |
| payroll.sealed_result.fact | 00108 | 14 | 封存引用准确候选与前序封存，保留原经办、确认时刻、纳秒与时区，原号及更正号分别对账。 |
| payroll.payslip.fact | 00108 | 5 | 按工资单号回取当时封存、渠道、签发人、时刻与前工资单。 |
| payroll.settlement_receipt.fact | 00108 | 36 | 准备、确认、取消、签发分别按原主体和提交号查询冻结的结果和该次响应状态。 |
| access.grant_revision.command | 00109 | 57 | 命令持有原授予、请求、输入绑定、当时范围和有效时刻。收回后重送，仍按原请求和当时内容判断。 |
| access.query_target.pay_scope | 00109 | 5 | 部门、职级、计划成员归各自授予，成员按原序保存。同修订、不同授予可有不同顺序。 |
| access.management_mandate.pay_scope | 00109 | 1 | 原管理委派持有独立选择，收回或后继委派不能改写本份。 |
| access.grant_assignment.attribution | 00109 增项 | 16 | 按单份工资授权保留原主体、定义、工资组修订及组序，撤权后原工资按当前范围裁剪。 |
| access.management_mandate.attribution | 00109 增项 | 2 | 工资管理委派逐份绑定其支付主体、定义、组和顺序。本份收回不改写另一份委派。 |

每份库单独统计。逐键表的 `rows_without_path` 是有值原件中完整路径没有出现的行数，一行中多个数组成员按出现次数另计。整列 SQL 空、JSON 空、空对象和空数组分列。仅输出路径和计数。合成旧库分别来自原主线的年度奖金、基本工资职责委派、连续结算已确认及待处理、计薪归属五种场景。各表都有存量的用例数不同，例如基本工资委派样本的工资核算表为空。[开工目录](data/037-column-remediation/before-00088.tsv)

## 2 四轮评审与复验

方案评审沿 M09 下发、F 的任职及工时、B 的支付主体用途、工资配置、试算封存和 X03 授撤追到各自原修订。核算结果和历史授权都需要原输入及当前权限。若两个候选共同采用同一试算，成员序号归各自候选。若原税费修订被更正，旧候选仍取形成时的数值。方案逐列列出写入者、键、直接读者、预期及反例。付款和成本回执与工资封存共同验证，分别保留 00101 及四个后继迁移的独立证据，在同一候选交付。[工资采用合同](../specs/m10/221-award-delivery-adoption.md) · [X03 合同](../specs/x03/028-local-account-and-authorization.md) · [付款成本验证](037-fulfillment-original-columns.md)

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

036 双岗代理首轮按测试进程休眠后释放业务锁，意外得到 HTTP 200、两份试算和一条批回执，当次未记录释放时该授权是否已真正到期。提交 `ddbc04fd0cf4bdb9792598bbb1d887705ff67d8f` 采用库内该份授权的实际截止时刻，保持原业务锁至到期。复验时截止为北京时间 10:21:00.732987，数据库释放前为 10:21:00.740722，服务端为 10:21:00.741158，返回 403、新增试算及批回执均为零。同场先保存的合法操作得到两份试算和一条回执。00058 测试曾用新授权写入器构造旧库，原 00059 测试在升到当前后曾读取已退出的归属列，修复后均保留原撤权和恢复回执。旧各独立账本根另实际运行 55 个子情形。[并发与撤权](../../internal/bootstrap/payroll_attribution_integration_test.go) · [旧账本矩阵](../../internal/bootstrap/t07_storage_admission_integration_test.go)

```sh
go test -tags=integration -count=1 -timeout=25m -run '^TestCompensationUpgradeFromReleasedLedgers$' -v ./internal/bootstrap
go test -tags=integration -count=1 -timeout=15m -run '^(TestPayrollScopeColumnRecovery037|TestPayrollSettlementUpgrade226|TestAccessManagementUpgradeRetainsRevokedAssignments|TestWorktimePublicationColumnsUpgrade)$' -v ./internal/bootstrap
go test -tags=integration -count=1 -timeout=12m -run '^TestAccessManagementUpgradeFromOriginal59$' -v ./internal/bootstrap
go test -tags=integration -count=1 -timeout=15m -run '^TestPayrollAttribution036$' -v ./internal/bootstrap
```

## 4 试算对账、浏览器与固定验收

首轮双日历测试把新拆出的试算明细算作“其他业务账”的变化，报主岗试算改变业务账。修复 `602255fd652c06f04febb925b320418d80401a50` 在升级后的模型中只扣除本次明确试算号及其明细，对以往试算、所有其他业务表和源域 Outbox 继续逐表比对。双日历正常通过，全年与月薪的保存、取消和原号重送也通过。主岗工资 8,000.00 元，兼岗按工作日为 800.00 元，换用自然日后为 733.33 元，改回原日历后仍可从早期保存号查回当时版本。[逐表比对](../../internal/bootstrap/payroll_trial_integration_test.go) · [双日历正常办理](../../internal/bootstrap/payroll_groups_integration_test.go)

早期浏览器候选在地理目录准备阶段报 M02_DEPENDENCY_UNAVAILABLE，当次业务用例实际命中零。授权空范围读路径修复后，在 `ddbc04fd0cf4bdb9792598bbb1d887705ff67d8f` 的独立固定构建运行下列浏览器回归，14 个用例全部通过，含 5 个企业前置和 9 个业务用例。实际覆盖部门和准用计划逐份保存与取消，工资旧表单与先撤权、先保存、单撤代理三种顺序，旧归组、工时、税费、付款及过账原件，以及桌面 1440×900 和原生 200% 两次计薪归属授予、跨页取消与试算。该临时 profile 已回收。[逐份授权](../../tests/e2e/access-management.spec.ts) · [工资原件](../../tests/e2e/payroll-history.spec.ts) · [桌面和原生缩放](../../tests/e2e/payroll225.spec.ts)

```sh
go test -tags=integration -timeout=18m -count=1 -v -run '^(TestPayrollTwoCalendarTrial225|TestPayrollTrialQuotesAndRecovery)$' ./internal/bootstrap
make smoke SMOKE_PROFILE=payroll-scope-final-037-a SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/payroll-history.spec.ts tests/e2e/access-management.spec.ts tests/e2e/payroll225.spec.ts --grep '多部门和准用计划|工资旧表单与逐份撤权|计薪归属授予|月中改组名后|工时和税费原件|两份任职同额'"
```

在汇合候选 `4c1673db8760282a9f14d7304a98cf834f6944d5`，下列 8 个 DB/API 根一次运行全部通过，连续结算覆盖已确认和待处理。另将部门及国家字段授予原件、基本工资代理到期、00058 原撤权、原 00059 管理账本和正式 109 故障矩阵定向复验。make check 和 git diff --check 通过。以 75ad6c99 为基线，make ci-preview 选中 9 个集成、16 个浏览器分片，make ci-ready 在此提交实际运行两个 DB 升级及十个浏览器前置，全部通过。实际渠道采用本地合成付款和过账。

```sh
go test -tags=integration -timeout=30m -count=1 -v -run '^(TestAnnualBonusToPayable|TestBasePayScopeAssignmentAndDelegation|TestContinuousSettlement226|TestDualPayerSeal226|TestPayrollProcessing226|TestPayrollTrialOrderedCorrections|TestPayrollSharedMapping225|TestPayrollCorrectionScope036)$' ./internal/bootstrap
go test -tags=integration -timeout=12m -count=1 -v -run '^(TestBasePayScopedProxyExpiresBeforeCommit|TestAccessManagementCountryNameFieldInOriginalGrants)$' ./internal/bootstrap
make check
git diff --check
make ci-preview
make ci-ready
```

切换前再次从两个用户原址核对旧书签并各自备份数据库、原 API/Web 和配置，恢复到新库后用正式 upgrader 升级和重跑。对账覆盖 332 张旧表，4627 原有 17,480 行、4631 原有 19,847 行。两份副本各只增加 5 条账本，两次原行快照均相等。依次更新两个持久 profile 到 `4c1673db8760282a9f14d7304a98cf834f6944d5`，API 构建摘要均为 `1e31b8568efe1790d437339f59c511ab83598014387cbb85f4db614cfd137e86`。两个实例的固定地址及归属检查通过。原库复核时各多出 5 条账本和 4 条认证审计，原行均可原样读取。返回书签再次产生正常的认证审计。仓外私有备份保留原程序与可恢复数据，由 A 在下一次更新或用户验收结束时复查。

| 用户原址及角色 | API / DB | 实际查回 |
| --- | --- | --- |
| [4627 · x03-manual-a](http://127.0.0.1:4627) 管理员 | 8627 / 54627 | 由原授权记录书签进入，原授权及所属账户仍相同，键盘返回可用。 |
| [4631 · x03-sample-031-a](http://127.0.0.1:4631) 管理员、036-both | 8631 / 54631 | 原授权书签、四月试算 733.33 元、六月 8,000.00 元与原 4,800.00 / 3,200.00 分摊均查回。 |

两个原址在更新前后用同一角色、原 URL 和完整业务结果比较，逐项相同。持久 Web、API 和 DB 始终按各自原 profile 留存。

两份在用库分别执行 004 系统目录 SQL。4627、4631 的 106 个完整列名及类型均逐行等于独立新装库，三份导出的 SHA-256 均为 `448e04df3912ace1fdb069dddf45ae73219ddd507120c623e052f1ada0b49117`。[新装库逐列目录](data/037-column-remediation/after-00089-00109.tsv)

在 `fcb4cf8536b3eadbaeafe462288b215f39a68c14` 补查原回执分页、授权到期与角色变更、00066 旧定向查询升级及初始化重送。工资侧核对同一付款主体更名前后的采用、跨入口日历、授予起日的主体用途、竞争归组、封存所用映射原修订、未计薪期间、个人津贴、出勤餐补及已保存的待遇。下列 11 个 DB/API 根全部实际运行并通过，合计 558.268 秒。

```sh
go test -tags=integration -count=1 -timeout=35m -v -run '^(TestAccessGrantWorkspacePagingAndOriginalReceipt|TestAccessDirectedGrantExpiryDenialAndRoleChanges|TestDirectedQueryUpgradeAndInitializerReplay|TestPayrollPayerPurposeAtGrantStart036|TestPayrollCalendarAcrossEntries036|TestPayrollEffectivePayerAndUnpaidPeriod036|TestPayrollSealedMappingSourceRevision|TestPayrollAllocationCompetition225|TestPayrollPersonalAllowances225|TestPayrollFromSavedAward|TestAttendanceMeal226)$' ./internal/bootstrap
```

## 5 主线增加 00093 后的逐列复核

主线 `13d652313d32636c2877066675d13bb580900749` 交付任职与占编规则 00093。在 `5a5ef02f0f838d7dd22904bd99cc91e14e4fb1ea` 保留该规则、工时和工资授权各自的结构检查，按两个方向升级同一份双岗历史结算库。两库都有 11 个任职段、13 份试算、336 次授予和原工时、税务各一份。[E 的原规则](410-assignment-policy-columns.md) · [首批税费与规则的跨库复核](037-statutory-original-columns.md#6-接入-00093-任职与占编规则)

| 开工时已有的 00088 以上版本 | 初次对账 | 两次正式升级的实际结果 |
| --- | --- | --- |
| 00089、00092、00101、00106–00109 | 370 表 3,382 行，106 个目录列 | 只增加 00093 一条账本，原行均保留原值。目录只退出 E 的 `staffing.assignment_policy_member.fact`。 |
| 00089、00093 | 325 表 3,159 行，129 个目录列 | 只增加 A 的六条账本。24 个退出列逐项等于 517 分配给 A 的 22 个基线和两个增项，新增列数为零。 |

两条路径和独立新装库均连续运行两次。三份完整目录逐字相同，共 105 列，SHA-256 为 `a9ec9a9b6fb6792f723df4a4c4b3864aa1c356d306bf64a2d76d6201e3e93547`。[汇合后的逐列目录](data/037-column-remediation/after-00089-00093-00109.tsv)

在汇合产品上，任职准入、已采用规则的删除、主体用途起日、工资原件回填、连续封存和履行五个 DB/API 根通过。双岗授权首次运行在初始化国家目录时遇到 SQLSTATE 57014，该次没有进入授权场景。单独重跑时，先撤权和先保存均得到预期结果，代理到期后新增试算与回执为零，但客户端未收到 HTTP 响应。该用例原设的代理期与浏览器客户端超时均为 10 秒。

`a810bd0ae0fcafa244a12fab9569b42519756e86` 将样本代理期设为 5 秒，继续以数据库保存的实际截止时刻放行业务锁，并单独报告传输错误。用原 HTTP 客户端连续运行两次，两次均在库中截止时刻之后放锁，返回 403，新增试算和批回执均为零。先保存均返回 200，新增两份试算和一份回执。两轮合计 164.673 秒。前一批的法律实体删除回执用例在 00093 汇合候选上按原超时独立复验，12.9 秒查回被删原件与接管资料，连同五个浏览器前置全部通过。[双岗并发用例](../../internal/bootstrap/payroll_attribution_integration_test.go) · [删除回执原测试](../../tests/e2e/delete-history-support.ts)

```sh
go test -tags=integration -v -count=1 -timeout=25m -run '^(TestHire400Readiness|TestAssignmentPolicy408DeleteAdoptedFirstRow|TestPayrollScopeColumnRecovery037|TestPayrollAttribution036|TestContinuousSettlement226|TestPayrollPayerPurposeAtGrantStart036)$' ./internal/bootstrap
go test -tags=integration -v -count=2 -timeout=20m -run '^TestPayrollAttribution036$' ./internal/bootstrap
```

复查任职规则对工资浏览器入口的影响时，下列 9 个用例全部实际通过。除 5 个共用前置外，另查回工时与税费修订、同额不同任职的到账与凭证行，并在 1440×900 和原生 200% 各办理一次归属授予、跨页取消与单岗试算。

```sh
make smoke SMOKE_PROFILE=joined-payroll-e93-037-a SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/payroll-history.spec.ts tests/e2e/payroll225.spec.ts --grep '工时和税费原件|两份任职同额|计薪归属授予'"
```

切换前从旧书签读回原件，各自保留原构建、配置和数据库，并从两份备份独立恢复。4627 的 370 张表原有 17,514 行，4631 的 370 张表原有 20,109 行。恢复库连续两次运行正式 upgrader，只增加 00093 一条账本，所有旧行均保留原值。

两个固定环境实际更新至 `e067e23b3932c6dbf2e57419662a6c4861386af0`，API 构建摘要均为 `c577110d0a05a6559dd6d822cc22b75b2d536a1ba9be7b314323e4fa11ecba49`。各原库查回全部旧行，各增加一条账本和四条登录审计。两处系统目录均与本节 105 列目录完整相同。原用户和原书签复查了授权记录、四月 733.33 元、六月 8,000.00 元和 4,800.00 / 3,200.00 元分摊，结果与更新前逐项相同。A 继续维护 Web/API/DB 三端，下一次更新或用户验收结束时复查。[4627 · x03-manual-a，API 8627、DB 54627](http://127.0.0.1:4627) · [4631 · x03-sample-031-a，API 8631、DB 54631](http://127.0.0.1:4631)

## 6 法律实体用途迁移与工资原采用

B 的 00094 随 PR #84 进入主线 `fb3df251b92df62951724e4992fae825471a325a`。支付主体的用途及绑定按来源修订逐行保存。工资组和税费确认仍各自持有当时采用的实体、用途和声明。受评产品为 `7af5cce4acaf2d4f17484b53e8f8039ed83c81ef`。逐项核对原用途行、工资历史采用、带缺号账本、共享准入和 517 登记。运行时同时核对 A、B 两方的具名结构和原件保护，升级器保留 B 既有的完整 00088 基线要求。[B 源域证据](145-field-migration.md) · [工资组采用合同](../specs/m10/221-award-delivery-adoption.md#pay-groups)

两份双岗旧库各有 11 行法律实体用途成员、11 行任职段、13 份试算和 336 次授予。自 A 先前的 105 列旧库升级，370 张旧表 3,383 行均保留原值，只增加 00094 一条账本，目录只退出 `organization.legal_purpose_member.fact`。自主线 00089、00093、00094 的 128 列旧库升级，325 张旧表 3,160 行均保留原值，只增加 A 的六条账本。实库退出的 24 个完整列名逐项等于 517 的 A 行，其中 2 个为另列增项。两库均在同库重跑，新装后也重跑。三条路径的 104 列导出一致，SHA-256 为 `e8b886dca0529fa7ede735a53a6a43f870c374c36c89f6139f2e474cffc833ad`，新增列数为零。[104 列逐项导出](data/037-column-remediation/after-00089-00093-00094-00109.tsv) · [A 的 24 行](../archive/plans/517-jsonb-column-remediation.md#column-register)

税费先行候选在 F 的工时与 E 的任职规则主线分别有实库对账和远端运行。B 的用途主线进入时，另两组的逐列实施和验收均已完成。六笔独立迁移在原 PR #85 联验后交付，迁移账本、首败、受测版本和各字段的计数按原批次留存。[税费](037-statutory-original-columns.md) · [付款与成本](037-fulfillment-original-columns.md) · [交付 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/85)

与本轮主线逐行核对 517，历史总表保留 133 个完整列名。00087 已完成的人员证件属性与签发国家采用两列另列历史，本轮分工为 129 个基线列及两个增项。A 修改本次分工中的 24 行，其余 107 行及两条早期历史行均与主线逐字相同。登记表中除 037 正文和三份 037 验证记录外的内容也与主线相同。

在本节受评产品上，六个 PostgreSQL DB/API 根全部实际通过，合计 420.006 秒。源域范围包含确切来源、同一修订在不同来源中的成员和顺序。消费域验证授予起日的主体用途、更名前后的原采用、未计薪期间、跨组撤权后的更正读取、连续封存履行和税费原命令重送。

```sh
go test -tags=integration -timeout=25m -count=1 -v -run '^(TestLegalPurposeMemberColumnsPreserveSources|TestPayrollPayerPurposeAtGrantStart036|TestPayrollEffectivePayerAndUnpaidPeriod036|TestContinuousSettlement226|TestStatutoryOriginalsRetryAndPermissions|TestPayrollCorrectionScope036)$' ./internal/bootstrap
```

正常菜单的 11 个浏览器用例全部实际通过。五个企业维护前置之外，法律实体删除回执分别查回被删原件和接管资料，管理员与查询者验证用途撤权后的返回，工资原书签查回工时、税费、付款和成本的修订及明细。桌面 1440×900 和原生 200% 均完成计薪归属授予、取消和单岗试算。

```sh
make smoke SMOKE_PROFILE=purpose-payroll-b94-037-a SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/legal-entity206.spec.ts tests/e2e/payroll225.spec.ts tests/e2e/payroll-history.spec.ts --grep '516 法律实体、职务和职级|408 法律实体删除回执分别打开|工时和税费原件|两份任职同额|计薪归属授予'"
```

从两处原址复查后分别备份原程序、配置与实库。两份备份在独立库恢复后连续两次运行正式 upgrader，分别逐行复核 370 张业务和审计表。4627 原有 17,521 行，4631 原有 20,118 行，两份恢复库只增加 00094 一条账本。更新两个原址到 `18949941cba12386eec3af61825686efeae997d2` 后，API 构建摘要同为 `fb09cb4522144948077519445d6271bf139355bf5bae0c738b6aea4aff7b4d86`。原库均保留全部旧行，各增加一条账本、四条登录审计，两份系统目录均与 104 列新装库逐字相同。

管理员从原授权书签查回所属账户。036-both 从原试算号查回四月 733.33 元、六月 8,000.00 元及两组 4,800.00 / 3,200.00 元。更新前后原书签结果逐项相同。A 负责在下一次更新或用户验收结束时复查两份持久环境及其仓外恢复资料。[4627 · x03-manual-a，API 8627、DB 54627](http://127.0.0.1:4627) · [4631 · x03-sample-031-a，API 8631、DB 54631](http://127.0.0.1:4631)

## 7 并发办理的授权读取

候选 `7c7174bbe345dcf772f465784bf9856c6c62fcce` 在 `fb3df251b92df62951724e4992fae825471a325a` 上通过静态检查、旧库与浏览器前置及 16 个浏览器分片。9 个集成分片中 3 个成功、4 个失败，另有 2 个被取消。部门并发读取有请求未能及时进入 12 个事务槽，复制授予后的部门更正预览得到 503，20 名职务目录读者并发办理时导航超时。独立叶节点写入、等待锁时授权到期和固定截止的会话也有首败。部分分片随后到达 Go 包的 20 分钟时限。原分片记录保留，后续复验沿用原业务时限和锁顺序。[首次远端运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47480042150)

在本机用同一组正常 HTTP 请求复现部门并发和部门预览问题，职务并发当次通过。主线原程序对照的三个用例均通过。在刚使用正常办理入口复制授权的 PostgreSQL 18.6 库中，管理员和得到同样授权的经办人各返回 222 条。执行计划显示同一组角色版本被重复扫描 222 次。在其中一次执行中，经办人读取为 175.76 毫秒，函数内对同一组版本作关联后为 7.75 毫秒。此项为同一输入的单次查询测量，完整请求的并发验收另计。

`720ea379ec59353d3c4c621c3729e806f3c8cd64` 随 00111 交付。按主体取回授权的操作继续使用同一条 SQL 在事务中按序锁住角色、范围和字段版本，Go 根据锁到的实际值、时刻及原授权判断。限定查询计划的设置只在该调用内生效。管理页展示原授予的起日类型时直接取原命令的具名布尔字段。逐项复核两份升级库中的 4 个主体、3 类范围、343 行授权投影，其中 10 行含计薪归属。用原查询逐行双向相减，两份资料的新增和缺失均为零，分别传入无对应授权的实例和主体组合，结果均为空。以实际应用角色分别在两组相反的事务设置下调用，返回后的设置均与进入前相等。[00111](../../db/migrations/00111_access_subject_grant_read.sql) · [当前授权查询](../../db/queries/access/queries.sql) · [原授予的读取](../../internal/contexts/access/infra/postgres/management_reads.go)

在 A 先行 00109 的 104 列旧库，370 表 3,384 行原值全部保留，只增加一条账本。在含 00094 的主线 128 列旧库，325 表 3,160 行全部保留，只增加 A 的七条账本。两个老库和独立新装库均两次执行正式 upgrader，结果目录仍为同一份 104 列。00111 只增加授权读取入口，退出的完整列仍是 A 的 22 个基线列和 2 个增项。[004 目录](data/037-column-remediation/after-00089-00093-00094-00109.tsv)

修复提交上实跑 16 个 DB/API 根。首组在两个包分别通过 6 和 3 个，耗时 162.255 秒和 50.800 秒。部门 20 个独立会话经 12 条连接处理，两次 SQL 锁等待和一次连接池等待被取消，另外 17 次读取成功，随后写入在 315 毫秒内恢复。第二组 7 个根通过，耗时 176.986 秒，覆盖其余首败、原 00058 和原 00059 升级、范围原件损坏及准入。删除 00111 账本或移走读取函数的两个反例均拒绝业务接入和迁移。两组合计复验了旧远端日志中实际失败的全部 11 个测试根。[并发边界](../../internal/bootstrap/department_capacity_saturation_integration_test.go) · [授权到期](../../internal/bootstrap/access027_integration_test.go) · [旧账本与损坏反例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

```sh
go test -tags=integration -timeout=22m -count=1 -v -p=1 -run '^(TestDepartmentCapacitySaturationCancellationAndRecovery|TestStaffing307HTTPAdmissionIdentityAndConcurrentReads|TestDepartmentPreview133ScopedFactsAndReverseQualification|TestAccess027AssignmentOrderAndExpiry|TestDepartmentIndependentLeafWritesProtectNewIncomingEdge|TestDepartmentReadProjectionCurrentScopeWithoutPersistentDecisions|TestDepartmentV07GuardBudgetWithoutDatabaseLockTimer|TestT07SessionTouchDoesNotExtendAbsoluteExpiry|TestPayrollAttribution036)$' ./internal/bootstrap ./tests/integration
go test -tags=integration -timeout=25m -count=1 -v -run '^(TestIndependentTL207RealSubmissionLockTimeout|TestStaffing307FamilyWriteRaces|TestStaffing309EnterpriseBothLockOrders|TestPayrollScopeColumnRecovery037|TestAccessManagementUpgradeRetainsRevokedAssignments|TestAccessManagementUpgradeFromOriginal59|TestT07ExactCurrentMigrationSetAdmission)$' ./internal/bootstrap
```


在 00111 实施构建所属的源树上，另有 13 个浏览器用例实际通过。5 个企业前置和 8 个业务用例覆盖逐份授予、先撤权、先保存、仅撤代理、同额任职两笔付款、两种缩放的归属授予及职务桌面操作。固定前端启动记录为 `52f515b786c98d1e187542907bb9f994a155bc45`，与修复提交之间为验证文档变更。

```sh
make smoke SMOKE_PROFILE=subject-read-037-111-a SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/access-management.spec.ts tests/e2e/payroll225.spec.ts tests/e2e/payroll-history.spec.ts tests/e2e/staffing307.spec.ts --grep '多部门和准用计划|工资旧表单与逐份撤权|计薪归属授予|两份任职同额|Staffing307 admin 双对象桌面布局及取消'"
```

## 8 职务系列、职类与工资办理的最终汇合

受评主线 `d1ff9bc51f8ba125b8537df94f93069d675d0814` 已含 B 的 00099。A 汇合产品为 `ec0d943030a1c2c51cd6bad5cd41d109764aafbc`。第一轮核对职务来源、修订、原顺序、归属与当前权限。第二轮复查正式账本、存储准入、职务与授权读写、sqlc 产物和 517 的其他分工行。保留 B 的独立已交付账本及 A 的 00111 对 00109 的依赖。517 的 109 条其他现行及历史行与该主线逐字相同，登记表除 037 与三份 037 验证外逐项相等。[B 的原件与合并](https://github.com/jacksonlee411/CHNHCM-P/pull/92) · [本次准入](../../internal/bootstrap/runtime.go)

第三轮按同一份双岗合成库分别建立已交付账本，两条路径及新装库均由正式 upgrader 连续执行两次。A 先行 00111 的 104 列旧库有 370 表、3,385 行，补入 00099 后增加一条账本，退出 B 的 18 列。主线的 110 列旧库有 327 表、3,163 行，补入 A 的七条账本后退出 A 的 24 列，新增物理 JSON 列为零。三库的 86 列目录逐字相同，SHA-256 为 `5484742b4272c1a3b84498545949a84ec4e059931b105eae575fa2a56eb6480a`。两份旧库均逐行核回全部原值。两条路线的 343 行逐份授权分别与既有读取结果相等。[最新主线开工目录](data/037-column-remediation/after-00089-00093-00094-00099.tsv) · [汇合及新装目录](data/037-column-remediation/after-00089-00093-00094-00099-00111.tsv)

在本轮产品上，6 个 DB/API 根实际通过。职务系列及职类按原成员、修订和顺序核对，未知形态触发事务回滚，再复验并发写入与导航。按授予起日的支付主体用途、工资双日历试算、部门获权后的预览均通过。两个包分别耗时 168.403 秒和 21.018 秒。

```sh
go test -tags=integration -timeout=25m -count=1 -v -p=1 -run '^(TestClassificationColumnsUpgradeAndRollback|TestStaffing307HTTPAdmissionIdentityAndConcurrentReads|TestStaffing307FamilyWriteRaces|TestPayrollTwoCalendarTrial225|TestPayrollPayerPurposeAtGrantStart036|TestDepartmentPreview133ScopedFactsAndReverseQualification)$' ./internal/bootstrap ./tests/integration
```

本轮正常菜单浏览器共 12 个用例实际通过，包含 5 个企业前置。办理人从菜单创建系列和职务、更正系列记录并取消草稿，查询者核对只读及直接新建拒绝。工资按同额任职查回原付款、成本及分摊，两种缩放下分别完成计薪归属授予、跨页取消及试算。两个产品阶段的临时浏览器库已按各自 profile 回收。

```sh
make smoke SMOKE_PROFILE=classification-subject-037-a SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/staffing307.spec.ts tests/e2e/payroll225.spec.ts tests/e2e/payroll-history.spec.ts --grep '正常菜单完整创建职务系列和职务|系列记录维护及取消草稿|查询者正常菜单只读及直接新建拒绝|两份任职同额|计薪归属授予'"
```

两个固定原址的旧构建、配置和实库已分别保留在仓外并实际恢复。各 370 张表原有的 17,528 行及 20,127 行全部保留，恢复副本连续升级两次后各只增加 00099 和 00111 两条账本。按原身份逐行比较读权限，4627 的 6 个主体共 170 行，4631 的 9 个主体共 339 行，其中 7 行含计薪归属，增减均为零。两个原址均更新到 `ec0d943030a1c2c51cd6bad5cd41d109764aafbc`，API 构建摘要同为 `8ed51b7c23fecb0b15ce3eeddc7ffdf55f7c44d0799e50d476947f9d599ee5a7`。管理员重开原授权书签，036-both 重开原试算号。四月 733.33 元、六月 8,000.00 元与 4,800.00 / 3,200.00 元两行分摊均与更新前相等。[4627 · x03-manual-a，API 8627、DB 54627](http://127.0.0.1:4627) · [4631 · x03-sample-031-a，API 8631、DB 54631](http://127.0.0.1:4631)

第四轮在固定分支核对本次受测产品与主线的完整祖先、两个共享冲突、准入依赖和所有 sqlc 生成物。A 对其他 109 条登记的比对及已发布迁移的差异检查通过。本地 `make check`、`git diff --check` 通过。最终文档提交的 head、base、CI 选择、逐片终态、合并提交及主线等价检查由同一 PR 保留。[交付 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/85)

## 9 定薪双会话与历史任职返回

全量候选 `f1d18dccb0de06edf1c94989af0f6f7ad7d0bdc2` 的 9 个 DB/API 分片通过 8 个，16 个浏览器分片通过 15 个。第 6 个 DB/API 分片在先撤权、先保存和仅代理三种顺序中均观察到第二连接等待守卫，之后保存或原号重送超过原有 10 秒 HTTP 时限。浏览器第 6 分片在 1440×540 返回当前职务信息后选择 4 月 8 日，5 秒后页面仍选中 4 月 6 日。质量检查、旧库及浏览器前置成功。[定薪首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47486766971/job/145573401021) · [任职页面首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47486766971/job/145573401174)

第一轮用同一份定薪核定、同一人两份授予和原修订界定预期。先撤权后保存应拒绝，既有工资修订、采用及成功回执数均不变。先保存后撤权应返回原提交的 8,500.00 元，撤权后的新提交和越权字段按当前权限裁剪。返回当前任职后，经办人还可以选择另一业务日，从 4 月 6 日的实际履职回到 4 月 8 日本岗占编。

第二轮检查 [X03 逐份定向授权](../../internal/contexts/access/infra/postgres/query_grants.go) 的原版本锁、逐人办理目标、全部有效期间、可读写字段和有序工资范围。旧语句在新恢复、尚无统计信息的双会话样本库中取出同一主体 10 行，定制和通用计划分别耗时 2,556.898 和 2,465.336 毫秒。修复 `16ab429b78664281145f9c043ad9c2d4354bc7f1` 先取该主体的有效期绑定和授权目标，再按角色展开动作，同一组分别为 15.474 和 14.537 毫秒。定制计划命中缓存页从 2,675,548 降至 11,924。分别在定薪和工资旧样本的全部 4 个主体上按整行执行双向 EXCEPT ALL，共 31 行及 53 行，相差均为零。保持原有先锁版本后读取的次序，沿用原客户时限。[定薪双会话原断言](../../internal/bootstrap/base_pay_scope_integration_test.go)

第三轮在原候选的独立库用同一 10 秒客户端复测，3 个顺序通过，整项 114.783 秒。对修复产品连续实跑两次，6 次双连接均观测到数据库实际阻塞，恢复后逐笔核定、成功回执、拒绝结果与合同一致。另 8 个实库根覆盖目录、到期、岗位归属变化、原计划结束及核定回执，全部通过，合计 425.705 秒。

```sh
go test -tags=integration -timeout=14m -count=2 -v -run '^TestBasePayScopeTwoSessions$' ./internal/bootstrap
go test -tags=integration -timeout=30m -count=1 -v -run '^(TestAccessDirectedGrantExpiryDenialAndRoleChanges|TestDirectedIdentityCandidatePages|TestBasePayScopeAssignmentAndDelegation|TestBasePayScopedProxyExpiresBeforeCommit|TestHistoricalBasePayUsesCurrentDepartment|TestBasePayScopeOriginalPlanEnds|TestBasePayScopeTransferAndRehire|TestCompensationAssignmentBasePayThroughHTTP)$' ./internal/bootstrap
```

任职短屏从历史返回时，原件响应晚于经办人将焦点移到 4 月 8 日。旧页面在原件到达后重新把焦点移回 4 月 6 日的办理按钮。保持原服务返回内容，仅控制实际原件响应的先后，在短屏先聚焦 4 月 8 日再放行响应，先前取得的焦点随即丢失。按原测场景复跑两遍，两次均命中同一断言，另一次单独复跑也命中。旧页的原生 200% 在一次运行中未能看到本次门店派令。三次首败及原生 200% 记录均保留。修复 `48605b8991efa995afc0ad7424e0ca39066df226` 在当前办理按钮出现时恢复焦点。经办人已经选中其他控件时保留该选择。当前权限拒绝历史原件时仍按原对象处理。[返回与权限读取](../../apps/web/src/features/hire/JobInformation.tsx) · [短屏与键盘复测](../../tests/e2e/first-hire.spec.ts)

接入下节的岗位主线后，另以 `go test -tags=integration -timeout=15m -count=1 -v -run '^TestT07ExactCurrentMigrationSetAdmission$' ./internal/bootstrap` 实测 82 个准入异常，全部通过。覆盖授权读取函数与账本单边缺失、岗位原提交字段缺失、未知版本和账本空洞。每个异常均验证业务连接拒绝准入，恢复形态后再校验既有业务记录。[实际准入反例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

修复后的任职办理、地点原笔、兼岗授权来源及拒读回退按上述实际入口连续两轮，连同 5 个共享前置共 17 例全过。定薪、部门任职查询、逐份撤权和工资试算另有 14 个浏览器用例通过。固定样本恢复副本上，手工环境 6 个主体的 2 行、示例环境 9 个主体的 64 行定向授权也逐行双向相等。下轮合并候选继续验证这些读方。

```sh
make smoke SMOKE_PROFILE=scope037-current-return SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/first-hire.spec.ts --grep '满编门店的三天实况补录|职务信息地点更改与原笔纠错|从兼岗打开关系转正的获权任职来源并返回原岗' --repeat-each=2"
make smoke SMOKE_PROFILE=scope037-directed-browser SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/compensation217.spec.ts tests/e2e/access-management.spec.ts tests/e2e/payroll225.spec.ts --grep '工资旧表单与逐份撤权|按部门授予任职查询|多部门和准用计划|实际任职年薪|混合单位办理|计薪归属授予'"
```

## 10 岗位与汇报层级主线的交付复核

受评主线 `bcd0bf85e04bf145580d8565d7ac21e5b360a19a` 含 E 的岗位、职务及汇报层级 00098、00105、00110。受测产品 `b4ee07ca89fb2004f3c6e66f52554b2089d16253` 同时包含上述定薪及原件返回修复。方案审查覆盖岗位原标识、职务修订的原顺序、汇报树原节点及任职工资的当下读取权限。实施审查对照两侧 SQL、生成模型、存储准入及相关读写，保留 E 的已发布账本、岗位原英文名和按来源的提交资料。A 的 00111 要求先有 00109。517 中其余 109 条现行或历史登记与本次主线逐字相同，治理登记的其他项目和证据逐项相等。[E 的原始交付](https://github.com/jacksonlee411/CHNHCM-P/pull/91) · [存储校验](../../internal/bootstrap/runtime.go)

正式 upgrader 在新库、主线旧库、A 旧库各运行两次。E 主线的 89 列退至 65 列，仅退出 A 的 24 列。A 原来的 86 列退至 65 列，仅退出 E 的 21 列。两个路径均未新增 JSON 物理列。E 旧库逐行核对 331 张表，A 旧库逐行核对 372 张表，两路分别只增加 7 条和 3 条账本。新库与两份旧库最终目录逐字相同，SHA-256 为 `0699e823698a7dd85ef50faa4300f40221bcb9641ca5c52b74fe5a0759448629`。[主线旧库实查](data/037-column-remediation/after-00089-00093-00094-00098-00099-00105-00110.tsv) · [升级与新装目录](data/037-column-remediation/after-00089-00093-00094-00098-00099-00105-00110-00111.tsv)

正常入口实跑 7 个 DB/API 根，覆盖汇报树历史成员与回滚、职务和岗位原采用、双岗计薪、定薪两会话及定向授权到期。14 个浏览器用例通过，包含 5 个企业前置、管理员及查询者的岗位和汇报层级、三天履职的短屏及原生 200%、工资归属及原试算。付款与成本仍使用仓内合成履行渠道。

```sh
go test -tags=integration -timeout=35m -count=1 -v -run '^(TestStaffing312HierarchyColumnUpgrade|TestStaffing312OriginalPositionMembersUpgrade|TestStaffing307PairAndExactAdoption|TestStaffing312Hierarchy|TestPayrollCorrectionScope036|TestBasePayScopeTwoSessions|TestAccessDirectedGrantExpiryDenialAndRoleChanges)$' ./internal/bootstrap
make smoke SMOKE_PROFILE=position-pay-authority-037-a SMOKE_FIXED_WEB=1 "SMOKE_ARGS=tests/e2e/staffing312.spec.ts tests/e2e/staffing312-hierarchy.spec.ts tests/e2e/first-hire.spec.ts tests/e2e/payroll225.spec.ts --grep '岗位维护与历史|管理汇报日期与版本|满编门店的三天实况补录|计薪归属授予'"
```

两处用户原址的旧程序、配置与 PostgreSQL 备份已分别恢复到独立数据库。每份旧库核对 372 张表，原有 17,539 行和 20,141 行全部保留。更新到 `b4ee07ca89fb2004f3c6e66f52554b2089d16253` 后，两处 API 摘要均为 `f855132ff6bf53993c7156f759ff6f3f746dae5809514b66b429ace6d6acf599`，目录均与 65 列新装库相同。管理员查回原账户授予，036-both 查回四月 733.33 元、六月 8,000.00 元及各次 4,800.00 / 3,200.00 元分摊，原书签结果逐项相等。[手工环境 4627，API 8627、DB 54627](http://127.0.0.1:4627) · [示例环境 4631，API 8631、DB 54631](http://127.0.0.1:4631)

第四轮在同一固定分支再次检查主线祖先、共享文件和其他分工行，重跑 make check、git diff --check。最终文档提交的 make ci-preview 和 make ci-ready、远端分片、合并提交及主线检查保存在同一 PR。[合并与 CI 证据](https://github.com/jacksonlee411/CHNHCM-P/pull/85)
