"""独立复算 CHNHCM-223 文档中的合成金额及适用条件。"""

from decimal import Decimal, ROUND_HALF_UP
from itertools import product


def cents(value):
    return value.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)


def check(label, observed, expected):
    if observed != expected:
        raise ValueError(f"{label} 得到 {observed}，预期 {expected}")
    print(f"{label}　{observed}")


salary = Decimal("100000") / 12
check("月薪切片", cents(Decimal("5000") * 10 / 20), Decimal("2500.00"))
check("年薪保留原精度", cents(salary * 20 / 30), Decimal("5555.56"))
check("提前舍入的对照", cents(cents(salary) * 20 / 30), Decimal("5555.55"))
check("岗位全职当量", cents(Decimal("8000.25") * Decimal("0.58")), Decimal("4640.15"))
check("按确认出勤计餐补", Decimal("25.50") * 22, Decimal("561.00"))
check("两种比例基准", (10000 // 10, (10000 + 2000) // 10), (1000, 1200))
check("完整事件毛薪与净薪", (8000 + 2000, 8000 + 2000 - 1000), (10000, 9000))
check("连续确认和直接确认", (10500 - 10000, 10300 - 10500, 10300 - 10000), (500, -200, 300))

target = Decimal("180000") * Decimal(".125")
performance = target * Decimal("1.2")
prorated = performance * 9 / 12
award = min(prorated, 20000)
check("目标、绩效、期间、封顶与缺口", (target, performance, prorated, award, award - 19000),
      (22500, 27000, 20250, 20000, 1000))
check("父池拨付后的余额和子池可退额度", (10000 - 6000, 6000 - 5000), (4000, 1000))
check("预占转授予的前后可用额", (10000 - 6000 - 0, 10000 - 0 - 6000), (4000, 4000))

allowed_pairs = {("甲", "研发"), ("乙", "销售")}
matches = [pair in allowed_pairs for pair in product(("甲", "乙"), ("研发", "销售"))]
check("四种任职组合", matches, [True, False, False, True])
check("六月末与七月初分别核对资格", (("甲", "研发") in allowed_pairs, ("乙", "研发") in allowed_pairs),
      (True, False))
