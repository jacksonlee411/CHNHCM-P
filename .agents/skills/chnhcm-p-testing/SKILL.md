---
name: chnhcm-p-testing
description: 为 CHNHCM-P 的业务变更设计、修改或执行回归测试，以及核对其验证证据时使用。按 P 仓 Makefile、业务合同与实际改动选择检查。
---

# 验证 CHNHCM-P 变更

用当前工作树的[项目约定](../../../AGENTS.md)和对象合同确定独立预期。业务用例写清角色、菜单、前置和预期结果。按变更涉及的行为补充拒绝、取消、更正、历史查回或重试用例。验证服务端拒绝时，用满足其余前置条件的请求触发目标规则，核对实际响应和业务结果，例如保存被拒后没有新增修订。

按 [003](../../../docs/adr/003-implementation-stages.md#necessary-constraints) 核实限制的必要性，在授权内及时纠正。辅助对照失败时保留错误，继续可独立验证的部分。

可随时按 [005](../../../docs/governance/005-branches-and-documents.md#internet-research) 查阅公开资料。结合实际版本验证，保留首败。边缘场景列 [SOC 评估待办](../../../docs/adr/003-implementation-stages.md#soc-review)，性能优化复验和独评不限轮次。

从本分支的 [Makefile](../../../Makefile) 按改动选测。用 `make docs` 检查文档登记与链接，`make boundaries` 检查模块和 SQL 边界，`make check` 做通用代码检查。真实 DB/API 路径用 `make integration` 或对应分片，浏览器冒烟用 `make smoke`。

准备正式 PR 时，用 `make ci-preview` 查看范围，用 `make ci-ready` 执行对应预检。产品候选核对生成物及适用的前置回归。核验最终 PR 时，查看该候选的 `quality`、`integration`、`browser` 汇总及所选分片的实跑结果或获准复用的来源。[CI 验证规范](../../../docs/governance/137-actions-and-validation.md#13-减少正式候选的全量启动次数)

浏览器按[共享交互规范](../../../docs/specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)和对象合同实测角色、视口及关键流程。核对 profile 和端口，在任务自有环境运行写入用例或模拟故障，按[运行指南](../../../docs/guides/017-local-bu-development.md)回收临时资源。

未上线时，固定入口默认展示最新已验证功能，用户指定留版时按指定执行。用当前模型合成样本，核获权角色从菜单办成业务、受限访问和按现权查回原回执。旧样本冲突时由保管分支独立建库备样，保留原库、卷、可读备份和匹配构建。切换在用库或固定入口由 D 按 [005 常设授权](../../../docs/governance/005-branches-and-documents.md#standing-delegation) 直接决定，核实两套备份与恢复条件，切换后从原址复验，旧书签和回执在所属环境复查。临时验证、独立手工库与原址分开记录实际版本、结果和缺项。[手工验收环境更新规则](../../../docs/adr/003-implementation-stages.md#acceptance-environment-update)

复核业务验证时，已有记录覆盖受评版本和场景即可引用，有影响判断的缺口再补测。定向检查以目标用例的实际结果为准，筛选未命中或用例跳过记为未执行。记录实际命令、首败和复验，区分前置检查与业务结果。

涉及批量、跨域、复杂关联、大列表或历史读取时，按 [137 性能证据](../../../docs/governance/137-actions-and-validation.md#query-evidence)分规模取实际计划，区分驱动调用、SQL 和实际往返。核授权和业务等价、访问量断言、失败分母及实际选中用例，在验证记录登记证据。
