# CHNHCM-223 双任职双日历首验与三阶段交付复核

## 1 范围与受测版本

2026-12-01 在 `wt-dev-c` 以当时的 `origin/main`（`6ebf8dbcf7b90cee07406e049f8873d674925b3a`）及本次文档、图册入口候选复核。M10 的 Go 建期命令按客户及月份读取现有日历，同折算返回原日历，不同折算返回冲突。数据库亦限定客户、月份唯一。主线的 M05 公开录用条款可读人员、单位、岗位及到岗日期，尚缺结构化薪酬报价。两项分别进入二期首验和招聘薪酬补验。[建期命令](../../internal/contexts/payroll/infra/postgres/configuration.go) · [一期数据库约束](../../db/migrations/00070_base_pay_trial.sql) · [录用条款](../../internal/contexts/recruiting/public/offers.go)

一期沿用 `082e6e1` 交付的一次定薪到试算、`745fb7e` 交付的按任职工作台记录。4380 留存的二月月薪 2,500.00 元、四月年薪 5,555.56 元各有原件。图面和印刷稿沿用 `41e80c7` 的 192 张页面、194 页 PDF。本次修改 221 验收样本、223 路线图、224 经办说明及离线图册的两条路径说明。[一期试算及原核定](223-basic-pay-save-retest.md) · [工作台实测](223-payroll-workbench-list.md) · [原图册及当轮复验](224-payroll-prototype-revision.md)

## 2 逐轮复核

| 轮次与角色 | 发现及处理 | 复验结果 |
| --- | --- | --- |
| 一 · 工资核算员、配置管理员 | 原路线图把待遇资格列在最前，双岗试算和整笔封存共用 M10-AC-003。拆出同一支付主体的逐岗试算，保留两付款主体净薪 9,000 元、缺必要日历时整笔封存受阻的独立预期。4380 两条输入指向同一组成项，管理员有两个入口、只读者为零。 | 从 223 首验可直接进入 221 的工作台、归组待补及新旧试算。按原快照逐笔对到前序更正、后继调薪和当期取数三个日期。224 补齐共享配置保存及取消后各自的返回结果。[二期里程碑](../plans/223-compensation-payroll-roadmap.md#stage-two) · [原映射缺口](data/224-payroll-business-review/4380.json) |
| 二 · 集团薪酬负责人 | C26 的 15 日是原计划日。核对劳动部《工资支付暂行规定》，第七条规定节假日、休息日的支付安排，施行日见第二十条。原样本同时改变折算和支付日，不能独立发现“同折算只能用一本日历”。 | 用 C25、C26 的任职起日和月额独立复算三行。原版毛薪 8,800.00 元，两组都按自然日为 8,733.33 元，休息日修订仍为 8,800.00 元、仅兼岗计划日从 15 日变为 14 日。在内存替换同折算样本的合计、将两组支付日改为相同、将修订日改回 15 日，三次均检出差异。[221 首验表](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial) · [独立复算](data/223-payroll-milestone-review/check_calendars.py) · [政策依据及适用条件](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-pay-groups) |
| 三 · 周期管理员、员工及交付负责人 | 对照 E06、E14 和员工自助，按当前权限区分周期拨付、工资行、到账和成本。图册的双日历、年度奖金路径也需写明是哪份任职归组、谁能查预算。 | 在 Chromium 从离线入口逐条选择 13 条路径，核对显示的说明及各站图号，打开全部 192 张原图。原生 200% 的 24 个关键视图正文可达。C26 原图、业务全图与原 PDF 的摘要仍与原证据一致。[本次浏览器记录](data/223-payroll-milestone-review/gallery.json) · [原导出摘要](data/224-payroll-prototype-revision/summary.json) · [奖金及员工权限](../plans/223-compensation-payroll-roadmap.md#stage-three) |

## 3 复核命令与产品状态

在仓根可重跑以下检查。223 原设计 13 组金额与规则、224 跨页 85 组来源与金额、4 个留存反例均通过。组包复核检查 192 张图、24 个合同场景、51 组目标对象及各期原件摘要。离线入口可用 `node docs/assets/experience/224-payroll/design/publish.mjs --index-only` 按当前路径说明重新生成。

```sh
python3 -B docs/verification/data/223-payroll-milestone-review/check_calendars.py
python3 -B docs/verification/data/223-compensation-design/check_examples.py
python3 -B docs/assets/experience/224-payroll/design/reconcile-samples.py
python3 -B docs/verification/data/224-payroll-business-review/check_examples.py -v
node docs/assets/experience/224-payroll/design/verify.mjs
python3 -B docs/assets/experience/224-payroll/design/verify-package.py
make docs
git diff --check
```

默认 Python 未装 PDFium，首次逐页比较在导入时停止。随后在隔离临时目录使用 pypdfium2 5.15.2 与 Pillow 12.3.0 重跑 `verify-pdf.py`，194 页、193 幅逐像素对照及 192 个图号、中文标题与页码通过。另复核 49 个图册引用组件、文档治理检查、变更正文的仓内引用及章节锚点、Go 及 SQL 模块边界。

本次通过的是路线图、验收条件与离线图册的复核。224 继续业务审阅。二期首验仍须在正常工资菜单、真实 Go 和 PostgreSQL 办成两岗试算、待补续办及新旧原件查回。二期完整交付还需同一候选的封存、工资单、银行和总账证据，三期另验同一奖金跨批次的一次正式计发及逐行到账。固定验收环境和外部渠道本轮未操作。[阶段进度及责任方](../plans/223-compensation-payroll-roadmap.md#milestone-evidence)
