# CHNHCM-517 合并主线 133 项字段销项核对

## 1 主线实库

2026-12-07，F 在派工基线 `ae9611564536b5fbca74c1db4e90b21bb6295e68` 及 D 的 #102 合入后的 `4ad96c66828197ac1ca5d0f072424c094c533ba3` 分别新建一次性 PostgreSQL 18.6。两版的迁移、升级器和产品代码相同。每库初始均无 goose 账本，使用仓库锁定的镜像，在各自提交构建 `./cmd/upgrader`，运行 `upgrader -mode migrate` 两次。数据库只向本次任务提供 Unix 套接字，核后已回收。[派工单 #99](https://github.com/jacksonlee411/CHNHCM-P/issues/99) · [D 的分工合入](https://github.com/jacksonlee411/CHNHCM-P/pull/102)

| 主线 | 首次升级、同库重跑的正版本 | 两次 004 完整查询行数 | 同库重跑前后 |
| --- | --- | --- | --- |
| `ae961156` | 各 111 个，00001–00111 连续、全部已应用 | 0、0 | 账本的序号、版本、状态和记录时刻逐字节一致 |
| `4ad96c66` | 各 111 个，00001–00111 连续、全部已应用 | 0、0 | 同上。另用 133 个原全名连接系统目录，放宽到任意物理列类型，两次也均为 0 |

