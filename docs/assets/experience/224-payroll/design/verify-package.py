"""核对各批次留存的原图摘要、当前逐页 PNG、导出件和原型走查。"""

import hashlib
import json
from datetime import datetime, timezone
from pathlib import Path
import re
import struct
import sys

design = Path(__file__).resolve().parent
atlas = design.parent
docs = atlas.parents[2]
history = docs / "verification/data/224-payroll-prototype-rounds"
revision = docs / "verification/data/224-payroll-prototype-revision"
policy_access = docs / "verification/data/224-payroll-policy-access"
core = docs / "verification/data/224-payroll-core-decisions"
evidence = docs / "verification/data/224-payroll-maintenance-alignment"


def load(path):
    return json.loads(path.read_text())


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def archived_plates():
    initial = load(history / "initial.json")
    previous = load(history / "summary.json")
    assert digest(history / "initial-design.zip") == initial["designArchiveSHA256"]
    for before in history.glob("before-*.png"):
        assert digest(before) == initial["pages"][before.stem.split("-")[1]]
    plates = {}
    previous_end = ""
    for stage, counts in previous["stages"].items():
        first = load(history / f"{stage}-initial.json")
        final = load(history / f"{stage}-final.json")
        again = load(history / f"{stage}-integration.json")
        assert previous_end < first["recordedUTC"] < final["recordedUTC"] <= again["recordedUTC"]
        previous_end = final["recordedUTC"]
        assert len(final["results"]) == final["pages"] == counts["delivered"]
        assert final["issues"] == again["issues"] == counts["issues"] == 0
        assert final["checks"] == again["checks"] == counts["finalChecks"]
        assert digest(history / f"{stage}-plates.png") == counts["contactSheetSHA256"]
        for original, retest in zip(final["results"], again["results"], strict=True):
            assert all(original[k] == retest[k] for k in ("id", "checks", "issues", "pngSHA256"))
            assert original["id"] not in plates and original["id"].startswith(stage)
            plates[original["id"]] = original["pngSHA256"]
    assert len(plates) == previous["finalPages"]
    assert set(initial["pages"]) <= plates.keys()
    assert sorted(k for k, v in initial["pages"].items() if plates[k] != v) == sorted(previous["changedOriginalPNGs"])
    assert sorted(plates.keys() - initial["pages"].keys()) == previous["added"]
    return plates


def archived_revision(directory, previous, sheets):
    summary = load(directory / "summary.json")
    current = {}
    for stage, counts in summary["stages"].items():
        final = load(directory / f"{stage}-final.json")
        assert final["issues"] == 0 and final["checks"] == counts["finalChecks"]
        assert digest(sheets[stage] / f"{stage}-plates.png") == counts["contactSheetSHA256"]
        current.update((r["id"], r["pngSHA256"]) for r in final["results"])
    assert len(current) == summary["finalPages"]
    assert sorted(k for k in previous if previous[k] != current[k]) == summary["changedOriginalPNGs"]
    assert sorted(current.keys() - previous.keys()) == summary["added"]
    return current


revision_plates = archived_revision(revision, archived_plates(), dict.fromkeys("ABCDEFG", revision))
prior_sheets = {stage: policy_access if stage in "ABC" else revision for stage in "ABCDEFG"}
access_plates = archived_revision(policy_access, revision_plates, prior_sheets)
core_sheets = {stage: core if stage in "ABDE" else prior_sheets[stage] for stage in "ABCDEFG"}
previous = archived_revision(core, access_plates, core_sheets)
screens = {}
for path in sorted((atlas / "screens").glob("*.png")):
    with path.open("rb") as png:
        assert struct.unpack(">II", png.read(24)[16:24]) == (1440, 900), path
    screens[path.stem] = digest(path)
assert previous.keys() <= screens.keys()
titles = {p["id"]: p["title"] for f in design.glob("[a-g]-*.json") for p in load(f)}
assert titles.keys() == screens.keys()
source = (docs / "specs/m09/224-compensation-payroll-prototypes.md").read_text()
plates = source.split("## 7 逐页原型索引")[1].split("## 8 ")[0]
links = re.findall(r"\[([A-G]\d{2}) ([^\]]+)\]\(\.\./\.\./assets/experience/224-payroll/screens/([A-G]\d{2})\.png\)", plates)
assert links == [(key, titles[key], key) for key in sorted(screens)]
changed = sorted(key for key, original in previous.items() if screens[key] != original)
stages = {}
for stage in "ABCDEFG":
    final = load(evidence / f"{stage}-final.json")
    expected = sorted(key for key in screens if key.startswith(stage))
    assert final["stage"] == stage and final["viewport"] == [1440, 900] and final["native200"] == [640, 450, 2]
    assert final["pages"] == len(expected) and [r["id"] for r in final["results"]] == expected
    assert final["issues"] == 0 and sum(r["checks"] for r in final["results"]) == final["checks"]
    for row in final["results"]:
        assert not row["issues"] and row["pngSHA256"] == screens[row["id"]], row["id"]
    sheet_dir = evidence if stage in "AC" else core_sheets[stage]
    if sheet_dir != evidence:
        assert all(screens[key] == previous[key] for key in expected)
    stages[stage] = {
        "original": sum(k.startswith(stage) for k in previous),
        "delivered": len(expected), "finalChecks": final["checks"], "issues": final["issues"],
        "contactSheetSHA256": digest(sheet_dir / f"{stage}-plates.png")
    }
