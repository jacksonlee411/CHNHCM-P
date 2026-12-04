# CHNHCM-036 工资核算员按组授权实施方案评审

2026-12-04，Codex 在 `wt-dev-a` 对方案作六轮自评与复核。前五轮发现的问题均已修改，第六轮通过。产品执行状态为「未开始」。[036 实施方案](../archive/plans/036-payroll-group-authorization.md) · [文档及验证登记](../governance/registry.json)

## 1 对象与基线

受评仓为 CHNHCM-P，产品代码基线为 `8b4da3240951f19a8a0176c7bf0734c64fb89862`。受评方案位于 A 的未提交工作区，最终方案文件的 SHA-256 为 `7c24e023b2360ce16fe6802f5062afc75cd369fb0640a3884f7f3125d8a710f6`。登记、032、035 和总索引同步指向此方案。本次评审覆盖从管理员发放一份职责，到核算员试算、被撤权后查回原件的完整路径。[权限职责矩阵](../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix) · [受保护对象与访问范围](../architecture/035-hcm-protected-data-and-access-scope.md#scope-evaluation) · [计薪归属合同](../specs/m10/221-award-delivery-adoption.md#pay-groups)

## 2 环境与前置

方案走查以仓内合同、Go 权限与工资代码、SQL、OpenAPI 及工作台的实际调用为依据。合成样本为甲公司同一人的主兼岗、乙公司的同名工资组，以及有不同范围的安全管理员、核算员和读者。既有 225 基线另用 Go 集成测试经 HTTP 和隔离 PostgreSQL 18.6 验证。各次运行由 Testcontainers 新建数据库，固定验收环境沿用原状。[按份授权](../adr/034-business-role-and-data-scope.md) · [既有双岗用例](../../internal/bootstrap/payroll_groups_integration_test.go)

## 3 逐轮评审

<a id="review-rounds"></a>

版本列为各轮输入方案文件的 SHA-256 前十二位。各轮先确定可区分允许和拒绝的业务事实，再核对提供事实、作出决定和写入结果的代码。

| 轮次与版本 | 检查与发现 | 修改及复核结果 |
| --- | --- | --- |
| 一，`74b24d87ad02` | 对照两份动作完全相同的核算员角色，一份为存量企业范围，另一份拟按组授权。仅凭动作名无法区分。原稿也未定下未来起授时候选组的取数日。 | 明确角色范围类型、每份授予必填的稳定身份、拟起授日与保存时的委派复核。保留企业、指定任职、指定组和未来角色配置的升级对照。[方案第 2、3 节](../archive/plans/036-payroll-group-authorization.md#grant-scope) · [现行动作与范围](../../internal/contexts/access/application/management.go) |
| 二，`8bd2f582396b` | 从工资工作台打开“查看历次工资核定”，实际按任职读取，缺少工资期。更正归组后用当前组解释旧试算，会改变旧原件的可见人群。已知完整归属但缺日历与归属本身不完整也需分别处理。 | 补入期内来源、跨期旧入口、出勤原件、人工接收与补拉的边界。读取、重演和取消旧试算逐段核对原采用及现权。完整获权但缺日历可见待补，无法证明归属时组授权不能据此展示当期行。[工资读取与原件](../archive/plans/036-payroll-group-authorization.md#payroll-reads) · [工作台](../../apps/web/src/features/payroll/Workbench.tsx) · [计薪归属与日历](../../internal/contexts/payroll/infra/postgres/groups.go) |
| 三，`b71bf21bc4f6` | 用双岗批量请求交错撤权、等锁到期和第二岗写入失败。原稿的“零笔”无法核出先写一岗、先接收来源或只留批回执的情况。只剩读权时查原号与重送写命令也有不同结果。 | 明确核齐所有成员后再同步和写入。两岗成功按 2 笔试算、1 张批回执，撤权先完成按 0/0 检查，同时核采用和接收增量。区分本人读回执、当前执行资格和异内容冲突。[事务与回执](../archive/plans/036-payroll-group-authorization.md#43-同一事务与回执) · [批量试算及原号](../../internal/contexts/payroll/infra/postgres/trial.go) |
| 四，`3e4ff2a9ee19` | 新成员归组后仍须有本期工资输入或可见历史才能进名单。某核算员只见一岗且没有合计，也可能是全权账号本就取不到合计。管理候选、工资查询和原有整任职查询须分别验证。 | 增加有、无工资输入的两名新成员，分开管理端和工资端的同名组查询。对照完整读权与单组读权，分别核 8,800.00 元、8,733.33 元和隐藏合计。保留本轮遇到的既有基线首败及复验。[三组正常菜单样本](../archive/plans/036-payroll-group-authorization.md#cases) · [工作台合计](../../internal/contexts/payroll/infra/postgres/desk.go) |
| 五，`bfb332cc553e` | 只给试算资格再提交封存、发布，失败还可能来自缺成员读权、候选未就绪或结果尚未封存，无法证明两个独立动作仍然有效。 | 读整单先备齐全体成员历史、金额权限。分别用可封存候选与已封存待发布的结果，仅撤被测动作，要求拒绝且对应结果零新增。核对两个 Go 命令的独立动作检查。[封存](../../internal/contexts/payroll/infra/postgres/settlement.go) · [发布](../../internal/contexts/payroll/infra/postgres/settlement_read.go) |
| 六，`7c24e023b236` | 最终稿回代前五轮条件。再次核对正常菜单、期内和原件的取数、跨份权限、先后提交、旧数据升级、单分支责任和同一候选的交付证据。 | 下列 16 个权限预期、2 个委派上限和两种计薪结果均可从方案判定，T01 至 T04 各有交付物、入口及验收条件。未发现新的主要方案问题，评审通过。[实施次序](../archive/plans/036-payroll-group-authorization.md#delivery) · [验收条件](../archive/plans/036-payroll-group-authorization.md#cases) |

按完整授予逐份核对的 16 个合成条件中，5 项允许，分别为本组完整授权、两份完整授权覆盖两组分摊、本职仍有效但代理到期、现权覆盖原组读取旧原件、换组后按新组读取当前输入。11 项拒绝，分别为其他组、同名异主体、原组换定义、只获部分分摊、跨份拼动作、跨份拼用途、跨份拼金额字段、仅有过期代理、存在显式拒绝、原件无法证明归属、仅有新组读权查旧件。另核两份分开的委派不能合发两组，一份覆盖两组的委派可以合发。以上是按合同计算的独立预期。[完整授予条款](../specs/x03/028-local-account-and-authorization.md#x03-br-004)

独立按 2027 年四月的自然日和周一至周五重算，整月 30 天、22 个工作日，21 日至月末有 10 天、8 个工作日。兼岗月薪 2,200.00 元，两种折算分别为 733.33 元和 800.00 元，加主岗 8,000.00 元后分别为 8,733.33 元和 8,800.00 元。[225 算例与日期依据](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial)

## 4 既有基线首败与复验

<a id="baseline-check"></a>

在同一产品代码上运行 `go test -tags=integration -count=1 -timeout=8m ./internal/bootstrap -run '^TestPayrollTwoCalendarTrial225$' -v`，随后只将 `-count=1` 改为 `-count=2` 连续复验。

| 实际运行 | 预期 | 实际结果 | 结论 |
| --- | --- | --- | --- |
| 首跑，隔离库一 | 完整读权下兼岗改用自然日，单岗 733.33 元，两岗合计 8,733.33 元 | 单岗金额、支付日和 10/30 均符合预期，同一次工作台响应中 `combinedGross` 为空。测试在 `payroll_groups_integration_test.go:117` 报 `两岗合计 <nil> 8733.33`，未执行后续受限账号检查。 | 失败 |
| 同版本复跑，隔离库二、三 | 两种计薪合计均正确，受限账号只见主岗 8,000.00 元，跨岗合计隐藏 | 两次完整运行及其中的 C28 受限用例均通过。两次合计用时 96.038 秒。 | 通过，两次 |

首败原因未定位。T03 保留这组正反对照。实施中如再现，需逐岗记录可见的最近试算、状态、来源及同次工作台响应，修复后用完整、受限两种账号复验。[原断言及 C28](../../internal/bootstrap/payroll_groups_integration_test.go) · [T03 对照条件](../archive/plans/036-payroll-group-authorization.md#cases)

## 5 未覆盖范围

本轮未实施新增的逐份工资组授予，也未对它运行产品浏览器、旧库升级或撤权并发用例。C 工资端本次未另做独立走查。固定环境更新、远程 CI 及 PR 属后续实施交付。A 的 4627、4631 与 C 如纳入交付的工资 4380 按各自责任复查。[验证与交接](../archive/plans/036-payroll-group-authorization.md#7-验证交接与归档)

## 6 结论与收尾

036 方案通过，可按 T01 至 T04 在 `wt-dev-a` 一个分支实施。X03 和 M10 的合同、代码、验证在一个候选上交付。C 可针对同一提交核对工资归属及计算结果。本次三套隔离测试容器均已结束并移除，用户的固定环境和持久数据由原责任方继续维护。

## 7 证据保存

本仓保留六轮稿件摘要、五次修改及最终复核结果、原始失败断言、同版本复验命令和预期金额。A 本地另保留前五轮受评文本，位于 `.local/verification/036-payroll-group-authorization/7c24e023b236/`，可按第 3 节逐份核对摘要。方案中的三组可搜索业务样本以及登记表的执行状态供实施取证时对照。[实施方案](../archive/plans/036-payroll-group-authorization.md) · [登记表](../governance/registry.json)

本次 `make docs` 的 225 项测试和仓库结构检查通过，`make boundaries`、目录再生成一致性及 `git diff --check` 通过。另逐一定位方案和报告中的 77 个文件及片段链接，并复核六轮稿件摘要和登记状态。
