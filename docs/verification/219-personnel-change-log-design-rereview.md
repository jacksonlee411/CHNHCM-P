# CHNHCM-219 人员详情薪酬核定与统一变更日志方案复审

## 1 受评版本与结论

**修改后复审。** 统一日志的准入、个人资料历史的披露范围、共同办理的原件分组，已满足首审的方案条件。还需明确个人工资在每次核定中的取值字段，并覆盖升级前已打开的更正、撤去表单。这两项分别影响查询者看到的金额和经办人实际维护的核定。[送审方案](../archive/plans/219-personnel-change-log-and-pay-decisions.md) · [首审意见](219-personnel-change-log-design-review.md) · [上轮修订核对](219-personnel-change-log-design-revision.md)

2026-11-30，Codex 按用户委托在 `wt-dev-c` 复审。代码基线为 `004a0fc3a6e405f22ce0ad16087f5e938c5d53ae`。送审稿及两份前轮报告均未提交。已保存本次受评正文，解包后 SHA-256 为 `a61a4f1069c92883505293256883626ee57c27c7234b03eecc33ea18eb2d6a3a`，与修订核对记录一致。[本次受评原稿](data/219-personnel-change-log-design/rereview-input.zip)

## 2 仍需修订的问题

### 2.1 高　个人工资须取自当次核定修订的金额字段

