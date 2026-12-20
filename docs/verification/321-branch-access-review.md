# CHNHCM-321 跨分支交付和工资权限接入核查

## 1 改动及边界

用户采纳 2026 年 12 月 20 日前三批复盘第 8 至 15 节。以 `main@6fd211d240ee32a41e5685efd8e96121e158aadb` 为基线，D 在 X1 Carbon 核对[项目入口](../../AGENTS.md)、[005 第 2.1、6 节](../governance/005-branches-and-documents.md#parallel-delivery)、[321 第 4、4.3.1 节](../plans/321-mainland-payroll-peoplesoft-roadmap.md#batch3-payroll-selection)、[派工模板](../templates/payroll-delivery.md)、登记与目录。旧版分工及首薪安排见[前次评审](321-payroll-delivery-plan-review.md)，常设委托见[005 核查](005-standing-delegation.md)。本次不变更域合同、长期分工、业务程序、授权记录、环境或正式容量条件。

复盘报告及证据表保留在仓外，SHA-256 前 12 位分别为 `620fbfdaffde`、`f2168d73daea`。以下依据可独立查回。

| 原始观察 | 本次如何核对 |
| --- | --- |
| [五月甲乙整页失败](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7878555468)和[另一组权限下的六次请求](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7883658488) | 将没有乙任职查阅权与仅缺乙累计查阅权分列。不得从后者推出前者修复或正式容量达标 |
| [已用查阅权中断一秒](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7883631989) | 分开检查第一次被拒、已用权失效、无缝接替和独立完整许可。核[授权接入分工](../governance/005-branches-and-documents.md#access-delivery)及实际入口的终检要求 |
| [工资四项](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7872374339)和[联合六项](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7872843763) | 续用每项原轮和同因记录，整改复核不加轮。治理评审不计入业务轮次 |
| [D 的共同派工](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7888327444)和[总单](https://github.com/jacksonlee411/CHNHCM-P/issues/197) | 按 Git 对象查主线至 00135，C 的 f8307f9a 有 00139 而缺 00135，F 的 b12b99df 有 00135 至 00140。两支 00139 内容相同，授权实现有差异。记录实用迁移及组合树，不能以末号认定一致 |

## 2 方案独立评审

本次按[003 第 4.4 节](../adr/003-implementation-stages.md#independent-review-rounds)核一项治理交付的整版。D 编写，独立评审代理 `independent_review` 未参与编写、实施或整改。两阶段分开计数。下列方案版本按文本 SHA-256 前 12 位标识。

| 轮次与版本 | 重新核查的条款和结果 | 重大 | 普通 | 连续无重大 |
| --- | --- | --- | --- | --- |
| 1 · d609fc5b2b2a | 对照 003、005、014、034、035、321、324、325 查分工、接入及交易。原稿“七月、后续三笔”可能被读成四笔。D 改为七月、八月及追加共三笔。独立复核 e214e8e0e15b 对照 324 的 R07、R08、R08A，18,046.50＋18,046.50＋1,828＝37,921 元。换主体另核。问题关闭 | 0 | 1 | 1 |
| 2 · e214e8e0e15b | 重查派工、模板、对标、权限、容量及验收。前支未明还不能接用，未实接不移交写权。末人可见、缺件与无权、已用权中断分别可判。功能与正式计时分列 | 0 | 0 | 2 |
| 3 · e214e8e0e15b | 重查整版，推演临时改动、换基线、三域写入失败、支付原件缺失、撤读后旧页及未知提交。禁止拼接证据和重办未决申请。无待改问题，D 采纳 | 0 | 0 | 3 |

## 3 实施后核查范围

从项目入口按 005 找唯一修改方和例外，按 321 及模板推演两人选取、首次净薪和后续办理。核登记、增量、篇幅、链接及选测范围。跨域产品变更仍由对应合同维护者参与评审。未在本次执行工资业务、数据库验收、浏览器或容量测试。
