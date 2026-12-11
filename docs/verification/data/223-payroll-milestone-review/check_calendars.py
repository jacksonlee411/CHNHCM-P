"""从 C25、C26 的原始任职和月额，独立核对 221 首验表的三个文档样本。"""

import json
from calendar import monthrange
from datetime import date, timedelta
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path


DOCS = Path(__file__).resolve().parents[3]


def wage(monthly, start, days, unit):
    covered = sum(day >= start for day in days)
    amount = (monthly * covered / len(days)).quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)
    return f"{covered}/{len(days)} {unit}，{amount:,.2f} 元", amount


def check_samples(contract, screens):
    contract_section = contract.split('<a id="two-calendar-trial"></a>')[1].split("\n## ")[0]
    table = [line.strip("|").split("|") for line in contract_section.splitlines() if line.startswith("|")]
    _, _, *samples = table
    pages = {page["id"]: page["sections"] for page in screens}
    assignments = next(block["rows"] for block in pages["C25"] if block.get("title") == "任职与工资组")
    payroll = next(block["rows"] for block in pages["C26"] if block.get("title") == "工资明细（元）")
    main_start, side_start = (date.fromisoformat(row[3]) for row in assignments)
    main_rate, side_rate = (Decimal(row[2].replace(",", "")) for row in payroll)
    main_date, side_date = (date.fromisoformat(row[5]) for row in payroll)
    year, month = main_start.year, main_start.month
    days = [date(year, month, day) for day in range(1, monthrange(year, month)[1] + 1)]
    weekdays = [day for day in days if day.weekday() < 5]
    main_label, main_pay = wage(main_rate, main_start, days, "自然日")

    # 原例的 15 日为周六；修订样本假定紧邻的周五是最近的工作日。
    revised_date = side_date - timedelta(days=1)
    assert (side_date.isoweekday(), revised_date.isoweekday()) == (6, 5)
    arrangements = [
        (weekdays, "工作日", side_date),
        (days, "自然日", date(2027, 5, 12)),
        (weekdays, "工作日", revised_date),
    ]
    for row, (calendar, unit, payment_date) in zip(samples, arrangements, strict=True):
        label, *observed = (cell.strip() for cell in row)
        side_label, side_pay = wage(side_rate, side_start, calendar, unit)
        expected = [main_label, side_label, f"{main_pay + side_pay:,.2f} 元", str(main_date), str(payment_date)]
        assert observed == expected, f"{label}：文稿 {observed}，独立复算 {expected}"
        print(f"{label}　{expected[2]}　{main_date} / {payment_date}")


if __name__ == "__main__":
    contract = (DOCS / "specs/m10/221-award-delivery-adoption.md").read_text()
    screens = json.loads((DOCS / "archive/assets/experience/224-payroll/design/c-payroll-setup.json").read_text())
    check_samples(contract, screens)
