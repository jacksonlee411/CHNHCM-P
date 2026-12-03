# CHNHCM-005 固定分支主线分工登记复核

## 1 本次分工

2026-12-03 按用户确认的分工，在 `wt-dev-a` 的 `ccbe4942a582d364013c9ebcbda6324c3cf0990b` 基线上核对六个固定分支。A 牵头 X03 权限管理模块的设计与实施，B 至 F 的主线待确认。六份登记及后续维护方式见[分支登记表](../governance/registry.json)和 [005 第 2.1 节](../governance/005-branches-and-documents.md#21-固定分支主线分工)。

## 2 语义复核

以当时在办的 031 为例，A 负责授权管理，C 负责工资保存端，双方在同一计划约定联合验收。将来 031 归档时，A 仍按已登记的主线接续 X03 工作。125 和 223 各有在办计划，B、C 的长期分工仍待单独确认。文档号段归属按 014 查阅。[031 实施分工](../archive/plans/031-assignment-base-pay-write-access.md#5-实施分工与数据库合流) · [在办计划](../governance/catalog/README.md#catalog-in-progress) · [014 文档元数据](../governance/014-document-management.md#31-编号文档元数据)

## 3 登记检查

逐项对比基线，六条记录只增加了 `primary_workstream`，所有编号计划的登记与原值一致。原检查器接受了空串、纯空白、数字和缺少字段四种无效输入。补充校验后，这四种输入均被拒绝，已确认的文字和 `null` 均通过。[登记检查](../../scripts/document_governance.py) · [回归用例](../../scripts/test_document_governance.py)

`make docs` 的 225 项脚本测试和仓库检查通过。`git diff --check` 通过。单独核对链接时，首次只匹配显式锚点，遗漏了编号标题。改用仓库的章节解析器后，005 第 2.1 节与本报告的 12 个链接及目标章节均可达。

005 上一轮对建仓主机路径和公共仓检出规则的复核，见[原审阅记录](137-candidate-multiround-review.md)。
