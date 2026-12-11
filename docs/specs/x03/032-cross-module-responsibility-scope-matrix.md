# CHNHCM-032 HCM 业务角色与职责目录

HR 负责人用本目录确定员工、经理和专业经办人能看什么、能办什么。安全管理员复用业务角色，为每名承担人指定实际管辖的记录。例如，两人同为基本工资经办员，可以分别负责运营部的计划 A 和研发部的计划 B。[034 组合授权](../../adr/034-business-role-and-data-scope.md) · [035 受保护对象与范围](../../architecture/035-hcm-protected-data-and-access-scope.md#protected-records) · [登记表](../../governance/registry.json)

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
| 223 承接基本工资来源与试算 | C 第一阶段已记录月薪、年薪一次保存、自动下发和试算的本地验收。工资核定和计薪各有自己的业务权限。 | A 已核对撤权与工资保存的三种先后，C 已在固定工资环境复核两岗原件并登记。[031 工资端复验](../../verification/031-assignment-base-pay-write-access.md#c-t04) 223 第二、三阶段按 C 路线图推进。[223 阶段与实测](https://github.com/jacksonlee411/CHNHCM-P/blob/2f5de25521b466caaa4ad5402aa5b8ecb6d22f6a/docs/plans/223-compensation-payroll-roadmap.md#stage-one) · [031 两会话实测](../../verification/031-assignment-base-pay-write-access.md#4-两会话工资保存) |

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

<a id="x03-br-009"></a>**X03-BR-009 读到本组的原工资。** 有相应任职、原核定历史和本组工资金额读权的查询者，从「工资 → 工资工作台」查获权任职、该工资期及原试算行。当前期工作台按实际计薪归属，原试算按原采用的具名组，二者都用查阅当时的权限。原工资号、来源、期间及金额不得从隐藏行、试算回执、重放、计数或其他组的详情带出。保留能读的单组金额，只有所有计入的任职、金额及当期可比原稿均可读时才展示跨岗合计，禁止拿局部和冒充全额。计划、薪标、职级、原核定及人员识别仍按各自来源权，工资组读权不自动放开这些对象的独立入口。

<a id="x03-br-010"></a>**X03-BR-010 仅对齐权的当期范围试算。** 指定任职和工资期后，M10 对期间内业务实际覆盖的每个有效段、分摊组和纳入该次试算的额外计薪归属逐项核读金额及试算动作。不同组可分别授予。单份授予缺的动作、金额或归属不能拿另一组的权补足。任职、主体用途、日历、核定、采用和项目资格另核，满足授权不是试算必然成功。成功保存试算号和当次采用，不形成正式应付、封存、发单或支付。本批不改其独立动作和保存边界。

<a id="x03-br-011"></a>**X03-BR-011 按份撤回与旧入口。** 由有权安全管理员从原授权收回，经办人不需重新登录，业务服务在当前请求按现权判定。已开主岗且仅撤主岗试算权，旧页面提交须由服务端拒绝，试算、对应结果及业务副作用零新增，仍可按主岗读权查原行。原件已成功的历史事实保留，能否重送写动作或读取原结果分别核权。再撤 B 的读取权，回到菜单、查询列表、直接重开旧书签并按原号读 B，均不得出现兼岗原号、金额、跨岗合计或失权字段。保留 A 的查询、金额和返回落点。不承诺撤回人已经看过、已离线保存的资料。

| 对同一合成人员、两份并行任职的权限 | 现行期应可读 | 现行期可试算及反例 |
| --- | --- | --- |
| 只读者，A 的金额读权，无试算 | A 原行 8,000.00 元。B 原号、800.00 元及 8,800.00 元合计不可见 | A 合法格式的提交也须拒绝，零试算 |
| 核算员，A 的读及试算，无 B 授予 | 同一 A 原行。列表和 A 详情均不披露 B 或合计 | A 可新试算。对确实存在且具备业务前置的 B 提交被拒，零 B 试算 |
| 独立补授 B 的读，再补授 B 的试算 | 两岗当期可比原行已存在时分别可读 8,000.00／800.00 元，可读 8,800.00 元 | 仅有 B 读权时不得试算 B。齐权后可试算 B。B 兼岗以 2,200 × 8／22 得 800.00 元。独立原试算不新增正式应付 |
| A 与 B 均已打开，先撤 A 试算，保留读；再只撤 B 读取，保留其余职责 | 撤 A 试算后 A 原件仍可读。撤 B 读后，A 原件仍可读，B 原件、状态、金额和合计不显示 | 用撤权前已打开的 A 页面提交，服务端拒绝且写入为零。B 即使仍有运行职责也不能用它恢复读权或试算 |

用 225 的四月双日历结果与 319 的原行及历史撤权复核，新的授撤和写入只进任务隔离库。组范围、依赖以受测原号和实际授撤时刻为准，表中金额是独立预期。样本二「同组甲可计、乙不可计」从 C 的项目资格原件验，不作为 X03 角色断言。[225 双日历](../../verification/225-payroll-product-acceptance.md) · [036 具名组与撤权](../../verification/036-payroll-group-authorization.md) · [319 工资原行](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710) · [319 X03](https://github.com/jacksonlee411/CHNHCM-P/issues/128)
