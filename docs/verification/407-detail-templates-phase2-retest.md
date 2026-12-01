# CHNHCM-407 第二阶段分批复评与实页复验

## 1 结论与构建

2026-12-01 在固定工作树 wt-dev-e 复评。第二阶段六批 30 类逐类通过。第一阶段六类继续计入，总计 **36/45**。最后一轮从实际地址重走全部 30 类，未发现新增主要问题。

复评起点为 `78fc5f8`，含第二阶段原产品 `94781cb` 和分批方案 `b213a58`。第一阶段产品与交接为 `a0468fb` 和 `8fa9f58`。同步基线含主线 `1569e74`。首批修复为 `c99be04`，保存定位和筛选修复为 `9627df5`。部门及岗位编制的返回修复进入最终产品 `677f874c8fb30bc34925dc3a20cce2d675213f28`。逐类验收沿用 406 类型键。

[407 分批方案](../archive/plans/407-detail-maintenance-templates.md#5-第二阶段分批方案) · [第二阶段首次验收](407-detail-templates-phase2.md) · [第一阶段验收](407-detail-templates-phase1.md) · [406 对象清单](data/406-detail-object-survey/objects.csv)

## 2 多轮评审与整改

| 轮次 | 实际发现和影响 | 修正及复验 |
| --- | --- | --- |
| 一，原固定构建的业务回读 | 业务单元取消插入后焦点到了更多操作。用途和占编规则刷新丢失版本及筛选，管理员重新看到新增。地址类型原件显示现名且刷新回新版，失效日期落到另一条可更正的记录。薪标和计划的历史接口能读，页面却被已撤去的现行记录挡住。 | 两类规则使用独立的版本、筛选参数，编辑时固定预期版本。地址类型从所选修订取名称和记录时刻，并明确提示失效日期。薪酬原件由 Go 按现权直接读取。共用编辑器按实际办理入口还焦。 |
| 二，键盘往返及行采用 | 旧资料可重开后，地址类型和两类规则退出原件仍可能落焦到正文。薪酬的办理前资料在折叠的来源明细内。原先的单地址手工样本不足以区分两行各自的采用。 | 分别恢复到上一条修订、资料版本、当次资料或办理前资料。补充同类型两修订双地址样本，逐行核对来源和放弃整份后的原资料。 |
| 三，页签与异常返回 | 地址类型和薪酬的页签缺少对应的命名面板。共用组织页签组缺少名称，职务、编制和安全版本的部分页签指向未挂载的面板。薪酬打开无效来源后，返回日志没有可还焦的原链接。 | 复用共用详情面板，保留页签和面板的双向命名，选中后才呈现对应内容。无原链接时回到获权详情标题。012 明确区分主按钮和菜单动作的取消焦点。 |
| 四，交叉复核保存与筛选 | 从选中的停用日更正为新日期，Go 已保存新边界，地址却留下旧日，页面误报所选日失效。规则输入筛选后，快速操作可能命中尚未收敛的旧结果。 | 成功保存和原提交查回都用服务端结果更新当前边界，移除停用日后交由 Go 选择当前节点。旧外部链接仍提示失效。输入即时更新匹配行并保留地址筛选，测试等待唯一目标。合成样本连续 12 次输入，立即读取均为 2 个匹配行。 |
| 五，复核全部对象和部门编制下钻 | 从部门编制统计进入某个岗位再返回，额度与日期正确，焦点却离开原岗位。取消部门调整时焦点落到正文，取消岗位的主按钮调编时则落到更多操作。核对部门分配的历史页签时，未选页签缺少对应面板。 | 浏览器历史记住发起下钻的链接，显式返回也携带该链接。取消回到实际发起编辑的按钮。部门分配复用共用的命名面板。按 2028-05-01 核对执行岗 3 编、另一个直属岗位 1 编和一个未核编岗位，合计 4 编。 |
| 六，最终构建完整复评 | 从两个实际地址重走正常菜单或父详情，逐项复核桌面、原生缩放、原修订、权限及焦点。另从部门统计依次进入部门额度、岗位额度，用页面返回和浏览器后退分别返回。 | 经办与查询两种角色均回到原岗位、统计日和部门筛选，查询角色不能调整。第二阶段 30 类与第一阶段六类均有实页记录。 |

## 3 三十类验收矩阵

除人员明细从「人员 → 人员」进入外，配置菜单从「设置」进入。七类人员明细逐行应用后都读取同一服务端版本。第一遍放弃整份并重开核对七个原值，第二遍整份只保存一次。原来源与当前来源分别为 `e1265f4f-e8d6-42a8-8e53-55fbfdcdd020` 和 `815de6b7-d826-4c5c-98ca-9833b0b08fad`。

### 3.1 先验共用页

| 406 类型键和对象 | 正常菜单或父页入口 | 保存单位 | 本轮实测及样本 |
| --- | --- | --- | --- |
| `enterprise` 企业 | 组织配置 → 企业 | 本企业所选记录 | 从菜单直达本企业。首条、插入、更正、删除、启停及查询只读经独立库复验。[1900 年原件](http://127.0.0.1:4497/settings/organization/enterprise/83d3f75d-765e-4d8c-a1a0-de0e3331887b?sourceVersion=67b9a27c-9550-49b7-b977-9d5ecef6b399&selectedRecordId=3e05ebd4-66dd-4d3d-bd7d-211a337403dc) |
| `bu` 业务单元 | 组织配置 → 业务单元 | 本 BU 所选记录 | 2029-01-01 后继为「407 验收单元初期后续」。旧版保留「407 验收单元初期」。[原件](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222?sourceVersion=6695bd2e-bbdc-4003-a35a-fa78b3e201cf&selectedRecordId=e9a5736b-c5ee-4d0c-86e2-999ad05b1014) · [后继](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222?selectedRecordId=3c5564ae-4fc1-47b0-9c73-891ea499f599)。键盘取消插入回到「插入记录」。 |
| `role` 业务角色定义 | 安全管理 → 角色 → 搜索 407 部门查询 | 同一角色的发布版 | 角色发布 V2 后，原授予仍采用 V1 角色、V1 范围、V1 字段。[定义 V1](http://127.0.0.1:4497/settings/security/roles/19137e3a-dfc6-437e-94d2-2c10c7147207?q=407+%E9%83%A8%E9%97%A8%E6%9F%A5%E8%AF%A2) · [查看原授予](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=19137e3a-dfc6-437e-94d2-2c10c7147207) |

### 3.2 人员明细

| 406 类型键和对象 | 正常菜单或父页入口 | 保存单位 | 本轮实测及样本 |
| --- | --- | --- | --- |
| `document` 身份证件 | 个人资料 → 身份证件 | 本人整份草稿 | 签发机关从「复验签发机构甲」改为「复验签发机构乙」。reader 查看遮罩证件号。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) |
| `address` 个人地址 | 个人资料 → 地址 | 本人整份草稿 | 街道门牌从「复验住址甲」改为「复验住址乙」。双地址样本还分别查回同一类型的两次采用。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) · [双地址](http://127.0.0.1:4497/personnel/employees/537108ff-351d-4158-b296-d59c0c0cbfae) |
| `contact` 联系方式 | 个人资料 → 联系方式 | 本人整份草稿 | 联系电话从「10004072」改为「10004071」。保存前的获权电话可从旧来源查回。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) · [原电话](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72?source=e1265f4f-e8d6-42a8-8e53-55fbfdcdd020) |
| `relative` 家庭成员与紧急联系人 | 个人资料 → 家庭成员与紧急联系人 | 本人整份草稿 | 联系人职业从「复验职务甲」改为「复验职务乙」。reader 可打开获权的家庭联系人行。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) |
| `education` 教育经历 | 个人资料 → 教育经历 | 本人整份草稿 | 学校从「复验院校甲」改为「复验院校乙」。历史回执遵循 505 约定。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) |
| `credential` 专业技术与资格证书 | 个人资料 → 专业技术职称、职业资格与技能等级证书 | 本人整份草稿 | 颁发机构从「复验颁发机构甲」改为「复验颁发机构乙」。查询者能在当前凭证行查看获权字段。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) |
| `bank` 人员银行账户 | 个人资料 → 银行账户 | 本人整份草稿 | 开户支行从「复验支行甲」改为「复验支行乙」。reader 的档案中无银行栏目。[打开人员栏目](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72) |

