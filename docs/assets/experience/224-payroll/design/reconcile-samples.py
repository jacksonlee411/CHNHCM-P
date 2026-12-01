"""用十进制独立复算画面输入与结果，并核对跨图业务身份。"""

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
    return next(number(r[1]) for block in pages[page]["sections"] for r in block.get(kind, []) if r[0] == field)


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
shared("提交结果未知到原号回执", "B20 B11 B08 D06", "AW-021")
shared("两段业务时间的同一共享配置", "C23 D28", "MAP-PRO-01")
for id in ("C23", "D28"):
    for date in ("2026-11-30", "2027-01-01", "2027-04-01"):
        assert any(date in str(r) and "MAP-PRO-01" in str(r) for r in rows(id, "rows")), (id, date)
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
if len(sys.argv) > 1:
    Path(sys.argv[1]).write_text(json.dumps(checks, ensure_ascii=False, indent=2) + "\n")
print(f"{len(checks)} 组来源或金额复核通过。")
