# CHNHCM-033 X03 权限管理静态原型图设计计划

本计划审核 X03 权限管理模块的全部功能及其原型页面。HR 负责人确定企业怎样分工。安全管理员在「设置 → 安全管理」维护可复用的职责、责任范围和字段，按角色允许的用途把职责授给承担本职或代理工作的账号，并能调整、收回和查明变更。主岗、兼岗或多名员工都可以用来检验同一条范围规则。企业如何登记个人信息的使用目的及依据，见图 24a 的规划原型。[032 HCM 业务角色与职责目录](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix) · [计划登记](../../governance/registry.json)

2026-12-01 已在本机 PeopleSoft 中文学习实例打开既有角色、许可权列表和 HRMS 行级安全记录。原型调整及可复查的菜单、样例见[实页复评](#ps-local-review)。

**第一次看图**可沿一项职责走完管理员的工作。先看角色能办哪些事、涉及哪类记录，再看可复用的范围规则。给账号授权时确定它实际负责哪些记录，收回前核对结束的授予和仍有效的其他授予。[04b 定义角色](../../specs/x03/prototype/033-access-management/pages/04b-role-publish.png) · [06 定义范围策略](../../specs/x03/prototype/033-access-management/06-scope-policy-form.png) · [09 分配职责](../../specs/x03/prototype/033-access-management/09-grant-form.png) · [12b 收回一份授予](../../specs/x03/prototype/033-access-management/pages/12b-revoke-grant.png)

截至 2026-12-02，逐页对照和管理功能清点已完成，共 47 条 X03 管理页或同页状态记录。最后独立复核了已发布字段策略的基本资料，补上仅授部分字段及未授字段两种原型。该轮留下了授予表单的用途保存和键盘焦点问题。[管理功能核对表](#x03-functional-coverage) · [图集](#prototype-gallery) · [字段策略实查](#review-07b) · [授予表单问题](#review-09b)

2026-12-03，用户免除由 HR 和安全管理员按核心稿具名签收的要求。033 以原型逐页复核和 09b 产品复验结项。工资端固定环境的独立复签由 C 在 031 登记。[09b 产品复验及归档交接](../../verification/033-grant-form-keyboard.md)

## 1 设计安排与边界

| 工作 | 责任与本次产出 |
| --- | --- |
| 盘点要画的功能 | A 以 028 的「账号、角色、授权」三个菜单为目录，逐项列出管理动作、详情栏目和异常状态。X03 的实例管理员引导、恢复、交接列为独立管理功能。目标架构功能标明当前入口和规划状态。 |
| 绘制原型 | 原图集保留 01–24 的编号。01–17 展示日常管理及其规则，23、24 说明受控运维和目标能力。18–22 留作业务权限生效的参考。管理端有独立办理决定但缺图的，在原图号下补页，交付物为静态 PNG。 |
| 核对图稿 | 每轮从一个 X03 管理页出发，对照本机 PeopleSoft 的安全配置或管理页、028 合同和 012 页面约定，核对谁能管、能授到哪里、改后何时生效、怎样查回。 |
| 看图评审 | HR 负责人和安全管理员按第 3 节评审。业务代表仅确认本职责和范围能否表达实际分工。本次结项采用原型复核与产品实测，具名签收按 2026-12-03 的用户决定免除。 |
| 提交与 PR 交付 | 逐页复核及全功能对照完成后，提交本次设计和规范更改，同步远程最新基线，在合入最新变更的工作树复查图稿、引用和所需检查。推送 `wt-dev-a`，创建或更新面向 `main` 的同一交付 PR，跟踪至最终提交的适用检查全部通过。交付时登记提交号、PR 地址、最终检查及复验结果。[005 分支与文档规则](../../governance/005-branches-and-documents.md) · [137 验证规则](../../governance/137-actions-and-validation.md) |

设计沿用行业中可复用的分工方式。Fusion HCM 建议优先按 HR 职责范围授予人员访问，并复用安全范围。PeopleSoft HCM 可按部门树、业务单元或公司划分可访问的记录。图 05、06 将这些做法用于本项目的组织、人群及薪酬专业范围，图 16 单列现有的指定对象查询职责。[Fusion HCM 职责范围建议](https://docs.oracle.com/en/cloud/saas/human-resources/faqbs/best-practices-for-data-roles-and-security-profiles.html) · [PeopleSoft HCM 数据范围](https://docs.oracle.com/cd/G20540_01/hcm92pbr51/eng/hcm/hhaf/UnderstandingDataPermissionSecurityforHCM-e32975.html) · [032 行业取舍](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#5-行业做法取舍)

三个日常入口为「设置 → 安全管理 → 账号、角色、授权」。已有管理和定向查询行为以 028 至 030 为依据。按责任范围办理工资、各模块接入以及后台处理示意分别对应 031、032 和 X03 目标架构。以下图片用于确认页面表达与预期结果，实际交付状态查各自的验证记录。[028 管理员合同](../../specs/x03/028-local-account-and-authorization.md) · [029 实际页面与办理记录](../../verification/029-grant-management-experience.md) · [030 查询验证](../../verification/030-assignment-base-pay-access.md) · [031 工资职责方案](../../plans/031-assignment-base-pay-write-access.md) · [X03 目标架构](../../architecture/target/modules/x03.md)

## 2 原型图集

<a id="prototype-gallery"></a>

当前[九张核心页面](../../specs/x03/prototype/033-core-pages/index.html)使用角色生效日期时间轴。小王和徐宁的权限随同一角色自动调整，个人授予编号与期限独立。角色目录、调整日期及影响页可打开交互稿和 1440×900 原图。下方逐轮记录和 133 张原图保留当时的评审依据，其中按角色版本逐人采用的设计已经撤下。[现行角色规则](../../specs/x03/028-local-account-and-authorization.md#x03-br-005) · [九图总览](../../specs/x03/prototype/033-core-pages/overview.png)

在浏览器离线打开[权限管理原型图册](../../specs/x03/prototype/033-access-management/index.html)。按账号、角色、授权或受控运维找图，也可按图号检索、对照同页状态、阅读本轮复核原文。办理路径包括[新经办人取得职责](../../specs/x03/prototype/033-access-management/index.html#path=onboarding)、[只收回代理](../../specs/x03/prototype/033-access-management/index.html#path=revoke-proxy)、[停用共享版本](../../specs/x03/prototype/033-access-management/index.html#path=version-impact)。[先换到 V2 再撤销](../../specs/x03/prototype/033-access-management/index.html#path=adopt-then-revoke)使用另一条时间线。

点任一缩略图可看原尺寸。图中的管理时刻按北京时间显示。业务金额仅出现在经办人的业务样例中。[012 共享页面约定](../../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [026 日期与时刻](../../adr/026-date-display-and-input-format.md)

### 2.1 企业怎样分工

2026-12-02 的方案修订按 035 区分角色允许的对象和每份授权的实际记录。下表是下一轮看图的依据。前述 47 条对标及九张核心页记录的是各自原受评版本，具名签收按本计划结项决定免除。[035 对象与范围](../../architecture/035-hcm-protected-data-and-access-scope.md#protected-records) · [028 授权表单](../../specs/x03/028-local-account-and-authorization.md#grant-data-scope)

| 核心页 | 评审者应能从该页作出的决定 |
| --- | --- |
| 02–04 角色目录、时间轴及生效记录，09 角色影响 | 识别业务角色的动作、适用对象、允许条件和字段上限。查明生效日改变哪些权限，以及两名持有人各自的责任范围。 |
| 05 账号授权、06 授予、07 收回 | 将同一调薪角色分别分给运营部和研发部，直接选择各自的部门、下级口径、实际职级条件和计划。列表与收回确认能辨认每份分工。 |
| 08 管理委派 | 核对管理员既能管目标账号，也能委派整条范围及字段、用途和期限。只负责某部门的管理员不能授出全部部门或超出上限的计划。 |

图 01 供 HR 确定企业可分别授予的职责及其责任范围。工资核算行已按 032 校正，可分别授予「执行试算」「查看试算结果」。经办人保存基本工资后，系统自动向计薪提供依据。[032 现行职责矩阵](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix) · [04c 本轮校正](#review-04c)

[![图 01 企业十类职责、范围与单独核权事项](../../specs/x03/prototype/033-access-management/01-responsibility-map.png)](../../specs/x03/prototype/033-access-management/01-responsibility-map.png)

### 2.2 账号、角色与可复用策略

图 02 的账号查找见 02a，普通账号开户见 02b。两张单页分别呈现实际办理决策；原合图供回看两步的顺序。

[![图 02a 账号目录、同名辨认与无匹配结果](../../specs/x03/prototype/033-access-management/pages/02a-account-directory.png)](../../specs/x03/prototype/033-access-management/pages/02a-account-directory.png)

[![图 02b 新建账号、获管归属和登录名不可用时的反馈](../../specs/x03/prototype/033-access-management/pages/02b-account-create.png)](../../specs/x03/prototype/033-access-management/pages/02b-account-create.png)

图 03 的账号基本资料与改归属见 03a，普通账号凭据重置见 03b，账号停用及重新启用见 03c。

[![图 03a 账号基本资料、原与新管理归属及三种权限结果](../../specs/x03/prototype/033-access-management/pages/03a-account-owner.png)](../../specs/x03/prototype/033-access-management/pages/03a-account-owner.png)

[![图 03b 重置普通账号凭据的办理页和返回结果](../../specs/x03/prototype/033-access-management/pages/03b-credential-reset.png)](../../specs/x03/prototype/033-access-management/pages/03b-credential-reset.png)

[![图 03c 同一账号停用和重新启用的两次办理与留痕](../../specs/x03/prototype/033-access-management/pages/03c-account-state.png)](../../specs/x03/prototype/033-access-management/pages/03c-account-state.png)

图 04a 单列角色与策略目录，展示同名的两个可用版本、独立停用的旧角色，以及按类型查找策略的结果。

[![图 04a 角色与策略目录、按名称和类型查询及无匹配结果](../../specs/x03/prototype/033-access-management/pages/04a-role-directory.png)](../../specs/x03/prototype/033-access-management/pages/04a-role-directory.png)

图 04b 对照同一角色首次发布与从 V1 新增版本。可辨认本次采用的策略、保存结果，以及已授予 V1 的经办人如何换版。

[![图 04b 新建角色、复用策略及发布新版本](../../specs/x03/prototype/033-access-management/pages/04b-role-publish.png)](../../specs/x03/prototype/033-access-management/pages/04b-role-publish.png)

图 04c 展示已发布角色的基本资料。部门名录用本机已有配置说明一项职责可以查看哪个业务单元的哪些部门字段。另两张是同页的规划样例，可比较同一调薪角色在 V1、V2 中的读写差异。[调薪角色 V1](../../specs/x03/prototype/033-access-management/pages/04c-role-adjustment-v1.png) · [调薪角色 V2](../../specs/x03/prototype/033-access-management/pages/04c-role-adjustment-v2.png) · [实页对比与复核](#review-04c)

[![图 04c 部门名录角色的基本资料、所管业务单元、可读字段与可写字段](../../specs/x03/prototype/033-access-management/pages/04c-role-department.png)](../../specs/x03/prototype/033-access-management/pages/04c-role-department.png)

图 05a 用相同的三份任职核对两种部门层级。图中人员仅作规则走读样例。

[![图 05a 仅本部门与含下级对同一批任职的覆盖差异](../../specs/x03/prototype/033-access-management/pages/05a-organization-assignment-scope.png)](../../specs/x03/prototype/033-access-management/pages/05a-organization-assignment-scope.png)

图 05b 对照员工本人、经理服务和对口 HR 的规则人群，并用三份模拟任职核对入组结果。

[![图 05b 本人、经理层级及规则人群的成员判断](../../specs/x03/prototype/033-access-management/pages/05b-person-manager-group.png)](../../specs/x03/prototype/033-access-management/pages/05b-person-manager-group.png)

图 05c 是同一张范围策略详情页。打开「运营部基本工资范围」可核对负责的任职、部门层级和准用计划，比较 V1 限定计划与 V2 全部合格计划。打开「华东工资核算范围」则核对薪资责任主体、核算配置和对应的计薪归属。[全部合格计划](../../specs/x03/prototype/033-access-management/pages/05c-all-eligible-plans.png) · [工资核算范围](../../specs/x03/prototype/033-access-management/pages/05c-payroll-membership.png) · [本机回查与对照结果](#review-05c)

[![图 05c 运营部基本工资范围 V1，可覆盖的任职及限定的计划 A、C](../../specs/x03/prototype/033-access-management/pages/05c-compensation-payroll-scope.png)](../../specs/x03/prototype/033-access-management/pages/05c-compensation-payroll-scope.png)

| 图 02 账号目录与开户 | 图 03 账号资料、启停与恢复 |
| --- | --- |
| [![图 02 目录、开户与管理归属](../../specs/x03/prototype/033-access-management/02-accounts.png)](../../specs/x03/prototype/033-access-management/02-accounts.png) | [![图 03 改归属、查看授权、重置凭据、停用和重新启用](../../specs/x03/prototype/033-access-management/03-account-lifecycle.png)](../../specs/x03/prototype/033-access-management/03-account-lifecycle.png) |
| **图 04 建角色、选动作、发布版本** | **图 05 组织、人群和专业范围怎样组合** |
| [![图 04 角色与策略目录、新建和新增版本](../../specs/x03/prototype/033-access-management/04-role-versions.png)](../../specs/x03/prototype/033-access-management/04-role-versions.png) | [![图 05 组织、本人或经理关系、人群、薪酬计划、薪资主体和核算配置](../../specs/x03/prototype/033-access-management/05-scope-rules.png)](../../specs/x03/prototype/033-access-management/05-scope-rules.png) |
| **图 06 设置一份可复用的范围策略** | **图 07 哪些字段可读、可写，用于哪项工作** |
| [![图 06 设置运营部含下级、同一任职实际职级等于 P5、准用计划 A](../../specs/x03/prototype/033-access-management/06-scope-policy-form.png)](../../specs/x03/prototype/033-access-management/06-scope-policy-form.png) | [![图 07 个人金额读写、原回执和报表导出用途](../../specs/x03/prototype/033-access-management/07-field-purpose.png)](../../specs/x03/prototype/033-access-management/07-field-purpose.png) |

**图 07b　查一份已发布的字段策略。** 管理员从「角色」打开具体版本，在「基本资料」看清这份策略可读、可写哪些字段。两张图使用相同栏目。[本机两份策略及 PeopleSoft 对照](#review-07b)

| 只授予读取编码、名称 | 可读和可写均未授予 |
| --- | --- |
| [![编码、名称可读，未授予可写字段](../../specs/x03/prototype/033-access-management/pages/07b-field-version-directory.png)](../../specs/x03/prototype/033-access-management/pages/07b-field-version-directory.png) | [![可读与可写清单均为空](../../specs/x03/prototype/033-access-management/pages/07b-field-version-empty.png)](../../specs/x03/prototype/033-access-management/pages/07b-field-version-empty.png) |

### 2.3 分配职责与逐份收回

[![图 09 安全管理员将运营部、含下级、计划 A 的调薪职责以本职授予小王](../../specs/x03/prototype/033-access-management/09-grant-form.png)](../../specs/x03/prototype/033-access-management/09-grant-form.png)

<a id="prototype-09b"></a>

**图 09b　给同一位经办人换选角色。** 接收人、组织范围、本职来源和期限相同。左图从「组织名录查阅」换到只允许查看部门的角色。右图是再切回多用途角色后，未经选择就保存，管理员按就地提示打开用途选项。两张均为图 09 的同页状态。[本机操作、现行差异及复核](#review-09b)

| 唯一用途随当前角色带入 | 返回多用途角色后选择本次用途 |
| --- | --- |
| [![换到部门名录角色，固定显示部门用途](../../specs/x03/prototype/033-access-management/pages/09b-role-single-purpose.png)](../../specs/x03/prototype/033-access-management/pages/09b-role-single-purpose.png) | [![切回组织名录角色，部门与业务单元均可选，当前尚未选定](../../specs/x03/prototype/033-access-management/pages/09b-role-select-purpose.png)](../../specs/x03/prototype/033-access-management/pages/09b-role-select-purpose.png) |

图 08a 单列授权账号目录，对照两位管理员在同一查询下能看到的账号和授予数量。

[![图 08a 查找授权账号及区分可见零份、无计数和隐藏列](../../specs/x03/prototype/033-access-management/pages/08a-grant-account-directory.png)](../../specs/x03/prototype/033-access-management/pages/08a-grant-account-directory.png)

图 08b 单列该账号的业务授予，辨认同一职责的本职和代理，并按完整授予编号定位。

[![图 08b 同一账号的逐份授予、筛选、期限和准确定位](../../specs/x03/prototype/033-access-management/pages/08b-account-grants.png)](../../specs/x03/prototype/033-access-management/pages/08b-account-grants.png)

图 11a 从一份本职授予查看办理事项、范围及有效期。另附同一明细页的五种状态样例。

[![图 11a 小王的本职授予明细](../../specs/x03/prototype/033-access-management/pages/11a-allow-detail.png)](../../specs/x03/prototype/033-access-management/pages/11a-allow-detail.png) · [图 11a 五种状态对照](../../specs/x03/prototype/033-access-management/pages/11a-allow-states.png)

图 11b 展示迁入的人员名录限制。管理员可核对受限人员及字段，再决定是否移除这一条。

[![图 11b 存量拒绝明细](../../specs/x03/prototype/033-access-management/pages/11b-deny-detail.png)](../../specs/x03/prototype/033-access-management/pages/11b-deny-detail.png) · [图 11b 移除确认](../../specs/x03/prototype/033-access-management/pages/11b-remove-confirm.png)

图 12a 按同一份代理并排显示原来与拟采用的职责、范围和字段。

[![图 12a 比较同一份代理换版前后的可办事项和字段](../../specs/x03/prototype/033-access-management/pages/12a-adopt-version.png)](../../specs/x03/prototype/033-access-management/pages/12a-adopt-version.png)

图 12b 在同一确认页辨认要收回的代理和管理员可见、仍覆盖这项工作的本职。

[![图 12b 撤销一份代理及核对剩余本职](../../specs/x03/prototype/033-access-management/pages/12b-revoke-grant.png)](../../specs/x03/prototype/033-access-management/pages/12b-revoke-grant.png) · [四种办理影响对照](../../specs/x03/prototype/033-access-management/pages/12b-revoke-effects.png)

| 图 08 从账号找到每一份授权 | 图 10 限时代理及起止时间 |
| --- | --- |
| [![图 08 当前可见授予数、逐份筛选和分页](../../specs/x03/prototype/033-access-management/08-grant-directory.png)](../../specs/x03/prototype/033-access-management/08-grant-directory.png) | [![图 10 限时代理、立即或将来生效、到期](../../specs/x03/prototype/033-access-management/10-grant-proxy.png)](../../specs/x03/prototype/033-access-management/10-grant-proxy.png) |
| **图 11 查看本份允许或存量显式拒绝** | **图 12 采用新版本、撤销选中的一份** |
| [![图 11 授予明细、版本绑定、来源、五种状态及拒绝效果](../../specs/x03/prototype/033-access-management/11-grant-detail.png)](../../specs/x03/prototype/033-access-management/11-grant-detail.png) | [![图 12 对照版本差异、保留授予身份、只撤代理及另一份本职](../../specs/x03/prototype/033-access-management/12-grant-changes.png)](../../specs/x03/prototype/033-access-management/12-grant-changes.png) |

### 2.4 管理委派、核对影响与办理反馈

图 13a 从管理职责接收人出发，分别核对她获管的账号、可办的管理事项以及可授给业务经办人的权限上限。

[![图 13a 委派业务授权资格](../../specs/x03/prototype/033-access-management/pages/13a-issue-mandate.png)](../../specs/x03/prototype/033-access-management/pages/13a-issue-mandate.png) · [管理上限与期限样例](../../specs/x03/prototype/033-access-management/pages/13a-mandate-limits.png)

图 13b 在管理职责列表展开一份委派，用同一编号进入收回确认。

[![图 13b 按业务范围区分同名管理职责](../../specs/x03/prototype/033-access-management/pages/13b-mandate-list.png)](../../specs/x03/prototype/033-access-management/pages/13b-mandate-list.png) · [图 13b 收回选中的管理职责](../../specs/x03/prototype/033-access-management/pages/13b-revoke-mandate.png)

图 14a 展示从一个字段策略版本查看正在使用它或即将使用它的账号、业务授予和管理职责。附图为另一名管理员打开同一版本时所见。

[![图 14a 将可见影响与逐份引用明细对照](../../specs/x03/prototype/033-access-management/pages/14a-version-references.png)](../../specs/x03/prototype/033-access-management/pages/14a-version-references.png) · [图 14a 管理员仅可查看一份委派时](../../specs/x03/prototype/033-access-management/pages/14a-restricted-references.png)

图 14b 的同一张停用确认页有三种状态。先看每份职责会受到什么影响，再分别核对新授权加入或管理员仅能管理部分引用时的结果。

[![图 14b 停用调薪字段策略前逐份核对](../../specs/x03/prototype/033-access-management/pages/14b-disable-confirm.png)](../../specs/x03/prototype/033-access-management/pages/14b-disable-confirm.png) · [新增授权后的重新核对](../../specs/x03/prototype/033-access-management/pages/14b-disable-changed.png) · [超出管理范围时的确认页](../../specs/x03/prototype/033-access-management/pages/14b-disable-restricted.png)

图 15 用小王的一份限时代理串起两次变更，先采用新版，再收回代理。两条日志有不同提交编号，均可定位同一份授予。

[换版时的原值和新值](../../specs/x03/prototype/033-access-management/pages/15-adopt-history.png) · [撤销时的原提交和授予编号](../../specs/x03/prototype/033-access-management/15-change-log.png) · [变更日志的列筛选](../../specs/x03/prototype/033-access-management/pages/15-log-filter.png)

图 15b 从账号「陈安（chen.an）」查五笔办理。管理两个业务单元的人能核对移交前后的归属；只管华南的人从同一笔记录看到自己获准查看的一侧。重置凭据可以查到办理人和时间。

[五笔账号办理记录](../../specs/x03/prototype/033-access-management/pages/15b-account-history.png) · [只查凭据重置](../../specs/x03/prototype/033-access-management/pages/15b-account-reset.png) · [华南管理员所见的移交记录](../../specs/x03/prototype/033-access-management/pages/15b-account-owner.png) · [15b 实页对标与复查](#review-15b)

图 15c 用「部门资料查阅」的两个版本查一笔停用。V1 列出首次建立和后续停用，V2 仍可用。即使两版同名、三笔办理显示在同一秒，也可以展开来源查看准确的版本和原提交。

[谁建立、谁停用了 V1](../../specs/x03/prototype/033-access-management/pages/15c-role-v1-history.png) · [V2 的新增记录](../../specs/x03/prototype/033-access-management/pages/15c-role-v2-history.png) · [在 V2 筛选停用记录](../../specs/x03/prototype/033-access-management/pages/15c-role-v2-filter.png) · [15c 实页对标与复查](#review-15c)

图 16 是 030 既有定向查询的授权表单。选人员时以现用编号辨认同名员工；选任期时还要核对雇用记录和起止日期。主图用同部门、同日起任的两行说明为什么要区分主岗与兼岗。

[选择兼岗工资查询目标](../../specs/x03/prototype/033-access-management/16-directed-read.png) · [名录查询按人选](../../specs/x03/prototype/033-access-management/pages/16-directory-person.png) · [原目标失效后重选](../../specs/x03/prototype/033-access-management/pages/16-reselect-term.png) · [再聘仍用 0 号时区分两段任期](../../specs/x03/prototype/033-access-management/pages/16-rehire-term.png)

图 17a 展开图 17 左上角的未保存提示。在撤销代理表单填写事由后点「取消」，可以继续编辑这一份草稿，也可以放弃并回到原代理行。

[![图 17a 尚有未保存修改时的选择](../../specs/x03/prototype/033-access-management/pages/17a-unsaved-dialog.png)](../../specs/x03/prototype/033-access-management/pages/17a-unsaved-dialog.png) · [继续编辑时的原表单](../../specs/x03/prototype/033-access-management/pages/12b-revoke-grant.png) · [放弃后返回原代理行](../../specs/x03/prototype/033-access-management/pages/17a-return-to-grant.png)

图 17b 展开授权表单中需要重选的项目。主图和期限附图是同一次调薪代理草稿；任期附图是 030 定向查询的独立样例。

[![图 17b 原选调薪范围停用，保留其余仍有效的填写项](../../specs/x03/prototype/033-access-management/pages/17b-reselect-version.png)](../../specs/x03/prototype/033-access-management/pages/17b-reselect-version.png) · [选好新范围时代理期限已过](../../specs/x03/prototype/033-access-management/pages/17b-expired-deadline.png) · [兼岗资料变化后，按最新任职重新选择](../../specs/x03/prototype/033-access-management/pages/17b-changed-target.png)

图 17c 从一次撤销调薪代理的提交出发。断连时先查原提交，两张附图分别展示已撤销和原提交未办理。

[![图 17c 断连后从原表单查回本次提交](../../specs/x03/prototype/033-access-management/pages/17c-pending.png)](../../specs/x03/prototype/033-access-management/pages/17c-pending.png) · [已查回原代理的撤销结果](../../specs/x03/prototype/033-access-management/pages/17c-accepted.png) · [已确认原提交未办理](../../specs/x03/prototype/033-access-management/pages/17c-not-applied.png)

图 17d 从管理员保存时收到明确的权限拒绝出发。保留哪些账号、栏目和入口，取决于管理员此时仍承担什么职责。

[原账号仍可见，返回原行](../../specs/x03/prototype/033-access-management/pages/17d-visible-account.png) · [重开原账号后的可见栏目](../../specs/x03/prototype/033-access-management/pages/17d-mandates-only.png) · [原账号已移出管理范围](../../specs/x03/prototype/033-access-management/pages/17d-account-out-of-scope.png) · [安全管理职责全部收回](../../specs/x03/prototype/033-access-management/pages/17d-no-security-access.png)

| 图 13 谁可以给别人授权，最多授到哪里 | 图 14 这个版本被谁使用，能否停用 |
| --- | --- |
| [![图 13 六项管理资格、账号归属、动作字段用途与时限上限、撤销委派](../../specs/x03/prototype/033-access-management/13-management-mandate.png)](../../specs/x03/prototype/033-access-management/13-management-mandate.png) | [![图 14 业务授予与管理委派的引用、可见影响与越界阻止](../../specs/x03/prototype/033-access-management/14-version-impact.png)](../../specs/x03/prototype/033-access-management/14-version-impact.png) |
| **图 15 谁改了什么，如何查回当次办理** | **图 16 已有的指定人员或任职查询** |
| [![图 15 筛选变更、原值新值、事件编号、原提交及原授予](../../specs/x03/prototype/033-access-management/15-change-log.png)](../../specs/x03/prototype/033-access-management/15-change-log.png) | [![图 16 既有定向查询只选择准确人员或任期](../../specs/x03/prototype/033-access-management/16-directed-read.png)](../../specs/x03/prototype/033-access-management/16-directed-read.png) |
| **图 17 取消、并发变更、断连查回和失权** | |
| [![图 17 未保存保护、原号查回、冲突和清除失权内容](../../specs/x03/prototype/033-access-management/17-form-feedback.png)](../../specs/x03/prototype/033-access-management/17-form-feedback.png) | |

<a id="business-examples"></a>

### 2.5 业务权限生效的参考图

图 18–22 是此前绘制的经办人样例。它们可帮助检查同一职责是否覆盖正确的人、动作或字段。业务表单、工资计算、报表和自助服务的设计归相应业务模块。这些图在管理端复核进度中计零。

<details>
<summary>展开图 18–22 的既有业务用权样例</summary>

图 18 从经办人的人员名录选中一份实际任职。主图对照同一份调薪职责覆盖谁，两张评审附图分别核对职级与计划条件、调动与再聘。

[经办人从名录选择任职](../../specs/x03/prototype/033-access-management/pages/18-personnel-directory.png) · [按任职核对一份调薪职责](../../specs/x03/prototype/033-access-management/18-scope-members.png) · [同一任职和同一份职责的条件](../../specs/x03/prototype/033-access-management/pages/18-same-assignment-and-grant.png) · [调入、调出与再聘](../../specs/x03/prototype/033-access-management/pages/18-transfer-rehire.png)

图 19a 从陈禾的运营部兼岗进入「薪酬 → 调薪」。主图可并排核对调整前后的个人基本月薪，再按决定生效日查月薪带。一张附图改变生效日期，另一张从可用两份计划的独立样例开始。[本机实页记录与设计取舍](#review-19a)

[![图 19a 同一份任职的原月薪、新月薪及生效日制度](../../specs/x03/prototype/033-access-management/pages/19a-monthly-adjustment.png)](../../specs/x03/prototype/033-access-management/pages/19a-monthly-adjustment.png) · [改到十一月后，原拟金额超过当日上限](../../specs/x03/prototype/033-access-management/pages/19a-effective-day-band.png) · [两份计划都可用于本次调薪时自行选择](../../specs/x03/prototype/033-access-management/pages/19a-choose-monthly-plan.png)

图 19b 展示同一张调薪单明确被拒后，小王按现有查询权能去哪里。原工资、当日制度、所选任职各有独立的可见条件。[本机实页记录与设计取舍](#review-19b)

[原工资和制度均可查](../../specs/x03/prototype/033-access-management/pages/19b-pay-and-policy-visible.png) · [只能查个人基本工资](../../specs/x03/prototype/033-access-management/pages/19b-pay-only.png) · [只能查该任职](../../specs/x03/prototype/033-access-management/pages/19b-job-only.png) · [所选任职也不可用](../../specs/x03/prototype/033-access-management/pages/19b-assignment-unavailable.png) · [返回名录，重新选择](../../specs/x03/prototype/033-access-management/pages/19b-directory-return.png)

图 20 供 HR 联合核对收回授权和工资保存的先后。经办人看到的成功反馈和调薪原件各有单独样例。[本机实页与复查记录](#review-20)

[三种先后顺序](../../specs/x03/prototype/033-access-management/20-salary-save.png) · [首次定薪、调薪、更正和撤去](../../specs/x03/prototype/033-access-management/pages/20-award-actions.png) · [调薪刚保存成功](../../specs/x03/prototype/033-access-management/pages/20-saved-award.png) · [收回办理权后按历史查询权查看原件](../../specs/x03/prototype/033-access-management/pages/20-award-original.png)

图 21a 和图 20 共用同一张月薪保存结果。HR 在任职上确认工资后可以离开，系统已经从这笔核定记录了计薪来源。年薪例显示原年额与生效日，查询例显示同一笔月薪在另一位经办人权限下的样子。[本机实页及复核结论](#review-21a)

[月薪调至 8,500 元并保存](../../specs/x03/prototype/033-access-management/pages/20-saved-award.png) · [首次核定未来生效的 100,000 元年薪](../../specs/x03/prototype/033-access-management/pages/21a-annual-salary-source.png) · [只读同笔月薪](../../specs/x03/prototype/033-access-management/pages/21a-source-read-only.png)

| 图 18 同一职责覆盖谁，调动后怎样判断 | 图 19 调薪表单及撤权后的保存反馈 |
| --- | --- |
| [![图 18 同一组织多名员工、主兼岗、规则组、调出与再聘](../../specs/x03/prototype/033-access-management/18-scope-members.png)](../../specs/x03/prototype/033-access-management/18-scope-members.png) | [![图 19b 收回运营部调薪权后仍可按查询权读原工资](../../specs/x03/prototype/033-access-management/pages/19b-pay-and-policy-visible.png)](../../specs/x03/prototype/033-access-management/pages/19b-pay-and-policy-visible.png) |
| **图 20 两个会话的三种保存顺序与四项工资操作** | **图 21 核定保存、自动下发、试算与报表** |
| [![图 20 撤最后授权、先合法保存、只撤代理分别对应的核定和回执](../../specs/x03/prototype/033-access-management/20-salary-save.png)](../../specs/x03/prototype/033-access-management/20-salary-save.png) | [![图 21 从一次核定保存到试算、工资单与固定选集导出](../../specs/x03/prototype/033-access-management/21-payroll-report.png)](../../specs/x03/prototype/033-access-management/21-payroll-report.png) |
| **图 22 部门、岗位编制、人事事务、员工与经理页面** | |
| [![图 22 不同业务页的具体操作、字段和可见小计](../../specs/x03/prototype/033-access-management/22-other-modules.png)](../../specs/x03/prototype/033-access-management/22-other-modules.png) | |

</details>

### 2.6 实例运维和目标架构

图 23 对应 X03 自身的管理功能。前台能查看管理资格，首次引导、恢复和交接从本实例的受控运维入口办理。图 24 按目标合同登记规划中的管理事项和系统规则。各项须标明办理人、已定义的入口和当前状态。[028 受控入口](../../specs/x03/028-local-account-and-authorization.md#31-部署侧引导恢复及交接) · [X03 目标合同](../../architecture/target/modules/x03.md)

**图 23a 从「设置 → 安全管理 → 授权」打开所选账号的「管理职责」。** 对照顾岚受客户指定前后的两张图，普通委派的两条记录相同，管理资格和可办操作已改变。再看内置账号交出客户指定资格前后的两张图，能查明仍然有效的权限来自哪里。[仅有普通委派](../../specs/x03/prototype/033-access-management/pages/23a-ordinary-mandates.png) · [顾岚获客户指定后](../../specs/x03/prototype/033-access-management/pages/23a-customer-qualification.png) · [同一账号兼具两种资格](../../specs/x03/prototype/033-access-management/pages/23a-combined-qualifications.png) · [交接后仍有内置资格](../../specs/x03/prototype/033-access-management/pages/23a-builtin-qualification.png) · [实页对标及复查](#review-23a)

**图 23b 供客户实例运维人员办理首次指定。** 第一张核对谁在办理、指定哪个账号。第二张用林青的原回执核对本职与已撤代理。第三张呈现两个新登录名同时申请时的实际结果，第四张区分哪些情形可以原号原样重试。各图按受控终端的实际输入、输出和事后核对绘制。[已有账号的首次指定](../../specs/x03/prototype/033-access-management/pages/23b-existing-account-input.png) · [林青的原回执](../../specs/x03/prototype/033-access-management/pages/23b-appointment-receipt.png) · [两份新账号申请](../../specs/x03/prototype/033-access-management/pages/23b-competing-requests.png) · [退回及原号重试](../../specs/x03/prototype/033-access-management/pages/23b-declined-requests.png) · [对标及复查](#review-23b)

<a id="prototype-23c"></a>

**图 23c 供客户实例运维人员恢复原管理员。** 程悦遗失凭据后，先凭原指定记录核对账号，再查同一次恢复的回执和原有职责。另一状态展示恢复内置管理员时，程悦继续担任客户指定管理员。退回图覆盖账号标识不匹配、普通账号和登录名不存在三种情况。[核对原账号](../../specs/x03/prototype/033-access-management/pages/23c-recover-account-input.png) · [恢复回执与原职责](../../specs/x03/prototype/033-access-management/pages/23c-recovered-account-result.png) · [恢复内置账号](../../specs/x03/prototype/033-access-management/pages/23c-recover-builtin.png) · [退回及原号查回](../../specs/x03/prototype/033-access-management/pages/23c-recovery-rejected.png) · [对标及复查](#review-23c)

<a id="prototype-23d"></a>

**图 23d 供客户实例运维人员把指定资格交给接替者。** 刘妍交给何琳的样例从申请进入，分别核对原任、接替者和原任曾委派的经办人唐宁。账号日志中两条变更可按同一张回执查回。另有内置账号交给新账号，以及资料过期或不全的两种办理状态。[交接申请](../../specs/x03/prototype/033-access-management/pages/23d-handover-input.png) · [交接后三人的职责](../../specs/x03/prototype/033-access-management/pages/23d-handover-responsibilities.png) · [一张回执与双方日志](../../specs/x03/prototype/033-access-management/pages/23d-handover-trace.png) · [内置账号交给新账号](../../specs/x03/prototype/033-access-management/pages/23d-handover-builtin-new.png) · [退回与原号重试](../../specs/x03/prototype/033-access-management/pages/23d-handover-rejected.png) · [对标及复查](#review-23d)

| 图 23 实例运维总览。交接栏中的「原管理委派」指原任本人持有的委派 | 图 24 后续业务接入须遵循的目标规则 |
| --- | --- |
| [![图 23 首次引导、恢复、管理员交接及内置资格](../../specs/x03/prototype/033-access-management/23-controlled-recovery.png)](../../specs/x03/prototype/033-access-management/23-controlled-recovery.png) | [![图 24 处理目的、资料保留、角色继承、受托后台任务及最少导出记录](../../specs/x03/prototype/033-access-management/24-architecture-boundaries.png)](../../specs/x03/prototype/033-access-management/24-architecture-boundaries.png) |

<a id="prototype-24a"></a>

**图 24a 个人信息处理目的。** 两张图是同一规划页的两种状态。林青根据薪酬业务负责人的说明登记「工资办理」所需资料、使用目的和依据。陈瑜从自己可授予的角色查阅这项定义，核对该角色实际允许的动作和字段。[24a 实页对标与复查](#review-24a)

| 策略维护人登记目的 | 授权管理员从所选角色查阅 |
| --- | --- |
| [![登记工资办理的目的、适用资料和处理依据](../../specs/x03/prototype/033-access-management/pages/24a-processing-purpose-definition.png)](../../specs/x03/prototype/033-access-management/pages/24a-processing-purpose-definition.png) | [![从基本工资调薪角色查回同一目的及该角色使用的字段](../../specs/x03/prototype/033-access-management/pages/24a-processing-purpose-use.png)](../../specs/x03/prototype/033-access-management/pages/24a-processing-purpose-use.png) |

<a id="prototype-24b"></a>

**图 24b 资料保留策略。** 同一管理页的三个状态分别供策略维护人设定期限、改正填错的期限，以及获准查阅的人核对两版规则。样例按「人员登记核对材料」整类设置，以同一首次登记日比较新旧规则。客户实际采用的期限取决于资料用途和保存义务。[24b 实页对标与复查](#review-24b)

| 设定日常使用期限与证据保留总期 | 证据总期短于日常期限时就地改正 | 查阅两版规则及保全例外 |
| --- | --- | --- |
| [![资料保留策略设定及最后可用日](../../specs/x03/prototype/033-access-management/pages/24b-retention-definition.png)](../../specs/x03/prototype/033-access-management/pages/24b-retention-definition.png) | [![证据总期误填 20 天后保留草稿和当前规则](../../specs/x03/prototype/033-access-management/pages/24b-retention-invalid-duration.png)](../../specs/x03/prototype/033-access-management/pages/24b-retention-invalid-duration.png) | [![同一登记日在新旧规则下的最后可用日和到期后的保全](../../specs/x03/prototype/033-access-management/pages/24b-retention-application.png)](../../specs/x03/prototype/033-access-management/pages/24b-retention-application.png) |

<a id="prototype-24c"></a>

**图 24c　两个角色怎样共用同一组工作。** 管理员给「部门名录导出」选择「部门资料查阅」的具体版本，可以看到新增的历史查阅权、原有的导出权，以及办理范围仍限于哪些部门和字段。三图分别展示改版、查阅原版和来源在保存前停用的情况。[24c 实查与取舍](#review-24c)

| 新版比原版多哪项工作 | 经办人目前持有的原版能做什么 | 保存前发现来源已停用 |
| --- | --- | --- |
| [![来源固定为 V2，历史查阅为新增工作](../../specs/x03/prototype/033-access-management/pages/24c-role-inclusion.png)](../../specs/x03/prototype/033-access-management/pages/24c-role-inclusion.png) | [![已发布的部门名录导出 V1 及引用来源](../../specs/x03/prototype/033-access-management/pages/24c-role-inclusion-review.png)](../../specs/x03/prototype/033-access-management/pages/24c-role-inclusion-review.png) | [![来源停用导致发布退回，保留草稿以便重选](../../specs/x03/prototype/033-access-management/pages/24c-role-inclusion-conflict.png)](../../specs/x03/prototype/033-access-management/pages/24c-role-inclusion-conflict.png) |

<a id="prototype-24d"></a>

**图 24d　后台服务以自身职责可以办哪些事。** 已登记的付款回执查询服务承担两家结算公司的回执核对。授权管理员可给华东结算公司授予这项工作，按确切授予查回范围，或只收回这一份。图中公司按付款责任划分。样例中的管理员有权查看两份授予。[实页对标和取舍](#review-24d)

| 给服务授予一项有范围的工作 | 按服务和付款责任主体定位本笔 | 收回后核对两家公司的结果 |
| --- | --- | --- |
| [![授予付款回执查询服务华东范围](../../specs/x03/prototype/033-access-management/pages/24d-service-grant.png)](../../specs/x03/prototype/033-access-management/pages/24d-service-grant.png) | [![华东授予的字段、用途及独立的华南授予](../../specs/x03/prototype/033-access-management/pages/24d-service-grant-detail.png)](../../specs/x03/prototype/033-access-management/pages/24d-service-grant-detail.png) | [![华东收回时刻、华南独立授予和原指令核对](../../specs/x03/prototype/033-access-management/pages/24d-service-grant-revoked.png)](../../specs/x03/prototype/033-access-management/pages/24d-service-grant-revoked.png) |

<a id="prototype-24e"></a>

**图 24e　服务代经办人办理，授权依据从哪里查。** 左图沿用「授权 → 业务授予 → 授予明细」，演示从有权查阅的原导出记录返回经办人的确切授予。右图供 HR 复核同一笔委托的四种结果。管理员仍从经办人和服务各自的授予掌握职责，原办理记录说明谁把哪项工作交给哪项服务。[24e 实查与复核](#review-24e)

| 经办人的授予明细（管理页） | 领取时权限变化的四种结果（HR 审图对照） |
| --- | --- |
| [![经办人的角色、动作、范围及有权返回的原导出记录](../../specs/x03/prototype/033-access-management/pages/24e-delegated-authority-source.png)](../../specs/x03/prototype/033-access-management/pages/24e-delegated-authority-source.png) | [![同一笔后台委托在四种人和服务授权条件下的结果](../../specs/x03/prototype/033-access-management/pages/24e-delegated-authority-cases.png)](../../specs/x03/prototype/033-access-management/pages/24e-delegated-authority-cases.png) |

<a id="prototype-24f"></a>

**图 24f　在角色中授予导出许可。** 同一张「角色 → 新增版本」表单，管理员可给华东部门名录增加导出动作，也可单设一项华东导出职责，配给已有相应查阅权的经办人。选定策略后，表单直接列出所管部门和本角色可读写的字段。两张图截取部门动作，其余业务的动作仍按各自菜单管理。[本轮实查、取舍和复核](#review-24f)

| 给现有名录职责增加导出 | 另设一项导出职责 |
| --- | --- |
| [![查看部门与导出部门均勾选，本角色可读编码和名称](../../specs/x03/prototype/033-access-management/pages/24f-role-export-combined.png)](../../specs/x03/prototype/033-access-management/pages/24f-role-export-combined.png) | [![只勾选导出部门，本角色无字段读写权，经办人须另有同一部门的查阅权](../../specs/x03/prototype/033-access-management/pages/24f-role-export-independent.png)](../../specs/x03/prototype/033-access-management/pages/24f-role-export-independent.png) |

<a id="prototype-24g"></a>

**图 24g　查谁给经办人授过导出权。** 在「授权 → 业务授予」打开一份导出职责，选择「查看该份变更」。日志保留接收人、角色、范围和本职来源，可按原提交查这次授予或收回。图中标题下补明当前只过滤这份授予。要核对某次文件生成，另以该次实际操作的记录为准。[管理端与导出记录的查阅边界](#review-24g)

[![方宁的华东部门导出职责，两笔管理变更及所选撤销记录的来源明细](../../specs/x03/prototype/033-access-management/pages/24g-export-grant-history.png)](../../specs/x03/prototype/033-access-management/pages/24g-export-grant-history.png)

## 3 看图评审如何收口

| 请谁看 | 请对方用图回答的问题 |
| --- | --- |
| HR 负责人、各业务代表 | 图 01、05、06 中，能否用同一项职责配置「谁做什么、负责哪些组织或人群、可以使用哪些专业范围和字段」？员工调入或调出后，按这条规则能否判断结果？ |
| 安全管理员 | 从图 08 找到小王，将图 09 的本职与图 10 的代理区分开，再看图 11 至 15。只撤代理后还能办什么？谁可以把这项职责再授给他人？停用共享版本会影响哪些获准查看的引用？ |
| 账号和角色管理员 | 从账号资料能否知道自己能否重置凭据？从角色资料能否核对确切的动作、范围与字段策略版本？分别从账号和角色的变更日志查一笔操作，能否回到准确对象？ |
| 客户实例运维 | 图 23 中，恢复同一位管理员与交给接替人时，应核对谁的身份、结束哪些会话，以及原业务历史中记谁的名字？ |
| 业务负责人和策略维护人 | 用图 24a 说明为何要使用这类资料、处理依据是什么。再从调薪角色查回同一目的，能否看出该职责可办理的工作和可读写字段？ |
| HR 资料负责人 | 图 24b 的核对材料何时退出日常办理？有争议保全时，哪份材料继续封存、谁能按原件查阅？缩短新登记的期限后，此前材料的最后可用日能否查清？ |
| 角色发布人与授权管理员 | 图 24c 中，来源发布新版后，原先持有部门名录导出职责的人能否查部门历史？哪位管理员要办哪一步，能接触哪些部门和字段？ |
| 付款业务负责人和授权管理员 | 图 24d 中，谁能给服务授华东回执查阅权？收回后，已排队的华东任务和华南任务分别怎么办？一笔此前已发出、结果待确认的指令由谁核对？ |
| 业务负责人和安全管理员 | 图 24e 中，经办人只剩查阅权，服务还能代其导出吗？双方后来都扩大了范围，原请求可以多带哪些部门、哪些字段？查授权变更和查实际执行结果分别走哪里？ |
| 角色管理员 | 图 24f 中，华东经办人已能查部门编码和名称，该授哪项动作才能导出？后来只收回其中一个部门的简称读权，文件中哪一行、哪一个值会变化？ |
| 授权管理员、负责核实导出事项的业务人员 | 图 24g 能查明谁在何时授了权或收了权。若要确认某一文件是否生成，凭什么原记录、按什么资格查询？ |

评审意见按管理页、办理人和待解决的问题登记。每个在范围内的功能都有对应原型或已说明的受控入口，每轮的实页、差异、改图和复查都可查后，交 HR 和安全管理员看图评审。职责在业务提交中生效的联合验证由所属计划登记，例如撤权与工资保存的三种先后由 031 核实。[031 联合验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果) · [213 管理员保存生效](../../adr/213-administrator-maintenance-and-effectivity.md)

HTML 图册的原图覆盖、离线检索、两种用途状态对照及键盘返回已有独立浏览器记录。HR 与安全管理员可用同一记录中的三个问题看图复查原型。[033 图册浏览验收与走读入口](../../verification/033-access-management-gallery.md)

## 4 本机 PeopleSoft 实页复评

<a id="ps-local-review"></a>

2026-12-01 从 Windows 浏览器登录本机 HR91 中文学习实例，以演示账号 PS 查找已有配置并打开明细。下表给出复查入口和可搜索的原记录。当天的观察限于页面、选项与已有配置。菜单中出现某类范围并不能证明某位经办人已获该权，办理、撤权和试算的实际结果仍须在各自产品验证。[本机中文登录入口](http://hzg/psp/ps/?cmd=login&languageCd=ZHS)

| 实际进入的页面及样例 | 实页看到什么 | 对本项目的决定 |
| --- | --- | --- |
| PeopleTools → 安全性 → 用户概要，打开 PS 的「一般」和「角色」 | 一般页的主要许可权列表为 HCPPALL，行安全性列表为 HCDPALL。角色页列出用户承担的角色并提供「查看定义」。[用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) | 账号的管理归属、承担的工作、可办理的数据范围需分别说明。图 09 将职责和范围并列展示，能分别查回定义。 |
| PeopleTools → 安全性 → 许可权与角色 → 角色，打开 HR Administrator 的「许可权列表」 | 该角色有 41 份许可权列表，第一页可见 Administer eProfile、Maintain Positions 等。打开 Administer eProfile 的 HCCPCO1500，在「页面」进入管理自助服务菜单、Salary Change Requests 组件，可见「已授权」「仅显示」及添加、更新、显示、更正等操作选项。[角色](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL) | 图 04 按业务入口组织动作，图 09 显示所选角色带出的具体事项。角色定义和范围策略可分别复用，分配时受已有角色与策略版本组合及管理委派上限约束。M09 的调薪、更正、撤去仍遵守工资原笔合同。 |
| 设置 HRMS → 安全性 → 核心行级别安全性 → 安全性访问类型，查 PPLJOB，再打开 032 | PPLJOB「担任职务的人员」下可见职务部门树、地点、业务单位、公司、薪等及公司/薪资组等不同类型。032 的交易表是 JOB，安全键为 COMPANY 与 PAYGROUP，本机未启用该类型。许可权列表实查见 [05c](#review-05c)。[安全性访问类型](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_TYPE2_TBL.GBL) | 原图 06 把「成员对象」放在部门选择之后。改为先定业务与管理对象，再列适用条件及其匹配方式。图中的职级 P5 和计划 A 取自本项目；PeopleSoft 的薪等、发薪组各有自己的业务含义。 |
| 同一菜单 → 安全性树（按部门），打开 HCDPUSA | 两行分别使用 K1USA 下的 K1ALLDEPT、SHARE 下的 ADMIN，各行有访问代码及树生效日期。两行当前选择均为读/写。[部门树范围](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_DATA.GBL) | 图 06 直接写明部门节点及是否含下级。X03 从 M02 取得有效组织层级，角色动作独立决定能办理的工作。 |
| 同一菜单 → 安全性（按许可权列表），打开 HCDPCHN | 名称带 China 的列表在此页配置的是 RSOPN「招聘职务空缺」，三行分别为公司、业务单位、地点。名称相近的列表也要打开才能判断适用对象。[按许可权列表的数据范围](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_CLASS.GBL) | 原图 09 把组织、人群、计划平铺为值，难以判断来源。调整为「办理职责」与「责任范围」两组，列出范围策略版本、对象、部门及计划。同一份授予须完整覆盖本次业务。 |

**看图检验。** 两个部门的 HR 都办理调薪，应能复用同一职责并各选获准的责任范围。若候选策略面向招聘职位，给基本工资经办人分配任职范围时应排除它。只授计划 A 的调薪仍须拒绝计划 B 调薪；员工进入范围由有效任职决定。图 06 的 P5 限制属于该策略样例，图 09 的日常授予使用另一份覆盖运营部任职的策略。[图 06 定义范围](../../specs/x03/prototype/033-access-management/06-scope-policy-form.png) · [图 09 分配职责](../../specs/x03/prototype/033-access-management/09-grant-form.png) · [032 完整授予](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-br-008)

## 5 逐页对标与复查计划

<a id="round-review"></a>

本计划所称「全部原型页面」指权限管理模块自身的页面。A 按「管理员从哪个入口，对哪个账号、角色、策略或授予作什么决定」确定每轮对象。一个管理页一轮，同页的正常、拒绝、取消、冲突与返回属于该页状态。工资、部门、岗位、报表等可以提供一正一反的权限例子。需要研究薪带、折算、工资单发布或其他领域业务过程时，转由该领域计划处理。[028 三个管理菜单](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理) · [应用菜单按管理资格显示](../../../apps/web/src/app/App.tsx)

每轮依次完成以下工作。

1. 打开当轮原图与对象合同，写明角色、正常入口、要解决的决定、每项功能和一个容易误办的反例。
2. 登录本机 PeopleSoft，打开对应页面验证字段、操作及其边界。可用现有样例，也可按验证需要创建、修改、修复或删除配置及业务数据。记录中文菜单、组件、样例、实际结果、最终状态和截图标识，实页原图由本机私有目录保管。对系统机制、事务先后或部署运维，如未找到直接对应页面，记录实际找过的页面、能观察到的邻近行为和仍属 X03 自有的规则。[本地 PeopleSoft 功能验证](../../guides/134-parallel-development-baseline.md#local-peoplesoft-validation)
3. 对每项差异决定采用、按本项目合同调整或保留原图，写清 HR 办理影响。需要改图的当轮重画，逐项对照原图确认已有功能仍有去处。
4. 重新打开最终 PNG，对正常样例和反例分别走读；核查文字、图面边界、链接及受影响的合同。记录通过与未覆盖事项。图片复查只证明设计表达；事务结果、后台执行和实际授权另由产品验证。未通过的事项在本轮修正复查。
5. 结轮后登记证据和下一管理页，再单独开始下一轮。最终将 028 的菜单、按钮、详情栏目和受控操作，以及 032 中交给 X03 管理员的配置事项，逐一对到图号、实页记录和复查结果。目标架构另标「现有管理页」「待定义管理入口」或「系统执行」。缺少直接对标页时保留实查记录。

### 5.1 研究顺序与功能清单

下表列出 X03 各页的管理工作和本机对照入口。各轮记录保留当时的研究顺序。

| 图号 | 页面与逐项复查范围（字母表示独立子轮） | PeopleSoft 对照入口 |
| --- | --- | --- |
| 01 | 十类职责、角色可办事项、对象范围、独立权限 | 角色 → 许可权列表 |
| 02 | a 账号目录、归属筛选；b 开户、初始凭据、初始业务权 | 用户概要搜索、新增用户概要 |
| 03 | a 基本资料及改归属；b 凭据重置；c 停用及重新启用 | 用户概要的一般属性及账号控制 |
| 04 | a 角色与策略目录；b 创建角色、选择动作、引用策略、发布新版本；c 所选角色版本的基本资料 | 角色目录、角色许可权列表及所引用的定义 |
| 05 | a 组织及任职范围；b 本人、经理与规则人群；c 范围策略的专业条件，准用计划或核算主体、配置及计薪归属 | 部门安全树、人员安全集合、安全性访问类型及许可权列表实际提供的条件 |
| 06 | 范围策略表单、适用业务及对象、条件组合、含下级、限定或全部合格计划 | 安全性访问类型、针对对象的取值 |
| 07、07b | 配置读写字段及处理用途，查回一份已发布策略的实际读写清单 | 许可权列表 → 页面 → 页面许可权。核对具体组件的操作选择，区分页面操作与本项目的字段规则。 |
| 08 | a 授权账号目录及可见数量；b 本人逐份授予、来源、状态、版本、定位与分页 | 用户概要搜索、用户角色 |
| 09、09b | 分配本职、角色和范围来源、对象、计划、用途与有效期。09b 专项复查换角色后用途的显示、必选、保存及原授予查回 | 从用户概要的同一角色行换选两个候选，再查两份已有角色各自的许可权列表 |
| 10 | 限时代理、立即及指定开始、截止与用途 | 自助委派的建立页面 |
| 11 | a 一份允许的明细及状态；b 存量显式拒绝、撤销影响 | 许可权定义、部门树访问代码 |
| 12 | a 逐份换版和前后值；b 准确撤销、保留另一份完整授权 | 角色或列表维护、用户角色维护 |
| 13 | a 管理职责委派、六项资格和委派上限；b 委派列表、查看与收回 | 角色授权、委派维护 |
| 14 | a 反查引用及计数；b 停用、影响核对、越界及引用变化 | 角色查询、许可权列表查询 |
| 15 | 授权变更、筛选、原值新值、原提交、返回目标。15b 核对账号，15c 核对所选角色版本及其发布、停用和当前查阅资格 | 用户概要和角色的审核页 |
| 16 | 定向人员或任职查找、主兼岗区分、只读、失权重选及再聘边界 | 人员及雇用记录查找 |
| 17 | a 未保存取消；b 版本或候选变化；c 断连及原号查回；d 失权清除与返回 | 对应维护表单及异常提示，逐态比照 |
| 18–22 | 外部业务用权样例，已有研究供管理员判断职责或范围时查阅 | 从相应的 X03 管理页按需引用，业务页不排入 033 逐页队列 |
| 23 | a 授权详情查看所选账号的管理资格；b 首次指定客户管理员；c 恢复原管理员；d 交给接替者。后三项是客户实例受控运维操作，各自独立研究 | a 实查用户概要的角色明细。b 实查新用户的角色选择和保留角色提示。c 实查锁定、解锁、改密及角色保留。d 从两个用户概要分别保存角色，再从成员名单及两人的实际登录核对每一步的结果。 |
| 24 | a 个人信息处理目的的登记与查阅。b 资料保留策略的期限、采用和保全例外。c 引用角色的固定版本、业务动作的来源和换版影响。d 给服务主体授予及收回自身的执行职责。e 从经办人原授予核对服务受托执行。f 在角色中配置导出动作、对象及字段。g 从一份导出职责查授权变更，核对必要导出事件的查阅责任 | a 实查许可权列表的查询概要及访问组。b 实查进程调度器的系统设置，重查保存的报表保留天数及独立的进程清除条件。c 从两个角色查回同一许可权列表，修改列表设置、解除其中一份引用后再查。d 保存进程组和进程概要，通过同一锁定账号的三种配置核对角色与用户概要的关系。e 在管理委派页逐笔核对对调后的委派方向、事项、期间及状态。f 在许可权列表分别调整查询输出与访问组，四次重查已保存的组合。g 在报告管理器对同一报告比较普通账号、加授报告分发管理角色及收回角色后的可见范围。 |

<a id="x03-review-status"></a>

**2026-12-02 管理端进度。** 47 条中，图 01–17 有 36 条，图 23 有 4 条，图 24 有 7 条。同一页的多个样例计一条。早期进入工资等外部业务的五轮记录（18、19a、19b、20、21a）与第 21b 轮的范围纠正保留在附录。它们不计入权限管理覆盖。下表可逐项打开管理页实查，功能结论见其后的核对表。该日尚待的具名签收已由用户免除。[029 管理页既有实测](../../verification/029-grant-management-experience.md) · [028 管理页合同](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理)

| 管理功能 | 已有记录 | 当前判断 |
| --- | --- | --- |
| 企业职责总览 | 01，共 1 条 | 已校正工资核算职责，人工执行试算、查看结果和系统自动提供工资依据的分工见 04c。 |
| 账号 | 02a–02b、03a–03c，共 5 条 | 已查找、开户、改归属、重置、启停。账号日志已在 15b 补图，计入下方日志组。 |
| 角色和策略 | 04a–04c、05a–05c、06、07、07b，共 9 条 | 已查目录、发布、所选版本的只读资料、范围、字段与用途。05c 已按任职和计薪归属的不同条件改图并复核。 |
| 分配和收回 | 08a–08b、09、09b、10、11a–11b、12a–12b，共 9 条 | 已查账号逐份授予、本职、代理、存量拒绝、换版和准确收回。切换角色后用途的两张状态图已复核，运行产品的选择与保存差异见 09b。 |
| 管理委派、引用、日志及定向查询 | 13a–13b、14a–14b、15、15b、15c、16，共 8 条 | 已查委派上限、授予引用和停用影响。三种日志分别核对至原授予、原账号和原角色版本。图 16 限于 030 既有定向查询。 |
| 管理表单反馈 | 17a–17d，共 4 条 | 已复核取消、资料变化、断连查回、管理员失权后的原页与返回。 |
| 管理员资格与实例运维 | 23a、23b、23c、23d，共 4 条 | 已查管理资格来源、首次指定、恢复及交接。交接已核对双方和第三人的职责、双方旧登录及原业务办理人。 |
| 目标合同涉及的管理功能 | 24a–24g，共 7 条 | 处理目的、保留策略、角色继承和服务自身执行职责的管理入口均属规划。24e 复用原授予明细，提出从获准的业务原件按确切引用返回。24f 已在现有角色页核对部门导出动作，选策略时就地显示范围和字段属于原型改进。24g 复用授权日志，核对了它与业务单元实际导出事件的区别。 |

**补充复核逐页记录**

| 顺序与对象 | 管理员需要作出的判断 | 本机 PeopleSoft 对照入口 |
| --- | --- | --- |
| 已复核．角色 → 所选角色版本 → 基本资料（04c） | 从一个版本查明允许的业务动作、管辖范围和读写字段。已同步校正图 01 工资核算职责。[04c 记录](#review-04c) | PeopleTools → 安全性 → 许可权与角色 → 角色 → 许可权列表，从同一角色打开两份定义查对页面操作。 |
| 已复核．角色 → 范围策略 → 基本资料（05c） | 按所选版本核对组织或人群下的计划范围，或核对一份计薪归属对应的主体和核算配置。[05c 记录](#review-05c) | 设置 HRMS → 安全性 → 核心行级别安全性，分别打开类型定义和「安全性（按许可权列表）」的选择窗口。 |
| 已复核．账号 → 变更日志（15b） | 同一账号的五笔办理逐笔可查。换成只管华南的管理员，移交的原归属按当前资格收起；凭据重置只记录办理事实。[15b 记录](#review-15b) | PeopleTools → 安全性 → 用户概要 → 用户概要 → 审核。实际保存两次修改并重新查询。 |
| 已复核．角色 → 所选版本 → 变更日志（15c） | 已从同一角色查回 V1 的建立和停用、V2 的新增。收回角色管理资格后，原页面按当前资格重新核权。[15c 记录](#review-15c) | PeopleTools → 安全性 → 许可权与角色 → 角色 → 审核。连续修改一份专用角色并重新打开审核页。 |
| 已复核．授权 → 所选账号 → 管理职责（23a） | 看出内置资格、客户指定资格、两者并存以及仅有普通委派四种状态。从两条委派的原记录区分哪条已收回、谁还能办理。[23a 记录](#review-23a) | PeopleTools → 安全性 → 用户概要 → 用户概要 → 角色。保存两份测试角色，移除其中一份，再从菜单打开同一账号查回。 |
| 已复核．客户实例运维 → 首次指定管理员（23b） | 已核对既有账号、新账号、内置资格、原业务授予、两份首次申请竞争及按原提交查回。[23b 记录](#review-23b) | 从用户概要选择普通安全管理员及系统保留的特权管理员，核对保留角色的定义提示，并重新打开锁定测试账号查回实际保存的角色。 |
| 已复核．客户实例运维 → 恢复原管理员（23c） | 已核对现任与内置账号两种恢复、凭据与旧登录、原本职与已撤代理、原办理人、身份不符拒绝及原号查回。[23c 记录](#review-23c) | 用户概要 → 一般、角色。对同一验证账号实际锁定、解锁、改密、重新登录，核对原角色及其门户许可。 |
| 已复核．客户实例运维 → 交给接替者（23d） | 已核对原任、已有或新建的接替者、内置资格及原任授给他人的委派。两份账号日志按同一笔交接查回。[23d 记录](#review-23d) | 本机「用户概要 → 角色」分别授予和收回同一门户角色，查角色成员、用户概要审核及两个账号各自登录结果。 |
| 已复核．图 24a → 个人信息处理目的 | 策略维护人登记目的和依据。授权管理员查阅所选角色允许的工作。现行表单中，部门与业务单元是可选的业务用途。[24a 记录](#review-24a) | 许可权列表 → 查询 → 查询概要、访问组许可权。实际保存两种查询输出配置，再从菜单重新查询。 |
| 已复核．图 24b → 资料保留策略 | 按资料类别和目的确定日常、证据两段期限。按原依据区分旧材料、新登记和受保全原件。处置由资料所属域执行。[24b 记录](#review-24b) | PeopleTools → 进程调度器 → 系统设置。实际修改、保存、重查并恢复报表默认天数，对照同组件的清除选项。 |
| 已复核．图 24c → 角色继承 | 核对本角色直接选用与引用的工作，固定来源版本，以单份授予决定经办人可办理的范围。来源变化、角色发布和原授予换版分别展示。[24c 记录](#review-24c) | 从两个角色查回相同许可权列表的查询输出设置；在其中一个角色解除引用后，另一个仍保留。 |
| 已复核．图 24d → 服务主体的执行职责 | 单独识别服务身份，按一份授予核对动作、业务范围、字段、用途和期限。收回后按当前资格处理下一次领取或执行。[24d 记录](#review-24d) | 许可权列表 → 进程组、进程概要；用户概要 → 一般、角色。分别保存、撤去并重查。 |
| 已复核．24e → 授予明细中的受托执行依据 | 原办理拥有本次委托的限制，X03 提供经办人的原授予明细和变更记录。两方权限均覆盖时仍以原委托为界。[24e 记录](#review-24e) | 管理委派 → 委派请求、请求详细信息。互换委派者和代理查回两笔历史，再按相同人员、事项比较有效与无效。 |
| 已复核．24f → 角色中的导出许可 | 查看部门与导出部门独立选择。管理员在原表单核对本角色覆盖的对象、可读和可写字段。[24f 记录](#review-24f) | 许可权列表 → 查询 → 查询概要、访问组许可权。四次重新进入核对「运行」「运行 Excel」及查询记录组。 |
| 已复核．09b → 本职授权表单切换角色和用途 | 唯一用途随当前角色确定，切回多用途角色后重新选择。合法授予已按原回执核对，现行切换差异留在本项。[09b 记录](#review-09b) | 用户概要 → 角色。同一草稿行先后选两种角色，分别查已有角色的许可权定义。 |
| 已复核．24g → 导出授权变更与必要导出审计 | 原授予的日志回答谁授过、何时收回。实际导出依据按导出请求和相应查阅资格定位。[24g 记录](#review-24g) | 报告工具 → 报告管理器 → 管理 → 详细信息。对同一账号实际授予及收回报告分发管理角色，重登比较同一份报告。 |
| 已复核．07b → 所选字段策略版本的基本资料 | 打开两份策略，分别核实只授两项可读字段和两类字段均未授予的显示，返回时保留搜索条件。[07b 记录](#review-07b) | 许可权列表 → 页面 → 页面许可权，分别查看岗位摘要、岗位维护的实际授权标记和可用操作。 |

按账号、角色、授权三个菜单及 028 的受控入口逐项清点。图 24 涉及的处理目的、保留、角色继承、后台委托、导出许可与必要审计，逐轮查清哪些决定由管理员作出。每个独立的管理决定对回原页，缺页就逐页排研究轮次。系统自动执行的事项记录所属合同。管理员能够独立回答「谁有权管理、授了什么、管到哪里、何时生效、哪里查回」后，记录该页的看图结论。[角色基本资料与授权资格展示](../../../apps/web/src/features/access/SecurityManagement.tsx) · [共用变更日志](../../../apps/web/src/features/access/SecurityHistory.tsx) · [032 跨模块职责矩阵](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

**范围复审（2026-12-02）。** 日常审核以「账号、角色、授权」及受控实例运维为主线。现有表单的保存问题已在 09b 复现并补图，导出审计的查阅责任已在 24g 核对。可复用的职责、组织或人群范围、专业范围、动作、字段和用途构成配置单位。具体人员和业务文件只用于验证范围是否生效。

<a id="x03-functional-coverage"></a>

**按权限管理工作核对覆盖**

| HR 或管理员要回答的问题 | 对应的管理员页面及逐轮记录 | 对照后的设计与验收归属 |
| --- | --- | --- |
| 企业可以把哪些职责交给哪些人？ | [01 职责总览](#review-01)、[04a 定义目录](#review-04a)、[04b 发布](#review-04b)、[04c 查角色](#review-04c)、[24c 引用角色](#review-24c) | 032 的十行分工覆盖安全管理、组织、岗位编制、人员资料、任职、薪酬制度、个人薪酬、工资核算、员工与经理服务、报表与导出。沿用 PeopleSoft 角色组织可办事项的思路，一类职责可拆成多份角色。 |
| 谁能登录，由哪个管理员负责？ | [02a 找账号](#review-02a)、[02b 开户](#review-02b)、[03a 改归属](#review-03a)、[03b 重置](#review-03b)、[03c 启停](#review-03c)、[15b 查账号变更](#review-15b) | 对照用户概要的身份、账号控制及角色。开户和接管账号有独立办理后果，业务职责另行授予。 |
| 这项工作覆盖哪些组织、人群、任职、计划或核算单位？ | [05a 组织与任职](#review-05a)、[05b 本人、经理及人员组](#review-05b)、[05c 查专业范围](#review-05c)、[06 配置范围](#review-06)、[16 存量定向查询](#review-16) | 部门树、行安全类型和专业范围提供参照。对口 HR 按职责及责任范围管辖符合条件的任职。图 16 只承接 030 的指定对象查询。031 的组内多人、跨岗和调动用例由业务接入时验证。 |
| 可读写哪些资料，允许用于哪项工作？ | [07 配置字段与用途](#review-07)、[07b 查字段版本](#review-07b)、[24a 定义处理目的](#review-24a)、[24b 资料保留](#review-24b)、[24f 配置导出](#review-24f) | 分清页面操作、具体字段、办理目的、下载许可和保存期限。查询概要与报表保留设置只支持各自的对照；隐私处理依据及保全例外按本项目目标合同规划。 |
| 谁承担本职或代理，哪一份在何时生效、换版或收回？ | [08a 找经办账号](#review-08a)、[08b 查授予](#review-08b)、[09 授本职](#review-09)、[09b 换角色](#review-09b)、[10 设代理](#review-10)、[11a 查明细](#review-11a)、[11b 查原限制](#review-11b)、[12a 采用版本](#review-12a)、[12b 按份收回](#review-12b) | 借鉴用户角色及委派的分笔办理。X03 以一次完整授予绑定职责、范围、字段、用途和期限。09b 的用途和键盘办理见[产品复验](../../verification/033-grant-form-keyboard.md)。 |
| 谁能授予别人，谁有资格接管客户实例？ | [13a 委派上限](#review-13a)、[13b 管理委派](#review-13b)、[23a 查资格](#review-23a)、[23b 首次指定](#review-23b)、[23c 恢复](#review-23c)、[23d 交接](#review-23d) | 用户角色、锁定和角色成员提供对照。前三个日常菜单服从当前管理资格，后三项受控操作由部署侧办理。 |
| 改一份版本会影响谁，事后从哪里查？ | [14a 查引用](#review-14a)、[14b 停用](#review-14b)、[15 查授予变更](#review-15)、[15c 查版本变更](#review-15c)、[24g 导出授权与操作记录](#review-24g) | 发布、采用和停用各自有明确对象。账号、授予和版本分别回到本笔。实际导出依据归原业务和有资格的查阅人。 |
| 放弃、保存遇到冲突、断连或本人失权时怎么处理？ | [17a 取消](#review-17a)、[17b 重选](#review-17b)、[17c 原号查回](#review-17c)、[17d 失权返回](#review-17d) | 对照相邻维护表单的行为。原号查回、最新权限和敏感内容清除按 028 核对，实际并发和会话效力须用产品验证。 |
| 后台由谁执行，原经办人授权还管不管用？ | [24d 服务自身的职责](#review-24d)、[24e 受托执行](#review-24e) | 进程组、进程概要与历史委派分别提供局部对照。24d 从已登记的服务身份开始。身份登记与停用由主体管理端口负责，任务领取、实际执行与业务回执由所属域负责。 |

032 的六项分工维度分别对到了角色、组织、人群与管理关系、专业范围、字段与用途、承担人及期限。028 的 AC-001–008、032 的 AC-009–015 及目标架构十条规则中，管理员可操作、查看的部分均可由上表定位。迁移重启、撤权与业务提交的先后、跨域对象事实、历史报表重新下载以及执行服务的实际限制，仍须依各自合同验收。现有产品实测、PeopleSoft 同类或相邻入口的证据边界均记录在各轮；图稿复查已完成，本次结项免除具名签收。[028 验收条目](../../specs/x03/028-local-account-and-authorization.md#x03-ac-001) · [032 跨模块验收](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-009) · [X03 目标规则](../../architecture/target/modules/x03.md)

### 5.2 管理端已有研究记录

<a id="review-01"></a>

**01　十类职责总览。** 角色为制定分工的 HR 负责人。旧图把十行都标作「业务职责」，未表达同类工作可拆为不同角色，易把「首次定薪、调薪、更正、撤去」当作一并给予的权利。2026-12-01 在本机 HR91 的「PeopleTools → 安全性 → 许可权与角色 → 角色 → 许可权列表」分别打开 HR Administrator 和 Employee。前者显示 41 份，首页有人员资料、岗位和预算类许可；后者显示 40 份，首页有缺勤自助、福利和工资自助。二者数量接近，实际可办事项明显不同。该页展示角色所含功能，未在该页核验业务行可见性。[PeopleSoft 角色页](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=01)

图 01 改为「职责类别／可分别选用的工作／分配时确定的责任范围／另行核对的权限」。用运营部计划 A 举例，以一项调薪职责说明如何从工作清单中选择。复查保留了 032 全部十类工作及对象边界；同职责换部门可复用，已授运营部调薪仍不能据此首次定薪、运行试算或导出明细。重新打开最终图，1440×900 下十行、示例和底部判定均可见，各表格单元格无横向溢出。此轮通过图稿复查。本机原图在私有研究目录的 01 子目录，以 hr-administrator.png 和 employee.png 识别。下一轮从 **02a 账号目录** 开始。[图 01 定稿候选](../../specs/x03/prototype/033-access-management/01-responsibility-map.png) · [032 矩阵](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)


<a id="review-02a"></a>

**02a　账号目录。** 客户账号管理员从「设置 → 安全管理 → 账号」按登录名或显示名找人。旧图列出三位显示名各异的账号，搜索框为空，无法据图判断遇到重名或无匹配时怎样确认目标。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=02a)

本轮从本机 HR91 的「PeopleTools → 安全性 → 用户概要 → 查找现有值」实际查询。基本搜索以用户 ID 开始于 HCR 返回 61 个结果，用户 ID 和描述分列。高级搜索显式选择「开始于」，输入 HCRCHN_ 返回 HCRCHN_K6001、HCRCHN_K6002 两行，可按完整 ID 辨认。保持此前缀并输入一个不匹配的描述，实页保留条件并显示「未找到匹配值」。高级搜索中可编辑的业务条件是用户 ID 与描述；本项目另按管理员实际获管归属和账号状态过滤。一次输入完整 HCRCHN 时页面直接进入账号资料；该次结果未作为目录的零匹配证据。[PeopleSoft 用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [028 账号边界](../../specs/x03/028-local-account-and-authorization.md#x03-br-002)

新图采用现有的单一关键词检索，登录名、显示名、管理归属和账号状态分列。两行均为“张宁”，登录名和启停状态各异；点登录名可确定目标。另一状态呈现保留条件的空结果。按正常和反例复查，筛选“启用”只应留下启用行；输入仅归属另一业务单元、且该管理员无权管理的登录名，页面只显示未匹配，不能透露其他归属或其账号数量。上例为 CHNHCM 设计预期，本轮以只读方式观察 PeopleSoft。1440×900 最终图可辨两行登录名、搜索条件与空反馈，图面完整，本轮通过图稿复查。实页截图保存在本机私有研究目录 02a 下的 china-search.png、no-match.png。下一轮为 **02b 开户**。[图 02a 账号目录](../../specs/x03/prototype/033-access-management/pages/02a-account-directory.png)

<a id="review-02b"></a>

**02b　普通账号开户。** 经办人具备账号管理权，从账号目录选择「新建账号」。原合图右侧已有四个字段，但只用一句话陈述开户后零业务权，未交代成功后如何识别新主体，也看不出遇到登录名冲突时应怎样处理。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=02b)

本机 HR91 的「PeopleTools → 安全性 → 用户概要 → 添加一个新值」先收用户 ID。以已有的 HCRCHN 点添加，实页立即提示该值已存在，并列出用户 ID 和描述供选择。改用研究样例 X03R02BDEMO 进入尚未保存的一般资料页，看到描述、密码及确认密码输入框和独立的「角色」页签。离开草稿后从「查找现有值」再次搜索该 ID，显示「未找到匹配值」。全程未填写密码、保存账号或授予角色；不能由此推断 PeopleSoft 新账号保存后的实际权限。[PeopleSoft 用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

X03 沿用一张开户表单，登录名、显示名（选填）、获管归属、初始凭据的要求均可直接辨认。拟议的冲突反馈只引导更换登录名，不列出其他账号身份、归属或记录入口；成功反馈显示新账号、启用状态及开户时零份业务授予。个人业务职责随后在授权入口办理。按 028 复查正常开户、重复登录名、越界归属及取消四种情形：只有获准归属可选，保存时重新核对，取消可回原目录，结果不回显凭据。后两项属 X03 合同及图稿走读，未进行产品提交。1440×900 原尺寸复查四个输入、顶部保存与取消、两种反馈均可读。本轮通过图稿复查。私有研究目录 02b 保留新增入口、重复值、未保存资料和退出后查询的四张截图。下一轮为 **03a 基本资料及改归属**。[图 02b 普通账号开户](../../specs/x03/prototype/033-access-management/pages/02b-account-create.png) · [028 账号边界](../../specs/x03/028-local-account-and-authorization.md#x03-br-002)

<a id="review-03a"></a>

**03a　账号基本资料与管理归属。** 管理员从「设置 → 安全管理 → 账号」打开一个普通账号。原图在现归属下写明两侧须有权，但表面上像可直接修改资料，未画出正常办理入口和拟调入的归属，也难以区分原归属、新归属及业务授予。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=03a)

本机 HR91 的「PeopleTools → 安全性 → 用户概要 → 一般」分别打开 HCRCHN 和 HCRCHN_K6002。账号身份不同，两份概要却都显示主要许可权列表 HCPPCHN、进程概要 HCSPPRFL、行安全性列表 HCDPCHN。该页另有「角色」页签。在核对的两个概要上，没有找到对应 X03「哪个业务单元管理这个账号」的字段或转移表单，因此仅采纳围绕同一账号查看资料、再进入权限定义的分工。两份账号具有相同列表，不能据此推断其员工归属、完整业务权限或谁可以转移其管理归属。[PeopleSoft 用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [028 账号边界](../../specs/x03/028-local-account-and-authorization.md#x03-br-002)

图 03a 从原账号的「更多操作 → 变更管理归属」进入，保留同一登录名，并排呈现原归属与可选的新归属。对照 X03 的账号维护入口及提交规则复查三个样例。能在原、新归属管控该普通账号时可以保存；只管原归属时，越界目标不供选择，旧草稿提交须重新核权；只管新归属者无法从其目录接走原属他处的账号。即使覆盖两处归属，还须满足针对该账号的管理上限。取消保留原归属，成功后日志按现权查看，变更本身不产生人事调动或薪酬业务授予。样例是 X03 图稿和现行合同的核对，本轮未提交账号转移。1440×900 实际打开新图核对了基本资料、按权查看授权、日志、菜单及三种结果。本轮通过图稿复查。本机私有研究目录 03a 留存两份概要、许可权列表字段和截图摘要。下一轮为 **03b 凭据重置**。[图 03a](../../specs/x03/prototype/033-access-management/pages/03a-account-owner.png) · [账号详情](../../../apps/web/src/features/access/SecurityManagement.tsx) · [变更归属提交](../../../internal/contexts/access/infra/postgres/management_commands.go)

<a id="review-03b"></a>

**03b　普通账号凭据重置。** 在本机 PeopleSoft HR91 以已登录的管理员打开既有用户概要的一般页。登录信息区有两个可编辑的遮蔽输入「密码」「确认密码」，另列「密码已到期？」；在本次所查看的概要中，到期标记不可编辑。只读查看时未读取或提交口令。该页能确认修改凭据时可核对目标账号；单凭所见字段，不能确定 PeopleSoft 如何委派重置资格，或成功保存后如何处理旧会话。本机私有研究目录 03b 保留遮盖输入区的页面截图和字段属性记录。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=03b)

原图 03 仅列动作。本轮将入口、表单、返回结果画在图 03b。经办人从账号详情顶部点「重置凭据」，核对登录名与管理归属，输入一次新凭据。保存前提示会结束目标账号的全部旧会话，成功后在原账号显示完成时间，有权查看变更日志的人可查回操作与来源。新凭据按客户受控渠道交付。单次输入、独立重置资格及会话失效取自 X03 合同。[028 账号边界](../../specs/x03/028-local-account-and-authorization.md#x03-br-002) · [账号操作入口](../../../apps/web/src/features/access/SecurityManagement.tsx) · [重置提交](../../../internal/contexts/access/infra/postgres/management_commands.go)

图稿复查覆盖本归属普通账号可办、只持账号管理权无入口、填表后失权保存被拒、主动取消、目标授权超出管理上限及受保护管理员恢复。范围内的普通账号成功重置才因本次操作结束旧会话。首稿页脚超出视口，调整留白后在 1440×900 重验，目标账号、保存前提醒、返回结果及边界样例均完整可读。本轮通过静态图稿复查，未执行真实账号重置或会话失效实验。下一轮为 **03c 停用及重新启用**。[图 03b](../../specs/x03/prototype/033-access-management/pages/03b-credential-reset.png)

<a id="review-03c"></a>

**03c　停用及重新启用普通账号。** 通过本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 用户概要 → 用户概要」组件实查既有学习账号。在「一般」页上方，用户 ID 和描述旁有可编辑的「锁定帐户？」复选框，本例未勾选，页底有「保存」。密码到期标记在下方的登录信息中单列。本轮保留遮盖密码区域的实际截图和字段状态，未锁定或解锁该学习账号。这次观察支持在同一账号上核对身份和当前状态，不能据此推定锁定会怎样处置已登录会话或业务角色。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=03c)

原图 03 将「停用账号」与「重新启用」列在同一操作清单。新图取同一登录名的两次办理，分别显示当前状态、「更多操作」中的对应动作、保存影响及取消。按 028 复查：在管理归属和管理上限内的普通账号，停用成功后旧会话全部失效并阻止新登录；重新启用后须重新登录，此后逐次业务办理仍按当时有效的职责和范围核权。图中保留部门查询，核编办理权在停用期间已撤销，两笔启停记录在原账号的变更日志查回。[账号操作菜单](../../../apps/web/src/features/access/SecurityManagement.tsx) · [028 账号与恢复](../../specs/x03/028-local-account-and-authorization.md#x03-ac-001)

按提交规则复查取消、填表后失权和另一管理员已先变更状态三种边界：取消保留原状态，失权或版本过期的旧表单不能产生新的启停记录。超出经办人管理上限的目标交相应负责人，受保护管理员走受控恢复。1440×900 图稿复查通过，包括两次状态、两个对应动作和日志前后值。此轮复查范围为 PeopleSoft 页面观察及 X03 静态原型，未对运行账号提交启停。下一轮为 **04a 角色与策略目录**。[图 03c](../../specs/x03/prototype/033-access-management/pages/03c-account-state.png) · [账号命令处理](../../../internal/contexts/access/infra/postgres/management_commands.go)

<a id="review-04a"></a>

**04a　角色与策略目录。** 管理员从「设置 → 安全管理 → 角色」寻找可复用的职责或策略。原图 04 把目录和发布表单并排，并把名称、业务入口、版本类型写在同一个搜索框中；管理员难以判断按哪一项能找到记录。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=04a)

在本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 许可权与角色 → 角色」选择「查找现有值」。搜索依据可选角色名称或描述。以角色名称开始于 HR 查询，返回 60 项，表格并列角色名称和描述，例如 HR Administrator、HR Administrator CHN（人力资源管理员〔中国〕）。同页用不存在的名称再查，显示「未找到匹配值」；另有「添加一个新值」入口。借鉴其先查找、依据可辨认的信息选择已有定义的做法。名称相近或带地区后缀只说明搜索命中；实际数据范围仍需查对应定义。该结果表只展示角色名称及描述，本轮未从这张表推定 PeopleSoft 具有 X03 的版本和策略分类。本机私有研究目录 04a 保留两次查询结果截图。[PeopleSoft 角色查询](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL)

图 04a 按 X03 目录实际支持的条件分别呈现「搜索版本名称」与「版本类型」筛选；名称和版号一起打开准确版本，状态区分可用与已停用。示例模拟发布完成后的目录：同名 V1、V2 可以同时可用，另有已停用的旧部门查询；新授权只能选可用版本，发布新版不会替原授权换版。按「任职」查范围策略可见任职责任范围 V1，切到角色显示没有符合条件的记录。在同时具有角色、策略管理权时，默认主操作是新建角色，其他两项在更多操作；选范围策略后，相应新建成为主操作。只获策略管理权者没有新建角色入口。从某行打开后可按原查询返回该行。核对了查询、类型、状态、按权新建、空结果及返回约定，1440×900 图稿复查通过。本轮未发布角色或向个人授予权限。下一轮为 **04b 创建角色、选择动作、引用策略和发布版本**。[图 04a](../../specs/x03/prototype/033-access-management/pages/04a-role-directory.png) · [目录呈现](../../../apps/web/src/features/access/SecurityManagement.tsx) · [名称和类型的检索口径](../../../internal/contexts/access/infra/postgres/management_reads.go) · [028 账号、角色与授权管理](../../specs/x03/028-local-account-and-authorization.md)

<a id="review-04b"></a>

**04b　角色创建、选择动作、引用策略与版本发布。** 角色发布人在「设置 → 安全管理 → 角色」建立可跨经办人复用的职责。原图 04 只有从 V1 新增版本的表单，读者看不到首次创建，也无法判断新的字段策略是从哪一版换来。误把新版本发布理解成所有现任经办人立即换权，会扩大办理范围。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=04b)

本轮实际打开本机 HR91 的「PeopleTools → 安全性 → 许可权与角色 → 角色」，在 HR Administrator 的「许可权列表」看到 41 份已有引用，首屏显示 1–8。每行可辨认列表编号、描述及「查看定义」。例如 HCCPCO1500 对应 Administer eProfile，HCCPHR3100 对应 Maintain Positions。打开第一行的放大镜，弹出的「查询许可权列表」按列表编号与描述列出候选，空条件提示最多显示前 300 个结果；这与当前角色的 41 份已选引用是两组数。查询后未选入或保存任何改动。X03 借鉴可查找、可辨认、可复用的定义；角色版本、范围和字段策略的绑定及换版按本项目合同。实页列表与查找窗口截图留存在本机私有研究目录 04b。[PeopleSoft 角色组件](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL)

在同一表单的两次使用中，左侧从「新建角色」发布 V1，右侧从 V1「新增版本」带入名称、业务动作和原策略，明确将字段策略 V1 换为 V2。调薪与采用计划分别勾选，首次定薪、更正、撤去和核定历史分别留空。两侧均能核对确切的策略名称与版本；仅在另有策略管理资格时可随角色新建相应策略，选择后填写该策略的名称与范围或字段。首版保存建立角色定义，新增版成功后可供新授权选用，既有授予保持原绑定；取消表单不会发布新版本。对照 028、031、032 和当前角色表单，复查只持角色发布权、持 V1 的经办人、未勾选首次定薪三种边界。图中薪酬写动作为规划演示，未在任一系统发布角色或提交工资。1440×900 最终图稿可辨认两组入口、动作、两版策略和保存结果，静态复查通过。下一轮为 **05a 组织及任职范围**。[图 04b](../../specs/x03/prototype/033-access-management/pages/04b-role-publish.png) · [角色与策略表单](../../../apps/web/src/features/access/ManagementFields.tsx) · [角色版本合同](../../specs/x03/028-local-account-and-authorization.md) · [职责与范围矩阵](../../specs/x03/032-cross-module-responsibility-scope-matrix.md)

<a id="review-04c"></a>

**04c　所选角色版本的基本资料。** 安全管理员从「设置 → 安全管理 → 角色」打开目录中的一个已发布版本，判断能否将这项职责用于企业分工。04a 可以找到它，04b 可以发布新版，此前缺少一张能读懂原版本的图。本轮只研究「基本资料」。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=04c)

本机 PeopleSoft HR91 中，从「PeopleTools → 安全性 → 许可权与角色 → 角色」打开 HR Administrator。在其 41 份「许可权列表」中，分别点 Maintain Positions 和 Report & Review Position Data 的「查看定义」，再从「页面 → 管理职位 → 编辑组件 → 编辑页面」核对实际勾选。同一菜单列出 17 个候选组件，两份列表授权的工作不同。[本机角色](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [本机许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL) · [Oracle PeopleTools 许可权列表](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec04.htm) · [Oracle PeopleTools 角色](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec05.htm)

| 从该角色打开的列表 | 「管理职位」内已勾选的组件 | 进入组件后实际勾选的操作 |
| --- | --- | --- |
| HCCPHR3100，维护职位 | 1 个，POSITION_DATA。职位历史、职位汇总均未选。 | POSITION_DATA 的 8 个页面中授权 4 个。当前所选的 Description 页有添加、更新/显示、更新/全部显示、更正四项操作。 |
| HCCPHR3120，职位报告与查询 | 12 个，含 POSITION_HISTORY 和 POSITION_SUMMARY。POSITION_DATA 未选。 | POSITION_SUMMARY 下的 Position Data Summary 已授权，四项操作只勾选「更新/全部显示」。 |

这两份配置说明管理员有必要从一个角色追到它所含的具体工作。在 X03 本机 4627 用管理员从正常菜单查「T04 甲部门名录」，打开 V1，只看到「查看部门」和两份策略的名称、版号。名称是普通文字。返回原查询，分别打开范围和字段策略，才能确定所管的是 **X03A · 甲业务单元内的部门**，可读 **编码、名称**，可写 **无**。另用普通只读账号从「设置」核对，菜单未列「安全管理」。本轮的 PeopleSoft 数字限于所查许可权列表，部门范围和字段取自 X03 本机配置。[4627 角色](http://127.0.0.1:4627/settings/security/roles/5fc6e1b7-750d-43e9-b8a5-93818104ada3) · [4627 范围策略](http://127.0.0.1:4627/settings/security/roles/f35354a3-e1dc-461c-89f7-68252b1fae55) · [4627 字段策略](http://127.0.0.1:4627/settings/security/roles/1b1e96b6-c773-47c7-911e-686e0012012d)

新图把允许的动作、覆盖的对象、可读及可写字段放在同页。管理员按其当前管理资格可查看绑定的策略版本，再回到原角色版本及原查询。调薪的两张图沿用 04b 的规划样例。V1 和 V2 的部门范围与可写字段相同，V2 仅增加读取本笔采用的计划和组成。负责哪个部门、是否含下级、准用哪些计划在分配职责时确定。发布新版后，持 V1 的经办人仍按原授予办理。图 01 同步校正工资核算一行，保留可分别授予的试算与查结果，基本工资保存后供计薪使用由系统完成。[部门名录](../../specs/x03/prototype/033-access-management/pages/04c-role-department.png) · [调薪 V1](../../specs/x03/prototype/033-access-management/pages/04c-role-adjustment-v1.png) · [调薪 V2](../../specs/x03/prototype/033-access-management/pages/04c-role-adjustment-v2.png) · [职责总览](../../specs/x03/prototype/033-access-management/01-responsibility-map.png) · [028 版本与已有授予](../../specs/x03/028-local-account-and-authorization.md#x03-br-005)

按 1440×900 重开三张角色图，核对了角色版号、绑定策略版号、无可写字段及新增读权不扩大写权。首稿两张图的顶栏按钮对比度过低，按 4627 同一构建的顶栏和字体重新出图，三张均已复查。角色定义的跳转与调薪版本差异属于静态设计，本轮在两个系统均只读核查。两份产品的实页与复核记录存于本机私有批次 `033-rounds/04c`。下一轮仅回查 **05c 专业范围策略**。[032 职责与范围矩阵](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

<a id="review-05a"></a>

**05a　组织及任职范围。** 安全管理员按 HR 的组织分工设置一项可复用的任职范围。图 05 原图列出用人单位、业务单元、部门和层级选择，但难以看出切换「含下级」会多覆盖哪份任职，也容易把一名员工的主岗和兼岗一起纳入。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=05a)

本轮登录本机 PeopleSoft HR91，经「设置 HRMS → 安全性 → 核心行级别安全性 → 安全性树（按部门）」查到 HCDPUSA。「按部门的安全性树」中，两行分别指定 K1USA / K1ALLDEPT 和 SHARE / ADMIN，各行的访问代码当前均为「读/写」，树生效日期分别为 2004-01-01 和 2000-01-01。用相同的树查询入口查 HCDPCHN，得到「未找到匹配值」。该结果限于本页、当前查询身份及实例，不能推出该列表在其他入口的范围。可借鉴的一点是，范围由实际指定的组织节点确定，不能凭许可权列表名称判断。此页为节点列出访问代码，未展示主兼岗工资办理结果，也没有 X03 图中的「仅本部门 / 含下级」二选一。实页明细和无匹配结果的截图及字段记录存于本机私有研究目录 05a。[PeopleSoft 部门树](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_DATA.GBL)

X03 图稿保留用人单位、业务单元或部门的选择，以及显式选择企业级覆盖的要求。按部门分工时，对照「仅本部门」和「含下级」：直属运营部的任职在两者中都覆盖；陈禾在运营支持组的兼岗仅在含下级时覆盖；同一人在研发部的主岗两者都不覆盖。节点层级取 M02 有效组织事实，目标任职及归属取 M04；本次办理还要满足调薪动作、计划和字段等完整条件。图中人员是比较样本，管理员无需点选员工，图稿也未赋予管理员查看实际范围外人员的权利。已按 032 走读调入纳入、调出后旧单保存重核、分开核对主兼岗及空范围不能推定企业覆盖。1440×900 最终图稿复查通过。本轮只读查看 PeopleSoft 和复查 X03 规划图，未运行工资提交或调动实验。下一轮为 **05b 本人、经理与规则人群**。[图 05a](../../specs/x03/prototype/033-access-management/pages/05a-organization-assignment-scope.png) · [032 组织范围验收](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-009)

<a id="review-05b"></a>

**05b　本人、经理与规则人群。** 原图 05 把关系来源、成员对象和经理层级列在同一栏，没有给出同一组条件分别落在两份任职时的结果。安全管理员需要辨认本项服务依据哪一种关系、覆盖哪一层，以及规则落在哪种业务记录上。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=05b)

本轮在本机 HR91「设置 HRMS → 通用定义 → 经理的直接报告者 → 直接报告者设置 → 目标信息」打开两份配置。HD_360_COMPONENT 的访问类型为「按主管 ID」，经理看板 UX_DIRECTS_PLT 为「按兼职职位管理主管」（本机中文字段原文）。候选还列出按报告职位、按组 ID、按部门安全性树等。两个入口允许采用不同的关系依据。Oracle 9.1 手册用于定位组件，本轮的字段和值取自已打开的本机记录；该译名没有被用作 X03 对员工兼岗的解释。[本机直接报告者设置](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SS_LINK_TBL.GBL) · [Oracle 9.1 经理看板](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hepm/htm/hepm06.htm)

为核对规则条件的来源，在「设置 HRMS → 安全性 → 核心行级别安全性 → 安全性访问类型」查询 PPLJOB，9 项结果中打开 014「职务薪等」。交易表为 JOB，三个安全键为 BUSINESS_UNIT、SAL_ADMIN_PLAN、GRADE。该记录说明此项匹配依赖职务记录。X03 的实际职级 P5、本人身份依据、经理层级及下列同任职匹配规则取自 032，未将 PeopleSoft 的薪等折算成 X03 职级。本机私有目录 05b 留存两份经理配置、PPLJOB 搜索和 014 明细截图。[本机安全性访问类型](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_TYPE2_TBL.GBL)

图 05b 并列三项独立业务配置。员工自助由登录账号关联本人，只显示获准事项和字段；关系缺失或同名不能据此认定本人。经理服务依据适用于事项的有效汇报关系，「经理 → 组长 → 组员」在仅直接下属时覆盖组长，选择含间接下属时才覆盖组员。对口 HR 可按人员、工作关系或任职建组；按人员成组办理任职业务时另定覆盖的任职。对「运营部且实际职级 P5」核对三个样本：周宁运营部主岗 P4 和研发部兼岗 P5 均不入组，林岚运营部主岗 P5 入组。再聘后重新匹配新任职。三组示例在 1440×900 最终图稿中均可读，静态复查通过。此次未运行真实员工自助或经理授权判断。下一轮为 **05c 计划、核算对象与计薪归属**。[图 05b](../../specs/x03/prototype/033-access-management/pages/05b-person-manager-group.png) · [032 规则人群验收](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-014)

<a id="review-05c"></a>

**05c　范围策略基本资料中的专业条件。** 安全管理员从「设置 → 安全管理 → 角色」打开一份已发布的范围策略，要判断它适用于哪项业务、按什么对象匹配，以及将来会包含哪些任职或计划。首轮对照了 PeopleSoft 的职务公司及公司／薪资组定义，也留存了薪资组业务组件拒绝访问的原始结果。旧图把两份职责并排，加上「获准下发」的业务情形，管理员看不出自己正在查哪一份策略。原图与首轮证据留存于本机私有批次。[首轮所查的类型表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_TYPE2_TBL.GBL) · [032 薪酬与核算职责](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=05c)

本轮重新从本机 HR91「设置 HRMS → 安全性 → 核心行级别安全性 → 安全性访问类型」查 PPLJOB「担任职务的人员」。目录列出 9 种定义。逐个打开 004、014、032 核对「已启用」复选框与安全键。004「职务公司」已启用，键为公司。014「职务薪等」使用业务单位、薪资管理计划和薪等，032「职务公司/薪资组」使用公司和薪资组，两者在本机均未启用。[本机安全性访问类型](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_TYPE2_TBL.GBL)

从同一菜单进入「安全性（按许可权列表）」，打开 HCDPCHN，在临时新增的一行选择 PPLJOB。「查询安全性访问类型」实际仅返回一项 004。选它后，公司查找能选入 K6C；返回搜索时放弃草稿，再打开同一许可权列表，仍只有原来的招聘职务空缺集合，三行的类型与全部取值逐项一致。本次没有向账号授予权限。可借鉴的是先选保护的对象，再给出这个入口可用的条件和相应取值。PeopleSoft 的薪资组、薪资管理计划各有业务含义，X03 的基本工资计划和工资核算配置分别依本项目合同定义。[本机按许可权列表配置](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_CLASS.GBL) · [Oracle HCM 9.1 按字段值分配数据范围](https://docs.oracle.com/cd/E28728_01/psft/acrobat/hcm91fp2hhaf-b0312.pdf#page=136)

在 4627 的「设置 → 安全管理 → 角色」查「T04 甲部门名录」，打开范围策略 V1。现行「基本资料」显示一个目标「X03A · 甲业务单元」。「新增版本」带入名称和业务目标，取消后回到原资料，再返回目录可恢复原查询。新图保留版号、状态、版本引用、变更日志与新增版本入口，按本版管理的对象列出专业条件。以下是同一管理页的三个规划样例。[4627 现行范围策略](http://127.0.0.1:4627/settings/security/roles/f35354a3-e1dc-461c-89f7-68252b1fae55) · [028 角色与策略菜单](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理)

| 打开的范围策略版本 | 管理员在图上看什么 | 用规则走读的结果 |
| --- | --- | --- |
| 运营部基本工资范围 V1 | 按办理时的部门归属覆盖本部门及下级的任职，限定计划 A、C。 | 一份任职在核定生效日适用 A、B，只可选 A。同一员工另一份任职在范围外，也按其自身归属排除。 |
| 运营部基本工资范围 V2 | 同一组织范围，计划口径明确选「全部合格计划」。 | 上例中 A、B 均可用，今后新增且合格的计划也可纳入。限定计划留空不取得此范围。原授予如需扩大到 V2，须显式换版并核对委派上限。 |
| 华东工资核算范围 V1 | 按薪资责任主体、工资核算配置判断每份有效的计薪归属，每份对应一份任职。 | 主岗符合华东主体及华东月薪核算，兼岗的核算配置不同，仅主岗在范围内。试算动作和金额字段另行授权。本次试算如需同时包含两份任职，缺少兼岗权限即拒绝，结果和合计也须保护受限金额。 |

常规薪酬职责也可按 05b 所示的责任人群确定任职。工资核定保存后由系统提供计薪依据，原图中的人工下发已撤下。管理员查的是范围条件，三个样例均未展示个人工资或人员名单。已逐张重开 1440×900 PNG 核对条件、版号与上下文。原图、PeopleSoft 草稿及放弃后的重查、X03 实页保存在本机私有批次 `033-rounds/05c-recheck`。本轮通过静态图稿复查。三张图中的专业条件及对应授权效果仍待产品实现与验证。下一轮单独研究 **15b 账号变更日志**。[限定计划](../../specs/x03/prototype/033-access-management/pages/05c-compensation-payroll-scope.png) · [全部合格计划](../../specs/x03/prototype/033-access-management/pages/05c-all-eligible-plans.png) · [核算范围](../../specs/x03/prototype/033-access-management/pages/05c-payroll-membership.png) · [032 计划准用](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-015) · [032 核算职责](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-011)

<a id="review-06"></a>

**06　新建范围策略。** 策略管理员从「设置 → 安全管理 → 角色 → 新建范围策略」发布可复用的范围版本。前次图已将业务、对象排在条件之前，但把计划口径同时画在表格和表格下方，未画清如何选择值。图目中的「达到 P5」也容易被理解为包含 P6，而本例要求实际职级恰为 P5。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=06)

本轮重新在本机 HR91 打开「设置 HRMS → 安全性 → 核心行级别安全性 → 安全性（按许可权列表）」的 HCDPCHN。实际管理对象为 RSOPN（招聘职务空缺），010 行指定公司 K6C，011 行指定业务单位 CHN，013 行同时出现 CHN 和地点代码 KCBEIJ。从 013 行的地点放大镜打开「查询安全键 2」，可见集合 CHN 的 5 条地点候选，按地点代码及说明辨认。仅打开查询，未选择或保存。所见支持让对象和条件决定候选种类；未据该表判断 PeopleSoft 如何合并上述三行。X03 采用部门、职级和计划各自的业务选择器。集合 ID 及安全键编号属于参考系统的配置。实页、地点查找截图和原图保存在本机私有研究目录 06。[PeopleSoft 按许可权列表设置范围](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_CLASS.GBL)

重画图 06，保留原图链接。填写适用业务、管理对象和名称后，在同一行选择条件口径和取值。样例为运营部及下级、同一份任职实际职级等于 P5、限定计划 A（月薪）。各条件同时适用；同一条件多选值时命中其一。仅本部门时下级任职不入围；P6 或在另一份任职上才满足 P5 也不入围。计划 A 还须在业务日适用于这份任职。切换「全部合格计划」后，未来新增且符合条件的计划也可进入范围；限定计划留空不产生全权。保存建立范围版本，并未向经办人授予职责；取消不建立版本。按上述正常和反例复查 1440×900 最终图，含下级、职级相等与两种计划口径均可区分。通过静态图稿复查，未执行真实策略发布。下一轮为 **07 字段读写与处理用途**。[图 06](../../specs/x03/prototype/033-access-management/06-scope-policy-form.png) · [032 职责与范围组合](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-br-008) · [031 计划准用](../../plans/031-assignment-base-pay-write-access.md)

<a id="review-07"></a>

**07　字段读写与处理用途。** 策略管理员从「设置 → 安全管理 → 角色」打开既有字段策略，选择「新增版本」。原图已分别列出读写与核定依据，但把历史核定与原回执放在同一行，容易误以为查本人的提交结果一律需要历史原件权；「报表或导出」也不足以辨认两种用途的权限。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=07)

本轮在本机 HR91 的「PeopleTools → 安全性 → 许可权与角色 → 许可权列表」打开 HCCPCO1500（Administer eProfile）。从「页面 → 管理自助服务 → 编辑组件 → Salary Change Requests → 编辑页面」进入页面许可权。四行包括 Hr Salchange Adm 与三个确认页，均有「已授权？」和「仅显示」两列，查看时均未选中；右侧操作区另列添加、更新/显示、更新/全部显示及更正。未修改或保存。在该页可以区别页面访问和操作方式，无法据此判定工资金额或银行账户字段的授权，也无法推断某个用户从其他许可权列表取得的最终权限。本机私有目录 07 保留当轮实页、选项状态及旧图。[PeopleSoft 许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL)

图 07 在「调薪／工资办理」下显示个人基本工资和调薪原因的读写选择。核定中采用计划和组成还要有相应资格，薪带或定额按制度读权核对。历史原件要有相应历史及来源读权，本人原回执按原提交号定位并按当前读取权限返回原结果。报表与导出各列一行，证件、银行账户与目录姓名另行控权。按 028、031、032 和 M09 合同复查：仅有金额读权不能保存新金额；调薪也需完整的任职、计划、动作和字段覆盖；有制度读权不能据此查个人工资；只能查看报表时下载明细仍需独立授权；原办理人查回原修订时受限金额不可通过差额倒推。保存建立新字段版本，取消不发布，现有授予仍引用原版。当前字段表单源代码明确区分可读、可写清单，图中的工资写入和用途对照属规划表达。已重开 1440×900 最终图复查，未发布策略或下载工资明细。下一轮为 **08a 授权账号目录及可见数量**。[图 07](../../specs/x03/prototype/033-access-management/07-field-purpose.png) · [字段表单](../../../apps/web/src/features/access/ManagementFields.tsx) · [216 核定与回执](../../specs/m09/216-assignment-base-pay-contract.md) · [032 职责矩阵](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

<a id="review-07b"></a>

**07b　已发布字段策略的基本资料。** 清点 028 的「角色 → 基本资料」时，04c 已覆盖角色定义，05c 已覆盖范围定义，07 画出了字段编辑表单。管理员查回已发布策略的读写清单需要单独看图。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=07b)

本机 PeopleSoft HR91 从「PeopleTools → 安全性 → 许可权与角色 → 许可权列表 → 页面(P)」进入页面许可权。HCCPHR3120 的岗位摘要 Position Data Summary 标记为已授权，四个操作中只选中了「更新/全部显示」。HCCPHR3100 的岗位维护 POSITION_DATA 中，Description 对应的添加、更新/显示、更新/全部显示和更正均已选中。首次按“页面”定位未找到页签，按实页名称“页面(P)”重开后复核。两份定义表明查看一份许可时应展示其具体操作。上述页面没有展示可读、可写的工资字段。[本机许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL)

在 A 的 4627 从「设置 → 安全管理 → 角色」打开两份可用的 V1。“T04 甲部门名录字段策略”显示可读编码、名称，可写无；一份独立导出字段策略的读写清单均为无。两次返回列表均保留原查询。首次按较宽查询的数量预期定位失败，改按完整策略名称取得 1/1 后重新打开并核实。全程只查询。原型沿用三个页签，将读写两行标明为“本版本的字段权限”，并分别写明未授权的方向。管理员据此可查清这份版本提供什么；核对某经办人的实际权限还须打开相应授予。两张 1440×900 成图已重新打开，核对版本、读写字段和空清单。编辑仍从「新增版本」进入。[只授两个可读字段](../../specs/x03/prototype/033-access-management/pages/07b-field-version-directory.png) · [均未授予](../../specs/x03/prototype/033-access-management/pages/07b-field-version-empty.png) · [实际角色与策略详情](../../../apps/web/src/features/access/SecurityManagement.tsx)

<a id="review-08a"></a>

**08a　授权账号目录及可见数量。** 从「设置 → 安全管理 → 授权」按登录名或显示名找经办账号，依管理归属和状态筛选。原图只展示一个账号和数字 2，脚注提到仅可委派者不显示数量，没有展示当同一管理员在不同归属下权利不同时，一行显示 0 而另一行没有计数的情况。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=08a)

本轮登录本机 PeopleSoft HR91「PeopleTools → 安全性 → 用户概要 → 用户概要 → 查找现有值」。在同一搜索画面以用户 ID 前缀 HCRCHN_ 查询，得到两条，分别为 HCRCHN_K6001 与 HCRCHN_K6002。改用描述前缀 HRMS China，结果增至三条，另有 HCRCHN。两次结果均列出用户 ID 和描述，当前搜索依据作为首列。结果数量代表本次命中的概要条数，本页没有逐账号的生效业务授予数。X03 沿用可辨认身份的查找方式，计数口径依据本项目合同。两次只读搜索的截图及字段记录留存在本机私有研究目录 08a。[PeopleSoft 用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

图 08a 把登录名、显示名、管理归属和账号状态并列。混合权限的样例在华东可办理业务授权，另可在华南委派管理职责：2 是当下完整可见且生效的允许授予两份，本职和代理分别计份；0 只说明此人可见的生效允许授予为零；对仅能委派的华南账号用「—」，不返回计数。换成只获华南管理委派权的管理员，结果只有其获管账号，整列业务授予数消失。对照 028、目录列条件和服务端计数规则，复查同名账号辨认、待生效或显式拒绝不计、可见零份、按行无计数和整列无计数。筛选或翻页仍须使用当前可见集合，目录的账号条数不能解释为业务权数。复查最终 1440×900 图稿，两个权限视角分别为五列、四列；本轮没有调整账号权限或实测账号间切换。下一轮为 **08b 账号逐份授予、来源、状态、版本、定位与分页**。[图 08a](../../specs/x03/prototype/033-access-management/pages/08a-grant-account-directory.png) · [028 授权管理合同](../../specs/x03/028-local-account-and-authorization.md) · [目录计数](../../../internal/contexts/access/infra/postgres/management_workspace.go) · [列表列展示](../../../apps/web/src/features/access/SecurityManagement.tsx)

<a id="review-08b"></a>

**08b　按账号查找具体授予。** 从图 08a 打开小王的「业务授予」。原图列出同角色、同范围的两份授予，但搜索与分页只有示意，未显示选择来源和版本后会留下哪份，也未展示用原编号找回准确记录。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=08b)

本轮在本机 HR91「PeopleTools → 安全性 → 用户概要 → 用户概要」打开 PS 的「角色」。用户身份保留在页面顶部，角色表有角色名称、描述、动态标记及「查看定义」。本机显示 158 条，首页为 1–10，点下一页后为 11–20，可见 Directory Administrator 等后续条目，页面仍指向同一账号。图稿借鉴先确定账号再逐行查找、翻页后保留账号上下文的方式。PeopleSoft 此处的动态标记没有显示 X03 的本职、限期代理、角色版本或逐份授予期限。未执行动态规则或变更用户角色。本机私有目录 08b 留存两页截图及字段记录。[PeopleSoft 用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

X03 示例列出两份已生效的「基本工资调薪 · V1」和一份待生效的人员名录职责，对应 08a 所见的两份生效授予和本页三份可见记录。选「限期代理＋生效中＋确切角色版本」后只剩截至 2026-12-07 18:00:00 的代理；按完整编号也可找回该份。现行输入框文案只提角色或范围，服务端已用授予编号参加搜索，图稿将编号加入搜索提示。来源、状态和确切角色或策略版本均在可见集合中筛选；每页可选 20、50、100 条，按编号定位及从明细返回使用稳定身份。即使两份的可见描述完全相同，列表也应显示完整编号以供辨认。过期、已撤销、引用版本已停用均可按状态区分；受限编号与不存在的编号都不能披露授予详情。按源代码和 028 走读这几种结果，取消筛选不改变原条件，列表入口按获权显示。已打开最终 1440×900 图稿核对，未在运行产品授予或撤销职责。下一轮为 **09 分配本职职责**。[图 08b](../../specs/x03/prototype/033-access-management/pages/08b-account-grants.png) · [逐份查询与明细](../../../apps/web/src/features/access/GrantWorkspace.tsx) · [查询及分页定位](../../../internal/contexts/access/infra/postgres/management_workspace.go) · [028 授权合同](../../specs/x03/028-local-account-and-authorization.md)

<a id="review-09"></a>

**09　给经办人分配本职职责。** 从「设置 → 安全管理 → 授权」找到小王，在其业务授予页点「授予权限」。前期已将办理职责与责任范围分开；原图把本职、生效和到期写成静态结果，难以辨认本职能否约定起止时间，也不易看出哪版字段策略将随本次授予保存。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=09)

本轮登录本机 HR91，在「PeopleTools → 安全性 → 用户概要 → 用户概要」打开 HCRCHN_K6002 的「角色」。页面顶部显示账号及描述，原有六行包括 Employee。新增一行空白草稿，从角色名称放大镜打开查找窗口，可按角色名称和描述辨认候选；窗口提示最多展示前 300 个结果，并列出规则标记。未选入角色或保存，在另一个窗口重新打开同一账号，仍读到六份原角色。该实页体现“在已确认的账号上选已有角色”。没有在这行角色分配上观察到 X03 的计划准用、字段版本、分配来源或到期时刻。角色明细、空白行、候选窗口及重读结果留存在本机私有目录 09。[PeopleSoft 用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

图 09 保留原链接。表头使用登录名及显示名确认接收人，另列账号管理归属。角色带入动作及默认策略；在可授范围内确认角色、字段及范围版本。职责为调薪与采用基本工资计划，用途为工资办理，规则落在运营部及下级的实际任职，准用计划 A。范围配置沿用图 09 的通用任职责任范围，不含图 06 独立示例的 P5 条件。明确选择本职、保存时生效、长期，也可指定开始或到期。保存前按整项委派上限复核，成功建立一份本职授予。管理员仅能授运营部计划 A 时，即使有其他部门或计划 B 的业务读权，也不能借此授出该范围。后续符合规则的任职按其有效归属纳入。取消回到原账号，零新增授予；本职不自动取得再次委派权。按 028、031、032 走读正常与越界、取消、将来生效及到期边界，在 1440×900 下复查表单及预计结果。此轮验收静态图稿，未运行 X03 的工资办理授权提交。下一轮为 **10 限时代理**。[图 09](../../specs/x03/prototype/033-access-management/09-grant-form.png) · [032 组织职责分配](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-scn-004) · [028 有效期限](../../specs/x03/028-local-account-and-authorization.md#x03-br-005) · [031 工资办理授权](../../plans/031-assignment-base-pay-write-access.md)

<a id="review-09b"></a>

**09b　本职授予表单切换角色和用途（2026-12-02）。** 安全管理员给同一经办人分配华东名录职责，从可能有两种用途的角色改为只可查部门的角色。接收人、来源和期限都保持原选择。本轮核对管理员屏幕上的用途、提交内容、实际授予及原成功回执。[图 09b 的同页状态](#prototype-09b) · [028 授予合同](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=09b)

**本机 PeopleSoft。** 从「PeopleTools → 安全性 → 用户概要 → 用户概要」查 `HCRCHN_K6002`，在「角色」第七行的同一份草稿先选 `Applicant`，描述为 Internal Applicant；改选 `External Applicant`，描述随之更新。离开并从菜单重查，六行原角色及顺序与操作前一致。从已有角色行「查看定义」，Employee 有 40 份许可权列表，PAPP_USER 有 2 份，分别为 PAPP0000、PAPP0002。管理员可以回到当前所选角色核对其内容。该用户角色行提供角色名称、描述、动态标记和查看定义，此处未见 X03 这种逐份指定的用途字段。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

**X03 运行结果。** 在本工作树的独立临时实例，从「设置 → 安全管理 → 授权 → 方宁 → 业务授予 → 授予权限」操作。两份角色版本均管华东，字段均为可读编码和名称。「组织名录查阅」允许部门和业务单元两种用途，「部门名录查阅」仅允许部门。下表中“保存”均使用页面原操作。成功回执按原提交查回相同授予编号，记录用途从该授予读取。

| 管理员在同一表单上的操作 | 当前产品实得结果 | 原型复核结论 |
| --- | --- | --- |
| 组织名录选「业务单元」，换成部门名录，直接保存 | 屏幕显示「部门」，提交仍是「业务单元」，服务端拒绝。0 笔新授予、0 张本次成功回执 | 清除已失效的选择，随角色使用唯一用途。此例应新增一份「部门」本职授予。 |
| 走完上述切换，继续回到组织名录，未经重选直接保存 | 页面又选中旧的「业务单元」，保存成功，原授予所记也是「业务单元」 | 离开该用途后再回来，由管理员选择本笔用途。空值保存时在用途处提示。 |
| 回到组织名录后明确改选「部门」，再保存 | 屏幕、请求、授予记录均为「部门」，1 笔新授予、1 张成功回执 | 保留明确选择，按该份授予查回。 |
| 组织名录先选「部门」，再换到部门名录保存；另一次直接选择部门名录保存 | 两次各新增 1 份记录、1 张成功回执，均记「部门」。直接选择单用途角色时，由服务端补全唯一用途 | 单用途直接显示，允许管理员一次保存。 |
| 从新表单选择部门名录，再换成组织名录，留空保存；另一次切换后取消 | 前者用途必填，浏览器发出 0 笔保存请求。后者回到原账号，0 笔新授予 | 必填提示留在用途字段，取消保留原授予。 |

**差异来源。** 当前角色切换会更新角色、范围和字段版本，并清掉原定向对象。单用途区域显示新角色的唯一值，但先前手选的用途仍留在表单。Go 在提交时只对空用途补全唯一值，并拒绝不属于当前角色的值。可用且明确选择的用途继续按当前角色保存。接收账号和期限由原表单保持。成功回执定位到原授予，实际用途在授予明细按当前资格查阅。[角色选择与用途显示](../../../apps/web/src/features/access/ManagementFields.tsx) · [Go 提交核验](../../../internal/contexts/access/infra/postgres/management_policies.go) · [授予明细](../../../apps/web/src/features/access/GrantWorkspace.tsx)

两张静态图均经 1440×900 重开走读，并以 640 像素宽检查字段、提示和选项完整。在运行产品的原生 200%（640×450）视口，从角色框正向按 Tab，焦点经过范围、字段、期限和「跳到正文」后两次回到角色框，均未到达提交按钮。从同一位置反向三次可达「授予权限」，按 Enter 再次得到拒绝及 0 张成功回执。后续产品复验应覆盖正向键盘能到达保存和取消，以及修正用途后的实际提交。隔离实例和本轮专用浏览器已回收，PeopleSoft 原账号保留原六份角色。[授予原型](#prototype-09b) · [首次发现记录](#review-24a)

2026-12-03 产品补验覆盖了换角色后的两种用途、原号查回、正反向 Tab 和取消。原表保留 12 月 2 日实测结果。[09b 产品复验](../../verification/033-grant-form-keyboard.md)

<a id="review-10"></a>

**10　限时代理。** 管理员从「设置 → 安全管理 → 授权」进入小王的业务授予。原图已有来源、开始方式及到期必填，办理事项和期限分列，但读者还需判断到期的是这份代理还是小王的全部调薪职责。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=10)

在本机 HR91 进入「自助服务 → 管理委派 → 创建委派请求」。日期页显示委派人的姓名和职务，说明开始日可为当天或将来，截止可留空。输入日期进入事务处理选择，见十项，其中「Initiate Promotion」与「Approve Promotion」分列。临时勾选前者后进入「按层次选择代理人」，可凭姓名、员工 ID、组织关系、职称、部门辨认人选，也有按姓名搜索的入口。点击取消回到管理委派主页。未选定代理人、发出请求或建立授权。本机私有目录 10 留存日期、可选事项、代理人选择及取消后页面。实页支持明确展示代理人、可办事项及期限；PeopleSoft 的自助委派由本人发起，X03 本页按客户分工由有业务授权资格的管理员保存。PeopleSoft 在日期页允许无固定截止，X03 的限时代理始终要求到期时刻。[本机管理委派](http://hzg/psp/ps/EMPLOYEE/HRMS/c/HCDL_ALL.HCDL_MGR_DLG_HOME.GBL) · [PeopleSoft 9.1 自助委派说明](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hhaf/htm/hhaf29.htm)

图 10 沿用图 09 的账号、职责版本、组织及计划，把「可办事项」与「授予来源与期限」并排。代理人小王可为运营部及下级符合条件的任职办理计划 A 调薪；处理用途限工资办理，事由可选。图底说明一份代理到期后，若另有完整有效的本职，仍可依该本职办理。按模拟保存时刻早于 2026-12-01 09:30:00 走读：09:29:59 本份未开始，09:30:00 开始；12 月 7 日 17:59:59 仍在期限内，18:00:00 起此份失效。若无其他完整授权，此时旧表单也无法凭该份代理保存。选「保存时生效」则以保存成功时刻为起点；到期留空、到期不晚于开始、超出客户已配置上限或管理员可委派时限，均不能授出。取消回原账号，零新增授予。已在 1440×900 重新打开图稿复核文字、边界及上述办理结果；这些是按合同走读的预期，实际授出、到期与工资提交另行验收。下一轮为 **11a 一份允许授予的明细与状态**。[图 10](../../specs/x03/prototype/033-access-management/10-grant-proxy.png) · [028 完整授予与有效期限](../../specs/x03/028-local-account-and-authorization.md#x03-br-004) · [032 职责分配](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-scn-004)

<a id="review-11a"></a>

**11a　查看一份允许授予。** 管理员从「设置 → 安全管理 → 授权 → 小王 → 业务授予」选择基本工资调薪的本职行。同一账号另有同名代理，须核对来源、完整授予编号及期限才能决定查看或撤销哪份。原图用两个独立样例对比允许与拒绝，但未将当前状态直接放到所选记录上，五种状态也仅有名称。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=11a)

本轮在本机 HR91 打开「PeopleTools → 安全性 → 许可权与角色 → 许可权列表」的 HCCPCO1500（Administer eProfile）。进入「页面 → 管理自助服务 → 编辑组件」见 15 行。同一列表的 Promote Employee Requests 已勾选授权，Salary Change Requests 未勾选。进入晋升请求的「编辑页面」，实际看到 Wf Promote Ee 与三个确认页的「已授权？」均勾选，「仅显示」均未勾选；操作区另列添加、更新和更正。查看后登出，未修改配置。本机私有目录 11a 保留组件行状态、页面选项及截图。这些是该许可权列表中的配置，本次未用当事人账号尝试办理晋升或调薪。[PeopleSoft 许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL)

图 11a 借鉴逐项核对许可的方式，按 X03 的用途和范围呈现一份实际授予。表头同时给出主体、编号、本职、允许、生效中；正文分列角色版本与两项动作、范围及字段策略版本、读写字段、用途和有效期。查看该份变更按准确授予编号定位原修订；从日志查入可返回原日志。换版与撤销入口按当前资格显示，图中假设管理员有相应权限且有可采用的新版本。改变已授的责任范围按合同撤原份再授；单独发布 V2 不会自动替换本份 V1。PeopleSoft 本轮所见未展示 X03 逐份授予的生命周期。[授予明细及原操作入口](../../../apps/web/src/features/access/GrantWorkspace.tsx) · [028 完整授予与生效](../../specs/x03/028-local-account-and-authorization.md#x03-br-004)

两张 1440×900 图已重新打开复核。用小王办理运营部下级任职的计划 A 调薪走读本份覆盖情况，换计划 B 或首次定薪就超出本份；实际保存还要核对该业务的其他必要权限与业务规则。状态附图对照同一时刻的五份独立样例。到期从截止瞬间起失效，撤销只结束选中记录，绑定的角色或策略版本被停用也会停止提供许可。同名代理仍须独立核对。原图 11 的拒绝样例留待下一轮 **11b 存量显式拒绝与移除影响**。本轮验收静态表达；五种状态及提交结果未在 X03 产品上重新执行。[本职授予明细](../../specs/x03/prototype/033-access-management/pages/11a-allow-detail.png) · [五种状态样例](../../specs/x03/prototype/033-access-management/pages/11a-allow-states.png)

<a id="review-11b"></a>

**11b　存量显式拒绝与移除影响。** 业务授权管理员从「设置 → 安全管理 → 授权 → 经办账号 → 业务授予」打开迁入的拒绝记录。原图 11 将其对象画成一份任职、动作画成查询基本工资。核对 00069，存量拒绝仅可来自人员名录查询，工资和任职权限迁入时均无拒绝标记。030 有单人名录拒绝的迁移与浏览器验收。已更正总图同一链接及本轮细图。该入口处理既有记录，常规薪酬分工继续由职责和责任范围表达。[迁移表约束及原映射](../../../db/migrations/00069_directed_query_grants.sql) · [030 实际验收](../../verification/030-assignment-base-pay-access.md)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=11b)

本轮在本地 PeopleSoft HR91 打开「设置 HRMS → 安全性 → 核心行级别安全性 → 安全性树（按部门）」，查到 HCDPUSA。两个可见节点分别为 K1USA / K1ALLDEPT、SHARE / ADMIN；各有独立的「访问代码」，均可选「不允许访问」和「读/写」。进一步从本次搜索返回的 25 个许可权列表逐份打开，在各表当前显示的 80 行上读取实际选中值，全部为「读/写」。本机私有目录 11b 留存行值清单与实页截图。因此本轮借鉴的是按范围明示访问效果；未观察到一个生效中的 PeopleSoft 禁止访问样例，也未以业务账号验证移除效果。没有修改配置。[PeopleSoft 按部门的安全性树](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_DATA.GBL)

图 11b 使用独立的模拟账号小陈与受限人员林晓（P0196）。详情列出限制处于生效中、用途为人员识别、拒绝读取姓名和人员编号，原发放人及原始起点保留「未登记」。明细与移除表单用同一完整编号辨认该条拒绝，管理动作显示「移除此条拒绝」。确认前可核对会受影响的资料；取消保留限制；仅移除该条后，若有其他完整、有效的允许且无其他适用限制，则可读取；缺少允许仍无法读取。其余业务授予和历史按原身份查回，生效授予数只统计允许。030 既有验收记录了“另有允许”下取消仍返回 404、确认移除后返回 200；“缺少允许”是合同走读，本轮没有重新运行 X03 授权变更。已在 1440×900 打开并核对总图、明细、移除确认，下一轮为 **12a 在原授予上采用新版本**。[拒绝明细](../../specs/x03/prototype/033-access-management/pages/11b-deny-detail.png) · [移除确认](../../specs/x03/prototype/033-access-management/pages/11b-remove-confirm.png) · [验收场景](../../../tests/e2e/access-management.spec.ts) · [028 完整授予](../../specs/x03/028-local-account-and-authorization.md#x03-br-004)

<a id="review-12a"></a>

**12a　在原授予上采用新版本。** 业务授权管理员从「设置 → 安全管理 → 授权 → 小王 → 业务授予」选中限时代理，进入「采用新版本」。原图的三行仅列角色、范围、字段的版本号；管理员据此无法判断批准这份代理换版会多披露哪些资料。另发现原总图的代理编号与 08b 逐份目录样例不同，已将总图和细图对齐目录中的代理编号与期限；12b 的撤销与本页换版是从同一原始记录出发的两个独立样例。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=12a)

本轮在本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 许可权与角色 → 角色」打开 HR Administrator。在「许可权列表」可见 41 份，在「成员」可见 54 个账号。从成员 HCRARG 的「查看定义」进入用户概要，打开「角色」，共有 21 项；首页同时列有 HR Administrator 和 HR Administrator ARG。进入后者的「查看定义 → 许可权列表」看到 4 份。两者都有 HCCPCO1500，后者另列 Setup Workforce Tables ARG 等。管理员可沿角色、账号、角色定义逐项核对；两个名称相近的角色在同一账号下分别分配。这些页面没有展示 X03 在一份授予上采用同一定义另一版本的步骤。本轮只读查看并登出，本机私有目录 12a 留有四个页面状态的截图和字段记录。[本机 PeopleSoft 角色](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

原型将角色、范围策略、字段策略各自限定在同一定义的可用版本，只列管理员可完整授出的组合。用 04b 发布的角色和 07 的字段样例走读。小王拟采用「基本工资调薪 V2」「任职责任范围 V1」「调薪所需字段 V2」，仅给这份代理增加本笔采用的计划和组成的读权。可写字段仍为金额和原因，可办动作仍为调薪及采用计划，责任范围仍是运营部含下级及计划 A。此变化不授予编辑薪酬制度、首次定薪或采用计划 B 的资格。保存后沿原授予编号新增修订，原用途、代理时限及原绑定可查，同名本职仍在 V1；取消则不产生修订。若无任何完整可用组合，原记录不出现换版入口；打开表单后失去委派资格、代理到期或原份已被别人修改，旧选择无法提交，重新读取后据现权处理。[028 授予生效与变更](../../specs/x03/028-local-account-and-authorization.md#x03-br-005) · [可用版本组合](../../../internal/contexts/access/infra/postgres/management_workspace.go) · [并发修订检查](../../../internal/contexts/access/infra/postgres/assignment.go)

已在 1440×900 重新打开本轮细图与图 12 总览，核对完整编号、来源、到期时刻、三项版本、实际增加的字段、与本职的区别及取消返回。029 已实测部门职责逐份换版和历史定位；本轮核对薪酬静态设计，未执行薪酬授权变更。下一轮为 **12b 撤销选中的一份授予**。[换版细图](../../specs/x03/prototype/033-access-management/pages/12a-adopt-version.png) · [图 12 总览](../../specs/x03/prototype/033-access-management/12-grant-changes.png) · [029 实库与浏览器记录](../../verification/029-grant-management-experience.md#2-实库与浏览器)

<a id="review-12b"></a>

**12b　撤销选中的一份授予。** 管理员从「设置 → 安全管理 → 授权 → 小王 → 业务授予」选择限时代理一行的「撤销此份授予」。图 12 总览已写明另有本职，但没有给出另一份的编号、动作、用途和字段，读者难以判断同名本职是否足以继续办理本次计划 A 的调薪。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=12b)

本轮实际打开本机 HR91 的「PeopleTools → 安全性 → 用户概要 → 用户概要」，进入 HCRCHN_K6002 的「角色」。原有六项，Employee 所在行的控件明确指向第 2 行。打开该行的删除确认，提示语指向当前所选行，说明保存事务处理后才删除。确认框未再次列出 Employee。点 Cancel 后，在当前表格以及新窗口重开同一账号的角色页，逐项比较六个原角色及顺序，全部相同。未确认删除或保存。本轮可采纳逐行进入及取消保留原记录；该实页未展示同一角色的本职、代理重叠，也未观察到移除后业务权限的变化。本机私有目录 12b 留存原角色页、行删除提示、取消及重读结果。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

X03 确认页以 08b 的代理编号及 11a 的本职编号区分两份职责，分别显示相同的角色版本、可办理事项、用途、任职范围、计划及读写字段。两份均于 2026-12-01 09:00:00 开始；原代理到 12 月 7 日 18:00:00，本职长期。此例假设管理员能辨认两份，且小王具备本次办理所需其他权限。可选填「代理工作已交还」。保存仅为选定代理追加撤销修订，变更可按原编号、操作者及提交查回。取消返回原行并恢复焦点，两份职责继续按原条件生效。若确认前管理资格失去或选中记录已被改动，须按当前资格和原记录修订重核。已合法保存的工资核定与回执按原业务记录保留，查回依当前读权。[028 完整授予与撤销](../../specs/x03/028-local-account-and-authorization.md#x03-br-004) · [029 实库与浏览器记录](../../verification/029-grant-management-experience.md#2-实库与浏览器)

已在 1440×900 重开两张图，核对确认页与四种情况。完整本职仍覆盖时可凭本职办理；同名本职只准计划 B 时无法覆盖本次计划 A；最后一份办理权先撤后，已打开的调薪表单保存应产生零笔新核定、零张工资成功回执；管理员只获准辨认所选代理时，确认页只说明本份作用，不披露受限授予、其数量或对账号全部权限下结论。本轮验收静态表达；029 实测的是部门职责在只撤代理、再撤本职后的访问结果，工资场景的提交次序由 031 联合验收。下一轮为 **13a 管理职责委派、六项资格与可授上限**。[撤销确认](../../specs/x03/prototype/033-access-management/pages/12b-revoke-grant.png) · [四种办理影响](../../specs/x03/prototype/033-access-management/pages/12b-revoke-effects.png) · [031 工资办理联合验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

<a id="review-13a"></a>

**13a　委派管理职责。** 有管理职责委派资格的安全管理员从「设置 → 安全管理 → 授权 → 林岚 → 管理职责」进入委派表单。原图已列六项资格，但业务上限并在文字里，容易把林岚可授的工资字段理解成她本人可读的工资，或把每次可授的代理时长理解成林岚的任期。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=13a)

本轮在本机 HR91 打开「PeopleTools → 安全性 → 许可权与角色 → 角色」的 Security Administrator，进入「角色授权」。上表是「可由此角色授权的角色」，下表是「可授权此角色的角色」，本例打开时均为空白行。从上表放大镜进入角色查找，见角色名称、角色类型与查询名称，并提示最多显示前 300 条。将 Compensation Administrator 选入上表草稿，下表仍为空；另开窗口重读原角色，两表仍为空。未保存委派或向任何用户授予角色。实页、选取前后截图及重读数据存于本机私有目录 13a。PeopleTools 8.52 手册将这对关系用于分布式用户概要，角色成员还需有该组件的访问权。采用其明确区分授出方和可授角色的做法；本机角色授权页没有展示 X03 的账号归属、薪酬字段、计划及两项期限。[本机 PeopleSoft 角色页](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [Oracle PeopleTools 8.52 分布式角色授权](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec06.htm)

图 13a 将六项管理资格分列为账号管理、凭据重置、角色管理、策略管理、业务授权、管理职责委派。本例只勾业务授权。左列核对华东获管账号；右列以角色、范围与字段的具体版本核对可授动作、任职组织、准用计划、读写字段和用途。林岚能为华东范围内可管理的经办账号分配运营部及下级组织、计划 A 的调薪职责。她本人查看或修改工资仍需另获相应业务权，转交管理资格也需另获委派权。原发放人须有覆盖整组的有效委派上限，不能拼用不同管理资格，不能向本人发放。取消回到原账号，不新增管理职责；保存时复核接收人、账号归属及全部上限，若所选版本已停用或发放人的委派资格已失效，按旧表单保存会被拒绝。[028 委派与选择](../../specs/x03/028-local-account-and-authorization.md#x03-br-003) · [032 跨模块管理分工](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix) · [现行管理职责提交](../../../internal/contexts/access/infra/postgres/management_policies.go)

已在 1440×900 重新打开委派表单与上限对照图。按当前示例核对六项资格仅选一项、两种归属及两项期限。7 天是本次设置的每份代理上限，实例或发放人已有更严上限时不能超出。代理在管理职责到期前结束、长度恰为 7 天可以授出；8 天越界；12 月 29 日起至次年 1 月 2 日虽不足 7 天，仍超出 12 月 31 日 18:00:00 的管理截止。另走读华南账号、计划 B、未获再次委派、本人仅有工资查看权等反例。图稿为 032 分工下的薪酬示例，本轮未执行实际薪酬管理委派。下一轮单独复核 **13b 管理职责列表、查看与收回**。[委派表单](../../specs/x03/prototype/033-access-management/pages/13a-issue-mandate.png) · [管理上限样例](../../specs/x03/prototype/033-access-management/pages/13a-mandate-limits.png) · [期限与上限判定](../../../internal/contexts/access/application/management.go)

<a id="review-13b"></a>

**13b　管理职责列表、查看与收回。** 管理员从「设置 → 安全管理 → 授权 → 林岚 → 管理职责」选择一份委派。原图 13 底部只展示一行保存结果。两项委派若有相同管理事项、账号归属和到期时间，管理员仍需辨认各自覆盖的计划，再决定收回哪份。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=13b)

本轮在本机 HR91 打开「员工团队管理 → 自助服务事务处理 → 审批与委派 → 管理委派」（HCDL_ADMIN_DLG）。实页有委派者、代理、起止日期、交易名称、请求状态和委派状态；请求状态列有已提交、已接受、已拒绝、已撤消、已结束，委派状态另分有效或无效。用全部条件留空及仅选「委派状态＝有效」分别搜索，两次服务请求均返回，页面未列出可打开的委派记录。打开交易名称的查找也提示未找到匹配值。本轮没有在 PeopleSoft 里打开一条现有请求的明细或执行收回。Oracle 9.1 手册描述管理员可查看委派请求并在需要时代为撤销；该事务代理与 X03 安全管理职责的业务对象不同。本机私有目录 13b 留存条件、查询后的页面及查找截图。[本机管理委派](http://hzg/psp/ps/EMPLOYEE/HRMS/c/HCDL_ALL.HCDL_ADMIN_DLG.GBL) · [PeopleSoft 9.1 委派管理](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hhaf/htm/hhaf30.htm)

图 13b 保留 13a 的计划 A、7 天上限和职责到期时刻；另设同到期、同属华东但只可授计划 B 的第二份委派，并展示一份已撤销的凭据重置职责。借鉴实页按事项、人员、期限、状态辨认委派，X03 在获管账号下按当前可见委派分页，直接给出可授范围摘要。展开 A 行可核对角色、范围及字段版本、动作、用途、代理时限和完整编号；历史行可查明细。收回确认带入同一编号和范围，事由可选，取消回原账号及选中行。成功只结束林岚凭 A 委派继续授权的资格，B 独立生效。经办人已获的业务授予按各自的状态、版本和期限判定；确需收回的，经办账号的「业务授予」另行办理。以上是依 X03 当前撤销命令只更新指定管理委派、记录变更及刷新该主体权限得出的结论。[列表与展开明细](../../../apps/web/src/features/access/GrantWorkspace.tsx) · [逐份撤销管理职责](../../../internal/contexts/access/infra/postgres/management_policies.go) · [028 管理边界](../../specs/x03/028-local-account-and-authorization.md#x03-br-003)

两张图均已按 1440×900 打开复查。同名同期限样例按计划和编号区分；若仍有另一份完整有效的管理委派覆盖 A，林岚可凭另一份继续授出。若所撤为最后一份能授 A 的委派，即使 B 仍有效，林岚先前打开的计划 A 授权表单保存也须拒绝。受限管理员只能看到其可辨认的委派和数量；已撤销的记录不可重复收回，用户取消不产生变更。027 的已验场景覆盖管理委派撤销后旧开户表单失权；本轮为薪酬管理的静态原型复核，未重跑业务提交。下一轮为 **14a 反查版本引用及计数**。[管理职责列表](../../specs/x03/prototype/033-access-management/pages/13b-mandate-list.png) · [收回确认](../../specs/x03/prototype/033-access-management/pages/13b-revoke-mandate.png) · [027 验证记录](../../verification/027-main-00064-convergence.md)

<a id="review-14a"></a>

**14a　从一个版本查回使用者和授权记录。** 管理员从「设置 → 安全管理 → 角色」打开字段策略「调薪所需字段 · V1」，进入「版本引用」。原图 14 已分列账号、业务授予和管理职责，却只画出了影响内的三行。管理员难以据此判断一份已撤销的授予是否仍影响该版本，也看不到换一名管理员时明细和计数会如何变化。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=14a)

本轮在本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 许可权与角色 → 角色」打开 HR Administrator，进入「角色查询」，实际点击「角色的用户 ID」。页面说明此查询含静态和动态成员；新窗口打开 PT_SEC_ROLE_USERS「分配给角色的用户」，列有 1–54/54。逐行核对为 54 个不同的用户 ID，结果只有用户 ID 一列，无法由此区分每行的分配来源或判定薪酬办理权。「角色的许可权列表」和「角色的页面访问权」另有查询入口。只读查询后已登出，本机私有目录 14a 留存入口和实际结果两组截图及页面文字。[本机 PeopleSoft 角色查询入口](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL)

原型采用从定义反查使用者的入口。X03 按所选版本列出管理员可见的引用，分别回答多少账号受影响、多少份业务授权正在或将要生效、多少份有效委派允许管理员向别人授权。图中小王的本职已生效，另一份代理从 12 月 5 日开始，账号只计一次。林岚可按委派授出计划 A 的调薪职责，她本人办理调薪仍须另有业务授权。小陈的业务授予已撤销，可以查回原份。这样共见四条明细，影响为两个账号、两份业务授予、一份管理职责。待生效代理为本轮独立样例。已结束的管理委派在对应账号的管理职责及历史中查回。[版本引用读取及可见计数](../../../internal/contexts/access/infra/postgres/management_references.go) · [028 管理页面](../../specs/x03/028-local-account-and-authorization.md)

两张图均已按 1440×900 打开核对。同一时刻，另一名可打开该版本且仅可辨认林岚这份委派的管理员，只见一个账号、零份业务授予、一份管理职责，列表一条；没有越界账号身份或全局总数。若本人的可见引用为空，页面只能报告「没有可见引用」。打开小王的本职或代理应定位所选原份，打开林岚应定位对应委派，返回时回到原版本和原行。029 的部门职责已有同一账号两行引用、按原行返回的用例。本轮通过静态图稿复查；薪酬数据为模拟样例。下一轮为 **14b 停用、影响核对、越界及引用变化**。[版本引用图](../../specs/x03/prototype/033-access-management/pages/14a-version-references.png) · [受限查看图](../../specs/x03/prototype/033-access-management/pages/14a-restricted-references.png) · [引用明细定位](../../../apps/web/src/features/access/GrantWorkspace.tsx) · [返回原行用例](../../../tests/e2e/access-management.spec.ts)

<a id="review-14b"></a>

**14b　停用一版权限定义前，逐份核对影响。** 管理员从「设置 → 安全管理 → 角色」打开「调薪所需字段 · V1」的停用表单。图 14 总览列出了可以停用和管理范围不足两种可能，但收到“引用已变化”后，管理员无法从原图判断本次是否已生效、哪里有变化、下一次确认将影响谁。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=14b)

本轮在本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 许可权与角色 → 许可权列表」打开 HCCPCO1500（Administer eProfile），在「许可权列表查询」实际运行两个查询。PT_SEC_PLIST_ROLES 列出 21 个角色，含 HR Administrator 和 HR Administrator CHN。PT_SEC_PLIST_USERS 显示共 462 条用户结果，首页为第 1–100 条。返回上层菜单后另进「删除许可权列表」，实页显示同一列表编号及「删除许可权列表」按钮。停在按钮前并登出。由此采纳从共享定义分别反查角色和账号的做法；本轮没有试删，不能据此判定 PeopleSoft 提交后的检查、保留历史或并发处理方式。三处实页及查询文字留在本机私有目录 14b。[本机许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL) · [本机删除许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.PURGE_PERMLIST.GBL)

确认图沿用 14a 的三份受影响记录。小王的本职现可办理、另一份代理尚待开始；林岚的管理委派允许她给别人授予调薪权。停用成功后，三份记录均失去凭 V1 办理或授权的效力。小陈已撤销的历史授予不进入确认清单。已完成的核定和授权原记录可按现权查回，另有完整有效权限者仍可凭另一份处理。取消则返回该版本，状态仍为可用。具有该版本管理资格的管理员还须能处理所有受影响引用。图中受限管理员只能管理林岚这一份，表中仅出现林岚，计数也只覆盖她的有效委派，「停用此版本」不可提交。[028 生效与收回](../../specs/x03/028-local-account-and-authorization.md#x03-br-005) · [停用时的管理资格和引用核对](../../../internal/contexts/access/infra/postgres/management_policies.go)

引用变化图用两个会话走读。甲核对时是两个账号、两份业务授予、一份委派。乙随后给小周新增一份引用 V1 的本职。甲按旧页面提交会遭拒，版本仍可用。重新读取后的清单含三个账号、三份业务授予、一份委派；甲须按新清单再次决定。若乙新增的是甲范围外的授权，甲只能看到当前可见内容并停止办理。即使份数相同，撤掉一份再以另一份替代也须重新核对。该判断根据停用事务核验的实际授予身份、修订和状态，以及有效管理委派身份得出。图中逐行列出停用后果并点明新加入的小周，属本轮图稿设计；现行管理页已有冲突后重新读取与再次提交的处理。[版本影响计算](../../../internal/contexts/access/infra/postgres/management_references.go) · [管理页冲突处理](../../../apps/web/src/features/access/SecurityManagement.tsx) · [029 集成用例](../../../internal/bootstrap/access_management_integration_test.go)

三张 1440×900 图均已打开复查，核对了逐份影响、两次提交之间的新增记录、越界信息裁剪和取消。029 的部门职责用例已有新增引用后旧提交被拒、重新核对后可停用的验证；本轮薪酬情境为静态原型走读。下一轮为 **15 管理变更日志、原值新值及原提交定位**。[停用确认](../../specs/x03/prototype/033-access-management/pages/14b-disable-confirm.png) · [引用变化](../../specs/x03/prototype/033-access-management/pages/14b-disable-changed.png) · [受限管理员所见](../../specs/x03/prototype/033-access-management/pages/14b-disable-restricted.png) · [029 验证范围](../../verification/029-grant-management-experience.md)

<a id="review-15"></a>

**15　管理变更日志、原值新值及原提交定位。** 安全管理员从「设置 → 安全管理 → 授权 → 小王 → 变更日志」复查一份限时代理。原图把操作者、动作和日期并列为可同时应用的条件，并在来源明细里画了通用的回执查回按钮。现行页面一次应用一个列条件，每条日志可以核对来源，结果未知的原办理人另有原提交查回入口。本轮已重画原图，补上同一页的换版和筛选状态。[028 管理页面](../../specs/x03/028-local-account-and-authorization.md) · [日志页](../../../apps/web/src/features/access/SecurityHistory.tsx)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=15)

实际打开本地 PeopleSoft HR91 的「PeopleTools → 安全性 → 许可权与角色 → 角色 → 审核」，HR Administrator 的上次更新用户为 PPLSOFT，时间为 2005/11/29 10:06:15；HR Administrator CHN 同为 PPLSOFT，时间为 2009/08/11 02:24:00。另从「PeopleTools → 安全性 → 用户概要 → 用户概要 → 审核」打开 HCRCHN，上次更新为 PPLSOFT，2011/07/12 22:31:26。以上时刻照录实页。三页均从所选对象展示更新者和时间，所见页没有逐笔列表、前后值或原提交编号。此观察限于这两个组件的审核页，其他审计配置与报表另计。本机私有目录 15 留存三页截图与文字，查看后已登出。[本机角色](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL)

X03 沿用在所选对象上找变更人的方式。图中 lin.sec 于北京时间 2026-12-02 00:15:00 为小王的代理采用新版。角色和调薪字段策略均从 V1 变为 V2，责任范围仍是运营部含下级、计划 A。原始时刻为 2026-12-01T16:15:00.000Z，用北京时间日期 12 月 2 日可以查到。12 月 3 日 10:15:00 撤销该代理，原值引用已采用的 V2，新值为已撤销，事由为「代理工作已交还」。两次办理的事件和提交编号各不相同，授予编号均为 a38d0214-72b9-4c42-8907-71e21ccbf220。「查看这份授予」按此编号打开原代理，返回时恢复原日志的筛选、页码及原行。小王同名的本职记录有自己的编号。两张日志图是从 12a 换版之后继续办理的模拟时间线；12b 则演示直接撤销 V1 的另一种选择。[换版日志](../../specs/x03/prototype/033-access-management/pages/15-adopt-history.png) · [撤销日志](../../specs/x03/prototype/033-access-management/15-change-log.png) · [按原提交取修订及其前一版](../../../internal/contexts/access/infra/postgres/management_references.go)

筛选按当前可见的全部事件先查再分页。可选操作者包含、记录处理等于，或记录时间按北京时间日期等于。应用新列条件替换旧条件，取消保留原查询，清除条件后应用可回看全部可见操作。查无匹配提示「没有符合条件的变更日志」；当前无可见历史时提示「暂无可见变更日志」。账号、角色及授权的日志各按本对象展示，账号凭据重置仅显示办理事实与来源，版本发布定位准确版本，管理委派行返回「这份职责」。原值、新值按当前管理资格分别裁剪。原办理人遇到断连且结果未知时，可用「查回本次提交」按原提交编号并依当前权限取结果，查回独立于日志分页。看到一条获准查看的日志，不会因此获得别人的回执。[列筛选图](../../specs/x03/prototype/033-access-management/pages/15-log-filter.png) · [共用列筛选](../../../apps/web/src/shared/dated/ColumnFilter.tsx) · [回执查回](../../../internal/contexts/access/infra/postgres/management_commands.go)

三张 1440×900 图片已重开核对。走读覆盖北京日期跨 UTC 日期、先换版再撤销、同名本职与代理、条件替换及取消、三个编号各自的用途以及原行返回。029 的部门案例已有日志筛选、定位原授予、跨页查回的验证，本轮验证范围为静态薪酬图稿。下一轮为 **16 已有定向查询的人员与任职选择**。[日志返回原行用例](../../../tests/e2e/access-management.spec.ts) · [029 验证范围](../../verification/029-grant-management-experience.md)

<a id="review-15b"></a>

**15b　账号变更日志。** 安全管理员从「设置 → 安全管理 → 账号」选定一个账号，打开「变更日志」，需要判断谁在何时办理了哪项变更、管理归属从哪里移到哪里、凭据重置是否办成。此前图 15 展示的是一份授予的换版和撤销。15b 为账号单独补图，沿用这个账号的详情、列筛选和返回目录的路径。[028 账号与历史](../../specs/x03/028-local-account-and-authorization.md#x03-br-007)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=15b)

在本机 PeopleSoft HR91，沿「PeopleTools → 安全性 → 用户概要 → 用户概要 → 审核」核对一份专用锁定账号。初次建档、修改描述、修改语言后，审核页的上次更新时刻依次为 20:06:18、20:06:50、20:07:26（均为 2026-12-01 实页显示），更新用户均为 PS。退出该详情并重新搜索，页面显示最后一次更新者和时刻。这一页没有逐笔清单或前后值。验证后从「删除用户概要」清理了样例，重新搜索同一用户 ID 返回「未找到匹配值」。本机私有记录 15b 保留三次审核页、重开页和清理前后的查询结果。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [Oracle PeopleTools 8.52 用户概要审核页](https://docs.oracle.com/cd/E28461_01/psft/acrobat/pt852tsec-b0212.pdf#page=127)

在 X03 固定 4627 的「账号 → 变更日志」分别打开两个账号。一份只见开户，另一份可逐笔查到开户及其后停用。另在本轮临时实例，管理员为模拟账号陈安（chen.an）依次开户、从华东移交华南、停用、启用及重置凭据。原账号下返回五笔不同的事件和提交编号，停用、启用各有当时的前后状态。按「记录处理＝重置凭据」筛到一笔，展开来源可查原始时刻，网页和日志接口均未返回凭据值。改用无匹配操作者，结果为零；返回账号目录后恢复原查询和陈安这一行。[X03 账号日志](../../../apps/web/src/features/access/SecurityHistory.tsx) · [事件与归属的读取](../../../internal/contexts/access/infra/postgres/management_reads.go)

用只管华南账号的管理员重新登录，搜索陈安并筛出同一笔归属变更。网页与接口只呈现华南一侧。原界面的「—」容易被读成原来没有归属，图稿在移交记录中改用「未展示」；开户无原值仍用「—」。凭据重置原先显示「无可展示的字段变化」，图稿改为「凭据已重置」。来源明细首先显示可辨认的账号，再保留事件编号、提交编号、原始时刻和账号标识。三张 1440×900 静态图已逐张重开，核对了五笔记录、重置筛选和受限管理员的反例。这三处表达进入原型，产品及 HR 看图验收另行登记。下一轮单独复核 **15c 角色版本变更日志**。[完整办理记录](../../specs/x03/prototype/033-access-management/pages/15b-account-history.png) · [重置来源](../../specs/x03/prototype/033-access-management/pages/15b-account-reset.png) · [按现权查看移交](../../specs/x03/prototype/033-access-management/pages/15b-account-owner.png)

<a id="review-15c"></a>

**15c　所选角色版本的变更日志。** 安全管理员从「设置 → 安全管理 → 角色」检索角色名称，按「版本类型＝角色」选定一版，打开「变更日志」。管理员需要能追问同名两版中的哪一版停用了、是谁办的，以及另一版现在是否可用。图 15、15b 的来源分别指向授予和账号，本轮为角色版本补图。[028 版本与日志合同](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=15c)

本机 PeopleSoft HR91 的入口是「PeopleTools → 安全性 → 许可权与角色 → 角色 → 审核」。确认专用角色 Z033_R15C 查无匹配后建立，随后分别修改描述、详细描述。三次保存后，审核页显示的更新者均为 PS，时刻依次为 2026-12-01 的 20:29:58、20:30:40、20:32:02。重新搜索并打开后，页上仍是最后一次更新者和时刻。Oracle 将更详细的安全表变更追查另列为数据库级审计。X03 沿用从所选对象查看办理人的入口，并按本项目的版本合同保留逐笔操作。测试角色已从「删除角色」清理并重新查询无匹配。[本机角色维护页](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [Oracle PeopleTools 8.52 角色审核页](https://docs.oracle.com/cd/E28461_01/psft/acrobat/pt852tsec-b0212.pdf#page=102)

固定 4627 的「T04 甲部门名录 · V1」在原版本下能查到新建角色的记录。另在隔离实例，用 admin 建立「部门资料查阅」V1，新增 V2 时加入查看部门历史的动作，再由 lin.shen 停用 V1。三笔在列表上均显示北京时间 20:29:34。V1 的两行是「新建角色」和「停用版本」，停用的前后状态为「可用 → 已停用」。V2 的一行是「新增版本」，V2 状态仍为可用。逐笔核对了原始时刻、事件编号、提交编号和办理版本。按操作者、北京时间日期及操作分别筛选，再返回目录，名称、类型和所选版本行均能恢复。[按版本读取事件](../../../internal/contexts/access/infra/postgres/management_reads.go) · [日志筛选和分页](../../../internal/contexts/access/infra/postgres/management_workspace.go)

在 V2 只筛「停用版本」得到零笔。原页提示「没有符合条件的变更日志」，首次点击弹窗的「清除条件」仅清空草稿，点击「应用」后才重新看到 V2 的新增记录。图稿将空结果写为「V2 暂无可见的停用记录」，旁边放「清除日志筛选」。有记录时，展开的来源先显示角色名称和办理版本，再保留事件、提交、原始时刻与版本标识。这两处是静态设计调整。[现行日志](../../../apps/web/src/features/access/SecurityHistory.tsx) · [现行筛选弹窗](../../../apps/web/src/shared/dated/ColumnFilter.tsx)

另用只获委派角色管理资格的账号打开 V2 的来源明细。收回其最后一份资格后，在原会话刷新，角色名称、日志和原提交均从页面清除，接口返回 403。原管理员仍能查到同一笔提交。三张 1440×900 图稿已逐张重开核对。现行页面另外以 1280×900 浏览器的原生 200% 缩放实测，从日志页签用 Tab 到达停用记录的「来源明细」，Enter 可展开和收起，原提交编号完整可读。下一轮单独复核 **授权详情中受保护账号的管理资格**。[V1 的建立与停用](../../specs/x03/prototype/033-access-management/pages/15c-role-v1-history.png) · [V2 的新增](../../specs/x03/prototype/033-access-management/pages/15c-role-v2-history.png) · [V2 筛选停用时的结果](../../specs/x03/prototype/033-access-management/pages/15c-role-v2-filter.png)

<a id="review-16"></a>

**16　既有定向查询的人员与任期选择。** 管理员从「设置 → 安全管理 → 授权 → 经办账号 → 业务授予」办理 030 已交付的查询职责。原图中的主岗和兼岗分属不同部门，开始日期也不同，即使忽略雇用记录也能选出目标；人员名录、目标失效和再聘又都挤在图底的一段话里。本轮改用同部门、同日起任的样例，另附三种表单状态。031 日常工资办理沿用可复用职责及组织、人群、计划范围，图 16 的单一目标只用于 030 定向查询。[028 第 6 节](../../specs/x03/028-local-account-and-authorization.md#6-指定人员与指定任期的查询职责) · [032 跨模块职责与范围](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=16)

本轮打开本机 PeopleSoft HR91「职务数据 → 查找现有值」，搜索条件中「员工 ID」与「员工记录」分别输入。按演示员工 K0HU10 搜索，结果 1–2/2，同一姓名和员工 ID 下有员工记录 0、1。分别打开两行的「工作地点」，部门都是 14000，生效日期均为 2003/01/01；职务指示分别为「主要职务」「次要职务」。用的是每份记录实际选中的值。首次读取记录 0 时页面尚在搜索结果，重新进入并等到职务指示出现，才记录上述值。确认两行之后已登出。本轮借鉴所见的员工和记录两级定位；PeopleSoft 的页面生效日不能当作 X03 任期起点，这对样例也未验证 PeopleSoft 的工资授权或再聘继承。私有研究目录 16 留有两行搜索结果和两份工作地点截图。[本机 PeopleSoft 职务数据](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.JOB_DATA.GBL)

主图让管理员把限时工资查询授予小王；下方被查询的是陈禾 P0008。两份任期同属运营部、同日开始，实际选择 1 号兼岗。本份可读个人额，可写字段为无，代理到期时刻在右侧独立列出。授予管理员只见辨认目标所需资料。名录附图以两个同名员工展示人员现号；该职责只授姓名和编号。要从名录进入一份兼岗并查询工资，还须能识别人员、定位和查看这份任职，且有覆盖同一任期的工资读权。查核定历史另需相应动作和字段。仅凭工资读权不能首次定薪或调薪。[兼岗选择](../../specs/x03/prototype/033-access-management/16-directed-read.png) · [同名人员选择](../../specs/x03/prototype/033-access-management/pages/16-directory-person.png) · [030 分段验证](../../verification/030-assignment-base-pay-access.md)

管理员先选中兼岗，另一会话在保存前将该兼岗调出运营部。重新核权后本次未授出，原目标清空，仍可管理的 0 号主岗也保持未选。经办账号、可用的角色和策略、代理来源及到期时间保留，管理员可以重新选择或取消。若本人已失去对小王的管理权，关闭表单；只变更了目标资料而仍在范围时，也须重新选取最新资料。搜索和翻页都会清除旧选择；每页最多 20 项，仅统计当前可授候选。主图采用并列字段供 HR 比对，现行控件以选择框逐行呈现这些识别项。[失效后重新选择](../../specs/x03/prototype/033-access-management/pages/16-reselect-term.png) · [候选选择与分页](../../../apps/web/src/features/access/QueryTargetPicker.tsx) · [服务端候选与提交复核](../../../internal/contexts/access/infra/postgres/management_query_targets.go)

再聘附图使用另一位模拟员工许宁 P0216。管理员有权查看该雇主下的两段任期，两段都用 0 号主岗。旧任期的最后适用日是 2026-09-30，再聘任期自 2026-11-01 开始；原任期的定向授权只覆盖原段。要授予新任期的定向职务查询须选择新行。常规 HR 职责仍按新任期是否命中责任范围判断。若管理员只有部门范围，已经结束且没有今日部门的任期不会因原属该部门而进入候选。[再聘任期选择](../../specs/x03/prototype/033-access-management/pages/16-rehire-term.png) · [任期、今日部门和最后适用日](../../../internal/contexts/staffing/infra/postgres/query_terms.go) · [032 再聘验收口径](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-014)

四张 1440×900 图均已打开复查，核对了有权候选、唯一选择、必选目标清空、只读字段及两种期限。030 已有浏览器上的目标变化重选及 Go/数据库层的再聘验证，本轮为静态图稿复查。下一轮为 **17a 未保存表单的取消与返回**。[030 对应验证记录](../../verification/030-assignment-base-pay-access.md) · [管理表单浏览器用例](../../../tests/e2e/access-management.spec.ts)

<a id="review-17a"></a>

**17a　尚未提交的表单，取消后回到哪里。** 管理员在「设置 → 安全管理 → 授权 → 小王 → 业务授予」找到同名调薪职责的本职和代理，选中代理行的「撤销此份授予」。图 17 总览仅以文字说明放弃后回到原处，难以从图上判断是丢掉拟办的撤销，还是原来的业务授权已经结束。本轮把同一份草稿和退出后的原行画出来。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=17a)

本轮打开本地 PeopleSoft HR91「PeopleTools → 安全性 → 许可权与角色 → 角色 → 一般」。在 HR Administrator CHN 的描述中输入临时文字并点「返回到搜索」，界面弹出「保存警告」，给出 OK 和 Cancel。实点 OK 后仍在同一角色页面，刚输入的文字保留，仍有单独的保存按钮。再次返回搜索并在警告中选 Cancel，页面回到带有原角色名称条件的搜索结果，行内描述为「人力资源管理员 (中国)」。重开确认原描述相同，再从未经编辑的页面返回搜索，这次直接返回。本次没有提交角色变更；本机私有目录 17a 成对留存原角色、警告、两种选择的结果、重开角色及未编辑时返回的截图和字段记录。[本机 PeopleSoft 角色](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL)

X03 用动作名称表达两个去向。假设管理员已在小王的代理撤销表单填写「代理工作已交还」。选择「继续编辑」，回到原授予编号 a38d0214-72b9-4c42-8907-71e21ccbf220 的表单，已填事由仍在。选择「放弃修改」，清除本次撤销草稿，回到小王原有的「基本工资调薪」查询和页次，键盘焦点回到限时代理那一行的「撤销此份授予」。两份授权均仍显示生效中，没有这次撤销的变更记录。若仅打开撤销表单、尚未编辑，点取消可直接返回。此样例假设两份授权仍在有效期且管理员有权处理；换页离开时放弃只执行原先选定的导航。共享组件现有标题及按钮沿用，正文点明丢弃的是本次撤销草稿，为本轮图稿调整。[离开草稿提示](../../specs/x03/prototype/033-access-management/pages/17a-unsaved-dialog.png) · [继续编辑的表单](../../specs/x03/prototype/033-access-management/pages/12b-revoke-grant.png) · [放弃后原行](../../specs/x03/prototype/033-access-management/pages/17a-return-to-grant.png) · [共享离开处理](../../../apps/web/src/shared/dated/useDraftExit.ts) · [对话框](../../../packages/ui/src/components/Feedback.tsx)

两张新图均已按 1440×900 打开复查，并与 12b 的原表单对照了授予编号、来源、截止时间、办理事由和返回按钮的焦点。029 已有部门业务授予撤销表单直接取消并回到原按钮的浏览器验证；另有填写开户草稿后放弃的用例。本轮验收的是薪酬静态图稿，未在 X03 实际提交薪酬权限变更。下一轮单独复核 **17b 版本或候选变化时的表单处理**。[管理表单实现](../../../apps/web/src/features/access/SecurityManagement.tsx) · [管理页浏览器用例](../../../tests/e2e/access-management.spec.ts) · [029 验证范围](../../verification/029-grant-management-experience.md)

<a id="review-17b"></a>

**17b　授权表单打开后，范围或任期资料变了。** 图 17 总览写了需要重选，管理员还需要知道哪一项失效、哪些填写仍然保留，以及这次到底有没有授出权限。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=17b)

实际登录本机 PeopleSoft HR91，进入「PeopleTools → 安全性 → 许可权与角色 → 角色」，打开 Security Administrator 的「角色授权」。上下两栏原本都为空。在上栏「可由此角色授权的角色」输入虚构名称，按 Tab 离开，系统标记原字段并提示通过查找选择有效值（消息 15,11）。打开该字段的查找，沿用原输入，显示「未找到匹配值」。改搜 Compensation Administrator 并选回，错误标记消失，下栏「可授权此角色的角色」仍为空。另开页面重查同一角色，两个栏位都为空。实查仅操作草稿，本机私有目录 17b 留存原页、错误、查找、更正和重开结果。本轮借鉴其在原字段纠错的做法。授权打开后发生的版本变化及提交时的复核，依据 X03 合同判断。[本机 PeopleSoft 角色授权](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL)

主图给小王办理限时调薪代理。假设管理员另外选取的「运营部调薪范围 · V1」在保存前停用，原角色和字段版本仍可授。页面提示「本次授权未保存」，把范围留空，保留账号、职责、字段、代理来源和原到期时刻。管理员可查看当前可授的范围，自行选定「运营部调薪范围 · V2」，核对它只覆盖运营部本部门的任职及月薪计划 A。仅发布 V2 而 V1 仍可用时，原选择继续有效。附图中重新选好范围已是 10:02，原到期时间为 10:00，仍不能授出。管理员可以结束本次办理，也可以按实际代理安排明确填写仍在委派上限内的新到期时间后再保存。[版本重选](../../specs/x03/prototype/033-access-management/pages/17b-reselect-version.png) · [代理到期](../../specs/x03/prototype/033-access-management/pages/17b-expired-deadline.png) · [管理表单的版本重查](../../../apps/web/src/features/access/SecurityManagement.tsx) · [保存时核验版本、期限与管理委派](../../../internal/contexts/access/infra/postgres/management_policies.go)

另图取 030 已有的指定任期查询。假设陈禾的 1 号兼岗由运营部调到客户服务部，仍在管理员负责的雇主内。按旧资料保存被拒后，页面用当前资料列出 0 号主岗和 1 号兼岗，两行均未选。管理员按雇用记录、主兼岗、部门和任期重新辨认；若调动后已超出管理范围，候选中只列仍可授的任期，见图 16。日常工资职责继续由组织、人群及计划范围决定覆盖的任职。030 原验证已记录姓名更正导致旧选择被拒并重新选择成功，以及兼岗调出部门范围后不可授予。本轮用同一雇主内调动说明仍可选择时的页面处理，三张静态图已按 1440×900 核对原值、时刻、当前候选及未选状态。下一轮单独复核 **17c 提交后断连，按原提交编号查回办理结果**。[任期资料更新](../../specs/x03/prototype/033-access-management/pages/17b-changed-target.png) · [图 16 超出范围](../../specs/x03/prototype/033-access-management/pages/16-reselect-term.png) · [030 原验证](../../verification/030-assignment-base-pay-access.md)

<a id="review-17c"></a>

**17c　点击撤销后断连，怎样知道代理收回了没有。** 管理员 lin.sec 从「设置 → 安全管理 → 授权 → 小王 → 业务授予」撤销一份限时代理。小王还有同名调薪本职。图 17 总览有原提交号与查回按钮，还需画出回到哪一份、何时可以重新办理，以及尚无答复时应该看到什么。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=17c)

在本机 PeopleSoft HR91 实际打开「PeopleTools → 安全性 → 许可权与角色 → 角色 → Security Administrator → 审核」，页面显示上次更新者 PPLSOFT 和 2001/11/04 15:09:28。该审核页未提供一次在线保存的提交编号。另开「PeopleTools → 进程调度器 → 进程监视器」。保留用户 PS，取消「刷新时保存」，将最近一天改为全部，看到六条历史。实例 937 和 940 均名为 PSXP_DIRCLN。将实例起止都填 940，再刷新只剩一行；打开「详细信息」，核对到运行状态「成功」、分配状态「已发布」、结束时间 2025/12/31 11:08:33 PST。原页和检索过程留在本机私有目录 17c。可借鉴的操作是用具体编号找回同名事项中的某一次。进程监视器展示后台运行，在线授权保存的断连结果仍按 X03 合同判断。本轮只读取已有记录。[本机角色审核](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [本机进程监视器](http://hzg/psp/ps/EMPLOYEE/HRMS/c/PROCESSMONITOR.PROCESSMONITOR.GBL)

主图与图 15 共用一份代理、同一次拟撤销和提交编号 20261203-02f1-421a-9100-000000000027。借助系统保留的编号，原办理人无需手工输入或翻日志。遇到断连，先自动按原号查一次；若仍取不到结果，主图保留「查回本次提交」，把刚才填写的内容标作「本次拟撤销的授予」。此时只能确认提交过，不能判断代理状态，也不另起一次撤销。主图取仍在原表单且仍有管理权的状态。重新打开时，本地保留实例、办理人和原提交编号，敏感内容须按当前权限重新读取。已有明确的输入错误或业务拒绝直接回到相应提示，处理版本变化见 17b。[待查回原型](../../specs/x03/prototype/033-access-management/pages/17c-pending.png) · [原提交身份与自动查回](../../../apps/web/src/shared/dated/submission.ts) · [原办理人及手工查回入口](../../../apps/web/src/features/readiness/useRuleSubmission.ts)

两张结果图是同一待确认页面的两种可能结局。若原撤销已经保存，以原办理时间 2026-12-03 10:15:00 定位小王的代理，可打开「查看该份变更」，同名本职仍生效。若服务端确认原号尚未办理，会在同一管理写入锁内结清该号，迟到的原撤销不能再生效。页面此时才提示「原提交未办理」；管理员核对当前仍生效的代理后，可自行决定是否重新办理。两个样例均假设除本次提交外没有其他人改动这两份授予。查回本身遇到断连时仍保留原号；查回时已失去该份管理权限则按现权限制结果，不能据此认定原撤销失败。原结果按办理人及当前权限查回，独立于当前页或日志排序。[已办理原型](../../specs/x03/prototype/033-access-management/pages/17c-accepted.png) · [未办理原型](../../specs/x03/prototype/033-access-management/pages/17c-not-applied.png) · [保存、原结果与未办理结论](../../../internal/contexts/access/infra/postgres/management_commands.go) · [所办授予的定位](../../../apps/web/src/features/access/SecurityManagement.tsx)

三张 1440×900 原型已重开，分别核对原提交编号、代理与本职的授予编号、当次办理时间和重新办理入口。027 的已有实测覆盖开户保存后丢失响应并按原号找回唯一账号，另有未办理结清后迟到命令被拒的实库用例；029 核过原授予在第 2 页仍能按提交号查回。本轮验收的是调薪代理的静态图稿。下一轮为 **17d 管理权限收回后，清除哪些内容，返回哪里**。[027 实测范围](../../verification/027-t04-access-management.md) · [开户丢失响应的浏览器用例](../../../tests/e2e/access-management.spec.ts) · [原号结清与跨页的实库用例](../../../internal/bootstrap/access_management_integration_test.go) · [029 查回范围](../../verification/029-grant-management-experience.md)

<a id="review-17d"></a>

**17d　管理员失去办理权，关闭旧表单后还能去哪。** 管理员 lin.sec 从「设置 → 安全管理 → 授权」搜索 wang，筛选华东业务单元，打开小王的业务授予表单。图 17 总览把「返回授权目录」画成一个固定去向。本轮按保存已被明确拒绝、重新读取得到当前权限来画。页面提示收回的是管理员的办理职责。小王此前已经取得的调薪权限沿原记录判断，这次失败的授予不会改变它。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=17d)

在本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 用户概要」分别打开「用户概要」和「分布式用户概要」，以同一登录身份查看 HCRCHN。普通概要的「角色」与分布式概要的「用户角色」首页均显示 19 项中的前 10 项，首行角色名称均为 Compensation Administrator。普通页首行有「查看定义」，分布式页同一行保留角色名称和「发送控制」，没有查看定义入口。另打开「分布式用户设置」，看到当前搜索记录为 PSOPRDEFN_SRCH。以上观察能支持分别决定能找到谁、进入后有什么操作；本次没有改变这套搜索配置或角色。另在普通概要标签页登出，随后刷新仍打开的分布式概要，原标签页变成登录页，原账号及角色行都消失。这项实测只验证整个登录会话结束后的重新访问。此次未在 PeopleSoft 撤销正在使用的管理委派。[本机普通用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [本机分布式用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT_DIST.GBL) · [本机分布式用户设置](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.DIST_USER_SRCH_REC.GBL)

**小王还在可管范围。** 假设 lin.sec 的业务授权职责全部收回，仍可在华东委派管理职责。关闭旧业务授予表单，清除已选角色、范围、任期候选、办理事由和保存入口。返回授权目录后保留仍可用的搜索条件、页次和小王原行的键盘焦点。目录显示两个可见账号，整列生效业务授予数收起。重新打开小王，默认进入获准的「管理职责」，并可看按现权裁剪的变更日志。图中「暂无可见管理职责」只说明该栏目当前可见的内容。若原标签页显式请求已经失权的「业务授予」，服务端拒绝旧栏目，重开按当前可用栏目读取。[返回原行](../../specs/x03/prototype/033-access-management/pages/17d-visible-account.png) · [重开后的栏目](../../specs/x03/prototype/033-access-management/pages/17d-mandates-only.png) · [栏目准入及可见授予数](../../../internal/contexts/access/infra/postgres/management_workspace.go)

**小王的账号移出管理范围。** 此独立样例中 lin.sec 仍负责华东业务授权。保留原查询，按现权重新取得列表，只剩王琳 wang.hr02。小王的名字、详情、业务授予、数量和新归属都不得从旧表单带回。键盘焦点落在目录标题，不能把王琳当作原行自动打开。王琳行内的 0 仅表示其当前可见的生效授予数。若最后一项安全管理职责也已收回，撤下账号、角色和授权入口。第四张图假设 lin.sec 另有部门查询权，故仍可前往部门。会话本身失效时走登录流程。[原账号超出范围](../../specs/x03/prototype/033-access-management/pages/17d-account-out-of-scope.png) · [安全管理职责全部收回](../../specs/x03/prototype/033-access-management/pages/17d-no-security-access.png) · [按职责显示入口](../../../apps/web/src/features/access/management.ts)

若仅有定向查询的候选任期发生变化且管理员仍可为小王授权，按 17b 留在表单重选。若明确失去对账号的办理权，在下一次打开、刷新或提交得到服务端结果时清除失权草稿；开户或重置时已输入的口令也要清除。断连且结果未知的提交按 17c 查回。已完成的授权及其历史继续按当前管理资格读取。027 有两会话撤回开户职责后，旧表单和口令框消失、目标账号数为零的验证。029 记录了仅有委派权的管理员默认进入管理职责、不能读取业务授予及其数量的结果。本轮核对了四张 1440×900 静态图上的提示、行身份、数量、栏目和返回目标。跨目录反馈、焦点和「前往部门」是本轮图稿的设计，实际产品验证另计。下一轮为 **18 同一职责覆盖哪些任职，调动和再聘后怎样判断**。[旧表单处理](../../../apps/web/src/features/access/SecurityManagement.tsx) · [027 撤权验证](../../verification/027-t04-access-management.md) · [029 可见栏目与数量](../../verification/029-grant-management-experience.md) · [028 办理反馈](../../specs/x03/028-local-account-and-authorization.md#x03-ac-008)

<a id="review-23a"></a>

**23a　查看一个账号为什么有安全管理权，哪些职责可以收回。** 从固定验收环境的「设置 → 安全管理 → 授权」搜索并打开内置管理员。在「管理职责」页，账号摘要显示「全部安全管理权限 · 长期」，下面却写着「暂无可见管理职责」。读者难以区分所持资格与委派记录。随后在独立实例里给顾岚登记客户指定资格。她重新登录后实际拥有六项管理权，原详情仍只显示账号归属和两条委派。内置管理员兼具客户指定资格时，原详情也只写「内置管理员」。返回目录保留原搜索和所选行。[所选账号资料](../../../internal/contexts/access/infra/postgres/management_reads.go) · [现行授权详情](../../../apps/web/src/features/access/SecurityManagement.tsx) · [028 两种资格来源](../../specs/x03/028-local-account-and-authorization.md#x03-br-001)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=23a)

本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 用户概要 → 用户概要 → 角色」逐行显示角色名称、描述、「动态」标记和「查看定义」。在一个新建且锁定的验证账号上，保存两份手工分配的测试角色，两行的「动态」均未选中。选准第一份移除并保存，再从原菜单查回同一账号，只剩第二份。原有账号的角色也按相同栏目呈现。Oracle 对「动态」的定义是通过角色规则取得成员资格。033 借鉴了逐份识别来源、核对保留结果的做法。X03 的内置资格和客户指定资格各按客户实例的开户声明与显式指定记录认定。两个测试角色和锁定账号已删除并分别查回为空。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [Oracle PeopleTools Security Administration，用户概要的角色页](https://docs.oracle.com/cd/E28461_01/psft/acrobat/pt852tsec-b0212.pdf#page=123)

| 同一管理页的四种状态 | 对照实际办理结果后调整的图稿 |
| --- | --- |
| 顾岚仅持普通委派 | 华东的「凭据重置」已收回，「账号管理」仍有效。前者可查明细，后者对有权的管理员保留撤销入口。顾岚重新登录后只余账号管理权。[图 23a 普通委派](../../specs/x03/prototype/033-access-management/pages/23a-ordinary-mandates.png) |
| 顾岚成为客户指定管理员 | 两条原记录和各自状态均保留。在指定前已打开的「撤销管理职责」表单，指定后保存返回 403，原委派仍有效。重开只可看两条明细。原型在账号摘要写明「客户指定管理员」及六项管理权，交接由实例运维办理。实测此时顾岚可见业务授予为零，读取部门资料被拒。[图 23a 客户指定](../../specs/x03/prototype/033-access-management/pages/23a-customer-qualification.png) |
| 内置账号同时接任客户指定管理员 | 同一账号持有两种资格，六项管理权只列一次，普通委派数为零。图中展开权限，列出账号管理、凭据重置、角色管理、策略管理、业务授权、管理职责委派。[图 23a 两种资格](../../specs/x03/prototype/033-access-management/pages/23a-combined-qualifications.png) |
| 内置账号把客户指定资格交给顾岚后 | 查回原账号，只余长期内置资格，六项管理权继续有效。顾岚凭现任客户指定资格获得六项，她早先的两条普通委派均已撤销。空清单改写为「暂无可见的管理职责委派记录」。[图 23a 内置资格](../../specs/x03/prototype/033-access-management/pages/23a-builtin-qualification.png) |

独立实例以同一账号的稳定身份核对浏览器结果、实际权限、委派原记录及库内的显式指定依据。无管理资格的账号访问同一详情被拒，读不到目标及委派。用实际页面在 200% 缩放下通过键盘展开、关闭准确的一条职责明细。四张静态图均按 1440×900 逐张重开，核对资格来源、两条原记录、数量、当前可办动作，并在 640 像素布局复核文字与表格。资格摘要及空清单的新文案属于本轮图稿；产品详情仍缺客户指定资格的展示。本轮通过图稿复查，实例运维的首次引导留到 23b 独立复核。[日常委派的权限判断](../../../internal/contexts/access/infra/postgres/management_policies.go) · [客户指定与交接](../../../internal/contexts/access/infra/postgres/management_recovery.go) · [授权页委派表格](../../../apps/web/src/features/access/GrantWorkspace.tsx)

<a id="review-23b"></a>

**23b　客户首次指定安全管理员时，谁办理，谁取得资格，怎样认回原笔。** 图 23 总览把首次引导、恢复和交接并排呈现。只看首次引导一栏，读者看不到一份完整的申请，也难以判断再提交一次会不会创建第二个管理员。新图按客户部署人员实际使用的 `upgrader -mode access-admin` 绘制。部署身份提供办理资格，运维经办人和事由供留档，目标登录名确定谁取得管理资格。受控终端按实例办理，日常管理员可按现有权限从账号日志查回。[028 受控运维入口](../../specs/x03/028-local-account-and-authorization.md#31-部署侧引导恢复及交接) · [部署入口的实际输入输出](../../../cmd/upgrader/main.go)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=23b)

本机 PeopleSoft HR91 的「PeopleTools → 安全性 → 用户概要 → 用户概要 → 添加一个新值 → 角色」中，给同一个新账号草稿分别选取两种角色。`Security Administrator` 在所选行显示「安全管理员」。`PeopleSoft Administrator` 显示「PeopleSoft 特权管理员」，点击该行「查看定义」得到保留角色不能打开的提示（48,19）。最后只保存普通安全管理员角色，重新从菜单查回测试账号，确认角色为手工分配、账号已锁定、主许可权列表与行安全许可权列表均为空。测试账号已按准确用户 ID 删除并复查为空。这一实页能说明谁被赋予哪个角色。Oracle 也单独说明保留角色的菜单权限及资料访问来源。该实页没有 X03 按客户实例首次指定及留存原回执的办理步骤。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [Oracle PeopleTools 8.52 对特权管理员角色的定义](https://docs.oracle.com/cd/E28461_01/psft/acrobat/pt852tsec-b0212.pdf#page=105)

| 本轮核对 | X03 实际结果和图稿调整 |
| --- | --- |
| 指定已有账号 | 林青已有华东部门名录的本职，一份同范围代理已收回。客户运维用她的登录名办理，保留凭据，将本实例代理天数上限设为 7。首次指定取得她原来的账号标识。原会话结束，她用原凭据重新登录取得六项安全管理权，内置管理员仍有六项。办理前后的两份业务授予编号、版本、状态分别相同。[首次指定输入](../../specs/x03/prototype/033-access-management/pages/23b-existing-account-input.png) · [回执与原授权](../../specs/x03/prototype/033-access-management/pages/23b-appointment-receipt.png) |
| 两人同时申请新账号 | 在另一空实例，用两个独立的部署程序分别为新登录名 `wu.min` 和 `zhang.yu` 提交首次指定。`wu.min` 的申请成功，`zhang.yu` 的申请返回冲突。数据库只有一份客户指定回执，后一账号没有创建。前一账号可登录，有六项管理权，业务授予为零，读取部门资料被拒。成功申请省略了代理天数上限，实例记录沿用 0。[两份申请逐笔对照](../../specs/x03/prototype/033-access-management/pages/23b-competing-requests.png) |
| 重复提交及退回 | 林青按原编号、原内容重试，得到同一目标和原办理时刻。沿用原编号改事由、改用新编号再次首次指定，都只返回 `ACCESS_CONFLICT`。错误实例及新账号缺少初始凭据均返回 `ACCESS_INPUT`，额外账号与指定记录均为零。图中把终端实际返回的代码和事后核实的结果分栏呈现。[退回与原号重试](../../specs/x03/prototype/033-access-management/pages/23b-declined-requests.png) · [指定及回执判断](../../../internal/contexts/access/infra/postgres/management_recovery.go) |

复查把实际输入、原回执、账号日志里的同一提交编号、管理资格和数据库记录逐项核对。第一次通过本地便捷入口同时发起申请，只能确认留下一份指定，未取得两个请求都到达办理程序的证据。在新实例直接同时运行两个正式部署程序，记录到请求处理时段重叠且返回分别为成功和业务冲突。并发图首稿的页脚超出桌面，缩短重复说明后，四张 1440×900 PNG 均已逐张重开，在 640 像素布局另核文字与表格无横向裁切。本轮通过静态图稿复查。PeopleSoft 实页原图、脱敏申请结果及复验记录保存在本机私有研究目录 23b，三个临时 X03 实例已回收。下一轮单独复核 23c 恢复原管理员。[授权管理既有并发验证](../../verification/027-t04-access-management.md) · [实例受控办理合同](../../specs/x03/028-local-account-and-authorization.md#x03-br-001)

<a id="review-23c"></a>

**23c　恢复原管理员后，谁能重新登录，还能办理哪些事。** 原图 23 的恢复栏列出了账号与提交编号，无法从图中判断两个编号各指什么，也看不出恢复后原有职责与已撤代理的结果。四张新图沿用客户实例运维入口。第一张从原指定回执认回账号，第二张核对同一次恢复的回执和该账号的原有职责，第三张补内置管理员的情况，第四张列退回结果。[图 23c 四种状态](#prototype-23c) · [028 实例运维合同](../../specs/x03/028-local-account-and-authorization.md#31-部署侧引导恢复及交接)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=23c)

在本机 PeopleSoft HR91，经「PeopleTools → 安全性 → 用户概要 → 用户概要」打开专用验证账号。在「一般」锁定、解锁和更改密码，每次保存后从菜单重新打开，核对「角色」中仍只有原来手工分配的一项角色。首次解锁时，该角色的许可权列表为空，用正确密码登录仍显示「授权错误」。通过角色的「许可权列表」加入系统提供的 PeopleSoft User（PTPT1000），查回设置后，用同一账号成功进入门户。以此为起点重做一遍，锁定后原密码无法登录，解锁后原密码可登录，改密后旧密码被拒、新密码可登录。三步中原角色、主要许可权列表和行安全许可权列表的取值均保留。PeopleSoft 实验证明的是这个用户概要的登录与角色行为。X03 如何确认受保护管理员、撤销哪些会话，另用自有实例验证。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [Oracle PeopleTools 8.52 用户概要](https://docs.oracle.com/cd/E28461_01/psft/acrobat/pt852tsec-b0212.pdf#page=118)

| X03 运维人员核对的情形 | 独立实例中的实查结果 |
| --- | --- |
| 现任客户指定管理员遗失密码 | 以程悦的原账号标识和登录名办理，提交新凭据，沿用实例的 7 天代理上限。程悦两个原登录均已结束，旧密码被拒，新密码能以原账号登录，仍有六项安全管理权。内置管理员打开的原会话继续可用。 |
| 登录恢复后复核原职责 | 程悦仍可凭本职读取华东服务部的编码和名称。查阅部门变更日志的限期代理在恢复前已撤销，恢复后访问同一部门日志仍返回 403。「授权」中两份授予的编号、版本、状态和修订均与恢复前一致。此前程悦为陆宁开户的原回执、经办人和时间可按原笔查回。 |
| 恢复本实例内置管理员 | 单独停用内置账号后，旧登录和原密码登录当时均已被拒。保持数据库可用，暂时停用该临时实例的业务 API，从部署入口按内置账号原标识恢复，沿用原凭据，并明确将实例代理上限改为 14 天。服务恢复后，内置账号凭原密码取得六项管理权，程悦的原会话仍可用，客户指定资格仍登记在程悦名下。 |
| 身份不符或重复提交 | 程悦的登录名配上另一账号标识、普通账号陆宁、未建的登录名三种申请均只返回 `ACCESS_CONFLICT`。这些申请未新增账号或成功回执，程悦两个原会话仍可用，所填的新上限未生效。合法恢复按原编号和原内容再办，返回同一目标和首次时间，重登后的会话继续可用。沿用原编号改事由则被拒。 |

四张 1440×900 PNG 已逐张打开，对照终端回执、账号变更日志和实际授予核对图中身份、时刻及办理前后结果。在 640 像素布局另核各栏无横向裁切。内置账号图已把 14 天写作每份新代理的上限。本轮图稿复查通过。PeopleSoft 登录页面、正常与拒绝结果、X03 两笔恢复及其数据库核对记录留在本机私有研究目录 23c。已删除 PeopleSoft 测试用户和角色，并从菜单查回两者均无匹配。X03 临时实例已回收。下一轮单独复核 23d「交给接替者」。[恢复回执与原职责](../../specs/x03/prototype/033-access-management/pages/23c-recovered-account-result.png) · [内置账号与现任资格](../../specs/x03/prototype/033-access-management/pages/23c-recover-builtin.png) · [X03 恢复判定](../../../internal/contexts/access/infra/postgres/management_recovery.go)

<a id="review-23d"></a>

**23d　管理员交接时，原任交出什么，谁的委派继续有效。** 图 23 原稿写了「原管理委派结束」。读者无法据此判断，是原任本人持有的委派结束，还是她以前发给同事的委派也会结束。改图选取三人，分别为原任刘妍、接替者何琳、由刘妍委派办理华东账号管理的唐宁。运维经办人周宁独立列示。[图 23d 五种办理状态](#prototype-23d) · [028 交接合同](../../specs/x03/028-local-account-and-authorization.md#31-部署侧引导恢复及交接)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=23d)

在本机 PeopleSoft HR91，通过「PeopleTools → 安全性 → 用户概要 → 用户概要 → 角色」为两个专用账号手工分配同一项验证角色。该角色引用 PeopleSoft User（PTPT1000），能否进入门户可用两个账号分别实际登录核对。两人另各持一项空白角色，作为保留项。每次保存后，重新打开两个用户概要，再从「许可权与角色 → 角色 → 成员」反向查名单。两个概要的「审核」分别显示各自的上次更新人和时刻。[本机用户概要](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.USERMAINT.GBL) · [Oracle PeopleTools 8.52 用户角色页](https://docs.oracle.com/cd/E28461_01/psft/acrobat/pt852tsec-b0212.pdf#page=123)

| PeopleSoft 已保存的操作 | 门户角色成员 | 两个账号分别重新登录 |
| --- | --- | --- |
| 原任持门户角色，接替者只持空白角色 | 只有原任 | 原任进入门户，接替者得到「授权错误」。 |
| 在接替者的概要中增加门户角色 | 原任、接替者 | 两人都能进入门户。 |
| 在原任的概要中移除门户角色并保存 | 只有接替者 | 原任得到「授权错误」，接替者继续进入门户。两人原有的空白角色都保留。 |

此处实查的是普通角色分别授予、收回的操作。X03 另有「同一实例只有一份客户指定资格」的约定，办理人使用客户部署身份一次交接。五张图按这项区别绘制。用独立实例的实际账号、原业务办理、部署回执和数据库核对了以下结果。[X03 交接事务](../../../internal/contexts/access/infra/postgres/management_recovery.go) · [账号变更日志的目标与原提交](../../../internal/contexts/access/infra/postgres/management_reads.go)

| 需要回答的问题 | X03 实际结果 |
| --- | --- |
| 原任还能做什么 | 客户指定资格转给何琳。刘妍原持的一份凭据重置委派同时收回，此前已撤的另一份仍已撤销。她的旧登录失效，用原密码登录后无法进入账号管理。她仍可按本职查回自己建立华东服务部的原记录，办理人、来源版本及时间均与交接前相同。 |
| 接替者取得什么 | 何琳的旧登录也结束。她用自己的原密码重新登录后有六项安全管理权，原持角色管理委派继续生效。华东部门名录仍可查，同一部门的变更日志仍被拒绝。双方业务授予的编号、职责版本、范围、字段、状态和修订与交接前一致。 |
| 原任过去委派给他人的工作 | 唐宁的账号管理委派仍登记由刘妍发出，受领人和原委派编号相同，唐宁的原登录继续可用。后来唐宁依靠这份委派成功为华东经办人周然开户，并从账号变更日志查到本次开户记在自己名下。 |
| 如何查回同一次交接 | 部署终端返回一张以何琳为目标的成功回执。分别打开两人的「账号 → 变更日志 → 来源明细」，刘妍一侧显示「结束原管理资格」，何琳一侧显示「交接管理员」。两个事件编号各异，提交编号、运维经办人和事由相同。原号原样重试返回首次回执，双方重登后的会话仍可用。 |
| 内置账号或新账号能否接续 | 运维先将何琳持有的指定资格交给内置账号，再由该账号交给此前尚未建立的 `shi.yun`。办理时提供新账号初始凭据，并明确将实例代理上限改为每份新代理最长 10 天。新账号成为现任，具备六项管理权、零份个人业务授予，无法读取样例部门详情。内置账号的旧登录结束，重新登录后仍有六项内置管理权。 |
| 哪些申请会退回 | 尚未首次指定、原任标识不符、同一人交给自己，均返回 `ACCESS_CONFLICT`。新账号漏填初始凭据返回 `ACCESS_INPUT`。何琳已接任，再以刘妍为原任提交，无新增账号或回执。已办理的申请沿用原号改事由也被拒绝。 |

首次准备原业务记录时，提交把未授权的可选上级字段也送作空值，返回 403。仅提交建立该部门所需的字段后，刘妍成功建立记录，这一笔作为交接前后的对照。图稿复查另改了两处表述，用实际开户说明唐宁的委派仍有效，并让每次交接都由部署侧的周宁办理。最终五张 1440×900 PNG 已逐张打开，核对实际资料、职责方向、两条事件和一张回执，各图另在 640 像素布局核对无横向裁切。PeopleSoft 两个测试账号、两项专用角色均已删除并查询确认为空，X03 临时实例已回收。原始资料留在本机私有研究目录 23d。本轮通过静态图稿复查，下一轮单独核对 24a「处理目的」。[三人的职责](../../specs/x03/prototype/033-access-management/pages/23d-handover-responsibilities.png) · [双方日志与原业务记录](../../specs/x03/prototype/033-access-management/pages/23d-handover-trace.png)

<a id="review-24a"></a>

**24a　谁能定义员工资料可用于哪些工作。** 原图 24 把处理目的、资料保留和核权写在同一张架构图中。X03 目标合同将「个人信息处理目的」单列，要求说明适用资料的业务目的和处理依据。032 要求各业务域说明具体工作需要哪些用途和字段。原来的图 07、09 示范了引用和选用，本轮补上定义本身的管理页。[X03 目标合同](../../architecture/target/modules/x03.md) · [处理目的释义](../../architecture/target/17-terminology-glossary.md#term-x03-processingpurpose) · [032 分工维度](../../specs/x03/032-cross-module-responsibility-scope-matrix.md)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24a)

**PeopleSoft 实页。** 在本机 HR91 中文界面进入「PeopleTools → 安全性 → 许可权与角色 → 许可权列表 → 查询」。新建一份未分配给任何角色的专用许可权列表，勾选「只允许运行查询」和「运行」，保存后从菜单重查，「运行 Excel」仍未勾选。再勾选 Excel 后点取消，重开仍为空。再次勾选并保存，重查时两种输出均已勾选，「允许创建公共查询」仍为空。同页的「访问组许可权」另列树名称、访问组及可访问标记，样例未配置树或组。可借鉴的是把可做的事、输出方式和可查询的资料分别配置。所查页面没有登记人事资料处理依据的字段。Oracle 将这些设置限定于 PeopleSoft Query，并单列了 Windows 客户端的说明。本轮实测到配置保存及查回，未执行实际工资查询或文件下载。[本机许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL) · [Oracle 8.52 查询概要](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec04.htm) · [Oracle 查询权限的适用范围](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec16.htm)

**现行 X03 的授权选择。** 在本工作树的临时实例中，管理员从「设置 → 安全管理 → 授权 → 方宁 → 业务授予」打开表单。「组织名录查阅」角色可选「部门」或「业务单元」，「部门名录查阅」角色只读显示「部门」。服务端按角色已含的业务动作确定可选用途。此处提供的是工作类别，当前没有登记企业处理目的及依据的入口。授权事由只说明为何办理本笔变更。[028 完整授予](../../specs/x03/028-local-account-and-authorization.md#x03-br-004) · [授予表单](../../../apps/web/src/features/access/ManagementFields.tsx) · [提交时核对选用的用途](../../../internal/contexts/access/infra/postgres/management_policies.go)

| 同一位经办人的对照 | 保存及实际结果 |
| --- | --- |
| 同一角色、华东范围、编码和名称两项可读字段，只选「部门」 | 方宁先前不能读取两地部门。授予后能查华东服务部，华南服务部仍不可见。 |
| 收回上一份，再用同一组版本选「业务单元」 | 方宁无法凭这份授予查部门详情。另有部门归属字段筛选资格后，候选中只有华东。保留筛选资格，单独收回业务单元授予，候选从 1 个变为 0 个。 |
| **在一张表单里切换角色** | 先选「组织名录查阅 → 业务单元」，再换成「部门名录查阅」。页面显示「部门」，保存仍携带「业务单元」，收到「请选择职责可用的用途」。核对数据库为 0 笔新授予、0 张本次成功回执。重新打开表单直接选只含部门的角色，保存成功，记录所用为「部门」。另行提交角色范围外的用途也被拒绝。 |

**原型与待复验项。** 建议由业务负责人说明所需资料、实际工作及处理依据，客户指定的策略维护人在「安全管理 → 角色」登记可复用的目的。仅承担授权工作的管理员从获准授予的角色查阅和选用。图中「工资办理」可供首次定薪和调薪职责分别引用，样例角色只开放调薪和采用计划，导出明细另需相应许可。新登记一项目的不自动给任何账号增权。维护资格及已被引用的定义如何变更，需在功能落地前明确。当时登记的切换问题已在 [09b](#review-09b) 用同一表单往返复验，并核对两种角色的保存记录和回执。[登记状态](../../specs/x03/prototype/033-access-management/pages/24a-processing-purpose-definition.png) · [查阅状态](../../specs/x03/prototype/033-access-management/pages/24a-processing-purpose-use.png)

复查时按图 04c 把查阅图的角色版号校正为 V2。该版可读取本笔采用的计划和组成，两版的可写字段相同。两张规划图已按 1440×900 打开，核对目的、依据、职责及读写入口，并在 640 像素布局核对文字与表格。PeopleSoft 专用许可权列表删除后已从正常菜单查无匹配。X03 临时实例已回收。本机私有研究目录 24a 保留实页、两份不同用途的实际授予、被拒时的授予及回执计数、原型检查。本轮完成静态复查，下一轮只核对 **24b 资料保留**。[04c 的调薪角色 V2](../../specs/x03/prototype/033-access-management/pages/04c-role-adjustment-v2.png)

<a id="review-24b"></a>

**24b　哪些员工资料可以留多久。** 原图 24 把更正、删除、保存和争议保全列为业务处理原则。X03 拥有按资料类别确定的保留策略，客户要说明资料用途、保存义务及依据。人员档案已区分日常使用、限目的取证、争议保全及到期处置。本轮只研究管理员维护和核对这项规则的页面。个案资料办理仍归所属业务域。[X03 目标合同](../../architecture/target/modules/x03.md) · [数据保留策略释义](../../architecture/target/17-terminology-glossary.md#term-x03-retentionpolicy) · [501 分类别保留合同](../../specs/m01/501-person-registration-requirements.md#m01-retention)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24b)

**本机 PeopleSoft 对照。** 在 HR91「PeopleTools → 进程调度器 → 系统设置 → 处理系统」读到默认保留 7 天。改填 9 天后放弃，再从菜单打开仍为 7。保存 8 天后重查为 8，随后恢复为 7 并再次查回。进程、报告和传送的实例序号在此期间相同。「系统清除选项」的八种进程状态及各自清除前天数在改前、改后和恢复后均一致。Oracle 同版说明中，此默认值适用于报表库文件，以报表生成日为起点，运行控制、进程定义或进程类型可另定天数。这次没有发起清除作业。该页可对标配置的适用对象、起点和清除条件。本项目员工资料的证据期限和争议保全取自 X03 与人员档案合同。[PeopleSoft 本机系统设置](http://hzg/psp/ps/EMPLOYEE/HRMS/c/PROCESS_SCHEDULER.PRCSSYSTEM.GBL) · [Oracle 8.52 系统设置](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tprs/htm/tprs07.htm) · [Oracle 报表到期计算](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tprs/htm/tprs06.htm)

**X03 当前能办到哪里。** 在当前工作树的独立实例以管理员打开「设置 → 安全管理」，菜单为账号、角色、授权。角色目录可新建角色、范围策略、字段策略，尚无资料保留策略编辑入口。已有人员授权端口会提供客户的政策版本、身份、材料和联系方式的日常及证据天数。以下两组参数通过临时库专用配置建立，登记和更正均经现行服务保存，核过人员记录与确切来源。30／90 与 15／45 只用于对照。[当前角色目录](../../../apps/web/src/features/access/SecurityManagement.tsx) · [X03 向人员档案提供的政策](../../../internal/contexts/access/infra/postgres/personnel.go) · [人员档案保存](../../../internal/contexts/personnel/infra/postgres/write.go)

| 管理员需要核对的事 | 本轮观察 |
| --- | --- |
| 新旧规则何时影响一份核对材料 | 两份材料均在 2026-12-01 首次登记。先按日常 30 天、证据共 90 天登记，最后可用日分别为 2026-12-30、2027-02-28。改为 15 天、45 天后登记第二份，两日为 2026-12-15、2027-01-14。两段都从首次获准登记日起算，次日北京时间零时起停止相应用途。 |
| 新规则或姓名更正会不会改变旧材料的期限 | 新规则生效后更正第一份档案的姓名，更正来源记本次使用的新政策。原登记来源仍记原政策，材料的两个截止时刻均保持。单独模拟材料的日常期限届满，更正表单和获准查看的原件都继续显示姓名、人员编号，收起材料内容。恢复样例期限后，原件再次可见材料。 |
| 参数不成立或客户政策已失效 | 将证据总期设为 20 天、日常仍为 30 天，数据库拒绝，原规则保留。另行模拟政策失效，登记入口返回不可办，强行提交返回「缺少有效的人员用途政策，请联系管理员」。人员数、办理来源数均维持 2，恢复有效政策后入口重新可办。图上的字段错误是规划反馈。 |
| 到期时已有争议保全 | 真实数据库回归中，日常期满后专门取证只返回获准的原材料。证据期满、指定来源的核对材料仍受保全时，两次处置后有 3 条处置记录，1 份核对材料继续封存。只有获保全读权者能按该来源取到材料，姓名、编号及联系方式均未随它返回。解除保全后处置数增至 4，人员编号占位及登记单引用仍在。[原件、保全与处置回归](../../../tests/integration/personnel_test.go) |

**图稿的管理决定。** 建议由 HR 资料负责人说明适用资料、目的、保存义务和依据，客户指定的策略维护人在「安全管理 → 角色」的策略区登记期限。资料类别带出起算事项。登记核对材料从首次获准登记日起算，联系方式按每一项首次获准收集之日计算。获准查阅的人可比较两版对同一示例日期的影响。日常使用到期由业务收起对应字段。到期处置由资料所属域重核保存义务及有效保全，留下原件身份、修订关系和必要处置记录。实际个案的保全依据绑定确切来源、类别和期间，读取另验专门资格。客户策略的线上维护资格与入口仍属设计建议。[设定规则](../../specs/x03/prototype/033-access-management/pages/24b-retention-definition.png) · [期限冲突](../../specs/x03/prototype/033-access-management/pages/24b-retention-invalid-duration.png) · [规则与保全](../../specs/x03/prototype/033-access-management/pages/24b-retention-application.png) · [503 保留与处置](../../specs/m01/503-person-registration-design.md)

首次比对材料字段时用了人员当前详情，该视图日常就不展示核对材料。改由更正表单和确切来源分别做「未到期、到期、恢复」三次对照。另重跑资料保留与字段权限、主要证件处置、名录跨截止时刻三项 Go／PostgreSQL 集成用例，均通过。三张规划图已在 1440×900 逐张复查，640 像素布局另核文字与表格无横向裁切。查阅图已改为新旧规则的日期示例，页面展示策略对资料的影响，无需列出任何员工。PeopleSoft 已恢复原设置，临时 X03 实例已回收，原始记录留在本机私有研究目录 24b。下一轮只审 **24c 角色继承**。

<a id="review-24c"></a>

**24c　多个角色共用一组工作后，谁会增加权限。** 当名录查阅是多项职责长期共用的工作时，角色发布人可在原「角色 → 新增版本」中引用一版已有职责。日常角色仍可直接选用业务动作。组织、人群、准用计划、读写字段及期限按各自的完整授予办理。该设计属于 X03 的可选继承能力。[X03 角色定义及当前权限判定](../../architecture/target/modules/x03.md) · [028 部门动作、读写字段与完整授予](../../specs/x03/028-local-account-and-authorization.md#x03-br-004)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24c)

| 本机 PeopleSoft 管理员从正常菜单办理 | 保存后重新查询的结果 |
| --- | --- |
| 在「PeopleTools → 安全性 → 许可权与角色」建一份测试许可权列表和甲、乙两个测试角色。两个角色都引用该列表，乙另含 PeopleSoft User。 | 甲、乙各自的「许可权列表」都列出了共用定义。乙还能单独查到 PeopleSoft User。 |
| 在共用列表中改描述并勾选「查询 → 查询概要 → 运行 Excel」，保存一次。分别从甲、乙的列表按同一编号点「查看定义」。 | 两个角色均显示新的描述，两条路径打开的查询概要均已勾选「运行 Excel」。重新查询时乙的列表次序已变化，查证使用列表编号。 |
| 在乙的定义里移除共用列表，确认所选行并保存，再分别重开甲、乙。 | 甲仍有该列表，乙只剩 PeopleSoft User。本次未给账号分配测试角色，复核止于定义及引用。完成后已删除两个测试角色及专用许可权列表，分别从正常菜单查无匹配。 |

本机同一角色另有「角色授权」页，可分别查看本角色能授哪些角色、哪些角色能授本角色。该项属于角色分配的管理权。PeopleTools 8.52 以许可权列表组合角色，上述操作可证明共用定义的效果。Fusion HCM 文档另有职责角色之间的继承关系，本轮对 Fusion 采用官方资料。X03 据此在图中标出共用工作及来源，并按项目合同固定具体版本。[本机 PeopleSoft 角色](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ROLEMAINT.GBL) · [PeopleTools 8.52 角色及角色授权](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec05.htm) · [Fusion HCM 角色继承](https://docs.oracle.com/en/cloud/saas/human-resources/faqas/securing-hcm-questions-and-answers.pdf#page=11)

**图稿与核对。** 「部门名录导出 · V1」自己提供导出，引用「部门资料查阅 · V1」获得查看部门。来源 V2 新增查看历史。角色发布人可另发名录导出 V2，再由有相应资格的授权管理员选择哪一份已有授予换版。两版均使用华东部门范围及编码、名称字段。发布时拟核验每一级引用的确切版本、可用状态、操作上限及循环；选中的来源刚停用时，保留草稿供重选。执行时仍需核验采用的来源有效与整份授予，发布新版与停用在用来源是两项不同决定。反查停用影响时，须沿引用关系找到受影响的有效及待生效授予，并按管理资格显示。[三种图态](#prototype-24c) · [14b 停用前的影响核对](../../specs/x03/prototype/033-access-management/pages/14b-disable-confirm.png)

在本机 4627 的「设置 → 安全管理 → 角色」实开「T04 甲部门名录 · V1」，进入新增版本，可直接选动作、范围及字段。取消后回到原 V1 和原检索条件。现行页面尚无角色继承。当前工作树的两项 Go／PostgreSQL 集成复验通过，包括发布后经办人仍无历史权、超出委派上限的换版被拒、有权管理员逐份换版后取得历史权，以及定向授予到期、拒绝和换版。三张规划图均按 1440×900 打开逐张复核，另以 640 像素检查表格与文字的横向边界。角色继承的运行时、传递停用和无环校验仍待产品实现验证。[现有发布和逐份换版回归](../../../internal/bootstrap/access_management_integration_test.go) · [定向授予回归](../../../internal/bootstrap/directed_query_integration_test.go)

<a id="review-24d"></a>

**24d　给后台服务授一项工作。** 付款负责人可以要求服务为两家结算公司核对工资付款回执。客户的授权管理员从「设置 → 安全管理 → 授权」选择已登记的服务，按自己可委派的责任主体和权限上限逐份授予。角色只含「按原指令查询付款回执」，使用字段限于指令编号、渠道交易编号及回执状态。图中“华东”“华南”分别代表两家付款公司，不按员工工作地推定。相同设计可用于其他具有明确动作、范围和用途的后台服务。[X03 访问主体及异步权限](../../architecture/target/modules/x03.md) · [032 支付范围按付款责任确定](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24d)

| 在本机 PeopleSoft HR91 实际保存的设置 | 从同一菜单重新查询 |
| --- | --- |
| 在一份专用许可权列表的「进程 → 进程组许可权」中，从本机候选选择 HRALL、GPALL 两组。 | 两组均保存在该列表。然后在「进程概要许可权」把处理请求的「查看人员」从「无」改为「所有者」，「更新人员」留为「无」。 |
| 在组列表只移除 GPALL，确认所选行并保存。 | 重开只剩 HRALL。进程概要仍为「查看人员＝所有者、更新人员＝无」。 |
| 建一个只含该许可权列表的测试角色，另建一名锁定的测试用户。分别保存「只在用户概要指定进程概要」「同时授予测试角色」「清空进程概要并保留角色」。 | 三次分别重开「一般」和「角色」。第一次只有进程概要，第二次二者均在，第三次只剩测试角色。整个过程保持账号锁定，研究只涉及管理配置。 |

PeopleTools 用角色所含许可权列表上的进程组限定可运行的进程，用户概要另指定进程概要，控制例如能查看谁的进程请求。这里的「所有者」指进程请求的所有者。X03 借鉴将可执行的工作与其他资格分别表达的做法。业务范围、具体字段、处理用途及服务执行时的业务条件，来自本项目合同。三次保存核实的是普通用户概要和角色的配置关系。首次重新查询遇到菜单尚在加载，按原测试账号再次查询，确认已锁定且进程概要已保存。验证结束后删除专用用户、角色和列表，分别由对应查找页确认无匹配。[PeopleTools 8.52 进程组和进程概要](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec04.htm) · [PeopleTools 8.52 用户概要](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec06.htm) · [本机许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL)

**按三张图复核管理结果。** 授予表单固定显示服务名称及账号，选择角色版本和付款责任主体后可核对业务动作及准读字段。保存时，管理员的一份委派必须完整覆盖本次服务授予。业务许可与任务是否具备执行条件由支付侧检查。明细页按原授予列出主体、范围和有效期间。收回图把同一服务对华东、华南的两份授予分别展示。其他授予仅在当前管理范围内可见，未能看全时不得从局部信息推断全部影响。[授予、明细与收回图](#prototype-24d) · [028 管理员的委派上限](../../specs/x03/028-local-account-and-authorization.md#x03-br-003)

| 留给运行时验证的先后顺序 | 规划预期 |
| --- | --- |
| 华东任务先入队，最后一份华东授予先被收回，服务随后领取或执行。 | 重核当前授予，拒绝本次华东工作。华南有独立的完整授予，仍按华南的业务许可办理。 |
| 另一份完整授予仍覆盖华东同项动作、原指令、字段和用途。 | 只收回原授予，后续执行可凭仍有效的那一份办理。任一份都不完整时，两份不能拼用。 |
| 先前可能已向渠道发出付款指令，收回时结果仍待确认。 | 保留原指令、已知回执和待核事实。有权者按原请求核对，不能依据这次收回另发一笔。 |

本机 4627 从「授权 → reader → 业务授予 → 授予权限」打开现行表单，授予来源仅列本职、限期代理。取消返回原授予页。本轮两项真实数据库回归通过，分别验证历史记录可保留服务操作者身份，以及普通账号的逐份授权、收回和管理上限。现行产品未据此验收服务授予或后台执行。三态原型均按 1440×900 原图打开，另以 720 像素宽核对文字和表格边界。复查时将范围示例改为两家结算公司，避免把付款责任误读为用工归属。[服务身份记录回归](../../../tests/integration/operation_summary_test.go) · [逐份授权回归](../../../internal/bootstrap/access_management_integration_test.go) · [当前权限与原请求核对合同](../../architecture/target/10-ddd-and-state-contracts.md) · [工资支付与回执](../../architecture/target/modules/m14.md)

<a id="review-24e"></a>

**24e　后台受托执行时，安全管理员能查回什么。** 本轮的管理入口是经办人的「业务授予 → 授予明细」。角色和授予属于 X03。谁委托哪个服务、要办哪一笔、限于哪些对象和字段，以原办理留下的必要依据为准。服务每次领取或执行时，核对当时的受托范围、执行服务能力及业务许可。人对人的限期代理沿用图 10，服务按自身职责独立办事见图 24d。受托执行无需为每笔任务另配一份长期授权。[X03 目标合同](../../architecture/target/modules/x03.md) · [X04 任务与技术执行记录](../../architecture/target/modules/x04.md) · [X05 受限执行](../../architecture/target/modules/x05.md)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24e)

**本机 PeopleSoft 管理页。** 在「员工团队管理 → 自助服务事务处理 → 审批与委派 → 管理委派」重新查询此前保留的两份 HR_PROMOTION 学习记录。限定相同事项、已撤消、无效，先查甲委派给乙，再交换委派者与代理的编号。两次各得一行，结果中两个人的职责位置对调。「请求详细信息」均显示从 2026-12-01 至 2026-12-02、请求已撤消、委派无效。同一方向和事项再按有效查得 0 行，改回已撤消／无效又查得 1 行。本轮仅查询原管理记录，保留原委派历史。Oracle 将这两个状态分别用于委派请求和授权有效性。该实页支持辨认委派方向与现状，其主体是人员。服务能否领取后台任务须另按 X03 的执行合同复核。[本机管理委派](http://hzg/psp/ps/EMPLOYEE/HRMS/c/HCDL_ALL.HCDL_ADMIN_DLG.GBL) · [PeopleSoft HCM 9.1 委派管理](https://docs.oracle.com/cd/E28727_01/hcm91fp2/eng/psbooks/hhaf/htm/hhaf30.htm)

**从现有授予查回。** 在本机 4627 的「授权」目录查找 `x03-t04-clerk`。同一「T04 甲部门名录 · V1」、同一甲业务单元有两份不同编号的授予。本职仍生效，限期代理已撤销。分别打开两份明细，业务动作均为查看部门，可读编码、名称，无可写字段。从已撤代理的「查看该份变更」查到本份新增和撤销两笔。本职和代理都是该经办人的授权来源，两份明细均不提供后台任务的委托人、执行服务或执行结果。[授予详情与原份变更](../../../apps/web/src/features/access/GrantWorkspace.tsx) · [4627 同一经办人样例](../../verification/029-security-layout-recheck.md)

**原型调整。** 继续使用原授予明细，显示本份的动作、范围、字段、用途、期限、授权效果和状态。图上是有查询资格的管理员查看模拟的名录导出授予。仅当原办理确实保留了准确的授权引用、查看人当前有权读取两端时，才在这条进入路径显示「返回原导出记录」。正常从安全管理进入仍返回业务授予或原变更日志。只有经办人身份而无确切引用时，可在获管目录按人查询，不推定哪一份曾被使用。原办理拥有委托和业务结果，技术尝试由执行模块记录。X03 保留必要的授权变更及审计，避免保存逐次判权过程。[管理页原型与 HR 对照图](#prototype-24e) · [X03 最小事实及跨域责任](../../architecture/target/10-ddd-and-state-contracts.md)

| 同一笔交办限定甲部、乙部的编码和名称，提交时双方均获准 | 下一次领取或执行的预期 |
| --- | --- |
| 经办人最后一份导出权已撤销，只剩名录查阅，服务仍有导出能力 | 拒绝本笔。不能借服务的权限恢复经办人的导出权。 |
| 经办人、服务及业务许可均覆盖原委托 | 生成甲、乙两部的编码和名称。 |
| 经办人仍覆盖两部，服务范围已缩至甲部 | 本请求无法完整交付，生成 0 份文件。 |
| 双方都扩大到整个华东，且都能读部门简称 | 原办理仍只交办甲、乙两部的两项原字段。 |

四种情形属于架构和图稿的验收预期。本轮复跑三项既有数据库集成检查，通过授予目录与原回执、部门选集部分撤权产生 0 份 CSV、导出依赖的授权到期及非相关授权到期两类对照。它们覆盖现行同步路径。服务受托领取、权限交集和跨模块返回原记录仍待实现验证。两张 PNG 已按 1440×900 逐张检查，另以 720 像素宽核对表格与文字。复查时将提交时的合法权限与领取时的四种变化写入对照图，避免把本就无权提交的请求当成队列样例。[部门选集部分撤权回归](../../../internal/bootstrap/department_selection131_integration_test.go) · [到期与导出回归](../../../internal/bootstrap/authorization_audit_integration_test.go) · [原授予及回执回归](../../../internal/bootstrap/access_management_integration_test.go)

<a id="review-24f"></a>

**24f　角色管理员怎样授予导出许可（2026-12-02）。** 审核对象是「设置 → 安全管理 → 角色 → 新增版本」。角色管理员决定这份职责可办哪些动作、适用哪些对象、本角色授哪些字段。授权管理员另行把相应版本授给账号。沿用共享角色和范围，同一业务单元内的部门可由一条规则覆盖。[028 角色管理](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理) · [032 报表与导出职责](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24f)

**本机 PeopleSoft。** 从「PeopleTools → 安全性 → 许可权与角色 → 许可权列表」新建专用列表 `Z033F24Q`。「查询 → 查询概要」中的「只允许运行查询」始终勾选。另从「访问组许可权」选择实际可用的查询树 `QUERY_TREE_PT` 及记录组 `MESSAGES`。下表每行均经保存后从菜单重新打开核对。结束时删除本轮专用列表，按原编号重查为零条。[本机许可权列表](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_SECURITY.ACCESS_CNTRL_LISTX.GBL) · [Oracle PeopleTools 8.52 查询许可设置](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tsec/htm/tsec04.htm)

| 四次重新打开同一许可权列表 | 运行 | 运行 Excel | MESSAGES 可访问 |
| --- | --- | --- | --- |
| 保留普通查询输出 | 是 | 否 | 是 |
| 加开 Excel 输出 | 是 | 是 | 是 |
| 撤下记录组访问 | 是 | 是 | 否 |
| 撤下 Excel 输出 | 是 | 否 | 否 |

该实页展示查询的输出方式与可使用的查询记录组可分别配置。记录组决定可用的查询数据来源。经办人可以查看哪些部门、文件可带出哪些字段，下面按 X03 自身合同核对。此次未向 PeopleSoft 业务用户分配该测试列表或实际导出文件。

**X03 当前角色页。** 在本机 4627 查回「T04 甲部门名录 · V1」，只有「查看部门」，范围是甲业务单元，可读编码、名称，无可写字段。再查「4627 页面验收独立导出 · V1」，只有「导出部门」，范围是本地学习企业，可读和可写字段均为空。两次都要分别打开策略才能查清实际内容。在前一角色进入「新增版本」，保留「查看部门」并勾选「导出部门」，随后取消并放弃修改，回到原 V1。首次按短名称定位控件未命中，经核对用完整名称「部门 · 导出部门」复查。[角色表单与动作](../../../apps/web/src/features/access/ManagementFields.tsx) · [028 读出口约定](../../specs/x03/028-local-account-and-authorization.md#x03-ac-006)

**当轮改图。** 在已有的范围策略和字段策略选择框下，就地列出适用对象及本角色可读写的字段。图上保留「查看部门」「导出部门」两个动作。两张表单均已按 1440×900 重开，核对所选动作、策略内容及版本提示，并检查 720 像素宽时文字完整。表单中的华东为模拟组织，示例用于说明同一页的两种分工。管理员保存新角色版本后，既有授予仍指向原版本。[24f 两种配置](#prototype-24f)

**角色配置的效果。** 在可丢弃的隔离实例中建立华东、华南两份组织范围，各有一个部门。给同一经办人通过管理接口分别授予或收回查阅、导出及华东简称查阅，独立导出角色的可读字段为空。再从经办人会话提交当前或先前固定的部门选集。以下十种组合逐一核对响应、附件、行数和字段值，全部符合预期。

| 管理操作与经办人的选集 | 实得结果 |
| --- | --- |
| ① 仅查华东；② 加授华东导出；③ 选仅可查阅的华南；④ 同时选两地 | ①③④ 均拒绝，零文件。② 一行，编码和名称有值，简称为空。 |
| ⑤ 华东增加简称读权；⑥ 再给华南导出权，选择两地；⑦ 收回华东简称读权，再选两地 | ⑤ 华东简称出现。⑥ 两行均可导出，仅华东简称有值。⑦ 仍有两行，两处简称均为空。 |
| ⑧ 保留两地旧选集，撤最后一份华东导出权；⑨ 单独选择华南；⑩ 固定华南选集后收回华南查阅权 | ⑧ 整笔零文件。⑨ 可导出华南一行。⑩ 虽仍有导出动作，重新提交旧选集得到零文件。 |

部门名录的 CSV 有固定表头，受限字段对应单元格留空。单独一份导出角色的字段选择不能当成整份文件统一的字段清单。每行须同时满足相应对象的查阅和导出资格。另复跑现有四项数据库集成回归，覆盖两类权限分别收回、授权到期以及 CSV 列和来源值的裁剪。上述实测限于部门及相应的既有回归，其他业务模块沿用各自验收。[部门导出与字段取值](../../../internal/contexts/organization/application/department/selection.go) · [选集授权回归](../../../internal/bootstrap/department_selection131_integration_test.go) · [到期回归](../../../internal/bootstrap/authorization_audit_integration_test.go) · [CSV 回归](../../../tests/integration/department_export_test.go)

<a id="review-24g"></a>

**24g　谁可以核对一次导出（2026-12-02）。** 本轮审核「设置 → 安全管理 → 授权 → 业务授予 → 查看该份变更」。授权管理员需要查明谁把一项导出职责交给了哪位经办人，又在何时收回。若调查的是经办人是否实际生成过文件，要凭相应导出请求或报表记录查证。[图 24g](#prototype-24g) · [028 当前管理资格与日志](../../specs/x03/028-local-account-and-authorization.md#3-客户管理员从哪里办理) · [128 必要安全事件](../../adr/128-authorization-evidence-removal.md#22-只记录有明确用途的事实)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=24g)

**本机 PeopleSoft。** 在「报告工具 → 报告管理器 → 管理」用 PS 查询全部期间，得到 6 笔已有报告。在报告 ID 746、进程实例 940 的「详细信息」，可见运行成功、分配节点、文件名和大小，分发至用户 PS。用一个新建测试账号先仅保留 PeopleSoft User，再加授 ReportDistAdmin，最后收回该角色。每个状态均从独立浏览器会话重新登录，打开同一入口，查询同一进程实例 940。[本机报告管理器](http://hzg/psp/ps/EMPLOYEE/HRMS/c/REPORT_MANAGER.CONTENT_LIST.GBL) · [Oracle PeopleTools 8.52 报告管理职责](https://docs.oracle.com/cd/E25688_01/pt852pbr0/eng/psbooks/tprs/htm/tprs06.htm)

| 同一账号的角色 | 「管理」页按谁查询 | 能否查到分发给 PS 的 746 |
| --- | --- | --- |
| 只有 PeopleSoft User | 能进入页面，用户 ID 固定为自己 | 查无此报告 |
| 加授 ReportDistAdmin | 用户 ID 可改，选择 PS 后再查 | 查得 746，可打开 940 的运行及分发明细 |
| 收回 ReportDistAdmin 并重新登录 | 用户 ID 再次固定为自己 | 查无此报告 |

三次在「列表」页按同一实例查询，都未列出这份发给 PS 的报告。首次对照误用了默认的本人筛选，三个状态均查无结果；改用「管理」页实际的用户 ID 控件及可编辑状态，再完成上述授撤对照。测试账号已删除，按原 ID 重查为零，原报告及分发名单保留。这组实页验证了进入菜单、能否查他人的报告及报告分发对象可以分别控制。运行成功、已发布和列入分发名单都不能证明收件人实际下载过文件。

**X03 现行权限。** 在 4627 的「角色 → 4627 页面验收独立导出 · V1 → 版本引用」查到一份已撤销的授予，当前受影响账号为零。再从「授权」找到 `x03-4627-1128`，进入该份授予及其变更。日志有两笔，办理人均为 `x03-security`，于北京时间 2026-11-28 08:09:03 新增，08:09:08 收回。展开来源核对事件、原提交和原授予编号。以普通只读账号从设置及同一日志地址复查，未显示该日志，服务端查询返回 403。日志查询关联管理回执与可见办理目标，授予和收回的两笔记录不足以判断这五秒中是否生成过文件。[管理日志的读取](../../../internal/contexts/access/infra/postgres/management_reads.go) · [授权日志及来源明细](../../../apps/web/src/features/access/SecurityHistory.tsx)

| 要回答的问题 | 使用的记录和资格 |
| --- | --- |
| 谁改变了经办人的导出职责？ | 有相应授权管理资格的人，在获管范围内从该份授予查变更和原提交。授予资格、业务资料查阅以及文件下载分别核权。 |
| 服务端是否实际生成过某份文件？ | 对已接入的业务单元 CSV，以该次导出的最小安全事件核对操作人、时刻、关联请求、对象类型、实际披露字段、行数和生成结果。现行管理合同未定义面向客户的通用审计查阅资格或页面。事件的保留不赋予管理员读取文件的资格。 |
| 哪个业务报表、什么用途或来源？ | 按目标合同由报表域持有具体的报表导出身份及快照，按当前查阅资格核对准确原件。业务核查人员能看到哪些记录取决于对应业务的授权与接入。X03 仅保留确有用途的最少事件和关联。 |

本轮复跑业务单元导出的真实数据库回归。选择集合后为 0 笔导出事件；完整生成 1 行 CSV 后有 1 笔已生成记录，含编码、名称、状态、生效日期四个字段名。限制读权后，第二笔只记实际披露的状态字段。在审计写入提交时模拟失败，导出返回 503，成功事件总数仍是 2。此处「已生成」指服务端完成生成；用户终端是否收到文件属于另一事实。测试覆盖业务单元。部门导出授予、其他模块及规划中的报表记录各自按所属合同验收。[导出提交与最小记录](../../../internal/contexts/organization/application/selection.go) · [安全事件写入](../../../internal/contexts/access/infra/postgres/operation_audit.go) · [运行回归](../../../internal/bootstrap/authorization_audit_integration_test.go) · [X03 目标](../../architecture/target/modules/x03.md) · [X06 报表导出身份](../../architecture/target/modules/x06.md)

图 24g 沿用原变更日志，模拟同一份华东部门导出职责的两次管理操作，补明正在查看哪一份授予，保留切回全部变更及查看该份授予的入口。复查时从时间、办理人、原值、新值和原提交分别确认两笔变更。图稿按 1440×900 重开，另以 640 像素宽检查日志表可横向查看完整列。安全管理沿用现有日志，业务原件及必要安全事件分别按各自资格查阅。本轮未新增审计中心、逐次判权档案或查看业务文件的按钮。

### 5.3 业务权限生效的既有参考记录

以下记录保留原始样例、发现和验证边界。管理端后续排期以本节前的[在办清单](#x03-review-status)为准。

<a id="review-18"></a>

**18　一项薪酬经办职责如何随任职归属覆盖员工。** 原图将名录入口、可否调薪、两份职责不能拼用以及再聘放在一张经办人视角的图上，容易把业务判断表误认作名录功能，也看不出新调入和再聘的区别。本轮保留主图用于 HR 评审，增加真实菜单的静态名录样例及两张范围对照图。

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=18)

本轮在本机 PeopleSoft HR91 打开「员工团队管理 → 职务信息 → 职务数据」，查演示员工 K0HU10 的 0 号和 1 号记录。两份记录的工作地点页同为部门 14000，职务指示分别是「主要职务」和「次要职务」。逐份打开「薪资」和「薪资计划」，两份薪资组均为 KUY，薪资计划均为 KUH1，薪等均为 3。初读 1 号时标签内容仍在切换，复查时等到各标签的专用字段出现，再核对员工记录和取值。这个样例说明相同的部门、薪等和薪资组也可以属于两份不同任职。PeopleSoft 的薪资组、薪等和薪资计划各有其用途；本项目的任职实际职级和基本工资计划取自 M04、M09 的各自合同。[本机职务数据](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.JOB_DATA.GBL)

再到「设置 HRMS → 安全性 → 核心行级别安全性 → 安全性数据查询 → 在 SJT_PERSON 中查找」。仅填同一员工 ID 时，查到 4 条安全数据：0 号、1 号各有一条职务部门树（001，SHARE、14000）和一条职务公司（004，GBI）。加填员工记录 1，结果收窄至该记录的两条。勾选其中的职务部门树并点「显示许可权列表」，出现 8 条匹配列表，含 HCDPALL 和 HCDPUSA。另从「员工团队管理 → 职务信息 → 检查职务信息 → 员工团队职务汇总」查 KU0009，1992-06-02 雇用、1999-12-27 离职、2000-01-24 重新雇用均列在 0 号员工记录。截图及按实页行号对齐的值留存本机研究目录 18。上述页面核实了行安全按记录查找，以及再聘可能沿用记录编号；匹配到许可权列表尚不能证明某人有权提交调薪。[本机安全性数据查询](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SCRTY_TRANS_DISP.GBL) · [本机员工团队职务汇总](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.WF_JOB_SUMMARY.GBL)

**从名录选人，只进入所选任职。** 假设小王对模拟的三人四份任职具备名录和任职读权，办理样例另有必要的个人金额、来源读权及相应字段、用途和计划采用资格。小王从「人员 → 人员名录」可见陈禾两行、沈宁和梁悦各一行，选陈禾的 1 号兼岗，再进入该任职的「薪酬」。名录按可见任职计四份，按人员去重计三人，保留原行和筛选供返回。名录页不列工资、计划候选或调薪结论。主图才展开评审核对：一份「运营部及下级、计划 A 调薪」能覆盖陈禾的运营部兼岗、沈宁主岗及已调入运营支持组的梁悦。研发部主岗另有读权，只能查询。把部门范围改为仅本部门，梁悦不再符合。即使计划 B 在业务日同样合格，也不能凭这份职责办理 B 调薪。另用尚未定薪的样例验证首次定薪动作须单独获准。[人员名录原型](../../specs/x03/prototype/033-access-management/pages/18-personnel-directory.png) · [六项办理结果](../../specs/x03/prototype/033-access-management/18-scope-members.png) · [502 名录交互](../../specs/m01/502-person-directory-interactions.md#m01-page-map) · [031 首个经办样例](../../plans/031-assignment-base-pay-write-access.md#1-首个经办样例)

**用独立样例核对两个条件。** 若职责改为运营部本部门且实际职级 P5，陈禾的运营部兼岗为 P4、研发部主岗为 P5，两份都不符合；沈宁的运营部主岗为 P5，符合。另案中，小王本职可用 A 调薪、代理可用 B 首次定薪，两份同时生效仍不能办理 B 调薪。员工组若以人员为成员，还须指明该组中哪些任职受该职责覆盖。实际保存按一份完整授予核任职、动作、计划、字段及用途，缺少必要事实或有效许可均不能办理。[任职条件及职责对照](../../specs/x03/prototype/033-access-management/pages/18-same-assignment-and-grant.png) · [032 完整职责与范围](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-br-008)

**调动沿用同一任期，再聘按新任期匹配。** 梁悦从 2025 年开始的 0 号任期于 2026-12-01 调入下级部门，小王已有的职责随之覆盖这份任职，无须另给梁悦个人授权。陈禾的兼岗若在 2026-12-02 调出，原表单保存按提交时归属拒绝，工资生效日填在调动前也不能恢复办理权。独立的再聘样例沿用图 16 的许宁 P0216 与 0 号主岗，新任期若命中现行范围、已有核定且其他前置满足，日常调薪职责即可覆盖。新任期在范围外或尚无首笔工资时，当前调薪职责不能办理。旧任期定向查询许可只对应原段，已合法办理的历史按当前读权查阅。四张 1440×900 图已重开核对。030 已有调出、调回、离职和再聘的工资**查询**实测；本轮 031 按组织范围办理工资的结果是静态原型走读。下一轮单独研究 **19a 已有基本月薪的调薪表单**。[调动与再聘对照](../../specs/x03/prototype/033-access-management/pages/18-transfer-rehire.png) · [030 已测边界](../../verification/030-assignment-base-pay-access.md) · [032 规则人群与再聘](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-014)

<a id="review-19a"></a>

**19a　为已有基本月薪的任职办理调薪。** 原总图列有任职、日期、计划、金额、原因、保存与取消。经办人看不到 8,000 元从哪天起适用，也找不到判断 8,500 元是否合规的当日薪带。现将编辑表单单独画出，沿用「人员 → 人员名录 → 所选任职 → 薪酬 → 调薪」。页头保留雇用记录、主兼岗、部门及本次任职起日。[原图](../../specs/x03/prototype/033-access-management/19-salary-form.png) · [215 经办页合同](../../specs/m09/215-assignment-base-pay.md#pay-page)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=19a)

本轮实际打开本机 PeopleSoft HR91「经理自助服务 → 薪酬和股票 → 请求特殊薪资更改」。汇报截止日 2026-12-01 的选择页列出 7 行，含员工 ID、职务记录和部门。选 KU0101 的 0 号记录后，调薪页并列当前金额、变更金额、新金额、货币和频率。在草稿填增加 100 美元，点击「计算新总额」，当前月薪仍为 4,000.53，新月薪为 4,100.53，页面另列折算年薪。返回人员选择后，从「员工团队管理 → 职务信息 → 职务数据 → 薪酬」重开同一记录，核对原月薪仍为 4,000.53 美元。本次未提交工资申请。经理入口按该日汇报关系选人；本项目 HR 入口按企业授予的组织或人群范围选任职。[本机请求特殊薪资更改](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ROLE_MANAGER.HR_SALCHANGE_ORG.GBL) · [本机职务数据](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.JOB_DATA.GBL)

在同一「职务数据 → 薪酬」打开 K6002 的 0 号记录。2008-01-01 的页头薪酬为 6,250.00 元、频率 M，组成行 K6CBS1 为 75,000.00 元、频率 A。打开频率查找框，核实 A 为「每年」、M 为「每月」。图 19a 据此在个人原额、新额和薪带三处标明“元/月”。右侧单列实际职级、基本工资项及新决定生效日的薪带。指导值、计划津贴要有各自的读权才显示。此例仅显示办理所需的制度字段，假设经办人还可点开当日薪标。截图和显示值留在本机研究目录 19a，原额、未提交试算以及频率查找分别可查。[215 月薪计划条件](../../specs/m09/215-assignment-base-pay.md#m09-br-009) · [216 月薪核定依据](../../specs/m09/216-assignment-base-pay-contract.md#pay-adoption)

三张图均用模拟资料。陈禾在 2026-03-01 开始运营部兼岗，本例上一笔工资从 2026-10-01 起为 8,000 元/月，尚无后继核定。小王的运营部调薪职责只准采用计划 A，虽有两份业务日合格计划，表单只带入 A。将决定日期填为 2026-12-01、金额改为 8,500 元/月，填入业务原因，符合当日 7,000 至 9,000 元/月的 P4 薪带。点「保存」的设计结果是从该日起增加一笔调薪并返回本次回执，原金额仍适用至 2026-11-30；点「取消」则回到本任职的调薪入口，已有修改时可选择继续编辑。经办人无须再给陈禾申请个人授权。[调薪主图](../../specs/x03/prototype/033-access-management/pages/19a-monthly-adjustment.png) · [031 组织职责样例](../../plans/031-assignment-base-pay-write-access.md#1-首个经办样例)

复查时只把生效日改为 2026-11-15。十一月上限为 8,300 元/月，已填的 8,500 元和原因留在原处，金额下方提示超上限。另案给小王同一任职上 B 计划的完整调薪及采用资格，再重新打开表单，候选列出 A、B，由经办人选择，金额先带入 8,000 元。若 B 只准首次定薪，此处仍只带入 A。三张 1440×900 静态图均重新打开，核对候选、频率、生效日、原额、新额及错误位置。214 已有产品实测覆盖薪带两端和多计划选择，本轮按 031 部门职责筛选及保存的结果属于设计预期。下一轮单独研究 **19b 旧调薪表单保存被拒后，经办人还能查什么**。[改日超带](../../specs/x03/prototype/033-access-management/pages/19a-effective-day-band.png) · [两份可用计划](../../specs/x03/prototype/033-access-management/pages/19a-choose-monthly-plan.png) · [214 已测工资边界](../../verification/214-assignment-base-pay-implementation.md) · [031 联合验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

<a id="review-19b"></a>

**19b　旧调薪表单保存被拒，经办人还能查什么。** 图 19 原稿在被拒后仍列出陈禾的兼岗、8,000 元及「返回薪酬资料」。这条返回路径需要经办人此刻仍能查询该任职和个人工资。新图从 19a 同一笔草稿出发，分别核对只收回办理权、另收回制度资料或个人金额查询权，以及所选兼岗也已超出范围。以下案例的前提都是工资服务已明确拒绝本次保存。[原图](../../specs/x03/prototype/033-access-management/19-salary-form.png) · [19a 原调薪表单](../../specs/x03/prototype/033-access-management/pages/19a-monthly-adjustment.png) · [216 查询与恢复](../../specs/m09/216-assignment-base-pay-contract.md#5-权限恢复与实施验证)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=19b)

本轮在本机 PeopleSoft HR91 从「经理自助服务 → 薪酬和股票」分别进入「查看薪酬历史记录」和「请求特殊薪资更改」。同一经理、同一汇报截止日 2026-12-01，查询首层列出 4 人，调薪首层列出 7 人。KU0065 的 0 号记录出现在查询首层，点开可读到雇用时的月薪；调薪首层没有这一行。再进「设置 HRMS → 通用定义 → 经理的直接报告者 → 直接报告者设置」。查询配置 HR_SS_MG_COMP_LINK 的访问类型为「按部门经理 ID」，目标为查询菜单的 HR_SS_MG_COMP_HIST；调薪配置 HR_SALCHANGE_LNK 的访问类型为本机译名「按兼职职位管理主管」，目标为 HR_SALCHANGE_ORG。将调薪页的汇报截止日改为 1900-01-01 并刷新，实页显示「没有直接报告者」，再改回原日恢复 7 行。本次比较的是这两个入口的首层范围，没有逐级展开员工树。X03 的 HR 仍按获授的部门或人群办理。[本机薪酬历史](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ROLE_MANAGER.HR_SS_MG_COMP_HIST.GBL) · [本机调薪请求](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ROLE_MANAGER.HR_SALCHANGE_ORG.GBL) · [本机直接报告者设置](http://hzg/psp/ps/EMPLOYEE/HRMS/c/SETUP_HRMS.SS_LINK_TBL.GBL)

另选 KU0101 的 0 号记录打开真实调薪草稿。在第二个标签页登出后，旧页尚显示原工资 4,000.53 美元和提交控件。在旧页点「计算新总额」，页面随即显示「PeopleSoft 连接已过期」，原姓名、金额和提交控件消失。首次复查按“刷新后直接出现账号框”等候，实际刷新仍停在连接过期页；再点「登录 PeopleSoft」才到登录页。本次只计算草稿，未提交 PeopleSoft 工资申请。两项范围配置、两份人员清单、旧页失效前后及重新登录入口留在本机研究目录 19b。单项职责的撤回与工资保存顺序由本项目 031 核验。[031 两会话联合验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

| 旧草稿被明确拒绝后的当前查询权 | 经办人实际看到的页面 |
| --- | --- |
| 仍可看该兼岗的个人工资和当日制度 | 关闭编辑区，回到该兼岗的「薪酬」。本例假设原核定采用 A，查询日为 2026-12-01，读回自 2026-10-01 起的 8,000 元/月，以及获准的 A 计划、P4 和当日薪带。已输入的 8,500 元、业务原因及保存按钮清除；提示本次没有生成工资回执。[工资及制度仍可查](../../specs/x03/prototype/033-access-management/pages/19b-pay-and-policy-visible.png) |
| 仍可看个人工资，制度和历史资料均不可读 | 仍显示基本月薪及生效日。收起计划、薪带、原件及其链接。用同一查询日再点「查询」，也要依此刻读权重新取数；等待时清除先前的金额。[仅个人工资可查](../../specs/x03/prototype/033-access-management/pages/19b-pay-only.png) |
| 只能查看该兼岗的职务信息 | 保留所选 1 号兼岗，呈现仍可查的部门、职务、岗位和任职状态。工资页签、金额、可倒算的差额或比例及相关历史入口全部收起。[返回同一兼岗的职务信息](../../specs/x03/prototype/033-access-management/pages/19b-job-only.png) |
| 连这份兼岗也不可见，人员名录仍可用 | 原页统一显示「所选任职当前不可用」，清除原姓名、编号、部门和工资。点「返回人员名录」后按原筛选重新查询。本例其余三份任职仍可查，显示 3 人、3 份任职。陈禾可见的是研发部 0 号主岗。焦点回到名录标题，等经办人自行选择。若陈禾本人也已超出查询范围，名录按剩余可见人员重新计数。[任职不可用](../../specs/x03/prototype/033-access-management/pages/19b-assignment-unavailable.png) · [返回后的三份可见任职](../../specs/x03/prototype/033-access-management/pages/19b-directory-return.png) |

同一申请若因断连而结果未知，先按原号、原办理人和当前读权查回。不能因无法读取旧回执就断定原笔未保存。已明确拒绝的本次申请应新增 **0 笔核定、0 张工资成功回执**；此前合法核定和原回执继续按当前权限查阅。浏览器后退、原地址和迟到的响应同样要保护受限内容。030 已实测收回最后一份工资读权后，再查相同日期会清除旧额，刷新后薪酬页签消失。本轮重开五张 1440×900 静态图，核对原额、生效日、来源字段、办理入口、不可用提示和返回名录的行及数量。下一轮为 **20 两个会话的保存先后、代理与本职重叠及四项工资操作**。[030 已测查询边界](../../verification/030-assignment-base-pay-access.md#5-实施后评审与整改) · [032 调动、撤权与历史](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-012) · [215 工资恢复与失权](../../specs/m09/215-assignment-base-pay.md#m09-ac-013)

<a id="review-20"></a>

**20　撤权和调薪先后发生，工资如何入账和查回。** 原图把管理员收回职责、经办人的个人金额和两类回执放在一张标有「经办人视角」的页面。改为 HR 联合看图的对照单，并画出小王实际看到的两种状态。林岚在「设置 → 安全管理 → 授权」收回一份授予，只取管理回执。小王从「人员 → 人员名录 → 所选任职 → 薪酬」办理，工资回执归本次申请。两边分别核对自己的记录。[三种先后顺序](../../specs/x03/prototype/033-access-management/20-salary-save.png) · [031 两会话验收条件](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=20)

从本机 PeopleSoft HR91「员工团队管理 → 职务信息 → 检查职务信息 → 员工团队职务汇总」打开 K6005 的 0 号任职，四行分别为雇用、薪资系统更改、薪资更改、数据更改。只有 2006-02-02 标作「薪资更改」。在「薪酬」逐笔查看「组成详细信息」，K6CBS1 从上一行的 50,000 元/年变为 60,000 元/年。「更改」页签记录增加 10,000 元/年、20%。从「职务信息 → 更改薪资」勾「包含历史记录」再打开同笔，也可读到生效日、5,000 元/月及 60,000 元/年的组成。2008 年另有数据更改行，年额仍为 60,000 元。由此把 X03 图上的工资核定、日期、金额口径和申请号分别标明。一条职务变更记录不足以计作一笔新调薪。[本机职务汇总](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.WF_JOB_SUMMARY.GBL) · [本机更改薪资](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.PAY_RT_CHANGE.GBL)

「设置 HRMS → 通用定义 → 委派 → 配置事务处理」有两条可分别打开的薪酬建议配置。WCSCompSubmitter 用于提交，WCSCompReviewer 用于复核，均为有效的起始事务，同用角色 Delegate Update Compensation 和组件 WCS_ECM_MSS_HOME。在经理的「查看特殊薪资更改状态」中，当前账号没有已参与的事务。配置目录、管理员能替某位经办人委派的事项和实际个人请求需分别查询。[本机委派事务配置](http://hzg/psp/ps/EMPLOYEE/HRMS/c/HCDL_ALL.HCDL_TXN_SETUP.GBL) · [本机特殊薪资更改状态](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ROLE_MANAGER.HR_SALCHANGE_STL.GBL)

在「员工团队管理 → 自助服务事务处理 → 审批与委派 → 管理委派」先按有效、已撤消分别查找，当时没有可打开的样例。依 134 的本机验证授权，随即建立两笔测试请求。两名委派者的交易候选各有 10 项，含「晋升」的起始和批准，未列出前述薪酬建议。两笔均选起始 HR_PROMOTION，期限为 2026-12-01 至 2026-12-02，并取消勾选「通知代表」。通过以下操作核对实际结果。[本机管理委派](http://hzg/psp/ps/EMPLOYEE/HRMS/c/HCDL_ALL.HCDL_ADMIN_DLG.GBL) · [本机代理人自助](http://hzg/psp/ps/EMPLOYEE/HRMS/c/HCDL_ALL.HCDL_MGR_DLG_HOME.GBL)

| 本机样例 | 实际办理、业务入口及最终状态 |
| --- | --- |
| KU0007 委派给 KU0101，接受前撤销 | 保存后重新按委派者、代理和事项查询，在「请求详细信息」读到「已提交／无效」。选中这一份撤消并确认，收到成功反馈，再查同一行是「已撤消／无效」。 |
| KU0101 委派给 KU0007，生效后撤销 | KU0007 从「自助服务 → 管理委派 → 检查我的委派授权」接受这一份。代理人和管理员均查到「已接受／有效」。从「经理自助服务 → 职务和个人信息 → 晋升员工」打开 2026-12-01 的名单。选自己的员工有 3 人，改选委派方则显示「没有直接报告者」。在另一标签撤消这一份，管理页重新查询为「已撤消／无效」。从原菜单重开晋升业务，代理选择框消失，本职仍能选择原来的 KU0065、K0MTX005、KU0119 三人的 0 号任职。[本机晋升员工](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ROLE_MANAGER.HR_PROMOTE_MGR.GBL) |

两个标签使用同一学习账号。撤销后，留在原页的代理选项还在，点「刷新员工」得到「此页面不再可用」。重开后的名单能核对本职仍可用。旧页提示本身无法区分撤权和多标签引起的页面失效。两份测试委派均保留撤销历史，未提交员工晋升或变动个人工资。本机研究目录 20 留存受理前后的名单、请求及委派状态、撤销确认和工资原件。X03 按各自授予的有效时段判断本职与代理，图 20 中双份覆盖的例子以两份均已生效开始。[本职与代理](../../specs/x03/028-local-account-and-authorization.md#x03-br-004) · [031 完整办理条件](../../plans/031-assignment-base-pay-write-access.md#2-一份授予与四项工资动作)

**按 031 复查 X03 图稿。** 陈禾原基本月薪为 8,000 元。系统实际先生效的操作决定以下结果，每案各从办理前开始。等候保存期间最后一份完整办理权到期，也要整笔退回。若办理人还持有计划 B 的首次定薪或其他部门的调薪权，两份残缺条件不能拼成这份兼岗的计划 A 调薪权。[031 两会话验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果) · [216 核定和回执](../../specs/m09/216-assignment-base-pay-contract.md#pay-commit)

| 生效先后 | 新增工资核定 | 新增工资成功回执 | 经办人的后续操作 |
| --- | ---: | ---: | --- |
| 先收回最后一份办理权，再保存旧调薪单 | 0 笔 | 0 张 | 原 8,000 元按当前读权查询。管理员另取收回授权的管理回执。 |
| 先合法保存 8,500 元，再收回办理权 | 1 笔 | 1 张 | 原经办人按原号、当前读权取回本笔。同号同内容重送仍只有原结果，另起一笔调薪会被拒。再收回个人金额读权，旧页和回执均收起金额。 |
| 仅收回代理，本职仍完整覆盖 | 1 笔 | 1 张 | 本职仍覆盖运营部该任职、调薪、计划 A 及采用资格、金额和原因读写、工资办理用途，保存一次成功。 |

成功状态取小王刚完成保存、办理权仍有效的时点。本任职有 10 月首笔和 12 月调薪两笔独立决定，本次工资成功回执只有一张。图 21a 已按 C 的现行页将共享图改为选择真实生效日期。原件图取稍后仅收回办理权、任职与个人金额、历史及相应制度来源均可查的时点。小王可从人员「变更日志」按权打开该次调薪原件，核对生效日、金额、原因、办理人、记录时刻和当时采用的标准。其他人有权查历史时能看获准的原件，小王的原申请号供本人在响应遗失时查回回执。[刚保存后的工资页](../../specs/x03/prototype/033-access-management/pages/20-saved-award.png) · [收回办理权后的调薪原件](../../specs/x03/prototype/033-access-management/pages/20-award-original.png) · [C 的生效日期与办理原件](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/specs/m09/215-assignment-base-pay.md#3-经办页面与字段)

逐项走读了首次定薪、调薪、更正和撤去。更正说明沿用该笔采用的依据，改金额、计划或组成需以原生效日重核。撤去须找到准确原笔和所见修订，复核原计划的处置权。另案在 12 月决定之后已排定 2027-01-01 的 8,800 元调薪，撤去 12 月的 8,500 元后，12 月恢复 8,000 元，次年仍取 8,800 元。年薪查定额采用 031 收录的 C 分支交接，PeopleSoft 样本的年度组成另有频率和口径。[四项办理及前后决定](../../specs/x03/prototype/033-access-management/pages/20-award-actions.png) · [031 年薪交接](../../plans/031-assignment-base-pay-write-access.md#5-实施分工与数据库合流) · [216 核定修订与有效期间](../../specs/m09/216-assignment-base-pay-contract.md#3-核定身份期间和历史)

已逐张重开四张 1440×900 PNG，核对三种先后、金额及回执数量、原件与业务入口。214 已有月薪核定、更正、撤去和重复提交的产品实测。031 的跨模块撤权与工资保存仍待 A、C 在同一产品版本上用两个会话和数据库验证，本轮未在 C 运行年薪或下游工资处理。下一轮单独复核 **21a 基本工资下发**。[214 工资验收](../../verification/214-assignment-base-pay-implementation.md) · [031 联合交付条件](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

<a id="review-21a"></a>

**21a　HR 保存基本工资后，工资核算从哪里取数。** 原图要求薪酬经办人再「选择获准的源工资核定」下发。这会使 HR 已经办妥的调薪依赖第二次选择，也使企业多分配一项职责。C 在已推送的 `2f5de25` 明确，HR 在「人员 → 人员名录 → 所选任职 → 薪酬」保存一次即可离开。工资核算员在自己的工作台选择工资期和人员。图 21a 只复核前一页和它交出的工资依据。[C 的 221 办理合同](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/specs/m10/221-award-delivery-adoption.md#receipt) · [C 的 223 一次保存到试算复验](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/verification/223-basic-pay-save-retest.md#2-业务与权限复核)

[本项图册](../../specs/x03/prototype/033-access-management/index.html#review=21a)

| 在本机 PeopleSoft HR91 实际办理或查询 | 可以据此作的设计决定 |
| --- | --- |
| 在「员工团队管理 → 职务信息 → 更改薪资」打开 K6005 的 0 号任职。原有四行，最新一行的基本薪资组成 K6CBS1 是 60,000 元/年，薪酬比率为 5,000 元/月。增加一条 2026-12-21 的测试调薪，组成改为 61,200 元/年，计算后保存。另从「检查职务信息 → 员工团队职务汇总」查回第五行，年薪为 61,200 元，月薪为 5,100 元，增幅 2%。 | 任职、生效日、组成、币种和约定频率共同说明工资来源。CHNHCM 的个人决定按原单位显示。未来生效的年薪列明起日，到工资期试算时再据相应规则计算本期金额。[本机更改薪资](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.PAY_RT_CHANGE.GBL) · [本机职务汇总](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.WF_JOB_SUMMARY.GBL) |
| 在「全球薪资和缺勤管理 → 受款人数据 → 检查职务信息」先后查到相同的四条、五条职务记录。新行保留同一任职、薪资组 K6CHNMONTH、支付实体 K6CHNBI 和调薪生效日。该页列示职务及归组，本轮未在 PeopleSoft 运行工资。 | 工资侧能认出这份任职与发薪归属。工资结果、计薪采用和试算权须另验。为 HR 记录计薪来源不赋予其工资工作台权限。[本机受款人职务信息](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_PAYROLL_DATA_%28GBL%29.GP_PYE_DATA.GBL) |
| 在「设置 HRMS → 产品相关设置 → 全球薪资和缺勤管理 → 元素 → 支持元素 → 薪酬代码」打开中国基本薪资率代码 `CN RC BASE SALARY`。其「定义」引用 HR 的 K6CBS1，已勾「频率转换」。另查中国 JOB 的追溯和分段触发器，本机两项均为「无效」。 | 一份工资项目配置可引用 HR 的工资组成。同一代码可用于多名合格员工，员工个人工资取其任职的实际核定。PeopleSoft 的配置和页面可见性尚不足以证明发生了追溯、生成工资结果或形成 CHNHCM 的回执。[本机薪酬代码](http://hzg/psp/ps/EMPLOYEE/HRMS/c/DEFINE_PAYROLL_RULES_%28GBL%29.GP_RATE_CODE.GBL) · [Oracle 9.1 对代码映射及频率的说明](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpy/htm/hgpy07.htm) |

**原型采用的办理规则。** 首次定薪建立来源，调薪从新生效日变更。更正记录准确原笔的新修订。撤去记录受影响区间恢复的工资或空档，保留已有的独立后继。依 221，原核定修订、用于计薪的来源及待送达记录在 M09 的同一笔事务保存。办理成功沿用一张原核定回执，正常页面只提示「已保存」。明确拒绝的保存应新增零笔核定、零份来源、零张工资成功回执。响应遗失按原号、原办理人和当前读权查回；旧版已签发的下发回执仍可按原号及当前授权查询。工资侧发现映射缺项，保留来源并向获权核算人员说明原因，HR 无需重新保存同一笔工资。[221 来源内容与恢复](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/specs/m10/221-award-delivery-adoption.md#delivery) · [032 工资职责](../../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-011)

**同一张「薪酬」页的三种状态。** 图中的姓名、企业和数据均为模拟资料，观察日为 2026-12-01。

| 谁从人员名录打开哪一笔 | 重开图稿后逐项核对 |
| --- | --- |
| 小王在负责的运营部任职上办理计划 A 调薪 | 陈禾 1 号兼岗的 10 月、12 月决定可按生效日选择。保存后定位 12 月 1 日，显示 8,500.00 元/月和当日制度。一次保存已经记录计薪来源。[月薪保存结果](../../specs/x03/prototype/033-access-management/pages/20-saved-award.png) |
| 陈琳依研发部人群、管理年薪计划和首次定薪权办理许岚 0 号主岗 | 100,000.00 元/年与 P5 的年定额一致，起日 2027-04-11 标明「尚未生效」。首笔已保存，当前职责没有调薪动作。[年薪保存结果](../../specs/x03/prototype/033-access-management/pages/21a-annual-salary-source.png) |
| 周敏在同一任职只有个人工资查询权 | 同一笔 8,500.00 元/月和生效期间可查。制度、调薪、再下发、试算都没有入口；查询也不会再次产生来源。[同笔工资只读](../../specs/x03/prototype/033-access-management/pages/21a-source-read-only.png) |

三种状态和图 21 分工总图均已按 1440×900 重开，核对日期、单位、可见字段和可用操作。月薪图由 20 与 21a 共用。C 的阶段一复验已经覆盖月薪、年薪、旧回执及重送；本轮对照的是 C 的固定提交及其实测记录。031 的撤权与保存竞争仍待 A、C 在同一候选联合验证。[图 21 分工总图](../../specs/x03/prototype/033-access-management/21-payroll-report.png) · [C 的阶段状态](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/plans/223-compensation-payroll-roadmap.md#stage-one) · [031 联合验收](../../plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

**本机测试数据的最终状态。** 已从「更改薪资」删除本轮的 2026-12-21 调薪并保存。删除后一度缺少「上次加薪日期」，在原 2006-02-02 调薪行按原额使用「计算薪酬」保存，重新进入后已恢复该日期。职务汇总、受款人职务信息均重新查到原四行；四行年薪、月薪、币种、薪资组和支付实体逐项相符。最新一行的组成仍为 60,000 元/年，薪酬比率为 5,000 元/月。[本机更改薪资](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.PAY_RT_CHANGE.GBL) · [本机受款人职务信息](http://hzg/psp/ps/EMPLOYEE/HRMS/c/MAINTAIN_PAYROLL_DATA_%28GBL%29.GP_PYE_DATA.GBL)

与第 20 轮截图比较，职务汇总有两行日薪换算值仍有差异。2008-01-01 的 239.006 现为 229.885，2004-02-02 的 199.171 现为 192.308，单位为元/日。按人号直查和从搜索列表重进结果一致。后者在「更改薪资」展开的日率为 199.171447；按原额重新计算后，职务汇总仍显示 192.308。两处均是系统计算显示。原截图、测试工资保存、清理后各页以及日率差异按本机私有批次 `033-rounds/21a` 留存，后续验证工资折算时须分别记录读取的页面和口径。[本机职务汇总](http://hzg/psp/ps/EMPLOYEE/HRMS/c/ADMINISTER_WORKFORCE_%28GBL%29.WF_JOB_SUMMARY.GBL)

原顺序曾转入 21b 的工资工作台。本机 PeopleSoft「定义管理员结果」中，中国的结果列表集 RSLT_ADM 关联「全球薪资管理员（中国）」角色，在「管理员结果」可按该列表集查询。这个例子说明相同工作可复用同一角色配置，未用它推定整套人员行权限。业务研究草图和原始页面按本机私有批次 033-rounds/21b 留存，未更改 PeopleSoft 配置或业务数据。原图 21 所称计薪成员的口径以 032 为准，每份计薪归属对应一份任职。后续回到 X03 管理端，从角色版本基本资料续办。[本机定义管理员结果](http://hzg/psp/ps/EMPLOYEE/HRMS/c/DEFINE_PAYROLL_RULES_%28GBL%29.GP_RSLT_ADM_SETUP.GBL) · [Oracle PeopleSoft 9.1 管理员结果](https://docs.oracle.com/cd/E20215_01/hr91pbr1/eng/psbooks/hgpy/htm/hgpy23.htm) · [04c 补查记录](#review-04c) · [在办清单](#x03-review-status)
