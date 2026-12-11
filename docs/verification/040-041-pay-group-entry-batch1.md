# 321 第 1 批 A 薪资组入口评审与验证

## 1 基线与原件

2026-12-11，Vivobook 固定树 `wt-dev-a` 从 `21cbc9a4` 快进至派工基线 `96be6916ba2858ae9cf41844fdb0fdb56169c27c`。B 的容量库停机留卷，A 于北京时间 10:28:40 接机领单。原 A 定时器实际于 10:34:09 触发，10:34:14 新会话实收并回原单。未改 B 和既有验收环境。[领单](https://github.com/jacksonlee411/CHNHCM-P/issues/149#issuecomment-7607662268) · [定时实收](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7607767915)

原件对应 G02/CORE-004、CORE-029。[040](../specs/m10/040-pay-group-entry-rules.md#1-原件含义与采用) 区分 PeopleSoft、当期 PeopleBooks Image 56、CubeBox `2deaf927` 的 P02 与结果返回原型以及 P 仓采用。Vivobook 冷启动首次 502、就绪超时；改由 Windows 隔离 Edge 158.0.4370.61 直连，按中文 PIA 登录。菜单浮层自动展开阻断后，从已查明组件地址进入正常搜索页读取既存件，未写数据。`GP_PYGRP` 读出 `K6CHNMONTH`、`K6CHNBI`、`K6CMONTHLY`；`JOB_DATA` `K6002/0` 的薪资页字段「薪资组」为 `K6CHNMONTH`；`GP_RSLT_CAL_RUN` `K6CM06M01` 的收入和扣减页也读出 `K6CHNMONTH`。本次不把读取组件入口写成整条菜单实测。完整正常菜单、结果金额和默认值证据仍按 [320](320-mainland-payroll-review.md#native)、[321](321-payroll-naming-review.md) 和 CubeBox P02 的原件查回。账户、截图原件和运行地址不入仓。

## 2 方案阶段

按 003 对 [040](../specs/m10/040-pay-group-entry-rules.md)、[041](../specs/m10/041-pay-group-entry-contract.md)及 [原型](../specs/m10/prototype/041-pay-group-entry.html)由 `a321_independent_review` 逐轮评审。评审代理未参与编写、实施、整改或测试夹具开发。

| 轮次、受评版本 | 独立发现 | 整改及复核 |
| --- | --- | --- |
| 方案第 1 轮 `53b70d6c` | 重大 A02-1。定向的无期无组 `/payroll/access?assignmentId=` 会屏蔽可从工作台读取实际获权岗的 C28 角色。普通 A03-1。核定独立书签没有试算号，原型也可能返回外页。普通 A03-2。零基 URL 参数与一基业务原行未区分。普通 A01-1。「工资组成项」属业务术语，不是同名独立目录项。 | `fa2f8825` 改为复用菜单访问门槛、逐期由工作台核实际行；区分本路由归组书签、无来路的 M09 原件及同标签返回；第二明细及原有零基书签列入反例；不要求新建相近目录项。独立逐项复核全部关闭，连续无重大 0 轮。首个结构检查另发现稳定 ID 格式和验证登记数组不符合检查器，已随修版修复，不计独评发现。 |
| 方案第 2 轮 `fa2f8825` | 重大 0。普通 R2-01。合同未分别验页面返回与浏览器后退，也缺同路由第二行撤权、较晚响应及用户已移动焦点的反例。 | `d72e60b6` 分开两条路径和异常反例，加目录冲突筛选及职务新鲜菜单权。独立复核关闭，连续无重大 1 轮。 |
| 方案第 3 轮 `d72e60b6` | 无新增。以选旧试算及当次回执、失去最后一份工资读权而保留 M04、另一岗及 319 原号隔离和 C/E/F 的事实权责为反例。 | 最后连续两轮无重大，全部发现独立复核关闭，采纳两份规格，可实施 A 的已有入口。 |

## 3 实施阶段及联验

方案通过后实施，独立评审从第一轮重新计数。基线（产品树 `96be6916`）固定构建正常菜单 9/9，含 5 项企业前置和 4 项业务用例。225 双岗 1440×900 和原生 200%（640×450）、目录原生 200% 以及第二段归组原件通过；临时 profile `smoke-a321-baseline` 端口 45549/48065/47605 已回收。PeopleSoft 虚机以原入口正常停机留盘。基线和 225/319 历史记录只作为复验输入及独立预期，不表示本候选通过。C 的新增资格、E 的任职原件、F 的现权组合及原址由责任方联验。[原单 #149](https://github.com/jacksonlee411/CHNHCM-P/issues/149) · [C 原单 #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148)
