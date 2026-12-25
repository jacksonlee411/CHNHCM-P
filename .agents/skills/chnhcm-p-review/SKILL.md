---
name: chnhcm-p-review
description: 评审 CHNHCM-P 的方案、页面原型、实现、PR 或整改结果时使用。依据当前分支的对象合同判断业务问题及其影响。
---

# 评审 CHNHCM-P 变更

从当前工作树的[项目约定](../../../AGENTS.md)和[文档登记表](../../../docs/governance/registry.json)找到对象合同与本次交接。确认受评提交或工作区差异，包含相关未跟踪文件。保护已有修改、验收环境和数据。区分计划状态、实际实现和受测版本。

先查[003 独立评审](../../../docs/adr/003-implementation-stages.md#independent-review-rounds)和该范围已用轮次。[性能优化](../../../docs/adr/003-implementation-stages.md#performance-review)不限轮次，按新证据和影响继续独评。其他范围方案和实施后合计最多两轮，两阶段都适用时各用一轮。写明分工与受评版本。只有一个适用阶段时，结论充分即可结束。沿用既有轮次。对有上限的交付，换人、换版、重拆范围或把独立判断称为复核都不能加评。

按 [003](../../../docs/adr/003-implementation-stages.md#necessary-constraints) 核实限制的必要性，在授权内及时纠正。辅助对照失败时保留错误，继续可独立验证的部分。

可随时按 [005](../../../docs/governance/005-branches-and-documents.md#internet-research) 主动核实互联网公开资料。先独立质疑问题前提。查用户要求和合同，说明谁在什么场景受到什么损害。测试失败先核预期，不把技术偏好当成需求。问题不成立就写明理由，维持现状。对成立的问题按 [SOC](../../../docs/adr/003-implementation-stages.md#soc-review) 估实际损害、现有措施下的发生可能性及各方案的增量代价，比较风险降幅与代价。分清立即解决、计划解决、暂缓和接受风险，写明取舍。严重度或分数不能单独决定必改。

送评前和出具结论时都核对[停止条件](../../../docs/adr/003-implementation-stages.md#review-stop)。边缘场景登记 SOC 评估待办，列影响、触发条件、防范、S、O、C、建议、责任和复查点。以下暂停规则只适用于有轮次上限的交付。第二轮后仍有本次必改项，含第二轮新发现的，标记「等待人为判定」。列出证据、方案、代价、剩余风险及建议，暂停相关整改、送评和交付。不得代人决定或开启第三轮。收到明确决定后只在其范围内恢复。

评 321 薪酬交付时，第 2 批按[整版](../../../docs/adr/003-implementation-stages.md#payroll-review-evidence)计数。第 3 批起[按业务范围](../../../docs/adr/003-implementation-stages.md#payroll-review-scope)从基线和各范围上次独立受评版追到当前候选，核对中间的共享变动、同因反例和复用依据。区分独立判断、按既定条件核实修复和仅沿用证据。把最终整版确认纳入适用轮次，并核对 [D 的交接与暂停范围](../../../docs/governance/005-branches-and-documents.md#payroll-review-coordination)。

评方案或原型时，按角色推演办理过程，对照对象合同判断动作和结果，在相应条款或图页定位差异。涉及产品实测或业务方签收的结论，以各自已有记录为准。

评实现时，从受影响的正常入口核对行为。业务办理按相应角色走查，涉及领域事实时核对哪个 Go 模块持有、如何保存、由谁使用。更正、撤销或迁移后，核对原修订、原采用和回执是否保留。对合同开放的历史内容，按当前读权从现行入口凭原标识查回当时结果。[历史保留合同](../../../docs/adr/025-greenfield-implementation-policy.md)

后台维护按对象合同区分删除误增记录、撤销或收回原办理。评删除时，核对独立明细的选行入口和删除日志指向的原修订。嵌入明细随整份表单保存，按所属版本核对。删除会破坏仍须成立的业务关系时应拒绝，成功后核对其余独立记录和原采用。[删除记录与变更日志](../../../docs/adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)

已实现的页面与同一构建的参考页比较，按[共享交互规范](../../../docs/specs/m02/012-m02-functional-and-interaction-design.md)检查可操作字段、日期、取消和返回上下文。

按[验证模板](../../../docs/templates/verification.md)记录问题依据、文件位置、SOC 处置及验证结果。复审逐项对照原问题、当前改动和结果。若未发现问题，写明检查的版本、路径及尚未验证的范围。

按 [003 架构及性能独评](../../../docs/adr/003-implementation-stages.md#query-review)，对照基线至候选的完整差异，追查业务事实的唯一来源、公开端口、重复实现及遗漏的批量、跨域、复杂关联、列表和历史入口。逐项核 [137 证据](../../../docs/governance/137-actions-and-validation.md#query-evidence)和实库断言，静态未命中不能免验。
