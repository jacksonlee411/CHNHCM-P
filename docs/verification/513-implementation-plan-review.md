# CHNHCM-513 生效日期与办理目标整改实施方案评审

2026-12-02，Codex 在 `wt-dev-f` 完成四轮方案评审。前三轮提出的问题已修订，第四轮按同一批次依赖、权限边界及原复现场景复核，通过十项发现的实施方案。产品状态为待实施，各项仍须取得候选构建的 HTTP、数据库与浏览器复验证据后才能关闭。[实施方案第 5 节](../archive/plans/513-effective-date-selection-remediation.md#delivery-design) · [登记表](../governance/registry.json)

## 1 受评版本与范围

调查基线为 `5bf12ac22d251072bc4debd80385fc444e4cc617`，其父提交 `f968a5b` 是所引修复前业务证据的产品版本。此次评审的变更为 513 计划第 2 节的工资旧书签定位条款、第 5 节的五批实施设计、逐项验收与登记。受评计划全文 SHA-256 为 `6c61b695c027c8bea365898dbbdecd573a91f8289096b79d691aee9ea44bd18b`。在提交中对计划文件运行 `sha256sum docs/plans/513-effective-date-selection-remediation.md` 可复核版本。[修复前实证与限制](513-date-selection-review-rounds.md) · [46 项逐对象记录](data/513-406-object-date-selection/review-rounds.csv)

## 2 评审问题及修订

| 轮次与受评稿 SHA-256 前 12 位 | 核查路径 | 发现、修订及结论 |
| --- | --- | --- |
| 一 · `137bb4fe0108` | 从工资原件返回已撤去核定、从已删配置记录打开日志，在同一统计日选部门总额。 | 退回修改。第三批工资原件返回依赖第四批才提供的重选接口。第三批改为提供现权节点，第四批只在同一接口增加旧日期解析。配置日志的加载、页签和内容区改由独立历史读取驱动。部门日期数组改为每项可带本部门总额 ID，明确同日进出维护及只有岗位变化时的结果。 |
| 二 · `5350d75b55c2` | 追到工资原件读取的前置请求、职务共用详情的空值分支，并对照 406 的逐项表。 | 退回修改。工资原件分支仍可能等待默认现行工资读成功。方案改为独立读取原件、校验所属任职，失败后保留重选或日志入口。六类职务与岗位须在访问默认行索引前处理空选中，并保护关联资料及行级动作。区分 25 项直接、10 项随父页和 11 项对照的复验路径。 |
| 三 · `21e2d877cd47` | 对照薪标与计划历史权限、Go 有效段算法及 211 的版本期限。 | 退回修改。将日志的读权写明为对象读权和历史读权的字段交集，补充仅普通读权和失去对象读权的预期。明确单版真实末日继续约束有效期间；查询日可以复用该期间，不能改写它。 |
| 四 · `6c61b695c027` | 按十项原复现场景从菜单走读到 Go，反查错误入口和另一条记录。逐项核对实施批次、公开接口、保留数据与候选测试。 | 通过。第三批能独立完成原件返回，第四批能区别同笔多修订与撤去后同日另办。日期查询、失效记录、损坏来源均有明确的结果与复验判据。此前退回项全部有对应条款，在本次方案范围内未发现新增问题。 |

工资选择沿用当前工资轴可见节点和任职边界，解析旧日期时使用同一任职的当前节点及不可变核定身份。普通核定、原件和回执各保留其现有读权及格式合同。复核时另推演了刚解析就撤去、失去历史权限、同日不同任职、独立标签误带另一任职原件，以及携带合法选中 ID 的残缺原件。[核定读取](../../internal/contexts/compensation/infra/postgres/award_timeline.go) · [原件与现权](../../internal/contexts/compensation/infra/postgres/award_read.go) · [既有格式合同](../../internal/bootstrap/compensation_awards.go) · [不可变修订](../../db/migrations/00063_assignment_base_pay.sql)

部门总额按日统计、按记录办理及整笔调编各有入口。岗位补员写事务已有的锁、预期版本、原状态及提交号提供最后一次校验。薪标和计划的历史读权及裁剪遵循现行投影；薪标的有效段由 Go 日期合同判定。六类职务和岗位的共有选行逻辑、七类组织的返回逻辑分别走读到页面及读模型。[部门分配](../../internal/contexts/staffing/application/allocation.go) · [岗位补员](../../internal/contexts/staffing/infra/postgres/replenishment.go) · [薪标读权](../../internal/contexts/compensation/infra/postgres/rate_read.go) · [计划读权](../../internal/contexts/compensation/infra/postgres/plan_projection.go) · [有效期间](../../internal/contexts/compensation/domain/timeline.go) · [职务选行](../../internal/contexts/staffing/application/reads.go) · [组织返回](../../apps/web/src/features/organization/DatedPages.tsx)

## 3 覆盖核对与交付边界

对照 406 原表及 513 附件，45 个类型键展开为 46 项，部门总额和岗位额度分别核对。十个发现编号均能在发现登记、实施批次、业务验收、回归落点与逐对象证据之间对应。另核对六条既有公开读取路径、两条拟增的公开读取路径、Go 定向命令中的两个用例名及所列浏览器文件。首次编号抽取将附件名 `513-406` 的前两位误计为发现编号，限定两位数字的完整编号后重核通过。[406 原表](data/406-detail-object-survey/objects.csv) · [对象判定](data/513-406-object-date-selection/review-rounds.csv) · [OpenAPI 基线](../../api/openapi.yaml) · [逐项验收与测试](../archive/plans/513-effective-date-selection-remediation.md#57-实施时增补的回归)

本次运行 `make docs`，217 项脚本测试通过，仓库文档检查通过。`python3 -B scripts/document_catalog.py --check` 与 `git diff --check` 均通过。方案规定的实库与 HTTP 用例、浏览器测试和固定环境验收由实施批次执行；之前的实写结果仅说明修复前的风险。两套固定环境的原库备份、成对更新及回读条件列于计划第 4、5 节。[实施进度与环境交接](../archive/plans/513-effective-date-selection-remediation.md#4-实施进度与交接)
