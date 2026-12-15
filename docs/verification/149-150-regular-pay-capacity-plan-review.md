# 149、150 多期累计与参缴容量方案独立评审

## 1 受评对象与责任

2026-12-15，北京时间。Vivobook B 在独立交付树从 [已验基线 08003ea6](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/49551641921)接 [#201](https://github.com/jacksonlee411/CHNHCM-P/issues/201)。[首件](https://github.com/jacksonlee411/CHNHCM-P/issues/201#issuecomment-7739178464)是拟定分母。[D 指定的范围](https://github.com/jacksonlee411/CHNHCM-P/issues/201#issuecomment-7739321833)按 [003 §4.4.2](../adr/003-implementation-stages.md#payroll-review-scope)分别计数。独立评审代理 independent_review 未参与编写、实施或整改。逐轮只读核对 [149 §§2–5](../specs/m10/149-regular-pay-capacity-rules.md)和 [150 §§1–5](../specs/m10/150-regular-pay-capacity-design.md)、登记及目录。沿用 [D 采纳的 521–523](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747)，本支方案另起首轮。

## 2 首轮与独立核销

受评 3dd2be8acf3e1c43726f12883cd20d281513bb10。逐人税额与净薪合计 36,275,800 元的勾稽、换主体差 112 元、双账户五项、工伤零、单位 6,140,000 元、乙调基、2,100 发放和 2,150 封存尝试及 4,100 到账增量原行分别推演。重大 0、普通 3。修订 349ec738b0a852f77cc9ab64de385213252d7391 经原评审者分项复核关闭。三范围各连续无重大 1 轮。

| 原位置与影响 | 整改和独立复核 |
| --- | --- |
| 150 第 22、37 行。多期及联合主流程等待确认，可能漏掉齐证未确认时服务端错误放行 | 主动尝试续封，核三域和支付零增。确认后仅一份追加 |
| 149 第 56 行、150 第 34、37 行。联合重送未区分经办主体与领薪人，同号可能误判 | 固定原经办者、原动作和载荷。撤动作后原人重送，另由获权者核零增 |
| 150 第 41、43、47 行。共用计时未划开停发和交还，跨窗计时失真 | 停发、在途、截账、交还分开。保留未决删失，续窗按号解疑，两窗分别统计 |

## 3 第二轮与独立核销

从 3dd2be8a 追至 349ec738。复核之外另判工资期初六个月后年净 76,360 元与两月滚动不变，仅养老有据未缴时七月税 427.50 元及未知证明待核，R08 后撤 R07 对追加的阻断与事件重放。对读 [9.1 补证](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739320886)、[M14 撤回及实际归属](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739360907)、[E 证明状态](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739188633)。重大 0、普通 2。修订 e25f1b7920b6582258e33412353a8ca98f793bad，原评审者独立复核两项均已关闭。三范围各连续无重大 2 轮。

| 原位置与影响 | 整改和独立复核 |
| --- | --- |
| 150 第 34 行。联合重送只排除原动作命中，可能错误接受跨动作复用 | 同一主体把 prepare 成功号用于 confirm 必须 409，保留原候选和回执，封存、承诺、实扣及累计零增 |
| 150 第 39 行。三范围共用的换主体拒绝过宽，误伤合法新稿 | 区分旧稿或缺权拒绝、T2 重建前置成功、独立获权人办理独立目标成功 |

## 4 第三轮与整版确认

从 349ec738 追至 e25f1b79，对 08003ea6 起的全差重新判断 T1/T2 首笔同税但追加不同、跨期撤回阻断、原号竞争、在途截账及两域义务与扣收交接。重大 0、普通 2。既有 521–523 的样本条件未变，最新跨域交接按下表补核。

| 原位置与影响 | 整改 |
| --- | --- |
| 150 第 13、20–23 行。参缴及联合的 R08 和 R08A 可共用义务版，仅按义务查不出各次采用 | 依 [E 补充](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739387619)及 [F 确认](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7739418586)按结果取当次与结转，锁后重验，阻断旧权读取 |
| 149 第 50 行。累计及参缴的仅养老未缴与 [E 全项未缴](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7739445241)容易混用 | 分副本核税 427.50 和 450 元，个人实扣同为 1,550 元，证明未知另列待核 |

独立评审者在 e8a8bddfbf25152e4d767719d740b82d37c16945（树 2cb065a94128abfe855eac30152f1b641f87c4aa）核销第三轮两项。核 R08 的 155,000 分与追加零分及前分配，复算两例净额 18,022.50 和 18,000 元。以同一候选重查 08003ea6 以来两稿、登记、目录及三范围，整版通过。三范围各完成 3 轮，连续无重大分别为 3、3、3。七项普通全闭。各次定向复核和整版确认不另计轮。[提交 D 核收的原稿和逐轮摘要](https://github.com/jacksonlee411/CHNHCM-P/issues/201#issuecomment-7739519037)

## 5 未覆盖项

本次只评方案。未准备数据或测量脚本，未实测业务入口、容量、浏览器或验收环境。[批二旧窗](147-148-payroll-bulk-input-verification.md)只供方法对照。具体边界、实际交接和独占排窗在原单另记。后续若有实施，实施后评审从第一轮起算，受影响的实质变更按 003 复评。
