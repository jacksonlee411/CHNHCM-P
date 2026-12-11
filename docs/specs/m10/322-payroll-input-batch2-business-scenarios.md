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

用同一合法实例、一个薪资责任主体、一个有计算权的薪资组及已发布的工资日历起算。为相关输入使用同一在岗任职和明确业务日期。只改表中该次变量，其他前置保留。分别记可查的原号、当前结果与当次采用。

| 联验场景 | 操作及独立预期 |
| --- | --- |
| 确认量与后来修订 | 常规资格和生成条件满足，餐补单价 25.50 元／天，E 确认 22 天，工资该行 561.00 元。确认 0 得 0.00 元；缺记录或撤回必要数量为待补。只改余额或预排工作日而实际确认未变，仍为 561.00。同日实际缺勤变更使原月结待重新确认，复用 223 的已验阻断。按原试算号可读 22 天及其原修订。 |
| 同日两个独立实例与重送 | 对同一人在同一天、同一任职、日历和项目的两条获权附加来源，金额分别 120.00、180.00 元，保留两条独立采用和合计 300.00 元。源域与原记录／明细身份均可区分。重送任一相同来源版本或并发重送，新增实例和金额均为零。用同一原件和新修订更正 120.00 为 130.00 后，对开放候选重新采用，变为 130.00＋180.00＝310.00。原版仍查到 120.00＋180.00。 |
| 生成控制、资格覆盖和日历排除 | 常规量的生成条件不满足时无行，在其他条件满足时单次有效覆盖可计 300.00 元。日历明确排除后无行。单试实际资格组排除，且项目在处理列表内、日历允许、其余条件齐全，主体开关关时无行、开时计 300.00 元。开关开启后日历排除仍使该项目无行。 |
| 算零、停止、撤行 | 给同一处理范围两个均无结束日的单次输入，第一笔算零、第二笔覆盖 300.00 元。分别看 0.00 和 300.00 两行。仅将第一笔改为停止处理后，整个项目无行。另从有权维护入口撤去一笔误录，保存后继与原办理，重算后只留下本次仍有效的实例与规则，旧试算仍可读。 |
| 规则与版本 | 同一具名比例规则，10% 取 8,000.00 元基薪得 800.00 元。新规则取基薪与 1,000.00 元的第二基准得 900.00 元。若新规则上限设为 850.00 元，采纳后得 850.00 元，原 800.00 元仍可读。另核分档边界、上下限、舍入点及已有折算。采用四舍五入且精度两位时，1.235 取为 1.24。加入直接或间接循环须拒绝当次发布，上一版仍可试算。 |
| 福利参与、个人扣费和来源修订 | 同一员工的有效参与加本期已确认个人扣费 120.00 元，本期产生一份扣减采用。只有参与或只有单位承担时，本期新增个人扣减为零。重送该扣费同版新增零。更正确认后查当期后继及原采用。福利原件、工资扣减行及机构付款各按所属域追溯。 |

[Oracle 主体处理选项](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-entities.html) · [资格次序](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/element-eligibility.html) · [单次动作](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/action-types-processing-rules.html) · [生成控制](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/using-generation-control-multiple-resolutions.html)

## 4 办理、授权和完成证据

按实际角色进正常菜单，核已授权输入维护人能维护本范围输入、只读工资人能看获权的结果原行，另一人的输入和金额分别受权。撤去输入维护权后用打开的旧表单提交，服务端须拒绝并核历史与新增修订数。撤去原发薪组读权后，用旧工资链接复查金额、下钻及可反推的合计均不可见。只撤来源读权时保留获权工资和相应结果行，来源字段及链接按权裁剪。输入、试算和工资结果用各自正常入口，无关证明材料和审核待办按 213 的维护规则处理。

A 按桌面 1440×900 和关键流程原生 200% 交办理、键盘返回及来源差异。C 用隔离实库与正常菜单查回 M09、E 与 F 的实际原件。B 按获批的独占窗交规模集与防重结果。原有 8,800.00 元两岗试算、改组差 66.67 元和逐人资格用采纳原件回归。C、D 核原址、PR 门禁及原号实际结果，验收方式见 [323 联验技术规格](323-payroll-input-batch2-integration-contract.md)。[X03 第 1 批读权](../../specs/x03/028-local-account-and-authorization.md#8-发放工资核算职责) · [213 维护规则](../../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)
