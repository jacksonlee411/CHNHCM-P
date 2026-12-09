# CHNHCM-321 每批分支规格、最新 PeopleSoft 与办理必要性评审

## 1 受评范围与来源

2026-12-09，十批路线图完成原三轮评审后，用户明确要求每批各实施分支建立配套的业务规则与实施技术规格、多轮评审通过、对齐最新 PeopleSoft 并避免无关举证及程序性审批。D 以 `a1365fa6fa8f8460cb78ed116166e11d83621e6d` 为补充前的基线，修订 320 第 6 节、321 第 2.1 节及分工、验收和规格入口。独立评审代理 `review320` 未参与编写与整改，本次实质修订从方案第一轮重新计数。[原路线图评审](321-mainland-payroll-roadmap-review.md) · [320 补充决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md#batch-specs) · [321 分支规格](../plans/321-mainland-payroll-peoplesoft-roadmap.md#branch-specs)

核对了 Oracle HCM 官方当前目录与固定版本页，查证日公开版本为 HCM 9.2 Update Image 56。本地旧实例按 9.1 的已有实查记录引用。核对 014 的文档类型、003 的评审退出条件、005 的实际分工、213 的有权直接办理和 M11–M14 结算合同。普通更正的反例从现行 215 业务规则、216 录用报价合同、编辑页和服务端保存条件定位。[Oracle 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [Image 56](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/index.html) · [本地 9.1 原件](320-mainland-payroll-review.md#native) · [215 个人核定](../specs/m09/215-assignment-base-pay.md) · [216 录用报价](../specs/m09/216-assignment-base-pay-contract.md#accepted-offer)

## 2 三轮独立评审与整改

| 轮次及受评提交 | 首次发现与影响 | 修订及独立复核 | 连续无重大 |
| --- | --- | --- | --- |
| 一 · `80122ac6996383ad1fdc46557ccb196a8d1f889e` | 重大 2。将对外付款授权统归 M14，工资出纳可能越过税款等机构结算权限。只审新增要求，会遗下普通定薪更正缺少缘由便无法保存的现有页面及服务端检查。普通 2。未区分原厂能力、可配置项、样本选值及客户自定义，单一案例也可能漏记跨域对象、单位或日期。 | `79fc7b9e` 独立复核四项关闭。M11、M12、M13 分别持税、参缴、福利供应商结算授权，工资出纳无税款权限时新增缴税指令零。批 1 已承接普通更正空缘由可保存并查回原修订，录用异价沿 216。按 TERM DED 样本与原厂可配置项分别取证。个人应缴、工资采用与机构实缴即使同为 800 元也各查原号，只封存工资时机构新增实缴为零。 | 0 |
| 二 · `79fc7b9e6f96668899baf719f561850455381e83` | 重大 0，普通 0。重新推演十批和 A–F 的文档与交接、A/B 互斥、D 联合规格、工资与机构授权、年报只读展示及线下已付防重。核 003 两阶段评审、014 文档类型与 Oracle 当前版本。 | 同一原件、规则和评审记录可跨分支引用，每份文档各有可定位的本批条款。B 获派任务后建立并评审两份文档，然后做容量实测。 | 1 |
| 三 · `79fc7b9e6f96668899baf719f561850455381e83` | 重大 0，普通 0。重新推演 B 的批 2 工资输入负载，25.50 × 22 为 561 元，重送同一来源仍只计一次。再查批 7 的 800 元机构款，300 实付、500 未知，M12 只核销已确认部分，重复回盘新增资金为零。 | 复核不同用途的付款权、险金报表不证明实付、B 实际接单和两份规格的分工，以及已有/最新条款、技术入口、审阅版本和普通更正的现行必填。达到方案退出条件。 | 2 |

## 3 结论及可查的边界

补充方案三轮首次合计重大 2 项、普通 2 项，全部修复并独立复核。最后连续两轮无重大。320 第 6 节及其在 321 的实施条款通过方案评审。路线图新增业务仍登记为待启动。各分支在所在批次建立或修订本批的两份实际规格，再按各自受评对象验证产品与适用渠道。

在最终受评提交运行 `make docs`，230 项脚本测试及仓库结构检查通过。逐行核十批业务和分工表、每批六个分支栏、217 个唯一来源 ID 对应 20 组主批、两篇正文的仓内章节链接及实际的两类规格。相对主线基线的 `git diff --check` 通过。最终受评提交的 320、321 正文 SHA-256 前缀分别为 `5d4fabfeabdf` 与 `101f959d5add`。

这次对普通误录更正的判断定位到当前页面和 Go 源码，移除既有必填及验证历史由批 1 承接。本轮沿用既有本机 PeopleSoft 记录，未重新执行工资运行或发起付款。[既有编辑页](https://github.com/jacksonlee411/CHNHCM-P/blob/5c81caa4df234f3f01323e384578cc222467c49c/apps/web/src/features/compensation/BasePayEditor.tsx#L490-L496) · [既有保存条件](https://github.com/jacksonlee411/CHNHCM-P/blob/5c81caa4df234f3f01323e384578cc222467c49c/internal/contexts/compensation/infra/postgres/award_write.go#L109-L111)
