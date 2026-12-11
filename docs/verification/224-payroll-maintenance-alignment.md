# CHNHCM-224 薪酬原型按 408 维护合同复验

2026-12-02 在固定工作树 wt-dev-c 对照 408 第四、五阶段验收及 211、212 现行合同，复验计划和薪标的维护边界。基线为 `0181931c9bcddcdec87d84751e1a3419cfc30b5c`，原图册有 207 张。本次证据来自离线 HTML、合成样例及 PDF。408 已完成的产品验收仍按原批次查阅。[首轮五项观察](data/224-payroll-maintenance-alignment/baseline.json) · [408 制度对象验收](408-catalog-maintenance-phase4.md#2-两类验收矩阵) · [408 最终交接](408-catalog-maintenance-phase5.md#7-与主线集成后的复验及最终交接)

## 1 五项复验结果

| 项目 | 从哪个角色和对象走查 | 可核对的结果 |
| --- | --- | --- |
| 删除所选非首条 | 制度维护人选择 P5 七月月标，先将上限从 16,500.00 更正为 16,000.00，再删除。另从管理计划进入 P5 年标，选择 2028-04-01 后继。 | 月标回执定位修订 2，日志显示经办人、北京时间和准确原件，新增时修订 1 仍为 16,500.00。年标删除后，首版仍截至 2027-12-31。十月计划的被删原件同时显示范围、两个排除成员、BASIC 的七月月标修订、ALLOW 的 350.00 元/月。取消回到所选记录并恢复焦点。 [212 可点击原型](../specs/m09/prototype/compensation-configuration.html) |
| 整版计划保存 | 薪酬管理员在 PRO-M 只移除「借调转出」，先取消，再保存。在 MGT-Y 移除 BASIC 后保留 BONUS 并尝试保存。 | 取消恢复两个排除成员。保存仅移去指定成员，仍有「外派未归」、BASIC 和原额 300.00 元/月的 ALLOW，且可查办理前原件。奖金缺基准时焦点落在 BONUS，比例保留。改选 FIX，或移除 BONUS 并保留其他有效项后，整版可保存。A08、A15、A26 均在计划生效记录内办理，A23 单独处理默认推荐。 [整版原型合同](../specs/m09/212-compensation-configuration-pages.md#plan-save) |
| 全期薪标覆盖 | 管理员为 BASIC 同时选 P5、P4。计划覆盖 2027-01-01 至 2027-06-30。P5 前版适用到二月底，分别以三月初、四月初的同一薪带后继对照。 | 三月无缝续版可保存。四月才续版时，P5 行标出 2027-03-01，整月缺口共 31 天。本次无修订，保留 P4 和原选择。把计划末日改到 2027-02-28 后可保存。反向缩短薪标沿用 A25 的受限统一反馈。 [A19 全期覆盖](../archive/assets/experience/224-payroll/screens/A19.png) · [A27 首缺业务日](../archive/assets/experience/224-payroll/screens/A27.png) |
| 普通工资映射改版 | 工资配置管理员将 PRO-M / BASIC 自 2027-04-01 起的目标工资项目从 BASIC 改为 REG-BASE，采用原月额及计薪覆盖段业务日期。 | C07 直接显示获权的项目和原值，经办人无需另填通用变更原因。未封存的四月候选需重算，已封存的四月结果进入影响评估，三月工资行保留原采用。 [C07 映射改版](../archive/assets/experience/224-payroll/screens/C07.png) |
| 职级目录入口 | 只具职级查询权的人员从「设置 → 职务配置 → 职级」进入 P5。 | A18 显示职级基本资料、该职级的生效记录和返回职级列表的入口。工资金额、薪带和薪标修订按薪酬权限读取。 [A18 职级资料](../archive/assets/experience/224-payroll/screens/A18.png) |

## 2 交互、导出和复算

212 在 1440 × 900 桌面和浏览器原生 200% 下通过既有 10 组回归及新增 9 组专项走查。管理员 621 个页面及来路组合可达。另以薪酬只读者、职级目录查询者直接访问维护地址、日志、被删原件及试填地址，均只见「资料不可用」。原生放大后，从「保存计划」按 Enter 会聚焦到 P5 行，Tab 可继续移至该行操作。[既有路径重跑](data/224-payroll-maintenance-alignment/configuration.json) · [新增交互复验](data/224-payroll-maintenance-alignment/maintenance.json) · [专项脚本](data/224-payroll-maintenance-alignment/verify-maintenance.mjs)

224 重画 A08、A15、A18、A19、A26、C07，新增 A27。A27 首次逐图检查发现「未生成计划修订」只在图注里，已补到页面的行级反馈下方。七个部分共 208 张，通过 2,431 项逐图检查、15 条路径、55 个原生放大关键视图和 141 组跨图样本。PDFium 核对 210 页 PDF 的目录、图号、中文标题和页码，封面及 208 张图逐像素相符。49 个本地来源组件与图注匹配。[逐图汇总](data/224-payroll-maintenance-alignment/summary.json) · [离线浏览](data/224-payroll-maintenance-alignment/gallery.json) · [逐页 PDF](data/224-payroll-maintenance-alignment/export.json) · [样本复算](data/224-payroll-maintenance-alignment/samples.json) · [组件核对](data/224-payroll-maintenance-alignment/sources.json)

文档登记、仓内链接与空白格式均已通过 `make docs` 和 `git diff --check` 检查。212 的保存结果保留在当前标签页，跨期样例使用预设的覆盖结果。真实请求的金额、权限、全期覆盖和事务由 Go 判定。产品实施与实库验收继续按 223 分阶段进行。[图册入口](../archive/specs/m09/224-compensation-payroll-prototypes.md) · [实施路线图](../plans/223-compensation-payroll-roadmap.md)
