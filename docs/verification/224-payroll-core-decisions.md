# CHNHCM-224 奖金授予、持续津贴、目标来源与调薪预算复验

2026-12-02 在 `wt-dev-c` 的 `1a98db990a1b9c205c6015c1ea7392a2be5b1d8d` 工作树复验。原评审列出四项会改变金额或办理状态的问题，本次把各项决定分别写入已有的制度、个人核定、周期和工资采用合同。套件对标的功能差距按用户决定暂缓。前后均使用合成业务样本。[原评审](224-compensation-management-review.md) · [四项基线观察](data/224-payroll-core-decisions/baseline.json) · [现行图册入口](../archive/specs/m09/224-compensation-payroll-prototypes.md#core-decisions)

## 1 四项问题逐一复验

| 原问题和正常入口 | 本次办理和独立预期 | 图面复验结果 |
| --- | --- | --- |
| ① 名单换版先显示已授予，工作表又待首次预占。周期管理员从「调薪与奖金周期」进入名单。 | 6 月 30 日林禾在甲研发符合资格，7 月 1 日转岗。第 1、2 版沿用 GR-01，采用后继时仍未预占。只测算建议时池有 19,000 元，硬上限拒绝 20,000 元。 | 追加 1,000 元后，经理在 E07 为原行预占 20,000 元，可用归零。E23 取消确认保留 BD-021，明确取消预占经 E19 的独立示例释放。首次确认沿用 BD-021，查询或重送均只返回 AW-BON-021。E10、E14 能追到同一原件、一次消费和到账。已消费后的改派从 E24 的原消费和资金回执续办。[名单差异](../archive/assets/experience/224-payroll/screens/E04.png) · [首次授予](../archive/assets/experience/224-payroll/screens/E23.png) · [发放追踪](../archive/assets/experience/224-payroll/screens/E14.png) |
| ② 固定津贴合同原来只给出按任期定位的来源，无法判断同人两本日历应有几份。制度管理员设组成项，HR 从任职薪酬办理，核算员查看正式采用。 | 方晴在甲公司研发的两份任职四月、五月均覆盖整月。PRO-M 的交通津贴为 300 元/月。选择按人并指定四月主岗，五月一日改派兼岗。另用同样条件独立选择按任职。 | 按人时，四月两岗各为 300、0 元，五月各为 0、300 元。两个月共用 AW-TR-41，各有本月回执。按任职时，四月两份各 300 元，合计 600 元。页面和 221 说明多个候选的指定、无候选待补、跨日历封存及事后更正。[制度](../archive/assets/experience/224-payroll/screens/A26.png) · [个人核给](../archive/assets/experience/224-payroll/screens/B29.png) · [工资按月核对](../archive/assets/experience/224-payroll/screens/D40.png) |
| ③ 计划和奖金制度各能改同一目标比例。计划管理员从管理年薪计划维护，周期管理员引用该组成项。 | A15 可改 MGT-Y / BONUS 的基准和比例，E16 只读显示。以 2026-12-31 为取值日，个人已核年薪 180,000 元 × 12.50% × 1.20 × 9/12，再封顶。 | E05 的 22,500、27,000、20,250、20,000 元逐步相符。另一笔年薪 100,000 元、全服务期、绩效 1 的原采用为 12,500 元。补录适用于原取值日的 10% 版本后，获权采用后继的待授予行得 10,000 元；已授予行查回原比例和原件。[建议行依据](../archive/assets/experience/224-payroll/screens/E05.png) · [版本对照](../archive/assets/experience/224-payroll/screens/E29.png) |
| ④ 春季调薪原来只显示新月薪和涨幅，硬池的可用额无法推算。周期管理员登记拨付口径，分配经理办理预占，有本行授予权的经办人确认。 | 沈妍从 2027-04-01 月薪加 500 元，分为绩效 300、普调 200，12 个等额月，财年末为 12 月 31 日。两个独立的 5,000 元硬池分别按本财年、年化拨付。 | 本财年计 9 个月，预占 4,500 元；转正式后仍余 500 元。原行 SR-08 只生成月薪 10,500 元的 AW-SPR-08，可分别查两项原因。年化计 6,000 元，E28 拒绝预占，缺口 1,000 元，余额仍为 5,000 元。[分配工作表](../archive/assets/experience/224-payroll/screens/E27.png) · [不足的年化池](../archive/assets/experience/224-payroll/screens/E28.png) · [后继月薪回执](../archive/assets/experience/224-payroll/screens/E30.png) |

## 2 原型、导出及产品验收范围

在原 199 张中重画 11 张，新增 A26、B29、D40 和 E26 至 E30 共 8 张。最终 207 张均在 1440 × 900 Chromium 中逐页重绘比较，逐页检查角色、动作、日期和读写属性等适用条件，并用浏览器原生 200% 核对键盘和正文。整册逐页打开，15 条路径的各站顺序及返回通过。另复验 51 个关键视图的原生放大和滚动。PDFium 解码 209 页 PDF，封面和 207 幅原图像素一致，目录、图号、中文标题和页码对应。逐图检查共 2,394 项，129 组跨图来源或金额复核通过。行业参照沿用既有登记，49 个本地组件与图注一致。[整册汇总](data/224-payroll-core-decisions/summary.json) · [浏览器记录](data/224-payroll-core-decisions/gallery.json) · [PDF 核对](data/224-payroll-core-decisions/export.json) · [复算明细](data/224-payroll-core-decisions/samples.json) · [来源对照](data/224-payroll-core-decisions/sources.json)

M09、M10 模块规则、下发术语和领域合同已同步按人津贴的身份与所属月。变更前后的目标设计摘要逐文件登记。[目标设计修订记录](../reference/local-revisions.json)

本次结果覆盖合同、静态图面的业务状态及离线翻阅。并发封存、事务回滚、重试、跨月更正和资金回执在图中使用预置结果。按 223，持续津贴随二期待遇和正式封存验收；周期授予、预算占用及同日唯一后继随三期相应业务验收，届时以真实 Go、数据库事务和产品回执验证。[采用合同](../specs/m10/221-award-delivery-adoption.md#recurring-allowance) · [周期与预算合同](../specs/m09/222-compensation-cycle-allocation.md#funding) · [阶段路线图](../plans/223-compensation-payroll-roadmap.md#stages)
