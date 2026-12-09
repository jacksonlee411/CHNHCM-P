# CHNHCM-039 HR 服务归属报告验证

## 1 范围与对照

Vivobook 从 4519 使用的组合提交 `63789eb7` 接入 X06。用户从「报表 → HR 服务归属」选报告日期、统计方式及人员或范围。M04 的任期、工作关系和归属例外提供取数原件，M02 提供目录和任职采用的业务管理单元，X03 在读取、发布或导出事务内核本次用途及范围。[039 合同](../specs/x06/039-hr-service-attribution-report.md) · [D 的产品和原址联验要求](https://github.com/jacksonlee411/CHNHCM-P/issues/124#issuecomment-7545179422)

## 2 Vivobook 实库

12 月 9 日 `TestHRServiceReportActualTermsAndOriginals` 使用独立 PostgreSQL 18.6，源页长一份。初次准备任职原件时请求了未经授权的时点，返回 403；改按办理日取提交所需的当前版本。第二次对照人员的入职没有填写可选 BU，按甲筛选实得零。显式保存该人任职采用甲，再修改其部门归乙，按同一人和总部筛选得到甲一份任职、一人，乙零份、零人。第三次全根通过，包用时 45.746 秒。本机临时数据库由用例回收。

| 本机实际发布或读回 | 原件 |
|---|---|
| 发布请求 / 快照 | `63fe470d-ed4e-4467-8393-0f0e52638bce` / `35e26da1-7cf0-4be7-aadd-490fcc5fd6f5` |
| 主岗 / 工作关系归属修订 | `bab1f919-90ec-4baf-97d7-cd91476f0c4e` / `b51b60a3-7c8d-4eed-97ab-b8498090176f` |
| 兼岗 / 任期例外修订 | `7592d3f4-6877-428f-ab6c-39b91ac8ee7b` / `4701ffd7-9079-4ae2-90b5-e6a43c4c5538` |
| 零行快照 | `02b05137-1603-4cb7-bb99-fd2a8bdb669a` |
| 撤权后下载旧文件 | `bb8bec94-2e98-40e9-b14e-03cebf115db2`，403 |

本级与含上海分组分别得到一份任职、一人和两份任职、一人。兼岗例外到期后本级得到两份任职、一人。[实库用例](../../internal/bootstrap/hr_service_report_integration_test.go)

## 3 正常入口与原址

首次浏览器选择遗漏了显式文件清单，实际没有执行报告用例。补入后前置 5/5 通过，两档均在准备经办人职责时因字段名不符合 API 返回 400。这两次均未到报告菜单。

4519 保留 E 的林禾主兼岗及 F 的本级、含子范围报告经办人。5 月的主岗基础修订为 `18e34eb2`，兼岗例外为 `1bdb277a`；6 月 1 日兼岗继承基础修订。上述本机快照号属于独立样本。4519 的报告请求号、快照号及两份当日任期应由 E 在同机正常菜单取得。[E 的原件](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7545099694) · [F 的职责](https://github.com/jacksonlee411/CHNHCM-P/issues/124#issuecomment-7545438238)
