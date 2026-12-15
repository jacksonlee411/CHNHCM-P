# 321 第三批联合规格独立评审

## 1 对象与版本

[开工转达](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7738338547)后，D 从 main `08003ea66984a0b93be3ef13b5a2e5ccec6af76e` 交 [324 业务规则](../specs/m10/324-regular-net-pay-joint-scenarios.md)与 [325 技术规格](../specs/m10/325-regular-net-pay-integration-contract.md)。[首件](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738876668)给出独立预期。[切换](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738951627)及[补项](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739185189)确定七个可判断的结果。B 按 #201 独立评容量。沿用 [F 已采纳的设计](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747)，未换算其评审轮次。

2026-12-15，独立评审者 joint_review 未参与起草、实施或整改。按 [003 §4.4.2](../adr/003-implementation-stages.md#payroll-review-scope) 逐轮从各范围前次版本追到本轮候选，复核不加轮。第一轮 `2e6b95cd`，第二轮 `a9fb7734`，第三轮兼整版 `c5155fee42f779d75b5651d046377301c12e8339`。三轮均未发现重大问题，第一轮后纳入[首授同因](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739276267)及[用途校验和渠道撤回](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739360907)，七项均按修订后的结论累计，连续数依次为 0、1、2。

## 2 方案独立判断

| 范围 | 第一轮 | 第二轮 | 第三轮 |
| --- | --- | --- | --- |
| 主体目录 | 无账户、仅雇主、非雇主有用途及同号双用途 | 授予单日与办理全段、首户配置 | 历史日有效、今天无效，使用中换版 |
| 授撤 | 仅 G1 的反推、撤动作与撤读、两种提交次序 | 根管理三种必要与无关版本锁、代理、错人 | 全员错人、必要版本停用、旧按岗入口 |
| 义务 | 双岗、未缴、乙每月个人 1,147 至 1,153.30 元 | R08 实扣与 R08A 结转，旧汇总与原明细 | 反向不冲原分配，两月差 1,260 和 3,084 分，甲零差 |
| 税 | 三笔累计税 664.50、1,068、1,240 元，乙末额 684.72 元 | 仅换岗与换主体、换证、倒序与跨年 | 边界档率、补扣、追加差 112、乙月税 175.59、回执异日 |
| 工资 | 新旧候选、无行、单发、福利及滚动累计 | 同次 247 分、分次 248 分，福利仅正式扣一次 | 改前件及冒名单发拒绝，工资期初重送 |
| 联合 | 毛薪首办与适期净薪分开、回滚、追加仅付 182,800 分 | 到账 100 追收 40 最多再撤 60，反序相同，隔代撤回及成本失效 | M15 缺凭证、未回执及已回执，故障重试，原号和三笔 3,792,100 分 |
| 页面 | 四态、撤权、双档及原行 | 单账户、切期迟包、断联只读查回 | 键盘返回、撤读清屏、跨岗失焦和受限链接 |

首轮四项普通。① 将仅供 X03 的目录和办理校验分开，补 T1、T2 参缴用途。② 参缴明细原版改指 OriginalQuote。④ 修正原用途可能拆分取整组的歧义。这三项在 `51cf0a34` 独立核销。③ 来源失效后的新增成本办理首次复核仍缺，在 `3d343967` 补执行先后及原对账，`a9fb7734` 补撤回与追收的余额上限，独立复核关闭。第二轮一项普通，主体配置不得夹带人员，个人类即使全员仍核实际人员，`c5155fee` 核销。同版核对以工资结果号分清同版义务的两次采用，旧权不读新账。第三轮从交付起点复核五个提交、四件差异、16 个来源、七条规则、登记与引用，未见新问题。[D 核收](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739472826)。

## 3 证据限制

X1 的[实机记录](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739320886)核到历史明细、年累计及结果关键字，未见已保存的有效个人参缴行。原提取件按 134 留在原机。P53 原稿比对由 [F 在原机执行](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739035384)。D 的文档检查首败为标题引用原规则编号触发定义锚点检查，改作正文引用后通过。一次本地预检期间候选变化，结果作废，按最终候选重验。D 的文档实施后复核、最终提交及主线检查由 [#197](https://github.com/jacksonlee411/CHNHCM-P/issues/197) 续记。本报告只采纳两份联合方案。未据此认定产品、原址、容量或真实支付通过。
