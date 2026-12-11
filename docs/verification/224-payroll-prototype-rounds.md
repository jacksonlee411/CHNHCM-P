# CHNHCM-224 薪酬与工资原型逐阶段复审记录

## 1 受评对象与结果

2026-12-01，Codex 在 `wt-dev-c` 上，以 `745fb7e1f4094e2f50238bfaaa21e310b3d74c8a` 及其未提交的 224 初稿为起点，依次完成制度、任职、工资配置、核算、奖金、法定义务与福利、支付及成本七个绘图阶段。136 张初稿中有 86 张的图像内容发生变化，新增 45 张，现有 181 张页面和状态图。另有业务全图一张。HTML 和 183 页 PDF 均已逐页复核。七阶段最终登记的 1,850 项逐图检查全部通过，合册后再次运行取得相同结果。[设计图册](../archive/specs/m09/224-compensation-payroll-prototypes.md) · [完整 PDF](../archive/assets/experience/224-payroll/payroll-atlas.pdf) · [交付文件摘要](data/224-payroll-prototype-rounds/summary.json)

本次包括设计自审和两个渲染引擎的交付物核对。初版 136 张源稿、初版交付摘要和七张原画面均已留存。检查对象是桌面原型中的业务与状态表达，图中的金额、人员、账户尾号和回执为合成样例。当前产品是否可办理、是否写入真实账本按 223 验收记录判断。业务负责人尚未签收本设计。[初版源稿](data/224-payroll-prototype-rounds/initial-design.zip) · [初版摘要](data/224-payroll-prototype-rounds/initial.json) · [产品工作台实际验收](223-payroll-workbench-list.md)

## 2 逐阶段的检查与复验

每阶段先用对象合同重走当前角色的正常菜单、维护及异常分支，以独立写出的逐图预期检查封存的初版。修图后重新渲染，核对 1440 × 900 的画面、按钮状态、字段权限、表格内同一行的值及实际 PNG。使用 Chromium 原生 200% 缩放检查正文末项或弹窗末个操作能否经键盘到达。横向视口为 640 CSS 像素。逐图记录含检查时间、实际 PNG 的 SHA-256 及具体未满足项。每阶段的阶段总览可核查所有图的构图和信息密度，代表图可直接逐像素放大阅读。[逐图预期](../archive/assets/experience/224-payroll/design/checkpoints.json) · [复核程序](../archive/assets/experience/224-payroll/design/review-stage.mjs) · [布局参照，4380 工资期名单](data/223-payroll-workbench-list/list-100.png)

表内首轮、复评和追加复查的数字为该轮未通过的检查项。同一图可能涉及多个检查。新增状态、扩展检查范围和两次检查器误报均在明细中标出。每阶段最后一列给出该阶段完成后再次合册复验的结果。

| 阶段 | 初稿 → 成稿 | 各轮未通过项 | 阶段复验 | 合册回归 |
| --- | ---: | --- | --- | --- |
| A | 18 → 22 | [初审 18](data/224-payroll-prototype-rounds/A-initial.json) · [复评 11](data/224-payroll-prototype-rounds/A-recheck.json) | [233 项，0 未通过](data/224-payroll-prototype-rounds/A-final.json) | [通过](data/224-payroll-prototype-rounds/A-integration.json) |
| B | 19 → 24 | [初审 17](data/224-payroll-prototype-rounds/B-initial.json) · [复评 2](data/224-payroll-prototype-rounds/B-recheck.json) | [248 项，0 未通过](data/224-payroll-prototype-rounds/B-final.json) | [通过](data/224-payroll-prototype-rounds/B-integration.json) |
| C | 21 → 24 | [初审 19](data/224-payroll-prototype-rounds/C-initial.json) · [复评 0](data/224-payroll-prototype-rounds/C-recheck.json) · [追加复查 2](data/224-payroll-prototype-rounds/C-crosscheck.json) | [241 项，0 未通过](data/224-payroll-prototype-rounds/C-final.json) | [通过](data/224-payroll-prototype-rounds/C-integration.json) |
| D | 27 → 38 | [初审 18](data/224-payroll-prototype-rounds/D-initial.json) · [复评 1](data/224-payroll-prototype-rounds/D-recheck.json) · [扩面复评 0](data/224-payroll-prototype-rounds/D-expanded.json) · [追加复查 4](data/224-payroll-prototype-rounds/D-crosscheck.json) | [384 项，0 未通过](data/224-payroll-prototype-rounds/D-final.json) | [通过](data/224-payroll-prototype-rounds/D-integration.json) |
| E | 16 → 22 | [初审 11](data/224-payroll-prototype-rounds/E-initial.json) · [复评 0](data/224-payroll-prototype-rounds/E-recheck.json) · [追加复查 4](data/224-payroll-prototype-rounds/E-crosscheck.json) | [226 项，0 未通过](data/224-payroll-prototype-rounds/E-final.json) | [通过](data/224-payroll-prototype-rounds/E-integration.json) |
| F | 20 → 28 | [初审 15](data/224-payroll-prototype-rounds/F-initial.json) · [复评 1](data/224-payroll-prototype-rounds/F-recheck.json) · [追加复查 3](data/224-payroll-prototype-rounds/F-crosscheck.json) | [278 项，0 未通过](data/224-payroll-prototype-rounds/F-final.json) | [通过](data/224-payroll-prototype-rounds/F-integration.json) |
| G | 15 → 23 | [初审 17](data/224-payroll-prototype-rounds/G-initial.json) · [复评 0](data/224-payroll-prototype-rounds/G-recheck.json) · [追加复查 3](data/224-payroll-prototype-rounds/G-crosscheck.json) · [扩面复评 0](data/224-payroll-prototype-rounds/G-rendered.json) · [画面复查 1](data/224-payroll-prototype-rounds/G-visualcheck.json) | [240 项，0 未通过](data/224-payroll-prototype-rounds/G-final.json) | [通过](data/224-payroll-prototype-rounds/G-integration.json) |

