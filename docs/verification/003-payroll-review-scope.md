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

以[第 14 轮独立复核](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7661445614)为过渡对照。普通 1 关闭后整版连续无重大 1 轮。局部静评和定向复核均不加轮。保留[第三批已采纳的方案](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747)，新进入的实施阶段另从首轮计。

本次只调整规范和使用入口，未改变产品、权限、数据库、运行环境及 [137](../governance/137-actions-and-validation.md) 的检查条件。未启动产品验收或第三批业务实施。
