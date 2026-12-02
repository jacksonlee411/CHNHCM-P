"""用十进制独立复算画面输入与结果，并核对跨图业务身份。"""

from datetime import date, timedelta
from decimal import Decimal, ROUND_HALF_UP
import json
from pathlib import Path
import re
import sys

design = Path(__file__).resolve().parent
pages = {}
for file, title, purpose in json.loads((design / "catalog.json").read_text())["stages"]:
    for page in json.loads((design / f"{file}.json").read_text()):
        pages[page["id"]] = page
checks = []


def number(text):
    return Decimal(re.search(r"[+-]?\d+(?:\.\d+)?", text.replace(",", "").replace("−", "-")).group())


def rows(page, kind, index=0):
    return [x[kind] for x in pages[page]["sections"] if kind in x][index]


def amount(page, field, kind="fields"):
    return number(field_value(page, field, kind))


def field_value(page, field, kind="fields"):
    return next(r[1] for block in pages[page]["sections"] for r in block.get(kind, []) if r[0] == field)


def equal(label, ids, calculated, displayed):
    assert calculated == displayed, (label, calculated, displayed)
    checks.append({"check": label, "pages": ids.split(), "value": str(displayed)})


def shared(label, ids, identifier):
    for id in ids.split():
        assert identifier in json.dumps(pages[id], ensure_ascii=False), (id, identifier)
    checks.append({"check": label, "pages": ids.split(), "reference": identifier})


salary = amount("B03", "个人基本工资（元/月）")
equal("个人月额及原件", "B03 B08", salary, amount("B08", "原约定", "items"))
equal("完整工资期内 10 / 20 天", "B03 D06", salary * 10 / 20, amount("D06", "试算毛薪", "items"))
annual = amount("B04", "个人基本年薪")
equal("年额只在工资行到分", "B04 D07", (annual / 12 * 20 / 30).quantize(Decimal(".01"), rounding=ROUND_HALF_UP), amount("D07", "试算毛薪", "items"))
shared("原办理人从结果未知到原号回执", "B20 B11", "AW-021")
shared("获权核算员从试算行查原核定", "B08 D06", "AW-021")
shared("两段业务时间的同一共享配置", "C23 D28", "MAP-PRO-01")
for id in ("C23", "D28"):
    for business_date in ("2026-11-30", "2027-01-01", "2027-04-01"):
        assert any(business_date in str(r) and "MAP-PRO-01" in str(r) for r in rows(id, "rows")), (id, business_date)
shared("试算到封存及实扣的同一预占", "D10 D11 F28", "RES-APR-21")
gross = sum(number(r[2]) for r in rows("D10", "rows"))
deduction = sum(number(r[3]) for r in rows("D10", "rows"))
tax = sum(number(r[4]) for r in rows("D10", "rows"))
net = sum(number(r[5]) for r in rows("D10", "rows"))
equal("两任职合计毛薪", "D10", gross, amount("D10", "合计毛薪", "items"))
equal("两任职应付净薪", "D10 D11", gross - deduction - tax, net)
equal("封存采用同一净薪", "D10 D11", net, amount("D11", "合计净薪"))
equal("兼岗与主岗只实扣一次", "D10 F28", deduction, sum(number(r[1]) for r in rows("F28", "rows")))
money = [number(r[2]) for r in rows("E05", "rows")]
equal("按已核年额及目标比例", "E05 E16", Decimal(180000) * Decimal(".125"), money[0])
equal("已确认绩效系数", "E05", money[0] * Decimal("1.20"), money[1])
equal("服务月份折算", "E05", money[1] * 9 / 12, money[2])
equal("封顶后授予建议", "E05 E16", min(money[2], amount("E16", "个人上限（元）")), money[3])
pool = [number(r[1]) for r in rows("E06", "items")]
equal("活动预占和授予净占用", "E06", pool[0]-pool[1]-pool[2], pool[3])
equal("预算硬上限缺口", "E05 E06 E08", money[3] - pool[3], amount("E08", "尚需额度", "items"))
equal("比例调减尾分合计", "E09", sum(number(r[2]) for r in rows("E09", "rows")), Decimal("100.00"))
shared("奖金授予、两候选批次及专属收款出处", "E10 D05 D21 E14", "AW-BON-021")
equal("奖金专属资金回执与原授予", "D05 E14", amount("D05", "原确认金额"), number(rows("E14", "rows")[-1][2]))
tax_total, settled, pending = (number(r[1]) for r in rows("F07", "items"))
equal("机构应缴税款的部分实付与余量", "F07", settled+pending, tax_total)
benefits = [number(r[1]) for r in rows("F18", "rows")]
equal("个人与单位保费合计", "F18", sum(benefits[:2]), benefits[2])
supplier = [number(v) for v in rows("F25", "rows")[0][1:]]
equal("供应商已付与待核金额", "F18 F25", supplier[1]+supplier[2], benefits[2])
shared("供应商资金原指令", "F18 F25", "BEN-PM-045")
bank_rows = rows("G02", "rows")
for row in bank_rows:
    equal("工资收款分配 "+row[0], "D10 G02 G04", number(rows("D10", "rows")[0][5])*number(row[2])/100, number(row[3]))
