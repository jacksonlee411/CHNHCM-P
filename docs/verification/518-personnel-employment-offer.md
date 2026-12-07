# CHNHCM-518 人员档案、任用任职及招聘录用原件验证

## 1 版本与实库差集

2026-12-05，固定树 `wt-dev-f`。分工主线为 `69c62463d93e08ac13705b5a473643028551549f`。工时批的产品为 `42ffbe70c17dc3c47c1c27f64ca114a3758ca512`。本批产品提交为 `cc2ae04ef92aef1ae4fd05f8599550ad53e44f9b`，补齐同连接升级重试后的受测版本为 `8b9d209f27dd8442bdd80b141d9cb1b05183e532`。[19 列方案](../archive/plans/518-personnel-employment-publications.md) · [工时发布及工资采用](518-worktime-publication.md) · [全仓逐列登记](../archive/plans/517-jsonb-column-remediation.md#column-register)

| PostgreSQL 18.6 的实际状态 | 正版本数 | 有 JSON 类物理列的 schema / 表 / 列 | 有序目录 TSV 的 SHA-256 |
| --- | ---: | --- | --- |
| 4386 开工，连续至 00088 | 88 | 13 / 110 / 131 | [00088 清单](data/517-document-columns/after-00088.tsv) · `5acfa66737259377afca969ca1c1dc2e235c89706e4f74ce2ee8fd128da8275d` |
| 工时批，连续至 00089 | 89 | 12 / 109 / 130 | [00089 清单](data/518-publication/after-00089.tsv) · `c5215e02c76e34172ca91b9235c1914f696915c97feb8e2905b7a73c62251eb6` |
| 本批新装及带历史旧库升级，00001–00089 加 00095、00100、00104 | 92 | 10 / 97 / 112 | [本批目录](data/518-personnel-employment/after-f-00104.tsv) · `932a63b1db4b95f794c10a0011a715e739b7be23d3e1f10b6f50174882a7465b` |

前后均运行 004 第 2 节同一条递归查询。00089 至本批的完整列名差集为下表 18 项，新增 0。工时与本批合计 F 19 项。00095 依赖 00087，00100 与 00104 均依赖 00055。直接从空库和 4386 的仓外备份还原库各运行两次正式 `cmd/upgrader -mode migrate`，账本和目录逐行一致。[原 SQL](004-jsonb-column-review.md#2-如何复查物理列) · [完整退出列](data/518-personnel-employment/removed-f-18.tsv) · [迁移依赖](../../db/migrations/README.md)

## 2 按原实例、业务身份、来源和修订对账

独立旧库与已升级副本按原表主键逐行比较全部原字段。任职和预留分段以实例、对象、版本、期间组成业务键。覆盖人员、任职、录用及工时 136 张原表、2,149 条有键原行。另用可重放 SQL 对 18 列和 123 个含确切修订的任职来源成员独立导出 452 组原键及内容摘要，逐行相同，整份输出 SHA-256 为 `03d2d5570ab54594054b3f8f771590be9e458f07f05b9b9ec7b6165578af98da`。原目录没有历史查询，另在带数据的 00089 库构造含共享版本及空集合的来源。[逐键对账 SQL](data/518-personnel-employment/original-row-digests.sql)

下列命令在对应的库连接下运行。登录设置、原始值和备份保存在仓外。SQL 的结果只包含原表名及两个摘要，显式区别可空证据与对象成员缺失，同时核对数组顺序。

```sh
psql -XqAt -F "$(printf '\t')" -v migrated=off -d service=before518 -f original-row-digests.sql > before.tsv
psql -XqAt -F "$(printf '\t')" -v migrated=on  -d service=after518  -f original-row-digests.sql > after.tsv
cmp before.tsv after.tsv
```

| 原物理列 | 被核对的原身份、历史样本和获权读端 |
| --- | --- |
| <a id="history-scope"></a>`personnel.history_query.scope` | 按查询号、主体、会话、人和任职恢复。三个有序来源包含一个空版本集。同一修订在两个来源分别为真和假。日志查询恢复、撤权后的差异与过期按现权核实。 |
| <a id="identity-basic"></a>`personnel.identity_payload.basic` | 对照 35 份原身份版本。另测空的曾用名、闰日生日、原国名及档案更正后的旧书签。两个非法日期连同未知键按受影响行数拒绝。 |
| <a id="identity-nationality"></a>`personnel.identity_payload.nationality_adoption` | 固定旧库 35 项均为空。在合成档案核对原国家、来源、记录、修订及采用日，另测原国名和手录值。 |
| <a id="item-adoptions"></a>`personnel.profile_item_payload.adoptions` | 35 份栏目值。两份来源复用同一地址行修订，逐来源、行、选择位置比较有序祖先。已签发来源不能续加祖先。 |
| <a id="item-fields"></a>`personnel.profile_item_payload.fields` | 按栏目行、独立修订和原序核对 35 行。家庭与地址整笔更正、最高教育及学位、资格、前导零账户、限期健康字段均经正常入口验证。 |
| <a id="source-decision"></a>`personnel.source.decision` | 固定库 35 笔为空。实例内另核 `00123` 改为 `00057`、办理理由、原依据及闰日截止，原档案来源可查。 |
| <a id="source-verification"></a>`personnel.source.verification` | 固定库 35 项为空。00026、00027、00031、00034、00036 和 00038 的带资料旧备份各保留三份非空核验，其中两份未确认且候选摘要为零字节，一份已确认且候选摘要为 32 字节，材料摘要均为 32 字节。按原来源比对三个具名值。显式 JSON null 的两行触发整笔回滚。 |
| <a id="terminal-fault"></a>`personnel.terminal.fault` | 原主体和提交号下 35 笔为空、1 笔含拒绝。核对原状态、码、字段、文字、请求摘要，覆盖重送原拒绝、异内容冲突和当前读取权限。 |
| <a id="offer-terms"></a>`recruiting.offer.terms` | 两个原录用号各自的首版。独立样本保留稀疏条款和旧单位原文。签发用途下的两项绑定保留原序。准确首版书签在后续接受、再预留后仍可读取。 |
| <a id="amended-terms"></a>`recruiting.offer_revised_terms.terms` | 五份后继条款逐确切修订对账。样本依次含顺序相反的绑定、显式空值及空集合。旧回执取当次版本，签发后另行追加旧绑定被拒绝。 |
| <a id="offer-segment"></a>`recruiting.offer_segment.adoption` | 15 个预留段按录用、版本及期间核对原采用。正常入口核对发出、接受、仅转换自己的预留、撤销、异内容重送和撤权后查回。 |
| <a id="appointment-members"></a>`staffing.appointment_version.members` | 两份签发版。另造相同人员行在两版颠倒顺序，保留早期名单行修订并兼容无行号单人决定。签发后新增旧名单行被拒。 |
| <a id="assignment-adoption"></a>`staffing.assignment_segment.adoption` | 99 个原任职段按任职来源和期间对账。采用日期与实际任职段日期分别取值。岗位人数、部门职务名称、原政策及原额度引用随当次分段保存。 |
| <a id="assignment-grade"></a>`staffing.assignment_segment.grade_ref` | 14 份原实际职级和 85 个空值，核对职级及原职务身份、来源和修订。晋升六条路径、原任职的工资归属和基本工资读取一并检验。 |
| <a id="assignment-place"></a>`staffing.assignment_segment.location_ref` | 地点 52 个对象、47 个空值。早期只留 ID 的原件与具备原名及修订的原件逐段恢复。调动与更正沿原任职来源查回。 |
| <a id="duty-fact"></a>`staffing.duty_observation_revision.fact` | 1 份原核实出勤，按核实单和版本还原派令、名单行、岗位、起止和核实截止。原派令及实际履职的期限、岗位占用经真实事务验证。 |
| <a id="action-adoption"></a>`staffing.employment_action_revision.adoption` | 对账 64 个办理修订及 123 个来源成员。另用首办和后续来源共用同一办理修订，保留各份来源成员、业务日及分段、用途、绑定的原序。办理同日的事实沿 506 规则投影。 |
| <a id="action-operator"></a>`staffing.employment_action_revision.operator_snapshot` | 64 份原经办。合成旧件另含空经办。按原办理修订核主体、原显示名、登录名、类型和身份证据。获权经办人与普通查询者直接访问同一原件分别核验。 |

人员字段和查询读写见[00095](../../db/migrations/00095_personnel_profile_columns.sql)与[人员存储](../../internal/contexts/personnel/infra/postgres)。录用发行、改发与分段读写见[00100](../../db/migrations/00100_recruiting_offer_columns.sql)及[签发与读取](../../internal/contexts/recruiting/infra/postgres/store.go)。任职原单、分段、办理及原件读取见[00104](../../db/migrations/00104_staffing_employment_evidence.sql)、[任职历史](../../internal/contexts/staffing/infra/postgres/assignment_history.go)和[工资采用的任职读取](../../internal/contexts/staffing/infra/postgres/pay_assignment.go)。


| 源域与直接消费 | 固定标识和原采用的联验 |
| --- | --- |
| M04 任职 → C 基本工资、A 工资归属 | `PayAssignment` 以实例内任职 ID 和业务日读取相应任职来源、实际职级和当前授权范围。基本工资用调动与再入职，工资归属用一人两岗、两个工资组和不同核算日历。均核旧采用和现权。[任职读端](../../internal/contexts/staffing/infra/postgres/pay_assignment.go) · [双岗归属用例](../../internal/bootstrap/payroll_attribution_integration_test.go) |
| M07/M08 → A 工资试算 | 以人员、任职、月份和发布修订读取当时的任职来源及确认缺勤修订。餐补逐行核 22 天 × 25.50 与 20 天 × 25.50，并按旧试算号取原有行和旧采用。[发布公共合同](../../internal/contexts/worktime/public/publication.go) · [工资试算取量](../../internal/contexts/payroll/infra/postgres/trial.go) |
| B 法律实体用途 → M05 录用 → M04 入职 | 来源保存原发布单位、用途修订和各段有序绑定。办理入职取被接受录用的版本，只转换该录用原预留。同提交号查回原结果，失败后整笔恢复。[录用公共合同](../../internal/contexts/recruiting/public/offers.go) · [录用转入职联验](../../internal/bootstrap/offer_hire_integration_test.go) |

受支持旧账本的形态核对和失败用例分别见[人员原件](../../internal/bootstrap/personnel_profile_columns_integration_test.go)、[录用条款](../../internal/bootstrap/recruiting_columns_integration_test.go)及[任职修订](../../internal/bootstrap/staffing_employment_evidence_integration_test.go)。

## 3 四轮评审与首败

| 受评版本、范围 | 触发与业务影响 | 修复及复验 |
| --- | --- | --- |
| 方案 `171f3bf`，人员、任职、录用合同及直接消费入口 | 固定库的登记核验均为空，仅凭该库退役会丢掉早期人员登记核验。录用的登记头与当时首版也可能详略不同。 | `cc2ae04` 按原人员来源保存确认标志和两种摘要，首版与后继条款分别按原身份保留。核对 00026 和 00027 原备份、两份录用及五份后继原件。 |
| 实现 `cc2ae04`，Go 写入、历史、SQL、索引约束、派生模型、存储准入及读库测试 | 保存点内以行 xmin 核对签发事务会误拒正常入职。一项既有入职测试还直接读已退出的采用列。 | 明细以签发时顶层事务封存。正常入职、派令名单、并发及封存后的追加均实跑。旧账本测试保留旧结构断言，新账本断言改读具名字段。见[入职验证](../../internal/bootstrap/first_hire_integration_test.go)与[旧任职修订](../../internal/bootstrap/employment_record_upgrade_integration_test.go)。 |
| 实库 `cc2ae04`、`8b9d209`，带数据回填、旧发行账本及准入 | 多次从同连接恢复旧账本时，会话临时形态检查函数仍存在，影响重试。三组各注入未知字段或错值，再拦截一行应迁原件。须能定位字段及数量。 | `8b9d209` 在各迁移完成时释放其临时函数。实际缺行分别报栏目 1、预留 1、履职核实 1，错误场景保留相应旧表、值和账本。恢复后同库两次运行 upgrader 均成功。 |
| 发布前预检 `8b9d209` | fetch 后核对主线 `69c62463d93e08ac13705b5a473643028551549f`，确认包含于产品 `8b9d209`。按实际差异复读三个 sqlc 包、启动准入、直接 SQL 测试和工资原采用。 | `make ci-preview` 选择 9 个 DB/API 与 16 个浏览器分片。`make ci-ready` 在已提交的 `8b9d209` 命中 2 个实库前置、10 个浏览器前置且全部通过。精确账本、三个故障回滚根用例和四种并行账本在修复后复验。 |

工时批合并后，最终复评的主线为 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398`，同步后的受测提交为 `fac4cb5cb79c886debd57e27cc779fbab04a7c09`。祖先关系成立，Go、SQL、页面、公共合同及业务测试与上述 `8b9d209` 逐文件一致。用两个提交各自的正式 upgrader 在不同的新装库和持久旧库还原副本中各执行两次。004 有序目录分别为 130、112 列，完整差集恰为本批 18 列。同步后再次实跑人员、录用、任职三组故障回滚，以及正式 00039 任用账本，共四个根用例通过。主线中已退出的工时列保持退出。[首批合并](https://github.com/jacksonlee411/CHNHCM-P/pull/87) · [首批 9 个 DB/API、16 个浏览器分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47460973104) · [合并后主线检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47465697511)

## 4 正常入口、旧账本和人工环境

旧数据核验读取了 13 份仓外备份、8 种原账本。以每种账本各自的业务原件和表结构确认身份。00026、00027、00031、00034、00036、00038 各版带原材料核验。00031、00036、00038 分别经原登录查回 7、9、11 笔回执。另在隔离库上还原 00034 和 00040，正式 upgrader 各跑两次，逐来源核实 9 笔和 6 笔原值。定号前的临时 00039 已有银行索引并缺少正式任用签发版，4 笔人员来源均无核验。upgrader 在改变其数据前拒绝。先前已按 504 留存该库及其正式后继，正式 00039 的任用原件和 outbox 路径另测通过。[504 旧库交接](504-personal-profile-fourth-batch.md)

以下为实跑根用例的重放命令。重复命中按各次执行分别列出。备份测试以 `CHNHCM_PERSONNEL_V26_DUMP`、`CHNHCM_PERSONNEL_V27_DUMP`、`CHNHCM_PERSONNEL_V31_DUMP`、`CHNHCM_PERSONNEL_V36_DUMP`、`CHNHCM_PERSONNEL_V38_DUMP` 提供相应旧原件。旧账本 00025 的专用用例 `TestPersonnelUpgradeFromBackup` 首次因缺少 `fixture.json` 和 `before.dump` 跳过。随后在仓外取回恢复脚本指定的原产品提交 `f7d84f192ff518555a60dfe939a78455d8a48597`，以其正常入口创建组织、岗位及登录样本，实跑 `TestBackupBeforePersonnel` 生成专用备份。受测提交 `4842d521ca6738383d97c239d5a1cd83414b8fa0` 指定该备份单独实跑 `TestPersonnelUpgradeFromBackup` 通过。正式 upgrader 同库重跑后可取原 BU、岗位及登记前权限。再次备份、恢复并重启后，原人员来源、改号回执和保全处置结果吻合。旧产品和配套材料独立于当前构建，合成登录资料保存在仓外。[原备份生成与恢复脚本](../../tests/integration/testdata/personnel/restore.sh) · [两次恢复断言](../../internal/bootstrap/personnel_restore_integration_test.go#L27)

另从原产品 `9c490a97f73ea887331190367506419698b45495` 和 `b647031b8f64abf7447d81888d1dd399354bb4d5` 用当时的岗位入口生成 00026、00027 两份独立备份。执行 `CHNHCM_STAFFING_BACKUP_DIR=<仓外备份目录> go test -tags=integration ./internal/bootstrap -run "^TestHire400PositionBackups$" -count=1 -v`。首轮 00026 通过，00027 在撤销额度历史读权时引用了只在新装测试库安装的视图，SQLSTATE 为 `42P01`。修复 `5cee2ef46a3b3661f0f35120aa9a9e899c2e759a` 改用现行授权入口。两份原账本都完成两次升级，原岗位版本及办理号可查。00027 的额度新增、更正和删除回执均定位原记录，异内容复用原号得 409。撤权后仍返回原办理结果，原版、记录来源和记录标识三个受限字段均已裁剪。复验两个子用例通过，原岗位、额度及回执校验值一致。[旧库生成脚本](../../tests/integration/testdata/hire400/restore.sh) · [恢复与撤权断言](../../internal/bootstrap/hire_upgrade_integration_test.go#L25)

- 人员与录用业务及旧结构共 17 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./internal/bootstrap ./tests/integration -run '^(TestAcceptedOfferConvertsItsOwnReservationOnce|TestOfferHireWithoutReservedSeatsAndIncompleteIdentity|TestPersonnelAddressTypeUpgrade|TestPersonnelProfileColumnsUpgrade|TestRecruitingPublishedTermsUpgrade|TestRecruitingOfferReservationAndDecision|TestOfferQueryCurrentAccessAndLifetime|TestPersonnelAddressFamily|TestPersonnelFamilyRejectedReceipt|TestPersonnelExpiredPrimaryAddress|TestPersonnelAddressDirectory|TestPersonnelBankHealth|TestPersonnelHealthReadAfterPolicyWait|TestPersonnelWholeProfile|TestPersonnelDocumentCountryAdoption|TestPersonnelEducationCredentials|TestPersonnelRetentionAndFieldAccess)$' -count=1 -v`。
- 任职及其工资、出勤消费者共 14 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./internal/bootstrap -run '^(TestActualDutyPreservesFullPositionAndThreeDayExcess|TestAppointmentDecisionFirstHire|TestAssignmentPromotionUsesActualGradeAndOneDailySource|TestBasePayScopeTransferAndRehire|TestActualManagersConcurrentAndExit|TestTransferCorrectionAndExitShareExpectedSource|TestEmploymentRecordUpgradePreservesWithdrawnAndReplacementHires|TestFirstHireAndPurposeProtection|TestPayrollAttribution036|TestAttendanceMeal226|TestConfirmationReplaysEarlierTransfer|TestRelationshipProbationSharesOneRealDecision|TestSecondaryReplayChecksOriginalPositionReadFields|TestStaffingEmploymentEvidenceUpgrade)$' -count=1 -v`。
- 补核人员正常登记、日志、权限和查询寿命共 4 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./tests/integration -run '^(TestPersonnelLogPaginationAndFilters|TestPersonnelLogAuthorizedSourceDifferences|TestPersonnelRegistration|TestPersonnelMaintenanceAndQueryLifetime)$' -count=1 -v`。
- 三个新迁移的故障、封存及旧任职历史共 4 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./internal/bootstrap -run '^(TestEmploymentRecordUpgradePreservesWithdrawnAndReplacementHires|TestPersonnelProfileColumnsUpgrade|TestRecruitingPublishedTermsUpgrade|TestStaffingEmploymentEvidenceUpgrade)$' -count=1 -v`。
- 正式 00039 签发版、事件和升级重跑共 1 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./internal/bootstrap -run '^(TestPublic39UpgradeToBankHealth)$' -count=1 -v`。
- 当前精确账本、残缺结构及准入共 1 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./internal/bootstrap -run '^(TestT07ExactCurrentMigrationSetAdmission)$' -count=1 -v`。
- 五版仓外原备份和主线前缀共 6 个根用例通过。命令为 `go test -tags=integration -timeout=70m ./internal/bootstrap -run '^(TestPersonnelPrimaryDocumentUpgrade|TestPersonnelProfileV27Backup|TestPersonnelMainlinePrefixes|TestPersonnelProfileV31Backup|TestPersonnelProfileV36Backup|TestPersonnelProfileV38Backup)$' -count=1 -v`。
- 分叉账本的命令为 `go test -tags=integration ./internal/bootstrap -run '^TestCompensationUpgradeFromReleasedLedgers$/(published_time_89|profile_without_time|recruiting_without_profile|employment_without_recruiting)$' -count=1 -v`。分别由 00089、00088 加 00095、00089 加 00100、00089 加 00095 和 00104 升级。四条路径均通过。
- 浏览器执行 `make smoke SMOKE_PROFILE=personnel-employment-518-f SMOKE_FIXED_WEB=1 SMOKE_ARGS="tests/e2e/personnel.spec.ts tests/e2e/first-hire.spec.ts --grep 'T01 同名直接登记|T01 变更日志跨页|M04 办理记录查询和原笔更正 (1440x900|原生200%)|M05 录用预留与本人接受 (1440x900|原生200%)|515 录用只读经办人的重试' --workers=1"`。12 项通过，其中 5 项创建企业业务前置、7 项验证已选业务，包含查询跨页、授权收窄、原笔更正及接受后查回。临时 profile 已回收。

固定环境运行 `m01-profile-f`，Web 4386、API 8386、PostgreSQL 54376。按 003 先保留可恢复的 00089 原库转储及原构建，在隔离库实际还原，再执行 `CHNHCM_LOCAL_PROFILE=m01-profile-f python3 scripts/local-bu.py up --first-hire --sensitive-profile --fixed-web`。核对进程所用 API 文件、2,270 个构建源文件与 5 个原 HTTP 地址返回的 Web 文件，均对应 `8b9d209f27dd8442bdd80b141d9cb1b05183e532`。固定库的 004 目录与同版新装库一致。

在更新前和更新后，admin、reader 分别从 4386 正常菜单和旧书签打开人员档案。管理员查看获权的完整号码并查回四笔人员原回执。查询员仅见掩码。管理员从两份旧录用的首版与后续版、聘用与调动两份原件均获 200，再查两份旧录用回执。查询员访问相同六个原件均得 403。两角色的响应内容、确切版本和授权结果摘要前后逐组一致。精确切换时的备份与原址逐行对账，136 张原表的 2,149 个原键原值一致，复查只新增两条目录查询。旧构建及可还原备份留仓外，固定环境由 F 保留至下次更新或用户验收结束。[人员历史书签](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33?source=1e0d2568-da43-4652-910e-d25e33d7dd64) · [录用首版](http://127.0.0.1:4386/recruiting/offers/1968db45-c51f-4755-94ac-e50e3bd49f36?sourceVersion=c1e0ce41-068e-4ccc-8d53-4f15f6c261ca) · [调动原件](http://127.0.0.1:4386/personnel/employees/c9f671e4-35f0-4d0f-bdc1-eda1c9fb86fb?tab=history&logAction=0d576a33-e994-481a-a296-543013642233&logRevision=9a46bfd3-f7c4-43d0-ada9-23baedc8f876&assignment=da4578ea-e5b8-45c5-80a4-f21e467a6563)

## 5 万人名录复验

在 `4842d521ca6738383d97c239d5a1cd83414b8fa0` 显式启用 M01 万人真实 HTTP 测量。第一轮全范围名录 20 会话 P95 为 571.06 毫秒，超过 503 的 500 毫秒目标。同机复测为 559.74 和 566.56 毫秒，主线 `75ad6c99f27e` 为 510.09 毫秒。按原条件查看 PostgreSQL 执行计划，原查询为 10,000 名可见人员逐人探测同一编号，缓冲命中 20,331 次。修复 `1cee02a65ab2ab0f3c5895b7165bfc4532a874e3` 依据实例和编号的唯一键先查一次，缓冲命中 333 次。并发采样中该条 SQL 平均执行时间从 77.31 毫秒降至 32.69 毫秒。[人员名录读取](../../internal/contexts/personnel/infra/postgres/read.go) · [原用例及容量合同](../specs/m01/503-person-registration-design.md#m01-capacity)

逐请求计时发现，旧容量程序以一个同时活动会话为 20 会话组预热。计时开始时连接池有 1 个连接，并发计时期间扩到 12 个。最慢的 20 次请求全部在首批 0.5 毫秒内发起。修复 `bafdf60351d72075242e2b469476b1d31a486a1e` 按各组的实际并发度完成 20 次预热，单列首次并发成本，随后完整计时 200 次。首次按此口径测得全名录 339.41 毫秒，旧号和保存分别为 766.51 和 779.94 毫秒，均留作首败。同机复验时按组核对预热、实际 HTTP、错误、耗时和分位。[六条人员链路](../../tests/integration/personnel_capacity_test.go) · [九栏档案链路](../../tests/integration/personnel_nine_sections_capacity_test.go)

受测版本为 `bafdf60351d72075242e2b469476b1d31a486a1e`。命令为 `CHNHCM_PERSONNEL_CAPACITY=1 go test -tags=integration -timeout=30m ./tests/integration -run '^(TestPersonnelCapacity|TestPersonnelNineSectionsCapacity)$' -count=1 -v`。Go 1.26.0，Linux amd64，8 个可用 CPU，16 GiB 内存，PostgreSQL 18.6，产品池上限 12。两个根用例的一会话和二十会话均通过。合计 400 次预热、4,000 次计时操作，计时阶段实际发出 7,600 次 HTTP 请求，错误数 0。20 会话全名录首次并发 P95 为 704.63 毫秒，预热后的 200 次为 381.67 毫秒。旧号定位为 288.68 毫秒，更正、回执和详情全链路为 266.08 毫秒，单列保存至回执为 216.91 毫秒。真实授权范围、末页和旧号独立预期、原栏目及其旧修订一并核对。[40 组分项实测](data/518-personnel-employment/directory-capacity.tsv)

<a id="merged-policy-ledger"></a>

## 6 已交付 00093 与人员、任职及录用的合流

E 的 PR #86 合并至 `13d652313d32636c2877066675d13bb580900749`。在 PostgreSQL 18.6 用这版正式 upgrader 对新装和 00089 持久库副本各跑两次，共有 90 个正版本，004 目录有 129 列。与 F 的 00089 主线逐列相比，仅退出 `staffing.assignment_policy_member.fact`。[PR #86](https://github.com/jacksonlee411/CHNHCM-P/pull/86) · [E 合并的主线检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47473187469) · [129 列完整目录](data/518-personnel-employment/main-00089-00093.tsv)

合流提交 `3f67ce4699985ed7fbb9747b0eb0c7db0df2d12c` 保留了 00093 的旧列与具名列准入、原来源的不可变约束，以及 F 三个迁移的准入和原件。复查共享的人员办理岗位输入、sqlc 及原分工登记。93 个正版本为 00001–00089 加 00093、00095、00100、00104。新装和带历史旧库各经正式 upgrader 两次后均为 10 个 schema、96 张含 JSON 类列的表、111 列，目录 SHA-256 为 `2c9ae69339c6475ff457053fc56f75b7bb32137f4bcb85df966d00d7caca61b4`。相对 129 列主线仅退出第 2 节列出的 18 列。[111 列完整目录](data/518-personnel-employment/after-f-and-00093.tsv) · [账本准入和分叉复验](../../internal/bootstrap/t07_storage_admission_integration_test.go#L76)

另以两份带相同业务原件的独立备份验证先后次序。一份来自 E 主线的 90 个正版本，另一份来自 F 单独受测的 92 个正版本。第一次并行检查误将尚在新装中的库当作终态对照。改为各路径独立核对预期账本及完整原键，再与已完成的新装库复核。两份库同库重跑后都补齐至 93 个正版本。逐行对照 109 个签发规则成员（实例、规则、签发版、记录和修订）及 452 项人员、任职、录用原件与成员。规则成员 SHA-256 为 `2082d92702ca6dacd1142703bfbbb75c4014c34e4cfe3364b4bd0e7e9257d8af`，452 项摘要与第 2 节一致。[原成员与修订的迁移核对](../../db/migrations/00093_assignment_policy_columns.sql) · [人员、任职和录用的逐键查询](data/518-personnel-employment/original-row-digests.sql)

在 `3f67ce4699985ed7fbb9747b0eb0c7db0df2d12c` 实跑 `go test -tags=integration ./internal/bootstrap -run '^TestCompensationUpgradeFromReleasedLedgers$/(assignment_policy_without_time|released_assignment_policy|personnel_employment_without_policy)$' -count=1 -v`，三个子用例通过。规则升级、任用就绪与规则恢复、删除已采用首行、双岗工资归属、三个 F 迁移的失败与重试另有七个根用例通过。在 `1c2e9f009e0c6ac215dc196d68e07ec51364b26d` 以 00025、00026、00027 的原产品备份再次恢复通过，正式新装和带数据旧库仍为 111 列。从旧原址和独立测试环境再走人员目录的现权与保留边界、原成员、多任职、旧号、日志、登记和查询寿命，九个实库根用例及含五项前置的十一项浏览器用例通过。[三种旧账本](../../internal/bootstrap/t07_storage_admission_integration_test.go#L76) · [占编规则旧库](../../internal/bootstrap/assignment_policy_columns_integration_test.go)

合流前的 PR 候选 `4842d521ca6738383d97c239d5a1cd83414b8fa0` 在浏览器 14/16 的“223 工资列表跨页排序与原行返回”超时。遮罩截图中二月的新查询已返回 23 人，测试仍在等旧工资期请求的响应。复查发现用例在选择工资期后立即提交筛选，没有确认旧请求已被拦截。修复 `7127a38285d64fe630da0a70c16280c33198d8c9` 先从正常控件定位三月，再等待二月未筛选请求真正命中后提交人员筛选。反向切期前也等待人员查询被拦截，原行、焦点、排序、分页和过期响应的业务断言继续执行。[分片首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467242906/job/145511193144) · [工资列表原请求与排序用例](../../tests/e2e/payroll223.spec.ts)

<a id="merged-purpose-ledger"></a>

## 7 已交付的法律实体用途绑定及迁移依赖

第四轮在 `9767d242827c411de3eab0b25002f886600d3d37` 对照公开号簿，发现合流时扩大了 00093 的升级准入。构造 00001–00087 加 00093 的隔离库，首次实测 upgrader 接受了缺少真实前置 00088 的账本。在 `db7a091328fe86a22c3264db973eba7238512ab3` 补上依赖判定。原负例明确拒绝后，逐项核实原账本未动。另测 00088 加 00093、00089 加 00093、F 的 00089 加 00095、00100 和 00104，三个正例均可升级。[公开号簿](https://github.com/jacksonlee411/CHNHCM-P/blob/migration-registry/events.jsonl) · [拒绝及正例的实库断言](../../internal/bootstrap/t07_storage_admission_integration_test.go#L76)

B 的 PR #84 随 `fb3df251b92df62951724e4992fae825471a325a` 合入。正式新装和 00089 旧库副本各跑两次，91 个正版本实存 128 列，完整有序目录与 B 留存的 TSV 相同。相对上一主线的 129 列只退出 `organization.legal_purpose_member.fact`。合流提交 `b80788632a7c0bfc83653a82afe8c64554cd9632` 保留支付主体、声明和绑定原标识及已交付的占编规则和用途账本，沿用 F 的原资料、签发名单和发布修订。B 同时改动了工资菜单和录用列表草稿，复核共享菜单的指针位置、列表已应用条件和 F 的工资期请求等待。[B 的 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/84) · [128 列主线目录](data/145-columns/joined-00089-00093-00094.tsv) · [B 的合流与页面复验](145-field-migration.md)

合流后由正式 upgrader 独立新装及恢复，均重跑。同一目录包含 9 个 schema、95 张带 JSON 类列的表、110 个物理列，SHA-256 为 `66ac763ff217fc324bcb5085cc26b64d04cffbde30d804eb2c761e01ad23c6ab`。账本为 00001–00089 加 00093、00094、00095、00100、00104，共 94 个正版本。以 B 已交付的 91 个正版本、F 在 E 合流后受测的 93 个正版本分别作带资料的起点，正式补齐后在两库分别再跑。两条路径的 21 个雇主用途声明成员按实例、归属、来源、成员、修订和原值逐行一致。成员 SHA-256 为 `4fcc6f26b4f3a0863d751dff2dfd53bf1d97b70e5083679614a0f56f48331b00`。452 项 F 原件及成员保持第 2 节摘要。相对最新主线仍只退出 F 的 18 列。[110 列完整目录](data/518-personnel-employment/after-f-00093-00094.tsv) · [按原修订对账的查询](data/518-personnel-employment/original-row-digests.sql)

<a id="merged-classification-99"></a>

## 8 已交付的职务系列、职类及两侧原账本

B 将职务系列与职类的 18 列随 00099 合入主线 `d1ff9bc51f8ba125b8537df94f93069d675d0814`。在 PostgreSQL 18.6 以该版正式 upgrader 分别新装、还原 F 的带历史 00089 备份，再各重跑一次。92 个正版本共 11 个 schema、93 张含 JSON 类字段的表、110 列。与 B 的有序目录逐字节一致，SHA-256 为 `2b0d63950e3b33e1dcc08f796a07c99b0edeee78e283e6b94013ec4408b75d2c`。相较 00094 主线再退出 B 的 18 列。上一轮 F 候选虽也有 110 列，两者的完整列名有别。[B 的 PR #92](https://github.com/jacksonlee411/CHNHCM-P/pull/92) · [B 合并后主线 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47484874706) · [B 主线的 110 列](data/145-columns/joined-00089-00093-00094-00099.tsv)

F 合流提交 `abef18805da5249de4e6eebae4769873f223af57` 接入 00099 的分类公开读取、具名列及成员表。核对系列和职类的旧修订、原职务采用、录用到入职以及基本工资选用原计划的读方，保留 00093 依赖 00088 和 00095 依赖 00087 的判定。00099 依赖 00024，00094 属于 B 先前发布的用途账本。增加三条准入路径，覆盖完整 00088 加独立 00099、B 先交付及 F 先交付。正式新装和同源旧备份各运行两次，均为 00001–00089 加 00093、00094、00095、00099、00100、00104，95 个正版本。004 目录有 9 个 schema、81 张含 JSON 类字段的表、92 列，SHA-256 为 `52fe25b9635ff6f5cfd5174c6e8e334de50605ac182e894fcedb11db8d3af84f`。相较上述 B 主线仅退出本批的 18 列，新增零列。[F 合流的 92 列](data/518-personnel-employment/after-f-and-00099.tsv) · [退出的完整列名](data/518-personnel-employment/removed-f-18.tsv) · [账本和准入测试](../../internal/bootstrap/t07_storage_admission_integration_test.go)

取 B 的 92 版和 F 的 94 版两份带资料历史库，升级后分别同库重跑。按 14 张系列和职类原表主键核对 276 行的全部旧字段，其中 368 份原 JSON 字段值逐项一致，包含每个签发来源的原成员顺序，摘要为 `899f531cc2ba9d06fb232ec1afd6195a8d37bd860009eeaef60f371c1b40bc66`。在两条路径按第 2 节的 SQL 另核 F 的 452 项原件和成员，均保持原摘要。分类中的非空查询、异常形态及失败重试另有 B 的独立带历史样本。[分类来源与成员还原](../../db/migrations/00099_staffing_classification_relations.sql) · [B 的逐列故障样本与直接消费者](145-field-migration.md) · [F 的逐原件查询](data/518-personnel-employment/original-row-digests.sql)

<a id="merged-job-position-110"></a>

## 9 岗位汇报、职务和岗位合入后的原件与账本

E 通过 #91 交付岗位汇报 3 列、职务 9 列、岗位 9 列，加上 #86 的任职与占编规则 1 列，E 的 22 列全部合入。以主线 `bcd0bf85e04bf145580d8565d7ac21e5b360a19a` 的正式 upgrader 在 PostgreSQL 18.6 新装、还原 00089 带资料备份，各运行两次。95 个正版本共有 11 个 schema、76 张含 JSON 类字段的表、89 列，004 有序目录 SHA-256 为 `19192f1a7c8ccf26bbd01304658d8c5b69a869b0a71765ef7b19f4381ee2d06b`。较上一版 110 列的主线退出上述 21 列，当前主线 F 已退出工时与缺勤 1 列、余 18 列。[E 的 PR #91](https://github.com/jacksonlee411/CHNHCM-P/pull/91) · [E 合并后主线检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47490847976) · [该主线的 89 列](data/410-job-position/main-d1ff9bc51f8b-with-e.tsv)

F 合流提交 `0a489b4b24d199099a329df00c79337845050f6c` 保留两边的文档登记、存储特征检查及跨域接口。核对原职务与岗位的来源成员、岗位汇报版本、录用预留转任、任职所采用的原岗位和薪资读取的原任期。完整 00088 后，准入识别 E 已发布的依赖次序以及 F 的独立迁移，另保留 00093 缺 00088 和 00095 缺 00087 的拒绝路径。新装和由 00089 还原的有资料旧库各跑正式 upgrader 两次，均为 00001–00089 加 00093、00094、00095、00098、00099、00100、00104、00105、00110，98 个正版本。004 目录共 9 个 schema、64 张含 JSON 类字段的表、71 列，SHA-256 为 `d6e3bfa4ad0fac75e0b4acfb8135409a6f150ea2b3262f7ce539ee1b1ee1a42d`。相对 E 主线 89 列恰退出 F 本批 18 列，新增 0。[F 合流的 71 列](data/518-personnel-employment/after-f-and-00110.tsv) · [F 本批退出的完整列名](data/518-personnel-employment/removed-f-18.tsv) · [真实账本准入用例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

分别取已交付 E 主线和此前 F 候选 `e552cf73075a29cec2dcf046ccd639b6151e2f0d` 的历史库，各自在独立副本升级、同库重跑。两份起始账本均有 95 个正版本，迁移集合不同。两侧升级后，F 的 452 项原件和来源成员均与第 2 节原摘要一致。按 17 张旧表的主键还原每行的所有原列，296 行中 396 份职务、岗位和汇报旧字段值的摘要均为 `12838ef6c46e9ee81767af9cf2b3ba662b8b36ac7eccfdfc3fa1684937857130`。按实例、对象、来源和提交号核对 36 笔职务命令。14 张系列及职类表中 276 行的 368 份原字段值也与第 8 节相同。两种选择草稿、三个岗位汇报表在 F 原库均为零行。汇报事件、回执、异常回滚及原岗位来源成员另有带样本的专项用例。对账脚本首轮误用另一种输出格式的 36 笔命令摘要，在基准校验即停止。按相同格式对原库、两侧新库各生成有序摘要，均为 `5d6f383aa5d8296640caefe79fd4978dc3c871f7097a360183c1e5481698c36f`。[F 逐原件查询](data/518-personnel-employment/original-row-digests.sql) · [E 的职务和岗位原件](410-job-position-columns.md) · [E 的岗位汇报原件](410-position-hierarchy-columns.md)

上一主线上的 F 候选 `e552cf73075a29cec2dcf046ccd639b6151e2f0d` 在 DB/API 5/9 触及 Go 包 20 分钟上限。到时已开始旧账本根用例的第 65 个子例，停在 `main_before_address_revision_links`。第 14/16 的工资名单与第 4/16 的地点删除回执均已在这次候选通过。核对分片计时表时，旧账本根的权重为 23 秒，在更早一轮成功的 F 托管分片中实测为 308.35 秒。改为按该次实测向上取整的 309 秒分配。每个账本继续从专属空库安装原版本、写入旧样本、升级并同库再跑，将 PostgreSQL 容器的生命周期提到同一组用例，子例结束时关闭连接并删除其专属测试库。全部 79 条账本路径和 20 分钟的原检查期限继续参与验证。[上轮 DB/API 超时](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47487483608/job/145575513630) · [旧账本根成功运行的实测时间](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47479860702/job/145551006842) · [全部独立旧库用例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

<a id="merged-payroll-access-111"></a>

## 10 工资消费端、逐份授权与两侧发布账本

A 通过 #85 交付 22 列基线和两项计薪归属增列。对合并提交 `de7f74563c63abe63d17ed9fe57c4ac7ec81bced` 运行 PostgreSQL 18.6 的正式 upgrader，新装与带资料旧库各运行两次。102 个正版本实存 65 列，004 目录 SHA-256 为 `0699e823698a7dd85ef50faa4300f40221bcb9641ca5c52b74fe5a0759448629`，与 A 登记的有序清单逐字节一致。相对上一版有 89 列的主线退出这 24 列，此时主线 F 余 18 列。[A 的 PR #85](https://github.com/jacksonlee411/CHNHCM-P/pull/85) · [A 合并后主线 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47495760734) · [该主线的 65 列](data/037-column-remediation/after-00089-00093-00094-00098-00099-00105-00110-00111.tsv)

F 合流受测提交 `5d45c57d113358c180a03640aaa0b24d672f0b40` 保留 A 的逐份授权、支付主体、工资试算与封存原件，以及 F 的任职、人员和录用原件。按双方的已交付依赖识别账本，保留 00093 对 00088、00095 对 00087、00108 对 00107、00111 对 00109 的要求。正式新装和从 00089 还原的旧库各跑两遍，105 个正版本得到 3 个 schema、41 张含 JSON 类字段的表、47 列，目录 SHA-256 为 `7e890643b582f2743ad3cf7e52a16c348c2653a79cd57ebec11330fb066206a6`。相对主线仅退出 F 本批的 18 列，新增 0。[合流后全部 47 列](data/518-personnel-employment/after-f-and-00111.tsv) · [本批 18 列差集](data/518-personnel-employment/removed-f-18.tsv) · [真实依赖与准入](../../internal/bootstrap/runtime.go)

两侧带资料旧库分别以 A 的 102 版、F 的 98 版账本起步，升级和同库重跑后，F 的 452 项原件与来源成员、E 的 396 份职务岗位值、B 的 368 份分类原值均按原语义和主键恢复。F 旧库涉及 A 的 23 张原表和 24 个字段，其中 230 笔授予、230 笔授予修订及 4 个查询目标共有 464 份 SQL 空值。还原这些字段及其余原列后逐键相同，摘要 `15e6e8131b59239303d716399044d096bdbf150594a7c110a1647bd7f93df6ce`。F 起点的 353 张原表中业务数据 20970 行逐行一致，账本仅增加 7 个 A 迁移。另在有实际数据的合成样本验证成员、金额、原请求、税费、付款、成本、撤权及现权读取。[A 的税费原件](037-statutory-original-columns.md) · [付款、成本与原回执](037-fulfillment-original-columns.md) · [工资与逐份授权](037-payroll-access-original-columns.md)

<a id="f-delivery"></a>

## 11 两批合并、最终候选与固定环境

| 范围 | 受测提交及其主线基线 | 合并与检查 |
| --- | --- | --- |
| 工时与缺勤发布 1 列 | `866ba7d8df5f08f8a2d65d6f7ede684d988d287e`，`69c62463d93e08ac13705b5a473643028551549f` | `75ad6c99f27e06cdf434ac8bc52f9298b8b40398`。[PR #87](https://github.com/jacksonlee411/CHNHCM-P/pull/87) · [PR CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47460973104) · [main CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47465697511) |
| 人员资料 8、任用任职 7、招聘录用 3 列 | `40e7286da5ad8618d5b08ba8a4521e067a8367b4`，`de7f74563c63abe63d17ed9fe57c4ac7ec81bced` | `94d52831f25ba57f91c2265b51f426c1e28521bd`。[PR #89](https://github.com/jacksonlee411/CHNHCM-P/pull/89) · [PR CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47497864450) · [main CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47500938246) |

两批的 quality、integration、browser 汇总均成功。按实际清单核对每批 9 个 DB/API 分片、16 个浏览器分片及前置。工时批 DB/API 根用例有 523 个通过、23 个跳过、0 个失败，浏览器含前置共 889 次通过。第二批 DB/API 根用例有 535 个通过、23 个跳过、0 个失败，浏览器含前置共 890 次通过。第二批的 26 个前置和分片作业均在最终候选实跑。主线核准复用同树 PR 的检查证据，三个汇总均成功。指定备份、容量测试等条件性跳过按其日志计数。F 的原产品备份和人员名录容量另行实测。四个公共迁移 00089、00095、00100、00104 均已登记 merged。[公共迁移号簿](https://github.com/jacksonlee411/CHNHCM-P/blob/migration-registry/events.jsonl)

在合并提交 `94d52831f25ba57f91c2265b51f426c1e28521bd` 上由 PostgreSQL 18.6 正式 upgrader 分别新装、恢复带历史原件的旧库，再在两库各运行一次，105 个正版本实存 47 列。对照 #89 的实测基线，差集恰为 F 的 18 列。加上先前工时批，F 的 19 列均已退出。对照开工 131 列，累计退出 84、新增 0。第 10 节的 A、F 两份已发布账本也得到同一份有序目录。452 项 F 原件及来源成员逐键一致，摘要 `03d2d5570ab54594054b3f8f771590be9e458f07f05b9b9ec7b6165578af98da`。职务岗位 396 份原值、系列及职类 368 份原值也按其来源和修订一致。[当前主线 47 列](data/518-personnel-employment/after-f-and-00111.tsv) · [人员、任职与录用 18 列差集](data/518-personnel-employment/removed-f-18.tsv) · [工时发布及原工资采用](518-worktime-publication.md)

**实库旧账本与业务复验。** 在最终候选用 `go test -tags=integration -timeout=20m -count=1 -v ./internal/bootstrap -run` 分组核对。业务组实际执行 10 个根用例，涵盖双岗工资、出勤餐补、调薪后封存、两种并发撤权次序、按原预留转任、三个 F 迁移的故障回滚和重试。具体为 `TestBasePayScopeTwoSessions`、`TestAcceptedOfferConvertsItsOwnReservationOnce`、`TestPayrollAttribution036`、`TestPayrollSealedMappingSourceRevision`、`TestPayrollScopeColumnRecovery037`、`TestAttendanceMeal226`、`TestPersonnelProfileColumnsUpgrade`、`TestSpringRaiseContinuesIntoSealedPayroll`、`TestRecruitingPublishedTermsUpgrade`、`TestStaffingEmploymentEvidenceUpgrade`。另有 3 个带非空数据和故障样本的根用例 `TestFulfillmentOriginalsUpgrade`、`TestStatutoryOriginalsUpgrade`、`TestStatutoryOriginalsRetryAndPermissions`，覆盖税费、参缴、付款成本、原幂等结果与权限。`TestCompensationUpgradeFromReleasedLedgers` 的 79 个独立旧库均通过，耗时 988.09 秒。原产品 00025、00026、00027 三份备份另行升级，核对原人员、任职岗位及来源顺序。较早合流时十项业务在 Go 默认 10 分钟期限内完成七项，第八项录用被中断、两项未执行。采用仓内 20 分钟期限后十项均通过。上述三份原产品备份及三项故障原件是在合流提交 `5d45c57d113358c180a03640aaa0b24d672f0b40` 执行，随后 `40e7286da5ad8618d5b08ba8a4521e067a8367b4` 仅补充目录和验收记录，运行源码相同。第 9 节涉及旧账本的前轮 5/9 超时经 `0b98820b` 修复，随后该候选的远程三项汇总均成功。该次独立账本根耗时 286.2 秒，DB/API 有 531 个通过、23 个跳过、0 个失败，浏览器含前置 890 次通过。它的基线仍是 E 的合并提交。此处两批交付统计以各自最终受测基线计。[上一候选完整复验](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47493172012) · [本次旧账本根的实跑](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47497864450/job/145607956790) · [按原修订采用工资](../../internal/bootstrap/raise_payroll_integration_test.go)

**浏览器首败与复验。** 工资名单在 `7127a38285d64fe630da0a70c16280c33198d8c9` 修复请求完成与断言间的时序。地点删除回执在 `e28489ed` 的远程 4/16 刷新超时。`db3eab27` 核对被删修订、接管记录与查回按钮，`473c8147` 核对首次企业上下文与原标识。法律实体回执在开发服务刷新时出现模块请求超时，`617b27ec` 限定为真实提交请求模拟丢失响应。固定构建复验有 11 项通过、两个回执在保存态超时。`e552cf73` 在响应体读完后模拟丢失，再按原号查回被删修订和接管记录。固定构建 13 项、开发服务 7 项复验均通过。更早两轮的开发服务曾分别有 4 项和 2 项未执行。`e552cf73` 的 16 个远程浏览器分片随后全部成功，含前置 890 项通过。合入 E 后三组正常菜单各通过 13、7、7 项，每组含 5 个企业前置。首次尺寸筛选未命中岗位 V01，随后补跑两种角色。合入 A 后本次浏览器实跑 11 项，含 5 个企业前置。从菜单核对三天实况的历史任职、办理更正、录用转任、计薪授予及原试算，覆盖 1440×900 和原生 200%。最终候选的生成物、`make check`、`git diff --check`、`make ci-preview` 及 `make ci-ready` 均通过。[工资分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47479860702/job/145551006931) · [地点首败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47479860702/job/145551006936) · [岗位与历史的菜单旅程](../../tests/e2e/staffing312.spec.ts)

**固定环境。** 先将 `0b98820bb58255a3bdaf56b9f0fa205030f2473c` 的运行构建及完整数据库保存在仓外，已在独立实例恢复。此前升级 E 的岗位库时，核查脚本用带引号的表名匹配系统目录，在读取原业务行前中止。修正标识符后，原库 157 张表的 2344 行均已对账。本次将 `m01-profile-f` 更新至 `40e7286da5ad8618d5b08ba8a4521e067a8367b4`。Web 4386、API 8386、DB 54376。运行中的 API、2298 个构建输入和原址实取的 5 个静态文件全部匹配受测提交。旧库 353 张表共 21114 行原数据及 99 条原账本。按原列或重建字段逐键核对，新增 45 张关系表、7 条账本。F 原库中 A 的 23 张表上 464 份旧字段均为 SQL 空值。上文的独立非空实库覆盖其金额、成员及回执。

从原书签用管理及只读角色核对人员旧档、职务、岗位、系列与职类。四份录用版、两笔任职办理分别返回管理角色 200、只读角色 403，管理角色可查回原先的两份录用回执及四份人员回执。两种角色的既有结果与切换前相同。21 个雇主用途成员和分类 276 行上 368 份字段值仍一致。固定环境启动运行两个目录维护会话，首次业务核查前有 2 个新增管理会话及 4 条认证事件。两角色复查结束时累计新增 10 个会话及 12 条事件，两次登出按实际会话核对，权限版本相应增加 2。旧会话和旧审计行逐笔相同。复查生成限时名录 2 笔，按原到期时刻清理 0 笔。保留原地址提供验收，复查点为验收结束或下次更新。[4386 入口](http://127.0.0.1:4386) · [固定人员旧档](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33)

### 11.1 各批合入前的跨分支验证

在独立旧库中将 F `e552cf73075a29cec2dcf046ccd639b6151e2f0d` 分别与 A、E 的候选源码预演合流。每组均由两个原分支各自升级过的带资料库起步，调整临时合流代码的账本准入后，使用该代码的正式 upgrader 升级并同库重跑。两条起点的 F 原件及成员均逐键核对 452 项，沿用第 2 节的摘要。

- A `f1d18dccb0de06edf1c94989af0f6f7ad7d0bdc2` 与 F 的联合预演得到 102 个正版本。两侧分别运行后目录、原件相同。双岗工时与工资归属、工资范围旧值恢复、实际出勤餐补、调薪后的工资封存共四项 DB/API 根用例通过，含更正发布后按旧试算号查原数。[A 的 PR #85](https://github.com/jacksonlee411/CHNHCM-P/pull/85) · [出勤餐补与原试算](https://github.com/jacksonlee411/CHNHCM-P/blob/e552cf73075a29cec2dcf046ccd639b6151e2f0d/internal/bootstrap/payroll_settlement_integration_test.go)
- E `afe9b0a0883b4b8ec13f67048674c79d5c265474` 与 F 的联合预演得到 98 个正版本。两侧旧库的 36 份职务原命令逐实例、职务、来源及原提交号还原。已接受录用按原预留转任、职务系列的准确采用、任职历史与回滚三项 DB/API 根用例通过。[E 的 PR #91](https://github.com/jacksonlee411/CHNHCM-P/pull/91) · [原任职资料与办理证据](https://github.com/jacksonlee411/CHNHCM-P/blob/e552cf73075a29cec2dcf046ccd639b6151e2f0d/internal/bootstrap/staffing_employment_evidence_integration_test.go)

另取 C `de70400a023d27ad45b85e4642611bd6f9b97300`、D `656c745c10e150d3440f250fad93782821daf74d` 各自正式代码在空库、F 的 00089 原库副本升级并重跑，均保留相同的 452 项 F 原件。上述候选的联验记录与 517 已合入主线的实库计数分别列示。[C 的 PR #88](https://github.com/jacksonlee411/CHNHCM-P/pull/88) · [D 的 PR #90](https://github.com/jacksonlee411/CHNHCM-P/pull/90)

A 的候选在远程 DB/API 6/9 曾因保存基本工资的请求等候超时而失败。取 F 的实际候选及同一 A、F 临时合流代码，分别运行 `TestBasePayScopeTwoSessions`，先撤权、先保存、仅代理三种顺序在两处均通过。F 的远程分片 6/9 亦跑过该根用例并通过，A 的首败保留在其运行记录中。[F 的远程复验](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47487483608/job/145575513616) · [A 的远程分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47486766971/job/145573401021) · [双会话权限及原工资修订](../../internal/bootstrap/base_pay_scope_integration_test.go)

E 的两条联验路径另按 17 张原表主键还原 21 个旧字段及其余旧列，共 296 行、396 份原字段值，SHA-256 均为 `12838ef6c46e9ee81767af9cf2b3ba662b8b36ac7eccfdfc3fa1684937857130`。F 原库的三个岗位汇报表及两种选择草稿表为空，另在临时合流代码实跑 `TestStaffing312HierarchyColumnUpgrade` 与 `TestStaffing312OriginalPositionMembersUpgrade`，覆盖带原件的汇报事件、回执、异常回滚和旧岗位来源成员。

在独立临时源码中再将 `40e7286da5ad8618d5b08ba8a4521e067a8367b4` 与 C 的调薪候选 `de70400a023d27ad45b85e4642611bd6f9b97300` 联验。以 C 的旧库和 F 的旧库分别升级并重跑，两条路径均得到 106 个正迁移版本，F 的 452 项原件及成员保持一致。相对本批主线，联合目录另外退出调薪的五列，实存 42 列。运行调薪冻结及部分金额的错误回滚、原分配顺序、工资双岗归属、出勤餐补、调薪封存五个 DB/API 根用例，均通过。517 的主线计数按本批合并提交的 47 列登记。[C 的受测源码](https://github.com/jacksonlee411/CHNHCM-P/commit/de70400a023d27ad45b85e4642611bd6f9b97300) · [调薪的原回执与成员顺序](https://github.com/jacksonlee411/CHNHCM-P/blob/de70400a023d27ad45b85e4642611bd6f9b97300/internal/bootstrap/raise_relation_upgrade_integration_test.go)

另将 F 的 `40e7286da5ad8618d5b08ba8a4521e067a8367b4` 与 D 的额度候选 `656c745c10e150d3440f250fad93782821daf74d` 在临时源码中联验。从 D 的候选账本及 F 的受测账本分别升级并重跑，两侧均为 106 个正版本、43 列。F 原库的额度快照、操作人、事件和回执各 11 笔，按实例、对象、来源或原提交号对照 44 份原值，摘要 `fd569fd4721fe6d5fc009276172438f68a8b2eca8e31a075b44be903d67baebf`。F 的 452 项原件及成员保持一致。首轮六项业务中五项通过，D 的 00027 合成岗位使用空原命令且头部与来源名单不同，00105 对账在 `staffing.position.head.records` 及五个原命令字段整笔拒绝。临时联验改从原产品 00027 备份取岗位头、来源、修订、读取行、回执及事件各一笔，沿用 D 原来的核编始末日、原数量、原时刻、事件和回执断言。六项复验均通过，含两份 00026、00027 原产品备份、补录入职的整期额度、录用预留转任、部门分配和额度失败回滚。43 列为 D 与 F 的联合目录，517 的已合主线取本批的 47 列。[D 的受测用例](https://github.com/jacksonlee411/CHNHCM-P/blob/656c745c10e150d3440f250fad93782821daf74d/internal/bootstrap/staffing318_quota_upgrade_integration_test.go) · [原备份及回执读回](../../internal/bootstrap/hire_upgrade_integration_test.go)
