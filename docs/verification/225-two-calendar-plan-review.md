# CHNHCM-225 双任职双日历与个人待遇实施方案评审

## 1 受评稿与结论

2026-12-02，Codex 在 `wt-dev-c` 基线 `4dd31593c1c7771902a24dd921d141d60219544f` 上对工作区方案进行了四轮编制与复评。受评正文 SHA-256 为 `f4f30a4ac26914a5cb4d874e59defac71d503295465024ec83fc96f1d7af1f02`。评审通过，可按第 5 节进入实施。第一个产品签收点是许澄同一支付主体下双岗分别归组、两本日历在同月共存、工作台可逐岗复算并查原件。本次产品执行登记为未开始。[受评方案](../archive/plans/225-two-calendar-trial-and-allowances.md) · [方案与执行登记](../governance/registry.json)

取证使用本地 Go 及 SQL、现行对象和页面合同、224 的原始页面数据及独立算例。评审者按不同角色复查每项改动，未另行组织人工会签。产品数据库迁移、浏览器实操和金额权限竞争由实施候选取证。此次文档工作未启动或更新手工验收环境。[221 样本合同](../specs/m10/221-award-delivery-adoption.md#two-calendar-trial) · [一期工作台实测范围](223-payroll-workbench-list.md)

## 2 第一轮 · 路线与业务依赖

初稿并列了待遇、餐补和受限主岗查询，尚未写清哪些上游会影响签收。逐项对照 223 二期里程碑、221 首验及上下文登记，把 C25 至 C27 双岗基本工资列为 M10 首验，预置有效映射即可开始。C28 由 M10 与 X03 另交专业范围，林禾历史映射缺口独立办理。M09、X02 可先做制度和核给，出勤餐补取数等 M07 确认数量。两付款主体的净薪、税费、封存和资金回执留在二期后段，年度预算与一次性奖金沿 222 进入三期。[223 路线图](../plans/223-compensation-payroll-roadmap.md#stage-two) · [上下文登记](../architecture/contexts.json)

按“只有一期授权和两份基本工资”“已确定单价、尚缺天数”“仅原型能展示主岗专业范围”三个前提复评，均能在方案第 1、5 节找到可交的结果、等待的来源和接收责任人。以 M02 原端口核对另一反例，甲公司只有用人用途时，M10 仍须取得 `payroll` 的有效声明及必要绑定才能办理归组。通过。[用途端口](../../internal/contexts/organization/public/legal_purpose.go) · [224 归组路径](../archive/specs/m09/224-compensation-payroll-prototypes.md#hr-pay-groups)

## 3 第二轮 · 对象、存储与原件

一期名单、最近试算、请求重送和客户端返回都使用当期日历 ID。初稿只要求支持双日历和保留旧件，无法判断“按旧链接选四月”会打开哪一本。逐一核对 `Desk`、`Run`、工作台返回赋值和 00070 四处读写后，第 3.1、5 节明确了查询工资期、行上成员日历、不可变日历修订三种身份。相同申请按现权查原候选，修改计划支付日需新候选。[名单和试算筛选](../../internal/contexts/payroll/infra/postgres/desk.go) · [原号校验](../../internal/contexts/payroll/infra/postgres/trial.go) · [客户端返回](../../apps/web/src/features/payroll/Workbench.tsx)

再用同一任职的两笔第 1 版输入和两个上下文的并发 60% 检查初稿。00070 的接收、采用和有效输入均以任职归并，直接增加津贴会冲突。已补上按真实待遇来源及用途连续采用，分配另以任职和计薪用途共同守卫。复评覆盖原月 ID 唯一、回执身份、旧链接、基本工资与津贴并存、跨上下文总量五项，逐项回到代码、DDL 或现行分配合同。又以“另一允许组缺资料”和“排除所需资料缺失”分别推演，取得可选与待补两种结果。通过。[一期存储](../../db/migrations/00070_base_pay_trial.sql) · [分配集合](../architecture/target/10-ddd-and-state-contracts.md#23-计薪归集与结果粒度) · [220 资格和基准](../architecture/220-compensation-payroll-architecture.md#applicability)

## 4 第三轮 · 页面、交互、角色与权限

初稿的 C28 行将“只可读主岗”和“主岗单笔可办”写在同一角色下。逐项读取原型的路由、动作和明细，C28 只有主岗 8,000.00 元、2027-05-10 及归组原件，动作只有查看原件、返回任职。正文已拆成纯查询者、具有主岗办理权的核算员、提交前失权三个用例。现行 `within` 会统一检查工资金额读权，`Map` 还会先取具体任职。新增共享配置入口须按配置权限独立办理，兼具权限者才从个人缺口返回原岗。[C28 原图](../archive/assets/experience/224-payroll/screens/C28.png) · [当前守卫](../../internal/contexts/payroll/infra/postgres/store.go) · [映射入口](../../internal/contexts/payroll/infra/postgres/configuration.go)

复评核对 19 张页面的正常菜单，并从源数据复核 C14 一次保存、C28 唯一获权行、D02 与 D25 的配置动作差异。A23 的推荐顺序回到自己的菜单，A08、A26 随计划整版提交。与一期共享组件对照后，正文补入日期轴、删除记录及日志、字段错误定位、关闭草稿和返回焦点，并列出 100% 与原生 200% 的产品复测路径。通过。[224 菜单](../archive/assets/experience/224-payroll/design/catalog.json) · [C 组原型数据](../archive/assets/experience/224-payroll/design/c-payroll-setup.json) · [012 模板](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-maintenance-templates) · [212 组件与差异](../specs/m09/212-compensation-configuration-pages.md#reference-pages)

## 5 第四轮 · 独立预期、存量升级与交付

初稿只有金额和日期，未写清第二行另有自然日制度，也没有说明第三行只改变哪项安排。现已补足工作日假设、兼岗归组依据及支付日修订。直接用 224 的任职起日和月额重算 **225 正文** 的三行，各岗覆盖量、分母、应计、合计及两列日期全部一致。在内存分别替换兼岗分母、同折算合计、第二组支付日、修订支付日，四个错误样本均被检出。原表保留。另跑 223 的 13 项算例和 224 的 141 组跨图复核，均通过。[223 判定器](data/223-payroll-milestone-review/check_calendars.py) · [13 项算例](data/223-compensation-design/check_examples.py) · [跨图复核](../archive/assets/experience/224-payroll/design/reconcile-samples.py)

可在仓根用 Python 标准库复跑下列核对。取表自 225，独立期望由既有判定器从 C25、C26 的原始资料计算。

```bash
python3 -B - <<'PY'
import json
import re
import runpy
from contextlib import redirect_stdout
from io import StringIO
from pathlib import Path

docs = Path("docs")
plan = (docs / "plans/225-two-calendar-trial-and-allowances.md").read_text()
table = re.search(r"^\| 情形 \| 主岗覆盖[^\n]*(?:\n\|[^\n]+)*", plan, re.M)[0]
screens = json.loads((docs / "assets/experience/224-payroll/design/c-payroll-setup.json").read_text())
check = runpy.run_path(str(docs / "verification/data/223-payroll-milestone-review/check_calendars.py"))["check_samples"]
section = '<a id="two-calendar-trial"></a>\n' + table
check(section, screens)
for before, after in [("8/22", "8/30"), ("8,733.33", "8,800.00"),
                      ("2027-05-12", "2027-05-10"), ("2027-05-14", "2027-05-15")]:
    assert before in section
    try:
        with redirect_stdout(StringIO()):
            check(section.replace(before, after, 1), screens)
    except AssertionError:
        print(f"检出 {before} 改成 {after}")
    else:
        raise AssertionError(f"未检出 {before} 改成 {after}")
PY
```

升级按空库、有数恢复副本和中断续跑交付，逐笔比较一期 2,500.00 元、5,555.56 元的原身份、回执和链接，再次添加同月日历。计划和验证记录分别注明固定环境归属、产品版应跑的 PostgreSQL、Go HTTP、浏览器及并发样本。复评允许先签双岗首验，再分别登记并行项与后续封存的证据。通过。[一期原件](223-basic-pay-save-retest.md) · [升级与保护](../adr/025-greenfield-implementation-policy.md#single-current-implementation) · [各阶段签收](../plans/223-compensation-payroll-roadmap.md#milestone-evidence)

## 6 综合复核

四轮提出的事项均已改入正文并按原场景复评。登记表、在办入口和 223 路线图均可定位到 225。产品经理可按第 1 节分派，开发可按第 3 至 5 节对接，验收人员可按第 6 节逐笔取证。M07 确认数量、X03 计薪归属专业范围及后续真实封存仍各有具名责任及签收条件。[实施次序](../archive/plans/225-two-calendar-trial-and-allowances.md#5-工程交付次序) · [在办入口](../index.md)

本地 `make docs` 的 217 项测试及仓库检查通过。单独复核两份新增文档的 107 处仓内链接及其中 49 处章节锚点，均能定位。`make boundaries` 通过 898 个 Go 文件的导入边界和 206 个源文件的静态 SQL 归属检查。运行目录一致性检查及 `git diff --check`，并核验新文末尾和行末空白，均通过。
