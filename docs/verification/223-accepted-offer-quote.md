# CHNHCM-223 接受报价与入职原件提供方验收

## 1 构建与样本

E 在 `7472a593` 上实现迁移 00112，提供方产品提交为 `f795a7190e80e4f129e7a52086c37a66552ce2a7`。M05 保存发出时约定的金额、币种与频率，M04 保存建立该任职时采用的交接，两域由调用方的同一事务读取。A 已完成 E、C 两份 V3 方案的三轮独评，D 授权两端实施。[分工与评审结论](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7500782895) · [M04 合同](../specs/m04/403-hire-technical-contract.md#hire-offer-for-pay) · [M05 合同](../architecture/target/modules/m05.md)

2026-12-08，E 在隔离 PostgreSQL 18.6 通过应用接口建人、发出报价、改期和重新接受。下表是同一合成人 `90254f7b-e07e-437c-b83b-c5e6612a9252`、同一份录用 `b67a5354-4703-4aec-bd1d-e6ef1dec2d97` 的两次实际交接。两次报价都是 `4800.00 CNY MONTH`。[实库用例](../../internal/bootstrap/offer_hire_integration_test.go)

| 原件 | 第一次入职 | 撤销后再次入职 |
| --- | --- | --- |
| 任职 | `574dd601-9b79-4afd-b60d-8d3f559f06e3` | `159e715a-6de7-45d0-a30e-49b133e4633e` |
| 登记接受的修订 | `26928111-73f6-4103-b51b-e7b8ab939062` | `33e50c2d-70ae-401c-b17e-091685c7a908` |
| 转入职采用的版本 | `a193cbb6-23d5-41f8-893c-9cf76832d307` | `33e50c2d-70ae-401c-b17e-091685c7a908` |
| 入职办理 | `12ea00a9-0ac4-471c-8e12-7af09724b256` | `a78918f6-9423-43ab-940c-03bb544458ef` |
| 入职初始修订 | `c55157de-bbc0-43d9-a97d-255aaf73a0c6` | `95c4e960-e086-4919-a306-c7ea9740fcdd` |

第一次接受后释放、恢复过预留。原任职在撤销前、撤销后、再次入职后三次都回到同一接受版。混用新办理与旧交接返回 409，错人返回 404。直接入职的建立原件返回空来源，实际从无报价录用办理的任职返回其准确接受版及空报价。首轮试验把第二次接受日期放在岗位暂停期间，实际收到 `409 POSITION_PAUSED`。按岗位已恢复的到岗日重新办理成功。[两种免预留安排及历史查回](../../internal/bootstrap/offer_hire_integration_test.go)

## 2 正常菜单与现权

管理员从「人员 → 选定人员 → 招聘录用」发出 4,800.00 元人民币月薪录用，登记接受，经「按录用办理入职」回到同一人员的任职。在 1440×900 和原生 200% 走发出、取消接受草稿、登记接受、查看准确历史版、转入职及未来撤销。一次性 Web 48211、API 46589、DB 47629 首跑通过。固定产品提交在 Web 44675、API 45153、DB 45367 重跑，企业前置 5 项、相关业务 5 项全部通过，约 2 分 30 秒。两套实例均已回收。[正常菜单与两视口](../../tests/e2e/first-hire.spec.ts)

| 只改变一个条件 | 预期与实得 |
| --- | --- |
| 一般录用及所选人员读权有效，单撤 `read_quote` | 原录用、业务日期及状态可读。列表、详情、准确历史版和历史项省略报价及依据；专用报价读取返回 403，返回对象为空。 |
| 对同一合成人复授 `read_quote` | 同一接受版恢复原报价与「候选人本人已签收接受」原文。 |
| 字段权在事务内到期 | 读取时有效，事务结束前失效，X03 的最终校验返回 403。 |
| 保留字段权，撤一般录用读权 | M04 原有任职可读，原招聘链接隐藏，直接访问原录用交接返回 403。 |
| 不完整报价、负数、指数金额或非法币种 | 发出返回 400，录用修订与成功回执各增 0。 |

隔离夹具以 `access.offer_grant` 保存独立授权。为已有一般读权的合成主体按实例及人员增一笔 `read_quote`，保留其 `grant_id`。撤权只删除这一笔，复授后重读原书签。新开发登记员的授权只在首次初始化写入；升级、重启或重放保留已有授权和已撤权结果。[单项授撤及复读](../../tests/e2e/first-hire.spec.ts) · [限时授权与事务](../../internal/bootstrap/accepted_quote_integration_test.go)

## 3 升级与交付范围

A 的实施后第 1 轮要求分开核对三项拒绝。E 在测试库固定第一笔交接的人员、任职、录用号、交接版及入职办理，只换第二笔入职的真实修订，M05 返回 409 和空报价原件。另在两个独立的可回滚事务里依次遮住唯一一笔 M04、M05 交接。仅 M04 缺件时，M04 返回 409 和空来源；仅 M05 缺件时，M04 四键仍准确，M05 返回 409 和空报价原件。两个事务回滚后原件均可正常取回。[独立反例](../../internal/bootstrap/accepted_quote_integration_test.go) · [首轮要求](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7501528114)

首轮的重大项发生在另一笔未来入职。E 在 Web 46249 从录用 `14762384-ff81-4cf6-9a92-9accec8ecb7f` 的接受版转入职，原办理为 `8ca42402-0f63-4f3a-9848-aa6df1cf9328`。经「查看入职任职 → 新增记录 → 补录实际职级」保存后，回原办理撤销，实得 409 `HIRE_DEPENDENCIES`。后补职级形成独立办理，阻止同一未来任职撤销。该问题影响已有工资原件的撤销后复读和首次定薪的拒绝反例。第二个独立实例 Web 47577、API 47909、DB 47291 重现同一结果。对该补录原件请求专用撤销得 409 `ASSIGNMENT_CHANGED`，通用删除得 409 `GRADE_OPERATION`。D 核定可在首笔入职选职级，新增条款由 A 分轮补评。[E 的菜单实测](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7501699732) · [D 核定范围](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7501796234)

从 00089 原件升级至完整 00111，再重复升级及初始化至 00112。原发出及改期条款、预留段、旧一般录用读权均保留；已有登记员新获报价读权数量为 0。旧接受版继续保留空报价。当前账本与实际具名列、约束相互校验。提供方的四项实库业务及升级用例和存储准入用例均通过。[原账本升级](../../internal/bootstrap/recruiting_columns_integration_test.go) · [存储准入](../../internal/bootstrap/t07_storage_admission_integration_test.go)

C 在 00113 中接入两只公开口，已在一次性库用真实 HTTP 从 4,800 元月薪报价办理到 5,000 元核定、200 元差额确认和 2,500 元工资原行。C 的人员任职、核定和工资使用另一组原号，正式联验在包含提供方的主线上执行。C 在 4380 原书签复读到既有 5,000 元核定和 2,500 元工资。[C 首组工资行与原址实读](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7501574539)

原 #100 的 E 环境 `issue-100-e-chain` 已在该次验收后回收。[C 的 4380 对照](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7499449846) · [E 的 #100 原件](https://github.com/jacksonlee411/CHNHCM-P/issues/100#issuecomment-7485624612)

## 4 独立评审原件

A 在方案首轮提出 1 项重大、2 项普通，第二轮提出 1 项普通，第三轮无新增。4 项均已复核销项，D 据此采纳两端 V3。实施后首轮审 `f795a719`，A 提出含职级入职撤销和单侧交接拒绝两项。D 认可一次性夹具单独授撤报价字段权，由经办人、查询者在真实产品重读原书签。[首轮整改复核](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7500305592) · [第二轮整改复核](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7500637060) · [第三轮方案通过](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7500653150) · [实施后首轮](https://github.com/jacksonlee411/CHNHCM-P/issues/105#issuecomment-7501528114)

223 前次待遇及预算条款的审阅见[224 工资核心定案](224-payroll-core-decisions.md)。403 前次办理记录投影的审阅见[219 人事变更日志实施验证](219-personnel-change-log-implementation.md)。
