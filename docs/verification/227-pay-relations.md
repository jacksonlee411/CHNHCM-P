# CHNHCM-227 薪标、计划、工资原件、待遇及奖金二十列实测

本页受测产品为 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90`。调薪五列已单列实测。这一批检查余下 20 个完整物理列，分别涉及 00096、00102、00103。四份 TSV 均使用 004 第 2 节系统目录 SQL 从真实 PostgreSQL 导出。[调薪独立记录](227-raise-relations.md) · [开工清单](../archive/plans/227-compensation-relations.md#column-design) · [系统目录 SQL](004-jsonb-column-review.md#2-如何复查物理列)

## 1 逐列结果

从开工前留存的工资、奖金和调薪交付转储分别恢复独立副本，盘点 25 列的 419 个结构路径。三个样本分别有 208、58、77 条列值，包含受控的后继授予。观察到 66 个显式 JSON 空值、94 个空数组、0 个空对象，另有 48 个字段路径在部分同类父对象缺失。结构表列出每个路径的对象、数组、字符串、数值、布尔、显式空值及空集合数量。缺失次数以实际存在的直接父对象为分母，拨付号映射只列值类型。异常额外键、悬空原引用及事务回滚见第 2、3 节。[旧键、类型和缺失计数](data/227-compensation-relations/stored-shape-profile.tsv)

表中两个行数分别来自工资旧库和奖金旧库的独立恢复副本。对每个旧键比较整个业务值，数组保留成员和次序，数值保留原计量，办理人字段区分空值与缺失。奖金后继授予另在完整恢复副本按旧模型加入一份有前序的真实结构样本，其金额比前序多 123 分。全量摘要只存业务键和内容的 SHA-256 及行数。[逐列摘要](data/227-compensation-relations/keyed-comparison.json)

| 完整列名 | 公共迁移 | 工资旧库行数 | 奖金旧库行数 | 对账键 |
| --- | --- | ---: | ---: | --- |
| <a id="compensation-grade-rate-outbox-event"></a>`compensation.grade_rate_outbox.event` | 00096 | 10 | 3 | `instance_id`、`rate_id`、`version` |
| <a id="compensation-grade-rate-version-operator"></a>`compensation.grade_rate_version.operator` | 00096 | 10 | 3 | `instance_id`、`rate_id`、`id` |
| <a id="compensation-grade-rate-revision-fact"></a>`compensation.grade_rate_revision.fact` | 00096 | 10 | 3 | `instance_id`、`rate_id`、`record_id`、`revision` |
| <a id="compensation-grade-rate-receipt-result"></a>`compensation.grade_rate_receipt.result` | 00096 | 11 | 3 | `instance_id`、`subject_id`、`submission_id` |
| <a id="compensation-plan-outbox-event"></a>`compensation.plan_outbox.event` | 00096 | 18 | 3 | `instance_id`、`plan_id`、`version` |
| <a id="compensation-plan-version-operator"></a>`compensation.plan_version.operator` | 00096 | 18 | 3 | `instance_id`、`plan_id`、`id` |
| <a id="compensation-plan-revision-fact"></a>`compensation.plan_revision.fact` | 00096 | 18 | 3 | `instance_id`、`plan_id`、`record_id`、`revision` |
| <a id="compensation-plan-receipt-result"></a>`compensation.plan_receipt.result` | 00096 | 18 | 3 | `instance_id`、`subject_id`、`submission_id` |
| <a id="configuration-plan-scope-version-policy"></a>`configuration.plan_scope_version.policy` | 00096 | 13 | 3 | `instance_id`、`enterprise_id`、`plan_id`、`version` |
| <a id="configuration-plan-recommendation-revision-entries"></a>`configuration.plan_recommendation_revision.entries` | 00096 | 1 | 0 | `instance_id`、`enterprise_id`、`revision` |
| <a id="compensation-award-revision-adoption"></a>`compensation.award_revision.adoption` | 00102 | 22 | 3 | `instance_id`、`award_id`、`revision` |
| <a id="compensation-award-comparison-operator-snapshot"></a>`compensation.award_comparison.operator_snapshot` | 00102 | 17 | 3 | `instance_id`、`assignment_id`、`award_id`、`revision` |
| <a id="compensation-award-delivery-envelope"></a>`compensation.award_delivery.envelope` | 00102 | 21 | 3 | `instance_id`、`assignment_id`、`purpose`、`version` |
| <a id="compensation-allowance-revision-fact"></a>`compensation.allowance_revision.fact` | 00102 | 10 | 0 | `instance_id`、`id` |
| <a id="compensation-allowance-outbox-envelope"></a>`compensation.allowance_outbox.envelope` | 00102 | 11 | 0 | `instance_id`、`source_id`、`version` |
| <a id="compensation-bonus-cycle-policy"></a>`compensation.bonus_cycle.policy` | 00103 | 0 | 2 | `instance_id`、`id` |
| <a id="compensation-bonus-roster-basis"></a>`compensation.bonus_roster.basis` | 00103 | 0 | 7 | `instance_id`、`line_id`、`version` |
| <a id="compensation-bonus-grant-fact"></a>`compensation.bonus_grant.fact` | 00103 | 0 | 2 | `instance_id`、`id` |
| <a id="compensation-bonus-grant-revision-fact"></a>`compensation.bonus_grant_revision.fact` | 00103 | 0 | 1 | `instance_id`、`id` |
| <a id="compensation-bonus-receipt-fact"></a>`compensation.bonus_receipt.fact` | 00103 | 0 | 10 | `instance_id`、`subject_id`、`request_id` |

在单独保留的 00001—00088 加 00090 账本上，00090 的 126 列经 00096 减为 116 列，00102 后为 111 列，00103 后为 106 列。每段差集逐一对应本表所属迁移，新增为 0。工资旧库独立对比了 35 条计划构成和 15 个待遇下发段。奖金旧库另核对了 6 条构成、7 个资格任职和 36 条逐月服务依据。[00090 目录](data/227-compensation-relations/after-00090.tsv) · [00096 目录](data/227-compensation-relations/after-00096.tsv) · [00102 目录](data/227-compensation-relations/after-00102.tsv) · [00103 目录](data/227-compensation-relations/after-00103.tsv)

## 2 方案与迁移复审

- 00096 将薪标、薪酬计划、原办理人及回执、范围版、推荐版改由各自的具名记录保存。每个计划构成、映射的薪标及基数成员都以自身修订和在父记录中的序位定位。薪标与计划的事件按各自 Outbox 所指的不可变版本读回，记录号从该版本取。推荐按日视图沿用删除及更正日规则。不同范围可以采用同一组来源修订，各自保有成员、排除标志及当时顺序。
- 00102 在核定修订保存当时的任职、制度、计量、采用和各条津贴／目标。按原下发号和前驱取回当时的原始报价、有效报价及各自的计算步骤。个人待遇的原决定、逐个下发版、有效段及其计算步骤均按准确父记录存储。工资按任职和实际期间读取下发段。旧薪资 00061 库实际出现的数值 `originalBand` 有独立金额列。历史比较仍可区分当时没有工资的一侧和旧库没有比较记录。历史办理人的展示名、登录名保留缺失与显式空值。
- 00103 将奖金周期政策和各版名单的任职、匹配组、逐月服务依据按各自序号落行。初次授予沿用原号，后继授予按原号、后继版、名单和分配版关联。工资端的既有采用仍由工资域保存。办理回执仍在原主体和原请求号下核对摘要及现权。
- 复审发现仅凭写入事务号限制追加，在逻辑恢复后的数据库中不能独立证明明细完整。最终设计由不可变父记录保存各类成员数量，子键限制序位，事务提交时核对实有成员。所有序位已占满的版本不能再追加，缺少成员的事务也不能提交。实库专项分别试验这两种错误。
- 对照执行差异发现两项基本工资授权测试仍直接读取旧采用列，一项需要比较两版完整原采用，另一项需要计数原回执所对应的计划。保留原断言含义，分别改读重建的原件和具名计划 ID。旧薪资 00061 测试继续逐字段比原数据、原收据及迁移账本，原业务时间仍按持久值核对。

### 2.1 来源与消费合同

F 的任职向 M09 提供 `assignmentId` 和 `assignmentSource`，同时提供当版部门、职务和职级采用。调薪冻结原基薪修订与任职来源，奖金名单则按任职单独保存普查日、资格日及服务月的来源。后补任职沿用原工作表行引用，旧工资和原授予按其已采用的修订查回。工时工作量的期间和来源由 F 经公开端口进入工资试算。[任职公开端口](../../internal/contexts/staffing/public/pay_assignment.go) · [封存后调薪](../../internal/bootstrap/raise_payroll_integration_test.go)

C 向 A 工资域提供 `deliveryId`、`version`、`predecessor`、`purpose`、任职、原核定号及修订。待遇流另有 `sourceId` 和自己的有序有效段。A 可按原流补拉和按修订查回原采用，金额仍使用该版原报价。奖金下游使用 `grantId`、`revisionId`、`version` 和承接任职，撤回和改派后第一版仍可查。通过工资试算、原件比较及封存办理核对上述引用。[公开下发合同](../../internal/contexts/compensation/public/delivery.go) · [工资按序采用](../../internal/bootstrap/payroll_trial_integration_test.go) · [奖金后继与回执](../../internal/bootstrap/annual_bonus_revision_integration_test.go)

第二轮实跑还发现工资乱序更正用例直接从已退出的 `award_delivery.envelope` 拷贝源事件，PostgreSQL 在构造反例时返回 42703。用例现在通过源域新投影取得同一个下发号、版号和前驱，再只修改独立传输副本的报价。原用例仍要求源报价 13,000.00 元与同号副本的 13,001.00 元触发 409，并复查工资采用游标和已入账原件。[工资推送冲突用例](../../internal/bootstrap/payroll_trial_integration_test.go)


旧调薪库还有一种单独的失败形态。工作表行冻结的核定号和修订可以是合法 UUID，却已经找不到对应原件。同一旧库的回执也可能指向缺失周期。针对这两个坏行，首测只得到第一处外键错误。正式 upgrader 现在保留已经装入固定库的 00090 SQL 原件，在该迁移的同一事务内按源表和完整引用统计。反例报告 `compensation.raise_line.basis=1`、`compensation.raise_receipt.fact=1`，符合预期。原表与账本保留，修复两个控制样本后同库升级并重跑通过。[调薪迁移与原引用诊断](../../internal/bootstrap/raise_relations_migration.go) · [两种原引用的回滚复验](../../internal/bootstrap/raise_relation_upgrade_integration_test.go)

容量用例的首次八会话按日读取使用已退出的薪标维护查询参数，返回 HTTP 400。改用 `/on-date?businessAt=` 后又发现，旧断言假定派生年度目标与输入薪标映射的展示序一致。当前合同按职级核算目标，原薪标映射则保留保存时的项目和顺序。用例分别按原职级、原薪标和对应职级的分值核对，在每个会话另查历史修订，并在重启前后核六个年段及原回执。[并发、重启及逐职级目标](../../internal/bootstrap/compensation_capacity_integration_test.go)

## 3 迁移和旧库复演

用仓内正式 upgrader 从完整旧备份建立独立 PostgreSQL 18.6 副本，工资副本有 1—78 的原账本，奖金副本有 1—79 加 83、84、85。三次独立反例分别给 18 个计划修订、10 个待遇修订和 2 个奖金周期加入未知键。三次都得到完整物理列名和准确的行数，当次迁移未记账、旧键与原数据仍在。修复控制样本后在同一个库连续运行两次 upgrader，按本表逐行核对 208 和 58 份原件。各次迁移独立提交，其他已成功的迁移继续保留。

专项 DB/API 用例以相同的目标原修订组成两个相反次序的范围版，并对同一对象增加空数组、显式 NULL 和缺失成员的旧样本。带未知字段的范围版使整笔迁移回滚。修复后连续两次升级，逐版按原次序核对对象、来源、记录和修订。再向历史版本追加明细，数据库拒绝。创建承诺一个成员而未插入明细的新版本，同一事务回滚。[专项升级用例](../../internal/bootstrap/compensation_relations_upgrade_integration_test.go)

## 4 实库业务入口与独立预期

| 业务入口和命中的 Go 用例 | 核对的当时结果 |
| --- | --- |
| 薪标、计划的保存、来源与现权，`TestCompensationGradeRateLifecycle`、`TestCompensationPlanFixedAndPermissions`、`TestCompensationPlanSharedRatesAndAdoptions`、`TestCompensationPlanLegacyInactiveDates`、`TestCompensationPlanGradeChangeAndOriginalScope`、`TestCompensationNamedGroupsAndBases225` | 两份计划分别取回各自采用，按日到职级原版及原金额。变更历史仍按读取时的权限裁剪。具名基准及成员随原计划定位。 |
| 配置记录及回执，`TestCompensation408VersionCoverage`、`TestCompensation408DeleteReceiptAcrossGap`、`TestReview225Recommendation` | 两侧日期间隙、原记录和删除当时的前后来源准确。同号同内容恢复原回执，异内容拒绝。推荐沿用各自日期和旧范围。 |
| 任职核定及两会话撤权，`TestCompensationAnnualBasePayThroughHTTP`、`TestCompensationAssignmentBasePayThroughHTTP`、`TestBasePayScopeTwoSessions` 和 `TestBasePayScopeOriginalPlanEnds` | 月薪、年薪、员工任职和准确原薪酬计划逐版核对。两个会话分别命中先撤权、先保存及代理权限边界。旧计划结束后按原核定仍能取回当时的计划与薪标。 |
| 待遇、工资接收与事件乱序，`TestPayrollPersonalAllowances225`、`TestReview225AllowanceHandover`、`TestPayrollTrialOrderedCorrections` | 待遇在原任职和新任职的有效段各用对应报价。事件缺版后按原前驱补齐，同版异内容返回 409，原账和已采用报价保留。 |
| 年度奖金与应付，`TestAnnualBonusToPayable` | 逐任职月份、资格行、预算、分配、初授和后继原件以及工资采用均从有权的正常经办入口核对。结案、撤回、改派和重送后原授予可查。 |
| 旧薪资和原件，`TestCompensationUpgradeFromSalary61`、`TestCompensationScopeRelationUpgradeAndOrder`、`TestRaiseRelationUpgradeRollbackAndOrder` | 保留 00061 数值 `originalBand`、原业务时刻及回执。各自的来源成员原序、缺失、JSON 空值、空数组、失败回滚与同库重试分别命中。 |

薪标和计划的历史办理人另由 `TestCompensationOriginalOperatorsFollowCurrentFieldAccess` 两个真实 API 子例验证。先保存各一份原修订，按原 sourceVersion 读到办理人。分别撤去 `graderate.history.read` 和 `compplan.history.read` 的办理人字段后，仍能读到相同原修订，响应省去办理人。恢复原字段权后显示原办理人。首次隔离源码副本缺少测试所需的仓内授权 SQL，未进入业务断言。补入随受测代码交付的原夹具后，两例均通过。[原经办人和现权用例](../../internal/bootstrap/compensation_relations_upgrade_integration_test.go)

以上 API 实测使用 `go test -tags=integration -count=1 -v ./internal/bootstrap -run '<表中精确用例名组成的正则>'`。容量组另以 `CHNHCM_COMPENSATION_CAPACITY=1 go test -tags=integration -count=1 -v ./internal/bootstrap -run '^TestCompensationConfigurationCapacity$'` 启用。读取旧事实的核对程序在两个恢复库中各开启只读可重复读事务，按完整原键比较全部值。下列命令适用于同一原备份的一份旧库和一份已升级副本，输出逐列行数及差异键数。[可复跑的 25 列原件比较](data/227-compensation-relations/compare-originals.py)

```sh
go build -o /tmp/chnhcm-upgrader ./cmd/upgrader
CHNHCM_ADMIN_DATABASE_URL="$RESTORED_DATABASE_URL" /tmp/chnhcm-upgrader
CHNHCM_ADMIN_DATABASE_URL="$RESTORED_DATABASE_URL" /tmp/chnhcm-upgrader
python3 docs/verification/data/227-compensation-relations/compare-originals.py \
  --container "$PG_CONTAINER" --user "$PG_READ_ROLE" "$OLD_DB" "$RESTORED_DB"
