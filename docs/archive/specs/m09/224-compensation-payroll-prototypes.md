# CHNHCM-224 薪酬与工资全流程页面原型图册

> **历史归档 · 2026-12-11 退役。** 本文保留原审阅版的标题、图号与结论，仅供还原当时评审。薪酬后续实施统一从 [321 大陆薪酬实施路线图](../../../plans/321-mainland-payroll-peoplesoft-roadmap.md) 进入。

图中字段、动作、布局和验收预期随整册退役。下表记录已独立采纳的条款和未结事项的接收位置。后续每批由 321 指定的分支依据 PeopleSoft 原件编制业务规则和技术规格。

| 原册范围 | 已采纳条款或未结事项去向 |
| --- | --- |
| A 制度与薪标，§2.4、§2.6 | 制度适用与核定依据见 [211 制度规则](../../../specs/m09/211-compensation-configuration.md#policy-decisions)，共享薪标和整版保存见 [212 保存合同](../../../specs/m09/212-compensation-configuration-pages.md#plan-save)。 |
| B 任职定薪与待遇，§2.4、§2.7 | 个人定薪按 [215 任职核定](../../../specs/m09/215-assignment-base-pay.md#m09-br-008)，原核定及采用按 [216 原件合同](../../../specs/m09/216-assignment-base-pay-contract.md#pay-adoption)，持续津贴按 [221 津贴采用](../../../specs/m10/221-award-delivery-adoption.md#recurring-allowance)。 |
| C 工资规则与日历，§2.2–2.3、§2.6 | 共享映射、归组及按期折算见 [221 双日历样本](../../../specs/m10/221-award-delivery-adoption.md#two-calendar-trial)，逐人项目资格见 [228](../../../specs/m10/228-payroll-element-eligibility.md#m10-br-001)。按归属读写及撤权见 [040](../../../specs/m10/040-pay-group-entry-rules.md#m10-br-040)、[041](../../../specs/m10/041-pay-group-entry-contract.md) 和 [519](../../../specs/x03/519-payroll-group-access-contract.md#x03-payroll-group-revocation)。 |
| D 核算、追溯与工资单，§5–6 | 工资原行、封存及更正按 [221 更正合同](../../../specs/m10/221-award-delivery-adoption.md#correction)。整组运行、追溯、工资单发布及本人领取按 321 第 4–6 批查证。 |
| E 调薪与奖金周期，§2.5、§3.1 | 参与人、分配和预算按 [222 名单](../../../specs/m09/222-compensation-cycle-allocation.md#roster)及[可用资金](../../../specs/m09/222-compensation-cycle-allocation.md#funding)。经理分配、绩效与授予归 321 第 8 批。 |
| F 税务、参缴与福利，G 付款、人工成本与财务，§5–6 | 原图演示到此关闭。税费及福利输入、员工与机构收付、履约对账和成本按 [321 分批责任与依赖](../../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batches)进入第 2–3、5–7、9 批，第二地区和行业渠道依第 10 批触发条件开单。 |
| 全部 208 页的界面、角色和走查案例 | 新界面按 [012 共享体验](../../../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression)和对应对象合同验收。各批独立预期与证据按 [321 批次出口](../../../plans/321-mainland-payroll-peoplesoft-roadmap.md#exit)登记。 |

原图、PDF 与导出证据按原版本保存。[原始 HTML 压缩件](../../assets/experience/224-payroll/index-83b6bedf.html.gz)保留退役前的字节。下文重演命令使用[归档前的完整仓库版本](https://github.com/jacksonlee411/CHNHCM-P/tree/83b6bedfb945acffe5ab188b1c49e0c5bd1aff11)。

现行用语为「薪资组」。下列图名、画面与原验收按当时版本保留「工资组」，第一批覆盖的办理页按现行用语复验。[薪资组命名与逐批安排](../../../plans/321-mainland-payroll-peoplesoft-roadmap.md#name-plan)

## 1 怎么看图

208 张桌面页面与关键状态原型，分为七个业务部分。在线下直接打开 HTML，可以按角色、菜单、行业参照或关键词查找，选择一条业务路径依次翻图。每张图都列出该角色此时要办的事、参考组件和适用合同。会议评审可用一份 210 页 PDF，前两页是总图和目录。

[打开可检索图册](../../assets/experience/224-payroll/index.html) · [下载完整 PDF](../../assets/experience/224-payroll/payroll-atlas.pdf) · [查看业务全图 PNG](../../assets/experience/224-payroll/overview.png) · [逐张打开原尺寸图片](#plates) · [七阶段的首轮问题、修图与复验](../../../verification/224-payroll-prototype-rounds.md)

同一家公司可以设多个薪资组。HR 提供每份任职的聘用或调动依据，工资经办人登记生效日和薪资组，核算员据此查到本期按什么天数计薪、哪天发薪。工资、津贴和奖金按生效的制度、任职及个人记录办理。七批原型的设计复验和后续产品验收分别记录。[同公司发薪分组](#hr-pay-groups) · [薪酬设置与日常办理](#hr-configuration) · [年度奖金的两项方案设置](#bonus-settings) · [本轮原型复验](../../../verification/224-payroll-policy-access.md) · [修订前的七批判定](../../../verification/224-payroll-business-review.md#overall)

![薪酬与工资业务全图](../../assets/experience/224-payroll/overview.png)

## 2 从 4380 的项目映射看责任分工

以本地管理员只读打开用户给出的 4380 四月工资期和任职深链，页面出现“2027-04-01 · 缺少生效日适用的工资项目映射”。这个日期是本期取数段的起点。该段读的是 **2027-01-01** 生效的调薪，连续采用还要处理 **2026-11-30** 的前序核定更正。由两条来源分别读取 M09 原核定修订，均指向 PRO-M 计划的同一个稳定组成项。后端分别检查本期区间和未完成的前序，页面又在两条来源旁分别显示“建立项目映射”。只按四月建立规则，还可能在更早的前序处继续遇到缺口。[只读核对结果](../../../verification/data/224-payroll-prototype-rounds/workbench.json) · [4380 原工资期与任职](http://127.0.0.1:4380/payroll/workbench?period=9ae5e25f-7aa5-4cba-8f53-17e9b57fc43f&page=1&assignment=d016b15e-d76b-45fa-aa78-cecceffbd3cb) · [取数段及前序检查](../../../../internal/contexts/payroll/infra/postgres/desk.go) · [来源行与编辑入口](../../../../apps/web/src/features/payroll/Workbench.tsx)

当前保存命令从所选任职查到组成项，然后向共享工资映射写入客户、组成项、用途、生效日、频率、期数和项目。其他采用同一组成项的任职也可能受影响。把维护入口放在个人来源旁，既掩盖这个影响范围，也容易让核算员误以为要为每个人、每个工资期各配一次。223 第一阶段由这个入口打通了核定到试算。221 规定的常规前提已经是预置日历和项目映射。[共享映射的读取与写入](../../../../internal/contexts/payroll/infra/postgres/configuration.go) · [原工作台交付](../../../verification/223-payroll-workbench-list.md) · [221 首个验收场景](../../../specs/m10/221-award-delivery-adoption.md#m10-ac-001)

### 2.1 本地 PeopleSoft 9.1 的实际路径

| 打开的页面 | 本地样本读到的内容 | 这一步由谁决定 |
| --- | --- | --- |
| Rate Codes → Definition，GP_RATE_CODE | GP 费率代码 CN RC BASE SALARY 对应 HR 代码 K6CBS1。样本启用频率换算和缺项警告 | 工资配置维护 HR 取数来源。员工薪酬记录承载该任职自己的金额 |
| Earnings → Calculation，GP_EARNING | 收入元素 MONTH SALARY 的金额取 CN RC BASE SALARY。所查看的计算定义生效日为 2006-01-01 | 工资规则维护收入元素如何取数 |
| Sections / Process Lists / Run Types | 处理清单 CN PR PAYROLL 包含收入区段 CN SE EARNINGS，运行类型 K6CHNPAY 采用该清单 | 配置管理员确定运行范围和顺序 |
| Calendars / Results | 日历 K6CM06M01JANPAY 使用该运行类型。既有结果中，样本 K6002 的 MONTH SALARY 为 3,409.09 | 核算员选择日历核对运行结果，可沿元素反查上述定义 |

Oracle 文档说明，已定义的基本工资费率代码在某个人的薪酬记录上找不到，批处理可以给出警告。由 HR 核对该人的报酬记录，与工资配置管理员维护公共取数关系，是两件可分别派给正确责任人的事。此次核对读取既有配置和结果，样本金额仅说明引用链在本地系统中可追查。[费率代码定义和警告语义](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpy/htm/hgpy07.htm) · [中国月薪收入元素](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpx/htm/hgpx05.htm) · [区段、清单、运行类型及日历](https://docs.oracle.com/cd/E16071_01/hr91pbr0/eng/psbooks/hgpy/htm/hgpy16.htm)

<a id="shared-mapping-path"></a>

### 2.2 目标页面及修复后的返回路径

| 时机 | 页面及决定 | 完成后去向 |
| --- | --- | --- |
| 建立工资规则、引入新计划或启用工资期前 | 工资配置管理员从工资配置进入，选稳定组成项、用途、工资项目、生效日及适用换算。查看已有引用与影响，按待采用期间检查有无空档 | 一条共享定义可供各适用任职使用。[C06 组成项与工资项目](../../assets/experience/224-payroll/screens/C06.png) · [C07 改版影响](../../assets/experience/224-payroll/screens/C07.png) · [C21 配置覆盖检查](../../assets/experience/224-payroll/screens/C21.png) |
| HR 为一份实际任职定薪 | 选择当日合格的计划，核给个人金额或采用职级年额。保存产生个人原件，进入工资采用的来源序列 | HR 办完个人决定即可离开。[B03 首次定薪](../../assets/experience/224-payroll/screens/B03.png) · [B08 原件](../../assets/experience/224-payroll/screens/B08.png) |
| 运行时仍遇到旧数据或追溯缺口 | 按同一组成项归并，区分本期取数日、原决定生效日、最早受影响的前序，列出处理角色。普通核算员查看获权的影响。兼具配置权限的人可从这里进入同一共享定义 | 保存后回原工资期和任职，重新检查覆盖、接续原来源并试算。取消后也回原处，待补原因仍可见。其他就绪任职可继续试算。[D25 普通核算员](../../assets/experience/224-payroll/screens/D25.png) · [D02 兼具配置权限](../../assets/experience/224-payroll/screens/D02.png) · [D03 采用与前序](../../assets/experience/224-payroll/screens/D03.png) · [C23 两段共享覆盖](../../assets/experience/224-payroll/screens/C23.png) · [D28 返回原任职试算](../../assets/experience/224-payroll/screens/D28.png) |

4380 留存快照中管理员有两处补配入口，只读者为零。两份原件指向同一组成项，当时各自缺适用映射。工资配置管理员按制度真实生效日补共享定义，分别核对前序和本期的覆盖。若两段制度不同，分别保留各自适用的版本。原核定、原试算及封存结果保留当时采用，已封存的影响进入追溯办理。共享配置菜单及保存、取消返回路径待产品补验。[4380 角色、日期与原件](../../../verification/data/224-payroll-business-review/4380.json) · [工资采用合同](../../../specs/m10/221-award-delivery-adoption.md#delivery) · [追溯与重演](../../assets/experience/224-payroll/screens/D15.png)

<a id="hr-pay-groups"></a>

### 2.3 同一家公司怎样管理两套发薪安排

按此次指定的参考，采用“一家公司可设多个薪资组，每份任职有生效日期和归组依据”的方案。PeopleSoft Global Payroll 允许一个支付实体设多个薪资组，一本工资日历对应一个薪资组。SAP 按共同的核算周期与发薪时间设置工资核算范围，同为月薪而支付日不同的员工可以分组。SAP 在员工组织分配记录维护所属范围，已有员工常规换组按工资期边界衔接。本产品把归组细化到实际主岗、兼岗以及该任职的支付责任，可以沿原件追到每笔工资。[PeopleSoft 支付实体、薪资组与日历](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpy/htm/hgpy04.htm) · [SAP 工资核算范围](https://help.sap.com/docs/help/ddc26b2d9fb24b90a427106fc65bfddc/373ec2531bb9b44ce10000000a174cb4.html) · [SAP 支付日期规则](https://help.sap.com/docs/help/b15735bf78e847d3b228cdd8b8aa5897/403ec2531bb9b44ce10000000a174cb4.html) · [SAP 员工组织分配](https://help.sap.com/docs/SAP_S4HANA_ON-PREMISE/c6c3ffd90792427a9fee1a19df5b0925/49eadd538636424de10000000a174cb4.html)

| HR 要办的事 | 建议与可选做法 | 员工与经办人会看到什么 |
| --- | --- | --- |
| 公司每月分两天发薪 | 工资负责人为同一公司建两个工资组，各定折算方式和发薪日期，基本工资等相同规则共用。若两个群体连收入、扣款和处理顺序都各有制度，可分别维护工资定义 | 两套定义也能算对，代价是共用规则变更须各自维护。仅凭公司名称无法在两个合格组中选定一组。[C02 两组设置](../../assets/experience/224-payroll/screens/C02.png) |
| 新入职、开始兼岗或调组 | HR 提供聘用、调动或其他制度依据，获权的归组经办人按每份任职登记。唯一合格组可以带出，有两个合格组就选定并留据。有不同支付责任的同一任职仍按原责任比例核对 | 新兼岗从实际开始日计薪。已有任职常规转组从新工资期首衔接。历史录错按实际日期更正并检查已发影响。缺归组依据时只暂停受影响的核算单元。[C03 支付责任](../../assets/experience/224-payroll/screens/C03.png) · [C25 兼岗归组](../../assets/experience/224-payroll/screens/C25.png) · [C27 待确定](../../assets/experience/224-payroll/screens/C27.png) |
| 当月有节假日、临时补发，或两组一起核算 | 常规工资从所属组当期已发布日历取计划支付日。约定日遇适用节假日或休息日，获权日历经办人按规定调整本期安排，留据发布修订。临时补发选有权限且开放的补发日历 | 核算员能逐组看到期间、分母及计划支付日。税款扣缴主体、参缴账户仍分别按个人和任职的实际有效登记核对。[C14 发布日历](../../assets/experience/224-payroll/screens/C14.png) · [C15 两本成员日历](../../assets/experience/224-payroll/screens/C15.png) · [D16 补发](../../assets/experience/224-payroll/screens/D16.png) · [F01 扣缴登记](../../assets/experience/224-payroll/screens/F01.png) |

**许澄四月应计多少，分别计划哪天支付**　主岗整月 8,000.00 元，计划 2027-05-10 支付。兼岗从 2027-04-21 起，月薪 2,200 元，按聘用通知归工作日组。C26 原图按周一至五、无节假日调整，四月覆盖 8/22 个工作日，应计 800.00 元，原版计划支付日为 2027-05-15。两岗合计毛薪 8,800.00 元。误归自然日组会按 10/30 得 733.33 元，少计 66.67 元，原图两本日历的计划支付日相差五天。[C26 原图](../../assets/experience/224-payroll/screens/C26.png) · [221 二期首验与对照样本](../../../specs/m10/221-award-delivery-adoption.md#two-calendar-trial)

**支付日修订怎样核对**　依据劳动部《工资支付暂行规定》（劳部发〔1994〕489号，1995-01-01 起施行，2026-12-01 核对），对第二条所列中国境内用人单位和劳动者，约定支付日遇节假日或休息日，第七条要求提前在最近的工作日支付。此例中 2027-05-15 是星期六，若该日为适用休息日，之前最近的工作日为 2027-05-14，则应于 14 日支付。只修订五月的计划支付日，四月的 8/22 和 800.00 元照原依据计算。核算员查新旧日历，资金经办人凭银行逐行回执核实际到账。[《工资支付暂行规定》第二、七及二十条](https://rsj.sh.gov.cn/trlzyhshbzbgz_17256/20200617/t0035_1388318.html) · [C14 日历修订入口](../../assets/experience/224-payroll/screens/C14.png)

<a id="hr-decisions"></a>
<a id="hr-configuration"></a>

### 2.4 薪酬设置与日常办理

以下四项属于标准配置和日常办理范围。薪资组、折算和普通津贴在二期取得产品证据，名单中的奖金发薪任职在三期贯通。经办人按企业现行制度维护规则和业务记录，系统按相关业务日期取值。某份任职缺归组依据、某笔奖金缺发薪任职时，由负责该记录的经办人补齐。[223 阶段进度](../../../plans/223-compensation-payroll-roadmap.md#milestone-evidence)

| HR 要查的事 | 谁维护哪些资料 | 工资怎样处理 |
| --- | --- | --- |
| 哪天发薪，月中入职、离职或新增兼岗怎么算 | 工资管理员维护工资组的发薪日历、节假日安排和部分期间折算规则。HR 维护任职起止，获权经办人登记该任职的工资组与生效日 | 支付日取该组当期已发布的日历。应计额按任职与工资期重叠的有效天数、该组的折算规则和完整期分母计算。两组可只差支付日，也可采用不同折算方式。[C14 期内安排](../../assets/experience/224-payroll/screens/C14.png) · [C25 任职归组](../../assets/experience/224-payroll/screens/C25.png) · [C26 两岗应计](../../assets/experience/224-payroll/screens/C26.png) |
| 津贴标准上涨，谁会跟涨 | 薪酬管理员维护项目标准及生效日，HR 在个人待遇记录中维护“个人固定额”或“明确随标”及有效期 | 标准从 300 元调为 350 元，随标者自生效日起按 350 元计。个人固定 300 元者继续领 300 元，直到另办个人调整。涉及已发期间时保留原记录，再办差额。[A04 调整津贴标准](../../assets/experience/224-payroll/screens/A04.png) · [B09 个人津贴约定](../../assets/experience/224-payroll/screens/B09.png) |
| 一人两岗，同一项待遇领几份 | 薪酬管理员按制度维护该项目是按人还是按任职享受。HR 登记合格人员或任职及待遇起止日 | 按人享受的项目，本例的固定月津贴按待遇所属自然月计一份，由指定任职发薪。按任职享受的项目，逐份检查有效任职和待遇记录。两岗都符合就计两份，只有兼岗符合就计兼岗一份。按出勤计量的项目再取已确认的数量。[项目的人员与任职范围](../../../architecture/220-compensation-payroll-architecture.md#calculation) · [B09 岗位津贴](../../assets/experience/224-payroll/screens/B09.png) · [B10 出勤餐补](../../assets/experience/224-payroll/screens/B10.png) |
| 一笔按人发的奖金挂在哪个岗位 | 名单经办人维护唯一发薪任职。只有一份合格时带入该任职，有制度优先顺序时按顺序取，多份仍符合时由获权人选定并留据 | 奖金授予保存选定的任职，工资核算沿用这份记录，同笔奖金只正式计发一次。顾宁仅兼岗合格，奖金就发在兼岗。已授予后需要改派的，回到原奖金办理更正。[E03 名单](../../assets/experience/224-payroll/screens/E03.png) · [E23 授予](../../assets/experience/224-payroll/screens/E23.png) · [D05 工资采用](../../assets/experience/224-payroll/screens/D05.png) · [E24 已发](../../assets/experience/224-payroll/screens/E24.png) · [E25 未发](../../assets/experience/224-payroll/screens/E25.png) |

PeopleSoft 的任职薪酬记录可以带入默认组成项，也支持手工维护金额。SAP 的经常性支付可按工资项目登记金额，或登记数量和单位。本产品据此把计薪依据放在可维护、可追溯的记录里。[PeopleSoft 任职薪酬组成与更新](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-administer-compensation/peoplesoft-human-resources-administer-compensation.pdf#page=50) · [SAP 经常性支付与扣减](https://help.sap.com/docs/ERP_HCM/220fd126c5364a7eb6237f4722473e93/a77037b68edc41b4bf5841ab455c1498.html)

<a id="bonus-settings"></a>

### 2.5 年度奖金的两项方案设置

| 在奖金计划中设置什么 | 本轮方案示例 | 企业有其他制度时 |
| --- | --- | --- |
| 谁参加年度奖，转岗或年中入职怎样折算 | 年度普惠奖金按人建一行。在周期开始前设置资格日、任职取数日、服务期折算、绩效来源和个人上限 | 两岗有独立激励目标时，可按任职分别计算。例中符合资格 9 个月按 9/12 折算，实际计划从自己的制度取值。[E16 奖金制度](../../assets/experience/224-payroll/screens/E16.png) · [E03 名单](../../assets/experience/224-payroll/screens/E03.png) · [E05 金额构成](../../assets/experience/224-payroll/screens/E05.png) |
| 预算不足时经理能否发放 | 首个奖金池设硬上限。可用 19,000 元、拟发 20,000 元时，可由有权人追加 1,000 元，或由经理调低分配额后再办理授予 | 已有超额授权制度的池可采用预警方式，按授权记录超额金额和依据。奖金池按自身设置处理。[E07 追加](../../assets/experience/224-payroll/screens/E07.png) · [E08 缺额](../../assets/experience/224-payroll/screens/E08.png) · [E18 预警池](../../assets/experience/224-payroll/screens/E18.png) |

PeopleSoft 将奖金资金单独管理，SAP Variable Pay 可按参与期间与绩效计算奖金。企业启用具体计划时录入自己的参数和授权。[PeopleSoft 浮动薪酬资金](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-variable-compensation/understanding-variable-compensation-funding.html) · [SAP Variable Pay](https://help.sap.com/docs/successfactors-compensation/implementing-and-managing-variable-pay/sap-successfactors-variable-pay)

税务、参缴地区政策及期间由法定业务经办提供，银行与财务回执由资金、总账经办提供。离散薪档、自动晋档、跨计划共用津贴标准依 220 在有实际制度时启动。[制度与阶段边界](../../../architecture/220-compensation-payroll-architecture.md)

### 2.6 制度期限、个人核定与经办权限

制度管理员更正本版的适用末日（含当日），新增后续版本可让同一薪标再次适用。A11 的年标截至 `2027-12-31`，A22 的后继从 `2028-04-01` 起。A13 与 A24 分别演示删除七月误增记录后，一月版本接管或原日留空。首条记录受保护。A25 是 408 已验的统一阻断反馈，A14 按现权列出全期缺口明细是待实施的页面设计。制度仅录业务字段，个人调薪、撤去以及误录更正各自保留适用的业务原因和本次缘由。[制度对象合同](../../../specs/m09/211-compensation-configuration.md#m09-br-005) · [408 产品验收](../../../verification/408-catalog-maintenance-phase4.md#2-两类验收矩阵)

A08 的允许组和排除成员、A15 的奖金比例和基准、A26 的津贴口径都随所选计划生效记录一次保存。A23 单独维护合格计划的默认推荐顺序。A19 中 P5 的两版薪带首尾相接，P4 全期覆盖。A27 将同一 P5 薪带的后继推迟到四月，计划在三月首日遇到空档。保存被拒后，BASIC 下的两条选择仍在草稿中。[条款与可点击样例](../../../specs/m09/212-compensation-configuration-pages.md#plan-save)

A18 按「设置 → 职务配置 → 职级」查看职级资料。C07 更改共享工资映射的目标工资项目，按计薪覆盖段的业务日期取版。试算重算、封存影响评估和三月原采用分别可查。[维护对齐复验](../../../verification/224-payroll-maintenance-alignment.md)

从人员名录打开林禾主岗，在 B02 选 `2027-01-01` 的 13,000.00 元/月核定。制度从 `2027-01-10` 至 `2027-01-19` 出现空档，`2027-01-20` 恢复。个人轴仍只有个人决定。另一个样本中，陈芮的经办人从 B11 查本人回执，获原件读权的核算员在 B08 查核定及获准的原薪标。[408 空档复验](../../../verification/408-catalog-maintenance-phase5.md#7-与主线集成后的复验及最终交接) · [按现权查原件和本人回执](../../../specs/m09/216-assignment-base-pay-contract.md#pay-commit)

031 按当前管理归属确定经办范围，M09 按决定生效日确定制度资格。陈禾运营部兼岗在该日同时适用 A、B，小王的一份职责须完整覆盖任职、动作、计划、字段和用途。B25 只列获准调薪的 A。即使另获 B 的首次定薪权，也不能拿 B 给该兼岗调薪。研发主岗虽符合 A，小王对该岗只有查询权。尚未定薪的独立副本 B26 也需要同一兼岗的首次定薪权。[031 经办样例](../../plans/031-assignment-base-pay-write-access.md#1-首个经办样例)

收回最后一份办理权时，B22 保留可读原额。只余职务读权时，B12 回到同一兼岗。先保存后撤权与只撤代理见 B27、B28。030 已验指定任期查询，031 已在安全管理和人员薪酬菜单核对组织职责，并在实库复验三种保存顺序。[两会话保存结果](../../../verification/031-assignment-base-pay-write-access.md#c-t03-save) · [031 联合验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果) · [033 图 19 至 20](../../plans/033-access-management-prototype-design.md#review-19a)

HR 保存核定时记录计薪来源，核算员试算时采用。D02 可修共享项目映射，D25 的核算员查看缺项和处理角色。C26 是二期双岗双日历首验的原日历。C28 的同一工资期只显示获权主岗、该岗归组依据及计划支付日，隐藏兼岗金额和可反推它的跨岗合计。若办理的那次试算必须包含已失权成员，则整次拒绝。查看和办理试算已支持指定计薪任职，薪资组维护和成员日历已支持指定薪资组。工资期及共享项目映射使用企业范围。同一角色按薪资责任主体、核算配置和薪资组逐份授权留待评估。[032 已接入范围与 X03-AC-011](../../../specs/x03/032-cross-module-responsibility-scope-matrix.md#4-路线图接入与验收) · [221 二期原样本及对照](../../../specs/m10/221-award-delivery-adoption.md#two-calendar-trial)

<a id="core-decisions"></a>

### 2.7 四项业务决定怎样走查

下表四项记录薪酬方案的业务决定。套件对标列出的其他能力留在[原评审](../../../verification/224-compensation-management-review.md)。

| 从哪里进入 | 经办结果和需要核对的分支 |
| --- | --- |
| 年度奖名单 → 已预占行 → 授予回执 | 林禾在原资格日符合条件，调岗后仍沿 GR-01。在 E07 追加 1,000 元后预占 20,000 元，E23 的取消保留预占，确认转用同一笔 BD-021。E10 查回 AW-BON-021，E14 回查一次工资消费及到账。已授予后的调岗从 E24 办理。[名单对照](../../assets/experience/224-payroll/screens/E04.png) · [已授予后改派](../../assets/experience/224-payroll/screens/E24.png) |
| 计划组成项 → 任职薪酬 → 工资正式采用 | 方晴在甲公司研发的两份任职整月均合格，HR 指定一份发薪任职。按人的 300 元交通津贴在两份任职合计仍为 300 元。五月改派后再享受 300 元。把同样两份整月任职放入按任职的对照制度，四月合计为 600 元。[设置口径](../../assets/experience/224-payroll/screens/A26.png) · [核给个人待遇](../../assets/experience/224-payroll/screens/B29.png) · [按月查采用](../../assets/experience/224-payroll/screens/D40.png) |
| 管理年薪计划 → 奖金制度 → 建议行 | A15 维护 MGT-Y 的 BONUS 基准和比例；E16 选择该项并只读显示原版本；E05 采用林禾已核的实际年基薪 180,000 元。另用 100,000 元年薪比较旧目标 12,500 元和明确采用后继的新目标 10,000 元。[目标来源](../../assets/experience/224-payroll/screens/A15.png) · [周期引用](../../assets/experience/224-payroll/screens/E16.png) · [冻结和后继](../../assets/experience/224-payroll/screens/E29.png) |
| 春季调薪 → 分配工作表 → 核定回执 | 先按拨付依据选择预算口径。沈妍月增 500 元，本财年占用 4,500 元，确认后查回一份月薪 10,500 元的核定及两项增资原因。独立年化池需 6,000 元，硬上限 5,000 元时拒绝预占。[设置预算](../../assets/experience/224-payroll/screens/E26.png) · [预占工作表](../../assets/experience/224-payroll/screens/E27.png) · [核定回执](../../assets/experience/224-payroll/screens/E30.png) · [年化不足](../../assets/experience/224-payroll/screens/E28.png) |

## 3 七个绘图部分与三阶段产品路线

| 绘图部分 | 图数 | 经办人要完成的业务 | 与 223 的关系 |
| --- | ---: | --- | --- |
| A 制度与薪标 | 27 | 管理员建制度、共用薪带、设适用和默认，岗位经办人单独核查预算报价 | 一期基本制度。二期组成、条件组与待遇 |
| B 任职定薪与待遇 | 29 | HR 从主兼岗办理首次核定、调整、更正、撤去，按日期和原件查证 | 一期基本月薪、年薪。二期津贴、小时价与餐补 |
| C 工资规则与日历 | 28 | 工资管理员配置实体、项目、规则及处理顺序，准备可采用的共享定义和日历 | 一期单日历。二期首验 C25 至 C27 的逐岗试算，C28 为受限视图设计，再验完整事件的规则、累计和封存 |
| D 核算、追溯与工资单 | 40 | 核算员从工资期名单试算、封存、重演或补发。员工查看独立发布的工资单 | 一期试算。二期封存、追溯和自助。三期一次性消费 |
| E 调薪与奖金周期 | 30 | 周期管理员定资格及日期，经理分配预占，获权经办人确认奖金或后继月薪。E14 由周期管理员按权追原分配行、预算及到账依据 | 三期完整奖金周期。员工自助只展示本人已发布、已到可见时间且当前获权的工资单。[M20 工资单读取](../../../architecture/target/modules/m20.md) |
| F 税务、参缴与福利 | 29 | 按税务、参缴、福利责任分别核对评估、应缴、个人实扣、申报和机构结算 | 二期法定履行，并呈现目标架构中 M13 与工资、成本的相邻业务 |
| G 付款、人工成本与财务 | 25 | 支付经办人追踪每笔到账或退回。财务按原成本凭证分摊、过账、关账和更正 | 二期完成履行。三期可由奖金反查到账 |

[项目蓝图](../../../architecture/target/12-concept-architecture.md) · [三阶段及五项设计矩阵](../../../plans/223-compensation-payroll-roadmap.md#matrix) · [现行基本工资试算验收](../../../verification/223-basic-pay-trial.md)

### 3.1 五项架构设计的走查点

| 架构决定 | 一期重点 | 二期重点 | 三期重点 |
| --- | --- | --- | --- |
| 组成项与基准 | A02、A05、B03、B04 的月薪或年额原约定 | A04、A07、B09、B10、D04 的固定额、组合基准及确认数量 | A15、E16、E05、E29 的目标版本、个人基薪、绩效、服务期及封顶 |
| 适用、默认与授权 | A09、B01、B12、B15 的实际任期及获权候选 | A08、A23、B16 的条件组合、推荐顺序与来源变动 | E03、E04 的按人去重、冻结及变化 |
| 周期、名单、预算与个人授予 | B02、B08 的个人决定及原件 | B09、B10、B18、A26、B29、D40 的待遇及跨月采用 | E06 至 E15、E19 至 E28、E30 的预算、首次授予、改派、调薪转用及结案 |
| 规则组合与归集 | C06、C11、D06、D07 的原报价精度 | C13 至 C16、C25 至 C27、D09 至 D12、F04、F28 的归组、多主体和累计 | D05、D21、E14 的一次性授予与唯一消费 |
| 下发、采用及连续更正 | D03、D06、D19 的恢复、试算和取消 | D14、D16、D20、D29、D39、F29、G24、G25 的逐项更正、退款和查证 | E10、E11、E14、E21 的逐行原号恢复、授予及现金回查 |

本稿以现有蓝图与已命名的业务责任为边界。M03 提供岗位、职级和岗位预算上下文，M04 提供真实任期，M07、M08 提供确认的工时和缺勤，M17 提供确认绩效，M20 展示已发布工资单。法人等主数据由所属域维护，X02 提供适用和规则依据，X03 判定每次查看和办理权限。离散薪档、自动晋档和跨计划统一津贴标准按 220 约定留待实际制度启动。图中姓名、账户尾号、地区及金额为独立示例，可跨图核对的样例在业务路径中指明。税务、参缴与支付示例用于核对责任和状态，适用政策及渠道回执在对应实施阶段验证。[总体架构](../../../architecture/220-compensation-payroll-architecture.md) · [领域与状态合同](../../../architecture/target/10-ddd-and-state-contracts.md)

## 4 对标来源与复核范围

- 本地 PeopleSoft HRMS 9.1 只读对照采用 HR 薪酬、GP 费率代码、收入元素、运行结构、日历及原结果。可按上文的组件和样本键在授权环境打开。CubeBox 固定提交 `2deaf9276086f68e07aaa0c2cf7f35025046a9ee` 的 `docs/reference/payroll-108-peoplesoft-evidence.json` 记录 24 个本机配置组件、48 份详情快照，原文件 SHA-256 为 `14064683fb1163233828b321e714128e16d5661e107c21dbf7afd2cf45d32040`。图中 P01 至 P24 对应其组件编号。[逐页参照登记](../../assets/experience/224-payroll/design/catalog.json) · [本地组件、详情及原始摘要核对](../../../verification/data/224-payroll-prototype-rounds/local-sources.json)
- 运行、结果、员工工资单、银行与总账还参考同一固定提交的 `docs/reference/peoplesoft-payroll-008-local-evidence.json`。该件来自 CUBEBOX-WIN 上的 9.1 环境，记录 91 次观察、66 个不同组件，SHA-256 为 `9240ebba27bcb1d912efdeaa18364bf1d9c7ae6aaee0795fb41066e5ff08bddc`。图册按记录页、控制页或搜索页标注可证实的深度，例如一次性输入项采用搜索页证据。对标内容以这两份原件和逐页列出的手册为据，交付图均为本项目重新绘制。[资产登记](../../../assets/inventory.json)
- 任职薪酬和企业福利补充采用 9.1 PeopleBooks。周期治理和资金页主要依据官方文档，9.2.055 的参照已在各图单独标明。奖金、福利、税务和银行的实际运行结果分别归对应领域的验收记录。[Job Data 薪酬](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hhaw/htm/hhaw07.htm) · [9.1 浮动薪酬](https://docs.oracle.com/cd/E16071_01/hr91pbr0/eng/psbooks/hhvc/htm/hhvc03.htm) · [9.2.055 周期](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-ecompensation-manager-desktop/understanding-cycle-administration.html) · [9.2.055 资金](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.055/peoplesoft-human-resources-manage-variable-compensation/understanding-variable-compensation-funding.html) · [9.1 福利参与](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hbbn/htm/hbbn08.htm)

薪资组与按任职归组另据 PeopleSoft、SAP 的公开手册，逐图来源以 PSGROUP、SAPAREA 标记。奖金周期的 SAPVAR 标记指 SAP SuccessFactors Variable Pay 的公开文档。这三项为手册对标。[分组依据](#hr-pay-groups) · [奖金计划设置](#bonus-settings)

图册在 PeopleSoft 的任务、字段分组、对象关系和运行顺序上取参照，在本仓桌面上沿用顶栏、控制区、日期轴、正文滚动和返回上下文。比较基准包括人员名录、职级标准和现有工资工作台。同日原件、按现权裁剪、跨任职归集、连续更正、预算竞争、未知回执及对账分别按本仓合同设计。[共享体验](../../../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [按日对象准入](../../../specs/m02/121-dated-object-admission-matrix.md) · [现有工作台列表](../../../verification/data/223-payroll-workbench-list/list-100.png)

## 5 正常菜单、失败状态与原件的同行走查

HTML 的“按业务路径走查”提供以下有序路径。选中一条后，查看器的上一张、下一张按该路径前进。可在原图大小下核读具体金额、单位和日期。

| 路径 | 业务及分支 | 走查顺序 |
| --- | --- | --- |
| 共享工资规则如何预置 | 先按定义预置。D25 和 D02 对照同一缺口的两种角色视图。C23 复查前序和四月两个日期，D28 返回林禾主岗后继续试算。 | [C01](../../assets/experience/224-payroll/screens/C01.png) → [C04](../../assets/experience/224-payroll/screens/C04.png) → [C05](../../assets/experience/224-payroll/screens/C05.png) → [C06](../../assets/experience/224-payroll/screens/C06.png) → [C07](../../assets/experience/224-payroll/screens/C07.png) → [C13](../../assets/experience/224-payroll/screens/C13.png) → [C14](../../assets/experience/224-payroll/screens/C14.png) → [C21](../../assets/experience/224-payroll/screens/C21.png) → [D25](../../assets/experience/224-payroll/screens/D25.png) → [D02](../../assets/experience/224-payroll/screens/D02.png) → [C23](../../assets/experience/224-payroll/screens/C23.png) → [D28](../../assets/experience/224-payroll/screens/D28.png) → [D03](../../assets/experience/224-payroll/screens/D03.png) |
| 从个人月薪到首份试算 | 陈芮二月按 5,000 元月薪覆盖 10/20 天。HR 在 B11 查本人回执，核算员从 D06 到 B08 按权查原核定及当时薪标。 | [B01](../../assets/experience/224-payroll/screens/B01.png) → [B03](../../assets/experience/224-payroll/screens/B03.png) → [B20](../../assets/experience/224-payroll/screens/B20.png) → [B11](../../assets/experience/224-payroll/screens/B11.png) → [D06](../../assets/experience/224-payroll/screens/D06.png) → [B08](../../assets/experience/224-payroll/screens/B08.png) → [D19](../../assets/experience/224-payroll/screens/D19.png) |
| 制度生效、共享薪标与个人历史 | 先核对计划全期覆盖与三月空档，再走整版计划、薪标缩期及删除，最后查个人核定原采用。 | [A01](../../assets/experience/224-payroll/screens/A01.png) → [A05](../../assets/experience/224-payroll/screens/A05.png) → [A06](../../assets/experience/224-payroll/screens/A06.png) → [A19](../../assets/experience/224-payroll/screens/A19.png) → [A27](../../assets/experience/224-payroll/screens/A27.png) → [A02](../../assets/experience/224-payroll/screens/A02.png) → [A08](../../assets/experience/224-payroll/screens/A08.png) → [A23](../../assets/experience/224-payroll/screens/A23.png) → [A09](../../assets/experience/224-payroll/screens/A09.png) → [A11](../../assets/experience/224-payroll/screens/A11.png) → [A22](../../assets/experience/224-payroll/screens/A22.png) → [A25](../../assets/experience/224-payroll/screens/A25.png) → [A14](../../assets/experience/224-payroll/screens/A14.png) → [A13](../../assets/experience/224-payroll/screens/A13.png) → [A24](../../assets/experience/224-payroll/screens/A24.png) → [A10](../../assets/experience/224-payroll/screens/A10.png) → [B02](../../assets/experience/224-payroll/screens/B02.png) → [B05](../../assets/experience/224-payroll/screens/B05.png) → [B06](../../assets/experience/224-payroll/screens/B06.png) → [B07](../../assets/experience/224-payroll/screens/B07.png) → [B19](../../assets/experience/224-payroll/screens/B19.png) |
| 从任职待遇到据实计薪 | 交通津贴按人核给，核对四月跨岗合计、五月改派及按任职的对照。餐补和小时工资分别按数量计薪。 | [A04](../../assets/experience/224-payroll/screens/A04.png) → [A07](../../assets/experience/224-payroll/screens/A07.png) → [B09](../../assets/experience/224-payroll/screens/B09.png) → [A26](../../assets/experience/224-payroll/screens/A26.png) → [B29](../../assets/experience/224-payroll/screens/B29.png) → [D40](../../assets/experience/224-payroll/screens/D40.png) → [B10](../../assets/experience/224-payroll/screens/B10.png) → [D04](../../assets/experience/224-payroll/screens/D04.png) → [D31](../../assets/experience/224-payroll/screens/D31.png) → [B18](../../assets/experience/224-payroll/screens/B18.png) → [D26](../../assets/experience/224-payroll/screens/D26.png) → [D23](../../assets/experience/224-payroll/screens/D23.png) |
| 多任职完整核算与工资单 | 林禾四月两份任职按两个付款主体核计，同一笔个人缴费在主岗封存实扣。D24 和 D30 分别展示来源变化和工资单撤回的分支。 | [C02](../../assets/experience/224-payroll/screens/C02.png) → [C03](../../assets/experience/224-payroll/screens/C03.png) → [C15](../../assets/experience/224-payroll/screens/C15.png) → [D09](../../assets/experience/224-payroll/screens/D09.png) → [F04](../../assets/experience/224-payroll/screens/F04.png) → [D10](../../assets/experience/224-payroll/screens/D10.png) → [D24](../../assets/experience/224-payroll/screens/D24.png) → [D11](../../assets/experience/224-payroll/screens/D11.png) → [F28](../../assets/experience/224-payroll/screens/F28.png) → [D17](../../assets/experience/224-payroll/screens/D17.png) → [D18](../../assets/experience/224-payroll/screens/D18.png) → [D30](../../assets/experience/224-payroll/screens/D30.png) |
| 从年度名单到实际发放 | 林禾 GR-01 冻结后仍待预占。沿原目标、追加额度、预占、首次授予和工资消费查到同笔 20,000 元到账。 | [A15](../../assets/experience/224-payroll/screens/A15.png) → [E16](../../assets/experience/224-payroll/screens/E16.png) → [E02](../../assets/experience/224-payroll/screens/E02.png) → [E03](../../assets/experience/224-payroll/screens/E03.png) → [E04](../../assets/experience/224-payroll/screens/E04.png) → [E05](../../assets/experience/224-payroll/screens/E05.png) → [E06](../../assets/experience/224-payroll/screens/E06.png) → [E08](../../assets/experience/224-payroll/screens/E08.png) → [E07](../../assets/experience/224-payroll/screens/E07.png) → [E23](../../assets/experience/224-payroll/screens/E23.png) → [E10](../../assets/experience/224-payroll/screens/E10.png) → [D05](../../assets/experience/224-payroll/screens/D05.png) → [D21](../../assets/experience/224-payroll/screens/D21.png) → [E14](../../assets/experience/224-payroll/screens/E14.png) |
| 春季调薪与预算占用 | 沈妍月薪增加 500 元。本财年口径占用 4,500 元并确认一份后继月薪。E28 为独立年化池的拒绝分支。 | [E01](../../assets/experience/224-payroll/screens/E01.png) → [E26](../../assets/experience/224-payroll/screens/E26.png) → [E27](../../assets/experience/224-payroll/screens/E27.png) → [E13](../../assets/experience/224-payroll/screens/E13.png) → [E30](../../assets/experience/224-payroll/screens/E30.png) → [E28](../../assets/experience/224-payroll/screens/E28.png) |
| 连续更正与历史履行 | 比较前差额分别已确认与待办的情形。后段分别举例观察工资单替代、资金追收和会计差额。 | [D13](../../assets/experience/224-payroll/screens/D13.png) → [D14](../../assets/experience/224-payroll/screens/D14.png) → [D20](../../assets/experience/224-payroll/screens/D20.png) → [D15](../../assets/experience/224-payroll/screens/D15.png) → [D27](../../assets/experience/224-payroll/screens/D27.png) → [D29](../../assets/experience/224-payroll/screens/D29.png) → [D16](../../assets/experience/224-payroll/screens/D16.png) → [D22](../../assets/experience/224-payroll/screens/D22.png) → [G07](../../assets/experience/224-payroll/screens/G07.png) → [G12](../../assets/experience/224-payroll/screens/G12.png) |
| 从法定义务到机构回执 | 个税所得确认、申报与机构缴税逐项核对。F22 是独立直接执行样例。社保与公积金分别从对应账户申报，F28 复核四月实扣。 | [F01](../../assets/experience/224-payroll/screens/F01.png) → [F02](../../assets/experience/224-payroll/screens/F02.png) → [F03](../../assets/experience/224-payroll/screens/F03.png) → [F04](../../assets/experience/224-payroll/screens/F04.png) → [F05](../../assets/experience/224-payroll/screens/F05.png) → [F21](../../assets/experience/224-payroll/screens/F21.png) → [F06](../../assets/experience/224-payroll/screens/F06.png) → [F07](../../assets/experience/224-payroll/screens/F07.png) → [F22](../../assets/experience/224-payroll/screens/F22.png) → [F08](../../assets/experience/224-payroll/screens/F08.png) → [F10](../../assets/experience/224-payroll/screens/F10.png) → [F11](../../assets/experience/224-payroll/screens/F11.png) → [F28](../../assets/experience/224-payroll/screens/F28.png) → [F13](../../assets/experience/224-payroll/screens/F13.png) → [F24](../../assets/experience/224-payroll/screens/F24.png) → [F14](../../assets/experience/224-payroll/screens/F14.png) → [F29](../../assets/experience/224-payroll/screens/F29.png) |
| 企业福利与供应商结算 | 同一计划下区分企业报销、独立保险商理赔样例与家庭保费。BEN-PM-045 的 100 元已付款和 80 元待核沿原指令查看。 | [F15](../../assets/experience/224-payroll/screens/F15.png) → [F16](../../assets/experience/224-payroll/screens/F16.png) → [F17](../../assets/experience/224-payroll/screens/F17.png) → [F27](../../assets/experience/224-payroll/screens/F27.png) → [F18](../../assets/experience/224-payroll/screens/F18.png) → [F25](../../assets/experience/224-payroll/screens/F25.png) |
| 从净应付到银行与会计 | 先沿林禾主岗核对付款指令和分行回执，再分别核对机构未知出款，以及成本分摊、逐行过账和关闭后调整等独立示例。 | [G01](../../assets/experience/224-payroll/screens/G01.png) → [G02](../../assets/experience/224-payroll/screens/G02.png) → [G03](../../assets/experience/224-payroll/screens/G03.png) → [G04](../../assets/experience/224-payroll/screens/G04.png) → [G05](../../assets/experience/224-payroll/screens/G05.png) → [G06](../../assets/experience/224-payroll/screens/G06.png) → [G25](../../assets/experience/224-payroll/screens/G25.png) → [G08](../../assets/experience/224-payroll/screens/G08.png) → [G20](../../assets/experience/224-payroll/screens/G20.png) → [G09](../../assets/experience/224-payroll/screens/G09.png) → [G14](../../assets/experience/224-payroll/screens/G14.png) → [G10](../../assets/experience/224-payroll/screens/G10.png) → [G11](../../assets/experience/224-payroll/screens/G11.png) → [G18](../../assets/experience/224-payroll/screens/G18.png) → [G13](../../assets/experience/224-payroll/screens/G13.png) → [G19](../../assets/experience/224-payroll/screens/G19.png) → [G12](../../assets/experience/224-payroll/screens/G12.png) |
| 同公司两份任职按不同日历发薪 | 许澄两岗四月分别应计 8,000.00 元、800.00 元，原日历计划支付日为 2027-05-10、2027-05-15。C28 对照只可看主岗的同一工资期。 | [C02](../../assets/experience/224-payroll/screens/C02.png) → [C14](../../assets/experience/224-payroll/screens/C14.png) → [C27](../../assets/experience/224-payroll/screens/C27.png) → [C25](../../assets/experience/224-payroll/screens/C25.png) → [C26](../../assets/experience/224-payroll/screens/C26.png) → [C28](../../assets/experience/224-payroll/screens/C28.png) |
| 同额更正到工资单与成本 | RT-015 的基本工资增加 200 元、津贴减少 200 元。核算员逐项确认，员工查替代工资单，财务在开放期逐项调整。 | [D14](../../assets/experience/224-payroll/screens/D14.png) → [D29](../../assets/experience/224-payroll/screens/D29.png) → [D39](../../assets/experience/224-payroll/screens/D39.png) → [G24](../../assets/experience/224-payroll/screens/G24.png) |
| 奖金发薪任职的更正 | 有权人在原授予上核对消费状态。E25 可办未消费的改派，E24 为已经到账的另一分支。 | [E03](../../assets/experience/224-payroll/screens/E03.png) → [E23](../../assets/experience/224-payroll/screens/E23.png) → [D05](../../assets/experience/224-payroll/screens/D05.png) → [E25](../../assets/experience/224-payroll/screens/E25.png) → [E24](../../assets/experience/224-payroll/screens/E24.png) |
| 运营部兼岗调薪与失权 | 031 联合验收预期。陈禾的计划 A 调薪、首次定薪及三种保存顺序分别使用独立样本。仅余职务读权时返回同一兼岗。 | [B25](../../assets/experience/224-payroll/screens/B25.png) → [B26](../../assets/experience/224-payroll/screens/B26.png) → [B22](../../assets/experience/224-payroll/screens/B22.png) → [B12](../../assets/experience/224-payroll/screens/B12.png) → [B27](../../assets/experience/224-payroll/screens/B27.png) → [B28](../../assets/experience/224-payroll/screens/B28.png) |

## 6 蓝图覆盖与验收场景

覆盖单位取自当前分支的目标模块对象表。M09 至 M15 共 51 组对象，每组至少对应一张有办理、采用或核查意义的原型。同一页可承载多个对象，后台内部事实通过有权限的来源、状态或回执呈现。预算、名单及分配另由 222 的五个验收场景覆盖。下表链接到原场景的独立预期。所列页面提供设计走查位置，写入次数、并发、权限和资金结果均须在实施时以真实系统复验。[目标对象登记](../../../architecture/target/data/business-modules.json) · [51 组对象逐项对照](../../assets/experience/224-payroll/design/coverage.json)

| 合同场景 | 要核对的业务结果 | 原型 |
| --- | --- | --- |
| [M09-AC-001](../../../specs/m09/211-compensation-configuration.md#m09-ac-001) | 两份计划、两项组成与共享职级标准 | [A01](../../assets/experience/224-payroll/screens/A01.png) · [A02](../../assets/experience/224-payroll/screens/A02.png) · [A03](../../assets/experience/224-payroll/screens/A03.png) · [A05](../../assets/experience/224-payroll/screens/A05.png) · [A06](../../assets/experience/224-payroll/screens/A06.png) · [A15](../../assets/experience/224-payroll/screens/A15.png) · [A19](../../assets/experience/224-payroll/screens/A19.png) · [A23](../../assets/experience/224-payroll/screens/A23.png) · [A26](../../assets/experience/224-payroll/screens/A26.png) |
| [M09-AC-002](../../../specs/m09/211-compensation-configuration.md#m09-ac-002) | 未来薪带与原计划采用 | [A02](../../assets/experience/224-payroll/screens/A02.png) · [A10](../../assets/experience/224-payroll/screens/A10.png) · [A13](../../assets/experience/224-payroll/screens/A13.png) |
| [M09-AC-003](../../../specs/m09/211-compensation-configuration.md#m09-ac-003) | 更正同日薪带及删除误增版本 | [A10](../../assets/experience/224-payroll/screens/A10.png) · [A13](../../assets/experience/224-payroll/screens/A13.png) · [A24](../../assets/experience/224-payroll/screens/A24.png) |
| [M09-AC-004](../../../specs/m09/211-compensation-configuration.md#m09-ac-004) | 指导值越界、比例基准与半分 | [A07](../../assets/experience/224-payroll/screens/A07.png) · [A15](../../assets/experience/224-payroll/screens/A15.png) · [A17](../../assets/experience/224-payroll/screens/A17.png) · [E16](../../assets/experience/224-payroll/screens/E16.png) · [E29](../../assets/experience/224-payroll/screens/E29.png) |
| [M09-AC-005](../../../specs/m09/211-compensation-configuration.md#m09-ac-005) | 共享薪带、覆盖日期及引用冲突 | [A05](../../assets/experience/224-payroll/screens/A05.png) · [A06](../../assets/experience/224-payroll/screens/A06.png) · [A08](../../assets/experience/224-payroll/screens/A08.png) · [A14](../../assets/experience/224-payroll/screens/A14.png) · [A19](../../assets/experience/224-payroll/screens/A19.png) · [A27](../../assets/experience/224-payroll/screens/A27.png) · [A20](../../assets/experience/224-payroll/screens/A20.png) |
| [M09-AC-006](../../../specs/m09/211-compensation-configuration.md#m09-ac-006) | 目录授权与金额、版本读权 | [A18](../../assets/experience/224-payroll/screens/A18.png) · [B12](../../assets/experience/224-payroll/screens/B12.png) · [B22](../../assets/experience/224-payroll/screens/B22.png) · [A25](../../assets/experience/224-payroll/screens/A25.png) |
| [M09-AC-007](../../../specs/m09/211-compensation-configuration.md#m09-ac-007) | 并发、取消及按原号恢复 | [A16](../../assets/experience/224-payroll/screens/A16.png) · [B11](../../assets/experience/224-payroll/screens/B11.png) · [B13](../../assets/experience/224-payroll/screens/B13.png) · [B20](../../assets/experience/224-payroll/screens/B20.png) · [B21](../../assets/experience/224-payroll/screens/B21.png) |
| [M09-AC-008](../../../specs/m09/211-compensation-configuration.md#m09-ac-008) | 收窄引用、全期阻断及后续版本 | [A11](../../assets/experience/224-payroll/screens/A11.png) · [A25](../../assets/experience/224-payroll/screens/A25.png) · [A14](../../assets/experience/224-payroll/screens/A14.png) · [A16](../../assets/experience/224-payroll/screens/A16.png) · [A22](../../assets/experience/224-payroll/screens/A22.png) |
| [M09-AC-009](../../../specs/m09/215-assignment-base-pay.md#m09-ac-009) | 个人日期轴与制度子段 | [B02](../../assets/experience/224-payroll/screens/B02.png) · [B08](../../assets/experience/224-payroll/screens/B08.png) · [B23](../../assets/experience/224-payroll/screens/B23.png) |
| [M09-AC-010](../../../specs/m09/215-assignment-base-pay.md#m09-ac-010) | 同一金额在两个有效期的边界 | [B14](../../assets/experience/224-payroll/screens/B14.png) · [A06](../../assets/experience/224-payroll/screens/A06.png) · [B16](../../assets/experience/224-payroll/screens/B16.png) |
| [M09-AC-011](../../../specs/m09/215-assignment-base-pay.md#m09-ac-011) | 主兼岗、候选与再聘 | [A09](../../assets/experience/224-payroll/screens/A09.png) · [B01](../../assets/experience/224-payroll/screens/B01.png) · [B12](../../assets/experience/224-payroll/screens/B12.png) · [B15](../../assets/experience/224-payroll/screens/B15.png) · [E17](../../assets/experience/224-payroll/screens/E17.png) · [B25](../../assets/experience/224-payroll/screens/B25.png) · [B26](../../assets/experience/224-payroll/screens/B26.png) |
| [M09-AC-012](../../../specs/m09/215-assignment-base-pay.md#m09-ac-012) | 原笔更正、期间插入与撤去 | [B05](../../assets/experience/224-payroll/screens/B05.png) · [B06](../../assets/experience/224-payroll/screens/B06.png) · [B07](../../assets/experience/224-payroll/screens/B07.png) · [B19](../../assets/experience/224-payroll/screens/B19.png) · [B21](../../assets/experience/224-payroll/screens/B21.png) · [B23](../../assets/experience/224-payroll/screens/B23.png) · [B24](../../assets/experience/224-payroll/screens/B24.png) |
| [M09-AC-013](../../../specs/m09/215-assignment-base-pay.md#m09-ac-013) | 草稿变化、原依据与失权 | [B08](../../assets/experience/224-payroll/screens/B08.png) · [B12](../../assets/experience/224-payroll/screens/B12.png) · [B16](../../assets/experience/224-payroll/screens/B16.png) · [B22](../../assets/experience/224-payroll/screens/B22.png) · [B25](../../assets/experience/224-payroll/screens/B25.png) · [B27](../../assets/experience/224-payroll/screens/B27.png) |
| [M09-AC-014](../../../specs/m09/215-assignment-base-pay.md#m09-ac-014) | 取消、并发及提交结果恢复 | [B11](../../assets/experience/224-payroll/screens/B11.png) · [B13](../../assets/experience/224-payroll/screens/B13.png) · [A16](../../assets/experience/224-payroll/screens/A16.png) · [B20](../../assets/experience/224-payroll/screens/B20.png) · [B21](../../assets/experience/224-payroll/screens/B21.png) · [B22](../../assets/experience/224-payroll/screens/B22.png) · [B27](../../assets/experience/224-payroll/screens/B27.png) · [B28](../../assets/experience/224-payroll/screens/B28.png) |
| [M09-AC-015](../../../specs/m09/222-compensation-cycle-allocation.md#m09-ac-015) | 组合资格、按人去重与唯一任职 | [A08](../../assets/experience/224-payroll/screens/A08.png) · [E03](../../assets/experience/224-payroll/screens/E03.png) · [E04](../../assets/experience/224-payroll/screens/E04.png) · [E23](../../assets/experience/224-payroll/screens/E23.png) · [E29](../../assets/experience/224-payroll/screens/E29.png) |
| [M09-AC-016](../../../specs/m09/222-compensation-cycle-allocation.md#m09-ac-016) | 建议封顶与预算缺口 | [E05](../../assets/experience/224-payroll/screens/E05.png) · [E07](../../assets/experience/224-payroll/screens/E07.png) · [E08](../../assets/experience/224-payroll/screens/E08.png) · [E23](../../assets/experience/224-payroll/screens/E23.png) · [E26](../../assets/experience/224-payroll/screens/E26.png) · [E27](../../assets/experience/224-payroll/screens/E27.png) · [E28](../../assets/experience/224-payroll/screens/E28.png) |
| [M09-AC-017](../../../specs/m09/222-compensation-cycle-allocation.md#m09-ac-017) | 两人竞争预占及转授 | [E06](../../assets/experience/224-payroll/screens/E06.png) · [E10](../../assets/experience/224-payroll/screens/E10.png) · [E15](../../assets/experience/224-payroll/screens/E15.png) · [E19](../../assets/experience/224-payroll/screens/E19.png) · [E23](../../assets/experience/224-payroll/screens/E23.png) · [E13](../../assets/experience/224-payroll/screens/E13.png) · [E30](../../assets/experience/224-payroll/screens/E30.png) |
| [M09-AC-018](../../../specs/m09/222-compensation-cycle-allocation.md#m09-ac-018) | 批中已成、待补及结果未知 | [E07](../../assets/experience/224-payroll/screens/E07.png) · [E10](../../assets/experience/224-payroll/screens/E10.png) · [E11](../../assets/experience/224-payroll/screens/E11.png) · [E21](../../assets/experience/224-payroll/screens/E21.png) · [E20](../../assets/experience/224-payroll/screens/E20.png) · [E23](../../assets/experience/224-payroll/screens/E23.png) |
| [M09-AC-019](../../../specs/m09/222-compensation-cycle-allocation.md#m09-ac-019) | 父子池并发拨付及退拨界限 | [E06](../../assets/experience/224-payroll/screens/E06.png) · [E15](../../assets/experience/224-payroll/screens/E15.png) |
| [M10-AC-001](../../../specs/m10/221-award-delivery-adoption.md#m10-ac-001) | 预置映射、月薪试算及取消 | [C06](../../assets/experience/224-payroll/screens/C06.png) · [C14](../../assets/experience/224-payroll/screens/C14.png) · [C21](../../assets/experience/224-payroll/screens/C21.png) · [B03](../../assets/experience/224-payroll/screens/B03.png) · [D03](../../assets/experience/224-payroll/screens/D03.png) · [D06](../../assets/experience/224-payroll/screens/D06.png) · [D19](../../assets/experience/224-payroll/screens/D19.png) · [C22](../../assets/experience/224-payroll/screens/C22.png) · [C23](../../assets/experience/224-payroll/screens/C23.png) · [D28](../../assets/experience/224-payroll/screens/D28.png) · [D38](../../assets/experience/224-payroll/screens/D38.png) |
| [M10-AC-002](../../../specs/m10/221-award-delivery-adoption.md#m10-ac-002) | 年额中间精度与频率冲突 | [B04](../../assets/experience/224-payroll/screens/B04.png) · [C11](../../assets/experience/224-payroll/screens/C11.png) · [C19](../../assets/experience/224-payroll/screens/C19.png) · [D07](../../assets/experience/224-payroll/screens/D07.png) · [B24](../../assets/experience/224-payroll/screens/B24.png) |
| [M10-AC-003](../../../specs/m10/221-award-delivery-adoption.md#m10-ac-003) | 多日历、归集及唯一实扣 | [C03](../../assets/experience/224-payroll/screens/C03.png) · [C15](../../assets/experience/224-payroll/screens/C15.png) · [D09](../../assets/experience/224-payroll/screens/D09.png) · [D10](../../assets/experience/224-payroll/screens/D10.png) · [D11](../../assets/experience/224-payroll/screens/D11.png) · [C24](../../assets/experience/224-payroll/screens/C24.png) · [F28](../../assets/experience/224-payroll/screens/F28.png) · [C25](../../assets/experience/224-payroll/screens/C25.png) · [C26](../../assets/experience/224-payroll/screens/C26.png) · [C27](../../assets/experience/224-payroll/screens/C27.png) · [C28](../../assets/experience/224-payroll/screens/C28.png) · [A26](../../assets/experience/224-payroll/screens/A26.png) · [B29](../../assets/experience/224-payroll/screens/B29.png) · [D40](../../assets/experience/224-payroll/screens/D40.png) |
| [M10-AC-004](../../../specs/m10/221-award-delivery-adoption.md#m10-ac-004) | 连续更正的确认顺序 | [D14](../../assets/experience/224-payroll/screens/D14.png) · [D15](../../assets/experience/224-payroll/screens/D15.png) · [D20](../../assets/experience/224-payroll/screens/D20.png) · [D29](../../assets/experience/224-payroll/screens/D29.png) · [D39](../../assets/experience/224-payroll/screens/D39.png) · [G24](../../assets/experience/224-payroll/screens/G24.png) |
| [M10-AC-005](../../../specs/m10/221-award-delivery-adoption.md#m10-ac-005) | 一次性消费与来源乱序 | [D03](../../assets/experience/224-payroll/screens/D03.png) · [D05](../../assets/experience/224-payroll/screens/D05.png) · [D21](../../assets/experience/224-payroll/screens/D21.png) · [E14](../../assets/experience/224-payroll/screens/E14.png) · [E23](../../assets/experience/224-payroll/screens/E23.png) · [E25](../../assets/experience/224-payroll/screens/E25.png) · [E24](../../assets/experience/224-payroll/screens/E24.png) |

| 目标模块 | 对象组 | 页面入口 |
| --- | ---: | --- |
| [M09 目标对象](../../../architecture/target/modules/m09.md) | 3 | [A01](../../assets/experience/224-payroll/screens/A01.png) · [B02](../../assets/experience/224-payroll/screens/B02.png) · [D03](../../assets/experience/224-payroll/screens/D03.png) |
| [M10 目标对象](../../../architecture/target/modules/m10.md) | 15 | [C01](../../assets/experience/224-payroll/screens/C01.png) · [D01](../../assets/experience/224-payroll/screens/D01.png) · [D11](../../assets/experience/224-payroll/screens/D11.png) |
| [M11 目标对象](../../../architecture/target/modules/m11.md) | 9 | [F01](../../assets/experience/224-payroll/screens/F01.png) · [F04](../../assets/experience/224-payroll/screens/F04.png) · [F07](../../assets/experience/224-payroll/screens/F07.png) |
| [M12 目标对象](../../../architecture/target/modules/m12.md) | 8 | [F08](../../assets/experience/224-payroll/screens/F08.png) · [F12](../../assets/experience/224-payroll/screens/F12.png) · [F14](../../assets/experience/224-payroll/screens/F14.png) |
| [M13 目标对象](../../../architecture/target/modules/m13.md) | 6 | [F15](../../assets/experience/224-payroll/screens/F15.png) · [F16](../../assets/experience/224-payroll/screens/F16.png) · [F18](../../assets/experience/224-payroll/screens/F18.png) |
| [M14 目标对象](../../../architecture/target/modules/m14.md) | 6 | [G01](../../assets/experience/224-payroll/screens/G01.png) · [G03](../../assets/experience/224-payroll/screens/G03.png) · [G08](../../assets/experience/224-payroll/screens/G08.png) |
| [M15 目标对象](../../../architecture/target/modules/m15.md) | 4 | [G09](../../assets/experience/224-payroll/screens/G09.png) · [G11](../../assets/experience/224-payroll/screens/G11.png) · [G13](../../assets/experience/224-payroll/screens/G13.png) |

<a id="plates"></a>

## 7 逐页原型索引

每个链接直接打开 1440 × 900 PNG。“更多操作”等图中控件用于说明产品页面。按角色与业务路径逐项翻图请使用 HTML 图册。

### 7.1 A 制度与薪标

[全阶段缩略总览](../../../verification/data/224-payroll-maintenance-alignment/A-plates.png) · [逐图检查](../../../verification/data/224-payroll-maintenance-alignment/A-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [A01 薪酬计划](../../assets/experience/224-payroll/screens/A01.png) | [A02 专业人员月薪计划](../../assets/experience/224-payroll/screens/A02.png) | [A03 新建薪酬计划](../../assets/experience/224-payroll/screens/A03.png) |
| [A04 调整计划组成](../../assets/experience/224-payroll/screens/A04.png) | [A05 职级薪酬标准](../../assets/experience/224-payroll/screens/A05.png) | [A06 维护职级薪酬标准](../../assets/experience/224-payroll/screens/A06.png) |
| [A07 比例与基准组](../../assets/experience/224-payroll/screens/A07.png) | [A08 适用条件与排除](../../assets/experience/224-payroll/screens/A08.png) | [A09 计划推荐与候选依据](../../assets/experience/224-payroll/screens/A09.png) |
| [A10 制度历史与保存时依据](../../assets/experience/224-payroll/screens/A10.png) | [A11 更正年薪标准适用期限](../../assets/experience/224-payroll/screens/A11.png) | [A12 岗位预算报价](../../assets/experience/224-payroll/screens/A12.png) |
| [A13 删除薪标记录 · 前版接管](../../assets/experience/224-payroll/screens/A13.png) | [A14 缩短薪标期限 · 引用缺口](../../assets/experience/224-payroll/screens/A14.png) | [A15 管理年薪计划与基准校验](../../assets/experience/224-payroll/screens/A15.png) |
| [A16 更正草稿遇到制度变化](../../assets/experience/224-payroll/screens/A16.png) | [A17 指导月薪超出薪带](../../assets/experience/224-payroll/screens/A17.png) | [A18 职级目录 · P5](../../assets/experience/224-payroll/screens/A18.png) |
| [A19 为基本工资选择两份职级标准](../../assets/experience/224-payroll/screens/A19.png) | [A20 本口径已有职级标准](../../assets/experience/224-payroll/screens/A20.png) | [A21 薪酬计划查询暂时失败](../../assets/experience/224-payroll/screens/A21.png) |
| [A22 新增年薪标准后续版本](../../assets/experience/224-payroll/screens/A22.png) | [A23 维护合格计划的推荐顺序](../../assets/experience/224-payroll/screens/A23.png) | [A24 删除薪标记录 · 原日空档](../../assets/experience/224-payroll/screens/A24.png) |
| [A25 薪标期限更正未保存](../../assets/experience/224-payroll/screens/A25.png) | [A26 设置按人享受的月津贴](../../assets/experience/224-payroll/screens/A26.png) | [A27 薪标中途断档的计划草稿](../../assets/experience/224-payroll/screens/A27.png) |

### 7.2 B 任职定薪与待遇

[全阶段缩略总览](../../../verification/data/224-payroll-core-decisions/B-plates.png) · [逐图检查](../../../verification/data/224-payroll-core-decisions/B-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [B01 人员名录](../../assets/experience/224-payroll/screens/B01.png) | [B02 林禾 · 任职薪酬](../../assets/experience/224-payroll/screens/B02.png) | [B03 首次定薪](../../assets/experience/224-payroll/screens/B03.png) |
| [B04 核定职级基本年薪](../../assets/experience/224-payroll/screens/B04.png) | [B05 调薪与补录](../../assets/experience/224-payroll/screens/B05.png) | [B06 更正本次核定](../../assets/experience/224-payroll/screens/B06.png) |
| [B07 撤去本次核定](../../assets/experience/224-payroll/screens/B07.png) | [B08 薪酬核定原件](../../assets/experience/224-payroll/screens/B08.png) | [B09 核给固定津贴](../../assets/experience/224-payroll/screens/B09.png) |
| [B10 按出勤享受餐补](../../assets/experience/224-payroll/screens/B10.png) | [B11 核定提交结果](../../assets/experience/224-payroll/screens/B11.png) | [B12 陈禾 · 职务信息](../../assets/experience/224-payroll/screens/B12.png) |
| [B13 离开调薪表单](../../assets/experience/224-payroll/screens/B13.png) | [B14 核定金额超出当日薪带](../../assets/experience/224-payroll/screens/B14.png) | [B15 再聘后的首次定薪](../../assets/experience/224-payroll/screens/B15.png) |
| [B16 工资更正遇到同日薪标修订](../../assets/experience/224-payroll/screens/B16.png) | [B17 晋升与调薪办理进度](../../assets/experience/224-payroll/screens/B17.png) | [B18 核定小时单价](../../assets/experience/224-payroll/screens/B18.png) |
| [B19 补录与撤去后的个人工资轴](../../assets/experience/224-payroll/screens/B19.png) | [B20 个人核定结果待确认](../../assets/experience/224-payroll/screens/B20.png) | [B21 同日已有核定](../../assets/experience/224-payroll/screens/B21.png) |
| [B22 陈禾 · 任职薪酬](../../assets/experience/224-payroll/screens/B22.png) | [B23 未来首笔与当前任期](../../assets/experience/224-payroll/screens/B23.png) | [B24 从年薪调整为月薪](../../assets/experience/224-payroll/screens/B24.png) |
| [B25 陈禾 · 调整个人基本月薪](../../assets/experience/224-payroll/screens/B25.png) | [B26 陈禾 · 尚未定薪](../../assets/experience/224-payroll/screens/B26.png) | [B27 本人调薪回执](../../assets/experience/224-payroll/screens/B27.png) |
| [B28 陈禾 · 调薪已保存](../../assets/experience/224-payroll/screens/B28.png) | [B29 核给按人享受的交通津贴](../../assets/experience/224-payroll/screens/B29.png) |  |

### 7.3 C 工资规则与日历

[全阶段缩略总览](../../../verification/data/224-payroll-maintenance-alignment/C-plates.png) · [逐图检查](../../../verification/data/224-payroll-maintenance-alignment/C-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [C01 工资配置](../../assets/experience/224-payroll/screens/C01.png) | [C02 支付实体与工资组](../../assets/experience/224-payroll/screens/C02.png) | [C03 任职计薪归属与分配](../../assets/experience/224-payroll/screens/C03.png) |
| [C04 工资项目](../../assets/experience/224-payroll/screens/C04.png) | [C05 基本工资 · 计算定义](../../assets/experience/224-payroll/screens/C05.png) | [C06 薪酬组成项与工资项目](../../assets/experience/224-payroll/screens/C06.png) |
| [C07 映射改版影响](../../assets/experience/224-payroll/screens/C07.png) | [C08 元素组与适用资格](../../assets/experience/224-payroll/screens/C08.png) | [C09 公式与生成条件](../../assets/experience/224-payroll/screens/C09.png) |
| [C10 计件工资分档与查表](../../assets/experience/224-payroll/screens/C10.png) | [C11 分段、频率与舍入](../../assets/experience/224-payroll/screens/C11.png) | [C12 累计指标与指标组](../../assets/experience/224-payroll/screens/C12.png) |
| [C13 处理区段与运行类型](../../assets/experience/224-payroll/screens/C13.png) | [C14 工资期与工资日历](../../assets/experience/224-payroll/screens/C14.png) | [C15 日历组与本次核算范围](../../assets/experience/224-payroll/screens/C15.png) |
| [C16 工资流程定义](../../assets/experience/224-payroll/screens/C16.png) | [C17 变更触发与影响策略](../../assets/experience/224-payroll/screens/C17.png) | [C18 扣减项目与欠扣处理](../../assets/experience/224-payroll/screens/C18.png) |
| [C19 来源频率与计薪规则冲突](../../assets/experience/224-payroll/screens/C19.png) | [C20 首次建立工资期](../../assets/experience/224-payroll/screens/C20.png) | [C21 工资配置覆盖检查](../../assets/experience/224-payroll/screens/C21.png) |
| [C22 两条工资项目对应同时命中](../../assets/experience/224-payroll/screens/C22.png) | [C23 补齐映射后的覆盖结果](../../assets/experience/224-payroll/screens/C23.png) | [C24 同一任职的付款分配不足](../../assets/experience/224-payroll/screens/C24.png) |
| [C25 同公司主岗与兼岗分别归组](../../assets/experience/224-payroll/screens/C25.png) | [C26 两本工资日历的四月试算](../../assets/experience/224-payroll/screens/C26.png) | [C27 归组待确定](../../assets/experience/224-payroll/screens/C27.png) |
| [C28 四月基本工资试算](../../assets/experience/224-payroll/screens/C28.png) |  |  |

### 7.4 D 核算、追溯与工资单

[全阶段缩略总览](../../../verification/data/224-payroll-core-decisions/D-plates.png) · [逐图检查](../../../verification/data/224-payroll-core-decisions/D-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [D01 工资工作台](../../assets/experience/224-payroll/screens/D01.png) | [D02 工资期准备检查](../../assets/experience/224-payroll/screens/D02.png) | [D03 来源采用与前序恢复](../../assets/experience/224-payroll/screens/D03.png) |
| [D04 工时、缺勤与工资输入](../../assets/experience/224-payroll/screens/D04.png) | [D05 一次性工资输入](../../assets/experience/224-payroll/screens/D05.png) | [D06 基本月薪试算](../../assets/experience/224-payroll/screens/D06.png) |
| [D07 基本年薪试算](../../assets/experience/224-payroll/screens/D07.png) | [D08 工资运行监控](../../assets/experience/224-payroll/screens/D08.png) | [D09 日历完整性检查](../../assets/experience/224-payroll/screens/D09.png) |
| [D10 跨任职工资核对](../../assets/experience/224-payroll/screens/D10.png) | [D11 正式封存核对](../../assets/experience/224-payroll/screens/D11.png) | [D12 工资累计明细](../../assets/experience/224-payroll/screens/D12.png) |
| [D13 追溯事项](../../assets/experience/224-payroll/screens/D13.png) | [D14 连续更正与差额](../../assets/experience/224-payroll/screens/D14.png) | [D15 原规则重演与重算](../../assets/experience/224-payroll/screens/D15.png) |
| [D16 非周期补发](../../assets/experience/224-payroll/screens/D16.png) | [D17 工资单发布](../../assets/experience/224-payroll/screens/D17.png) | [D18 我的工资单](../../assets/experience/224-payroll/screens/D18.png) |
| [D19 取消基本工资试算](../../assets/experience/224-payroll/screens/D19.png) | [D20 待办更正合并后首次确认](../../assets/experience/224-payroll/screens/D20.png) | [D21 一次性消费与来源恢复](../../assets/experience/224-payroll/screens/D21.png) |
| [D22 工资单撤回与替代](../../assets/experience/224-payroll/screens/D22.png) | [D23 离职结算与跨午夜工时](../../assets/experience/224-payroll/screens/D23.png) | [D24 封存前来源已变化](../../assets/experience/224-payroll/screens/D24.png) |
| [D25 任职输入待补](../../assets/experience/224-payroll/screens/D25.png) | [D26 小时工资与已应用步骤](../../assets/experience/224-payroll/screens/D26.png) | [D27 原运行依据与重演条件](../../assets/experience/224-payroll/screens/D27.png) |
| [D28 配置补齐后回到原任职](../../assets/experience/224-payroll/screens/D28.png) | [D29 同额重新认定](../../assets/experience/224-payroll/screens/D29.png) | [D30 工资单暂不可查看](../../assets/experience/224-payroll/screens/D30.png) |
| [D31 餐补数量为零或尚未确认](../../assets/experience/224-payroll/screens/D31.png) | [D32 启动日历组工资试算](../../assets/experience/224-payroll/screens/D32.png) | [D33 运行异常与单元恢复](../../assets/experience/224-payroll/screens/D33.png) |
| [D34 工资单模板与收入明细](../../assets/experience/224-payroll/screens/D34.png) | [D35 任职试算记录](../../assets/experience/224-payroll/screens/D35.png) | [D36 工资期名单没有匹配任职](../../assets/experience/224-payroll/screens/D36.png) |
| [D37 工资期名单读取失败](../../assets/experience/224-payroll/screens/D37.png) | [D38 试算结果待确认](../../assets/experience/224-payroll/screens/D38.png) | [D39 更正后的工资单明细](../../assets/experience/224-payroll/screens/D39.png) |
| [D40 跨日历核对月津贴](../../assets/experience/224-payroll/screens/D40.png) |  |  |

### 7.5 E 调薪与奖金周期

[全阶段缩略总览](../../../verification/data/224-payroll-core-decisions/E-plates.png) · [逐图检查](../../../verification/data/224-payroll-core-decisions/E-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [E01 调薪与奖金周期](../../assets/experience/224-payroll/screens/E01.png) | [E02 建立年度奖金周期](../../assets/experience/224-payroll/screens/E02.png) | [E03 周期名单与资格](../../assets/experience/224-payroll/screens/E03.png) |
| [E04 冻结名单后的变化](../../assets/experience/224-payroll/screens/E04.png) | [E05 个人奖金建议](../../assets/experience/224-payroll/screens/E05.png) | [E06 分配预算池](../../assets/experience/224-payroll/screens/E06.png) |
| [E07 经理分配工作表](../../assets/experience/224-payroll/screens/E07.png) | [E08 预算不足处理](../../assets/experience/224-payroll/screens/E08.png) | [E09 预算策略与尾分](../../assets/experience/224-payroll/screens/E09.png) |
| [E10 逐行确认与失败恢复](../../assets/experience/224-payroll/screens/E10.png) | [E11 更正已授予奖金](../../assets/experience/224-payroll/screens/E11.png) | [E12 关闭周期](../../assets/experience/224-payroll/screens/E12.png) |
| [E13 周期调薪落个人决定](../../assets/experience/224-payroll/screens/E13.png) | [E14 从工资行追到年度授予](../../assets/experience/224-payroll/screens/E14.png) | [E15 并发预占与父子池退拨](../../assets/experience/224-payroll/screens/E15.png) |
| [E16 年度奖金制度](../../assets/experience/224-payroll/screens/E16.png) | [E17 按任职建册](../../assets/experience/224-payroll/screens/E17.png) | [E18 预警型池的超额分配](../../assets/experience/224-payroll/screens/E18.png) |
| [E19 取消未转授的预占](../../assets/experience/224-payroll/screens/E19.png) | [E20 关闭回执与逐行去向](../../assets/experience/224-payroll/screens/E20.png) | [E21 查明原授予结果](../../assets/experience/224-payroll/screens/E21.png) |
| [E22 撤去已授予奖金](../../assets/experience/224-payroll/screens/E22.png) | [E23 确认首次奖金授予](../../assets/experience/224-payroll/screens/E23.png) | [E24 变更已授予奖金的发薪任职](../../assets/experience/224-payroll/screens/E24.png) |
| [E25 更正尚未消费奖金的发薪任职](../../assets/experience/224-payroll/screens/E25.png) | [E26 设置调薪预算口径](../../assets/experience/224-payroll/screens/E26.png) | [E27 分配春季调薪额度](../../assets/experience/224-payroll/screens/E27.png) |
| [E28 年化调薪额度不足](../../assets/experience/224-payroll/screens/E28.png) | [E29 核对冻结时的奖金目标](../../assets/experience/224-payroll/screens/E29.png) | [E30 查回周期调薪回执](../../assets/experience/224-payroll/screens/E30.png) |

### 7.6 F 税务、参缴与福利

[全阶段缩略总览](../../../verification/data/224-payroll-prototype-revision/F-plates.png) · [逐图检查](../../../verification/data/224-payroll-core-decisions/F-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [F01 扣缴义务人登记](../../assets/experience/224-payroll/screens/F01.png) | [F02 个人税收身份与扣除](../../assets/experience/224-payroll/screens/F02.png) | [F03 个税政策与所得分类](../../assets/experience/224-payroll/screens/F03.png) |
| [F04 个税评估与税务累计](../../assets/experience/224-payroll/screens/F04.png) | [F05 所得逐项确认与付款条件](../../assets/experience/224-payroll/screens/F05.png) | [F06 个税扣缴申报与更正](../../assets/experience/224-payroll/screens/F06.png) |
| [F07 税款应缴与机构结算](../../assets/experience/224-payroll/screens/F07.png) | [F08 参缴经办账户与登记](../../assets/experience/224-payroll/screens/F08.png) | [F09 参保与缴存关系](../../assets/experience/224-payroll/screens/F09.png) |
| [F10 缴费政策与基数核定](../../assets/experience/224-payroll/screens/F10.png) | [F11 应缴义务与全量更正](../../assets/experience/224-payroll/screens/F11.png) | [F12 个人缴费扣收与余额](../../assets/experience/224-payroll/screens/F12.png) |
| [F13 参缴申报与逐项回执](../../assets/experience/224-payroll/screens/F13.png) | [F14 经办机构实缴与退款](../../assets/experience/224-payroll/screens/F14.png) | [F15 福利计划与选项](../../assets/experience/224-payroll/screens/F15.png) |
| [F16 参与福利与生活事件](../../assets/experience/224-payroll/screens/F16.png) | [F17 福利待遇申请与核准结果](../../assets/experience/224-payroll/screens/F17.png) | [F18 福利费用与供应商结算](../../assets/experience/224-payroll/screens/F18.png) |
| [F19 付款涉税用途认定](../../assets/experience/224-payroll/screens/F19.png) | [F20 零工资期间的补缴与扣收](../../assets/experience/224-payroll/screens/F20.png) | [F21 部分所得确认与未决余量](../../assets/experience/224-payroll/screens/F21.png) |
| [F22 税款直接执行的授权范围](../../assets/experience/224-payroll/screens/F22.png) | [F23 跨年更正的原所得与后继](../../assets/experience/224-payroll/screens/F23.png) | [F24 公积金申报退回与更正](../../assets/experience/224-payroll/screens/F24.png) |
| [F25 供应商部分付款的未决余量](../../assets/experience/224-payroll/screens/F25.png) | [F26 已实扣后的负差额](../../assets/experience/224-payroll/screens/F26.png) | [F27 保险商直接理赔的结案](../../assets/experience/224-payroll/screens/F27.png) |
| [F28 查回封存工资的个人实扣](../../assets/experience/224-payroll/screens/F28.png) | [F29 按原实缴分配登记机构退款](../../assets/experience/224-payroll/screens/F29.png) |  |

### 7.7 G 付款、人工成本与财务

[全阶段缩略总览](../../../verification/data/224-payroll-prototype-revision/G-plates.png) · [逐图检查](../../../verification/data/224-payroll-core-decisions/G-final.json)

| 页面 | 页面 | 页面 |
| --- | --- | --- |
| [G01 机构付款账户及用途](../../assets/experience/224-payroll/screens/G01.png) | [G02 个人收款用途与净薪分配](../../assets/experience/224-payroll/screens/G02.png) | [G03 工资应付结算台账](../../assets/experience/224-payroll/screens/G03.png) |
| [G04 付款指令与授权](../../assets/experience/224-payroll/screens/G04.png) | [G05 付款批次与逐行回执](../../assets/experience/224-payroll/screens/G05.png) | [G06 未知付款与账户限制](../../assets/experience/224-payroll/screens/G06.png) |
| [G07 退回、追收与超收返还](../../assets/experience/224-payroll/screens/G07.png) | [G08 跨责任账户对账](../../assets/experience/224-payroll/screens/G08.png) | [G09 人工成本来源](../../assets/experience/224-payroll/screens/G09.png) |
| [G10 成本分摊与会计映射](../../assets/experience/224-payroll/screens/G10.png) | [G11 凭证请求与过账回执](../../assets/experience/224-payroll/screens/G11.png) | [G12 关账后成本调整](../../assets/experience/224-payroll/screens/G12.png) |
| [G13 会计期间关闭检查](../../assets/experience/224-payroll/screens/G13.png) | [G14 会计映射规则](../../assets/experience/224-payroll/screens/G14.png) | [G15 付款停止请求与迟到回执](../../assets/experience/224-payroll/screens/G15.png) |
| [G16 付款载荷变更与重新核准](../../assets/experience/224-payroll/screens/G16.png) | [G17 超收返还的付款依据](../../assets/experience/224-payroll/screens/G17.png) | [G18 凭证逐行退回与未知恢复](../../assets/experience/224-payroll/screens/G18.png) |
| [G19 会计期间关闭回执](../../assets/experience/224-payroll/screens/G19.png) | [G20 未知机构出款的账户核查](../../assets/experience/224-payroll/screens/G20.png) | [G21 终止后银行退回原款](../../assets/experience/224-payroll/screens/G21.png) |
| [G22 分摊未足额](../../assets/experience/224-payroll/screens/G22.png) | [G23 工资更正尚未采用时暂停付款](../../assets/experience/224-payroll/screens/G23.png) | [G24 同额工资的项目成本调整](../../assets/experience/224-payroll/screens/G24.png) |
| [G25 付款行查证与可重办余额](../../assets/experience/224-payroll/screens/G25.png) |  |  |

## 8 图像、来源与复验

本版含 208 张桌面原型、1 张业务全图、210 页 PDF、15 条业务走查路径。136、181、192、199 张原型各批次的原证据分别保留。图册继续供业务评审，产品交付状态见 223。[前一批次原始记录](../../../verification/224-payroll-prototype-rounds.md) · [前版复验](../../../verification/224-payroll-prototype-revision.md) · [制度与授权复验](../../../verification/224-payroll-policy-access.md) · [四项决定复验](../../../verification/224-payroll-core-decisions.md) · [逐页业务预期](../../assets/experience/224-payroll/design/checkpoints.json)

桌面逐图重新渲染为 1440 × 900。原生 200% 下用键盘检查正文末项及弹窗动作。离线 HTML 逐图打开，复核各业务路径、角色和组件检索、深链及返回。独立 PDF 阅读引擎核对目录、逐页标题和页码，解码位图与交付 PNG 逐像素比对。跨图复算从归组、授予、项目差额及回单取出显示金额和日期。[整册复验](../../../verification/data/224-payroll-maintenance-alignment/summary.json) · [输出核对](../../../verification/data/224-payroll-maintenance-alignment/export.json) · [跨图样本](../../../verification/data/224-payroll-maintenance-alignment/samples.json)

仓库内已有依赖和 Chromium 时可重绘和编集，阶段字母可替换。生成后的 HTML、图片和 PDF 均可离线阅读。

```sh
node docs/assets/experience/224-payroll/design/draw.mjs
node docs/assets/experience/224-payroll/design/publish.mjs
node docs/assets/experience/224-payroll/design/review-stage.mjs C
node docs/assets/experience/224-payroll/design/verify.mjs
python3 -B docs/assets/experience/224-payroll/design/reconcile-samples.py
python3 -B docs/assets/experience/224-payroll/design/verify-source-links.py
python3 -B docs/assets/experience/224-payroll/design/verify-package.py
```

[图面来源与组件](../../assets/experience/224-payroll/design/catalog.json) · [逐项覆盖依据](../../assets/experience/224-payroll/design/coverage.json) · [实施与验证状态](../../../plans/223-compensation-payroll-roadmap.md)
