# CHNHCM-217 任期工资授权与管理年薪现状核查

## 1 受评基线与角色

2026-11-29，工作树 `wt-dev-c` 从 `eba4e85` 快进到 `35fc1ef59b1a07bc08fa5e9d07c272a8db6b5c43`。同步后核对远端 `main` 和 `wt-dev-c` 指向该提交。受评对象是该提交的产品代码。问题有两个，客户安全管理员能否给指定任期安排工资经办人，已有管理年薪制度能否直接用于个人核定。[实施建议](../archive/plans/217-assignment-pay-next-stage.md) · [登记表](../governance/registry.json)

薪酬合同 PR #50 的最终提交为 `61af7ae`，quality、integration、browser 三项汇总成功。同步基线的 main 推送也成功，该轮 integration 和 browser 执行范围汇总，分片均跳过。214 当批的本地全仓集成曾触及包时限，人工签收仍由使用方办理。本次本地复验选取以下业务路径。[薪酬合同 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/50) · [本次主线运行](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46244992366) · [214 原批记录](214-assignment-base-pay-implementation.md)

## 2 从授权目录和员工入口核对

| 实际路径 | 可观察的边界 |
| --- | --- |
| 客户管理员从「设置 → 安全管理 → 授权」给经办人选择职责 | Go 的日常可授目录列出部门、部门用 BU 引用和岗位核编。个人工资另按主体、实际任期、动作、可选计划读取。目标账号有工资权时，受限委派的账号管理仍受上限约束。薪酬浏览器样本为每个新任期预置工资权，之后才从人员名录起办。[可授目录](../../internal/contexts/access/application/management.go) · [工资权读取](../../internal/contexts/access/infra/postgres/base_pay.go) · [样本准备](../../tests/e2e/compensation214-support.ts) |
| 薪酬经办人从「人员 → 人员名录」选择实际任期，打开「薪酬」 | 现行 Go 候选须命中唯一基本工资项、个人实际职级、人民币月额连续薪带。职级标准层已经支持年定额。员工详情与原件目前按元/月显示，计划内的津贴标作制度参考。[核定资格](../../internal/contexts/compensation/domain/award.go) · [候选与依据](../../internal/contexts/compensation/infra/postgres/award_basis.go) · [页面单位](../../apps/web/src/features/compensation/BasePayFacts.tsx) |

复核 4380 当批留存的两份重启后 JSON。首期有十二个按日结果、八份制度原修订及八份原回执。MGT-Y 在 2026-11-28 和 2027-01-01 的年标准均为 180,000.00 元。按十进制独立复算 12.50% 为 22,500.00 元。2027-01-01 专业和运营的计划津贴分别为 350 和 200 元/月。二期样本从首笔 12,100 元更正到 12,000 元，再调为 13,000 元，兼岗独立核定为 11,500 元。两份文件的 SHA-256 分别为 `04730b3c45dafe3cb919dbde4ee27529cbc6233019011c6293745a46f3e67db5`、`2509835bf689e5221eed5d729d31e3256cf9c238d08066e4e2ea19190af38ef7`。[制度留数](data/210-default-port/after-restart.json) · [个人核定留数](data/214-assignment-base-pay/after-restart.json)

## 3 本次复验

Go 1.26.8 运行 `go test -count=1 -v ./api ./internal/contexts/compensation/domain` 通过。覆盖核定提交号在写入、原号查询、主动确认和响应中的一致性，以及定点金额、薪带和目标比例规则。[提交号用例](../../api/award_submission_test.go) · [金额用例](../../internal/contexts/compensation/domain/rate_test.go) · [目标比例用例](../../internal/contexts/compensation/domain/plan_test.go)

在临时 PostgreSQL 18.6 上通过以下五项真实 HTTP 回归。历史工资用例分别用旧部门及今日部门查询同一任期的过去、未来、原修订和本人回执，前者得到 404，后者取回 12,100.00 元及原修订。委派上限用例验证了目标主体仅持个人工资权时的管理限制。月薪核定覆盖并发首次、断线恢复、同号异内容、更正、撤去、再聘、撤权及事务回滚。两项制度用例核对计划固定额、字段权限和跨计划共享标准的原采用。[授权场景](../../internal/bootstrap/authorization_audit_integration_test.go) · [月薪办理](../../internal/bootstrap/compensation_award_integration_test.go) · [计划与原采用](../../internal/bootstrap/compensation_plan_integration_test.go)

