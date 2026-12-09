# CHNHCM-319 薪酬产品分批交付与独立评审

## 1 受评范围与此前证据

D 在 #126 核收 4519 同一任期的两期工资和历史撤权后，要求 C 整理可独立交付的部分，并接 F、E 的公开候选联编。主线基准为 A1 合入后的 `fe048d49`。C 的独立产品为 `d2b6f045`，没有新增迁移。以下按合同列出可以在该版本复核的结果，以及需要提供方接入的业务。[本次交付要求](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7555632299) · [已采纳的 319 方案三轮评审](319-hr-service-transfer-plan-review.md)

| 合同 | 主线独立产品 | 联合实现 |
| --- | --- | --- |
| [211 制度条件](../specs/m09/211-compensation-configuration.md#m09-br-004) | X02 读取合成目标与职级，直接归上层和显式列入子范围分别命中。同一组内各维度须同时满足，同维度可任选，任一允许组可命中，全局排除优先。按条件原号持久化再读。 | 制度维护人在菜单按日期选择和重开服务目标，取真实目录原修订，换日裁去失效选择。 |
| [215 个人核定](../specs/m09/215-assignment-base-pay.md) | 既有核定入口的回归逐笔核对前后两份计划、薪标、职级原修订。 | 上海兼岗和华东主岗分别取当日事实，另按办理日、任期职责及金额权限筛候选和写核定。 |
| [216 准确采用](../specs/m09/216-assignment-base-pay-contract.md) | 已有制度和个人决定按原修订回读。 | M04、X03 公共端口提供按日事实、期间锁和现权，M09 随核定封存来源，撤金额权即裁去金额。 |
| [221 工资原件](../specs/m10/221-award-delivery-adoption.md) | 基本工资历史行展开可见试算原号及自 1 起算的行序、工资采用号、基本工资核定号和下发事件号，可按确切核定修订回读。 | 同一上海兼岗四月整期 5,000.00 元、五月另核 5,500.00 元，旧采用仍可定位，撤权后历史读取受控。 |

211、215、216、221 前次登记分别见[制度时间线](212-compensation-plan-timeline.md)、[工资期间](219-pay-effective-period-label.md)、[按原号恢复](219-personnel-change-log-implementation.md)及[整笔工资处理](223-payroll-group-settlement-wages.md)。319 组合在固定提交 `76fbc1eb` 留有五月计划十轮和服务范围工资四轮的首次发现、修订、独立复核及双视口记录。E、F 在 4519 用各自职责操作后，D 在原单核收。同一历史工作区的实测与本次 X1 隔离库分开计数。[组合实施评审第 5、6 节](https://github.com/jacksonlee411/CHNHCM-P/blob/76fbc1eb8a184792c79577c4f98cac27e3351183/docs/verification/319-m09-pay-source-reads.md) · [4519 原址结果](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7549699761)

## 2 联编版本与主线依赖

组合 `37f05bd50dddb47f909aaad9f6229e093561d655` 含原 C 产品 `76fbc1eb`、F1 `f626e6a1c608e3c9f2068aaea0fd6143e61ecb6a`、E `3f544737a64ff0471a1e7f3df5cbee0af81119ad` 及主线独立产品。A1 的目录和期间守卫已在主线。服务范围计划维护和个人办理需要 F1 的资格、字段读写与 `00117/00120`，以及 E 的 `ServicePayAssignment`、`HRServiceAt` 和 `00118`。完整 C 产品还含服务来源、津贴和奖金三项迁移 `00121/00123/00124`。主线独立候选的 M09 计划和核定仍取雇主、职务系列、职级。[F1 提供方](https://github.com/jacksonlee411/CHNHCM-P/pull/130) · [E 提供方](https://github.com/jacksonlee411/CHNHCM-P/pull/131)

## 3 本次实施后的独立评审

本次由未参与产品编写或整改的独立项目评审者 `c126_delivery_review` 从主线差异和固定版本核对。此前方案与组合的评审独立留存。

| 轮次及受评版本 | 首次发现、影响及复核 |
| --- | --- |
| 第 1 轮，`d2b6f045` | 重大 0、普通 1。211、215、216、221 的登记仍指向旧报告，无法从登记定位新条款的证据。评审者实跑 X02 十二个服务资格分例及旧维度回归，核对 M09 两笔采用断言、M10 按持久行序回读及原修订入口。已补四份合同的登记和前次报告索引，待本轮复核。 |

## 4 本轮实库证据

主线独立产品的三个 Go/HTTP 与 PostgreSQL 用例运行 350.186 秒并通过。核定用例逐笔比对两个生效日采用的计划、薪标和职级原修订；条件用例以合成目录身份存入 X02 再按原版读取。工资用例使用沿用旧维度的制度，2027 年 2 月为 20/20 天、5,000.00 元，试算原行 `6e0389f7-0c2e-443a-b67e-587a281baba8/1`；3 月为 23/23 天、5,500.00 元，原行 `99c3a720-0a2b-44c1-9e0c-d4319f6c1701/1`。重送采用、服务重启、复读前期，以及无权账户的历史访问均在同一用例中核对。[M09 双日期核定](../../internal/bootstrap/compensation_award_integration_test.go) · [X02 原条件](../../internal/bootstrap/compensation_plan_integration_test.go) · [M10 原行与读权](../../internal/bootstrap/payroll_trial_integration_test.go)