### 2.1 制度与薪标

薪酬管理员新建固定额计划时只能看到组成项名称，无法在清单中填写固定额。停用薪标的确认框也缺少实际生效日和原因。A03 补入可编辑项及金额，采用首次生效日起就能独立成立的固定额示例。A11 补入日期和原因。复评时 A08 的条件表溢出首屏，较后的图片未全部产出。调整条件表和按钮布局后，重新导出 22 张。新增的 A19、A20 对照一个组成项可引用两个职级、同一口径不得重复建标。[A03 初稿](data/224-payroll-prototype-rounds/before-A03.png) · [A03 成稿](../archive/assets/experience/224-payroll/screens/A03.png) · [A08 条件组合](../archive/assets/experience/224-payroll/screens/A08.png) · [A 阶段总览](data/224-payroll-prototype-rounds/A-plates.png)

### 2.2 任职定薪与待遇

HR 更正核定时需要带入原值，按原生效日重新选取合格计划。B06 补入实际可改的计划、业务原因，锁定系统取得的薪标。B20 显示原申请结果待查，B11 单独显示查回的原回执。复评仍发现 B07 撤去前后的两笔金额缺少元/月，补齐后可比较原决定和恢复的前序。另加同日竞争、个人金额与原件读权不同、未来首笔及年薪改月薪的样例。[B06 初稿](data/224-payroll-prototype-rounds/before-B06.png) · [B06 成稿](../archive/assets/experience/224-payroll/screens/B06.png) · [B07 撤去预览](../archive/assets/experience/224-payroll/screens/B07.png) · [B 阶段总览](data/224-payroll-prototype-rounds/B-plates.png)

### 2.3 工资规则与日历

C06 初版未显示足以确定共享对应的计划、用途和按哪一天取版，且混入与该月薪组成项无关的年额换算。修订页在工资配置下按定义、组成项、用途、生效日期维护。C22 展示同日命中两条定义的冲突。C23 使用同一 MAP-PRO-01 覆盖 2026-11-30 前序及 2027-04-01 的取数。核对跨域职责时，将由 M09 决定的奖金封顶移出 C10，工资侧以已确认数量和个人计件单价展示分档。追加复查又发现 C18 的预计实扣说法不清，C24 缺少同一任职 95% 分配不足的异常图。[C06 初稿](data/224-payroll-prototype-rounds/before-C06.png) · [C06 成稿](../archive/assets/experience/224-payroll/screens/C06.png) · [C23 两段覆盖](../archive/assets/experience/224-payroll/screens/C23.png) · [C 阶段总览](data/224-payroll-prototype-rounds/C-plates.png)

### 2.4 核算、追溯与工资单

