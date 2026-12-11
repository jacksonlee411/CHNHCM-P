# CHNHCM-519 321 第 1 批 F 薪资组授权评审与复验

范围为 [032 本批业务规则](../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-payroll-group-batch1)及 [519 实施技术规格](../specs/x03/519-payroll-group-access-contract.md)。派工起点 `96be6916ba2858ae9cf41844fdb0fdb56169c27c`。F 负责编写、实施及验证。独立评审者 `review_f321` 未参与编写、实施、测试编写或整改。方案与实施分别从第 1 轮计数。只用合成案例，产品试算和部署结论另记。[#147 派工及版本](https://github.com/jacksonlee411/CHNHCM-P/issues/147) · [003](../adr/003-implementation-stages.md#independent-review-rounds) · [登记](../governance/registry.json)

<a id="plan-review"></a>

## 1 方案独立评审

| 轮次与受评版本 | 独立核查 | 首次发现与业务影响 | 整改与独立复核 |
| --- | --- | --- | --- |
| 第 1 轮，`752f5a4e4715ad4681a1b35c62644abe42f766dd` | `review_f321` 读两份规格、Oracle 9.2.056、Go 守卫、工作台及实际路由，推演组覆盖、金额、原行与正式应付。未运行产品或重登 9.1 | 重大 0，普通 3。①未展开 M04 任职、M10 的基本工资资料及历史前置，可能以缺前置的 404 误证分组保护。②只列试算地址，未列真实归组原件书签及行序，可能以无效书签误证撤权。③未控制被动刷新与撤权的先后，单看 403 不能区分服务端权限拒绝与请求校验，采用增量也需正向对照 | 在 032 §6.2 和 519 §1–3 逐项补入前置与反例、浏览器真实书签、顺序、错误码、原回执及采用对照。本轮无重大，普通项待独立复核，暂不算方案已通过 |

编写方首次结构检查发现 519 两节将业务规则 ID 直接写入标题，触发稳定 ID 标题锚点检查。调整为中性标题并在正文引用同一规则 ID。复验时仓库文档与本地链接结构检查通过。此项是编写方检查，不计独立评审轮数。

<a id="implementation-review"></a>

## 2 实施独立评审

待方案采纳及实施候选后另起第一轮。此处不把旧产品证据或自动测试计作评审轮次。

<a id="runtime-evidence"></a>

## 3 分组、撤权及原件实测

既有 [225 双日历](225-payroll-product-acceptance.md) 与 [036 分组](036-payroll-group-authorization.md) 给出 8,000.00／800.00 和双岗 8,800.00 元回归，319 的 [4380 及 4519 原件](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710)只作为原号、折算、采用和撤读边界对照。F 的本批实际账户、具名组、任职、原工资行、撤权先后和相关业务写入逐笔另记。整批采用相同任期和逐人项目的验证由 [C #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148)持有。
