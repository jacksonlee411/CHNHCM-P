# CHNHCM-223 二期后段三分项实施评审与验收

## 1 分项结论

2026-12-03，独立技术验收结论为**三个分项均待整改，二期后段暂不签收**。受评版本为 C 树 `wt-dev-c` 的 `e518ff8ef8ea6cc3bf13bff04ba6228821ec0c09`，其中产品实现为 `9af431bc4571d2b9f2b2b747945c28be4dfe1e46`。以下金额均为人民币元。原 226 记录保存了执行者四轮自评及固定环境交接，本次从对象合同另取业务顺序和对账预期。[223 阶段二出口](../plans/223-compensation-payroll-roadmap.md#stage-two) · [221 封存与更正合同](../specs/m10/221-award-delivery-adoption.md#correction) · [226 原验收](226-payroll-settlement.md) · [整改与后续复验](223-settlement-reconciliation.md)

| 分项 | 已经核实的结果 | 阻断签收的结果 |
| --- | --- | --- |
| 出勤餐补 | 缺数量时待补，确认零天计零。22 天 × 25.50＝561.00，更正为 20 天得 510.00。月中改价后，凭实际日期按两段计 25.50 和 60.00，原试算可重演。 | 后确认的无薪缺勤与已确认出勤落在同一天，工资仍发该日餐补，并能正式封存。 |
| 双主体正式封存 | 两岗分别应计 8,000、2,000，同一扣缴主体下个人缴费 1,000 只扣一次，净薪分别为 7,000、2,000。缺日历、撤权和事务中断均未增加正式账，两个会话竞争只确认一次。 | 工资接受责任主体更正后，税务承诺和参缴实扣按主体汇总仍归原主体。封存事务也缺少三个来源域约定的待投递事件。 |
| 连续更正与履行 | 10,000 → 10,500 → 10,300 的已确认差额为 +500、−200。中间值只到待办时最终差额为 +300。替代工资单保留前版，次月成本两行分别为 +200、−200 并引用原凭证行。 | 首笔 10,000 已到账、中间 500 尚未发起付款时，最新结果仍应补 300，资金经办人无法建立付款请求。 |

## 2 验收问题与复验条件

### 2.1 P1 同日出勤与无薪缺勤可以同时进入正式工资

工时经办人先确认 2027-04-01 出勤一天，月薪 3,000，四月按 30 个自然日折算，日餐补 25.50，首份试算为 3,025.50。随后缺勤经办人确认同日无薪缺勤。工作台仍允许试算，工资行扣 100.00 并发 25.50，保存了第二份试算。税费使用匹配该毛薪的合成评估后，正式确认返回 HTTP 200，毛薪 2,925.50，工资、税务承诺、实扣记录和应付各一笔。工时经办人将出勤更正为零并引用本次缺勤后，新试算为 2,900.00，原号仍可读到 3,025.50。[M07 月结与来源重核](../architecture/target/modules/m07.md) · [工时确认](../../internal/contexts/worktime/infra/postgres/publication.go) · [M10 出勤及缺勤计价](../../internal/contexts/payroll/infra/postgres/trial.go)

工时确认只在登记出勤时检查缺勤。M10 分别读取两份现行原件，未核实餐补所用月结是否覆盖这次缺勤更正。复验应交换两次确认的先后次序，核对重叠日期触发冲突或待补，冲突期间不新增采用该日餐补的试算或正式账，补正后再验证金额和旧原件。

### 2.2 P1 税费责任主体更正后，确认差额留在原主体

税费经办人为同月、同一承担任职登记合成税额 100 和个人缴费 1,000。甲、乙均有该期所需的扣缴与参缴用途。核算员按甲封存毛薪 10,000、净薪 8,900。随后经办人将两个责任主体更正为乙，金额相同。第二份正式工资引用乙的两份新修订，净薪仍为 8,900。按责任主体分别加总正式账中的变动，甲的税务承诺仍为 100、实扣仍为 1,000，乙两项均为零。[税务累计范围](../architecture/target/modules/m11.md) · [参缴义务与实扣归属](../architecture/target/modules/m12.md) · [M11 承诺差额](../../internal/contexts/tax/infra/postgres/assessment.go) · [M12 实扣差额](../../internal/contexts/contribution/infra/postgres/obligation.go)

两域都取上一工资结果的全额直接相减，未区分前后责任主体。复验时，若允许这次责任更正，甲的变动累计应归零，乙应分别承接 100 和 1,000，员工净薪和原付款保持可核对。若责任转移尚不能完成，应在正式确认前指出待办，并保留原账。

### 2.3 P1 应补给员工的 300 元无法建立付款请求

原净薪 10,000 已全额到账。核算员先确认 10,500，资金经办人尚未处理新增的 500，又确认 10,300。隔离实库中，工资应付流水合计 10,300，银行已到账合计 10,000，只有一个已结清请求。资金经办人从 10,500 的结果建立付款，返回 409「请按最新确认工资办理付款」。从 10,300 的最新结果再办，返回 409「本次没有新增付款」。226 原用例核了同净薪更换构成时付款行数零增量，遗漏此前还欠的 300。[M14 应付净结算](../architecture/target/modules/m14.md) · [工资传给资金的收款行](../../internal/bootstrap/fulfillment.go) · [付款准备](../../internal/contexts/payment/infra/postgres/payments.go)

工资传给 M14 的收款行先按本次净薪变动大于零筛选。最后一次变动为 −200，资金域拿不到该任职的最新完整应付。复验须在最后一次确认后建立恰好一行 300 的补款，按原号重试、逐行到账后核对累计 10,300。已结清时再作同额构成更正，新增资金才应为零。

### 2.4 正式封存缺少三个来源域的事务事件

221 第 5 节要求工资结果、税务承诺和参缴实扣在同一短事务内写入各自事实及 Outbox。正式入口实际写入封存、承诺、实扣及应付行。逐一检查三个写端口、00075 的触发器以及迁移后实际表目录，未找到这三类封存事件的写入或投递入口。现有四账回滚用例可证明事实写入的原子性，消费者仍缺少按事件原号补送和对账的依据。[221 事务合同](../specs/m10/221-award-delivery-adoption.md#correction) · [M10 封存事务](../../internal/contexts/payroll/infra/postgres/settlement.go) · [00075 表结构](../../db/migrations/00075_payroll_settlement.sql)

复验须从同一次正式确认查到三个域与原结果关联的事件，事务中断时三域事实及事件均零增量，原号重试和恢复投递后各消费者只采用一次。

### 2.5 两处状态反馈与已确认原件不符

- 税务和参缴原件更正后，核算员打开正式工资，接口仍返回 `needsReview=false`。本例手动建立候选才带入乙的两个新修订。该提示当前只比较试算来源，复验应覆盖只改税务或只改参缴的情形。[正式结果的来源变化提示](../../internal/contexts/payroll/infra/postgres/settlement_read.go)
- 资金经办人登记「未知」，随后收到银行受理回执，再按原请求查询。历史中的最后一条观察为 `accepted`，到账为零，汇总状态仍为 `UNKNOWN`。原件已足以显示银行受理，逐行到账应继续待核。补登记实际到账后，再按原号查询可转成全部到账。[银行状态归集](../../internal/contexts/payment/infra/postgres/payments.go)

## 3 实测范围与复查入口

隔离用例在真实 Go HTTP、独立 PostgreSQL 18.6 上办理。226 原四个顶层业务用例全部命中。缺日历 409、撤权 403、事务中断 503 均维持工资、税务承诺、实扣和应付的计数 0/0/0/0。争办后为 1/1/1/2，重启按原号读到同一封存。按人津贴 300 四月走主岗、五月走兼岗，各有一份正式采用。配置改序后新毛薪 10,000，原快照重演 10,200。8,000.25 乘 0.58 仅折算一次，工资为 4,640.15。另跑 225 具名资格与组合基准用例，在同一候选上以基本工资为基准的 10% 得 1,000，加入技能工资后得 1,200。[226 四项实库用例](../../internal/bootstrap/payroll_settlement_integration_test.go) · [225 组合基准用例](../../internal/bootstrap/compensation_plan_integration_test.go)

新增四个独立实库用例，以金额、HTTP 响应、业务账行和原件判定。月中将日餐补从 25.50 调至 30.00，只报整月三天时返回 409 且试算数不变。补报 4 月 15、16、23 日后，餐补合计 85.50，新毛薪 3,085.50，原号重演 3,076.50。首轮及整理用例后的复跑结果一致，月中变价一项通过，其余三项分别因第 2.1 至 2.3 节的业务断言失败。隔离样本的写入限于本次临时库。[独立用例](data/226-payroll-settlement/testdata/independent_test.go)

同一产品构建在临时环境通过 13 项浏览器用例，含 5 项企业维护前置和 8 项工资业务。三项业务均从正常菜单在 1440×900 的 100% 和原生 200% 各办一次。另由工时、税费、核算、资金、成本五种具名角色在两种视口下从任职资料办到封存、发单、收款核销和过账，并核对越权拒绝。运行结束后已回收本次临时容器、网络及数据卷。仓库通用检查 `make check` 通过。[浏览器办理及角色用例](../../tests/e2e/payroll226.spec.ts)

C 树固定环境为 `default`，Web 4380、API 8380、DB 54370。运行中的 API SHA-256 为 `e6ec94db00014b0f0cdefb1dbebdd499a2ef4a908781f8bdcc8dba65a6716401`，从 Web 原址取回的五个文件摘要均与交接记录一致。原经办人从浏览器按 18 个书签及 18 个回执复读，业务摘要仍为 `6ddfa9c1d1efe471bab2c38bdbc32170d5cdb65ac24d52fa3cc0825524f0472f`。桌面 1440×900 和原生 200% 的两个固定页布局及键盘用例通过。[固定样本及书签](226-payroll-settlement.md#52-固定操作入口) · [原件复读](data/226-payroll-settlement/fixed-records.cjs) · [同构建页面对照](data/226-payroll-settlement/fixed-layout.spec.ts)

从 4380 用核算、资金和成本三个具名账号只读复核。沈青六月的原行仍同时引用 22 天和 25.50 的原件。许澄的两笔净薪合计 9,000，兼岗已到账 2,000，主岗已核销零。林禾的四份结果依次为 10,000、10,500、10,300、10,300，逐份查询付款，只有首份记录了 10,000 到账。五月总账回执为 `CN-SIM-226-GL-MAY`，两行成本分别调整 +200、−200。第 2.3 节的两次付款拒绝取自独立库。[固定原单及本地渠道回执](data/226-payroll-settlement/results.json)

从仓库根目录可按本次筛选复跑原业务回归与浏览器用例。

```sh
go test -tags=integration -timeout=35m ./internal/bootstrap -run '^(TestAttendanceMeal226|TestDualPayerSeal226|TestContinuousSettlement226|TestPayrollProcessing226)$' -count=1 -v
go test -tags=integration -timeout=15m ./internal/bootstrap -run '^TestCompensationNamedGroupsAndBases225$' -count=1 -v
GOFLAGS=-buildvcs=false make smoke SMOKE_FIXED_WEB=1 SMOKE_ARGS='payroll226.spec.ts --workers=1'
```

以下命令把本次新增四例接入同一套实库夹具，逐项输出预期与实际结果。

```sh
mkdir -p .local
python3 - <<'PY'
import json
from pathlib import Path
root = Path.cwd()
test = root / "internal/bootstrap/independent226_review_test.go"
source = root / "docs/verification/data/226-payroll-settlement/testdata/independent_test.go"
(root / ".local/223-phase2-review-overlay.json").write_text(
    json.dumps({"Replace": {str(test): str(source)}})
)
PY
go test -overlay=.local/223-phase2-review-overlay.json -tags=integration -timeout=30m ./internal/bootstrap -run '^TestIndependent226' -count=1 -v
```

## 4 签收条件

M07、M08、M10 复核同日冲突，M10、M11、M12 复核责任主体前后账及事务事件，M14 复核全系列未付余额和原号查询状态。在同一整改候选上复跑以上反例及原四项业务回归，按原工资号和回执查回旧账后再评技术签收。原 225 已签收项目及 226 两次原库恢复演练的历史证据仍见原报告。[225 产品验收](225-payroll-product-acceptance.md) · [226 备份与原件](226-payroll-settlement.md#51-备份与原件)

完整业务签收另由税务与参缴负责人提供地区及期间核准原件，资金与财务负责人提供外部逐行银行回单和总账过账回执，再由工资业务方核对实发资料签收。本轮采用合成参数和本地渠道。[223 完整业务出口](../plans/223-compensation-payroll-roadmap.md#milestone-evidence)
