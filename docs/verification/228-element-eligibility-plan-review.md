# CHNHCM-228 逐人项目资格与日历试算方案评审

C 编写 228 业务规格、221 第 9 节和 215/216 的核定更正规则，独立代理 review_321 在 X1 Carbon 另行从读者、HR 和工资经办人的正常路径逐轮评审。C 实施整改，评审人逐项复核。产品基线为 `96be6916`。[原单](https://github.com/jacksonlee411/CHNHCM-P/issues/148) · [业务规则](../specs/m10/228-payroll-element-eligibility.md) · [技术规格](../specs/m10/221-award-delivery-adoption.md#batch1-eligibility)

| 轮次与受评版本 | 首次发现与业务影响 | 整改及独立复核 |
| --- | --- | --- |
| 1 · `9103749f` | 重大 2。已更新版本的旧表单可清除个人排除项，无金额来源键可泄露历史分配。普通 1。普通更正仍显示缘由。 | `d6d3983d` 明确按份额保值、全部来源按现权投影、普通更正撤下说明字段。三项复核关闭。 |
| 2 · `d6d3983d` | 重大 0，普通 2。遗漏无说明写权办理者，跨岗发津贴时本岗无投放易被解释为该人无分配。 | `69ecb6bf` 补无 note 权完整路径，区分沈青跨岗与丙未分配。两项复核关闭。 |
| 3 · `69ecb6bf` | 重大 0，普通 1。E、F 提供方条款和实际样本缺定位。 | `3353332f` 首次复核指出 X03 的 011 与配置来源对应有误。`17b57305` 复核依 032 第 6.2 节、519 第 1 节核准；许澄四月任期与沈青五月改派分别定位。本项关闭。 |

2026-12-11 方案采纳。最近连续两轮无重大，六项均经独立复核。原产品基线 6 项 Go/HTTP 实库测试及 7 项浏览器检查通过；属于既有产品，产品实施后另起三轮独评。[基线原号及首轮](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7607974954) · [后三次复核及两档浏览器](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7608168133)

E 随后交回四月样本的原办理。C 在 `e7ed5e30` 将两份规格对齐到 04-22 同日更正地点乙→丙，05-01 在 S0 尚有段、在 S1/S2 均已结束。独立评审复核该项无新增发现，D 在原单核销这次对齐。[C 规格修订](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7608398497) · [D 核收](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7608557763)
