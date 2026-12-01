"""复核 224 评审留存的只读原件和合成验收算例。"""

import json
import unittest
from datetime import date, timedelta
from decimal import ROUND_HALF_UP, Decimal
from pathlib import Path


class PayrollReviewExamples(unittest.TestCase):
    def test_shared_mapping_evidence(self):
        record = json.loads(Path(__file__).with_name("4380.json").read_text())
        sources = sorted(record["sources"], key=lambda source: source["sequence"])
        dated_sources = [
            (source["sequence"], source["action"], source["effectiveDate"], source["from"], source["until"])
            for source in sources
        ]
        self.assertEqual(
            dated_sources,
            [
                (1, "CORRECT", "2026-11-30", "2026-11-30", "2027-01-01"),
                (2, "ADJUST", "2027-01-01", "2027-04-01", "2027-05-01"),
            ],
        )
        components = {source["componentId"] for source in sources}
        self.assertEqual(components, {"92f2bb8c-56ef-465b-92f1-ab4f19170737"})
        self.assertEqual({source["plan"] for source in sources}, {"PRO-M"})
        self.assertEqual({source["originalHTTP"] for source in sources}, {200})
        self.assertEqual(len({source["awardRevision"] for source in sources}), 2)
        roles = {role["account"]: role for role in record["roles"]}
        self.assertEqual(roles["admin"]["mappingButtons"], 2)
        self.assertEqual(roles["reader"]["mappingButtons"], 0)
        self.assertEqual(roles["admin"]["issues"], roles["reader"]["issues"])

    def test_two_calendars_in_one_entity(self):
        start = date(2027, 4, 1)
        end = date(2027, 5, 1)
        secondary_start = date(2027, 4, 21)
        days = [start + timedelta(days=n) for n in range((end - start).days)]
        weekdays = [day for day in days if day.weekday() < 5]
        cases = [
            (days, 10, 30, "733.33", "7533.33"),
            (weekdays, 8, 22, "800.00", "7600.00"),
        ]
        for calendar, covered, denominator, secondary_gross, combined_net in cases:
            with self.subTest(days_in_period=denominator):
                active_days = sum(day >= secondary_start for day in calendar)
                self.assertEqual((active_days, len(calendar)), (covered, denominator))
                prorated = Decimal(2200) * active_days / len(calendar)
                gross = prorated.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)
                self.assertEqual(gross, Decimal(secondary_gross))
                self.assertEqual((8000 - 1000) + (gross - 200), Decimal(combined_net))

    def test_only_confirmed_results_advance_the_baseline(self):
        cases = [
            ([(10500, True), (10300, True)], [500, -200], [(0, 10300), (10000, 300), (10500, -200)]),
            ([(10500, False), (10300, True)], [300], [(0, 10300), (10000, 300)]),
        ]
        for revisions, expected_changes, payments in cases:
            with self.subTest(revisions=revisions):
                last_confirmed = 10000
                changes = []
                for full_amount, confirmed in revisions:
                    if confirmed:
                        changes.append(full_amount - last_confirmed)
                        last_confirmed = full_amount
                self.assertEqual(changes, expected_changes)
                self.assertEqual(sum(changes), 300)
                for paid, expected_balance in payments:
                    self.assertEqual(last_confirmed - paid, expected_balance)

    def test_same_gross_different_items(self):
        original = {"BASIC": 8000, "ALLOW": 2300}
        revised = {"BASIC": 8200, "ALLOW": 2100}
        changes = {item: revised[item] - amount for item, amount in original.items()}
        self.assertEqual(changes, {"BASIC": 200, "ALLOW": -200})
        self.assertEqual(sum(revised.values()), 10300)
        self.assertEqual(sum(changes.values()), 0)


if __name__ == "__main__":
    unittest.main()
