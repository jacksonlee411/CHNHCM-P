# CHNHCM-513 406 详情对象的日期与办理目标逐项复核

2026-12-02 在 `wt-dev-f` 提交 `f968a5bc45a852699346611cd65b358f543d090b` 复核 406 全表，新增三项待修发现。六类职务与岗位详情在「返回当前资料」和打开失效书签时都可能换到另一条生效记录。职级薪酬标准和薪酬计划在打开失效的变更日志书签时也会换条。三项均已用隔离数据复现，编号、修复责任及候选验收条件已登记。[513 修复计划](../archive/plans/513-effective-date-selection-remediation.md) · [46 项逐对象结果](data/513-406-object-date-selection/objects.csv)

## 1 范围与判定方法

406 的对象主表有 45 个数据行和 1 行表头，45 个类型键互异。其 628 项入口清单也有 45 项标为「计入类型」。原表把部门与岗位都归入 `quota`，前者维护部门总额及分配，后者维护岗位额度，两者分别核查后共 46 项。岗位补员沿用 406 的归属，记入 `position`。逐项表保留原键，只有 `quota` 出现两次。[406 对象主表](data/406-detail-object-survey/objects.csv) · [入口归类](data/406-detail-object-survey/entries.csv) · [406 原调查口径](406-detail-object-survey-results.md)

每项先确认日期描述哪一项业务事实，再沿页面和 Go 核对查日、历史原件往返、失效链接和草稿保存中适用于该对象的路径，追踪最终请求指向的对象、记录、修订或动作。对于人员明细、计划组成等嵌套资料，追到实际承担保存的父记录。46 行均列出对象合同、实现和本轮重跑的命名用例。[维护定位规则](../adr/123-current-maintenance-and-dated-query-boundary.md) · [对象模型](../architecture/316-object-and-configuration-models.md) · [按日对象接入矩阵](../specs/m02/121-dated-object-admission-matrix.md)

| 业务归属 | 核查项 | 直接命中 | 随父记录受影响 | 已查路径未见同类问题 |
| --- | ---: | ---: | ---: | ---: |
| M01 人员 | 9 | 0 | 0 | 9 |
| M02 组织 | 8 | 0 | 0 | 8 |
| M03 职务、岗位与编制 | 10 | 7 | 0 | 3 |
| M04 工作关系和任职 | 7 | 0 | 0 | 7 |
| M05 招聘录用 | 1 | 0 | 0 | 1 |
| M09 薪酬 | 4 | 3 | 1 | 0 |
| X02 适用范围 | 1 | 0 | 1 | 0 |
| X03 账号与授权 | 6 | 0 | 0 | 6 |
| **合计** | **46** | **10** | **2** | **34** |

10 项直接命中包含六类职务与岗位主数据、部门总额、职级薪酬标准、薪酬计划及个人基本工资。一个对象可涉及多项发现，同一共用实现只登记一次。初查 513-01、513-02 已确认任意查日可以换掉维护目标，513-03、513-04 分别涉及草稿动作及旧日期书签。此次 513-05 至 513-07 的共同点是显式记录身份在返回或失效时丢失；六类主数据的普通详情本身仍按时间轴选记录。[初查四项证据](513-effective-date-selection-assessment.md) · [按对象对应编号](data/513-406-object-date-selection/objects.csv)

## 2 三项新增发现

### 2.1 从历史原件返回会丢掉仍存在的生效记录 · 513-05

隔离环境中以管理员从「设置 → 职务配置」依次打开职类、职务系列、职务、职级、职级阶梯、岗位。每类各准备两条名称不同的记录，首条自 `2026-01-01` 生效，后条自 `2098-07-01` 生效。在详情点七月节点，从变更日志打开该次来源的七月原件，确认原件只读，再点「返回当前资料」和「更正记录」。六次均清除了来源和记录 ID，时间轴改选一月，更正表单显示一月原名。此时七月记录仍然存在，测试取消了该表单。[共用详情的原件返回](../../apps/web/src/features/staffing/Detail.tsx) · [返回当前来源须保留合法记录身份](../adr/123-current-maintenance-and-dated-query-boundary.md)

### 2.2 失效书签提示后仍可把更正保存到另一条记录 · 513-06

对同六类对象分别保留七月的普通详情书签，删除七月记录，再用原书签打开。Go 返回 `selectionMissing=true`，同时返回一月记录及 `CORRECT` 动作。页面提示「原定位记录已不在当前时间线，已显示当前可读记录。」管理员无需点选一月即可打开更正、修改名称并保存。六次请求的目标均为一月记录 ID，均返回 HTTP 200。再次按一月 ID 回读可见新名，按原来源与七月 ID 仍读到只读旧名。问题发生在获权的两条记录之间，提示本身没有保护办理目标。[Go 选择与动作](../../internal/contexts/staffing/application/reads.go) · [页面提示及操作](../../apps/web/src/features/staffing/Detail.tsx) · [更正命令取值](../../apps/web/src/features/staffing/Editor.tsx)

### 2.3 薪酬配置的失效日志书签会改写其他节点 · 513-07

