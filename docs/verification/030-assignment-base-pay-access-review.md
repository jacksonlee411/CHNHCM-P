# CHNHCM-030 指定任期的个人基本工资查询授权方案评审

2026-11-30，Codex 主代理在 `wt-dev-a` 编写并逐轮复审方案，覆盖 X03、M01、M04、M09 与客户应用。受评代码基线为默认分支提交 `0f4a546c4ef5d609187cf201536bd673eaca2029`。工作区新增实施方案、本记录及登记和导航。文稿身份取方案文件字节的 SHA-256。本文记录方案审阅与既有能力的核对，T01 至 T04 的产品工作另行验收。[实施方案](../archive/plans/030-assignment-base-pay-access.md) · [登记表](../governance/registry.json)

## 1 评审过程与修订

| 轮次与受评稿 SHA-256 前 12 位 | 构造的反例和当轮结论 | 修订后的复核位置 |
| --- | --- | --- |
| 第一轮 `f433ade232a3`，要求修改 | 新账号只有人员识别权时，初稿只规定「不能查工资」，不足以判定名录应有几行。又把「本人回执」笼统列入撤权结果，缺少原办理人查询仍有效修订和已更正修订的不同预期。 | 方案第 2.1、2.2 与 5.1 节逐步授三类职责，给出人员行、任职行和原号读取的正反例。逐项对照名录合并及工资原号读取。[名录实现](../../internal/contexts/staffing/infra/postgres/employee_directory.go) · [原件与本人回执](../../internal/contexts/compensation/infra/postgres/award_read.go) |
| 第二轮 `97be04ec0481`，要求修改 | 持乙部门任职权的人可能继续用甲部门授出的工资权。旧规则还允许全人员集合、空集合、单人显式拒绝和字段交集，简单按「有此动作」迁移会扩权。有限管理员重置仅有范围外工资权的账号，也会绕过原有控制。 | 第 2.3 节把任期和原委派范围同时绑定并在业务请求中重核。第 5.2、5.3 节划定逐行迁入、账号控制和时间边界，要求对仍有效的另一份完整授予给出正确结果。[人员允许与拒绝](../../internal/contexts/access/public/personnel.go) · [账号控制](../../internal/contexts/access/infra/postgres/management_reads.go) |
| 第三轮 `84593a7cd152`，要求修改 | 初稿把旧授权切换列作 T02 出口，消费者到 T03 才接入。工资查询先前只向 X03 传账号和任期，无法检查本次新加的部门条件。当前工资旧表也可能保有暂不可解析的任期键。 | 第 4 节把 T02 限在隔离升级演练，T03 接通来源、判权和全部消费者，T04 随完整候选交付。列明 15 个已有操作。第 5.2 节分别处理旧键保留和无法无损映射时中止升级。第 6 节补入原笔更正与撤去的来源例外。[工资判权输入](../../internal/contexts/access/infra/postgres/base_pay.go) · [工资旧表](../../db/migrations/00063_assignment_base_pay.sql) |
| 第四轮 `f7c55ae12dce`，要求修改 | 把调出甲部门写作授予「失效」，会使调回同一任期时仍有效的本职与已撤代理得到同一结论。总述还把用于识别人员的授予一并写成了绑定任期。 | 第 2 节分别定义人员与任期目标，第 2.3 和 5.1 节加入调出、调回、撤销及再聘四种结果。对照 028 的有效期、撤销和 216 的当前范围，核定存在性也纳入接口验收。[授予生效与收回](../specs/x03/028-local-account-and-authorization.md#x03-br-005) · [当前任职范围](../specs/m09/216-assignment-base-pay-contract.md#5-权限恢复与实施验证) |
| 第五轮 `c38cda2e3b28`，通过 | 交换任职权和工资权的部门，分别撤代理和本职，复查原号所属主体与修订。再按旧表逐项核对显式拒绝、账号控制、计划使用及启动路径，核对 T02、T03、T04 的依赖顺序。 | 前四轮意见逐项关闭。各场景已有可区分的预期、相应入口、责任方和验收条件。终稿的实施范围没有待改的阻断项。[阶段及接口](../archive/plans/030-assignment-base-pay-access.md#4-实施任务与依赖) · [验收与升级](../archive/plans/030-assignment-base-pay-access.md#5-验收场景与存量保护) |

## 2 既有入口和合同的核对

- 源码基线比上一轮分析的 `35fc1ef` 多 9 个提交。逐项对照新主线中的 028 和授权展示，确认共用同一字段策略的授予按本份动作展示字段。角色动作依旧集中于部门和部门编制分配。[028 完整授予](../specs/x03/028-local-account-and-authorization.md#x03-br-004) · [Go 目录](../../internal/contexts/access/application/management.go)
- 固定 `x03-manual-a` 的构建清单标记 `35fc1ef59b1a07bc08fa5e9d07c272a8db6b5c43`。用本树运行工具核验 4627 的 Web/API 归属后，在 Chromium 140.0.7339.186、1440×900，从「切换应用 → 设置 → 安全管理 → 角色 → 新建角色」看到部门 22 项、部门编制分配 8 项。选择接口返回 200，目标为企业、BU、部门、岗位。取消后从菜单进入授权页，管理写命令计数为零，随后退出。此处只取现有管理入口作为参照。[授权页](http://127.0.0.1:4627/settings/security/grants) · [原入口验收](029-grant-management-experience.md)
- 把方案第 4 节表内标明的 15 个操作标识逐个与当前 OpenAPI 的 `operationId` 核对，15 个均唯一。新增的分页任期候选属于 T01 的待定义接口。现有管理命令、工资页签准入、办理准备、查原笔和原号恢复在表内各有预期。[当前 API](../../api/openapi.yaml)

## 3 终审与验证范围

终审对照的方案全文 SHA-256 为 `c38cda2e3b28b4ee2198157eaf7f257e043234d1c2c831218b67e88c693287ac`。以下均以本轮的实际结果登记。

| 实际检查 | 结果与边界 |
| --- | --- |
| 按终稿逐项推演权限变更 | 只给识别权时为 1 人、0 份任职。只给兼岗任职时为 1 人、1 份任职。加主岗任职、仍只给兼岗工资时为 1 人、2 份任职、一份工资可读。原部门工资权和新部门任职权组合仍缺新部门的工资权。同一任期调回和同人新任期分别有独立结果。这是验收预期的语义复核。 |
| 两项现行 Go 单元回归 | 人员范围和完整委派上限两项通过。 |
| 两项现行真实 DB/API 回归 | 调岗后按今天范围读取历史工资、原件与回执通过。仅持独立工资权的目标账号受限时，委派管理员重置、停用和启用均返回 403，收回越界工资权后范围内的重置返回 200。两项使用隔离 PostgreSQL，通过后两个测试容器均已销毁。[对应回归](../../internal/bootstrap/authorization_audit_integration_test.go) |
| 文档交付 | 核对方案指纹、15 个接口、相对链接及片段、登记状态和生成目录。`make docs` 的 206 项脚本测试与仓库文档检查通过，`git diff --check` 通过。 |

本次使用的基线回归命令如下。

```bash
go test -count=1 -v -run '^(TestPersonGrantScope|TestManagementCeilingCompletePermission)$' ./internal/contexts/access/public ./internal/contexts/access/application
go test -tags=integration -count=1 -timeout=6m -json -run '^(TestHistoricalBasePayUsesCurrentDepartment|TestManagedAccountRetainsPayCeiling)$' ./internal/bootstrap
```

结论为**方案评审通过，产品实施待启动**。当前证据包括上述既有功能回归与 4627 管理入口走查。新增定向授权、实际切换旧库、撤权并发、三组新业务场景的完整浏览器验收和客户签收，留给 T01 至 T04。固定 4627 继续由本树用于原有用户验收，下次环境更新时复查。
