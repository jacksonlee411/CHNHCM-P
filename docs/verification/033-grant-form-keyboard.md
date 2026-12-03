# CHNHCM-033 授予表单键盘、用途及计划关闭复验

2026-12-03，A 在 `wt-dev-a` 复评图 09b 对应的运行产品。受测产品提交为 `a706199619472b0005b6e5a05f2feaab553cefc0`。用户免除 HR 和安全管理员按核心稿具名签收的要求。033 以原型走读和本次产品复验关闭。031 的 A 侧交接已完成，C 固定环境的工资端复签仍由 C 登记。[033 逐页记录](../archive/plans/033-access-management-prototype-design.md#x03-functional-coverage) · [031 工资办理验证](031-assignment-base-pay-write-access.md)

## 1 管理员填完期限后能完成办理

从「设置 → 安全管理 → 授权」找到合成经办账号，进入业务授予。原构建 `ccbe494` 的 4627 原址在 1440×900、100% 和同窗口原生 200%（720×450、DPR 2）分别连续正向 Tab 50 次，均跳过「授予权限」和「取消」。期限之后离开正文，再次进入页面时焦点回到表单。与 12 月 2 日发现问题的图 09b 及 12 月 3 日隔离库复验相符。[图 09b 原记录](../archive/plans/033-access-management-prototype-design.md#review-09b)

第一次整改 `fbf1589` 已经通过期限到两个按钮的正反向检查。额外从角色框连续反向 Tab 发现，浏览器返回页面触发权限重读，随后焦点被重新拉回表单。最终版本在重读期间保留控制区的位置，已有焦点时继续原键盘路径。从角色框反向经过页面导航，能依次到达「返回列表」「取消」「授予权限」。

授予草稿现在把同一组控制区按钮放在字段之后的 DOM 顺序，视觉位置沿用详情页顶栏。本次 Chromium 实测逐段经过开始和到期时刻，继续 Tab 即到「授予权限」和「取消」。从取消反向依次回到授予和到期时刻的最后一段。保存后焦点落在新授予行，放弃草稿回到原账号的「授予权限」。[授权页面](../../apps/web/src/features/access/SecurityManagement.tsx) · [共享控制区](../../packages/ui/src/components/RecordControl.tsx)

两档倍率分别以新账号、单用途部门角色、多用途部门与业务单元角色执行下表。计数按同一账号从 PostgreSQL 读取，三列为累计授予数、修订数和授予成功回执数。[真实浏览器用例](../../tests/e2e/access-management.spec.ts)

| 操作 | 用户看到的结果及按原号核对的事实 | 授予 / 修订 / 回执 |
| --- | --- | --- |
| 多用途选「业务单元」，换成单用途后键盘提交 | 按提交编号查回原回执，打开其指向的授予，用途为「部门」 | 1 / 1 / 1 |
| 再次切回多用途，留空按 Enter 提交 | 必填用途获得焦点，浏览器未发出授予命令 | 1 / 1 / 1 |
| 明确重选「业务单元」后提交 | 回执指向第二份授予，用途为「业务单元」 | 2 / 2 / 2 |
| 另开已编辑的授予草稿，用键盘取消并放弃 | 回到原触发按钮，全程没有发出授予命令 | 2 / 2 / 2 |

## 2 两份工资授权合同的评审

逐项对照 Go 的角色发布判定和 032。对查询、试算、归组、工资组、成员日历、企业配置、封存和发布八项动作，分别用企业、指定计薪任职、指定工资组和部门四种范围调用 `ValidPublication`，32 项结果与下述分工相符。另用隔离 PostgreSQL 运行 `TestPayrollTwoCalendarTrial225`、`TestPayrollAllocationCompetition225`、`TestPayrollSharedMapping225`，三项通过。[Go 发布判定](../../internal/contexts/access/application/management.go) · [工资实库用例](../../internal/bootstrap/payroll_groups_integration_test.go)

- 工资查询、试算和任职归组支持企业或指定计薪任职。工资组维护和成员日历支持企业或指定工资组。工资定义、建期、共享项目对应以及封存和发布使用企业范围。[032 职责与现状](../specs/x03/032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix) · [225 既有业务验收](225-payroll-product-acceptance.md)
- 当前核算角色绑定范围策略。A、C 后续评估同一角色逐份分配薪资责任主体、核算配置和工资组的方案。待评样例包含同主体两组、同人的主兼岗、另一主体的同名组，以及只收回一份后的候选、试算和合计。独立实施计划尚未登记。[028 授权表单](../specs/x03/028-local-account-and-authorization.md#grant-data-scope) · [035 范围验证](../architecture/035-hcm-protected-data-and-access-scope.md#4-如何验证及扩展)

## 3 原型、规则及验收入口交接

| 033 原范围 | 关闭后从哪里查 |
| --- | --- |
| 第 1–3 节的原型、核心稿、HR 与管理员的走读问题 | 原型按原图号保留。归档计划的 68 个显式锚点及原本地引用目标均已比对。归档后离线复查 133 张原图、47 条管理记录、5 条用权记录和四条浏览路径。九张核心稿另从首页复查。具名签收按本次用户决定免除。[原图册](../specs/x03/prototype/033-access-management/index.html) · [九张核心稿](../specs/x03/prototype/033-core-pages/index.html) · [原图册验收](033-access-management-gallery.md) |
| 第 4–5 节的 PeopleSoft 参照、管理及用权差异 | 原菜单、差异、拒绝结果和逐轮证据按原锚点查回。账号、角色、逐份授予、管理委派、角色生效、原号与历史分别由 028 和各对象合同持有。未来服务身份、用途和执行事项仍按目标架构接入。[028 管理规则](../specs/x03/028-local-account-and-authorization.md) · [X03 目标架构](../architecture/target/modules/x03.md) |
| 角色上限、每份责任范围和工资联合办理 | 对象及字段上限由 034、035 说明，职责接入看 032。031 工资端复签交 C，分主体、配置和组的个人授予按第 2 节评估。[034 角色与范围](../adr/034-business-role-and-data-scope.md) · [031 验收](031-assignment-base-pay-write-access.md) |

A 的固定验收环境为 `x03-manual-a`（Web/API/DB 4627/8627/54627）和 `x03-sample-031-a`（4631/8631/54631）。两个入口使用同一固定前端，首页 SHA-256 为 `b784ff268f4afa33f64e4b757d3ede9b957ba1c33f12c74e61c2b3262b727c9d`。原构建与数据库备份保存在仓外私有目录。两个环境继续供用户验收，复查点为用户验收结束或 A 下次更新。[4627 授权](http://127.0.0.1:4627/settings/security/grants) · [4631 授权](http://127.0.0.1:4631/settings/security/grants)

两处管理员从正常菜单各走了两个倍率，授权控制区与同构建「新建角色」的顶边均为 64 CSS 像素。四次取消均发出零条授予命令。4627 的 `x03-4627-1128` 可打开原授予，4631 的 `031-wang` 可从原书签查回调薪授予 `b38755fa-1c73-4158-a80b-b82655d1022c`。两处 `reader` 读取角色管理均返回 403。[4631 小王的原授予](http://127.0.0.1:4631/settings/security/grants/03a8004a-c6ca-4a3d-946f-6893c5f22800?q=031-wang&page=0&fromList=1&grant=b38755fa-1c73-4158-a80b-b82655d1022c&inspect=1)

本轮只替换固定前端。两处五个 HTTP 静态文件逐一对回构建摘要，Go 二进制 SHA-256 均为 `d6e02155c64ca74594f4b2e9afa0ee9bad2a1a2affd986a78f018995d5af9be8`。在原卷对下列五张表按完整行取有序摘要，更新前后逐表相同。

| 固定入口 | 授予 | 授予修订 | 管理回执 | 工资核定修订 | 迁移账本行 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 4627 | 244 | 322 | 47 | 0 | 78 |
| 4631 | 278 | 279 | 24 | 2 | 78 |
