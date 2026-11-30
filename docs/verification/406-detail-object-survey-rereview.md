# CHNHCM-406 全量详情对象调查计划整改复评

## 1 受评版本与结论

2026-11-30，Codex 在 `wt-dev-e` 对 406 第 1 至 4 节复评。工作树基线为 `35fc1ef59b1a07bc08fa5e9d07c272a8db6b5c43`，未提交的修订稿 SHA-256 为 `3a5be29e1f109a63ee0d5e5557c008f285feea26c7ddb00daa29bedbcca952c4`。**首次评审的四项问题均已修正，采纳调查计划。全量调查待启动。** [修订稿](../archive/plans/406-detail-object-survey.md) · [首次评审](406-detail-object-survey-review.md) · [首次受评原文](data/406-detail-object-survey-review/reviewed-plan.txt)

## 2 逐项复验

### 2.1 能否重算类型总数

从 4386 的岗位详情进入「查看补员安排」，前后页面指向同一岗位 ID。按修订稿登记，得到 1 类岗位、1 个单列的补员状态字段，逐日决定归在该字段下面。隔离合同用例以同一主工作关系和查询日 `2027-05-01` 读回 A-1 和续订的 A-2，两份合同各有身份，前后继相连。这一组登记为 1 类工作关系合同、2 份实例，入口登记在任职详情。仅对这两组样本重算，贡献的类型为岗位和工作关系合同，共 2 类。其他已发现候选需逐个归类或写明待判原因。[修订后的计数规则](../archive/plans/406-detail-object-survey.md#survey-scope) · [岗位样本](http://127.0.0.1:4386/settings/staffing/positions/4513768a-1ff7-461b-9c6b-10a9f3bf9cad) · [工作关系合同用例](../../internal/bootstrap/employment_contract_integration_test.go#L55)

### 2.2 能否按角色、环境和动作给出不同结论

在 4386 分别登录 `admin`、`reader`，读取薪酬菜单权限，再查询两项列表的第 1 页（每页 20 条）。每个角色的 `plans` 和 `gradeRates` 均为 `false`，薪酬计划和职级薪酬标准列表对两者均返回 `404 M09_UNAVAILABLE`。按修订稿填写薪标的结果如下。[分项证据规则](../archive/plans/406-detail-object-survey.md#capability-evidence) · [薪酬菜单权限](../../apps/web/src/app/App.tsx#L92)

| 薪标能力 | 角色与环境 | 合同预期及核实结果 |
| --- | --- | --- |
| 查看列表 | 4386，`admin` | 按薪标授权可见。此账号无相应权限，已核菜单权限和列表拒绝。 |
| 查看列表 | 4386，`reader` | 按薪标授权可见。此账号亦无相应权限，已独立核对相同的拒绝。 |
| 停用 | 隔离 PostgreSQL，获薪标维护授权的经办人 | 保存成功，`2027-09-30` 读回停用。 |
| 恢复 | 同一隔离用例的授权经办人 | 保存成功，`2027-10-01` 读回有效，金额沿用。 |

4386 上有权经办人的薪标办理体验列为待核，补核条件为可使用有相应权限的现场角色和样本。薪酬计划在此例中只核实了两个现场角色的访问范围。[薪标授权及启停用例](../../internal/bootstrap/compensation_grade_rate_integration_test.go#L156)

### 2.3 能否重放两次更正

以 4386 的 `admin` 在 1440×900 Chromium 实页依次打开修订稿的三个来源链接。三次均选中 `2026-12-17` 的同一条恢复记录 `278e70a2-83dd-477c-825f-d8df8ac16609`，页面「显示名称」依次为「連江縣1」「連江縣1」「連江縣」。另从变更日志取出两笔操作的前后来源，按同一记录 ID 逐条比对三个生效日的名称和修订。[三个来源及逐日读回值](../archive/plans/406-detail-object-survey.md#field-propagation)

- `2026-11-30 15:14:04`（北京时间），11 月 30 日记录直接更正，12 月 16 日记录随之更正。12 月 17 日记录仍保留先前修订 `c92e4184-3743-4456-989b-19074c891cd4`。
- `2026-11-30 15:14:17`（北京时间），12 月 17 日记录另行直接更正，修订变为 `047a79e8-c90e-41e6-99b9-a07cd690db8a`。11 月 30 日和 12 月 16 日保留第一次更正后的修订。

### 2.4 一个案例能支持怎样的优先级

用同一案例填写三个指标。一次名称纠错实际保存 2 次。此次就该问题核实了 1 类行政区划，尚无同类对象的完整比较范围。两笔变更日志能定位这个任务，但缺少指定观察期内所有同类纠错任务的总数，因此实际办理频率填「未知」。可据此提出减少重复更正的建议，优先级依据为已核的额外保存成本。更广的涉及面、日常频率和性能收益留待取得相应证据后判断。[涉及面、频率和单例成本的口径](../archive/plans/406-detail-object-survey.md#survey-priority)

## 3 环境及检查

- 现场只读核查使用 `m01-profile-f` 的 Web 4386、API 8386。实页入口资源为 `index-CuvvpLuP.js`，当次运行的服务端二进制 SHA-256 为 `047b2f9fd88abb666559a952e4156a6b10f824a59122372751218a7014ad5fd1`。现场证据按该构建标识保存，核查会话已退出。
- 在第 1 节的工作树基线上，以 `go test -count=1 -tags=integration` 重跑 `internal/bootstrap` 的 `TestCompensationEffectiveDateAndCurrentGrants` 和 `TestRelationshipContractsRenewAndCloseOnlyTheSelectedRelationship`，两项均通过。合同和薪标的写入均在各自的隔离 PostgreSQL 用例中完成。[薪标用例](../../internal/bootstrap/compensation_grade_rate_integration_test.go#L93) · [合同用例](../../internal/bootstrap/employment_contract_integration_test.go#L12)
- `make docs` 的 205 项测试及仓库文档检查通过，`git diff --check` 通过。已单独核对新增文档的仓内链接与行号、修订稿摘要，以及首次评审和原文快照的摘要。
