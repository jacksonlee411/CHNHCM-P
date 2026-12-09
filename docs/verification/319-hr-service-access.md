# CHNHCM-319 按 HR 服务范围授予与收回职责

## 1 实测范围

2026-12-09，ThinkPad P53 的 F 在隔离 PostgreSQL 18.6 按管理角色开户、发布职责、委派、授予和撤回，再以获权或失权的账号办理。基线为 `3a5475b0dc85bc8ea42c2ad8b65ec041bb332995`，另含本次 X03 实现、00117 和相应用例。下列上层和子范围是注入本次事务的合成目录。M04 关系、任期及其服务归属同为合成测试输入。X03 的认证会话、授予、修订、回执、权限判断及事务等待均在实库执行。[实施原单](https://github.com/jacksonlee411/CHNHCM-P/issues/128) · [X03 合同](../specs/x03/028-local-account-and-authorization.md#hr-service-access)

## 2 授权实库记录

北京时间 08:30:00 开始，08:31:02 完成三个 Go 实库用例。主岗直接归华东，兼岗归上海。持有上海子范围管理委派的账号只能在授予候选中看到上海一项，两种上层查询均为零。过长的代理被拒，失效的目录修订要求重选。[实库用例](../../internal/bootstrap/hr_service_access_integration_test.go)

| 办理 | 原件与结果 |
| --- | --- |
| 仅华东、含子范围及直授上海 | 华东 `06311d53-282f-4fd9-a096-70cf96d19fc5`，上海 `649af576-f6ec-45de-a346-dbe06ea5eaf0`。仅本范围的授予 `8c88877a-b969-47ec-95e1-f5d11375982c` 只可办理主岗。含子范围的核对人可办两岗。直授上海 `9e2268f8-ebd8-4cf3-a88f-e3f9a5fcdf84` 只可办兼岗，相同提交重送返回同一授予。 |
| 代理到期及目录职责 | 华东代理在事务开始时可办主岗，到期后提交前复核返回 403，同人的上海本职仍有效。仅有目录查询权时维护返回 403，单独授予维护后可办，撤回后仍能查询。 |
| 首次、移交与提前结束 | 仅有目标指派权而缺原对象登记权时拒绝。补齐后可首次指派。已有转出权而缺真实接收方权限时，移交及提前结束均拒绝。补齐真实转入方后移交通过，明确没有接收方的提前结束可提交授权判定。 |
| 汇总、按报告日和收回 | 只授上海汇总时，名单、原件、导出、下载均拒绝。按旧日查询还需持有该日涵盖上海的按报告日职责。撤回汇总后，同一旧报告日的汇总拒绝。 |
| 撤回与保存竞争 | 上海委派 `01ab4e41-2280-4f6a-ac72-a69406f5300e` 的撤回先排入锁队列，旧表单保存随后等待。释放锁后撤回成功，保存 `a4a42b89-b10d-495a-b02d-e4d654af6a8e` 返回 403。保有权的安全管理员查回原授予及目录原值，按被拒提交号核对新增授予修订、成功事件及回执均为零。 |
| 存量升级 | 00114 升至 00117 后再次迁移并重送旧账号初始化。222 份旧授予及其原修订、策略、命令和回执逐笔一致，旧账号自动新增目录权和服务范围选择均为零。原工资组授予的升级回归也通过。[工资原授予回归](../../internal/bootstrap/payroll_group_settlement_upgrade_integration_test.go) |

## 3 正常菜单的目录授权

北京时间 08:31:11–08:36:32，临时 profile `smoke-f319-0831` 在 Web 47135、API 48553、PostgreSQL 45965 运行。管理员从「设置 → 安全管理 → 角色」建立包含目录查询、维护和目录资料读写的角色，再从「授权」给指定经办人授予本职。撤回前取消，焦点返回原按钮；随后通过键盘撤回，列表与按原号重读均显示已撤销。两个视口共用正式页面和真库。[浏览器用例](../../tests/e2e/access-management.spec.ts)

| 视口 | 实际经办人及授予 |
| --- | --- |
| 1440×900，100% | 主体 `e526c39b-4253-401c-8b6e-c4c8dde200e5`，授予 `bc764bf7-a855-4a91-819f-afc6846b8f60`。 |
| 同一桌面窗口，原生 200% | 主体 `b0426b34-7594-493e-a412-c84c3b54c5c9`，授予 `a8acdf5b-ad3f-427c-bb8f-86f014f28593`。 |

五个前置及两项授权走查合计七项通过。临时容器、网络、卷和私有配置已回收。

## 4 三种范围及草稿恢复

08:45:07–08:50:36 在隔离 profile `smoke-f319-picker-b` 用安全管理正式页面、API 和数据库走查三种选择。M02 目录由测试适配器提供总部、华东和上海合成记录，编译时采用 A 的公开接口。每种选择均从获管账号开始，取消后重新选择、保存、按授予号核对原目录和修订，最后撤回上海一份。

| 视口 | 仅华东 | 华东含子范围 | 直授上海后撤回 |
| --- | --- | --- | --- |
| 100% | `e139aa38-532b-47fd-bed1-aa041c08fd43` | `75878bd5-71b9-47be-9fa1-6a38b204ac16` | `b0e5befd-81bf-470e-896e-5f7c3a3a8e9a` |
| 原生 200% | `ad2fa1a3-28fa-477c-83d6-b2f44109b8a6` | `b910b408-ebba-49a7-845c-c0b9e77730e5` | `e1369a60-505f-47a2-b237-faae908c3412` |

首轮选择器脚本使用临时独立文件，浏览器测试清单未收录，未执行用例。改从安全管理既有测试入口选择后，两种视口均通过。08:53:47–08:58:56 另用 `smoke-f319-config` 在选角色后、尚未选范围时，从另一请求更正同一角色。100% 的业务授予 `7dc508cb-d534-4146-af1b-c2cec841ba39` 与原生 200% 的管理委派 `20376abd-957f-43ff-b725-926795f9f6fa` 均以新配置成功提交。委派保留原获管归属与授予事项。两套临时环境已回收。[原单时段与结果](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536490733)

## 5 评审与实库复验

<a id="x03-319-review-rounds"></a>

### 5.1 四轮实施独评

F 的 `wt-dev-f` 主会话编写 X03 实现和用例，负责每轮整改及 P53 实库、浏览器复验。四轮评审者均为该会话的独立代理 `x03_review`。该代理未参与编写或整改，以 `main@e21faf35` 为基线，每轮在表列提交上重新评审，并逐项复核 F 的修订。下表据原会话的四份结论登记。评审者 `x03_review` 已逐轮核对本次补录，并确认首轮四个原场景均在第二轮关闭，第三轮的草稿问题在第四轮关闭。[D 的补录请求](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536559840) · [003 独评规则](../adr/003-implementation-stages.md#independent-review-rounds)

| 轮次与受评版本 | 首次发现 | 评审者的复核落点 | 连续无重大轮数 |
| --- | --- | --- | --- |
| 1 · [5998368c](https://github.com/jacksonlee411/CHNHCM-P/commit/5998368c2ef2a715d4180f49d79c9eeedc1f520a) | 重大 3 项。先排角色换类再发长期授予会扩大范围，空快照可拼用无交集的发布与汇总权，正常移交与更正缺少独立职责。普通 1 项。角色被更正后草稿反复使用旧配置。 | 在 `ce8acdaa` 复核跨期发放和管理上限、快照同范围判权、已登记范围间的独立更正权及草稿重选。更正日期涉及未登记的边界转入第 2 轮。[跨期授予](https://github.com/jacksonlee411/CHNHCM-P/blob/ce8acdaaf02f8f98d31aaf1e3026268bdce54543/internal/contexts/access/infra/postgres/hr_service.go#L83) · [快照交集](https://github.com/jacksonlee411/CHNHCM-P/blob/ce8acdaaf02f8f98d31aaf1e3026268bdce54543/internal/contexts/access/application/hr_service.go#L60) · [独立更正权](https://github.com/jacksonlee411/CHNHCM-P/blob/ce8acdaaf02f8f98d31aaf1e3026268bdce54543/internal/contexts/access/public/hr_service.go#L211) · [草稿换配置](https://github.com/jacksonlee411/CHNHCM-P/blob/ce8acdaaf02f8f98d31aaf1e3026268bdce54543/apps/web/src/features/access/SecurityManagement.tsx#L851) | 0 |
| 2 · [ce8acdaa](https://github.com/jacksonlee411/CHNHCM-P/commit/ce8acdaaf02f8f98d31aaf1e3026268bdce54543) | 重大 1 项。改错首条归属的日期时，明确未登记的一端导致更正被拒。普通 2 项。先发限期授予再排换类会误拒；所引范围或字段策略停用后仍能保留失效选择。 | 在 `d3c31889` 复核更正日期的双向判权、换类零时与到期时刻的半开期间，以及候选被拒后重新核角色、范围和字段策略。已选委派直接保存的情形转入第 3 轮。[更正端点](https://github.com/jacksonlee411/CHNHCM-P/blob/d3c318899e38c10c9c048957b59ddb4fb8cd09ba/internal/contexts/access/public/hr_service.go#L211) · [换类期间](https://github.com/jacksonlee411/CHNHCM-P/blob/d3c318899e38c10c9c048957b59ddb4fb8cd09ba/internal/contexts/access/infra/postgres/role_dates.go#L102) · [三项策略](https://github.com/jacksonlee411/CHNHCM-P/blob/d3c318899e38c10c9c048957b59ddb4fb8cd09ba/apps/web/src/features/access/management.ts#L124) | 0 |
| 3 · [d3c31889](https://github.com/jacksonlee411/CHNHCM-P/commit/d3c318899e38c10c9c048957b59ddb4fb8cd09ba) | 重大 0 项、普通 1 项。委派已选范围后直接保存，关联策略被另一管理员停用，403 会关闭整份草稿。 | 在 `bff9a7ab` 复核保存被拒和重读权限，确认保留账号、归属、期限及委派事项，清除失效选择。经办人确已失权时关闭草稿。[保存拒绝](https://github.com/jacksonlee411/CHNHCM-P/blob/bff9a7ab10ff6896716478c6424fd18d5d4bb884/apps/web/src/features/access/SecurityManagement.tsx#L726) · [重新核权](https://github.com/jacksonlee411/CHNHCM-P/blob/bff9a7ab10ff6896716478c6424fd18d5d4bb884/apps/web/src/features/access/SecurityManagement.tsx#L839) | 1 |
| 4 · [bff9a7ab](https://github.com/jacksonlee411/CHNHCM-P/commit/bff9a7ab10ff6896716478c6424fd18d5d4bb884) | 重大 0 项、普通 0 项。 | 整审核对三种范围、委派上限、到期零时、归属更正、报告日及未登记任期、空快照、撤回后保存和迁移留存。复核授予、委派两种保存回调；三个 X03 Go 测试包、集成用例编译及差异空白检查通过。四轮实施独评达到 003 的退出条件。[候选与用例](https://github.com/jacksonlee411/CHNHCM-P/commit/bff9a7ab10ff6896716478c6424fd18d5d4bb884) · [两种排期与原授权读回](https://github.com/jacksonlee411/CHNHCM-P/blob/bff9a7ab10ff6896716478c6424fd18d5d4bb884/internal/bootstrap/hr_service_access_integration_test.go#L286) | 2 |

### 5.2 F 的实库与浏览器复验

修订 `ce8acdaa` 后，08:52:10–08:53:45 三个实库回归通过。覆盖跨期代理的拒绝、恰在零时到期的授予与委派、单有移交权时更正被拒，以及补齐更正权和双方权限后更正成功。撤回先提交的拒绝请求 `4ab149d0-ad19-486c-a0cb-0ab527ee5408` 没有新增成功事件、授予修订或回执。[整改交接](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536451338)

第二场使用 `c456edc3`。09:30:00–09:32:07 在隔离 PostgreSQL 完成五个实库回归。M02 目录和 M04 的前后归属为合成输入，X03 授权、期限和原回执均按真实事务检查。[补验排期](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536559840) · [用例](../../internal/bootstrap/hr_service_access_integration_test.go)

| 边界 | 预期和实收 |
| --- | --- |
| 更正首条归属生效日 | 只授普通移交时返回 403。取得原对象更正权 `ebaed830-58b2-44c7-8db0-5e9102c29a21` 后，原来属于上海的日期改回未登记时核上海移出权，原来未登记的日期提前归上海时核目标指派权。两者通过。缺目标指派权或收回实际接收权时返回 403。 |
| 角色在北京时间 2026-12-11 00:00:00 换类 | 先排角色后授予、先授予后排角色均按相同边界办理。恰在零时到期的代理和管理委派成功。代理多覆盖一秒、委派无到期，或更正角色日期使范围与已有授予重叠，均被拒。随后将生效日移至到期后、删除后继记录均成功。 |
| 按原号重开 | 代理 `9adf44f4-f8cd-4fab-960b-55c063b28c12`、委派 `9865aa6e-5a34-4246-8f3a-8a85e14b4116` 均保留原上海目录与到期时刻。管理员按原请求读回成功回执 `b3c13a45-6dc3-4378-b725-f7e7438799ac` 和 `7ab4df7a-88aa-4264-9a5c-3fd7bd46367f`，与提交响应一致。被拒的重叠更正 `dc9bbfa6-ea12-4c61-ba93-23d6dc42d2ce` 成功回执为零，按号查询返回 404。 |

09:30:00–09:34:43 的两项浏览器首测在准备停用策略时返回 400。测试发出的 `version.disable` 缺少已有策略名称，两种视口均未进入草稿恢复步骤。已按正式页面的请求补齐名称。[首测记录](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7537206719)

09:37:50–09:42:28 以同一产品候选、合成目录和新的隔离库复验，三项通过。在 100% 下，已选代理直接保存被拒 403，表单保留代理来源及原到期时刻，重选有效角色与范围后按原操作成功，授予号 `52481698-5659-4412-8b80-fda78c015593`。另从候选弹窗复核 403 后换选角色，授予号 `53b2b059-2617-4c1c-8493-54756fe3478a`。原生 200% 下，管理委派直接保存被拒 403 后保留获管归属和已选「业务授权」，重选后成功，委派号 `3a8ab16c-f41b-4157-8fa9-ea6849f073d4`。09:42:28 回收临时容器、卷、网络并释放 P53。[实收及释放回执](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7537355120)

## 6 同组业务原件

09:17:56，F 以该专用环境的开发管理员从 E 的 `hr319-e`（Web 4519）业务 API 核回林禾主岗 `3241c82b-2058-453d-961f-598bb6cd6a1c`、兼岗 `73bb3d55-2009-4e91-94a9-13afe58ccf90`，以及同部门周川的主岗 `6b6eb1d6-f1fd-4839-8cc3-4ed2fa787b7a`。均从 2026-12-01 起。林禾主岗可按原号查回「319-E-联验首合同」`bab153be-e9ea-4b6c-80f7-223ca5625073`。4519 保留这组登记服务归属前的样本。[E 的原号](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7536741106) · [F 的原址读回](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536873839)

E 在另一隔离库组合 #131 的 M04 与 F 的 `d3c31889`，使用真实关系与任期、合成目录复验。旧中心按旧日期和原合同号被拒，只有兼岗权也不能读关系合同。关系 `6aba2fdb-08ad-45c8-9bea-a791996b94f5` 的任期 `b0b2f860-363e-455c-9219-2e76ea6fcc44` 按首笔修订 `7dadfeb7-0d74-4d8d-9b22-2ad72cc9ae68` 并发移交，只有一笔成功。仅有普通移交权时更正被拒；补齐更正权与接收权后只增一份更正修订。[E 的实库与浏览器记录](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7536973151)

C 在 4380 复核的 2027 年二月工资行属于任期 `894cb7f0-72e1-4ff0-8bd6-7ff31085d7c3`，月薪 5,000.00 元按 10/20 天得到 2,500.00 元。C 已选林禾兼岗作 319 两期工资样本。待 A 交总部、华东和上海的正式目录与报告快照、E 在共享样本登记移交、C 交同一兼岗的工资原件后，F 从正常入口核对移交和撤权前后可见性，产品验证通过后复查固定 4386。[A 的目录与报告原单](https://github.com/jacksonlee411/CHNHCM-P/issues/124) · [C 选用的同一任期](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7537033858) · [4380 原工资行](223-basic-pay-trial.md)

### 5.2 指定制度来源的补项方案

D 核定指定计划、薪标、职级的职责后，F 主会话负责 §10 合同及整改，独立代理 `x03_review` 对照同一基线 `2991f8cc` 逐轮重新评审。受评号为工作区 §10 所在文件的 Git blob。原有服务范围的实施评审另见上表。[D 的本次范围](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7539796986) · [指定原件合同](../specs/x03/028-local-account-and-authorization.md#10-指定薪酬制度原件的查阅)

| 轮次与受评对象 | 首次发现及复核 | 连续无重大 |
| --- | --- | --- |
| 一，`33fcc531` | 重大 2、普通 2。六字段须同时约束同一任期和制度日的候选、直达及保存，角色排期不得换掉原授对象。独立按日详情另核生效日，管理目录须含无 BASIC 的计划和未来首段。评审者逐项复核 `4cead103`、`69a12bec`、`7d4258f8` 并关闭。 | 0 |
| 二，`7d4258f8` | 重大 0、普通 1。六字段用例只适用于四月月薪；年定额须按其 amount 权取数。评审者复核 `9e20bff1` 后关闭。 | 1 |
| 三，`9e20bff1` | 重大 0、普通 0。整审核对逐笔读权、先排再授与先授再排、角色委派、当前与历史字段交集、重叠企业授权及三域分工，方案通过。 | 2 |
