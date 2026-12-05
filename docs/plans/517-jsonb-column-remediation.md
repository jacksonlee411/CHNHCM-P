# CHNHCM-517 存量 JSONB 字段逐列整改清单

## 1 范围与基线

所有未获逐列明确授权的存量 JSONB 都必须纠正。各表所属域以本清单安排整改，同一物理列只记一项，共用该列的对象在同一项中核对。F 分支维护跨域清单。权威规则与有效例外见 [004 第 4.1 节](../architecture/004-repository-layout.md#jsonb)，计划身份和执行进度见[登记表](../governance/registry.json)。

首次盘点以 `5e4ef69fe7e5d7ff803aa36ec2f49a971ecd1ace` 的 `m01-profile-f` 为基线，在 13 个业务 schema 的 106 张基表登记 126 个待整改 JSONB 物理列。[基线实库 SQL](../verification/004-jsonb-column-review.md#2-如何复查物理列) · [首次逐列核对](../verification/517-jsonb-remediation-register-review.md)

同步主线至 `c81c093c7cf8bd7f1d59569a4ddee4569c93d714` 后，在独立新装库复核至迁移 00085。原 126 列全部仍在，另在 M09 的 4 张调薪表发现 5 列。评审时清单覆盖 **13 个 schema、110 张基表、131 列**。[同步主线后的方案评审](../verification/517-jsonb-post-main-review.md)

首批迁移 00087 已完成 M01 身份证件两列的整改。首批交付时余 129 列，分布在 13 个 schema 的 109 张基表。[第一批实库验证](../verification/517-m01-document-columns.md) · [升级时限与旧备份复验](../verification/517-m01-document-upgrade-retest.md)

接入主线 `c3f7a2c` 的 036 工资授权后，正式 upgrader 在独立新装库两次运行，账本均为 00001–00088。004 系统目录实测比 00087 清单增加两个 X03 的 `attribution` 列。**累计登记 133 列，已整改 2 列，待整改 131 列，获授权例外 0 列。** 现存列分布在 13 个 schema 的 110 张基表。六个固定分支并行承接首批后的 129 列，另列主线带入的 2 列。[合流后的完整列名](../verification/data/517-document-columns/after-00088.tsv) · [六分支分工](#parallel-assignment)

| 整改去向 | 首次盘点 | 同步主线新增 | 登记总数 | 待整改 | 怎样处理 |
| --- | ---: | ---: | ---: | ---: | --- |
| 具名列 | 61 | 3 | 64 | 62 | 标识、日期、金额、状态、名称或固定结构的原值进入具有明确业务含义和 SQL 类型的列，沿用已有约束和可空语义。 |
| 具名列和明细表 | 42 | 4 | 46 | 46 | 主记录保存单值，每个成员、分段、分摊、收款行或重复的采用依据按父记录或确切修订保存。 |
| 原修订或关系投影 | 22 | 0 | 22 | 22 | 头、快照、查询或回执复用可准确定位的不可变原版。成员、次序和当时独有的值补为具名列或明细，核对能还原后退出旧副本。 |
| 核实后退役 | 1 | 0 | 1 | 1 | 核对应保留的旧库及原件。遇到非空值，查明并迁存其中事实，再退役旧列。 |

## 2 逐列销项条件

1. 表所属域核对下列建表位置、Go/SQL 读写、已存在的历史形态和消费方。目标栏列出关键事实，实施要覆盖该列实际承载的完整合同。未知、缺失、显式空值、空集合和零值按旧合同分别保留。跨域来源通过原采用标识和公开端口核对。
2. 用前向迁移完成回填、引用与约束切换。按原实例、业务身份、来源和修订比对值、明细成员与顺序。读写、索引、约束及依赖视图全部切换。禁止把原内容移到另一个 JSON、文本包、二进制包或通用键值表。新装库和支持的旧库升级结果均须退出原列。[历史保护](../adr/025-greenfield-implementation-policy.md#single-current-implementation) · [迁移约束](../../db/migrations/README.md)
3. 按对象正常入口复核原件、当前结果与相应异常。涉及金额的须按原精度逐行及汇总核对，涉及权限的须验证撤权后的历史读取，涉及幂等的须验证同号重送仍得到当时结果、异内容依合同处理。迁移受阻或重试后，不得漏迁、重复或补造事实。
4. 最后一栏由表所属域从“待整改”更新至“实施中”。达到上述条件后填“已整改”，附 **迁移编号、实际受测基线和可查回的验证记录**。若以后用户确实逐列授权，只对有效范围标“已授权例外”并链接 004 的具体决定，另计例外数。该列仍混有未授权内容时继续待整改或实施中。冻结旧用途、登记了计划或只在空库通过，均不销项。

<a id="column-register"></a>

## 3 逐列整改清单

物理列名链接到引入该列的迁移，包括从其他表复制出的列。各行的“依据”指向现有的读写实现、类型或约束。“实施分支”标记本轮责任，完整分工及基线见[第 4.1 节](#parallel-assignment)。同一批迁移可处理多行，每行保留自己的去向、状态和销项证据。

### 3.1 M01 人员资料（10 列）

本节登记 10 列，已整改 2 列，待整改 8 列。

| 登记物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [personnel.document_payload.attributes](../../db/migrations/00031_person_profile.sql#L8) | 身份证件 | 具名列 | 在各档案来源的证件行单列证件姓名、签发国家/地区原文、签发机关、签发日期和到期日期。复用证件类型、文本证号、长期和主要标志。核对证件姓名与档案姓名不同、证号含前导零、长期与到期日缺失的场景。[依据](../../internal/contexts/personnel/infra/postgres/write.go#L245) | 首批已完成 | 已整改 · 00087 · `c69cff7` · [逐列验证](../verification/517-m01-document-columns.md#document-attributes) · [升级复验](../verification/517-m01-document-upgrade-retest.md) |
| [personnel.document_payload.issuing_country_adoption](../../db/migrations/00031_person_profile.sql#L8) | 身份证件 | 具名列 | 按原证件行单列签发国家/地区 ID、来源版本、记录 ID、修订和采用日。手工原文保留空引用。采用过目录的按当时版本和名称核对，撤去该字段读权后连同采用引用一起隐藏。[依据](../../internal/contexts/personnel/infra/postgres/personal_profile.go#L320) | 首批已完成 | 已整改 · 00087 · `c69cff7` · [逐列验证](../verification/517-m01-document-columns.md#issuing-country-adoption) · [升级复验](../verification/517-m01-document-upgrade-retest.md) |
| [personnel.history_query.scope](../../db/migrations/00068_personnel_history_query.sql#L10) | 人员档案 | 具名列和明细表 | 复用查询头的实例、主体、会话和到期时刻，单列截止点，按查询存来源清单和来源下的版本、布尔标记。按原查询号恢复后逐项重验当前读权。[依据](../../internal/contexts/personnel/public/contracts.go#L314) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#history-scope) |
| [personnel.identity_payload.basic](../../db/migrations/00031_person_profile.sql#L2) | 人员档案 | 具名列 | 在人员身份版本单列曾用名、出生日期、性别、婚姻、国籍原文、民族、籍贯、出生地、户别、户口性质、政治面貌。生日用 date，按原版本和原保留期核对。[依据](../../internal/contexts/personnel/domain/personal_fields.go#L11) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#identity-basic) |
| [personnel.identity_payload.nationality_adoption](../../db/migrations/00031_person_profile.sql#L2) | 人员档案 | 具名列 | 在原人员版本保存国籍目录 ID、来源版本、记录 ID、修订及采用日。手工国籍保留原文，不能用今天的目录补出旧引用。[依据](../../internal/contexts/personnel/public/contracts.go#L34) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#identity-nationality) |
| [personnel.profile_item_payload.adoptions](../../db/migrations/00034_person_address_family.sql#L5) | 个人地址 | 具名列和明细表 | 在地址行修订下按国家、省、区划等选择位置存目标和来源、记录、修订、采用日，父级采用逐层存有序明细。沿用地址类型的既有采用列。[依据](../../internal/contexts/personnel/infra/postgres/address_family.go#L435) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#item-adoptions) |
| [personnel.profile_item_payload.fields](../../db/migrations/00034_person_address_family.sql#L5) | 人员档案（含健康摘要）、地址、家庭成员与紧急联系人、教育经历、专业技术与资格证书、银行账户 | 具名列和明细表 | 按行修订分为地址、家庭、教育、证书、银行账户及健康摘要的类型化记录。核对主要地址、紧急联系人、两个最高教育标记、证书有效期、主账户唯一性、账号前导零和敏感资料处置。各栏目所有原字段一并迁出。[依据](../../db/migrations/00040_person_bank_health.sql#L32) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#item-fields) |
| [personnel.source.decision](../../db/migrations/00029_persons.sql#L51) | 人员档案 | 具名列 | 按改号来源修订单列原号码、新号码、原因、决定依据和可空有效截止日。号码用文本，按原决定查回。[依据](../../internal/contexts/personnel/public/contracts.go#L150) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#source-decision) |
| [personnel.source.verification](../../db/migrations/00029_persons.sql#L51) | 人员档案 | 具名列 | 00026、00027 等原档案含三份登记核验。以原档案来源保存是否确认、材料摘要和候选摘要，空候选、未写核验分别保留。按原字节核对，遇到未能解释的形态则整批回滚。[依据](../../db/migrations/00095_personnel_profile_columns.sql) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#source-verification) |
| [personnel.terminal.fault](../../db/migrations/00029_persons.sql#L82) | 人员档案 | 具名列 | 回执单列 HTTP 状态、错误码、字段、原文，沿用既有办理结果。原提交重试仍返回原错误，证件冲突中的人员身份按当前读权投影。[依据](../../internal/contexts/personnel/infra/postgres/write.go#L25) | `wt-dev-f` | 已整改 · 00095 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#terminal-fault) |

### 3.2 M02 组织参考数据（1 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [organization.legal_purpose_member.fact](../../db/migrations/00032_hire_readiness.sql#L13) | 法律实体用途与绑定条目 | 具名列 | 在原规则成员行单列用途角色、声明或绑定类别、依据、目标、是否要求 BU／地点，复用原期间及修订。按原版核对声明和每项绑定。[依据](../../internal/contexts/organization/public/legal_purpose.go#L8) | `wt-dev-b` | [已整改，00094，db853db5](../verification/145-field-migration.md#3-法律实体用途实库与业务验收) |

### 3.3 M03 职务、岗位与编制（62 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [staffing.assignment_policy_member.fact](../../db/migrations/00032_hire_readiness.sql#L51) | 任职与占编规则行 | 具名列 | 在规则行单列人员类别、任职用途和占岗模式，沿用原期间和修订。用当日类别及用途核对岗位准入与占编结果。[依据](../../internal/contexts/staffing/infra/postgres/position_intake.go#L38) | `wt-dev-e` | 已整改，00093，`9609617`，[逐行对账、原址与重送](../verification/410-assignment-policy-columns.md) |
| [staffing.grade_outbox.event](../../db/migrations/00018_grade.sql#L39) | 职级 | 具名列 | 按原事件保存或由同笔不可变来源还原职级事件种类、对象、来源版本及序号、动作、提交号。按原身份和顺序重送。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L714) | `wt-dev-d` | 待整改 |
| [staffing.grade_read.fact](../../db/migrations/00018_grade.sql#L27) | 职级 | 原修订或关系投影 | 查询行保留期间、现有索引键并绑定确切记录修订。职级筛选所需属性按需投影为具名列，更正后分别核对当前查询和原件。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L699) | `wt-dev-d` | 待整改 |
| [staffing.grade_revision.fact](../../db/migrations/00018_grade.sql#L21) | 职级 | 具名列 | 在不可变记录修订保存生效期间、原操作类别、原因和标签，以及名称、说明。用记录 ID 和修订核对原值及当时的办理摘要。[依据](../../internal/contexts/staffing/domain/timeline.go#L78) | `wt-dev-d` | 待整改 |
| [staffing.grade_selection.query](../../db/migrations/00018_grade.sql#L45) | 职级 | 具名列 | 选择草稿按列保存关键词、状态、允许的列筛选条件。沿用固定成员和排除项。按原条件恢复选择，排序和分页不参与查询身份比较。[依据](../../internal/contexts/staffing/application/selection.go#L17) | `wt-dev-d` | 待整改 |
| [staffing.grade_source.operation](../../db/migrations/00018_grade.sql#L13) | 职级 | 具名列和明细表 | 按提交号保存职级动作、期望来源、目标记录／修订、业务日和动作特有输入。动作中的重复项按同次提交分行保存，局部更正区分未提供、清空和设置。[依据](../../internal/contexts/staffing/public/contracts.go#L24) | `wt-dev-d` | 待整改 |
| [staffing.grade_source.operator](../../db/migrations/00018_grade.sql#L13) | 职级 | 具名列 | 在职级原来源单列主体、当时显示名、登录名、身份类别和身份证据。按原来源核对当时值和空值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-d` | 待整改 |
| [staffing.grade_source.snapshot](../../db/migrations/00018_grade.sql#L13) | 职级 | 原修订或关系投影 | 在每份职级来源下按原序记录成员的记录 ID 和确切修订，从原版还原当时的期间和内容。用删除和改日前的旧来源核对完整时间线。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L676) | `wt-dev-d` | 待整改 |
| [staffing.grade_terminal.result](../../db/migrations/00018_grade.sql#L35) | 职级 | 具名列 | 按原提交保存职级结果、对象、原来源、选中或删除的记录与修订、动作及失败详情。后续办理后重送旧提交，核对当次结果。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-d` | 待整改 |
| [staffing.grade.head](../../db/migrations/00018_grade.sql#L6) | 职级 | 原修订或关系投影 | 主表以来源 ID 和序号定位职级当前版，通过该来源的记录／修订成员读取时间线。更正和改日后核对当前头与原版本各自的内容。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L675) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_outbox.event](../../db/migrations/00019_grade_ladder.sql#L39) | 职级阶梯 | 具名列 | 按原事件保存或由同笔不可变来源还原职级阶梯事件种类、对象、来源版本及序号、动作、提交号。按原身份和顺序重送。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L714) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_read.fact](../../db/migrations/00019_grade_ladder.sql#L27) | 职级阶梯 | 原修订或关系投影 | 查询行保留期间、现有索引键并绑定确切记录修订。职级阶梯筛选所需属性按需投影为具名列，更正后分别核对当前查询和原件。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L699) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_revision.fact](../../db/migrations/00019_grade_ladder.sql#L21) | 职级阶梯 | 具名列 | 在不可变记录修订保存生效期间、原操作类别、原因和标签，以及名称、说明及既有的有序职级成员。用记录 ID 和修订核对原值及当时的办理摘要。[依据](../../internal/contexts/staffing/domain/timeline.go#L78) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_selection.query](../../db/migrations/00019_grade_ladder.sql#L45) | 职级阶梯 | 具名列 | 选择草稿按列保存关键词、状态、允许的列筛选条件。沿用固定成员和排除项。按原条件恢复选择，排序和分页不参与查询身份比较。[依据](../../internal/contexts/staffing/application/selection.go#L17) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_source.operation](../../db/migrations/00019_grade_ladder.sql#L13) | 职级阶梯 | 具名列和明细表 | 按提交号保存职级阶梯动作、期望来源、目标记录／修订、业务日和动作特有输入。动作中的重复项按同次提交分行保存，局部更正区分未提供、清空和设置。[依据](../../internal/contexts/staffing/public/contracts.go#L24) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_source.operator](../../db/migrations/00019_grade_ladder.sql#L13) | 职级阶梯 | 具名列 | 在职级阶梯原来源单列主体、当时显示名、登录名、身份类别和身份证据。按原来源核对当时值和空值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_source.snapshot](../../db/migrations/00019_grade_ladder.sql#L13) | 职级阶梯 | 原修订或关系投影 | 在每份职级阶梯来源下按原序记录成员的记录 ID 和确切修订，从原版还原当时的期间和内容。用删除和改日前的旧来源核对完整时间线。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L676) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder_terminal.result](../../db/migrations/00019_grade_ladder.sql#L35) | 职级阶梯 | 具名列 | 按原提交保存职级阶梯结果、对象、原来源、选中或删除的记录与修订、动作及失败详情。后续办理后重送旧提交，核对当次结果。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-d` | 待整改 |
| [staffing.grade_ladder.head](../../db/migrations/00019_grade_ladder.sql#L6) | 职级阶梯 | 原修订或关系投影 | 主表以来源 ID 和序号定位职级阶梯当前版，通过该来源的记录／修订成员读取时间线。更正和改日后核对当前头与原版本各自的内容。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L675) | `wt-dev-d` | 待整改 |
| [staffing.job_outbox.event](../../db/migrations/00017_staffing.sql#L91) | 职务 | 具名列 | 按原事件保存或由同笔不可变来源还原职务事件种类、对象、来源版本及序号、动作、提交号。按原身份和顺序重送。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L714) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_read.fact](../../db/migrations/00017_staffing.sql#L80) | 职务 | 原修订或关系投影 | 查询行保留期间、现有索引键并绑定确切记录修订。职务筛选所需属性按需投影为具名列，更正后分别核对当前查询和原件。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L699) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_revision.fact](../../db/migrations/00017_staffing.sql#L74) | 职务 | 具名列 | 在不可变记录修订保存生效期间、原操作类别、原因和标签，以及名称、职责、任职要求、职务系列及职类原采用，沿用既有职级成员。用记录 ID 和修订核对原值及当时的办理摘要。[依据](../../internal/contexts/staffing/domain/timeline.go#L78) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_selection.query](../../db/migrations/00017_staffing.sql#L97) | 职务 | 具名列 | 选择草稿按列保存关键词、状态、允许的列筛选条件。另存职务系列、职类及职类缺失条件。沿用固定成员和排除项。按原条件恢复选择，排序和分页不参与查询身份比较。[依据](../../internal/contexts/staffing/application/selection.go#L17) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_source.operation](../../db/migrations/00017_staffing.sql#L66) | 职务 | 具名列和明细表 | 按提交号保存职务动作、期望来源、目标记录／修订、业务日和动作特有输入。动作中的重复项按同次提交分行保存，局部更正区分未提供、清空和设置。[依据](../../internal/contexts/staffing/public/contracts.go#L24) | `wt-dev-e` | 已整改，00105、00110，`48d6fd2d8fd0`，[旧版原提交英文名称](../verification/410-job-position-columns.md) |
| [staffing.job_source.operator](../../db/migrations/00017_staffing.sql#L66) | 职务 | 具名列 | 在职务原来源单列主体、当时显示名、登录名、身份类别和身份证据。按原来源核对当时值和空值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_source.snapshot](../../db/migrations/00017_staffing.sql#L66) | 职务 | 原修订或关系投影 | 在每份职务来源下按原序记录成员的记录 ID 和确切修订，从原版还原当时的期间和内容。用删除和改日前的旧来源核对完整时间线。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L676) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_terminal.result](../../db/migrations/00017_staffing.sql#L87) | 职务 | 具名列 | 按原提交保存职务结果、对象、原来源、选中或删除的记录与修订、动作及失败详情。后续办理后重送旧提交，核对当次结果。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job.head](../../db/migrations/00017_staffing.sql#L59) | 职务 | 原修订或关系投影 | 主表以来源 ID 和序号定位职务当前版，通过该来源的记录／修订成员读取时间线。更正和改日后核对当前头与原版本各自的内容。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L675) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.job_family_outbox.event](../../db/migrations/00017_staffing.sql#L46) | 职务系列 | 具名列 | 按原事件保存或由同笔不可变来源还原职务系列事件种类、对象、来源版本及序号、动作、提交号。按原身份和顺序重送。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L714) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_read.fact](../../db/migrations/00017_staffing.sql#L35) | 职务系列 | 原修订或关系投影 | 查询行保留期间、现有索引键并绑定确切记录修订。职务系列筛选所需属性按需投影为具名列，更正后分别核对当前查询和原件。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L699) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_revision.fact](../../db/migrations/00017_staffing.sql#L29) | 职务系列 | 具名列 | 在不可变记录修订保存生效期间、原操作类别、原因和标签，以及名称、说明。用记录 ID 和修订核对原值及当时的办理摘要。[依据](../../internal/contexts/staffing/domain/timeline.go#L78) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_selection.query](../../db/migrations/00017_staffing.sql#L52) | 职务系列 | 具名列 | 选择草稿按列保存关键词、状态、允许的列筛选条件。沿用固定成员和排除项。按原条件恢复选择，排序和分页不参与查询身份比较。[依据](../../internal/contexts/staffing/application/selection.go#L17) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_source.operation](../../db/migrations/00017_staffing.sql#L21) | 职务系列 | 具名列和明细表 | 按提交号保存职务系列动作、期望来源、目标记录／修订、业务日和动作特有输入。动作中的重复项按同次提交分行保存，局部更正区分未提供、清空和设置。[依据](../../internal/contexts/staffing/public/contracts.go#L24) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_source.operator](../../db/migrations/00017_staffing.sql#L21) | 职务系列 | 具名列 | 在职务系列原来源单列主体、当时显示名、登录名、身份类别和身份证据。按原来源核对当时值和空值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_source.snapshot](../../db/migrations/00017_staffing.sql#L21) | 职务系列 | 原修订或关系投影 | 在每份职务系列来源下按原序记录成员的记录 ID 和确切修订，从原版还原当时的期间和内容。用删除和改日前的旧来源核对完整时间线。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L676) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family_terminal.result](../../db/migrations/00017_staffing.sql#L42) | 职务系列 | 具名列 | 按原提交保存职务系列结果、对象、原来源、选中或删除的记录与修订、动作及失败详情。后续办理后重送旧提交，核对当次结果。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_family.head](../../db/migrations/00017_staffing.sql#L14) | 职务系列 | 原修订或关系投影 | 主表以来源 ID 和序号定位职务系列当前版，通过该来源的记录／修订成员读取时间线。更正和改日后核对当前头与原版本各自的内容。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L675) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_outbox.event](../../db/migrations/00024_job_function.sql#L39) | 职类 | 具名列 | 按原事件保存或由同笔不可变来源还原职类事件种类、对象、来源版本及序号、动作、提交号。按原身份和顺序重送。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L714) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_read.fact](../../db/migrations/00024_job_function.sql#L27) | 职类 | 原修订或关系投影 | 查询行保留期间、现有索引键并绑定确切记录修订。职类筛选所需属性按需投影为具名列，更正后分别核对当前查询和原件。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L699) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_revision.fact](../../db/migrations/00024_job_function.sql#L21) | 职类 | 具名列 | 在不可变记录修订保存生效期间、原操作类别、原因和标签，以及名称、说明。用记录 ID 和修订核对原值及当时的办理摘要。[依据](../../internal/contexts/staffing/domain/timeline.go#L78) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_selection.query](../../db/migrations/00024_job_function.sql#L45) | 职类 | 具名列 | 选择草稿按列保存关键词、状态、允许的列筛选条件。沿用固定成员和排除项。按原条件恢复选择，排序和分页不参与查询身份比较。[依据](../../internal/contexts/staffing/application/selection.go#L17) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_source.operation](../../db/migrations/00024_job_function.sql#L13) | 职类 | 具名列和明细表 | 按提交号保存职类动作、期望来源、目标记录／修订、业务日和动作特有输入。动作中的重复项按同次提交分行保存，局部更正区分未提供、清空和设置。[依据](../../internal/contexts/staffing/public/contracts.go#L24) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_source.operator](../../db/migrations/00024_job_function.sql#L13) | 职类 | 具名列 | 在职类原来源单列主体、当时显示名、登录名、身份类别和身份证据。按原来源核对当时值和空值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_source.snapshot](../../db/migrations/00024_job_function.sql#L13) | 职类 | 原修订或关系投影 | 在每份职类来源下按原序记录成员的记录 ID 和确切修订，从原版还原当时的期间和内容。用删除和改日前的旧来源核对完整时间线。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L676) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function_terminal.result](../../db/migrations/00024_job_function.sql#L35) | 职类 | 具名列 | 按原提交保存职类结果、对象、原来源、选中或删除的记录与修订、动作及失败详情。后续办理后重送旧提交，核对当次结果。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.job_function.head](../../db/migrations/00024_job_function.sql#L6) | 职类 | 原修订或关系投影 | 主表以来源 ID 和序号定位职类当前版，通过该来源的记录／修订成员读取时间线。更正和改日后核对当前头与原版本各自的内容。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L675) | `wt-dev-b` | [已整改，00099，74da44ba](../verification/145-field-migration.md#6-职务系列与职类实库验收) |
| [staffing.position_outbox.event](../../db/migrations/00021_position.sql#L39) | 岗位 | 具名列 | 按原事件保存或由同笔不可变来源还原岗位事件种类、对象、来源版本及序号、动作、提交号。按原身份和顺序重送。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L714) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_read.fact](../../db/migrations/00021_position.sql#L27) | 岗位 | 原修订或关系投影 | 查询行保留期间、现有索引键并绑定确切记录修订。岗位筛选所需属性按需投影为具名列，更正后分别核对当前查询和原件。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L699) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_revision.fact](../../db/migrations/00021_position.sql#L21) | 岗位 | 具名列 | 在不可变记录修订保存生效期间、原操作类别、原因和标签，以及名称、部门、职务、地点、职级及各项原采用列。用记录 ID 和修订核对原值及当时的办理摘要。[依据](../../internal/contexts/staffing/domain/timeline.go#L78) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_selection.query](../../db/migrations/00021_position.sql#L45) | 岗位 | 具名列 | 选择草稿按列保存关键词、状态、允许的列筛选条件。另存部门范围及含下级标志。沿用固定成员和排除项。按原条件恢复选择，排序和分页不参与查询身份比较。[依据](../../internal/contexts/staffing/application/selection.go#L17) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_source.operation](../../db/migrations/00021_position.sql#L13) | 岗位 | 具名列和明细表 | 按提交号保存岗位动作、期望来源、目标记录／修订、业务日和动作特有输入。动作中的重复项按同次提交分行保存，局部更正区分未提供、清空和设置。[依据](../../internal/contexts/staffing/public/contracts.go#L24) | `wt-dev-e` | 已整改，00105、00110，`48d6fd2d8fd0`，[旧版原提交英文名称](../verification/410-job-position-columns.md) |
| [staffing.position_source.operator](../../db/migrations/00021_position.sql#L13) | 岗位 | 具名列 | 在岗位原来源单列主体、当时显示名、登录名、身份类别和身份证据。按原来源核对当时值和空值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_source.snapshot](../../db/migrations/00021_position.sql#L13) | 岗位 | 原修订或关系投影 | 在每份岗位来源下按原序记录成员的记录 ID 和确切修订，从原版还原当时的期间和内容。用删除和改日前的旧来源核对完整时间线。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L676) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_terminal.result](../../db/migrations/00021_position.sql#L35) | 岗位 | 具名列 | 按原提交保存岗位结果、对象、原来源、选中或删除的记录与修订、动作及失败详情。后续办理后重送旧提交，核对当次结果。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position.head](../../db/migrations/00021_position.sql#L5) | 岗位 | 原修订或关系投影 | 主表以来源 ID 和序号定位岗位当前版，通过该来源的记录／修订成员读取时间线。更正和改日后核对当前头与原版本各自的内容。[依据](../../internal/contexts/staffing/infra/postgres/store.go#L675) | `wt-dev-e` | 已整改，00105，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-job-position-columns.md) |
| [staffing.position_hierarchy_outbox.event](../../db/migrations/00022_position_hierarchy.sql#L27) | 岗位汇报层级 | 具名列 | 复用层级 ID、来源 ID，单列或从该次不可变发布取得事件种类、版本号。原节点、边和有效期仍按同一层级版本查回。[依据](../../internal/contexts/staffing/infra/postgres/hierarchy.go#L112) | `wt-dev-e` | 已整改，00098，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-position-hierarchy-columns.md) |
| [staffing.position_hierarchy_terminal.result](../../db/migrations/00022_position_hierarchy.sql#L31) | 岗位汇报层级 | 具名列 | 按提交号保存发布结果、层级 ID、原版本及当时的失败码等结果字段。同号重送查回当次发布。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-e` | 已整改，00098，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-position-hierarchy-columns.md) |
| [staffing.position_hierarchy_version.operator](../../db/migrations/00022_position_hierarchy.sql#L8) | 岗位汇报层级 | 具名列 | 在层级版本保留实际办理主体、当时的显示名、登录名、身份类别和身份证据。按旧版本查回，空值保留。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-e` | 已整改，00098，`48d6fd2d8fd0`，[原版、修订及重送](../verification/410-position-hierarchy-columns.md) |
| [staffing.quota_outbox.event](../../db/migrations/00028_staffing_quota_convergence.sql#L33) | 编制额度 | 具名列 | 保存事件种类、额度目标类别及 ID、来源版本、提交号和动作。对照岗位与部门两种目标重放原事件。[依据](../../internal/contexts/staffing/infra/postgres/quota.go#L144) | `wt-dev-d` | 待整改 |
| [staffing.quota_source.operator](../../db/migrations/00028_staffing_quota_convergence.sql#L18) | 编制额度 | 具名列 | 按额度来源保存主体及当时可证实的办理人资料。00028 旧来源中仅有的姓名、主体照原值保留。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-d` | 待整改 |
| [staffing.quota_source.snapshot](../../db/migrations/00028_staffing_quota_convergence.sql#L18) | 编制额度 | 具名列和明细表 | 额度来源下按记录与修订归属保存目标、原岗位版本、期间、数量、原因及办理人。00028 带入的 originalSource、originalRecords 对原键逐行迁存，与当前 quota_record 分别核对。[依据](../../db/migrations/00028_staffing_quota_convergence.sql#L60) | `wt-dev-d` | 待整改 |
| [staffing.quota_terminal.result](../../db/migrations/00027_position_quota.sql#L24) | 编制额度 | 具名列和明细表 | 按原提交保存结果、目标与来源，部门分配涉及的每项 quotaChanges 按原目标、来源、记录、修订和顺序分行。重送同一分配核对全部变更项。[依据](../../internal/contexts/staffing/public/contracts.go#L70) | `wt-dev-d` | 待整改 |

### 3.4 M04 任用与任职（7 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [staffing.appointment_version.members](../../db/migrations/00039_appointment_decision.sql#L11) | 任用决定原单、任用名单人员行 | 具名列和明细表 | 任用决定的每次签发版本下建立有序人员行，保存人员、签发方行号、任期、单位、部门、职务和岗位采用。核对跨版行绑定及合法无行号的单人原单。[依据](../../internal/contexts/staffing/infra/postgres/appointment.go#L64) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#appointment-members) |
| [staffing.assignment_segment.adoption](../../db/migrations/00037_employee_hire.sql#L24) | 任职 | 具名列和明细表 | 任职分段保留部门、职务、岗位、座位数、政策版本和额度、接续、交接来源。多项采用按段分行，重新核对历史占用与当次来源。[依据](../../internal/contexts/staffing/infra/postgres/position_intake.go#L47) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#assignment-adoption) |
| [staffing.assignment_segment.grade_ref](../../db/migrations/00047_assignment_promotion.sql#L2) | 任职 | 具名列 | 在任职分段单列实际职级 ID、原名、来源与修订，以及原职务 ID、来源和修订。按原分段核对实际职级及其与岗位预设职级的区别。[依据](../../internal/contexts/staffing/application/hireprep/promotion.go#L6) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#assignment-grade) |
| [staffing.assignment_segment.location_ref](../../db/migrations/00042_job_information_sources.sql#L52) | 任职 | 具名列 | 复用地点 ID，单列地点原名、来源版本和修订等原采用字段。历史未记录来源的保留空值。[依据](../../internal/contexts/staffing/application/hireprep/job_information.go#L10) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#assignment-place) |
| [staffing.duty_observation_revision.fact](../../db/migrations/00053_actual_duty.sql#L10) | 核实的出勤原件 | 具名列 | 在出勤原件修订保存派令及原号、出具方、出勤原件号、岗位和原名、核实期间、核实截止日。按旧修订核对完整原件。[依据](../../internal/contexts/staffing/application/hireprep/duty.go#L18) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#duty-fact) |
| [staffing.employment_action_revision.adoption](../../db/migrations/00042_job_information_sources.sql#L16) | 人事办理记录 | 具名列和明细表 | 按入职、调动、晋升、试用、离职等动作分型保存前后值、原动作和分段来源。撤销和更正按准确修订查回当次办理。[依据](../../internal/contexts/staffing/infra/postgres/assignment_history.go#L181) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#action-adoption) |
| [staffing.employment_action_revision.operator_snapshot](../../db/migrations/00042_job_information_sources.sql#L16) | 人事办理记录 | 具名列 | 在人事办理修订单列主体、原显示名、登录名、身份类别及身份证据。改名或收窄读权后仍按原值、当前权限展示。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-f` | 已整改 · 00104 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#action-operator) |

### 3.5 M05 招聘录用（3 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [recruiting.offer.terms](../../db/migrations/00050_recruiting_offers.sql#L14) | 招聘录用 | 具名列和明细表 | 首版录用条款封存人员、单位、部门、职务、岗位、日期、原名及预留标志。用途及绑定按原采用分行，与本版预留逐段核对。[依据](../../internal/contexts/recruiting/infra/postgres/store.go#L532) | `wt-dev-f` | 已整改 · 00100 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#offer-terms) |
| [recruiting.offer_revised_terms.terms](../../db/migrations/00055_offer_hire_handoff.sql#L5) | 招聘录用 | 具名列和明细表 | 每份修订与首版共用具名的条款结构，按录用 ID 和条款版本关联其任职安排、日期和原采用明细。改发后仍能取回首版与指定后继版。[依据](../../internal/contexts/recruiting/infra/postgres/store.go#L570) | `wt-dev-f` | 已整改 · 00100 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#amended-terms) |
| [recruiting.offer_segment.adoption](../../db/migrations/00050_recruiting_offers.sql#L33) | 招聘录用 | 具名列和明细表 | 预留分段复用岗位、期间和影响，补部门、职务、政策、席数及准确采用版本，多项绑定分行。核对发出、释放与转入职时的原占用。[依据](../../internal/contexts/recruiting/infra/postgres/store.go#L96) | `wt-dev-f` | 已整改 · 00100 · [8b9d209 逐原件实测](../verification/518-personnel-employment-offer.md#offer-segment) |

### 3.6 M07／M08 工时与缺勤（1 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [worktime.publication.fact](../../db/migrations/00075_payroll_settlement.sql#L15) | 任职出勤月结、已确认无薪缺勤 | 具名列和明细表 | 在发布修订保存人员、任职来源、月份、类型、单位、天数及采用的缺勤版本。实际日期按发布分行。月合计没有逐日依据时只保留当时的合计。[依据](../../internal/contexts/worktime/public/publication.go#L16) | `wt-dev-f` | 已整改 · 00089 · [42ffbe7 实库与业务验证](../verification/518-worktime-publication.md) |

### 3.7 M09 薪酬（23 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [compensation.allowance_outbox.envelope](../../db/migrations/00073_payroll_groups_and_allowances.sql#L136) | 个人待遇核给 | 具名列和明细表 | 按下发原版本保存事件头、报价和分段。每段保存发薪任职、起止日、模式、范围版本和报价。按原事件重送，核对所含分段和金额。[依据](../../internal/contexts/compensation/infra/postgres/delivery.go#L88) | `wt-dev-c` | 待整改 |
| [compensation.allowance_revision.fact](../../db/migrations/00073_payroll_groups_and_allowances.sql#L128) | 个人待遇核给 | 具名列和明细表 | 在待遇修订单列截止日、资格、模式、撤回、计划与范围来源、报价和计量。多项受益归属按版本分行，按原日查询同一有效分段。[依据](../../internal/contexts/compensation/infra/postgres/allowance_delivery.go#L49) | `wt-dev-c` | 待整改 |
| [compensation.award_comparison.operator_snapshot](../../db/migrations/00067_assignment_pay_history_comparison.sql#L14) | 个人基本工资核定 | 具名列 | 以已有核定对照和修订键单列办理主体、当时显示名、登录名、身份类别及依据。旧资料缺失的属性保留空值。[依据](../../db/migrations/00067_assignment_pay_history_comparison.sql#L4) | `wt-dev-c` | 待整改 |
| [compensation.award_delivery.envelope](../../db/migrations/00070_base_pay_trial.sql#L5) | 基本工资核定下发 | 具名列和明细表 | 下发头定位原来源、序号、前驱、用途、动作、有效期间。原报价、有效报价、计算步骤按下发版本分行或引用同域不可变原件。乱序补送和同号重送核对金额、计量及次序。[依据](../../internal/contexts/compensation/public/delivery.go#L22) | `wt-dev-c` | 待整改 |
| [compensation.award_revision.adoption](../../db/migrations/00063_assignment_base_pay.sql#L18) | 个人基本工资核定 | 具名列和明细表 | 在核定修订保存业务日、币种、频率、单位、精度、全职额和系数，复用核定金额。任职、计划、组成项、标准和目标逐项保存原采用版本及原显示值。[依据](../../internal/contexts/compensation/infra/postgres/award_basis.go#L17) | `wt-dev-c` | 待整改 |
| [compensation.bonus_cycle.policy](../../db/migrations/00078_annual_bonus_cycle.sql#L4) | 年度奖金周期 | 具名列 | 周期头单列计划、组成项、奖励期间、名册日、资格日、目标日、生效日、开闭日期、预算及个人上限和参与配置。按原版区分无个人上限与金额零。实际结案时刻取已记录的结案事实。[依据](../../internal/contexts/compensation/infra/postgres/bonus_cycle.go#L17) | `wt-dev-c` | 待整改 |
| [compensation.bonus_grant.fact](../../db/migrations/00078_annual_bonus_cycle.sql#L28) | 个人年度奖金授予 | 具名列 | 首版授予保存受益人、发薪任职、组成项、金额（分）、生效日、原显示名、名单及分配版本。核对原始授予定额。[依据](../../internal/contexts/compensation/public/bonus.go#L142) | `wt-dev-c` | 待整改 |
| [compensation.bonus_grant_revision.fact](../../db/migrations/00079_bonus_grant_revisions_and_funding.sql#L14) | 个人年度奖金授予 | 具名列 | 后继授予修订沿用同一组业务列，保存版本、前序、撤回及准确分配版本。按任一原修订核对金额和发薪任职。[依据](../../internal/contexts/compensation/infra/postgres/bonus_cycle.go#L621) | `wt-dev-c` | 待整改 |
| [compensation.bonus_receipt.fact](../../db/migrations/00078_annual_bonus_cycle.sql#L39) | 年度奖金周期、奖金分配行、个人年度奖金授予 | 具名列 | 回执单列动作、周期、分配行、名单版本、授予 ID 及修订。结案回执仅返回动作和周期，退出行回执保留该行和名单版本，授予引用为空。均按原提交核对。[依据](../../internal/contexts/compensation/public/bonus.go#L134) | `wt-dev-c` | 待整改 |
| [compensation.bonus_roster.basis](../../db/migrations/00078_annual_bonus_cycle.sql#L13) | 奖金分配行 | 具名列和明细表 | 名单版保存所选任职，计划、范围、目标、基薪原版，以及比例、系数和金额。候选任职、命中组和服务月份分行，按原名册核对建议金额。[依据](../../internal/contexts/compensation/public/bonus.go#L41) | `wt-dev-c` | 待整改 |
| [compensation.grade_rate_outbox.event](../../db/migrations/00059_compensation_grade_rate.sql#L49) | 职级薪酬标准 | 具名列 | 复用薪标 ID 和版本，保留事件种类、来源及记录 ID，或由该次不可变版本还原。按同一事件身份重送。[依据](../../internal/contexts/compensation/infra/postgres/rate_write.go#L140) | `wt-dev-c` | 待整改 |
| [compensation.grade_rate_receipt.result](../../db/migrations/00059_compensation_grade_rate.sql#L42) | 职级薪酬标准 | 具名列 | 按提交保存结果、消息、业务日、原来源、记录及修订、删除及其他返回标志。无变化与删除均能按原号查回。[依据](../../internal/contexts/compensation/public/rates.go#L108) | `wt-dev-c` | 待整改 |
| [compensation.grade_rate_revision.fact](../../db/migrations/00059_compensation_grade_rate.sql#L15) | 职级薪酬标准 | 具名列 | 在薪标修订单列计量、定额或下限／指导／上限、职级原标识、原码、原名和来源。金额保持原精度，分别核对零额与可空指导值。[依据](../../internal/contexts/compensation/domain/rate.go#L93) | `wt-dev-c` | 待整改 |
| [compensation.grade_rate_version.operator](../../db/migrations/00059_compensation_grade_rate.sql#L21) | 职级薪酬标准 | 具名列 | 在薪标版本单列主体、原显示名、登录名、身份类别及依据。按原版还原办理当时身份。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-c` | 待整改 |
| [compensation.plan_outbox.event](../../db/migrations/00060_compensation_plans.sql#L58) | 薪酬计划 | 具名列 | 复用计划 ID 和版本，保留事件类型、来源版本、记录 ID。按计划的原发布重送。[依据](../../internal/contexts/compensation/infra/postgres/plan_write.go#L316) | `wt-dev-c` | 待整改 |
| [compensation.plan_receipt.result](../../db/migrations/00060_compensation_plans.sql#L56) | 薪酬计划 | 具名列 | 按提交号单列计划 ID、原来源、记录和修订、业务日、原结果及删除标志。与被复制结构的薪标回执分别销项。[依据](../../internal/contexts/compensation/infra/postgres/receipts.go#L45) | `wt-dev-c` | 待整改 |
| [compensation.plan_revision.fact](../../db/migrations/00060_compensation_plans.sql#L26) | 薪酬计划、薪酬计划组成项、计划组成项基准组 | 具名列和明细表 | 计划修订保存名称、说明和范围版本。每版逐行保存组成项的 ID、性质、频率、币种、金额或比例，以及标准采用、基准组和组成员。核对原版组成、顺序和报价。[依据](../../internal/contexts/compensation/infra/postgres/delivery.go#L30) | `wt-dev-c` | 待整改 |
| [compensation.plan_version.operator](../../db/migrations/00060_compensation_plans.sql#L32) | 薪酬计划 | 具名列 | 在计划版本单列办理主体、原显示名、登录名、身份类别及依据。以原版查回当时姓名和缺失值。[依据](../../internal/contexts/access/public/contracts.go#L110) | `wt-dev-c` | 待整改 |
| [compensation.raise_allocation.costs](../../db/migrations/00085_raise_cycle_allocation.sql#L5) | 调薪分配及预算占用 | 具名列和明细表 | 按实例、工作表行、分配版本和拨付原号保存该版计入此池的金额（分）。分别用本财年、年化池核对原额，再与各次预占、释放和转用的预算流水对账。[依据](../../internal/contexts/compensation/infra/postgres/raise_cycle.go#L416) | `wt-dev-c` | 待整改 |
| [compensation.raise_allocation.parts](../../db/migrations/00085_raise_cycle_allocation.sql#L5) | 调薪分配 | 具名列和明细表 | 按实例、工作表行及分配版本保存有序增资明细。每行单列序位、增资原因、拨付原号、月增额（分）。同一拨付来源的多条理由逐条保留，按原顺序还原确认时的核定说明。[依据](../../internal/contexts/compensation/public/raise.go#L67) | `wt-dev-c` | 待整改 |
| [compensation.raise_cycle.policy](../../db/migrations/00083_raise_cycle_worksheet.sql#L3) | 调薪周期 | 具名列 | 按周期单列名称、财年起止、生效日、开放日和关闭日。核对跨月生效时按原财年期间和拨付口径重算的影响金额。[依据](../../internal/contexts/compensation/public/raise.go#L9) | `wt-dev-c` | 待整改 |
| [compensation.raise_line.basis](../../db/migrations/00083_raise_cycle_worksheet.sql#L14) | 调薪工作表行 | 具名列 | 在冻结的行上单列任职来源、原基薪核定及修订、原月薪（分）、计划和待补原因。原基薪缺失的行保留当时的待补结果。后续调薪后仍能从已冻结的行定位原核定。[依据](../../internal/contexts/compensation/public/raise.go#L32) | `wt-dev-c` | 待整改 |
| [compensation.raise_receipt.fact](../../db/migrations/00083_raise_cycle_worksheet.sql#L20) | 调薪周期与逐行办理回执 | 具名列 | 沿用实例、办理人、提交号和摘要，单列周期、可空的行、分配版本、核定 ID 与修订。建册只返周期，预占和释放返行及版本，确认可按原号查回同一份后继核定，并复核当前读权。[依据](../../internal/contexts/compensation/public/raise.go#L96) | `wt-dev-c` | 待整改 |

### 3.8 M10 工资核算（11 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [payroll.adoption.mappings](../../db/migrations/00070_base_pay_trial.sql#L67) | 工资输入采用 | 具名列和明细表 | 按本次采用保存每项映射修订、工资项目、生效日、频率、系数和原次序。可引用本域不可变映射，原工资仍使用当时对应关系。[依据](../../internal/contexts/payroll/infra/postgres/adoption.go#L313) | `wt-dev-a` | 已整改 · 00106 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.bonus_adoption.fact](../../db/migrations/00078_annual_bonus_cycle.sql#L46) | 一次性奖金工资采用 | 具名列 | 单列奖金授予及其修订、受益人、发薪任职、组成项、生效日、金额（分）、撤回等本域采用字段。按原工资采用核对授予更正前后的值。[依据](../../internal/contexts/payroll/infra/postgres/bonus.go#L45) | `wt-dev-a` | 已整改 · 00106 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.group_revision.details](../../db/migrations/00073_payroll_groups_and_allowances.sql#L31) | 工资组 | 具名列和明细表 | 工资组修订单列名称、次月发薪日 pay_day（整数，1 至 31）、折算规则、资格、BU、地点及原显示值。每项支付主体采用保留期间、实体版本与修订、用途版本和声明，绑定关联到该项采用。以旧工资日历引用的工资组修订核对发薪日。[依据](../../internal/contexts/payroll/infra/postgres/groups.go#L604) | `wt-dev-a` | 已整改 · 00107 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.inbox.envelope](../../db/migrations/00070_base_pay_trial.sql#L57) | 工资输入采用 | 具名列和明细表 | 工资收件头保存事件、前驱、来源、版本、用途和原摘要。接到的报价、计量、分段归属本域原收件版本。复验乱序、同号重送和内容冲突。[依据](../../internal/contexts/payroll/infra/postgres/adoption.go#L212) | `wt-dev-a` | 已整改 · 00106 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.membership_revision.details](../../db/migrations/00073_payroll_groups_and_allowances.sql#L61) | 任职计薪归属 | 具名列和明细表 | 工资归属修订复用任职、来源和生效日，份额逐行存工资组及其修订、比例、支付主体及原采用。核对多份额和变更前的组归属。[依据](../../internal/contexts/payroll/infra/postgres/groups.go#L378) | `wt-dev-a` | 已整改 · 00107 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.payslip.fact](../../db/migrations/00075_payroll_settlement.sql#L114) | 已发布工资单 | 具名列 | 复用工资单、封存及前一工资单标识，单列签发时刻、当时办理人及渠道。更正后按原工资单号仍能查回首次签发信息。[依据](../../internal/contexts/payroll/public/settlement.go#L52) | `wt-dev-a` | 已整改 · 00108 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.sealed_result.fact](../../db/migrations/00075_payroll_settlement.sql#L94) | 正式工资封存 | 具名列和明细表 | 封存头保存候选、前序结果、应发与实发及差额（分）。试算、税费原件和按任职、付款主体的项目余额逐行冻结或引用原版。核对首封、再封及原差额。[依据](../../internal/contexts/payroll/public/settlement.go#L26) | `wt-dev-a` | 已整改 · 00108 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.settlement_candidate.fact](../../db/migrations/00075_payroll_settlement.sql#L83) | 工资封存候选 | 具名列和明细表 | 候选头保存前序正式封存号和金额。采用的试算、税费修订、项目余额及任职与付款主体明细随候选固定。核对原候选过期判断及形成时的金额。[依据](../../internal/contexts/payroll/infra/postgres/settlement_read.go#L54) | `wt-dev-a` | 已整改 · 00108 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.settlement_receipt.fact](../../db/migrations/00075_payroll_settlement.sql#L120) | 工资封存候选、正式工资封存、已发布工资单 | 原修订或关系投影 | 按原提交定位候选、封存或工资单，保存当时的状态及仅属该次响应的值，必要时以回执明细固定。后继封存后重送旧号仍返回当时结果。[依据](../../internal/contexts/payroll/infra/postgres/settlement.go#L237) | `wt-dev-a` | 已整改 · 00108 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.setup_receipt.result](../../db/migrations/00073_payroll_groups_and_allowances.sql#L72) | 工资组、工资组成员日历、任职计薪归属、工资定义、工资项目对应 | 原修订或关系投影 | 沿用操作、目标和修订，逐种办理还原原件。无变化标志、当时返回的差异等不能从原修订得出的值，用回执具名列或分型明细保存。核对五类设置办理。[依据](../../internal/contexts/payroll/infra/postgres/groups.go#L64) | `wt-dev-a` | 已整改 · 00107 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payroll.trial.result](../../db/migrations/00070_base_pay_trial.sql#L78) | 工资试算 | 具名列和明细表 | 按试算保存原状态、汇总、每项分段、日期、报价、单位、映射、计算前后金额及原采用版本。保留原精度与舍入口径，已取消试算按原号查回。[依据](../../internal/contexts/payroll/public/trial.go#L170) | `wt-dev-a` | 已整改 · 00108 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |

### 3.9 M11 税务（1 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [tax.assessment.fact](../../db/migrations/00075_payroll_settlement.sql#L43) | 适用税务评估 | 具名列和明细表 | 评估修订单列任职、机构、地区、依据类别、依据、税额和税前额（分）及前序。采用的机构修订逐行保存，核对原税务评估与正式承诺。[依据](../../internal/contexts/tax/public/assessment.go#L17) | `wt-dev-a` | 已整改 · 00092 · `ecb4d4ab` · [逐列实库与原件](../verification/037-statutory-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |

### 3.10 M12 参缴（1 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [contribution.obligation.fact](../../db/migrations/00075_payroll_settlement.sql#L63) | 参缴义务 | 具名列和明细表 | 义务修订单列任职、机构、个人和单位义务额（分）、地区、依据和前序，所用机构修订按版分行。核对原确认的两类金额与原机构。[依据](../../internal/contexts/contribution/public/obligation.go#L17) | `wt-dev-a` | 已整改 · 00092 · `ecb4d4ab` · [逐列实库与原件](../verification/037-statutory-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |

### 3.11 M14 工资付款（3 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [payment.attempt.lines](../../db/migrations/00075_payroll_settlement.sql#L141) | 工资付款请求、工资付款行 | 具名列和明细表 | 付款请求下按原 line_id 建行，保存任职、付款主体及原名、金额（分）与顺序。到账、退回按实例、请求和行号关联，核对逐行核销及整笔总额。[依据](../../internal/contexts/payment/infra/postgres/payments.go#L192) | `wt-dev-a` | 已整改 · 00101 · `eb64b878` · [逐列实库与回执](../verification/037-fulfillment-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payment.command_receipt.fact](../../db/migrations/00075_payroll_settlement.sql#L186) | 工资付款请求 | 原修订或关系投影 | 按提交关联原请求，保存当时渠道状态、每行当时已到账和退回的金额，或可准确还原它们的不可变记录边界。后续到账后重送旧号，返回原结果。[依据](../../internal/contexts/payment/infra/postgres/payments.go#L113) | `wt-dev-a` | 已整改 · 00101 · `eb64b878` · [逐列实库与回执](../verification/037-fulfillment-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [payment.settlement_inbox.payees](../../db/migrations/00077_settlement_reconciliation.sql#L71) | 工资付款请求 | 具名列和明细表 | 按原收件事件保存应付行的任职、付款主体、原名和金额（分）。核对首次收件及同事件重送的原清单。[依据](../../internal/contexts/payment/infra/postgres/payments.go#L257) | `wt-dev-a` | 已整改 · 00101 · `eb64b878` · [逐列实库与回执](../verification/037-fulfillment-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |

### 3.12 M15 成本（3 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [cost.command_receipt.fact](../../db/migrations/00075_payroll_settlement.sql#L192) | 工资成本凭证 | 原修订或关系投影 | 关联原凭证、过账回执及当时的分录和过账状态。后来过账后重送先前的命令，仍还原该次结果。[依据](../../internal/contexts/cost/infra/postgres/journal.go#L41) | `wt-dev-a` | 已整改 · 00101 · `eb64b878` · [逐列实库与回执](../verification/037-fulfillment-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [cost.journal.fact](../../db/migrations/00075_payroll_settlement.sql#L165) | 工资成本凭证、工资成本凭证行 | 具名列和明细表 | 凭证头保存业务月、渠道与过账依据。分录按行 ID 存任职、付款主体、项目、本次额和差额（分）及前序凭证和行。核对调整分录的原行。[依据](../../internal/contexts/cost/infra/postgres/journal.go#L150) | `wt-dev-a` | 已整改 · 00101 · `eb64b878` · [逐列实库与回执](../verification/037-fulfillment-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [cost.settlement_inbox.amounts](../../db/migrations/00077_settlement_reconciliation.sql#L76) | 工资成本凭证 | 具名列和明细表 | 按来源、事件和修订保存收件头，逐项保存任职、付款主体、项目和金额（分）。分别对照工资、税和参缴三类来源的原金额。[依据](../../internal/contexts/cost/infra/postgres/journal.go#L171) | `wt-dev-a` | 已整改 · 00101 · `eb64b878` · [逐列实库与回执](../verification/037-fulfillment-original-columns.md) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |

### 3.13 X02 配置（2 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [configuration.plan_recommendation_revision.entries](../../db/migrations/00074_plan_recommendation_order.sql#L5) | 薪酬计划推荐顺序 | 具名列和明细表 | 按推荐修订存计划 ID、优先级、行序、计划原名及修订、范围版本。一版内计划唯一，允许相同优先级，核对同级的原显示顺序。[依据](../../internal/contexts/compensation/infra/postgres/recommendations.go#L189) | `wt-dev-c` | 待整改 |
| [configuration.plan_scope_version.policy](../../db/migrations/00060_compensation_plans.sql#L9) | 薪酬计划适用范围 | 具名列和明细表 | 规则版保存模式和观察期间，逐行保存维度、组、目标、排除标志、原码／名及来源记录和修订。用命中和排除样本复核当版适用范围。[依据](../../internal/contexts/configuration/public/applicability.go#L23) | `wt-dev-c` | 待整改 |

### 3.14 X03 访问授权（5 列）

| 当前物理列 | 业务对象 | 整改去向 | 替代结构与该行核对重点 | 实施分支 | 状态／销项证据 |
| --- | --- | --- | --- | --- | --- |
| [access.grant_assignment.attribution](../../db/migrations/00080_payroll_attribution_scope.sql#L21) | 工资核算业务授予 | 具名列和明细表 | 以原授予保存支付主体、工资定义和有序工资组的原 ID、修订及显示值，区分空范围与逐组范围。核对撤权前后的旧工资读取及原授权查询。[依据](../../internal/contexts/access/infra/postgres/assignment.go#L139) | `wt-dev-a`（增项） | 已整改 · 00109 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [00111 并发读取复验，720ea379](../verification/037-payroll-access-original-columns.md#7-并发办理的授权读取) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [access.grant_revision.command](../../db/migrations/00058_access_grant_versions.sql#L34) | 业务授予 | 具名列和明细表 | 授权动作单列原请求、授撤类别、主体、角色／范围／字段版本和适用期间，各动作所需多值按原提交分行。按现行等价规则复验同号同内容返回原修订、同号不同内容拒绝。[依据](../../internal/contexts/access/infra/postgres/assignment.go#L93) | `wt-dev-a` | 已整改 · 00109 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [00111 并发读取复验，720ea379](../verification/037-payroll-access-original-columns.md#7-并发办理的授权读取) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [access.management_mandate.attribution](../../db/migrations/00080_payroll_attribution_scope.sql#L22) | 工资管理职责委派 | 具名列和明细表 | 按原委派单列支付主体与工资定义，逐项保留工资组原选值、修订及顺序。复验一份有效委派覆盖所选组、发放上限和原份收回。[依据](../../internal/contexts/access/infra/postgres/management_policies.go#L363) | `wt-dev-a`（增项） | 已整改 · 00109 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [00111 并发读取复验，720ea379](../verification/037-payroll-access-original-columns.md#7-并发办理的授权读取) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [access.management_mandate.pay_scope](../../db/migrations/00076_base_pay_grant_scope.sql#L15) | 管理职责委派 | 具名列和明细表 | 管理职责委派保存计划模式、部门、职级和可委派计划上限，部门明细逐项保存是否包含下级。分别复验委派上限与已发授予，同时验证第 4 节的数据库版本准入。[依据](../../internal/contexts/access/application/pay_scope.go#L24) | `wt-dev-a` | 已整改 · 00109 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [00111 并发读取复验，720ea379](../verification/037-payroll-access-original-columns.md#7-并发办理的授权读取) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |
| [access.query_target.pay_scope](../../db/migrations/00076_base_pay_grant_scope.sql#L3) | 业务授予 | 具名列和明细表 | 每份授予保存计划模式及部门、实际职级、计划明细，保留原显示值和部门含下级标志。复验至少一个部门、空职级不限、全部计划与指定计划，以及第 4 节的数据库版本准入。[依据](../../db/migrations/00076_base_pay_grant_scope.sql#L5) | `wt-dev-a` | 已整改 · 00109 · `4c1673db8760282a9f14d7304a98cf834f6944d5` · [037 逐列实证](../verification/037-payroll-access-original-columns.md) · [00111 并发读取复验，720ea379](../verification/037-payroll-access-original-columns.md#7-并发办理的授权读取) · [职务主线 ec0d9430](../verification/037-payroll-access-original-columns.md#8-职务系列职类与工资办理的最终汇合) · [岗位主线 b4ee07ca](../verification/037-payroll-access-original-columns.md#10-岗位与汇报层级主线的交付复核) |

## 4 执行与关闭

**首批已完成 M01 身份证件两列。** 00087 按实例、人员、档案来源版本、证件行 ID 核对全部回填，保留证件修订和行序。两版共用修订、目录与手工签发地、字段撤权、入职原件及原号重送均已实测。复审修复后，两份各含 120 万行证件的旧库均通过正式命令升级及重跑，00031、00036、00038 原备份通过逐表及回执核对。该轮固定验收环境以保留的原数据复验提交 `c69cff7`。[首批验证及原址样本](../verification/517-m01-document-columns.md) · [升级时限与旧备份复验](../verification/517-m01-document-upgrade-retest.md)

接入 036 主线后，固定环境 `m01-profile-f` 已更新至 `e54ca92`。原址 Web 4386、API 8386、DB 54376 继续使用原卷。备份还原、升级重跑和原库更新后，22 张业务表共 595 行逐表核对一致。经办人及只读者从原菜单查回历史证件并复核遮罩，经办人查回四笔原回执。F 在验收结束或下次更新时复查。[固定样本](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33)

工时发布批在主线合并提交 `75ad6c99f27e06cdf434ac8bc52f9298b8b40398` 的 00089 实库退出 1 列。以 00088 的 131 列为基准，新装、带数据旧库和 4386 原库目录一致，剩 130 列。累计登记 133 列，已整改 3 列。F 本轮认领 19 列，已整改 1 列，余 18 列，增项 0。[实库差集与逐原件核对](../verification/518-worktime-publication.md)

第二批目录对账提交 `fac4cb5cb79c` 含主线 `75ad6c99f27e`。004 系统目录实测 10 个 schema、97 张有 JSON 类列的表、112 个物理列。与 00088 的 131 列按完整列名对齐，退出 19 列，新增 0 列。按实施分支的“已退出 / 开工”计数为 A 0/24、B 0/19、C 0/25、D 0/22、E 0/22、F 19/19。A 的开工数含两项增列。F 认领 19，已整改 19，剩 0，增项 0。此前证件两列另计，全仓累计登记 133，已整改 21。[实库目录](../verification/data/518-personnel-employment/after-f-00104.tsv) · [逐列与直接消费验收](../verification/518-personnel-employment-offer.md) · [按 517 实施分支比较两份实库目录](../verification/data/518-personnel-employment/compare-catalogs.py)

E 的任职与占编规则于主线 `13d652313d32636c2877066675d13bb580900749` 退出 `staffing.assignment_policy_member.fact`。该版正式新装和 00089 带数据旧库实存 129 列。相对 00088 开工的 131 列，E、F 各退出 1 列。含此主线的 F 受测提交 `3f67ce4699985ed7fbb9747b0eb0c7db0df2d12c` 在相同条件下实存 111 列，退出本批 18 列，新增 0。此候选累计登记 133 列、已整改 22 列，A 余 22 加两项增列、B 余 19、C 余 25、D 余 22、E 余 21、F 余 0。[E 合并后的主线实库](../verification/data/518-personnel-employment/main-00089-00093.tsv) · [E、F 合流实库及两侧旧账本](../verification/518-personnel-employment-offer.md#merged-policy-ledger)

B 的法律实体用途绑定在主线 `fb3df251b92df62951724e4992fae825471a325a` 退出 1 列，与 00088 开工基线相比已退出 B、E、F 各 1 列，实库余 128 列。含 B、E 两批的 F 受测提交 `b80788632a7c0bfc83653a82afe8c64554cd9632` 实存 110 列，F 本批恰退出 18 列。该候选累计登记 133 列，已整改 23 列。按实施分支实存 A 22 加两项增列、B 18、C 25、D 22、E 21、F 0。[主线与候选的实库账本及逐键比较](../verification/518-personnel-employment-offer.md#merged-purpose-ledger)

B 的职务系列与职类在主线 `d1ff9bc51f8ba125b8537df94f93069d675d0814` 再退出 18 列，92 个正迁移版本实存 110 列。至此 B 认领的 19 列均已合入。F 合流受测提交 `abef18805da5249de4e6eebae4769873f223af57` 在新装与有资料旧库均实存 92 列，差集恰为 F 的本批 18 列。对照 00088 开工基准，候选累计退出 39 列、无新增，计入此前证件两列为累计登记 133 列、已整改 41 列。按实施分支实存 A 22 加增项 2、B 0、C 25、D 22、E 21、F 0。[B 新主线和 F 候选的完整目录、原件及两侧账本](../verification/518-personnel-employment-offer.md#merged-classification-99)

E 在主线 `bcd0bf85e04bf145580d8565d7ac21e5b360a19a` 交付岗位汇报、职务和岗位的 21 列。95 个正版本实存 89 列，较 00088 开工退出 42 列、新增 0。B 的 19 列和 E 的 22 列已合入，F 在该主线已合 1 列、余 18 列。F 合流受测提交 `0a489b4b24d199099a329df00c79337845050f6c` 的 98 个正版本实存 71 列，差集恰为 F 本批的 18 列。候选较开工 131 列退出 60 列，计入此前证件两列为累计登记 133、已整改 62。候选按实施分支实存 A 22 加增项 2、B 0、C 25、D 22、E 0、F 0。[E 主线与 F 候选的有序目录、两侧实库和按原键对账](../verification/518-personnel-employment-offer.md#merged-job-position-110)

A 在主线 `de7f74563c63abe63d17ed9fe57c4ac7ec81bced` 交付基线 22 列及两项计薪归属增列，102 个正版本实存 65 列。A、B、E 的全部认领列均已合入。F 在该主线已合 1 列、余 18 列。F 合流受测提交 `5d45c57d113358c180a03640aaa0b24d672f0b40` 的 105 个正版本实存 47 列，相较开工 131 列退出 84 列、新增 0。含更早两项证件整改，候选累计登记 133、已整改 86。按分支实存 A 0、B 0、C 25、D 22、E 0、F 0。[A 主线和 F 候选的系统目录、真实旧库及原采用](../verification/518-personnel-employment-offer.md#merged-payroll-access-111)

主线合并 `94d52831f25ba57f91c2265b51f426c1e28521bd` 已实测。F 两批认领 19 列、已销项 19 列、剩余 0、增项 0。与 00088 开工的 131 个物理列逐名比较，合计退出 84 列、新增 0 列，实存 47 列。计入更早的两项证件整改，共登记 133 项、已整改 86 项。按分支实存 A 0、B 0、C 25、D 22、E 0、F 0。[F 两批的合并、分片和固定原址](../verification/518-personnel-employment-offer.md#f-delivery) · [主线 47 列完整清单](../verification/data/518-personnel-employment/after-f-and-00111.tsv)

工资组修订由 A 负责。旧日历取原修订的次月 10 日，新日历取更正后的 15 日，作为跨批对账样本。核对前后支付主体采用、声明、绑定及工资归属。[工资组采用结构](../../internal/contexts/payroll/public/groups.go#L44) · [日历按原修订取数](../../internal/contexts/payroll/infra/postgres/groups.go#L604)

**X03 的授权范围涉及升级和启动。** 当前存储准入依迁移账本 00076 核对两个 `pay_scope` 列，依 00080 核对两个 `attribution` 列。切换其中任一列时，按迁移版本识别旧结构和替代结构，随当前权限查询一并更新。用受支持的旧账本带原授予升级、重跑 upgrader、启动 API，再核对已有委派和授权范围。新装库也须通过当前结构校验。[准入判定](../../internal/bootstrap/runtime.go#L599) · [旧账本用例](../../internal/bootstrap/t07_storage_admission_integration_test.go#L89)

其余批次按对象及消费依赖安排。职务类对象要把原修订、来源成员、当前投影、历史和回执作为同一条读取链验证。付款和成本保留各自收到的原行，按原事件和提交号重放。各域独占自己的表及迁移，实施阶段按 [003](../adr/003-implementation-stages.md) 保护持久环境并回收自有临时资源。

同步含数据库结构变更的主线时，用该提交的新装库复核本表。每批实施结束时，表所属域再将迁移前后实库清单按完整物理列名对齐，保留原行以便追溯。主线中首次发现的遗漏登记其基线。评审中的候选变更新增未授权列，须在该候选中改为具名列或明细表。已整改的同名列若在实库再次发现且未经授权，重新列为待整改。全部行都有销项或有效逐列授权的证据，且实库剩余未授权列为零后，方可关闭本计划并依 [014](../governance/014-document-management.md#82-归档) 归档。

<a id="parallel-assignment"></a>
<a id="batch-2-prompt"></a>

### 4.1 六个固定分支的并行分工

本轮以 00087 新装库导出的 **129 个物理列**为分配基线，每列只设一个实施分支。同一张表的所有待整改列归同一分支，同一主数据对象的修订、来源、投影与回执放在一起。第 3 节“实施分支”栏可以按完整列名查负责人，最后一栏继续记录逐列销项证据。[129 列基线](../verification/data/517-document-columns/after-00087.tsv) · [合流后的 131 列清单](../verification/data/517-document-columns/after-00088.tsv)

| 固定分支 | 本轮 129 列 | 负责的对象及列数 | 合流增项 |
| --- | ---: | --- | ---: |
| `wt-dev-a` | 22 | X03 授权命令和范围 3，M10 工资核算 11，M11 税务 1，M12 参缴 1，M14 工资付款 3，M15 成本 3 | 2 |
| `wt-dev-b` | 19 | M02 法律实体用途绑定 1，M03 职务系列 9、职类 9 | 0 |
| `wt-dev-c` | 25 | M09 薪标与计划 8、基本工资核定与下发 3、个人待遇 2、调薪 5、年度奖金 5，X02 薪酬计划适用范围与推荐顺序 2 | 0 |
| `wt-dev-d` | 22 | M03 职级 9、职级阶梯 9、编制额度 4 | 0 |
| `wt-dev-e` | 22 | M03 职务 9、岗位 9、岗位汇报层级 3、任职与占编规则 1 | 0 |
| `wt-dev-f` | 19 | M01 人员资料 8，M04 任用与任职 7，M05 招聘录用 3，M07／M08 工时与缺勤发布 1 | 0 |
| **合计** | **129** | **六个固定分支各自制定实施方案** | **2** |

036 随主线带入的 `access.grant_assignment.attribution` 和 `access.management_mandate.attribution` 在 00088 清单中首次出现，由 A 归口、单列排期。两列在第 3.14 节标记“增项”，与上述 129 列合计覆盖当前全部 131 个待整改列。首批已销项的两列证件字段沿用第 3.1 节的历史记录。

**开始与交付。** 六个分支从包含本分工的已合入 `main` 提交起步，记录各自实际基线，并在本分支的编号计划中决定拆批、迁移、读写切换和验证。各自使用独立工作树及测试库，在需要迁移时按公开号簿登记依赖。完成一批后由实施分支在第 3 节对应行填写迁移号、受测提交和验证记录。F 维护总清单，在各批合入后按 004 系统目录汇总实际差集。[分支协作规则](../governance/005-branches-and-documents.md#6-并行开发与跨主机协作) · [迁移号簿](../../db/migrations/README.md)

**需要对接的边界。** B、D、E 共享 M03 存储入口，由 D 协调共同入口的变更及合入顺序。各自负责表及其回归，并联合核对职务与职类、岗位与额度的历史引用。F 的任职和出勤向 C、A 提供来源，C 的下发由 A 的工资采用消费，B 的支付主体用途绑定供 A 查回。涉及公开合同时，源域与消费域在各自方案中约定原标识、版本及联合用例。涉及数据库准入时，各分支随自己的迁移核对已交付账本和重试路径，按实际依赖衔接独立交付。[M03 共用存储](../../internal/contexts/staffing/infra/postgres/store.go) · [工资下发与采用](../specs/m10/221-award-delivery-adoption.md)
