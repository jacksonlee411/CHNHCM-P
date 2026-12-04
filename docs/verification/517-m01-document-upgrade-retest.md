# CHNHCM-517 身份证件升级时限与旧备份复验

## 1 受测范围与基线

2026-12-04 开工时，固定树 `wt-dev-f` 的 HEAD 为 `478d0bfd42089c3c685c6bf92aee58f0ee16e39b`，工作区和 stash 均为空。以下实测使用 `c69cff7649053bea80a00cf95da89a15b9717e5c` 的正式 upgrader 和 PostgreSQL 18.6，沿用迁移 00087。开工时固定库已有 84 个已应用正版本、最高 00087，004 的物理列清单为 129 列。[首批具名列与业务验证](517-m01-document-columns.md)

## 2 正式升级的时限和重试

复审用 00085 合成库重现了超时。库中有 3 万人，每人 20 版档案，每版 2 条证件。原命令两次在 60.04 秒超时，账本均停在 00085。同库放宽调用时限后，原迁移用 77.51 秒完成。修复后 `migrate` 的默认时限为 20 分钟，可用 `-migration-timeout` 或 `CHNHCM_MIGRATION_TIMEOUT` 设置正时长，命令行优先。零值、负值和格式错误会在打开数据库前报错。[迁移命令用法](../../cmd/upgrader/README.md)

两份独立 00085 库都先持有证件表读锁，以环境变量设置 3 秒时限，正式 upgrader 在 00087 等锁时超时。释放锁后核对账本和全部 120 万行旧记录。随后在原库升级并重跑，每次按实例、人员、档案来源版本、证件行 ID 连接原行，比较含行修订、顺序、占用、日期和采用依据的整行摘要。每份库各有 60 万条目录采用和 60 万条手工原文。[实库回归](../../internal/bootstrap/personnel_document_upgrader_integration_test.go)

| 解除读锁后的正式升级 | 升至 00087 用时 | 同库重跑用时 | 首次升级及重跑后的逐行差异 |
| --- | ---: | ---: | ---: |
| 默认 20 分钟 | 63.92 秒 | 0.115 秒 | 均为 0 |
| 环境变量指定 5 分钟 | 62.41 秒 | 0.118 秒 | 均为 0 |

重跑时同时设置环境变量 `1ns` 和命令行参数 `-migration-timeout 5m`，两次均按命令行设置完成。按以下命令可在隔离库复验两种时限。

```sh
env -u CHNHCM_MIGRATION_TIMEOUT CHNHCM_PERSONNEL_CAPACITY=1 go test -tags=integration -timeout=20m -count=1 -v -run '^TestPersonnelDocumentUpgraderTimeout$' ./internal/bootstrap
CHNHCM_MIGRATION_TIMEOUT=5m CHNHCM_PERSONNEL_CAPACITY=1 go test -tags=integration -timeout=20m -count=1 -v -run '^TestPersonnelDocumentUpgraderTimeout$' ./internal/bootstrap
```

## 3 保留备份、业务回归与新装

原有三项恢复用例按整行物理列名求摘要，在 00087 增删列后均报 `prior profile data changed`。修复后对升级前的证件保留原整行，升级后用十个具名列还原原字段与采用对象，同时保留其余列。首次升级和第二次运行各比较一次，随后通过人员详情及回执 API 查回原办理。[备份比较](../../internal/bootstrap/personnel_restore_integration_test.go#L437) · [证件原字段还原](../../internal/bootstrap/personnel_document_columns_integration_test.go#L16)

| 实际还原的备份 | 两次均一致的原表 | 可读人员 | 通过 API 查回的已接受原回执 |
| --- | ---: | ---: | ---: |
| 00031 | 13 | 4 | 7 |
| 00036 | 14 | 5 | 9 |
| 00038 | 14 | 6 | 11 |

用 `CHNHCM_PERSONNEL_V26_DUMP`、`CHNHCM_PERSONNEL_V31_DUMP`、`CHNHCM_PERSONNEL_V36_DUMP`、`CHNHCM_PERSONNEL_V38_DUMP` 分别指定四份仓外备份，实跑首批记录的十项用例、上述三项备份恢复和正式 upgrader 回归，共 14 项，全部通过。新装空库由正式命令连续迁移两次，账本均为 84 个正版本、最高 00087。两次 004 系统目录结果均与首批的 129 列清单逐项相同。与 00085 比较，退出的仍只有 `personnel.document_payload.attributes` 和 `personnel.document_payload.issuing_country_adoption`。累计已整改 2 列，余 129 列待整改。`make check` 和 `git diff --check` 通过。[首批十项用例](517-m01-document-columns.md#3-业务回归与检查) · [00087 完整列名](data/517-document-columns/after-00087.tsv)

整理本次补验记录时，`make check` 首次发现登记的“问题复验”分类与派生目录不同步。重新生成目录后，文档检查和完整 `make check` 复验通过。

## 4 固定环境交接

`m01-profile-f` 在原端口 4386 / 8386 / 54376 更新到 `c69cff7`。更新前备份原构建和全库，在独立 PostgreSQL 实际还原备份。原库、还原库和更新后的固定库均有 26 人、35 个档案来源、36 笔人员回执和 32 行证件。22 张业务表的 595 行逐表行数及内容摘要均相同，原数据卷继续使用。备份与原构建保存在仓外私有目录 `~/.local/state/chnhcm-517-review-fix-goua09cg`，全库备份 SHA-256 为 `4f788fb52e375275f50eb3cd6eee4e394fe7d1f90bea9b59160117842c284310`。

更新前后，经办人和只读者各从 4386 人员菜单打开同一档案，核对证载姓名、目录原名、手工原文和有限到期日。经办人能单项查看前导零证号，只读者看到遮罩。两人还查看首次保存证件的原来源及 316 旧档案，经办人查回三笔 517 原回执和一笔 316 原回执，结果与更新前相同。固定环境的 upgrader 与本轮新装库使用的二进制 SHA-256 相同，API、2,247 份产品源码及 4386 返回的 5 份 Web 文件均与固定构建清单相符，清单 SHA-256 为 `24fafde3dfa9a248d2161f63f095c7e795d1ef558dc8974cc64053e182b78790`。本树在验收结束或下次更新时复查。[固定样本](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33) · [原证件所在档案](http://127.0.0.1:4386/personnel/employees/41740bc8-d671-430e-a39c-c9abc8569a33?source=1e0d2568-da43-4652-910e-d25e33d7dd64)