```

容量复验实际运行 4 个 admin、4 个 reader 会话，命中 768 个计时 HTTP 请求。40 份薪标、12 份计划各有六个年段，每份计划采用五个职级薪标。10 组操作均无请求错误，p95 为 284.6 至 823.9 毫秒。数据库和 API 重启后逐个查回 52 个对象、408 个不可变修订和原提交回执，内容一致。上述时延为本次共享开发机实测值。

## 5 最新主线、固定实例与四轮评审

实际主线为 `5eb1922d3cf00b539850707fb0336229e7a4f449`，调薪批次已合入 `5eb1922d3cf00b539850707fb0336229e7a4f449`。余下 20 列的正式产品提交为 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90`。以同一份 004 系统目录 SQL 核对主线与该产品，逐段列数为 38、28、23、18。00096、00102 和 00103 分别退出 10、5、5 个完整列名，新增 0。每一段实际差集均与第 1 节对应列名相等。用于分段记数的工资和奖金原库先经本批之前的完整主线升级，避免把按不同顺序交付的 00105、00110 误计入 C 的迁移。另从其原始稀疏账本独立升级，在两个路径上分别注入坏行、检查整笔回滚和修正后重跑。PostgreSQL 17.10、18.6 分别从空库新装并在同库重跑。各自两次的逐列目录和完整账本（含序号、应用状态和记录时刻）相同。[最新主线目录](data/227-compensation-relations/pay-before-grade-main-base.tsv) · [00096 后的目录](data/227-compensation-relations/pay-before-grade-main-before-00102.tsv) · [00102 后的目录](data/227-compensation-relations/pay-before-grade-main-before-00103.tsv) · [候选目录](data/227-compensation-relations/pay-before-grade-main-head.tsv) · [账本、实际用例与固定实例](data/227-compensation-relations/pay-before-grade-main-checks.json)

