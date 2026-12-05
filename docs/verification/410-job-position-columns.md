# CHNHCM-410 职务与岗位字段整改实测

## 1 方案评审和业务结果

E 的职务和岗位各有 9 个待整改列。逐列业务事实、原件身份、消费方和对账键按 410 第 3 节。受评方案为 `f3f355f7af0045f8077f0aecdd4e823f8daed7e2`，00105 的本地产品候选为 `e68454970bf7e2bfe205ecaebd003b33bf686d08`。迁移实际依赖 00025 的职类采用和 00049 的岗位接管来源。管理员可新增日期行、更正及删除，查询者凭旧书签看当时资料。保存后当前头和原引用按各自来源查回。原提交号同内容的回执、异内容冲突、选择草稿和字段权限均须保留。[逐列目标](../archive/plans/410-staffing-column-remediation.md#3-逐列目标与等价依据) · [职务合同](../specs/m03/308-job-foundation-contract.md) · [岗位合同](../specs/m03/312-position-contract.md)

第一轮按更正首行、更正另一行、删除中间行和岗位冻结原件推演。一个修订可以出现在多个来源，且在删除中间行后改变行序。采用来源分别保存，修订绑定原资料。早期 00025 只给当期读取行补过职类原证据，后来有来源继承该证据，必须保留哪一版曾留存这项指针。对职务、岗位各取可更正的一份旧档案，分别新增第三条日期行、更正该行、删除中间行，凭原来源逐份比较。独立对象另覆盖职务原职级请求列表的初选、替换和清空。[来源成员和按原版取回](../../db/migrations/00105_job_position_fields.sql)

## 2 读写与消费者评审

第二轮从 `6773034..e684549` 核对头、发布、成员、修订、读取投影、选择、事件和主体回执。职务与岗位采用 18 个原列的职责分别由具名列、发布成员和提交职级明细承担。SQL 只在调用或返回领域值时组装对象。Go 的日期、状态、引用资格和字段权限判定继续在原入口执行。查过当前、历史、变更日志、投影重建、岗位层级冻结节点、职类及职级保护、部门和地点的反查、任职、工资采用及编制额度候选。[保存与按号查回](../../internal/contexts/staffing/infra/postgres/store.go) · [历史岗位节点](../../internal/contexts/staffing/infra/postgres/structure.go) · [编制 SQL](../../db/queries/staffing/quota.sql)

| 发现与触发 | 影响、修复和回归 |
| --- | --- |
| 原 SQL 有直接读取 head、snapshot、fact、event 和 result 的位置 | 按列移除后会影响职类和岗位反查、额度候选、管理汇报发布和旧库断言。常规读取沿原来源及确切修订，强制反向校验从当前已发布成员取事实。修复 sqlc 的 PositionQuotaPeriods、QuotaCandidates 和各处直接读库验证，保留创建旧布局的测试步骤。 |
| 旧库回填后尚有延迟外键检查 | 空库能装，非空来源在 ALTER 步骤失败。00105 在同一迁移事务内把已存在的引用设为立即核查，故障后仍保留旧账本和原行。 |
| 新建命令的原 ObjectID 为空字符串 | PostgreSQL 在原先的 CASE 表达式里预计算 UUID 转换，真实 POST 返回 503。只对已经过类型检查的文本执行转换，职务、岗位的新建与重送均实测。 |
| 职级请求既可来自 gradeIds，也可来自 changes.gradeIds | 原输入会区分省略、显式空名单和有序替换，也可用大写 UUID。按来源、初选或替换、行序及职级标识保存，另保留有差异的单个原标识写法。写入后校验原命令和经办人的还原值。实测原请求、原回执和已采用成员。 |
| 同一会话演练清理实库后重新建库 | 临时对账函数如未释放会阻止再次执行 00105。迁移完成时释放该函数，准入演练可在原连接重新安装。 |

以上修复均纳入 `e684549`。办理冲突的整笔回滚、原成员封口和存储准入反例通过真实 PostgreSQL 验证。[发布与错值回滚回归](../../internal/bootstrap/catalog_columns_integration_test.go) · [准入反例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

## 3 实库、重送与角色验证

独立环境使用 PostgreSQL 18.6。先在 00093 旧程序上经正常 API 制作多版样本，在 00098 账本保存 00105 前的逐行原值。枚举 18 个列中实际出现的每个路径、类型、命中原行数、空对象、空数组和空串。查询条件、被删行和失败回执也入样。458 个列、路径及类型组合的去标识清单不含资料值。[开工形态分布](data/410-job-position/shape-before-00105.tsv)

| 入口 | 实际结果 |
| --- | --- |
| 新装与原库升级 | 新库及带样本的 00098 库各以正式 `upgrader -mode migrate` 连续执行两次。升级前后分别按实例、业务身份、原来源、修订、提交主体和选择会话还原各行，比较每个原物理字段。职务 11 个头、18 个来源、20 个修订、12 个当期行、18 个事件、22 份回执、4 份草稿。岗位依次为 6、10、12、7、10、14、4。全部逐行一致。[逐表行数及两侧摘要](data/410-job-position/row-comparison.tsv) |
| 能检出漏迁的样本 | 把一份职务来源的已选修订改为不存在的值，同时给两份经办人对象加入未知空数组。首次报告 `staffing.job_source.snapshot.records=1`。只修复该修订，第二次报告 `staffing.job_source.operator.unmapped410=2`。查得账本 0、新列 0、带故障键的旧行仍有 2 行。最终含职级请求的库再注入一个不能映射的替换成员，准确报出 staffing.job_source.operation.Input.changes.gradeIds=1。修复后又检出两行经办人附加键。正式升级及同库重跑通过。 |
| 冻结成员和采用 | 职务、岗位各有 3 个修订跨来源复用，各有 1 个修订移至另一行序。原层级节点仍按冻结的岗位来源读取。自动回归还验证不能向已发布来源补回被删行。 |
| 正常业务入口 | 两个角色分别比对 92 和 62 个原书签、当前、变更日志及获权回执响应。六份新增日期行、更正、删除的原号均验证同内容重送及异内容 409，两类拒绝原号亦可按原内容恢复。四份职级请求验证初选、原顺序、清空和大写原标识。升级后经办人分别新建职务和岗位，均返回 201，立即按原号重送和原来源读回。 |
| 目录 | 再执行 004 的系统目录 SQL。00098 的 127 个原列到 00105 的 109 个，差集为 410 第 3 节列出的职务 9 列、岗位 9 列，新增 0。[00098 清单](data/410-position-hierarchy/after-00098.tsv) · [00105 清单](data/410-job-position/after-00105.tsv) |

定向 DB/API 使用 `go test -tags=integration ./internal/bootstrap -run ... -v -count=1`。实际根用例包括 TestStaffing307Foundation、TestStaffing307HTTPAdmissionIdentityAndConcurrentReads、TestStaffing307DatedMaintenance、TestStaffing307PairAndExactAdoption、TestStaffing307PermissionsAndIntervals、TestStaffing307InverseCoverageAndArchivedSources、TestStaffing307ImmutableRebuildAndRestart、TestStaffing307SelectionCSVAndNavigation、TestStaffing307RollbackAndOriginalResolution、TestStaffing312Position、TestStaffing312Hierarchy、TestStaffing314ClassificationQueryAndSelection。原职类采用和竞争用例中直接查旧头、旧事件的断言首次失败，改读原来源或具名事件后复验。职级并发、原成员、存储准入和编制回归分别运行。[原采用及撤权](../../internal/bootstrap/staffing307_maintenance_integration_test.go) · [职类并发](../../internal/bootstrap/staffing314_job_function_integration_test.go) · [岗位引用](../../internal/bootstrap/staffing312_position_integration_test.go)

00049 原接管以及岗位 00017、00020、00021、00025、00026/00027 前身迁移分别通过 TestEmploymentRecordUpgradePreservesWithdrawnAndReplacementHires、TestStaffing309MigrationPreservesPriorFacts、TestStaffing310MigrationPreservesPriorFacts、TestStaffing312MigrationPreservesPriorFacts、TestReportingOnlyMigration 和 TestStaffing315AllocationPredecessor 的相应用例。普通分片中的 TestHire400PositionBackups 因缺少专用备份曾跳过。另按仓内测试资产导出两个旧发行的精确版本，在 E 自有离线目录生成原库，在当前产品上恢复。旧版 00026 为 `9c490a97f73ea887331190367506419698b45495`，00027 为 `b647031b8f64abf7447d81888d1dd399354bb4d5`。两份旧程序均从正常岗位 API 办理，00027 的额度另有设定、更正、增行、删除。原备份与合成凭据留在仓外私有目录。公开 P 仓的交付和运行继续自足。[原版备份生成入口](../../tests/integration/testdata/hire400/restore.sh)

在保留 00026、00027 原备份的两次演练中，首次都命中“position or quota evidence changed”。原断言对比两种布局的整张物理行。改用同一组原身份、来源、修订及事实字段，额度仍比对原有物理行。为升级后的临时副本安装既有授权测试设施，验证原号查回后撤权裁剪。修复提交 `485a692ff14b972c2fcf78fb3cd772bae47ff67c`。以 `CHNHCM_STAFFING_BACKUP_DIR=<仓外原备份目录> go test -tags=integration ./internal/bootstrap -run '^TestHire400PositionBackups$' -v -count=1` 分别实际运行 26 和 27，复验通过。两份原库、原岗位书签、原号接受回执、原额度成员及重复提交冲突均核对。[恢复与原号验证](../../internal/bootstrap/hire_upgrade_integration_test.go)

另从 00025 真实发行 `f7d84f192ff518555a60dfe939a78455d8a48597` 的 API 创建带职级、职务、岗位及部门的原库。以 `CHNHCM_PERSONNEL_BACKUP_DIR=<00025 原备份目录> go test -tags=integration ./internal/bootstrap -run '^TestPersonnelUpgradeFromBackup$' -v -count=1` 实测旧岗位与业务单元取回，以及升级后新资料、原提交和复原后的读权。在含 00089 的共同候选上通过，用时 49.498 秒。[原备份恢复回归](../../internal/bootstrap/personnel_restore_integration_test.go)

按部门分配额度时，部门详情的岗位反查曾返回 503。普通岗位额度用例没有走到这条入口。独立运行 TestStaffing315DepartmentAllocation，定位到 DepartmentMembers 子查询引用了错误的修订别名。改为该成员自己的岗位修订后，在同一根用例复验部门候选、总额、多岗分配、日期、冲突整笔回滚及占用，86.83 秒通过。修复同为 `485a692`。另外六个根用例分别覆盖任职原字段读权、单职务任职、岗位入职及未来部门、旧日志分页、删除记录后的原日志、读投影缺失时的职级保护。[部门分配查询](../../internal/contexts/staffing/infra/postgres/allocations.go) · [完整分配回归](../../internal/bootstrap/staffing315_allocation_integration_test.go)

以 `CHNHCM_M03_CAPACITY=1 go test -tags=integration -timeout=2h ./internal/bootstrap -run '^TestStaffing307Capacity$' -v -count=1` 在 100 个系列、1,000 个职务的独立库测量。31 组、3,100 个正式 HTTP 请求全部符合用例条件，错误 0。20 会话管理员职务列表 P95 为 337 毫秒，普通保存 314 毫秒，原提交查回 97 毫秒。两轮实际重启分别查回 845 份职务系列和 1,643 份职务回执与原来源，历史摘要相同，新增来源及终态均为 0。用时 534.532 秒。[容量及重启测量](../../internal/bootstrap/staffing307_capacity_integration_test.go)

## 4 E 固定原址

从 E 的 4497 以 Chromium 1440×900 登录 admin 和 reader，打开下列原书签。两种角色分别读取当期、原版和变更日志，管理员另取回原接受回执。原构建、原库和原响应同岗位汇报共用一份仓外备份，原库先在独立库还原，再执行共同候选的正式迁移。[岗位汇报备份与原址](410-position-hierarchy-columns.md#4-e-固定原址)

- 职务“407 验收职务”，原回执 `3774523c-78f8-5634-85cc-db05000ec227`。[4497 原职务记录](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9?sourceVersion=fbe1e96d-efad-4e2c-9938-b9a054efa891&selectedRecordId=c2dc1037-fccd-404b-9628-e4e30658d03d)
- 岗位“407 执行岗”，原回执 `dbe1acc7-0f3a-5b58-bbd3-b45c7726c749`。[4497 原岗位记录](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30?sourceVersion=f69f7d0e-23c2-45ef-84c9-6ecf01519b4e&selectedRecordId=4645aa16-9f4f-4d2e-a106-37f2b070270f)


在首批合并后的固定分支 `8b41f160048f1f535d7aa48f27d15d2d32d621af` 更新原址，基线为 `13d652313d32636c2877066675d13bb580900749`。更新前的构建及全库另存仓外私有目录 `~/.local/state/chnhcm-410-e-final-zaybaa24`，库备份 SHA-256 为 `c7e5169d5223410ace562303d3d1eb10228a415d7cc71fa131cb0ecbeda9865b`。在 E 的另一数据库还原这次备份，按原身份取全表行，正式升级两次后再与固定原库比较。两库 004 清单都是 129 到 108，唯一退出的是本批 21 个完整列名，新增 0。[原库升级后的完整目录](data/410-job-position/main-00089-and-00105.tsv)

运行 `CHNHCM_LOCAL_PROFILE=details-407-e python3 scripts/local-bu.py up --fixed-web`，再从 4497 执行 `verify --origin http://127.0.0.1:4497`。管理员和只读者通过 Chromium 在原职务、岗位书签看原修订，也分别从当前和变更日志入口读回原结果。管理员按原号取回两份回执，只读者保留原先获权的范围。原库职务有 10 个头、11 个来源、12 个修订、11 行当前投影、11 个事件和 11 个终态。岗位依次为 6、7、8、7、7、7，两类原选择草稿在这个固定库均为 0，非空选择在第 3 节独立库验证。14 张表按全部业务键、原成员和顺序逐行一致。Web 4497、API 8497、DB 54497 持续为 E 的手工验收保留，下次用户验收或更新时复查。

## 5 最新主线上的共同候选

岗位汇报节点持有岗位原来源，编制额度使用当期岗位修订的日期、名称和部门。第四轮将两项产品放在同一候选复核，核对 Terminal、Close、Save、冻结节点、PositionQuotaPeriods、QuotaCandidates、DepartmentMembers、sqlc 生成结果及运行准入。D 的共享入口和分支次序已在 [PR #86](https://github.com/jacksonlee411/CHNHCM-P/pull/86) 列出。

F 的工时发布 00089 合入后，以 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 为主线复核。独立 E 候选 `e68454970bf7e2bfe205ecaebd003b33bf686d08` 的本地生成、2 个 DB/API 前置和 10 个浏览器前置都通过。执行中主线前进，`make ci-ready` 最终将旧基线标为候选变化，本轮未用作最终放行。复核时修复 00026、00027 备份按旧物理行误报和部门分配查询返回 503，修复提交为 `485a692ff14b972c2fcf78fb3cd772bae47ff67c`。

在 `1ca4e08950ac40df97d8c1d6a5b3c955cb8b8ef2` 上，正式 upgrader 从含 00089、00093 的带历史原库升级并同库重跑。004 清单 129 行降为 108 行，逐名只退出 E 这 21 列，新增 0。原规则 00093 已在开工前这一账本中。在全新库和 E 原先已做完 00105 的独立库重复运行，三库最终目录一致。后一路只补入 worktime.publication.fact 所属迁移。14 张职务和岗位原表以及 6 张管理汇报相关表逐行、逐字段对账一致。再次用原会话比较 admin 的 92 份和 reader 的 62 份响应，六份成功的变更原号及四种职级输入均相同。[共同候选实库目录](data/410-job-position/main-00089-and-00105.tsv)

运行 `make check`、`git diff --check` 和定向 DB/API，实际命中 TestHire400PositionBackups 的两份旧发行、TestStaffing312OriginalPositionMembersUpgrade、TestStaffing312HierarchyColumnUpgrade、TestStaffing315DepartmentAllocation、TestWorktimePublicationColumnsUpgrade，五个根用时 179.549 秒，通过。另运行 E 临时 profile 的 `make smoke`，指定 staffing307、staffing312-hierarchy、staffing315-allocation 三个文件及原采用、恢复和分配场景。Chromium 实跑 6 个目标用例和 5 个企业前置，共 11 个通过。包含部门额度同日重选、获权小计、冻结发布的恢复、职务原采用和未知提交按原号取回。[部门分配浏览器用例](../../tests/e2e/staffing315-allocation.spec.ts) · [汇报发布恢复](../../tests/e2e/staffing312-hierarchy.spec.ts)

另以 `CHNHCM_GRADE_G2_CAPACITY=1 go test -tags=integration -timeout=2h ./internal/bootstrap -run '^TestStaffing310Capacity$' -v -count=1` 验证职务的已选职级及 D 的职级、阶梯反查。使用 1,000 个职务、1,000 个职级及 100 个阶梯。53 组正式请求共 5,300 次，错误 0，各组符合其约定。20 会话保存 100 个成员的阶梯 P95 为 202 毫秒。四轮重启读回真实接受及拒绝回执，均未新增来源或终态。用时 863.002 秒。[两轮容量实测汇总](data/410-job-position/capacity.tsv) · [真实重启回归](../../internal/bootstrap/staffing310_capacity_integration_test.go)

`make smoke` 另选 staffing308-zoom 和 staffing312-zoom 的职务、岗位，指定 admin 和 reader。Chromium 原生 200% 下四条业务流程及五个企业前置全部通过，两次自有浏览器 profile 都完成回收。[职务与岗位原生缩放](../../tests/e2e/staffing-zoom-suite.ts)

同一候选另运行 `make build` 和 `CHNHCM_STAFFING308_CLOCK_BROWSER=1 go test -tags=integration -timeout=15m ./internal/bootstrap -run '^TestStaffing308ClockBrowser$' -v -count=1`。Chromium 读取职务系列与职务的原版并核对服务端业务日，两种对象的首次日期都是 1900-01-01，记录显示北京时间 2026-01-15 08:02:03，仍可取得原始 2026-01-15T00:02:03.123456Z。21.390 秒通过。[受控业务日浏览器](../../internal/bootstrap/staffing308_clock_browser_integration_test.go)

### 5.1 与 D 额度候选的分歧账本和并发复验

D 在 [额度 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90) 说明了合入次序和分派职责。用其 `b10914f398926815a815089d01e9d3afb56c6811` 和 E 的 `1ca4e08950ac40df97d8c1d6a5b3c955cb8b8ef2` 在独立检出中合流演练。对 M03 Store.Terminal、Close、部门分配、原岗位备份以及启动准入逐处保留各方行为。两端共同的 00089 旧库由 E 开工时的 00077 固定备份正式升级而来。先用 D 原程序升级，004 清单从 130 到 126，共同候选再退出 E 的 22 列，留下 104。另一份先用 E 原程序升级，从 130 到 108，共同候选再退出 D 的 4 列，也留下 104。两份原库均同库重跑。5 份额度来源、5 份回执、5 份事件、36 条规则以及职务、岗位和汇报的原表逐行相同。

独立演练命中两处问题。D 的 `TestStaffing318OriginalPositionQuota` 在 00027 造数时，把岗位命令和来源写成两个空对象，表头与该来源也没有相同的记录列表。00105 准确报出记录及原命令字段不一致。演练用当时的岗位标识、原提交、有序修订和相同来源补足该样本，原 00027 额度断言全部保留，8.55 秒通过。独立的 00026、00027 真实旧发行备份先前已通过，加入两套迁移后再过，用时 40.80 秒。

另一处为 `DepartmentMembers` 同时联接岗位修订和 D 的额度历史视图后，原并发用例连续两次未在 3 秒内到达写入保护点，分别用时 176.03 秒、152.15 秒。按每个岗位的确切三元键查唯一额度来源，保留未核编岗位的空值及部门的所有有效期行。E 修复为 `d403054dd68b55035a9aa2b7415ad85cd0446f91`。在合流库 4 个岗位期间上比较整份结果，原查询与修复后逐值相同。一次通用计划执行耗时分别是 5.08 毫秒和 0.823 毫秒。原并发测试利用物理锁验证两个经办人同时争用同一个余额，经调整后在不变的时间和业务断言下 54.935 秒通过。D 的两个额度升级根用例分别保留未核、零额、原回执目标顺序和旧岗位核编原件。[部门分配数据入口](../../internal/contexts/staffing/infra/postgres/allocations.go) · [实库并发业务断言](../../internal/bootstrap/staffing315_allocation_integration_test.go)

E 自有候选再次实跑同一部门分配用例，85.125 秒通过，`make check` 通过。D/E 联合演练修复后从头执行岗位发布、汇报升级、两份旧发行、部门分配和两个额度升级根，共 6 个根、162.467 秒全部通过。演练提交为 `fdeb5ea7cc1a38fa6324b1ed5481b49ba5e42be5`。

### 5.2 与 F 任用任职候选的记录和旧库

在隔离检出接入 [F 的人员、任职及录用 PR #89](https://github.com/jacksonlee411/CHNHCM-P/pull/89) 候选 `4842d521ca6738383d97c239d5a1cd83414b8fa0`，保留 F 的人员、录用及任职布局检查和 E 的历史发布准入，复核双方都改过的岗位及薪酬采用查询。7 个 DB/API 根用例涵盖撤回和重新录用、旧资料修订、录用原条款、任职证据、00026/00027 原始备份、岗位发布成员和管理汇报，实跑 163.555 秒通过。

再以合流演练候选 `3a344985022654f27fdaaf8fbb6346611bdf5688`，对同一 00089 原库的两个副本，分别由 F、E 的正式 upgrader 先升级，再由共同程序补齐及重跑。5 份任用名单、29 个任职期间、1 份实际履职观察、18 份人事动作修订和 36 条占编规则，按原身份、修订、期间及成员次序逐行相同。职务和岗位 14 张表及汇报 6 张表也各自查回原值。F 先行路径的 004 目录是 130、112、90，E 先行是 130、108、90。第一次独立对账脚本把任职分段键写成 record_id，数据库拒绝该查询。查原表的 (instance_id, assignment_id, version, period) 后在这两份原库重跑，所有对账通过。

### 5.3 首批合并后的固定分支

规则 PR #86 和对应 main CI 完成后，在主线 `13d652313d32636c2877066675d13bb580900749` 接入余下 21 列。固定产品为 `8b41f160048f1f535d7aa48f27d15d2d32d621af`，其完整文件树 `3990e91e49d4fa88228d44353006fa4498bf1043` 与已实测的 `d403054dd68b55035a9aa2b7415ad85cd0446f91` 相同。重新核对 00098、00105 及各自真实依赖，生成的 SQL、旧表直接读写、运行准入、权限入口、回执和下游岗位采用，运行 `make check` 及 `git diff --check` 通过。固定 4497 的备份恢复、逐行对账及两种角色的业务复查结果在第 4 节。逐列核对 517 第 3 节，E 的 22 个原名均已退出，本分支增项为 0，其余分支行与本轮主线逐项相同。最终文档提交、本地 CI 前置及远端分片的实际结果随同一源分支 PR 登记。

### 5.4 法律实体用途进入主线后的复审

B 的 00094 经 [PR #84](https://github.com/jacksonlee411/CHNHCM-P/pull/84) 合入 `fb3df251b92df62951724e4992fae825471a325a`。E 固定分支接入后的提交为 `659e535794fd0d57760be99b4519ade85654756f`，与事先使用两个分支原头演练的全树 `b9b7c72c46f9efb8beda2466b3e848039001ea50` 相同。按所属分支保留了 517 各行、号簿及不同批准账本的准入条件。独立运行用途来源、已采用规则删除、岗位原成员、管理汇报及任职规则共 5 个 DB/API 根用例，111.593 秒通过。

在同一有历史的 00089、00093 库上，B 先行的 004 目录为 129、128、107，E 先行为 129、108、107。原 20 条法律实体用途成员、36 条任职规则、14 张职务岗位表及 6 类管理汇报原件，在每一步都按身份及修订取回。补充 00110 后又在独立副本以正式 upgrader 实际运行两种顺序及新装，每库重复升级，两条路径和新装的最终目录完全相同。128 到 107 的差集逐名等于本 PR 的 21 列。B 也独立在 E 候选上验证了其 00099 分类后续批次。[B 已合入的 128 列目录](data/145-columns/joined-00089-00093-00094.tsv) · [共同候选 107 列目录](data/410-job-position/main-00094-and-00110.tsv)

### 5.5 旧职务与岗位原提交中的英文名称

PR #91 首次候选 `4ebdc05380cec5f5d28ece0389a42182dad69800` 的 DB/API 第 1、3、6 片分别在 00055 试用修复、00056 首次登记位置和 00056 生命周期恢复中失败。三者均报告 `staffing.job_source.operation.Input.nameEn=1`，00105 整笔回滚。同候选本地以 00056 原版 `39660e70ded3257fe0c3e483e694dbe12f81bc2b` 生成的备份复现，用时 47.042 秒。两份职务原提交中，一份有非空英文名称，另一份缺省。原映射只保留了修订事实与更正项中的英文名称，遗漏创建原提交中独立提供的值。原程序可沿用原库，新程序会在启动时拒绝尚未完成升级的账本。[第 1 片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47474933148/job/145535481005) · [第 3 片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47474933148/job/145535480889) · [第 6 片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47474933148/job/145535480887)

修复提交为 `fbfecb55bd31a3f51deca8bd19a6fbe833a4686d`。重新评审旧版及当前的 Input、Changes、来源读写、当前字段权限和按原号回执。两种对象按实例、对象及发布来源分别保存名字原文和是否提供，在删除原列前逐份还原整个命令。当前办理继续使用现行 Go 字段合同。00110 依赖 00105，为已先行升级的固定库补齐相同字段与视图。首个 00105 核对过完整原命令，该版本成功升级的库中这些原键均缺省。按原库实物或账本缺少字段、视图、约束或 00110 的场景，API 和 upgrader 只接受匹配的布局。[00105 回填](../../db/migrations/00105_job_position_fields.sql) · [00110 补齐](../../db/migrations/00110_staffing_submitted_english_name.sql) · [实物准入反例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

PostgreSQL 18.6 在原 00056 资料上以未修版本报告 1 行，原命令和 00105 账本保持原状。修复后，按原业务键逐行比较两份完整请求，通过后同库再运行一次。另一个副本故意将值改为数字，修复程序准确报 1 行并回滚，补回原文后同库升级和重跑通过。两份库的完整命令摘要均为 `a9e6f2a61d1d0642b96df5da4619d8fde2137eef845c652ccbc154cb864c8fda`。边界样本区分键缺省、显式空值、空串和保留前后空格的原文，另验证同一请求顶层空串与更正项独立文字可以同时保留。[岗位边界样本及整笔回滚](../../internal/bootstrap/catalog_columns_integration_test.go)

实跑 `go test -tags=integration ./internal/bootstrap -run '^(TestStaffing312OriginalPositionMembersUpgrade|TestRetainedRecordModesUseFirstPublishedSource|TestLifecycleRepairFromPreviousRelease)$' -v -count=1`，148.092 秒全部通过。00055 的 `TestProbationRepairFromPreviousRelease` 独立实跑 105.878 秒通过。00055、00056 的原提交、登记位置、修订、权限收回和各自对账均保留原断言。实物准入 `TestT07ExactCurrentMigrationSetAdmission` 包含英文名存在标记、岗位原提交视图及 00110 账本缺失的反例，整根 74.697 秒通过。[首次登记位置与撤权](../../internal/bootstrap/record_modes_restore_integration_test.go) · [00055 试用历史](../../internal/bootstrap/probation_restore_integration_test.go)

固定 4497 于更新前再次保存 8b41f160 的全库和构建，备份 SHA-256 为 `1d241bcec09b094a7cd22464f9e44a581155fb2c043eb54c1c9d7cb661d15062`。在隔离恢复副本连续升级两次，25 张表逐主键保留全部原值，11 份职务、7 份岗位完整原提交与经办人也按原号逐份一致。固定原库随后更新到同一修复提交。004 从 108 到 107，只退出 B 的 `organization.legal_purpose_member.fact`。从 4497 以 admin、reader 各取回 8 份规则历史、3 个冻结节点、1 条上级关系和两份职务岗位书签，当前资料及变更日志均返回 200。管理员取回自己原回执，reader 的回执继续按主体裁剪。profile 为 details-407-e，Web 4497、API 8497、DB 54497。[固定验收原址](http://127.0.0.1:4497)

### 5.6 系列与职类覆盖校验的高并发复验

在已接入 00094 的修复产品 `fbfecb55bd31a3f51deca8bd19a6fbe833a4686d` 上运行 307 容量，当时本机也在构建并执行 DB/API。20 个会话停用被 500 个职务采用的系列时，100 次请求中有 24 次返回 503，预期为有原回执的 409。职务普通保存与管理员候选的 P95 分别为 641.299 和 713.273 毫秒，均超过 500 毫秒。旧候选随后开始的 310 在样本准备后中止，未取得完整容量结果。

覆盖检查此前为每个相关职务组装完整发布并解码。复核职务系列、职类两处调用和 Go 的有效期判断后，提交 `a0ae4d3f8df44c88fc0d44e9a63c493559850b45` 将读取限定到当前发布的原修订期间。`70a916ad4da146fd9708fe01176a60ddb6aa9e75` 对每一个匹配的职务来源只筛选一次，随后按该来源的实际成员顺序读取全部期间。适用的企业、实例、锁、权限和两种覆盖判断沿用原合同。[SQL 查询](../../db/queries/staffing/queries.sql) · [Go 生效期间检查入口](../../internal/contexts/staffing/application/commands.go) · [职类覆盖检查](../../internal/contexts/staffing/application/function.go)

在四份有历史数据的 PostgreSQL 18.6 实库上，对每个企业已出现的系列和职类分别按原查询、现行查询逐行比较，32 个筛选的 2,808 个有序期间全部相同，含已无当前采用的空结果。1,000 个职务的同一份数据库中，系列和职类各返回 1,380 行。各执行五次，系列的中位数从 157.436 降至 15.714 毫秒，职类从 148.313 降至 14.499 毫秒。

同一产品启用 `CHNHCM_M03_CAPACITY=1 CHNHCM_GRADE_G2_CAPACITY=1`，串行运行 `go test -tags=integration -timeout=75m ./internal/bootstrap -run '^TestStaffing(307|310)Capacity$' -v -count=1`。307 的 3,100 次与 310 的 5,300 次请求全部通过，两个根分别用时 397.57 和 776.02 秒。307 的 20 会话普通保存、管理员候选和 500 引用停用拒绝 P95 分别为 423.329、163.277 和 402.726 毫秒。重启后的原来源与回执均按原号核对。[各场景请求量、错误与 P95](data/410-job-position/capacity-latest-main.tsv) · [307 容量断言](../../internal/bootstrap/staffing307_capacity_integration_test.go) · [310 容量断言](../../internal/bootstrap/staffing310_capacity_integration_test.go)

`go test -tags=integration -timeout=45m ./internal/bootstrap -run '^(TestStaffing307InverseCoverageAndArchivedSources|TestStaffing307FamilyWriteRaces|TestStaffing307ReassignmentAndStopDeletionBothLockOrders|TestStaffing307CandidatePeriodsAndExactLabels|TestStaffing314FunctionRaces|TestStaffing314IndependentJobCandidates)$' -v -count=1` 实际命中六个根，106.577 秒通过，涵盖改类、原来源、双向锁序和跨期间的分类候选。另以任务临时 profile 运行三个受影响页面的 `make smoke`，进入原采用、原提交、汇报结构日和部门额度同日重选流程，含企业前置共 11 个 Chromium 用例通过。固定 details-407-e 的原构建和全库在更新前另行备份，恢复副本连续升级两次。原址 4497 的 25 张 E 表、两类原提交及经办人、admin 与 reader 原书签和回执复查通过，004 清单保持 107 列。[正常业务源及竞态](../../internal/bootstrap/staffing307_races_integration_test.go) · [固定验收入口](http://127.0.0.1:4497)

### 5.7 主线接入职务系列及职类后的最终复验

[上游 PR #92](https://github.com/jacksonlee411/CHNHCM-P/pull/92) 由 `a593e4b52439305fc977b232b4908065027e964f` 合入 `d1ff9bc51f8ba125b8537df94f93069d675d0814`。E 固定分支以实际主线为第二父提交，产品为 `48d6fd2d8fd0e9126209653ea2408ccfdd4d2d39`。复核了上游和 E 的启动准入、不同账本、原修订读取、共用存储入口和依赖对象。独立演练 `00e35d865becee45c1919c3b3fb120de3614d1b7` 与该固定候选的代码、生成物和 SQL 全部相同。各分支的 517 原行、迁移号及先前验证材料均保留。

在两份独立的 PostgreSQL 18.6 历史原库中从已应用 00089、00093、00094 的原账本开始。先用上游的正式 upgrader，再用共同程序升级和重跑，004 按列实测 128 → 110 → 89。先用 E 的正式程序，再用共同程序升级和重跑，实测 128 → 107 → 89。从有上游变更的实际布局补 E 时，21 个退出项逐名等于本 PR 所列原字段。新装库两次升级后的目录也与两份非空历史库逐项一致。14 张职务岗位表、6 类层级原件、20 个用途成员和 36 条任职规则继续按身份及修订逐行一致。另按原身份和位置比较职务系列、职类各 9 项来源、修订、当前成员、回执和发布字段，两种升级次序一致。[共同候选完整目录](data/410-job-position/main-d1ff9bc51f8b-with-e.tsv)

固定分支运行 `go test -tags=integration -timeout=65m ./internal/bootstrap -run '^(TestClassificationColumnsUpgradeAndRollback|TestHire400AssignmentPolicyColumnUpgrade|TestStaffing307PairAndExactAdoption|TestStaffing307SelectionCSVAndNavigation|TestStaffing312HierarchyColumnUpgrade|TestStaffing312OriginalPositionMembersUpgrade|TestStaffing314ClassificationQueryAndSelection|TestStaffing314FunctionRaces|TestStaffing315DepartmentAllocation|TestT07ExactCurrentMigrationSetAdmission)$' -v -count=1`，实际命中 10 个根，379.857 秒全部通过。产品更新前保存原构建和全库，备份 SHA-256 为 `79bb1b02b1fc29335db80c98d1d93c3a4b353e5c736457fd49437c3b3bc0c2fa`。两次恢复升级、25 张原表、11 份职务和 7 份岗位完整提交与经办人逐项相同。原址 4497 的管理员与查询者各自取回旧书签、期日结果和获权回执，固定库目录由 107 变为 89。[E 原验收地址](http://127.0.0.1:4497)

以独立 profile 运行 `make smoke`，从正常菜单验证职类建立和只读者直接提交拒绝、从职类目录到职务的双维保存与查询、职务旧版的准确系列名称及撤权裁剪。3 个职务与职类流程、5 个企业前置全部通过。[职务旧采用](../../tests/e2e/staffing307.spec.ts) · [职类与职务的双维采用](../../tests/e2e/staffing314.spec.ts)

先前 E 候选 `79742d81db778490071076495b7c62338d128ebd` 已通过本地 2 个升级根和 10 个浏览器前置。远端质量和前置成功。00099 进入主线后该候选出现共用入口合并冲突，停止该运行，9 个 DB/API 分片和 16 个浏览器分片均已取消，integration 与 browser 汇总未通过。共同候选重新执行完整验收。[此前停止的运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47483900249)
