---
name: chnhcm-p-review
description: 评审 CHNHCM-P 的方案、页面原型、实现、PR 或整改结果时使用。依据当前分支的对象合同判断业务问题及其影响。
---

# 评审 CHNHCM-P 变更

从当前工作树的[项目约定](../../../AGENTS.md)和[文档登记表](../../../docs/governance/registry.json)找到对象合同与本次交接。确认受评提交或工作区差异，包含相关未跟踪文件。保护已有修改、验收环境和数据。区分计划状态、实际实现和受测版本。

方案采纳前与实施完成后分别按 [003 独立评审](../../../docs/adr/003-implementation-stages.md#independent-review-rounds)组织评审。注明与所评内容的分工，逐轮记录首次发现、修复和独立复核，并核对本阶段的退出条件。

评 321 薪酬交付时，先按[批次与阶段](../../../docs/adr/003-implementation-stages.md#payroll-review-evidence)确定计数方式。第 2 批保留整版计数。[按业务范围评审](../../../docs/adr/003-implementation-stages.md#payroll-review-scope)时，从各范围上次独立受评版追到当前候选，核对中间的共享变动、同因反例和复用依据，区分本轮独立判断、定向复核与仅沿用证据。退出前核对整版及[应由 D 组织的专项分析](../../../docs/governance/005-branches-and-documents.md#payroll-review-coordination)。

评方案或原型时，按角色推演办理过程，对照对象合同判断动作和结果，在相应条款或图页定位差异。涉及产品实测或业务方签收的结论，以各自已有记录为准。

评实现时，从受影响的正常入口核对行为。业务办理按相应角色走查，涉及领域事实时核对哪个 Go 模块持有、如何保存、由谁使用。更正、撤销或迁移后，核对原修订、原采用和回执是否保留。对合同开放的历史内容，按当前读权从现行入口凭原标识查回当时结果。[历史保留合同](../../../docs/adr/025-greenfield-implementation-policy.md)

后台维护按对象合同区分删除误增记录、撤销或收回原办理。评删除时，核对独立明细的选行入口和删除日志指向的原修订。嵌入明细随整份表单保存，按所属版本核对。删除会破坏仍须成立的业务关系时应拒绝，成功后核对其余独立记录和原采用。[删除记录与变更日志](../../../docs/adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)

已实现的页面与同一构建的参考页比较，按[共享交互规范](../../../docs/specs/m02/012-m02-functional-and-interaction-design.md)检查可操作字段、日期、取消和返回上下文。

报告问题对应的角色、触发场景、业务影响和文件位置。复审逐项对照原问题、当前改动和结果。若未发现问题，写明检查的版本、路径及尚未验证的范围。

按 [003 架构及性能独评](../../../docs/adr/003-implementation-stages.md#query-review)，对照基线至候选的完整差异，追查业务事实的唯一来源、公开端口、重复实现及遗漏的批量、跨域、复杂关联、列表和历史入口。逐项核 [137 证据](../../../docs/governance/137-actions-and-validation.md#query-evidence)和实库断言，静态未命中不能免验。
