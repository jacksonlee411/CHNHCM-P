# CHNHCM-144 管理归属业务规则与现行合同对齐记录

## 1 版本与结论

2026-12-07 在公共仓 `wt-dev-b` 以 `ae9611564536b5fbca74c1db4e90b21bb6295e68` 为基线，承接独立候选 `c3fe2738d6a768252deb3f61640e33302123fe06`。开始时工作区已有 316 评估及其登记。原 144 核对和 316 评估保留各自的版本、首轮判断和证据，本记录对应其后续文档修订。[原候选核对](144-hr-management-scope-review.md) · [316 架构评估](316-management-scope-architecture-assessment.md) · [144 业务规则](../specs/m02/144-business-unit-and-hr-management-area.md)

**业务管理单元与HR管理范围可以并存。** 两者各能独立变更。部门在 M02 只有一份当日管理归属，HR 服务责任由 M04 按工作关系或具体任职登记。X03 分配经办权，X02 评估被选对象的适用条件，各业务域保留实际采用。144 登记为评审中（`in_review`），这次完成的是现行合同与目标蓝图对齐。[术语规范](../governance/015-terminology-naming.md) · [建模准则](../architecture/316-object-and-configuration-models.md#membership-eligibility-roster) · [目标对象与写入方](../architecture/target/14-aggregate-catalog.md)

## 2 按业务后果复核

| 业务情形 | 应得到的结果及所属合同 |
| --- | --- |
| 在同一天沿行政路径追溯到祖先部门，同时只把研发部甲的合同服务移交上海 | 各有效行政边两端均属同一个 BU。乙与甲的部门归属照旧。甲的合同从生效日起取新服务范围，工资组和实际用人单位各按原业务事实判断。[118 部门层级](../specs/m02/118-department-business-requirements.md#m02-br-028) · [144 服务移交](../specs/m02/144-business-unit-and-hr-management-area.md#m02-br-145) |
| 旧关系缺少归属，之后直接登记到华东范围 | 未登记和直接归上层得到不同结果。首次登记核本关系与目标指派资格，后续移交核原、新范围及对象权限，保存时复核目标期间和来源修订。两笔移交引用同一原修订同时提交，最多一笔成功。[403 入职来源](../specs/m04/403-hire-technical-contract.md) · [144 首次指派](../specs/m02/144-business-unit-and-hr-management-area.md#m02-br-145) |
| 同人主岗沿用关系，兼岗例外归上海，期间关系又移交 | 关系级事项始终取关系，兼岗到例外结束才恢复当日关系值。报表按报告日取成员，获读两岗时计任职二、人数一。历史日期和旧书签须经当前读权方可读取明细与汇总。[506 任职归属](../specs/m04/506-job-information-records.md) · [035 权限取日](../architecture/035-hcm-protected-data-and-access-scope.md#scope-evaluation) · [X06 指标](../architecture/target/modules/x06.md) |
| 奖金名单已冻结，同一任职本期在甲、乙两组分摊，仅授权甲组 | 冻结名单按原版本查回。完整工资试算须覆盖该期全部计薪分段和分摊组。036 已有按组查询及试算实证，封存与工资单发布现按企业范围分别授权。按组封存和发布列在 223 后续建议。[222 奖金名单](../specs/m09/222-compensation-cycle-allocation.md#roster) · [221 计薪归属](../specs/m10/221-award-delivery-adoption.md#pay-groups) · [036 实证](036-payroll-group-authorization.md) · [223 后续建议](../plans/223-compensation-payroll-roadmap.md#payroll-group-settlement-proposal) |
| 两家公司的任职共用一个 HR 范围，一笔成本分摊缺少外部核算单位 | 用工、税费、计薪及实际出款分别取各自责任事实。外部总账的目标设计由 M15 按系统、用途、业务日逐行确定唯一核算单位。缺失或多解仅暂停相应凭证。现有成本凭证渠道为 `LOCAL_TEST`。[法律实体用途](../specs/m02/207-legal-entity-design.md#legal-entity-purpose-handoff) · [财务映射及条件](../specs/m02/144-business-unit-and-hr-management-area.md#company-code) · [现有成本实现](../../internal/contexts/cost/infra/postgres/journal.go) |

## 3 蓝图与证据

- C01、E01 在核心人事模型标出 M02 目录、M04 关系基础归属和任职例外。M02、M04 的模块页与聚合目录从同一业务源生成。C05 列出 X02 的制度业务日、X03 对对象及当前许可的核对，以及 M10 对工资期计薪归属的供给。[C01 核心人事](../architecture/target/diagrams/c01-core-hcm-concepts.svg) · [E01 关系与任职](../architecture/target/diagrams/e01-person-employment.svg) · [C05 适用与授权](../architecture/target/diagrams/c05-reference-access-concepts.svg)
- 业务规则保留 144 原有的三条规则、三个场景和验收标识。BU 沿用原英文词条、稳定锚点与旧称别名，两个 HR 词条归 M02。各域能依自己的对象、用途与日期读取相应事实。[术语表](../architecture/target/17-terminology-glossary.md#term-m02-business-unit) · [HR 服务授权边界](../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)
- 业务场景按文档走读。工资授权引用 036 已登记实测。HR 服务目录、首次登记、移交、按服务范围的授权和综合报表仍为目标能力，本次未执行这些产品流程。[分项验证登记](../governance/registry.json)

## 4 本地校验结果

| 核对项 | 结果 |
| --- | --- |
| 规则与术语连续性 | 原稿 9 个显式锚点全部保留。原 450 个词条身份保留，新增两个 HR 词条，共 452 项。部门和组织对象的定义同步使用 BU 新中文名。原候选核对原件、现行 036、221、222 和 223 内容逐件比对一致。 |
| 对象目录、图源与发布图 | 蓝图生成器 `--check` 核对 57 份产物无差异。C01、E01、C05、M02、M04 的图源及 SVG 摘要与渲染清单相符。在 Chromium 打开五张 SVG，核对责任标签及内容边界。两次 144 修订的前后摘要可连续复算，全部 152 份受保护的设计文件摘要匹配。[渲染清单](../architecture/target/data/render-partial.json) · [设计修订链](../reference/local-revisions.json) |
| 仓库检查 | `make docs` 的 227 项测试和仓库文档检查通过。文档目录、生成结果、变更空白检查和 144 关键规则的本地链接锚点另行核对。 |

首次专项比对把既有词条定义中的中文改名也视为异常，C05 标签换行又造成文字匹配漏报。复核原词条后按稳定身份、业务定义及明确改名逐项比对，SVG 文字按浏览器渲染的换行归一后复验，均通过。上述结果验证文档和图件。
