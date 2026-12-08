# CHNHCM-318 职级、职级阶梯十八列升级与验收

## 1 版本与预期

职级与阶梯的产品提交为 `3bab67afd47458ed97de3bb00b18ac9fa14ca75c`。公共固定工作树 `wt-dev-d` 接入调薪主线后的受测产品为 `3c5cb27bbbc54c13cc1afb238c4ea6801d0b6b42`。迁移 00097 依赖 00020 的原职级采用及来源清单，并沿用 00091 已接入的 M03 共用存储。经办人更正名称、日期或阶梯内的职级顺序后，原标识必须打开原来源的记录。即使两个来源包含同一修订，每个来源也应显示自身的职级成员、位置和原采用。失去职级历史权时保留获权内容，隐去受限成员和顺序。[职级与阶梯合同](../specs/m03/310-grade-ladder-contract.md) · [原始逐列设计](../archive/plans/318-staffing-column-remediation.md)

## 2 逐列业务事实

各格给出 00088 职级旧库 / 00091 职级和阶梯旧库实际对过的行数。00088 旧库由原程序的按日维护用例写成。00091 旧库来自阶梯的成员重排用例，先前已由真实 upgrader 接入额度四列。两库分别保持原实例、授权、记录、会话草稿及提交身份。新旧 SQL 都按业务标识排序，原序列按元素次序比较。下表给出字段对照，原件、数量和摘要用于按对象复核。[逐表摘要和 HTTP 结果](data/318-staffing-columns/grade-upgrade.json) · [旧键、类型、缺省、显式空及空集合](data/318-staffing-columns/grade-shapes.tsv)

| 职级物理列 | 行数 | 职级阶梯物理列 | 行数 | 目标字段、写入方及直接读取方 | 查回身份和逐行判定 |
| --- | ---: | --- | ---: | --- | --- |
| `staffing.grade.head` | 1 / 2 | `staffing.grade_ladder.head` | 0 / 1 | 两类主表的 `source_id/source_no` 由 M03 保存事务移动。`grade_current`、`grade_ladder_current` 按该指针读取。职务配置详情、薪标与任职选择使用相应原标识。 | 实例和对象。企业、编码、原头 ID、来源序号、首日起保持一致，以该来源成员有序重构全部记录。 |
| `staffing.grade_source.snapshot` | 7 / 2 | `staffing.grade_ladder_source.snapshot` | 0 / 3 | 两类 `_source_record` 由 M03 按 `source_id/ordinal` 写入 `record_id/revision`。历史详情、重建和原采用读取这份成员。阶梯另按来源和记录取 `grade_ladder_grade_manifest/member` 的位次及采用。 | 实例、对象、原来源、序位和确切修订。逐份比较记录、日期、审计、名称及空值。 |
| `staffing.grade_revision.fact` | 11 / 2 | `staffing.grade_ladder_revision.fact` | 0 / 3 | 两类 `_revision` 由 M03 保存日期、`operation_type/operation_reason/reason_label`、`name/name_en/description` 和办理摘要。职级候选、准确采用和更正前后对照读取同一修订。 | 实例、对象、记录、修订及首次产生来源。日期、结束日、类型、原因及当时标签、名称、说明、审计时刻逐项一致。 |
| `staffing.grade_read.fact` | 3 / 2 | `staffing.grade_ladder_read.fact` | 0 / 1 | 保存和重建写两类 `_read.revision`，以原复合键联 `_revision`。按日列表、管理授权的职级目标、职务和阶梯候选、任职及薪标读取当前期间。 | 实例、对象、当前来源、记录和修订。原索引的有效期和启停状态，以及当天选中的记录值完全一致。 |
| `staffing.grade_source.operation` | 7 / 2 | `staffing.grade_ladder_source.operation` | 0 / 3 | M03 在两类 `_source` 单列 `input_action`、期望来源和修订、原输入及各修改项的存在标记。原表单的职级按 `_command_grade.is_change/ordinal` 保存。日志读原动作，提交恢复读原提交。 | 原来源下核对原命令、提交摘要、动作、期望来源、选中记录及修改字段，保留显式清空及有序提交的职级。 |
| `staffing.grade_source.operator` | 7 / 2 | `staffing.grade_ladder_source.operator` | 0 / 3 | 发布事务以 `operator_subject/name/login/kind/evidence` 与可选字段存在标记保存当时办理人。原来源日志读取这份原件，当次读取授权决定可见字段。 | 同一原来源逐项核对主体和当时的办理人资料，包括可空的登录或显示名。 |
| `staffing.grade_selection.query` | 1 / 1 | `staffing.grade_ladder_selection.query` | 0 / 1 | M03 的 `SaveDraft` 写两类 `_selection` 的具名筛选、排序和分页列。`Draft`、固定选择导出和取消使用原会话、草稿及修订。 | 实例、会话、草稿及其修订。保留筛选、业务日、成员、排除成员、次序、期限和取消状态。从原会话导出，旧新 CSV 相同。 |
| `staffing.grade_outbox.event` | 7 / 2 | `staffing.grade_ladder_outbox.event` | 0 / 3 | 与来源同一事务写两类 `_outbox.event_type`。从同实例、对象及来源读取原序号、动作、提交号，供源事件查回和重送。 | 实例、对象及原来源。类型、来源序号、原提交、动作和对象标识均与旧事件相同。 |
| `staffing.grade_terminal.result` | 9 / 2 | `staffing.grade_ladder_terminal.result` | 0 / 6 | `Close` 按两类 `_terminal` 写 `outcome/result_action`、来源、选中或已删除的记录及修订、失败状态与详情。`Terminal` 和原提交查回读取所在主体的结果。 | 实例、原主体和提交。核对摘要、当前或已删记录的原修订、历史来源、错误及关闭时刻。 |

