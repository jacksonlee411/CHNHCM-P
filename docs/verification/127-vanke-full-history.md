# CHNHCM-127 万科全量组织及历史验证记录

本次验收使用私有组织样本。原报告和附件由原仓保管，获权维护者可核对原始结果。

[私有验收记录](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/127-vanke-full-history.md)

<a id="9-固定库验收"></a>

4388 的原固定库完成组织和历史重建，通过普通 API、实际页面及重启复验。[原报告第 9 节](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/127-vanke-full-history.md#9-固定库验收)

<a id="10-固定库同会话列表503修复"></a>

固定库曾在同一会话读取列表时返回 503。修复将会话访问时间维护移到业务事务收尾，原同会话反例用于复验。[原报告第 10 节](https://github.com/jacksonlee411/CHNHCM/blob/061d28105966bd10eb1e3b0032cf2976a6448de4/docs/verification/127-vanke-full-history.md#10-固定库同会话列表503修复)
