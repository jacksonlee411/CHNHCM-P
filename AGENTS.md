# CHNHCM 工作约定

始终用中文沟通。本仓全新实施独立 China HCM 产品，采用模块化单体，Go 为唯一权威领域内核。保留 CubeBox 体验、业务及验证资产。

- [共享规则与对象差异](docs/governance/README.md)
- [各模块业务、页面与技术合同](docs/specs/README.md)
- [在办计划、验收记录与历史归档](docs/index.md)

## 开始工作

- **早期开发，尚未试点或上线。** 业务角色界定事实归属和权限。计划、评审和交付不得要求业务方确认、审核、会签或签收。试点资料、生产回执留待相应阶段，不列为当前待办或阻塞。
- 核对指令、cwd、分支、HEAD、工作区、stash、[登记表](docs/governance/registry.json)，保护改动及未跟踪文件。固定树按本机路径，禁切分支。同源通常只开一个 PR（含草稿）。标题末标源工作区，如 `主题(f)`。[005]
- 默认只查现行规范，按需查计划及最新交接。区分文档状态、执行进度和实测结果。旧摘要不能重开已结事项或证明当前实现完成。
- **保留用户验收环境**（Web/API/DB）。`wt-dev-d` 维护[统一入口](docs/verification/315-department-quota-allocation.md#6-统一验收环境-4486) 4486/8486/54486、[m03-manual-d](docs/guides/017-local-bu-development.md#31-m03职务页面的4380独立验收) 4380/8380/54370、`m03-grade-d` 4381/8381/54371、`m03-grade-g2-d` 4382/8382/54372。原 45300 及岗位、部门专项库停机保留。
- `wt-dev-f` 维护 [m01-profile-f](docs/verification/316-dates-and-original-adoption.md#4-固定验收与样本) 4386/8386/54376。4383、4388、[原私有仓 4390](docs/guides/017-local-bu-development.md#33-pr19合并后更新原4390)、公共仓 B 的 4490、4627 等也须保留。用户验收结束或下次更新时复查，禁止按自动测试结束回收。

## 页面与交互：实施前必读

- 页面任务先读[012共享体验与表单](docs/specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression)、[列表与详情](docs/specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-list)、[动作](docs/specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-actions)、[历史](docs/specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-history)及该对象合同；按日对象同时核对[121接入矩阵](docs/specs/m02/121-dated-object-admission-matrix.md)的适用要求。
- 对照参考页与共用实现，核对主题、顶栏、控制区、正文滚动、列表/详情、表单、日期、动作、来源、未保存保护和返回上下文。同名组件不足以证明继承，差异归对象合同。
- 显示所需获权字段，更正带原值、自动识别变化。可选修改不折叠、不加勾选或重复确认。辅助信息按需展开，内部机制不作常驻说明。后台维护须设计删除记录并留日志，除明确要求外不增依据、理由或附件。[维护规则](docs/adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)
- 现阶段以桌面浏览器为交付范围。普通页面在 1440×900 的 100% 视口对照同构建参考页，实测布局、滚动和键盘操作。受影响的关键流程另测原生 200%。手机窄屏适配仅在明确立项时验收。详见[共享验收规范](docs/specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)。
- 业务日期统一`YYYY-MM-DD`，记录时刻按北京时间显示`YYYY-MM-DD HH:mm:ss`并保留原始时刻；使用[026共享日期规范](docs/adr/026-date-display-and-input-format.md)。配置/主数据首次新建默认`1900-01-01`，允许显式修改；已有记录及后续维护不套用，见[202](docs/adr/202-master-data-default-effective-date.md)。

## 领域、数据与资产

- 金额、日期、状态转换、权限及业务不变量由Go判定；前端只负责布局、交互、输入辅助和API调用，不复制业务引擎或引入旧DemoState、transition。
- [上下文](docs/architecture/contexts.json)划域，跨域限公开合同/端口，组合根接线。领域不依赖存储、HTTP或别域聚合。X01仅共享小型值/协议，源域拥有事实与Outbox，消费者拥有采用与Inbox，X04/X05承载设施。M02不维护岗位层级、税费账户或授权决策。
- 同一事实一域负责，模型、存储、API和消息各一套。替换时默认撤下旧接口，例外见[025](docs/adr/025-greenfield-implementation-policy.md#single-current-implementation)。保留持久库、真实历史、不可变修订、准确来源、必要审计、原采用、幂等结果及原验证证据。仅明确可丢弃的数据可重建。
- JSONB未经逐列明确授权须改用[具名列或明细表](docs/architecture/004-repository-layout.md#jsonb)。SQL归表所属域，sqlc归域infra。goose全局补零，[领号](db/migrations/README.md)随实施授权。仅upgrader迁移，禁改已交付迁移，开发基线按025整理。
- 按日有效期与独立修订分开，DB用`daterange [start,end)`；区分`businessAt/sourceVersion/adoptedRef`并按当前权限读取，不用同日序号。范围、默认来源、访问权限分开，不用SetID/TableSet；合同见[120](docs/specs/m02/120-dated-maintenance-technical-contract.md)。
- 体验、业务、验证资产登记到[inventory.json](docs/assets/inventory.json)，保留来源及采用证据。构建/运行/测试必须自足，不依赖相邻仓、外部node_modules、源仓服务或软链接；离线来源不进入构建，许可见[NOTICE.txt](NOTICE.txt)。
- 客户应用、DB及附件独立，厂商平台不集中持有员工/工资明细。仓内（含忽略目录）禁存真实凭据、令牌、私钥或敏感数据。`.local/`仅存非敏感构建/检查输出。外部组织原件仅存仓外私有目录。[134 本地 PeopleSoft 验证授权](docs/guides/134-parallel-development-baseline.md)。

## 验证与交付

- 非平凡业务按合同设定独立预期，可用合成样本从正常菜单验证角色权限、前置、结果、异常、取消、更正和历史。标明模拟范围及未实现项。目录、mock 或健康接口不足以证明业务完成。
- 按[003](docs/adr/003-implementation-stages.md)和[137](docs/governance/137-actions-and-validation.md)在本地修复复验，候选稳定后推送。按影响实测浏览器并选跑 make 的 docs、boundaries、check、integration、smoke，交付前 `git diff --check`。远程 CI 按改动选测，DB/API 可按需自动全量，公共仓自动运行所需浏览器前置及分片。
- 记录基线、范围、首败、复验及未完成项。产品验证通过后由本树责任方[更新手工环境](docs/adr/003-implementation-stages.md#acceptance-environment-update)，交付前从用户原址复查交接。发布须用户授权。合并须最终 PR 的 quality、integration、browser 汇总成功，核实所选远程浏览器分片及获准复用的证据。禁止强推。
- 按[003资源规则](docs/adr/003-implementation-stages.md#development-environment-cleanup)和[017运行指南](docs/guides/017-local-bu-development.md#local-runtime-cleanup)回收自有可丢弃临时资源。持久环境 `local-down` 只停机留数据。保留运行须记录用途、责任和复查点。
- 本地开发账号为`admin`/`reader`，公开预设密码`admin1234567`；仅限本地开发。数据库随机凭据留仓外，不为登录读取数据库秘密；启动后报告实际profile和端口。

## 入口维护

- 根目录 Markdown 仅此一份，限 **8 KiB**。只列关键约束、任务入口和保护提示。批次进展归计划与验证记录。
- 长期规则归对应合同，此处引用。冲突须明确适用范围和替代关系，新文不自动覆盖旧约定。
- 新文档按[005]先登记，已用号不回收。分类、模板、稳定 ID、生命周期与证据遵循[014](docs/governance/014-document-management.md)。结构检查不能代替语义评审。
- 精简前原文、规则去向及暂存信息见[入口整理记录](docs/verification/005-agents-entry-simplification.md)。

[005]: docs/governance/005-branches-and-documents.md
