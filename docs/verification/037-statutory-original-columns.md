# CHNHCM-037 税务评估和参缴义务原件整改验证

## 1 两列与受评候选

A 从最新主线 `69c62463d93e08ac13705b5a473643028551549f` 开工，按 [037 逐列实施计划](../archive/plans/037-access-payroll-column-remediation.md) 分批交付。首轮受评方案为 `94f1bae1d910b763f3ca109d1f73520d9518e15a`。第二至四轮产品代码为 `ecb4d4aba7ef037f62712621a38f699bae92dcce`。公开号簿接受 00092，依赖 00077 的税费封存事件，实际运行账本含 00001–00088、00092。[数据库迁移](../../db/migrations/00092_statutory_original_columns.sql)

| 原列 | 源域写入及读取 | 跨域消费及逐列结果 |
| --- | --- | --- |
| tax.assessment.fact | 税务经办确认、按人和所属月读现行、按原修订回读、按原提交重送。修订单列原任职、主体、依据、经办、前版、工资总额和个税分。每一对用途版本、声明修订归本份评估。 | 8 份留存评估的完整旧行在两次升级后均一致。另用跨修订共用及重复的用途版本验证 12,345 分更正为 0 分，封存与 M15 事件按原修订取数。[税务读写](../../internal/contexts/tax/infra/postgres/assessment.go) |
| contribution.obligation.fact | 参缴经办按原任职确认，按义务修订存个人和单位承担金额、前版与原办理人。用途采用逐段排序。 | 3 份留存义务在两次升级后整行一致。合成样本按原顺序查回两段或三段用途依据，重试保留单位承担 20,003 分和原个人承担额。漏迁一份旧义务触发整笔回滚。[参缴读写](../../internal/contexts/contribution/infra/postgres/obligation.go) |

## 2 方案及实现评审

首轮查组合根的用途读取、税费确认、历史原件、工资封存以及成本取数。确认两个来源修订都可能采用同一个用途版本。若只按用途版本建成员，会混合两份原确认的声明次序。方案将成员绑定实例、本域修订和位置；旧版连续重复的相同用途和声明也逐项保留。原件时刻来自原行 recorded_at，受权人读取当时的主体和办理依据。[办理和历史入口](../../internal/bootstrap/settlement.go) · [成本来件](../../internal/bootstrap/fulfillment.go)

第二轮对实际差异检查了旧键与空形态、迁移前置检查、不可变触发器、金额类型、用途细目外键、完整性检查、SQL 生成物、运行准入、当前和历史读、重送、封存事件、直接读库测试。旧写方要求非空成对的用途版本与声明。迁移拒绝未知键、缺少必填、显式 null、空数组、单数个引用、错类型、错来源、非法金额。报告列及影响行数，保留原数据。原款项以 bigint 分保存。提交时校验固定成员数，已写满的修订也无法事后追加。原开始确认没有 previous，后继从原修订查回。[准入检查](../../internal/bootstrap/runtime.go) · [历史比较和回滚](../../internal/bootstrap/statutory_originals_integration_test.go)

首败来自 226 旧升级用例。它给税务和参缴各插入两份空对象以建立差额账的外键。新的前向迁移准确报出每个缺失字段各影响两行。修复提交 ecb4d4ab 将四份旧样本改为原合同可产生的评估和义务，仍核对旧差额、主体转移和原事件。独立异常样本保留拒绝覆盖。复审还加入明细缺少声明修订列的反例，应用准入和正式 upgrader 均拒绝与账本不符的结构。[226 旧升级用例](../../internal/bootstrap/payroll_settlement_reconciliation_integration_test.go)

## 3 实库升级与业务验收

PostgreSQL 18.6，使用本仓 `go build ./cmd/upgrader` 构建正式程序。专用空库连续运行两次 `upgrader -mode migrate`。与开工 131 列相比，两次 004 目录结果均为 129 列，完整排序差集只有上表两行，新增 0。此数量只描述该批基线。[迁移前 004 目录](data/037-column-remediation/before-00088.tsv) · [迁移后 004 目录](data/037-column-remediation/after-00092.tsv)

