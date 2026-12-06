# CHNHCM-145 用途绑定、职务系列与职类字段整改验证

## 1 开工与第一轮方案复核

2026-12-05，固定树 B 起点 `f8314a430612cb9bb7d49bde2068a05fe18b4cad`。原工作区 27 个修改和 2 个新文件属 144，原暂存区和 stash 为空，已另存本地提交。B 开工时没有开放 PR。接入远端同名分支 `b513be38eb21f558d5efca901fc806759ab8bbf7` 后快进至主线 `69c62463d93e08ac13705b5a473643028551549f`。以 `git merge-base --is-ancestor origin/main HEAD` 核实。

在 B 专用 PostgreSQL 18.6 独立库以主线构建 `go build ./cmd/upgrader` 并执行 `upgrader -mode migrate`。88 个正版本为连续 00001–00088。004 第 2 节 SQL 以制表符分隔原样导出 131 行，逐字节等于 F 的 00088 清单。按 517 第 3 节完整列名交集核对 B 的 19 行，新增差异 0。[B 实库导出](data/145-columns/before-00088.tsv) · [分工基线](data/517-document-columns/after-00088.tsv)

对上述受评主线，逐列核对了用途声明与绑定、工资组采用、职务分类资料、命令、审计、固定选择与回执。用途来源可复用成员修订，原来源的主键包含版本。M03 修订的产生来源单独存放，查询该来源产生的修订会漏掉从上次沿用的成员，故每份来源须保留成员及位置。当前读模也需连接确切修订。领域仍保留历史英文名；只迁现行可编辑字段会丢失旧值。旧回执按原主体、提交号和摘要读取，历史内容重查当前权限。已将以上三项反例和验证方法纳入[逐列方案](../archive/plans/145-purpose-and-job-classification-columns.md#2-逐列模型与等价预期)。本轮覆盖方案，产品和升级实测按批登记。

## 2 法律实体用途实施复审

受评方案提交 `419f521ef55f1bd92399aef2f27771227c73bdca`，第一批产品提交 `db853db503b137795025b27a51185bed908269e7`。将 00032 的原成员表、207 法律实体合同、403 入职合同、M10 支付主体采用与实际 Git 差异逐项对照。发现两处绕过成员装配直接读取 fact 的消费者。收窄业务单元或地点生效区间时，反向保护需要原目标与期间。设置目录列用人主体时，需要当日声明的角色和种类。已在上述产品提交改用具名列，保留上层公开接口和原来源权限判定。[用途、重核与反向保护](../../internal/contexts/organization/infra/postgres/legal_purpose.go) · [管理目录和支付主体选择](../../internal/contexts/organization/infra/postgres/management_targets.go)

公共迁移 00094 依赖 00032。表锁覆盖旧键检查、回填、按原键 FULL JOIN、恢复不可变触发器及退出旧列。两种限定为可空布尔，保存缺键与显式 false。来源成员封口、按原日期和记录 ID 排列、提交摘要及 Outbox 沿用原约束。新旧结构按 94 账本核对六个新列、旧列和绑定约束；缺目标列或缺账本须拒绝启动。SQLC v1.31.1 重新生成三个包。[迁移](../../db/migrations/00094_legal_purpose_member_columns.sql) · [存储准入及破坏样本](../../internal/bootstrap/t07_storage_admission_integration_test.go)

## 3 法律实体用途实库与业务验收

| 入口和实测命令 | 实际命中与结果 |
| --- | --- |
| 以 69c62463 的真实 HTTP 和 PostgreSQL 18.6 办理，pg_dump/pg_restore 留存原 00088 账本 | 支付主体声明、BU、地点、一次更正，共 4 份来源、9 个成员行。id、revision、from、role、kind、basis 均为 9 个字符串；target 5 个，until 2 个，两种限定各 4 个布尔值；其余为缺键。地点绑定含截止日，声明与 BU 有跨来源共用的修订。 |
| 产品 `upgrader -mode migrate` 在两份旧备份、新装库运行，并在各库重跑 | 旧库按实例、实体、来源、原记录和修订比对全部 9 行、起止日及成员排序，升级前后 SHA-256 均为 `88305d8f58ee64d8521b2a89ed8a5e815200603bcd6fc4a08a0b06e737e376b5`。一份旧库在同一行写入 requireBU 显式 null 和未知数组键，首跑报 `fact.requireBU=1, fact.unexpected=1`，账本停在 88，全部旧值相同，新列不存在。还原原值后原库升级及重跑相同。 |
| 004 第 2 节 SQL，对 3 个最终数据库逐行比较完整列名 | 新装、正常旧库、修复后旧库都是 00001–00088 加 00094。131 → 130，差集只有 `organization.legal_purpose_member.fact`。[升级后全清单](data/145-columns/after-00094.tsv) |
| 候选 HTTP 用旧主体逐个回访旧请求、历史 URL 和提交号 | 4 个确切用途来源、1 个当前用途及 2 个职务目录对照的整个响应相同。4 个同号同内容重送均为原回执，3 个异内容获 409。旧用途按原版本仍是原依据，两个绑定修订依次指 BU、地点。更正后新声明修订只作用于新采用。 |
| `go test -v -count=1 -tags=integration ./internal/bootstrap` 按测试名分别筛选 | TestFirstHireAndPurposeProtection、TestHire400Readiness、TestHire400PurposeRecheckOrdering（narrow/recheck）、TestHire400RuleRecovery（两个对象）、TestPayrollPayerPurposeAtGrantStart036、TestPayrollEffectivePayerAndUnpaidPeriod036、TestLegalPurposeMemberColumnsPreserveSources 和 TestT07ExactCurrentMigrationSetAdmission 实跑通过。覆盖冲突后无新来源、提交号、当前历史读权、资格收窄竞态、旧工资期间的支付主体、缺账本及缺列的拒绝。[专项回归](../../internal/bootstrap/legal_purpose_columns_integration_test.go) · [工资消费](../../internal/bootstrap/payroll_period_scope_integration_test.go) |
| `make check`、`git diff --check` 与同版本 sqlc 生成 | 227 项 Python 检查、文档和边界、Node、Go 测试与 vet、前端类型检查均通过。 |

B 固定环境原卷停在 00058，有 4 个法律实体和 4 份历史块，用途成员为 0。停机状态下已在仓外保留原卷、原二进制、Web、构建清单和 profile，校验备份摘要。先在还原出的独立副本跑受测 upgrader 两次，再按原 profile 更新原卷。实际 `m02-manual-public-b` Web 4490、API 8490、DB 54490；固定构建清单指向 db853db5。管理员和查询者在 1440×900 的 Chromium 从旧实体书签查看「变更日志 → 查看删除前原件」，看到 2022-01-01 的旧值，另查回原 T04-OLD-LE。首轮脚本等待「用途与绑定」链接超时。复核实际旧授予后，两账号都有法律实体读权，均无用途读权。两角色复测原件成功，直读用途均为 403。含用途的正向样本在独立旧库及候选验证。固定验收由 B 保留至下次更新或用户验收结束。[原址实体](http://127.0.0.1:4490/settings/organization/legal-entities/119349a4-2574-4706-8b8f-22c1fffa8d25) · [双角色实测](data/145-columns/4490-00094.json)

## 4 法律实体用途主线候选复审

推送前再次 fetch，主线仍为 69c62463，远端 B 为 b513be38，未发现开放的 B 树 PR。复审原 00058 的同卷升级、00088 旧数据、00094 存储准入、生成物、用途反向保护、工资主体与目录直接读取。此批次未调整 M03 共用读写，其余 18 列继续按第二批实施。最终候选及正式分片以对应 PR 的 head 和运行记录为准。

### 4.1 目录分片首败与修复

首个候选 `c60ff2e0cc3f89ff1c33d9a2f2e457c73b156446` 的 9 个集成分片及 15 个浏览器分片通过。浏览器 6/16 在设置目录的工资组成员日历返回上一层后，预期选择的「办理与历史」实际为未选中。同一代码单独运行该 100% 用例 3 次通过。在 Chromium 1440×900、CPU 四倍降速下，连续从设置重入目录并进入工资日历，第 2 次触发。地址已回目录首页，旧的第 3 页和已选按钮仍接收点击，下一步翻到第 4 页并丢失列组。实际影响是同一角色从目录进入业务再返回时会丢失原行和工作位置。[首败分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47459806611/job/145486205752) · [复现状态和 6 轮复验](data/145-columns/catalog-return.json)

`f8056057c0ab2b9656db2e395b682ee68df24c09` 在菜单进入或离开目录时同步提交路由。回归逐页核对地址里的列组和页码，再核对返回时的原行、滚动和焦点。相同降速操作连续 6 次保持第 3 页和原列组。`make check` 通过，包含 227 项 Python 检查及 Go、前端类型与仓库检查。[菜单处理](../../apps/web/src/app/App.tsx) · [目录返回用例](../../tests/e2e/catalog-return.ts)

用 `make smoke SMOKE_PROFILE=smoke-517b-catalog-fix SMOKE_FIXED_WEB=1 SMOKE_ARGS="--project=chromium --grep '四类办理入口后退' --repeat-each=2"` 实跑 9 例通过。5 例为必需的企业前置，目录专项在 100% 和原生 200% 各跑 2 次，四种办理入口、真实撤权和返回焦点均命中。临时库、卷和浏览器环境已回收。首次文档检查报告小节缺编号，已补为 4.1。

### 4.2 接入 F 已合入的工时发布账本

主线 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 已含 F 的 00089。原候选 fd0a72b9 在旧主线上的 `ci-ready` 有一项 DB 检查通过后中止。合并提交 `8c923f3542af3ba92cb35d673520ffaf70df774d` 保留 F 的发布日明细、存储准入及首败用例，和 B 的具名用途字段、约束及旧用途账本。SQLC v1.31.1 重新生成后没有差异。两条真实账本各自升级并同库重跑，全部 9 个用途成员原键、值和顺序相同。[双路径实测](data/145-columns/joined-00089-00094.json)

- 从 00001–00089 的最新主线升级，新装及带原用途历史的旧库均为 00001–00089 加 00094。004 系统目录 130 → 129，唯一退出列为 `organization.legal_purpose_member.fact`。[主线完整列清单](data/145-columns/main-00089.tsv) · [合并候选完整列清单](data/145-columns/joined-00089-00094.tsv)
- 从 00001–00088 加 00094 的 B 原账本升级，004 系统目录同样 130 → 129，该路径的唯一差异为 F 的 `worktime.publication.fact`。B 原来退出的用途列及其 4 份来源保持。原 4490 备份独立还原后跑两次，4 个原实体、4 份历史块及另外四张原表的行数和逐行摘要相同。
- `TestCompensationUpgradeFromReleasedLedgers` 新增并实跑 `worktime_publication_release` 和 `standalone_purpose_columns`，两项通过。原 4490 构建 fd0a72b9 的两角色实体书签和删除前原件均复查通过。管理员在 75 行目录连续两次返回第 2 页的「职级」及「办理与历史」列组，查询者访问目录得到原 403。

### 4.3 首次进入工资工作台的菜单点击

受评候选 `8b2bd54025fc1f7ea675af81f2796ae6c0cb0842` 的浏览器 14/16 在首次通过「切换应用 → 工资」办理时等不到工作台标题。截图保留在原设置页，应用菜单仍开着。原管理员具有工资读权及薪酬权限。用同一候选服务、真实 PostgreSQL 和 Chromium，仅推迟返回正常的薪酬权限响应，在「工资」上按下鼠标、放行响应、原坐标松开。菜单把「薪酬管理」加入「工资」上方，按下和松开落在不同控件，页面留在设置。[首次失败分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467503580/job/145511022546) · [同点点击及逐次结果](data/145-columns/app-menu-gesture.json)

产品提交 `f3959c0ddfeb2d2ea90882ad60679189fbf9bccf` 在本次打开的应用菜单末尾加入新获权入口，按当前权限移除失权入口；重新打开时使用当时的标准应用顺序。以原操作连续 4 次在原坐标进入工资工作台。永久浏览器回归使用真实权限响应，还核对了重开菜单时的次序。以 `make smoke SMOKE_PROFILE=smoke-517b-menu-targets SMOKE_FIXED_WEB=1` 在 Chromium 将新回归、工资首次进入及目录四类办理共跑两轮，合计 13 例通过，包括 5 个企业前置及 100%、原生 200% 的目录返回。共用入口、工资和目录外的业务读取沿用第 3 节及 4.2 节证据。[应用菜单](../../packages/ui/src/components/AppNavigation.tsx) · [真实工资入口回归](../../tests/e2e/payroll223.spec.ts)

### 4.4 与 A 的支付主体及税费原件联验

A 的 [00092 候选](https://github.com/jacksonlee411/CHNHCM-P/pull/85) 保存评估、参缴义务确认时的主体用途和声明。以 A 的 `568ce588fe9c27151b4c3813a3bfe3981e2e249f` 和 B 的 `f3959c0ddfeb2d2ea90882ad60679189fbf9bccf` 在私有副本合并存储准入。含 00089、00092 的 A 账本升级后有 127 列，原先为 128 列，差集只有用途成员的 `fact`。4 份来源、9 个成员按原标识和顺序逐行相同。原用途与声明用于当期支付资格，工资组及已经确认的结算按各自的原采用、原修订查回。

在同一产品上实跑 6 个 PostgreSQL 用例，覆盖获权首日的支付主体、旧未支付期间、双支付主体封存、原税费确认时刻、税费旧账本升级，以及原件重送和权限。各用例通过。这里的 128 → 127 以 A 的独立候选为基线。[原账本、摘要、双方版本及用例](data/145-columns/payer-and-statutory-compatibility.json)

### 4.5 只读录用经办人的查询与下一份草稿

同一候选 `8b2bd54025fc1f7ea675af81f2796ae6c0cb0842` 的 9 个 DB/API 分片通过。浏览器 6/16 中 68 例通过，515 只读录用经办人用例失败。提交姓名查询后，立即输入下一份录用编号，页面先显示已应用关键词为「无」，随后草稿提示消失。原录用在查询前后均能被这位经办人读取，仅凭该行可见无法确定是哪一次查询的结果。首败日志来自查询者的窗口，归档截图是外层管理员窗口。[首败分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467503580/job/145511022499)

在 PostgreSQL 18.6 上用仅有录用读权的合成账号复现。旧产品在签发引用、浏览器地址刚变化时收到下一次输入。受控计时在地址更新后的微任务向真实搜索框发送标准输入事件，API 签发及查询均为实跑。4 轮都确实写入了新草稿，服务端返回了正确原词，搜索框却恢复为原词。修复提交 `d1a09537f6e5c491c54a4d7179f2d854944d2f1a` 在新历史项使用当时最后一次输入判断是否还要携带草稿，后退、前进、新会话及拒绝仍按各自访问恢复。相同 4 轮均保留了下一份草稿并显示正确的已应用词。[同点复现及实际读权](data/145-columns/offer-query-input.json) · [提交与历史项之间的输入](../../apps/web/src/shared/useListKeyword.ts)

永久 515 回归延后真实查询应答，待经办人输入下一份编号后放行，核对响应中的原词、原引用、原录用和后续草稿。真实权限撤销或过期时，该窗口仍清掉草稿及原行。用 `make smoke SMOKE_PROFILE=smoke-517b-offer-draft SMOKE_FIXED_WEB=1` 在独立 Chromium 实跑 12 例。包括 5 个企业前置、录用和办理记录的获权条件、有行与零行历史、两者原生 200% 往返、只读录用的重试与撤权，以及工资的两个首次进入用例。全部通过。[录用查询流程](../../tests/e2e/first-hire.spec.ts)

### 4.6 接入 E 已合入的任职占编规则

E 的 [PR #86](https://github.com/jacksonlee411/CHNHCM-P/pull/86) 合入后，受评主线为 `13d652313d32636c2877066675d13bb580900749`。B 产品合并提交为 `81c1253c761d9fa1d12d73be600057d4ed8ca02e`。逐项保留 00093、00094 实物准入、原成员不可变约束和 517 的分工状态。sqlc v1.31.1 重新生成。上一轮本地预检期间 515 草稿修复形成了新提交，旧预检因候选变化中止，本次重新执行。[两条实际升级路径](data/145-columns/joined-00089-00093-00094.json)

含历史的 E 原账本 00001–00089 加 00093，以及新装、同库重跑，用正式 upgrader 得到 00001–00089 加 00093、00094。004 完整目录 129 → 128，唯一退出 `organization.legal_purpose_member.fact`。反向从含 00089、00094 的 B 原库升级，129 → 128，唯一退出 `staffing.assignment_policy_member.fact`。两路保留相同的 4 份用途来源及 9 个按键成员。旧用途嵌入未知键与显式空值的同库反例再次报两项各 1 行，回滚时物理列、原值和账本一致，修复后再跑两次通过。三条具名旧账本集成用例实跑通过。[E 主线完整目录](data/145-columns/main-00089-00093.tsv) · [B 第一批升级后目录](data/145-columns/joined-00089-00093-00094.tsv)

从产品 API 用老身份复核 7 个当前与历史响应、4 次原提交同内容重送和 3 次异内容拒绝。原支付采用的声明、BU 和地点绑定顺序一致。独立还原 4490 的原数据备份，正式升级两次后 9 张原表逐行摘要相同，包括 4 个法律实体、4 个历史块及原工时发布表。原址的任职规则成员为 0，含任职规则的迁移由 E 的实库用例覆盖。[E 对其原件的验证](410-assignment-policy-columns.md)

## 5 职务系列与职类的迁移和读写复审

本批受评起点 c60ff2e0，M03 产品提交 d41cc469。两个目录使用各自的原实例、对象和来源。每份来源保存有序成员，即使修订在前一份来源产生，也按本份来源的成员号还原。当前读模的来源和记录受成员外键保护。原提交仍按主体、提交号、摘要处理。目录输出、职务原采用及薪酬计划以原来源和该成员的确切修订取值。具名 SQL 字段装配成现有 Go 传输结构。经办摘要中的原 RFC3339 文本须保留其时区和小数位，登记时刻仍由原来源上的 timestamptz 提供。[迁移 00099](../../db/migrations/00099_staffing_classification_relations.sql) · [正常写入](../../internal/contexts/staffing/infra/postgres/classification.go) · [列表、读模重建与下游](../../db/queries/staffing/queries.sql)

复核入口包括正常写入、读头、按原来源、批读、日志、日期列表、固定选择、回执、Outbox、重建、职务选择和薪酬计划引用。发现三类遗漏并保留了首败。

| 受评版本与触发 | 影响、修复及复查入口 |
| --- | --- |
| d41cc469，直接改名一个不在最初抽查范围内的经办快照列，或在旧名下加回文本列 | 准入需覆盖运行程序将要访问的完整字段。ef277bef 以类型化读写函数的返回列核对每个物理字段，并核对旧列退出、来源关联的三条外键、封口触发器。[准入反例](../../internal/bootstrap/t07_storage_admission_integration_test.go) |
| 真实职务并发对调后，用测试的原 SQL 取 fn.head，PostgreSQL 返回 42703 | 断言无法核对采用。e56400f4 改为连接原职类、该来源的第 1 个成员及其记录修订，保留逐项比较和失败端无 Outbox 的断言。三组容量脚本中读取原回执的路径也已改为具名字段。[并发改类](../../internal/bootstrap/staffing314_job_function_integration_test.go) |
| 初次重新安装在池内复用同一连接，临时对账函数仍在，PostgreSQL 返回 42723 | 长连接上的下一次完整安装会失败。74da44ba 在同一次迁移的对账结束处清理临时函数。[存储准入与同连接重装](../../internal/bootstrap/t07_storage_admission_integration_test.go) |

旧历史数据库运行过 00088 版本的真实 HTTP。两个目录各有 1 个对象、4 份来源、5 个修订、2 行当前读模、4 份终态、4 个事件、1 个选择草稿。每目录的 4 份来源一共含 7 个有序成员。[旧值形态盘点](data/145-columns/old-00094-shapes.tsv) 的 318 个字段路径区分父对象内缺键、显式 null、值类型和空集合；重复成员在其自己的父对象内计数。实际样本含清空说明和经办显示名显式 null。另用原 00094 物理账本写入有旧英文名、可选字段空字符串和简式原经办快照的修订，覆盖旧合同形态。

## 6 职务系列与职类实库验收

- PostgreSQL 18.6，用 00088 原备份分别直升、先运行第一批正式 upgrader 至 00094 再升；另在空库新装。各路径使用正式 `upgrader -mode migrate`，原库和新装均同库重跑。18 个完整列名共 58 份旧列值，按实例、业务主键、来源、记录和修订逐行比较，来源数组按原位置比较。新装与升级终态目录一致，00094 的 130 列减为 112，仅退出本批 18 列。[逐列行数和相同值摘要](data/145-columns/original-classification-rows.json) · [00099 实库目录](data/145-columns/after-00099.tsv)
- 在一份含历史的 00094 库对职类修订增加未知的显式 null，对系列经办快照增加未知数组。迁移同时报告 `staffing.job_function_revision.fact.data.undefined=1` 和 `staffing.job_family_source.operator.unexpected=1`，原账本、原值、原物理表一致。恢复两处故意改坏的数据后，同库升级、重跑和全部 58 份原值对账通过。
- 用旧主体登录实际旧程序及新程序，比较两目录的当前、逐份历史、变更日志、按原号查回、8 次同内容重送及 8 次异内容冲突，全部 36 份完整 HTTP 响应一致，SHA-256 均为 `91e31b5f76ea7e16e0574868e13c17e57f5abd3e8a7148c9a78cedfbde206994`。按原号取到当时的结果，后续更正没有覆盖旧回执。
- 专项自动化最初直接用通用 goose 建旧库，缺少本项目旧版 Go 迁移接线，正式准入拒绝。改用项目正式 Migrate 和 00094 已交付文件集，重复对账通过。测试代码首次编译发现来源序号须为 int64，已修正。永久回归包含两目录的原值逐列比较、旧简式经办快照、沿用修订、失败回滚、原库重跑与禁止事后增补来源成员。[回归源代码](../../internal/bootstrap/classification_columns_integration_test.go)
- 以 `go test -tags=integration -count=1 -v ./internal/bootstrap -run` 分组实跑 307 的双目录维护、停启和原采用、撤权与期间、反向保护与归档、不可变重建和重启、选择导出、冲突与原提交查回；308 的日志分页、字段撤权、删除前原件；314 的职类读写、企业边界、固定期间、并发改类、双维候选和固定选择。薪酬计划的系列范围与原采用通过 TestCompensationPlanScopedReferences 和 TestCompensationPlanGradeChangeAndOriginalScope。00017、00018、00020、00021、完整 00088 及 00094 的获支持旧账本升级均命中。逐列受测产品提交为 `74da44ba987efeb68dedff7571286829bbf69022`，该版复跑准入、重装和同库升级通过。
- `9219fbc68234c416f8bfd7b25b267533c6547b91` 加入三项同库反例。旧来源引用不存在的修订、旧发布动作不符、旧经办有未知字段时，同时报出三条实际路径与各 1 个影响行。按原值修复后全部业务表对账通过。提交后追加成员、在缺失成员时提交新来源均被数据库拒绝。
- 本地 `make check` 通过。`make smoke` 在任务独立 Chromium 环境实际运行 11 例并通过。5 例是企业前置，6 例经正常菜单覆盖系列与职务新建、系列维护与取消、更正后旧采用和撤权、管理员原生 200% 旅程、职类新建与查询者越权拒绝、职类到职务的双维保存查询。测试期间预设的拒绝与依赖错误由用例核对。独立临时环境在测试结束后回收。[系列与职务旅程](../../tests/e2e/staffing307.spec.ts) · [职类与双维查询](../../tests/e2e/staffing314.spec.ts)

### 6.1 工时发布合入后的第二批候选

`510c59b6a2f734a8261399aee2c4c29e517d0c23` 在 F 的 00089 和 B 的 00094 同时存在时复查 00099。以前一批受测产品 `8c923f3542af3ba92cb35d673520ffaf70df774d` 的正式 upgrader 将含真实 HTTP 历史的旧库升至 00001–00089 加 00094，再用本候选升级两次。新装库也执行两次。004 系统目录为 129 → 111，差集正好是本分支的 18 列。按实例、对象、原来源、记录、修订、提交和会话逐列核对的 58 个旧值与开工原件摘要全部相等。[升级后完整列清单](data/145-columns/joined-00089-00094-00099.tsv) · [每列行数和原件摘要](data/145-columns/original-classification-rows.json)

复用原业务账号、原来源 URL 与原提交号，36 个当前、历史、日志、同号同内容及异内容的完整 HTTP 响应摘要仍为 `91e31b5f76ea7e16e0574868e13c17e57f5abd3e8a7148c9a78cedfbde206994`。存储准入同时覆盖已有工时发布和用途的库，以及在 B 的独立库已先完成 00094、00099 再接入 00089 的场景。`TestCompensationUpgradeFromReleasedLedgers` 的 `combined_worktime_and_purpose`、`standalone_classification_with_purpose` 两项实跑通过。

用 00089 的一份含原件旧库串行检验两批首败。在用途成员植入明确空值和未知键，00094 报出两项各 1 行，原账本及 9 行旧值完整。修复并在原库重跑两次后，再在职类修订和系列经办原件各植入一项异常。00099 报出两项各 1 行，账本保留 00089 加 00094，18 列 58 个按键旧值及顺序相同。还原两项后，同库升级及重跑各一次，原件与开工摘要相等。`TestClassificationColumnsUpgradeAndRollback` 在本轮又运行一次通过。

含合并模型的 `524834d351a9f29fa3f744d1600baa7ab329f80f` 通过 `make check`，从独立临时环境再次实跑第 6 节列明的全部 11 个 Chromium 用例。`11bf5d1c531b16095f120f588803e69837e10397` 另以真实 PostgreSQL 逐项复跑以下 7 个直接消费、权限及恢复用例，均通过。

`TestCompensationPlanScopedReferences` · `TestCompensationPlanGradeChangeAndOriginalScope` · `TestStaffing307PairAndExactAdoption` · `TestStaffing307SelectionCSVAndNavigation` · `TestStaffing308LogCurrentGrantsAndDeletedOriginal` · `TestStaffing314FunctionRaces` · `TestStaffing314ClassificationQueryAndSelection`

### 6.2 与 E 任职及占编规则的联验

E 的 #86 候选 `47a6c231e81d17f9bbad2582341c3d11178ed90b` 已含 F 的 00089，并单独接管 `staffing.assignment_policy_member.fact`。在任务私有副本里合并两边的受评代码和存储准入检查，保留 E 管理规则、B 管理分类的正式读写。E 的候选库在 00089 和 00093 后有 129 列。从带 00093 的库只追加 B 的 00094，得到 128 列。追加 B 的 00094 和 00099，得到 110 列。这一差集含两批 B 的 19 列。4 份用途来源的 9 个成员以及 18 列分类的 58 个旧值按原键、修订和顺序相同，重跑无差异。

从正常 PostgreSQL 测试入口联跑 E 的规则迁移、B 的分类不完整原件回滚、职务原采用和并发改类，4 项均通过。联验时 #86 仍开放，B 的正式交付基线随主线推进另行登记。[双方受评版本、账本、差集和实际用例](data/145-columns/assignment-policy-compatibility.json)

#### 6.2.1 与 E 的职务、岗位及汇报关系双向升级

E 的后续 [PR #91](https://github.com/jacksonlee411/CHNHCM-P/pull/91) 同时更换了职务、岗位及汇报关系 21 列。B 的职务系列、职类与这两个对象共用回执、当前批读、来源、固定选择及重建入口。若只采用一方的分支条件，另一个对象会读取已退出的旧列。对照双方实际差异，在独立副本按对象分派各自的读取、写入和原提交回执，准入同时验证两组物理模型，五处直接读库的测试分别核对对应的关系。受评 B 为 `37f9b7b6d310e90d605f0dad911adccad093149b`，E 为 `4ebdc05380cec5f5d28ece0389a42182dad69800`。

在 PostgreSQL 18.6 的两份旧库上实跑正式 upgrader 再同库重跑。先有 E 的 00098、00105 时，108 → 89，差集逐项等于 B 的 19 列。先有 B 的 00094、00099 时，110 → 89，差集逐项等于 E 的 21 列。两条路径的 9 个用途成员和 58 份分类旧值均以原键和原位置对账。10 个 DB/API 用例覆盖岗位旧成员、职务原采用、并发改类、分类查询与固定选择和四项历史迁移。两批的正式合入次序及最终受测版本另记。[双向账本、逐列差集、共享文件摘要及实际命中用例](data/145-columns/job-position-classification-compatibility.json)

### 6.3 与 D 的额度回执及原核编联验

D 的 [318 方案](https://github.com/jacksonlee411/CHNHCM-P/blob/b10914f398926815a815089d01e9d3afb56c6811/docs/plans/318-staffing-column-remediation.md) 先交付 00091 额度，再交付职级、阶梯。在双方独立候选的私有联验副本合并时，发现原提交号查回共用同一处 `unit.Terminal`。若只保留一方实现，另一对象将回读已经移除的旧回执列。按对象将系列和职类、额度及其他对象各自路由到其受权存储，保留双方原读写及报错。受评 B 为 `522f2e54938112e39d53fc57582eaddec2199d0a`，D 为 `b10914f398926815a815089d01e9d3afb56c6811`。

在 D 的 00001–00089 加 00091 原账本执行两个 B 迁移，126 → 107 列，差集是 B 的 19 列。按原键核对 9 个用途成员及 58 份分类旧值。实际运行分类迁移及回滚、职务原采用、并发改类、额度调剂、额度迁移和岗位核编原采用，6 项全部通过。此处记录的是 D 额度候选与 B 的联验，正式合并仍按届时主线核对。[字段差集、双方版本和用例](data/145-columns/quota-compatibility.json)

### 6.4 与 C 的调薪、工资及薪酬计划联验

C 的 [00090 调薪候选](https://github.com/jacksonlee411/CHNHCM-P/pull/88) 与 B 的两批在同一候选库联验。从含 00089、00090 的账本运行两次正式升级，125 → 106，准确退出 B 的 19 列。9 个用途成员和 58 份系列、职类旧值逐行相同。实跑薪酬计划范围的系列及其他维度引用、职级调整后计划原范围、调薪转入封存工资，以及职务原采用，4 个 DB/API 用例均通过。这一比较采用 C 的独立候选库。[双方受测提交、逐列差集和直接消费者](data/145-columns/raise-classification-compatibility.json)

#### 6.4.1 工资支付主体与录用原用途

A 的 [工资税务及参缴候选](https://github.com/jacksonlee411/CHNHCM-P/pull/85) 在工资组和封存前使用 M02 的支付主体。F 的 [招聘录用候选](https://github.com/jacksonlee411/CHNHCM-P/pull/89) 在原签发、改发及转入职时查用人主体的用途版本、各段绑定和旧录用预留。两边均已包含任职占编规则的 00093。将 B 的 `93cb37aff59606ee9016cef352d3dadc4390ea06` 分别与 A 的 `c0d8a36c6d0a747fd08c9f794ce5dfbaadd6d1db`、F 的 `9767d242827c411de3eab0b25002f886600d3d37` 在独立实库联验。共用准入保留双方已经交付的旧账本和物理检查。

| 先有的受支持旧账本 | 再接入的迁移 | 004 实库列数 | 实测 |
| --- | --- | --- | --- |
| A 的 00092、00093 | B 的 00094、00099 | 127 → 108 | 差集为 B 的 19 列 |
| B 的 00093、00094、00099 | A 的 00092 | 110 → 108 | 差集为税务评估和参缴义务各 1 列 |
| F 的 00093、00095、00100、00104 | B 的 00094、00099 | 111 → 92 | 差集为 B 的 19 列 |
| B 的 00093、00094、00099 | F 的 00095、00100、00104 | 110 → 92 | 差集为 F 的 18 列 |

各账本均含 00001–00089。四条路径分别在一份含历史的库正式升级，再在原库重跑。每次按原业务键与位置比较 9 个用途成员及 58 份分类旧值。A 的 5 项用例覆盖授权起日的支付主体、无薪期间、双主体封存及原税费重试与权限。F 的 6 项用例覆盖受理时重新核对用途、原录用预留只转一次、招聘条款和有序绑定、任职业务原件及人员资料升级。[两方版本、各次完整差集和实际 DB/API 用例](data/145-columns/payroll-and-recruiting-adoption.json)

### 6.5 任职规则主线上的第二批

在 E 的主线 `13d652313d32636c2877066675d13bb580900749` 上，第一批受测产品为 `81c1253c761d9fa1d12d73be600057d4ed8ca02e`。第二批 `5a3bb4c8889b74e2f2c6bb61f22eb469c51b18ee` 保留 E 的任职规则成员实物检查和两种目录的 18 列退出条件。真实旧库和新装库分别升级、再运行，004 完整目录从 128 降到 110。差集恰好是系列、职类各 9 列。[第一批后全清单](data/145-columns/joined-00089-00093-00094.tsv) · [第二批后全清单](data/145-columns/joined-00089-00093-00094-00099.tsv)

原身份办理的 58 份旧值均依原键及序号对账，36 个当前、历史、日志、重送及同号异内容 HTTP 响应的摘要仍为 `91e31b5f76ea7e16e0574868e13c17e57f5abd3e8a7148c9a78cedfbde206994`。在 E 原库先注入两处用途异常，修复后两次升级，再在同库注入两个分类原件异常，回滚后全部原件相等，修复后升级和重跑通过。两条永久升级路径、4 项任职规则和分类 DB/API 用例、11 项 Chromium 的逐项结果均随记录保存。浏览器含 5 个企业前置、6 个分类及职务消费旅程，覆盖原生 200%、原采用和真实撤权。[受测提交、回滚、账本、API 及浏览器用例](data/145-columns/combined-policy-classification.json)

### 6.6 第一批合入后的最终候选与原址

第一批 [PR #84](https://github.com/jacksonlee411/CHNHCM-P/pull/84) 合入 `fb3df251b92df62951724e4992fae825471a325a` 后，复核该合并的 [main CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47478151958)，00094 的代码哈希与公共号簿的 merged 记录相同。原固定树快进到该主线，用正式入口独立构建旧 upgrader，再合入第二批，受测产品为 `a884d68d1b6a3c20ae7fdda734a54070f65be295`。该产品与 6.5 节候选的代码及迁移逐文件一致，保留双方的分工、迁移账本及证据。

用这两个固定树版本再次运行新装、带全套原历史的 00089、00093、00094 升级及同库重跑，128 → 110，差集逐项等于 18 列。58 份旧值原键、内容和顺序相等，36 份实际完整接口响应摘要仍相同。固定树实跑分类升级回滚、职务原采用、并发改类、薪酬计划原范围 4 个 DB/API 用例和第 6.5 节的 11 个 Chromium 用例，包括原生 200%。[逐列业务键与摘要](data/145-columns/original-classification-rows.json) · [最终目录](data/145-columns/joined-00089-00093-00094-00099.tsv)

更新 B 的固定验收前，原数据库、二进制、Web 和构建清单保存在仓外，备份可单独还原。副本上升级两次，9 张原表的逐行摘要一致。更新后从 4490 原地址，用管理员与查询者查回两个旧实体书签和 2022 删除前原件，复核原授权及目录位置。原固定库拥有 4 个法律实体、4 份历史块，系列与职类均为零，原角色没有这两目录的读权，按原书签得到 403。含有系列与职类的正向结果见上面的独立旧库和正常菜单样本。该固定环境由 B 保留至下次更新或验收结束。[原址及角色实测](data/145-columns/4490-00099.json)

<a id="145-merged-closeout"></a>

## 7 两批合并后的主线复核与结项

2026-12-05，第一批 00094 的最终候选 `477b9a80` 合入 `fb3df251`，第二批 00099 的最终候选 `a593e4b5` 合入 `d1ff9bc5`。两个最终 PR 各自的 9 个 DB/API 分片、16 个浏览器分片及 quality、integration、browser 汇总均成功。[PR #84 的最终检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47474908762) · [PR #92 的最终检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47480066707)

在包含后续工资、职务、任职和额度迁移的公共主线 `5eb1922d3cf00b539850707fb0336229e7a4f449`，用本提交的正式 upgrader 在独立 PostgreSQL 18.6 空库新装、同库重跑，107 个正版本已应用，最高为 00111，含 00094 和 00099。按 004 第 2 节从系统目录取得完整物理列，和已有 38 列清单逐行相同。相对 00088 的 131 列退出 93、增加 0。B 的法律实体用途 1 列、系列及职类各 9 列全部退出。余 C 20、D 18，交 F 在 517 继续汇总。[00088 实库清单](data/517-document-columns/after-00088.tsv) · [相同的 38 列全名](data/227-compensation-relations/raise-after-a049143c.tsv) · [对账程序](data/518-personnel-employment/compare-catalogs.py)

同一主线用 `go test -tags=integration -count=1 -v ./internal/bootstrap` 定向实跑以下四项，全部通过。受支持旧库的 58 份分类原值、36 份实际 API 响应及 4490 双角色书签仍分别以第 6.6 节的产品和固定构建为实测版本。[主线 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47516222519) · [计划交接](../archive/plans/145-purpose-and-job-classification-columns.md#4-执行关闭与长期规则交接)

| 当前主线实跑用例 | 核对内容 |
| --- | --- |
| TestLegalPurposeMemberColumnsPreserveSources | 原用途成员跨来源复用、非法成员回滚、修复和同库重跑 |
| TestClassificationColumnsUpgradeAndRollback | 两类目录的原成员、顺序、不可变修订、异常回滚及重试 |
| TestStaffing307PairAndExactAdoption | 职务对原分类的准确采用和成对办理 |
| TestCompensationPlanGradeChangeAndOriginalScope | 职级调整后薪酬计划的原适用范围 |

归档首轮文档检查指出，验证登记的证据字段带有章节锚点。将登记改为文件路径、正文保留章节链接后，227 项治理用例和仓库文档检查通过。
