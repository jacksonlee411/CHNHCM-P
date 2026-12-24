# 项目规范导航

从本次要改的业务或页面查起。文档的适用范围、维护角色、审阅及替代关系可在[唯一登记表](registry.json)核对。

默认只检索[现行规范](catalog/standards/README.md)。可在该页按开发问题找到本篇仍适用的条款和已改由哪份规范规定的事项，也可在仓库根目录用 `rg -n -F -- '关键词' docs` 查正文。该命令使用登记表生成的搜索范围，显式指定 `-g '*.md'` 会扩大范围。待审文稿已单独采纳的条款可在现行接收规范的目录行找到。

| 要解决的问题 | 现行约定 | 对象、实现或查证入口 |
| --- | --- | --- |
| 谁从哪个菜单办理，需要什么条件，一次保存形成哪些业务事实 | [各模块业务与页面规格](../specs/README.md) · [领域与事实归属](../architecture/004-repository-layout.md) · [业务需求模板](../templates/business-requirements.md) | [入职权限与入口](../specs/m04/401-direct-hire-requirements.md#m04-br-001) · [任用依据、工作关系和首任职](../specs/m04/401-direct-hire-requirements.md#m04-br-002) · [人员登记及防重](../specs/m01/501-person-registration-requirements.md#m01-registration-examples) |
| 后台保存何时生效，怎样更正资料、删除误增记录并查回原件 | [管理员直接办理与生效日期](../adr/213-administrator-maintenance-and-effectivity.md#1-维护与生效) · [删除记录与变更日志](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) · [项目阶段](../adr/003-implementation-stages.md) | [行政区划逐条更正与误停删除](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md#m02-br-211) · [未来首次入职撤销及后继限制](../specs/m04/401-direct-hire-requirements.md#m04-br-007) · [薪酬计划和职级标准的办理规则](../specs/m09/211-compensation-configuration.md#m09-br-007) · [任职编号与再聘](../specs/m04/506-job-information-records.md#m04-br-009) |
| 业务对象用哪个中文名，组织在这次办理中承担什么角色 | [首选中文名与定义](../architecture/target/17-terminology-glossary.md) · [中文命名规则](015-terminology-naming.md) | [大陆用人单位、用工单位与付款主体](../adr/009-mainland-organization-terms.md#2-决定与用户任务) |
| 新增业务对象如何登记，谁核对跨对象差异，如何查办理进度 | [类型登记与变更评审](../architecture/316-object-and-configuration-models.md#business-object-register) · [目录与跨对象标准化分工](005-branches-and-documents.md#cross-object-standardization) | [产品类型登记](../../internal/bootstrap/objectcatalog/register.json) · [514 长期跟踪台账](514-cross-object-standardization.md) |
| 新数据用业务对象、配置项、规则版本还是固定枚举 | [业务对象与配置数据建模规范](../architecture/316-object-and-configuration-models.md#model-choice) · [轻量配置项最小合同](../architecture/316-object-and-configuration-models.md#item-contract) | [日期口径](../architecture/316-object-and-configuration-models.md#selection-date) · [接入样本与成本比较](../architecture/316-object-and-configuration-models.md#cost-and-acceptance) |
| 哪些属性单列，哪些建明细表，存量 JSONB 怎样整改 | [具名列、明细表与 JSONB 逐列授权](../architecture/004-repository-layout.md#jsonb) | [517 历史逐列清单](../archive/plans/517-jsonb-column-remediation.md#column-register) · [实库核对 SQL](../verification/004-jsonb-column-review.md#2-如何复查物理列) |
| 什么资料应当必填，什么时候需要增加办理步骤 | [事实登记、辅助资料与业务决定](../architecture/316-object-and-configuration-models.md#fact-and-decision) | [满编时补录已履职与拟调入的验收对照](../specs/m03/313-position-capacity-contract.md#m03-ac-129) |
| 同一笔人事办理中，哪些要求看到岗日，哪些要求看整个任期 | [规则适用日期和人群](../architecture/316-object-and-configuration-models.md#rule-date-basis) | [入职材料、任职政策与名额](../specs/m04/401-direct-hire-requirements.md#m04-br-005) |
| 业务日、记录时刻、历史修订和采用来源各指什么 | [日期显示与输入](../adr/026-date-display-and-input-format.md) · [主数据首次新建](../adr/202-master-data-default-effective-date.md) · [按日维护及准确来源](../specs/m02/120-dated-maintenance-technical-contract.md) | [普通维护与专项按日查询](../adr/123-current-maintenance-and-dated-query-boundary.md) · [同日人事办理](../specs/m04/506-job-information-records.md#m04-scn-018) |
| 谁能看、能改哪些字段，授权收窄后如何读取历史、控制导出 | [X03 身份权限与隐私](../architecture/target/modules/x03.md) · [035 受保护记录与数据范围方案](../architecture/035-hcm-protected-data-and-access-scope.md#protected-records) · [必要审计事实](../adr/128-authorization-evidence-removal.md#22-只记录有明确用途的事实) · [128 授权存证与关联跳转的替代范围](../adr/128-authorization-evidence-removal.md#authorization-evidence-replacement) · [历史访问](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-history-access) | [人员范围、用途和字段权](../specs/m01/503-person-registration-design.md#m01-registration-access) · [BU 选择与导出](../adr/114-bu-query-selection-and-export.md) |
| 列表、详情、表单的顶栏、控制区、字段和滚动区如何安排 | [012 共享体验](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [列表行、列与筛选准入](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-list-admission) · [部门树接入](../specs/m02/119-department-functional-design.md#department-tree-consumers) · [详情正文](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-detail-sections) · [对象表单](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-object-form) | [职务逐页对照](../specs/m03/308-job-foundation-contract.md#m03-page-inheritance) · [人员名录、详情与对象差异](../specs/m01/502-person-directory-interactions.md#m01-page-map) |
| 筛选何时生效，保存、取消、出错和从原件返回时如何操作 | [查询草稿与应用](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-query-state) · [动作与保存定位](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-actions) · [未保存保护](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-protection) · [历史](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-history) | [人员主兼岗入口与页签](../specs/m04/507-job-information-tab.md#job-tab-layout) · [从人员日志原件返回](../specs/m01/502-person-directory-interactions.md#m01-change-log) |
| 改一个控件，应接哪份共用实现，哪些页面需要一起复验 | [页面继承与业务差异的填法](../templates/dated-object-admission.md#page-inheritance) · [职务已采用的共用布局、交互及差异](../specs/m03/308-job-foundation-contract.md#m03-page-inheritance) | [主题](../../packages/ui/src/theme.ts) · [详情布局](../../packages/ui/src/components/ObjectDetail.tsx) · [共享离开保护](../../apps/web/src/shared/dated/useDraftExit.ts) |
| 人员主动切换页签、从原件后退，各应聚焦哪里 | [012 页签与面板](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-tabs) · [012 返回定位](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-link-return) · [502 人员页签与日志](../specs/m01/502-person-directory-interactions.md#m01-change-log) · [507 主岗与兼岗面板](../specs/m04/507-job-information-tab.md#job-tab-layout) | [通用面板 ObjectTabs](../../packages/ui/src/components/ObjectTabs.tsx) · [路由适配 PersonTabs](../../apps/web/src/features/personnel/PersonTabs.tsx) · [人员详情](../../apps/web/src/features/personnel/Detail.tsx) · [任职详情](../../apps/web/src/features/hire/AssignmentPage.tsx) · [焦点复验](../verification/012-desktop-page-acceptance.md#2-用例迁移与复验) |
| 调整领域、数据模型、接口、事件或迁移，应由谁实现 | [模块边界、公开端口与迁移](../architecture/004-repository-layout.md) · [上下文登记](../architecture/contexts.json) · [当前模型与历史保护](../adr/025-greenfield-implementation-policy.md) | [公开 API](../../api/openapi.yaml) · [入职事务及跨域采用](../specs/m04/403-hire-technical-contract.md) |
| 何时可以查阅互联网资料 | [全项目常设调研授权](005-branches-and-documents.md#internet-research) | [采用外部资料的记录要求](014-document-management.md#43-表述与引用) |
| 评审发现的问题是否值得解决，何时停下交人判定 | [独立评审和性能优化的例外](../adr/003-implementation-stages.md#independent-review-rounds) · [业务依据和 SOC 评估](../adr/003-implementation-stages.md#soc-review) · [等待人为判定](../adr/003-implementation-stages.md#review-stop) | [评审记录模板](../templates/verification.md) · [D 的授权及例外](005-branches-and-documents.md#standing-delegation) |
| 评审该看哪些反例、桌面视口、键盘、缩放或容量证据 | [阶段与完成口径](../adr/003-implementation-stages.md) · [桌面视口与原生缩放](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix) · [按影响选择验证](137-actions-and-validation.md) | [按日对象接入矩阵](../specs/m02/121-dated-object-admission-matrix.md) · [人员名录容量样本与阈值](../specs/m01/503-person-registration-design.md#m01-capacity) · [验证记录](../verification/README.md) |
| 如何准备业务样本、更新验收环境和交接运行资源 | [手工验收样本](../adr/003-implementation-stages.md#acceptance-sample-coverage) · [验收环境更新](../adr/003-implementation-stages.md#acceptance-environment-update) · [固定分支与交付](005-branches-and-documents.md) · [并行环境与数据范围](../guides/134-parallel-development-baseline.md) | [本地运行与收尾](../guides/017-local-bu-development.md#local-runtime-cleanup) |
| 规则写在哪里，怎样修订、引用证据和归档 | [分类与权威归属](014-document-management.md#2-分类目录与权威归属) · [新建与修订](014-document-management.md#81-新建及修订) · [归档条件](014-document-management.md#82-归档) · [三类资产](../assets/006-preservation-contract.md) | [文档模板](../templates/README.md) · [资产登记](../assets/inventory.json) · [来源资料](../reference/README.md) |

BU 与部门异常恢复可从[121 逐项映射](../specs/m02/121-dated-object-admission-matrix.md#21-用户反馈与异常恢复验收)定位 011 与 118 的定义。

<a id="personnel-acceptance-scenarios"></a>

**人员业务的验收场景**

| 办理范围 | 现行场景 |
| --- | --- |
| 人员档案与名录 | [登记与编号](../specs/m01/501-person-registration-requirements.md#m01-scn-001) · [个人资料与权限](../specs/m01/501-person-registration-requirements.md#m01-scn-002) · [一人三份任职的范围、选择与返回](../specs/m01/502-person-directory-interactions.md#m01-directory-scope-acceptance) |
| 入职和工作关系合同 | [直接与未来入职](../specs/m04/401-direct-hire-requirements.md#m04-scn-001) · [合同续订](../specs/m04/512-employment-contracts.md#m04-scn-004) · [录用转入职](../specs/m04/401-direct-hire-requirements.md#m04-scn-005) |
| 任职变动 | [兼岗与人员计数](../specs/m04/506-job-information-records.md#m04-scn-002) · [调动、离职与再聘](../specs/m04/506-job-information-records.md#m04-scn-003) · [同日动作与经理](../specs/m04/506-job-information-records.md#m04-scn-006) |

唯一企业的初始化与期间覆盖归 [120 企业约束](../specs/m02/120-dated-maintenance-technical-contract.md#enterprise-dated-contract)，固定验证库的历史导入与重建归 [017](../guides/017-local-bu-development.md#history-import-rebuild)。BU 与部门的容量复测见 [124 测量口径](../guides/124-dated-object-admission-and-capacity.md#bu-department-capacity-comparison)和[在办的 125](../plans/125-r6-capacity-remediation.md)，职务系列和职务见 [308 容量分组](../specs/m03/308-job-foundation-contract.md#job-capacity-matrix)。

按对象查条款可从[规格目录](../specs/README.md)进入。查某次交付的实际结果，可按用途或文档号查看该批的结论、限制及证据位置，再打开报告核对受测版本。[验收记录目录](catalog/README.md#catalog-evidence)

## 计划与文稿

[分类目录](catalog/README.md)提供计划、文稿与验收记录的入口。需要追溯某批次时，可直接打开相关记录，或用 `rg --no-ignore-dot -n -F -- '关键词' docs/verification docs/archive` 在验收和归档中查找。

| 入口 | 筛选方法 | 走查样本 |
| --- | --- | --- |
| 在办计划 | 取 `type=plan` 且 `execution_status=in_progress`。尚待启动的计划另查 `not_started` | [当前在办计划](catalog/README.md#catalog-in-progress) |
| 待审文稿 | 按文档 `status` 查 `draft` 或 `in_review`。计划另读 `execution_status` | [135 对象头接入方案](../archive/plans/135-real-head-product-integration.md) |
| 已关闭批次 | 按 `type=plan` 查执行 `completed` 或 `cancelled`，并读 `closure` 和 `archive` | [510 整改结果](../archive/plans/510-personnel-page-remediation.md#4-实施结果) · [首页历史入口](../index.md#验证与历史批次) |
| 原始验收 | 在验收记录目录按用途选择业务验收或问题复验，在对应编号下查本批结论。私有原件的位置和保管方见原记录 | [按用途查验收](catalog/README.md#catalog-evidence) · [510 的二十项实测](../verification/510-personnel-page-remediation-implementation.md#1-二十项问题的复验记录) |

例如，从仓库根目录可以直接列出在办计划及其两种状态和正文路径。

```sh
jq -r '.documents[] | select(.type == "plan" and .execution_status == "in_progress") | [.id, .status, .execution_status, .path] | @tsv' docs/governance/registry.json
```
