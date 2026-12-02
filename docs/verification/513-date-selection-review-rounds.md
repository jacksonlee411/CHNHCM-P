# CHNHCM-513 生效日期与办理目标多轮评审

2026-12-02 复核 `wt-dev-f` 的 `f968a5bc45a852699346611cd65b358f543d090b`。前两轮新增 513-08、513-09、513-10，并补全 513-06 的历史读取分支。第三、第四轮分别从实际保存、准确来源及返回路径反查，新增独立问题均为零。计划累计十项待修。[当前计划与验收](../archive/plans/513-effective-date-selection-remediation.md) · [46 项逐对象结果](data/513-406-object-date-selection/review-rounds.csv)

## 1 范围与轮次

沿用 406 的 45 个类型键，把同一 `quota` 下的部门总额、岗位额度分开核查。此次将“同一对象的一条记录”和“该记录的某次修订”分别验证。复制地址还需区别原标签中的返回上下文与新标签仅能取得的地址参数。附件逐项区分浏览器实办、共用实现核对、父页影响及既有实库证据。[406 原始清单](data/406-detail-object-survey/objects.csv) · [前轮报告及当时结论](513-406-object-date-selection.md)

| 轮次 | 检查方法 | 结果 |
| --- | --- | --- |
| 第一轮 | 反查前轮两个对照。让当前存续的七月组织记录配上更早来源，另将工资核定原件按试算页生成的地址格式在新标签打开。分别核对返回后更正的记录和表单原值。 | 新增 513-08、513-09。 |
| 第二轮 | 按 46 项逐一追踪来源、记录及动作。从职务旧版缺少所选记录开始，检查真实原件链接在来源值留空、核定与修订缺一时是否会取得现行可办数据。 | 新增 513-10。职级旧来源还会将另一条资料显示为所选原件，扩充 513-06。 |
| 第三轮 | 换新样本实写组织和个人工资，按两笔 ID 分别回读。对照真实删除回执、同日重新建档、任职更正保留后续调动、工资原件及当前授权。 | 两次实写确认误改目标。其余行为可由对象合同或已登记发现解释，新增零项。 |
| 第四轮 | 用同一有效来源比对单值和前置空值的重复来源。分别检查原件复制与原标签返回、查询者打开准确原件、岗位结构节点下钻及缺少修订的人事日志链接，再对照修复计划逐项核对。 | 复现 513-10 的重复参数及结构下钻分支。有效原件只读及获权返回对照通过，新增零项。 |

按当前累计口径，25 项直接涉及已登记问题，10 项随父页或父记录受影响，11 项在所查路径未见同类问题。10 项包括七类人员明细、工作关系合同、薪酬计划组成项和适用范围。举例而言，合同仍要求明确选择自己的 ID 和版本，但残缺的任职历史链接会重新展示当前合同办理入口。此计数表示对象影响范围，实际误写和仅能打开表单的证据在下文分别列明。[本轮明细与证据层次](data/513-406-object-date-selection/review-rounds.csv) · [任职下合同办理](../../apps/web/src/features/hire/RelationshipContracts.tsx)

## 2 新增及扩充的发现

### 2.1 仍存续的组织记录在历史读取失败后被换掉 · 513-08

管理员建业务单元一月、七月两条生效记录，日期分别为 `2026-01-01` 和 `2098-07-01`。始终指定七月记录 ID。第一组同时指定建立七月以前的一月来源，API 返回 HTTP 200、缺失标记和空选中。第二组指定无法读取的来源，API 返回 HTTP 404。两组点「返回当前资料」都同时清除来源和七月 ID，更正表单带出一月名称。第二组实际保存后按两个 ID 分别回读，一月已改名，七月仍为原名。七月在当前来源一直可读。[组织详情的读取、返回及错误入口](../../apps/web/src/features/organization/DatedPages.tsx) · [返回保留合法记录身份](../adr/123-current-maintenance-and-dated-query-boundary.md)

