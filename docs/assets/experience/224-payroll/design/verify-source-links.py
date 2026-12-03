"""核对原型图注、实际图册与本地留存的组件编号及观察层级。"""

import json
from pathlib import Path
import re
import sys

design = Path(__file__).resolve().parent
atlas = design.parent
evidence = atlas.parents[2] / "verification/data/224-payroll-prototype-rounds"
local = json.loads((evidence / "local-sources.json").read_text())["localComponents"]
catalog = json.loads((design / "catalog.json").read_text())
html = (atlas / "index.html").read_text()
payload = json.loads(re.search(r'<script type="application/json" id="atlas">(.+?)</script>', html).group(1))
gallery = {p["id"]: p for p in payload["pages"]}
errors = []
for key, observed in local.items():
    ref = catalog["references"][key]
    assert observed["component"] == ref["component"] == payload["references"][key]["component"]
    if "levels" in observed:
        level = {"记录页": "component-detail", "控制页": "run-control-not-executed", "搜索页": "search-page"}[ref["observed"]]
        assert level in observed["levels"], (key, level)
registers = {"tax": "GPCN_TAX_REG", "social": "GPCN_PHFSI_REG"}
for file, _, _ in catalog["stages"]:
    for page in json.loads((design / f"{file}.json").read_text()):
        id = page["id"]
        refs = page["references"]
        if gallery[id]["refs"] != refs:
            errors.append([id, "HTML 与逐图来源不一致"])
        if gallery[id]["task"] != page["task"]:
            errors.append([id, "HTML 的办理说明与逐图设计不一致"])
        route_keys = catalog["routes"][page["route"]][2].split()
        contracts = [catalog["blueprints"][key] for key in route_keys + page.get("blueprints", [])]
        if [path for _, path in gallery[id]["blueprints"]] != contracts:
            errors.append([id, "HTML 中的对象合同与逐图设计依据不一致"])
        for key in refs:
            component = catalog["references"][key]["component"]
            if page["route"] in registers and component in registers.values() and component != registers[page["route"]]:
                errors.append([id, f"{component} 被引用在 {page['route']} 页面，应对应 {registers[page['route']]}"])
report = {"localComponents": len(local), "pages": len(gallery), "errors": errors}
if len(sys.argv) > 1:
    Path(sys.argv[1]).write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
print(f"{len(local)} 个本地组件，{len(gallery)} 张图注，{len(errors)} 项不符。")
for id, issue in errors:
    print(id, issue)
if errors:
    raise SystemExit(1)
