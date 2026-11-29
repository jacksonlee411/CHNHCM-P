# CHNHCM-128 审计与地址修订的旧库升级复验

## 1 基线与反例

#48 以 00065 为地址类型修订保存直接前版。#47 的审计验收库已经运行 00001 至 00064 和 00066，保有自己的 Goose 账本行及实际导出摘要。复验以 #47 的 `4a1242fb71047fbf50853f516acc0ec079feb8e2` 加上 #48 的 `2eac661cc4ec8525e75b74572ebc28ad331ad5ef` 及本次准入修订为输入，使用隔离 PostgreSQL 和合成样本。[审计环境交接](128-implementation.md) · [地址修订交接](316-dates-and-original-adoption.md)

用原迁移文件建立带 00066、缺 00065 的数据库，写入一笔含披露字段、行数、操作者和请求号的导出事件，保留原地址修订。反例构建只移除对这一已知账本的升级准入，实际运行 upgrader 时，它拒绝了本应支持的旧库。[升级反例及回归](../../internal/bootstrap/t07_storage_admission_integration_test.go)

## 2 合流处理

API 和 Worker 仅接纳连续至 00066 的合格库。upgrader 识别原审计版的精确账本和审计结构，确认地址前版列及其约束尚未建立后补入原 00065。连续至 00065 的地址版本沿原 00066 向前升级。两份 SQL 均沿用各自已交付的字节。[存储准入](../../internal/bootstrap/runtime.go) · [迁移说明](../../db/migrations/README.md)

## 3 实库结果

六项升级及准入测试通过。原审计库先在测试副本中模拟已出现前版列、尚无账本的半成品，upgrader 在执行迁移前拒绝。恢复原布局后连续两次升级成功。原 00066 账本行逐列相同，账本只增加一行。原导出事件和各地址类型修订连同数据库行版本均保持一致；旧地址修订的直接前版为空。旧管理 00059、两种 00061、连续 00064／00065，以及十种已交付账本或重试节点的相应路径也通过。[账本与审计检查](../../internal/bootstrap/t07_storage_admission_integration_test.go) · [原管理回执](../../internal/bootstrap/access_management_lineage_integration_test.go) · [地址旧件](../../internal/bootstrap/person_address_type_upgrade_integration_test.go)

另五项 DB/API 回归通过，覆盖 BU 导出及退出审计、按今日部门读取历史工资、导出执行期间授权到期、委派账号的工资权限上限、人员住址逐行采用原地址修订。复验只使用合成实例。[审计及权限](../../internal/bootstrap/authorization_audit_integration_test.go) · [人员住址采用](../../tests/integration/personnel_address_type_test.go)