### 3.3 组织及基础资料

| 406 类型键和对象 | 正常菜单或父页入口 | 保存单位 | 本轮实测及样本 |
| --- | --- | --- | --- |
| `addrtype` 个人地址类型 | 人员配置 → 地址类型 | 单项配置修订 | 旧标题「407 周转住址」和原记录时刻在刷新后可查。失效日期显示提示。回到当前修订时焦点回到「上一条修订」。从所选停用日更正并保存后，选中服务端接受的新日期。[更正后的停用日](http://127.0.0.1:4497/settings/personnel/address-types/056afc3e-0f10-4d93-9354-130f0a615784?day=2028-08-01) · [旧修订](http://127.0.0.1:4497/settings/personnel/address-types/1b7a82b4-75ae-4dbb-bcae-b6e161015de0?tab=history&revision=e7c7084b-9e82-4829-b0f3-7c823279585d) |
| `country` 国家／地区 | 基础资料 → 国家/地区 → 搜索 MO | 受控国家记录 | MO 的原记录按 1900-01-01 回读，目录选行及查询条件可恢复。[原件](http://127.0.0.1:4497/settings/basic-data/country-regions/b0666d69-c3c0-5a3d-87ff-307e8b440bdf?sourceVersion=5ab1d3ec-91b2-447d-a9af-79adbc16a79d&selectedRecordId=7c2e1340-56f7-4261-aa01-86705c43852e) |
| `location` 企业地点 | 组织配置 → 地点 → P407LOC | 本地点所选记录 | 旧地点原文为「验收一号」，2029 年后继为「验收二号」。[原件](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d?sourceVersion=5733d099-860f-41c9-ab20-63607addc2d8&selectedRecordId=a235d60a-b3f8-4e7e-983e-1316e9c1f012) · [后继](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d?selectedRecordId=1434bf58-9efb-442f-9126-8b9bf5dd7239) |
| `legal` 法律实体 | 组织配置 → 法律实体 | 本法律实体所选记录 | 所选法律实体与采用的国家有各自来源。返回仍定位原法律实体。[法律实体原件](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8?sourceVersion=a420d521-684e-40b3-8801-9f861a7d061b&selectedRecordId=7f65ea25-a239-4bc4-993f-0e5374c710c7) |
| `purpose` 法律实体用途与绑定条目 | 法律实体 → 用途与绑定 | 单行及预期整套版本 | 原版含用人单位资格声明。新版本增加业务单元绑定。筛选与旧版本同时刷新，返回法律实体后焦点位于用途页签。[第 1 版](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8/purposes?ruleFilter=%E7%94%A8%E4%BA%BA%E5%8D%95%E4%BD%8D&ruleVersion=b3c10fe2-5c23-46ae-857b-693daebe5feb) |

### 3.4 职务、岗位与编制

| 406 类型键和对象 | 正常菜单或父页入口 | 保存单位 | 本轮实测及样本 |
| --- | --- | --- | --- |
| `function` 职类 | 职务配置 → 职类 | 本职类所选记录 | 2029-01-01 后继为「407 验收职类后续」。旧版保留「407 验收职类」。[原件](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39?sourceVersion=fab3b5f0-334c-4448-a844-10c3ca45ee15&selectedRecordId=a798bb8c-c6d7-463f-a979-ad270278f45c) · [后继](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39?selectedRecordId=15100c97-93e4-4304-925b-ace95d2b61a6) |
| `family` 职务系列 | 职务配置 → 职务系列 | 本职务系列所选记录 | 2029-01-01 后继为「407 验收系列后续」。旧版保留「407 验收系列」。[原件](http://127.0.0.1:4497/settings/staffing/job-families/82b961ed-085c-4bd7-8c05-71e5c8940927?sourceVersion=08f62cc6-a51f-497f-896e-3d744576eaa4&selectedRecordId=78303d3a-1705-45e3-9561-fdc5dba0264b) · [后继](http://127.0.0.1:4497/settings/staffing/job-families/82b961ed-085c-4bd7-8c05-71e5c8940927?selectedRecordId=1f6c4b0b-df13-4870-b53f-55de7f75c70e) |
| `job` 职务 | 职务配置 → 职务 | 本职务所选记录 | 2029-01-01 后继为「407 验收职务后续」。旧版保留「407 验收职务」。[原件](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9?sourceVersion=fbe1e96d-efad-4e2c-9938-b9a054efa891&selectedRecordId=c2dc1037-fccd-404b-9628-e4e30658d03d) · [后继](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9?selectedRecordId=932d46d5-4e90-46be-ba02-f7552f78d7d5) |
| `grade` 职级 | 职务配置 → 职级 | 本职级所选记录 | 2029-01-01 后继为「407 一级后续」。旧版保留「407 一级」。[原件](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350?sourceVersion=57c04fc8-3e94-4fbe-ab58-a01fb9142c5a&selectedRecordId=b7a9696f-c572-4320-8c9c-1aa7a78121bb) · [后继](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350?selectedRecordId=f5d3a2c3-78e3-461c-84d0-fcd093caba82) |
| `ladder` 职级阶梯 | 职务配置 → 职级阶梯 | 阶梯与有序成员一笔 | 原件列一级、二级。2029 年后继先二级、后一级。[原顺序](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161?sourceVersion=88fc218b-fc64-4115-b6af-3537b93c76a7&selectedRecordId=8a541346-9028-47c1-b663-d4d67743399d) · [后继](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161?selectedRecordId=38fabc7b-9515-44b7-a82c-35deb782b3d5) |
| `position` 岗位 | 职务配置 → 岗位 | 本岗位所选记录 | 2029-01-01 后继为「407 执行岗后续」。旧版保留「407 执行岗」。[原件](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30?sourceVersion=f69f7d0e-23c2-45ef-84c9-6ecf01519b4e&selectedRecordId=4645aa16-9f4f-4d2e-a106-37f2b070270f) · [后继](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30?selectedRecordId=57278197-19ad-4d30-8f0b-c6fe72446b8a) |
| `hierarchy` 岗位汇报层级 | 岗位列表 → 更多操作 → 查看岗位上下级 | 整次上级安排的结构版本 | 按结构日展开「407 负责人」查看下属。所选结构有单独版本，旧结构只读。[结构原件](http://127.0.0.1:4497/settings/staffing/position-hierarchies?businessAt=2026-01-01&focus=2663e5a6-e470-4e64-b5c1-5e67bc5a3e30&sourceVersion=96ebab1a-36f9-464c-928e-37302391e189) |
| `quota` 编制额度（部门、岗位） | 职务配置 → 部门编制分配，或岗位详情 → 岗位编制 | 岗位核编或调编一笔，部门同日调剂一笔 | 岗位现行核定 2，2028-05-01 核定 3。当天直属岗位合计 4，部门总额未核定，1 个岗位未核编。从部门下钻执行岗后还焦原岗位，再回统计还焦原部门。[部门分配](http://127.0.0.1:4497/settings/staffing/quotas/departments/39e03947-cf41-4e70-9072-f5b9acc40e9c?businessAt=2028-05-01&departmentId=39e03947-cf41-4e70-9072-f5b9acc40e9c) · [现行](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30/quota?selectedRecordId=3407f8c2-3fc6-4b8e-a0ef-92cac06281e8) · [未来定额](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30/quota?selectedRecordId=3f021db5-2a30-42af-b886-c31e63c910bd) |
| `staffrule` 任职与占编规则行 | 职务配置 → 任职与占编规则 → 筛选 407 验收员工 | 单行及预期整份规则 | 2027-04-01 起仅按职务。插入 2027-06-01 后继按岗位免占编。旧版一行、现版两行，按旧版链接刷新后仍只读。[原版一行](http://127.0.0.1:4497/settings/staffing/assignment-policies?ruleFilter=407+%E9%AA%8C%E6%94%B6%E5%91%98%E5%B7%A5&ruleVersion=74114551-9a9e-4b42-86f5-f664e9540e7d) · [现版两行](http://127.0.0.1:4497/settings/staffing/assignment-policies?ruleFilter=407+%E9%AA%8C%E6%94%B6%E5%91%98%E5%B7%A5) |

### 3.5 薪酬配置

| 406 类型键和对象 | 正常菜单或父页入口 | 保存单位 | 本轮实测及样本 |
| --- | --- | --- | --- |
| `rate` 职级薪酬标准 | 薪酬配置 → 职级薪酬标准 | 一份薪标的按日记录 | 职级月标准从 6000 到 7000。另在冒烟库撤去未来记录后重开办理前原件，仍为原上限 16500。[原额](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=5c9f4da0-b76d-4adb-b96a-f8b448e3dd3f) · [后继](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=95a17066-6631-4f39-b0a5-680ae88bca9b) |
| `plan` 薪酬计划 | 薪酬配置 → 薪酬计划 | 整份计划 | 按日期查到各自的计划。隔离库删除后续节点后，旧链接仍能读当次的 350 元，返回聚焦原日志链接。[计划原件](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=576d0a1e-c905-4753-bf77-727aacba4460&tab=history&sourceVersion=f7501cdf-1330-4c8a-ac29-7440d8e8f0c6) |
| `component` 薪酬计划组成项 | 薪酬计划 → 薪酬组成 → 编辑阶段津贴 | 行内确定，随整份计划保存 | 阶段津贴早期为 300，后继的 375 与整份计划同版保存。行内取消及整份放弃均按父页核对。[375 元组成](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) |
| `scope` 薪酬计划适用范围 | 薪酬计划 → 适用对象 → 指定范围 | 范围随计划版本保存 | 同一计划的早期适用对象为企业通用，2028 年选择指定法律实体。范围和津贴随计划一起采用。[限定范围](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) · [早期计划](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be) |

### 3.6 授权策略

| 406 类型键和对象 | 正常菜单或父页入口 | 保存单位 | 本轮实测及样本 |
| --- | --- | --- | --- |
| `scopeDef` 数据范围策略定义 | 安全管理 → 角色 → 列筛选范围策略 | 同一范围策略的发布版 | 原授予仍采用限定业务单元的范围 V1，范围角色 p407-reader 实际仅能查到一个部门。[定义 V1](http://127.0.0.1:4497/settings/security/roles/43622938-da59-4700-a64d-69eb2e933cdd?versionKind=scope&q=407+%E5%8D%95%E5%85%83%E8%8C%83%E5%9B%B4) · [V1 引用](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=43622938-da59-4700-a64d-69eb2e933cdd) |
| `fieldDef` 字段策略定义 | 安全管理 → 角色 → 列筛选字段策略 | 同一字段策略的发布版 | 字段策略 V2 发布后，原授予仍采用 V1 的编码、名称字段。普通查询者直达定义按现权拒绝。[定义 V1](http://127.0.0.1:4497/settings/security/roles/c018d89b-c401-489d-a1c7-77ace8f83ff6?versionKind=fields&q=407+%E7%BC%96%E7%A0%81%E5%90%8D%E7%A7%B0) · [V1 引用](http://127.0.0.1:4497/settings/security/grants/369187aa-2744-4268-92f6-4c9e76d927be?tab=grants&grant=d955efd4-fdd6-44f7-943d-b193e06d0974&inspect=1&fromVersion=c018d89b-c401-489d-a1c7-77ace8f83ff6) |

## 4 实页、权限与自动检查

1440×900、100% 下从菜单或父详情进入，对照同构建的部门资料卡和人员档案。桌面卡宽均为 1260 CSS px，控制区高 64 CSS px，岗位树为 65 CSS px。原生 Chromium 从 1280×900、DPR 1 起步，放大至 200% 后实测为 640×450、DPR 2。30 类均无页面级横向溢出。编制另测部门分配，桌面卡宽 1260、控制区高 64，200% 下正文可纵向滚动 322 CSS px。普通行核对返回后的筛选、原行和链接焦点，七个明细分别打开、关闭并还焦。第一阶段的人员、账号、部门、区划、办理明细和招聘录用另外复核桌面和原生缩放。

[30 类逐项视口、查询角色与焦点实测](data/407-detail-templates-phase2/retest-viewport-and-return.csv) · [012 页签与焦点合同](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-tabs)

admin、reader、p407-reader 分别实测。reader 能看获权的个人明细，证件号显示遮罩，银行栏目不显示。reader 直达地址类型、角色、范围策略、字段策略时页面和 Go 均按现权拒绝。p407-reader 按 V1 授予仅查到一个部门，读取字段为编码、名称及必要的定位信息。该账号访问安全管理为 403，探查无权人员、薪酬为 404。

地址类型另验保存响应丢失。Go 已接受一次更正，页面刷新后凭原提交查回，停用日为 2028-08-01，当前节点按 Go 返回的 2020-01-01 定位。规则页对两个不同的筛选和版本分别执行浏览器后退、前进，零行和两行的结果均随地址恢复。

国家和区县的新选验证北京业务日及祖先路径，迁入原文按原采用保留。法律实体的国家来源按记录生效日采用。组织上级和岗位层级按合同核完整期间及后继边界。职级、岗位等独立后继保留自身事实。人员历史回执按 501–505 当前授权投影，旧联系电话和两份地址类型原件分别实读。

两个集成测试批次、引用与编制专项共运行 **27 项**真实 PostgreSQL/Go/API 集成测试。前两批为[首次验收记录列出的 22 项](407-detail-templates-phase2.md#4-实现评审和复验)，另跑 `TestPersonnelAddressDirectory`、`TestPersonnelExpiredPrimaryAddress`、`TestDepartmentParent131CurrentContextAndCandidateSave`、`TestStaffing315DepartmentAllocation` 和 `TestStaffing315Quota`。本轮运行 `make check`、文档登记与索引检查、生产 Web 构建及 `git diff --check`。

独立浏览器首轮 25/26。新增的双窗口用例把用途起日留为 1900-01-01，早于合成法律实体的 2020-01-01。Go 拒绝了新增，测试等待的更正入口因此没有出现。将用例起日设为 2027-04-01 后，再核验另一窗口成功更正、原草稿接收 409、原输入保留。扩展至 57 项的回归通过 56 项。余下一项在规则筛选的路由刷新前匹配到四个操作按钮。校正同步筛选和定位后，停用日专项初跑 2/3。原生 200% 的测试在日期导航挂载前判断了紧凑模式，转而等待桌面按钮。浏览器调用记录复现了这个先后顺序，当时已经启动的整组回归亦为 25/26。两轮都在同一原生用例停止。测试改为先等日期导航可见，再操作实际控件。修正等待后，企业、地址类型、规则、薪标和计划的 26 项浏览器回归全部通过。随后的最终构建追加部门同日调剂、查询、授权小计和原生缩放，整组 30/30 通过。独立的停用边界专项在桌面、短视口与原生 200% 另过 3/3。授权和岗位层级在此前的扩展回归全数通过。六个专属冒烟的进程、容器、网络与数据卷均已回收。

[企业及焦点](../../tests/e2e/enterprise304.spec.ts) · [地址类型](../../tests/e2e/personnel-address-types.spec.ts) · [用途及占编规则](../../tests/e2e/hire400.spec.ts) · [薪标撤去及原件](../../tests/e2e/compensation210.spec.ts) · [计划原件](../../tests/e2e/compensation-plans210.spec.ts) · [授权](../../tests/e2e/access-management.spec.ts) · [岗位层级](../../tests/e2e/staffing312-hierarchy.spec.ts)

候选前端曾有一次业务单元探针等待 8.5 秒超时，重走同一菜单后确认取消回到插入按钮。实址复验中，4496 国家查询首次等待 5.5 秒未取到行，4497 岗位编制首次导航出现 `ERR_NETWORK_CHANGED`。另一次连续导航时，地址类型的菜单项在点击前被卸载。待前一页的请求完成后重走，三项分别取到 MO 原行、两个编制节点和地址类型原修订。部门编制补核首次用岗位名称筛部门，又把单岗 3 编当作部门合计。改按岗位归属选择部门、逐行对账后，确认合计 4 编并复现返回失焦。原始运行和补测分别保存。

<details>
<summary>复跑最终 30 项浏览器回归</summary>

从仓库根目录运行以下命令。它分配和回收独立 Web、API 和数据库。

```bash
python3 scripts/local-bu.py smoke --fixed-web -- \
  tests/e2e/enterprise304.spec.ts tests/e2e/personnel-address-types.spec.ts \
  tests/e2e/hire400.spec.ts tests/e2e/compensation210.spec.ts \
  tests/e2e/compensation-plans210.spec.ts tests/e2e/staffing315-allocation.spec.ts --workers=1
```

早先的 57 项扩展回归在五个跨模块测试文件之外选取 `tests/e2e/access-management.spec.ts` 和 `tests/e2e/staffing312-hierarchy.spec.ts`。

</details>

## 5 固定环境和剩余范围

| Profile | Web / API / DB | 交接 |
| --- | --- | --- |
| t03-first-e | 4496 / 8496 / 54496 | 依原登记路径更新固定前端。admin 从 14 个入口、reader 从 12 个入口实查。复核既有办理和 09007 的四个日期，reader 查账号、办理登记簿为 403，已授权区划为 200。 |
| details-407-e | 4497 / 8497 / 54497 | 保留原手工样本，增加独立复验人员与双地址样本。上表提供经办、查询、范围受限的定位依据。 |

两个环境的三次复评更新均只切换 Web。运行中的 API 二进制、PID、数据库容器和卷与更新前一致。每个库切换前后对账 229 张业务、配置和授权表的行数及摘要，全部一致。按实际地址核对 5 份 Web 文件的 SHA-256，入口为 `7f9ee3cd5772ca4b44ae155456151bb392603ae3794de9b3124bcf5425c1937f`。旧前端、清单和复验记录保存在仓外私有目录 `407-phase2-review-aopfofbx`。两个手工环境由 wt-dev-e 继续保留至用户验收结束或下次更新。

第三阶段余九类为工作关系、任职、工作关系合同、任用决定原单、任用名单人员行、核实的出勤原件、个人基本月薪核定、业务授予和管理职责委派。业务待决事项仍为地址类型的多段启停、行政区划批量更名、撤销误停及已采用来源的处置。
