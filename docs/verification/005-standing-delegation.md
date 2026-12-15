# CHNHCM-005 项目常设授权与第二批收尾分工核查

## 1 交付范围

2026-12-15，D 在 `wt-dev-d` 以 `0e54270ca36b9380aaccea697544ab0dabab3141` 为基线编写和整改。按 [003 两阶段整版独评](../adr/003-implementation-stages.md#independent-review-rounds) 核查，独立项目评审者 `acceptance_review` 未参与编写、实施或整改。D 自查和定向复核均不计轮。

[005 常设授权](../governance/005-branches-and-documents.md#standing-delegation)、[003](../adr/003-implementation-stages.md#acceptance-environment-update)、[017](../guides/017-local-bu-development.md#manual-acceptance-profile)、[工作约定](../../AGENTS.md)、[测试技能](../../.agents/skills/chnhcm-p-testing/SKILL.md) 与[登记](../governance/registry.json)共同适用。[此前验收核查](003-latest-feature-acceptance.md)保留，原需用户逐次确认的范围改由 D 决定。第二批沿 [321](../plans/321-mainland-payroll-peoplesoft-roadmap.md)、[322](../specs/m10/322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance) 和 [323](../specs/m10/323-payroll-input-batch2-integration-contract.md#first-payroll-integration) 交接。

## 2 方案评审

[原稿 v1](https://github.com/jacksonlee411/CHNHCM-P/issues/182) · [用户扩展委托后完整 v2](https://github.com/jacksonlee411/CHNHCM-P/issues/182#issuecomment-7717941817) · [两版摘要和逐轮采纳](https://github.com/jacksonlee411/CHNHCM-P/issues/182#issuecomment-7717965658)

| 轮次 | 核查、首次发现与独立复核 | 连续无重大 |
| --- | --- | --- |
| 1 · v1 | 重大 1、普通 2。503 规定的人员留存政策可能缺失或双写。另漏列源分支推送和提 PR，未明确空库联验出口。D 在 v2 明确 F 提供、E 采用，补齐源支交付、最小授予至试算、撤权重启和原号复查，独立定向复核关闭三项。 | 0 |
| 2 · v2 | 重大 0、普通 0。按追加的四类委托核发布回退、批推分歧、迁卷留源、不可逆损失、指定留版、入口切换和第三批仅设计。 | 1 |
| 3 · v2 | 重大 0、普通 0。核职责、门禁和交接，推演增量保护、必留数据冲突、切换失败、空库首办及撤权后重启。未结 0，通过。 | 2 |

## 3 适用边界推演

- 新库缺实例级国家目录授权时，D 在[原单](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7717952861)直接派工。产品中的管理员仍须按 X03 给普通经办人授予业务权。[分支通知](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7717966552)
- 发布候选缺门禁先补证。批推时某分支有独有提交，保留该树并处理其余可快进分支。
- 迁卷核副本及增量后再切。误选到保留卷时停止该项。删除前核准对象和损失，保护原采用、回执与审计。切换验收地址失败时按原单保全增量、恢复及复验。
- 本次交付规则与联验规格，不执行发布、批量推送、迁卷或破坏性操作，也不代表首次业务办理或原址验收已经通过。

## 4 实施后独评

**实施后整版独评通过。** 独立项目评审者 `acceptance_review` 未参与编写、实施或整改。两版均从 `0e54270c` 核完整 11 件。

| 轮次及版本 | 核查、首次发现、整改与独立复核 | 连续无重大 |
| --- | --- | --- |
| 1 · `80febc5d` | 重大 1、普通 1。首次建组把薪资责任和实际出款混用，集中代付可能配错主体。017 登记章节错列。D 在 `50fcf9cc` 对照 144 和 Go 的用途判定，分别核用人单位与薪资责任，增加仅有付款资格不得建组的反例。修正 017 第 2、11 节登记并明确 4388 保留。两项独立定向复核通过。 | 0 |
| 2 · `50fcf9cc` | 重大 0、普通 0。核四类授权、分支分歧、迁卷留源、切换恢复和首次办理、撤权重启、历史回查。 | 1 |
| 3 · `50fcf9cc` | 重大 0、普通 0。按 v2 复核缺门禁、批量同步、指定保留、切换失败和首办至试算、付款资格反例及第三批范围。未结 0，通过。 | 2 |

[逐轮回报](https://github.com/jacksonlee411/CHNHCM-P/issues/182#issuecomment-7718144434) · [分支用语及职责更正](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7718109786)。首版 `80febc5d6696d70f83bd7da8e5816f7e93bc7d64`，修订版 `50fcf9cc84d6f9296348ff0b211318946ca975f5`，树 `b2ed8b4317fd247bc701b45faaf78a55d4565f74`。两版 `make ci-ready` 均按文档范围通过，各 253 项脚本测试及仓库检查通过，`git diff --check` 通过。受评后仅补本报告、登记和生成目录。[远程交付记录](https://github.com/jacksonlee411/CHNHCM-P/issues/182)
