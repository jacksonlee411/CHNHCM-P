# CHNHCM-519 321 第 1 批 F 薪资组授权评审与复验

范围为 [032 本批业务规则](../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-payroll-group-batch1)及 [519 实施技术规格](../specs/x03/519-payroll-group-access-contract.md)。派工起点 `96be6916ba2858ae9cf41844fdb0fdb56169c27c`。F 负责编写、实施及验证。独立评审者 `review_f321` 未参与编写、实施、测试编写或整改。方案与实施分别从第 1 轮计数。只用合成案例，产品试算和部署结论另记。[#147 派工及版本](https://github.com/jacksonlee411/CHNHCM-P/issues/147) · [003](../adr/003-implementation-stages.md#independent-review-rounds) · [登记](../governance/registry.json)

<a id="plan-review"></a>

## 1 方案独立评审

| 轮次与受评版本 | 独立核查 | 首次发现与业务影响 | 整改与独立复核 |
| --- | --- | --- | --- |
| 第 1 轮，`752f5a4e4715ad4681a1b35c62644abe42f766dd` | `review_f321` 读两份规格、Oracle 9.2.056、Go 守卫、工作台及实际路由，推演组覆盖、金额、原行与正式应付。未运行产品或重登 9.1 | 重大 0，普通 3。①未展开 M04 任职、M10 的基本工资资料及历史前置，可能以缺前置的 404 误证分组保护。②只列试算地址，未列真实归组原件书签及行序，可能以无效书签误证撤权。③未控制被动刷新与撤权的先后，单看 403 不能区分服务端权限拒绝与请求校验，采用增量也需正向对照 | `7c287ecc9a46b2394cc358fc2fab7ba5a2aca17f` 已在 032 §6.2 和 519 §1–3 逐项补入前置、真实书签、顺序、错误码、原回执及采用对照。独立复核三项均关闭，不另计轮。连续无重大 1 轮 |
| 第 2 轮，`7c287ecc9a46b2394cc358fc2fab7ba5a2aca17f` | `review_f321` 从头核 028、221、Go `Menu`、工作台、当前期及原件读法、A/B 交叉组合、全部失读、改归属与仅改计划支付日 | 重大 0，普通 2。①菜单探测与整笔数据拒绝未区分，自己的成功回执也缺撤前证据。②原 A 今 B、无金额期段、仅改支付日和合计就绪，缺独立反例及证据归属 | `24195390cbbb6c1703c55d0ba694b409dcdf8fdf` 在 032 §6.2、519 §2–3 加回读 HTTP、同人同会话原请求、036/225 证据及 C 联验边界，独立复核两项关闭。连续无重大 2 轮 |
| 第 3 轮，`24195390cbbb6c1703c55d0ba694b409dcdf8fdf` | `review_f321` 重新核 #146–149、032/519、028/221 以及已登记的 320/225/036/319 来源。推演 A 单撤试算、B 办理保持、真实旧页提交与 CSRF 区分、可读原稿合计、零采用及财务变更，核 E/C/A 的接口和权限范围 | 重大 0，普通 0。未运行浏览器、实库或重登 9.1，未计入产品验收 | 连续无重大 3 轮，五项发现全部复核关闭。达到 003 方案退出条件，提交 D 核对采纳。[方案回单](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7608042335) |

编写方首次结构检查发现 519 两节将业务规则 ID 直接写入标题，触发稳定 ID 标题锚点检查。调整为中性标题并在正文引用同一规则 ID。复验时仓库文档与本地链接结构检查通过。此项是编写方检查，不计独立评审轮数。

D 已核两份规格、三轮分工、发现与复核，并采纳 `24195390`。规格与方案记录已可从 F 源分支的 `5b081a0a` 查阅。D 核收后才开始编写本批回归。P53 错峰按 E 的实际释放时刻接续。[D 采纳](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7608073941) · [P53 释放给 E](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7608029450)

<a id="implementation-review"></a>

## 2 实施独立评审

待方案采纳及实施候选后另起第一轮。此处不把旧产品证据或自动测试计作评审轮次。

<a id="runtime-evidence"></a>

## 3 分组、撤权及原件实测

既有 [225 双日历](225-payroll-product-acceptance.md) 与 [036 分组](036-payroll-group-authorization.md) 给出 8,000.00／800.00 和双岗 8,800.00 元回归，319 的 [4380 及 4519 原件](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710)只作为原号、折算、采用和撤读边界对照。F 的本批实际账户、具名组、任职、原工资行、撤权先后和相关业务写入逐笔另记。整批采用相同任期和逐人项目的验证由 [C #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148)持有。

10:42–10:45，P53 用 PostgreSQL 18.6 从本批未改的产品基线（实际工作树 `752f5a4e`，业务代码与派工主线一致）定向复跑 `TestPayrollAttribution036`、`TestPayrollTwoCalendarTrial225`、`TestCompensationPaySourceConsumer319` 三个 Go HTTP／实库根，3/3（145.617 秒）。036 四月试算主岗原号 `77b9ede4-9275-4f10-8ad2-eba9bcea0924` 为 8,000.00，兼岗 `e07dedb9-a9ed-4f9b-8868-be6c082c6ae3` 为 800.00，齐权合计 8,800.00 元。更归自然日复算兼岗 733.33 元，合计 8,733.33 元。先撤权再提交与代理到期均为 403，新增试算、批回执均 0。225 的 403 张非安全业务表及 Outbox 对账一致。三个临时库已回收。这些是已有测试在本批工作树的实测，不是新增浏览器验证。[基线回单](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7607980178)

11:07:48–11:13:45，`57d261d1da2308a35a6e4188dccd5554e439eeb1` 首跑固定构建，隔离 profile `smoke-83416a935153`（48205/44679/45727）。五个企业前置 5/5。两条 F 专项均在发布首个查询角色时得到 400 `M02_FORBIDDEN_INPUT`，未进入浏览器试算或撤权。夹具提交的字段是 `newFields.read`，公开类型是 `newFields.readFields`。`12aa214d` 更正字段，后续夹具绑定同一生成类型，没有改产品接口或权限行为。首跑资源全数回收，原输出留 F 私有非敏感测试目录，SHA-256 为 `c07854f34d3cd48603fa716ffaeec388fbf8392d74dd648608e91074cc12a780`。[首败回单](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7608505784)
