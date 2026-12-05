# CHNHCM-227 薪酬与适用配置二十五列关系化实施计划

## 1 办理结果和开工基线

薪酬经办人可从薪标、计划、个人授予及工作表查回保存当时的依据、金额和成员。工资经办人以原下发号和序号补拉，取得当时生效的报价和所属任职。原件和提交结果按读取时的权限开放。[分工](../../plans/517-jsonb-column-remediation.md#column-register) · [配置合同](../../specs/m09/211-compensation-configuration.md) · [核定](../../specs/m09/216-assignment-base-pay-contract.md) · [下发采用](../../specs/m10/221-award-delivery-adoption.md) · [周期](../../specs/m09/222-compensation-cycle-allocation.md)

本机固定树为 `/home/jason/projects/CHNHCM-P-wt-dev-c`。开工 HEAD 为 `ca03271eac26f464dc7674c8155ce4ea733b2255`，工作区及未跟踪清单为空，无同源开放 PR。两份原 stash 分别是基于 8960695 的八文件差异及基于 050a7f2 的 208 工作。先快进远端 C 的 25 个提交至 `a0fac768c6fa10fa23f004638f205ec146c84f13`，再快进主线。开工 main 和同步后 C 均为 `69c62463d93e08ac13705b5a473643028551549f`，祖先检查成功。

在本树专用 PostgreSQL 17.10 用该提交编译的正式 upgrader 新装，goose 有初始化行 0 和 00001 至 00088。004 第 2 节 SQL 导出的 131 行与已登记 TSV 按完整四列逐字节一致。C 认领的 25 个全名均在，其中 M09 有 23 列，X02 有 2 列。开工已销项 0，增项 0。[目录 SQL](../../verification/004-jsonb-column-review.md#2-如何复查物理列) · [相同的开工导出](../../verification/data/517-document-columns/after-00088.tsv)

<a id="column-design"></a>

## 2 逐列事实、替代结构与独立预期

下表的每个主键和外键均以客户实例为首列。记录修订由对象、记录及修订定位，版本、任职、名单、工作表行和提交号均沿用原标识。金额的分值用整数，报价、比率和系数按原小数精度保存。读取方继续执行 Go 合同中的按对象、人员范围、字段及历史权限裁剪。

| 完整物理列 | 旧形态、事实与目标 | 写入、直接消费与迁移前后核对 |
| --- | --- | --- |
| compensation.raise_cycle.policy | 周期对象的名称、财年起止、生效日和开闭日进入周期列。 | 建册 → 工作表、增资测算。按周期比较财年边界和两种预算口径。 |
| compensation.raise_line.basis | 冻结行对象的任职来源、原核定号与修订、计划、月薪分值、待补原因进入原行。 | 建册 → 工作表和确认。缺原基薪的行保留零额及原因，更正薪资后仍查冻结来源。 |
| compensation.raise_allocation.parts | 数组按行号、分配版本及原序号存理由、拨付号、月增分值。 | 分配、释放和确认 → 工资核定理由。相同拨付号的两笔理由及顺序均可还原。 |
| compensation.raise_allocation.costs | 对象以拨付原号为键，逐行存工作表行、分配版本、池原号及影响分值。 | 分配 → 池余额和预算流水。释放与确认分别与原预占对账，两个池分别计数。 |
| compensation.raise_receipt.fact | 按办理人和提交号保存周期、可空行、分配版本及核定修订。 | 建册、分配、确认 → 回执。用原确认号找到同一后继核定，重送不再预占。 |
| compensation.grade_rate_revision.fact | 记录对象的日期、动作、状态、原因、定额或区间、采用的职级原名及修订进入薪标原修订。 | 薪标维护 → 制度引用、历史和列表。逐版核零额、无指导值、前后职级原名。 |
| compensation.grade_rate_version.operator | 来源版上的主体、显示名、登录名、身份类别及依据单列。 | 薪标保存 → 历史。缺名、空名及当时名称按原版比较。 |
| compensation.grade_rate_receipt.result | 提交结果、原号、适用引用、失败、动作和授权字段清单按提交保存。 | 薪标确认 → 重送及查回。无变化、删除、失败和未应用均与原号一致。 |
| compensation.grade_rate_outbox.event | 不可变来源下的类型、原版本及记录号由该事件和对应版给出。 | 薪标保存 → 事件读取。检查同一薪标的两次变更分别还原各自版本。 |
| compensation.plan_revision.fact | 修订单列记录、时间、名称、范围原版。有序组成项、薪标采用、基准组及有序成员以原计划修订为父。 | 计划维护 → 候选、核定、计酬项目。调序或去掉成员后，两个版本分别按原序核对。 |
| compensation.plan_version.operator | 推进计划来源时保存主体、显示名、登录名、类别及依据。 | 计划保存 → 历史。按来源取当时主体，撤回办理人字段读权后隐藏。 |
| compensation.plan_receipt.result | 每笔计划提交保存原结果、引用、失败和字段清单。 | 计划变更 → 原件和查回。以删除前后两个提交分别核对选中原修订及可读字段。 |
| compensation.plan_outbox.event | 计划来源变更事件的原版、记录号及发布类型。 | 计划保存 → 原事件重放。按计划和来源版核对原记录号。 |
| configuration.plan_scope_version.policy | 范围版单列方式与观察期间，成员按企业、计划、范围版及序号保存维度、组、排除和目标原采用。 | X02 保存及判定 → M09 选制度、奖金名单。相同来源修订被两版引用时按各自范围重建顺序及命中。 |
| configuration.plan_recommendation_revision.entries | 每版数组的计划、级次、原名、计划与范围修订，按序存行。 | X02 推荐维护 → M09 候选。相同优先级核对原次序，旧生效日及删除回执可查。 |
| compensation.award_revision.adoption | 核定原版的计量、全职金额和系数、任职、计划、组成项、薪标、目标及原采用分为具名列与修订明细。 | 任职定薪 → 对照、调薪、下发。任职或制度更正后按原核定修订取当时金额与依据。 |
| compensation.award_comparison.operator_snapshot | 在任职、核定及修订的对照行保存办理人当时五项身份信息。 | 定薪、撤回 → 统一变更日志。核早期简略操作者及可空显示名。 |
| compensation.award_delivery.envelope | 原下发版固定任职、前驱、期间、用途、动作及时间，原报价、有效报价和计算步骤随版。 | M09 下发 → M10 连续采用。先到三版、再补二版，按原身份核对前驱及报价。 |
| compensation.allowance_revision.fact | 在待遇修订存资格、范围、约定、发薪任职、期间、撤回、原报价及归属明细。 | 待遇核给 → 原件及重分段。改派后原修订仍指向原任职；撤去金额权复查原件。 |
| compensation.allowance_outbox.envelope | 按待遇来源与下发版存事件头、报价、有序有效段及各段计量和计算步骤。 | M09 改派或制度调整 → M10 补拉。按原版核各段任职及金额，保留旧采用。 |
| compensation.bonus_cycle.policy | 周期保存计划、组成项、各观察日、资格、预算、个人上限及参与配置。 | 奖金建册 → 名单、结案、池余额。无个人上限和零上限分别保留，实际结案取原结案记录。 |
| compensation.bonus_roster.basis | 每名单版存选中任职、基薪及制度原版、系数和金额；候选任职、组和服务月份按原版分行。 | 冻结及刷新名单 → 预占、授予和历史。多个任职共享修订时核各名单所属成员及顺序。 |
| compensation.bonus_grant.fact | 首次授予行存受益人、发薪任职、组成项、金额、日期、名单及分配版。 | 逐行授予 → 工资原件。按原授予号核受益人、金额和原发薪任职。 |
| compensation.bonus_grant_revision.fact | 后继授予的原号、版号、前序、撤回、金额和准确名单与分配版具名保存。 | 授予更正 → 工资差额及历史。核历史授予与后继的金额及任职，逐笔比较采用。 |
| compensation.bonus_receipt.fact | 按办理主体和提交保存动作、周期、行、名单版、授予原号及修订。 | 奖金办理 → 原提交查回。结案只返回周期及动作，退出名单保留行和版本；重复提交不另作授予。 |

## 3 实施与联验次序

先处理可独立交付的调薪五列。薪标与计划及 X02 的十列一同核对计划采用；核定、下发及待遇五列核对 M10 已有采用；奖金五列核对名册、预算及原授予。后续批次沿用最新含分工主线及实际公开号簿依赖。F 的任职与出勤分别用已公开的任职来源和工作量原版联验；A 的工资采用以同一下发原号、版本、前驱及用途重放。各域各自保存来源或采用。[合同](../../specs/m10/221-award-delivery-adoption.md#receipt)

## 4 第一轮方案评审与复查

在开工提交按薪酬保存、修订、日志、原回执、事件补拉、工资试算和封存的 Go 入口走查。发现工作表的两条增资理由可以使用同一拨付号，按拨付号合并会丢理由及分录顺序，故增资明细按序、池影响按拨付号分存。薪标与计划的失败回执还保存提交所需字段，直接从当前配置推断会改变历史读取，须核旧字段清单及现权。配置推荐的按日视图投影了旧数组，须随关系明细切换。以上为设计复核，尚待旧库及产品验证。[分配写入](../../../internal/contexts/compensation/infra/postgres/raise_allocation.go) · [薪标及计划回执](../../../internal/contexts/compensation/infra/postgres/receipts.go) · [推荐读取](../../../internal/contexts/configuration/infra/postgres/recommendations.go)

## 5 验证及交付条件

各迁移由正式 upgrader 在一个事务执行。按完整业务键核对旧形态及具名事实，未能无损解释的形态报物理列、影响行数并回滚。独立旧库留存原账本和原件，验证修复后升级、同库重跑及新装；正常 API、现权、原号重试、冲突回滚及直接消费均按上表的预期验证。通过后更新本树的固定验收入口，先保存可恢复构建、数据及原书签。每批复核最新主线、CI 实跑与合并后状态，再更新号簿及 517 对应行。[验证规范](../../governance/137-actions-and-validation.md) · [运行交接](../../adr/003-implementation-stages.md#acceptance-environment-update)

## 6 执行关闭与规则去向

调薪 5 列通过 00090 交付，主线合并提交为 `5eb1922d3cf00b539850707fb0336229e7a4f449`。其余 20 列在 `ca2b8690a3838fdc731f2ad64c9184e01e74eb90` 完成 00096、00102、00103 的迁移和所有直接读写切换。实际验证及固定环境的重查记录由两份报告持有。[调薪逐列实测](../../verification/227-raise-relations.md) · [薪标、工资与奖金逐列实测](../../verification/227-pay-relations.md)

复核了第 2 节的 25 个事实、读写方、采用与对账键，第 3 节的上下游边界及第 5 节的验证条件。薪标和计划由 211、按任职核定由 216、待遇与奖金由对应 M09 对象合同继续维护，工资领取下发依 221。原修订、顺序、幂等及存储布局的通用约定由 004 与 120 继续维护。该计划中的拆批、迁移号及按日数据均为本次执行记录。后续用户验收或再次更新 4380、4521 时由固定 C 树复核，整仓数量由 517 的 F 树负责人按实库差集汇总。[领域目录](../../specs/README.md) · [存储归属](../../architecture/004-repository-layout.md) · [按日技术合同](../../specs/m02/120-dated-maintenance-technical-contract.md)
