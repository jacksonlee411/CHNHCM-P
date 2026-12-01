# CHNHCM-408 第五阶段各模块删除与完整复查

## 1 基线及验收方式

2026-12-01，固定工作树 `CHNHCM-P-wt-dev-e`，分支 `wt-dev-e`。开工时 HEAD 为第四阶段交接 `94e04522e3b6ef45452204ba3c6d9926d14141d8`，含产品 `a8e72ef`。工作区、未跟踪文件和 stash 为空。取回远程引用后，同名上游为本地祖先 `35fc1ef`，本地领先 50 个提交。主线 `6ebf8db` 另有工资工作。保留本地分支历史完成本轮。前四阶段的独立结果依次为 3/3、5/5、2/2、2/2。[一期复验](408-catalog-maintenance-phase1-retest.md) · [二期](408-catalog-maintenance-phase2.md) · [三期](408-catalog-maintenance-phase3.md) · [四期](408-catalog-maintenance-phase4.md)

本轮产品为 `64a23c10721190981945f080de48978f9f3794e6`。构建清单含 2,101 份输入、Go API 和 5 个 Web 文件。API 的 SHA-256 为 `9cc023f534e58a73335b6b34b226c7c45927b615b7442c82b2a3b5861d864649`，`index.html` 为 `e8a58a28ddf65184f5b671a050355ec659d99f3f329bb450deb0dacf3a8bd666`，清单为 `cf1607d8f16e8b97bc253bf9a6b1eabd8ca18d5c8c58e691e23df7bdd1be4ba8`。旧清单、数据库备份和办理日志保存在仓外私有目录 `~/.local/state/chnhcm-acceptance/408-phase5-e-hJRbnlke/`。

