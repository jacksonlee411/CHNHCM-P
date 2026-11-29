# CHNHCM-217 员工基本年薪核定方案评审

## 1 审阅范围与结论

2026-11-29，Codex 从薪酬经办人和查询者在「人员 → 人员名录 → 所选任职 → 薪酬」的办理路径评审 217。产品基线为 `wt-dev-c` 的 `35fc1ef59b1a07bc08fa5e9d07c272a8db6b5c43`。受评草稿尚未提交，文件 SHA-256 为 `0a39f503bfc419c72ecc911f7ca5b09e938054694d672c148fa33352b5e3fae7`。本次记录的是该版草稿的结论。[受评方案](../archive/plans/217-assignment-pay-next-stage.md) · [前次基线核查](217-assignment-pay-baseline.md)

**结论为修改后复审。** M09 按员工实际任期核定职级基本年薪，制度调标和个人调薪分别生效，方向成立。授予、调整和收回经办权限已交由 X03 分支负责。工资期换算留在 M10。以下五项影响薪酬专员能否录对、看懂和查回员工的约定工资，均在 M09 的交付范围。[授权分工事项 #52](https://github.com/jacksonlee411/CHNHCM-P/issues/52) · [薪酬与工资域边界](../architecture/target/10-ddd-and-state-contracts.md#212-薪酬口径转换与期间分摊)

## 2 经办与查询中的待改事项

### 2.1 高优先级　年转月时必须保留个人约定金额

方案第 3 节要求 Go 从所选来源确定金额，第 4 节只列了月转年的验收样本。设员工原为 180,000 元/年，调回适用 PRO-M 的任职，双方约定自 2027-01-01 起为 13,200 元/月。当天月薪带为 11,000–16,000 元。若把旧年薪除以 12，可得 15,000 元，也能通过区间校验。若直接取制度指导值，同样可能存成另一笔合法但未经约定的金额。[方案实施任务](../archive/plans/217-assignment-pay-next-stage.md#3-本分支实施任务) · [月薪取值合同](../specs/m09/215-assignment-base-pay.md#m09-br-010) · [当前表单](../../apps/web/src/features/compensation/BasePayEditor.tsx)

**复审条件。** 年定额由 Go 取生效日标准，月薪带由 HR 填写个人决定、Go 校验上下限。换到月薪计划时显示前笔年额及其单位，个人月薪待填写。用这笔调薪核对新回执为 13,200 元/月，原回执仍为 180,000 元/年。两种方式按所用来源筛选候选，已具备其余办理条件的年薪经办人只需年定额字段读权，月薪经办人沿用上下限读权。现行候选在读取各计划前统一检查上下限，扩展时要按口径区分。[月薪金额校验](../../internal/contexts/compensation/domain/award.go) · [现行候选筛选](../../internal/contexts/compensation/infra/postgres/award_basis.go)

### 2.2 高优先级　已打开的旧页面可能把年额显示为月额

方案第 3 节提出保护旧调用方，缺少旧页面读到含年薪记录的时间轴时服务端和界面各自应有的行为。当前公开核定的 `amount` 是字符串，回执复用同一结构。旧版员工详情在数值后固定显示「元/月」，即使服务端新增单位字段，旧页面仍按原标签渲染。若沿同一接口返回新年薪，该页面可把 180,000 元/年显示成 180,000 元/月。此前 214 的固定构建已遇到过新旧前后端搭配的问题。[现行 OpenAPI](../../api/openapi.yaml) · [旧页面金额显示](../../apps/web/src/features/compensation/BasePayPanel.tsx) · [214 构建记录](214-assignment-base-pay-implementation.md)

**复审条件。** 写明当前网页、生成客户端和读取接口的切换方式。建议用升级前已打开的旧页面访问升级后的个人工资，遇到不兼容的合同须得到可识别的更新提示，无法取得会被当作月额的年薪。新版从详情、混合历史、原件和原号回执逐笔核对金额和单位。只可查个人金额的查询者也应能读懂单位。若确有调用方需要暂留旧入口，按 025 登记调用方及退出条件。[现行接口切换约定](../adr/025-greenfield-implementation-policy.md#single-current-implementation) · [核定及回执结构](../../internal/contexts/compensation/public/awards.go)

### 2.3 中优先级　同一计划追溯更正年标后，怎样纠正原笔

方案第 4 节覆盖了未来调标和只改说明。另取一份独立样本，原始定薪决定载明 2026-12-01 起为 186,000 元/年，当时因同日年标误录，系统核为 180,000 元/年。薪标维护者已追溯更正，计划和基本工资项的身份都没换。现有员工表单按「手填金额变化或另选计划」判断是否提交新的依据。年额改为从标准读取后，草案没有说明 HR 怎样从原笔采用更正后的标准。[现行更正表单](../../apps/web/src/features/compensation/BasePayEditor.tsx) · [原生效日来源校验](../specs/m09/216-assignment-base-pay-contract.md#pay-adoption)

**复审条件。** 从原笔「更正」能核对原金额和原生效日的有效标准。有原始决定支持时，可在同一核定身份和生效日生成 186,000 元的新修订。只更正业务原因则沿用原来的 180,000 元及原采用。两种情形都须能按原号查回旧修订。另用一份在年标更正前打开、正要按旧标准定薪的草稿，验证旧依据提交被拒，重读后才能保存新金额。[原笔与新决定的区别](../specs/m09/215-assignment-base-pay.md#m09-br-011) · [现行写入与原号恢复](../../internal/contexts/compensation/infra/postgres/award_write.go)

### 2.4 中优先级　撤去预览中的两个金额可能使用不同单位

方案第 3 节让预览按所查核定显示单位。若 HR 撤去 2026-12-15 误建的 180,000 元/年，前段实际约定是 12,000 元/月。现有撤去预览只从前笔读取金额，接口的 `restoration` 没有单位。若统一套用被撤核定的单位，HR 确认前会看到「恢复 12,000 元/年」。[撤去预览取值](../../internal/contexts/compensation/infra/postgres/award_read.go) · [预览表单](../../apps/web/src/features/compensation/BasePayEditor.tsx)

**复审条件。** 被撤金额和恢复金额分别使用各自核定修订中的币种、频率和单位。从同一预览分别走取消、确认。取消后 12 月 15 日仍为 180,000 元/年，确认后当天为 12,000 元/月。若已安排 2027-01-01 起独立核定的 13,000 元/月，该后继继续生效。原年薪回执按原修订仍显示元/年。[原笔、相邻期间及回执合同](../specs/m09/216-assignment-base-pay-contract.md#3-核定身份期间和历史)

### 2.5 中优先级　调标后目标奖金参考额须与所查日期对应

方案第 2、4 节只有 22,500 元一个参考值。对 P5 年标调为 192,000 元的副本，假设奖金比例保持 12.50%。在 2027-01-01 至 2027-01-14，员工的个人基本年薪仍为 180,000 元，当日制度参考却应为 24,000 元。沿用原个人年薪乘比例也能通过草案现有的首笔样本。HR 将由此误判新制度的奖金目标。[比例基准与舍入](../specs/m09/211-compensation-configuration.md#m09-br-003) · [制度目标现行取值](../../internal/contexts/compensation/infra/postgres/plan_projection.go)

**复审条件。** 在上述期间从「当日制度」读到 24,000 元，从 12 月原笔的「核定时依据」读到 22,500 元，个人基本年薪为 180,000 元，个人奖金核定数为零。仅有个人工资读权时，照常显示获权的工资及单位。制度的目标参考额沿用计划端对比例和基准金额的现有读取规则。[制度与核定的来源读取](../specs/m09/216-assignment-base-pay-contract.md#pay-adoption) · [制度字段显示](../specs/m09/212-compensation-configuration-pages.md)

## 3 本次验证与限制

用 Python `decimal.Decimal` 读取 4380 的两份既有快照，核实 PRO-M 的月薪带为 11,000–16,000 元、原个人月额为 12,000 元，MGT-Y 的 180,000 元与 12.50% 对应 22,500 元。独立复算 13,200 和 15,000 均落在该月薪带，192,000 元对应 24,000 元。13,200、186,000 和 192,000 元均为评审反例的输入。检查现行 OpenAPI，核定金额没有单位字段，撤去恢复只声明 `amount`。执行 `go test -count=1 ./api ./internal/contexts/compensation/domain`，两包均通过。[制度快照](data/210-default-port/after-restart.json) · [个人核定快照](data/214-assignment-base-pay/after-restart.json) · [公开接口](../../api/openapi.yaml)

文档检查 `make docs` 通过，共 205 项脚本测试，仓库结构和链接检查通过。`git diff --check` 及三个 217 文档的本地链接、锚点和行尾空白检查通过。

217 继续作为待修订草案，产品实施状态为未启动。上述五项为下一版方案的复审条件。年薪办理的真实数据库、浏览器和客户验收留待产品实施后执行。[文档登记](../governance/registry.json)
