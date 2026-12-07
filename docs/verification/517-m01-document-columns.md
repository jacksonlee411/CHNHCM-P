# CHNHCM-517 首批 M01 身份证件具名列验证

## 1 受测版本与实库差集

2026-12-04 在固定树 `wt-dev-f` 开工，HEAD 为方案评审提交 `469e304290fed45d9a3d5987baa0ff6920f92e83`，工作区、未跟踪文件和 stash 均为空。受测产品提交为 `f347333409e56de8cee2a3c95cfbbc6d1dba9213`。迁移 `00087_personnel_document_columns` 由公共号簿分配，依赖 00085，领号提交为 `f9597ade`。验证使用本仓 upgrader 和 PostgreSQL 18.6。[迁移 SQL](../../db/migrations/00087_personnel_document_columns.sql) · [505 证件合同](../specs/m01/505-personal-profile-contract.md#profile-items-and-access)

两份清单均用 004 的递归系统目录 SQL 直接导出。下表按 schema、表名、列名、类型排序，TSV 无表头，以换行结尾。受支持旧库升级、新装和固定环境升级的最终逐列结果完全相同，均为普通基表上的 JSONB。[目录核对 SQL](004-jsonb-column-review.md#2-如何复查物理列)

| 实测结构 | 含相关列的 schema / 表 / 列 | 完整结果及 SHA-256 |
| --- | --- | --- |
| 评审基线新装 00085，83 个已应用正版本号 | 13 / 110 / 131 | [升级前 TSV](data/517-document-columns/before-00085.tsv) · `62b2a75a2eddf272390153e39e970a272ef5e10cb323778d1a0d604a27a8f833` |
| 受测产品 00087，84 个已应用正版本号 | 13 / 109 / 129 | [升级后 TSV](data/517-document-columns/after-00087.tsv) · `b571b6cdab9faac7ec488c97615aa26a60e6a5208ff55b6655239062faf1d0a0` |

| 退出的完整列名 | 00087 具名列 | 实测 |
| --- | --- | --- |
| <a id="document-attributes"></a>`personnel.document_payload.attributes` | `document_name`、`issuing_country`、`issuer` 为 text，`issue_date`、`expiry_date` 为 date | 证载姓名与档案姓名可不同，证号保留前导零。每版的缺日、有限期和明确长期均按原行重现。 |
| <a id="issuing-country-adoption"></a>`personnel.document_payload.issuing_country_adoption` | `issuing_country_id`、`issuing_country_source_version`、`issuing_country_record_id`、`issuing_country_revision` 为 uuid，`issuing_country_adoption_date` 为 date | 手工原文对应五个 NULL。目录采用保留原名和全部五项依据，撤权后原文及引用同时隐藏。 |

以上两列是 00085 到 00087 的全部差集，新增 JSON 类持久列为 0。原有类型、文本证号、长期、主要及当前占用标志沿用原列。两项已整改，其余 129 项待整改，逐列授权例外为 0。[517 逐列清单](../archive/plans/517-jsonb-column-remediation.md#column-register)

## 2 旧键、来源与可重试升级

施工前固定库最高为 00081，有 80 个已应用正版本号和 126 个 JSONB 列。28 条证件行分属 24 人、28 个档案来源，共有 24 个证件行与修订组合。28 个 `attributes` 都是空对象，28 个 `issuing_country_adoption` 都是 SQL NULL。签发日、到期日均缺键。

另用评审提交的服务在 00085 专用库通过人员登记和更正 API 写入合成档案。两版档案各有三条证件，三组行身份及证件修订分别由两版共用。主证有前导零、证载旧名、签发机关、闰日签发日、有限到期日及当时的目录采用。补充件一条为手工签发原文、截止未知，另一条明确长期。升级前逐键统计为证件姓名 2 行、国家原文 4 行、签发机关 2 行、签发日 4 行、到期日 2 行。两个日期字段分别缺键 2 行和 4 行，非空日期均为有效 YYYY-MM-DD。采用对象有 2 行，每行五键齐全，另外 4 行为 SQL NULL。

用受测 upgrader 原库升级，再执行一次。按实例、人员、档案版本和证件行 ID 排序，独立将具名列还原为旧字段，6 条整行与升级前逐条相同，含证件修订、顺序和占用。该组合成行升前、升后和原号重送后的 SHA-256 均为 `755cc3144d8d08d520f78b3e933b05e83cbbad8b8432dc51efb03aa992a88132`。升级前后的当前详情及确切历史来源响应相同，重送原登记和两次更正的三个提交号仍各自返回原回执。新装空库亦连续执行两次 upgrader。首轮造样本时，旧服务以 400 拒绝过短的合成居民身份证号，改为合同规定的 18 位后重新保存。

自动旧库用例另有两版、四行，含缺键和显式空文本。向两行注入未知键、非法闰日并去掉采用记录 ID，升级按字段各报 2 行，旧行、账本、表结构均保留。恢复输入后，在隔离库模拟只跳过共用修订的一条历史行，迁移对账报告来源、属性、采用各差 1 行并回滚。撤去模拟条件，再升级并重跑，全部来源、原值和空值相符。迁移只在独占表锁内核对并替换，诊断只列字段及数量。[旧库回归及失败注入](../../internal/bootstrap/personnel_document_columns_integration_test.go)

另从六行旧库备份还原一份副本，将日期分别置为空串和 JSON null，写入数组属性、JSON null 引用、大写 UUID、非法采用日及额外的 `parents` 键。upgrader 按相应字段各报 1 行，账本停在 00085，六行内容均与本次失败前相同。恢复原映射后，连续两次升级通过。

## 3 业务回归与检查

| 正常入口或规则 | 定向实测 |
| --- | --- |
| 人员登记、更正、历史与回执 | `TestPersonnelWholeProfile`、`TestPersonnelPrimaryDocumentLifecycle` 复验整份资料保存、主要证号冲突整笔回滚、原提交重送、异内容重送及按原来源查回。 |
| 签发地与字段权限 | `TestPersonnelDocumentCountryAdoption` 先录手工原文，再从目录选取。目录更名并更正档案姓名后，证件修订、原名和采用仍相同。撤去签发地读权后仍可读证件姓名，国家原文与引用均无返回。 |
| 入职取证 | `TestHireIdentityArchiveAndGuards`、`TestFirstHireAndPurposeProtection` 检查到岗日与签发日、缺到期日、明确长期、已有到期日以及用途撤权。入职原件记录的人员来源、证件行和修订仍能定位签发时采用的到期日。 |
| 日志及处置 | `TestPersonnelLogAuthorizedSourceDifferences`、`TestPersonnelRetentionAndFieldAccess` 覆盖获权历史差异、遮罩和处置。普通历史原件沿用 505 投影，只提供获权的原主要证件。 |
| 数据库准入及旧备份 | `TestT07ExactCurrentMigrationSetAdmission` 拒绝丢失具名列及账本缺 00087 的不符结构。另以仓外 00026 备份运行 `TestPersonnelPrimaryDocumentUpgrade`，保留 3 份原档、4 个编号、5 个来源和 5 笔回执。该可选用例首轮缺备份路径时跳过，指定备份后实跑通过。 |

设置 `CHNHCM_PERSONNEL_V26_DUMP` 指向仓外 00026 备份，实跑以下 10 项，全部通过。

```sh
go test -tags=integration -timeout=20m -count=1 -v \
  -run '^(TestPersonnelDocumentColumnsUpgrade|TestPersonnelWholeProfile|TestPersonnelDocumentCountryAdoption|TestPersonnelPrimaryDocumentLifecycle|TestHireIdentityArchiveAndGuards|TestFirstHireAndPurposeProtection|TestPersonnelRetentionAndFieldAccess|TestPersonnelLogAuthorizedSourceDifferences|TestPersonnelPrimaryDocumentUpgrade|TestT07ExactCurrentMigrationSetAdmission)$' \
  ./internal/bootstrap ./tests/integration
```

sqlc v1.31.1 重生成与受测提交一致。首次按在办状态运行 `make check` 时，文档目录仍把 517 列作待启动。按仓内生成器更新目录后，227 项 Python 测试、文档与边界、32 项 Node 测试、Go 测试与 vet、前端类型检查及 `git diff --check` 均通过。[资料读写](../../internal/contexts/personnel/infra/postgres/write.go#L245) · [签发地撤权用例](../../tests/integration/personnel_profile_test.go) · [入职原件断言](../../internal/bootstrap/first_hire_integration_test.go#L271)

实现候选另以 `make smoke` 实跑五项人员浏览器用例，覆盖从菜单补证及换证、桌面和原生 200% 弹框、受限字段与遮罩、目录与手工原文、更正可见机关。五项企业前置用例与五项目标用例共 10/10 通过。此轮后加强了迁移对缺行的核对。最终提交的数据库、API 和固定原址另行实测。

## 4 固定验收环境

`m01-profile-f` 保留 Web 4386、API 8386、数据库 54376。更新前在仓外保存原构建、固定构建清单和全库备份，实际还原到独立数据库。固定库此前停在 00081，本次常规升级一并应用评审基线已有的 00083–00085。这三步带入 517 已登记的 5 个 M09 列，固定库实测变动为 126 加 5 再减 2，最终完整清单与 00087 新装库一致。

固定原库与还原库按 22 张业务表核对了 577 行，含 25 人、32 个档案来源、33 笔人员回执、28 行证件、50 笔人事办理及 230 行授权修订。还原库两次升级、固定原库更新后补样本前，逐表行数和内容摘要均与备份相同。原构建与备份留在仓外私有目录 `~/.local/state/chnhcm-517-f-6LMDnoWI`，备份 SHA-256 为 `8a1227dcb105a4c28053b374c56e7a1a740356d212d5bf78019627e442300330`。

在原址用人员登记及更正入口新增一份合成档案「证件迁移核对样员」。登记时填写档案姓名。第一次更正录入有限期护照和手工签发地补充件，第二次更正把补充件的未知截止改为明确长期。两版共 4 行，护照沿用同一修订，手工补充件留下两份修订。用同一组提交号再送一次，各自命中原回执。补样后按原档身份复核，原 577 行内容仍相符。[固定样本个人资料](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33) · [首次保存证件的档案原件](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33?source=1e0d2568-da43-4652-910e-d25e33d7dd64)

经办人 `admin` 和只读者 `reader` 分别从 4386「人员 → 人员」搜索打开样本。两人能查看证载姓名、中国目录原名、手工地名和日期。经办人可单项展开含前导零的完整证号，只读者看到固定遮罩。两角色均复查了此前的人员书签、原证件所在的档案来源和当前详情，升级前后相应响应一致。经办人另以既有 316 提交号查回原人员与准确来源。[原有 316 样本](http://127.0.0.1:4386/personnel/employees/23afa41d-9c14-485a-8bfa-127c7ffac945)

固定构建清单对应受测提交，共 2,246 份产品源码。核对了运行中的 API 二进制、upgrader 及从 4386 实际返回的全部 5 份 Web 文件，清单 SHA-256 为 `60e06b20125a196fc9ecb084a1d50461494cf5fb773069ed5cf4aae5b1c785bf`。专用验证数据库容器及卷、浏览器临时 profile 和测试库凭据已回收。本树继续维护 4386 / 8386 / 54376，验收结束或下次更新时复查。
