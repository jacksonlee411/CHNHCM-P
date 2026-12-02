# CHNHCM-407 三套详情维护模板第二阶段验收

## 1 结论与基线

2026-12-01，第二阶段 30 类通过。与第一阶段的六类合计 36/45。按 406 类型键逐类计数，同一父页的明细、范围或策略各有自己的样本和验证结果。两个手工环境使用产品提交 `94781cb687ca74d5fc5951878e5283480022181e`。[分批方案与三轮方案评审](../archive/plans/407-detail-maintenance-templates.md#5-第二阶段分批方案) · [406 对象原表](data/406-detail-object-survey/objects.csv) · [阶段一验收](407-detail-templates-phase1.md)

固定工作树 wt-dev-e 从 `8fa9f58` 开始，已有 20 个本地提交，工作区和 stash 为空。保留第一阶段产品 `a0468fb` 及交接，合入主线 `1569e74`，同步提交 `6018bd0`。文档登记表按路径合并，目录按登记重新生成。先提交批次方案 `b213a58`，再提交受测产品。核对依据包括 012、316、按日维护 120、121 和各对象的现行合同。[共享交互](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-maintenance-templates) · [模型分类](../architecture/316-object-and-configuration-models.md#maintenance-presentation) · [按日合同](../specs/m02/120-dated-maintenance-technical-contract.md) · [接入矩阵](../specs/m02/121-dated-object-admission-matrix.md)

第二阶段后续复评修复了旧修订刷新、薪酬原件、编制下钻与维护的返回焦点和页签关联。当前固定环境及后续样本见[最新复验记录](407-detail-templates-phase2-retest.md)。

## 2 逐类验收矩阵

下表为 4497 可复查的合成样本。除“人员 → 人员”外，配置菜单均从“设置”进入。用 admin 复核经办，用 reader 复核查询或拒绝。人员明细链接打开同一个人，请在对应栏目选择“查看”。版本行的“原件”链接带来源及记录；地址类型和规则按表中入口选修订或版本。

### 2.1 已复用页面

版本模板以同构建部门资料卡及控制区为参照，先实测三个已复用入口。角色发布和引用另对照同构建的安全管理详情。

| 406 类型键和对象 | 正常入口 | 保存单位 | 实测结果及可复查样本 |
| --- | --- | --- | --- |
| `enterprise` 企业 | 组织配置 → 企业 | 本企业所选记录 | 唯一直达 LOCAL。1900-01-01 原件只读。隔离库办理新增、更正、删除与启停，取消和响应丢失后均能查回。 [企业](http://127.0.0.1:4497/settings/organization/enterprise/83d3f75d-765e-4d8c-a1a0-de0e3331887b) · [原件](http://127.0.0.1:4497/settings/organization/enterprise/83d3f75d-765e-4d8c-a1a0-de0e3331887b?sourceVersion=67b9a27c-9550-49b7-b977-9d5ecef6b399&selectedRecordId=3e05ebd4-66dd-4d3d-bd7d-211a337403dc) |
| `bu` 业务单元 | 组织配置 → 业务单元 | 本 BU 所选记录 | P407BU 首期更名为「407 验收单元」；2029 年后继仍叫「407 验收单元初期后续」。更正前来源仍为原名。 [业务单元](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222) · [更正前](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222?sourceVersion=6695bd2e-bbdc-4003-a35a-fa78b3e201cf&selectedRecordId=e9a5736b-c5ee-4d0c-86e2-999ad05b1014) · [后继](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222?selectedRecordId=3c5564ae-4fc1-47b0-9c73-891ea499f599) |
| `role` 业务角色定义 | 安全管理 → 角色 → 搜索 407 部门查询 | 同一角色的发布版 | V2 新增部门历史读取。既有 p407-reader 的授予仍列 V1 角色、V1 范围和 V1 字段；返回后定位原引用。 [角色 V1](http://127.0.0.1:4497/settings/security/roles/19137e3a-dfc6-437e-94d2-2c10c7147207?q=407+%E9%83%A8%E9%97%A8%E6%9F%A5%E8%AF%A2) · [引用的授予](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=19137e3a-dfc6-437e-94d2-2c10c7147207) |

### 2.2 人员明细

当前资料维护模板，以同构建人员详情和更正页为参照。每行各验证两次“应用”，第一次放弃整份、更正值全部回退，第二次只按一次整份“保存”。每次行内应用后都核对服务端来源仍是进入编辑时的那一版。

| 406 类型键和对象 | 正常入口 | 保存单位 | 实测结果及可复查样本 |
| --- | --- | --- | --- |
| `document` 身份证件 | 个人资料 → 身份证件 | 本人整份草稿 | 签发机关由「合成签发机构乙」改为「合成签发机构甲」。查询者证件号遮罩。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |
| `address` 个人地址 | 个人资料 → 地址 | 本人整份草稿 | 街道门牌由「合成住址乙」改为「合成住址甲」。保留原类型修订；换选国家、区县与祖先按北京办理日校验。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |
| `contact` 联系方式 | 个人资料 → 联系方式 | 本人整份草稿 | 电话值由「10004071」改为「10004072」。旧来源仍能读到当时的获权电话。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |
| `relative` 家庭成员与紧急联系人 | 个人资料 → 家庭成员与紧急联系人 | 本人整份草稿 | 家庭联系人职业由「合成职务乙」改为「合成职务甲」。受限角色按字段及行授权查看。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |
| `education` 教育经历 | 个人资料 → 教育经历 | 本人整份草稿 | 学校由「合成院校乙」改为「合成院校甲」。在读经历可不给结束年月。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |
| `credential` 专业技术与资格证书 | 个人资料 → 专业技术职称、职业资格与技能等级证书 | 本人整份草稿 | 颁发机构由「合成颁发机构乙」改为「合成颁发机构甲」。证书取得日期随凭证保存。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |
| `bank` 人员银行账户 | 个人资料 → 银行账户 | 本人整份草稿 | 开户支行由「合成支行乙」改为「合成支行甲」。普通 reader 不显示银行栏目；隔离用例核显示掩码、明文核对及无权三种情况。 [个人资料](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464) |

### 2.3 组织与基础资料

版本模板以部门详情、更正表单为参照。目录采用日另对照行政区划，单区间和整套用途来源采用各自的版本选择。

| 406 类型键和对象 | 正常入口 | 保存单位 | 实测结果及可复查样本 |
| --- | --- | --- | --- |
| `addrtype` 个人地址类型 | 人员配置 → 地址类型 | 单项配置修订 | P407 的首次生效日为 2020-01-01，停用日为 2027-02-01。更正后的「407 周转地址」和上一条修订「407 周转住址」均可查。查询账号直读为 403。 [地址类型](http://127.0.0.1:4497/settings/personnel/address-types/1b7a82b4-75ae-4dbb-bcae-b6e161015de0) · [变更日志](http://127.0.0.1:4497/settings/personnel/address-types/1b7a82b4-75ae-4dbb-bcae-b6e161015de0?tab=history) |
| `country` 国家／地区 | 基础资料 → 国家/地区 → 搜索 MO | 受控国家记录 | MO 显示澳门及获权英文名。1900-01-01 可按记录与来源打开；隔离用例更正、丢弃、选准确原件及停选后拒绝新采用。 [澳门](http://127.0.0.1:4497/settings/basic-data/country-regions/b0666d69-c3c0-5a3d-87ff-307e8b440bdf) · [原件](http://127.0.0.1:4497/settings/basic-data/country-regions/b0666d69-c3c0-5a3d-87ff-307e8b440bdf?sourceVersion=5ab1d3ec-91b2-447d-a9af-79adbc16a79d&selectedRecordId=7c2e1340-56f7-4261-aa01-86705c43852e) |
| `location` 企业地点 | 组织配置 → 地点 → P407LOC | 本地点所选记录 | P407LOC 在香港中西区采用「验收一号」，2029-01-01 独立后继采用深水埗区「验收二号」。原来源保留当时国家、区县和地址。 [地点](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d) · [原采用](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d?sourceVersion=5733d099-860f-41c9-ab20-63607addc2d8&selectedRecordId=a235d60a-b3f8-4e7e-983e-1316e9c1f012) · [后继](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d?selectedRecordId=1434bf58-9efb-442f-9126-8b9bf5dd7239) |
| `legal` 法律实体 | 组织配置 → 法律实体 | 本法律实体所选记录 | 用人单位的 1900-01-01 记录可按原来源读取。登记资料成对校验、清空与取消另由 206 实页核对，采用国家按其业务日重验。 [法律实体](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8) · [原件](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8?sourceVersion=a420d521-684e-40b3-8801-9f861a7d061b&selectedRecordId=7f65ea25-a239-4bc4-993f-0e5374c710c7) |
| `purpose` 法律实体用途与绑定条目 | 法律实体 → 用途与绑定 | 单行及预期整套版本 | 原版仅有用人单位资格声明。新增业务单元绑定后，2027-04-01 起适用，2027-08-01 起失效；旧版没有该绑定。返回法律实体时焦点在用途页签。 [用途与绑定](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8/purposes) |

### 2.4 职务、岗位与编制

版本模板以部门详情为参照。岗位定义、汇报安排和核编三条入口分别进入，结构树及部门分配表保留在各自正文中。

| 406 类型键和对象 | 正常入口 | 保存单位 | 实测结果及可复查样本 |
| --- | --- | --- | --- |
| `function` 职类 | 职务配置 → 职类 | 本职类所选记录 | P407-FN 有 2026、2029 两个节点；选后继显示新名，旧发布来源只读。职务保留采用的分类。 [职类](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39) · [后继](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39?selectedRecordId=15100c97-93e4-4304-925b-ace95d2b61a6) · [原件](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39?sourceVersion=fab3b5f0-334c-4448-a844-10c3ca45ee15&selectedRecordId=a798bb8c-c6d7-463f-a979-ad270278f45c) |
| `family` 职务系列 | 职务配置 → 职务系列 | 本职务系列所选记录 | P407-FM 的两个节点和原主名称分别可查。读者从系列菜单查看，退回原选行。 [职务系列](http://127.0.0.1:4497/settings/staffing/job-families/82b961ed-085c-4bd7-8c05-71e5c8940927) · [原件](http://127.0.0.1:4497/settings/staffing/job-families/82b961ed-085c-4bd7-8c05-71e5c8940927?sourceVersion=08f62cc6-a51f-497f-896e-3d744576eaa4&selectedRecordId=78303d3a-1705-45e3-9561-fdc5dba0264b) |
| `job` 职务 | 职务配置 → 职务 | 本职务所选记录 | P407-JOB 引用本批职类、系列和一级。2029-01-01 显示后继名称，旧职务原件仍按原采用读取。 [职务](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9) · [原件](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9?sourceVersion=fbe1e96d-efad-4e2c-9938-b9a054efa891&selectedRecordId=c2dc1037-fccd-404b-9628-e4e30658d03d) |
| `grade` 职级 | 职务配置 → 职级 | 本职级所选记录 | P407-G1 的 2029-01-01 后继更名，原件仍为「407 一级」。薪标与计划能定位当时采用的来源。 [职级](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350) · [后继](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350?selectedRecordId=f5d3a2c3-78e3-461c-84d0-fcd093caba82) · [原件](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350?sourceVersion=57c04fc8-3e94-4fbe-ab58-a01fb9142c5a&selectedRecordId=b7a9696f-c572-4320-8c9c-1aa7a78121bb) |
| `ladder` 职级阶梯 | 职务配置 → 职级阶梯 | 阶梯与有序成员一笔 | P407-L 的 2026 次序为一级、二级。2029 节点为二级、一级，旧版仍按原顺序展示。 [阶梯](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161) · [调序后](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161?selectedRecordId=38fabc7b-9515-44b7-a82c-35deb782b3d5) · [原件](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161?sourceVersion=88fc218b-fc64-4115-b6af-3537b93c76a7&selectedRecordId=8a541346-9028-47c1-b663-d4d67743399d) |
| `position` 岗位 | 职务配置 → 岗位 | 本岗位所选记录 | P407-POST 在 2029-01-01 更名。现行定义、按结构日查到的上级、岗位编制分别可读；旧定义只读，返回仍为原岗。 [岗位](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30) · [原件](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30?sourceVersion=f69f7d0e-23c2-45ef-84c9-6ecf01519b4e&selectedRecordId=4645aa16-9f4f-4d2e-a106-37f2b070270f) |
| `hierarchy` 岗位汇报层级 | 岗位列表 → 更多操作 → 查看岗位上下级 | 整次上级安排的结构版本 | 结构日 2026-01-01，407 执行岗汇报给 407 负责人。按封存版本定位原节点，再返回当前结构，仍见同一条边。跨部门移上级及失权另验。 [封存结构](http://127.0.0.1:4497/settings/staffing/position-hierarchies?businessAt=2026-01-01&focus=2663e5a6-e470-4e64-b5c1-5e67bc5a3e30&sourceVersion=96ebab1a-36f9-464c-928e-37302391e189) |
| `quota` 编制额度（部门、岗位） | 岗位详情 → 岗位编制 | 岗位核编或调编一笔 | 执行岗 2026-01-01 核编 2。未来调至 3，第一次放弃仍为 2，保存后在 2028-05-01 读到 3。部门同日调剂及只读原件另验。 [原定额](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30/quota?selectedRecordId=3407f8c2-3fc6-4b8e-a0ef-92cac06281e8&tab=basic) · [未来定额](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30/quota?selectedRecordId=3f021db5-2a30-42af-b886-c31e63c910bd&tab=basic) |
| `staffrule` 任职与占编规则行 | 职务配置 → 任职与占编规则 → 筛选 407 验收员工 | 单行及预期整份规则 | 筛选「407 验收员工」。2027-04-01 起仅按职务，插入 2027-06-01 后继按岗位免占编。原版仍只有一行，现版两行按边界衔接。 [任职规则](http://127.0.0.1:4497/settings/staffing/assignment-policies) |

### 2.5 薪酬配置

版本模板以部门资料卡为参照，计划与职级阶梯同构建另作布局对照。三类计划记录分别核对父页保存、旧日和当次资料。

| 406 类型键和对象 | 正常入口 | 保存单位 | 实测结果及可复查样本 |
| --- | --- | --- | --- |
| `rate` 职级薪酬标准 | 薪酬配置 → 职级薪酬标准 | 一份薪标的按日记录 | P407-G1 的人民币月标准自 2026-01-01 为 6000，自 2027-01-01 为 7000。旧日、后继与变更日志当次资料分别查回。 [原额](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=5c9f4da0-b76d-4adb-b96a-f8b448e3dd3f) · [后继](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=95a17066-6631-4f39-b0a5-680ae88bca9b) · [当次资料](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=5c9f4da0-b76d-4adb-b96a-f8b448e3dd3f&tab=history&sourceVersion=327a8065-35c5-40a7-bfe2-81f476e1f4df) |
| `plan` 薪酬计划 | 薪酬配置 → 薪酬计划 | 整份计划 | 407 工资计划保留 2026、2027、2028 三个节点。最新节点同时提交金额与范围，早期计划及采用的薪标有独立来源。 [计划](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be) · [当次资料](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=576d0a1e-c905-4753-bf77-727aacba4460&tab=history&sourceVersion=f7501cdf-1330-4c8a-ac29-7440d8e8f0c6) |
| `component` 薪酬计划组成项 | 薪酬计划 → 薪酬组成 → 编辑阶段津贴 | 行内确定，随整份计划保存 | 阶段津贴从 300 到 350。以 350 为基础改 375 并确定行，放弃计划后仍为 350；重办保存后为 375。 [津贴 375](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) |
| `scope` 薪酬计划适用范围 | 薪酬计划 → 适用对象 → 指定范围 | 范围随计划版本保存 | 从企业通用改为指定法律实体，与津贴一同放弃后仍是原计划；2028-01-01 整份保存后可见指定单位。Go 核完整引用期、限制维度、排除和原采用。 [限定范围](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) · [早期计划](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be) |

### 2.6 授权策略

版本模板以同构建角色详情和账号控制区为参照。按类型筛选后分别进入 V1，返回目录仍保留类型、名称及原行链接焦点。

| 406 类型键和对象 | 正常入口 | 保存单位 | 实测结果及可复查样本 |
| --- | --- | --- | --- |
| `scopeDef` 数据范围策略定义 | 安全管理 → 角色 → 列筛选范围策略 | 同一范围策略的发布版 | 「407 单元范围」V1 绑定指定 BU；发布 V2 后从 V1 的版本引用仍找到同一账号及旧授予。 [范围 V1](http://127.0.0.1:4497/settings/security/roles/43622938-da59-4700-a64d-69eb2e933cdd?versionKind=scope&q=407+%E5%8D%95%E5%85%83%E8%8C%83%E5%9B%B4) · [原授予](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=43622938-da59-4700-a64d-69eb2e933cdd) |
| `fieldDef` 字段策略定义 | 安全管理 → 角色 → 列筛选字段策略 | 同一字段策略的发布版 | 「407 编码名称」V1 允许读取编码、名称；V2 发布后原授予明细仍指 V1。查询者直达版本详情得 403。 [字段 V1](http://127.0.0.1:4497/settings/security/roles/c018d89b-c401-489d-a1c7-77ace8f83ff6?versionKind=fields&q=407+%E7%BC%96%E7%A0%81%E5%90%8D%E7%A7%B0) · [原授予](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=c018d89b-c401-489d-a1c7-77ace8f83ff6) |

## 3 业务日期、原采用和权限

人员七行在各自弹框内沿用原值，应用后回到该行。第一次办理逐行读取同一服务端来源，放弃整份、刷新再开均见七个原值。第二次整份保存从 `1800518c-3028-400e-878e-0c346b107c6b` 变为 `b959b85e-714b-4ae4-b79c-e32ac400fced`，七项新值按原行身份查回。505 的当前栏目与 501–503 的历史投影各有范围。本次另实读保存前的确切来源，姓名、编号及当时获权的联系方式可查，教育等 505 栏目遵循其当前资料合同。[本次保存前的获权原件](http://127.0.0.1:4497/personnel/employees/a3704578-c98d-4ff3-9bd0-ebed697e5464?source=1800518c-3028-400e-878e-0c346b107c6b) · [个人资料合同](../specs/m01/505-personal-profile-contract.md)

组织选用按对象合同核验。人员新选国家／区县取北京办理日，地点取该地址的采用日并核区县祖先；留用原引用保留原采用。法律实体的登记国家取该项业务日。部门上级覆盖完整启用段，岗位管理上级按边的全期间检测两端和未来链，聘任用途须覆盖任期。地点原采用与后继分别使用中西区、深水埗区。带缺口的上级或范围、合法的未来变更和更正前来源由 Go 与真实数据库复核。日期、金额、状态和授权仍由所属 Go 域决定。

按日版本从列表进入时，详情使用 Go 选出的生效记录；选择日期后，记录身份决定显示的字段，日志原件再固定来源版本。以 BU 为例，前段更正后，独立的下一条名称仍保留。沿用前段资料的停用节点依对象合同继承，恢复时保存的独立资料另查。地址类型的时间轴只表示同一启用区间的资格边界；查看旧名称和旧停用安排走配置修订。岗位的定义日、结构日、统计日各有入口。薪酬标准和计划撤去可撤节点后回到前段，仍可查当次来源；计划旧版保留其保存时采用的薪标。规则页选择的是整套资料的发布版，每一行的起日和首个不适用日决定其适用期间。安全定义使用发布版号，授予明细显示实际绑定的三项版本。以上分别按样本测试，与当天名单、记录时刻或法人登记日分开读取。

从角色、范围策略和字段策略 V1 的「版本引用」分别进入 p407-reader 的同一份授予 `d955efd4-fdd6-44f7-943d-b193e06d0974`，三项都指 V1。该账号实际从部门菜单仅看到原 BU 的一个部门，可查原部门，人员与计划直读取 404，安全管理取 403。普通 reader 可以查看合成人员的六类非银行栏目；证件号按权遮罩，银行栏目不出现。该账号直达个人地址类型及三种安全版本均为 403。银行字段受限与仅掩码的读者分别在独立冒烟库复验。[原授予明细](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=19137e3a-dfc6-437e-94d2-2c10c7147207) · [范围内部门](http://127.0.0.1:4497/settings/organization/departments/39e03947-cf41-4e70-9072-f5b9acc40e9c)

## 4 实现评审和复验

1. 对照已有实现。企业、BU 和角色直接通过共用页，七个人员子项也沿用人员草稿。用受限样本先暴露了银行写权不足的 403，整笔资料均未写入。只在 4497 通过 upgrader 初始化开发用敏感资料夹具，再用正式页面办理。规则页顶部缺保存、用途与绑定及岗位树缺统一身份区，职务和薪酬等页重复实现详情外框。将这些页面接入 RecordPage 和共用资料卡，保留业务控件及 Go 准入。
2. 按菜单做首轮浏览器回归，45 个场景中 43 个通过。两项首败均在任职规则表单，用键盘越过最后一个日期控件时未聚焦页首保存。排除原生日历隐藏控件后，桌面与原生 200% 均可直接保存。复评还修订了更正取消文案、返回编辑触发按钮、用途页签以及地址类型的选日、分页和原行返回。新增断言覆盖取消焦点及旧修订退出。
3. 在最终构建按对象回看日期、字段、只读和实际返回。实测工具早先在路由或查询加载完成前读取，曾记录到离页前的“返回列表”和空标题；改为等待目标标题或列表行就绪，再读浏览器实际焦点。18 个由普通行进入并提供“返回列表”的详情全部回到原行链接，包括人员和部门参照。用途返回原页签，人员七行关闭后回到原行，发布版引用回到对应定义。
4. 完整复评覆盖下表检查、上列 30 类、22 项真实 DB/API 用例，以及两个地址的保留样本。最终构建的正常办理、取消、原件和权限均与独立预期一致，未发现新增主要问题。

| 检查 | 受测范围与结果 |
| --- | --- |
| 文档、边界、代码 | `make check` 通过文档规则、边界、Go 单元、vet、运行脚本检查、前端 TypeScript 和差异检查。交接文档首检发现六个小节需按 014 使用数字编号；修订后重跑 `make docs` 和 `git diff --check`。 |
| 真实数据库及 API | 使用 integration 目标的两个 Go 包及 integration 标签，按影响分两组分别运行 16、6 个测试根，均通过。首组含人员整份、地址采用、银行、教育凭证、授权版本、薪标与计划、企业、法律实体、地点与部门原路径；补组含国家目录、部门上级全期及并发、聘任用途和岗位汇报。 |
| 仓库浏览器 | 以 smoke 目标的 local-bu 驱动构建专属库和固定 Web。首轮 43/45，修复后的最终分片 39/39，含两项首败、两类规则丢包查回、地址类型、薪标与计划、授权版本、岗位树和部门调剂。两轮有交集，按各自分母登记。 |
| 同构建实页 | 4497 的 admin 从菜单或父页逐类进入，并对照人员及部门。1440×900、100% 时资料卡宽 1260 CSS 像素，控制区上沿 64；普通控制区高 64，岗位汇报页容纳 40 像素查找框时实高 65。所有页面横向溢出为零。 |
| 原生 200% | 有界面 Chromium 先实测 1280×900、DPR 1，再原生放大至 640×450、DPR 2。30 类及两项参照都核对正文、End、Ctrl+Home 和动作可聚焦；七个明细另逐行打开、关闭弹框并还焦。全部横向溢出为零。短视口使用文档纵向滚动。 |

最终构建也重走了第一阶段的人员、账号、部门、行政区划、办理明细和招聘录用。六页桌面卡宽均为 1260，控制区均高 64，原生 200% 均能滚至末尾、回到动作区。录用再验按编号查询、放弃改期、查看旧单与返回原行焦点。六类继续计入累计数。

逐项卡宽、控制区高度、原生可滚距离、查询账号结果和键盘返回见 [30 类视口及焦点读数](data/407-detail-templates-phase2/viewport-and-return.csv)。个人明细分别实测弹框，卡宽取同一人员父页；组成和范围分别在计划正文核对。

复验定位见 [规则与原生键盘](../../tests/e2e/hire400.spec.ts)、[人员资料和权限](../../tests/e2e/personnel.spec.ts)、[地址类型](../../tests/e2e/personnel-address-types.spec.ts)、[岗位上下级](../../tests/e2e/staffing312-hierarchy.spec.ts)、[部门调剂](../../tests/e2e/staffing315-allocation.spec.ts)、[计划与引用](../../tests/e2e/compensation-plans210.spec.ts) 和 [安全版本与委派](../../tests/e2e/access-management.spec.ts)。

<details>
<summary>真实数据库/API 的 22 个复验入口</summary>

从仓库根目录运行以下命令。每个测试自行创建并清理专属 PostgreSQL。

```bash
go test -tags=integration -timeout=32m -count=1 ./tests/integration ./internal/bootstrap \
  -run '^(TestDepartment133RenameKeepsHistoryAndRequiredQualification|TestPersonnelAddressFamily|TestPersonnelAddressTypeRevisionAndRowAdoption|TestPersonnelBankHealth|TestPersonnelWholeProfile|TestPersonnelEducationCredentials|TestPersonnelPrimaryDocumentLifecycle|TestAccessManagementDelegationAndSharedVersions|TestCompensationGradeRateLifecycle|TestCompensationPlanSharedRatesAndAdoptions|TestCompensationPlanScopedReferences|TestCompensationPlanGradeChangeAndOriginalScope|TestEnterprise304MaintenanceAndRecovery|TestLegalEntity206ExactCountry|TestLocation204Acceptance|TestPersonnelAddressTypePeriodUpgrade|TestDepartmentParent131WindowsAndInvariantFailure|TestCountry200CatalogRestartAndMaintenance|TestDepartmentParent133SparseFetchUsesOneSnapshotAndFutureCoverage|TestFirstHireAndPurposeProtection|TestHire400PurposeRecheckOrdering|TestStaffing312Hierarchy)$'
```

</details>

## 5 固定环境交接与剩余事项

| Profile | 实际端口 Web / API / DB | 此次更新与实址复查 |
| --- | --- | --- |
| t03-first-e | 4496 / 8496 / 54496 | 保留原容器、卷、实例及既有授权。由实际登记 4496 的旧检出路径启动对应 profile，产品与 Web 来自本次 P 仓固定构建。admin 从 14 个入口、reader 从 12 个入口实读；原入职凭证仍可从确切来源打开。 |
| details-407-e | 4497 / 8497 / 54497 | 保留隔离手工数据，提供上表全部样本。admin、reader 及范围受限 p407-reader 使用本地开发预设口令。经办写样本及银行开发夹具落在此环境或独立冒烟库。 |

两个库原为迁移 66。先分别备份数据库与固定构建，用恢复副本运行 upgrader 到 69，再停本 profile 做切换前备份、升级和全行摘要核对。两边各对账 227 张业务、配置及既有授权表；查询授权另按主体、授予身份、动作、字段、范围、原来源、期限及拒绝语义逐项对齐。4496 有 12 条定向查询授权，4497 有 4 条，前后摘要一致。通过原地址核准运行中的 API 二进制、实例、连接库及全部 5 份前端资源，入口 SHA-256 为 `3ec0a16a0222342ae4961556b29f12a6ba49c7291ddaeafb07fe8837da16a916`。备份留在仓外私有目录 `407-phase2-5WdMLm6a`。

4496 的 09007 现存四个节点（1900-01-01、2026-12-01、2026-12-02、2026-12-03），按本次实读保留。reader 查账号、跨人员办理登记簿均为 403，查该区划为 200。两个专属冒烟 profile 已自动回收其容器、网络、卷和运行进程。两个手工环境由 wt-dev-e 保留运行，复查点为用户验收结束或下次更新；4386 由 wt-dev-f 负责。[4496 原办理](http://127.0.0.1:4496/personnel/actions/2952fe9a-36ed-4500-b672-17ce2095aa57) · [4496 区划](http://127.0.0.1:4496/settings/basic-data/geo-areas/c1088a8a-ed60-5317-a5b7-c80e565de12c)

业务决策继续单列。地址类型现有单个启用区间允许更正停用日期；真实停一段再恢复是否扩为多区间、多个行政区划是否成批更名，以及目录误停能否撤销并怎样处理已采用来源，均留待业务决定。第三阶段余下九类办理对象为 `employment`、`assignment`、`contract`、`appoint`、`appointrow`、`observation`、`award`、`grant`、`mandate`。办理明细 action 和招聘录用 offer 已在第一阶段验过。
