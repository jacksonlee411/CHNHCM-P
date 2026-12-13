# CHNHCM-322 工资规则、一次输入与假勤联验业务规则

## 1 适用工作及依据

本联验承接 321 第 2 批的 G04–G06。C 持有工资规则、实际采用与工资试算。E 交 M07、M08 的已确认实际量和 M13 的已确认参与及个人扣费。F 持有 X03 公共权限判定，A 交目录、办理入口和差异返回，B 验同一入口的大批输入及去重。D 负责这组跨域独立预期。各域的办理和事实以责任分支规格为准。

共同起点为 `main@a710b2c6999e11007ba10933380047a5585b8075`。M07、M08 的任职出勤月结、已确认无薪缺勤与后继更正已有实证。已确认出勤 22 天、餐补 561.00 元、缺勤变动使旧月结待核、按原号查回及第 1 批逐人资格列入回归。新交付以规则、输入、福利与权限的实际差距为依据。[321 第 2 批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batches) · [223 已验来源](../../verification/223-settlement-reconciliation.md) · [228 第 1 批资格](228-payroll-element-eligibility.md#m10-br-002) · [本批原单 #157](https://github.com/jacksonlee411/CHNHCM-P/issues/157)

## 2 源系统与项目采用

北京时间 2026-12-12 查 Oracle 当前目录为 9.2 Update Image 56。现有 9.1 中文 PIA 和 CubeBox 008 的证据层级沿 320。008 的一次性手工输入只有搜索证据，A、C 补查可操作编辑页及中文选项后交命名和字段决定。本表是联验依据，所列新版本后果以实跑的本项目行为判定。

| 场景 | 适用来源 | 联验边界 |
| --- | --- | --- |
| 工资规则和运行次序 | G04 的 CORE-001、007、008、013、019–022、030，P05、P07–P09、P12、P15 | C 对照现行精确计算、规则有效日与处理列表，逐项确定固定额、比例、有效分档、上下限、折算、取整和生成条件的例子。A 对齐相应配置与结果用语。 |
| 一次输入 | G05 的 CORE-024、033、034、036、OPS91-18，`GP_PI_MNL_ERNDED` 和 `GP_PI_GRP_ERNDED` | 正常量来自负责域。核算员的 Add、Override、Do Not Process、Resolve to Zero 在已选的任职、业务日、项目和日历办理。主体的资格覆盖开关、日历排除和生成控制分别取证。撤去误录是维护原输入及后继的动作。 |
| 已确认假勤与福利 | G06 的 CORE-006、CN-017、AB-001/003/004/008，G05 的 CN-028 | M07/M08 交真实确认量与来源修订，M13 交在有效参与下已确认的个人扣费。计划、余额、参加记录和确认数量各有原件。 |

[Oracle 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [取整规则](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-rounding-rule-elements.html) · [处理列表](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/setting-process-lists.html) · [输入页](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/entering-positive-input.html) · [假勤事件](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-absence-management/entering-maintaining-approving-absence-events.html) · [320 对标规范](../../adr/320-mainland-payroll-peoplesoft-benchmark.md#before-design)

## 3 具名合成样本与业务结果

用同一合法实例、一个薪资责任主体、一个有计算权的薪资组及已发布的工资日历起算。为相关输入使用同一在岗任职和明确业务日期。每个对照只改列明的变量，记录原号、当前结果与当次采用。

<a id="m10-ac-006"></a>

### 3.1 M10-AC-006 确认量、撤回和部分期间

常规资格和生成条件满足，餐补单价 25.50 元／天。E 确认 22 天时工资该行 561.00 元，确认 0 时该行 0.00 元，尚无确认或撤回必要出勤确认时为待补。只改假期余额或预排日而实际确认未变，仍为 561.00 元。

用有 23 个合成工作日的日历，先确认一天实际缺勤，再确认与该缺勤版本对过的 22 天出勤。撤回该缺勤后，新的撤回修订使原月结需重新确认，当前试算待补，旧号仍读取 561.00 元及旧确认。E 重新确认实际 23 天后，当前试算才得 586.50 元。其余条件保持一致。

独立从 2027 年 4 月 22 个工作日试算。把有效单价从 4 月 16 日起调为 27.00 元，原 25.50 元仍用于前段。只有非零月总量而缺实际日期时待补；明确前后段各确认 11 天时，25.50×11＋27.00×11＝577.50 元。旧版本仍可按原号查回 561.00 元。既有的 2027-06 沈青合成任职用于 518 的缺量、零、确认 22 天及更正 20 天回归，独立预期分别为待补、0.00、561.00、510.00 元。按实际办理后获得的任职和原修订号登记，不预造业务身份。[E 的现行读法及六月共样本](https://github.com/jacksonlee411/CHNHCM-P/issues/159#issuecomment-7627513693)

<a id="m10-ac-007"></a>

### 3.2 M10-AC-007 同日输入、重送和竞争后继

同一人、同一天、同一任职、日历及项目中，两条获权附加来源分别为 120.00 元和 180.00 元，各保留独立实例与采用，合计 300.00 元。重送请求、换请求重送同一来源版本或并发重复提交，新增采用行和金额均为零。

用同一原件的新修订将 120.00 元更正为 130.00 元，开放候选变为 310.00 元，原号仍读到 300.00 元。迟到的 120.00 元旧版抵达后，当前仍为 310.00 元。以同一预期修订提出两笔竞争更正，只产生一份当前后继；另一笔按冲突结果查回并按权核实际当前版。撤权后重送旧请求按当前权判断回执字段和动作，新增为零。批量中已成功的行按原号认领，分开核已知失败行及结果未知行。

<a id="m10-ac-008"></a>

### 3.3 M10-AC-008 附加、覆盖、算零和停止

- 同一项目常规值为 100.00 元，附加 30.00 元得到 100.00 与 30.00 两行，合计 130.00。另给有效覆盖 200.00 元及附加 30.00 元，交换提交顺序重复检验。每次均得 200.00 和 30.00 两行，合计 230.00。
- 常规量的生成条件不满足时无行。在其他条件满足时，单次有效覆盖可计 300.00 元。日历明确排除后无行。另只改实际资格和主体开关，项目在处理列表内、日历允许、其余条件齐全。实际资格组排除时，主体开关关闭为无行，开启为 300.00 元。保留开关和合法覆盖，再加同任职、项目、日历及适用段的有权停止，则无行。撤去停止，恢复 300.00 元。此时再设日历排除，仍无行。
- 同一工资日历、具体任职与项目的两个输入均无结束日。第一笔算零、第二笔覆盖 300.00 元，分别查 0.00 与 300.00 两行。仅把第一笔改为停止处理，该范围内整个项目无行。另用两个有效段检验带明确起止的停止，只在匹配段或片停止，另一段仍按原规则计算。另一个任职、日历和项目各保留对照。
- 从获权维护入口撤去一笔误录，产生可查的历史与后继。重新试算时读取当期仍然有效的实例和规则；旧号仍可见原来采用的金额及来源。

<a id="m10-ac-009"></a>

### 3.4 M10-AC-009 金额、规则有效版及循环

同一具名比例规则，10% 取 8,000.00 元基薪得 800.00 元。新规则取基薪与 1,000.00 元的第二基准得 900.00 元。若在该例的规则上限设为 850.00 元，再按一半覆盖分摊，则本期取 425.00 元，可区别先折算再限额产生的 450.00 元。另取 5,300.00 元做同类比例运算，声明下限 600.00 时，覆盖全期的结果为 600.00 元。

合成分档按一次计量的 0 至未满 10 单位用 25.50 元／单位，满 10 单位用 27.00 元／单位。9 单位得 229.50 元，10 单位得 270.00 元。另验 2.47 元折算一半得精确中间值 1.235 元，在声明四舍五入、两位精度的环节取 1.24 元。直接或间接循环须拒绝发布；原 800.00 元、既有折算和处理次序仍可查。各算例陈述自己的规则类型和计算环节。

<a id="m10-ac-010"></a>

### 3.5 M10-AC-010 福利事实、工资扣减和原采用

在有效参与及指定发薪任职上确认个人扣费 120.00 元人民币，工资显示 120.00 元扣减及一份采用。只保留参与而未确认个人费用、无参与，以及只确认单位承担，分别核本期新增个人扣减为零。更正同一原件为 140.00 元后，开放候选显示新扣减，原工资号仍对应原 120.00 元及原参与和扣费修订。原件同版重送、重开或试图在同一期另一任职／薪资组／日历重复采用时，只能走其明确发薪归属。关联试算可按原号反复查阅，确认的采用在相应范围只发生一次。

[Oracle 主体处理选项](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-entities.html) · [资格次序](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/element-eligibility.html) · [单次动作](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/action-types-processing-rules.html) · [生成控制](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/using-generation-control-multiple-resolutions.html)

<a id="m10-ac-011"></a>

## 4 M10-AC-011 办理、授权和完成证据

按实际角色进正常菜单，核已授权输入维护人能维护本范围输入、只读工资人能看获权的结果原行，另一人的输入和金额分别受权。撤去输入维护权后用打开的旧表单提交或携旧请求重送，按现权拒绝并核新增修订为零。撤去原发薪组读权后，用旧工资链接复查金额、下钻及可反推的合计均不可见。只撤来源读权时保留获权工资和相应结果行，来源字段及链接按权裁剪。持同一工资读账户直接调 Worktime 的当前确认 GET 和指定原修订 GET，均须按实际来源读权拒绝；仍获权的来源角色能从正常菜单及直接入口查回同一原件。输入历史和回执同样依当前权读取。输入、试算和工资结果用各自正常入口，维护动作依 213。

A 按 012 的桌面 1440×900 及关键流程原生 200% 交实际办理、键盘返回、滚动、焦点和来源差异。C 用隔离实库与正常菜单查回 M09、E 与 F 的实际原件。B 按获批的独占窗交规模集与防重结果。原有 8,800.00 元两岗试算、改组差 66.67 元和逐人资格用原采用回归。C、D 核原址、最终 PR 门禁及原号实际结果，验收方式见 [323 联验技术规格](323-payroll-input-batch2-integration-contract.md)。[012 桌面验收](../m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) · [X03 第 1 批读权](../x03/028-local-account-and-authorization.md#8-发放工资核算职责) · [213 维护规则](../../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)
