# CHNHCM-227 调薪五列整改实测

## 1 范围与开工证据

开工主线为 `69c62463d93e08ac13705b5a473643028551549f`，受测产品为 `ef5d8f779d69d7e8178f034b81b948bd2c80ccc4`。本批领用公共迁移 00090，依赖 00085。C 树共认领 25 列，本页核对调薪 5 列。其余 20 列按原分工登记。[开工清单](../archive/plans/227-compensation-relations.md#column-design) · [前向迁移](../../db/migrations/00090_raise_cycle_relations.sql)

用 004 第 2 节的系统目录 SQL 从开工库和候选库导出。00001—00088 实测 131 列。在相同账本增加 00090 后实测 126 列。两份导出以完整 schema、表、列及类型排序，差集只有下表五行，新增 0 行。另从原分支账本升级到最新时，两项早先的人员证件退出、两项授权归因加入，与开工主线一致。[开工 TSV](data/517-document-columns/after-00088.tsv) · [00090 实库 TSV](data/227-compensation-relations/after-00090.tsv) · [目录 SQL](004-jsonb-column-review.md#2-如何复查物理列)

| 原完整列 | 升级前后按原业务身份对账 |
| --- | --- |
| <a id="compensation-raise-cycle-policy"></a>`compensation.raise_cycle.policy` | 3 个周期逐个比较名称、生效日、开放关闭日和财年区间。 |
| <a id="compensation-raise-line-basis"></a>`compensation.raise_line.basis` | 3 条行逐个比较任职源、原核定及修订、原月薪分值、适用计划及待补原因。 |
| <a id="compensation-raise-allocation-parts"></a>`compensation.raise_allocation.parts` | 4 份分配版各有两条同拨付号的增资，共 8 条。逐版逐序比较原因与金额，两个理由均可见。 |
| <a id="compensation-raise-allocation-costs"></a>`compensation.raise_allocation.costs` | 4 份分配版逐池比较拨付号和分值，另比对 4 条原预算流水。专项测试覆盖零分值及两池。 |
| <a id="compensation-raise-receipt-fact"></a>`compensation.raise_receipt.fact` | 9 份原回执按实例、主体和提交号逐份比较周期、可空行、分配版及核定修订。 |

## 2 方案及迁移复审

第一轮在方案 `24f85f2b6bc11ce408a39c39f1523151540132eb` 检查建册、测算、预算、确认、工资采用、旧版读取及撤权。发现同一拨付号可支持两条不同增资理由，逐版以序位认定增资行，另以拨付号认定该版的预算占用。合同预期包括后补基薪不会改写建册依据，同行版本的预占、释放、确认须各自恢复当时成员和顺序。[逐列方案](../archive/plans/227-compensation-relations.md#column-design) · [分配及两池用例](../../internal/bootstrap/raise_allocation_integration_test.go)

第二轮对照 `880c582beeac72227bb3dcf3fb1c64d430a5a7b3` 的 SQL、Go 存储、存储准入、回执共用入口、工资消费者及直接读库的用例。原池及预算流水持有独立事实。每个新明细用复合外键指向确切分配版，触发器拒绝事后补行、修改或删除，事务结束时校验成员数与序位。原提交摘要仍在原主体、原号下判断，异内容冲突先于再次执行业务。首轮存储回归发现同一连接再次校验账本时临时函数重名。00090 在使用后显式删除该函数，覆盖相同连接再次迁移。首轮本地 CI 预检发现三个域的 sqlc 模型尚未同步，提交 `ef5d8f7` 重建了生成物。[迁移](../../db/migrations/00090_raise_cycle_relations.sql) · [回执共用入口](../../internal/platform/dbtx/receipt.go) · [升级回归](../../internal/bootstrap/raise_relation_upgrade_integration_test.go)

## 3 新装、旧库、失败回滚和业务

PostgreSQL 17.10 和产品镜像 PostgreSQL 18.6 各从空库执行两遍本仓 `go build ./cmd/upgrader` 生成的 upgrader。两个新库的目录结果逐字节一致。在独立 PostgreSQL 18.6 完整还原带授权的两个旧库，原账本分别为 1—78，以及 1—79 加 83、85。后者含本页逐行样本。给其中两个旧周期加入未映射键，正式 upgrader 报 `compensation.raise_cycle.policy=2`，原数据和旧列完整，00090 未记入账本。只移除注入的键，再对同一旧库连续迁移两次。通过独立查询从具名列和两个明细表重组每个原业务键的值，全部相等。两类旧库均成功。专项测试另在回执注入未知键，确认五列的迁移一起回滚，再按旧分配版核对顺序、零分及不可追加。

在受测代码运行 `go test -tags=integration -count=1 -v ./internal/bootstrap -run '^(TestSpringRaise.*|TestRaiseRelationUpgradeRollbackAndOrder)$'`，实际命中下列 5 项，全部通过。[建册及撤权](../../internal/bootstrap/raise_cycle_integration_test.go) · [预算](../../internal/bootstrap/raise_allocation_integration_test.go) · [工资](../../internal/bootstrap/raise_payroll_integration_test.go) · [升级](../../internal/bootstrap/raise_relation_upgrade_integration_test.go)

| 用例 | 实际结果 |
| --- | --- |
| TestSpringRaiseWorksheet | 同号同内容查回，异内容 409。两个不同理由将 10,000 元月薪试算至 10,500 元，九个月影响 450,000 分、年化 600,000 分。撤去调薪读取权后原工作表、原回执、预览均返回 403。 |
| TestSpringRaiseAllocation | 预占、释放、确认按原分配版及原受款任职核对。 |
| TestSpringRaiseConflictsAndTwoPools | 两池分别占用，另一周期确认时的基薪冲突整笔回滚。 |
| TestSpringRaiseContinuesIntoSealedPayroll | 主岗 10,500 元及精确核定修订连续进入两期工资，兼岗原工资独立。 |
| TestRaiseRelationUpgradeRollbackAndOrder | 旧回执中注入未知键后整笔回滚，修复后两次升级，分配原序与两池分值一致。 |

另跑 `TestCompensationUpgradeFromReleasedLedgers` 的调薪账本及 `TestT07ExactCurrentMigrationSetAdmission` 实际子例，修复临时函数后通过。 `make check` 和 `git diff --check` 通过。该轮产品改动集中在迁移、Go 存储及准入。后续键盘回归见第 6 节。

## 4 固定环境及主线候选

C 树 `default` 实例 `chnhcm-bu-b788c5a1e515` 使用 Web 4380、API 8380、DB 54370。切换前将原构建 `797396afaefe1d19b239eedb287f0f7a08170b44`、配置、角色和完整数据库留存仓外，核对两份 SHA-256，并将最新转储完整恢复到独立 PostgreSQL 18.6。两次正式升级通过后用 `python3 scripts/local-bu.py up --fixed-web` 更新原实例。原工资核算员在更新前后均从试算书签 `6039c791-b027-4469-af1f-9842577b4a0f` 读到毛薪 9,211.00 元及餐补 561.00 元。更新后普通 reader 与 admin 的调薪读取均被拒绝，此前旧服务未提供该入口。随后使用原申请人账号逐项打开 25 个工资书签，按每个原提交号取回相应回执，金额、来源和修订与上次留存的全部 25 份原件一致，摘要为 `69e88a58892e4703c545ed1cef5d2b5a98a98c7b678e2a76214ea814c2487131`。Web 原址及 API 归属复核通过。固定环境和备份由 C 树维护，下次更新或本轮用户验收结束时复查。[固定书签](http://127.0.0.1:4380/payroll/workbench?period=0de7c227-0f95-47f3-a70c-e907b741a950&assignment=c86b6201-3193-4964-b2cb-f395c7bc1092&trial=6039c791-b027-4469-af1f-9842577b4a0f)

第四轮 fetch 后，主线仍为 `69c62463d93e08ac13705b5a473643028551549f`，为受测提交的祖先。对照公共迁移号、登记、五列差集和同一工资采用原件，复查无新增改动。 `make ci-preview` 在此主线选中 9 个 DB/API 和 16 个浏览器分片。远端实跑和合并结果按最终 PR 的 head、base 和运行号核实。

受测产品在实际主线上完成 `make ci-ready`，生成物一致，实际命中 2 个 DB/API 预检及 10 个浏览器预检。独立的 `make check` 在相同提交通过。

报告登记提交 `9d3ee3b` 的首轮文档检查指出后续报告关系误指向实施计划。移除该关系并保留正文的计划链接。

## 5 工时独立账本汇合与第四轮复核

F 的 00089 合入主线 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 后，在固定 C 树合入并验证 `389da5b96566fa47645209f0467689a579bde130`。复核存储准入、两个公共号及其真实依赖、三份 sqlc 生成物、517 双方的逐列登记，以及工时发布、工资采用和封存调薪。运行时要求 00001 至 00090。upgrader 按账本和实际表结构分别接入 00001 至 00089 与 00001 至 00088 加 00090 两条独立交付路径。[准入](../../internal/bootstrap/runtime.go) · [F 原发布与工资](518-worktime-publication.md)

从两个提交分别构建正式 upgrader，在 PostgreSQL 18.6 的两个新装库各运行两次。004 目录分别有 130 和 125 列。130 列的开工导出与 F 的已合入原件逐字节一致，差集仍为第 1 节的五列，新增 0。[F 的 130 列](data/518-publication/after-00089.tsv) · [汇合后的 125 列](data/227-compensation-relations/after-00089-00090.tsv)

在包含 208 份 C 原件的 F 独立账本上升级并重跑，核对 7 版工时的原提交、日期顺序与完整发布时间、27 份试算、24 份工资下发采用和 4 份工时采用。在 C 的已交付旧库上反向补入 00089，77 份 C 原件、3 份试算和 2 份工资采用均保留。第一次选取的独立 C 副本还带开发期间的事务号试验结构。正式 upgrader 拒绝该布局，随后改用经过前轮核验的真实交付副本。两个方向均两次通过。[两种旧账本及固定库逐项计数](data/227-compensation-relations/shared-00089-00090.json)

执行 `go test -tags=integration -count=1 -v ./internal/bootstrap -run '^(TestWorktimePublicationColumnsUpgrade|TestRaiseRelationUpgradeRollbackAndOrder|TestSpringRaiseContinuesIntoSealedPayroll)$'`，三个用例全部通过。另执行 `make generate`、`make check`、`git diff --check`。复查 4380 的最新原转储并在独立恢复副本往返核对 208 份原件后，将现址更新到 `389da5b96566fa47645209f0467689a579bde130`。原试算、25 个原书签及 25 份回执、两角色的 18 次薪酬配置原件请求、调薪拒读结果均与更新前相同。复核范围包含 C 与 F 的交付交叉以及 M10 直接消费。其他分支的后续字段继续由各自验证记录更新。[C 树 PR 与最终检查](https://github.com/jacksonlee411/CHNHCM-P/pull/88)

## 6 工资日历键盘路径的首败

首个 PR 候选 `e1c4c5a68659c55aca4671f07c9567457ef77c9c` 的浏览器分片 5/16 中，67 个用例有 1 个失败。工资日历原样保存、取消编辑后立即按删除，屏幕停在编辑态，用户无法从日志查回被删原件。检查 `GroupSetup` 的取消处理发现它在下一动画帧再次聚焦“更正”，可把已经移到“删除记录”的焦点取回。以前的用例只断言列表行消失，进入编辑亦会隐藏列表。[首败与截图](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47463770522/job/145500380297)

本次在办理按钮重新挂载时恢复焦点。复核日历、工资组、计薪归属共用取消路径及返回原任职的分支。日历用例在桌面 1440×900 和原生 200% 都从正常菜单验证原样保存、取消后更正按钮获得焦点、Tab 到删除、回车提交的原身份及独立删除修订、日志原件与同月重建。[工资配置](../../apps/web/src/features/payroll/GroupSetup.tsx) · [两种倍率的回归](../../tests/e2e/payroll225.spec.ts) · [修复提交与检查结果](https://github.com/jacksonlee411/CHNHCM-P/pull/88)

复审新增的原生缩放用例时，还发现窗口初始化沿用 1280 宽默认值，校准用的是 1440。缩放助手按初始化宽度核验 CSS 视口，两个入口现均传入 1440。原生 200% 的预期为 720×450、设备像素比 2。[缩放助手](../../tests/e2e/native-zoom-support.ts)


## 7 旧调薪引用的失败条件

两种旧值可以符合 UUID 格式而没有对应的历史原件。复验同时破坏工作表行的原核定及回执的原周期，原候选只返回第一处外键错误 23503。旧值和账本虽已回滚，经办方仍无法获知另一处需要修复的原引用。

正式 upgrader 在原事务持有源表和核定修订锁后执行既有 00090 SQL。外键拒绝时返回到保存点，按实例、任职、核定、原修订及回执所指的周期和分配版统计受影响的旧行。同一回执的多处坏引用只计一行。专项用例核对 `compensation.raise_line.basis=1` 和 `compensation.raise_receipt.fact=1`，核实原表和失败样本都保留，修复两笔原数据后在同库升级并重跑。[正式迁移入口](../../internal/bootstrap/raise_relations_migration.go) · [失败、原件修复与同库重跑](../../internal/bootstrap/raise_relation_upgrade_integration_test.go)

正式修复提交为 `b98d0853445a7bb821b3060ae8718f3ef617ad0e`。核对 00090 的 SQL 文件与首次固定部署的 Git 对象相同。PostgreSQL 17.10 和 18.6 各新装、同库重跑并逐项比较整个迁移账本。用 004 目录 SQL 与主线 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 再比仍为 130→125，五个完整列名及候选 TSV 和第 5 节一致。三份已交付旧账本分别来自 F 的工时库、已经关系化的 C 调薪库、尚在旧结构的 C 调薪库。三个副本均按各自原身份、工作表、工时和下游工资采用升级、重跑并逐一对账。第一次比较尚未安装 00082 的旧试算时，核对工具直接比较了整个物理行，误报新增的 `save_order` 字段。按 00082 合同对原试算明确预期 SQL NULL，连同其余旧字段逐行重比，并在同库重跑后再次核对。[原试算顺序迁移](../../db/migrations/00082_payroll_trial_save_order.sql)[最终实测机器记录](data/227-compensation-relations/raise-final-checks.json)

运行 `go test -tags=integration -count=1 -v ./internal/bootstrap -run '^(TestRaiseRelationUpgradeRollbackAndOrder|TestSpringRaiseContinuesIntoSealedPayroll|TestWorktimePublicationColumnsUpgrade)$'`，三个实际用例均通过。本地另用 `make smoke SMOKE_FIXED_WEB=1` 选择工资日历的两个倍率。第一次全新临时库在导入行政地区目录时达到 20 分钟上限，实际命中 0 个浏览器用例。独立的原库恢复副本保有用户原日历，按两个倍率进入正常产品流程复验。再次运行 `make check` 和 `git diff --check`。固定环境保留可恢复的原构建、角色及整库，恢复副本先复演升级，再将原 4380 / 8380 / 54370 更新到上述提交。复查 25 个书签、25 个原回执、18 次配置原件、两角色的拒读及原试算金额。
原固定库的独占恢复副本分别用桌面和原生 200% 办理。原核算员从正常菜单保存原值、用 Tab 与回车删除，打开日志当时原件，逐项比对所有计薪日期，同月重建沿用日历号并产生新的独立修订。

## 8 任职占编规则合流后的原件与独立账本

E 的 00093 随 PR #86 合入后，实际主线为 `13d652313d32636c2877066675d13bb580900749`，本节受测产品为 `34292f02d2f238c366a29e249d8e8371faf6407d`。原版处理人口类别、任职用途和模式的三元身份继续归 E。C 的五列仍按调薪周期、工作表行、分配版和原提交读取。按 004 系统目录 SQL 比较新装主线和候选，129 列减为 124 列，退出项逐一等于第 1 节的五个完整列名，新增 0。PostgreSQL 17.10、18.6 分别完成一次新装和一次同库重跑，各自全账本和目录稳定。[最新主线目录](data/227-compensation-relations/raise-base-13d65231.tsv) · [候选目录](data/227-compensation-relations/raise-after-34292f02.tsv) · [各旧账本与实有原件](data/227-compensation-relations/raise-joined-34292f02.json)

第四轮复核了 00090 的 00085 依赖、00093 的 00088 依赖、共享存储准入、三套 sqlc 生成物和工资消费者。运行时要求完整账本。正式 upgrader 在旧账本判断中分别核对调薪原依赖、其余已交付版本及实际表布局。独立 E 库原有 00001–00088 加 00093，后来同时拥有 00089 和 00093。独立 C 库有 00001–00088 加 00090，另保有更早的原结构调薪库及已交付工时库。各恢复副本连续两次正式升级，逐键核对 C 原件、F 工时修订及工资试算和原采用。对照最新主线只改动 517 中 C 树自己的 25 行，原 E 逐列状态及证据保留。[共享准入](../../internal/bootstrap/runtime.go) · [E 的业务验证](410-assignment-policy-columns.md) · [两个分支的回归入口](../../internal/bootstrap/t07_storage_admission_integration_test.go)

`make generate`、`make check`、`git diff --check` 通过。专项命中 5 个 DB/API 顶层用例，包括同时悬空的两个调薪引用、已封存工资、工时发布、任职与占编规则和当前存储准入。另覆盖已交付的五种工时、调薪与任职规则账本，每种均带有数据，再迁移并同库重跑。[实际用例名和成员数](data/227-compensation-relations/raise-joined-34292f02.json)

4380 再次保留原构建、角色、运行配置和完整转储，恢复后验证两次升级。原 4380 / 8380 / 54370 已部署 `34292f02d2f238c366a29e249d8e8371faf6407d`，重新核对 25 个书签、25 份原回执、18 次薪酬配置读取和两角色 403。原核算员的毛薪 9,211.00 元、餐补 561.00 元及回执摘要保持一致。独立恢复副本用真实桌面和原生 200% 分别按菜单办理，核对原日历的 30 个日期及重建后的新修订。前一候选的普通新库启动首次达地区包时限，随后在同一独占库完成全部 3,630 个地区。其工资日历两倍率及五项浏览器前置 7/7 通过。前一候选的第一次本地 `ci-ready` 在共享 Docker 网段耗尽时只完成 2 个 DB 用例，浏览器 0 例。复跑使用独占临时网段，在主线前进时中止，原结果按中断留存。[工资原址](http://127.0.0.1:4380) · [首轮正式 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47471667490)

## 9 法律实体用途合流与支付主体来源

B 的 00094 随 PR #84 进入主线 `fb3df251b92df62951724e4992fae825471a325a`，本轮产品为 `455f7f1aaa57af3fa9937ee65478788ab2de5199`。五个调薪事实与办理合同沿用第 1、2 节。第 4 轮按 Git 差异检查了 B 的支付用途成员与绑定、原来源和归属限制，C 的调薪回执、已封存工资与原引用，以及两域独立的迁移账本。00094 依赖 00032，00093 依赖 00088，00090 依赖 00085。运行时核对完整当前账本，正式 upgrader 分别接受适用的独立已交付账本。保留 B 的两个缺列及缺账本拒绝用例，也把已交付调薪与占编组合、用途与占编组合加入长期升级回归。[支付主体来源与 B 的实际验证](145-field-migration.md) · [共享存储准入及分支账本](../../internal/bootstrap/t07_storage_admission_integration_test.go)

在 PostgreSQL 17.10、18.6 各完成新装并同库重跑。004 系统目录 `128 → 123`，新增 0，退出项按全名逐一等于调薪五列。B 在工时之前、工时之后和与 E 合流后的三份旧来源，与 E、F、C 原账本各自带实数，通过两次正式升级。按原键核对调薪、核定、工时、试算及其原采用。在实际产品命中 6 个业务及准入顶层用例，另命中 9 种独立账本。额度与工资规则仍由所属域判定。两项原引用失败均核字段与行数，修复后整库重试。已运行 `make generate`、`make check`、`git diff --check`。[本轮主线目录](data/227-compensation-relations/raise-base-fb3df251.tsv) · [产品目录](data/227-compensation-relations/raise-after-455f7f1a.tsv) · [全部受测账本、原件数及真实用例](data/227-compensation-relations/raise-joined-455f7f1a.json)

原 4380 / 8380 / 54370 再次保留前版构建、角色与整库转储，先在独立副本恢复并连续升级两次，再更新原址。核算员的原书签、25 笔原提交回执及 18 个薪酬配置读数均复核，毛薪 9,211.00 元、餐补 561.00 元、admin 与 reader 两处 403 与前版一致。桌面和原生 200% 在恢复副本分别核原工资日历的 30 天与重建后的修订。上一候选 `50594efea30e35094c7ccbc7487717b8b028cf97` 的五种账本补测通过，本地 ci-ready 的两项 DB 通过，在 B 合入主线时中止行政地区初始化，浏览器命中 0 例。旧候选 `ccca473ff515fa0dace309c0bc762e574819c2d6` 在先前基线上远端全绿，各阶段均按其实际受测版本登记。[工资原址](http://127.0.0.1:4380) · [先前的完整 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47471667490) · [B 的相关 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/84)

## 10 职务系列、职类与调薪

主线 `d1ff9bc51f8ba125b8537df94f93069d675d0814` 合入 B 的 00099。调薪产品 `2fb9b1be0382f30994f6b7a1456c209a26fe4a2e` 保留分类来源的原成员顺序、分类准入的列型、明细与约束，以及调薪修订的独立依赖 00085。00099 依赖原职务系列和职类目录 00017、00024。两个域采用各自原来源与修订。检查共享存储入口和使用分类的薪酬查询，发现两支在准入的完整账本和可升级账本使用同一条判断。合流提交同时保留各自支持的旧库与拒绝情形，并在持久回归中加入已有用途和分类、尚无占编的调薪库。[产品存储准入](../../internal/bootstrap/runtime.go) · [独立账本用例](../../internal/bootstrap/t07_storage_admission_integration_test.go) · [B 的分类原件与薪酬消费实测](145-field-migration.md)

正式 upgrader 从分类在工时之前、工时之后以及与占编合流后的三个实际提交取得旧账本，各含 208 条薪酬原件。再与第 9 节的八个来源分别在独立副本完成两次升级，按实例、业务键、原修订、成员顺序核对。PostgreSQL 17.10、18.6 各自新装及同库重跑。004 目录从 110 列减至 105 列，恰好退出本节调薪五列。实际命中 7 个业务及准入用例、12 个独立账本子例，覆盖分类原值及回滚、调薪金额、历史回执、原工资采用与封存。已通过 `make generate`、`make check` 与 `git diff --check`。[主线目录](data/227-compensation-relations/raise-base-d1ff9bc5.tsv) · [产品目录](data/227-compensation-relations/raise-after-2fb9b1be.tsv) · [逐来源账本、订单原件与实测用例](data/227-compensation-relations/raise-joined-2fb9b1be.json)

在 B、F 和 C 的独立合流中，桌面 222 由工作表跳到调薪核定原件时，五秒断言先于多项获权请求完成。失败现场仍显示 2027-04-01 起的 10,500.00 元、原额 10,000.00 元及 300.00、200.00 两项加薪。原生 200% 的四月封存也遇工资期读取未完成。针对两项正路，按键盘链接核对确切核定号、修订号、返回 200 和金额，按选中的工资期核对同一授权工作台响应。在本批产品之上的修正提交 `ef384dcb7d15282bd5a15192670d765a97ef850d`，正式前置五项和两种倍率春季调薪均通过。源代码见 [调薪原件](../../tests/e2e/raise-cycle.spec.ts) 和 [工资期原查询](../../tests/e2e/payroll225-support.ts)。

先保存 4380 前版构建和持久数据库，完整恢复副本并连续升级两次，再更新该实例。按原角色复核 25 个工资书签、25 份提交回执、18 次薪酬配置读取及两处拒读，原工资仍为 9,211.00 元、餐补 561.00 元。桌面和原生 200% 分别复核工资日历 30 天。上版候选 `de70400a023d27ad45b85e4642611bd6f9b97300` 在用途主线上本地 ci-ready 实跑 2 项 DB、10 项浏览器，其远端 quality、integration、browser 汇总全部成功。远端运行期间分类合入主线。[前一基线的远端运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47484247558) · [B 的已合入 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/92) · [工资验收原址](http://127.0.0.1:4380)

## 11 职务、岗位和汇报层级合流复核

在 E 主线 `bcd0bf85e04bf145580d8565d7ac21e5b360a19a` 与调薪产品 `8397537fb427e2d08943e65f8752a6865780826d` 上，分别用正式 upgrader 建新库，004 实库目录由 89 列变为 84 列，退出的五个调薪全名与下节一致。在 PostgreSQL 17.10、18.6 分别新装和同库重跑，三套独立 E 账本各有 208 条 C 原件，另核对已有调薪库和非空金额、顺序合成库。六项真实 DB/API 涵盖职务、岗位、汇报层级、按任职查工资、调薪回滚、原工资封存及完整账本准入，另有三种组合账本分别命中。生成物和 make check 均通过。[E 主线目录](data/227-compensation-relations/raise-base-bcd0bf85.tsv) · [调薪目录](data/227-compensation-relations/raise-after-8397537f.tsv) · [逐份结果](data/227-compensation-relations/raise-joined-6ae442f3.json)

在原生 200% 中，先发现四月封存的工资链接打开后，测试在原件标题出现前超时。首轮六过一败。`7a29740686a7e770eb056cd0532ee694ccd3950c` 按链接上的核定号和修订核对三、四、五月的获权原件，返回三月书签时又在原封存号出现前超时，六过一败。`993bf6a749b92c93c2ae7f8651580ea9914c1733` 从同一任职与原工资期核查三月实际封存原号、毛薪 1,000,000 分和原件返回焦点。该次旧环境的启动与 A 合流重叠，实际构建归属未单独核实。其通过、失败和未运行均见附件，A 主线上的七项实跑见下节。[按月份查原件](../../tests/e2e/raise-cycle.spec.ts) · [各次结果与位置](data/227-compensation-relations/raise-joined-6ae442f3.json)

前一候选 `661dc9f337d614f6621f44110b6e82f9feda0de3` 的本地预检通过两项 DB，用空库导入完整地区包触及默认 20 分钟，浏览器命中零项。最后一次实查为 2,583 个地区。该临时库已由正式工具销毁。完整地区包在本机预检采用 50 分钟导入时限，默认值、正时限、零、负数和非时长分别经过验证。[导入参数](../../cmd/upgrader/main.go)

## 12 已合入的工资下游、授权与最终候选

主线 `de7f74563c63abe63d17ed9fe57c4ac7ec81bced` 含 A 发布的 00092、00101、00106 至 00109 及 00111。调薪产品为 `6ae442f331fda9b0cb6a2c1940cd185ad4f562dd`。逐项复审 A 的原收件与采用、工资封存、字段访问、锁等待和按提交号的正式回执。调薪接入 A 已交付的 RecordedCommand，提供自己的回执读取与写入 SQL。按主线现行账本判定既有工资和授权资料，再核准独立交付的 00090 及其对 00085 的依赖，保存主线原有物理布局检查。两个新的账本分开验证先有调薪和岗位再到工资，以及先有工资授权全部修订再到调薪。首测 `473085f3e3efd350c21ef8cdabf18121e2ed710f` 的第一条通过，第二条的样本在 00108 已移除 payroll.trial.result 后仍向该列写入，数据库报 42703，未进入调薪升级。修复 `6ae442f331fda9b0cb6a2c1940cd185ad4f562dd` 在原写入合同仍有效时保存两份任职工资及一份批次，再运行 A 已交付迁移，分别双向比对三份原件、成员顺序、原金额及原事务标识，最后执行本批升级和同库重跑。两条混合账本在该提交均实际通过。[共用回执](../../internal/platform/dbtx/receipt.go) · [调薪写入](../../internal/contexts/compensation/infra/postgres/raise_cycle.go) · [账本准入与实际用例](../../internal/bootstrap/t07_storage_admission_integration_test.go) · [工资及授权主线 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/85)

仅上述测试文件在 `473085f3e3efd350c21ef8cdabf18121e2ed710f` 与 `6ae442f331fda9b0cb6a2c1940cd185ad4f562dd` 之间有差异。九份升级及四项 DB/API 的受测产品为 `473085f3e3efd350c21ef8cdabf18121e2ed710f`，七项实际浏览器读取的构建为 `6ae442f331fda9b0cb6a2c1940cd185ad4f562dd`，两个组合账本、固定原址和再次执行的 004 差集对应 `6ae442f331fda9b0cb6a2c1940cd185ad4f562dd`。用 004 SQL 对同版本空库和历史库执行查询，完整列数为 65→60，只有计划中的五个全名退出，新增零列。两种 PostgreSQL 版本新装及重跑，而后以 9 份独立账本运行两次正式 upgrader，按来源和业务原键核对工资原件、回执、工资采用、发布及明细。四项 DB/API 和两条专项账本实际命中，正常菜单从冻结名单、预算预占、取消、确认至工资封存及三月书签核对，桌面和原生 200% 加五项前置共七项通过。make generate、make check、git diff --check 已运行。[A 主线目录](data/227-compensation-relations/raise-base-de7f7456.tsv) · [本次调薪目录](data/227-compensation-relations/raise-after-6ae442f3.tsv) · [逐列及逐账本实测](data/227-compensation-relations/raise-joined-6ae442f3.json)

default 实例另存原有 Web、API 构建、角色和整库，恢复副本并升级两次后从 4380/8380/54370 复查。保留 25 个原书签、25 份原提交回执、18 份获权配置及两处撤权拒读，原工资为 9,211.00 元、餐补 561.00 元。[实际构建、摘要与端口](data/227-compensation-relations/raise-joined-6ae442f3.json) · [验收原址](http://127.0.0.1:4380)

## 13 人员、任职与出勤发布合入后的调薪和工资

主线 `94d52831f25ba57f91c2265b51f426c1e28521bd` 已合入 F 的 00095、00100、00104，保留 A 的工资采用、B 的职务系列与职类、E 的岗位及汇报层级。记录提交前核对到主线 `6056557fae630cd0f5f04d50e5ef3a8f3e892406`。受测产品 `6708a81ec1088a55f7ac3eae12e7ffbb8cbdf332` 保留当前主线的整套存储准入，对先有人员和工资再应用调薪、先有调薪工资再应用人员来源两种已交付账本分别校验。两项实际用例均创建真实库并验证原账本及原工资，保留了上一轮 00108 旧测试写入路径的首败和修复。同步时将 F 的人员、出勤保存与本批调薪的准入和组合测试合并，重新生成 SQL 客户端，并逐路径比较正式产品和预联验构建的应用、迁移、消费者及测试。两者的这些文件一致。[F 的实际合并](https://github.com/jacksonlee411/CHNHCM-P/pull/89) · [存储准入与组合账本](../../internal/bootstrap/t07_storage_admission_integration_test.go) · [预联验文件数、实测及原件数](data/227-compensation-relations/raise-employment-6708a81e.json)

004 目录 SQL 在主线和正式产品上得到 47→42。退出的五个全名逐列列在本记录第 1 节，新增零列。PostgreSQL 17.10、18.6 各新装并在同库重跑。另外八份真实或合成的非空旧库，各经正式 upgrader 升级和同库重跑，按原业务键核对 C 原件、逐任职出勤修订和工资接收、采用、试算。含工资已发布后应用 F 的真实旧库，及来源独立发布、非空调薪分配和早期工资账本。四项 DB/API 实测覆盖调薪传入工资封存、更正后的原件、回滚与顺序、按任职读工资以及存储准入。正常菜单的调薪、冻结、预算和封存书签在桌面及原生 200% 连同五个前置共七项通过。make generate、make check、git diff --check 通过。[主线实库目录](data/227-compensation-relations/raise-base-94d52831.tsv) · [改后实库目录](data/227-compensation-relations/raise-after-6708a81e.tsv) · [实际用例与逐库账本](data/227-compensation-relations/raise-employment-6708a81e.json)

固定 default 的旧构建、角色及整库分别备份，恢复副本后升级两次。更新 4380/8380/54370 并从原址按原角色逐项核对 25 个书签、25 份提交回执、18 份可读配置及两处权限拒读，原工资及餐补仍可按原修订查回。上一轮文档候选 `bbebe5c7dab0aad32ed6f7834e2da406bd046fdb` 在 F 合入时已完成生成与一项 DB，后续 DB 中断，浏览器执行零项。本轮正式 PR 与合并后的 CI 实跑记录随 PR 保留。[原址](http://127.0.0.1:4380) · [原提交、账本及上轮中断记录](data/227-compensation-relations/raise-employment-6708a81e.json) · [调薪 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/88)

## 14 编制额度合入后的调薪账本、原工资与候选

编制额度 PR #90 从 `f9821bd01a474d29d750e0865cb576b1aac7611c` 合入主线 `d290a6ffc5564d05c51ab0321552cdafc1f855fd`。上游 00091 独立依赖 00028，原有额度来源、办理人、事件和有序分配回执四列已退出。当前调薪产品 `a049143cf4b97bfae8e5c857a37747d23c47a097` 依旧由 00090 迁移五列，独立依赖 00085。保留 D 的成员封口、回执不可变及旧账本准入，以及 F 的人员任职、A 的工资原采用和 C 的冻结工资、预算及原提交。新增长期用例分别从已交付额度但尚无调薪的账本、已有调薪工资和任职但尚无额度的账本升级并在同库重试。[D 的实际交付](https://github.com/jacksonlee411/CHNHCM-P/pull/90) · [存储准入](../../internal/bootstrap/runtime.go) · [两个相反的升级次序](../../internal/bootstrap/t07_storage_admission_integration_test.go)

按 004 第 2 节从主线和当前产品实查 43→38。相对第 13 节，前版先退出 D 的四个额度全名，再退出 C 的五个调薪全名，新增零列。PostgreSQL 17.10 和 18.6 各新装并在原库重跑。十份已有数据的独立账本分别双升级，含额度原枝、合入工资和任职的额度发行库、旧工资及准入异常的非空合成样本。按原业务键比较出勤、工资收件与采用、试算、提交与历史成员。五项 DB/API 分别验证调薪进封存、失败整笔回滚、额度历史来源及明细序、拒绝残缺账本、现行存储准入，两个混合账本另有专项实测。桌面和原生 200% 的调薪、预算、封存书签与企业前置共七项通过。make generate、make check、git diff --check 均通过。[上游实库目录](data/227-compensation-relations/raise-base-d290a6ff.tsv) · [本批实库目录](data/227-compensation-relations/raise-after-a049143c.tsv) · [逐来源、迁移与真实用例](data/227-compensation-relations/raise-quota-a049143c.json)

固定环境的上一构建与完整库、角色已备份，副本实际恢复后运行两次正式 upgrader。default 原址 4380/8380/54370 查回 25 个工资书签及 25 份原提交回执，同一摘要通过。18 份配置和两处权限拒读均按原角色核对。上一候选 `3914ef9ff99b515bcdbef327df7e5dc5c64a766c` 在主线前进前已完成本地最终预检，两项 DB 与十项浏览器全部通过。它的 PR 检查基于 `6056557fae630cd0f5f04d50e5ef3a8f3e892406`。本轮在含额度的主线上重新核对最终候选，正式结果随原 PR 留存。[固定原址](http://127.0.0.1:4380) · [上轮远端运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47506178063) · [调薪 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/88)
