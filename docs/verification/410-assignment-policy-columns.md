# CHNHCM-410 任职与占编规则字段整改实测

## 1 受评版本与作用范围

wt-dev-e 在 PostgreSQL 18.6 上验证 `staffing.assignment_policy_member.fact`。开工主线为 `69c62463d93e08ac13705b5a473643028551549f`，方案提交为 `f3f355f7af0045f8077f0aecdd4e823f8daed7e2`。产品和相应回归提交为 `96096176a726e0b33f1cfc36f11ffe124434e236`。本批没有金额字段。岗位额度消费规则的日期、模式和原修订仍属于验收范围。[逐列计划](../archive/plans/410-staffing-column-remediation.md) · [原规则合同](../specs/m04/401-direct-hire-requirements.md)

## 2 方案与实现复审

第一轮从规则菜单、原来源历史、删除回执、入职和录用准入、额度检查反查数据。发现一个记录修订可同时属于数个来源，且原 JSON 重复记录身份和期间。按实例、企业、发布版本、记录、修订和期间就地回填，每个成员独立还原；一个来源里漏掉成员或取错修订就会改变该版结果。[受评方案及原件预期](../archive/plans/410-staffing-column-remediation.md#3-逐列目标与等价依据)

第二轮对照 `f3f355f..9609617` 的实际差异，追到 `rulesource.Store.Save/Load`、M03 规则发布与历史、岗位反查、存储准入、原账本测试以及三处 sqlc 模型。岗位接管读取以前只按 version 连规则成员，若两份归属恰好使用同一版本号，可能混入另一企业的行。已改用实例、企业和版本三元键。原 00032 的直读用例在升级后的断言仍解 JSON，已改读具名模式；造旧库的步骤继续使用原 00032 数据形态。准入复审时发现，仅比较类型匹配列的存在性会放过另一个类型的同名旧列；改为按账本同时验证出现、缺席、类型及必填性。对应反例为重新加入 text 型 fact、移走 assignment_mode。修复均在 `9609617`。[消费查询](../../internal/contexts/staffing/infra/postgres/position_intake.go) · [规则读写](../../internal/contexts/staffing/infra/postgres/assignment_policy.go) · [准入反例](../../internal/bootstrap/t07_storage_admission_integration_test.go)

## 3 新装、原账本、失败与逐行回读

独立环境 `remediation410-e` 的原构建先以正式 upgrader 安装 00001–00088。经办人通过 `/api/v1/assignment-policies` 新增两种用途、更正其中一行并提交一次重叠冲突。三个来源共 5 行，其中同一修订跨来源复用，2 行有截止日，3 行无上界。旧对象出现的 id、revision、from、category、purpose、mode 各 5 次且类型为字符串，until 为字符串且出现 2 次。曾保留原构建和洁净旧库备份供本次复验。

| 验证入口 | 命令和实际结果 |
| --- | --- |
| 带错旧库 | 在专用合成库的两行加入未映射空数组。以 `CHNHCM_LOCAL_PROFILE=remediation410-e python3 scripts/local-bu.py migrate` 运行正式程序，返回非零，报告 `staffing.assignment_policy_member.fact ... unmapped410=2`。实查 00093 账本 0 条、新类别列 0 个、原成员 5 条，含故障键 2 条。恢复这两条试验数据的原值。 |
| 带历史旧库升级与重跑 | 同库连续两次 `local-bu.py migrate` 成功。按实例、企业、版本、记录、修订、半开期间、原对象全值排序后逐行比较，5 行完全相同，SHA-256 为 `d26b4f077c5069627cfb9892a0f8c9af7c31a3ce0d3cbcc2e1d61943447d7bae`。00093 只记一次。迁移后直接运行 restart-api 时前置进程已停，脚本拒绝；以本 profile 的 up 启动后验证了 API 归属及服务。 |
| 新装、目录及版本 | 新建同一专用实例的独立空数据库，以产品 `upgrader -mode migrate` 新装后同库再跑。账本正版本 89 个，集合为 00001–00088 加 00093。004 第 2 节 SQL 在新装库和升级库的 130 行相同。相对 00088 的 131 行，唯一消失的完整列名为 `staffing.assignment_policy_member.fact`，新增 0。[原清单](data/517-document-columns/after-00088.tsv) · [升级后清单](data/410-assignment-policy/after-00093.tsv) |
| 更多不能映射的形态 | `go test -tags=integration ./internal/bootstrap -run '^TestHire400AssignmentPolicyColumnUpgrade$' -count=1 -v` 命中 1 项。测试在两份发布中放入共用修订，同时触发缺少模式、显式 null、意外数组、数值类别与修订不符；逐字段检查影响行数及事务回滚。还原原始数据后两次升级，所有 3 条成员按完整键对齐。[用例](../../internal/bootstrap/assignment_policy_columns_integration_test.go) |
| 原业务入口与重送 | 升级前后逐一比对当前结果和 3 个原来源。3 笔成功、1 笔拒绝的提交按原号重送和单独查回结果一致，已用提交号更换请求返回 409 SUBMISSION_CONFLICT。 |
| 真实 DB/API 业务回归 | 以 `go test -tags=integration -timeout=20m ./internal/bootstrap -run '^(TestHire400(Readiness\|RuleRecovery\|ConcurrentRecovery\|UpgradeFrom28)\|TestAssignmentPolicy408DeleteAdoptedFirstRow\|TestStaffing313Quota\|TestStaffing315Quota\|TestLateHireUsesArrivalRuleAndWholeTermQuota\|TestT07ExactCurrentMigrationSetAdmission)$' -count=1 -v` 对应的根用例分次执行。核对原采用、删除与撤去历史读权、冲突和并发查回、岗位准入与额度；00028 分叉库带原 00032 规则升级。单独运行新准入反例 2 项均通过。[规则和原采用](../../internal/bootstrap/hire_readiness_integration_test.go) |

## 4 原验收地址及备份

`details-407-e` 开工时已停机。它原有 00001–00077 账本、8 份发布、36 条成员、9 个不同的规则修订。旧固定构建清单对应 `ccbe4942a582d364013c9ebcbda6324c3cf0990b`。先保留旧 server、upgrader、Web 和构建清单，导出全库，再在 E 专用容器还原到独立库并以新程序升级两次。备份位于 E 主机仓外私有目录 `~/.local/state/chnhcm-410-e-wdFvidMf`，数据库备份 SHA-256 为 `0ac61a7c56f37b6ac94ddc99b2c18daf0992d070ecee1d3493b885ab43e90961`。

还原库、旧原库和升级后固定库按完整键比较 36 行，结果一致，内容摘要为 `6f58e0e33746ad39bcb9d3a3932da43137ad215c372ce36e703e9e390045fa8e`。从 4497 的同一个旧书签在 Chromium 1440×900 打开「407 验收员工」的原版。升级前后经办人和只读者均读到该版 3 条成员，其中包括原仅按职务规则。两种角色逐一取回全部 8 个原来源并比较当前资料。管理员凭提交号 `07dbd919-39ef-40c8-8390-dcae0b3544d9` 取回原接受结果和来源 `ee3fcefb-9003-4a10-b4d7-7d4581e4f652`。按角色比较两次全部响应均相同。[4497 原书签](http://127.0.0.1:4497/settings/staffing/assignment-policies?ruleFilter=407+%E9%AA%8C%E6%94%B6%E5%91%98%E5%B7%A5&ruleVersion=74114551-9a9e-4b42-86f5-f664e9540e7d)

固定 Web 4497、API 8497、PostgreSQL 54497 的归属经 `local-bu.py verify --origin http://127.0.0.1:4497` 核实。固定清单为产品提交 `9609617`，2,263 份输入和从原址取得的 5 个 Web 文件摘要相符。固定库、原卷与回退材料由 E 保留至验收结束或下次更新时复查。

## 5 主线候选复审

从 `origin/main` 再次 fetch，祖先核对为 `69c62463d93e08ac13705b5a473643028551549f`。本批在 00088 上追加 00093，其他在途编号由各负责分支交付。核对迁移依赖、旧账本、具名列和触发器准入、规则历史与额度读取，未发现其他入口仍须读取已经退出的列。数据库会校验是否为受支持的账本和实际布局。产品候选的 `make check`、`git diff --check` 通过。`make ci-preview` 选出 full，责任范围为 9 个 DB/API 分片和 16 个浏览器分片。产品提交的 `make ci-ready` 完成生成物检查、2 个 DB/API 前置根用例和 10 个浏览器前置用例。远端候选 head、base、正式分片与合并后的 main 检查随本批 PR 记录。

本批用户界面合同沿用原页，固定地址验证涵盖原角色、书签和原回执；合成库承担故障注入、更正和重送。其余 21 列分别由后续批次实施与验证。

### 5.1 工时发布进入主线后的复验

规则的迁移前原值逐键分布保留于[00093 开工旧值形态](data/410-assignment-policy/shape-before-00093.tsv)。

F 的 00089 于 2026-12-05 经 PR #87 合入。E 接入主线 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 后，在 `47a6c231e81d17f9bbad2582341c3d11178ed90b` 上将同一份 00088 原库分别升级成 00089 独立库和 00093 独立库。两库均有 5 条原规则成员和 1 份含纳秒时刻、两个有序日期的缺勤原件。再由共同候选各升级和重跑，原身份、期间、整行及原日期全部相同。规则的全行 SHA-256 仍为 `d26b4f077c5069627cfb9892a0f8c9af7c31a3ce0d3cbcc2e1d61943447d7bae`。新装和两种旧库的 004 清单同为 129 行。在 F 的 130 行清单上只退出本批规则。[共同目录](data/410-assignment-policy/main-00089-and-00093.tsv) · [PR #86 及正式分片](https://github.com/jacksonlee411/CHNHCM-P/pull/86)

### 5.2 最终 PR、失败复验和主线

[PR #86](https://github.com/jacksonlee411/CHNHCM-P/pull/86) 的最终基线为 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398`，头提交为 `47a6c231e81d17f9bbad2582341c3d11178ed90b`。正式 CI 实测合并检出 `1b51f0e07827e0abd12de26d648d24c36c332fe2`，文件树 `d7d78bf8b3262aa9c188477fe5eaa61fda1426fb`。quality、integration、browser 均成功，前置和 9 个 DB/API、16 个浏览器分片均实跑。按各分片最终有效作业累计，Go 通过 524 个根用例，23 个有单独启用条件的根用例跳过。浏览器完成 889 次用例执行，含各分片声明的企业前置，跳过 0。[PR 正式 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467285644) · [逐片实跑数](data/410-assignment-policy/pr86-shards.tsv) · [跳过的用例及本分支后续实测](data/410-assignment-policy/pr86-skipped.tsv)

第 15 个浏览器分片首次在法律实体被删原件与接管资料的回执场景等待页面刷新超过 90 秒，57 项通过，1 项失败。相同提交在独立本地库关闭自动重试后连续通过两次，分别为 10.6 秒、11.4 秒。保持原用例、断言及超时，远端只重新执行失败分片和汇总。第二次该场景 17.1 秒通过，分片 58 项全过。未确认首次刷新的超时原因。普通合并产生 `13d652313d32636c2877066675d13bb580900749`，其文件树与受测候选一致。[首次失败](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467285644/job/145510244878) · [原提交远端复验](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47467285644/job/145520714276)

main 的 quality、integration 和 browser 已全部成功。工作流核对合并提交的两个父提交、受测文件树及 CI 合同后复用同一 PR 最终有效的分片证据。[main CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/47473187469)

公共 migration-registry 已在 main CI 成功后把 00093 登记为 merged，对应 SQL blob `6d6808bd2396361b05aa83b1b8837b58e7a9ce58`。[公共迁移号簿](https://github.com/jacksonlee411/CHNHCM-P/blob/migration-registry/events.jsonl)
