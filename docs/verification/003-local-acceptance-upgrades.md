# CHNHCM-003 未上线阶段原址升级约定复核

## 1 决定与受评范围

2026-12-09，用户授权 C 升级公共 4380，并决定项目未上线期间同类升级由保管分支按需办理，备份从简。D 据此修订 003 第 4.2 节、005 第 5 节、017 的固定环境维护说明和根入口。受评首版为 `9c268bba`，基线为 `main@c551cc65`。[用户决定及 4380 执行范围](https://github.com/jacksonlee411/CHNHCM-P/issues/117#issuecomment-7534075470) · [受评条款](https://github.com/jacksonlee411/CHNHCM-P/commit/9c268bbafefb545cc089e6d06badc6c49bdf4ab4)

| 场景 | 预期 |
| --- | --- |
| 现有开发或手工验收环境需应用已验证的迁移 | 保管分支可直接更新原库和匹配程序，从原书签复查新功能及旧业务记录。 |
| 已有备份覆盖升级前数据且可读 | 可复用该备份，保存可恢复的旧构建，按迁移实际需要决定是否演练恢复。 |
| 用户要求保留指定版本，或恢复历史环境会占用在用入口 | 按指定版本办理。恢复前核对端口和现有业务，按原交接处理对其他服务的影响。 |

## 2 预检与评审

D 在 X1 Carbon 的 `wt-dev-d` 对首版文件树 `1548699c` 执行 `make ci-ready` 和 `git diff --check`。230 项脚本测试、仓库检查和差异检查均通过。E 独立核对实际条款，逐轮原件归入派工单。[评审派工](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7534185254)

## 3 既有记录与原址结果

4380 的运行构建、账本及工资实测由 C 在产品原单按原号回报。003 先前第 4.4 节的评审、005 分工交接及 017 原运行检查各有原件。[4380 原址执行记录](https://github.com/jacksonlee411/CHNHCM-P/issues/117#issuecomment-7534156045) · [003 逐轮评审约定](003-independent-review-rounds.md) · [005 分工交接](005-x03-and-standardization-handoff.md) · [017 运行检查](137-candidate-multiround-review.md)
