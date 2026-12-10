# CHNHCM-514 业务对象目录与跨对象标准化长期跟踪台账

经办人在不同对象上完成同一任务时，应当能凭相同的文字和控件预判结果。A 分支用本台账跟踪目录候选、待统一的页面差异，以及有业务理由保留的差异。对象维护者确认本域的对象边界、授权和保存规则。[分支分工](005-branches-and-documents.md#cross-object-standardization) · [目录登记规则](../architecture/316-object-and-configuration-models.md#business-object-register) · [共享页面合同](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [文档登记](registry.json)

## 1 当前进展

2026-12-04，三批累计关闭 **17 项交互差异**。当时有 2 项目录候选和 9 项保留差异。下表保留各项发现时的操作和读数。[四项验收](../verification/515-priority-cross-object-acceptance.md) · [四项实施方案](../archive/plans/515-priority-cross-object-interactions.md) · [首轮调查](../verification/514-cross-object-ui-assessment.md) · [十一轮检查记录](../verification/514-cross-object-standardization-rounds.md)

首轮及前九轮的产品基线为 `f0215ce`，第十、十一轮为 `c4acae7`。第三轮从正常菜单核过 75 类对象、15 个模块、30 项父类型关系和 32 个办理入口。第八、九轮和同步主线后的第十、十一轮，各自达到连续两轮零新增的停止条件。该条件用于结束当批查找，已有编号按各自行的复验结果关闭。[目录实测](../verification/data/514-standardization-rounds/r3.json) · [第九轮](../verification/data/514-standardization-rounds/r9.json) · [第十一轮](../verification/data/514-standardization-rounds/r11.json)

F 在 `66de375` 正式采纳目录与招聘候选。7 个模块的 21 条人员路径均已从正常菜单走到各自末级。目录查询、录用提示及四个办理入口的授权和键盘返回均按原编号复验。[五项候选验收](../verification/514-catalog-and-recruiting-acceptance.md) · [F 采纳复验与手工入口](../verification/514-catalog-adoption.md)

<a id="next-batch"></a>

516 已完成 02、06、07、13–17 的交互统一。[八项首败、修复与复验](../verification/516-cross-object-maintenance.md)

2026-12-07，F 已在同一主线构建核回 08、09 的身份、父类型和正常入口，D 已核收。当时目录有 75 类，查询「奖金拨付」和「会计期间」各得 0 项。该次调查将两项交 D 排定产品登记。[当批实测](../verification/data/514-standardization-rounds/08-09-ownership.json) · [交接顺序](../verification/514-cross-object-standardization-rounds.md#4-交接与证据范围) · [目录调查派工单 #101](https://github.com/jacksonlee411/CHNHCM-P/issues/101)

2026-12-08，F 在主线产品候选正式登记 08「年度奖金拨付」和 09「会计期间」。管理员从设置按中文名各查到一行，目录共 77 类。D 已核收 4386 原址。E 在同一候选完成实施后三轮独评，每轮重大、普通均为 0，08、09 的产品登记通过验收。[两项验收及评审](../verification/514-funding-period-catalog.md)

## 2 待统一事项与目录候选

319 拟登记两种 M02 对象。「设置 → 组织配置」下的 HR管理范围以范围身份办理，HR管理子范围以子范围身份办理并关联固定上层。X06 的「报表 → HR 服务归属」按报告日期、任职采用的业务管理单元和实际服务归属查询。产品目录按一份已发布的报告登记，获权经办人从报告日期和人员或范围开始查询，使用发布请求号或快照号回查。[038 目录合同](../specs/m02/038-hr-management-area-catalog.md) · [039 报表合同](../specs/x06/039-hr-service-attribution-report.md) · [A 实施原单](https://github.com/jacksonlee411/CHNHCM-P/issues/124)

| 编号 | 办理中观察到的差异 | 责任方 | 进展及下次复核 |
| --- | --- | --- | --- |
| <a id="issue-01"></a>01 | 人员联系方式改值后按 Esc 可以继续编辑。薪酬计划组成项会直接丢弃刚输入的金额。 | M09，M01 提供参照 | 已关闭。继续编辑保值并归焦，放弃本行保留父表草稿，取消整份恢复原修订。[验收](../verification/515-priority-cross-object-acceptance.md#cases) · [方案 01](../archive/plans/515-priority-cross-object-interactions.md#plan-01) · [第九轮](../verification/data/514-standardization-rounds/r9.json) |
| <a id="issue-02"></a>02 | 将一行带回整份草稿，联系方式叫「应用」，计划组成项叫「确定」。 | M01、M09 | 已关闭。应用只回父表草稿，取消整份和保存后的原修订均可查。[516 验收](../verification/516-cross-object-maintenance.md#case-02) · [第九轮](../verification/data/514-standardization-rounds/r9.json) |
| <a id="issue-03"></a>03 | 目录输入关键词后应用列条件仍显示 M09 的 10 类，再按查询才剩 2 类。职级和计划一次即可应用两种条件。 | 目录维护者、M03、M09 | 已关闭。一次应用「薪酬计划」和 M09 只得计划、组成项两类。取消和翻页保留草稿，连续提交保留下一次输入，后退恢复目标页已用词。[采纳复验](../verification/514-catalog-adoption.md) · [首轮调查](../verification/514-cross-object-ui-assessment.md) |
| <a id="issue-04"></a>04 | 调查时 7 个模块的 21 条目录路径仍写「人员名录」，实际菜单和页名为「人员」。 | 目录维护者、各登记模块 | 已关闭。7 个模块的 21 条人员路径均在桌面与原生 200% 走到末级。出勤原件按履职日和实际履职岗位选取并核对修订。[五项验收](../verification/514-catalog-and-recruiting-acceptance.md) · [首轮观测](../verification/data/514-cross-object-ui/observations.json) |
| <a id="issue-05"></a>05 | 用页面词「工资日历」「国家/地区」「专业技术职称」查不到对应目录项。 | 目录维护者、相关对象维护者 | 已关闭。页面词与正式名分别命中 `payCalendar`、`country`、`credential`，覆盖全半角斜线，打开详情并返回原行。[五项验收](../verification/514-catalog-and-recruiting-acceptance.md) · [首轮调查](../verification/514-cross-object-ui-assessment.md) |
| <a id="issue-06"></a>06 | 相同筛选命中两条时，职级详情能前后浏览并显示「1 / 2」，计划要回列表重选。 | M03、M09 | 已关闭。同筛选与现权下切相邻对象，跨页返回当前名称链接。[516 验收](../verification/516-cross-object-maintenance.md#case-06) · [首轮调查](../verification/514-cross-object-ui-assessment.md) |
| <a id="issue-07"></a>07 | 同一未来生效日，职级写「未生效」，计划写「尚未生效」，详情提示位置也不同。 | M03、M09 | 已关闭。职级与计划未来首条采用同一列表短标签及所选记录提示。[516 验收](../verification/516-cross-object-maintenance.md#case-07) · [首轮调查](../verification/514-cross-object-ui-assessment.md) |
| <a id="issue-08"></a>08 | 年度奖金周期中可按原号分别办理多笔拨付。目录已有周期、分配行和个人授予。 | M09、目录维护者 | 产品已登记为 `bonusFunding`，父类型为年度奖金周期（`bonusCycle`）。工作表「登记拨付额度」一次保存一笔，按客户实例和拨付原号唯一定位，并引用所属周期。另一周期重用该号被拒。周期可用预算由实拨、部门净拨和已占用金额计算。[第三轮检查](../verification/514-cross-object-standardization-rounds.md#round-03) |
| <a id="issue-09"></a>09 | 会计期间可以按月独立开放、关闭，目录现有工资成本凭证及凭证行。 | M15、目录维护者 | 产品已登记为 M15 独立类型 `accountingPeriod`，父类型为空。「成本与过账」从获权工资结果进入，按客户实例和月份开关并追加状态。凭证引用过账月。从两份工资结果操作同一月共用一份状态，六月无凭证也能开关。[M15 对象合同](../architecture/target/modules/m15.md)[首轮调查](../verification/514-cross-object-ui-assessment.md) |
| <a id="issue-10"></a>10 | 招聘录用按姓名查询时，姓名出现在地址和浏览器历史。人员、办理记录可凭会话引用找回条件。 | M05 | 已关闭。姓名及录用号通过会话引用查询，旧地址替换、当前授权及失效均已复核。[验收](../verification/515-priority-cross-object-acceptance.md#cases) · [方案 10](../archive/plans/515-priority-cross-object-interactions.md#plan-10) · [第一轮](../verification/data/514-standardization-rounds/r1.json) |
| <a id="issue-11"></a>11 | 输入新词尚未提交，四个对照列表会提示条件待生效，招聘录用仍显示旧结果且没有提示。 | M05 | 已关闭。有行与零行时输入新词提示当前已用条件，改回后提示消失，提交后与获权结果一致。只读经办人亦已复核。[五项验收](../verification/514-catalog-and-recruiting-acceptance.md) · [第一轮](../verification/data/514-standardization-rounds/r1.json) |
| <a id="issue-12"></a>12 | 浏览器从乙退回甲，录用结果为甲、输入框仍写乙。办理记录零命中时，服务端返回甲、输入框为空。 | M05、M04，M01 提供参照 | 已关闭。两个入口分别通过有行、零行、前进后退、刷新、原件返回及慢应答复验。[验收](../verification/515-priority-cross-object-acceptance.md#cases) · [方案 12](../archive/plans/515-priority-cross-object-interactions.md#plan-12) · [第一轮](../verification/data/514-standardization-rounds/r1.json) |
| <a id="issue-13"></a>13 | 名称或日期改回原值，工资组、工资定义或业务单元仍可能提示放弃修改。职级或职务系列能直接退出。 | M10、M02，M01、M03 提供参照 | 已关闭。工资组、定义及业务单元还原后可直接退出，真实修改可继续编辑。[516 验收](../verification/516-cross-object-maintenance.md#case-13) · [第二轮](../verification/data/514-standardization-rounds/r2.json) · [第八轮](../verification/data/514-standardization-rounds/r8.json) |
| <a id="issue-14"></a>14 | 创建新的配置身份，地址类型叫「新增」，职级叫「新建」，工资组叫「新建工资组」。 | M01、M03、M10 | 已关闭。地址类型首次新建与职级、工资组含义一致，追加生效记录仍有独立动作。[516 验收](../verification/516-cross-object-maintenance.md#case-14) · [第二轮](../verification/data/514-standardization-rounds/r2.json) |
| <a id="issue-15"></a>15 | 空白新建页上，地址类型禁用「保存」，职级、工资组和工资定义允许提交并定位必填缺项。 | M01、M03、M10 | 已关闭。空白新建可提交并聚焦缺项，补齐后可保存。[516 验收](../verification/516-cross-object-maintenance.md#case-15) · [第二轮](../verification/data/514-standardization-rounds/r2.json) |
| <a id="issue-16"></a>16 | 法律实体的「用途与绑定」外观是页签，按 Enter 却进入独立页面，其他五个详情在当前页切换面板。 | M02 | 已关闭。实体用途为单独授权的链接，后退、显式返回与撤权后的焦点均已复验。[516 验收](../verification/516-cross-object-maintenance.md#case-16) · [第四轮](../verification/data/514-standardization-rounds/r4.json) |
| <a id="issue-17"></a>17 | 同一只读者无创建权，法律实体禁用「新建」，职务、职级隐藏该动作。 | M02、M03 | 已关闭。法律实体与职务、职级仅对获权者显示新建，查询者直接写入仍被拒绝。[516 验收](../verification/516-cross-object-maintenance.md#case-17) · [第五轮](../verification/data/514-standardization-rounds/r5.json) |
| <a id="issue-18"></a>18 | 从目录类型的「前往办理入口」后退到详情，焦点落在页面主体。详情退回列表能恢复原行。 | 目录维护者 | 已关闭。四类从办理页后退均还焦原入口。真实撤权后聚焦可见的「业务概览」，返回目录恢复原行、页码和滚动位置。[五项验收](../verification/514-catalog-and-recruiting-acceptance.md) · [第六轮](../verification/data/514-standardization-rounds/r6.json) |
| <a id="issue-19"></a>19 | 筛出 22 条记录、每页 20 条时，薪酬计划短暂显示第 21–22 条后自行回到首页。职级能留在第二页。 | M09，M03 提供参照 | 已关闭。两种翻页方式均稳定停留第 21–22 条，返回还焦，真实缩页只校正一次。[验收](../verification/515-priority-cross-object-acceptance.md#cases) · [方案 19](../archive/plans/515-priority-cross-object-interactions.md#plan-19) · [第七轮](../verification/data/514-standardization-rounds/r7.json) |

## 3 有业务理由保留的差异

| 编号 | 适用情形及保留理由 | 复核依据 |
| --- | --- | --- |
| 保1 | 姓名、人员编号查询用会话内引用恢复，普通配置可用公开关键词恢复列表。前者涉及人员身份。 | [首轮调查](../verification/514-cross-object-ui-assessment.md) · [录用页偏差 10](#issue-10) |
| 保2 | 个人资料可直接打开现行整档。职级和计划支持先选生效记录，决定本次更正哪份资料。 | [首轮调查](../verification/514-cross-object-ui-assessment.md) |
| 保3 | 配置的「停用」由经办人主动办理，制度的「已结束」来自适用期届满，两者的后续办理动作不同。 | [首轮调查](../verification/514-cross-object-ui-assessment.md) |
| 保4 | 目录可见与进入具体办理页分别判权。能办理某项业务的角色可能没有查看产品全目录的职责。 | [第五轮双角色复核](../verification/data/514-standardization-rounds/r5.json) |
| 保5 | 独立新建页的「取消」回列表，工作页中的「取消编辑」退出当前编辑态。按钮说明各自的退出目的地。 | [第二轮](../verification/data/514-standardization-rounds/r2.json) |
| 保6 | 「登记银行受理」作用于付款请求，「登记逐笔到账」改变所选行的已到账金额。受理后各行仍可为零。 | [第十一轮](../verification/data/514-standardization-rounds/r11.json) |
| 保7 | 「部门编制分配」先进入「部门编制统计」，经办人须先比较并选定部门，只读者也可使用统计。 | [第三轮检查](../verification/514-cross-object-standardization-rounds.md#round-03) |
| 保8 | 「企业」直接显示本实例唯一企业的身份。法律实体、部门等可有多个，先列出供选择。 | [第三轮目录和菜单](../verification/data/514-standardization-rounds/r3.json) |
| 保9 | 国家/地区的新增受代码来源控制，普通菜单提供获权资料维护。法律实体等本地配置允许获权者自行创建身份。 | [第五轮](../verification/data/514-standardization-rounds/r5.json) |

## 4 后续如何登记与关闭

1. A 分支从正常菜单选取至少两个可比对象，记录角色、构建、记录状态、操作和可见结果。复现已有事项时在原号追加对象、轮次及证据。新的操作后果或验收条件可独立判断时，续编调查号或「保」字号。保留原号，便于从旧证据查回历次决定。
2. 对象维护者确认拟统一的行为或应保留的业务理由。目录候选逐项记录保存单位、身份、父类型及办理入口，再登记入目录或记明归入现有类型的依据。跨对象的通用做法回到共享合同，特有的权限、日期或保存范围回到对象合同。[目录登记口径](../architecture/316-object-and-configuration-models.md#business-object-register) · [术语规则](015-terminology-naming.md)
3. 进入实施时，在原号记录方案和负责角色。进入复验时补上候选提交、对照对象、角色和正常入口。实际结果满足该项条件后，才更新为「已关闭」并链接定稿证据。复验失败保留观察值、责任方和下一步。用户任务、授权或对象边界改变时，按同号重新核对保留理由。
4. 新一批检查逐轮记录新增、复现和保留理由，连续两轮零新增后将该批证据定稿。后续在本页续写状态，原观测保留当时的读数和结论。[十一轮检查方法与交接](../verification/514-cross-object-standardization-rounds.md)

| 日期 | 本次跟踪变动 | 依据 |
| --- | --- | --- |
| 2026-12-04 | 从首轮及十一轮记录逐项核对 01–19 和保1–保9，以独立编号承接。01、10、12、19 转入方案，其余事项保留原调查状态。 | [首轮定稿](../verification/514-cross-object-ui-assessment.md) · [逐轮定稿](../verification/514-cross-object-standardization-rounds.md) · [515 实施方案](../archive/plans/515-priority-cross-object-interactions.md) |
| 2026-12-04 | 515 在 `c93d42c` 逐项复验 01、10、12、19，将四项关闭。 | [产品验收与固定样本](../verification/515-priority-cross-object-acceptance.md) |
| 2026-12-04 | 正式采纳 03、04、05、11、18，按原号关闭五项。保留五项发现时的观察以及 515 关闭的四项。 | [F 采纳与原址交接](../verification/514-catalog-adoption.md) · [五项逐条路径](../verification/514-catalog-and-recruiting-acceptance.md) |
| 2026-12-04 | 516 在同一产品构建上连续两轮复验八项，将 02、06、07、13–17 逐项关闭。 | [八项验收与两个原址](../verification/516-cross-object-maintenance.md) |
| 2026-12-07 | 在 `4ad96c66` 的独立合成实例实核 08、09。两笔拨付 100、250 元保存后余额 350 元，跨周期重用原号返回 409。六月从两份工资结果开关，实有两条状态、零份凭证。D 已核收归属，目录名称、稳定键和产品登记待决定。 | [设置查询、正常菜单及原件读数](../verification/data/514-standardization-rounds/08-09-ownership.json) · [F 的回报](https://github.com/jacksonlee411/CHNHCM-P/issues/101#issuecomment-7485739551) · [D 的核收与登记范围](https://github.com/jacksonlee411/CHNHCM-P/issues/101#issuecomment-7485767176) |
| 2026-12-08 | 08、09 正式登记。独占候选实测权限组合、硬预算与共有会计月，4386 实查原人员书签和两份新说明。E 三轮独评通过。 | [产品原件](../verification/514-funding-period-catalog.md) · [派工及评审 #106](https://github.com/jacksonlee411/CHNHCM-P/issues/106) |
