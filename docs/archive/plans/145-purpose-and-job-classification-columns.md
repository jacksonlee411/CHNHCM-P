# CHNHCM-145 法律实体用途、职务系列与职类字段整改

## 1 分工与交付次序

B 承接 517 的 19 列。第一批替换法律实体用途成员的 1 列。第二批一起替换职务系列和职类的 18 列，两者共用办理、选择、历史及查询入口。D 负责协调与职级、阶梯、额度及 E 的职务、岗位的共用入口合入顺序。B 的关系和 SQL 限于本树所属对象。合入前对照 D、E 的实际候选复核共同代码、sqlc 和准入。[逐列登记](../../plans/517-jsonb-column-remediation.md#column-register) · [验证记录](../../verification/145-field-migration.md)

## 2 逐列模型与等价预期

M02 的用途经办人在法律实体下维护声明、绑定及生效期间。M04 办入职和 M10 办工资时，M02 必须能提供准确的实体来源、实体记录修订、用途来源、声明修订和必要绑定修订。支付主体同时要求 BU 和地点时，原采用依次包含 BU、地点两项。改声明之后，既有工资组按其原修订及原用途版本读取。管理目录的用人主体按当日有效声明受限列出。[用途合同](../../specs/m02/207-legal-entity-design.md#7-主体用途组织绑定与真实采用) · [工资组原采用](../../../internal/contexts/payroll/public/groups.go)

| 完整旧列 | 原数据及身份 | 目标、读写方和对账 |
| --- | --- | --- |
| `organization.legal_purpose_member.fact` | 每个实例、实体、用途来源和记录一行，含记录修订、期间、角色、种类、依据、目标和两种限定 | 复用原主键、revision、period。原行增加 purpose_role、member_kind、basis、target_id、require_bu、require_location。按原来源以原期间起日、记录 ID 排列。Organization 的来源读写、反向期间保护和管理目录读列。以同修订出现于两份来源、终止日、两个绑定及删除前原件对账。 |

M03 两个目录各自保留对象身份、记录和不可变修订。设置经办人更正、改日或删除后，从职务原采用、日志及原回执进入历史时应取回办理当时的成员、字段和顺序。查询者按当前的对象、历史、字段和目标权限裁剪。[分类业务合同](../../specs/m03/308-job-foundation-contract.md) · [原件和回执](../../adr/025-greenfield-implementation-policy.md)

| 完整旧列 | 业务事实、目标身份与读写 | 逐列预期 |
| --- | --- | --- |
| `staffing.job_family.head` | 系列当前时间线；主表原 source_id、source_no 指向原来源成员，供详情、批读和重建读模使用 | 更正前后从相应来源得到各自的完整时间线，当前头取新来源 |
| `staffing.job_function.head` | 职类当前时间线；同职类身份的头指向其来源，职务选择和标签读取沿用确切身份 | 旧职务采用按原修订取名，新选按当日有效记录取名 |
| `staffing.job_family_source.snapshot` | 实例、系列、来源下面的有序记录对象数组，按序号分行引用记录、修订 | 删除前两份来源可复用同一修订，各具自己的成员集合和位置 |
| `staffing.job_function_source.snapshot` | 实例、职类、来源各自的有序记录；同一记录可在不同来源选择不同修订 | 改日、删除和更正后按原来源核对成员的前后日期与顺序 |
| `staffing.job_family_revision.fact` | 系列不可变记录的日期、结束边界、动作、原因、标签、资料和经办摘要，按实例、对象、记录、修订具名保存 | 旧名称、原有英文名、说明及摘要可读。当时未登记的值保留原义 |
| `staffing.job_function_revision.fact` | 职类不可变资料、分类和办理时刻/主体快照，沿用产生该修订的 source_id | 原分类、名称、说明及当时摘要与原件逐项一致 |
| `staffing.job_family_read.fact` | 系列当前读模型保存期间、状态、当前来源和记录修订引用，列表按该修订读取资料 | 按日期筛选、候选、导出、清空读模型后重建，命中相同记录 |
| `staffing.job_function_read.fact` | 职类当前读行连接本对象准确修订，供列表和职务引用资格查询 | 同日取得相同职类、期间和名称，旧引用按源读取 |
| `staffing.job_family_source.operation` | 命令外层身份、提交摘要和原输入；动作、目标/锚点、原期望版本、日期及更正的具名字段，在本来源保存 | 更正的缺键、清空、设值分别还原；既有双端办理保留两端标识、日期及原因 |
| `staffing.job_function_source.operation` | 职类原命令和动作特有输入，按原来源和提交号保存，已有历史字段纳入核对 | 日志回原动作，旧版请求同号同内容仍得原回执 |
| `staffing.job_family_source.operator` | 系列原来源上的主体、原显示名、登录名、身份类别和证据 | 改昵称或撤权后，获权者查看当时称谓，缺值不补当前资料 |
| `staffing.job_function_source.operator` | 职类原来源上的经办人快照，具名可空列保存旧值 | 同一经办人两次版本分开查，历史读取按现权裁剪 |
| `staffing.job_family_terminal.result` | 原实例、主体、提交号、摘要对应的结果、选中/删除记录与修订、原来源和失败字段 | 受理、无变化、拒绝、确认未生效各按原身份返回，异载荷依合同处理 |
| `staffing.job_function_terminal.result` | 职类原提交身份、终态及原返回值，按原键取具名列 | 后续更正不改变旧成功、失败及删除回执，重送不增业务行 |
| `staffing.job_family_outbox.event` | 系列、来源、原序号、事件种类、动作和提交号，以不可变来源和同笔发布身份组成 | 按原来源顺序取回事件并匹配原受理提交 |
| `staffing.job_function_outbox.event` | 职类每份已发布来源各一条不可变事件；按原对象、源序号重读 | 原顺序及同笔提交号相同；失败不发布 |
| `staffing.job_family_selection.query` | 系列会话草稿的关键词、状态、列筛选具名存储，保留原日期、成员、排除项、到期和取消 | 通过原草稿恢复、重新鉴权及导出，分页和排序不参与查询身份 |
| `staffing.job_function_selection.query` | 职类草稿按实例、会话、草稿存查询条件，沿用原成员数组及排除数组 | 翻页保留原选择，过期、条件变化或失权按原合同处理 |

### 2.1 系列与职类逐列读写入口

下表中的“原对象”分别指 `staffing.job_family`、`staffing.job_function`，对应上表各自的 9 个完整列名。非持久化读取视图以 `directory_kind` 和实例隔离两个对象。新旧列对照见 [00099 迁移](../../../db/migrations/00099_staffing_classification_relations.sql)，提交、查回及固定选择分别见 [分类写入](../../../internal/contexts/staffing/infra/postgres/classification.go)、[存储事务](../../../internal/contexts/staffing/infra/postgres/store.go)和[按日读取](../../../internal/contexts/staffing/infra/postgres/read_projection.go)。

| 两个对象各自的旧字段 | 持久化目标和写入口 | 直接读取和消费 |
| --- | --- | --- |
| 主表 `head` | `saveClassification` 更新原对象的 `source_id`、`source_no`、`first_date`。代码及企业沿用原对象身份。 | `classification_current` 只取头指向的来源。当前详情、批读及重建按它查回时间线。 |
| `_source.snapshot` | `saveClassification` 在各自的 `_source_member` 按 `ordinal` 写 `record_id`、`revision`，所属 `_source.member_count` 封口。 | `classification_timeline` 通过原对象、原来源和位置组装。日志、历史查回和职务原有系列或职类采用可读回原成员。 |
| `_revision.fact` | `saveClassification` 在原 `_revision` 写 `effective_date`、`end_date`、动作和原因、名称及说明、`audit_*`、`adoption_form`。同一修订重复使用时保留首次写入。 | `classification_record` 按记录和修订供历史时间线及当前读行读取。获权的职务、薪酬计划通过所属域端口消费。 |
| `_read.fact` | `queueRead` 保存原读行的 `source_id`、`record_id`、期间及 `active`。来源成员给出该读行的确切修订。 | `classification_read` 供列表、选择、导出及职务引用资格按日查询。 |
| `_source.operation` | `saveClassification` 在原 `_source` 写 `action`、请求对象、原期望、目标、双端记录及日期和 `changes_*` 等字段。 | `Sources` 读 `classification_source`，还原变更日志的当时动作、目标及输入。 |
| `_source.operator` | 同一次来源写入 `operator_subject`、`operator_kind`、`identity_evidence`、显示名及登录名，以及两者原有的存在标志。 | `Sources` 还原该来源经办快照，日志按当前权限显示。 |
| `_terminal.result` | `Close` 在各自 `_terminal` 保存 `outcome`、原对象与来源、选中和删除的记录与修订、失败状态及字段。 | `Terminal` 按实例、主体、提交号及摘要读 `classification_receipt`，供原号查回及同号重送。 |
| `_outbox.event` | `saveClassification` 在各自 `_outbox` 写入实例、对象和确切来源。原来源行拥有序号、动作和提交号。 | `classification_event` 按原来源恢复事件。迁移逐事件对账，直接读库回归核对发布及顺序。 |
| `_selection.query` | `SaveDraft` 在原 `_selection` 存储 `search_term`、状态、筛选字段和值、排序及分页等具名输入。原会话、草稿修订、日期、成员、排除、到期和取消仍归原行。 | `Draft` 按会话与原草稿读 `classification_draft`，列表选择恢复和导出重核当前权限及对应的原成员。 |

## 3 验证与合入

正式 upgrader 在空库和留有历史的受支持旧账本运行。同一事务先检查原形态，以完整主键和顺序核对候选列能还原的内容，再退出旧列。原件无法表达的行须报告具体字段及行数，保留原账本、原内容和约束；修复样本或补齐合法映射后原库重跑。SQL 与 Go 同时更新正常写入、日志、历史、选择、下游访问和直接读库测试。系统目录按 004 原 SQL 前后导出，逐个完整列名对差。[迁移登记](../../../db/migrations/README.md) · [实库查询](../../verification/004-jsonb-column-review.md#2-如何复查物理列)

两批分别核对旧来源、新件、重送及冲突。支付主体联验采用 M02 公共端口及工资组/日历的原采用，职类/系列联验使用职务及其原采用。每批合入前复查远端、实际选择的 CI 和最终 head。固定环境由 B 保留旧构建、原数据及可恢复备份，再从 4490 以原账号和旧书签复查。逐列验证达到 517 的条件后回填该行，跨树总数由 F 汇总。

## 4 执行关闭与长期规则交接

B 的 00094 经 PR #84 合入，00099 经 PR #92 合入。2026-12-05 在主线 `5eb1922d` 再核实 19 个原物理列全部退出，按当时来源和修订回读的定向回归通过。[合并后复核](../../verification/145-field-migration.md#145-merged-closeout)

| 本计划条款 | 接收位置及后续责任 |
| --- | --- |
| 第 1 节的认领与第 2 节的 19 个列名 | 517 保留每列的分支、迁移和原验证，F 依后续实库更新总数。B 本批认领全部完成。[逐列清单](../../plans/517-jsonb-column-remediation.md#column-register) |
| 第 2 节用途成员、支付主体与录用采用 | Organization 按 207 第 7 节维护准确的声明与有序绑定，工资和入职按原采用标识查回。[主体用途与真实采用](../../specs/m02/207-legal-entity-design.md#7-主体用途组织绑定与真实采用) |
| 第 2、2.1 节的分类身份、来源成员、选择及历史 | Staffing 依 308 维护职务采用的系列、职类修订和获权固定选择，依 025 保留来源成员、回执、操作者和必要顺序。[职务分类合同](../../specs/m03/308-job-foundation-contract.md) · [历史与原提交](../../adr/025-greenfield-implementation-policy.md#single-current-implementation) |
| 第 3 节迁移、失败回滚及等价验证 | 具名字段与明细约束归 004，前向迁移及已交付账本归迁移号簿，首败、实测及 4490 原址数据范围归 145 验证记录。[存储规则](../../architecture/004-repository-layout.md#jsonb) · [迁移号簿](../../../db/migrations/README.md) · [原址验证](../../verification/145-field-migration.md#66-第一批合入后的最终候选与原址) |
