"""独立读取打印版并与交付 PNG 逐像素核对。审阅环境需 pypdfium2 和 Pillow。"""

import hashlib
import json
import re
import sys
from pathlib import Path

import pypdfium2 as pdfium
import pypdfium2.raw as raw
from PIL import Image

design = Path(__file__).resolve().parent
atlas = design.parent
catalog = json.loads((design / "catalog.json").read_text())
journeys = json.loads((design / "coverage.json").read_text())["journeys"]
stages = [json.loads((design / f"{name}.json").read_text()) for name, _, _ in catalog["stages"]]
pages = [p for stage in stages for p in stage]
pdf = pdfium.PdfDocument(atlas / "payroll-atlas.pdf")
assert len(pdf) == len(pages) + 2
digest = lambda data: hashlib.sha256(data).hexdigest()
compact = lambda value: re.sub(r"\s+", "", value)
samples = {"overview", "contents", "A03", "B06", "C06", "D10", "E07", "F07", "G04"}
report = {"engine": "PDFium " + str(pdfium.PDFIUM_INFO), "pages": len(pdf), "pixelMatches": 0, "captions": 0, "stageStartPages": {}, "results": []}
for i in range(len(pdf)):
    page = pdf[i]
    textpage = page.get_textpage()
    text = compact(textpage.get_text_bounded())
    if i == 1:
        columns = [compact(textpage.get_text_bounded(left=x, right=x+540)) for x in (0, 540)]
        for journey in journeys:
            entry = compact(journey["title"] + "→".join(journey["pages"]))
            assert any(entry in column for column in columns), journey["title"]
        report["contentsJourneys"] = len(journeys)
    textpage.close()
    assert page.get_size() == (1080.0, 750.0)
    key = ["overview", "contents"][i] if i < 2 else pages[i - 2]["id"]
    row = {"page": i + 1, "id": key}
    images = list(page.get_objects(filter=[raw.FPDF_PAGEOBJ_IMAGE]))
    if i == 1:
        assert len(images) == 0
        start = 3
        for stage, (_, title, purpose) in zip(stages, catalog["stages"]):
            letter = stage[0]["id"][0]
            assert compact(f"{letter}{title}{purpose}{len(stage)}{start}") in text, title
            report["stageStartPages"][letter] = start
            start += len(stage)
    else:
        assert len(images) == 1 and images[0].get_px_size() == (1440, 900), key
        assert images[0].get_bounds() == (0.0, 75.0, 1080.0, 750.0), key
        obj = images[0].get_bitmap()
        actual = obj.to_pil().convert("RGB").tobytes()
        del obj
        png = atlas / ("overview.png" if i == 0 else f"screens/{key}.png")
        with Image.open(png) as source:
            assert source.size == (1440, 900) and source.convert("RGB").tobytes() == actual, key
        row["rgbSHA256"] = digest(actual)
        report["pixelMatches"] += 1
        if i >= 2:
            assert compact(key + pages[i - 2]["title"]) in text, (key, text)
            assert compact(pages[i - 2]["task"]) in text, (key, "办理说明")
            assert f"{i + 1}/{len(pdf)}" in text, key
            for key_ref in pages[i - 2]["references"]:
                component = catalog["references"][key_ref]["component"]
                assert compact(component) in text, (key, component)
            report["captions"] += 1
    if key in samples:
        bitmap = page.render(scale=0.6)
        raster = bitmap.to_pil().convert("RGB")
        assert raster.getextrema()[0][0] < 100 and raster.getextrema()[0][1] > 220
        row["renderedRGBSHA256"] = digest(raster.tobytes())
        bitmap.close()
    report["results"].append(row)
    page.close()
pdf.close()
report["pdfSHA256"] = digest((atlas / "payroll-atlas.pdf").read_bytes())
if len(sys.argv) > 1:
    Path(sys.argv[1]).write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n")
print(f"{report['pages']} 页，{report['pixelMatches']} 幅位图逐像素一致，{report['captions']} 个图号、中文标题与页码匹配，{len(samples)} 页另行渲染。")