职务与阶梯的职级资格、授权及薪标均从 M03 公开端口获取。按日资格读取当前修订，原回执和已采用的来源继续用原版本读取。[按日查询](../../db/queries/staffing/queries.sql) · [管理授权目标](../../internal/contexts/staffing/infra/postgres/management_targets.go) · [薪标职级来源](../../internal/contexts/staffing/infra/postgres/compensation.go) · [职务和阶梯的采用](../../internal/contexts/staffing/infra/postgres/members.go)

形态复核在旧程序另外建立空条件和五项筛选的选择草稿，实际清点职级与阶梯 97 个文档值。清单按完整列和字段路径分别计数对象、数组、标量、显式空值、空集合，以及同层父对象里缺少该键的次数。额度两套旧库的 205 个文档值另表保留。[四个额度列的旧键统计](data/318-staffing-columns/quota-shapes.tsv)

00088 → 00097 对照 30 份 HTTP 结果。00091 → 00097 对照 36 份，另核对职务的 3 份清单和 4 条原职级采用，以及阶梯的 3 份清单和 6 条原职级采用。两库逐项比对原管理员与只读者的列表、当前、按来源详情、操作日志、原回执及管理员草稿导出，响应状态和内容均相同。另设撤权场景单独检查拒绝或字段裁剪。

主线接入工时发布 00089 后，从同时含 00089 和 00091 的两个非空原库再次升级。职级的 30 次、职级阶梯的 36 次 HTTP 返回值与状态均和升级前一致，004 目录从 126 列降到 108 列。两个独立库均按原会话和原提交取回历史。

