# CHNHCM-318 编制额度四列升级与验收

## 1 版本与受评范围

2026-12-05，公共固定工作树 wt-dev-d。升级前产品为 `69c62463d93e08ac13705b5a473643028551549f`。额度实现为 `7e706d1247dab9400f38938cce25b516be09250b`，准入复修后的受测产品为 `d15acb27244d29325a5634324569c8804cb0446c`。迁移 00091 依赖 00028。经办人应能打开原日期的岗位或部门额度，按原提交恢复当次分配中各目标的先后及原修订。对已撤销的对象或字段，原来源和原回执均按查回时权限展示。[逐列设计](../archive/plans/318-staffing-column-remediation.md#2-字段身份及独立预期) · [额度合同](../specs/m03/313-position-capacity-contract.md) · [迁移与对账 SQL](../../db/migrations/00091_staffing_quota_columns.sql)

## 2 实库逐列对账

在旧 00088 程序运行岗位核编和部门分配的集成场景，分别备份包含办理记录、权限和回执的真实测试库。恢复后按实例、对象、来源或主体及提交导出。旧程序从 HTTP 查回后关闭连接，由正式 `upgrader -mode migrate` 升级并同库重跑，再从新程序使用同一账号、原来源和原提交重读。两个角色均经正常会话登录。逐行对比包含完整值。下表的数量是实际命中的行或请求。

| 物理列 | 部门分配旧库 | 岗位额度旧库 | 对账依据 |
| --- | ---: | ---: | --- |
| `staffing.quota_source.snapshot` | 36 来源，60 条历史记录 | 14 来源，36 条历史记录 | 每个来源下逐位比较记录 ID、修订、数量、日期、理由和审计。当前记录另对 36 / 10 行。 |
| `staffing.quota_source.operator` | 36 | 14 | 与原快照按同一原来源核对主体、显示名、登录名、类型、证据，以及显式空值。 |
| `staffing.quota_outbox.event` | 36 | 14 | 逐事件核对当时的类型、目标、来源、提交和动作。另由 00027 起点覆盖只有岗位、类型、来源和提交的旧事件。 |
| `staffing.quota_terminal.result` | 33 回执，30 分配项 | 22 回执，0 分配项 | 比对原主体和提交、摘要、办理结果、记录、失败字段、关闭时刻及分配项原序。 |

部门库的 HTTP 对照为 32 个提交回执、37 次成功详情和 35 次范围外 404，共 104 次。岗位库为 19 个提交回执、14 次成功详情和 14 次范围外 404，共 47 次。升级前后的响应正文及状态均相同。部门库完整事件、回执结果集的 SHA-256 分别为 `c74d5f08c9bd6851d74bf4002db3965f9c5eaa59d41b7c63925544d7711c1678`、`c30d8bcde463418beaeb02d1df4bc25b49eb3c19ef284c3bda2fa84ef2ba6d0a`。岗位库分别为 `73cc5f3b121db4bdbb79a37b64f4259f6ee3b66112946e68caa6f39db1915551`、`d8abfd6780c664a14c177e4e3dec64468639856063fc3b3db946cba26c39e728`。部门库在 7e706d1 对账，岗位库在 d15acb2 对账。[逐表行数与完整摘要](data/318-staffing-columns/quota-upgrade.json)

开工 PostgreSQL 17.10 的 004 查询与 00088 的 131 行逐字节一致。在 PostgreSQL 18.6 新库运行正式 upgrader 两次，实际正版本为 1 至 88 加 91。复跑 004 返回 127 行。按完整列名求差恰为上表四行，新增为零。[原目录](data/517-document-columns/after-00088.tsv) · [00091 目录](data/318-staffing-columns/after-00091.tsv) · [原查询](004-jsonb-column-review.md#2-如何复查物理列)

## 3 四轮评审与首败

| 轮次和受评版本 | 入口、触发条件及业务影响 | 修复与复验 |
| --- | --- | --- |
| 方案，69c6246 | 逐项走读岗位、部门、分配、原任职占编和回执。仅从当前记录取值会把旧数量改为更正后的值，00028 带入的原岗位行与半开期间也会丢失。 | 504ff3a 区分来源记录、原岗位凭据和按提交排序的分配项。实库以同一修订出现于两个来源、未核定值和零额度区分。 |
| 实现，7e706d1 | 检查 SaveQuota、LoadTargetQuota、QuotaHistory、DepartmentMembers、Terminal、Close、T04 原任职读取、sqlc、外键、索引和不可变触发器。旧事件缺动作和额度标识，办理时刻可能是纳秒和带偏移的原文。 | 7e706d1 保留原键、可选键存在性和时刻表示。SQL 型别初检曾误拒合法日期，改用确定的 PostgreSQL 类型。00027 及 00088 起点实库均通过。 |
| 实库，7e706d1 至 d15acb2 | PostgreSQL 会话内接连执行人工旧账本升级时重名临时函数导致第二次失败。第一版测试的局部类型和准入函数名错误，编译阶段即已停止。三项业务测试共用默认十分钟时限，前两项通过后第三项中断。旧 00088 部门并发样本在测试最后的等锁断言首败，先前已提交的 36 份来源可读。 | d15acb2 在迁移完成时释放临时函数，增加准入封口故障注入。已交付程序的并发结果单列保留。新程序的部门并发、单独重跑的岗位核定，以及两条独立升级用例均通过。 |
| 主线候选，d15acb2 | 重新 fetch 并核对主线 69c6246。复核共用终态分派、迁移依赖、授权诊断读取及其他域调用。ci-preview 选中全量 9 个 DB/API 分片和 16 个浏览器分片。 | make check、sqlc 重生、git diff --check 和准入前置通过。首次浏览器前置在行政区划目录初始化达到 20 分钟时限，计划 10 项，实际命中 0 项。后续预检在同一临时库允许正式初始化命令续跑一次，仍按原检查清单核对。最终合并门禁、最终 head 和被派发作业以本批 PR 的实际记录为准。 |

实测命令为 `go test -tags=integration -v ./internal/bootstrap -run '^TestStaffing318QuotaUpgrade$'`、`-run '^TestStaffing318OriginalPositionQuota$'`、`-run '^TestStaffing(313Quota|315DepartmentAllocation|315Quota)$'`，第三项超时后以 `-run '^TestStaffing315Quota$'` 单独复验。旧索引与字段写入、原号同内容和异内容、并发冲突无部分保存、收回范围及有序部门分配均走实际 DB/API。[迁移故障注入及旧凭据](../../internal/bootstrap/staffing318_quota_upgrade_integration_test.go) · [部门用例](../../internal/bootstrap/staffing315_allocation_integration_test.go)

故障样本先在两个不同来源的文档加入未识别键，迁移报告 `quota_source.snapshot.unmapped=2`。修复后刻意跳过第二个来源，迁移报告 `quota_source.operator=1`。两次都逐项核实旧数据、旧结构和账本。取消故障后升级、同库重跑通过。00027 起点另含原岗位记录、半开范围、时间偏移和历史回执。

## 4 固定环境与范围

按用户指定仅更新公共 D 树 `m01-profile-current-d`，Web [45317](http://127.0.0.1:45317)，API 45318，DB 48317。原环境最高 00077。数据库和原构建备份保留在该 profile 仓外备份目录 `318-45317-MxBFXw`。数据库备份 SHA-256 为 `4af8dc5d17a83e1b5573c6db78d529d1e6ee95a237c74c29fec2d0d15be53483`，已在独立库做恢复和连续两次升级。固定库通过 `CHNHCM_LOCAL_PROFILE=m01-profile-current-d python3 scripts/local-bu.py up --fixed-web` 更新。原管理员和只读者各有六项升级前后 HTTP 对照。两人在 1440×900 的 Chromium 由原入口打开“地址类型验收样本”的同一员工书签，管理员另打开原“宿舍地址（验收）”。员工 ID 为 `04bf4168-4148-4343-8428-59d3c83fb29b`。

固定库原有职级、阶梯和额度来源均为零，两名原用户在三个入口均返回 403。固定库证明原有页面与权限，额度办理和历史由上文两套非空独立库验证。固定服务、数据及恢复备份归 D 树保留，复查节点为下批升级或用户验收。18 个职级及阶梯字段另批验收。

## 5 接入 00089 后的复验

主线合入工时与缺勤原件迁移后，D 树在 `c5ad1615b0a3253a95ecd6dee97620a2d0fcfd3f` 纳入 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398`。复核双方的账本准入、触发器、三个 sqlc 包、逐列登记及原验证记录。重新生成 sqlc 后核对程序差异。上一轮 `03242cad9ceefb4f4b407841cc06fa5fe1dd6b60` 的两个数据库前置已通过，浏览器计划十项，在主线前进后中止并回收了该轮临时环境。

两条升级路径分别使用原岗位样本的副本。路径一从主线 00089 正式程序出发，执行合流 upgrader 两次。004 清单由 130 降为 126，只退出本批的四个额度列。路径二从 00001–00088 加 00091 的正式程序出发，顺序补齐 00089 并同库重跑。004 清单由 127 降为 126，差集只有 `worktime.publication.fact`。两库各对账 14 个原来源、14 个原事件、22 份原回执及 10 条当前记录。两条路径各 47 次原主体和只读者的办理结果及原来源响应全部相同。两库的终态目录完全一致。[双向逐行与 HTTP 摘要](data/318-staffing-columns/quota-worktime-upgrade.json) · [两迁移合流后的目录](data/318-staffing-columns/after-00089-and-00091.tsv) · [额度旧值形态及缺键计数](data/318-staffing-columns/quota-shapes.tsv)

在 `03242ca` 额外运行原到岗、留任占编和接续占编三个 DB/API 消费用例，均已通过。独立 Chromium 的 1440×900 岗位核编、部门同日调剂只读查回及双管理员保存通过。五项用例首轮有两项超时，岗位核编的读者登录停在根路径，记录删除的末段查询达到整例 90 秒。两项均在同一构建、同库、原断言下单独复验通过。所用选择为 `staffing313.spec.ts`、`staffing315.spec.ts` 和 `staffing315-allocation.spec.ts` 中对应的五项中文标题。合流后另以 `go test -tags=integration -timeout=20m -v ./internal/bootstrap -run '^Test(Staffing318(QuotaUpgrade|OriginalPositionQuota)|WorktimePublicationColumns.*)$'` 实测两个额度升级和非空工时原件升级。

## 6 接入 00093 后的复验

E 树的任职与占编规则迁移在 [PR #86](https://github.com/jacksonlee411/CHNHCM-P/pull/86) 合入 main `13d652313d32636c2877066675d13bb580900749`。D 树在 `4ca2e7ea66fc226015ab25662baf76a635663dcc` 纳入此提交。复核原资格规则的读写、旧账本的准入、M03 额度终态分派、sqlc、517 逐列登记和两树的历史记录。正式程序的迁移集合为 00001 至 00089 加 00091 和 00093。

在含 14 个额度来源的 00088 旧库，由原管理员经 API 发布三份规则。首次发布的入职规则采用 JobOnly，第二份增加有终止日的兼任规则，第三份把入职规则更正为 PositionCounted。分别以原 E 程序和原 D 程序升级两个副本，核对管理员和只读者的当前规则、三个原版本、各自提交的查回结果，以及原额度来源和提交。正式合流 upgrader 在每个库各运行两次。

| 起始账本 | 004 目录变化 | 额度 HTTP | 规则 HTTP 和成员 |
| --- | --- | ---: | --- |
| 00001–00089 加 00093 | 129 → 125，退出额度四列 | 47 次 | 14 次，原三个版本的 1、2、2 行逐行相同 |
| 00001–00089 加 00091 | 126 → 125，退出 `staffing.assignment_policy_member.fact` | 47 次 | 14 次，原三个版本的 1、2、2 行逐行相同 |

两条路径的原回复内容和状态均一致，各 14 个额度来源、14 个事件、22 份回执和 10 行当前索引逐键一致。首轮差集断言将 004 的制表符行按点分列名解析，原升级和逐行比较均已成功。更正对账工具后复核原输出，再完成反向实测。运行 `go test -count=1 -tags=integration -v ./internal/bootstrap -run '^Test(Staffing318QuotaUpgrade|Staffing318OriginalPositionQuota|Hire400AssignmentPolicyColumnUpgrade)$'`，三项真实升级测试均通过。[两个方向的原账本、行数及摘要](data/318-staffing-columns/quota-assignment-policy-upgrade.json) · [合流 004 目录](data/318-staffing-columns/after-00089-00091-00093.tsv)

前一轮已提交候选 `b10914f398926815a815089d01e9d3afb56c6811` 对 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 的 `make ci-ready` 复验通过。两个 DB/API 测试和十个浏览器前置均实际执行成功。独立额度专项另跑 `315 (position|department) (admin|reader) 原生缩放`，首次因本机缺 Xvfb 未进入业务。补齐任务独立的 X11 运行依赖后，管理员和只读者在岗位与部门页面的四项原生缩放均通过。45317 更新前的数据库及原构建保存于仓外 `318-before-00093-z_ilpl1g`。该数据库的 SHA-256 为 `0effb086cee87591d2c03e7a144006dd340c21a7e0848c9661780352fe1365b5`，已独立恢复并由本批正式程序连续升级两次。最终候选、固定原址复查与远端分片见[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

## 7 支付主体用途与额度的双向升级

B 树三份支付用途原件在 [PR #84](https://github.com/jacksonlee411/CHNHCM-P/pull/84) 合入 main `fb3df251b92df62951724e4992fae825471a325a`。D 合流版本为 `09ec6221c957f38d941251c222c8089749326420`。复核共享准入的完整账本及历史账本条件、sqlc 的实际输出、M03 终态分派和两树的列登记。原 00088 库先经业务入口声明法律实体的支付用途，新增 BU 绑定，再更正绑定终止日。三个原用途版本共有五行成员。库内还有三个任职规则版本、十四份额度来源和二十二份额度回执。

| 出发程序与数据库 | 004 原目录 → 合流目录 | 逐行与角色响应 |
| --- | --- | --- |
| B 主线，00001–00089 加 00093、00094 | 128 → 124，退出 D 的四个额度列 | 额度 47 次、任职规则 14 次、支付用途 16 次 |
| D 额度，00001–00089 加 00091、00093 | 125 → 124，退出 `organization.legal_purpose_member.fact` | 额度 47 次、任职规则 14 次、支付用途 16 次 |

每个方向均在原库执行合流 upgrader 两次。两名角色读取原来源、原回执、当前资料及规则。三份用途提交按原号重送。响应状态、内容、成员顺序和原采用相同。运行 `go test -count=1 -tags=integration -v ./internal/bootstrap -run '^Test(Staffing318QuotaUpgrade|Staffing318OriginalPositionQuota|LegalPurposeMemberColumnsPreserveSources)$'`，三项均通过。[逐路径数据、回执与响应摘要](data/318-staffing-columns/quota-legal-purposes-upgrade.json) · [004 目录](data/318-staffing-columns/after-00089-00091-00093-00094.tsv)

对上一候选 `969ecf68466520a19426e6a2abe095f81eb0d6c8`，临时库第一次初始化行政区划超时，已提交 2,006 项。同库以正式命令继续。该次两个数据库前置通过，浏览器十项中有 9 项通过、1 项失败。逐项保留首败与最终复验。45317 更新前的数据库和原构建保存在仓外 `318-before-00094-rt_8z_fc`，数据库 SHA-256 为 `03a9a8cfca845b82b2a953bf4be60e3348e73e1ec3d3afe8ad9584d0b5098ee2`。原库在独立副本中恢复，使用正式程序连续升级两次得到 00089、00091、00093、00094 的账本。固定服务实际版本、原地址复查及合并门禁记录在[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

E 的下一批岗位和 F 的下一批任职在两份独立旧库预演共用入口。与 E 原候选合流后，按原岗位修订定位部门，按原额度来源取值。管理员和只读者分别查回五个岗位、一项职务及其来源，共 53 个响应。与 F 原候选合流后，按任职段采用的额度来源和修订查回原额。两份预演库各有 47 次额度响应和六十项额度事实或回执逐键一致。到岗和接续占编两个实库用例通过。留任用例首轮缺所需原提交的 Git 对象，补齐私有试验库的历史后从头复验通过。各候选合入次序及最新主线仍以各自 PR 为准。[原候选与比较摘要](data/318-staffing-columns/quota-peer-source-checks.json)

## 8 部门分配原件的查询与岗位归属

在产品提交 `fcffc84d69a42a256a2879acfe9fb2beecb495a8` 的五项额度浏览器回归中，部门同日调剂第一次保存返回 503，PostgreSQL 报五秒语句超时。另一项在删除记录并撤去字段权限后的页面导航达到整例 90 秒。其余三项通过。保持同一版本、同库和原断言，两个单项复验均通过。该版本的本地 CI 已完成生成物与两项数据库前置，在定位查询原因时中止，计划十项浏览器前置，实际执行零项。

在独立恢复的原部门分配库中，17 个岗位有 17 个定义期间、20 项额度、47 个历史来源及 92 行来源明细。冷恢复后执行 `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)`，原查询为两个结果行扫描历史明细 13,583 次，命中 55,105 个缓冲页。管理员在更新额度后仍须从原岗位的全部定义期间查回其历史部门，包括调入和调出。修复提交 `edf7c014360a22b6c8308e3f6e329e6520cb71bd` 在 `DepartmentMembers` 先找曾属于目标部门的岗位，再按实例、岗位身份和额度当前来源各取一次原件，接回岗位的完整定义期间，同时保留无额度的岗位。数据库语句时限仍为五秒。[部门成员读取](../../internal/contexts/staffing/infra/postgres/allocations.go#L25)

12 个部门共 17 行的顺序、期间、岗位和额度逐值相同。针对同一部门，通用与定制计划各测三次，修复后各次均读取历史明细两次、命中 127 个缓冲页，执行耗时为 1.317 至 4.902 毫秒。运行 `go test -count=1 -tags=integration -timeout=20m -v ./internal/bootstrap -run '^TestStaffing(315DepartmentAllocation|318QuotaUpgrade|318OriginalPositionQuota)$'`，实际执行部门分配与并发、非空旧库迁移故障和原岗位凭据三项，全部通过。[六组计划及逐部门行摘要](data/318-staffing-columns/quota-department-read.json)

另取 B 树 00099 候选 `a593e4b52439305fc977b232b4908065027e964f` 预演共用存储入口。使用原 API 分别更正系列和职类，保留各三个原来源和原职务采用。由 D 原库补 00099，004 清单从 124 降至 106。由 B 原库补 00091，从 110 降至同一组 106 列。两个方向各核对 47 个额度、39 个分类及原职务响应，各四份分类提交按原号重送相同。[两方向逐行及重送摘要](data/318-staffing-columns/quota-classification-preview.json)

## 9 接入职务系列与职类 00099

B 树在 [PR #92](https://github.com/jacksonlee411/CHNHCM-P/pull/92) 合入 main `d1ff9bc51f8ba125b8537df94f93069d675d0814`，[该次 main 检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47484874706) 已通过。D 的产品提交 `20c11c3c7f88129a0bbbaf23379a003570afe0aa` 按对象分别读写额度、职务系列及职类的回执，查回时保留原实例、提交主体及对象种类。复核公共迁移账本与物理准入、M03 的 Terminal/Close 两个入口和 sqlc 输出。合并后的这两处及两份领域查询与非空预演代码逐字节一致，部门分配保留第 8 节的查询修复。

| 开始账本 | 004 目录 | 每个方向的原业务结果 |
| --- | --- | --- |
| B 已交付的 00089、00093、00094、00099 | 110 → 106，退出 D 的四个额度字段 | 47 个额度、39 个分类及原职务、16 个法律用途 HTTP |
| D 已交付候选的 00089、00091、00093、00094 | 124 → 106，退出 B 的十八个职务系列、职类字段 | 同上，各按原号重送四份分类和三份用途提交 |

两个方向都使用正式 upgrader 连续运行两次。额度的 14 个来源、14 个事件、22 份回执和 10 条当前记录按完整业务键相同。另从原部门分配历史库经 B 主线升级后接入 D，36 个来源、36 个事件、33 份回执和 36 条当前记录相同，升级与同库重跑各比对 104 个 HTTP 结果。[原账本、逐行摘要、旧标识与回执重送](data/318-staffing-columns/quota-classification-upgrade.json) · [两批合流后的 004 全部列](data/318-staffing-columns/after-00089-00091-00093-00094-00099.tsv)

45317 的原库和构建备份为 `318-before-00099-xc_bzick`，数据库 SHA-256 为 `ca8893ed9187d1348928a7ab6877685727e4a3a78193f31fea996ad133a9210b`。恢复副本的原账本为 00089、00091、00093、00094，实际升级与同库重跑后补入 00099。上一候选 `1c03bbae7a60b1be89237d98fb4a87f3b4af11e4` 已在旧主线上通过两项 DB 前置，因 00099 合入时浏览器尚在初始化，中止时计划十项、命中零项。固定版本、最终浏览器及各分片的实跑结果跟随同源[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

## 10 已交付账本缺号时的拒绝与恢复

第四轮在 main `d1ff9bc51f8ba125b8537df94f93069d675d0814` 上复查 `checkStorage`。在同一非空 00099 原库的副本移除 00081 账本与 `recruiting.offer_query` 表。主线 upgrader 在入口拒绝，额度候选 `656c745c10e150d3440f250fad93782821daf74d` 却重新创建录用查询表并登记 00081 和 00091。这样会将历史表缺失的数据库当作正常旧库升级，不能用来证明原录用查询仍在。问题位于两个历史账本白名单合并处。[存储准入](../../internal/bootstrap/runtime.go) · [旧库拒绝回归](../../internal/bootstrap/staffing318_quota_upgrade_integration_test.go)

产品修复 `d9ea033de61be9eab4180dfd30e3ad5892863013` 保留 00080 起的原稀疏账本条件，只在 00001 至 00088 齐全的后续账本中接受独立 00091。正式 `upgrader -mode migrate` 分别对尚无 00091 和已有 00091 的故障副本返回 1，前后所有账本行、录用查询表缺失状态和 004 目录数分别保持 110 和 106。另开空库连续升级两次，目录为 106；从 45317 的原备份脱机还原后同库升级两次，目录由 124 到 106，账本补入 00099。[正式程序、账本、目录和逐行对账](data/318-staffing-columns/quota-admission-upgrade.json)

用该修复构建，从 B 主线及 D 上一额度账本分别运行第 9 节的两个非空升级方向。各方向核对 47 个额度、39 个分类和原职务、16 个法律用途响应及原提交；原部门分配库升级后再重跑，各核对 104 个响应。两个业务角色均保留原来源、顺序和当时回执。PG18.6 实库还覆盖 00027 的岗位原额、00088 的非法键及漏回填回滚、部门调剂、分类升级，以及 A 的部门授权、C 的调薪和奖金关闭、B 的独立分类三个已交付账本。同批首轮运行部门分配时，一秒内未在 PostgreSQL 观察到第二个经办人的锁等待，停在 `staffing315_allocation_integration_test.go:420`。随即在同一产品提交单跑原用例，保留原一秒观测窗。两个加锁次序均实际观察到第二笔等待，第一笔受理、第二笔以 409 拒绝，部门剩余均为零。命中用例的原名和实际受测提交见同一份记录。原地址、浏览器及最终候选的检查结果见[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

## 11 岗位及层级合入后的额度原件

E 的职务、岗位及汇报层级先随 [PR #91](https://github.com/jacksonlee411/CHNHCM-P/pull/91) 合入 main `bcd0bf85e04bf145580d8565d7ac21e5b360a19a`。第四轮在产品 `d184d9abb215eb7eba86ceff78ebddeac7e59313` 合并其 00098、00105、00110，保留 B 的 00099、E 的 00093 及全部已交付脚本。部门额度先按该部门定位岗位及其当前额度来源，再用实例、岗位、记录和不可变修订四键读取真正归属与生效段。M03 按对象读写职务、岗位、汇报层级、职务分类和额度各自的原回执。保留早期稀疏账本的前置条件，00091 只接入 00001 至 00088 已齐全的阶段。[部门额度读取](../../internal/contexts/staffing/infra/postgres/allocations.go) · [岗位期间读取](../../db/queries/staffing/quota.sql) · [存储准入](../../internal/bootstrap/runtime.go)

两个不同的非空已交付库均经正式 upgrader 升级及同库重跑。以岗位主线为起点，004 目录 89 → 85，退出额度四列。以原额度库为起点，目录 106 → 85，退出岗位、职务与层级的 21 列。两个方向分别对照 47 个额度、53 个职务及岗位、39 个分类及原职务、16 个法律用途响应，并凭原提交号重送。原部门分配库在升级后和同库重跑后分别逐值核对 104 个响应。独立新装连续运行两次，目录同为 85。对原 00099 缺 00081 的两个非空库及 00110 缺 00081、00098 或 00105 的三个库，正式 upgrader 均以 1 退出。每一库的完整账本、物理表存在状态及目录均保持。[逐项响应与完整业务键](data/318-staffing-columns/quota-position-upgrade.json) · [004 完整目录](data/318-staffing-columns/after-00091-00110.tsv)

以 `go test -tags=integration -count=1 -v ./internal/bootstrap` 定向实跑岗位旧成员、层级、职务分类、额度缺号拒绝、额度故障升级和原 00027 岗位额度六项。首轮前五项通过。原 00027 核编样本只给岗位头写了空记录且用空对象占位命令，正式 00105 报出头记录及五个缺失命令字段而拒绝。在 `16b8f5aa298715963f84c8f9604d8cfec6dfda96` 给旧样本补入完整岗位修订、三项原采用、发布、办理人、出站事件和原岗位回执，再在原库连续升级两次，新增原采用岗位来源全文核对，复验通过。[用例及对账](../../internal/bootstrap/staffing318_quota_upgrade_integration_test.go)

部门调剂在同一合流产品的两次实测均停在 `staffing315_allocation_integration_test.go:420`。原测试从第二名经办协程启动时开始观察一秒，连接、鉴权及查询岗位所属期间也占用此时段。测试修复 `730f46d694920803a559004e7aad0acd5b2998c6` 明确核对第二笔实际申请的是同一部门，再在原一秒窗读取 PostgreSQL 未授予锁。两种申请顺序、受理、409 和零余额的断言均保留。该项复验及独立旧库的原提交结果在本批 PR 记录。[真实部门锁观察](../../internal/bootstrap/staffing315_allocation_integration_test.go)

上一候选 `5aadd1fe21e5dedc584bdfc594386b1d3f7aee66` 的本地预检在岗位主线前进时已中止，生成物与两个 DB 前置通过，浏览器前置未完成。固定地址为 45317。额度首轮业务、并发、浏览器、固定档案与最终候选结果按实际受测版本记录于[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

## 12 工资与成本主线上的额度验证

工资、税务、支付及成本的 24 列随 [PR #85](https://github.com/jacksonlee411/CHNHCM-P/pull/85) 合入 main `de7f74563c63abe63d17ed9fe57c4ac7ec81bced`。本轮评审产品为 `32fcd46f52a592fad79eef575e5c9b6242b8b52f`。接入 A 的完整账本与原 00091 的支持条件，在 PostgreSQL 对五组不同起始账本穷举 163840 个组合，A 与 D 各自在已支持路径上的准入差异为零。在固定树复核共用存储入口、按部门和岗位读取的实际索引、分类与职务岗位原回执分派、D 的四条销项及另外五树的原行。已交付迁移逐字节保持。详见[存储准入](../../internal/bootstrap/runtime.go)和[逐列计划](../archive/plans/318-staffing-column-remediation.md)。

在已发布工资库与原额度库分别保留非空业务样本，原程序按角色取回来源与回执，再运行正式 upgrader 两次。工资库 65 → 61，只退出额度四列。原额度库 85 → 61，退出 A 的 24 列。每个方向逐值比对 47 个额度、53 个职务及岗位、39 个分类和原职务、16 个支付等用途响应，并重送原提交。双向实测提交为 `739be99fc0e19686854784e7a3f3b7dd6aa9aee8`，与固定产品的完整 Git 树同为 `793806dd4e8462743f99380693f3972de54fc7fd`。首次尝试直接比较两个工作路径的普通 Go 可执行文件，发现独立检出的文件嵌入了该提交的 VCS 信息。固定树另以其正常构建实跑，新装与同库重跑均为 61 列，五个缺号故障在入口拒绝，固定旧库的脱机副本由 85 到 61。原构建标识、每项非空结果、账本、差集和完整行摘要见[实库对账](data/318-staffing-columns/quota-payroll-position-upgrade.json)及[004 目录](data/318-staffing-columns/after-00091-00111.tsv)。

当前产品还从工资主线的非空原部门分配库升级，65 → 61。升级和同库重跑各核对 104 个响应，36 个来源、36 个事件、33 份回执及 36 条当前记录均相同。旧发行备份测试最初缺少输入而跳过。用原 00026、00027 发布的程序从正常 API 分别建岗、核编后提供两份转储，再运行 `CHNHCM_STAFFING_BACKUP_DIR=<独立备份目录> go test -tags=integration -p 1 -count=1 -v -run ^TestHire400PositionBackups$ ./internal/bootstrap`。实际命中 26、27 两个子用例，当前产品复验用时 650.659 秒，两个原库均连续升级两次。转储摘要、原发行提交及真实部门对账见[实库原件记录](data/318-staffing-columns/quota-payroll-position-upgrade.json)。

上一候选 `569ccdcf785f2331a0b04e182a3d3a765113f28a` 的本地预检已通过生成物和两项 DB 前置。浏览器初始化过程中 A 合入主线，该候选中止。用上一岗位合流产品的服务再次运行五个专项时，分别在等待原岗位链接、首页导航、业务单元标题、第二账户准备及撤权重试响应时超时，命中五项、通过零项。工资合流产品的独立浏览器首次启动也超过就绪探测时限，随后用同一库请求两次均返回 200。原部门办理、发行备份、专项复验、45317 旧书签和最终分片各按实际受测版本记录于[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

## 13 任职原采用、人员及录用主线

F 的人员、任用任职及录用原件随 [PR #89](https://github.com/jacksonlee411/CHNHCM-P/pull/89) 合入 main `94d52831f25ba57f91c2265b51f426c1e28521bd`。在固定分支合流产品 `6a20f32b832fcd9488b1f634b8a40fa3df075590` 复核任职保留线段。按实例、原采用来源、不可变修订及原岗位额度记录查回当时采用的数量和生效期间。F 持有的任职线段直接提供原修订，D 持有的额度来源提供该来源自己的有序记录。在当前库模拟了迟到到岗、保留原任职、接续占编及旧任职采用升级四种业务。预演提交 `154ad9f2004eb897d4b4f11c963360dee11af420` 与此产品的完整树一致。两侧真实 SQL 准入条件在 PostgreSQL 的 1310720 个账本组合中，原支持范围差异为零。[任职原采用读取](../../internal/contexts/staffing/infra/postgres/t04_retained_identity.go) · [原用例与逐全名差集](data/318-staffing-columns/quota-personnel-payroll-upgrade.json)

从 F 非空原库运行正式 upgrader 并重跑，47 → 43，仅退出额度四列。原工资与额度库 61 → 43，退出 F 的十八列。两个方向各以原标识比对 47 个额度、53 个岗位及职务、39 个分类和原职务、16 个用途响应及原号重送。公开 F 代码预演的业务程序为 `a4aafc62b7f748960533183a272d07b09e5085fb`，复查登记目录时补入合并后准确的验收记录数 120。最终固定树重生 sqlc 和目录，当前程序新装与同库重跑均为 43，另在五个缺号库逐一拒绝，固定原库的脱机副本从 61 到 43。[全库 004 目录](data/318-staffing-columns/after-00091-6a20f32b832f.tsv)

上一构建 `278b4d6ba47e3834415916f02831df35456ade53` 的五个额度专项全部通过，原 45317 两角色各六项与两份书签均通过。上一候选预检、当前部门双向对账、原发行备份、浏览器和固定环境按实际版本记录于[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)。

重新核对主线 `6056557fae630cd0f5f04d50e5ef3a8f3e892406`，变更仅涉及 517 总清单和 F 的验收记录。保留 F 按主线实库核定的 47 个列名，以及各分支的原逐列证据。再以程序 `6a20f32b832fcd9488b1f634b8a40fa3df075590` 在两条非空升级路径运行相同入口，并在部门原库两次逐项比对 104 个响应。两次部门分配的办理回执、候选岗位及授权裁剪一致。[正式程序的分路径结果](data/318-staffing-columns/quota-personnel-payroll-upgrade.json)

## 14 编制额度四列合入主线

[额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90) 的 head 为 `f9821bd01a474d29d750e0865cb576b1aac7611c`，base 为 `6056557fae630cd0f5f04d50e5ef3a8f3e892406`，受测树 `f924ad0e8a7412b0aefc8e8d8bf7eb0a7848ae7e` 与合并提交 `d290a6ffc5564d05c51ab0321552cdafc1f855fd` 的树相同。quality、integration、browser 和标题检查均通过。一个前置、九个数据库分片、十六个浏览器分片全部实跑，日志合计 538 个数据库根用例和 890 个浏览器用例通过，23 个有条件的数据库根用例跳过。原 00026、00027 备份在本地提供了对应输入，两次真实恢复均通过。main CI 的范围为 `reuse`，随后公共号簿已将 00091 登记为 merged。[PR 分片结果](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47505292522) · [合并后的 main CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47508699386) · [逐作业命中、跳过清单及固定库备份](data/318-staffing-columns/quota-delivery-gates.json)
