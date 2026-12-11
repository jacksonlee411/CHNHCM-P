# CHNHCM-224 薪酬与工资原型修订复验

同一家公司可以有多套发薪安排。按此次指定的 PeopleSoft、SAP 做法，设计已将工资组、生效日及归组依据落实到每份任职。原型可解释同一人的两岗为什么会在两天发薪，也可沿同一笔奖金、同一笔工资更正或同一张回单追到结果。工资组、待遇约定及奖金发薪任职由相应经办人按有效记录维护。[同公司发薪分组](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-pay-groups) · [标准功能与日常办理](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-configuration) · [年度奖金方案设置](../archive/specs/m09/224-compensation-payroll-prototypes.md#bonus-settings) · [离线图册](../archive/assets/experience/224-payroll/index.html) · [完整 PDF](../archive/assets/experience/224-payroll/payroll-atlas.pdf)

## 1 受评版本与决定

2026-12-01 在固定工作树 `wt-dev-c` 对 `b37ab5f1dc0a4b141a93ddd137be77fb49f4f2f6` 的 181 张原型办理整改。工作区在开始时已有上轮七批评审、4380 只读证据、控件记录、独立算例和登记修改。原评审的失败结果按当时版本保留。上一版各图可从该提交的同路径取回，逐图摘要另存于上轮 A–G 的最终记录。[七批原评审](224-payroll-business-review.md) · [181 张受评稿与原始证据](224-payroll-prototype-rounds.md) · [文档登记](../governance/registry.json)

PeopleSoft 允许一个支付实体下设多个工资组，每本日历对应一个组。SAP 按共同的核算周期、发薪时间组织工资核算范围，同为月薪也能维护不同支付日。结合本产品已有的实际任职和计薪责任，本版允许多组共用工资定义及部分规则，每份任职从自己的生效日归组，常规试算采用该组在所属期及用途下唯一已发布的日历。能从有效依据唯一确定时可以带入，其余由获权人指定或列待补。若群体确实有不同计算规则，可分别维护工资定义。设计已经按该方向修订。具体哪些员工 10 日或 15 日发薪、节假日如何处理，由工资经办人按企业现行安排维护。[PeopleSoft 官方手册](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpy/htm/hgpy04.htm) · [SAP 发薪范围](https://help.sap.com/docs/help/ddc26b2d9fb24b90a427106fc65bfddc/373ec2531bb9b44ce10000000a174cb4.html) · [SAP 同周期不同支付日](https://help.sap.com/docs/SAP_S4HANA_ON-PREMISE/ff854a903cbf4c10910a5825d787693f/403ec2531bb9b44ce10000000a174cb4.html) · [归组合同](../specs/m10/221-award-delivery-adoption.md#pay-groups)

## 2 七批整改与复验

| 批次 | 原评审发现 | 经办人现在怎样完成，如何查回 | 图数及逐图检查 |
| --- | --- | --- | ---: |
| A 制度与薪标 | 允许组、基准成员和计划推荐次序缺维护入口 | 制度管理员可增删基准成员、为允许组选择法人和部门并保存或取消。七月将乙销售换为丙销售后能预览丙入、乙出，再调整已合格计划的推荐顺序。HR 仍可在获权合格方案中选另一份。[A07](../archive/assets/experience/224-payroll/screens/A07.png) · [A08](../archive/assets/experience/224-payroll/screens/A08.png) · [A23](../archive/assets/experience/224-payroll/screens/A23.png) · [A09](../archive/assets/experience/224-payroll/screens/A09.png) | 23 张，261 项 |
| B 任职定薪与待遇 | 从名录走陈芮的月薪示例时，入口显示另一人 | 名录在当前查询条件下同时列出陈芮和林禾的两份任职。选陈芮 P00032 后，首次定薪保留同一人、同一主岗，月薪 5,000 元在完整期 20 天中覆盖 10 天，试算可核至 2,500 元。[B01](../archive/assets/experience/224-payroll/screens/B01.png) · [B03](../archive/assets/experience/224-payroll/screens/B03.png) · [D06](../archive/assets/experience/224-payroll/screens/D06.png) | 24 张，252 项 |
| C 工资规则与日历 | 同一法人两组时无法确定兼岗的分母和支付日 | 工资配置管理员可建同公司第二组，按任职及生效日选组并留存依据。核算员看到两本日历的分母和支付日。两组均合格但资料待定的兼岗只显示候选，阻断该任职确认。共享项目映射仍由配置菜单或缺口返回入口处理。[C02](../archive/assets/experience/224-payroll/screens/C02.png) · [C03](../archive/assets/experience/224-payroll/screens/C03.png) · [C14](../archive/assets/experience/224-payroll/screens/C14.png) · [C21](../archive/assets/experience/224-payroll/screens/C21.png) · [C25 至 C27 的两组示例](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-pay-groups) | 27 张，295 项 |
| D 核算、追溯与工资单 | 只有总额，逐项依据和目标补发日历不清楚 | 核算员可按基本工资、津贴分别查前后采用的来源和映射修订，选择开放的补发日历并核对余额。发布历史区分旧件和员工当前可见的替代件。一次性奖金的发薪任职从原授予带入。[D14](../archive/assets/experience/224-payroll/screens/D14.png) · [D16](../archive/assets/experience/224-payroll/screens/D16.png) · [D20](../archive/assets/experience/224-payroll/screens/D20.png) · [D29](../archive/assets/experience/224-payroll/screens/D29.png) · [D22](../archive/assets/experience/224-payroll/screens/D22.png) · [D39](../archive/assets/experience/224-payroll/screens/D39.png) | 39 张，425 项 |
| E 调薪与奖金周期 | 缺正常首次授予。M09 和工资两处均可指定发薪任职 | 名单经办人从当日合格的任职中指定。经理办理原分配行预占，奖金经办人确认该行。回执保留授予号和预算占用。发薪任职需要更正时先核对原消费与款项，已发和未发分别有办理入口。[E03](../archive/assets/experience/224-payroll/screens/E03.png) · [E07](../archive/assets/experience/224-payroll/screens/E07.png) · [E23](../archive/assets/experience/224-payroll/screens/E23.png) · [E24](../archive/assets/experience/224-payroll/screens/E24.png) · [E25](../archive/assets/experience/224-payroll/screens/E25.png) · [D05](../archive/assets/experience/224-payroll/screens/D05.png) | 25 张，276 项 |
| F 税务、参缴与福利 | 机构回单未列可核销或可退款的原分配 | 扣缴登记能看到本人及任职的实际主体依据。参缴经办人把实缴余额逐行分到有权办理的义务。机构退款另按原回单、原分配号及尚可退金额登记，取消回原记录。[F01](../archive/assets/experience/224-payroll/screens/F01.png) · [F14](../archive/assets/experience/224-payroll/screens/F14.png) · [F29](../archive/assets/experience/224-payroll/screens/F29.png) | 29 张，304 项 |
| G 付款、人工成本与财务 | 付款原号待查只能记录证据，缺明确已执行、未执行和继续待查的处置 | 支付经办人按银行原指令选择查证结论并记录金额、依据，只处理查明的部分。财务能在开放期核对原凭证的两个费用科目和各自的更正金额。[G06](../archive/assets/experience/224-payroll/screens/G06.png) · [G25](../archive/assets/experience/224-payroll/screens/G25.png) · [G24](../archive/assets/experience/224-payroll/screens/G24.png) | 25 张，267 项 |

## 3 跨页业务结果

| 同一组业务事实 | 独立预期与结果 | 定位 |
| --- | --- | --- |
| 四月原工资期缺共享映射 | 两份 M09 来源分别于 2026-11-30、2027-01-01 生效，四月取数起日是 2027-04-01。历史只读记录中管理员看到两处补配入口、仅查询者看到零处。两份来源指向同一稳定组成项。从 C21 查配置覆盖，C23 核对前序和本期，D28 返回原任职再试算。此次复用只读快照并重跑算例 | [角色及原件](data/224-payroll-business-review/4380.json) · [原反例](224-payroll-business-review.md#shared-mapping) · [C23](../archive/assets/experience/224-payroll/screens/C23.png) · [D28](../archive/assets/experience/224-payroll/screens/D28.png) |
| 许澄同公司兼岗于 2027-04-21 生效 | 主岗整月 8,000 元，5 月 10 日发。兼岗按聘用通知 JS-47 归工作日组，2,200 × 8/22 = 800.00 元，5 月 15 日发。若归自然日组为 733.33 元、5 月 10 日发。原例假设周一至五为工作日且无节假日调整。原有多主体的责任分摊仍有独立算例，扣税、参缴各自读实际登记 | [C25](../archive/assets/experience/224-payroll/screens/C25.png) · [C26](../archive/assets/experience/224-payroll/screens/C26.png) · [C27](../archive/assets/experience/224-payroll/screens/C27.png) · [F28 原实扣](../archive/assets/experience/224-payroll/screens/F28.png) |
| 同一四月结果 RT-015 连续更正，原期已经封存 | 10,000 → 10,500 已确认时，最终 10,300 的本次差额为 −200。如中间值仅待办，直接确认 10,300 的差额为 +300。再把基本工资 8,000 调为 8,200、津贴 2,300 调为 2,100，在本例两项税费均为零，员工仅换领 10,300 元的替代单，新增付款 0。五月开放期承接原凭证两行 +200 和 −200，四月关账记录可回查 | [D14](../archive/assets/experience/224-payroll/screens/D14.png) · [D20](../archive/assets/experience/224-payroll/screens/D20.png) · [D29](../archive/assets/experience/224-payroll/screens/D29.png) · [D39](../archive/assets/experience/224-payroll/screens/D39.png) · [G24](../archive/assets/experience/224-payroll/screens/G24.png) |
| 林禾年度奖金 GR-01，个人封顶 20,000 元 | 可用额度 19,000 元，缺 1,000 元。获准追加 BD-ADD-01 后，经理为原行预占 BD-021，奖金经办人首次确认原行。M09 产生授予 AW-BON-021，工资沿该授予指定的主岗正式消费一次，本例到账 20,000 元。改发薪任职有两个独立变体，尚未消费可按原授予更正，已付先查原消费及到账 | [E08](../archive/assets/experience/224-payroll/screens/E08.png) · [E23](../archive/assets/experience/224-payroll/screens/E23.png) · [E10](../archive/assets/experience/224-payroll/screens/E10.png) · [D21](../archive/assets/experience/224-payroll/screens/D21.png) · [E14](../archive/assets/experience/224-payroll/screens/E14.png) |
| 社保机构退回部分实缴，银行部分回函 | 原实缴 2,500，已分配 2,400，再分 100。退款 200 冲 SI-AL-01，原账户净实缴 2,300。另一笔银行指令 7,000 中已有 5,600 到账。余 1,400 后续查实 800 已执行、400 明确未执行、200 仍未知。只允许对最多 400 元重新核对最新应付与授权 | [F14](../archive/assets/experience/224-payroll/screens/F14.png) · [F29](../archive/assets/experience/224-payroll/screens/F29.png) · [G05](../archive/assets/experience/224-payroll/screens/G05.png) · [G25](../archive/assets/experience/224-payroll/screens/G25.png) |

以上金额和人名为合成样例。十进制复算直接从实际画面源读取金额、业务日期、员工及任职、原单号。桌面另验实际可编辑的候选与角色、禁用动作、可查原件及按键到达。[85 组跨页核对](data/224-payroll-prototype-revision/samples.json) · [四项原反例](data/224-payroll-business-review/check_examples.py)

## 4 设计结论与实施条件

**框架性与业务办理可行性均在明确边界内成立。** A–G 的本轮反例已有相应的责任人、可选范围、输入、阻断和查回去向。相应的目标对象和合同已补入工资组、任职归属、奖金发薪任职的授权及更正。224 进入业务审阅，标准功能可按设计进入相应实施阶段，正式业务签收另行记录。前一版合同审阅及一期产品证据继续按各自基线追查。[总体架构](../architecture/220-compensation-payroll-architecture.md) · [工资组及采用](../specs/m10/221-award-delivery-adoption.md#pay-groups) · [名单及原授予](../specs/m09/222-compensation-cycle-allocation.md) · [合同前版审阅](223-compensation-design-review.md) · [上版七批边界](224-payroll-business-review.md#overall)

| 实施阶段 | 已具备的设计与仍须取得的证据 |
| --- | --- |
| 一期　基本工资 | 月薪、年薪、单日历试算及 4380 工资工作台已有产品验收。共享配置的新菜单、覆盖预查、补好后回原岗仍需在实施候选上走真实保存、取消及返回。[一期试算](223-basic-pay-trial.md) · [工作台](223-payroll-workbench-list.md) |
| 二期　复杂待遇、核算及结算 | 可按已定关系实施。客户启用时，工资经办人维护任职工资组、发薪日历和折算规则，HR 维护个人待遇约定及享受范围。任职、工时、缺勤、税务、参缴业务提供各自已确认的有效记录。核算需验封存并发、重复实扣、旧采用、两种更正分支及员工现权。支付、财务提供可按行核实的银行与总账回执并验重复与部分成功。[二期出口](../plans/223-compensation-payroll-roadmap.md#stage-two) |
| 三期　完整年度奖金 | 按奖金计划维护资格日、服务期折算、绩效、个人上限和预算权限。发薪任职取名单中的有效记录。需在真实系统验证多人争用预算、授予提交中断、跨日历唯一消费及到账。制度尚未启动的离散薪档、自动晋档和跨计划统一津贴按 220 的启动条件办理。[三期出口](../plans/223-compensation-payroll-roadmap.md#stage-three) |

错薪用两组日历和部分期间复算，重复扣收或支付用 F28 的预占、退款原分配与 G25 的未决余额复核，历史覆盖用 D22/D39 原件及五月调整核对。权限从 A09 与 E03 的获权候选、D05 锁定发薪任职、C27 待定归属和员工旧链接核对。重复入账在 G24 按原科目行及后继期核对。同一事实的权威来源分别是 M09 的原奖金授予、M10 的工资归组和采用、M14 的资金回执、M15 的成本凭证。并发、写入次数、渠道终态及跨角色真实授权留待相应产品阶段。[前版六类风险与实施验收责任](224-payroll-business-review.md) · [逐项业务预期](../archive/assets/experience/224-payroll/design/checkpoints.json)

## 5 图面与导出复验

本版修订 24 张原有 PNG，保留 157 张与受评稿相同的 PNG，新增 11 张，共 192 张。另有业务全图、13 条走查路径、24 个合同场景和 51 组对象。新增的 M10 工资组已同步到对象表、术语、概念映射、薪资领域概念图及 M10 模块图。逐图实际渲染核对 2,080 项，通过。独立阅读器读取 194 页 PDF，逐像素比对业务全图及 192 张页面，核对中文标题、页码和来源。离线图册逐张打开，另在 24 个关键视图复核原生 200%。[整册验证摘要](data/224-payroll-prototype-revision/summary.json) · [离线浏览器](data/224-payroll-prototype-revision/gallery.json) · [PDF 逐页](data/224-payroll-prototype-revision/export.json) · [49 个实机组件与逐图来源](data/224-payroll-prototype-revision/sources.json) · [M10 对象图](../architecture/target/diagrams/m10.svg) · [模块图重绘摘要](data/224-payroll-prototype-revision/m10-diagram.json) · [薪资领域概念图](../architecture/target/diagrams/c02-payroll-concepts.svg) · [概念图重绘摘要](data/224-payroll-prototype-revision/c02-payroll-concepts-diagram.json)

七批逐图记录包含 1440×900 原尺寸摘要、角色、业务字段及原生 200% 下键盘到达的复核。视觉复看时将 D22 发布历史统一到 RT-015 的同一对原单、替代单，并对两个版本的行和入口增加三项检查。E23、E25 的页头改为实际办理状态，随后重绘并复验两批和合册导出。分批图和当轮摘要可从逐页索引打开。[阶段缩略图及逐图记录](../archive/specs/m09/224-compensation-payroll-prototypes.md#plates)

HR 复核后，将发薪日与月中折算、津贴随标、兼岗待遇份数及奖金发薪任职归入标准设置和日常维护。年度奖参与、预算不足处理作为奖金计划的两项设置。B09 原录入框仅列“个人固定额”，已补“明确随标”。新增的候选检查首次复现该缺口，修正后 B 批 24 张共 252 项通过，浏览器也可在两项之间切换。图册入口已指向维护说明，桌面原图及 PDF 的摘要与澄清前一致。[设置及经办](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-configuration) · [奖金计划设置](../archive/specs/m09/224-compensation-payroll-prototypes.md#bonus-settings) · [澄清前整册记录](data/224-payroll-prototype-revision/before-hr-clarification/summary.json) · [B09 首次检查](data/224-payroll-prototype-revision/before-hr-clarification/B-options-first.json) · [B 批复验](data/224-payroll-prototype-revision/B-final.json)

文档治理的 205 项检查、仓库结构与链接检查、Go 导入和 SQL 归属边界检查、差异空白检查均通过。复验命令在仓根执行。按相同方式将阶段字母替换为 A 至 G 可核对各批。PDF 独立复验使用 PDFium 与 Pillow。此次改动覆盖设计文件、图册素材及验证工具。固定验收环境 4380 保留在原版本。二三期产品运行及业务签收按 223 另行留证。

```sh
node docs/assets/experience/224-payroll/design/review-stage.mjs C
node docs/assets/experience/224-payroll/design/verify.mjs
python3 -B docs/assets/experience/224-payroll/design/verify-pdf.py
python3 -B docs/assets/experience/224-payroll/design/reconcile-samples.py
python3 -B docs/assets/experience/224-payroll/design/verify-source-links.py
python3 -B docs/assets/experience/224-payroll/design/verify-package.py
python3 -B docs/verification/data/224-payroll-business-review/check_examples.py -v
python3 -B docs/architecture/target/scripts/build_modules.py --check
make docs
make boundaries
git diff --check
```