从 036 留存的 5b51d0d1 备份实际恢复，初始账本 00001–00079、00081、00083–00085。两域共 11 份原件，税务 8 份中 6 份有前版，参缴 3 份中 1 份有前版。必填键存在，金额为数值，依据成员为数组。逐实例、人员、月份、修订比较含提交、摘要、时刻及顺序的整行。首次升级和同库重跑均零差异。两域整行有序摘要分别为 `dfc847c8be1451357c797e09cae918f049089b6d3f6f5e705a716954e7d0726f` 和 `477c572fbb705081a2de60c6ae6c844c4ac3185ee28fd2582483cb9839169a83`。备份保存在 A 的仓外私有目录。

在 00088 的四份确认中注入未知键与空采用，两份税务原件均被识别。修复输入后模拟只回填最新义务，迁移报出一份漏迁；账本、已迁的税务明细以及两域旧记录全部回滚。撤去模拟故障后同库升级并重跑，原修订的完整 API 值与旧库一致。两域还实测保存、更正、旧号查询、同号同内容重送、异内容与版本冲突零增量，以及撤权后历史查回和重送均为 403。工资封存验证了净薪 8,900 至 8,920 元、主体间差额和原封存读取。两个付款主体分别为 7,000 元、2,000 元，任一参与者失败时四本账均无新增。[真实 DB/API 业务用例](../../internal/bootstrap/payroll_settlement_integration_test.go)

```sh
go test -tags=integration -timeout=15m -count=1 -v -run '^(TestStatutoryOriginalsUpgrade|TestStatutoryOriginalsRetryAndPermissions|TestPayrollSettlementUpgrade226|TestPayrollStatutorySourceConfirmationTime|TestPayrollStatutoryChanges226|TestDualPayerSeal226|TestContinuousSettlement226)$' ./internal/bootstrap
make smoke SMOKE_PROFILE=statutory-037-a-product SMOKE_FIXED_WEB=1 SMOKE_ARGS='tests/e2e/payroll-history.spec.ts --grep 工时和税费原件'
make check
git diff --check
```

七个具名 DB/API 顶层用例均实际运行并通过，连续结算含已确认、待确认两条路径。浏览器共 6 例通过，含 5 个企业前置和 1 个税费原件业务用例。通过正常工资与税费入口选择准确修订，核对确认时刻与残缺书签处理。临时浏览器 profile 的卷、容器和网络已回收。两域没有页面改动。[浏览器用例](../../tests/e2e/payroll-history.spec.ts)

## 4 固定原址与最终候选

两套固定环境先备份原程序、Web、配置、角色及数据库，再分别从逻辑备份还原，在副本上正式升级并重跑。4627 的 324 张受核表 17,463 行、4631 的 324 张表 19,824 行，两次均能逐行还原原样。比较排除了口令、会话和策略锁，00087 同步带入的人员证件列按原证件行还原比较。备份复核脚本首次把 schema 与表名的连接符写成逗号，比较在发出第一个只读查询时中止。改正后两份副本从各自旧账本实测。原构建及可恢复备份由 A 保存在仓外私有目录。

