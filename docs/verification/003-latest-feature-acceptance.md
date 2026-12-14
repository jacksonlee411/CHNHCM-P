# CHNHCM-003 未上线阶段最新功能与手工验收规则核查

## 1 范围

2026-12-15，D 在 `wt-dev-d` 以 [main@a3c7c20e](https://github.com/jacksonlee411/CHNHCM-P/commit/a3c7c20eb444aa3bd351d3498cf84d6b0cab03d8) 为基线编写和整改。[#180](https://github.com/jacksonlee411/CHNHCM-P/issues/180) 只交付项目实施规则。对照 [025](../adr/025-greenfield-implementation-policy.md#single-current-implementation)、[003](../adr/003-implementation-stages.md#acceptance-environment-update)、[005](../governance/005-branches-and-documents.md#5-远程操作与交付检查)、[017](../guides/017-local-bu-development.md#manual-acceptance-profile)、[工作约定](../../AGENTS.md)、[测试技能](../../.agents/skills/chnhcm-p-testing/SKILL.md)及[登记](../governance/registry.json)。[既有升级核查](003-local-acceptance-upgrades.md)保留。

按[两阶段独评](../adr/003-implementation-stages.md#independent-review-rounds)整版计轮。独立项目评审者 `acceptance_review` 未参与编写、实施或整改。D 的自查与定向复核均不计轮。

## 2 方案独评

[方案原稿 v1](https://github.com/jacksonlee411/CHNHCM-P/issues/180) · [v2 唯一修订、版本摘要和采纳记录](https://github.com/jacksonlee411/CHNHCM-P/issues/180#issuecomment-7717094808)

| 轮次及版本 | 核查、首次发现与独立复核 | 连续无重大 |
| --- | --- | --- |
| 1 · v1 | 重大 0、普通 1。核普通升级、指定留版、旧样本冲突与恢复。新建持久库备样和切换原址授权不清，可能误停工或越权。D 在 v2 明确保管分支可在授权任务内独立建库备样，切换须用户确认，独立复核关闭。 | 1 |
| 2 · v2 | 重大 0、普通 0。核对 003、025、005、017、014、137、229、322，推演独立备样、输入与读薪分权、未获准切换、失败恢复和回执查回。 | 2 |
| 3 · v2 | 重大 0、普通 0。对照 223、225 等原址记录，反查指定留版、撤权拒读、恢复权限后按原号查回、备份过时及切换失败交接。未结 0，方案通过。 | 3 |

## 3 条款推演与限制

| 情形 | 按修订条款应如何办理 |
| --- | --- |
| 同一模型的普通升级 | 保管分支核原址归属、覆盖升级前数据的可读备份，按需应用已验证迁移和匹配构建。通过正常菜单验证能办理和应拒绝的结果。已有合格备份可复用。 |
| 用户指定留版 | 该地址保留指定版本，交接列出实际可用版本和缺项。独立库即使已验也不能记为该地址已通过。 |
| 旧样本冲突或缺少初始化权限 | 独立持久库用当前模型按正常授权备样。无正常路径时报告具体前置，保留原库和失败证据，不临时提权或直写。现行合同的升级及历史回归缺陷仍须修复。 |
| 尚未确认切换或切换失败 | 未获确认不改默认入口、在用库或端口。获准后核固定入口实际构建和办理结果。失败时保护新增办理，仅按获准方案恢复，分别交接现状。旧记录在所属环境按现权查回。 |

薪酬 4380 的[原址已验范围](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7705558490)与[四岗核对](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7716706726)保留。无需为展示新功能追补八份旧下发和五个缺失映射。[C 的准备安排](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7717028902)及[整批跟踪](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7717088544)分别在原单接续。以上是规则推演，未操作持久库、切换入口或实测产品。