企业、业务单元、部门、国家／地区、行政区划、企业地点、法律实体采用同一个返回函数。本次实写对象为业务单元。合法旧来源能提供七月选中记录时，前轮已验证可以正确返回。已成功删除后从删除回执打开被删原件的正常办理也单独复验通过。[首轮业务单元对照](513-406-object-date-selection.md#3-对照与证据边界) · [删除回执场景](../../tests/e2e/delete.spec.ts)

### 2.2 复制有效工资原件后返回另一笔核定 · 513-09

同一任职有 `2026-11-30` 月薪 12,000 元、`2027-01-01` 月薪 13,000 元两笔有效核定。管理员按试算明细「查看核定原件」生成的地址格式，在新标签打开一月的 `tab=pay&award=…&awardRevision=…`，准确原件显示 13,000 元。点「返回工资核定」后，办理入口却是十一月。更正表单带出 12,000 元。填写更正缘由后实际保存 12,100 元，POST 的核定 ID 是十一月；两笔分别回读为 12,100 元和 13,000 元。该路径全程没有旧 `payDay`，原件及选中核定均未撤去。[试算原件链接](../../apps/web/src/features/payroll/TrialFacts.tsx) · [工资原件返回](../../apps/web/src/features/compensation/BasePayPanel.tsx) · [核定命令](../../apps/web/src/features/compensation/BasePayEditor.tsx)

另以仓内试算用例从原标签打开真实试算结果、查看原件并返回，现有返回上下文可恢复试算。修复验收须覆盖原标签、复制地址、另有明确返回核定、原核定已撤去四种情况。[试算与撤权浏览器用例](../../tests/e2e/payroll223.spec.ts) · [工资业务合同](../specs/m09/215-assignment-base-pay.md)

### 2.3 残缺的历史来源会进入当前办理 · 513-10

下表使用隔离环境中的获权管理员。测试主动清空来源值或去掉原件的一项标识，用于检验损坏书签。正常生成的完整原件链接另作对照。此问题影响历史与现行模式的选择；测试账号原本具有所见的办理权限。

| 入口与输入 | 实际结果 |
| --- | --- |
| 职级的 `sourceVersion=`，保留七月记录 ID | 页面可打开七月现行更正。另用同一合法来源对比，单独携带它时是只读原件，在它前面再加一个空的同名参数就显示现行办理。组织共享页遇到同样的重复参数会报错。 |
| 人员档案 `source=`，任职 `sourceVersion=` | 人员档案提供「更正资料」，任职提供「新增记录」。七类人员明细经过父档案的现行表单办理，任职下的合同按当前关系及权限显示。 |
| 法律实体用途、任职与占编规则 `ruleVersion=` | 两个入口读当前规则版本并显示「新增」。完整历史发布版本的规则行有独立只读处理。 |
| 部门总额、岗位额度、岗位汇报结构 `sourceVersion=` | 部门详情可「调整编制」，岗位额度可「调编」。岗位结构节点链接未携带历史结构版本，下钻后可发起「调整上级」。 |
| 招聘录用、职级薪标或薪酬计划的 `sourceVersion=` | 已发出的录用通知可「登记接受」。两类薪酬配置的日志页显示现行「更多操作」入口。 |
| 工资原件仅保留 `award` 或仅保留 `awardRevision` | 两次均忽略剩余的原件条件，显示十一月工资的更正入口。完整原件仍准确显示一月的历史金额。 |

六类职务与岗位复用已实测的职级详情。人事办理明细也根据来源及采用修订的值判断历史模式；本轮样本能读到当前办理，实际可写动作取决于具体办理。只带 `logAction` 的人员变更日志地址显示该任职的日志，没有展示伪造的具体原件。规则、录用等样本核实到获权操作入口，未逐一产生业务写入。[职务详情](../../apps/web/src/features/staffing/Detail.tsx) · [任职详情](../../apps/web/src/features/hire/AssignmentPage.tsx) · [人事办理明细](../../apps/web/src/features/hire/RegisterActionPage.tsx) · [规则版本](../../apps/web/src/features/readiness/DatedRules.tsx) · [录用历史](../../apps/web/src/features/recruiting/Offers.tsx)

### 2.4 准确旧来源中缺少记录时会显示另一条历史资料 · 513-06 补充

同一职级用真实的一月来源和当前仍存续的七月记录 ID 读取。Go 返回 `readOnly=true`、`selectionMissing=true`，但选中数据是一月记录，页面标题也显示一月名称。此时没有写动作，误导发生在核对历史证据时。与前轮失效现行书签共用同一段 Go 选行逻辑，已在 513-06 中增加历史空选中和页面不得冒示其他行的验收条件。[Go 共用选行](../../internal/contexts/staffing/application/reads.go) · [513 验收条件](../archive/plans/513-effective-date-selection-remediation.md#3-验收用例与关闭条件)

## 3 对照、首败及收尾

本轮重新运行八项 PostgreSQL/Go 用例，全部通过。覆盖职务日志现权与被删原件、薪酬版本覆盖和空档删除回执、任职办理修订对比、较早任职更正保留后续调动、跨午夜保留办理日、旧停用记录删除、晋升按实有职级及同日来源办理。各用例均以 `-tags=integration -count=1` 在 `./internal/bootstrap` 运行，准确名称见下面的重跑命令。前轮的 41 项实库结果另有清单。[前轮实库结果](data/513-406-object-date-selection/go-cases.csv)

```bash
go test -tags=integration -count=1 -timeout=20m ./internal/bootstrap \
  -run '^(TestStaffing308LogCurrentGrantsAndDeletedOriginal|TestCompensation408VersionCoverage|TestCompensation408DeleteReceiptAcrossGap|TestAssignmentChangeLogComparesIssuedRevisions|TestEarlierAssignmentEditRetainsRealLaterTransfer|TestCurrentMaintenanceKeepsDateWhenRequestCrossesMidnight|TestStaffing408LegacyStopDeletion|TestAssignmentPromotionUsesActualGradeAndOneDailySource)$'
```

五个仓内浏览器用例通过。覆盖未知组织详情条件显式返回、正常删除中段与同日新建身份、查询者从历史结构查岗位准确原件、无日志列举权的读者从复制链接查职务原件，以及月薪试算的原号查回、原件返回与撤权。它们与新增风险的专项复现分别计证。[组织详情](../../tests/e2e/bu.spec.ts) · [删除与同日新身份](../../tests/e2e/delete.spec.ts) · [结构原件](../../tests/e2e/staffing312-hierarchy.spec.ts) · [职务原件](../../tests/e2e/compensation214.spec.ts) · [试算原件](../../tests/e2e/payroll223.spec.ts)

岗位与录用专项首跑把部门名称当作路由 ID，改用真实部门 ID 后整组通过。工资专项首次实写只填了业务原因，Go 以 HTTP 422 要求另填更正缘由；补齐后在新样本上成功保存并回读。写入只发生在临时 profile `rounds-513-f4d1b3673`，Web 48033、API 48385、DB 46433。专项脚本和运行输出在本机 `.local/513-rounds-review/`。临时服务、网络、卷和私有配置已回收。

这四轮评审针对同一产品提交和表中列出的入口。查询者对照用例不能替代各对象的全角色组合测试，真实数据的误办笔数未知。最后两轮没有新增独立问题，十项发现的关闭仍须逐项取得整改后的证据。[实施顺序与关闭条件](../archive/plans/513-effective-date-selection-remediation.md)
