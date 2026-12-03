# CHNHCM-515 四项优先跨对象交互问题实施方案

2026-12-04，方案待评审，实施待启动。F 分支牵头约定页面行为和跨对象复验，所属模块维护者负责实施。四项沿用 514 的发现编号，以各自的用户结果独立验收。原调查记录实际受测的构建，本次在同步主线 `8b4da32` 后核过相关代码路径。实施时先在候选构建重现各自的场景，并登记真实读数。[长期跟踪台账](../governance/514-cross-object-standardization.md) · [逐轮实测](../verification/514-cross-object-standardization-rounds.md) · [登记表](../governance/registry.json)

## 1 办理顺序与分工

| 编号 | 为何先做 | 负责实施及协作 | 启动关系 |
| --- | --- | --- | --- |
| 01 | 一次 Esc 会丢失正在录入的金额。 | M09 维护计划表单，M01 提供联系方式参照 | 可独立实施、复验。 |
| 10 | 用姓名找录用会将候选人身份留在地址和历史。 | M05 维护录用查询的 Go 合同、授权及页面，M01 提供引用参照 | 先确定查询引用和旧地址处理，再接入录用界面。 |
| 12 | 历史导航后，输入框会把当前结果说成另一人的结果，零行时连已查的条件也会消失。 | M05 维护录用列表，M04 维护办理记录，M01 提供人员列表参照 | M04 可先做。M05 在 10 的读回合同确定后联调，两处均通过才关闭 12。 |
| 19 | 第 21 条实际存在，分页回跳使经办人无法稳定打开它。 | M09 维护薪酬配置列表，M03 提供职级参照 | 可与前三项并行，先记录哪次事件改变页码。 |

<a id="plan-01"></a>

## 2　01 薪酬计划组成项的退出保护