逐行判据、保存单位、允许的动作、引用保护与删除后定位见[第五阶段方案与三轮评审](../archive/plans/408-catalog-maintenance.md#phase-five)。验收按[406 原表](data/406-detail-object-survey/objects.csv)的「类型键」读取，逐项采用其现行合同。每个旧书签均在本轮重新打开。桌面 Chromium 实测 1440×900、DPR 1，核对正文滚动区、全页横向溢出、可聚焦的正文或行详情返回按钮。关键办理使用有界面 Chromium，实测起点 1280×900、DPR 1，以原生快捷键进入 640×450 CSS 像素、DPR 2。规则办理对照同构建的业务单元表单。职务系列和人员行明细另作普通详情及弹框参照。[共享桌面与缩放规范](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)

## 2 分批评审、首败和同样本复验

| 批次与受测方 | 首次观察与影响 | 整改和同样本复评 |
| --- | --- | --- |
| 规则维护。第四阶段产品，4497 的 admin、reader | 「设置 → 职务配置 → 任职与占编规则」，筛选“407 验收员工”。管理员在两行上共有两个“更正期间”，零个删除入口。查询者可阅读。新规则用例在旧构建第一行找不到删除动作。 | M03 从所选行发布新的整版。同一事务核对当前授权、规则头、目标行身份和修订，写新版本、提交结果及 Outbox。相邻不可变版本可还原实际删除人、时刻及被删修订。前端统一“更正记录”和“删除记录”，成功后以原日定位，获权人可开原件。[M03 写入](../../internal/contexts/staffing/infra/postgres/assignment_policy.go) · [规则页面](../../apps/web/src/features/readiness/DatedRules.tsx) |
| 规则回执与键盘。候选构建，专属库 admin | 保存后打开“查看删除后当日资料”，页面同时给出两处“查看被删原件”。键盘经办无法唯一选中目标，首次桌面复评失败。 | 历史版本由日志提供原件入口，当前页由回执提供。删后焦点落在“查看整份来源”，从原件返回焦点回到“资料版本”。同组用例桌面、原生 200% 都通过。[两种视口用例](../../tests/e2e/hire400.spec.ts) |
| 真实采用、冲突与故障回滚。专属 PostgreSQL 上的人事、查询者 | 先办直接入职，再删四月第一条规则。用过期修订、查询者和模拟 Outbox 写入失败交叉办理。若新头提前提交，业务将可见没有事件的规则版。 | 过期修订 409，查询者 403，Outbox 首次写入失败 503、版头及历史未变。解除故障后相同请求号成功。新入职缺规则被拒，已办任职与另一规则逐项相同。后续再次发布也可用原号查回。收回历史权后回执按现权裁剪。[真实事务与消费用例](../../internal/bootstrap/hire_readiness_integration_test.go) |
| 原固定样本。仅在 4497 备份副本办理 | 旧构建副本最初仅还原数据、忽略 ACL，启动缺 `chnhcm_app`。后续读取幸存行时曾误把第一行“仅按职务”当成第二行的模式。 | 在副本补齐原有集群角色并按备份恢复所有权及 ACL，重跑旧构建复现两个更正、零个删除。换最终构建，取消后头未变。选中 04-01 行删除，整版 8 行变 7 行。被删修订 `85d60616-b233-4d8a-871d-927c338b90ae` 可打开。reader 能读到 06-01 的“按岗位免占编”，修订 `326641f2-dd30-46b4-8f63-e51b63de6e38`，无写入口。 |
| 个人资料、薪酬计划与 X02。整份保存的经办人 | 原测试只看行有没有显示，无法发现删第一条地址时重取另一条的类型版，或计划删组成时重排其余成员。整档用例首次在编辑数据加载前计数，误报无可删证件。 | 两条同类型住址分别采用更名前后的修订，移除甲后逐项核乙的采用。七个栏目各移除一行，取消后七条逐项相同。再移除并保存，七栏各从一条变零，旧来源仍可访问。计划确实删除二次奖金和一个范围成员，核对其余组成和顺序、旧计划和范围采用。[住址](../../tests/e2e/personnel-address-types.spec.ts) · [薪酬组成和范围](../../tests/e2e/compensation-plans210.spec.ts) |
| 实际履职和人事来源。获权 HR，经办人、查询者 | 首次检视的既有实页用例在登记之前已创建出勤资料，无法区分“可选”和“必填”。 | 把首次登记的来源列表置空，只填实际岗位和期间保存。正常任职的满编守卫仍拒绝，实际三天登记成功。随后通过真实出勤入口产生调派和出勤原件，以其更正并回查。另从 API 直接登记无出勤的实况成功。[浏览器](../../tests/e2e/first-hire.spec.ts) · [实际履职集成](../../internal/bootstrap/actual_duty_integration_test.go) |
| 旧地理库与矩阵样本 | 09007 的旧库 admin 仅有旧停用、恢复权。原地升级后从该账号找不到删除入口。岗位 P407-POST 的旧书签也曾错按“407 验收职务”断言，实际创建版采用另一职务。 | 专属 4776 只给测试管理员补 `geoarea.record.delete`，用同一记录原生 200% 办理。取消后头未变。删 12-16 后原日选中幸存 `89d56106`，12-17 仍为原记录 `97fa847b`，旧停用修订 `17d9de94` 的原时刻和路径一致。岗位按创建原件中的 P308-f8704116 及部门96a00d01 重查。 |
| 个人核定的专属库 | 顺序走至第 38 键时，复用过实际履职的测试库已有另一期间的 Employee/hire，个人核定的前置入职建规则返回 409。这次尚未产生个人核定。 | 为同一测试及同一构建分配独立薪酬库，保留原跨期规则用于历史核对，从第一个类型键重新跑完整矩阵。 |

## 3 最终构建逐行矩阵

**45/45 通过。** M01 9、M02 8、M03 9、M04 7、M05 1、M09 4、X02 1、X03 6。下表按 406 原顺序排列。证件、住址等同属个人资料的行均打开各自明细。任用原单和名单行分列。经办与撤权等写入取自专属库。同一行末的实页可在固定地址按既有权复查，个人核定由专属环境的业务用例重跑。

| 类型键／角色 | 正常菜单 | 样本与操作 | 独立预期 | 实测结果与重跑位置 |
| --- | --- | --- | --- | --- |
| `person` · 人事经办 admin | 人员 → 人员名录 → 本人 → 个人资料来源 | 阶段二整份复验样本，打开历史整档 | 应能按原来源辨认同一人及办理时编号 | 历史页仍显示 10004072，回到本人后可进入七个栏目。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72?source=e1265f4f-e8d6-42a8-8e53-55fbfdcdd020) |
| `addrtype` · 人事经办 admin | 设置 → 人员配置 → 地址类型 → 变更日志 | 407 周转住址，选择准确修订 | 原件的名称、排序和记录时刻须来自同次修订 | 原件显示 407 周转住址、排序 30 和原始记录时刻。 [实页](http://127.0.0.1:4497/settings/personnel/address-types/1b7a82b4-75ae-4dbb-bcae-b6e161015de0?tab=history&revision=e7c7084b-9e82-4829-b0f3-7c823279585d) |
| `document` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 身份证件 | 打开护照详情，用 Escape 返回。副本整档移除 | 签发机关应属于选中护照。取消不释放该行 | 护照可见“复验签发机构乙”，整档取消仍为一行，保存后为零行。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-documents) |
| `address` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 地址 | 打开复验住址乙。另建同类型两份地址移除甲七号 | 乙八号应保留更名后的类型修订，原档甲、乙两份采用可区分 | 复验住址乙的用途为居住地址。双地址样本保存后仅余乙，类型修订与删除前相同。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-addresses) |
| `contact` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 联系方式 | 打开电话，返回该行，再于整档移除 | 电话必须归本人的所选行，行内移除经整档保存才生效 | 可读电话 10004071。取消后仍在，整档保存后消失。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-contacts) |
| `relative` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 家庭成员与紧急联系人 | 打开配偶行并从原按钮返回，随后在副本移除 | 配偶本人的职务应取这条家庭成员修订 | 配偶行显示“复验职务乙”，取消及保存的行数分别为 1、0。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-family) |
| `education` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 教育经历 | 选学习经历行，检查院校并按整档移除 | 学习经历的院校、身份和学历资料分别定位 | 所选学习经历显示“复验院校乙”，移除草稿取消后仍能打开，保存后该行撤下。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-education) |
| `credential` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 专业技术与资格证书 | 打开合成职称，再从整档移除 | 证书颁发者应来自本人所选凭证 | 同一行可见合成职称和复验颁发机构乙，移除后保存前源版号未变。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-credentials) |
| `bank` · 人事经办 admin | 人员 → 人员名录 → 个人资料 → 银行账户 | 打开合成银行账户，返回并在副本整档移除 | 开户行和支行必须属于同一账户。主要账户改选与其他资料同笔提交 | 明细显示合成银行、复验支行乙。整档删行可取消，保存后原档来源仍可访问。 [实页](http://127.0.0.1:4497/personnel/employees/ed51316b-3803-4518-8a13-8b09cd9e2f72#profile-bankAccounts) |
| `enterprise` · 组织／目录经办 admin | 设置 → 组织配置 → 企业 | LOCAL 企业首条，另从空库维护运营日期 | 企业首条固定，后移预览取消应保留原来源 | 固定样本为本地学习企业，首日 1900-01-01。首条和后续运营记录分别办理。 [实页](http://127.0.0.1:4497/settings/organization/enterprise/83d3f75d-765e-4d8c-a1a0-de0e3331887b) |
| `bu` · 组织／目录查询 reader | 设置 → 组织配置 → 业务单元 | 从目录打开 407 验收单元初期的原件 | 历史名称应能查回，删除中段不应删除后项 | 原件仍显示 407 验收单元初期。独立 BU 可从删除回执返回列表及原来源。 [实页](http://127.0.0.1:4497/settings/organization/business-units/f2317e42-83fd-4617-9b70-8ac7ceaae222?sourceVersion=6695bd2e-bbdc-4003-a35a-fa78b3e201cf&selectedRecordId=e9a5736b-c5ee-4d0c-86e2-999ad05b1014) |
| `dept` · 组织／目录经办 admin | 部门 → 部门列表 → 部门详情 | 部门23bf4d86 的历史归属 | 应能辨认该部门、当时管理单元和上级路径 | 明细显示部门23bf4d86、管理单元23bf4d86 和企业根部门。 [实页](http://127.0.0.1:4497/settings/organization/departments/fdb8ae8c-0ace-4fe6-9906-b9935629d6c2) |
| `country` · 组织／目录查询 reader | 设置 → 基础资料 → 国家／地区 | 澳门首条与专属库误停原件 | 预置身份及首次生效日固定，按原号查回应给被删修订 | 旧页可读澳门、1900-01-01。取消和误停删除沿所属国家记录办理。 [实页](http://127.0.0.1:4497/settings/basic-data/country-regions/b0666d69-c3c0-5a3d-87ff-307e8b440bdf?sourceVersion=5ab1d3ec-91b2-447d-a9af-79adbc16a79d&selectedRecordId=7c2e1340-56f7-4261-aa01-86705c43852e) |
| `geo` · 组织／目录查询 reader | 设置 → 基础资料 → 行政区划 | 09007，选 2026-12-16 再核 12-17 | 只恢复 16 日的原名，17 日独立更名保留，旧来源仍停用 | 16 日恢复連江縣，17 日仍为連江縣1，原停用修订及次日记录身份逐一相同。 [实页](http://127.0.0.1:4497/settings/basic-data/geo-areas/23281a08-6714-533b-a502-60e033fee7a3?sourceVersion=0ad03532-ccb0-4946-8694-de3a8e650d70&selectedRecordId=929f8000-edda-4c7d-9543-fb609296a621) |
| `location` · 组织／目录查询 reader | 设置 → 组织配置 → 地点 | 验收一号及三期运营中断，按日查询岗位地点候选 | 真实关闭期间不能新排岗，重开日恢复资格 | 验收一号位于香港島并显示运营中。三期原件可区分两次地址和关闭、重开日期。 [实页](http://127.0.0.1:4497/settings/organization/locations/0b511663-ca23-428e-be33-daad0be5844d?sourceVersion=5733d099-860f-41c9-ab20-63607addc2d8&selectedRecordId=a235d60a-b3f8-4e7e-983e-1316e9c1f012) |
| `legal` · 组织／目录经办 admin | 设置 → 组织配置 → 法律实体 | 用人单位347d798e 及三期海岳，核对入职采用 | 主体更名后原任用仍应读原名、国家和用途版本 | 所选主体显示法人组织、中国。三期当前主体与入职采用的主体原件分别可读。 [实页](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8?sourceVersion=a420d521-684e-40b3-8801-9f861a7d061b&selectedRecordId=7f65ea25-a239-4bc4-993f-0e5374c710c7) |
| `purpose` · 组织／目录经办 admin | 设置 → 组织配置 → 法律实体 → 用途与绑定 | 选择用人单位资格、BU 绑定和其后继版 | 终止一条绑定须保留独立用途及已办入职的原版 | 407 业务单元绑定依据和 2027-08-01 终点可见。已采用版本仍能打开。 [实页](http://127.0.0.1:4497/settings/organization/legal-entities/80a1954b-ca4e-4593-ae82-9e1bccba42b8/purposes) |
| `function` · 职务配置查询 reader | 设置 → 职务配置 → 职类 | 407 验收职类，选历史来源 | 类别原名应由职类自身修订提供 | 只读历史显示 407 验收职类，可返回当前资料。 [实页](http://127.0.0.1:4497/settings/staffing/job-functions/358a9e3b-96a3-4412-9e5b-9933775e1f39?sourceVersion=fab3b5f0-334c-4448-a844-10c3ca45ee15&selectedRecordId=a798bb8c-c6d7-463f-a979-ad270278f45c) |
| `family` · 职务配置查询 reader | 设置 → 职务配置 → 职务系列 | 407 验收系列，查看原件并核对独立后项 | 删去停用边界后应保留独立资料行及其采用 | 原件仍显示 407 验收系列。独立系列办理可以从日志打开被删原件再返回。 [实页](http://127.0.0.1:4497/settings/staffing/job-families/82b961ed-085c-4bd7-8c05-71e5c8940927?sourceVersion=08f62cc6-a51f-497f-896e-3d744576eaa4&selectedRecordId=78303d3a-1705-45e3-9561-fdc5dba0264b) |
| `job` · 职务配置经办 admin | 设置 → 职务配置 → 职务 | 407 验收职务，另先排岗位／未来仅职务任职再收窄 | 已采用的系列和职级仍要可查，全期缺口须拒绝 | 职务页同时显示 407 验收系列及 P407-G1，反向引用由既有岗位及未来任职分别检验。 [实页](http://127.0.0.1:4497/settings/staffing/jobs/c038e2c9-51b3-4ba5-b9d2-c211428654d9?sourceVersion=fbe1e96d-efad-4e2c-9938-b9a054efa891&selectedRecordId=c2dc1037-fccd-404b-9628-e4e30658d03d) |
| `grade` · 职务配置查询 reader | 设置 → 职务配置 → 职级 | P407-G1 一级的原件 | 职级编码和当时名称要分别可辨，成员不能因别的目录更正而丢失 | P407-G1 显示 407 一级，阶梯的第一项仍引用该级。 [实页](http://127.0.0.1:4497/settings/staffing/grades/962fd9d9-ab2c-421e-8a32-480ee53b3350?sourceVersion=57c04fc8-3e94-4fbe-ab58-a01fb9142c5a&selectedRecordId=b7a9696f-c572-4320-8c9c-1aa7a78121bb) |
| `ladder` · 职务配置查询 reader | 设置 → 职务配置 → 职级阶梯 | 407 双级阶梯，键盘返回，核对成员顺序 | 成员顺序应为 G1、G2，各自名称取对应修订 | 原件中 P407-G1 · 407 一级在前，P407-G2 · 407 二级在后。 [实页](http://127.0.0.1:4497/settings/staffing/grade-ladders/06ce5f6f-fd73-41b0-bcb5-dc53e68cf161?sourceVersion=88fc218b-fc64-4115-b6af-3537b93c76a7&selectedRecordId=8a541346-9028-47c1-b663-d4d67743399d) |
| `position` · 职务配置经办 admin | 设置 → 职务配置 → 岗位 | P407-POST 执行岗，打开创建版本 | 应按岗位自己实际采用的职务与部门显示 | 407 执行岗引用 P308-f8704116、部门96a00d01。 [实页](http://127.0.0.1:4497/settings/staffing/positions/2663e5a6-e470-4e64-b5c1-5e67bc5a3e30?sourceVersion=f69f7d0e-23c2-45ef-84c9-6ecf01519b4e&selectedRecordId=4645aa16-9f4f-4d2e-a106-37f2b070270f) |
| `hierarchy` · 职务配置查询 reader | 设置 → 职务配置 → 岗位 → 汇报关系 | 从历史结构定位负责人和执行岗 | 上级和下级应按所选业务日成对出现，并可返回当前结构 | 原结构列出 P407-LEAD 和 P407-POST，返回当前结构入口可用。 [实页](http://127.0.0.1:4497/settings/staffing/position-hierarchies?businessAt=2026-01-01&focus=2663e5a6-e470-4e64-b5c1-5e67bc5a3e30&sourceVersion=96ebab1a-36f9-464c-928e-37302391e189) |
| `quota` · 职务配置经办 admin | 设置 → 职务配置 → 岗位 → 编制 | 从部门分配查看负责人、执行岗和汇总，另办指定记录 | 未核、核定零和撤编具有不同业务含义 | 所选日显示未核定／未核编岗位，直属岗位核定合计 4。业务测试分别核查零额与撤编。 [实页](http://127.0.0.1:4497/settings/staffing/quotas/departments/39e03947-cf41-4e70-9072-f5b9acc40e9c?businessAt=2028-05-01&departmentId=39e03947-cf41-4e70-9072-f5b9acc40e9c) |
| `staffrule` · 职务配置查询 reader | 设置 → 职务配置 → 任职与占编规则 | 407 验收员工两行，从四月第一行删除 | 六月另一行应完整保留，旧入职仍可读，原日和被删原件要能定位 | 原件为 04-01 的仅按职务。副本删除后 06-01 的按岗位免占编修订原样保留。 [实页](http://127.0.0.1:4497/settings/staffing/assignment-policies?ruleFilter=407+%E9%AA%8C%E6%94%B6%E5%91%98%E5%B7%A5&ruleVersion=74114551-9a9e-4b42-86f5-f664e9540e7d) |
| `employment` · 人事经办 admin | 人员 → 人员名录 → 本人 → 工作关系 | 选择 407 期满退出和另一用人单位 | 关闭所选关系时，另一单位的独立聘任应有自己的期间 | 2027-10-01、407期满退出与407另一单位独立聘任在本人关系中可分别辨认。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/employment?view=history&action=35e375e1-91e0-46f2-a043-50b1b5d08181) |
| `assignment` · 人事经办 admin | 人员 → 人员名录 → 本人 → 职务信息 | 同人 0 号主岗和 1 号兼岗 | 操作所选任职时，应区分主岗与兼岗的日期 | 0 号主岗和 1 号兼岗各自可辨，所选任职保留 2027-08-31 的期间。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/assignments/169c9fa9-74dc-4282-8dbf-445ecac433a6) |
| `action` · 人事经办 admin | 人员 → 人事事务 → 办理记录 | 选工作地点变更，查看确切的办理原件及更正 | 第一笔所见地点和后来更正的地点应可区分 | 原件显示甲到丙，并可读到先前的乙。办理身份保持同一笔。 [实页](http://127.0.0.1:4497/personnel/actions/46efce99-fcae-48bf-bf19-294e91c1d67f) |
| `contract` · 人事经办 admin | 人员 → 人员名录 → 本人 → 工作关系 → 合同 | 选择 407-A2 续订及 407-A 前任合同 | 续订需指向该关系的前任合同，终结不影响另一关系 | 续订标识 407-A2，日期 2027-08-15，前任 407-A 可辨。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/assignments/169c9fa9-74dc-4282-8dbf-445ecac433a6?contract=196f0bcc-3ee5-4ded-b7a3-edf4bb6f45cf) |
| `appoint` · 人事经办 admin | 人员 → 人员名录 → 任用依据 → 已签发原单 | 从采用处打开“任用决定 407-单人” | 签发机关与生效日应来自已签发原单 | 显示 407原文人事部与 2027-04-01。人事消费处仍可回看原件。 [实页](http://127.0.0.1:4497/personnel/employees/ef66b1be-5db9-4641-9020-78604b8ab885/employment?view=history&action=9a2f048d-0fac-4187-beec-9e89782a53e3) |
| `appointrow` · 人事经办 admin | 人员 → 人员名录 → 任用依据 → 已签发名单行 | 打开“任用决定 407-名单”的本行，另办一单多人 | 同单两行应独立采用，两次签发之间已办行仍读原版 | 选中名单行 290f69bb，生效日 2027-04-01。其他行有自己的采用和办理结果。 [实页](http://127.0.0.1:4497/personnel/employees/4c00659b-7248-424c-af81-308f9d8bc6aa/employment?view=history&action=a0e40197-db52-451b-9326-90c3893c54b6) |
| `observation` · 人事经办 admin | 人员 → 人员名录 → 本人 → 职务信息 → 实际履职 | 打开 407 考勤采用，另在无出勤资料时直接登记三天 | 经办人仅填实际岗位和期间即可登记。已有出勤资料可另选 | 已采原件显示 04-05 至 04-07、核定 1、实占 2、超编 1。无出勤的登记及后续更正分别成功。 [实页](http://127.0.0.1:4497/personnel/employees/1ff0036a-b7b8-41ef-bb86-7fd8af2d6c7e/assignments/4a049128-9f8d-4b5c-b9e0-c30c37b6f8dc?assignmentDay=2026-04-05&action=a1fec53a-e50c-4e28-9fa6-6d49059de561) |
| `offer` · 招聘经办 admin | 人员 → 招聘 → 招聘录用 → 录用详情 | 从预留、本人接受到转入职，再查看本笔录用 | 本笔接受只转换自己的预留，不能带走另一份录用 | 所选录用显示已接受、2027-05-01、预留 1 编。入职采用能沿本笔原件返回。 [实页](http://127.0.0.1:4497/recruiting/offers/f2138718-e105-440c-bf23-a05fc74c4869) |
| `rate` · 薪酬查询 reader | 设置 → 薪酬配置 → 职级薪酬标准 | P407-G1 及 P408-GAP 分期月标，逐日查三月 | 只有二月末和四月首日各在自己的有效段 | 407 一级为 6,000.00、止于 2026-12-31。分期月标在三月留空。 [实页](http://127.0.0.1:4497/settings/compensation/grade-rates/8b378a5a-659d-4479-8ec8-5027c9d7c909?selectedRecordId=5c9f4da0-b76d-4adb-b96a-f8b448e3dd3f) |
| `plan` · 薪酬经办 admin | 设置 → 薪酬配置 → 薪酬计划 | 407 工资计划，另用两份月计划共享标准 | 共享薪标不应使本计划津贴随另一计划改动 | 所选 407 工资计划有 2028-01-01 记录。同一月标能独立供两份计划采用。 [实页](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=576d0a1e-c905-4753-bf77-727aacba4460&tab=history&sourceVersion=f7501cdf-1330-4c8a-ac29-7440d8e8f0c6) |
| `component` · 薪酬经办 admin | 设置 → 薪酬配置 → 薪酬计划 → 薪酬组成 | 查看阶段津贴，另将二次奖金从整版撤下 | 其他组成的次序、金额及原版二次奖金应各自保留 | 所选原版显示阶段津贴 375.00、基准 7,000.00。整版去行后其余行相等且顺序一致。 [实页](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) |
| `award` · 薪酬经办 admin | 人员 → 人员名录 → 任职 → 薪酬 | 专属薪酬经办人办 10,800 元，另一会话换标后重新核定 | 原额与原津贴应能按回执查回，当日新标准应单独解释 | 原额 10,800.00、原津贴 300.00。新下限 11,000.00、津贴 350.00。旧草稿 409，10,900 校验拒绝，11,100 成功。 [专属核定用例](../../tests/e2e/compensation214.spec.ts) |
| `scope` · 计划范围查询 reader | 设置 → 薪酬配置 → 薪酬计划 → 适用范围 | 查看指定法律实体，另从计划移除一个排除成员 | 范围版本随整版保存。剩余成员和已保存原采用可读 | 原版限定 H347d798e 用人单位。新计划撤下一项后，其余成员及原计划范围版本可核对。 [实页](http://127.0.0.1:4497/settings/compensation/plans/fb6ec208-3a5e-49ee-854d-09156d5920be?selectedRecordId=e2eb17c8-74ba-49c1-bc3c-f55668c3b033) |
| `account` · 安全管理经办 admin | 设置 → 安全管理 → 账号 | reader 账号及其获权入口，另办合成账号启停 | 账号生命周期应能使既有会话按现权失效 | reader 显示启用并可查看账号授权。专属环境停用、重置后两个旧会话均失效。 [实页](http://127.0.0.1:4497/settings/security/accounts/14e67a93-2f40-478a-b1af-b2b6fd99ba35) |
| `role` · 安全管理经办 admin | 设置 → 安全管理 → 角色 → 版本引用 | 407 部门查询 V1，转版本引用 | 已发授予仍应指向用过的原角色版本 | 能读 V1“查看部门”及版本引用。其他授予的版本不随发布自动改变。 [实页](http://127.0.0.1:4497/settings/security/roles/19137e3a-dfc6-437e-94d2-2c10c7147207) |
| `scopeDef` · 安全管理经办 admin | 设置 → 安全管理 → 角色 → 范围策略 → 版本引用 | 407 单元范围 V1，核对被引用主体 | 策略应指向管理单元范围，发布新版本须保留旧授予引用 | V1 显示管理单元96a00d01，能进入版本引用。 [实页](http://127.0.0.1:4497/settings/security/roles/43622938-da59-4700-a64d-69eb2e933cdd?versionKind=scope) |
| `fieldDef` · 安全管理经办 admin | 设置 → 安全管理 → 角色 → 字段策略 → 版本引用 | 407 编码名称 V1，打开版本引用 | 旧版只应给出自己发布的字段集合 | V1 明列编码、名称，可按版本读取授予或职责引用。 [实页](http://127.0.0.1:4497/settings/security/roles/c018d89b-c401-489d-a1c7-77ace8f83ff6?versionKind=fields) |
| `grant` · 安全管理经办 admin | 设置 → 安全管理 → 授权 → 业务授予 | 核对部门查询和编码 V2，另对同账号逐份收回 | 收回一份后另一份应保留，旧链接须按剩余权读取 | 原授予处于生效中，显示两项 V2。专属账号逐份回收并复查剩余可见范围。 [实页](http://127.0.0.1:4497/settings/security/grants/579a1d87-b75e-47a6-972a-f0b9c5872af1?grant=a49cb24d-e410-4526-b832-952b01876432&inspect=1) |
| `mandate` · 安全管理经办 admin | 设置 → 安全管理 → 授权 → 管理职责 | 查看账号管理委派，再按职责收回 | 撤去职责后旧表单和直接请求应拒绝，旧业务授予可依现权查询 | 所选职责显示账号管理、407三阶段部门查询 V1、2 天。撤去后的旧经办入口按现权拦截。 [实页](http://127.0.0.1:4497/settings/security/grants/579a1d87-b75e-47a6-972a-f0b9c5872af1?tab=mandates&grant=427b7a16-873d-4dfe-9e7a-c3e9100638d7) |

## 4 桌面、原生缩放与复跑

44 类可在 4497 按现权回查，个人核定在同一构建的专属库实办和回查。独立测量中，各页顶栏均为 65 px，页面横向溢出为 0。44 类的正文高为 731–772 px。个人核定另实测视口、顶栏及金额原件。证件等七个弹框以 Enter 打开、以 Escape 返回原行。汇报树的历史链接主动定位指定岗位，因此校验该岗位链接的焦点，再用方向键在树内移动。此前只检查正文焦点曾与这次正常定位竞争。按树的合同重跑原页，再从首键重走 45 类。末轮未发现新增问题。[45 行逐键测量、实页与核对文字](data/408-catalog-maintenance-phase5/desktop.csv)

从实际 1280×900、DPR 1 起点进入原生 200%，办理任职规则删除、旧区划跨日删除、实际履职补录、地点与岗位、法律实体与直接入职、薪酬制度期限及删除后空档。规则和入职流程分别检验取消零写入、输入及提交焦点、旧修订和来源返回。管理职责与授予的撤回在专属库办理，重新从正常入口和旧链接读取。[规则](../../tests/e2e/hire400.spec.ts) · [入职、履职、地点及主体](../../tests/e2e/first-hire.spec.ts) · [制度](../../tests/e2e/compensation-plans210.spec.ts) · [授权](../../tests/e2e/access-management.spec.ts)

代表实页截图均取自本轮最终构建。薪酬截图取自已登记本人、任职及首次核定的专属原件，其回执号为 `5472651e-cf6f-42ac-9cc0-9e165ea69a43`。固定 4497 的个人工资核定仍为零。[规则原版](data/408-catalog-maintenance-phase5/staffrule.png) · [实际履职与出勤采用](data/408-catalog-maintenance-phase5/observation.png) · [计划组成](data/408-catalog-maintenance-phase5/component.png) · [逐份授予](data/408-catalog-maintenance-phase5/grant.png) · [10,800 元首次核定原件](data/408-catalog-maintenance-phase5/award-original.png)

| 检查入口 | 实际结果与定位 |
| --- | --- |
| `make docs`、`make boundaries`、`make check`、`git diff --check` | 文档治理、登记和本地链接、Go 与 SQL 归属、生成物一致性、Go 单测和 vet、TypeScript 及空白差异均通过。产品提交和验收归档分别检查。 |
| `make integration` | 按实际影响用 `GOFLAGS='-v -run=…'` 分五组重跑 33 个顶层用例。人员 6、人事和组织 7、薪酬与授权 6、目录与核编 8、录用和授权恢复 6，全部通过。包括先用后删、岗位和未来任职的整期保护、旧库停用、三月空档、核定零与撤编、单份收权及并发、重复提交、拒绝回滚。[核编](../../internal/bootstrap/staffing315_quota_integration_test.go) · [聘用与规则](../../internal/bootstrap/hire_readiness_integration_test.go) · [人员地址采用](../../tests/integration/personnel_address_type_test.go) · [薪酬期限](../../internal/bootstrap/compensation408_integration_test.go) |
| `make smoke` 与已启动固定静态构建上的 `corepack pnpm test:smoke` | 末轮选定的 56 个业务用例全部通过。组织和目录 16、人事及录用 11、人员整档与规则 7、薪酬及授权 8、地点／入职 3、丢响应及查回 5、参照页和权限 5、个人核定 1。可用 `make smoke SMOKE_PROFILE='<新的临时名> --fixed-web' SMOKE_ARGS="hire400.spec.ts --project=chromium --no-deps --grep '408 删除选中占编规则'"` 重跑规则的两种视口。以上数目与 45 个类型键分别统计。 |

五组真实数据库的完整用例名和结果在仓外 `final-*-integration.log`。浏览器分组为 `final-{cat,hr,data,auth,location}-smoke.log`、`final-receipt.log`、`final-role.log`、`accepted-award.log`。`final-matrix.json` 为按原序的 45 行，`fixed-matrix.json` 为固定库的 44 行。`oldrule-result.json`、`seven-result.json`、`legacy-result.json`、`pay-read-result.json` 分别留存首行删除、整档七行、跨日及个人核定的准确身份和复验结果。

## 5 固定环境与归档交接

| 责任环境 | 更新后的正常入口与原数据复查 |
| --- | --- |
| [t03-first-e](http://127.0.0.1:4496)，Web 4496、API 8496、DB 54496 | 从注册的原检出目录启停应用。admin 正常登录，reader 在原生 200% 进入业务单元。管理员从菜单回查地址类型和地理目录。两账号的薪酬制度入口依原授权隐藏。 |
| [details-407-e](http://127.0.0.1:4497)，Web 4497、API 8497、DB 54497 | admin、reader 正常登录。44 个已有类型书签逐一重开。原两条规则仍在，admin 有两个更正、两个删除，reader 均无。核对 09007 旧修订、二阶段七份职务配置样本及所选旧版、三阶段九条链接、四阶段 13 份回执及 11 个制度书签。reader 逐日核对月标与计划三月各 31 天空档，两端分别可用。从所查日点保存时依据再返回，焦点恢复原链接。 |

切换前封存旧 API、Web、完整备份，在专属 PostgreSQL 实际恢复两库。每库 245 张表的数据及授权指纹一致，722 个对象所有者与 ACL 一致。切换时暂停该环境应用、再备份，对照重启前后 245 张表全行指纹。实际 API 进程文件和用户 HTTP 地址返回的全部 5 个文件逐份匹配最终构建。交接前再核五张授权表和两角色的菜单，两个固定库均无个人核定。开工、切换时和交接备份按端口保存在私有目录。固定库原授权及前四阶段资料均保留，4386 等其他团队地址由原责任方继续维护。

本轮共使用 11 个可丢弃 profile，另有一个备份恢复校验容器。按本树及 profile 身份逐项核对，临时服务、数据库容器、网络、卷和本机运行配置均已回收，两处固定环境保留运行。后续由 wt-dev-e 在用户验收结束或下次更新时复查。正常办理和全部 45 个类型键本轮均有实际结果。移动端及任意角色与日期的笛卡尔积未纳入本次桌面验收。[环境维护合同](../adr/003-implementation-stages.md#acceptance-environment-update)

本轮产品提交为 `64a23c10721190981945f080de48978f9f3794e6`。验收与计划归档另作本地提交，可用 `git log -1 --format=%H -- docs/verification/408-catalog-maintenance-phase5.md` 定位。五阶段按 014 交接完毕，长期规则逐项列于[归档计划第 9 节](../archive/plans/408-catalog-maintenance.md#9-五阶段关闭及长期规则承接)。

## 6 五阶段完成评审与验收结论

| 阶段 | 该阶段最终产品及当时结论 | 第五阶段构建上的复核 |
| --- | --- | --- |
| 一　地址类型、国家及区划 | `49053ab`，3/3，原件的当时摘要与路径曾整改 | 同类型两条地址采用不同修订。09007 用 16 日误停和 17 日独立更名反向验证，固定库原书签和原日期均可读。通过。[阶段一复验](408-catalog-maintenance-phase1-retest.md) |
| 二　五类职务基础配置 | `aea8d58`，5/5，职级集合及有序阶梯分别验收 | 复核五类实页、岗位及未来仅按职务任职对期间的反向保护。固定库七份样本及历史版本可定位。通过。[阶段二验收](408-catalog-maintenance-phase2.md) |
| 三　地点及法律实体 | `90e02f2`，2/2，用途与绑定随主体办理 | 真实关闭和重开、岗位采用、入职当时的主体及用途整版分别重查。九条固定链接含旧地址和用人单位原版。通过。[阶段三验收](408-catalog-maintenance-phase3.md) |
| 四　职级薪标及薪酬计划 | `a8e72ef`，2/2，组成、范围及个人原额联合验证 | 三月空档逐日双查、两计划共用薪标、独立津贴、原额、范围成员及 13 份原回执均已复核。通过。[阶段四验收](408-catalog-maintenance-phase4.md) |
| 五　各模块删除与完整复查 | `64a23c1`，45/45 | 逐键核对原表、所属合同、逐行观察以及两处用户环境。重点复核已用规则的首行删除、七栏整档、不得扩大权限的原件和真实消费。通过。[逐键实测](#3-最终构建逐行矩阵) |

五个阶段的实施验收均通过。推送和 PR 由本次补充授权办理，合并与发布另待授权。
