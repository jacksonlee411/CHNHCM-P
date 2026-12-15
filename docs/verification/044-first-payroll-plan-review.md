# 首薪准备与资格覆盖方案独立评审

[主单 #184](https://github.com/jacksonlee411/CHNHCM-P/issues/184) · [044 业务](../specs/m10/044-first-payroll-preparation.md) · [045 技术](../specs/m10/045-first-payroll-contract.md) · [登记](../governance/registry.json)

## 1 范围和分工

2026-12-15，A 以 `b94f377056dec791f7138b417f20d384c7f0a2e6` 为基线。独立项目评审代理 a184_review 未参与方案编写、实施或整改。按 [003](../adr/003-implementation-stages.md#independent-review-rounds) 对第二批整版重新判断，单独复核整改不计轮。沿用 [322 首次办理](../specs/m10/322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance)、[E 首聘](321-m04-first-hire-bootstrap-review.md) 与既有 [042](../specs/m10/042-single-input-and-correction-rules.md)、[043](../specs/m10/043-single-input-workbench-contract.md) 范围。

## 2 首轮问题与定向复核

首版 `3867fb32fa6035ee79e1d53ea5f4b44f9d798c00` 发现重大 1 项、普通 4 项。修订版 `a49b011c8ac8dce570719b1af38000f449007a25` 逐项独立复核关闭。[首轮回报](https://github.com/jacksonlee411/CHNHCM-P/issues/184#issuecomment-7718580807)。本轮连续无重大计数为 0。

| 等级与位置 | 触发条件和影响 | 复核依据与结论 |
| --- | --- | --- |
| 重大，044 §3、045 §2 | 登记四月 T、五月 H，再删除四月。按上一登记会误开 H，另一查询人无法凭本人回执定位被删 T。 | [C 回件](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7718520958)明确变更日志、操作者、时刻和 sourceRevision。核删除、更正、重建、跨人、单撤原件读权和丢包恢复，分别按现权返回两种修订。 |
| 普通，045 §2 | 只看 allowed 会提供不能保存的原值。首建默认日无有效组时可能无法改日。 | 按[获准值](https://github.com/jacksonlee411/CHNHCM-P/issues/158#issuecomment-7718430602)及独立删除许可办理，默认只取一次，仍能换日。 |
| 普通，045 §1 | 两天命中同一条国家资料，撤历史读不会触发跨记录拒绝。列表没有记录修订。 | 按[引用记录](../../internal/contexts/organization/application/country/reference.go)分开同记录与跨记录，详情核修订，异记录另列 Go 用例。 |
| 普通，044 §2、045 §1 | 到岗早于客户首聘规则会阻断主例。 | 对齐 [401](../specs/m04/401-direct-hire-requirements.md) 联验当天和另人未来到岗，核三种政策的来源及起日。 |
| 普通，044 §1 | 对标未说明新版核查日和 P01 选值。 | 补记 9.2 Image 56 核对日及[本地 P01](../specs/m10/229-payroll-rules-and-once-input.md)的关闭原值。未据此认定有保存或计算实证。 |

## 3 第二轮及复核

第二轮重新从基线审查 `a49b011c` 的两份规格及登记，对照 [F 的 520 §7](https://github.com/jacksonlee411/CHNHCM-P/blob/11686d7f/docs/specs/x03/520-payroll-input-access-contract.md#x03-first-implementation) 和规则、组月保存、试算原件。重大 0 项、普通 3 项，连续无重大 1 轮。修订版 `768d39c3f0c418389ea11ee76d38165ed5b8c891` 逐项独立复核关闭。

1. 045 §3 明确日历删除也须保留本人请求号。删除成功丢包先查回执，原内容用同键重试，重建使用删除头并保留旧排除。
2. 044 §4、045 §4 修正[日历依据](../specs/m10/221-award-delivery-adoption.md#pay-groups)，固定实际资格为基本工资、份额 100%、同一覆盖。无行原因与试算原件分别核，不能从摘要或最新开关倒推当时的设置修订。
3. 044 登记列齐用人、薪资责任和仅具付款用途的反例。

## 4 第三轮和结论

第三轮从同一基线重新核 `768d39c3` 整版，重大 0 项、普通 0 项。按角色核国家固定包、三项主体用途、根部门、职务与职级跨段、首聘和定薪交接。两处菜单核首次改日、有效版与登记头、跨人日志、丢包、组月切换、跨段受限项和迟到响应。按 Go 判定与页面可见字段分别推演三次试算 8,000、8,300、8,000 元。

第二、三轮连续无重大，8 项发现均经独立复核关闭，方案通过。本次未运行实际业务、浏览器或工资试算。实施交付另从第一轮独立评审，分别记录接口、普通菜单双档与最终联验。