**预期。** 薪酬配置经办人从「设置 → 薪酬配置 → 薪酬计划 → 更多操作 → 更正记录」打开一条组成项。改值后按 Esc、点「取消」或使用对话框已有的其他关闭入口，应在丢失输入前给出「继续编辑」「放弃修改」。继续时保留本行的所有值，焦点回到行内原编辑处。放弃时只撤销这一行的未应用输入，回到触发它的行按钮。未改或已还原到打开时原值，直接退出。对照「人员 → 本人 → 个人资料 → 更正资料 → 联系方式」。[台账 01](../governance/514-cross-object-standardization.md#issue-01) · [第九轮实测](../verification/data/514-standardization-rounds/r9.json) · [共享动作](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-actions)

**改动。** 计划的行编辑器已有行草稿、初值及比较函数，整份表单也已接收行内变更状态。让行内各退出入口共用一次比较和确认。保留当前行与整份计划各自的放弃范围，避免一次 Esc 连续关闭两层。行内「确定」仍把值带回整份草稿，整份「保存」才写入业务记录。按钮用词另由 514 的 02 跟踪。[计划行编辑器](../../apps/web/src/features/compensation/PlanComponents.tsx) · [整份计划编辑器](../../apps/web/src/features/compensation/PlanEditor.tsx) · [联系方式参照](../../apps/web/src/features/personnel/ProfileSections.tsx) · [计划页面合同](../specs/m09/212-compensation-configuration-pages.md)

**验收。** 从原值 300.00 输入 451，按 Esc 再继续，值仍为 451。点取消并放弃本行，重开仍为 300.00，父表的其他改动仍在。再填 452.00 并确定，重开本行能读回 452.00，取消整份后恢复 300.00。另测新行、改回原值、连续按 Esc 和键盘归焦。行内切换计价方式已有单独确认，结束该确认后仍能回到同一行继续编辑。行内各步及取消整份的业务保存请求数应为零。另用合成计划正式保存一次，查回该金额和原修订。更新现有用例中「改值后点取消立即关闭」的断言，并重跑联系方式的继续与放弃。[计划浏览器用例](../../tests/e2e/compensation-plans210.spec.ts) · [个人资料合同](../specs/m01/505-personal-profile-contract.md)

<a id="plan-10"></a>

## 3　10 招聘录用查询中的姓名与地址

**预期。** 招聘经办人从「人员 → 招聘 → 招聘录用」用同一输入框按姓名或录用编号查找。两种输入都可刷新、打开录用、切换通知版本、返回原列表。地址和浏览器历史只携带不透明查询引用及必要的非敏感导航参数。已有的本人录用范围和逐笔读取权限继续生效。[台账 10](../governance/514-cross-object-standardization.md#issue-10) · [第一轮实测](../verification/data/514-standardization-rounds/r1.json) · [人员列表的查询引用](../specs/m01/502-person-directory-interactions.md) · [招聘录用合同](../architecture/target/modules/m05.md)

**接口与授权。** 现有录用列表请求支持 `person`，Web 在获权行中按录用编号或姓名做包含匹配。拟由 M05 增设 `POST /api/v1/recruiting/offers/queries`，在请求正文提交关键词，按现有会话和 CSRF 规则校验后返回随机引用。现有 `GET /api/v1/recruiting/offers` 增加可选 `ref`，保留原有无引用和按 `person` 读取的调用。关键词沿用人员查询的首尾去空白、Unicode NFC 规范化和 200 个字符上限，引用有效期为 30 分钟。清空输入恢复无引用列表。引用限定客户实例、主体和登录会话，每次读回重新检查录用权限、可见对象及可检索字段。Go 仅对获权的录用编号或候选人姓名执行同样的包含匹配，并随结果返回已应用关键词，零条也能读回。仅有招聘读取权的经办人应能完成查询。[录用 HTTP 入口](../../internal/bootstrap/recruiting.go) · [录用公开合同](../../internal/contexts/recruiting/public/offers.go) · [录用读取与逐笔可见性](../../internal/contexts/recruiting/infra/postgres/store.go) · [人员查询引用的签发与读回](../../internal/contexts/personnel/infra/postgres/read.go)

**界面与旧地址。** 提交新词后，只有引用建立成功才切换已应用查询。申请暂时失败时保留当前获权结果和新词，允许用同一输入重试。列表读回失败时用原引用重试，失效或失权时清除原条件及行，提供重新查询入口。详情、版本、创建页、返回地址和原行定位都传引用，列表返回状态的键也使用引用。对于带旧 `q` 的列表或详情，先用 `replace` 清理当前历史条目及嵌套的返回地址，再以请求正文换取引用，成功后恢复目标。对已存在的旧书签或历史项，在再次打开时清理该项。查询正文不进入后续链接、浏览器持久存储或通用请求日志。沿用现有获权结果的排序和分页。更新 OpenAPI 及生成的客户端类型，引用的签发、过期清理和读取归 M05，可复用现成的小型协议。[录用页与返回链接](../../apps/web/src/features/recruiting/Offers.tsx) · [公开 API](../../api/openapi.yaml)

**验收。** 用两名合成候选人分别按姓名片段、录用编号片段、无命中词和空条件操作。核对匹配行、当前人员范围、页码、选中行和返回焦点。检查新产生的地址、链接和浏览器历史，及同会话再次打开旧地址的过程。另测仅有招聘查询权的角色、另一主体、另一会话、另一实例、过期及读取权撤销，后五种情况使用原引用都不能读回关键词或旧行。接口覆盖超长、无效引用和缺少 CSRF 凭据，错误处理不会退回显示全部录用。[录用集成用例](../../internal/bootstrap/recruiting_offer_integration_test.go) · [录用经办浏览器入口](../../tests/e2e/first-hire.spec.ts)

<a id="plan-12"></a>

## 4　12 后退、前进和零结果时恢复已用条件

**预期。** 招聘经办人从招聘录用列表、人事经办人从「人员 → 人事事务 → 办理记录」分别提交合成条件甲、乙。后退后输入框、表格和当前引用都描述甲，前进后都描述乙，刷新或从原件返回同样恢复。零行时仍显示实际提交的条件和空结果提示。经办人在同一页面继续输入尚未提交的文字时保留草稿。[台账 12](../governance/514-cross-object-standardization.md#issue-12) · [第一轮实测](../verification/data/514-standardization-rounds/r1.json) · [查询状态](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-query-state) · [办理记录合同](../specs/m04/507-job-information-tab.md#personnel-action-register)

**改动。** 录用页当前仅在组件首次显示时用地址条件初始化输入框。M05 改为按当前导航及 10 的授权响应恢复已应用关键词。办理记录已有服务端关键词，零条的旧样本也有值。M04 核查路由变化、清空草稿及异步初始化的先后。两处在历史切换时以当前查询的获权响应恢复文本，区分「已提交」与「正在输入」。用导航条目、引用及当前请求识别迟到的响应，输入初始化与结果条数分开。用户在等待时新输入的草稿由本次编辑保留。清空查询后回到空条件，失效或失权时清除旧条件和旧行。[录用列表](../../apps/web/src/features/recruiting/Offers.tsx) · [办理记录列表](../../apps/web/src/features/hire/EmploymentRegister.tsx) · [人员列表对照](../../apps/web/src/features/hire/EmployeeDirectory.tsx) · [异步读取](../../apps/web/src/shared/useRead.ts)

**验收。** 两个入口各准备「甲有行、乙有行」「甲有行、乙零行」「甲乙均零行但词不同」三组。依次提交甲、乙，后退、前进、刷新，用页面值、当前授权响应和已知行身份三方核对。再从有行结果进详情返回，清空后后退，输入未提交的新词，并调换两次真实读取的响应到达顺序。旧响应到达后，当前行和新输入仍正确。换会话或撤去读取权后旧引用不能恢复。把 M05、M04 的证据分别登记，同一批同时重跑「人员」列表的历史导航。[原实测对照](../verification/data/514-standardization-rounds/r1.json) · [原件与返回](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-link-return)

<a id="plan-19"></a>

## 5　19 薪酬计划分页回跳

**预期。** 从「设置 → 薪酬配置 → 薪酬计划」查询 22 条记录，每页 20 条，单次翻页后应稳定显示第 21–22 条，直到经办人再次操作。打开第 21 条并返回时，原查询、页码和该行焦点都恢复。同一构建以「设置 → 职务配置 → 职级」做对照。[台账 19](../governance/514-cross-object-standardization.md#issue-19) · [第七轮实测](../verification/data/514-standardization-rounds/r7.json) · [共享列表](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-list)

**定位与改动。** 第七轮服务端第二页已返回第 21 条。先记录一次点击或按键后的路由页码、请求页、返回总数、控件分页回调与稳定首行，定位谁第二次写回首页。核对薪酬配置列表加载时传入的总数、下一页标志以及控件的受控页码。以已应用查询的路由页码为准，同一授权范围、筛选、排序和每页条数的翻页可沿用已知总数。加载中不凭暂时空行或未知总数改写页码。切换范围或失权时清理旧数值，只接受当前请求的结果。如果返回总数确实缩小导致越界，一次校正到最后有效页，零条停在第一页。新查询或改变每页条数从第一页开始，重试保留当前条件与页码。优先在薪酬配置列表修正已定位的原因，如需修改共享列表，再用其他调用者复核。[薪酬配置列表](../../apps/web/src/features/compensation/ConfigurationList.tsx) · [共享分页控件](../../packages/ui/src/components/Lists.tsx) · [同组件的职级薪酬标准](../../apps/web/src/features/compensation/RateList.tsx)

**验收。** 准备各 22 条可精确筛出的计划和职级，事先记下第 21、22 条身份。以鼠标、键盘各翻一次，等结果稳定后核对 URL 页码、范围「21–22 / 22」及两行身份，确认没有额外发出首页请求。从第 21 条分别用页面返回和浏览器后退，查条件、页码和焦点。再测每页 20 → 50 → 20、无匹配、第二页慢响应、重试及查询权限变化。由另一会话更正两条合成计划的名称，使原查询只剩 20 条，刷新后应只校正一次页码。复跑同组件的职级薪酬标准和参照职级。[计划列表](../../apps/web/src/features/compensation/PlanList.tsx) · [职级参照](../../apps/web/src/features/staffing/List.tsx) · [第七轮原始读数](../verification/data/514-standardization-rounds/r7.json)

## 6 实施交接与分项关闭

1. 每项开工先记录候选提交、真实菜单、角色、样本及原失败步骤。在 1440×900、100% 桌面浏览器走完整流程，关键操作另用浏览器原生 200% 复验，记录键盘焦点、可见结果和相应的真实 API 请求。涉及姓名、编号和金额的样本使用合成资料。[桌面与缩放约定](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) · [按日对象接入矩阵](../specs/m02/121-dated-object-admission-matrix.md)
2. M05 接口变更同步更新公开定义和生成类型，运行 `make generate` 并审阅产物，以 `make integration` 覆盖实际授权与引用。各项按改动运行 `make check` 和对应的 `make smoke` 浏览器用例，记录运行数、失败与复验。涉及共享控件时加入表中参照对象和直接调用者。[仓库验证入口](../../Makefile) · [验证责任](../governance/137-actions-and-validation.md)
3. F 按 514 原号收证。每项附修复提交、受测构建、原反例与对照对象结果，写明残余限制并逐项更新台账。某项只通过一个入口时仍列待复验。交付产品改动时由责任方按 003 更新固定验收环境，提供正常菜单和合成样本，临时实例按原归属回收。[台账维护规则](../governance/514-cross-object-standardization.md) · [验收环境与资源](../adr/003-implementation-stages.md#acceptance-environment-update)
