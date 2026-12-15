# CHNHCM-321 第 2 批薪酬验收入口交接

## 1 交接范围

2026-12-15，D 在 [#158 指定 C 修订交接](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733165665)。文档基线为 `main@46e28326d1b2b075233b28d7c05e0208c8f7bd09`。本次按实况更新 [017 薪酬库复启与查档](../guides/017-local-bu-development.md#payroll-4380)和 [321 第 2 批联验进展](../plans/321-mainland-payroll-peoplesoft-roadmap.md#design-entry)。沿用[联合方案及其独评](321-batch2-coordination-review.md)，未改变业务合同、后续批次或授权办法。

## 2 从独立库到固定入口

X1 Carbon 上两套持久库均使用合成样本。C 保管两套原树、原卷、匹配构建及仓外备份，在用户验收结束或下次更新时复查。下表按北京时间列出实际操作。完整原号、脚本输出和可读备份留在 C 机，公开原单保留逐项结果及摘要。

| 步骤 | 预期与实测 |
| --- | --- |
| [独立库办理](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7732862150) | 新库 46e28326 在 47221 由正式入口办理，部分基础资料和授权经管理菜单或 API 预置。三列各 11 个原号。六月首试沿用原指定资格，只有 8,000。明确更正为继承后，22 天 × 25.50 元计 561 元，合计 8,561 元。两号均保留，故共 34 份试算。[两次重启、对账及备份](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7732909016) |
| [原库复启与查档](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733182850) | [D 核准切换](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733078559)后，首次复启因 54370 被占用在起库前中止。端口自然释放后原命令通过。核对助手修正容器标识及缺失的 SQL 副本后复验。a3c7c20e 原号、版本比较、假勤、权限及主兼岗 [26 项通过](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733321657)。#126 为 2,500 元，首批两岗 8,800 元，更正差 66.67 元。31 份试算及 3,870 行对账一致，补备全读后停机。 |
| [4380 复验](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733406531) | 19:27:42 新库接管。API、正常菜单 1440×900 100%、原生 200% 重新登录按号查回 33/33，原件、金额、无行和零行均与独立库结果一致，两档菜单返回保留搜索词与焦点。撤工资读后 3 次 403，直达、刷新、后退均无金额。两库交叉查号 12 次 404。162 表和试算原件切前及复验前后摘要一致。未重办、迁卷或更改默认选择。19:31:11 清场，两库停机留卷。 |

[D 核收原址](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7733480621) · [#157 五项业务出口](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7733485716)

## 3 交接文档独立评审

本节按 [003 实施后独评](../adr/003-implementation-stages.md#independent-review-rounds)记录文档候选、引用和登记检查。产品实测见第 2 节，交接文档检查不启动验收库。

独立评审者 `review_sync193` 未参与本次文档编写或整改。每轮独立核对从基线起的完整差异。017 和 321 上次审阅见[常设授权与首办交接](005-standing-delegation.md)。

| 轮次及候选 | 核查范围和结论 | 连续无重大 |
| --- | --- | --- |
| 1 · `6bec8f94` | 从两个登记树重算项目标识，核两份构建清单、命令参数、查档顺序和原 D 同端口环境。核旧档 26 项、33 个联验号与 34 份试算的差别、两张原单及交接范围。重大 0、普通 0。 | 1 |
| 2 · `6bec8f94` | 从在用新库查旧书签、两库均停时复启、原 D 占用、登记不符等情况对读脚本。分核跨库 404、撤权 403 和双档屏显，核章节锚点、目录与草稿登记。重大 0、普通 0。 | 2 |
| 3 · `585c2d17` | 从基线重查五个文件。复算两树项目，核复启及查档、撤权、原号和总单核收范围。前两轮证据与审阅指针相符，321 整体仍在执行。重大 0、普通 0，实施后独评通过。 | 3 |

首版树 `ad7d9220d2c2109fbf28778f1b7158cf961dd5fc`。两段命令均通过 Bash 语法检查。首次只读核对时，检查脚本漏传 `resume-fixed` 子命令，参数解析即退出。补传后按实际解析器核项目、profile、端口与完整清单摘要，两套 API 和各 5 个 Web 文件匹配，原容器各自独占原卷且已停。首版 `make docs` 通过 276 项测试及仓库检查，`make ci-preview` 判定为纯文档。

第 3 轮受评树 `60c31f709225769f970394c4d4be584b30ef61af` 的 `make ci-ready` 通过，文档范围 276 项测试及仓库检查通过。外层核对脚本初次误取测试临时目录，改读本轮顶层 `result.json` 后核实受测树。评审辅助检查补处理其他文档的空审阅字段后复核通过。此后只回填评审结果、登记和目录，最终提交的检查及远程交付见 [#158](https://github.com/jacksonlee411/CHNHCM-P/issues/158)。
