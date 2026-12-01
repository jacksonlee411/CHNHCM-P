"""按实际交付图片、逐轮结果及专题索引汇总复审证据。"""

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
evidence = docs / "verification/data/224-payroll-prototype-rounds"


def load(path):
    return json.loads(path.read_text())


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


initial = load(evidence / "initial.json")
assert digest(evidence / "initial-design.zip") == initial["designArchiveSHA256"]
for before in evidence.glob("before-*.png"):
    assert digest(before) == initial["pages"][before.stem.split("-")[1]]
screens = {}
for path in sorted((atlas / "screens").glob("*.png")):
    assert struct.unpack(">II", path.read_bytes()[16:24]) == (1440, 900)
    screens[path.stem] = digest(path)
assert initial["pages"].keys() <= screens.keys()
titles = {p["id"]: p["title"] for f in design.glob("[a-g]-*.json") for p in load(f)}
assert titles.keys() == screens.keys()
source = (docs / "specs/m09/224-compensation-payroll-prototypes.md").read_text()
plates = source.split("## 7 逐页原型索引")[1].split("## 8 ")[0]
links = re.findall(r"\[([A-G]\d{2}) ([^\]]+)\]\(\.\./\.\./assets/experience/224-payroll/screens/([A-G]\d{2})\.png\)", plates)
assert links == [(key, titles[key], key) for key in sorted(screens)]

changed = [key for key, original in initial["pages"].items() if screens[key] != original]
summary = {"baseline": initial["head"], "assembledUTC": datetime.now(timezone.utc).isoformat(),
           "initialPages": len(initial["pages"]), "changedOriginalPNGs": changed,
           "untouchedOriginalCount": len(initial["pages"]) - len(changed),
           "added": sorted(screens.keys() - initial["pages"].keys()), "finalPages": len(screens), "stages": {}}
previous_end = ""
for stage in "ABCDEFG":
    first = load(evidence / f"{stage}-initial.json")
    final = load(evidence / f"{stage}-final.json")
    again = load(evidence / f"{stage}-integration.json")
    assert previous_end < first["recordedUTC"] < final["recordedUTC"] <= again["recordedUTC"]
    previous_end = final["recordedUTC"]
    assert final["issues"] == again["issues"] == 0 and final["checks"] == again["checks"]
    assert set(r["id"] for r in final["results"]) == {key for key in screens if key.startswith(stage)}
    for original, retest in zip(final["results"], again["results"], strict=True):
        for field in ("id", "checks", "issues", "pngSHA256"):
            assert original[field] == retest[field]
        assert screens[original["id"]] == original["pngSHA256"]
    rounds = sorted((load(path)["recordedUTC"], path) for path in evidence.glob(f"{stage}-*.json"))
    summary["stages"][stage] = {
        "original": sum(key.startswith(stage) for key in initial["pages"]),
        "delivered": final["pages"], "finalChecks": final["checks"], "issues": final["issues"],
        "rounds": {path.stem.split("-")[1]: load(path)["issues"] for _, path in rounds},
        "contactSheetSHA256": digest(evidence / f"{stage}-plates.png")}
summary["finalChecks"] = sum(stage["finalChecks"] for stage in summary["stages"].values())
gallery = load(evidence / "gallery.json")
export = load(evidence / "export.json")
coverage = load(design / "coverage.json")
assert gallery["pagesOpened"] == export["captions"] == len(screens) and export["pixelMatches"] == len(screens) + 1
summary.update(pdfPages=export["pages"], pdfPixelMatches=export["pixelMatches"], sampleChecks=len(load(evidence / "samples.json")),
               galleryJourneys=len(gallery["journeyOrders"]), coverageCases=len(coverage["cases"]),
               objectGroups=sum(len(groups) for groups in coverage["entities"].values()))
sources = load(evidence / "sources-final.json")
workbench = load(evidence / "workbench.json")
assert not sources["errors"] and sources["pages"] == len(screens)
assert workbench["sharedMappingButtons"] == 2 and workbench["sameStableComponent"]
assert sorted(r["effectiveDate"] for r in workbench["sourceAwards"]) == ["2026-11-30", "2027-01-01"]
summary["verifiedLocalSourceComponents"] = sources["localComponents"]
summary["sourceReferenceCorrections"] = len(load(evidence / "sources-initial.json")["errors"])
summary["outputSHA256"] = {name: digest(atlas / name) for name in ("index.html", "overview.png", "payroll-atlas.pdf")}
if len(sys.argv) > 1:
    Path(sys.argv[1]).write_text(json.dumps(summary, ensure_ascii=False, indent=2) + "\n")
print(f"{len(screens)} 张，{len(changed)} 张原图变化，新增 {len(summary['added'])} 张，{summary['finalChecks']} 项最终检查。")
