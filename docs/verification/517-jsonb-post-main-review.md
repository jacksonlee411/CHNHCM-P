# CHNHCM-517 同步主线后的 JSONB 整改方案评审

## 1 基线与结论

2026-12-04 在 `wt-dev-f` 提交规则及 126 列清单（`5de9f4e`），随后合入 `origin/main` 的 `5b51d0d`。受评代码为合并提交 `c81c093c7cf8bd7f1d59569a4ddee4569c93d714`。首次比对使用该提交中的原清单。复审使用同一代码及本次对 517 的文档修订。[原清单核对](517-jsonb-remediation-register-review.md) · [004 逐列授权规则](../architecture/004-repository-layout.md#jsonb)

原方案漏列同步主线带入的 5 个调薪字段，证件姓名的定义有误，授权范围整改也缺少数据库版本准入的验收条件。三项已在 517 修正。修订后的清单可作为分批实施依据，131 列仍全部待整改，现有逐列授权为零。[现行清单及批次条件](../archive/plans/517-jsonb-column-remediation.md)

## 2 系统目录复核

用本仓 upgrader 和项目固定的 PostgreSQL 18.6 镜像在专用空库执行已交付迁移。账本最高为 00085，已应用 83 个正版本号。先按 004 的递归类型查询盘点持久列，再以 `information_schema.columns` 和 `information_schema.tables` 独立列出业务基表的 JSON、JSONB 列，两份完整列名集合相同。实际均为基表直接声明的 JSONB。首次盘点的 126 个列名全部保留。[可重跑的系统目录查询](004-jsonb-column-review.md#2-如何复查物理列)

| 对照对象 | schema 数 | 基表数 | 实库列数 | 清单列数 | 实库有而清单缺 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 首次盘点的固定库与当时清单 | 13 | 106 | 126 | 126 | 0 |
| 同步主线的新装库与原清单 | 13 | 110 | 131 | 126 | 5 |
| 同一新装结构与修订清单 | 13 | 110 | 131 | 131 | 0 |

复审时在另一专用空库重跑迁移，按完整列名对照，重复项、漏项和多列项均为 0。按行重算，64 列改具名列，44 列改具名列和明细表，22 列由不可变原修订与关系投影承接，1 列须核实历史后退役。各节小计一致，逐行的 262 个物理定义与代码依据均定位到现有文件的非空行。系统目录结果按 schema、表、列排序，四列以制表符分隔、以换行结尾，SHA-256 为 `62b2a75a2eddf272390153e39e970a272ef5e10cb323778d1a0d604a27a8f833`。

## 3 发现及处置

| 发现与触发场景 | 已修订的方案与通过条件 |
| --- | --- |
| **M09 漏列调薪周期、工作表、回执及分配的 5 个字段。** 周期管理员冻结原薪，分配人可以把同一池的增资分成多条原因，之后再释放或确认。只迁最终金额会丢失原理由、逐池占用和原号结果。[周期与工作表](../../db/migrations/00083_raise_cycle_worksheet.sql#L2) · [分配版本](../../db/migrations/00085_raise_cycle_allocation.sql#L2) | `raise_cycle.policy`、`raise_line.basis`、`raise_receipt.fact` 改具名列。`raise_allocation.parts` 按分配版本和序位保存每条增资，`raise_allocation.costs` 按该版及拨付原号保存当时入池的分值。两种预算池分别按本财年与年化口径对账，已确认行按提交号复核唯一后继核定。[预算口径合同](../specs/m09/222-compensation-cycle-allocation.md#raise-budget) · [入账与流水](../../internal/contexts/compensation/infra/postgres/raise_allocation.go#L92) |
| **M01 把证件上的姓名写成了“证件名称”，也未写明档案来源这一层。** 护照姓名可与人员档案姓名不同。修改其他资料时，同一证件行和修订可随新的档案来源再次写入。把修订单独当作唯一行会丢掉档案版本与证件的归属。[字段合同](../specs/m01/505-personal-profile-contract.md#profile-nine-sections) · [原主键](../../db/migrations/00031_person_profile.sql#L9) · [逐个来源写入证件](../../internal/contexts/personnel/infra/postgres/write.go#L234) | 证件两列按原档案来源和行回填，并保留证件修订、顺序、原显示值和目录采用。对照手工国家原文、目录原版、空到期日和明确长期。另核对入职读取的四个标识及撤权后的字段可见性。[入职取证](../../internal/contexts/personnel/infra/postgres/hire.go#L97) · [字段权限](../../internal/contexts/personnel/infra/postgres/personal_profile.go#L267) |
| **X03 替换任一授权范围列都会触发现有数据库准入检查。** 在同版临时库先确认 upgrader 可重跑，再分别只改 `access.query_target.pay_scope` 或 `access.management_mandate.pay_scope` 的列名。两次重跑均以退出码 1 拒绝，分别恢复原名后均成功。两列的类型检查也用于启动时的存储校验。[升级前校验](../../internal/bootstrap/runtime.go#L277) · [版本与列类型](../../internal/bootstrap/runtime.go#L590) · [启动校验](../../internal/bootstrap/runtime.go#L111) | 两行销项均须覆盖迁移账本识别、新装、旧库升级、二次运行和服务启动，并按原授权检查委派上限及授予结果。旧版账本继续依其当时的结构接受校验。[517 批次条件](../archive/plans/517-jsonb-column-remediation.md#4-执行与关闭) |

## 4 相邻业务与复验范围

- 年度奖金 00084 使用结案事实表。已更新 5 处因主线推进而偏移的奖金代码定位。周期计划关闭日与实际结案时刻分别取值，结案回执只有动作和周期，退出分配行的回执有行及名单版本。两种回执都保留原来为空的授予引用。[结案事实](../../db/migrations/00084_annual_bonus_closure.sql#L7) · [结案回执](../../internal/contexts/compensation/infra/postgres/bonus_cycle.go#L318) · [退出行](../../internal/contexts/compensation/infra/postgres/bonus_cycle.go#L523)
- M10 按旧日历持有的工资组修订取次月发薪日。每项支付主体采用还持有自己的有效期间、实体修订、用途版本、声明及绑定。517 将发薪日从 10 日变为 15 日列作升级验例，两版须能独立重现。[日历原修订](../../internal/contexts/payroll/infra/postgres/groups.go#L604) · [支付主体采用](../../internal/contexts/payroll/public/groups.go#L44)
- M01 定向运行 `go test -tags=integration -timeout=15m -count=1 -v -run '^(TestPersonnelWholeProfile|TestHireIdentityArchiveAndGuards|TestPersonnelPrimaryDocumentLifecycle)$' ./tests/integration`。整份档案及提交重送、主要证件生命周期、入职取证与原来源核对共 3 项通过。[资料样本](../../tests/integration/personnel_profile_test.go#L12) · [入职原来源](../../tests/integration/personnel_hire_test.go#L18) · [主要证件](../../tests/integration/personnel_test.go#L564)
- 调薪工作表用同一拨付来源的两笔月增额 300 元和 200 元核对分配。4 月 1 日生效时，原月薪 10,000 元变为 10,500 元，本财年影响为 4,500 元，年化影响为 6,000 元。预占、释放、转用均须能与对应分配版本及拨付原号对账。[工作表及试算](../../internal/bootstrap/raise_cycle_integration_test.go#L48) · [预算转用](../../internal/bootstrap/raise_allocation_integration_test.go#L112)
- M09、M10 定向运行 `go test -tags=integration -timeout=15m -count=1 -v -run '^(TestSpringRaiseWorksheet|TestSpringRaiseAllocation|TestSpringRaiseConflictsAndTwoPools|TestSpringRaiseContinuesIntoSealedPayroll|TestReview225CalendarsAndEmployment)$' ./internal/bootstrap`。工资日历、调薪工作表、预算分配、两池及并发冲突、后继基本工资持续进入正式工资共 5 项通过。[日历与任职](../../internal/bootstrap/payroll_review225_integration_test.go#L14) · [调薪后工资采用](../../internal/bootstrap/raise_payroll_integration_test.go#L12)

合并后的 `make check` 通过，包括 227 项脚本测试、仓库检查、模块边界、32 项 Node 测试、Go 测试和 vet、前端类型检查及 `git diff --check`。按合并后的 OpenAPI 重新生成客户端类型，与已提交声明逐字节一致。`python3 -B scripts/check-repository.py --check-refs` 通过。

所有数据库检查均使用本次专用环境，测试容器按用途回收。以上实测验证了当前结构、业务基线和方案里需要处理的依赖。业务字段替换、带历史数据的前向回填以及逐列销项待实施时验证。
