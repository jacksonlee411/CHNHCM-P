# CHNHCM-044 首薪准备与资格覆盖办理规则

[登记信息](../../governance/registry.json) · [接入与验证](045-first-payroll-contract.md) · [首次办理](322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance) · [分工 #184](https://github.com/jacksonlee411/CHNHCM-P/issues/184)

## 1 经办目标与依据

主数据经办人准备可直接首聘并核定月薪的组织和职务。规则经办人决定一次输入能否越过实际资格组限制。日历经办人决定本期明确排除哪些工资项目。沿用 [320](../../adr/320-mainland-payroll-peoplesoft-benchmark.md) 的大陆范围、[321 第二批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md)和 [042](042-single-input-and-correction-rules.md) 的一次输入动作。

| 本地 PeopleSoft 证据 | Oracle 9.2 Image 56 的页面或条件 | 本项目取用和差异 |
| --- | --- | --- |
| [HR91DMO 职务数据](../../verification/320-mainland-payroll-review.md#native)的 K6002/0 在 2008-01-01 有工资组，薪资计划页的薪等为空。 | [职务分类](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/classifying-jobs.html)区分 Job Function Code 和 Job Family。 | 职类、职务系列由职务分别引用。职务允许的职级和个人实际职级分开。不能从工资组、唯一候选或历史空栏推定本次职级。 |
| [组织及资格样本](../../verification/320-mainland-payroll-gap-assessment.md)中 GP_PYENT 的 K6CHNBI、GP_PYGRP 的 K6CHNMONTH、GP_ELIG_GROUP 的 K6CMONTHLY 分属不同对象。 | [GP_PYENT_PRCS_DTL](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-entities.html)的 Allow Eligibility Override Using Positive Input 控制资格组例外。 | “允许一次输入覆盖资格”归薪资责任主体，独立于薪资组默认值、任职实际资格及输入人权限。没有登记时关闭。 |
| [P12、P15](229-payroll-rules-and-once-input.md)的处理列表和工资日历，以及[实际输入](042-single-input-and-correction-rules.md)的按日历覆盖页各有来源。 | [GP_CALENDAR4](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/creating-single-calendars.html)列排除元素。[资格条件](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/eligibility-rules.html)同时要求处理列表纳入且日历未排除。 | “本期排除项目”只改所选薪资组当月日历。明确排除优先，开关不能让该项目产生工资行。 |

2026-12-15 核以上 Oracle 文档。[P01 样本](229-payroll-rules-and-once-input.md)有独立的适用资格覆盖选项，受查值为关闭。本地原件证明已有对象和引用，未据此认定在该实例办过开关或排除。中文为项目用语。以下金额均为合成预期，实际保存和试算另留证。

<a id="m10-br-046"></a>

## 2 M10-BR-046 首聘与首薪前置

按 [144](../m02/144-business-unit-and-hr-management-area.md) 区分用人、薪资责任与实际付款。安全管理员从「设置 → 安全管理」给普通账号分配职责、范围、字段和期限，不能自授业务权。启动无国家目录权时允许跳过。来源经办获权后经[受控固定包](../m02/201-country-region-geo-area-and-location-maintenance-contract.md)装载，重入不得覆盖人工维护。经办人从「设置 → 基础资料 → 国家/地区」核对中国。无地点要求时无需导入行政区划。

以已生效企业为前提，示例业务日 2026-12-15，以下新建配置显式选 2026-12-01 起、无截止。首次默认按 [202](../../adr/202-master-data-default-effective-date.md)，可以改日。企业或引用当日尚未生效时，按提示选择能覆盖所需期间的日期。后续记录不套首建默认值。

1. 「设置 → 组织配置 → 法律实体」新建甲、乙，选法人组织和中国。在各自「用途与绑定」登记资格声明，按实填写资格依据。甲分别登记用人单位、薪资责任，乙只登记付款。样本不限定业务单元或地点。用人资格须覆盖整段任期，薪资责任须覆盖整段组期。只具其中一项不替代另一项。乙不能据代付资格建组。
2. 在「组织配置 → 业务单元」建业务管理单元。从「部门」建首部门，选该管理单元，不选上级。按[部门合同](../m02/118-department-business-requirements.md)核管理关系。不能要求先有人员或部门才能建首部门。
3. 「设置 → 职务配置」分别新建职类、职务系列和职级，再建职务，明确选前两项和可用职级。按[职务](../m03/308-job-foundation-contract.md)及[职级](../m03/310-grade-ladder-contract.md)核同企业、全期有效及获权原件。按编号辨同名，候选过期后重新选取。选「任职与占编规则」，人员类别填 `Employee`、用途填 `hire`、模式选「仅按职务」，不占编。
4. 人事按 [401 第 7 节](../m04/401-direct-hire-requirements.md)独立登记、核人并直接首聘。按 E 的客户首聘规则 T02-employee-1，主样本春禾甲于联验当天到岗，任期覆盖 2027-04，实际选上述个人职级。交同级人民币月薪标 6,000 至 10,000 元，核定 8,000 元。另一人 2027-04-01 到岗，3 月 31 日尚未在任，4 月 1 日在任，不能用于联验当天按部门选人。一般首聘可不填个人职级，此时不能依此职务直接核定同级薪酬。

另设有权测试职务，预览后从 2027-04-16 起改为仅允许另一有效级，保留起日资格。旧预览不能办成原级首聘。另以缺用途、用途在期间内截止、超出绑定范围分别核拒绝。已采用的原修订及任期不得被后继改写。

<a id="m10-br-047"></a>

## 3 M10-BR-047 薪资责任主体的资格覆盖

从「工资配置 → 计薪规则」进入「主体资格覆盖」，选查询日，按名称检索、按编号辨选主体。未选工资定义也能查询，空结果可换日。显示所选日的有效设置、生效日及可查的登记原件。没有记录显示“默认关闭”，区别于明确登记关闭。仅规则读权可看获权内容。

维护人选拟生效日，核当日原值，选择允许或不允许。同一起日更正，另日起登记新段，后继仍按自身起日生效。首次建立按服务给出的默认日可改。删除误增记录须选中确切生效记录，经确认后在变更日志保留动作、操作者、时刻、被删记录与修订。其他获权查询人也能从详情查日志，按当下原件读权打开被删记录。上次登记与被删原件分别标注。删后按日重读实际结果。新登记、追溯、更正和删除都按完整影响期核权，不能拿其中一个组的权限改全主体。

<a id="m10-br-048"></a>

## 4 M10-BR-048 工资日历排除

「工资配置 → 工资日历」按组、月发布或更正。原有计划支付日、调整依据及折算方式沿用[221 薪资组与日历](221-award-delivery-adoption.md#pay-groups)。按项目编号、名称和适用段勾选本期排除。跨段同一项目只选一次，展示所有可读段，结束边界不含当天。同名不同号分开选。仅有日历权不能据此看规则名称、改排除。受限的旧项保留原选择，须能区分无排除、已有受限项和候选读取失败。其他获权日历字段仍可独立保存。清空可撤项不得清掉不可撤项。

**验收对应 M10-AC-008、011。** 用同一任职、同一实际组月 2027-04。获权经办在「工资配置 → 计薪归属」选该组，份额 100%，实际项目资格组选「基本工资」。处理列表含餐补，实际资格组排除餐补。按 2027-04-20 保留同一笔合法覆盖 300 元，无其他附加、停止或扣减。基本工资 8,000 元，其他条件相同。

| 试算前仅改变以下条件 | 餐补 | 应发 |
| --- | --- | --- |
| 主体关闭，日历允许 | 资格排除，无行 | 8,000 元 |
| 主体开启 | 覆盖一行 300 元 | 8,300 元 |
| 保持开启，日历排除餐补 | 日历排除，无行 | 8,000 元 |

到工资工作台逐次查真实试算号、采用的项目资格、原因和行，核旧号仍为当时结果。开关原修订单独从主体变更日志查回。无行与明确零分辨。另组、另期和同名异号项目不随本日历改变。三次结果不得以配置回包替代。正反例、取消、重试和查回见 [045](045-first-payroll-contract.md)。
