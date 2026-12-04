# CHNHCM-514 业务对象目录与跨对象页面标准化首轮调查

本次调查于 2026-12-03 定稿。后续办理进展见[业务对象目录与跨对象标准化长期跟踪台账](../governance/514-cross-object-standardization.md)。

## 1 范围与判断依据

2026-12-03 在 `wt-dev-f` 的 `f0215cec81f527c35150a7be29bb5600ec66231f` 调查。逐行核对了目录的 75 类已交付对象，涉及 15 个模块、32 个办理入口，其中 30 类登记了父对象。浏览器从正常菜单抽查业务对象目录、人员及个人资料、职级、薪酬计划、国家/地区和工资日历。比较同一角色、同一任务在不同对象上的结果，优先级按输入损失、误读查询结果和找错入口的影响排列。[F 分支分工](../governance/005-branches-and-documents.md#wt-dev-f-business-objects) · [类型登记规则](../architecture/316-object-and-configuration-models.md#business-object-register)

使用本工作树临时环境 `f-ui-audit-e01176f5`，Web 45087、API 48345、DB 44929。以真实 API 准备一份含联系方式的合成人员档案、两份职级和两份薪酬计划。四份配置的首个生效日均为 2099-01-01。管理员在 1440×900 桌面操作，列表筛选、详情切换与返回、行内编辑另在浏览器原生 200% 下复查。查询者另从设置核对目录可见性。调查后已回收该临时环境。[浏览器观察值及目录计数](data/514-cross-object-ui/observations.json)

## 2 优先统一的三处

| 顺序 | 经办人怎样遇到差异 | 建议统一到什么结果 |
| --- | --- | --- |
| 1　编辑一行后退出 | 从「人员」选择档案，进入「个人资料 → 更正资料 → 联系方式」编辑已有行并改值后按 Esc，可选「继续编辑」或「放弃修改」。在「设置 → 薪酬配置 → 薪酬计划 → 更多操作 → 更正记录」把组成项金额从 300.00 改为 555，同样按 Esc，弹窗直接关闭，重开只剩 300.00。两处将一行带回整份草稿的按钮又分别叫「应用」和「确定」。 | 同一保存层级采用「应用」，整份提交用「保存」。没有改动时直接退出，有改动且退出会丢失输入时提供继续或放弃。验收时分别做一次 Esc 和一次行内应用后取消整页。本轮两页均可放弃整份草稿，观察期间人员更正及计划保存请求为零。[联系方式编辑](../../apps/web/src/features/personnel/ProfileSections.tsx#L210) · [组成项编辑](../../apps/web/src/features/compensation/PlanComponents.tsx#L163) · [薪酬页面操作保护](../specs/m09/212-compensation-configuration-pages.md#4-操作保护与独立预期) |
| 2　输入关键词后应用列筛选 | 在业务对象目录输入「薪酬计划」，直接应用「所属模块＝M09」，分页仍显示全部 10 类，且关键词仍提示待查询。再按 Enter 才剩「薪酬计划」「薪酬计划组成项」2 类。在职级和薪酬计划列表，用同样手势应用状态条件，都会同时采用输入的新关键词，各自从两份样本缩至目标一份。目录和计划取消筛选面板时都保留原关键词草稿。 | 采用共享查询约定。点「应用」时一起提交当下关键词和列条件并回到首页，点「取消」保留草稿和原结果。两种倍率均复现 10 条与 2 条的差别。[共享查询草稿](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-query-state) · [目录的筛选回调](../../apps/web/src/features/object-catalog/Catalog.tsx#L273) · [计划的筛选回调](../../apps/web/src/features/compensation/ConfigurationList.tsx#L335) |
| 3　从菜单反查目录 | 75 条登记中，7 个模块的 21 条办理路径含「人员名录」。管理员实际从「切换应用 → 人员」进入，列表标题为「人员」。另外，照菜单输入「工资日历」或「国家/地区」都查不到对象，换成「日历」或全角「国家／地区」各得 1 条。在个人资料页看到「专业技术职称」后用它查目录也为零，输入「资格证书」才找到登记项。 | 路径逐级使用界面上的现行名称，先校准共同经过人员入口的 21 条。对象正式名称和菜单简称确有不同的，保留正式名，让现行菜单名或栏目名也能查到相同稳定键。检索统一处理全半角斜线。可逐对复验相同类型和可用入口。[产品类型登记](../../internal/bootstrap/objectcatalog/register.json) · [人员菜单](../../apps/web/src/app/App.tsx#L113) · [目录名称匹配](../../apps/web/src/features/object-catalog/Catalog.tsx#L123) |

## 3 详情页值得统一的两项

从职级和薪酬计划列表分别查得两份匹配对象，按 Enter 打开第一份。职级详情显示「1 / 2」，可直接切到第二份，返回后焦点落在第二份职级。计划详情也保留已应用关键词并能返回原行，但要浏览下一份计划，须回列表重选。建议从有列表上下文的详情进入时，在同一位置提供按原条件和当前权限切换相邻对象的操作。由历史原件或员工薪酬直接进入时，仍应返回原办理位置。[职级对象导航](../../apps/web/src/features/staffing/Detail.tsx#L363) · [薪酬计划控制区](../../apps/web/src/features/compensation/PlanDetail.tsx#L197) · [返回上下文](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-link-return)

同为 2099-01-01 首次生效，职级列表写「未生效」，计划列表写「尚未生效」。职级详情用提示条说明所选记录尚未生效，计划详情将同一事实放在对象名称下。建议先统一列表短标签为「未生效」，再约定详情中所选记录日期和状态的呈现位置。两种页面已有共同布局基础。100% 下，列表及详情控制区上沿均为 64 像素，详情卡宽均为 1260 像素，页面无横向溢出。[职级状态](../../apps/web/src/features/staffing/api.ts#L28) · [职级详情提示](../../apps/web/src/features/staffing/Detail.tsx#L436) · [计划状态](../../apps/web/src/features/compensation/rates.ts#L28) · [计划详情摘要](../../apps/web/src/features/compensation/PlanDetail.tsx#L251)

## 4 目录完整性与应保留的差异

有两项已能独立办理的事实，建议所属模块依据 316 确认登记。两项均核对了现行页面和保存身份。两项既有办理记录均可追溯，本轮按源码核对身份和生命周期。[年度奖金验收](223-annual-bonus.md) · [工资结算验收](226-payroll-settlement.md)

| 候选类型 | 已有独立身份与操作 | 建议归属 |
| --- | --- | --- |
| 年度奖金拨付记录 | 在周期工作表「登记拨付额度」填写拨付原号和金额。同一周期内原号防重，已拨额度参与可用预算计算。现有目录分别登记了周期、分配行和个人授予。 | M09 确认以周期为父、拨付原号定位的明细类型。「可用预算」作为计算结果留在周期上。[拨付入口](../../apps/web/src/features/compensation/BonusCycles.tsx#L519) · [按原号保存](../../internal/contexts/compensation/infra/postgres/bonus_cycle.go#L253) · [已有办理用例](../../tests/e2e/payroll223.spec.ts#L481) |
| 会计期间 | 「开放会计期」「关闭会计期」按客户实例和月份办理并保存开关历史。同一期可供多张凭证使用。目录已经登记凭证和凭证行，提及期间的是凭证字段。 | M15 确认按月维护的类型，凭证保留采用的期间。多个办理入口可以指向这一类型。[页面动作](../../apps/web/src/features/payroll/Fulfillment.tsx#L150) · [会计期间状态](../../internal/contexts/cost/infra/postgres/journal.go#L79) · [原期间与更正用例](../../tests/e2e/payroll226.spec.ts#L376) |

以下差异有业务依据，建议保留。

- **查询与返回。** 人员和配置列表都可恢复已应用的查询。按姓名查人员时，地址中只出现会话内的查询引用。职级和计划可携带普通配置关键词。经办人得到同样的返回体验，姓名和人员编号仍受保护。[人员查询隐私约定](../specs/m01/502-person-directory-interactions.md#m01-page-query)
- **现行档案与生效记录。** 人员联系方式随个人资料整档更正，直接打开现行档案。职级和计划需要先明确所选生效记录，再对该记录更正。两类页面可以共用表单动作，也应保留各自的记录选择方式。配置对象的「停用」和薪酬制度适用期「已结束」也有不同业务后果。[维护模板](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-maintenance-templates) · [制度适用区间](../specs/m09/212-compensation-configuration-pages.md#3-列表详情与表单)
- **目录与办理权限。** 管理员在设置看到业务对象目录，查询者能进入设置的组织配置但看不到目录。校准菜单文字和搜索入口时，仍按当前权限决定谁可进入。[目录资格及业务入口权限](../architecture/316-object-and-configuration-models.md#business-object-register)

## 5 复核范围

首次采集时，登录标签匹配计入了必填标记，更正计划也曾直接查找控制区按钮。按实际标签和「更多操作」入口重走后完成。读取搜索结果改为等待表格行数稳定，放大后的总数取分页器。报告记录的是产品的实测差异，使用频率、其他角色的字段权限组合和其余对象的逐页表现仍待后续抽查。[逐场景观测](data/514-cross-object-ui/observations.json)