管理员分别为同一职级薪标和同一薪酬计划建立一月、七月两条记录，日期同上。点选七月后分别保留「基本资料」和「变更日志」书签，后者带 `tab=history` 及同一个 `selectedRecordId`。删除七月，按其原 ID 请求普通详情得到 HTTP 404，基本资料书签显示错误及「重试」。打开日志书签时页面自动移除原 ID、显示默认记录的可办动作。直接点「更多操作 → 更正记录」，看到一月原值。两类更正请求均携带一月 ID，返回 HTTP 200。[薪标详情与日志](../../apps/web/src/features/compensation/RateDetail.tsx) · [计划详情与日志](../../apps/web/src/features/compensation/PlanDetail.tsx) · [薪酬配置合同](../specs/m09/212-compensation-configuration-pages.md)

薪标样本中，一月月薪上限从 15,000 元变成 15,555 元。计划样本中，一月名称被更正；再次用新样本在同一表单把一月津贴从 300 元改为 333 元，并把「企业通用」改为限定一个职级。按一月计划记录 ID 回读，名称、组成金额及范围成员均已改变。据此将 M09 的计划组成项、X02 的适用范围记为两项父记录影响。此次触发条件是失效的日志书签；原薪酬计划独立查日的交付记录仍可作为对照。[计划保存目标](../../apps/web/src/features/compensation/PlanEditor.tsx) · [组成项编辑](../../apps/web/src/features/compensation/PlanComponents.tsx) · [适用范围编辑](../../apps/web/src/features/compensation/PlanScope.tsx) · [计划按日查询交付记录](212-compensation-plan-timeline.md)

## 3 对照与证据边界

业务单元用相同的两条日期做了浏览器对照。从七月准确来源返回，地址保留七月记录 ID，更正仍带七月名称。传入不存在的记录 ID，Go 返回 `selectionMissing=true` 和空选中，页面要求重新选择，未显示更正入口。其余六类组织主数据共用该详情页，并分别核对了各自的读取实现。[组织详情](../../apps/web/src/features/organization/DatedPages.tsx) · [业务单元实库断言](../../internal/bootstrap/current_maintenance_integration_test.go) · [各对象的读取路径](data/513-406-object-date-selection/objects.csv)

部门总额和岗位额度得到不同结论。部门按指定日统计时命中另一总额起日可直接更正，已登记 513-02。岗位额度维护按具体额度记录选中，旧 ID 失效后由用户明确「查看默认记录」；正常的首次设额和统计下钻各有入口。岗位汇报的结构日选择整张关系图，保存上级调整另带子岗位、上级、生效日和图版本。规则行的日期用于筛选，写入带点选行及发布版本。[岗位额度详情](../../apps/web/src/features/staffing/QuotaDetail.tsx) · [岗位额度实库用例](../../internal/bootstrap/staffing315_quota_integration_test.go) · [调整上级](../../apps/web/src/features/staffing/Arrangement.tsx) · [规则行维护](../../apps/web/src/features/readiness/DatedRules.tsx)

人员资料的证件有效期、教育年月等归属具体明细行。工作关系合同的签订日和期限随合同保存，续订或处置按所选合同 ID 和版本办理。授权期限由服务端按时刻裁决，撤销对象由授予或委派 ID 指定。逐项表对这类业务日期记下实际保存目标和用例，便于后续按对象复查。[人员行提交](../../apps/web/src/features/personnel/profileDraft.ts) · [工作关系合同](../../apps/web/src/features/hire/RelationshipContracts.tsx) · [授予及委派](../../apps/web/src/features/access/GrantWorkspace.tsx)

## 4 执行结果与环境

在上述提交按 406 留下的准确用例名重跑 38 个 Go/PostgreSQL 集成用例，其中 `internal/bootstrap` 30 个、`tests/integration` 8 个，全部通过。另跑业务单元跨日及记录缺失、地址类型删除所选停用条、岗位额度三个实库对照，均通过。原 38 项的断言范围见 406 记录；本次结果、耗时和当前源码位置另表保存。新增的错误路径由第 2 节的专项浏览器操作证明。[本轮 41 项实库结果](data/513-406-object-date-selection/go-cases.csv) · [406 原用例的断言范围](data/406-detail-object-survey/checked-cases.csv)

以下命令按表中用例名在独立测试库重跑 41 项。

```bash
cases=$(python3 - <<'PY'
import csv
from pathlib import Path

path = Path('docs/verification/data/513-406-object-date-selection/go-cases.csv')
with path.open() as rows:
    print('|'.join(case['用例'] for case in csv.DictReader(rows)))
PY
)
go test -tags=integration -count=1 -timeout=60m -run "^(${cases})$" ./internal/bootstrap ./tests/integration
```

浏览器与业务 API 使用临时 profile `axis-406-c9h1juus` 的合成数据。两种职务与岗位场景覆盖六类，薪酬日志场景覆盖两类，另做业务单元对照、计划组成及范围实写复核。组成及范围的首次附加断言误用了写入字段 `choices` 检查读模型，改按读合同的 `members` 在新样本重跑后通过。原始非敏感运行输出保存在本机 `.local/513-406-review-C9h1JuUs/`。临时服务、容器、数据库卷及私有配置已回收，本轮未向 4386 或 4497 写入。产品代码与受测提交一致。[对象行为矩阵](data/513-406-object-date-selection/objects.csv) · [薪酬范围读模型](../../apps/web/src/features/compensation/plans.ts)

本报告记录修复前的行为。34 项的结论限于所列读写路径及测试，未逐项穷举所有角色和界面组合。实写仅使用获权管理员的合成记录，真实业务误改笔数未知。七项的整改和关闭以新候选构建的验收证据为准。[七项验收条件](../archive/plans/513-effective-date-selection-remediation.md#3-验收用例与关闭条件)
