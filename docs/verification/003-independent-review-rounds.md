# CHNHCM-003 计划方案与实施后独立评审规范验证

本次治理交付由 D 的「评估各分支并行任务」会话编写和整改。「落实 D 分支统筹与环境交接」是另一独立会话，只读审阅本次方案与候选，负责把要求接入 D 现有派工。[任务及 V1 方案](https://github.com/jacksonlee411/CHNHCM-P/issues/108) · [文档登记表](../governance/registry.json)

## 1 基线与范围

2026-12-08，从 `main` 的 `b71c81838a82f2acbbf646885dd97f38f09bd193` 建 D 交付分支 `delivery/independent-review-d`。交付范围为 003 长期条款、005 派工与合并、014 文档审阅、根约定、评审技能、计划和验证模板，以及本次报告和登记。功能代码和运行环境无改动。[003 权威条款](../adr/003-implementation-stages.md#independent-review-rounds)

## 2 方案评审

V1 为工单送审正文，UTF-8 正文 SHA-256 为 `301bb2084126e15135d4cead004b5c173ad6a3792edd2e0e7756b3984bafdb85`。V2 由 V1 和修订评论构成，修订评论正文 SHA-256 为 `75b8aa346b82b93c029c1cf73bb74e7e990f41a39b6acd78b8337ac830b79102`。下表各轮均由 D 原定时会话独立完成。

| 轮次与版本 | 核查范围与首次发现 | 整改与独立复核 | 闭合时连续无重大轮数 |
| --- | --- | --- | --- |
| 1 · V1 | 追查编号文档的评审登记，发现普通问题 1 项。`review.evidence` 的仓内文件路径和 GitHub 逐轮原件的关系不明确。重大 0。[首次意见](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499457277) | V2 明确仓内报告按阶段、轮次、版本索引原件。评审者用登记检查器验证仓内路径成功、直接填 URL 失败，确认销项。[修订](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499468633) · [复核](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499502512) | 1，未结 0 |
| 2 · V2 | 独立推演八种计数和退出情形，含第三轮发现重大、普通问题未复核及实施阶段另行计数。重大 0，普通 0。[逐项评审](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499510793) | 无发现 | 2，未结 0，继续第三轮 |
| 3 · V2 | 核对评审者独立性、并行会审、最终候选及七个使用入口，并以在办工单检验适用范围。重大 0，普通 0。[评审及阶段结论](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499528861) | 无发现 | 3，未结 0，方案通过 |

## 3 实施后评审

下表各轮均由 D 原定时会话在独立检出中完成。最初候选为 `888f05f37915c8a27676a888e4f2c421b8e6ff03`，首轮整改候选为 `99815584d89148597ad6a74979b9d82a87b86c34`。[固定候选及送审范围](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499586928)

| 轮次与版本 | 核查范围与首次发现 | 整改与独立复核 | 闭合时连续无重大轮数 |
| --- | --- | --- | --- |
| 1 · `888f05f3` | 从派工入口走查，独立运行文档检查，发现 005 的「开工前」可能将方案采纳条件误用于起草前。重大 0，普通 1。[首次意见](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499662825) | `99815584` 明确起草、交付方案和据方案开始实施的时点。评审者以 #107、#105 独立复核，原项销清。[修订](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499671942) · [复核](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499683614) | 1，未结 0 |
| 2 · `99815584` | 从验证模板回查 003、014 和计划模板，用 #107 的真实首次发现及整改版本重算连续轮数，并推演第三轮发现重大、普通项未复核及两阶段重置。重大 0，普通 0。[逐轮原件](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499695290) | 无发现 | 2，未结 0，继续第三轮 |
| 3 · `99815584` | 对最终候选完整差异复查六个入口、三份编号登记、目录、根约定字节数和在办派工，独立通过文档及差异检查并复核 CI 选测范围。重大 0，普通 0。[评审及阶段结论](https://github.com/jacksonlee411/CHNHCM-P/issues/108#issuecomment-7499708233) | 无发现 | 3，未结 0，实施后评审通过 |

## 4 适用检查与接续

规范最终受评提交为 `99815584d89148597ad6a74979b9d82a87b86c34`，Git 树为 `3fdf5f92fca05ac181e30a4ba4ebf7850f2f5f13`。在干净检出上，评审者独立通过全范围差异检查和 `make docs`。编写方在两个送审提交分别运行 `make ci-ready`，两次均以 docs 范围通过。评审通过后，定稿补录本报告、登记及生成目录。

起点的 `make docs` 通过 227 项治理回归，检查 700 份 Markdown。送审前在交付工作树再次运行，227 项通过，检查 701 份 Markdown、19,788 个仓内链接、53 张目标图及 233 项保留资产。`git diff --check` 通过。

从根约定、评审技能、005、014 和两份模板逐一解析到同一个 003 锚点。三篇编号文档的 `review.evidence` 均指向本报告。根约定从 8,149 字节变为 8,189 字节，在 8,192 字节限额内。`make ci-preview` 对 10 个改动文件选中 docs，DB/API 和浏览器分片均为 0。此次纯治理修订的验证对象是条款、模板、登记和派工入口。

D 已在派工原单区分当前阶段。报价链及目录登记分别评方案与实施结果，工资组权限本次仅交方案，容量复验沿用原排期，后续新方案或整改交付在到达相应阶段时评审。[D 总单](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7499349974) · [容量复验](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7499411011) · [报价链](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7499407887) · [目录登记](https://github.com/jacksonlee411/CHNHCM-P/issues/106#issuecomment-7499409121) · [工资组权限](https://github.com/jacksonlee411/CHNHCM-P/issues/107#issuecomment-7499410126)
