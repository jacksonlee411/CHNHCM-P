# CHNHCM-035 角色与数据范围方案走读

## 1 复核范围与版本

2026-12-02，Codex 在 `wt-dev-a` 的 `424a26af162303aec8f8e370b84bb5051156a323` 基线上复核本次方案工作区。用户确认了角色与数据组合的方向。此次走读核对 034、035 的判定能否由 032 的业务职责、028 的管理员表单和 031 的经办场景一致表达。033 的原图与产品验收记录保留其原先受评版本。[034 组合授权](../adr/034-business-role-and-data-scope.md) · [035 对象与范围](../architecture/035-hcm-protected-data-and-access-scope.md)

## 2 按业务角色推演

| 角色和前置 | 从正常入口推演的预期 | 核对结果 |
| --- | --- | --- |
| 只获甲 BU 部门维护权的组织维护者 | 从「部门」更正获权名称。转到人员名录或工资时，须另核相应对象与字段。只获单岗核编权的人在编制分配中只能查获权小计。 | 035 分列部门、岗位、人员、任职及个人核定，原 028 的部门和岗位边界仍能表达。[035 对象矩阵](../architecture/035-hcm-protected-data-and-access-scope.md#protected-records) · [原有样本](027-t03-department-and-position-access.md) |
| 安全管理员把同一调薪角色分给小王和徐宁 | 从「角色」管理动作和字段上限，在「授权」分别选运营部与计划 A、研发部与计划 B。收回小王或改变其范围只影响该份。 | 028 的表单和 032 的职责目录都能区分两份分工。发布角色、改派个人、规则成员变动分别有生效口径。新增对象缺少个人范围时没有对应操作权。[028 授予流程](../specs/x03/028-local-account-and-authorization.md#grant-data-scope) · [032 角色共用](../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-ac-016) |
| 小王持运营部、实际 P5、计划 A 的调薪权 | 陈禾的研发主岗为 P5、运营兼岗为 P4。12 月 15 日即使办理次日调薪，两份都不能保存。12 月 16 日兼岗 P5 生效后，只能用 A 给兼岗调薪。 | 031 明确管理日、工资业务日、原笔、任职独立读权以及候选和写入的增量。改为缺失实际职级、计划 B、另一经办人或撤回小王授予，均有可区分的预期。[031 同一任职跨日样例](../archive/plans/031-assignment-base-pay-write-access.md#same-assignment-grade) |
| 核算员负责同一主体的一个工资组 | 一人两份任职各属一组，选择工资期只应缩小期内工作清单。核算员不能据汇总反推另一组的金额。 | 035 按计薪归属核每份任职。当前工资角色管理仍限企业范围，原阶段的试算证据与分组授权验收分别引用。[M10 归属事实](../specs/m10/221-award-delivery-adoption.md) · [032 接入状态](../specs/x03/032-cross-module-responsibility-scope-matrix.md#4-路线图接入与验收) |

## 3 修订与证据边界

走读发现 031 曾把角色和范围一起写成授予时采用的固定版本，无法解释已有授予如何跟随角色生效日，又只改一人的分工。现已在 034、028、031 和 X03 目标架构区分稳定角色、按日配置与个人范围换版。复核任职样本时，还分别核对了已记载的实际职级、岗位可用职级以及未来生效的晋升，以同一任期在管理日的真实事实为准。[成组授权](../architecture/target/10-ddd-and-state-contracts.md) · [M04 实际职级](../specs/m04/506-job-information-records.md#m04-br-013)

M02 的 013 已指向公共角色与范围合同，仍由 M02 维护本域动作、字段及提交守卫。013 前次会话、选择和客户端反馈的审阅可按原记录查回。[013 当前授权](../specs/m02/013-m02-technical-design.md#63-当前授权与必要审计) · [前次标准复核](511-project-standards-implementation.md)

本报告结论限于方案一致性。原定向查询和角色按日生效的产品结果见原报告。031 的工资保存及竞争测试、按工资组的数据授权，以及 033 新口径的原型复核和业务代表签收仍按各自计划执行。[030 查询验收](030-assignment-base-pay-access.md) · [033 角色生效与原型记录](033-access-management-gallery.md) · [031 实施与联合验收](../archive/plans/031-assignment-base-pay-write-access.md#6-ac-联合验收保存结果)

## 4 仓内检查

`make docs` 的 217 项脚本回归和仓库文档检查通过。X03 模块由目标架构源生成，修订链登记源文件和产物的前后摘要。另对改动行及新增文档核对仓内路径、Markdown 章节和七类范围名称，`git diff --check` 通过。
