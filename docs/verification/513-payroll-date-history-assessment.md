# CHNHCM-513 工资对象的业务日期与历史原件续查

## 1 基线与清单

26 类中复现六项待处理问题。优先处理工资封存的所属期冲突，五月的页面抬头可以实际确认四月工资。还有四类来源书签会把人带到当前办理，项目对应换版漏报封存影响，分段归组会打开另一版原件。税费原件的确认时刻、同额付款及凭证的行归属也有查询缺口。[六项复现](#4-经办人可以复现的问题) · [实测读数](data/513-payroll-history/observations.json)

2026-12-03 在固定工作树 `wt-dev-f` 核查 `ccbe4942a582d364013c9ebcbda6324c3cf0990b`。本次同步从 `2921fc2` 快进，PR #67 的合并提交为 `1ddebbf`。以目录中 `state=delivered` 的对象键去重，现有 71 类。原 513 的 46 条验收记录对应 45 个键，差集为 26 类。其中 14 类在这次同步进入目录，另外 12 类在同步前已经交付。下表逐键列出差集。原 513 已关闭的十项发现沿用原验收结论。[对象目录](../../internal/bootstrap/objectcatalog/register.json) · [原 46 条验收记录](data/513-candidate/coverage.csv) · [原验收结论](513-effective-date-selection-acceptance.md)

独立预期来自共享历史查询、工资下发与采用合同及各对象的核查条件。按角色从「工资 → 工资核算 → 工资工作台」选择人员、实际任职和工资期，跟到工时、税费、封存、付款或成本原件。核对所属月、分段生效日、计划支付日、确认时刻、会计期各自的用途，并回读实际办理目标。金额均为合成人民币元。[历史与失败反馈](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-history) · [工资下发与采用](../specs/m10/221-award-delivery-adoption.md) · [226 前序验收](226-payroll-settlement.md)

## 2 本次同步新增的 14 类

| 对象键 | 对象与办理目标 | 本次实测及待处理项 |
| --- | --- | --- |
| `attendanceMonth` | 任职出勤月结，按实际任职、所属月和确认修订查回 | 六月缺数阻断试算，确认零天可算。22 天 × 25.50 得 561.00，更正为 20 天得 510.00，重启后仍可取出 22 天的原修订。残缺书签见第 4 节第 2 项。[工时与工资实库][settlement] |
| `unpaidAbsence` | 无薪缺勤，按任职、月和实际缺勤日确认 | 缺勤与出勤日期相撞时拒绝。缺勤更正后，新工资使用更正值，原试算可重演。有效旧修订只读，残缺书签见第 4 节第 2 项。[工时与工资实库][settlement] |
| `settlementCandidate` | 工资封存候选，按人、工资期和候选号确认或取消 | 双主体缺一本必要日历时不能准备候选。取消、过期或竞争确认不会多记账。期间标签与实际提交目标见第 4 节第 1 项。[封存实库][settlement] |
| `sealedPayroll` | 正式工资封存，按确认号读取本版及前版 | 原 10,000、两次更正后的 10,300 和旧试算在重启后可回读。变更税费依据能提示待核，变更工资对应遗漏提示。错月封存、影响提示分别见第 4 节第 1、3 项。[连续更正][settlement] · [税费换主体][statutory] |
| `payableLine` | 工资应付行，按确认、实际任职及支付主体核对差额 | 双主体分别应付 7,000 和 2,000。原 10,000 元已到账，连续更正到 10,300 时仅补付 300。净薪相同、项目构成变化时未新增应付。[应付与核销][settlement] |
| `publishedPayslip` | 已发布工资单，以发布号、所对应的封存号和替代关系辨认 | 两次封存各自产生工资单。重启后在该期封存历史中按旧、新单号分别核对到原确认，两份单号不同，替代单保留前单号。此次路径为工资期封存历史。[独立实库][dbprobe] |
| `taxAssessment` | 税务评估，按人员、所属月、责任主体和确切修订查回 | 换扣缴主体后旧封存仍引用原主体及原评估。指明旧修订可只读查回。残缺书签和确认时刻见第 4 节第 2、5 项。[税务实库][statutory] |
| `taxCommitment` | 工资税务承诺，跟随该次封存选中的评估修订 | 同额 100 从 A 转到 B，A 余额归零。再转回 A 并改为 80，净薪从 8,900 变为 8,920，原确认仍是 8,900。所用评估的确认时刻见第 4 节第 5 项。[税务实库][statutory] |
| `contributionObligation` | 参缴义务，按人员、所属月及参缴主体查原依据 | 同额换参缴主体时，各版原件及其责任归属可区分。本人实扣与单位承担分别记录。残缺书签和确认时刻见第 4 节第 2、5 项。[参缴实库][statutory] |
| `contributionDeduction` | 工资参缴实扣，随封存记入责任主体及所用修订 | 换主体后原主体实扣余额归零，新主体为 1,000，净薪不变。双主体样本的单位承担 200 单列。所用依据的确认时刻见第 4 节第 5 项。[参缴实库][statutory] · [成本分行][settlement] |
| `paymentRequest` | 工资付款请求，按封存原号、付款请求号查受理及到账 | 连续更正后建立补款 300 的请求，同一请求重试返回原号，累计到账 10,300。旧结果和净薪无差额的更正均无法重复发起付款。[付款实库][settlement] |
| `paymentLine` | 工资付款行，逐行累加部分到账，渠道回执指向原行 | 双主体到账和重复回执有账本断言。同人两份任职同额时从回执反查原行见第 4 节第 6 项。[付款实库][settlement] · [逐笔浏览器对照][ui] |
| `payrollJournal` | 工资成本凭证，分别核对工资所属月、会计期和过账回执 | 四月关闭后原期间拒绝生成调整，开放五月可记录四月工资的调整。回查仍有原凭证、原行和五月的过账回执。[会计实库][settlement] |
| `payrollJournalLine` | 工资成本凭证行，以任职、主体、项目、会计期间及行号查回 | 净薪不变时五月分别调整基本工资 +200、津贴 −200，两行均指回四月原凭证及原行。同项目同额首版行的页面辨认见第 4 节第 6 项。[会计实库][settlement] · [逐笔浏览器对照][ui] |

## 3 原清单外的另外 12 类

| 对象键 | 对象与日期 | 本次实测及待处理项 |
| --- | --- | --- |
| `payDelivery` | 基本工资核定下发，固定核定修订和适用段 | 二月 15 日生效的 5,000 月薪在一月不入名单，二月试算 2,500。补入、撤去、重新投递后按原号读回下发。[核定与试算][trial] |
| `personalAllowance` | 个人待遇核给，按人或任职、生效段和发薪任职 | 同人双任职的待遇改派后按新期计发。旧试算仍为 8,300，重叠的旧安排阻断试算，补齐原截止日后可算。[待遇改派][review225] · [个人待遇实库][allowance] |
| `planBasis` | 计划组成项基准组，保存整版成员及其计算基准 | 同一制度按 10% 取基本工资为 1,000，取基本工资加技能工资为 1,200。失败的整版更正没有增加修订。[基准与资格实库][plan] |
| `payPeriod` | 工资期，一个所属月可包含多个组的日历 | 正常入口选择四月，两个任职分别用本组的计薪日、分母和支付日。进入封存后的期间定位见第 4 节第 1 项。[双日历实库][groups] |
| `payMapping` | 工资项目对应，按工资行所覆盖的有效日采用修订 | 四月 16 日换版，原试算保留旧对应，重算在边界拆成两行。封存后的提醒见第 4 节第 3 项。[共享对应][groups] · [独立实库][dbprobe] |
| `payAllocation` | 任职计薪归属，按任职、生效段和分配修订选工资组 | 竞争登记按版本仲裁。月中仅改组名时，同一归属修订下保存了两版组资料，第二段的原件入口见第 4 节第 4 项。[归属竞争][groups] · [组名分段][review225] |
| `payAdoption` | 工资输入采用，按来源版本、用途和生效区间接续 | 版本按 1、3、2 到达后补齐，并发重送只留三份采用。撤去二月段后，二、三月重算回到 10,000，四月维持 12,000。[乱序与撤去][trial] |
| `payTrial` | 工资试算，以工资期和实际任职办理，以试算号回读 | 月薪、年薪均核对期间折算。取消后原毛薪保留，撤去金额权后按原号复核读权。试算状态与封存提示、试算行与归组原件分别见第 4 节第 3、4 项。[试算实库][trial] |
| `payDefinition` | 工资定义，工资行固定本次采用的规则版本 | 五月规则改序前毛薪 10,200，重算 10,000。重启后原试算仍用原规则重演 10,200。[计算顺序][settlement] |
| `payGroup` | 工资组，以有效日选组名、支付主体和折算安排 | 月中改组名后四月两行保存的组名和版本均正确，合计仍为 8,000。打开后半月原件见第 4 节第 4 项。[组名与有效段][review225] |
| `payCalendar` | 工资组成员日历，区分所属月、计薪日期和计划支付日 | 原样保存保持修订，支付日从五月 15 日调整为 14 日后，旧试算保留 15 日。删除并重建另一个月的日历仍沿原身份。[双日历][groups] · [原样保存及重建][review225] |
| `planRecommendation` | 薪酬计划推荐顺序，按办理日选当时有效版 | 六月 30 日没有七月 1 日起生效的排序。更正、删除后保留三笔历史，四月既有核定修订未变，以首笔申请号仍能查回首版。[推荐顺序实库][review225] |

## 4 经办人可以复现的问题

1. **封存页显示五月办理依据，实际可以确认四月工资。** 核算员为四月 8,000 元工资备齐日历、扣缴和参缴依据。先从正常菜单准备并取消四月候选，核实原来没有正式封存。随后冷开同一经办链接，保留四月的 `period`，仅把 `month=2027-04` 改成 `2027-05`。页面标题显示「2027-05 办理依据」，仍提供准备和确认。两次操作均返回 200，回读新增候选和正式封存的月份均为四月，确认号为 `e3aa550b-d251-4a0a-a0b3-9649462ab32e`。候选明细另列四月，界面同时呈现两个期间。页面标题和依据入口取 URL 月份，实际查询和提交只取工资期编号。两者冲突时，应在办理前按实际工资期统一显示月份，或明确阻止办理。[浏览器对照][ui] · [封存页面](../../apps/web/src/features/payroll/Settlements.tsx) · [工资期办理接口](../../internal/bootstrap/settlement.go)
2. **工时与税费的残缺原件书签会选中具体记录。** 获权经办人为四月的无薪缺勤、出勤月结、税务评估、参缴义务各建两版。正常入口省略修订时办理当前版，指定首版时只读显示首版。保存的历史链接若显式带空的 `revision=`，四个接口均返回 200，页面均显示当前版和更正按钮。一个链接若带前、后两份不同修订，则取第一个值，仍返回 200。八次对照后当前修订号与准备时一致。处理残缺引用时应给出无法定位原件的反馈，并提供返回当前办理的入口。[浏览器对照][ui] · [共享参数读取](../../apps/web/src/features/payroll/SettlementForm.tsx) · [工时接口](../../internal/bootstrap/worktime.go) · [税费接口](../../internal/bootstrap/settlement.go)
3. **项目对应换版后，已封存工资漏报来源变化。** 核算员封存并发布四月 8,000 元工资单，再将基本工资从四月 16 日起对应至另一工资项目。原试算已标为 `STALE`，按原试算号重演仍为 8,000 元。封存工作台此时返回 `needsReview=false`，页面因而不显示「已确认来源发生变化，请核对封存后影响」。手工建立更正候选后，工资按四月 16 日分为两段，各取前、后对应修订。再次确认、发布并重启后，两版工资单仍各自指向正确的封存。工作台判断影响时使用了封存时的试算快照，项目对应维护另行将试算表标为失效。[独立实库][dbprobe] · [对应维护](../../internal/contexts/payroll/infra/postgres/configuration.go) · [封存工作台读取](../../internal/contexts/payroll/infra/postgres/settlement_read.go) · [工资试算状态](../../internal/contexts/payroll/infra/postgres/trial.go)
4. **点击下半月工资行会读到上半月的归组原件。** 核算员保持同一份任职归属，工资组自四月 16 日从「上半月工资组」更名为「下半月工资组」。从正常工资工作台执行试算，接口返回的两行分别保存了这两个名称。点第二行「查看归组原件」，详情显示「上半月工资组」。链接只传归属修订，详情取首个匹配行，两段恰好共用同一归属修订。应由所选试算行定位其当时采用的组及日历。[浏览器对照][ui] · [试算原件链接及读取](../../apps/web/src/features/payroll/TrialFacts.tsx)
5. **税务评估和参缴义务的确认时刻未随原件和采用返回。** 获权经办人可从封存记录打开确切的原依据，页面有确认人及修订号。另在实库用封存固定下来的修订号核对，两条源记录都有北京时间 `2026-12-03 18:54:30` 的记录时刻。两次确切原件 GET 和同一封存中的两份依据均缺少 `recordedAt`，页面也没有确认时间。核对者能识别用了哪一版，无法从原件辨认这一版何时确认。[独立实库][dbprobe] · [税务原件](../../internal/contexts/tax/public/assessment.go) · [参缴原件](../../internal/contexts/contribution/public/obligation.go) · [原件页面](../../apps/web/src/features/payroll/Assessment.tsx)
6. **同额时，到账回执和成本凭证行都无法从页面辨认原任职。** 同人两份四月任职，在同一主体各应付 8,000 元。为两条付款行各登记 100 元部分到账，用两个不同的渠道回执号。资金接口逐笔返回了准确的付款行号。资金经办人从「付款与到账」能看到各行累计到账 100 元，但两条回执只列时刻、回执号和金额，无法从任一回执找到对应的付款行。成本会计为四月工资在五月开放期生成凭证，接口保留四月工资月、五月会计期和两个不同的任职号。「成本与过账」中的两条分录却都只显示「BASIC，8,000.00 元」，没有区分任职的字段或原行链接。该对照实测的是查回归属，两个账本中的金额和行引用都正确。[同额双任职浏览器对照][ui] · [资金与成本原件页面](../../apps/web/src/features/payroll/Fulfillment.tsx) · [合成回执及页面读数][observations]

## 5 复验方法与环境

既有 16 个 Go 实库根用例全部通过。Chromium 既有用例共 25 项通过，其中企业前置 5 项、工资工作台 4 项、225 工资业务 8 项、226 结算履行 8 项。既有工资用例含桌面 1440×900、原生 200%、分工角色、取消和历史回读。新增浏览器对照在桌面 1440×900 走查。独立 Go 用例通过实际 HTTP、隔离 PostgreSQL 18.6 和服务重启核对。复跑须从仓库根目录执行。[223 浏览器用例](../../tests/e2e/payroll223.spec.ts) · [225 浏览器用例](../../tests/e2e/payroll225.spec.ts) · [226 浏览器用例](../../tests/e2e/payroll226.spec.ts)

```sh
GOMAXPROCS=4 go test -tags=integration -count=1 -timeout=45m -v \
  -run '^Test(AttendanceMeal226|DualPayerSeal226|ContinuousSettlement226|PayrollProcessing226|PayrollStatutoryChanges226|PayrollFromSavedAward|PayrollTrialQuotesAndRecovery|PayrollTrialOrderedCorrections|PayrollPersonalAllowances225|CompensationNamedGroupsAndBases225|PayrollTwoCalendarTrial225|PayrollSharedMapping225|PayrollAllocationCompetition225|Review225CalendarsAndEmployment|Review225AllowanceHandover|Review225Recommendation)$' ./internal/bootstrap
GOMAXPROCS=4 GOFLAGS=-buildvcs=false make smoke SMOKE_FIXED_WEB=1 \
  SMOKE_ARGS='payroll223.spec.ts payroll225.spec.ts payroll226.spec.ts --workers=1 --timeout=180000'
GOMAXPROCS=4 GOFLAGS=-buildvcs=false make smoke SMOKE_FIXED_WEB=1 \
  SMOKE_ARGS='--config docs/verification/data/513-payroll-history/browser.config.ts'
```

独立实库用例放在核查资料的 `testdata` 下，通过 Go overlay 复用现有工资夹具。下列命令在临时目录创建映射，并在运行后自动清理。该基线上 2 个专项实库用例均因产品差异失败。专项浏览器的 5 个前置用例通过，4 个业务对照均因第 4 节所列差异失败。[实库及浏览器读数][observations] · [浏览器配置](data/513-payroll-history/browser.config.ts)

```sh
python3 - <<'PY'
import json
import subprocess
import tempfile
from pathlib import Path

root = Path.cwd()
virtual = root / 'internal/bootstrap/date_history_513_test.go'
source = root / 'docs/verification/data/513-payroll-history/testdata/mapping_test.go'
with tempfile.TemporaryDirectory() as temporary:
    overlay = Path(temporary) / 'overlay.json'
    overlay.write_text(json.dumps({'Replace': {str(virtual): str(source)}}))
    raise SystemExit(subprocess.call([
        'go', 'test', '-tags=integration', '-count=1', '-timeout=10m', '-v',
        '-overlay=' + str(overlay), '-run', '^TestDateHistory513(MappingAfterSeal|StatutoryConfirmationTime)$',
        './internal/bootstrap'
    ]))
PY
```

专项浏览器首轮交替登记税费主体用途和依据，导致后登记的用途改变主体版本。Go 正确拒绝用过期依据准备封存，两项涉及正式工资的用例未到达目标步骤。复验先登记全部责任用途，再确认两份税费依据。错月用例还先从正常入口准备并取消一笔候选，核实同一组前置有效。第 4 节的错月封存和同额履行均取自复验。

既有浏览器回归用临时 profile `f-date-audit-uqtxxfkz`（Web 47043、API 44829、DB 47557），专项首轮用 `f-history-probes-uqtxxfkz`（45329、47995、44763），复验用 `f-history-retest-uqtxxfkz`（46103、45387、48195）。三套临时环境及数据卷均已回收，实库用例的 PostgreSQL 容器随用例回收。F 的固定 `m01-profile-f` 继续保留原库。收尾时实际 Web 4386 指向 API 8386，API 就绪，数据库 54376 正常监听。核查产生的正式工资、付款和成本样本仅在临时环境。[固定环境职责](316-dates-and-original-adoption.md#4-固定验收与样本)

## 6 处理顺序与验收边界

优先处理第 1 项。它允许从显示另一所属期的页面办理正式工资。复验应保留正常工资期准备、取消和确认的对照，并核对冲突书签不会在错误月份提示下产生候选或正式记录。其次处理第 2、3 项，分别阻止历史入口转入当前办理、补齐工资封存后的来源变化提示。第 4 至 6 项按准确试算行、税费确认时刻、履行原行补齐原件查询。以上六项均为本轮待处理发现。

本记录覆盖 26 类对象的所列样本。专项复现使用桌面 Chromium 和本地合成税费、银行及总账资料，原生 200% 的证据取自既有工资回归。地区参数核准、外部银行与总账回执、业务方签收沿用二期交付的待办状态。工作区新增核查报告、对照用例、读数及登记，产品版本仍为第 1 节所列提交。[二期交付边界](223-settlement-reconciliation.md) · [本次登记](../governance/registry.json)

[settlement]: ../../internal/bootstrap/payroll_settlement_integration_test.go
[statutory]: ../../internal/bootstrap/payroll_settlement_reconciliation_integration_test.go
[dbprobe]: data/513-payroll-history/testdata/mapping_test.go
[ui]: data/513-payroll-history/history.spec.ts
[trial]: ../../internal/bootstrap/payroll_trial_integration_test.go
[groups]: ../../internal/bootstrap/payroll_groups_integration_test.go
[review225]: ../../internal/bootstrap/payroll_review225_integration_test.go
[allowance]: ../../internal/bootstrap/payroll_allowances_integration_test.go
[plan]: ../../internal/bootstrap/compensation_plan_integration_test.go
[observations]: data/513-payroll-history/observations.json
