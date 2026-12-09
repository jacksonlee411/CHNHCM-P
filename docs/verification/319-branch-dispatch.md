# CHNHCM-319 六分支启动派工与治理实施复核

## 1 授权与实际交接

2026-12-09，用户授权启动 319、发布任务并通知各分支完成分工。D 在公共仓发布已评方案，以已通过检查的 `main@071f3247570be0119daa4bba1127f6863a5ac45f` 开工。D 在 #103 领统筹任务，五张产品实施单逐张回读正文，并已纳入原有十五分钟巡检。公共 C 的 4380 已沿用原库升级并回查旧工资原件，B 的 #98 保留原容量窗口。[启动通知](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7534948616) · [滚动派工表](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7485841842) · [4380 原址结果](https://github.com/jacksonlee411/CHNHCM-P/issues/117#issuecomment-7534156045) · [Vivobook 用机安排](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7534949273)

发布分工与工程附件见[319 第 6 节](../plans/319-hr-service-transfer-and-pay.md#6-启动与原单)。A 建目录和报告，B 实现部门跨 BU 继承，C 交定薪和工资，E 交关系及任职服务移交，F 交公共范围授权。D 核证据和集成。各工单的原会话回执标明实际领单、基线及第一项工作，最新实施进度以原单为准。[A #124](https://github.com/jacksonlee411/CHNHCM-P/issues/124) · [B #125](https://github.com/jacksonlee411/CHNHCM-P/issues/125) · [C #126](https://github.com/jacksonlee411/CHNHCM-P/issues/126) · [E #127](https://github.com/jacksonlee411/CHNHCM-P/issues/127) · [F #128](https://github.com/jacksonlee411/CHNHCM-P/issues/128)

## 2 实施后的独立评审

三轮均由未参与本次文档编写、发单或整改的独立项目评审代理 `plan_review` 完成。前一阶段的[方案独评](319-hr-service-transfer-plan-review.md)已经结束。本阶段检查启动候选 `1f361c9beef6b55a37b40aef0db3629d719f8634`、Git 树 `b25fd7f02fcbed0a7d346429c43ed6e6875c4b89` 及当时的 GitHub 实物，问题由 D 整改。[003 退出条件](../adr/003-implementation-stages.md#independent-review-rounds)

| 轮次 | 实际检查、首次发现及整改复核 | 连续无重大 |
| --- | --- | --- |
| 1 | 逐张核对牵头者、入口、144 采用边界、#98 和 #117。重大 0、普通 1。C 原单将 M09 核定后的下发也写到 M10。D 更正 #126 正文并单独通知 C。原评审者复核 M09 核定修订与下发事件、M10 接收采用与工资原行各有准确原号，重复接收仍为同一份采用，问题关闭。[更正通知与合同](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7535034108) | 1 |
| 2 | 在同一提交和更正后的五张原单，对照两种 BU、工资 5,000／5,500 元、兼岗例外、撤权及原件，核三主机窗口与 A/F → E → C 或 A 的次序，B 的部门线可独立交付。重大 0、普通 0。 | 2 |
| 3 | 重新核对用户授权、D 的原单、五个执行入口、在办登记和生成目录。评审时已读到 B 原会话的领单，C 单上的 D 更正与实际 C 领单分别识别。治理候选的草稿 PR 与五张开放产品单分别核过。重大 0、普通 0。[B 的实际回执](https://github.com/jacksonlee411/CHNHCM-P/issues/125#issuecomment-7534990798) · [治理 PR](https://github.com/jacksonlee411/CHNHCM-P/pull/129) | 3 |

## 3 检查结果与后续证据

治理实施后共三轮，首次普通问题一项，经独立复核关闭。D 在上述候选运行 `make ci-ready`，选中文档范围，脚本测试 230 项及仓库检查通过。生成目录和相对开工基线的 `git diff --check` 通过。DB/API、浏览器业务分片在该文档候选的适用范围均为零。各产品单另行核对实库、正常菜单、原号、对应 PR 门禁和用户原址结果。[005 分工与交付](../governance/005-branches-and-documents.md) · [137 检查范围](../governance/137-actions-and-validation.md)

## 4 Vivobook 分工调整

2026-12-09，用户将 B 的工作限于 A 无任务时开展的性能与容量专项。A 接手原单 #125 的部门业务、原预查和迁移 00115，E 接任职已采用 BU，F 接权限，D 办理迁移号衔接和集成。原领号及检查记录保留。D 已更新 X1 的巡检程序并回读公开总表。Vivobook 的实际定时器交 A 在本机核对。此前原址升级规则的审阅保存在 [003 验证](003-local-acceptance-upgrades.md)，319 原方案见[方案评审](319-hr-service-transfer-plan-review.md)。[当前派工](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7549640118) · [同机交接](https://github.com/jacksonlee411/CHNHCM-P/issues/124#issuecomment-7549635884)

独立项目评审代理 `dispatch_review` 未参与设计、实施及整改。在主线 `e21faf35` 上对本次派工提案作三轮独评，再用治理候选 `3a1bf77d`、实际工单及 D 巡检按实施阶段另起三轮。

| 阶段与轮次 | 核查与结果 |
| --- | --- |
| 方案一 | 从 #125、005、00115 和本机预查交接核唯一责任方，无发现。 |
| 方案二 | 按 A 等 CI、重任务刚结束、B 已开始采样推演启动与让机，核定时入口，无发现。 |
| 方案三 | 复核迁移依赖 00114、同号样本、阶段 P95 与产品验收的责任，无发现。 |
| 实施一 | 工单正文仍指向 B，普通问题一项。D 更正 #124、#128 的当前接入方，在 #103 标明原分工所属时期，并在 #98 确认交叉送达的 65 分钟申请待命。原评审者复读后关闭。 |
| 实施二 | 核对 005、机器登记、D 的实际巡检程序和滚动总表。A 等联验时 B 待命；主机操作由 A 据实回报。无新增问题。 |
| 实施三 | 从 146、原领号、预查暂不可取的情形及 E、F 原单复核交付链。三轮重大问题均为零。 |

[部门改派](https://github.com/jacksonlee411/CHNHCM-P/issues/125#issuecomment-7549631975) · [E 的任职联验](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7549638001) · [F 的权限联验](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7549639332) · [B 的容量窗口](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7549685196)
