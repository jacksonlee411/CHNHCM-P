# CHNHCM-411 计薪采用的已确认假勤量与福利扣费业务规则

登记见[治理登记表](../../governance/registry.json)。本稿对应 [#159](https://github.com/jacksonlee411/CHNHCM-P/issues/159) 和 [321 第 2 批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batches)，对照 `main@a710b2c6`，待独评与联合合同核定。仅讨论 E 所拥有的实际假勤来源与第一项福利来源。

## 1 原件与采用取舍

2026-12-12 复核 Oracle 官方目录，PeopleSoft HCM 公开手册仍为 9.2 Update Image 56。仓内 [320 实机报告](../../verification/320-mainland-payroll-review.md#native) 的实例是 X1 的 HR91DMO，HRMS 9.1。下表的本机层级复用 [008 来源对照清单](../../reference/320-mainland-payroll-coverage.csv)，未在 P53 重新登录该实例。留作后续实机补证的能力不写作已办。本期不按某一薪资地区的手册引入政策参数、审批待办或税务判断。[Oracle 版本目录](https://docs.oracle.com/en/applications/peoplesoft/) · [本地取证边界](../../guides/134-parallel-development-baseline.md#local-peoplesoft-validation)

| 本批原能力 | 已取原件与限度 | 本项目采用与反例 |
| --- | --- | --- |
| CORE-006 工作日程与假日 | 008 的薪资组和缺勤日程有组件详情，日程分配仅见搜索。Image 56 的 Assign Work Schedule 可继承默认日程或选个人日程。 | 保留计划日程和实际确认量的不同身份。日程模板一月有 22 个工作日，不代表这份任职已确认 22 天。排班和假日编辑非本期交付。[Assign Work Schedules](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-absence-management/assigning-work-schedules.html) |
| CN-008、CN-017 月薪、加班与中国缺勤 | 008 无逐项实机关联，223 已验本项目无薪缺勤、重新确认及月内实际日。Oracle 将实际处理所得的有薪/无薪天数与预测、余额分列。 | 采用可查的实际确认，不推导加班小时、费率、调休或假期结转。只有额度变化时，工资所用的实际无薪天数不变。[223 回归](../../verification/223-settlement-reconciliation.md) · [Absence Data](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-absence-management/viewing-daily-results-absence-take-process.html) |
| AB-001、003、004、008 缺勤事实与处理 | 008 的假别、录入有组件详情，未证明本批端到端。Image 56 的 Absence Event Entry 录事件，Take 处理每日结果，Entitlement 更新余额。 | 已确认无薪缺勤按真实日期供工资使用，沿现有出勤覆盖判断，不把假别配置、预测或余额当结果。重叠走待重核，不另造扣减优先级；半天、额度不足转其他假别不在本批。[Absence Event Entry](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-absence-management/understanding-absence-entry.html) · [Entitlement and Take](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/absence-entitlement-absence-take-processes.html) |
| CN-028 福利扣减 | 008 无逐项本机关联。Image 56 把人员计划参与与扣费规则分开。Base Benefits 的 Deduction Table 文档面向北美工资或 Payroll Interface，不是中国当期扣费参数。 | M13 提供已确认本人费用来源，M10 独立裁决工资扣款。参与、单位成本、个人确认和工资实扣四件事不合并。供应商付款、报销、费率引擎和税务规则均不在本批。[计划参与](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-benefits/enrolling-participants-benefit-programs-plans.html) · [Deduction Codes](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-human-resources-manage-base-benefits/setting-deduction-codes.html) · [M13 原目标](../../architecture/target/modules/m13.md) |

## 2 事实与版本规则

<a id="m07-br-411"></a>

### 2.1 M07-BR-411 任职出勤确认量

工时经办人从「人员 → 人员 → 职务信息 → 工时与税费 → 出勤月结」选已有任职和所属月，登记并确认或选原确认更正。本月已存在实际任期才可办理。按日期列明时，日期属于该任职的真实在岗段，不能重复，数量等于日期数。本批量纲是整数天 `DAY`，不把工时或金额当作天数。全月只有一个采用区间时可用整月确认总数。出现需按日区分的价格、任期或归属分段时，补真实日期而非按比例猜分；确认零无需造出勤日。

缺确认显示待补。显式确认零是一份可按原号查询的事实。已确认件经权撤回后，当期显示已撤回并待补，不能用零代替，不删原确认、不恢复更早一版作为当前。更正带原值并自动识别变化，和撤回原办理分别命名。确认、更正或撤回都保留真实任职、来源任职修订、所属月、实际日期及办理时刻各自的含义，日期不由记录时刻或支付日推断。

<a id="m08-br-411"></a>

### 2.2 M08-BR-411 已确认无薪缺勤

缺勤经办人走同一任职的「工时与税费 → 无薪缺勤」。仅以实际无薪日期和相应版本提供采用。出勤与已确认无薪日重叠或数量超出实际任期时不能确认冲突出勤。后到的缺勤确认、更正或撤回，与原月结核对过的缺勤修订不同，原月结不能静默作当前可采用来源。经办人重新核对同月实际事实，保存后继，旧月结仍指向曾核对的缺勤原版。原缺勤精确读回不从今天的余额、排班或任职状态倒算。

未确认缺勤不按有缺勤的本期数量处理。只有余额、额度、预测或休假计划变化不产生实际缺勤或出勤后继。撤回缺勤与确认为零分别留痕，不能将撤回过程伪造成一次实际休假。M10 根据已采用范围、是否要求该来源和当前有效事实独立判定待补、待核或重算。

<a id="m13-br-411"></a>

### 2.3 M13-BR-411 参与、确认与个人扣费原件

参与是人的福利事实，不按每份任职重复登记。首期只办已存在资格下的一项具名方案选项及对应参与，由具源权限的经办人选个人、适用段和参与原件。一条月度扣费原件由经办人在一份真实受益参与下确认，**本批显式绑定用于计薪的一份实际任职及其来源修订**。不把同人的主兼岗默认为双份来源、不自动分摊、不按工资行反推归属。日期区间从实际开始日含当日、结束日不含当日。

参与登记本身不生成扣费。未参与、已有参与但费用未确认、已确认仅单位承担、已确认个人金额分别可判。确认保存费用种类、所属期、支付责任用途、币种及明确的个人与单位份额。首期人民币，费用为非负金额，单位份额不送为个人扣费；个人金额缺失不能当作明确零。已确认个人费用是可消费事实，不是工资已扣或福利供应商已收。更正重用同一原件身份并追加修订，撤回原办理保留原版。误增且尚无已确认费用的参与可作普通记录删除并留日志，已有确认来源按相应撤回/更正办理，不能连带删除原费用或工资原采用。

<a id="m07-br-412"></a>

### 2.4 M07-BR-412 实例、采用与当前授权

已发布的月结和缺勤分别在同任职、所属月、类型下有一条确认链。同一原件重复确认只返回原办理，不增确认份数。联合合同中的同人、同日、同项两笔真实输入必须保留各自的稳定业务实例。确认量不能因为重送变为两个实例；也不能把出勤和缺勤冲突合并为可累加的两笔量。计薪采用由 M10 按精确来源修订及实际采用建立和保存，源域更正、撤回或撤权不重编号、不覆写已保存的历史工资。

来源读、工资金额读、确认等办理动作各按 X03 现权。能办理工资不能直接读无权的假勤量、福利或旧来源链接。来源经办人的获权业务仍可查办，原号不授额外权。失权时现有页面和旧书签均不显示已撤字段，不带可反推的金额、数量或来源标识。打开表单后撤办理权，提交拒绝且零新源修订和成功回执。

## 3 具名样本与业务预期

同一隔离库用合成沈青、2027-06、同一实际任职和对应工资期。沿用 518 的 8,000.00 元月薪与 25.50 元/天餐补。原号由正常入口实际保存后登记，下面为独立预期，不是本批跑出的原号或工资结果。

| 办理条件与动作 | 应可观察的结果 | 不能出现的结果 |
| --- | --- | --- |
| 初次缺源 → 确认零 → 确认 22 → 更正确认 20 → 撤回当次确认 | 缺源时待补；零天的餐补为 0；22 天为 561.00；20 天为 510.00；撤回后待补，22 和 20 的旧原件及各自采用留存。 | 默认计 22 或按零处理缺失、通过撤回删除老原件、用最新任职替换旧来源。 |
| 已确认 22 天后登记同日无薪缺勤；重试列同一日，再按实际非重叠日期重新核对；另只改余额或预测 | 初次新缺勤使旧月结待重核，重叠被拒、核对后新月结引用确切缺勤；余额/预测反例不产生实际量或采用。 | 新缺勤被忽略、自动减一天而不留确认、用余额充当实休记录。 |
| 同人同任职同日发两个真实计薪输入，分别有独立实例；对第一笔同版本重送及并发 | 两笔按各自规则可采用；重送不增实例或金额；更正第一笔后旧两笔仍可按号核对。 | 用同一天或同项作为唯一键，或者拿两个请求号复制同一原件。 |
| 无参与、参与未确认、确认单位 80.00 且个人为 0.00、确认个人 120.00；再按原件更正个人额为 100.00 | 前两例各自说明原因；单位 80.00 不是个人扣费，后两版个人费用分别可按原号读为 120.00 和 100.00。C 从 M10 独立核是否计入与原采用。 | 参与或单位成本自动进入个人扣费；同人兼岗收到复制；更正补写旧工资行。 |
| 只有输入维护权、只有工资金额权、只获一类来源读权，以及原页打开后撤权 | 只呈现真实获权范围。错误任职/期及撤权原号不得查回，拒绝时零写；同一正确原号在重新获权后读取实际版本。 | 无权源藏在响应、工资金额倒推源、以一个合法原号查别岗或别期。 |

## 4 前置与待决

D 在 [#157](https://github.com/jacksonlee411/CHNHCM-P/issues/157) 核同日输入身份、变更影响及顺序。F 在 [#160](https://github.com/jacksonlee411/CHNHCM-P/issues/160) 定来源读、确认写与可披露字段。C 在 [#158](https://github.com/jacksonlee411/CHNHCM-P/issues/158) 确认当前候选对撤回和缺确认的反馈、旧采用锁定及原件返回。E 持有源规则和源口，不要求业务方会签。P53 只报重作业候选窗，由 D 与 F 错峰，先复用已验 4386/4380 证据，不改变保管卷。当前第一轮方案的现场差项及关联资料需待项目评审核对后进入实施。[技术规格](412-confirmed-worktime-benefit-source-contract.md) · [E 现行取数交接](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7627513693)
