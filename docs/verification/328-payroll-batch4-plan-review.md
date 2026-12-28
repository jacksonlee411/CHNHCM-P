# 工资第四批实施计划核查

[登记表](../governance/registry.json) · [328 实施计划](../archive/plans/328-payroll-batch4.md) · [总单 #218](https://github.com/jacksonlee411/CHNHCM-P/issues/218)

## 1 受评对象与基线

2026-12-25。D 固定树 `wt-dev-d`、远程 D 及远程 main 起点均为 `7879e98b0d0630d475b17d2541e82b336b0a024b`，起始工作区干净，保留两份 stash。本次交付只涉及 328 推进计划及启动提示、321 和 327 的进度导航、文档入口、登记及本记录。执行情况见[上次交付](https://github.com/jacksonlee411/CHNHCM-P/issues/218#issuecomment-8064801783)。

## 2 环境与核对方法

在 D 原树读取当前合同、实现和来源索引，核对 GitHub 工单和 Oracle 公开手册。未启动业务环境、写入工资数据或操作固定验收库。此前对 327 总安排、第三批及性能治理的独评和实际限制沿用 [327 原记录](327-unified-delivery.md)。

## 3 实查与独评

| 核查事项 | 核对结果 |
| --- | --- |
| [321 第 3 节](../plans/321-mainland-payroll-peoplesoft-roadmap.md#3-十批业务交付及依赖)、[327 第 4.4 节](../plans/327-unified-delivery.md#44-第四批办理顺序)及原单 | 第三批已结，第四批待实施。百人名单、保留 99 份结果、补算一人、变更和并发封存列入第 4 节。分档运行和现有名单十秒要求分别判定。 |
| [320 覆盖表](../reference/320-mainland-payroll-coverage.csv)及 [Oracle 核算步骤](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/processing-sequence1.html) | 按第三列统计 G07、G18、G20 各 9、19、10 项。手册区分识别、计算、纠错重算和最终处理。本次未实操 PeopleSoft，按 328 第 4.1 节续查。 |
| [当前试算](../../internal/contexts/payroll/infra/postgres/trial.go#L529)和[个人结算](../../internal/contexts/payroll/public/settlement.go#L48) | 批量试算校验任职属于同一人，个人结算记录带有人员标识。保留既有办理及拒绝混人的反例。未将原入口认作整组运行。 |

**计划独评第 1 轮。** 受评版本 [af5b49fe2](https://github.com/jacksonlee411/CHNHCM-P/commit/af5b49fe2f8cde21e233d89a25890fb43ffd0dfb)。plan328 未参与编写、实施或整改，独立检查基线至受评版的七份文件、登记和导航，复算 38 个不同来源编号。核实六步与 321、327 的衔接、同人多岗限制、名单与权限边界、补算和全量对照、并发封存、分档时限、整版确认及原址分列。首轮通过，无本次必改项。D 执行受评版的 `make docs`、`git diff --check` 及选测预演，通过。采纳后回填本记录、登记和生成目录，计划及启动提示不变。最终文档预检和合并证据在 [#218](https://github.com/jacksonlee411/CHNHCM-P/issues/218) 接续。

仅此次新增推进安排经独立判断，未对既结范围追加评审。相同范围的后续工作沿用其原轮次。第 4.1 节要求的产品业务规则及技术规格尚未提交评审，后续按实际独立验收范围登记。

## 4 未验事项

仅交付推进计划。业务与技术规格、实现、访问量与容量、浏览器、跨域联合验收及原址仍待对应交付。由 D 在 [#218](https://github.com/jacksonlee411/CHNHCM-P/issues/218) 按独立业务结果接续。
