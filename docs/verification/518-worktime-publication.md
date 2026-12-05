# CHNHCM-518 工时与缺勤发布原件验证

## 1 原件、消费合同与迁移差集

2026-12-05，固定树 wt-dev-f。受评主线为 `69c62463d93e08ac13705b5a473643028551549f`，方案提交为 `171f3bfe1b8b503309ab684918398d152a1098f2`。产品提交 `5ab9b49dc0319a9c1ffddfcd8094b14bdb9c874a` 实施迁移 00089，依赖原发布迁移 00075。补全派生模型后的实测提交为 `42ffbe70c17dc3c47c1c27f64ca114a3758ca512`。[逐列方案](../archive/plans/518-personnel-employment-publications.md) · [迁移](../../db/migrations/00089_worktime_publication_columns.sql)

| PostgreSQL 18.6 实测账本 | schema / 表 / JSON 类物理列 | 004 系统目录结果及 SHA-256 |
| --- | --- | --- |
| 连续 00001–00088，4386 原库及还原库 | 13 / 110 / 131 | [升级前 TSV](data/517-document-columns/after-00088.tsv) · `5acfa66737259377afca969ca1c1dc2e235c89706e4f74ce2ee8fd128da8275d` |
| 连续 00001–00089，新装、旧库升级及原库 | 12 / 109 / 130 | [升级后 TSV](data/518-publication/after-00089.tsv) · `c5215e02c76e34172ca91b9235c1914f696915c97feb8e2905b7a73c62251eb6` |

两份有序 TSV 的唯一差集为 `worktime.publication.fact` 退出，新增 0。本轮 F 认领 19 列，工时已整改 1 列，余 18 列，F 增项 0。合计包括原证件两列，登记 133，按这个受测版本已整改 3，实库余 130。[目录 SQL](004-jsonb-column-review.md#2-如何复查物理列)

## 2 四轮评审

| 受评版本及范围 | 触发条件、业务影响及处理 | 复验入口及结果 |
| --- | --- | --- |
| 方案 171f3bf。发布的声明、当前及原件读端、提交与工资采用 | 历史发布时刻由 Go 生成，数据库另有事务时刻。复用数据库时刻会改变重送原件。00089 分别保留原发布时刻和原事务时刻。月合计只有总量时保留空的逐日依据。 | 原件逐字段核对 9 位小数时刻、独立事务日期、两版出勤及缺勤引用。 |
| 实施 5ab9b49。按改动检查表、索引、外键、不可变保护、准入、写入、当前、原修订、同号回执、读工资 | 首次 ci-ready 发现三个 sqlc 包的派生模型仍旧。42ffbe7 用 make generate 补全，重新运行生成及全量范围预检。 | 3 个派生包无额外差异。无当前指针回退。原号同内容重送返回原修订，异内容触发 TIME_REQUEST。 |
| 实库 42ffbe7。正式 upgrader、新装、还原、异常、支付试算、固定环境 | 旧库故意在两行加入未知键，另一轮以触发器漏掉一行旧版。均报告相应影响行数，原件、账本及结构整笔回滚。修正诱因后同库升级两次，通过当前准入。 | 3 个原发布和 4 个日期按实例、任职、修订及原序对账。工资前次 561.00、更正后 510.00 均可按原采用读回。固定环境复查见第 3 节。 |
| 候选 42ffbe7 对主线 69c6246。共享准入、sqlc 模型、精确账本、跨域读取和浏览器前置 | fetch 后确认主线已包含于候选。正式 make ci-preview 选择全部 9 个 DB/API 和 16 个浏览器分片。make ci-ready 在已提交产品树命中 2 项 DB 前置和 10 项浏览器前置，全部通过。 | make check、git diff --check 通过。远端汇总、分片和合并提交由对应 PR 的检查记录给出。 |

复核文件包括[发布读写与原件](../../internal/contexts/worktime/infra/postgres)、[启动与升级准入](../../internal/bootstrap/runtime.go)、[逐原件与失败回滚用例](../../internal/bootstrap/worktime_publication_columns_integration_test.go)。工资采用以任职和发布修订取原件，源域保存的数据不随读取者变更。发薪范围测试分别覆盖获权和撤权后的业务读取。

## 3 实测命令、账本与固定地址

- `go test -tags=integration -timeout=25m ./internal/bootstrap -run '^(TestWorktimePublicationColumnsUpgrade|TestAttendanceMeal226|TestPayrollAttribution036|TestT07ExactCurrentMigrationSetAdmission|TestCompensationUpgradeFromReleasedLedgers)$' -count=1 -v`。五个根用例全部运行通过，含 55 条旧发行账本及交错重试子例。工时样本用 2028 年 2 月两个实际缺勤日、无逐日明细的 20 天月合计及其更正。工资用单价 25.50、22 天、20 天和零数量，检查前后原采用及无薪缺勤覆盖。
- `make smoke SMOKE_PROFILE=worktime-columns-518-f SMOKE_FIXED_WEB=1 SMOKE_ARGS="tests/e2e/payroll226.spec.ts --grep '226 餐补 正常菜单' --workers=1"`。实跑 7 条，其中 5 条建业务前置，另 2 条从正常菜单验证 1440×900 与原生 200%。本次未更改页面。临时浏览器环境已回收。
- 新装库及 4386 的仓外备份还原库各运行两次 `cmd/upgrader -mode migrate`。固定库原来没有工时发布，含历史发布的升级证据来自独立的带样本旧库。固定库确认切换前先保留原 API、Web 和可恢复的原库备份。在该备份还原副本与更新后原库间核对 133 张表共 2147 行及两条原目录查询。首轮整表比较计入两位用户复查时各新增的一次短期目录查询，遂用精确切换时备份作为基准，按原查询键和完整行复核，两条原查询保留，复查后共四条。
- `CHNHCM_LOCAL_PROFILE=m01-profile-f python3 scripts/local-bu.py up --first-hire --sensitive-profile --fixed-web`。固定环境运行 42ffbe7，Web 4386、API 8386、DB 54376。核对 2263 个源文件、5 个发布 Web 文件及运行的 API。admin 与 reader 均从原菜单及旧书签查回证件与历史档案，分别验证号码显示和遮罩，admin 查回四份旧回执。升级前后两角色的业务摘要逐一相同。固定库、原构建及备份继续保留，责任树 F 在下次更新或用户验收结束时复查。[原档案书签](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33?source=1e0d2568-da43-4652-910e-d25e33d7dd64)

## 4 首批合并与主线目录

PR #87 受测 head 为 `866ba7d8df5f08f8a2d65d6f7ede684d988d287e`，base 为 `69c62463d93e08ac13705b5a473643028551549f`。quality、integration、browser 汇总通过。9 个 DB/API 分片执行了 PostgreSQL 集成，16 个浏览器分片执行了浏览器运行步骤。实际合并提交 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 与受测候选树相同。用该合并提交的正式 upgrader 对新装及持久旧库副本独立重跑，目录 SHA-256 仍为第 1 节的 `c5215e02…`。[PR #87](https://github.com/jacksonlee411/CHNHCM-P/pull/87) · [PR 检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47460973104) · [主线检查](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47465697511)
