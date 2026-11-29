# CHNHCM-213 业务规则、术语与办理入口复审

## 1 受评范围与基线

2026-11-29，Codex 在 `wt-dev-e@d474520538c1523835a1c1a97bb0fcf0cce98a3d` 上复审未提交的文档修订。范围为规范导航、业务需求模板、009、213，以及引用同一人员入口的 401、501、502、313。中文命名依据 015，大陆组织角色及事实归属依据 009，具体办理权限及结果以对象规格为准。[业务规则导航](../governance/README.md) · [业务需求模板](../templates/business-requirements.md) · [009 原交接记录](013-series-review-fixes.md) · [213 原阶段决定](213-administrator-maintenance-and-compensation.md) · [401 原交接记录](500-personnel-roadmap-closeout.md)

上述八份正文相对基线的差异摘要为 `b483a3b497011821a4d0323a89bed42d5e5186e096440818257495db560e776e`。在受评工作区可用下列命令复算。

```sh
git -c core.abbrev=40 diff --no-ext-diff --no-color d474520538c1523835a1c1a97bb0fcf0cce98a3d -- docs/adr docs/governance/README.md docs/specs docs/templates | sha256sum
```

## 2 首轮问题与场景复审

| 轮次及核对问题 | 发现、修订及复核依据 |
| --- | --- |
| 第一轮，从术语能否找到谁办、凭什么办、保存什么 | 009 有两处仍将 M04 专项写为待立项。现由 207 定位组织用途，401 定位实际经办人与任用依据，402 定位页面，403 定位工作关系、首任职和必要主选择的同笔提交。派遣时用人单位和接收方按各自身份与事实记录，付款职责另有 M14 目标设计。[组织与工作关系](../adr/009-mainland-organization-terms.md#3-工作关系与-entityid) · [直接入职依据](../specs/m04/401-direct-hire-requirements.md#m04-br-002) |
| 第一轮，按文字能否从正常菜单起办 | 401 及登记、调动规格仍写「人员 → 员工」。应用导航直接进入「人员」名录。从名录可登记人员，从本人详情可办理入职，已有任职的调动从「职务信息」办理。四处旧路径按对应任务订正。[应用菜单](../../apps/web/src/app/App.tsx) · [登记入口](../../apps/web/src/features/personnel/List.tsx) · [本人详情](../../apps/web/src/features/personnel/Detail.tsx) · [任职入口](../specs/m04/507-job-information-tab.md#job-tab-layout) |
| 第二轮，同一管理员保存后，哪些结果可查、哪天起采用 | 213 分别给出已有当日记录和只有未来首条时的结果。401 明确需要核对既有任用决定时，在同次提交中核对其适用性。真实的任用依据与客户当前授予经办人的权限各自核验。[阶段规则](../adr/213-administrator-maintenance-and-effectivity.md#1-维护与生效) · [人事依据](../specs/m04/401-direct-hire-requirements.md#m04-br-003) |
| 第二轮，资料抄错、日期录错、决定撤回分别怎么办 | 首稿「原资料误录」容易把日期错误也纳入同日更正。复审用业务单元改日和薪标更正两个反例限定措辞，再用未来首聘检验可撤时点、后继限制、旧依据和回执归属。未保存草稿直接放弃，实际离职另办离职。[业务单元改日](../specs/m02/011-m02-business-requirements.md#m02-br-017) · [薪标调整与误录](../specs/m09/211-compensation-configuration.md#m09-br-005) · [入职撤销](../specs/m04/401-direct-hire-requirements.md#m04-br-007) · [回执归属](../specs/m04/403-hire-technical-contract.md#hire-recovery) |

## 3 终轮验证

逐一解析导航、009、213、401 和模板中的 23 个指定入口。首遍核对只识别显式锚点，把 213 第 1 节的标题链接误报为缺失。改用目录生成器的章节解析后，23 个目标均可定位。对照基线核齐上述规范和四份菜单引用文档的原有显式锚点，并按登记表检索现行规格，旧的「人员 → 员工」路径已清除。[目录章节解析](../../scripts/document_catalog.py)

在一次性 PostgreSQL 18.6 上执行以下四项 Go 与 HTTP 集成回归，四项均通过。

```sh
go test -tags=integration -count=1 -timeout=8m -v -run '^(TestCurrentMaintenanceFutureRecordsAndMidnightSelection|TestEnterprise304FutureFirstAndClock|TestFirstHireAndPurposeProtection|TestFutureHireCancellationAfterWithdrawnPromotion)$' ./internal/bootstrap
```

| 输入 | 实际结果 |
| --- | --- |
| 已有业务单元提前更名，另建只有未来首条的对象 | 当天取原名，未来记录可查。只有未来首条时当日无适用事实。跨过北京时间生效日边界后取新值。企业首条改日后，新建业务单元选在企业首日前一天被拒，选在首日则成功。[业务单元跨日](../../internal/bootstrap/current_maintenance_integration_test.go) · [企业首条改日](../../internal/bootstrap/enterprise304_integration_test.go) |
| 已有人员档案，按职务办理 2027-04-01 首次入职 | 2027-03-31 在职与任职数均为 0，2027-04-01 各为 1。生效前撤销后，原定日期各为 0。重送初次提交可查回原结果，旧修订及原证件依据可按现权读取。[首次入职及授权保护](../../internal/bootstrap/first_hire_integration_test.go) |
| 未来首聘已有后继晋升 | 先撤首聘返回 409。合法撤去误录晋升后撤首聘成功，原入职日无该任职，按晋升原修订仍可查回当时的职级。[后继及原修订](../../internal/bootstrap/lifecycle_replay_integration_test.go) |

第一组 Chromium 140.0.7339.186 实测共 11 项通过，其中 5 项为企业前置，6 项为本次业务场景。经办人从「人员」打开本人详情，在 1440×900、1440×540 及原生 200% 下均可办成首聘、查阅原依据并撤销。只读者可查本人、无入职入口，直接请求入职候选返回 403。补证后放弃入职，独立保存的证件仍在，任职数为 0。从「办理记录」撤销未来首聘，原办理仍可查回。[首单、只读、取消及撤销用例](../../tests/e2e/first-hire.spec.ts)

首轮筛选另写了一个带乘号的「原笔更正 1440×900」，该用例的实际名称使用字母 `x`，未进入首组 11 项。固定构建补测时按真实名称选取，并同时选取另外两个使用这次菜单文案的办理入口。复现两组业务用例可运行下列命令。

```sh
make smoke SMOKE_ARGS="tests/e2e/first-hire.spec.ts --grep 'T03 首单入职与未来撤销 1440×(900|540)|T03 原生 200% 首单办理及撤销|T03 只读经办人|T03 原人补证后放弃入职|M04 办理记录中的未来首单撤销后原件仍占一行'"
python3 scripts/local-bu.py smoke --fixed-web -- tests/e2e/first-hire.spec.ts tests/e2e/personnel.spec.ts --grep 'M04 办理记录查询和原笔更正 1440x900|M04 按岗位调入并更正原岗 1440x900|仅填姓名登记后，在原档案补填和更换证件'
```

固定构建共 8 项通过，含同样的 5 项企业前置。3 项业务用例分别从「办理记录」更正原笔并查到两份修订、从所选任职办理调动并更正原岗，以及从「人员」登记后在原档补证。两组合计 9 项不同的业务用例。[查询、更正与岗位调动](../../tests/e2e/first-hire.spec.ts) · [人员登记与补证](../../tests/e2e/personnel.spec.ts)

| 临时 profile | Web / API / DB 端口 | 收尾 |
| --- | --- | --- |
| `smoke-e20ccc2c8125` | 48345 / 44713 / 46155 | 浏览器退出后按项目标签复查，容器、网络和卷均已回收，端口已释放 |
| `smoke-f3359c88de24` | 47621 / 46497 / 47327 | 固定构建复验结束后以相同方式确认回收 |

## 4 结论

本次文档复审通过。两处 M04 专项指引、四处旧人员菜单和保存、生效、更正、撤销之间的边界均有可定位的对象条款和核对结果。`make docs` 的 195 项测试、仓库资料检查、目录生成一致性及差异格式检查通过。产品实测覆盖表列的 M02、M04 和人员登记场景。009 的外部法律及 Oracle 资料仍以原报告的核对日期为准。[登记表](../governance/registry.json) · [原术语核对](009-m02-terminology.md)
