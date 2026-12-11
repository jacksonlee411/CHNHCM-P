# 321 第 1 批 A 薪资组入口评审与验证

## 1 基线与原件

2026-12-11，Vivobook 固定树 `wt-dev-a` 从 `21cbc9a4` 快进至派工基线 `96be6916ba2858ae9cf41844fdb0fdb56169c27c`。B 的容量库停机留卷，A 于北京时间 10:28:40 接机领单。原 A 定时器实际于 10:34:09 触发，10:34:14 新会话实收并回原单。未改 B 和既有验收环境。[领单](https://github.com/jacksonlee411/CHNHCM-P/issues/149#issuecomment-7607662268) · [定时实收](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7607767915)

原件对应 G02/CORE-004、CORE-029。按 [040](../specs/m10/040-pay-group-entry-rules.md#1-原件含义与采用) 区分 PeopleSoft 实读、当期 PeopleBooks Image 56、CubeBox `2deaf927` 的 P02 与结果返回原型、P 仓采纳及未采用。Vivobook 冷启动期间先出现 502 和超时；Windows 直连及隔离 Edge 后按正常页面登录，不用 HTTP 就绪证明任何业务字段。已保存的薪资组、任职及结果证据分别可由 [320](320-mainland-payroll-review.md#native) 和 [321](321-payroll-naming-review.md) 查回。账户、截图原件和运行地址不入仓。

## 2 方案阶段

待按 003 对 [040](../specs/m10/040-pay-group-entry-rules.md)、[041](../specs/m10/041-pay-group-entry-contract.md)及 [原型](../specs/m10/prototype/041-pay-group-entry.html)由独立评审者从第一轮开始。实质修改、检查版本、首次问题和复核逐轮登记。

## 3 实施阶段及联验

未开始实施。当前 225/319 的历史记录只作为复验输入及独立预期，不表示本候选通过。C 的新增资格、E 的任职原件、F 的现权组合及原址由责任方联验。[原单 #149](https://github.com/jacksonlee411/CHNHCM-P/issues/149) · [C 原单 #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148)