transfer = [number(r[1]) for r in rows("G05", "items")]
equal("部分到账和原号待查", "G03 G05", transfer[1]+transfer[2], amount("G03", "确认净应付", "items"))
recovery = [number(v) for v in rows("G17", "rows")[0][1:]]
equal("超收返还按尚未返还范围", "F19 G17", recovery[1]-recovery[0]-recovery[2], amount("F19", "可返还金额"))
shared("超收返还来源", "F19 G17", "REC-021")
equal("独立成本来源合计", "G09", sum(number(r[2]) for r in rows("G09", "rows")), amount("G09", "人工成本合计", "items"))
equal("分摊各行与来源", "G10", sum(number(r[2]) for r in rows("G10", "rows")), amount("G10", "来源金额", "items"))
for name, original, current, delta in rows("G12", "rows"):
    equal("后继期差额 "+name, "G12", number(current)-number(original), number(delta))

# 从任职生效日、实际月份和两种政策分别算天数，再到当期工资行取金额、支付日。
start = date.fromisoformat(field_value("C14", "计薪开始日"))
end = date.fromisoformat(field_value("C14", "计薪结束日"))
joined = date.fromisoformat(rows("C25", "rows")[1][3])
days = [start + timedelta(days=i) for i in range((end - start).days + 1)]
since_joined = [day for day in days if day >= joined]
workdays = [day for day in days if day.weekday() < 5]
worked = [day for day in workdays if day >= joined]
main, side = rows("C26", "rows")
natural, working = rows("C27", "rows")
def fraction(cell):
    return tuple(map(int, re.search(r"(\d+)\s*/\s*(\d+)", cell).groups()))

equal("主岗整期自然日", "C14 C25 C26", (len(days), len(days)), fraction(main[3]))
equal("兼岗若选自然日组的在岗天数", "C25 C27", (len(since_joined), len(days)), fraction(natural[1]))
for id, cell in (("C26", side[3]), ("C27", working[1])):
    equal("兼岗有效工作日与完整期工作日", "C25 "+id, (len(worked), len(workdays)), fraction(cell))
natural_pay = (number(side[2]) * len(since_joined) / len(days)).quantize(Decimal(".01"), rounding=ROUND_HALF_UP)
working_pay = number(side[2]) * len(worked) / len(workdays)
equal("按已登记的兼岗工作日组折算", "C25 C26", working_pay, number(side[4]))
equal("两份任职同公司四月毛薪", "C25 C26", number(main[2]) + working_pay, amount("C26", "四月应计毛薪", "items"))
equal("误选自然日组少计", "C26 C27", working_pay - natural_pay, Decimal("66.67"))
for payroll_row, assignment, calendar in zip((main, side), rows("C25", "rows"), rows("C25", "rows", 1), strict=True):
    group, calendar_id = payroll_row[1].split(" / ")
    assert group == assignment[1].split(" · ")[0] == calendar[0] and calendar_id == calendar[2].split(" · ")[0]
    equal("沿归组查本期计划支付日 "+group, "C25 C26", calendar[3], payroll_row[5])
equal("两组计划支付日相差天数", "C26 C27", (date.fromisoformat(side[5])-date.fromisoformat(main[5])).days, 5)

# 受限视图与完整图共用主岗行，归组和计算样本须逐列相同。
equal("只获主岗时可见的完整工资行", "C26 C28", rows("C28", "rows"), [main])
equal("到期次日进入制度空档", "A11 A22",
      (date.fromisoformat(field_value("A11", "制度适用末日")) + timedelta(days=1)).isoformat(),
      rows("A22", "rows")[1][0].split(" 至 ")[0])
equal("空档结束次日接续后版", "A22",
      (date.fromisoformat(rows("A22", "rows")[1][0].split(" 至 ")[1]) + timedelta(days=1)).isoformat(),
      field_value("A22", "生效日期"))
jan, gap, successor = rows("B02", "rows")
equal("个人决定的起日与首段制度", "B02", field_value("B02", "生效日期"), jan[0].split(" 至 ")[0])
gap_start, gap_end = map(date.fromisoformat, gap[0].split(" 至 "))
equal("原计划末日次日至后版前一天", "B02",
      (gap_start - timedelta(days=1), gap_end + timedelta(days=1)),
      (date.fromisoformat(jan[0].split(" 至 ")[1]), date.fromisoformat(successor[0].split()[0])))
equal("空档日数与期间内个人额", "B02", ((gap_end-gap_start).days+1, amount("B02", "个人基本工资")), (10, Decimal("13000.00")))
equal("拒绝后查回仅存的原额", "B25 B22", amount("B25", "原个人基本月薪"), amount("B22", "个人基本工资"))
for target in ("B27", "B28"):
    equal("合法保存的实际金额 "+target, "B25 "+target, amount("B25", "个人基本工资（元/月）"), amount(target, "个人基本工资"))

