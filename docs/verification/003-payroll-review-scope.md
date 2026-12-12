# CHNHCM-003 薪酬评审范围与整版确认核查

## 1 基线与边界

2026-12-13，D 在 `wt-dev-d` 以 `main@543d7c821e23e633f1e70d0976ef9d20187579d4` 为基线编写并整改。按[原 003 第 4.4 节](https://github.com/jacksonlee411/CHNHCM-P/blob/543d7c82/docs/adr/003-implementation-stages.md#independent-review-rounds)分别评方案与实际交付。独立项目评审者 `scope_review` 未参与编写、实施或整改。D 的核收和本地检查不计轮。

本次核对 [003](../adr/003-implementation-stages.md#independent-review-rounds)、[005](../governance/005-branches-and-documents.md#payroll-review-coordination)、[321](../plans/321-mainland-payroll-peoplesoft-roadmap.md#design-entry)、[评审技能](../../.agents/skills/chnhcm-p-review/SKILL.md)、[计划模板](../templates/plan.md)、[验证模板](../templates/verification.md)及[登记](../governance/registry.json)。保留 [320 的两份规格](../adr/320-mainland-payroll-peoplesoft-benchmark.md#batch-specs)、[014 的审阅登记](../governance/014-document-management.md#81-新建及修订)与[原两阶段评审记录](003-independent-review-rounds.md)。

## 2 方案独立评审

[V1 送评原稿](https://github.com/jacksonlee411/CHNHCM-P/issues/170)与 [V2 的逐项替换、各轮结论及采纳记录](https://github.com/jacksonlee411/CHNHCM-P/issues/170#issuecomment-7661485946)保存两版完整摘要。

| 轮次及版本 | 核查、首次发现与独立复核 | 连续无重大 |
| --- | --- | --- |
| 1 · V1 | 重大 0、普通 2。按整版上一轮取差异会漏掉甲跳过一轮期间的共享改动。复核中新发现重大时，示例可能连同未受影响的乙一起清零。V2 分别改为从甲上次独立受评版追查、按实际影响归零，独立复核关闭两项。另核子项可分别合入、整批仍须联验。 | 1 |
| 2 · V2 | 重大 0、普通 0。推演分批过渡、复用不增轮、第三轮局部重大、第五轮跨域重大、末轮兼整版确认以及确认后发生实质修改。 | 2 |
| 3 · V2 | 重大 0、普通 0。按 #158 和 #169 反查授权、交件、上下游、登记与检查，核对成对规格和最终候选。未结 0，方案通过。 | 3 |

## 3 实施后核查

以下两版均相对第 1 节基线核九件完整差异。首次受评提交为 `a98ecc1392a0a6045274e3ab6008795e667528e7`，修订后受评提交为 `ef09ee37ccaa5a85effb138fc5b7e0d0bfd7c16d`，树 `ea1d36ee4ea86628c4bafe4d25c979411cded3cb`。[实施后逐轮记录](https://github.com/jacksonlee411/CHNHCM-P/issues/170#issuecomment-7661584703)

| 轮次及版本 | 核查、首次发现与独立复核 | 连续无重大 |
| --- | --- | --- |
| 1 · `a98ecc13` | 重大 0、普通 1。核对规范、路线图、派工与模板。验证模板第 4 节仍要求基线未变，可能导致整版有变化时重跑未受影响的结果。`ef09ee37` 仅改该段，独立复核以两版工资原行为例，原金额证据按影响沿用，页面另测。其他任务与 137 条件不变，已关闭。 | 1 |
| 2 · `ef09ee37` | 重大 0、普通 0。从交件到退出，核查跨轮变更、局部重大、影响不明、复核升级、联验证据不足和候选改变。 | 2 |
| 3 · `ef09ee37` | 重大 0、普通 0。对照 V2 核批次切换、跨域影响、同因再现和第六轮前 D 的介入、最终整版重核及三篇登记。核对差异中 38 处仓内链接。未结 0，实施后通过。 | 3 |

以[第 14 轮独立复核](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7661445614)为过渡对照。普通 1 关闭后整版连续无重大 1 轮。局部静评和定向复核均不加轮。保留[第三批已采纳的方案](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747)，新进入的实施阶段另从首轮计。

## 4 检查和执行边界

两版 `make ci-ready` 均按文档范围通过，含 `make docs` 的 236 项脚本测试、753 份 Markdown、20,917 个仓内链接、53 张目标图与 233 项保留资产。`git diff --check` 通过。核对第 2 节原稿及三处替换，可从原单还原 V1 和 V2。受评后仅补录本报告、登记和生成目录。最终 PR 及 main 结果查[治理原单](https://github.com/jacksonlee411/CHNHCM-P/issues/170)。

第 2 批已在[总单](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7661539644)集中记录责任和调整，C [接续第 15 轮](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7661490286)。本记录不判定该轮及整批是否通过。

本次只调整规范和使用入口，未改变产品、权限、数据库、运行环境及 [137](../governance/137-actions-and-validation.md) 的检查条件。未启动产品验收或第三批业务实施。