普通核算员可以看缺哪个日历，兼具配置权的人可以打开共享配置。D25 与 D02 对照两种身份，D28 回到同一四月主岗，重新核对两段来源后可试算。D10 至 D11 分开拟扣、封存时消费与待付款，D17、D18 区分发布和到账。已补工资单撤回、明确零数量、运行和按单元恢复。第一遍复评把 D19 的实际按钮“取消试算”误判为必须叫“确认取消”，按该动作的业务含义订正了预期。随后再补只读历史、名单无匹配、读取失败及试算回执未知四张图。[D10 初稿](data/224-payroll-prototype-rounds/before-D10.png) · [D10 成稿](../archive/assets/experience/224-payroll/screens/D10.png) · [D28 返回原任职](../archive/assets/experience/224-payroll/screens/D28.png) · [D 阶段总览](data/224-payroll-prototype-rounds/D-plates.png)

### 2.5 调薪与奖金周期

经理原来能看“保存预占”，却不能改本行金额和依据。E07 现将获权行的金额和理由画为输入框，绩效待补行仍只读。E08 显示硬上限池差 1,000 元及被阻断的保存，E18 单列具有超额授权的预警型池。对冻结名单再走一遍后，E04 补出原预占和经理拟分配的数值，E21 可由原号查回未知授予，E22 分清撤去已授予奖金后的额度、工资差额和现金追收。预算充足分支用 AW-BON-021 与 PM-BON-021 追到奖金专属回执。[E07 初稿](data/224-payroll-prototype-rounds/before-E07.png) · [E07 成稿](../archive/assets/experience/224-payroll/screens/E07.png) · [E14 授予与奖金到账](../archive/assets/experience/224-payroll/screens/E14.png) · [E 阶段总览](data/224-payroll-prototype-rounds/E-plates.png)

### 2.6 税务、参缴与福利

F07 在 1,200 元税债中区分已实缴 800 元和仍占用的 400 元，给出机构授权版本，已委托部分阻断另行直接支付。F13 原先将公积金退回行放入社保申报批次，现由 F24 在公积金账户处理。初次复评将正常菜单“社保与公积金”误判为混账，继而改按实际收款机构与义务号核对。F12 的“只扣 800 元”现使用独立义务；F28 才是 D11 四月封存工资 RES-APR-21 的 1,000 元实扣。新增负义务差额、供应商未决余额和保险商直接理赔，逐笔区分费用和机构资金。[F07 初稿](data/224-payroll-prototype-rounds/before-F07.png) · [F07 成稿](../archive/assets/experience/224-payroll/screens/F07.png) · [F28 原预占实扣](../archive/assets/experience/224-payroll/screens/F28.png) · [F 阶段总览](data/224-payroll-prototype-rounds/F-plates.png)

### 2.7 付款、人工成本与财务

G02 的收款比例和 G10 的成本分摊原来均无法修改。G04 现在由获该指令核准权的人查看冻结版本、收款分配和所得锚点。逐页看图时再次发现，G04 上下两处将“待核准”和“待执行”混用，已统一为待核准。G05、G06 分别保留已到账 5,600 元及原号待查 1,400 元。另画指令更改后重新核准、终止后原款退回、来源进度落后时阻断领取、按凭证行恢复以及关账后按差额调整。[G04 初稿](data/224-payroll-prototype-rounds/before-G04.png) · [G04 成稿](../archive/assets/experience/224-payroll/screens/G04.png) · [G12 关账后调整](../archive/assets/experience/224-payroll/screens/G12.png) · [G 阶段总览](data/224-payroll-prototype-rounds/G-plates.png)

## 3 从原始问题反查四月工资

