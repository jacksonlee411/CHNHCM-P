# CHNHCM-004 目录、领域及依赖

本文规定模块化单体的目录、依赖方向、跨域合同、数据库字段选型及迁移归属。技术选择见 [002](../adr/002-technology-stack.md)，文档登记见[登记表](../governance/registry.json)。

## 1 目标与上下文归属

17 个上下文及其领域责任见[上下文登记](contexts.json)。Personnel、Organization、Staffing、Recruiting、Compensation、Configuration 和 Access 已接入组合根。登记中的每个切片分别列出所属模块、实际入口和签收范围。Staffing 的 M03 已接入[岗位核编首批](../verification/313-quota-implementation.md)。M04 已接入按职务或按岗首聘、任职维护和人事事务办理记录，M05 已接入招聘录用及预留。M09 从 M03 采用职级，维护共享薪标及薪酬计划，并按 M04 的实际任期办理个人基本月薪核定。X02 持有计划的适用范围版本，M02 和 M03 分别提供法律实体、职务系列与职级的准确来源。[计划实施验证](../verification/210-compensation-i2.md) · [薪标实施验证](../verification/210-compensation-i1.md) · [个人定薪及原号查回](../verification/214-assignment-base-pay-implementation.md)

修改事实归属时，同步核对上下文登记、对象合同、目标图的节点和箭头，以及实际写表和消费端口。各入口及合成样本见[分阶段验收](../verification/500-job-information-delivery-review.md#stage-delivery-results)。

## 2 目录组织

```text
CHNHCM/
  apps/web/src/{app,features,locales}       React 页面与路由
  apps/vendor-console/                    厂商版本界面，预留
  packages/ui/                            主题、布局及展示组件
  packages/mui-x-data-grid/                Community原字节运行源码、官方同版声明及来源摘要（113）
  packages/api-client/                    OpenAPI 生成类型及请求客户端
  cmd/{server,worker,upgrader,vendor}/      server 与 upgrader 已执行；worker、vendor 预留
  internal/bootstrap/                     组合根、接线、HTTP
  internal/contexts/personnel/             M01 人员身份与个人资料
  internal/contexts/organization/          M02：public/domain/application/infra
  internal/contexts/staffing/              M03 岗位与核编、M04 任职及占编
  internal/contexts/recruiting/            M05 招聘录用、预留及交接
  internal/contexts/compensation/          M09 职级薪酬标准与计划组成
  internal/contexts/configuration/         X02 计划适用范围及政策版本
  internal/contexts/access/                X03 本地身份、会话与授权
  internal/foundation/                    X01 小型共享值与协议
  internal/platform/                      DB 设施、X04 调度、X05 适配
  internal/releasecontrol/                 厂商版本管理，预留
  api/                                    公开 API 契约
  db/{migrations,queries}/                 全局迁移、按域 SQL
  deploy/{compose,backup,upgrade}/         三种交付方式的后续实现
  docs/{architecture,adr,assets,reference,plans,specs,governance,verification,templates}/
  tests/{scenarios,fixtures,integration,e2e}/
  scripts/                                仓库及依赖检查
  .github/workflows/                      quality、integration、browser 工作流
  .local/                                 被忽略的构建/检查输出
```

预留目录使用职责说明保留，不提供虚假业务实现或“永远成功”的命令。当前不创建 26 个服务或 17 套空 CRUD。

文档分类与维护见 [014](../governance/014-document-management.md)。切片长期规格按 `docs/specs/<module>/` 组织，阶段计划留在 `docs/plans/`；`docs/guides/` 和 `docs/archive/` 有实际内容时再创建，不提前放置空指南或空归档。

## 3 分层与跨域合同

```mermaid
flowchart TB
  UI[apps/web + packages/ui] --> API[公开 API / bootstrap]
  API --> APP[上下文 application]
  APP --> DOM[本域 domain]
  APP --> PORT[本域端口]
  INFRA[本域 infra / pgx / sqlc] -.实现.-> PORT
  BOOT[bootstrap 组合根] -.注入.-> APP
  BOOT -.接线.-> INFRA
  INFRA --> PUB[上游 public 合同 / 下游翻译]
  DOM --> FND[foundation 小型值]
  INFRA --> DB[(客户独立 PostgreSQL)]
```

Go 根 internal 只能限制仓外导入；本仓另用 AST 检查禁止跨域内部包、领域依赖存储、public 暴露内部类型及 foundation 反向依赖。检查器从上下文登记表读取全部域名，以域名标识业务 schema。对每个域的 sqlc 查询源及 infra 中的 Go 字符串和 SQL 文件，检查显式跨域表引用。新增域先登记，新增 SQL 源目录缺少登记时检查失败。括号连接的首表同样校验归属。比较谓词中的限定列按表达式处理，允许本域查询使用表别名。生成的 sqlc 查询由源覆盖，动态拼接表名须追到执行点。迁移、组合根和测试取证各按其职责复核。事务与运行时授权通过真实 DB/API 验证。

共享文字值的唯一外部纯函数依赖为`internal/foundation/unicode.go → golang.org/x/text/unicode/norm`，版本由go.mod锁定；仅提供NFC和组合类别，不含I/O或适配器。检查器按文件及包精确许可，其他foundation文件、领域/public直接导入、存储/网络及反向依赖继续拒绝；对应正反例由边界测试覆盖。307/308首批接入后，固定Unicode 15.0名称字符准入与NFC组合为`foundation/name.go`纯文字配置，由Organization和Staffing两个真实消费者使用；生成表同属foundation，离线源仍由现有生成器固定摘要读取。是否必填、对象字段、错误码和历史处理仍归各域，M02包装保留原错误语义，见013第2.3节和308。

Staffing不导入或复制Organization的dated/submission聚合。两域分别持有按日决策、来源和提交终态。`platform/dbtx`只在infra将既有pgx事务绑定至context；公开企业下界和最早Staffing日期端口只收context和本域值，组合根接线，同一短事务内通过企业共享／排他锁互斥。该设施不拥有SQL表或业务判断，domain/public/application不能导入它。Staffing只读写staffing表，Organization只读写organization表，反向引用查询只能通过public端口。

前端`shared/dated/submission.ts`与`useDraftExit.ts`只承载提交身份互斥、响应归属与离开草稿保护，M02/M03各自提供请求、结果及业务页面，不从staffing导入organization控制器。

跨域引用使用稳定 ID、来源版本及公开 DTO。下游应用层声明办理所需的端口，基础设施适配器可直接使用上游的 public 接口并将结果转为本域值，由组合根接线。源域持有事实与 Outbox，消费域持有 Inbox 和采用。需要共同守卫的合同可通过公开应用端口共享短事务，各域只读写自己的聚合与表。

同一业务经多个域办理时，对象合同分别写明谁写原始事实、谁核验条件、谁保存采用。例如 M05 写招聘预留、释放及转换，M04 写任职及实际占编，M03 维护额度并从两者的来源计算岗位可用数。经录用入职时，各域在同一事务内提交，原录用、任职和回执均可定位。已接通的场景以登记表中的切片及验证范围为准。[岗位核编合同](../specs/m03/313-position-capacity-contract.md#5-正常入口与应用合同)

下游在事务中采用上游资料时，组合根注入公开端口，两端的基础设施适配器共用物理事务。人员新选住址目录项时，M02 核对经办人的当前目录读权，锁定业务日所用来源直至本笔事务结束。选国家时，M02 比对 M01 传入的预期来源版本。选行政区时，M02 返回含各级身份和来源版本的当日路径，M01 逐级比对经办人所选的地区及祖先，全部相符才保存采用。新选来源失效、撤权或上级换版时整笔拒绝。更正其他字段时沿用住址原采用。[目录公开端口](../../internal/contexts/organization/public/country.go) · [个人资料合同](../specs/m01/505-personal-profile-contract.md)

## 4 SQL 与迁移约束

sqlc 以全局 goose 迁移为唯一结构来源，按域查询输出到 `internal/contexts/<context>/infra/postgres/generated`。责任工作树在公共登记表领号，迁移补零并全局排序，由 upgrader 独占执行。开发提交或合并与正式对外交付分别判定。未对外交付的开发迁移可按 025 整理，已正式交付的迁移保留原文件。[公共领号](../../db/migrations/README.md) · [025 历史保护](../adr/025-greenfield-implementation-policy.md)

两个已交付分支曾用同一 00061 分别保存地址类型和基本月薪。合流时 upgrader 同时核对账本、实际表及保护约束，只对已识别的布局执行对应的前向迁移，保留原账本行、业务修订、采用和回执。[00061 合流](../../db/migrations/README.md#assignment-base-pay-convergence)

<a id="jsonb"></a>

### 4.1 持久字段用具名列或明细表

**除非用户明确授权到具体的 `schema.table.column`，所有域的持久字段一律使用具名列或明细表。** 主表、配置、草稿、修订、快照、审计、提交回执、Outbox、Inbox，以及持久化的查询投影和生成列都适用。

| 业务事实 | 存储要求 | 项目示例 |
| --- | --- | --- |
| 含义可定义的单值，包括可选、稀疏或随版本变化的属性 | 按含义命名并选择相应 SQL 类型，按对象合同设置可空性、值域、唯一性和域内引用约束。参与查询、计算、校验、授权或关联的值必须能独立定位。 | 薪资组修订的次月发薪日用整数列 `pay_day`，范围 1 至 31。 |
| 一对多、多对多、重复明细或须逐行引用的成员 | 建所属域的明细表，关联父记录或确切修订。按合同保留行身份、唯一性及有业务意义的顺序。整份保存的明细与父记录同事务写入。 | 付款指令的收款行用行 ID 定位，到账和退回按该行核对。 |
| 历史、原采用、审计或重送需还原当时结果 | 优先引用不可变修订。需独立留存的当时值用具名列，需重建的成员集合用关联明细，按原身份和当前读权查回。 | 工资日历按当时采用的薪资组修订取发薪日。 |

**JSONB 例外只限必须整体保存和读取、且本域无法预先定义内部字段的文档。** 例如外部系统提供可变结构的回执，合同要求保留其完整 JSON 语义。即使符合这个条件，也须先按下述办法取得逐列授权。来源、协议版本、接收时刻及所有参与办理的值仍按合同单列。需要核验原始字节或签名时，按原件合同保存原始字节，JSONB 无法保证逐字节还原。

**授权登记。** 在本节逐列记下所属对象、`schema.table.column`、允许的内容和读写用途、具名列或明细表不能满足该用途的原因、用户明确授权的可追溯依据，以及授权何时需复核或退出。只对所列字段和用途生效，禁止按模块、表名模式、字段名或整类技术表授权。新增同名列、复制到别表、扩大内容边界或用途，均须重新取得对应授权。实施任务、迁移领号、既有表结构和普通 PR 通过均不构成逐列授权。内部字段开始参与办理时，将其提取为具名列或明细。整体留存理由消失时，退出该列并在本节记录授权终止。

**当前有效的 JSONB 字段授权清单为空。**

**存量必须整改。** 新旧字段适用同一标准。凡无逐列明确授权的存量 JSON 或 JSONB 列，由表所属域在相应整改记录逐项写明完整列名、对象、整改去向和状态。已销项的同名列再次出现时，按当时有效授权复核并登记。原设计、已有数据、列为空、已投用或本次未改到该对象，均不能豁免。迁移切换前仅为原有办理和历史查回保留原读写，期间禁止加键、复制到新表或扩展用途。[首批 133 项的归档清单](../archive/plans/517-jsonb-column-remediation.md#column-register)

**逐列销项。** 实库须已改用具名列或明细表，能从不可变原修订准确还原的副本可退出。核对迁移前后的原值及空值语义、明细归属与顺序、原修订、来源、原采用和幂等回执。新装库须具备目标结构，受支持的存量库须完成前向升级验证。正常办理、历史查回和重试通过，且旧列与依赖它的读写均已退出，方可用迁移编号和验证证据销项。拟退役的空列还须覆盖应保留的历史来源，核实历史上确无须保留的值，或已逐项迁存。以后确有逐列授权的，单列授权依据和范围，另计例外。写入计划、冻结原用途、仅提供新列或仅在空库通过均不能销项。[历史保护](../adr/025-greenfield-implementation-policy.md#single-current-implementation) · [基线实库核对方法](../verification/004-jsonb-column-review.md)

**变更评审。** 对照对象合同、迁移前后的实际列清单及 Go/SQL 读写，逐项检查新增列、类型变更和旧列新增的键或用途。复制表、生成列和物化视图按实际持久化结果检查。缺少有效授权的设计须改为具名列或明细表。禁止用 `json`、`json[]`、`jsonb[]`、包装这些类型的 SQL 域、序列化到 `text` 或 `bytea`、通用键值表绕过本条。API 或事件的 JSON 编码、SQL 的临时 JSON 参数和查询时组装的 JSON 可按接口合同使用，写入持久存储时适用本条。[目录核对 SQL 与评审样本](../verification/004-jsonb-column-review.md)

## 5 资金与业务编排边界

M14 共同资金执行准入不变成跨所有领域的总资金账；税、社保和福利机构债务分别留在 M11/M12/M13。Journey 由 M20 持有，各源域命令和事实分别完成；技术任务完成不等于业务完成。

## 6 演进与验证

Repository maintainer 维护工程目录和依赖检查；上下文维护者在对应规格中落实公开合同、表所有权及事务设计。首个切片边界由 [007](007-m02-entry.md) 持有，013 的正文入口见[规格入口](../specs/README.md)。新增目录必须有实际职责，不能以空包代替合同或实现。

Go 导入方向运行 `make boundaries`，登记、链接及文档格式运行 `make docs`；业务、数据库和页面按实际变更范围验证，完成口径见 [003](../adr/003-implementation-stages.md)。本文规定检查职责，实际执行结果另记验证报告。

113更新：packages/mui-x-data-grid已承载固定Community8.29.3原字节运行TS/TSX，types条件指向同版官方声明；Vite使用原始源码，无Pro专用插件。运行图退出Pro及x-license，历史来源/许可证/清单保留在docs/reference。构建不依赖相邻仓库，纯build不读取本地profile；Go权威不变，实际结果见[111报告](../verification/111-community-t01-t02.md)。
