# CHNHCM-300 部门树实施进展

本次验收使用私有组织样本。原报告和附件由原仓保管，获权维护者可核对原始结果。

[私有验收记录](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/300-department-tree-implementation.md)

<a id="33-父节点索引诊断"></a>

部门树按父节点读取时，实施记录核对了索引、查询成本、迁移及原历史。[原报告第 3.3 节](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/300-department-tree-implementation.md#33-父节点索引诊断)

<a id="35-合成数据正式api矩阵"></a>

合成矩阵共执行 96 组、19,200 次有效 API 请求，出现 851 次 503。该轮容量验收未通过。[原报告第 3.5 节](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/300-department-tree-implementation.md#35-合成数据正式api矩阵)

<a id="6-清空关键词后末级部门仍为空修复"></a>

部门树记录了清空关键词后末级部门仍为空的问题及其修订，当批原生链接综合用例仍未通过。[原报告第 6 节](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/300-department-tree-implementation.md#6-清空关键词后末级部门仍为空修复)