直接执行 004 的递归查询，覆盖普通表、分区表、物化视图，以及 JSON、JSONB 的域和数组。两次输出均仅含表头。保存的最终账本含版本 0 的初始化行，UTF-8 TSV 的 SHA-256 为 `cafa821240cb9ea6a9cdd4289126ee5d0bcecebc789e236a370398e7945c2d81`。[004 实库 SQL](004-jsonb-column-review.md#2-如何复查物理列) · [最终主线账本](data/517-document-columns/main-00111-ledger.tsv)

## 2 逐列证据

以 00087 后的 129 个物理列为分配集合。00085 至 00087 的差集还原两项早期证件，00087 至 00088 的增集还原两项 X03 计薪归属。三个集合互不重叠，并集与 517 第 3 节的 133 个全名相等。逐行核对迁移文件、实施 PR、主线包含的原受测提交及业务验收。另从各批实库导出取 20 对前后目录，每对按模式、表、列及类型求差。各对新增均为零，退出集合互不重叠，合计 133。F 的 00095、00100、00104 在同一交付前后合计退出 18 列，逐行另有原键核验。00110、00111 的后续兼容处理沿用相应行。[133 行对账 TSV](data/517-document-columns/main-00111-audit.tsv) · [原逐列清单](../archive/plans/517-jsonb-column-remediation.md#column-register)

TSV 每行保留分配来源、实施分支、原迁移、后续迁移、实施 PR、原受测提交和业务记录。两份目录路径相对本报告的 `data/`，业务记录相对本报告所在目录。复核任一行时，原名应出现在前一份目录，并从后一份退出。将共享同一对目录的行合并，其集合应等于该对目录的完整差集。归档清单第 3 节保留各列的确切修订、采用、历史和重送证据。

| 责任与已合入的实施 PR | 行数 | 复核的非空原件及业务结果 |
| --- | ---: | --- |
| 首批 F · #83 | 2 | 两套各 120 万证件行的合成旧库在释放读锁后完成升级及重跑。历史证件保留行序、修订和签发地的原采用，手工原文保留空引用。[证件旧库复验](517-m01-document-upgrade-retest.md) |
| A · #85 | 22＋2 | 逐名对齐 00092、00101、00106–00109 的前后目录。核税务评估及参缴、付款与成本原行、工资日历原修订、封存和逐份授权的原键。两项 `attribution` 单计，按原现权核回。[税费](037-statutory-original-columns.md) · [付款与成本](037-fulfillment-original-columns.md) · [工资与授权](037-payroll-access-original-columns.md) |
| B · #84、#92 | 19 | 法律实体用途的四份来源、九行成员和下游支付主体按原版核对。系列与职类每个原列均有非空旧值，逐名对应 18 个键、共 58 份列值。36 份旧、新 HTTP 响应一致，含原号重送和冲突。[用途与分类](145-field-migration.md) · [18 列按原键摘要](data/145-columns/original-classification-rows.json) |
| C · #88、#95 | 25 | 调薪五列按原分配版、成员顺序和回执对账。其余 20 列在已合入职级的主线上按 10、5、5 退出。原工资、奖金旧库分别核回 208、58 份原件，含授予后继和实际工资采用。[调薪](227-raise-relations.md) · [薪酬、待遇与奖金](227-pay-relations.md#8-职级与阶梯正式合入后的最终复验) |
| D · #90、#94 | 22 | 核编四列按原岗位和部门额度来源、分配成员及原回执查回。职级和阶梯十八列按版本读取原成员、排列、历史、草稿及重送结果，保留撤权后的读取限制。[额度](318-staffing-quota-columns.md#2-实库逐列对账) · [职级与阶梯](318-staffing-grade-columns.md#2-逐列业务事实) |
| E · #86、#91 | 22 | 三份占编规则来源的五行含共享修订。汇报层级核两份版本、两份事件和五份终态。职务与岗位十八列逐表核原行数和摘要，原职务、岗位提交中的英文名有后续兼容迁移。[规则](410-assignment-policy-columns.md) · [汇报关系](410-position-hierarchy-columns.md) · [职务岗位](410-job-position-columns.md) · [原键对账](data/410-job-position/row-comparison.tsv) |
| F · #87、#89 | 19 | 工时发布更正前后两份工资采用仍各自可读。人员、任职及录用十八列有 452 组原键及内容摘要。早期拟退役的 `personnel.source.verification` 在六份旧备份各有三份非空核验，已按原来源存为三个具名值。[工时原件](518-worktime-publication.md) · [人员、任职及录用](518-personnel-employment-offer.md#2-按原实例业务身份来源和修订对账) |

## 3 两种集成次序与归档

#95 的原附件记录了先职级后薪酬、先薪酬后职级的两份非空旧库。两侧各按原键保留 208 份原件，各有 6 份职级来源、6 项修订，来源与修订摘要分别相同。两库的阶梯行数均为零，阶梯成员及排列另有非空用例。合流产品在 30 份非空来源、28 种不同账本上连续升级两次。[顺序与逐原件摘要](data/227-compensation-relations/pay-grade-joined-checks.json) · [原批受测范围](227-pay-relations.md#8-职级与阶梯正式合入后的最终复验)

F 在 `ae961156` 的独立 Testcontainers 实跑以下命令。命中四个指定的发布顺序子例，以及非空阶梯成员和两份薪酬范围采用不同顺序的两个根用例。全部通过，耗时 97.536 秒。两次主线新装、原名求差和此项复验均首次通过。各域迁移的首败与修复保留在上表原记录中。

```sh
go test -tags=integration -count=1 -v -timeout=20m ./internal/bootstrap \
  -run '^(TestCompensationUpgradeFromReleasedLedgers|TestStaffing318OriginalLadderMembers|TestCompensationScopeRelationUpgradeAndOrder)$/^(released_grade_raise_before_pay_relations|released_pay_relations_before_grade|released_raise_quota_before_grade|released_grade_before_raise)$'
```

133 项销项证据齐备。004 的逐列授权清单为空，合并主线实存未授权列为零。各域既有固定环境、备份和历史样本按上表定稿记录追溯，本轮实测使用 F 的一次性库。字段准入、历史和合流责任的承接位置已逐条写入归档计划。[归档交接](../archive/plans/517-jsonb-column-remediation.md#42-主线销项与归档交接) · [现行字段规则](../architecture/004-repository-layout.md#jsonb)

## 4 归档核查

逐行比较移位前后第 3 节的 133 个列名、迁移及证据指向。跨文件链接随归档重定位，历史提交的文件清单仍保留原路径。按 014 重新生成文档目录，`make docs` 通过 227 项测试与仓库文档检查，`git diff --check` 通过。[归档规则](../governance/014-document-management.md#82-归档)