对已经交付的独立工时、任职占编、法律实体用途、职务系列与职类、调薪账本分别恢复，连续用正式 upgrader 两次升级。按原键和来源比对 C 树 25 项原件、F 域出勤来源及工资域试算、工资采用、工时采用和奖金采用。25 种原账本和各项实有行数按来源留在机器记录中。另在工资、奖金副本重现三次整笔失败、修正和同库重试。逐列完整内容和成员数与第 1 节留存的旧库摘要相同。重新运行 `make generate`、`make check`、`git diff --check`。产品提交上另外精确命中 18 个 DB/API 顶层用例，包含原办理人字段的两个独立撤权子例。[实库业务用例及原账本](data/227-compensation-relations/pay-before-grade-main-checks.json)

| 评审及受评版本 | 触发场景、影响和修复 | 文件与实测 |
| --- | --- | --- |
| 方案，`24f85f2b` 至 `ca2b8690` | 同一修订被两份范围以不同顺序采用，以及更正后从原提交复查。按来源修订单独存有序成员和回执，历史读取时重新检查字段权。 | [逐列事实及合同](../archive/plans/227-compensation-relations.md#column-design) · [反序与双角色撤权](../../internal/bootstrap/compensation_relations_upgrade_integration_test.go) |
| 迁移和所有读写，`ca2b8690` | 原封口条件依赖事务号，恢复后缺成员的版本缺少独立约束。以父版期望数量、子行序位和延迟完整性检查修复。同步修复第 2 节列出的直接读库入口，旧准入与当前准入均用账本、列、约束和明细核对。 | [薪标与计划迁移](../../db/migrations/00096_pay_configuration_relations.sql) · [核定与待遇迁移](../../db/migrations/00102_award_and_allowance_relations.sql) · [年度奖金迁移](../../db/migrations/00103_annual_bonus_relations.sql) · [存储准入](../../internal/bootstrap/compensation_relations.go) |
| 实库与业务，`ca2b8690` | 旧乱序重放用例从下发旧列读取，修复后正确命中 409。容量脚本先遇旧日期路由 400，复跑发现按展示行误配职级金额，修复后八会话 768 请求及重启原件核对通过。三类旧未知键按实际 18、10、2 行回滚，修复后升级两次。 | [工资重放](../../internal/bootstrap/payroll_trial_integration_test.go) · [容量复验](../../internal/bootstrap/compensation_capacity_integration_test.go) · [按原键结果](data/227-compensation-relations/keyed-comparison.json) |
| 最新主线候选，`5eb1922d` 至 `ca2b8690` | 核对正式迁移依赖、共享存储准入、全仓 SQL 生成物和工资直接消费。对账涵盖主线全部其他已入列和独立 F/C 账本。第一批远端发现的键盘办理回归及修复另有完整记录。最终文档提交的精确 head、base、远端分片和合并树见当前 PR 的检查记录。 | [调薪键盘首败和复验](227-raise-relations.md#6-工资日历键盘路径的首败) · [当前目录及分片前置证据](data/227-compensation-relations/pay-before-grade-main-checks.json) |

先对两套固定实例分别另存整库、角色、原构建和运行配置，在独立副本实际恢复、正式升级并重跑，再依次更新原地址。4380 的原构建 `a049143cf4b97bfae8e5c857a37747d23c47a097`、4521 的原构建 `4822889148d855cad0adbf6f3e798b1a138620bb` 均可恢复。4380 的核算员从原书签查得毛薪 9,211.00 元、餐补 561.00 元，逐项复查 25 个书签与 25 份原提交回执。admin、reader 的调薪访问均为 403。两个固定实例各自对 admin、reader 的 18 次薪标和计划读取，复核原生效记录、按日身份、历史来源与金额。4521 的旧版把维护操作放在按日查询上，现有 `/on-date` 按合同省去维护操作且保有原有效记录。两套 Web、API、DB 均由 C 树继续维护，用户验收结束或下次更新时复查。[工资验收 4380](http://127.0.0.1:4380) · [薪酬配置验收 4521](http://127.0.0.1:4521)

### 5.1 浏览器、历史准入与跨分支联验

正式产品 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 在本树自足的依赖和三个独立临时库上完成六份浏览器规格。先由官方命令在同一新建实例上幂等完成全部 3,630 个行政地区，再复制仅含标准初始化数据的库，执行六份浏览器用例。实跑薪标、计划、基本工资、待遇、工资工作台、调薪及其前置，按真实浏览器报告及 Playwright 清单去重后 57 项全部通过。各组的独立实例均运行五项企业前置。按仓内正式报告逐项保留首次结果、失败位置及在新实例的定向复验，合计 73 次实跑。第一次从空库启动时，地区目录遇 20 分钟上限，实际命中 0 例。第二次使用的早期 C 候选未纳入 F 的 00089，准入拒绝该较新账本，命中 0 例。改用已合流 00089 的独立候选后进入全部 57 项，首次原生组成项用例在登录后等待业务单元标题达到 5 秒，尚未进入薪酬表单。该首败及随后同一正常入口的复验分别保留，最终产品按本节实跑数量记录。用例使用正常登录、菜单和浏览器办理。桌面与原生 200% 的工资日历另有 7 项独立复验，其中包含 5 项必要浏览器前置。[薪标](../../tests/e2e/compensation210.spec.ts) · [薪酬计划](../../tests/e2e/compensation-plans210.spec.ts) · [基本工资](../../tests/e2e/compensation214.spec.ts) · [个人待遇](../../tests/e2e/compensation217.spec.ts) · [工资日历](../../tests/e2e/payroll225.spec.ts) · [调薪](../../tests/e2e/raise-cycle.spec.ts)

`go test -tags=integration -count=1 -v ./internal/bootstrap -run '^(TestCompensationUpgradeFromReleasedLedgers|TestT07ExactCurrentMigrationSetAdmission)$'` 在独立预演库命中 55 个受支持的历史账本场景、67 个当前存储准入正反场景。另把 F 树任职候选 `4842d521ca6738383d97c239d5a1cd83414b8fa0` 和 C 树关系化实现放入独立恢复库，验证 F 的 00095、00100、00104 与已交付 C 调薪库双向升级。两套源账本均连续运行正式 upgrader 两次，保留 7 个工时修订、27 笔试算及其原采用。三个跨域用例 `TestAnnualBonusToPayable`、`TestCompensationAssignmentBasePayThroughHTTP`、`TestPayrollTrialOrderedCorrections` 分别命中年度奖金转应付、按任职工资核定及下发补拉。该组采用的 F 候选、主线正式对账使用的来源账本分别列在各自记录中。[存储准入用例](../../internal/bootstrap/t07_storage_admission_integration_test.go) · [本批主线及原件记录](data/227-compensation-relations/pay-before-grade-main-checks.json)

首批调薪合并前再次核实 PR 的 head `7ff3973bc34dd185f198b817b0631f82a05731c2`、base `d290a6ffc5564d05c51ab0321552cdafc1f855fd` 和合并树 `3cdd2bb3a2492577f854b313fdfb16744c220b94`。本地 `make ci-ready` 初次在共享 Docker 默认网段耗尽时创建临时库失败，两个实库预检通过，浏览器命中 0 例。重新为该检验分配独占临时实例，再用原命令完成正式复验。不同项目的 Compose 网络各自带有配置哈希，从旧项目沿用该标签会使 Compose 重新分配网络。余批在一次单独建库、核实前后仍为同一 /28 并正常销毁之后使用修正的独占网络。远端逐个核实 9 个 DB/API 分片、16 个浏览器分片和三个汇总。调薪合并提交为 `5eb1922d3cf00b539850707fb0336229e7a4f449`。[调薪 PR #88](https://github.com/jacksonlee411/CHNHCM-P/pull/88) · [调薪 PR 的正式 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47513145093) · [调薪主线 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47516222519)

### 5.2 保留原计划后的待遇候选与浏览器首败

六组连续业务在较早的独立候选 `ef173484008245d94366e7ee339762904f265f4f` 上实际运行 57 项，46 通过、11 失败。逐项失败名和复验数量随附件保留。工资配置历史书签用例留下一个合法存量样本，计划仍有原修订，所有现行段已退出。83 份计划中这一个没有当前段。待遇查询遍历所有计划，被这一份退出计划的 404 截断。同一浏览器、任职及业务日在修复前能以原版本读取旧计划（200），却无法取得另一份有效计划的待遇（404，`M09_UNAVAILABLE`）。修复提交 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 使基本工资和个人待遇共用本企业、按日有效且已启用的计划查询。恢复同一份完整数据库后，旧计划仍按原修订返回 200，另一份计划的待遇候选也返回 200。从人员菜单在同一任职核给岗位津贴 300.00 元/月，并从变更日志读回个人固定额。Go 业务回归同时核对旧计划退出候选、原修订仍可查，其余计划与双岗待遇继续办理。[当日计划和待遇读取](../../internal/contexts/compensation/infra/postgres/allowances.go) · [期间条件](../../internal/contexts/compensation/infra/postgres/award_basis.go) · [持续业务回归](../../internal/bootstrap/payroll_allowances_integration_test.go)

两个登录辅助入口原先在点击登录后直接等待业务单元标题或退出按钮。对同一份获准的登录响应施加 6.5 秒受控延迟，原判断提前超时，等到登录 POST 返回 200 再检查原页面即可通过。未采集首轮登录耗时，受控延迟仅说明该触发条件。原生组成项的两次独立重复及其依赖共 7 项。工资、任职和日志从原件返回时，先按相同任职、来源或试算号等待实际授权读取，再检查同一链接或标题的焦点。第一轮复验 9 项中 8 项通过，撤去工资后读到原已失效核定而返回 404。按相邻有效核定定位后，继续校验撤去应答、相邻身份、两条剩余日期及原有键盘断言。工资试算另核对提交与重新读取的试算号。较长的 214 流程涵盖模拟断线、同号查回、更正、调薪、跨日和往返原件，整体时限按 210 秒复验，每步的字段与焦点仍逐项断言。第二轮针对撤去、工资书签与角色切换实跑 11 项，9 项通过、2 项失败。桌面 036 已办完工作日试算，转办自然日试算时，工资工作台在原 5 秒断言结束后才显示目标兼岗，当时保存的遮罩截图可见两岗。修复后的用例等待目标任职链接出现，逐一比对当前查询号、工资期和任职，再用键盘打开该原件。原生 200% 已保存工作日、自然日和恢复工作日三份真实试算，随后达到用例整体 360 秒上限。036 的跨角色长流程改用 480 秒上限，保留各步操作时限、三份金额证据、提交前撤权、403 无写入及按原号取消等断言。合入 B 的用途绑定后，在独立候选 `e3b21becd67d2aa81c1c4556d89022c5e0443d79` 再跑相同 11 项全部通过。两种倍率保存的三份试算都显示主岗 8,000.00 元。工作日兼岗为 800.00 元、两岗合计 8,800.00 元，自然日兼岗为 733.33 元、合计 8,733.33 元，恢复工作日后又按原额。上述场景连同六份完整规格在正式产品合计 57 项通过。[角色登录](../../tests/e2e/hire-fixture.ts) · [按原修订和焦点复验](../../tests/e2e/compensation214.spec.ts) · [撤去与相邻日期](../../tests/e2e/compensation217.spec.ts) · [实际首败、原号和复验计数](data/227-compensation-relations/pay-browser-regressions.json)

与 A 的候选 `c0d8a36c6d0a747fd08c9f794ce5dfbaadd6d1db` 在独占合流库核对调薪、下发与工资采用，按同一候选实跑工资乱序重放、税务参缴变更后的结算差额及法定项目原件现权。独立早期 A 账本、同时具有 A/E/F 的账本以及 C 原账本各用正式 upgrader 升级两次，再按来源核旧试算及原采用。A 的该候选作为跨域预演单独记录，最新主线账本以第 5 节所列 SHA 为准。[A 的 PR #85](https://github.com/jacksonlee411/CHNHCM-P/pull/85) · [三条账本及实际用例](data/227-compensation-relations/pay-browser-regressions.json)

B 的支付主体用途已合入主线。在包含其 00094 的已合入库、工时迁移前的独立 B 库和独立 C 旧库上，正式 upgrader 分别升级并重跑。工资、薪酬、核定与领取原件数依次为 208、208、77。两套 B 库各保留 27 笔试算、24 条工资采用、4 条工时采用。C 库保留 3 笔试算、2 条工资采用。[三套原账本、采用和两遍结果](data/227-compensation-relations/pay-browser-regressions.json)

F 的任职与招聘候选更新至 `e28489edf18b959b9d0f64463444664da4144eb0` 后，合入 00093、00094 的 F 旧库另保留 00095、00100、00104。其人员、任职和录用迁移后仍有 208 份 C 原件，原工作量与工资采用可按原键读回。在同一份 F 与 C 联验产品树核对撤销入职、替补入职和按任职核定基本工资两个真实 DB/API 用例，并对 F、B、C 三套账本各运行两次正式升级。[人员与任职候选](https://github.com/jacksonlee411/CHNHCM-P/pull/89) · [原账本与命中用例](data/227-compensation-relations/pay-browser-regressions.json)

#### 5.2.1 工资期切换与工资工作台原查询

在 B 的法律实体用途、F 的任职和 C 的薪酬原件合流候选 `e6ff10149cd453713f88323cd48763ba1c54a5b2` 上，六份浏览器规格和前置共跑 57 项，53 项通过。两种倍率的 036 和原生 200% 的调薪封存均在重新选择 2027-04 工资期时触发五秒断言，服务仍在返回该期授权工作台。失败现场可见原月份、短暂空选择和随后出现的主兼岗，桌面保留主岗毛薪 8,000.00 元。将夹具改为从用户选择项取工资期身份，核对该次工作台 GET 的 200 及返回的同一期间，随后验证页面月份、原查询与键盘进入的任职。另一次桌面调薪在多次授权读取期间检查原件标题，原址已读回确切调薪核定和 10,500.00 元。第一批按核定和修订身份验证该路径的结果见 [调薪合流报告](227-raise-relations.md#10-职务系列职类与调薪)。独立修正提交 `8c1efd1bf856f3f4392f1d2e95e7adca837d17e2` 在五项前置后完整通过桌面及原生 200% 两个工资流程。正式产品 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 再跑六份规格的结果见第 5 节。[工资期和原查询回查](../../tests/e2e/payroll225-support.ts) · [各次请求、首败和完整复验](data/227-compensation-relations/pay-browser-regressions.json)

#### 5.2.2 浏览器首败与实际复验

企业重新启用的两个输入值先于原因目录就绪，空原因提交返回 400。前置用例现先查到获权的默认值“业务恢复”，再照常提交。首次独立控制的本地监听端口冲突，浏览器命中零项。换独立端口后，正向从恢复原因 BUSINESS_RESUMPTION、业务日 2001-01-01 查到 201。该轮负向在前一笔停用办理超时，未进入预定断言。随后两项单次控制用例在 30 秒设置下超时。单轮控制首次把菜单“重新启用企业”写成“重新启用”，在选取动作时超时。随后在 `50b84e7f0027da493c00ed9c5c082e1a6d7df558` 从已停用的真实企业发起两次受控办理。目录返回前空原因得到 400，原企业来源版本保持一致。目录返回后查到唯一获权原因，原日保存返回 201。 [正常企业前置](../../tests/e2e/enterprise304.spec.ts) · [执行数量与各次实际命中](data/227-compensation-relations/pay-browser-regressions.json)

| 运行 | 实际源码 | 通过 | 失败 | 跳过或未执行 |
| --- | --- | ---: | ---: | ---: |
| 企业原因目录修正前 | `6318c2df96e4` | 4 | 1 | 52 |
| 企业原因修正后，在分类主线的完整运行 | `e6864da5a11a` | 21 | 36 | 0 |
| 企业原因的完整办理链控制 | `独立控制` | 1 | 1 | 0 |
| 直接停用后的两项短时限控制 | `独立控制` | 0 | 2 | 0 |
| 同一停用修订的菜单名称首败 | `独立控制` | 0 | 1 | 0 |
| 同一停用修订拒绝后重办 | `50b84e7f0027` | 1 | 0 | 0 |
| 岗位主线上的日期空档与撤去 | `c25107f1f72a` | 待运行结束 | 截至记录已观察 0 项 | 已进入 0 项 |
| 岗位主线上的薪带原件、日期、未来与分页 | `fe17eb985102` | 11 | 3 | 0 |
| 独立短路径下的薪标、制度与原生复验 | `de9b2dd3ff76` | 8 | 6 | 0 |
| 独立原件、失效书签及当日薪酬依据 | `de9b2dd3ff76` | 8 | 4 | 0 |
| 正式产品 | `ca2b8690a383` | 57 | 0 | 0 |

一次十四项复验在 80 字符的临时目录中有三项原生窗口启动失败、十一项通过。用同一 Chromium、显示和启动方式逐一对照，同一路径复现退出，31 字符的独立目录成功打开真实窗口。改用短路径的独占临时实例后继续实跑。个人薪酬标签按任职号读取时间轴、首次定薪按业务日核对可选计划、原件书签按核定号与指定修订查回；已撤薪标和计划分别检查原记录 404 与同一对象的历史 200。 [真实运行与失败位置](data/227-compensation-relations/pay-browser-regressions.json)

职级薪带撤去后，按原薪标身份、删除回执指定的当前记录及修订读取 15,000.00 元，再从已保存的计划查回当时的 16,000.00 元。制度到期空档在 2027-03-01 刷新后仍为 404，4 月 1 日用同一薪标读得 11,000.00 元。分页验证另用真实 API 准备二十二个计划和参照职级，保留两页顺序、撤权、删除后的真实总数和键盘归焦。未来首条按原对象读取获权的未来状态，薪标首次建档从正式接口及表单分别检查默认日期。各次失败用例名、实际文件位置、正式候选的实跑总数与源码差异见附件。[薪标与未来记录](../../tests/e2e/compensation210.spec.ts) · [计划、当前与原采用](../../tests/e2e/compensation-plans210.spec.ts) · [逐轮结果](data/227-compensation-relations/pay-browser-regressions.json)

### 5.3 薪酬下发、工资接收和原采用的逐笔联验

A 的候选 `7c7174bbe345dcf772f465784bf9856c6c62fcce` 把工资收件、原映射和采用移入 00106，把原试算与封存结果移入 00108。以包含 B 支付主体用途的基线分别组合 C 的两批源码。在 C 的薪资预占和年度奖金办理中，合流代码共用一份请求锁、摘要比较和同号原回执读取。乱序重放的负例同时从 C 的当次下发修订取值，写入 A 的具名收件原件，再检查同号异内容被拒绝。原件迁移联验的产品树为 `5b597ac338778a8f31a192838673d37aa2edabfd`，固定分支受测提交另记为 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90`。[C 的工资下发结构](../../db/migrations/00102_award_and_allowance_relations.sql) · [A 的收件与采用](https://github.com/jacksonlee411/CHNHCM-P/blob/7c7174bbe345dcf772f465784bf9856c6c62fcce/db/migrations/00106_payroll_input_original_columns.sql) · [A 的原试算及封存](https://github.com/jacksonlee411/CHNHCM-P/blob/7c7174bbe345dcf772f465784bf9856c6c62fcce/db/migrations/00108_payroll_settlement_original_columns.sql)

分别从 A 当时六项迁移的真实账本、A 早期税费账本、B 已合入用途账本、C 旧调薪库和奖金库取样。每个来源先保留旧数据，再在两份独立合流库各运行正式 upgrader 两次。用实例、下发原号、来源及版本连接 C 的原始下发、A 的实际收件和采用映射，逐笔比较完整内容和顺序。含 32 笔下发的样本中，13 笔基本工资及 11 笔待遇按原号找到相同收件和映射，另外 8 笔只在发送端查到原件。单独的奖金库从签发和采用两端都查到同一原号的 18,000.00 元，按授予原号及原修订对应。带后继授予的额外样本见第 1 节。五种真实来源的整行摘要、各组已收与待收数及原试算一并保留。[逐键对账与实测用例](data/227-compensation-relations/pay-issuance-consumption.json)

首次和同版本复验各命中五项，两次均通过工资乱序重放。年度奖金、春季调薪、法定原件在初始化国家目录时遇 PostgreSQL 语句超时（57014），办理人字段用例在建立职级时收到 503。按真实 222 条开发授予的授权角色分析执行计划，原查询 18,648.80 毫秒、命中 488,827 次缓冲块。首次将角色、范围、字段分开投影时为 58.25 毫秒，但另一新库仍用 10,739 毫秒，仅计算授权期间就用 11,727 毫秒。执行计划显示 274 条修订反复扫描授予 75,076 次。在该早期联合候选中，首先按实例和当前主体列出授予，再按单个原授予键取其全部有效期间和原归属。保留原排序和对策略行的共享锁。同一批 222 条授权的全行多重集比较中，原查询为 7079 毫秒，按授予键读取为 539 毫秒。两种存储版本分别以 admin、reader 对比所有授予、字段数组内顺序、有效期和字段值。合流修正源码为 `ee9fd8ab2932f60024047bbf4741ee197454371e`，维持业务端五秒时限。该早期联合候选按单授予键读取后，实库通过年度奖金转应付、调薪延续至封存工资、原工资下发乱序与异内容、原办理人字段的现权裁剪、法定原件重发与撤权五个 DB/API 顶层用例。另实跑路由等待授权锁的原时限、角色生效日对既有授予以及新旧读取全行对账。[授予与工资采用](../../internal/bootstrap/annual_bonus_integration_test.go) · [工资乱序原件](../../internal/bootstrap/payroll_trial_integration_test.go) · [逐源结果](data/227-compensation-relations/pay-issuance-consumption.json)

### 5.4 现行授权入口与职务、岗位来源

A 在候选 `f1d18dccb0de06edf1c94989af0f6f7ad7d0bdc2` 交付 00111，按主体读取该实例的原授予和被锁定的策略版本。C 在正式产品 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 使用A 的 00111 授权入口。逐字节核对 SQL 和受版本管理的 sqlc 查询，前节按单个授予键读取的联合修复仅属于当时的早期候选。两套独立 C 工资候选分别使用主线和 A 各自的代码，实测原办理人字段撤权、年度奖金转应付、工资乱序重复下发和等候授权锁时的原时限。[A 的原授权查询](https://github.com/jacksonlee411/CHNHCM-P/blob/f1d18dccb0de06edf1c94989af0f6f7ad7d0bdc2/db/migrations/00111_access_subject_grant_read.sql) · [C 正式候选与两套实测的查询摘要](data/227-compensation-relations/pay-issuance-consumption.json)

- 主线原授权查询 `3ce4cbc31933701a3d03c28c76541a895ed18f8e` 命中 4 项通过、0 项失败，整组状态为通过。 [逐项结果](data/227-compensation-relations/pay-issuance-consumption.json)
- A 的 00111 授权入口 `58dd794a103e3c0afb53bf4f05e6c93d98d217fe` 命中 4 项通过、0 项失败，整组状态为通过。 [逐项结果](data/227-compensation-relations/pay-issuance-consumption.json)

在 A 最新候选的已迁库、A 较早的工资原件库和原年度奖金库各运行正式 upgrader 两次，使用实例、原下发号、来源对象与修订连接发送端、收件和采用。三种原库的完整账本及逐笔结果已列入附件。[原号与采用](data/227-compensation-relations/pay-issuance-consumption.json)

对于 E 已合入的职务、岗位与汇报层级，分别保留含 00098 和 00105、再含 00110、再与职务分类合流的三份真实 E 账本。按当时的任职引用核对基本工资、待遇、调薪及奖金原采用。两域正式升级均使用各表自身的业务身份和原来源。[E 的资料与修订](https://github.com/jacksonlee411/CHNHCM-P/pull/91) · [三套原账本逐项结果](data/227-compensation-relations/pay-issuance-consumption.json)

### 5.5 已交付的工资下游和 A 的现行授权入口

A 的工资、税务、参缴、付款、成本和逐份授权经 PR #85 合入。正式工资候选 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 保留 A 实际提交 `91d09cb20a74f8ee72c01cdb0290f008d1b5fc11` 的授权 SQL、sqlc 查询和查询范围读取。用其真实旧库保留的 32 笔 C 下发连接原收件、采用和来源修订，13 笔基本工资和 11 笔待遇一一对应，其余 8 笔仍待收。另一套年度奖金原授予与工资采用均为 1,800,000 分。对账保留所有原号、顺序及事实内容，附件仅发布计数和摘要。当前候选与前次独立 A、F、岗位来源运行分别记录受测源码、账本、已命中的正常读写与未完成用例。[实际工资下发、采用及原账本](data/227-compensation-relations/pay-issuance-consumption.json) · [工资与授权主线](https://github.com/jacksonlee411/CHNHCM-P/pull/85)

较早的分类主线整场浏览器在同库累积合成授权后，任用前置多次返回 503。保存该临时实例中授权查询依赖的七张合成业务表，在独立 PostgreSQL 18.6 查询副本按角色和完整输出比较两种当时的读法。样本为 289 条管理员和 53 条读者授予。管理员的主线 SQL 两次为 107、230 毫秒，早期逐授予实验为 8905、6539 毫秒，两者每行结果摘要一致。早期浏览器候选使用后者。C 交付采用 A 已发布的明确读取入口。后续业务浏览器按薪标计划、个人薪酬、工资与调薪三个独立实例办理，每组实跑相同企业前置，同时保留累积授权查询的单独对照。[查询结果、耗时和受测源码](data/227-compensation-relations/pay-issuance-consumption.json) · [实际浏览器用例](data/227-compensation-relations/pay-browser-regressions.json)

在 F 候选 `40e7286da5ad8618d5b08ba8a4521e067a8367b4` 同时接入 A 的工资和授权后，再由 F 自身的 upgrader 建立一份含 208 份 C 原件及七个出勤修订的独立库。C 调薪与余下二十列的独立联验分别以该库、A 的工资库和已有调薪库升级及重跑。按原任职比较工资和待遇，并在两个方向的混合账本保留同一工资批次。F 该提交已进入本批主线。[受测提交、实际账本和命中的用例](data/227-compensation-relations/pay-issuance-consumption.json)

同一笔 F 旧库转储分别由两份 C 构建升级，再用 004 第 2 节查询，目录为 47→42→22。五个调薪和二十个其余薪酬全名分别退出，新增零列。[实际系统目录及迁移账本](data/227-compensation-relations/pay-issuance-consumption.json)

工资与任职主线基准 `6708a81ec1088a55f7ac3eae12e7ffbb8cbdf332` 的两份有数据旧库，在回归构建 `5ed8c86899c1c731d2131d2e3a1e3b0c42eeba84` 独立重走三次未知形态。分别向 18 个计划修订、10 个待遇修订、2 个奖金周期引入未知键，每段核对当前账本、旧列保留及整笔回滚，修正后在原库连续两次升级。目录按迁移依次为 42→32→27→22。[逐列差集、失败字段和正式提交的三个 SQL 指纹](data/227-compensation-relations/pay-before-grade-main-checks.json)

任职、工资及授权合流构建 `5ed8c86899c1c731d2131d2e3a1e3b0c42eeba84` 另用正式 HTTP 在实库办理调动复聘、保存时代理到期、年薪核定以及跨空档删除回执。工资试算分别按月薪的 10/20 个工作日和年薪的 20/30 个日历日核对原报价及恢复，期望值分别为 2,500.00 元和 5,555.56 元。五项均已实际通过。[受测提交与所有子用例](data/227-compensation-relations/pay-issuance-consumption.json)

年薪路径首轮在前置建立任职时，十秒客户端未收到 POST /api/v1/hires 的响应头，未进入年薪核定。保留当次失败，随后在同一构建的独立新库按原时限重新运行整条办理，按实际回执和金额核对。[各次入口、超时位置与实测结果](data/227-compensation-relations/pay-issuance-consumption.json)

编制额度主线的真实迁移 00091 保留有序来源和原分配回执。在 D 产品 `f9821bd01a474d29d750e0865cb576b1aac7611c` 的非空库及工资、任职、调薪等六份独立账本上双升级，先后核对额度与调薪的两个次序、额度来源共用修订时的成员顺序以及原办理人字段的现权。D 原库、加入调薪五列、再加入其余二十列的 004 目录为 43→38→18。正式余项产品也从已交付额度库逐份核对原有工资和回执。[额度来源与两种薪酬构建的实库结果](data/227-compensation-relations/pay-issuance-consumption.json) · [额度实际合入](https://github.com/jacksonlee411/CHNHCM-P/pull/90)

额度与薪酬构建 `e64642d23f85b93b87ed4c9a1a4fd775dca03605` 专项核对从 00027 原岗位带入的额度和日期区间、薪标覆盖的原职级来源，以及封存后工资对应的原修订。三条独立实库入口实际通过 3 项，各次命中与时长见附件。[逐项执行记录](data/227-compensation-relations/pay-issuance-consumption.json)

在额度、任职与工资均已合流的构建 `e64642d23f85b93b87ed4c9a1a4fd775dca03605`，按原提交号查回已删除的推荐版，并在撤去范围字段读权后核对同号读取返回 403。职级改名及期间缺口保留原计划范围。两个会话按先撤权、先保存及仅代理三种次序分别核对核定结果。待遇交接遇旧段重叠时，原试算保留 8,300.00 元，拒绝另建试算。补齐旧段截止日后重新试算同额。四个实库用例的命令、各轮结果和子用例分别留存。[用例与原修订结果](data/227-compensation-relations/pay-issuance-consumption.json)

职级与阶梯来源构建 `f9ad7419a05e9d5ada9c9b0ca625cde8db77883f` 登记为独立联验来源。同一份非空工资库经该构建升级两次，保留 208 份薪酬原件和 6 份职级来源。该库没有历史阶梯行，另在 00019 的非空阶梯样本核对原成员。以该工资库再分别升级，职级构建、加调薪、再加其余薪酬后的 004 物理目录依次为 25、20、0。分别复现先有职级、先有调薪、先有其余薪酬的已应用账本，按原身份查回当时的职级来源、计划范围和薪标。六份来源库的双升级结果及各项命中已留存。[逐阶段目录、账本和实际用例](data/227-compensation-relations/pay-issuance-consumption.json)

把两份工资和奖金旧库先从各自的原账本升级到职级及调薪组合 `7e6096b07272fb877805e369279c92b491667a36`，再用 `fc6322fb4624806f6c6549541ce8ee74ed57534b` 依次复核 00096、00102、00103。004 系统目录从 20 列依次降至 10、5、0。三个实际失败分别报出 18 个计划修订、10 个待遇修订、2 个奖金周期。对应一笔迁移整体回滚，修复后用同一库再次升级并重跑，按业务键及顺序对账。[三个阶段各退出的全名、原件摘要及失败行数](data/227-compensation-relations/pay-before-grade-main-checks.json)

职级新存储与计划的浏览器联验在独立构建 `fc6322fb4624806f6c6549541ce8ee74ed57534b` 选择了职级阶梯参照与键盘维护、薪酬计划与职级第二页往返、桌面和原生 200% 下未来记录返回。包含企业前置的该次运行实际通过 9 项、失败 0 项、跳过 0 项。每项的项目、标题、执行状态和构建身份见附件。[独立浏览器实测](data/227-compensation-relations/pay-browser-regressions.json)

本组首次用源码行号选择，Playwright 注册清单中的行号不同，命中 0 项。按运行器清单选择后实际通过 9 项。该次报告未留住临时构建清单的摘要，原始逐例结果已保留。另起实例在回收前记录 Web 构建提交与摘要，本页列出最后一轮独立结果。[三次实际状态](data/227-compensation-relations/pay-browser-regressions.json)

在提交 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 的正式升级库中，按三个迁移的实际结构复核 18 张具名明细表。逐表查系统目录中的主键、已验证父外键、有效索引、历史不可变及成员插入触发器。另从系统依赖取回三个视图的实际来源和应用角色读权，复核三个业务索引的有效状态与定义。附件同时列出相对主线变更的 Go 读写和存储准入文件及其内容标识。[约束、视图来源、索引及读写入口](data/227-compensation-relations/pay-before-grade-main-checks.json)

在远端常规分片中按配置跳过的薪酬容量用例，另在正式产品 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 的独立实库启用 `CHNHCM_COMPENSATION_CAPACITY=1`，并以 `-parallel=8` 运行。4 个管理员、4 个查询者核对薪标与计划的列表、按日记录和历史，管理员另核更正保存及原回执。十组操作共 768 次计时 HTTP 请求，错误数为 0，各组 p95 为 564.9 至 1848.3 毫秒。重启后再次按原键核对 52 个对象和修订历史。附件保留运行命令、子用例、十组测量和启动时的本机负载。[独立容量实测](data/227-compensation-relations/pay-before-grade-main-checks.json)

正式产品 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 的工资工作台组首轮 19 项通过，1 项失败。原生 200% 的计薪归属流程返回工作台时，在五秒内未找到一级标题“工资工作台”。首败在 `tests/e2e/payroll225-support.ts:161`。这个倍率使用独立浏览器窗口，该次默认页的附件未记录目标窗口请求，首败原因未能确定。在另一份新库上用相同构建、相同断言和全部五项企业前置，按原题名重新执行，6/6 项通过。三组共实跑 73 次，最终覆盖 57 个不同用例。[首轮失败位置及定向复验](data/227-compensation-relations/pay-browser-regressions.json)

D 树同步首批调薪后的公开提交 `51c11f39450e836bc0c7f89bc75f59cbfc1385e3`，从含调薪的非空旧库独立升级两次，004 实测 38→20。在组合提交 `482ec2f2587e12ca02d2dadb1dfd86173f5a152f`，先有职级再补薪酬为 20→0，先有本批薪酬再补职级为 18→0。按完整列名核对两种次序、四个账本用例、五份旧库的工资与原采用，并用非空阶梯样本核对历史顺序。此段记录两支源码的独立联验，正式合入基准列在第 5 节。[两种交付顺序及实库成员](data/227-compensation-relations/pay-issuance-consumption.json)

在产品提交 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90`，分别用薪标和计划的原提交号查询、重送跨日期空档的删除回执。后续更正及删除后仍返回原结果，用同号更换内容得到 409。另从正式 HTTP 核对采用薪标版本的有效段、年薪核定和具名组内金额，四个顶层用例全部通过。[命中用例、子例及命令](data/227-compensation-relations/pay-before-grade-main-checks.json)

首批主线检查完成后，从原工资地址再次以原角色打开 25 个工资书签和 25 份提交回执，复核 18 项配置读取及两处拒读。当时运行的构建 `a049143cf4b97bfae8e5c857a37747d23c47a097` 与首批合并提交 `5eb1922d3cf00b539850707fb0336229e7a4f449` 的产品文件一致。其后本批再独立备份和更新两套固定地址。[合入后原址实测](data/227-compensation-relations/pay-before-grade-main-checks.json) · [首批主线 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47516222519)

### 5.6 按独立实例复核薪酬浏览器记录

工资和授权主线合入后的预演 `5e88391df66d7174d858c5ae8cbd920e8a898072` 从薪标与计划、个人薪酬、工资与调薪三组独立实例办理。正式候选 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 的可追溯结果附项目、用例、实际状态和复验轮次。三个正常入口共覆盖 57 个不同用例。[逐组及逐例结果](data/227-compensation-relations/pay-browser-regressions.json)

| 预演范围 | 当时实际通过 | 失败 | 已选未执行或跳过 | 记录状态 |
| --- | ---: | ---: | ---: | --- |
| 薪标与计划 | 31 | 1 | 0 | 已结束 |
| 个人薪酬 | 12 | 3 | 0 | 已结束 |
| 工资与调薪 | 20 | 0 | 0 | 已结束 |

分页的首轮在参照职级搜索请求中断时停在“网络连接失败，请重试”。同一份 22 条已保存的职级，按原菜单、等待读取后搜索和直接打开原查询地址均返回 200，第一页均有 20 条。对同一原查询受控断连后，检索词保留，点击页面的“重试”可查回这 22 条。包含五项企业前置的整条分页独立复验实际通过 6 项、失败 0 项。 [实际行数、状态及复验入口](data/227-compensation-relations/pay-browser-regressions.json)

在月薪与年薪、原生 200% 及原年薪更正三条流程中，旧测试以提交的混合大小写计划编码作为返回值，Go 实际按计划合同返回大写编码。个人薪酬组首轮 12 项通过、3 项失败。修复 `5ed8c86899c1c731d2131d2e3a1e3b0c42eeba84` 从创建回执取预期计划身份，同步核对选择项、按生效日的请求、回传原身份及规范化编码。独立整组复验实际通过 8 项、失败 0 项。正式候选另含逐项浏览器结果。[计划编码规则](../../internal/contexts/compensation/domain/plan.go) · [三条办理入口](../../tests/e2e/compensation217.spec.ts) · [首败和实测构建](data/227-compensation-relations/pay-browser-regressions.json)

交付前的文档检查首次报告三个验证小节缺少编号。补齐本页 5.2.1、5.2.2 和 5.6 后，重新运行文档检查，完整结果随最终候选记录。

## 6 原安全管理 00059 的失败与修复

首个公开候选 `bd8b8710be31763dc807ee9615bbaa9943c23475` 的第 9 个 DB 分片在 `TestAccessManagementUpgradeFromOriginal59` 失败。线上及本机都在原 00059 重试升级到 00060 时得到存储模型拒绝。当时 16 个浏览器分片全部通过。旧版 4627 把安全管理记作 00059，当时还没有薪酬 schema。同期主线的 00059 已有薪标。薪酬字段检查只凭迁移号要求旧薪标列，导致可支持的安全管理库无法继续升级。[失败分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47524702513/job/145691434373) · [原 00059 合同及补建次序](../../db/migrations/README.md)

修复提交 `f7b4bcbcacb7ccc8738aa7ffd47186e7efaa601a` 按薪酬 schema 是否存在区分两条 00059 历史。原账本、完整管理表和不可变触发器仍须逐项校验，残留部分薪酬 schema 的库被拒绝。用原 4627 的 SQL 字节和已保存的管理员回执重建旧实例。人为让 00060 在补建薪标后触发数据库除零错误（SQLSTATE 22012），证实整笔事务回滚，然后在原库补建、完整升级、重跑并取回原提交。有效授权、账户、回执和原账本逐列相等。[存储准入修复](../../internal/bootstrap/runtime.go) · [旧库迁移、回滚和重送](../../internal/bootstrap/access_management_lineage_integration_test.go)

同一个旧管理库用例在正式锁定的 PostgreSQL 18.6 和单独选择的 17.10 镜像上均实际通过。第二次从相同的固定树编译测试程序，只在外部临时目录为夹具指定 17.10 镜像。两次保留真实执行时长和来源摘要。[数据库版本与同一用例的实跑记录](data/227-compensation-relations/pay-original59-upgrade.json)

在该提交上定向运行 00058 至 00064 间与两条 00059 后续有关的 9 个已交付账本或重试路径，96 个当前准入正反子例，以及计划共享薪标、范围顺序、原办理人字段撤权。再次在 PostgreSQL 17.10、18.6 新装和重跑，分段实库目录仍为 **38→28→23→18**，逐项比较新增 0。25 套真实来源库全部升级两次，工资和奖金另按原账本及对齐账本各重做坏值回滚、修正和同库重跑。前一候选的 57 个薪酬浏览器用例已有逐项记录，本次按改动实跑 5 项企业前置和 6 项业务用例，涵盖两个桌面倍率、原薪标、薪酬计划、年薪核定及计薪归属。11 项均通过。附件同时保留更新固定原址时额外整组账本运行的进度，最终用例结果随 PR 留存。[原提交及本轮实测](data/227-compensation-relations/pay-original59-upgrade.json) · [逐项浏览器记录](data/227-compensation-relations/pay-browser-regressions.json)

与当时开放的 D 职级候选 5cb10d38 另做一次组合预演。相同的原 00059 通过，从现有职级库再升薪酬、从现有薪酬库再升职级的两个非空副本均可连续升级。两库各保留 208 份原件，004 目录分别为 20→0、18→0。本批正式目录和两处固定原址仍按上文实际主线统计。[两个独立发布次序](data/227-compensation-relations/pay-original59-upgrade.json)

对第 12 套历史库进行第一次升级时，隔离 PostgreSQL 容器的 64 MiB 共享内存只剩 3 MiB。00092 申请 32 MiB 共享内存时返回 SQLSTATE 53100，账本没有提交这次迁移。仅限制维护进程并行数，重试仍得到同一错误。随后恢复该参数，保留隔离数据库原卷，调整该私有实例的动态共享内存方式为 mmap。用同一失败的库从中断处升级，再在同库重跑，逐业务键与原始库核对。两个固定验收实例沿用原运行配置。[中断账本与同库恢复结果](data/227-compensation-relations/pay-original59-upgrade.json)

固定 4380 和 4521 均保留前版 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90`、角色和完整数据库，并用新构建独立恢复、升级两次，分别对账 208 和 40 份旧原件。两个原址各查回 18 份按日及历史配置。4380 另复核 25 个工资书签、25 份原回执和两项拒读。最终候选及其分片、合并树和主线 CI 见当前 PR。[工资验收](http://127.0.0.1:4380) · [配置验收](http://127.0.0.1:4521) · [PR #95](https://github.com/jacksonlee411/CHNHCM-P/pull/95)

## 7 目录连续翻页与撤权并发的复验

候选 `0ac68dd8a9d42bbb0ca6805086fd4f651ff0a726` 基于 `5eb1922d3cf00b539850707fb0336229e7a4f449`，远端 9 个 DB 分片中 8 个通过、16 个浏览器分片中 15 个通过。原 4627 安全管理 00059 已在原第 9 分片实际成功；另一个分片的 92 条历史账本全部通过。相同账本在本地首次整组达 55 分钟时限时已启动 82 条，随后在相同源码上分 31、31、30 条三组独立执行，92 个不同子例全部成功。[00059 实际复验](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47534424688/job/145721872385) · [92 条旧账本的远端记录](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47534424688/job/145721872362)

第 6 浏览器分片从薪酬计划组成项返回后，在进入工资组成员日历时卡在第 2 页。截图显示 75 条目录记录中的第 21–40 条，地址也是第 2 页。原用例用地址栏变化作为下一次点击的依据。本机记录到地址已进入第 2 页、分页控件仍显示第 1 页的区间为 164.2 至 285 毫秒。受控地在地址变动时立即发出第二次点击会停在第 2 页。普通鼠标按原地址判断的三轮与等待可见范围的三轮均到达第 3 页，远端的确切事件间隔未留存。修订 `91238c798654af8ae8d3e40a205eeb1cebb35c26` 加入首屏和每一页独立预期范围的可见断言，同时核对地址、对象、授权、历史、原行焦点和滚动位置。[失败分片及截图](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47534424688/job/145721872671) · [逐页范围与返回断言](../../tests/e2e/catalog-return.ts)

使用旧提交的独立检出，按正常菜单做五项前置及桌面、原生 200% 四类入口返回，实际通过 6 项、复现相同翻页失败 1 项。独立检出最初缺少版本信息，固定构建在启动浏览器前终止；补齐原提交和独立索引后重新运行。修订后的目录单文件共实跑 23 项；另一个新实例定向重跑前置与双倍率共 7 项，两组均通过。每个倍率均经薪酬计划组成项、工资组成员日历、付款行及成本凭证行，保留撤权拒读和返回定位断言。[浏览器逐项清单和原页位置](data/227-compensation-relations/pay-catalog-and-revocation-tests.json)

第 2 个 DB 分片的业务单元并发用例在 API 等待权限锁时准备撤权测试数据，出现 SQLSTATE 55P03、HTTP 503。该用例预期撤权事务先提交，排队的创建请求随即读取现行权限，返回 403 且业务单元写入为零。修订 `01125f770574a63a31dcb6163f6453cdc0bce2e6` 将撤权修订及策略号先暂存在持锁事务中，API 真实等待该事务的 PostgreSQL PID 后立即提交。保留业务锁等待上限、请求状态和严格输入断言。在仓外副本将撤权准备人为延长 2.35 秒，旧用例复现同一 503；新用例在相同准备耗时下仍得到 403 和零写入。未注入延时的原版在开发机按原样连续两次复现同一 503。修订后的同一用例连续三次通过 403、零写入和严格输入断言，另外两个使用锁等待助手的真实并发用例也通过。[失败分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47534424688/job/145721872391) · [撤权事务及阻塞方](../../tests/integration/bu_test.go) · [各次实库结果](data/227-compensation-relations/pay-catalog-and-revocation-tests.json)

本次复审涉及两处测试，已核对最终差异、产品事务的两秒锁等待合同、实际目录范围、两类失败及相关测试调用方。薪酬运行代码和迁移仍为 `f7b4bcbcacb7ccc8738aa7ffd47186e7efaa601a`，131 个清单行与上一候选逐字一致。两处固定原址继续提供该构建。最终预检、分片执行或原证据复用、合并树及主线回查随原 PR 留存。[逐列登记](../archive/plans/517-jsonb-column-remediation.md#column-register) · [PR #95](https://github.com/jacksonlee411/CHNHCM-P/pull/95)

## 8 职级与阶梯正式合入后的最终复验

D 树的职级与阶梯合入后，将实际主线 `a4c6e560e25c80a80da8ca5c43e87d93b989246c` 合入 C 树。薪酬产品为 `5ce8ea7894031fb75bf233b7b5337904a6b8ab7a`。第 1 节的二十个原业务键、所属身份、读写方及对账方法继续适用。第 5 至 7 节分别保留主线合流前的逐列目录、原安全管理 00059 首败以及目录翻页和撤权的修复。[PR #94](https://github.com/jacksonlee411/CHNHCM-P/pull/94) · [上一候选](https://github.com/jacksonlee411/CHNHCM-P/blob/b74a9c2923258ffafafe98767b0ef96fd4d107df/docs/verification/data/227-compensation-relations/pay-final-checks.json) · [本轮实测](data/227-compensation-relations/pay-final-checks.json)

| 评审 | 受评版本、触发及影响 | 处理与复验 |
| --- | --- | --- |
| 方案与来源 | D 已发布职级和阶梯原件。相同职级修订供多个来源使用，工资须继续取回当时采用。 | 以 D 实际提交 `f9d40cdb37e9b83d771048b23f6d3373176ac876`、原计划、按序阶梯及封存工资分别检查。四种升级次序均在本轮 96 个旧账本子例中实跑。申请晋升和录用候选职级、计划原适用范围及旧安全管理迁移另用专门用例检查。 |
| 迁移和读写 | 在原 C 候选 `f7b4bcbcacb7ccc8738aa7ffd47186e7efaa601a` 上接入 D 的 00097。存储准入的当前全集、旧账本及 97 依赖 91 涉及同一段 SQL。 | 合入提交 `5ce8ea7894031fb75bf233b7b5337904a6b8ab7a` 保留完整旧账本、97 的前置及每张表的物理检查，重新生成 sqlc。保留两支的迁移、完整 131 行分工与两个归档计划。 |
| 实库及业务 | 004 实际目录依次为 **20→10→5→0**，三批退出的完整列名分别为 10、5、5。 | PostgreSQL 17.10、18.6 分别新装和重跑。两份非空旧库分别在原始与主线对齐的账本上注入 18、10、2 条坏值，回滚、修正后同库重跑。208、58 份原件与各自成员相等。 |
| 最终候选 | 在实际主线上复核 `5ce8ea7894031fb75bf233b7b5337904a6b8ab7a` 的直接消费者、固定实例以及不同安装次序。 | 30 份非空来源含 28 种不同的完整账本，逐份连续升级两次，原始收件、工资采用和待收状态一一核对。18 个原件与权限专项、3 个下游专项通过。六份浏览器规格覆盖 57 个不同用例，共实跑 67 次。 |

按已发布的 D 来源和已完成薪酬迁移的 C 来源分别取回 208 份原件。两个方向均保留工资下发、原采用与顺序。两个历史样本各有 6 份职级来源、6 项修订，按原键内容相等。两库的阶梯样本均为空，另用独立业务样本在两个原来源共享同一修订时验证成员、排列和采用。[阶梯原成员实库用例](../../internal/bootstrap/staffing318_grade_upgrade_integration_test.go)

96 个旧账本子例分三组，以本次产品逐名实跑通过。另在本次产品实测四类目录办理、录用预留、晋升撤销和统一更正，覆盖桌面和原生 200%。其中晋升、录用的两个原生倍率用例首次因本机缺少 `Xvfb` 在进入业务前停止。将 Ubuntu 的虚拟显示和 X11 工具解包到本次独立目录，运行 `python3 scripts/check-x11.py` 通过后，从新建实例按原用例取得业务结果。并发撤权检查连续三次得到 403 且写入为零。[两种交付次序、完整账本及跨域用例](data/227-compensation-relations/pay-grade-joined-checks.json) · [主线目录 20 列](data/227-compensation-relations/pay-current-base.tsv) · [00096 后 10 列](data/227-compensation-relations/pay-current-before-00102.tsv) · [00102 后 5 列](data/227-compensation-relations/pay-current-before-00103.tsv) · [00103 后零列](data/227-compensation-relations/pay-current-head.tsv)

两处固定原址均备份上一构建、角色和数据库，再从备份实际恢复，并用正式 upgrader 连续升级两次。4380、4521 分别按原键核对 208、40 份原件。原地址各自核对 18 次按日与历史读取，4380 另核对 25 个工资书签、25 份原提交回执及两项拒读。记录中的最终候选、远端分片、合并树及主线 CI 随本分支 PR 发布。[工资原址](http://127.0.0.1:4380) · [配置原址](http://127.0.0.1:4521) · [逐笔工资采用](data/227-compensation-relations/pay-issuance-consumption.json) · [逐项浏览器实测](data/227-compensation-relations/pay-browser-regressions.json)