4380 提示里的 **2027-04-01** 是链接中所选任职的四月取数段起点。这一段的调薪在 **2027-01-01** 已生效。连续采用还涉及 **2026-11-30** 的前序更正。两条来源使用 PRO-M 的同一个稳定基本工资组成项。按每行给出建立共享映射的动作，既看不到对其他任职的影响，又会让经办人只补四月、遗漏前序。设计把共享维护放入工资配置，按工资定义和用途在启期前检查覆盖；运行时保留面向经办人的异常诊断、授权办理和原处恢复。图册以合成人员林禾的主岗示意恢复路径。[本次深链与两份获权核定的只读结果](data/224-payroll-prototype-rounds/workbench.json) · [原工作台](http://127.0.0.1:4380/payroll/workbench?period=9ae5e25f-7aa5-4cba-8f53-17e9b57fc43f&page=1&assignment=d016b15e-d76b-45fa-aa78-cecceffbd3cb) · [C21 事前检查](../archive/assets/experience/224-payroll/screens/C21.png) · [D25 普通核算员](../archive/assets/experience/224-payroll/screens/D25.png) · [C23 补后复核](../archive/assets/experience/224-payroll/screens/C23.png) · [D28 回原任职](../archive/assets/experience/224-payroll/screens/D28.png)

本地部署 PeopleSoft HRMS 9.1 的既有配置和结果可追到 HR 费率代码 K6CBS1、GP 费率代码 CN RC BASE SALARY、收入元素 MONTH SALARY，再到处理区段、处理清单 CN PR PAYROLL 和工资日历。这支持把公共关系放在核算前配置、到核算时按实际日历排查。这里的跨期覆盖检查、权限分流和原处恢复依据本项目合同设计。来源分别记录本地详情页、搜索页、未执行的运行控制和 Oracle 手册。奖金周期页面的参照来自 Oracle 9.2.055；福利参与用 9.1 手册。本轮通过本地部署留存的页面详情与截图复核，未重新执行 PeopleSoft 工资运行。五份配置详情的摘要与归档值一致，另存的 9.1 结果页显示同一日历的 MONTH SALARY 为 3,409.09 元。费率代码截图的“频率转换”和“产生警告”两项均已选中。[49 个本机组件与所查详情](data/224-payroll-prototype-rounds/local-sources.json) · [本地页面、样本键及组件对照](../archive/specs/m09/224-compensation-payroll-prototypes.md) · [Oracle 周期管理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-ecompensation-manager-desktop/understanding-cycle-administration.html) · [Oracle 周期资金](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-variable-compensation/understanding-variable-compensation-funding.html) · [Oracle 福利参与](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hbbn/htm/hbbn08.htm)

## 4 整册交叉检查

| 独立检查 | 实际结果 |
| --- | --- |
| 工资、预算、法定扣收、支付及成本 | 按画面取值，用十进制复算并核对跨页原件，共 33 组。涵盖半月 2,500.00 元，年额分段 5,555.56 元，多任职毛薪 10,000.00 元和净薪 9,000.00 元，奖金封顶 20,000.00 元、硬池缺口 1,000.00 元，以及会计归属调整 −10.00 / +10.00 元。[核对明细](data/224-payroll-prototype-rounds/samples.json) |
| 索引和路径 | 原图册的奖金发放路径串到普通月薪回执，多任职实扣路径串到另一笔工资不足样例。现分别指向 E14 和 F28。七部分可在离线 HTML 中查找，181 个图号逐一打开，十条路径按实际顺序翻到末页。检索、无匹配、深链、返回焦点和原图放大已在浏览器核对。[图册实测](data/224-payroll-prototype-rounds/gallery.json) |
| PDF | PDFium 独立打开 183 页，核对七章目录起页、181 个中文图题和页码。封面及全部 181 张原图解码后与对应 PNG 逐像素一致；封面、目录及每阶段一页另行栅格化。[逐页 PDF 结果](data/224-payroll-prototype-rounds/export.json) |
| 本地 PeopleSoft 图注 | 最后对照本地组件登记时，F21、F22、F23 三张税务图误引参缴登记，F24、F26、F28 三张参缴图误引税务登记。更正六张图的来源并重编 HTML 和 PDF。49 个本地组件的标识与所记观察层级均已核对，合册后再查 181 张图注，并在 PDF 中读取每页实际参考组件。[图注首败](data/224-payroll-prototype-rounds/sources-initial.json) · [修正复验](data/224-payroll-prototype-rounds/sources-final.json) |
| 蓝图及阶段交集 | 编集时从业务合同读取 24 个验收场景、从目标模块表读取 50 组对象，逐个检查图号和逐页参照，并核对所有交付图均有来源与项目的采用说明。[场景、对象与图号](../archive/assets/experience/224-payroll/design/coverage.json) |

仓库文档检查通过 205 项测试，并检查文档登记及本地链接。

按任一阶段重跑逐图检查可验证当前画面，初版源包可用于回放旧图。每轮执行时采用的预期随复审补全，早期报告保留当时的计数。PNG、PDF 和静态图册可以独立阅读。[复核命令](../archive/specs/m09/224-compensation-payroll-prototypes.md) · [PDF 核对脚本](../archive/assets/experience/224-payroll/design/verify-pdf.py)
