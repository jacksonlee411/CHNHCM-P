# CHNHCM-406 调查计划修订与多轮复评

## 1 受评范围

2026-11-30，Codex 主代理在 `wt-dev-e` 基线 `35fc1ef59b1a07bc08fa5e9d07c272a8db6b5c43` 顺序复核。前一份受评稿及三项具体问题可查回。下列摘要为计划位于归档前路径时的 SHA-256。[前次评审](406-detail-object-survey-additional-review.md) · [调查计划](../archive/plans/406-detail-object-survey.md)

## 2 逐轮结果

| 轮次 | 样本与独立预期 | 结果及处置 |
| --- | --- | --- |
| 第一轮，重做前三个反例 | 部门同一子来源，普通详情随上级更名，显式来源显示原名。地址类型允许已核实的早期未知。七月补录六月到岗须能同时解释六月材料、六月零占编和七月占一编。 | 初稿 `1eff5c583f20cf38766736a8d147fb60411fb879cca77badbc4cad05e50e5a08` 已把读取模式、迁入项的证据边界及逐规则取日写入操作要求和完成标准。三例均有明确登记位置。[部门](../../tests/integration/department_rename133_test.go#L30) · [地址类型](../../internal/bootstrap/person_address_type_upgrade_integration_test.go#L127) · [入职](../../internal/bootstrap/first_hire_rule_integration_test.go#L63) |
| 第二轮，更换业务样本 | 同一天内有效的临时授予会在截止时刻失效。薪酬组成项有稳定身份，逐项维护，随整份计划提交。只记日级日期或按写端点计对象会漏掉这两类事实。 | 补充按时刻的开始、截止、时区与即时动作，以及所有者、办理入口、保存单位和子项业务键。此前已核的岗位补员仍单列为字段。[授予期限](../specs/x03/028-local-account-and-authorization.md#x03-br-005) · [薪酬组成项](../specs/m09/211-compensation-configuration.md#m09-br-001) |
| 第三轮，完整复核 | 从入口去重到建议排序，重新检查八项分析和四阶段产出。以按原录用入职后撤销、A-1 续订为 A-2、薪酬计划采用薪标、无薪标权限的现场角色替换原样本。分别演练原件定位、动作资格、单例成本和频率未知。 | 修订稿 `8b140d11731c618d33a50719f0d52e500ae0c53d3a4655534c5f204db95095fb` 能表达跨域采用、独立类型与实例、原采用与当前解释、证据限制。此次完整复核未发现新增主要问题，采纳后执行调查。[录用转换及撤销](../../internal/bootstrap/offer_hire_integration_test.go#L99) · [续订合同](../../internal/bootstrap/employment_contract_integration_test.go#L55) · [薪标采用](../../internal/bootstrap/compensation_plan_integration_test.go#L109) |

## 3 交付

调查产出与实际受测范围在同批实施报告登记。审阅结果仅对应上述计划候选，归档迁址会调整仓内相对链接。[全量调查结果](406-detail-object-survey-results.md)