第 4.5 节已明确如何找到办理前后的两份修订，却规定“金额、币种、元/月或元/年取该修订原采用”。在 M09，月薪由经办人在有效薪带内核定，个人金额写在 `award_revision.amount`。原采用保存当时的薪标、计划及计量口径。读取原件时，Go 分别取个人金额和制度依据，两者的读权也分别判断。[受评条款](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-history-comparison) · [215 个人工资与薪带](../specs/m09/215-assignment-base-pay.md#pay-page) · [M09 金额写入](../../internal/contexts/compensation/infra/postgres/award_write.go) · [原件字段投影](../../internal/contexts/compensation/infra/postgres/award_read.go)

在 4380 读取「薪酬样本陈禾」0 号主岗的两份十一月原件。两者引用同一薪标修订，薪带均为 10,000–15,000 元/月，指导值均为 12,500 元/月。首次登记的个人金额为 12,100 元/月，更正后为 12,000 元/月。单用制度依据无法还原这笔 100 元的改动。另一名读者若有个人金额及薪酬历史权，但已失去制度来源读权，仍应能核对这 100 元。[合成核定与准确修订](data/214-assignment-base-pay/awards.json) · [216 金额及来源权限](../specs/m09/216-assignment-base-pay-contract.md#5-权限恢复与实施验证)

**关闭条件。** 在第 4.5 节写明，比较两侧分别读取所引用核定修订的个人金额 `PayAward.amount`，币种、频率、单位取各自封存的计量口径。薪带、指导值及制度原件按其自身权限展示。在第 6.2 节加验仅撤制度历史读权的场景，日志仍应显示 12,100 → 12,000 元/月，受限的制度字段和链接已裁剪。现行实库用例已经验证同一权限组合下，原件可返回个人金额且省去制度依据。[薪酬原件数据结构](../../internal/contexts/compensation/public/awards.go) · [计量口径与制度投影](../../internal/contexts/compensation/infra/postgres/award_basis.go) · [现行实库断言](../../internal/bootstrap/compensation_award_integration_test.go)

### 2.2 中　详情格式升版不能覆盖升级前已打开的写表单

第 4.1 节要求详情升版后提示旧页面刷新，第 6.1 节从全新页面检查旧表退出。另有一条实际路径。经办人可在升级前选中 2027-01-01，通过表行打开 2026-11-30 的更正或撤去，留到升级后才保存。旧编辑器已经取得十一月的核定和期望修订。若期间没有其他人修改，任期、日期、核定和修订校验均能匹配十一月。[受评读取方案](../archive/plans/219-personnel-change-log-and-pay-decisions.md#read-and-history) · [全新页面用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#selected-pay-acceptance) · [旧编辑器的提交路径](../../apps/web/src/features/compensation/BasePayEditor.tsx)

在 4380 分两次从人员名录走完上述路径。两张表单从点击保存或确认到首次写请求，各只有一次使用格式 `2` 的 `POST`，分别携带十一月的 `CORRECT`、`WITHDRAW` 和该笔的准确修订。两次提交前重读详情的请求数均为零。现行接口分别校验格式 `3` 的详情和格式 `2` 的写入。如果候选只更换详情格式，已打开的旧窗口仍有机会在看到刷新提示前写入十一月。[现行格式合同](../specs/m09/216-assignment-base-pay-contract.md#pay-commit) · [各接口的格式校验](../../internal/bootstrap/compensation_awards.go)

**关闭条件。** 将旧窗口尚未送出的更正和撤去纳入新旧写协议交接。候选应能让经办人刷新后重选核定，再确认新写入。在隔离环境保留两张旧表单跨版本测试，断言旧请求产生零个新修订、回执和事件。另保留一笔升级前已受理但响应丢失的申请，按原号查回原修订，重复查回不增记。结果未知时沿原号核实处置，避免重复办理。[216 原号恢复](../specs/m09/216-assignment-base-pay-contract.md#pay-commit)

## 3 首审五项逐条核对

| 首审事项 | 本次方案判断 |
| --- | --- |
| 日志准入 | 已满足。仅有薪酬历史权且零笔时可进空日志，只有当前工资读权时可看工资轴。原件专项权、来源暂时失败及最后一项撤权后的焦点各有独立预期。[准入与撤权用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#access-and-disclosure-acceptance) |
| 505 个人资料披露 | 已满足。电话与银行账户同时保存按权展示电话差异。银行栏目名称、值和条数均纳入历史投影检查，获权办理可保留摘要。[个人资料披露条款](../archive/plans/219-personnel-change-log-and-pay-decisions.md#personal-history-projection) |
| 调薪与撤去的当时依据 | 已规定在同笔事务中固定比较两侧修订，能区分撤去当时恢复的 12,000 和前笔后来更正后的 12,200。每份修订取哪个金额字段，仍需按第 2.1 节补明。[历史比较用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#pay-comparison-acceptance) |
| 一次办理多份原件 | 已满足。共同保存的晋升与调动计一组并分别链接原件，同日分别保存计两组，两个任职可定位同一笔关系转正。部分可读也有验收预期。[分组与原件用例](../archive/plans/219-personnel-change-log-and-pay-decisions.md#group-originals-acceptance) |
| 旧表与跨期入口退出 | 新开页面已有反向断言，覆盖正文、键盘、表单目标和选日响应。升级前已打开的旧表单按第 2.2 节补验。[选日与按需读取](../archive/plans/219-personnel-change-log-and-pay-decisions.md#selected-pay-acceptance) |

## 4 实测范围

浏览器为 Chromium 140.0.7339.186，视口 1440×900、100%。经办人从「人员 → 人员名录 → 样本主岗 → 薪酬」进入。固定环境为 default（Web 4380、API 8380、DB 54370），实际网页入口摘要与交接的构建 `f4f1408` 一致。两次薪酬写请求均在浏览器内截断，操作前后读回的工资版本相同，三份修订逐笔一致。两次浏览器会话均已关闭，固定环境继续供用户验收。[4380 构建及样本](data/218-assignment-pay-policy-periods/4380.json)

在隔离 PostgreSQL 18.6 重跑 `go test -tags=integration -count=1 -timeout=8m -run '^TestCompensationAssignmentBasePayThroughHTTP$' ./internal/bootstrap`，通过。用例覆盖个人月薪、更正原件、恢复、撤权及拒绝读取，运行后由用例回收数据库。这次浏览器和实库结果验证现行行为。219 的联合日志和升级处理待实施候选检验。[实库用例](../../internal/bootstrap/compensation_award_integration_test.go) · [219 登记](../governance/registry.json)

`make docs` 通过 205 项脚本测试及仓库结构检查，`git diff --check` 通过。另已核对两轮受评原稿的解包摘要、三份报告的接续关系及所引条款的锚点。
