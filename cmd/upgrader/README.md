# cmd/upgrader

当前提供受控迁移、企业/本地账号初始化、运行角色配置、账号停用/撤权及提交证据恢复。输入通过 stdin/env，凭据在仓外；API/Worker 不自动迁移。完整离线包、备份和版本切换仍待后续，操作见 [017](../../docs/guides/017-local-bu-development.md)。

依据与入口：[002 交付方向](../../docs/adr/002-technology-stack.md) · [004 迁移调度与依赖](../../docs/architecture/004-repository-layout.md)。

`migrate` 默认给整次升级 20 分钟。历史数据较多时可运行 `upgrader -mode migrate -migration-timeout 45m`，也可设置 `CHNHCM_MIGRATION_TIMEOUT=45m`，供直接调用、`local-bu.py migrate` 和 `local-bu.py up` 使用。时限须为带单位的正时长，命令行参数优先。超时后可在原库以更长时限重跑，upgrader 从已提交的迁移继续。