```sh
go test -tags=integration -count=1 -timeout=15m -v ./internal/bootstrap \
  -run '^(TestCompensationAssignmentBasePayThroughHTTP|TestHistoricalBasePayUsesCurrentDepartment|TestManagedAccountRetainsPayCeiling|TestCompensationPlanSharedRatesAndAdoptions|TestCompensationPlanFixedAndPermissions)$'
```

<a id="annual-candidate"></a>

## 4 年定额与月薪带的实库对照

在独立的 PostgreSQL 18.6 实例中，以一次性 Go 测试叠加到基线测试包，复用既有的入职、计划、薪标及 HTTP 办理夹具。两份计划均取企业通用范围以排除职务系列差异。下列操作可在隔离实例按同样顺序复核。[任期及个人职级样本](../../internal/bootstrap/compensation_award_integration_test.go) · [年度组成与目标比例样本](../../internal/bootstrap/compensation_plan_integration_test.go)

| 输入和操作 | 2026-12-01 业务日的实际结果 |
| --- | --- |
| 2026-11-01 生效的合成任期，按真实任职登记 P5。先检查薪酬入口，再在测试准备中单独配给该任期读取、首次定薪和计划使用权 | 配权前入口返回 `available=false`。配权后办理上下文返回有效任期。 |
| 只建从 11 月 1 日生效的 MGT-Y，基本工资项引用 P5 年定额 180,000.00 元，目标奖金取同计划基本工资的 12.50% | 计划详情有 22,500.00 元目标参考额。个人定薪的 `base-pay/context` 返回零份候选。 |
| 同任期、同业务日、同权限，另建 CTL-M，引用 P5 月薪带 10,000.00–15,000.00 元。再次查询上下文 | 候选恰好一份，身份是 CTL-M。两次读取后该任期个人核定修订数为零。 |

## 5 浏览器入口与受测环境

本次选择现行管理授权流程、标准桌面和原生 200% 的员工薪酬办理。命令自动分配临时 profile `smoke-e593742a2be2`，Web 57793、API 56421、DB 58305。持久 4380 的样本对照使用第 2 节的留存文件。[安全管理用例](../../tests/e2e/access-management.spec.ts) · [月薪办理与断线查回](../../tests/e2e/compensation214.spec.ts)

```sh
python3 scripts/local-bu.py smoke --fixed-web -- \
  tests/e2e/compensation214.spec.ts tests/e2e/access-management.spec.ts \
  --project=chromium --grep '214 (人员名录同级薪酬|同级薪酬键盘办理)|028 内置 admin 查看长期管理职责' --workers=1
```

固定构建共 8 项通过，用例运行 3.6 分钟。5 项为企业维护前置。3 项业务用例中，内置管理员从安全管理菜单查看管理职责并办理现行目录中的授权。另两项分别在 1440×900 和原生 200% 下，从人员名录选择任期，完成取消、越界金额报错、定薪断线按原号查回、更正、调薪、核对原件并返回。临时容器、卷及网络回收后按项目标签复查为空，三个端口均可重新监听。

## 6 评估结论

对已具备任职和制度前置权的经办人，补上按任期授撤个人工资权，能直接扩大现有月薪功能的可用范围。管理年薪已有制度、职级来源和可复算金额，实库对照将下一项产品改动定位到个人核定、金额单位和相应权限。个人津贴尚需明确授予与调标的关系，工资期采用则需要 M10 的实际消费者。本次采用合成数据，新增能力的验收见[217 拟议样本](../archive/plans/217-assignment-pay-next-stage.md)，客户人工签收另记。

## 7 评估后的实施分工

2026-11-29，用户将薪酬经办职责及管理范围的授权设计交给负责 X03 的 `wt-dev-a`，已登记交接事项。第 4 节为单个任期准备权限是为了固定实库对照的条件。日常经办以薪酬专员负责某个组织或一组员工为例，具体授权方式由 X03 确定。[X03 交接事项 #52](https://github.com/jacksonlee411/CHNHCM-P/issues/52)

`wt-dev-c` 的下一项交付聚焦 M09 员工基本年薪核定，沿用已有授权判定办理和读取工资。第 6 节记录原评估建议，实施顺序以[修订后的 217 计划](../archive/plans/217-assignment-pay-next-stage.md)为准。
