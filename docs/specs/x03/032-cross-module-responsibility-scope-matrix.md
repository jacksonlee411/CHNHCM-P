# CHNHCM-032 HCM 业务角色与职责目录

HR 负责人用本目录确定员工、经理和专业经办人能看什么、能办什么。安全管理员复用业务角色，为每名承担人指定实际管辖的记录。例如，两人同为基本工资经办员，可以分别负责运营部的计划 A 和研发部的计划 B。[034 组合授权](../../adr/034-business-role-and-data-scope.md) · [035 受保护对象与范围](../../architecture/035-hcm-protected-data-and-access-scope.md#protected-records) · [登记表](../../governance/registry.json)

**平台授权标准**　[授权业务规则总规范](#platform-authorization) · [业务授予动作目录与验收入口](#authorization-admission) · [管理说明](028-local-account-and-authorization.md#grant-explanation) · [组合与工具选择](../../adr/034-business-role-and-data-scope.md#platform-decision) · [事实与取日](../../architecture/035-hcm-protected-data-and-access-scope.md#access-dates)

## 1 角色定义与个人分工

<a id="x03-br-008"></a>

**X03-BR-008 职责与范围绑定。** 业务角色由一组可一起承担的职责组成。发布角色时，对每项动作确定受保护的记录类型、允许的范围条件、字段上限和用途。授给账号时，选择具体组织、责任人群、专业范围或指定对象，同时写明本职或代理及其期限。角色按生效日调整，个人分工逐份办理。

| 业务分工 | 目录中的角色示例 | 给某人授权时需要回答的问题 |
| --- | --- | --- |
| 员工和直线经理 | 员工自助、直线经理 | 本人能查哪些资料，经理负责直接还是含间接下属，具体服务可读哪些字段。 |
| 人力资源服务 | 人事经办员、对口 HR、组织维护员、岗位与编制经办员 | 是按用人单位办工作关系、按负责部门办任职，还是只维护部门或指定岗位。 |
| 薪酬和工资核算 | 薪酬制度维护员、基本工资经办员、工资核算员 | 各自负责哪些制度、哪些任职和准用计划，或哪个薪资责任主体和薪资组。 |
| 客户安全和数据使用 | 客户安全管理员、报表使用者 | 管理员管理哪些账号、可向他人授出哪些完整授权。报表使用者能读取哪些来源，是否可导出。 |

同一人兼任多项分工时分别授予。目录中的业务岗位名称供企业选用，实际动作按下表拆分。范围允许的选项、同一份任职匹配多个条件和逐份核权的规则由 035 维护，管理操作由 028 维护。[035 七类范围](../../architecture/035-hcm-protected-data-and-access-scope.md#scope-dimensions) · [035 匹配规则](../../architecture/035-hcm-protected-data-and-access-scope.md#scope-evaluation) · [028 完整授予](028-local-account-and-authorization.md#x03-br-004)

## 2 职责与范围矩阵

下表给出可复用的业务分工，接入和已验范围见第 4 节。每行的操作可按客户分工拆成只读或办理职责。本职、代理和到期规则对各行通用。按 [213](../../adr/213-administrator-maintenance-and-effectivity.md)，现阶段由有权管理员一次保存，并按该业务约定生效。

<a id="x03-duty-matrix"></a>

| 业务职责 | 能办什么 | 组织、人群或专业范围如何命中 | 字段与相邻职责的边界 |
| --- | --- | --- | --- |
| 客户安全管理 · X03 | 分别管理账号、发布角色与策略、授予或收回职责 | 账号按管理归属筛选。每份拟授的职责、范围、字段、用途和期限须落在操作者一份完整委派上限内。 | 可见必要识别信息和获管授予。读员工工资、重置凭据、再次委派分别核权。[028 客户管理员合同](028-local-account-and-authorization.md#x03-br-003) |
| 组织维护 · M02 | 维护负责的组织对象，按权读历史 | 按业务管理单元、部门节点及是否包含下级选择。跨组织变更核对实际涉及的对象。 | 组织名称、分类、上级关系等按维护职责给出。读取部门内人员或工资分别核权。[部门合同](../m02/118-department-business-requirements.md) |
| 岗位与编制管理 · M03 | 查岗位、维护核编或办理部门编制分配 | 岗位目录、核编岗位和部门分配各有范围。一笔分配涉及多岗时逐项核对。 | 额度、实占及部门合计按权展示。只管一个岗位时保护可反推出其他岗位的余量。[编制管理](../m03/313-position-capacity-contract.md) |
| 人员资料与名录 · M01 | 登记人员、查名录、按栏目维护资料 | 以人员身份判定档案权。按组织查在任人员时，只计命中范围的任职，同一人按人员口径去重。尚无任职者走获授的人员登记或档案范围。 | 姓名和现号、证件、联系方式分开给权。可检索姓名只开放获准的详情和栏目。[人员登记](../m01/501-person-registration-requirements.md) · [名录验收](../m01/502-person-directory-interactions.md#m01-directory-scope-acceptance) |
| 任职与人事事务 · M04 | 入职、安排兼岗、调动、离职或按权更正 | 新入职按拟建立的用工关系和任职目标核验。已有业务按实际工作关系或任职归属匹配。跨范围调动核对该动作要求的原、目标范围。 | 任职安排、履职依据与合同按需授权。并行任职各自判断，不能从一份任职取得另一份的办理权。[入职合同](../m04/403-hire-technical-contract.md) · [任职与调动](../m04/506-job-information-records.md) |
| 薪酬制度维护 · M09 | 维护薪酬计划、组成、职级标准及生效记录 | 按获准维护的制度对象判断。计划适用于哪些组织或职务，是计划本身的业务规则。 | 制度金额和个人工资分开授权。维护薪带不产生员工调薪权。[薪酬制度](../m09/211-compensation-configuration.md) |
| 个人基本工资经办 · M09 | 按职责办理首次定薪、调薪、更正或撤去。保存该笔决定时，系统一并记录供计薪使用的原核定版本、生效期间、金额与单位。 | 先按经办人的组织或责任人群命中**本次任职**。需要采用计划时，所选计划须同时在职责的准用范围内，并适用于该任职及业务日。 | 个人金额读写、原笔历史和制度依据各按用途核验。保存时复核完整办理权，以原核定回执查回。HR 办到保存即可。[工资办理](../m09/215-assignment-base-pay.md) · [原笔与保存](../m09/216-assignment-base-pay-contract.md#pay-commit) · [221 基本工资自动下发与原回执](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/specs/m10/221-award-delivery-adoption.md#receipt) |
| 工资核算 · M10 | 核算员在工作台选工资期，打开获权任职。系统在试算时采用适用的基本工资。维护工资项目映射另需配置权。 | 按薪资责任主体、核算配置和每份计薪归属核权。一份归属对应一份任职。同一人在同一薪资责任和用途下可归集多份任职，各份分别判断。 | 执行试算、查看金额、查历史原件、正式封存、发布工资单分别核权。封存和发布可分别限定责任主体、工资定义和具名薪资组，按原件全部归属核对。[发放和调用合同](028-local-account-and-authorization.md#8-发放工资核算职责)受限成员和金额也须从合计中保护。支付指令归支付业务。[计薪归属与计薪上下文](../../architecture/target/17-terminology-glossary.md#term-m10-payrollcontext) · [C 的工作台实测](https://github.com/jacksonlee411/CHNHCM-P/blob/94b7b98fc2fa764fed19d9e73ccd2558cb24745f/docs/verification/223-payroll-workbench-list.md) |
| 员工本人、直线经理 · M20、M04 | 员工查本人已开放的资料。经理按所授管理职责处理团队事项。 | 本人由账号与人员身份匹配。经理按具有相应用途的有效任职汇报关系匹配，并区分直接或间接下属。 | 每类服务分别授予可见字段。本人查看工资单还须有已发布、已到可见日的工资单，经理的团队管理权只开放获授的薪酬字段。[员工经理服务目标](../../architecture/target/modules/m20.md) · [实际汇报关系](../../architecture/target/modules/m04.md) |
| 报表与导出 · 各业务域、X05、X06 | 查看指标、下载明细或导出选集 | 复用来源对象当前的行、字段及用途范围。跨域报表对每项来源分别取权，旧文件再次下载也核当前范围。 | 获准看列表只开放可读结果。导出须有该动作权限。必要成员失权且不能完整交付时整笔零文件。[导出合同](../../adr/114-bu-query-selection-and-export.md) · [X03 对报表的约束](../../architecture/target/modules/x03.md) |

**薪酬范围的三个口径。** “负责哪些组织或人群的工资”按人事归属匹配。“能采用哪些计划”按薪酬职责匹配，可显式准用本职责下全部合格的基本工资计划，也可限定一组计划。采用全部合格计划意味着符合条件的新计划也能进入候选，委派上限须覆盖这一范围。“某员工适用哪项制度、月薪应落在哪档或年薪应取哪项定额”由 M09 按业务日核验。M10 的工资核算配置另有身份。计划范围留空不能解释为全权。[X02 制度适用与默认值](../../architecture/target/modules/x02.md) · [M09 采用合同](../m09/216-assignment-base-pay-contract.md#pay-adoption) · [M10 计薪归属](../../architecture/target/modules/m10.md)

其他模块接入时沿用同一组维度。例如，税务按扣缴责任和申报对象，支付按付款责任及指令。各域先指明可办理动作、范围依据和最少字段，再纳入角色目录。菜单、候选、详情、保存及导出统一调用 X03 核验各自动作，业务域负责校验对象状态及业务资格。[扣缴申报](../../architecture/target/modules/m11.md) · [工资支付](../../architecture/target/modules/m14.md) · [X03 跨域边界](../../architecture/target/modules/x03.md)

对口 HR 如按两个已知部门分工，可分别选择部门及是否含下级。若同部门仅移交个别关系或任职，目标接入以 M04 的服务归属判断经办范围。合同事项、任职事项分别按各自对象核权，薪资组、工资金额、导出及发布按原职责核权。[144 HR 服务职责](../m02/144-business-unit-and-hr-management-area.md#m02-br-146) · [036 薪资组分项验证](../../verification/036-payroll-group-authorization.md)

## 3 分配、变动与收回

<a id="x03-scn-004"></a>

**X03-SCN-004 将一项职责交给负责一组业务的经办人。**

1. 业务负责人明确职责、组织或人员组条件，以及需要的专业范围。X03 角色管理人发布或复用职责、范围和字段策略。部门层级、人员任职、薪酬计划及计薪归属从各自业务域取数。用条件定义员工组时标明条件和任职匹配口径，成员随业务事实变化。
2. 获授权的管理员在「设置 → 安全管理 → 授权」选择经办账号、职责、责任范围、本职或代理及期限。系统按委派上限提供选项并在保存时复核**整项规则**。例如，只能委派一个部门的管理员，即使今天全公司的工资经办样本都来自该部门，也不能授出全公司范围。取消返回原账号，零新增授予。
3. 经办人从正常业务菜单办理。当前权限决定能访问哪些对象，业务日期决定采用哪份任职、工资或制度记录。组织调整按有效归属改变此后覆盖的人群，无须给每个员工重发授权。调出原范围或新任职未命中时失权。再聘后重新匹配新任职，符合现行组织规则时可纳入，旧的定向许可只对应原任职。
4. 管理员按份调整或收回职责。本职和代理各自完整时，撤其中一份后另一份继续有效。角色当日的动作和字段上限自动适用于已有授予。扩大某份授予采用的范围策略须显式采用新范围版本并重核委派上限。写入在业务事务内复核当前权限、目标及所依赖的范围事实。历史保留当时的核定、经办人、依据和回执，查回按当前读权。[028 授予生效与收回](028-local-account-and-authorization.md#x03-br-005) · [历史与必要审计](../../adr/128-authorization-evidence-removal.md)

人员或任职的定向查询沿用 030 已交付的对象与原授予。直接指定任职时，再聘后的新任职须单独授予。日常负责一个部门的经办人可以分别获授按部门匹配的任职查询和工资查询，调入或再聘的任职命中两份范围即可读取。办理仍须独立的办理权与准用计划。名录识别、核定历史和 M10 工资分别核权。[按部门匹配任职](028-local-account-and-authorization.md#assignment-population)存量定向办理权继续只覆盖原目标。客户提出个案代办要求时，先核对现有限时代理能否表达，再评估是否需要独立例外。[030 查询验证](../../verification/030-assignment-base-pay-access.md) · [216 定向查询](../m09/216-assignment-base-pay-contract.md#6-指定任期查询) · [031 薪酬经办接入](../../archive/plans/031-assignment-base-pay-write-access.md)

## 4 路线图接入与验收

基本工资经办员可分别发布首次定薪、调薪、更正或撤去职责。重新采用计划时须在同一职责列明采用权。发给每名经办人的部门、实际职级和准用计划逐份保存。同一人按不同部门负责不同计划时分开发放。工资核算员可按一份薪资责任主体、工资定义及具名薪资组的组合逐份发放本职或代理。查询和试算都须完整覆盖工资期内每个有效段及其分摊组。[工资授权办理](028-local-account-and-authorization.md#8-发放工资核算职责)[基本工资经办实测](../../verification/031-assignment-base-pay-write-access.md)

| 顺序 | 合同及责任 | 如何判定接入 |
| --- | --- | --- |
| 核对现有基础 | 027 至 030 提供账户、委派、版本、本职与代理、部门和岗位样本及定向查询。500 提供人员与任职的分工。 | 复用已有授权记录及来源。用部门、从属岗位和多任职名录对照粒度。定向查询的验收只证明原查询范围。[028](028-local-account-and-authorization.md) · [500 路线图交接](../../archive/plans/500-personnel-roadmap.md) |
| 对照薪酬制度与工资原笔 | 210 定义薪酬制度配置，214 接入个人基本工资。M09 分别维护制度记录和个人核定。 | 查计划、查制度金额、查个人金额、办理新核定分别核权。已有核定及原采用按现权查回。[210 制度路线图](../../archive/plans/210-compensation-configuration-roadmap.md) · [214 个人工资计划](../../archive/plans/214-assignment-base-pay-rollout.md) |
| 031 首次按责任范围办理 | A 牵头 X03 的范围与授撤，M02/M04 提供组织和任职事实，C 核对 M09 计划与工资保存。 | 一次授予覆盖同组多人的合格任职。人员进入或离开范围、隔离主兼岗、计划限制和保存撤权竞争均可复验。[031](../../archive/plans/031-assignment-base-pay-write-access.md) · [交接 #52](https://github.com/jacksonlee411/CHNHCM-P/issues/52) |
| 223 承接基本工资来源与试算 | C 第一阶段已记录月薪、年薪一次保存、自动下发和试算的本地验收。工资核定和计薪各有自己的业务权限。 | A 已核对撤权与工资保存的三种先后，C 已在固定工资环境复核两岗原件并登记。[031 工资端复验](../../verification/031-assignment-base-pay-write-access.md#c-t04) 薪酬后续实施统一按 [321](../../plans/321-mainland-payroll-peoplesoft-roadmap.md) 推进。[223 阶段与实测](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/plans/223-compensation-payroll-roadmap.md#stage-one) · [031 两会话实测](../../verification/031-assignment-base-pay-write-access.md#4-两会话工资保存) |

工资查询和试算分别核验金额读权、运行权、任职信息与原核定。225 接入后，查询、试算和任职归组可选企业或指定计薪任职。薪资组维护和成员日历可选企业或指定薪资组。工资定义、建期和共享项目对应按企业配置职责办理。各职责沿用角色、范围与字段策略。工资金额是查询清单中的独立字段。核对支付主体还须具备法律实体名称读取及主体用途校验权。工作台、试算提交、历史和原号查回由 M10 逐岗复核当前权限。[角色目录及范围约束](../../../internal/contexts/access/application/management.go) · [225 分项验收](../../verification/225-payroll-product-acceptance.md)

下列为联合验收预期。产品实测时分别记录角色、所属域的有效事实、办理结果和回执。

| 验收情形 | 允许结果 | 必须拒绝或保留的结果 |
| --- | --- | --- |
| <a id="x03-ac-009"></a>**X03-AC-009 一份组织职责覆盖多名员工** | 两名员工在同一负责部门，两份合格任职均可办。新调入一名后同一授权覆盖第三人。 | 调出唯一负责范围后旧表单不能保存。仅本部门的职责不含下级，显式含下级后才覆盖子部门任职。 |
| <a id="x03-ac-010"></a>**X03-AC-010 多职责和多任职** | 同一 HR 可维护甲部门、查询乙部门。一个人的主、兼岗归不同部门时，分别按实际归属和所办动作取权。 | 乙部门查询不能与甲部门维护拼成乙部门维护。对计划 A 的调薪与对计划 B 的首次定薪也不能拼成对 B 的调薪。 |
| <a id="x03-ac-011"></a>**X03-AC-011 同一批工资经过不同职责** | 制度维护者可查获准的薪带。薪酬经办人在负责范围内保存实际任职的工资并取得原核定回执。核算员可在获准配置内对获准成员试算。 | 只有薪带维护权时看不到个人金额。只有工资核定办理权时无法运行试算。本次试算所需成员或金额字段失权时拒绝该次提交，受限金额不能从结果或合计披露。 |
| <a id="x03-ac-012"></a>**X03-AC-012 调动、撤权与历史** | 先合法保存再撤权，原核定及回执各保留一份，原经办人按当前读权查回。仅撤代理且本职完整时仍可办。 | 最后一份权限先撤销或在等待时到期，旧单保存增加零笔核定、零张成功回执。读取旧日期不能恢复失去的范围。 |
| <a id="x03-ac-013"></a>**X03-AC-013 管理权、查询与导出** | 委派人可按上限识别获管职责。报表使用者按范围和字段查看结果，具备导出权者可交付获准选集。 | 越界委派零新增授予。只有安全管理权不能查看个人工资。导出选集中的必要成员失权后零文件，受限对象不能从计数推知。 |
| <a id="x03-ac-014"></a>**X03-AC-014 规则人群与再聘** | “运营部且实际职级为 P5”覆盖同时满足两项条件的任职。兼岗的 P5 生效后单独命中。再聘按新任职判断。[031 跨日样例](../../archive/plans/031-assignment-base-pay-write-access.md#same-assignment-grade) | 同人运营部任职为 P4、另一部门任职为 P5，两份均不命中。旧任职的定向许可不能转给再聘的新任职。 |
| <a id="x03-ac-015"></a>**X03-AC-015 计划准用与工资资格** | 同一任职在业务日适用两个基本工资计划。准用其中一个计划的职责只列该计划。显式准用全部合格计划的职责可列两项。 | 有权采用某计划，但该任职在业务日不适用，不能选用。计划与任职均合格但月薪超过适用薪带时，由 M09 拒绝本笔核定。 |
| <a id="x03-ac-016"></a>**X03-AC-016 共用角色，分别承担数据范围** | 小王管运营部、计划 A，徐宁管研发部、计划 B。一次角色改动自生效日起对两人各自在原范围内求权。只改派或收回小王的一份，徐宁仍可用原范围。 | 角色新增依赖另一对象的动作，个人尚未取得所需对象范围时，两人均不能使用该动作。原授予及原办理回执可按现权查回。 |

## 5 行业做法取舍

2026-12-01 核对两套产品的官方设计文档。PeopleSoft HCM 9.2 将页面操作和行数据范围分别配置。对有任职的人员，标准范围包括部门树、业务单元、公司、工作地点、公司与发薪组组合，以及按规则建立的群组。本项目采用可复用的功能分工与专业范围，由所属业务域提供范围事实。[PeopleTools 页面操作权限](https://docs.oracle.com/en/applications/peoplesoft/peopletools/8.63/security-administration/setting-page-permissions.html) · [PeopleSoft HCM 数据权限](https://docs.oracle.com/cd/G20540_01/hcm92pbr51/eng/hcm/hhaf/UnderstandingDataPermissionSecurityforHCM-e32975.html)

Oracle Fusion Cloud HCM 用数据角色组合工作职责与数据安全范围，并建议优先按 HR 责任范围管理人群，减少角色和范围定义的数量。支持任职级安全的业务可按任职匹配实际责任，工资核算定义另有可复用的安全范围。本项目采用这种分工，同时沿用 028 的完整授予及 213 的直接生效规则。[Fusion 数据角色](https://docs.oracle.com/en/cloud/saas/human-resources/faqbs/data-roles.html) · [责任范围最佳实践](https://docs.oracle.com/en/cloud/saas/human-resources/faqbs/best-practices-for-data-roles-and-security-profiles.html) · [任职范围](https://docs.oracle.com/en/cloud/saas/human-resources/fawhr/assignments.html) · [工资核算范围](https://docs.oracle.com/en/cloud/saas/human-resources/faigp/create-payroll-security-profiles.html)

本机 PeopleSoft HR91 的「HR Administrator → 许可权列表」和「核心行级别安全性 → 安全性访问类型」分别展示工作职责与数据范围。客户配置范围时先定业务对象，再列可用条件和取值。分配职责后可以查回所用的角色及范围。薪酬计划准用见 035，逐份授予与工资保存分别见 028、031。菜单、原记录与原型调整见 [033 本机实页复评](../../archive/plans/033-access-management-prototype-design.md#ps-local-review)。

<a id="x03-payroll-group-batch1"></a>

## 6 薪资组读取、试算与撤权 · 321 第 1 批 F

本节是 F 的范围条款，细化本目录的工资核算职责及 AC-011、AC-012，不替换 [028 完整授予和历史](028-local-account-and-authorization.md#x03-br-004)、[028 工资职责发放](028-local-account-and-authorization.md#8-发放工资核算职责)或 [221 试算与原件](../m10/221-award-delivery-adoption.md#two-calendar-trial)。本批从公共主线 `96be6916` 开始。核算员、查询者是合成验证角色。任职更正、工资日历结果和逐人项目资格分别由 E 与 C 交原件，A 持有术语、入口和返回。此处的「组 A」「组 B」是两个薪资组，不是协作分支。[派工 #147](https://github.com/jacksonlee411/CHNHCM-P/issues/147) · [519 实施技术规格](519-payroll-group-access-contract.md)

### 6.1 来源与项目采用

核对日期为 2026-12-11。Oracle HCM 当前公开目录为 **9.2 Update Image 56**（Global Payroll，2026 年 11 月）。本地 HR91DMO、PeopleTools 8.52.11 沿用已登记的现场原件，F 本次复读其可定位样本和 CubeBox 固定版采集，未重新登录 9.1 办理工资或模拟撤权。9.1 查到的配置、已保存任职和历史工资分列，不把配置展示当成一次运行或权限实测。公开手册描述的是原厂能力及可选配置，不替代 P 仓实际授权。[Oracle 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [本地 9.1 实物索引](../../verification/320-mainland-payroll-review.md#native) · [CubeBox 008、108 固定来源](../../verification/320-mainland-payroll-review.md#cubebox)

| 原能力与实物 | 源系统办理与可证结果 | P 仓采用及业务理由 |
| --- | --- | --- |
| G02 CORE-004／029，`GP_PYE_DATA`、`JOB_DATA`「薪资」与 `GP_PYGRP`「薪资组名称」「默认」。008 的 `core-payeedata`、`core-paygroup`，108 的 P01 | 9.1 `K6002/0` 2008-01-01 行选 Global Payroll、`K6CHNMONTH` 和支付实体 `K6CHNBI`。组配置有同组默认资格、排班和折算等设置。9.2 的 Pay Group Name、Defaults 明确同组共用支付实体及频率，任职可逐人覆盖资格默认值 | 沿用稳定词条 PayrollGroup「薪资组」。M04 提供具体任职及起止，M02 提供薪资责任主体资格，M10 维护定义、归组、实际日历及当次采用。按任职核每组，不能因是同一人或同一支付主体就跨组。HR 服务归属不自动成为计薪范围。[9.2 分组及默认](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-pay-groups.html) |
| `GP_RSLT_CAL_RUN`「收入和扣减」，以及 9.2 `GP_WC_USR_PYGRP`、`GP_RSLT_ADM_SETUP` | 9.1 已保存的 `K6002/0`、`K6CM06M01` 的第二本日历 `K6CM06M01JANPAY` 可追工资项目和结果，但不能证明该角色可运行或撤权。9.2 的 Work Area User Access 可向管理员配置组，Administrator Results 可按角色配置页面和要素。两页不是一套提交时撤权协议 | 取“职责与数据范围分别控制”，不移植 PeopleSoft 页面权限、组默认或结果列表配置。P 仓用 Go 当前权限裁剪原号、金额、列表及可反推合计，试算和封存、发单分开。[工作区按组分配](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/define-paygroups-page.html) · [管理员结果](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-administrator-payroll-results.html) |
| 关联 CORE-028／035，9.1 `GP_ELIG_GROUP`、`GP_ELEMENT_GROUP` 与 `GP_ED_PYE`。108 P03 的 `K6CMONTHLY`、P04 的 `CN EG EARNINGS`，008 的 `ops-element-assignment` | 本地可见资格组包含元素组，元素组区分按受款人指定与由资格组解析，另有具名任职的元素分配和起止。未用该本地样本核算本批主兼岗或逐人津贴反例 | 本仓的工资访问权回答“经办人可读或可做哪次动作”。同组员工是否可计某项目是 C 的业务资格，由 M09/M10 核个人分配和实际资格、在原工资采用中留凭据。F 不为该规则新建安全角色或把获权当作计入。当前主线组级 `REGULAR`／`BASE_ONLY` 不能表达同组仅某一任职的逐项排除。[9.2 任职覆盖](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/understanding-payroll-system-pay-group-assignments-payee.html) · [C #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148) |

### 6.2 业务规则与验收预期

<a id="x03-br-009"></a>**X03-BR-009 读到本组的原工资。** 有实际任职查阅、M10 入口读取个人基本工资资料所需权限、原核定历史和本组工资金额读权的查询者，从「工资 → 工资核算 → 工资工作台」查获权任职、该工资期及原试算行。对照两组时保持这些独立前置相同，不混入企业或指定任职的 M10 金额或试算职责。当前期工作台按实际计薪归属，原试算按原采用的具名组，二者都用查阅当时的权限。原工资号、来源、期间及金额不得从隐藏行、试算回执、重放、计数或其他组的详情带出。保留能读的单组金额，只有所有计入的任职、金额及当期可比原稿均可读时才展示跨岗合计，禁止拿局部和冒充全额。计划、薪标、职级、原核定及人员识别仍按各自来源权，工资组读权不自动放开这些对象的独立入口。

<a id="x03-br-010"></a>**X03-BR-010 仅对齐权的当期范围试算。** 指定任职和工资期后，M10 对期间内业务实际覆盖的每个有效段、分摊组和纳入该次试算的额外计薪归属逐项核读金额及试算动作。不同组可分别授予。单份授予缺的动作、金额或归属不能拿另一组的权补足。任职、主体用途、日历、核定、采用和项目资格另核，满足授权不是试算必然成功。成功保存试算号和当次采用，不形成正式应付、封存、发单或支付。本批不改其独立动作和保存边界。

<a id="x03-br-011"></a>**X03-BR-011 按份撤回与旧入口。** 由有权安全管理员从原授权收回，经办人不需重新登录，业务服务在当前请求按现权判定。已开主岗且仅撤主岗试算权，旧页面提交须由服务端拒绝，试算、对应结果及业务副作用零新增，仍可按主岗读权查原行。原件已成功的历史事实保留，能否重送写动作或读取原结果分别核权。再撤 B 的读取权，回到菜单、查询列表、直接重开已验证能读 B 的原试算及归组原件书签，并按原号读 B，均不得显示兼岗原行、金额、跨岗合计或失权字段。保留 A 的查询、金额和返回落点。不承诺撤回人已经看过、已离线保存的资料。

| 对同一合成人员、两份并行任职的权限 | 现行期应可读 | 现行期可试算及反例 |
| --- | --- | --- |
| 只读者，A 的金额读权，无试算 | A 原行 8,000.00 元。B 原号、800.00 元及 8,800.00 元合计不可见 | A 合法格式的提交也须拒绝，零试算 |
| 核算员，A 的读及试算，无 B 授予 | 同一 A 原行。列表和 A 详情均不披露 B 或合计 | A 可新试算。对确实存在且具备业务前置的 B 提交被拒，零 B 试算 |
| 独立补授 B 的读，再补授 B 的试算 | 两岗当期可比原行已存在时分别可读 8,000.00／800.00 元，可读 8,800.00 元 | 仅有 B 读权时不得试算 B。齐权后可试算 B。B 兼岗以 2,200 × 8／22 得 800.00 元。独立原试算不新增正式应付 |
| A 与 B 均已打开，先撤 A 试算，保留读；再只撤 B 读取，保留其余职责 | 撤 A 试算后 A 原件仍可读。撤 B 读后，A 原件仍可读，B 原件、状态、金额和合计不显示 | 用撤权前已打开的 A 页面提交，服务端拒绝且写入为零。B 即使仍有运行职责也不能用它恢复读权或试算 |

**历史与日期对照。** 任职今归 B 不给 B 读者旧 A 原件，仍管 A 的读者按原归属可追查旧 A。期内虽无工资金额行、但原范围事实有 B 有效段时，不得仅按有金额的工资行确认整笔可读或可办。只改计划支付日不得改变所属期、组、8／22 及 800.00 元，新旧原号各带自己的支付日和日历修订。待重算的原件保留原金额，跨岗合计只在所有最新的可读原稿均就绪时显示。上述边界沿 036、225 及 221 已有规则，C 的资格与任职更正另在本批组合中验。

用 225 的四月双日历结果与 319 的原行及历史撤权复核，新的授撤和写入只进任务隔离库。组范围、依赖以受测原号和实际授撤时刻为准，表中金额是独立预期。样本二「同组甲可计、乙不可计」从 C 的项目资格原件验，不作为 X03 角色断言。[225 双日历](../../verification/225-payroll-product-acceptance.md) · [036 具名组与撤权](../../verification/036-payroll-group-authorization.md) · [319 工资原行](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710) · [319 X03](https://github.com/jacksonlee411/CHNHCM-P/issues/128)

<a id="x03-payroll-input-batch2"></a>

## 7 计薪规则、一次输入、来源及结果访问 · 321 第 2 批 F

本节为 #160 经独评的业务规则。现行实现核对基线为 `main@a710b2c6`，联合业务用 `main@fdd472e3` 的 322／323。按实际实现和验证确认权限是否已可用。C 持有规则、处理顺序、一次输入及工资采用。E 持有确认的出勤、缺勤和福利事实，A 持有工资侧页面入口及返回语义。授权是业务办理的必要条件，不决定是否纳入工资、是否可结算或按什么规则取整。[322 联验业务规则](../m10/322-payroll-input-batch2-business-scenarios.md#m10-ac-011) · [323 联验技术规格](../m10/323-payroll-input-batch2-integration-contract.md) · [F 方案独评退出](../../verification/520-payroll-input-access.md)

### 7.1 实物、词形及取舍

2026-12-12 复查 Oracle 官方当前目录为 HCM 9.2 Update Image 56。X1 的 HR91DMO 为 HRMS 9.1；F 从 CubeBox `2deaf927` 核 008／108 的既有登记，摘要前缀 `9240ebba27bc`、`14064683fb11` 与 P 仓 320 一致。008 的个人输入证据只到搜索。A 在 X1 本次另从既有演示行打开个人及按日历两个编辑页，实见 N／Z／A／O 四种操作，按日历页还有独立数量口径及来源；未保存或计算。这是 A 的实机取证，不是 F 重跑或本批产品证据。产品词形按 A 的受评「一次计薪输入」「附加／覆盖／本实例按零计算／停止处理」，撤行仍是独立维护职责。[Oracle 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) · [本机与 CubeBox 取证](../../verification/320-mainland-payroll-review.md#native) · [A 本次编辑页取证](https://github.com/jacksonlee411/CHNHCM-P/issues/161#issuecomment-7628167259) · [320 的原能力索引](../../reference/320-mainland-payroll-coverage.csv)

| 来源 | 能证明的对象、字段或结果 | 本项目采用 |
| --- | --- | --- |
| G05 CORE-024／033／036，008 `ops-positive-input-open`、`ops-positive-input`，`GP_PI_MNL_ERNDED` | 9.1 「一次性（实际输入）」仅见搜索及无样本，不能证明填报、同项多实例或撤行。108 的 P01 有用实际输入覆盖资格的设置。Image 56 的单人 One Time (Positive Input)、同组同日历 `GP_PI_GRP_ERNDED` 和 `GP_PI_SRCH` 将人员、元素、薪资组、日历与输入值关联。编辑区分输入实例和处理动作，按日历页可改不可删除，搜索可显示输入金额 | 输入金额是一次输入本体，不是已算工资。取实际任职、目标日历和输入值的区分，不照搬搜索可见字段或继承 PeopleSoft 的角色放行。撤行保留原修订，不能并入改金额或采用源系统的删除假设。输入维护人员无需已获工资金额读权，工资只读人员不能办理输入。[Image 56 输入维护](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/entering-positive-input.html) · [输入搜索](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/searching-positive-input.html) |
| G06 CORE-006 与 `GP_RSLT_CAL_PI`／`GP_RSLT_RUN_PI`，`GP_RSLT_CAL_GPI` | 9.2 的结果页能区分员工手工、假勤、可付时间和处理列表生成的来源。9.1 既有 P 仓材料能证工资和缺勤是不同日历原件，不证明本批的来源角色、撤权或异步消息结果 | 以真实来源事实、版本及其现权为准；实际确认量与计划、额度、余额分别查。工资采用保留原指针，不因金额或同名元素相等而扩大源端读权。[Image 56 输入结果与来源](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/viewing-positive-input-results.html) · [223 结算实测](../../verification/223-settlement-reconciliation.md) |
| Image 56 HR Security 与 Element Security | 人员安全、元素可用性和组件入口各有条件。手册不是本仓提交时授权、字段裁剪或旧书签撤权的证据 | 人员识别、权限、项目资格、真实来源和结果金额各自判断。借鉴多层条件，不引入同名数据范围、额外审批或第二套计算／授权。[人员安全](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/hr-security.html) · [元素安全](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/element-security.html) |

### 7.2 业务规则与可复验预期

<a id="x03-br-012"></a>**X03-BR-012 计薪规则配置独立受权。** 规则维护人可在获权薪资责任主体和工资定义下查看、保存覆盖全部实际影响组的新规则版本。按原、新生效日期查处理列表及其间接引用所覆盖的实际配置、期和具名组。只覆盖 A 不能修改也会影响 B 的共用规则，B 眼下没有工资金额也不能省略。不同日期、规则与处理顺序留各自修订，已采用的原版不改。规则配置、既有工资期及项目映射职责分别发放，不授一次输入、工资或试算权限，规则的实作后果和循环拒绝由 M10 处理。

<a id="x03-br-013"></a>**X03-BR-013 分离一次输入读取与三种办理。** M10 从实际任职、确切目标工资日历及其修订、元素、日期范围和处理指令定位每一笔。X03 核该指令依 M10 合同实际触及的每个组、有效段和实例。无结束日不授同月其他日历或未来工资期，也不能以所属期或支付日代替日历。没有金额的有效范围仍须核权。输入维护人从独立正常菜单查获权对象，无需工资或核定金额读权。送交、更正、撤行分别授予，有输入读权才按原值办理。始终按 M10 定义的可更正内容和实际变更字段核权。若 M10 允许保留原输入号并移动目标，原任职／日历／元素／适用段及新目标都须获权，在同一事务核两边且保留原修订及旧采用。不允许更正的内容不会因获权而变成可更正；C 定义业务错误和合法命令，更正与撤行都核原范围及当次实际影响。覆盖指向 C 解析出的确切常规实例。退回未保存表单不产生成品，试算、封存、发布和付款各沿原职责。

<a id="x03-br-014"></a>**X03-BR-014 工资结果、原来源和差异各按现权。** 工资只读者按原工资行真实归属查获权金额，并不因此读到一次输入、确认假勤量、福利个人费用、规则全文或 M09 历史依据。来源由原所有者核实际任职、事实日期／期、对象、类型及原修订，再按当前来源读权与字段返回。可独立授给 M04 的实际任职，不以该任职已归工资组或扩大为企业权为条件。福利参与按人，个人确认费用必须明确原给薪任职与任职来源修订；同人另一岗、参与记录和单位承担不授个人费用读权或采用权。工资重演用不变原稿，向调用者返回前另核对应来源和字段。直接链接、封存候选与结果、办理回执、重放、筛选计数、合计及比较的两版明细都按对应原件核权。一边工资不可读，不返回可反推它的差额或局部和。有工资读权但无某个来源读权时可见已获权结果，不同时返回该次原单价、覆盖量、可反推的中间值、来源号、相关受限状态或链接。待补时只给对本次办理必要的状态，不列无权来源的实际值、状态或原因。来源读权仍通过正常任职入口使用，不附赠工资及办理权。

<a id="x03-br-015"></a>**X03-BR-015 旧页和同号重送照当前权限。** 管理员按原授予收回指定读或办理权，无须经办人重新登录。仍打开原件的经办人从旧页以合法参数送交、更正或撤行，服务端已失权即拒绝。两份都覆盖 A、但一份只能改量另一份只能改值，不能拼成一次同时改量和值的命令。已成功输入先验证同号重送返回同一原件，撤办理权而仍能读时拒绝同号写但保留获权读；单撤输入读后拒绝该输入重送，旧回执、原号和返回入口不再回显已失权字段。批录可单独补办已知失败行，每次按当时权重判；结果未知先按原号查，成功行不重建。由仍获权的经办人核对原输入、修订、业务回执、采用及工资结果无新增或变化，安全审计不是业务结果。不同来源同名同额仍是两个原号，不能用金额决定权限或去重。

| 具名合成对照 | 独立预期 |
| --- | --- |
| A 组输入维护人有四月本岗输入读及送、改、撤；没有工资金额、试算和来源职责 | 可送交 300.00 元输入并按原号更正、撤行，旧值及修订仍按输入权查回。知道同任职 8,000.00 元原工资号也打不开工资结果。已开表单后只撤更正权，合法请求失败且业务版本、成功回执、采用和工资结果均零新增，保留可读的原输入。 |
| 同组工资只读人有既有工资页所需任职前置和 8,000.00 元原工资行，没有输入动作 | 正常菜单可读原钱，不会查到同人、同日的输入或操作。向有效对象送交或撤原输入均拒绝，无成功回执。新增另一同名同额输入不能让第一份原号或另一组工资可读。 |
| A 组核算人可读并试算工资，同时只获本岗的出勤数量读；在 B 无对应结果或来源权限 | 可查 A 原工资和确认 22 天，无福利实扣引用和原值。工资页不因缺福利源端读取权阻止已获权的试算。撤出勤读后可读 A 工资但不能从旧来源书签查量；撤 A 工资读后工资旧书签也拒绝。保留两组齐权的 8,000.00 + 800.00 及撤权回归。 |
| 同一个四月，同任职的 A、B 日历不同；A 维护人有 A 规则及输入权 | A 单独覆盖 300 元可办。对 C 已判定业务合法的 B 目标或实际触及 B 段的命令，有 A 无 B 时拒绝，原覆盖不变；C 允许移动时另核双组齐权会保存同原号的后继、只获原或新一边均拒。对合法的同日历同范围单独验证停止后无行、撤止后恢复 300 元。B 段没生成工资行也不省略共用规则的新旧影响核查。 |
| 一份有效 M04 任职尚未归工资组，仅获 Worktime 出勤读取；同人另有兼岗 | 管理员可向该实际岗单独发放来源读取。本人具正常任职识别权可读该岗当期与原版，不显示办理、工资、无权缺勤原号，不可读兼岗。个人费用的对照另用实际给薪岗，同一原件本人获权读 120→140 两版，无权的同人兼岗等额费用不可读，单位份额不能冒充个人扣费。 |

[520 实施技术规格](520-payroll-input-access-contract.md) · [519 第 1 批归属与撤权](519-payroll-group-access-contract.md) · [221 当期及原采用](../m10/221-award-delivery-adoption.md) · [#160 F 原单](https://github.com/jacksonlee411/CHNHCM-P/issues/160)

<a id="x03-br-016"></a>

### 7.3 X03-BR-016 福利单位承担额单独授权

[AC-010](../m10/322-payroll-input-batch2-business-scenarios.md#m10-ac-010) 的参与按人，费用按该人实际给薪任职。两个任职不得各自复制一份参与或费用。安全管理员从「角色」选择指定来源任职或显式企业范围，分别发布费用读、确认、更正、撤回职责，再从「授权」发放及收回。查阅或办理单位金额需选择「福利单位承担金额」。迁移不向已有授予追加字段。委派只能在本人获准的同一角色定义及现行配置内发放和转委派。企业费用角色和指定来源任职角色均适用。只授参与、个人扣费、来源经办记录、工资或同人另一个岗位，均不得取得本岗单位份额。[授权实现与原件](520-payroll-input-access-contract.md#benefit-employer-amount) · [费用规则](../m07/411-confirmed-worktime-benefit-source-rules.md#m13-br-411)

| 经办任务 | 所需现权和独立预期 |
| --- | --- |
| 当前、旧原件和办理回执 | 个人金额和币种为最小费用读。另获单位读才看该份费用的单位额。审计另授。无单位读时隐藏单位额、可反推的合计、差额、明细和错误回显，不以零替代。工资采用和个人来源查询始终只取获权的个人部分。 |
| 首次或撤回后再确认 | 明确填写两额，允许明确的零。须两额可读且一份确认授权可写两额。后者沿同一费用原号，核实际撤回修订。不能把缺失值当作零，不能跨岗拼授权。 |
| 更正 | 按确切前版带回获权原值。只改个人额时，可只提交个人额，需个人读和更正写，单位额从锁定前版照原值保留。涉及单位、依据或整份重提时需双读和一份更正双写。原样重提单位额也须有权。不得换人、换参与、换月、换用途或换岗。 |
| 撤回及重试 | 撤回单核动作及个人读，金额写字段为空。保留参与、旧费用及旧回执。已开页面和同号重送均按现权。只撤单位写，原有获权读取不变。只撤单位读，仍可查获权个人部分。两种情况都拒绝双额旧表单和双额同号重送，费用、修订和成功回执零新增。复权同号取当时成功修订。 |

以 2027-04-20 同人甲乙两岗验证。甲一份参与、一个四月个人缴费用途，单位 80.00 元，个人明确 0.00 后更正为 120.00、140.00 元。按旧号查原 120.00 元，个人扣费增加 20.00 元。未参与、仅参与和仅单位承担三种场景均无个人扣费新增。乙无此项扣减，既不能按乙查甲，也不能在乙重建甲费用。按读、只撤单位读、只撤单位写、复权分别核当前、历史、重送和拒办计数。另用独立业务键先确认个人 120.00、单位 80.00，整份更正个人仍 120.00、单位变为明确的 0.00。再仅改个人到 140.00，最新单位仍为 0.00。各次原件和同号回执依次是 120/80、120/0、140/0，前两版个人扣减相同。只撤单位写后仍可按申请号查已有获权结果，不能重送双额写。只撤单位读后仅见个人部分，双额命令仍拒。[D 核定](https://github.com/jacksonlee411/CHNHCM-P/issues/160#issuecomment-7672466771)

<a id="x03-first-business"></a>
## 8 第二批首次办理的最小业务授权

[321 收尾分工](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#4-六分支并行与交接次序) · [F 原单](https://github.com/jacksonlee411/CHNHCM-P/issues/183) · [520 技术条款](520-payroll-input-access-contract.md#x03-first-implementation)。基线 `36173140`。本节补充 [028](028-local-account-and-authorization.md) 可由初始安全管理员发布的职责。尚未实测的动作以方案为准，不能据此声称空库已办成。

### 8.1 原件与项目取舍

[本机 HR91 实页记录](../../archive/plans/033-access-management-prototype-design.md#ps-local-review)中的 HR Administrator、许可权列表 HCCPCO1500、添加、仅显示、行安全性列表和安全性访问类型，分别对应角色、可办动作及业务范围。2026-12-15 核 [Oracle 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) 为 9.2 Image 56。[Application Fundamentals 的数据权限](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/understanding-data-permission-security-hcm.html) 区分有职务与无职务人员、部门预算和部门定义。项目沿用职责与数据范围分开、无任职者可被单独选定的原则。未首聘档案不推定为 People of Interest，不从部门反查。沿[原仓调查索引](../../verification/320-mainland-payroll-review.md#native)及第 7 节的计薪取舍，既有核算样本不证明空库首办。人员使用、证据及保全遵从 [503 第 1 节](../m01/503-person-registration-design.md#1-所有权与持久事实)，天数由客户显式配置，不套学习库默认或推定法规期限。

### 8.2 办理与反例

<a id="x03-br-017"></a>**X03-BR-017 初始授权。** 空库的 admin 仅有管理权。在「设置 → 安全管理」新建普通账号，在角色页分别发布范围、字段、角色，在授权页选实际经办及期限授予。首办不委派新管理权。来源经办在本实例导入固定国家目录，另给法人经办所需国家读取。未授权启动跳过，获权后重入不重复建件，撤回后即使已有数据也不能重新导入。实例直管账号、企业或部门职责均不能替代该范围。跨实例一律拒绝。

<a id="x03-br-018"></a>**X03-BR-018 用人和职务。** 按企业建法律实体，甲具有用人及薪资责任两项声明，前者覆盖任期，后者覆盖组期。乙只有代付资格，不能作薪资责任主体，新增组为零。按顺序建业务单元、首部门、职类、职务系列、职级及明确允许该级的职务，配置员工入职仅按职务。配置、查阅、按期核对可分授。单独给反例经办追加职务允许职级变动权。独立职务中途不再允许该级时，旧预览不能首聘。主样本当天已在任且持续覆盖 2027-04，未来到岗者另验。

<a id="x03-br-019"></a>**X03-BR-019 人员政策。** 客户部署管理人员从受控升级器首次登记及换版。每版列明登记和入职身份核对用途、人员档案、材料和联系方式三组普通与证据天数、政策截止时刻。普通期限为正，证据期限至少等于普通期限。按政策最后可用日推算的三组截止均须能以四位年份准确保存和回读，不能截断或溢出。改号决定能否长期有效是独立政策，本次初始不允许，后续保留原值。证据与保全仍按原人、原来源、类别及专项资格逐项核，不能延长普通使用。缺失、到期或终止后停止新登记和首聘核身，普通名录、详情、原号和普通历史均不可见，旧回执和同号重送只保留获准结果状态。管理候选独立按管理范围及原普通期限显示姓名和现号，不赋业务读权。新政策生效仅在仍有现权且原普通期限内恢复普通查阅。换版保留旧政策原件与既有人员已记的期限，不据此恢复过期数据、发业务权或复授。误配以原版号追加纠正或终止，历史不删，重送原申请查原结果。

<a id="x03-br-020"></a>**X03-BR-020 首聘。** 登记人可凭同份姓名和主要证件写权限登记合成护照，不要求先有人员，不授证件明文读取。结果由原入口按现权投影。安全管理员用姓名及现号辨认同名未任职人员，分别给首聘经办授指定人员名录识别和身份核对。在范围策略选「直接首聘」，指定人员、用人单位及部门三者齐备方可保存。受控部署仅向已有企业配置正式首聘规则。重办保留原规则，不补建账号、目录、管理资格或业务权，不可借用开发夹具。首聘经办采用有效的直接首聘规则和任用通知，核对身份、用人用途、任职规则及全段职级。错人、错单位、错部门、拆分字段、过期或撤权后旧页再办，均不得新增关系、任职及采用。本次专用办理和历史仅限按职务直接首聘，不能借给按岗位入职、再聘、录用转入职、调动及其原件。首聘原件历史与办理权分开，原件另核任期查阅。能读回执不当然能读原档。

<a id="x03-br-021"></a>**X03-BR-021 首薪与撤权。** 无已有薪标也可按企业建立同级人民币月薪带 6,000 至 10,000 元，计划经办仅引用薪标身份，定薪人按部门、个人职级和指定计划核定 8,000 元。错范围、缺实写字段或页面打开后撤创建权，新增薪标为零。沿第 6、7 节和 [322](../m10/322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance) 办理。资格排除时覆盖开关关、开、再由日历排除的应发分别为 8,000、8,300、8,000 元。经办能改输入不表示能试算。撤试算后旧页提交零新增，撤读后原号按当前权限隐藏，重启及重复初始化不复授。

### 8.3 具名环境内的显式办理

**X03-BR-017、019 补充。** 按 [D 的显式命令安排](https://github.com/jacksonlee411/CHNHCM-P/issues/183#issuecomment-7718834852)，在本机明确选择自己的客户环境，两条命令均须核本实例。部署人员配置人员政策，获权业务经办单独装载国家包。未选环境、错实例、数据库停机、已撤销业务权均须明确失败，不改默认选择，不随启动追加业务权。

<a id="x03-net-pay-batch3"></a>

## 9 常规净薪的首次授权和逐份撤回 · 321 第 3 批 C

[原单 #198](https://github.com/jacksonlee411/CHNHCM-P/issues/198) · [D 划分的范围 1](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738951627) · [520 §8 技术合同](520-payroll-input-access-contract.md#x03-net-pay-contract)。本节经[四轮独评](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739394760)，[D 已核收](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7739471903)。承接[已采纳的 522 §4.8 和 523 §6](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455)的 M10-BR-054、M10-AC-053。工资金额、所得确认和参缴义务分别由 M10、M11、M12 保存。

### 9.1 谁能办、谁能查

2026-12-15 从 [Oracle HCM 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html)查到 9.2 Update Image 56。下表复用 [HR91 许可实页](../../archive/plans/033-access-management-prototype-design.md#ps-local-review)、[X1 的 9.1 留存原件](../../verification/320-mainland-payroll-review.md#native)及 [008 索引](../../reference/320-mainland-payroll-coverage.csv)。本次核对登记、累加器和结果四份提取摘要，未登录改权或运行工资。原厂选项和本机已选值分开。[D 的 9.1 补查](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739320886)已核 CN AC SAL SUM YTD 按人、六个用户键空，历史收入及扣减 12/12、累计 20/20。个人参缴十例只见默认当日未勾选，已存有效行仍缺证。下列项目动作与字段均不据学习库推定为原厂权限，未见的官方中文名待核。

| PeopleSoft 原件 | 实际办理和证据 | 项目采用 | 差异及独立预期 |
|---|---|---|---|
| PeopleTools → 安全性 → 许可权与角色，HR Administrator、HCCPCO1500，页面「已授权」「仅显示」及添加、更正。Image 56 [Understanding Security](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/understanding-security.html) 和 [HR Security](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/hr-security.html) | 9.1 角色有 41 份列表，Salary Change Requests 页面选项可查。9.2 分 Element-level 和 Payee-level，人员限制也用于搜索、提示和报表 | X03 分角色动作、实际对象和字段。角色页发布，授权页逐份授撤 | 查本岗不附赠另一岗或来源，撤办理保留获准读取。原厂页面勾选不能证明写入时仍有权 |
| G09，工资结果 GP_RSLT_CAL_RUN 的 K6002/0、K6CM06M01 第二本日历，GP_ACCUMULATOR 的 CHN GROSS。[Defining Accumulators](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-accumulators.html) | 留存净值 5,062.41 元，五项单位费用未作个人扣款。CHN GROSS 有 15 个成员。历史薪资年累计 6,136.36 元不能证明税账键。9.2 可选 Period、Based On 和 User Key Type，并可按任职区分 | 按原计薪归属和全部参与成员核累计，独立授予期初、更正 | 调组后旧号仍核原组。仅 G1 不从月计、年计或追加差额算出 G2 |
| G11，税务登记 GPCN_TAX_REG，K6CHNBI，北京第 1/4 项。[Normal Tax Calculation](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/normal-tax-calculation.html) | 9.1 见登记，9.2 的年度累计涉及登记号和扣除项。未据旧税表算本期税 | M11 解析稳定扣缴范围、登记版、人员和所得日。税务读、评估和确认所得分开 | 只换登记号不转移读权，实际换主体 T2 须另授。工资扣税不附送税账 |
| G12，参缴登记 GPCN_PHFSI_REG，同键北京工伤第 1/30 项，2005-07-19 起。[Payee PHF/SI Setup CHN](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/overriding-employee-phf-si-deduction-information.html) | 9.2 GPCN_CONT_EE 可由福利管理员按个人覆盖，9.1 仅据单位登记。CubeBox K3–K5 原期缴费调整区分个人、单位与机构 | M12 按账户和人员核义务，个人与单位金额分开。工资实扣仅按封存用途采用 | 个人养老 800 元已含在 1,550 元内，双岗合计只扣一次。未缴时机构实缴零，工资经办不获单位原账 |

<a id="x03-br-022"></a>

### 9.2 X03-BR-022 首授和范围

隔离空库沿第 8 节建立人员、任职及薪资组。部署政策、国家包和首聘规则单列。安全管理员从「设置 → 安全管理」建普通账号，在「角色」发布范围、字段和单动作角色，在「授权」选账号、本职或限时代理及期限。按 [028](028-local-account-and-authorization.md) 逐份生效、撤销及记日志。授权不增业务办理权给管理员。新税费及反向、累计职责只由实例根管理员发放，既有委派不扩大。取消草稿零新增，误增角色生效行按原角色维护合同删除，误授终止该份，历史不删除。

在范围策略上选业务日期查当日可用对象，可选历史日。此日只用于辨认范围和复核选项，授权起止按实际授予，不替代业务办理逐段核验。先按实际责任主体分别授登记配置读和维护，普通配置员可建首份扣缴登记、参缴账户及适用政策，无须先有税账或义务。再按已经登记的扣缴范围或账户，明确选择「指定人员」及实际人员，或单独选择「范围内全部人员」。无默认全员。全员限所选登记范围或账户下该笔真实相关人员，不跨主体。没有个人登记或参加记录时，F/E 由 M04 有效任职、适用期内法定责任主体和本次登记或账户版本判定候选。只属于另一主体的人即使同在本实例也不能列出或办理。指定人员仍要满足相同资格。范围策略固定对象和人员，跨人、换范围要另授。配置读不含个人明细。目录只显示可授身份、编码、名称，不含证件、账号明文、金额。失效对象不能新授，旧授权仍可按原号撤回。实口未接的目录不开放。

<a id="x03-br-023"></a>

### 9.3 X03-BR-023 工资、税务和参缴分别办理

| 经办人与普通入口 | 本次授权 | 可区别的结果 |
|---|---|---|
| 工资工作台，甲组读者 R、核算员 K、封存员 S、反向经办 V | 按责任主体、工资定义和组授金额读。试算及拟发另授试算。准备封存同时核试算、封存、任职和历史读。确认、取消沿原封存合同。反向单授且核原件和受影响归属。工资累计查询、配置、期初、更正各授 | K 无封存不能准备。S 无反向不能冲回。V 即使有权也受履行和已确认所得约束。发布、付款和成本办理不由上述授权取得 |
| 税务入口，TR 与 T | 税务读限所选范围的登记依据、个人扣除、评估、承诺、确认和税账。维护个人身份与扣除、期初、评估、确认所得、更正各自另授 | 只读不能评估，已评估不能据此确认。确认仍须 M11 校验完整支付和扣缴凭据。不能沿凭据跳到无权付款原件 |
| 参缴入口，UR 与 U | 参缴读限所选账户、人员的关系、险种、适用期、基数及个人义务，「参缴单位承担金额」另授。M13「福利单位承担金额」只管个人福利费用，两项互不授予。维护个人参缴、核定义务、调基重核各自另授 | 可读个人份额不返回单位额或两者合计。影响单位金额的核定与重核须有该字段读权。不能据参缴权查看工资或确认所得 |

<a id="x03-br-024"></a>

### 9.4 X03-BR-024 原号和撤回

按 [D 的 SH 样本](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738876668)，其他前置齐备。R 仅 G1 可见 P1 原岗 12,000 元这类独立收入行，不见 J2 的 8,000 元、全人净薪 18,046.50 元、跨组税款、可反推的岗位净额、计数、原号和链接。全组授权后能查工资扣项，查 T1、社保账户 U1-S、公积金账户 U1-H 原件仍须各自读权。仅授 U1-S 可看该户获权个人行，不返 U1-H 原号、全月合计或可反推的差额。P2 与 P1 即使同在 G1、U1-S 也不共享指定人员权限。

仅撤办理，已获权原件仍能读，旧表单、动作回执及成功重送须按现权重新判定。撤读后拒绝依赖该读取的动作，清除旧详情、差异、缓存和受限工具提示。另一份有效且完整的授予仍可使用。两次请求竞争时，以同事务授权和实际提交顺序核结果。撤权先完成则工资、税、参缴、成功回执和事件全部零增。业务先完成则保留原件和原采用，撤权后不可凭旧链接取回受限内容。

<a id="platform-authorization"></a>

## 10 HCM 平台授权业务规则总规范

一笔业务先回答四个问题。谁以什么职责办理，办哪项业务，涉及哪份记录和哪些字段，何时按什么事实判断。只有当前能用的一份完整许可覆盖相应目标，且该笔业务本身符合办理条件，才允许操作。可选对象、可读资料、可办动作、可再委派的权限分别判断。

本节适用于接入 X03 的业务。第 1 至 4 节中的角色示例、目标分工及路线不自动成为已开通的权限。薪资组、一次输入、来源、常规净薪仍分别执行[第 6 节](#x03-payroll-group-batch1)、[第 7 节](#x03-payroll-input-batch2)、[第 9 节首授](#x03-br-022)及[独立办理](#x03-br-023)。下列例子用合成人员。落地范围按[接入表](#authorization-admission)和[验证记录](../../verification/326-access-platform.md#delivery-review)逐项核对。

### 10.1 依据与采用范围

| 可查原件 | 借鉴内容 | CHNHCM 的明确选择 |
| --- | --- | --- |
| [PeopleTools 8.63 用户、角色与权限列表](https://docs.oracle.com/en/applications/peoplesoft/peopletools/8.63/security-administration/security-basics.html)、[PeopleSoft HCM 9.2.056 安全集与访问类型](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/security-sets-security-access-types.html) | 职责和行数据范围分开配置。同一安全集采用多个访问类型时存在并集语义 | 角色复用，分配时给具体分工。同份所需条件同时满足，跨份只汇合完整结果。不能从部门许可和另一份计划许可拼出调薪权 |
| [按人员和任职记录检查数据权限](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/querying-data-permission-security.html)、[安全访问类型](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/security-sets-security-access-types.html) | 可以按雇员记录检查权限，不同访问类型可有不同的未来数据规则 | 本项目按稳定人员、关系、任职和原件身份判断。历史与未来取日分别规定，不复制原厂键值或安全表 |
| [代理的权限列表和角色](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/understanding-permission-lists-roles-delegation.html)、[代理管理](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/application-fundamentals/administering-delegations.html) | 代理关联具体事务及代理期限 | 限期代理单独发放和撤销。受委派管理员另核管理上限。未引入代理审批或代表他人登录 |
| [Global Payroll 的元素和受薪人员权限](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/understanding-security.html)、[HR 查询与报表](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/hr-security.html) | 工资项目权限与可查人员区分，报表也受范围约束 | 分开核制度、任职、金额、采用来源、结果及发布，按薪资组保护应齐备的整笔结果。扣缴及参缴另有责任主体 |
| [NIST SP 800-162](https://csrc.nist.gov/pubs/sp/800/162/upd2/final)、[SP 800-53 Rev.5 的 AC-5 和 AC-6](https://nvlpubs.nist.gov/nistpubs/SpecialPublications/NIST.SP.800-53r5.pdf)、[OWASP 授权指南](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html) | 主体、对象、操作和环境条件，职责分离、最小权限、默认拒绝和逐请求复核 | 用下列十二项业务规则确定事实、范围和反例。按北京时间取日、同刻接替、整笔回滚都是项目规则。未作合规认证声明 |

### 10.2 十二项规则和正反例

<a id="x03-br-025"></a>

**X03-BR-025 主体。** 按客户实例内当前账号与会话办理。账号归属只决定谁可管理该账号。甲可重置本部门普通账号的凭据，仍不能据此查看该人的工资。停用后旧会话不能继续办理。见 [028 账号边界](028-local-account-and-authorization.md#x03-br-002)。员工自助按本人关系另接入。

<a id="x03-br-026"></a>

**X03-BR-026 角色。** 角色规定动作、适用对象、字段及用途上限。个人授予给出实际责任。两名薪酬专员可复用同一角色、各管不同部门。只给了查询职责时，即使能打开资料也不能调薪。见[职责与范围](#x03-br-008)。菜单可见性只用于导航。

<a id="x03-br-027"></a>

**X03-BR-027 范围。** 使用业务拥有者确认的事实。可按具名对象或受支持的条件匹配。负责某部门可纳入该范围内的新任职，指定任职只认该份原身份。薪资组、扣缴范围和参缴账户分别发放。没有登记相应范围时不得扩大到整个企业。见 [035 范围](../../architecture/035-hcm-protected-data-and-access-scope.md#scope-dimensions)。经理下属范围按具体业务接入。

<a id="x03-br-028"></a>

**X03-BR-028 多任职。** 先分清人员、工作关系和任职。两岗均符合且具备相应读权时可查两岗。仅甲岗合格时不得用人员相同推知乙岗，不能显示可反推乙岗的总额。必须完整的试算或发布缺一项就停止。任职缺发布或事实错误不能借隐匿答复跳过。见[任职取值](../../architecture/035-hcm-protected-data-and-access-scope.md#assignment-read-outcomes)。

按职务新增同一工作关系下的兼岗，先识别本人和在任的 0 号主岗。当前授权须可查该份任职、读取主岗及拟任期间每段实际部门。主岗任一段具有按职务新增兼岗授权时，全期均须逐段获准办理。拟任部门还须同时获准办理和查看拟任目标，两项授权都要与人员、用人单位和部门相符。旧办理权不能补足。查看拟任目标不授予新任职查询权，回执只能按当前任职权限披露。并行关系、按岗位办理及原无专权业务仍按各自授权。重送原提交按原办理方式核现权。

<a id="x03-br-029"></a>

**X03-BR-029 日期。** 以访问和提交时的有效授权为准。按部门管人时，用办理当天在北京的日期确认当前管理归属。12 月 16 日从甲调往乙，12 月 21 日查 11 月工资，若乙的经办人同时具备相应任职及历史金额读权，可查当时原件。甲不能仅凭 11 月的归属继续查。定向权限和工资期分摊按[各自口径](../../architecture/035-hcm-protected-data-and-access-scope.md#access-dates)核对。

<a id="x03-br-030"></a>

**X03-BR-030 字段。** 先核操作再逐字段展示。一般读取可以合并多份完整许可各自允许的字段。能读姓名和部门不代表能读证件明文或工资。一次更正同时改金额和生效日，须有一份适用许可同时覆盖所需修改。历史、差异、导出及汇总同样保护受限字段。见 [028 完整授予](028-local-account-and-authorization.md#x03-br-004)。

<a id="x03-br-031"></a>

**X03-BR-031 组合。** 同一目标的用途、动作、范围、必要字段和时间须同时满足。多个目标分别满足其合同，整笔缺项则不保存。完整本职和完整代理可独立办理，两份各少一项的授权不能补齐。已支持显式拒绝的业务在命中范围内优先执行拒绝，不外推至其他对象。没有适用许可时拒绝。见 [034 判定次序](../../adr/034-business-role-and-data-scope.md#platform-decision)。

<a id="x03-br-032"></a>

**X03-BR-032 委派与代理。** 管理者只能把可委派的完整分工交给获管账号，代理须在期限内。本职和代理分份保存。到期或收回后，仍可凭另一份有效本职办理。管理员本人能查工资不表示可以发放工资权限。见 [028 委派](028-local-account-and-authorization.md#x03-br-003)。

<a id="x03-br-033"></a>

**X03-BR-033 职责分离。** 管理授权、业务经办、复核、发布按实际动作发放。允许试算不授予封存或发布。能查工资结果不能据此维护税款或参缴。具体业务要求不同人办理时还须校验经办人身份。尚无通用的互斥角色配置，不能用动作拆分证明已实现双人复核。

<a id="x03-br-034"></a>

**X03-BR-034 查询与导出。** 按获权对象和字段产生候选、列表、数量和汇总。只能引用的业务管理单元可出现在选择器，不能因此打开完整档案。导出另验资格。固定名单成员失权时按原合同整次停止，不能静默缩小名单。双版工资对比另按每侧的原件分别核权。见[工资结果与差异](#x03-br-014)。

<a id="x03-br-035"></a>

**X03-BR-035 变动、收回和恢复。** 角色配置按日变化，个人按份生效或收回，组织变化按事实重新匹配。个人有效期含开始时刻、不含结束时刻。已用条件由另一份完整许可同刻接替可继续。期间一度失权，即使随后恢复，原办理也应停止并重新发起。旧页、回执和重送按现权处理，合法历史保留。见 [028 生效](028-local-account-and-authorization.md#x03-br-005)及[旧页重送](#x03-br-015)。

<a id="x03-br-036"></a>

**X03-BR-036 审计与诊断。** 在授权管理中查有权管理的该份授予、变更和影响。账号停用时可说明原授予仍生效，不能代被查人作出具体业务判定或展示其业务资料。保留真实变更、办理原件和必要回执，普通读取不新增逐笔授权审计。见 [028 管理说明](028-local-account-and-authorization.md#grant-explanation)及 [128 审计边界](../../adr/128-authorization-evidence-removal.md)。

<a id="authorization-admission"></a>

## 11 业务授予动作目录与验收入口

下表列出[管理目录](../../../internal/contexts/access/application/management.go)中可选的业务动作。新增动作须在对应业务处写明谁能办、针对哪份记录、取哪一天和适用规则。每行只列主要规则，仍受全部适用条款和所属业务专项限制。业务角色、展示名称、菜单与调用由原目录提供。表内登记不生成授权，也不证明业务已联验。

**授予资格另核。** 这里列的是可以配置的动作。按[首授规则](#x03-br-022)，累计、反向处理和新增税费职责只由实例根管理员发放。首办和其他专授条件按[第 8 节](#x03-first-business)及[管理上限](028-local-account-and-authorization.md#x03-br-003)执行。可委派的业务仍须逐份核管理归属、角色、范围、字段、期限及本次委派资格。动作在表内不代表当前管理员可以授出或转委派。

| 经办人与用途 | 主要规则 | 对象与取日 | 动作标识 |
| --- | --- | --- | --- |
| 组织维护人选择业务管理单元 | [X03-BR-034](#x03-br-034) | 企业内的业务单元，按当前引用权限 | `bu.reference.read` |
| 组织维护人查部门及选择上级 | [X03-BR-027](#x03-br-027) | 指定部门或按当前管理业务单元，历史另核 | `department.read` `department.history.read` `department.reference.read` |
| 组织维护人导出部门 | [X03-BR-034](#x03-br-034) | 按当前范围核清单、字段及可导出资格 | `department.export` |
| 组织维护人维护部门 | [X03-BR-031](#x03-br-031) | 以当前管理归属核办理范围，调动另核影响双方 | `department.create` `department.record.add` `department.record.correct` `department.reassign` `department.deactivate` `department.reactivate` `department.first.redate` `department.first.reclassify` `department.record.redate` `department.record.reclassify` `department.record.delete` `department.deactivation.redate` `department.deactivation.reclassify` `department.deactivation.delete` `department.reactivation.redate` `department.reactivation.reclassify` `department.reactivation.delete` |
| 配置人员建立组织和基础资料 | [X03-BR-026](#x03-br-026) | 按对象核实例或企业范围，业务日定位对应记录 | `country.read` `country.history.read` `country.create` `legalentity.read` `legalentity.history.read` `legalentity.create` `bu.read` `bu.history.read` `bu.create` |
| 配置人员维护用途和任职政策 | [X03-BR-029](#x03-br-029) | 本企业政策及用途，按日选用，检查与维护分开 | `legalpurpose.read` `legalpurpose.history.read` `legalpurpose.check` `legalpurpose.maintain` `assignmentpolicy.read` `assignmentpolicy.history.read` `assignmentpolicy.check` `assignmentpolicy.maintain` |
| 职务配置人员维护职务体系 | [X03-BR-026](#x03-br-026) | 本企业职能、职族、职务和职级，按适用日办理 | `jobfunction.read` `jobfunction.history.read` `jobfunction.create` `jobfamily.read` `jobfamily.history.read` `jobfamily.create` `grade.create` `job.read` `job.history.read` `job.create` `job.record.add` |
| 核编人员维护岗位额度 | [X03-BR-030](#x03-br-030) | 部门编制分配中的获权岗位及核编字段，按核编期间 | `staffingquota.read` `staffingquota.history.read` `staffingquota.create` `staffingquota.adjust` `staffingquota.correct` `staffingquota.redate` `staffingquota.delete` `staffingquota.withdraw` |
| 人事专员核对拟任部门和办理兼岗 | [X03-BR-028](#x03-br-028) | 分别核人员、用人单位及部门，不代替任职读取 | `assignment.additional.job` `assignment.additional.target` |
| 人员管理员登记人员、办理首聘 | [X03-BR-031](#x03-br-031) | 按登记用途和首聘范围核对指定人员、入职日及必要字段 | `registration.register` `hire.check` `hire.direct` `hire.direct.history` |
| 人事专员检索人员名录 | [X03-BR-025](#x03-br-025) | 按名录用途和人员范围识别对象，任职摘要另核 | `directory.read` `employment.directory` |
| 人事专员查阅任职 | [X03-BR-028](#x03-br-028) | 按具体任职及用途判断，部门分工取今日实际归属 | `employment.read` |
| HR 管理员维护服务范围、转交经办责任 | [X03-BR-032](#x03-br-032) | 按服务对象、办理日及移交双方，目录和分配分别核验 | `hrservicecatalog.read` `hrservicecatalog.maintain` `hrserviceobject.register` `hrserviceobject.transfer` `hrserviceobject.correct` `hrservice.assign` `hrservice.transfer.out` `hrservice.transfer.in` |
| HR 服务人员经办关系、合同及任职 | [X03-BR-029](#x03-br-029) | 按今日服务事项和对象，原号查历史另核 | `hrservice.relationship.read` `hrservice.relationship.service.read` `hrservice.relationship.service.history` `hrservice.assignment.service.read` `hrservice.assignment.service.history` `hrservice.contract.read` `hrservice.contract.history` `hrservice.contract.maintain` `hrservice.assignment.read` `hrservice.assignment.maintain` |
| HR 服务人员办理个人基本工资 | [X03-BR-030](#x03-br-030) | 按今日服务归属核工资事项，业务日另核计划与字段 | `hrservice.pay.read` `hrservice.pay.maintain` |
| HR 服务人员查看和发布报表 | [X03-BR-034](#x03-br-034) | 当前服务对象与报告日分别核对，下载另核 | `hrservice.report.bydate` `hrservice.report.summary` `hrservice.report.detail` `hrservice.report.original` `hrservice.report.publish` `hrservice.report.export` `hrservice.report.download` |
| 薪酬人员查阅制度原件 | [X03-BR-030](#x03-br-030) | 指定计划、职级或薪标，原件按相应日期和修订 | `compplan.read` `compplan.history.read` `graderate.read` `graderate.history.read` `grade.read` `grade.history.read` |
| 薪酬配置人员维护计划和薪标 | [X03-BR-026](#x03-br-026) | 按企业和计划范围核业务日，引用只给必要字段 | `compplan.create` `compplan.correct` `graderate.reference` `graderate.create` |
| 薪酬人员查阅个人基本工资 | [X03-BR-029](#x03-br-029) | 当前任职范围与个人工资读权同时满足，历史另核 | `basepay.read` `basepay.history` |
| 薪酬人员办理基本工资 | [X03-BR-031](#x03-br-031) | 每份职责的部门、实际职级及计划上限同时满足，业务日核计划 | `basepay.first` `basepay.adjust` `basepay.correct` `basepay.withdraw` `basepay.use` |
| 调薪经办人和奖金经办人 | [X03-BR-033](#x03-br-033) | 获权的周期、预算、人员及任职，按资格日和办理事项判断 | `raise.allocate` `raise.confirm` `raise.read` `raise.manage` `raise.budget` `bonus.read` `bonus.manage` `bonus.allocate` `bonus.grant` `bonus.budget` `bonus.performance` |
| 工时及缺勤经办人 | [X03-BR-030](#x03-br-030) | 逐任职和确认月份核来源、确认与撤回 | `worktime.attendance` `worktime.absence` `worktime.attendance.read` `worktime.attendance.withdraw` `worktime.absence.read` `worktime.absence.withdraw` |
| 福利经办人维护参与及费用 | [X03-BR-028](#x03-br-028) | 按人员查参与，按月份、扣费任职及原件查费用 | `benefits.enrollment.read` `benefits.enrollment.create` `benefits.enrollment.correct` `benefits.enrollment.delete` `benefits.deduction.read` `benefits.deduction.confirm` `benefits.deduction.correct` `benefits.deduction.withdraw` |
| 工资管理员配置计薪归属 | [X03-BR-027](#x03-br-027) | 按工资定义、薪资组和适用期核配置和任职分配 | `payroll.configure` `payroll.group` `payroll.calendar` `payroll.assign` |
| 工资经办人试算及读取结果 | [X03-BR-031](#x03-br-031) | 按原件或当期实际分摊逐组核对，任职、个人金额另核 | `payroll.read` `payroll.run` |
| 计薪规则和输入经办人 | [X03-BR-030](#x03-br-030) | 按适用工资日历、元素和具体输入核字段与用途 | `payroll.rule.read` `payroll.rule.maintain` `payroll.input.read` `payroll.input.submit` `payroll.input.correct` `payroll.input.withdraw` |
| 累计和工资更正经办人 | [X03-BR-035](#x03-br-035) | 以原归属、累计期间和相应事项核现权 | `payroll.reverse` `payroll.accumulator.read` `payroll.accumulator.configure` `payroll.accumulator.opening` `payroll.accumulator.correct` |
| 税务经办人 | [X03-BR-033](#x03-br-033) | 按扣缴职责、人员和税款所属期，配置与原件分别核 | `tax.assess` `tax.setup.read` `tax.setup` `tax.read` `tax.identity` `tax.opening` `tax.correct` `tax.evaluate` `tax.recognize` |
| 参缴经办人 | [X03-BR-033](#x03-br-033) | 按参缴职责、人员和费用所属期，核定与重核分开 | `contribution.assess` `contribution.setup.read` `contribution.setup` `contribution.read` `contribution.enroll` `contribution.determine` `contribution.reassess` |
| 封存、发布、对账及成本经办人 | [X03-BR-033](#x03-br-033) | 核原工资结果的完整范围与当前对应事项权限 | `payroll.seal` `payroll.publish` `payment.reconcile` `cost.post` |

### 11.1 接入核对依据

| 目录动作 | 正常入口操作 | 所属业务的 Go 调用 | 隔离库用例 |
| --- | --- | --- | --- |
| `bu.reference.read` | `departmentDepartmentReferences` | `organization/application/department/references.go` 的 `References` 调用 `referenceAuthorization` | `department_management_integration_test.go` 的 `TestDepartmentManagementCandidateAndActualHistory` |
| `employment.read` | `readAssignmentInfo` | `staffing/infra/postgres/job_information.go` 的 `assignmentAt` 调用 `requireTerm` | `assignment_population_integration_test.go` 的 `TestAssignmentPopulationReadScope` |
| `basepay.read` | `getBasePay` | `compensation/infra/postgres/award_read.go` 的 `ordinaryPayAccess` 调用 `BasePayRights` | `base_pay_scope_integration_test.go` 的 `TestBasePayScopeAssignmentAndDelegation` |
| `payroll.run` | `runPayrollTrial` | `payroll/infra/postgres/trial.go` 的 `calculateTrial` 调用 `requirePeriodRun` | `payroll_groups_integration_test.go` 的 `TestPayrollTwoCalendarTrial225` |
| `assignment.additional.job` | `addSecondaryAssignment` | `staffing/infra/postgres/secondary.go` 的 `AddSecondary` 调用 `secondaryAccess` | `additional_job_integration_test.go` 的 `TestAdditionalJobFromFirstHire` |
| `assignment.additional.target` | `assignmentSecondaryOptions` | `staffing/infra/postgres/secondary.go` 的 `SecondaryOptions` 调用 `requireSecondaryTarget` | `additional_job_integration_test.go` 的 `TestAdditionalJobFromFirstHire` |

[自动检查](../../../internal/bootstrap/access_catalog_test.go)对照规则、目录、接口、实际调用及用例声明。兼岗两项分别核对 M04 业务调用、X03 的 `EmploymentAllowed` 端口和隔离库试验。`TestAdditionalJobAccess139` 仍核允许和拒绝、人员及部门错配、撤权和事务，`TestAdditionalJobChannelsAndSegments` 核跨部门、原号与职级。普通人事专员的页面办理另按 507 实测。以 [#213 动作清单](../../../internal/bootstrap/testdata/access-catalog-213.txt) 为历史对照。新增每个动作须有独立行、实际调用与包含允许和拒绝的隔离库用例。只在目录和规则表补名称会被拦下。不得把新增动作写回历史对照。实际用例和验收状态另列。[专项计划](../../plans/326-access-platform.md)

## 12 新模块接入与全平台核查

沿用第 10 节十二条规则及第 11 节动作目录。新增模块与新增用途按以下顺序接入。已有登记不等于已验收。

1. **登记业务结果。** 在所属模块合同写清谁可以查、办、撤销、更正、导出或核对历史，哪些字段不能同时展示。在 X03 的 ManagementCatalog 登记业务名称、菜单、唯一动作和入口操作，补第 11 节的责任、对象和规则编号。新增动作使用独立的正反例，不能套用相近菜单的权限。
2. **区分职责。** 员工自助限服务端绑定的本人和指定用途。经理限有效管理关系和管理日所辖任职。人事专员按组织、雇主及授权的具体任职办理，调动核原、目标双方。薪酬专员分别核岗、计划、计薪分摊、金额与必要原件。系统管理员只管理获委派的配置及账号，不能据此读工资或代登录。代理的对象、期限及字段分别受原委派限制。
3. **按来源提供事实。** 所属域通过公共端口给出锁定的对象身份、实际任职、关系、管理归属、有效段及采用修订。管理日按办理时的北京时间，业务日按事项，历史按原采用日及版本，读取仍核现权。缺版本、空档、合法结束和矛盾分别返回，不能由浏览器补写推定事实。
4. **统一判定。** 组合根传入 X03 守卫。按具体动作及字段调用公开判定，使用批量端口时须与逐项结果逐字段比对。一个人多岗分别判断，合并发放、固定名单、合计与历史链覆盖全部必要对象。同刻完整许可可连续接替，间断后恢复只适用于新办理。不能合并两份残缺许可，显式拒绝优先。
5. **控制投影。** 先取得有权集合，再按获权字段搜索、排序、分页、计数和汇总。详情、候选、下载、导出及原号查询各自重判，失权不得从差额、件数、文件名、回退缓存或迟到答复还原。完整批次不能静默缩为可见子集。可独立裁剪的人员试读才可使用 CandidateReader，名册及共同依赖先锁，失败整退。
6. **保证提交。** 写前核版本、业务前置、现权和幂等身份。在同一事务保护对象、空位、人员集合和配置。所有等待结束后，复核已用授权的完整时间段、会话、当日依赖和原件版本，失败则业务、回执及事件一起回退，不返回局部投影。被动原号查询不续期，提交不明只查原号。不得跨请求缓存未复核的授权结果。
7. **说明及留痕。** 使用当前管理范围关联账号、角色修订、授予、代理及撤回记录。普通经办人只获准知道可采取的动作。受限管理员只见可管分工，不返回其他覆盖或全局差额。受限对象与不存在按本入口同形隐匿，已知对象缺动作可拒绝。已知缺件、授权中断和系统异常均不能转成空页。日志不写业务明细。
8. **验收并维护登记。** 以隔离库、合成样本和普通菜单核对允许、拒绝、缺件、两种提交次序、跨零点、同刻接替、一秒中断、保存点父子、重送、撤权及回退。更新 contexts、下表、OpenAPI、真实调用和集成测试。TestAccessCatalogContract 对照编译目录和业务调用，TestAccessModuleAdmission 对照模块、登记的业务能力和用例。新增模块、能力无记录或用例失效时检查失败。326 已有能力与用例逐项登记在[基线](../../../internal/bootstrap/testdata/access-modules-326.txt)，不得用扩充基线替代新增验证。后续新增或转入实施的业务能力，在矩阵指定的隔离库用例中以“模块编号 状态 登记能力”逐项设子用例。新增目录动作须在登记的业务调用中把同名动作键传给鉴权函数，并以动作键设同名集成子用例。使用公共常量或专用端口时，按兼岗办理的做法补充针对该调用和业务用例的专门核对。子用例要有实际接口状态或结果断言。结构检查不能证明断言充分，也不能识别仅改现有方法体造成的漏判，仍须独评和真实负例。

### 12.1 全模块覆盖矩阵

依赖列指现有入口直接采用的业务事实、原件引用、授权执行和跨域核对，含组合根反向提供的用途、工资期间和采用查询。双向列示表示不同事实的提供方向。模块经公开端口协作，未接入项列出建设时需要先接通的内容。共享值、运行设施和间接依赖不在每行重复。M13 未登记已实施的能力，暂由现有测试根的「M13 部分入口」单独核对。未来未登记能力的模块也须先有本模块同名专项子用例才能声明部分完成。

“已完成”要求模块约定的全部入口及授权变化均有通过的独立验收。“部分完成”已有实现或真实入口证据，仍有未核范围。“尚未接入”未形成可验入口。“不适用”限无独立业务对象的基础设施。依据来自[上下文登记](../../architecture/contexts.json)、[目标边界](../../architecture/target/10-ddd-and-state-contracts.md)和所列仓内用例。用例名称只定位验证资产，执行版本和结果见[326 验证记录](../../verification/326-access-platform.md)。目前没有把整模块认定为已完成。

本轮逐项对照实际入口、用例和登记。实施依赖表示提供事实或公共合同的模块，双向列出表示业务协作，不允许相互导入聚合或跨域查表。优先用于工资后续办理及共同授权前置。近期随相邻业务补齐，随业务建设的模块在首次开放入口前接入。持续维护适用于无独立业务对象的设施。这里不授权分支复工。

| 模块 | 业务 | 分类 | 登记的业务能力 | 对照用例 | 已有依据和下一步 | 实施依赖 | 建议优先级 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| M01 | 人员与名录 | 部分完成 | person-registration、personal-profile、person-address-types | TestPersonnelDirectoryRetentionBoundary | 核姓名和现号的共同许可、资料留存及历史原件。继续核银行、健康和证件遮蔽 | M02、X03 | 优先 |
| M02 | 组织与基础资料 | 部分完成 | HR管理范围、HR管理子范围、业务单元、部门、企业、国家/地区、行政区划、地点、法律实体、法律实体用途与绑定 | TestDepartmentSelection131PartialRevocationNeverExportsRemainder | 核当前管理范围、部门导出全量复核。其余按日对象须分别验收 | M03、M04、X03 | 优先 |
| M03 | 职务、岗位与编制 | 部分完成 | 职类、职务系列、职务、职级、职级阶梯、岗位、岗位核编、任职与占编规则 | TestStaffing310LadderExportAndLog | 职级阶梯有导出及日志用例。岗位层级与编制调剂另核 | M02、M04、M05、X03 | 近期 |
| M04 | 任职与人事事务 | 部分完成 | 人事动作与任职、职务信息与任职办理、人事事务办理记录 | TestAdditionalJobAccess139 | 核定向任职及兼岗源岗和目标。跨关系新增、撤销和管理日变更须联验 | M01、M02、M03、M05、X03 | 优先 |
| M05 | 招聘录用 | 部分完成 | 招聘录用与岗位预留 | TestAcceptedOfferConvertsItsOwnReservationOnce | 录用、预留与首聘须各核现权。补不同招聘专员交接和失权 | M01、M02、M03、M04、X03 | 近期 |
| M06 | 排班 | 尚未接入 | 排班 | - | 架构登记仍为计划。首次排班须核班组、期间及替班 | M02、M04、X03 | 随业务建设 |
| M07 | 出勤 | 部分完成 | 任职出勤月结 | TestWorktimeWithdrawalHTTPChecksActionAndReadIndependently | 确认与撤回分权。补跨岗受限出勤汇总 | M04、M08、X03 | 优先 |
| M08 | 缺勤 | 部分完成 | 已确认无薪缺勤 | TestPayrollPositiveAbsenceObservation129 | 按工资实际采用核原件。补跨月更正与撤读 | M04、M07、X03 | 优先 |
| M09 | 薪酬 | 部分完成 | 职级薪酬标准、按日维护薪酬计划及组成、任期个人基本月薪核定、个人基本工资自动用于试算、具名资格组与个人待遇、年度奖金名单、硬预算及逐人授予 | TestBasePayScopedProxyExpiresBeforeCommit | 另由 TestBasePayDiagnosis326 核主兼岗金额和历史分权。待遇、奖金和预算仍须核整组名单与撤权 | M01、M02、M03、M04、M05、M10、X02、X03 | 优先 |
| M10 | 工资核算 | 部分完成 | 单日历个人基本工资试算、工资组、成员日历与多来源试算、正式封存、更正及工资单、一次性奖金封存及跨批次消费 | TestPayrollSelection326 | 五月累计依次核任职、主体、分摊和授权。补完整组级运行、汇总与失败重送 | M01、M02、M04、M07、M08、M09、M11、M12、M13、M15、X03 | 优先 |
| M11 | 个人所得税 | 部分完成 | 适用税务评估与承诺 | TestRegularPayrollJoint | 核本单位扣缴登记、评估和所得。调入首月公积金限额另见 TestRegularPayrollTransfer326。补换年、跨单位撤权 | M01、M02、M04、M10、M12、X03 | 优先 |
| M12 | 社保与公积金 | 部分完成 | 参缴义务与工资实扣 | TestRegularPayrollUnpaidPension | 核参缴登记、单位承担额和个人实缴原件。调入首月另见 TestRegularPayrollTransfer326 和 TestRegularPayrollAgency326。补月中转入及调基后的历史读取 | M01、M02、M04、M10、X03 | 优先 |
| M13 | 福利 | 部分完成 | 无登记条目 | TestBenefitEnrollmentPersonAccess | 福利参与按人限查，费用按任职核对。上下文仍标计划，须补业务对象及已验入口登记并核跨岗费用 | M01、M04、X03 | 优先 |
| M14 | 资金执行 | 部分完成 | 工资付款与逐行核销 | TestPaymentLocalCreditEvidence | 本地合成付款与回执。不得据此认定外部渠道已验 | M01、M10、X03 | 近期 |
| M15 | 成本 | 部分完成 | 成本调整与过账回执 | TestPayrollCostComparison321 | 工资成本差额须核前后件。补跨组织成本过账 | M02、M10、M11、M12、X03 | 近期 |
| M16 | 资格与能力档案 | 尚未接入 | 无登记条目 | - | 按目标架构待建。区分学习记录和资格认定权 | M01、M04、X03 | 随业务建设 |
| M17 | 绩效 | 尚未接入 | 无登记条目 | - | 待建。分开评价人、管理者及结果查阅权 | M01、M02、M04、X03 | 随业务建设 |
| M18 | 学习与发展 | 尚未接入 | 无登记条目 | - | 待建。按参加人、课程及完成记录分别授权 | M01、M04、X03 | 随业务建设 |
| M19 | 盘点与继任 | 尚未接入 | 无登记条目 | - | 待建。候选人可见范围和任命权分开 | M04、M16、M17、X03 | 随业务建设 |
| M20 | 员工服务 | 尚未接入 | 无登记条目 | - | 待建。待办可见性不能代替各域的办理权 | M01、M04、X03 | 随业务建设 |
| X01 | 共享值与协议 | 不适用 | 无登记条目 | - | 不拥有业务授权对象。不得在共享值类型实现放行 | 无 | 持续维护 |
| X02 | 业务配置 | 部分完成 | 薪酬计划显式适用范围、按日维护薪酬计划推荐顺序 | TestCompensationPlanScopedReferences | 推荐顺序、适用范围与本人查阅资格不同。补配置变更影响 | M02、M03、M09、X03 | 近期 |
| X03 | 账号与授权 | 部分完成 | 本地身份、会话与授权、逐份授予与固定策略版本、部门与指定岗位的业务授权、客户安全管理与部署侧恢复 | TestAccessDiagnosis326 | 核变更预览和撤回。任职和基本工资多岗判定另见 TestBasePayDiagnosis326。税费和工资组合仍须业务入口备齐事实 | M01、M02、M03、M04、M09、M10、M11、M12 | 优先 |
| X04 | 平台设施 | 不适用 | 无登记条目 | - | 无独立人员业务。代人执行要同时核当前委托和服务能力 | X01 | 持续维护 |
| X05 | 平台设施 | 不适用 | 无登记条目 | - | 无独立人员业务。消息重投须在所属域复核办理人和原号 | X01、X04 | 持续维护 |
| X06 | 分析与报表 | 部分完成 | HR 服务归属 | TestHRServiceReportActualTermsAndOriginals | 按工作关系与任职核服务归属。补跨页合计、导出及反推检查 | M01、M02、M04、X03 | 近期 |

### 12.2 一项新能力怎样进入检查

以现有「查看任职职务信息」为例。业务动作 `employment.read` 由 [ManagementCatalog](../../../internal/contexts/access/application/management.go) 登记，第 11.1 节对应 `readAssignmentInfo`、M04 的 [assignmentAt](../../../internal/contexts/staffing/infra/postgres/job_information.go) 及其 `requireTerm` 调用，核对 [TestAssignmentPopulationReadScope](../../../internal/bootstrap/assignment_population_integration_test.go)。接入另一项用途时按以下步骤办理。

1. **确定事实与授权。** 先在业务合同逐项列进入条件、主对象、完整关联对象、读写字段、原件和失败形态，入口含列表、详情、历史、选择器、导出、回执及重送。能完整沿用现有动作时说明相同权限为何足够。不同职责不能只换页面名称。新动作由 X03 登记稳定键、中文业务名、菜单、实际 API 操作及可授予范围，同步 [OpenAPI](../../../api/openapi.yaml) 和第 11 节。第 11.1 节按动作键、operationId、领域内相对文件、入口函数、真实授权调用、集成文件和测试函数登记七个代码值。自有端口按该节的既有约定。
2. **接线与举证。** 组合根传本次守卫和业务端口。按 [035 第 7 节](../../architecture/035-hcm-protected-data-and-access-scope.md) 先取可信原件再判。新增动作在所列集成根用动作键作 `t.Run` 的字面量名称，在测试根中直接声明子用例，子用例直接调用真实 HTTP 测试助手并写明预期状态，或直接对授权结果作条件断言，检查允许与拒绝。从对象归属、第二岗、无字段、到期、撤权、代理、缺件及重送中逐一选取适用反例，声明各项独立预期。不能从页面是否显示反推动作放行。
3. **更新能力登记。** 在 [contexts.json](../../architecture/contexts.json) 登记能力、所属模块和事实提供者，同步 12.1 的能力清单、依赖、缺口和优先级。新启用的能力还须在该行测试根中单列「模块代号 状态 能力名」子用例。比如 `M04 verified_slice 职务信息与任职办理`。全部声明完成还要逐项补齐旧能力的独立用例及「模块代号 全部入口及授权变化」。不能把新行追加到历史豁免清单。跨域协作列出事实依赖，禁止反向读取对方存储。
4. **执行与复核。** 运行下列检查。第一条检查登记和测试结构，第二条以现有任职与工资为示范，使用独立 PostgreSQL。新增业务须运行自身集成根、受影响消费者和正常菜单。新增结构检查本身也要以删除映射、换错调用、遗漏依赖、缺断言和跳过用例验证能报错。静态识别不能证明断言充分、当前主线通过或依赖确实完整，逐项复核和运行证据仍归当期验收。

```sh
go test ./internal/bootstrap -run '^TestAccess(CatalogContract|ModuleAdmission|AdmissionEvidence326|AdmissionRoot326)$' -count=1
go test -tags integration ./internal/bootstrap -run '^Test(AssignmentPopulationReadScope|BasePayDiagnosis326|PayrollRosterPlan326|PayrollRecoverExpiry326)$' -count=1 -timeout 30m
```

### 12.3 安全管理员如何核对

1. 由完整安全管理员从「安全管理」进入「授权」，查找经办账号，打开「实际查阅权限」。在「查阅内容」选择姓名和人员编号、指定任职、基本工资金额或基本工资历史。输入姓名或人员编号，从结果按部门、主兼岗和到岗日期选定一岗。返回查询结果后可以切换用途再核。
2. 同一人两岗分开解释。查看金额需先具备该岗任职查阅和金额查阅。查看历史还需历史查阅。按提示核具体岗位的读权、授权有效期、代理是否撤回及角色字段。只报告当前普通查阅权限，不列金额，不说明某人必定有历史记录，也不代判人力资源服务委派。
3. 在「业务授予」点击角色，打开「授予明细」，展开「这份授予如何适用」，查看同岗重叠、拒绝、代理及失效信息。办理前选择「预览影响」，核对指定岗的新增或失去权限，再按业务需要保存。到「变更日志」核对版本及撤回。预览不写入。若等待期间资料、授权或期限改变，重新打开并核对，旧结论不能用于提交。
4. 确认工资累计、税款、社保或公积金时，分别进入原业务页面，备齐所属月、雇主、支付主体、扣缴单位、参缴单位、账户和原件。只有角色配置时不推定办理权限。受限管理员只核本人委派范围，普通经办人通过获权业务菜单办理。不能借管理入口查明他人未披露的信息。

原单发奖金预核及已落更正按 [520 第 8.4 节](520-payroll-input-access-contract.md) 取经办、任职、组、历史和金额的交集。客户两责任方的独立原件只作业务依据，不能授予经办人任何系统权限。该项待联合验收，不调整模块通过数。