coverage = load(design / "coverage.json")
modules = {m["id"]: m for m in load(docs / "architecture/target/data/business-modules.json")}
for module, groups in coverage["entities"].items():
    assert set(groups) == {row[0] for row in modules[module]["entities"]}, module
    assert all(ids and set(ids) <= screens.keys() for ids in groups.values())
for case, values in coverage["cases"].items():
    assert values["pages"] and set(values["pages"]) <= screens.keys(), case
    label = case.replace("-", "-AC-")
    line = next(line for line in source.splitlines() if line.startswith(f"| [{label}]"))
    assert re.findall(r"screens/([A-G]\d{2})\.png", line) == values["pages"], case
gallery = load(evidence / "gallery.json")
assert gallery["journeyDescriptionsChecked"] == len(coverage["journeys"])
export = load(evidence / "export.json")
assert gallery["pagesOpened"] == export["captions"] == len(screens)
assert gallery["journeyOrders"] == [{"key": j["key"], "stops": j["pages"]} for j in coverage["journeys"]]
assert export["contentsJourneys"] == len(coverage["journeys"])
assert export["pages"] == len(screens)+2 and export["pixelMatches"] == len(screens)+1
assert [r["id"] for r in export["results"]] == ["overview", "contents", *sorted(screens)]
output = {name: digest(atlas / name) for name in ("index.html", "overview.png", "payroll-atlas.pdf")}
assert output == {"index.html": gallery["gallerySHA256"], "overview.png": gallery["overviewSHA256"], "payroll-atlas.pdf": export["pdfSHA256"]}
sources = load(evidence / "sources.json")
assert not sources["errors"] and sources["pages"] == len(screens)
architecture = docs / "architecture/target/diagrams"
for name in ("m10", "c02-payroll-concepts"):
    [rendered] = load(revision / f"{name}-diagram.json")["diagrams"]
    assert rendered["status"] == "rendered" and rendered["file"] == f"{name}.mmd"
    assert rendered["sourceSha256"] == digest(architecture / rendered["file"])
    assert rendered["svgSha256"] == digest(architecture / f"{name}.svg")
samples = load(evidence / "samples.json")
assert all(sample["pages"] and set(sample["pages"]) <= screens.keys() for sample in samples)
workbench = load(history / "workbench.json")
assert workbench["sharedMappingButtons"] == 2 and workbench["sameStableComponent"]
assert sorted(r["effectiveDate"] for r in workbench["sourceAwards"]) == ["2026-11-30", "2027-01-01"]
record = load(docs / "governance/registry.json")["governance"]["verification_records"]
core_first = load(core / "baseline.json")
assert core_first["pages"] == len(access_plates) and len(core_first["checks"]) == 4
assert all(not row["passed"] for row in core_first["checks"])
baseline = next(r["base_commit"] for r in record if r["path"].endswith("/224-payroll-maintenance-alignment.md"))
first = load(evidence / "baseline.json")
assert first["commit"] == baseline and first["pages"] == len(previous)
assert len(first["checks"]) == 5 and all(not row["passed"] for row in first["checks"])
configuration = load(evidence / "configuration.json")
maintenance = load(evidence / "maintenance.json")
assert maintenance["prototypeSHA256"] == configuration["prototypeSHA256"]
assert maintenance["desktop"] == configuration["desktop"] and maintenance["native200"] == configuration["native200"]
assert len(maintenance["scenarios"]) >= 9 and not maintenance["errors"]
assert configuration["prototypeSHA256"] == digest(docs / "specs/m09/prototype/compensation-configuration.html")
assert configuration["desktop"] == [1440, 900, 1] and configuration["native200"] == [640, 450, 2]
assert configuration["scenarios"] and not configuration["errors"]
assert configuration["adminRoutes"] >= len(configuration["scenarios"])
summary = {
    "baseline": baseline, "assembledUTC": datetime.now(timezone.utc).isoformat(),
    "initialPages": len(previous), "changedOriginalPNGs": changed, "untouchedOriginalCount": len(previous)-len(changed),
    "added": sorted(screens.keys()-previous.keys()), "finalPages": len(screens), "stages": stages,
    "finalChecks": sum(s["finalChecks"] for s in stages.values()),
    "pdfPages": export["pages"], "pdfPixelMatches": export["pixelMatches"], "sampleChecks": len(samples),
    "galleryJourneys": len(gallery["journeyOrders"]), "nativeGalleryViews": gallery["nativeSampleViews"],
    "coverageCases": len(coverage["cases"]), "objectGroups": sum(len(groups) for groups in coverage["entities"].values()),
    "verifiedLocalSourceComponents": sources["localComponents"], "outputSHA256": output,
    "configurationPrototypeSHA256": configuration["prototypeSHA256"],
    "maintenanceScenarios": len(maintenance["scenarios"]),
    "configurationScenarios": len(configuration["scenarios"]), "configurationAdminRoutes": configuration["adminRoutes"]
}
if len(sys.argv) > 1:
    Path(sys.argv[1]).write_text(json.dumps(summary, ensure_ascii=False, indent=2) + "\n")
print(f"{len(screens)} 张，{len(changed)} 张原图变化，新增 {len(summary['added'])} 张，{summary['finalChecks']} 项最终检查。")