# 按稳定项目逐项重算两个确认分支，比较总额相同时继续追工资单与关账成本。
for id, expected in (("D14", Decimal("-200")), ("D20", Decimal("300")), ("D29", Decimal(0))):
    values = rows(id, "rows", 1)
    assert [r[0].split()[0] for r in values] == ["BASIC", "ALLOW"]
    for item, old, new, delta, source in values:
        assert "修订" in source and "MAP-" in source
        equal("原已确认值到本次值 "+item, id, number(new)-number(old), number(delta))
    equal("本次项目差额合计", id, sum(number(r[3]) for r in values), expected)
for wage, cost, slip in zip(rows("D29", "rows", 1), rows("G24", "rows"), rows("D39", "rows")[:2], strict=True):
    assert wage[0] == cost[0] and wage[0].split()[1] == slip[0]
    equal("工资差额进入对应费用科目 "+wage[0], "D29 G24", tuple(number(v) for v in wage[1:4]), tuple(number(v) for v in cost[2:5]))
    equal("替代工资单列示新项目 "+wage[0], "D29 D39", number(wage[2]), number(slip[1]))
equal("项目相抵后资金无新增", "D29 D39 G24", amount("D29", "本次资金增减"), amount("G24", "新增付款", "items"))
equal("替代单本次补付", "D29 D39", amount("D29", "本次资金增减"), amount("D39", "本次补付", "items"))
equal("替代单净薪", "D29 D39", sum(number(r[2]) for r in rows("D29", "rows", 1)), amount("D39", "应付净薪", "items"))
shared("原发布与替代单", "D22 D39", "SL-RT-02")
shared("替代单新原件", "D22 D39", "SL-RT-03")

equal("预算拨付后才取得可用额", "E06 E07 E08", pool[3]+amount("E07", "本次追加"), amount("E07", "可用额度"))
equal("原缺口与实际追加额", "E07 E08", amount("E08", "尚需额度", "items"), amount("E07", "本次追加"))
award = amount("E23", "本次授予")
equal("经理分配额经原预占进入首次授予", "E07 E23", number(rows("E07", "rows")[0][2]), award)
equal("首次授予与工资侧原额", "E23 D05", award, amount("D05", "原确认金额"))
equal("首次授予与本行后续到账", "E23 E14", award, number(rows("E14", "rows")[-1][2]))
shared("追加额度依据", "E07 E23", "BD-ADD-01")
shared("同一笔预占", "E23 E14 E25", "BD-021")
shared("原分配行", "E07 E23 E10 D05 E14 E24 E25", "GR-01")
shared("名单、授予与工资沿用发薪任职", "E03 E23 D05 E14 E24 E25", "0 号主岗")
shared("授予更正仍指向原奖项", "E10 E14 E24 E25", "AW-BON-021")

receipt = amount("F14", "到账金额")
balance = receipt - amount("F14", "已分配")
allocation = sum(number(r[3]) for r in rows("F14", "rows"))
refund = sum(number(r[3]) for r in rows("F29", "rows"))
for r in rows("F14", "rows") + rows("F29", "rows"):
    assert 0 <= number(r[3]) <= number(r[2]), r
equal("待分配机构款", "F14", balance, amount("F14", "未分配"))
equal("机构款本次分配", "F14", allocation, amount("F14", "本次分配合计"))
equal("归单后所余可分配额", "F14", balance-allocation, amount("F14", "保存后未分配"))
equal("退款对应原分配行", "F14 F29", refund, amount("F29", "到账退款"))
equal("退款后原账户的净实缴", "F14 F29", receipt-refund, amount("F29", "退款后净实缴", "items"))
for identifier in ("SI-CASH-04", "SI-AL-01", "OB-APR-21"):
    shared("回到同一笔原机构款或义务", "F14 F29", identifier)
executed, unsent, unclear = (number(r[2]) for r in rows("G25", "rows"))
equal("部分查证覆盖原未知工资款", "G05 G06 G25", executed+unsent+unclear, amount("G05", "原号待查", "items"))
equal("原指令仍待查的责任金额", "G06 G25", executed+unsent+unclear, amount("G06", "仍待查金额"))
equal("已执行部分只核销本行", "G25", executed, amount("G25", "第 02 行已到账"))
equal("明确未执行后重办的金额上限", "G25", unsent, amount("G25", "可重新安排上限"))
equal("未知部分继续占用", "G25", unclear, amount("G25", "仍未知"))
equal("第一行既有到账保留", "G05 G25", amount("G05", "已到账", "items"), amount("G25", "第 01 行已到账"))
if len(sys.argv) > 1:
    Path(sys.argv[1]).write_text(json.dumps(checks, ensure_ascii=False, indent=2) + "\n")
print(f"{len(checks)} 组来源或金额复核通过。")
