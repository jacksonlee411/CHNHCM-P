# CHNHCM-137 PR 54 集成分片超时复验

## 1 同一候选的两次失败

2026-11-30，PR #54 的提交 `3649dbc` 与主线 `35fc1ef` 组成合并候选 `beea8f8`。首轮的两个升级前置、16 个浏览器分片及四个 DB/API 分片通过。DB/API 第 1 分片选中 97 个测试根，其中 63 个属于 `internal/bootstrap`。该包已累计运行 20 分钟时，Go 中断了刚执行 31 秒的 `TestCompensationUpgradeFromReleasedLedgers`。同一提交补跑一次后，包再次超时，此时执行到 `TestTimelineOriginalBusinessDateAcrossMidnight` 的第 12 秒。该分片的另一个 Go 包两次都通过。[首轮作业](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46362876262/job/141665154275) · [补跑作业](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46362876262/job/141675947061)

本地对同一提交单独复验了这两个被打断的测试根和地址修订审计升级，三项均通过。同期检查的私有备份恢复用例按既有前置条件跳过。

按各作业实际开始、结束时刻逐项向上取整，首轮 25 个作业约用 345 个托管 runner 分钟，从启动到结束为 35 分 02 秒。补跑实际启动 3 个作业，约用 27 个 runner 分钟，等待 25 分 15 秒。补跑列表中沿用首轮起止时刻的成功作业只计入首轮。[两次尝试](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46362876262)

## 2 权重校准与覆盖

将 PR #54 两次尝试的 Go 根级 `PASS` 耗时与两次完整通过的托管运行合并取样。两个对照均包含相同的 484 个后续根。每个根取成功样本中位数并向上取整到秒。此次为 37 个原用默认权重的根补充实测值，并校正 14 个与原值相差至少 30 秒的根。条件跳过、中途被打断的执行均不作为耗时样本。[对照运行一](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46236618174) · [对照运行二](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46240187783) · [分片权重](../../.github/ci-shard-seconds.json)

从实际编译清单运行 `scripts/integration-shard.py --check --coverage-output`，486 个根分配为 2 个前置，五片分别为 97、97、97、97、96 个，每个根恰好分配一次。用上述各运行中每个根的最慢已通过耗时回放，同一分片内最大的 `internal/bootstrap` 包累计时间从约 1,255 秒变为 1,077 秒。该估算只计测试根，正式作业另含环境准备、编译和回收。最终提交的端到端结果以 PR 检查为准。[分片与时限合同](../governance/137-actions-and-validation.md#7-分片缓存与运行资源) · [PR 54](https://github.com/jacksonlee411/CHNHCM-P/pull/54)
