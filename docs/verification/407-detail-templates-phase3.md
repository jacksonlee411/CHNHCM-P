# CHNHCM-407 第三阶段与最终构建验收

## 1 验收范围和基线

2026-12-01 在固定工作树 wt-dev-e 完成第三阶段四批九类。办理原件及定位整改为 `4c063d7`，最终产品为 `37203074bfa8c20520a5666a09d87e87b98bfec1`。同一构建复查前两阶段的 36 类，按 406 的业务身份去重，累计 **45/45**。最后一轮完整评审未发现新增主要问题。[406 对象原表](data/406-detail-object-survey/objects.csv) · [第三阶段分批方案](../archive/plans/407-detail-maintenance-templates.md#6-第三阶段分批方案)

起点为第一阶段产品 `a0468fb`、交接 `8fa9f58` 与第二阶段最终产品 `677f874`、交接 `c0cdbd0`。开工时工作区干净，未跟踪文件数及 stash 条数均为零。核过登记表并获取远端后，主线 `1569e74`、远端工作分支 `35fc1ef` 均为本地祖先，保留本地提交。两轮方案复核登记于 `6e4ff8f`。第一轮区分源域签发或核实与页面采用，第二轮逐类核对保存身份、原版本、现权、日期和预计样本。受测构建先提交，验收记录另行提交。[第一阶段六类](407-detail-templates-phase1.md) · [第二阶段三十类](407-detail-templates-phase2-retest.md)

第三阶段同构建参考页为人员 → 人事事务 → 办理记录，以及人员 → 招聘 → 招聘录用。下表中的经办人包括人事、薪酬和安全管理员，按各自权限操作。reader、仅兼岗读者、工资字段或任期受限者、受委派账号分别回读。任用决定签发、更正、撤销及出勤原件核实沿源域 API 进行。任用、实际履职、薪酬及安全管理从正常页面选择、保存和回查。[012 交互合同](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-maintenance-templates) · [316 模型](../architecture/316-object-and-configuration-models.md#maintenance-presentation) · [120 来源与采用](../specs/m02/120-dated-maintenance-technical-contract.md) · [121 接入矩阵](../specs/m02/121-dated-object-admission-matrix.md)

## 2 第三阶段九类验收矩阵

| 批次及类型键 | 入口、角色和保存单位 | 最终构建观察到的结果 |
| --- | --- | --- |
| 一 `employment` 工作关系 | 名录 → 阶段三任用甲 → 职务信息／本人办理历史。人事经办按指定关系办理退出、再聘 | 同人两段并行，0 号、1 号归不同雇主。乙关系最后在职日 2027-06-30、甲为 2027-08-31。2027-10-01 从甲的离职原笔再聘，产生新的关系和任期 ID，沿用 0 号。原入职、两笔退出、再聘分别可展开；丢失再聘响应后查回同笔结果。 |
| 一 `assignment` 任职 | 名录 → 选中主岗或兼岗 → 职务信息。人事经办新增或更正一笔办理，仅读兼岗者按本行进入 | 同日转正、晋升和调动各有原件，日终状态按全部有效办理汇成。主岗与兼岗按不同任期定位；人员编号筛选往返后还焦原行。原笔改日、并发新来源、独立后继和依赖项分别按 Go 重演与处置。 |
| 一 `contract` 工作关系合同 | 任职 → 合同。合同经办办理订立、续订、终结；查询者按权回读 | 407-A 签于 2027-04-12，2027-05-01 起至 2027-06-30。后继 407-A2 签于 2027-06-20，2027-07-01 起，约定最后有效日 2027-10-31，提前终结的首个无效日 2027-08-15。前后继可双向打开，浏览器后退、前进均聚焦对应合同。并行关系的 407-B 签于 2027-04-09、2027-04-15 至 2027-05-31，甲关系办理前后回读完全一致。 |
| 二 `appoint` 任用决定原单 | 人员详情 → 办理入职 → 任用依据。源域签发人负责整单，人事保存一次入职采用 | 单人决定 V1 原文含「407原文人事部」，入职后源域更正 V2。原办理仍读到 V1 及其原文。隔离实办签发、更正、撤回；预览后原单被撤回时保存得到 409。保存回包丢失后按原号查回原办理；reader 直读该人原笔得到 403。 |
| 二 `appointrow` 任用名单人员行 | 名单乙、名单丙各从本人入职页选择。原单行号稳定，各保存一笔本人入职 | 4497 同单两行分别完成采用，再更正原单。两人原办理都指向各自原行及当时版本。隔离实页另从第一人采用 V1、第二人采用 V2，逐人比较名单行、行修订及部门原文。越人引用、同一行竞争及重送由 Go 核验，已办结果按原号定位。 |
| 二 `observation` 核实的出勤原件 | 任职 → 新增记录 → 补录实际履职 → 引用已有资料。源域登记一份出勤版，人事另存履职办理 | 「407门店考勤室」的 407-ATT-1 原件期间 2026-04-05 至 2026-04-07，修订 `9efcc1cc-82f7-4fb2-b421-156544a77136`。登记后仍占 1；履职保存后这三天占 2，2026-04-08 回到 1。隔离满编岗先免附原件，从 3 变 4；后更正开始日并选已有原件，2026-04-05 回到 3，原出勤期间和更正后的履职期间分别显示。 |
| 三 `award` 个人基本月薪核定 | 名录 → 具体任职 → 薪酬。薪酬经办首次、调薪、更正、撤去；受限查询者按任期、金额及历史现权读取 | 专属实页在 2026-11-30 核定 12,100.00 元/月，2026-12-01 仍付该额。原核定采用的薪带上限 15,000.00，查询日新薪带上限 16,000.00。返回核定记录聚焦原修订；首次、调薪、更正、允许撤去与断线原号查回均经实办。有工资查询而缺历史权时不能打开原件，失去指定任期权限后再查询返回 404，页面清除原金额。[核定原件实页截图](data/407-detail-templates-phase3/award-original.png) |
| 四 `grant` 业务授予 | 设置 → 安全管理 → 授权 → 指定账号 → 业务授予。安全管理员逐份保存、显式换版或撤销 | p407-phase3 的同角色两份授予独立存在。第一份显式采用角色和同定义字段策略 V2，第二份仍为 V1。分别从两个角色版本的引用打开了准确 grantId。受授账号从部门菜单读到 407 授予实查部的编码、名称，范围内仅一行。隔离逐份撤销并按业务菜单复查。Go 读写各测开始前 1 µs、开始、截止前 1 µs、截止，结果依次为拒绝、允许、允许、拒绝。 |
| 四 `mandate` 管理职责委派 | 同一授权工作台 → 管理职责 → 指定单份。委派人保存职责，受委派人从账号管理办理 | 固定原件的办理生效时刻为北京时间 2026-12-01 10:43:16，服务端保留原时刻及小数秒，与初始回执一致。可管 P407BU，权限为开户管理，代理上限 2 天，截止北京时间 2028-01-01 00:00:00。受委派人只能选该 BU。隔离账号实办范围内开户，越界得到 403；单份撤销后已开草稿也不能提交，回读被拒的账号总数为 0。另给同人 A、B 两份职责。撤销 A 后，A 归属开户变为 403，B 归属仍成功。 |

可在同一账号内逐对比较。名单乙的稳定行号为 `290f69bb-67f7-5050-b7f2-1003a763088f`，名单丙为 `d73d6c59-e0b8-5352-ad93-b716206ad387`。单击原件能看到对应行号及原行修订。[并行关系的 407-B](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/assignments/e0ba3b24-ff94-456f-8148-63130954e969?contract=3ea97858-1e07-4cc1-bae6-b6b1447e627a) · [名单丙的原笔](http://127.0.0.1:4497/personnel/employees/0778f2bb-0340-4ad2-8a8a-3cff1a2b9c4d/employment?view=history&action=e42c9fb4-a0fb-4e90-a5dd-5bd63cc47491) · [仍采用 V1 的第二份授予](http://127.0.0.1:4497/settings/security/grants/579a1d87-b75e-47a6-972a-f0b9c5872af1?tab=grants&inspect=1&grant=c593b369-bbba-46e3-9b04-ae22ff2cc3bc)

[工作关系及任职](../specs/m04/506-job-information-records.md) · [职务信息页](../specs/m04/507-job-information-tab.md) · [合同](../specs/m04/512-employment-contracts.md) · [任用](../specs/m04/401-direct-hire-requirements.md) · [入职保存及采用](../specs/m04/403-hire-technical-contract.md) · [占编与实际履职](../specs/m03/313-position-capacity-contract.md) · [个人工资](../specs/m09/216-assignment-base-pay-contract.md) · [授权与委派](../specs/x03/028-local-account-and-authorization.md)

## 3 最终构建 45 类总表

按 406 原顺序逐键核对。点击固定链接前，先在 4497 登录相应账号。常规复查用 admin；工资固定样本用 p407-pay-read，受委派人用 p407-phase3。页面返回及浏览器后退另从表中正常菜单操作，原过滤、选行、父页签及发起控件随原导航恢复。直接地址保留业务身份与所选日期或修订，省去会话目录查询号。表末列为 200% 实测纵向滚动范围，单位为 CSS px。人员七类行逐一开关并还焦，在同一父资料页测正文滚动；计划的组成与范围同属计划正文。

| 序号 | 406 类型键、对象 | 菜单或父详情 | 样本与关键结果 | 原生滚动 |
| --- | --- | --- | --- | ---: |
| 1 | `person` 人员档案 | 人员名录 → 个人资料 | 旧来源保留旧联系方式。按查看人现权投影，旧资料无法启动更正。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72?source=e1265f4f-e8d6-42a8-8e53-55fbfdcdd020) | 1641 |
| 2 | `addrtype` 个人地址类型 | 人员配置 → 地址类型 | 旧修订标题为「407 周转住址」，更正后停用边界为 2028-08-01。 [实页](http://127.0.0.1:4497/settings/personnel/address-types/1b7a82b4-75ae-4dbb-bcae-b6e161015de0?tab=history&revision=e7c7084b-9e82-4829-b0f3-7c823279585d) | 119 |
| 3 | `document` 身份证件 | 个人资料 → 身份证件 | 查看同一证件的签发机关「复验签发机构乙」，关闭回到该证件。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-documents) | 1641 |
| 4 | `address` 个人地址 | 个人资料 → 地址 | 门牌为「复验住址乙」。另一同类型的两行分别查到甲、乙门牌和原采用；放弃整份草稿后两行及版本均未变。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-addresses) | 1641 |
| 5 | `contact` 联系方式 | 个人资料 → 联系方式 | 当前合成号码尾号 4071，旧版尾号 4072，读者按现权见原联系方式。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-contacts) | 1641 |
| 6 | `relative` 家庭成员与紧急联系人 | 个人资料 → 家庭成员与紧急联系人 | 该行职业为「复验职务乙」，从查看框回到该成员。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-family) | 1641 |
| 7 | `education` 教育经历 | 个人资料 → 教育经历 | 当前行能读「复验院校乙」，受限历史投影不含教育栏目。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-education) | 1641 |
| 8 | `credential` 专业技术与资格证书 | 个人资料 → 专业技术与资格证书 | 该行颁发机构为「复验颁发机构乙」，关闭还焦到原凭证。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-credentials) | 1641 |
| 9 | `bank` 人员银行账户 | 个人资料 → 银行账户 | 经办查看到「复验支行乙」，reader 的资料页无银行栏目。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-bankAccounts) | 1641 |
| 10 | `enterprise` 企业 | 组织配置 → 企业 | 直达 LOCAL 本地学习企业，键盘可聚焦正文和获权动作。 [实页](http://127.0.0.1:4497/settings/organization/enterprise/83d3f75d-765e-4d8c-a1a0-de0e3331887b) | 373 |
| 11 | `bu` 业务单元 | 组织配置 → 业务单元 | P407BU 初期原名只读，2029 年的后继单独可读。 [实页](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222?sourceVersion=6695bd2e-bbdc-4003-a35a-fa78b3e201cf&selectedRecordId=e9a5736b-c5ee-4d0c-86e2-999ad05b1014) | 384 |
| 12 | `dept` 部门 | 部门 → 列表 → 部门详情 | 按部门身份返回选中行；p407-phase3 只能查到获授范围的一行。 [实页](http://127.0.0.1:4497/settings/organization/departments/fdb8ae8c-0ace-4fe6-9906-b9935629d6c2) | 585 |
| 13 | `country` 国家／地区 | 基础资料 → 国家/地区 → MO | 原记录显示澳门和 1900-01-01，返回目录仍定位原行。 [实页](http://127.0.0.1:4497/settings/basic-data/country-regions/b0666d69-c3c0-5a3d-87ff-307e8b440bdf?sourceVersion=5ab1d3ec-91b2-447d-a9af-79adbc16a79d&selectedRecordId=7c2e1340-56f7-4261-aa01-86705c43852e) | 449 |
| 14 | `geo` 行政区划／地址分区 | 基础资料 → 行政区划 → 09007 | 2026-11-30「連江縣」启用，2026-12-16 同名停用，2026-12-17「連江縣1」启用。 [实页](http://127.0.0.1:4497/settings/basic-data/geo-areas/23281a08-6714-533b-a502-60e033fee7a3?selectedRecordId=929f8000-edda-4c7d-9543-fb609296a621&tab=basic) | 563 |
| 15 | `location` 企业地点 | 组织配置 → 地点 | P407LOC 旧地点「验收一号」，后继为「验收二号」。 [实页](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d?sourceVersion=5733d099-860f-41c9-ab20-63607addc2d8&selectedRecordId=a235d60a-b3f8-4e7e-983e-1316e9c1f012) | 563 |
| 16 | `legal` 法律实体 | 组织配置 → 法律实体 | 原来源显示 H347d798e 及用人单位。回目录恢复原实体。 [实页](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8?sourceVersion=a420d521-684e-40b3-8801-9f861a7d061b&selectedRecordId=7f65ea25-a239-4bc4-993f-0e5374c710c7) | 612 |
| 17 | `purpose` 法律实体用途与绑定条目 | 法律实体 → 用途与绑定 | 旧版声明与新版 BU 绑定分开。退出原版后回父页签并还焦。 [实页](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8/purposes) | 255 |
| 18 | `function` 职类 | 职务配置 → 职类 | 「407 验收职类」原件只读，2029 后继有自己的名称。 [实页](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39?sourceVersion=fab3b5f0-334c-4448-a844-10c3ca45ee15&selectedRecordId=a798bb8c-c6d7-463f-a979-ad270278f45c) | 411 |
| 19 | `family` 职务系列 | 职务配置 → 职务系列 | 「407 验收系列」原件与后续记录逐期打开。 [实页](http://127.0.0.1:4497/settings/staffing/job-families/82b961ed-085c-4bd7-8c05-71e5c8940927?sourceVersion=08f62cc6-a51f-497f-896e-3d744576eaa4&selectedRecordId=78303d3a-1705-45e3-9561-fdc5dba0264b) | 411 |
| 20 | `job` 职务 | 职务配置 → 职务 | 「407 验收职务」旧名保留，后继读到新名。 [实页](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9?sourceVersion=fbe1e96d-efad-4e2c-9938-b9a054efa891&selectedRecordId=c2dc1037-fccd-404b-9628-e4e30658d03d) | 563 |
| 21 | `grade` 职级 | 职务配置 → 职级 | P407-G1 的「407 一级」与其后继分别回读。 [实页](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350?sourceVersion=57c04fc8-3e94-4fbe-ab58-a01fb9142c5a&selectedRecordId=b7a9696f-c572-4320-8c9c-1aa7a78121bb) | 411 |
| 22 | `ladder` 职级阶梯 | 职务配置 → 职级阶梯 | 双级原顺序为一级、二级，后继顺序反转。 [实页](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161?sourceVersion=88fc218b-fc64-4115-b6af-3537b93c76a7&selectedRecordId=8a541346-9028-47c1-b663-d4d67743399d) | 473 |
| 23 | `position` 岗位 | 职务配置 → 岗位 | 「407 执行岗」原件与 2029 后继分别回读。 [实页](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30?sourceVersion=f69f7d0e-23c2-45ef-84c9-6ecf01519b4e&selectedRecordId=4645aa16-9f4f-4d2e-a106-37f2b070270f) | 686 |
| 24 | `hierarchy` 岗位汇报层级 | 岗位目录 → 更多操作 → 查看岗位上下级 | 按结构版本重开岗位树，原件内有「407 负责人」。 [实页](http://127.0.0.1:4497/settings/staffing/position-hierarchies?businessAt=2026-01-01&focus=2663e5a6-e470-4e64-b5c1-5e67bc5a3e30&sourceVersion=96ebab1a-36f9-464c-928e-37302391e189) | 76 |
| 25 | `quota` 编制额度（部门、岗位） | 岗位 → 岗位编制；部门编制分配 | 2028-05-01 两个直属岗位为 3 和 1，合计 4；另有一个未核编。查询者看同一统计且没有调整按钮。 [实页](http://127.0.0.1:4497/settings/staffing/quotas/departments/39e03947-cf41-4e70-9072-f5b9acc40e9c?businessAt=2028-05-01&departmentId=39e03947-cf41-4e70-9072-f5b9acc40e9c) | 321 |
| 26 | `staffrule` 任职与占编规则行 | 职务配置 → 任职与占编规则 | 筛选「407 验收员工」，原版一行仅按职务；当前两行，新增后继按岗位免占编。返回聚焦资料版本。 [实页](http://127.0.0.1:4497/settings/staffing/assignment-policies?ruleFilter=407+%E9%AA%8C%E6%94%B6%E5%91%98%E5%B7%A5&ruleVersion=74114551-9a9e-4b42-86f5-f664e9540e7d) | 1089 |
| 27 | `employment` 工作关系 | 本人办理历史 → 再聘原笔 | 复查两段退出及再聘的新关系身份，原 0 号前段保留。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/employment?view=history&action=35e375e1-91e0-46f2-a043-50b1b5d08181) | 652 |
| 28 | `assignment` 任职 | 名录 → 指定任职 → 职务信息 | 选中 0 号主岗，同人其他任职可辨，2027-10-01 新段有独立身份。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/assignments/169c9fa9-74dc-4282-8dbf-445ecac433a6) | 597 |
| 29 | `action` 人事办理记录 | 人员 → 人事事务 → 办理记录 | 打开 0 号主岗的数据更改原笔；实办按编号筛选、原笔更正、返回定位。 [实页](http://127.0.0.1:4497/personnel/actions/46efce99-fcae-48bf-bf19-294e91c1d67f) | 315 |
| 30 | `contract` 工作关系合同 | 任职 → 合同 → 前后继 | 407-A2 可查约定末日、提前终结首个无效日和前件；前后导航回到各自按钮。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/assignments/169c9fa9-74dc-4282-8dbf-445ecac433a6?contract=196f0bcc-3ee5-4ded-b7a3-edf4bb6f45cf) | 1048 |
| 31 | `appoint` 任用决定原单 | 本人 → 办理历史 → 单人入职原件 | 原件显示「407原文人事部」和准确的 V1，源单更正不改原采用。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/employment?view=history&action=9a2f048d-0fac-4187-beec-9e89782a53e3) | 876 |
| 32 | `appointrow` 任用名单人员行 | 名单乙、丙 → 本人办理历史 | 分别查回两人的原版、原行和同一原单，原行身份不同。 [实页](http://127.0.0.1:4497/personnel/employees/4c00659b-7248-424c-af81-308f9d8bc6aa/employment?view=history&action=a0e40197-db52-451b-9326-90c3893c54b6) | 490 |
| 33 | `observation` 核实的出勤原件 | 任职 → 2026-04-05 办理原件 | 「407门店考勤室」、407-ATT-1、准确修订、出勤期间均可查。 [实页](http://127.0.0.1:4497/personnel/employees/1ff0036a-b7b8-41ef-bb86-7fd8af2d6c7e/assignments/4a049128-9f8d-4b5c-b9e0-c30c37b6f8dc?assignmentDay=2026-04-05&action=a1fec53a-e50c-4e28-9fa6-6d49059de561) | 1203 |
| 34 | `offer` 招聘录用 | 人员 → 招聘 → 招聘录用 | 打开「招聘通知入职试办347d798e」。另实办录用接受、转任职、撤销及跨源返回。 [实页](http://127.0.0.1:4497/recruiting/offers/f2138718-e105-440c-bf23-a05fc74c4869) | 299 |
| 35 | `rate` 职级薪酬标准 | 薪酬配置 → 职级薪酬标准 | P407-G1 前后两次记录分别显示 6,000 与 7,000。 [实页](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=5c9f4da0-b76d-4adb-b96a-f8b448e3dd3f) | 791 |
| 36 | `plan` 薪酬计划 | 薪酬配置 → 薪酬计划 | 早期、后续、所选来源分别回读。同一计划各次津贴为 300、350、375。 [实页](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=576d0a1e-c905-4753-bf77-727aacba4460&tab=history&sourceVersion=f7501cdf-1330-4c8a-ac29-7440d8e8f0c6) | 684 |
| 37 | `component` 薪酬计划组成项 | 薪酬计划 → 薪酬组成 | 基本工资沿用职级标准；阶段津贴原为 300，选定后继显示 375。 [实页](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) | 684 |
| 38 | `award` 个人基本月薪核定 | 名录 → 具体任职 → 薪酬 | 4497 的指定任职供查询角色复看「尚未定薪」。隔离已核定样本实读 12,100、原上限 15,000、新上限 16,000，见九类矩阵截图。 [实页](http://127.0.0.1:4497/personnel/employees/e5308d7d-b9a3-4855-9d55-8622c51c7bec/assignments/cd1260cc-edb5-44e8-af46-4b3507d4717c?tab=pay) | 485 |
| 39 | `scope` 薪酬计划适用范围 | 薪酬计划 → 适用对象 | 早期为企业通用；同计划后继显示指定法律实体，范围随整份版本读取。 [实页](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) | 684 |
| 40 | `account` 本地账号 | 安全管理 → 账号 | 从账号原行进入详情，键盘可达账号操作；委派开户只可选获管归属。 [实页](http://127.0.0.1:4497/settings/security/accounts/14e67a93-2f40-478a-b1af-b2b6fd99ba35) | 123 |
| 41 | `role` 业务角色定义 | 安全管理 → 角色 → 角色版本 | 407 部门查询的 V1 引用仍读到原授予；V2 可另行定位。 [实页](http://127.0.0.1:4497/settings/security/roles/19137e3a-dfc6-437e-94d2-2c10c7147207) | 74 |
| 42 | `scopeDef` 数据范围策略定义 | 安全管理 → 角色 → 范围策略 | 407 单元范围的 V1、V2 分别可查，从 V1 引用打开准确授予。 [实页](http://127.0.0.1:4497/settings/security/roles/43622938-da59-4700-a64d-69eb2e933cdd?versionKind=scope) | 1 |
| 43 | `fieldDef` 字段策略定义 | 安全管理 → 角色 → 字段策略 | 407 编码名称的旧版与新版可区分，返回引用保留版本。 [实页](http://127.0.0.1:4497/settings/security/roles/c018d89b-c401-489d-a1c7-77ace8f83ff6?versionKind=fields) | 12 |
| 44 | `grant` 业务授予 | 安全管理 → 授权 → 业务授予 | 同角色两份授予分属 V1 与显式采用的 V2；详情、版本引用和业务菜单一致。 [实页](http://127.0.0.1:4497/settings/security/grants/579a1d87-b75e-47a6-972a-f0b9c5872af1?grant=a49cb24d-e410-4526-b832-952b01876432&inspect=1) | 580 |
| 45 | `mandate` 管理职责委派 | 安全管理 → 授权 → 管理职责 | 按单份打开生效原时刻和两天上限，后退聚焦该份委派。 [实页](http://127.0.0.1:4497/settings/security/grants/579a1d87-b75e-47a6-972a-f0b9c5872af1?tab=mandates&grant=427b7a16-873d-4dfe-9e7a-c3e9100638d7) | 597 |

## 4 多轮评审、首败与复验

| 轮次 | 复现与处置 | 复验依据 |
| --- | --- | --- |
| 一，办理原件及作用对象 | 入职原件缺少当时采用的部门等原文。已履职页难以区分核实的出勤期间与本次履职期间。合同、个人工资和授权工作台的部分详情由页面临时选择，浏览器无法回到准确原件。 | Go 按原来源和现权提供任用、出勤原文与职责办理时刻。所选合同、入职办理、工资修订、授予和职责进入地址。合同的可续、可终结条件按 Go 逐份判定。 |
| 二，首轮 17/22 | 三个任用用例更正原单时改了稳定发文字号，Go 拒绝。薪酬用例在撤去已被接受前命中了页面上的旧金额。合同后退到原按钮时焦点未稳定。 | 保持原编号更正原文；薪酬先等服务端接受反馈再读当前金额；合同和父详情保存发起控件，导航完成后还焦。五个首败场景专项 5/5，随后四批浏览器整组 28/28。 |
| 三，按权限交叉核对 | 固定库没有专属测试使用的工资授权视图。安全管理员通过授权工作台对应的正式 API，给合成账号授予指定任职的查询权。第一份业务授予尝试采用不同定义的字段策略，Go 返回 400；两份原授予均未发生修订。 | 工资经办转至专属真实数据库。固定库保留正常查询入口。显式换版改用同一定义的字段策略 V2 后成功，版本引用、另一份 V1 及实际部门菜单分别回查。加强原件权限断言后，桌面用例首次在菜单重新挂载时超时；最终固定构建重跑通过。 |
| 四，前两阶段跨页返回 | 扩测招聘录用转入职。复用库的占编样本已存在同日起日，三个用例在准备时得到 409。独立新库中 5/6 通过；桌面录用转入职再返回时，姓名筛选为空。此时旧列表和新查询都是一笔，等待笔数无法判断已应用哪个筛选。 | 延迟真实姓名查询可复现。提交姓名后，办理记录立即收起旧行和计数；查询应用后才可打开新行。测试在请求仍挂起时验证没有可点旧行，查回后再核原查询、原件和返回焦点。整改进入最终产品 `3720307`。 |
| 五，完整复评 | 在最终 Web、同一 API 和实际数据库上从正常菜单或父页重查全部 45 类。复查合同前后继、名单两行、出勤、工资受限原件、两版授予、受委派账号、招聘及跨对象返回；再次逐键比较 406。 | 45 个唯一键与桌面、原生缩放、逐类结果四组覆盖完全相等。各批结果见第 2 节，前两阶段的原资料、后继、范围、共用控件及焦点见第 3 节。末轮完整评审没有新增主要问题。 |

在最终实址 4497 延迟真实姓名查询，旧的 14 个链接在等待期间全部收起。返回和浏览器后退均恢复「阶段三任用甲」与原行焦点。隔离环境还验证了迟到的旧查询、一次受控 503、重新提交后零匹配，以及恢复有效查询。

1440×900、100% 的两张业务办理参考页和第三阶段各页，资料卡宽 1260 CSS px，控制区上沿 64、高 64；岗位层级控制区高 65。Chromium 有界面窗口校准为 1280×900、DPR 1，再用原生缩放按键到 640×450、DPR 2。逐页检查横向边界、End 滚至末尾、Ctrl+Home 返回和可用控件的焦点及位置。无可写动作的原件检查返回入口与正文。45 类的页面级横向溢出均为零，薪酬原件末尾达到 485 px，返回聚焦原核定修订。按共享父页计量的对象均另开具体行或版本核验。[45 类实测尺寸、滚动、动作与焦点](data/407-detail-templates-phase3/viewport.csv) · [012 桌面和原生缩放](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)

## 5 本地验证与复查方法

- `make check` 包括文档治理、依赖边界、Go 单元测试及 vet、前端共享测试和类型检查。文档另跑 `make docs`，领域另跑 `make boundaries`。提交前分别检查工作区和暂存区的差异格式。
- 未筛选的 `make integration` 两个包均达到 Makefile 的 20 分钟时限，当时分别运行部门范围预览和固定国家目录。按改动及中断位置共复跑 18 个不同的真实 PostgreSQL 集成用例。十项办理／授权 417.556 秒通过，授权顺序与截止窗口 25.513 秒通过，另七项按包 33.284 与 296.747 秒通过。两处超时中断的原用例均在这七项中单独完成。更新断言后另查职责办理时刻、无固定期限及已有后继的合同。全仓剩余用例没有本轮完整通过结论。[办理和来源集成](../../internal/bootstrap/appointment_decision_integration_test.go) · [工资集成](../../internal/bootstrap/compensation_award_integration_test.go) · [职责与授权](../../internal/bootstrap/access_management_integration_test.go) · [合同](../../internal/bootstrap/employment_contract_integration_test.go) · [履职](../../internal/bootstrap/actual_duty_integration_test.go)
- 用 `make smoke` 的固定 Web 模式在独立 PostgreSQL 和 Chromium 跑九类关联回归。包括首次入职回包丢失、同日三笔、并行关系、兼岗受限、原笔改日冲突、再聘查回、合同往返、实际履职、工资及授权的桌面与原生缩放。另组走招聘录用接受、录用转入职与未来撤销、人事／招聘原件按现权交叉返回以及登记跨页。[人事与招聘](../../tests/e2e/first-hire.spec.ts) · [工资核定](../../tests/e2e/compensation214.spec.ts) · [查询授权、受限原件与撤权](../../tests/e2e/access-management.spec.ts)
- 最终产品两组共 **34/34**。四批关联 28/28（6.2m），招聘与办理记录专项 6/6（1.6m）。独立冒烟清单与手工验收清单的 2,097 项受测源文件、API 二进制、五份 Web 文件校验值一致。最终 `make check` 的 217 项脚本测试、32 项前端共享测试、Go 测试、vet、类型和边界检查通过。
- 复看有金额的专属样本，可执行 `make smoke SMOKE_PROFILE='smoke-407-pay-recheck --fixed-web' SMOKE_ARGS="--no-deps --project=chromium --grep '214 人员名录|214 同级薪酬|030 安全管理员逐份开通'"`。另用仅具人员和指定任职读权的账号实查 12,100 样本，任职返回 200，页面没有薪酬页签和金额，工资接口、准确 awardId/revision 原件均为 404。仅能读某任职金额的账号能查 8,000.00，两个任期的原件接口都不返回金额。具备原件读权但缺制度来源权限时，Go 在原件中保留获权金额并裁剪依据。[工资字段及原件的分层读取](../specs/m09/216-assignment-base-pay-contract.md)

## 6 固定环境及交接

| 用途与责任 | Web / API / DB | 用户从实际地址可复看 |
| --- | --- | --- |
| t03-first-e，本树按原检出归属维护 | 4496 / 8496 / 54496 | 沿原授权保留运行。人员、账号、部门、09007 区划从菜单复开。管理员没有跨人办理记录菜单，招聘录用目录无样本。[用户入口](http://127.0.0.1:4496) |
| details-407-e，本树维护 | 4497 / 8497 / 54497 | 保留一期、二期及本期新增合成人员、任职、原件和独立授权。第一批看 [407-A2](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/assignments/169c9fa9-74dc-4282-8dbf-445ecac433a6?contract=196f0bcc-3ee5-4ded-b7a3-edf4bb6f45cf)，第二批看[出勤采用](http://127.0.0.1:4497/personnel/employees/1ff0036a-b7b8-41ef-bb86-7fd8af2d6c7e/assignments/4a049128-9f8d-4b5c-b9e0-c30c37b6f8dc?assignmentDay=2026-04-05&action=a1fec53a-e50c-4e28-9fa6-6d49059de561)。 |
| details-407-e 的第三、第四批 | 同上 | p407-pay-read 从指定任职进入薪酬，固定样本为尚未定薪，无首次办理按钮。现行 030 目录开放定向工资查询；固定库中未给该任期插入测试写权。真实有金额的原件与重办方法在第 2、5 节。[固定工资查询](http://127.0.0.1:4497/personnel/employees/e5308d7d-b9a3-4855-9d55-8622c51c7bec/assignments/cd1260cc-edb5-44e8-af46-4b3507d4717c?tab=pay) · [受委派人的管理职责](http://127.0.0.1:4497/settings/security/grants/579a1d87-b75e-47a6-972a-f0b9c5872af1?tab=mandates&grant=427b7a16-873d-4dfe-9e7a-c3e9100638d7) |

从 `677f874` 更新前，分别保存两个库的备份、旧程序、Web 和构建清单。第一次切换 Web 和 API，第二次仅切换 Web。两次均核对每个库 229 张业务／配置／授权表的行数及排序后全行摘要；每次切换前后完全相同。固定库的容器、卷、既有业务历史及既有授权保留。4497 新样本经相应领域入口另行增加，4496 按原数据复查。最后核对运行中 API 与磁盘二进制、从两个用户原地址取回全部五份 Web 文件比对 SHA-256。最终入口摘要为 `90c6fa635a3b95b7d2f1bb4483bc2e4b76cf47c7918f04b05a7c58c2194b87ae`，运行中 API 为 `75368e051113814f1e3a9a668d6d54f625d158bdf9afc6eb83dc49410bf7fb31`。

报告内 45 个实页链接另外逐一打开。四批链接均定位具体对象，七个个人行栏目另验查看框、关闭及焦点。完整切换对账、桌面及缩放测量、专项首败日志和合成专属样本备份存于仓外私有验收目录 `407-phase3-J4rCWbMZ`。六个本次专属测试项目的容器、网络及卷均已回收。按集成日志中的容器 ID 另核销两个超时遗留的 PostgreSQL 及其匿名卷。固定的两个环境继续用于手工验收，复查点为用户验收结束或下次更新。4386 继续由 wt-dev-f 维护。[003 环境责任与保护](../adr/003-implementation-stages.md#acceptance-environment-update)

407 的适用规则及证据均已交接。M01 地址类型多段启停由该目录负责人在收到真实恢复需求时裁定。M02 区划批量更名、撤销误停和已采用来源的处置，由区划目录负责人在明确可调整记录、期间冲突及历史保护后决策。上述业务决定独立于本轮按现行合同完成的 45 类复查。[407 归档交接](../archive/plans/407-detail-maintenance-templates.md#62-最终验收与归档)
