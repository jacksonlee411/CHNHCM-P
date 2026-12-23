# D 统一实施与交付核查

## 1 基线

2026-12-23，D 固定树与 GitHub 主线同为 `7ae1dea8017109a1cfc81c9e2542b152f6c165e1`，工作区原无改动。两份 C 的暂存保留。核对 [327 计划](../plans/327-unified-delivery.md)、[总单](https://github.com/jacksonlee411/CHNHCM-P/issues/218)和[第三批](https://github.com/jacksonlee411/CHNHCM-P/issues/197)。初查 8 个在办工单、2 个未合入 PR。固定分支、试验及交付引用、迁移登记和原址环境不变。

## 2 六阶段及首件方案评审

评审代理 review327 未参与编写、实施或整改。受评版本为计划文件的 Git 对象。首版可由修订版删去第 4.1 节最后两段及相邻空行还原。

| 轮次 | 版本 | 核查、首次发现及独立复核 | 重大 / 普通 | 连续无重大 |
| --- | --- | --- | --- | --- |
| 1 | `dda2528ea4fa8325df41f7e598a31eefb573eba0` | 核阶段、分工、第三批及性能回归。新增批量入口静态漏报时，原版未说清谁据何清单退回。修订后由独评逐项核完整差异、检查登记、实库判上限、D 核实际选片。独立复核已关，不另计轮 | 0 / 1 | 1 |
| 2 | `7f5b89135dcd5643627f88a75b6ba06fca870b59` | 对照 035、选人实际入口及 TestPayrollRosterPlan326，核漏报、沿用、84 人越界、末位异常、保存点和两千人失败分母 | 0 / 0 | 2 |
| 3 | 同第二轮 | 按 321、324、325 整版核第三批各范围、同税差异与原址、第四批应算和可见名单、并发撤权及扩档条件。方案通过，未结 0 | 0 / 0 | 3 |

## 3 GitHub 接续

D 核过各原单及两份 PR 的源版本。原协调单 [#103](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7976456635) 及下列五支派工以取消关闭。未合并的 PR 关闭送审，保留源引用。原单结论可按下表查回。D 在 #197 正文前补结案清单，原 63,283 字符逐字比对相同。没有恢复自动收单或计时。

| 原任务 | D 继续负责的结果 |
| --- | --- |
| [A #200](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7976458582)、[C #198](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7976460597) | #197 核普通授权、页面、历史、原号、双档及原址；保留未交规格和评审意见 |
| [E #199](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7976462497)、[F #169](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7976465334) | #197 核人事及义务、税款、累计和封存，保留各原件及版本差异 |
| [B #98](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7976471046)、[PR #145](https://github.com/jacksonlee411/CHNHCM-P/pull/145#issuecomment-7976467221) | #218 第二阶段分开核验第 159～161 行和状态全选。保留 `c9995d39` 及原 3、6、9 片超时。主线仍缺该差异，不能记已修 |
| [PR #209](https://github.com/jacksonlee411/CHNHCM-P/pull/209#issuecomment-7976469244) | 保留 `7781b281` 浏览器第 44 片失败与隔离诊断。现行脚本与原两件有差异，#218 跟踪验证，#197 核对实际受影响的工资入口 |

## 4 首个数据库检查样本

本次改动只涉及规则、登记和文档工具。业务查询、SQL、迁移和浏览器消费均未改。实际入口是工资累计选人，M10 取名单、M04 读取任职当前版本，X03 核权。用[原隔离库记录](326-access-platform.md#122-名册的重复访问)核定 `assignment_head` 的访问量。计每节点循环数乘每轮返回和滤除行数之和，每轮至少一次。上限仅适用该组合成样本，每人 64 次。

| 候选 | 访问量 / 上限 | 原始证据 |
| --- | --- | --- |
| 84 | 84 / 5,376 | [常规入口和计划断言](../../internal/bootstrap/payroll_roster326_integration_test.go#L156)，原 614,040 次必须被拒绝 |
| 1,000 | 1,000 / 64,000 | [独占验证调用同一检查](../../internal/bootstrap/payroll_capacity326_integration_test.go#L410)及[两种拒读的实测](326-access-platform.md#L1555) |

原千人基本组 SQL 和驱动调用、事务、内存、锁采样、各档分母及未发见[补充实测](https://github.com/jacksonlee411/CHNHCM-P/issues/212#issuecomment-7970213630)。未逐包测网络往返。登记检查仅核适用记录，不能推断所有入口性能达标。新增入口即使无扫描提示，也须从本次差异重核。

[权限交接 #212](https://github.com/jacksonlee411/CHNHCM-P/issues/212#issuecomment-7976619339) 已核对并关闭集中建设，执行跟踪归 #218，工资第三批归 #197。325、413 仍引用 326 第 10.4 节，留待 #197 核清承接条款再归档。回查已无旧开放 PR。

2026-12-23 在未改动业务实现的工作树用隔离 PostgreSQL 复跑 `go test -tags=integration -count=1 -timeout=20m -run '^TestPayrollRosterPlan326$' -v ./internal/bootstrap`，实际命中并通过，129.88 秒含制样及回收。84 人对应 84 次任职当前版本访问。89 份授予的两种计划各访问 95 次。容器清单无新增。本次未重跑千人计时。