| 固定 profile | 原址 Web／API／DB | 与预先备份的原行比较 | 从原入口用角色查回 |
| --- | --- | --- | --- |
| x03-manual-a | 4627／8627／54627 | 所有受核原行存在，切换复查时新增两笔迁移与五条认证审计。 | 管理员从原授权账号书签打开 x03-4627-1128 并核对「授予权限」。[原授权书签](http://127.0.0.1:4627/settings/security/grants/c85bf264-ed11-4024-9266-e7ffa98fb060?q=x03-4627-1128&page=0&fromList=1) |
| x03-sample-031-a | 4631／8631／54631 | 所有受核原行存在，切换复查时新增两笔迁移与六条认证审计。 | 管理员查回陈禾原授予并用键盘返回原行。036-both 从四月和六月两份旧工资书签分别读取 733.33、8,000.00 元，六月原行仍为 4,800.00 和 3,200.00 元。[原工资书签及编号](data/036-payroll-scope/t04.json) |

两处从用户地址重新执行原书签的 Chromium 脚本，切换前后的账号、授予、试算号、金额、行与焦点结果完全相同。两个固定库均无存量评估或义务，历史税费结论来自第 3 节的保留库及业务用例。两处固定构建均标识 ecb4d4ab，2,263 份产品源文件和各 5 个原址 Web 资源逐一比对。两处 upgrader 的 SHA-256 与独立验收二进制相同，为 `6d0335f11f76a1100dbfa905b3a7b488394e9b32ecc2d4aec360aecb8ae71162`。A 在下次更新或用户结束验收时复查这两处原址。

第四轮在推送前核对 origin/main、源分支和实际差异，复查 00092 依赖、已交付的独立账本、三个 sqlc 模型及四个下游入口。ci-preview 将候选划为全量，选定 9 个 DB/API 分片和 16 个浏览器分片。正式候选头、本地 ci-ready 及远端分片的最终执行记录随本批 PR 登记。本报告的产品结果限于前表的两列。

## 5 与工时发布主线的汇合

第一候选 `f6e2e9cb7a1b7120a386080d8adda446a60e51ba` 以 69c62463 为基线，远端 quality、前置、9 个 DB/API 分片、16 个浏览器分片及两项汇总全部成功。期间 F 的 00089 出勤发布已进入主线。A 将主线 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 合入产品提交 `7699e5441a5de6c2880333fbdf8516e92e27d1f8`，同时保留 F 的具名实物准入、原日序、迁移与逐列登记。[初次远端实跑](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47460680871) · [F 的原记录](518-worktime-publication.md)

将同一份含出勤、工资、税费和重算的 00088 已确认结算备份分别恢复，用实际发布版 upgrader 制作只含 00089 或只含 00092 的原账本。汇合版分别升级并同库重跑。前者原 325 张表 2,690 行，后者原 326 张表 2,685 行，除补入对方的一条账本外，原行及原件哈希全部相等。按 004 系统目录查询，两条路径均为 128 列；相对 F 的 130 列，恰好退出 `tax.assessment.fact`、`contribution.obligation.fact`。相对 A 的 129 列，退出 F 的 `worktime.publication.fact`。本批最终远端结论以 PR 最新 head 和 base 为准。[汇合库目录](data/037-column-remediation/after-00089-00092.tsv) · [F 单支目录](data/518-publication/after-00089.tsv) · [A 单支目录](data/037-column-remediation/after-00092.tsv)

## 6 接入 00093 任职与占编规则

E 的 00093 随 PR #86 进入主线 `13d652313d32636c2877066675d13bb580900749`。在汇合产品 `9161604618453618129f64e0196c459f4149db4d`，复核了双方的迁移文件、共享准入、sqlc 生成物和用工规则消费者。启动要求 00001–00089、00092、00093。已有 00093 的库须有其依赖 00088，升级器在核对任职原规则和税费原件物理结构后补齐缺号。[任职规则验证](410-assignment-policy-columns.md) · [首批汇合目录](data/037-column-remediation/after-00089-00092-00093.tsv)

从同一份双岗工资历史备份建两条真实旧账本。各含 11 个任职段、13 份试算、336 个授予、1 份工时发布和 1 份税务评估。00089 加 00092 的 327 张旧表共 3,161 行，补 00093 后只多 1 条账本，128 列中只退出 `staffing.assignment_policy_member.fact`。00089 加 00093 的 325 张旧表共 3,159 行，补 00092 只多 1 条账本，129 列中只退出本批税务及参缴两列。两库再次升级，仍无原行变动。上述两条路径与新装后重跑的正式账本及完整目录相同，均为 127 列。

上轮 [PR #85 运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467726024) 的 9 个 DB/API 分片和 15 个浏览器分片通过。浏览器第 15 片实际通过 57 例，法律实体删除回执在模拟丢失响应后刷新页面等待超时，当次未完成从回执分别打开被删修订与接管资料的断言。旧候选结论保留。该入口按原测试的 90 秒上限在新候选复验，结果随 [PR #85](https://github.com/jacksonlee411/CHNHCM-P/pull/85) 留存。
