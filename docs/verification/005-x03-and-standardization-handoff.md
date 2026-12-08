# CHNHCM-005 授权与跨对象标准化分工复核

## 1 首批交接

2026-12-09，D 依据工资组封存和工资单独立发布的联验，复核 A、F 的分工。A 向 F 交出 X03 公共合同、00114 和原请求用例。F 向 A 交出对象目录、页面交互、用语和 514 原号。双方在 `main@7d846dd7` 对回 17 项已关闭的交互差异、2 项已登记的目录候选和 9 项保留差异。[试行原单](https://github.com/jacksonlee411/CHNHCM-P/issues/120) · [A 的接收原件](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7526173776) · [F 的回交原件](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7526281064)

| 复核事项 | 实际结果 |
| --- | --- |
| F 独立作出的授权裁定 | 封存和发布分别按整笔工资所含的组核权。撤权或代理到期按提交时现权判断，成功请求重送也要核原目标。F 在 P53 新做五项实库验证，并在桌面和原生 200% 查回实际授予，两项菜单及五项前置共 7/7。F 再按 C 的五个原号逐行核对同一笔 8,000 元、甲乙六四分摊工资，封存份数和工资单张数依次为 (0,0)、(1,0)、(1,0)、(1,1)。原 X03 实现及其三轮评审由 A 交付。[A 的交付](https://github.com/jacksonlee411/CHNHCM-P/pull/118) · [F 的独立裁定与两端对账](https://github.com/jacksonlee411/CHNHCM-P/issues/117#issuecomment-7526622941) |
| C 等待公共合同 | 旧版在建立按组角色时返回 400。从 C 报阻塞到合同合入为 1 小时 31 分 19 秒，从合入到原会话收单另为 6 分 12 秒。C 在 X1 接入后与 F 并行，因 P53 排队等待 0 分钟。工资端的受测提交为 `f5cd7f18`，后续工资修订按 #117 的候选复核。[C 的时间与接续记录](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7526289229) · [工资端候选与原址](https://github.com/jacksonlee411/CHNHCM-P/issues/117#issuecomment-7526523801) |
| 两台共用主机的排期 | F 在 P53 的三项实库用例于 02:07:49–02:09:24 执行，固定构建及浏览器于 02:09:46–02:16:36 执行，两项实库补验于 02:17:43–02:18:22 执行，均为北京时间。E 本批无重任务，两端回报重任务重叠和共机等待各为 0 分钟。Vivobook 的 B 确认 08:00 准备及 09:00–12:00 独占，A 确认避让，窗口实际业务数由 B 在 #98 登记。[E 的 P53 实查](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7526382986) · [F 的起止](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7526281064) · [B 的排期](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7526556770) |

## 2 治理候选

D 在条款提交 `1851b0a6` 对齐 005 第 2.1、2.2 节、三条分支主线、514 的维护角色和入口。A 维护目录与跨对象标准化，F 负责 X03 公共授权，各域维护原件并在本域写事务接入。共享配置方式或共用数据模型改造由 D 就涉及的领域指派唯一牵头。223 保留了 A 交付公共合同的原记录，并补入本批 F、C 的接续。[005 分工](../governance/005-branches-and-documents.md#21-固定分支主线分工) · [514 台账](../governance/514-cross-object-standardization.md) · [223 工资接入](../plans/223-compensation-payroll-roadmap.md#payroll-group-settlement-proposal)

对照 `main@7d846dd7`，该提交保留了六个分支的编号范围、514 的原编号分支和旧验证报告所用的显式书签。005 第 5 节的上一轮规范评审、514 第 08、09 项的产品评审，可按各自原报告查回。[原 005 条款评审](003-independent-review-rounds.md) · [原 514 产品评审](514-funding-period-catalog.md)

D 用仓库的章节解析器比较主线与首个送审版 `877b1b6e`，旧显式锚点仍可达，旧 2.2 标题生成的书签 `22-wt-dev-f-分支分工` 已从章节集合消失。补上同名锚点后，主线的 9 个可定位章节及锚点全部可达，新增两个入口。此项由编写方自查。

## 3 实施后独立评审

D 编写并修订治理条款。E 此前提供 P53 排期实况，本次以固定提交独立复核治理内容。[派工及受评版本](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7527902096)

| 轮次与候选 | 查证、首次发现及整改复核 | 连续无重大 |
| --- | --- | --- |
| 第 1 轮，`877b1b6e`，修订 `6a026fd7` | E 从目录缺项、工资授权和共用模型改造分别核到 A、F 与 C、D 的分工。重大 0、普通 1。E 独立复现 D 自查的旧标题书签失效，首版 9 个原入口有 8 个可定位。修订后 9/9 全部可达，三种书签均唯一，514、治理首页、规范索引和两份历史报告的链接均指向预期章节。原普通项已由 E 复核关闭。[第 1 轮原件](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7528058877) | 1 轮 |
| 第 2 轮，`6a026fd7` | E 从治理首页、规范索引和 514 核到会计期间为 M15 独立类型、年度奖金拨付为 M09 奖金周期明细，核实 514 的号段仍归 F、内容由 A 维护。再沿一笔跨组工资追到 M10 写事务与 X03 的公共判定，核实领域和产品登记及两个 Go 接口与基线一致。新增重大 0、普通 0，未结 0。[第 2 轮原件](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7528058877) | 2 轮 |
| 第 3 轮，`6a026fd7` | E 对回两端同笔工资的五个原号、四步计数与重送的同一张工资单，复算 C 的合同等待与定时送达。P53 的零重叠、零等待有 E 本批无重任务的前提。E 在隔离检出核过生成目录、713 个 Markdown 文件、20,218 条本地链接及差异格式，也比对了两份历史评审的文件内容。新增重大 0、普通 0，未结 0。[第 3 轮及退出结论](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7528058877) | 3 轮 |

## 4 检查与结论

D 在干净的受评提交 `6a026fd7d71daba7a60802321ea6ef03cc92d9d8` 以 `main@7d846dd7` 为基线运行 `make ci-ready`。文档范围的 230 项测试和仓库检查通过，`git diff --check` 通过。变更限于治理登记、导航、计划交接及验证报告，按 137 的文档范围选择检查，DB/API 和浏览器分片均为 0。[正式候选及远端检查](https://github.com/jacksonlee411/CHNHCM-P/pull/121)

实施后三轮累计重大 0、普通 1，旧书签已修复并经 E 独立复核，连续三轮无重大。005 和 514 据此登记 A、F 的长期分工，工资端修订及其后续验收仍在原单跟踪。[E 的独立结论](https://github.com/jacksonlee411/CHNHCM-P/issues/120#issuecomment-7528058877) · [工资端跟踪](https://github.com/jacksonlee411/CHNHCM-P/issues/117)