任职与占编规则 00093 随 [PR #86](https://github.com/jacksonlee411/CHNHCM-P/pull/86) 合入 main `13d652313d32636c2877066675d13bb580900749`。从包含该规则、额度 00091 和工时 00089 的两份非空原库再升 00097，复核相同的 30 次职级和 36 次阶梯 HTTP，以及原修订、成员和筛选草稿。004 目录从 125 列减到 107 列，退出的恰是本批十八列。

B 树的法律实体支付用途 00094 随 [PR #84](https://github.com/jacksonlee411/CHNHCM-P/pull/84) 合入。由 00089、00091、00093、00094 原账本再次升级 00097，004 清单从 124 降到 106，仅退出本批十八列。两个非空库分别核对 30 次职级以及 36 次阶梯 HTTP，另对一千对象库的六类事实逐键比较，首遍升级 15.187 秒，同库重跑通过。

在同时含职级、阶梯、原职务及额度的旧库，预演 B 的 00099、E 的 00098/00105 和 F 的 00095/00100/00104。B 两个升级方向各从 106 列降至 88 列，分别退出 18 个计划字段。每库逐值核对 30 个职级与阶梯、39 个分类与职务以及 47 个额度响应，另有八份原提交重送。E 预演中首次从升级前筛选草稿导出时返回 503，因锁定语句使用的表别名未在职级查询中声明。修正共用读写合并后，重新还原整份旧库，以原会话、原草稿及原断言完成复验。E 与 F 两个试验各保留 30 个职级与阶梯、53 个职务与岗位及 47 个额度响应，并重新提交原来的四份职级与阶梯请求。E 的目录为 106 → 85，F 为 106 → 88。[三支来源和原回执的版本、行数与摘要](data/318-staffing-columns/grade-peer-upgrades.json)

另一份旧库来自原程序的正式职级容量测试。备份时有 1,000 个职级、1,760 条不可变修订、1,380 份来源、1,380 条当前记录、1,380 份事件和 1,380 份回执。逐行按完整业务键比较原值，六组 SHA-256 全部相等。增加迁移结束时的 PostgreSQL 统计更新后，该份旧库的正式升级用时 9.381 秒，同库重复运行通过。使用同一份历史数据查询一个包含 20 条记录的职级时，统计更新前的实际执行计划按企业扫描并剔除 999 个其他职级。更新后按对象主键定位，共享缓冲区命中由 191 降至 70。[完整行数与摘要](data/318-staffing-columns/grade-upgrade.json)

## 3 评审、首败与复验

1. 逐列方案登记于提交 `504ff3a3536238c6bcc0e8fad17ac2af4e2bbcc8`，分工起点为 `69c62463d93e08ac13705b5a473643028551549f`。沿职级、阶梯、职务采用、授权可选范围、薪标及任职选择的接口检查。只按修订最初的来源取成员，会漏掉后来来源引用的相同修订。每个来源按自己的序位记录记录 ID 和修订，阶梯另外按该来源下的记录查回已有职级清单、顺序和原采用。[业务计划](../archive/plans/318-staffing-column-remediation.md) · [不可变修订及成员](../../db/migrations/00097_staffing_grade_columns.sql)
2. 实现核对共享 Store 的 Load、Save、Sources、Terminal、Close、Draft、SaveDraft、重建、sqlc、管理授权选择及薪酬采用。发现变更日志曾按现在的命令结构解析整个旧提交。旧表单含已退出的英文名称时，真实旧程序返回 503。修改后只读原动作，两个原英文输入仍由具名字段原样恢复，普通用户的日志返回 200 且按当前字段权展示。复核直接读库的容量及重启用例，改用具名终态和新来源明细。相应实现版本为 3bab67afd47458ed97de3bb00b18ac9fa14ca75c。[读写实现](../../internal/contexts/staffing/infra/postgres/grade_storage.go) · [日志入口](../../internal/contexts/staffing/infra/postgres/store.go)
3. 实库刻意在两个职级来源的原命令加入未知键。修复后另测两个来源的办理人标识类型错误，再通过触发器漏回填第二来源。三次均返回对应物理列及行数，旧来源、旧列和账本未变。取消故障后同库连续两次升级，逐行一致。另在旧阶梯试样上破坏一份成员摘要，00097 报告一个原来源清单无法对齐，账本仍为 00091。原摘要修复后升级和重跑均成功。将两个旧来源设为共享同一原修订，分别有两个反序的职级，升级前后的原来源详情均保持各自顺序及准确采用。[故障注入及共享修订用例](../../internal/bootstrap/staffing318_grade_upgrade_integration_test.go) · [历史边界实测](data/318-staffing-columns/grade-history.json)

   历史 SQL 改用两种对象各自的原来源视图。首轮普通 API 角色无新视图的 SELECT，旧日志或历史详情返回 503。00097 补齐两个视图的实际读取权，存储准入新增授权检查和撤权负例。两个 318 专项及上述 66 次旧新 HTTP 对照在修复后通过。


   原表单职级 UUID 允许大小写混合。旧程序正常创建和更正两个阶梯来源，四个原输入中各保留经办人提交的拼写。第一版具名存储将 UUID 规范化，00097 对两行原命令报错，完整 125 列目录和原账本保留。修复后使用规范 UUID 指向真实职级，另以具有同值约束的 `submitted_spelling` 保留有差异的原拼写。两次升级、两份历史和两次原号重送均通过，四项原输入摘要相同。

   职级更正后可由 Go 已判定的整条时间线补齐当前投影。独立用例先创建 20 段，移去一行当前索引，再由普通更正入口保存末段。实测 20 行投影齐全，19 个修订复用，漏行的日期及状态恢复，旧来源和记录值相同。首次断言连同“现在的头版本”一起比较，按 310 的历史响应合同改为分别核对原来源、内容和当前头，原用例复验通过。一次包含两个源的批量写入中，只要有一个源已发布，整批必须回滚。三个受测插入路径覆盖混合新旧来源、当前事务内刚发布的来源、正常未发布来源。

   把来源封口检查改为按本条语句内涉及的来源校验。七轮相同的 20 行和 100 行插入并回滚，触发检查分别从 20 次、100 次减少到各一次，执行时间中位数分别由 45.476、201.340 毫秒变为 12.201、28.830 毫秒。另从原 00089、00091、00093 账本复验最终代码，30 次职级和 36 次阶梯 HTTP 都与原程序相同。1,000 对象库从原账本运行两次，第一遍用时 14.308 秒，原六类逐键摘要相同。[原输入、封口及投影的复验](data/318-staffing-columns/grade-history.json) · [两原库及一千对象对账](data/318-staffing-columns/grade-upgrade.json)

   上述首败的交付修复集中在提交 `3bab67afd47458ed97de3bb00b18ac9fa14ca75c`。`unit.Sources` 按原动作读取日志，`grade_submission_values` 和提交成员表保留输入与原拼写，`queueGradeRead` 从本次判断的完整时间线恢复读投影。`seal_grade_source_member` 在来源发布后封住成员，存储准入同时检查历史视图读权和 00091 前置。上述回归分别由 318 的旧库、原阶梯及投影测试复验。[读投影与来源写入](../../internal/contexts/staffing/infra/postgres/grade_storage.go) · [视图、原命令与封口约束](../../db/migrations/00097_staffing_grade_columns.sql) · [存储准入](../../internal/bootstrap/runtime.go) · [318 实库用例](../../internal/bootstrap/staffing318_grade_upgrade_integration_test.go)

4. 已在含额度 PR #90 的 main `d290a6ffc5564d05c51ab0321552cdafc1f855fd` 上验证产品提交 `3bab67afd47458ed97de3bb00b18ac9fa14ca75c`。重新核对共享 M03 的读取、准入、视图、外键、原主体回执以及 B、E 已合入的生成物与登记，按原业务键复查工资和任职采用。最终候选的本地预检、PR 门禁和主线运行以本批 PR 中的 head、base、候选树及分片为准。

## 4 实际用例与固定环境


在 `smoke-318-grade-x8bth0` 的原数据副本（56697、56547、56877）运行桌面 Chromium。从菜单新建职级、撤权后处理草稿、跨页选择和 CSV、阶梯两角色原生缩放五项首轮通过。丢失响应自动恢复用例首轮停在登录前的临时服务校验，原命令单例复验通过，并核对只有一份来源。同名阶梯成员换序首轮在进入更正时达到整例 30 秒。复验已核对换序前后的两组值，在撤去职级编码读取权后刷新时再次达到整例时限。使用同文件其他多步骤用例的 90 秒总预算，保留原断言与每次等待，旧值、新值和撤权后的两组显示均通过，一次诊断 48.2 秒，修改后普通命令 38.2 秒。该预算仅用于整个浏览器流程。接口容量按 309 各组原目标另验。[七项浏览器用例与首败](data/318-staffing-columns/grade-browser.json)

当前产品在正式 PostgreSQL 的独立新装库运行 upgrader 两次，所得 004 目录为 25 列。在含 00097、缺 00091 的实验副本上正式程序拒绝升级，补回原账本后再次升级两次。在非空职级旧库分别引入两行未知提交键和一行漏回填，正式 upgrader 报出具体字段与行数。两次失败均逐表确认原业务行、物理列和账本保持。修复原件后在同一库升级和重跑，职级 30 次、阶梯另一份原库 36 次响应均与原程序逐值相同，43 → 25 只退出 18 列。千对象旧库以完整业务键排序后的全部值和六类摘要一致。[当前正式程序及全部旧库](data/318-staffing-columns/grade-upgrade.json) · [最终 004 目录](data/318-staffing-columns/after-00097-3bab67afd474.tsv)

在 `3bab67afd47458ed97de3bb00b18ac9fa14ca75c` 对下列真实数据库与业务入口运行 `go test -tags=integration -p 1 -count=1 -v ./internal/bootstrap -run <记录的用例>`，实际通过 12 项，包括旧发行备份 26、27 两个子用例。命中 TestStaffing312OriginalPositionMembersUpgrade、TestClassificationColumnsUpgradeAndRollback、TestCompensationGradeCoverageAndOrigins、TestHire400PositionBackups、TestStaffing307ImmutableRebuildAndRestart、TestStaffing309DatedMaintenance、TestStaffing310GradeGuardsWithoutReadProjection、TestStaffing310CollectionsAndSeals、TestStaffing318GradeRequiresQuotaPredecessor、TestStaffing318GradeUpgrade、TestStaffing318OriginalLadderMembers、TestStaffing318GradeProjection。另用旧岗位、额度、分类和支付用途的非空库核对 53、47、39、16 个响应、30 个职级响应和原单重送。另外四项直接消费者实跑覆盖岗位采用的实际职级、晋升同日来源、薪标办理、基本工资的主管授权与仅换职级的原前驱。这四项的预演中，独立通知子例准备入职样本时等待响应头超过原客户端 10 秒，当轮未进入晋升断言。同一程序和原断言单测该子例通过，首轮与复验分别登记。七个职级 Chromium 专项完成，原生 200% 使用真实桌面浏览器。[业务用例及逐轮浏览器结果](data/318-staffing-columns/grade-browser.json) · [跨域原采用](data/318-staffing-columns/grade-peer-upgrades.json)

004 目录以公共 D 树开工时的 00088 和额度批 00091 为分列基线。00091 到 00097 的 127 行减为 109 行，减少的完整物理列恰为上表十八列，新增为零。PostgreSQL 17.10 的原 00088 库和 PostgreSQL 18.6 的独立新装均由正式 upgrader 升级及重跑，目录相同。[额度批目录](data/318-staffing-columns/after-00091.tsv) · [两批后目录](data/318-staffing-columns/after-00097.tsv)

固定环境 `m01-profile-current-d` 使用 Web 45317、API 45318、DB 48317，实库版本为 PostgreSQL 18.6。保留原构建及备份 `318-before-grade-00097-4x3fc_oi`，转储 SHA-256 为 `f941fbc81811fad20d91a811a584936b3ecf03bff0a12c3e5a2d10f809b66825`。先在独立副本升级与同库重跑，再部署到原地址，固定构建为 `3c5cb27bbbc54c13cc1afb238c4ea6801d0b6b42`。admin 与 reader 各六项响应相同，两份原书签均打开原档案，原有三个 M03 入口继续按既有授权裁剪。非空职级与阶梯在独立库和专项浏览器验证。[固定环境与额度主线验收](data/318-staffing-columns/grade-fixed-and-quota-release.json)


### 4.1 同机负载诊断与原回执恢复

在同机其他工作树继续工作期间显式运行 `CHNHCM_GRADE_CAPACITY=1 go test -count=1 -tags=integration -run '^TestStaffing309Capacity$' ./internal/bootstrap`，以及 `CHNHCM_GRADE_G2_CAPACITY=1 go test -count=1 -tags=integration -timeout=4h -run '^TestStaffing310Capacity$' ./internal/bootstrap`。组内每项各 100 个正式 HTTP 请求，预热单列。原未整改的职级程序有 1,200 个请求，单会话六组中一组达标，20 会话六组均超出目标。初版 00097 职级同样为 1,200 个请求，单会话六组均达标，20 会话六组均超出目标。各轮语义错误均为零，保留了非零结束状态。

具名视图和统计更新后的 G2 诊断含 5,300 个正式请求和 1,094 个预热，53 组语义错误均为零。52 个有时延目标的组中，8 组达标、44 组超标。随后四次真实 DB 与 API 重启，按原号逐笔查回职级 1,745 份（含原拒绝 102 份）、阶梯 1,227 份、职务 1,885 份、职务系列 1 份，合计 4,858 份。全部原来源及不可变历史摘要相同，新增来源和回执均为零。该轮运行早于最终的写入和封口调整，正式独占时段另记。[每次请求、CPU、库内参数、首败与恢复计数](data/318-staffing-columns/grade-capacity-diagnostics.json.gz)

### 4.2 独立运行的正式容量验收

首次两台托管机检出产品 `3bab67afd47458ed97de3bb00b18ac9fa14ca75c`。G1 在创建样本后的首分钟再次为管理员准备二十个独立会话，第 21 次登录触发同账号每分钟二十次的限制，返回 HTTP 429，预热与正式采样均为零。G2 在另一台机器完成全部 53 组和 5,300 次采样、四次重启，原时延目标全部达成。[首轮运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47512164550) · [两组首轮结果](data/318-staffing-columns/grade-hosted-capacity-first.json) · [首轮原始观测](data/318-staffing-columns/grade-hosted-capacity-first.json.gz)

修复提交 `f0ed42d330f06b3956e85683d6ad4cfe9348ee75` 只调整两个集成测试的准备阶段。造数完成后等管理员的初次登录移出一分钟窗口，再从原登录入口为 admin、reader 各取得二十个独立会话。两台新的独立托管虚拟机从该提交编译用例，各自核对与业务产品 `3bab67afd47458ed97de3bb00b18ac9fa14ca75c` 的文件差异以及 PostgreSQL 镜像摘要。G1 的 12 组、1200 个正式请求和 G2 的 53 组、5300 个正式请求均通过。G1 在正式采样前实际等待 16.979671956s，G1 和 G2 的预热分别为 252 和 1094 次。两组语义错误分别为 0、0。G1 完成 1 次实际重启对账，G2 完成 4 次，分别按原号查回 1643、4858 份回执，原采用逐份保持。运行记录包含逐组 p95、原目标、机器资源、PostgreSQL 设置及计时样本。[独立容量运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47515337636) · [各组汇总](data/318-staffing-columns/grade-hosted-capacity.json) · [逐次计时和真实重启证据](data/318-staffing-columns/grade-hosted-capacity.json.gz)

实际接入 [调薪 PR #88](https://github.com/jacksonlee411/CHNHCM-P/pull/88) 合并提交 `5eb1922d3cf00b539850707fb0336229e7a4f449` 后，最新主线为 `5eb1922d3cf00b539850707fb0336229e7a4f449`。D 的合流产品为 `3c5cb27bbbc54c13cc1afb238c4ea6801d0b6b42`。共享存储准入的两处合并段保留 00090 对 00085、00097 对 00091 的依赖。实测此产品的新装两升和缺少 00091 的原库拒绝、修复重跑，两份非空旧库的 30、36 个原响应和 1,000 个对象的六类摘要均相等。固定库备份还原后区分来自 C 的 5 列和来自 D 的 18 列，004 为 43 → 38 → 20。在真实合流程序上再测两种升级顺序各八项薪酬及职级结果、16 个 DB/API 根用例、真实 00026/00027 子用例及 `make check`。合流提交也在两台独立托管机器直接编译和运行原有 G1、G2。G1 的 12 组和 G2 的 53 组通过全部 6,500 次正式采样，四次阶梯专项恢复及一次职级恢复的原件均逐份对账。涉及新准入的启动、重启和直接消费者已在此提交重新验证。[合流产品容量运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47520728427) · [合流实跑清单](data/318-staffing-columns/grade-hosted-integrated-capacity.json) · [合流原始样本](data/318-staffing-columns/grade-hosted-integrated-capacity.json.gz) [合流实库与原采用](data/318-staffing-columns/grade-upgrade.json) · [最终完整系统目录](data/318-staffing-columns/after-00097-3c5cb27bbbc5.tsv) 固定原址先验证职级批 43 → 25，原构建和转储 `318-before-grade-00097-0oxkpr1o` 的 SHA-256 为 `82ae29af8e6fc70a92223fb36e838481ba07537194ae778d4a749ddc3d61d2bf`；主线前进后再从该环境升级 25 → 20。两次都核对同一 admin、reader 和两份原书签。

从调薪 PR #88 的候选 `7ff3973bc34dd185f198b817b0631f82a05731c2` 与本批测试提交 `f0ed42d330f06b3956e85683d6ad4cfe9348ee75` 单独生成组合预演树 `75f6e790826d61fe26deae78ba1dd6175772d7f7`。其准入同时保留调薪、职级和额度的已交付前置。实测两份带原档案的调薪库在 00097 前后分别有 30、36 个职级与阶梯响应，004 目录 38 → 20。另由两版原程序分别办理任职职级、两条基本工资核定、财年调薪、阶梯换序，从各自原账本双向升级、各重跑一次。D 后接 C 的目录为 25 → 20，C 后接 D 为 38 → 20。每个方向八项原业务结果逐值相同，含原职级、原顺序、原回执和三笔试算金额。两份刚恢复的样本在各自原版本首次读取冻结工作表时均返回 503。数据库记录 D 原库的授权查询被请求取消，C 原库报告 M02 依赖暂不可用。D 在同库按原限时复验通过。为两份恢复库更新统计信息后，按原账号、原限时重跑两个方向。组合预演的调薪工作表、异常回滚与修复用例均通过。[双向账本与两版原程序](data/318-staffing-columns/grade-peer-upgrades.json)

交付登记第一次生成目录时缺少 014 要求的证据位置，随后文档检查发现两个容量小节缺少编号。登记已补为 `mixed`，容量记录分别归入 4.1 和 4.2。逐列对照、摘要、分片链接在仓内可读，固定环境原转储与两角色的完整响应由本树在仓外保管。

### 4.3 岗位、入职与晋升的职级候选

正式 [PR #94](https://github.com/jacksonlee411/CHNHCM-P/pull/94) 的首次候选 `5cb10d38e8a371070727f3be7d3cceaf2d0cda17` 已接入调薪主线。管理员在岗位新增记录中选职级，普通桌面和原生 200% 都显示服务暂不可用。数据库集成也命中 `POST /api/v1/positions/reference-context?field=gradeId` 返回 503。独立 PostgreSQL 18.6 在同一候选运行 `go test -tags=integration -p 1 -count=1 -v ./internal/bootstrap -run '^TestStaffing312Position$'`，在原断言复现。问题出在 `PositionCandidateIDs` 动态拼接的职级查询仍读取已移除的 `grade_read.fact`。岗位、入职拟任和晋升共用这个读取入口。[数据库首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47523689776/job/145688749837) · [桌面首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47523689776/job/145688750015) · [原生缩放首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47523689776/job/145688749987)

在产品提交 `4809b90c76fcfd371afe0a1ccee57d101b53073c`，按实例、对象、记录及修订将当前有效的读行联到不可变修订。职级以 `grade_revision.name` 搜索和排序，职务以 `job_revision.data_name` 取值。评审复核按日范围、职务可用成员、权限裁剪、分页与原采用。三种业务入口在同一份有工资和任职的旧库中分别按已有名称和无匹配名称查询，保留原 HTTP 全值。正式 upgrader 执行两次，目录从 38 列变为 20 列。首次候选在迁后库的这六个请求均为 503，修复后六个状态、成员、名称和修订逐项等于迁前结果。晋升的职务来源和修订也与当日原采用相同。首轮对账工具把三个域的 503 错误码当成同一个，停在入职查询。按原接口分别记录岗位的 M03 和入职、晋升的 M02 错误码后，六个迁前响应均与修复后完整响应相同。[共用查询](../../internal/contexts/staffing/infra/postgres/position.go) · [按日期核对入职与晋升](../../internal/bootstrap/staffing318_grade_upgrade_integration_test.go)

`go test -tags=integration -p 1 -count=1 -v ./internal/bootstrap -run '^Test(Staffing312Position|Location408PositionTerms|AssignmentPromotionUsesActualGradeAndOneDailySource|CountedPositionAdmissionAndPromotion|Hire400Readiness|Staffing310CandidateAndDigest|Hire400PositionBackups)$'` 实跑七个根用例，含原 26、27 两份备份和六种晋升办理。另跑 `^TestStaffing318HireAndPromotionGradeCandidates$`，首次在建立前置任职时 HTTP 超时，尚未进入候选断言。独立复验在六月末查旧名，七月初分别查新名和旧名，检查职级及职务两份采用修订，并确认旧名在七月退出候选。两条命令的八个根用例均通过。岗位管理员、只读用户的 `pnpm test:smoke --project=chromium --no-deps staffing312.spec.ts staffing312-zoom.spec.ts` 四项通过，含键盘选择、保存、更正、取消和原历史。G1、G2 的职级与阶梯容量使用不同的 `grade-reference-context`，沿用实际合流产品的 65 组独占计时。[容量运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47520728427)

同一首次 CI 的业务单元统一更正流程在原生 200% 定位到日期菜单项后达到整例 30 秒，未走到更正保存。本地沿用原版分别为 19.5s、26.3s。测试提交 `4e567ad318667481bdb4b0d313d7715b16a879b0` 仅为这个原生缩放流程设置 60 秒总时限。使用 `pnpm test:smoke --project=chromium --no-deps --grep '统一入口一次保存名称日期分类' unified-correction.spec.ts` 复测普通和原生缩放，分别为 17.0s、22.9s，两者均核对三条业务日期、保存结果、旧来源及逐项日志。[统一更正首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47523689776/job/145688750159) · [业务用例](../../tests/e2e/unified-correction.spec.ts)

首次远端浏览器第 5 片另有六个晋升或占编调动用例在原职级选择或后续办理阶段中断，并有一个录用用例未能打开「发出录用」原件。职级读取修复后的独立 Chromium 首轮八例通过七例，余下一次在原生 200% 撤销晋升后等待页面展示，五秒内未出现「已撤销」。在 `ebd2838b57298a623dfd657e515e72c34dfb65cf` 对实际撤销 POST 的 200 和已接受回执增加断言，再核对已撤销状态及撤销前原件。[任职与录用首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47523689776/job/145688750066) · [晋升与录用实测](../../tests/e2e/first-hire.spec.ts)

录用历史可在不同入职规则下独立查回。经办人点击原发出通知时，异步交接读可能同时返回「仅按职务不能指定岗位」。在真实已接受通知上，按下鼠标后放行该读取，历史按钮顶边从 631 移到 679.015625 像素，松开后仍显示当前通知。交接结果改在办理历史之后展示，修复前后使用相同的历史、账号、原地址和请求。按钮顶边保持在 627 像素，首次松开即查回原发出通知，返回后仍为已接受。修复构建上复验同日任职、并行与反序办理、占编调动、招聘通知及原历史共八项，普通桌面及原生 200% 均实际运行。[录用历史位置](../../apps/web/src/features/recruiting/Offers.tsx)

另用开放的工资 [PR #95](https://github.com/jacksonlee411/CHNHCM-P/pull/95) 提交 `bd8b8710be31763dc807ee9615bbaa9943c23475` 与 D 提交 `ebd2838b57298a623dfd657e515e72c34dfb65cf` 在独立副本合流。对同一份已有工资原采用和任职的备份，先执行 C 正式升级时目录列数为 38 → 18 → 0，先执行 D 时为 38 → 20 → 0。每段均运行 upgrader 两次，两个结果账本均从 00001 连续到 00111。两个方向的六份岗位、入职、晋升候选均等于原 HTTP 响应，八项工资、来源、预览及原回执也逐值相同。完整列名差集与响应摘要见下方实测数据。此项覆盖该提交的并行升级顺序。公共固定环境仍按已合入的主线及本次 D 修复验收。

按用户指定的公共 D 地址更新 `m01-profile-current-d`，构建 `ebd2838b57298a623dfd657e515e72c34dfb65cf`。更新前转储 `318-before-position-grade-read-gnsc7ez9` 并保留原构建，转储 SHA-256 为 `a8b90e9b1dd07fa17267a0f625366bbeb334abbf88ecc9cd2b65aaef47ff53c8`。在独立库恢复并正式升级两次。固定库及恢复库仍为 20 列，迁移账本逐项相同。在 Web 45317、API 45318、DB 48317 以原 admin、reader 各核六项响应及两份原书签，原三个未获权 M03 接口均返回 403。非空岗位办理在本次独立环境 `smoke-318-position-4809b90c` 验证。[完整命令所用的版本、用例、逐响应摘要和固定备份](data/318-staffing-columns/grade-position-candidates.json)

## 5 交付范围

D 树本次负责职级九列、职级阶梯九列和编制额度四列，共 22 列。验证按归属登记到 517 的逐列行。工作树的固定档案、历次数据库备份和原构建按本机交接记录保留，持续运行用途为原地址用户验收。[额度批](318-staffing-quota-columns.md) · [全仓分工](../archive/plans/517-jsonb-column-remediation.md#parallel-assignment)
