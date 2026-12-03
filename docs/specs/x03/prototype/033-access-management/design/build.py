"""Generate the offline gallery from the registered plan and its original PNGs."""

import argparse
import json
import re
from dataclasses import asdict
from html import escape
from pathlib import Path

from catalog import AREAS, GROUPS, JOURNEYS, KEYWORDS, NOTES, TITLES


DESIGN = Path(__file__).resolve().parent
GALLERY = DESIGN.parent
PLAN = GALLERY.parents[3] / "archive/plans/033-access-management-prototype-design.md"
IMAGE_LINK = re.compile(r"\[([^\[\]\n]*)\]\([^()\s]*?/033-access-management/((?:pages/)?[\w-]+\.png)\)")
REVIEW = re.compile(r'^<a id="review-([0-9]+[a-z]?)"></a>$', re.M)


def plain(text):
    # The reader shows the published text locally. Hyperlinks and originals
    # remain available in the linked, authoritative Markdown record.
    text = re.sub(r"!?\[([^\[\]]*)\]\([^()\s]+\)", r"\1", text)
    return text.replace("**", "").replace("`", "").strip()


def record_body(markdown):
    blocks = []
    for paragraph in markdown.strip().split("\n\n"):
        if not paragraph.strip() or paragraph.startswith("[本项图册]"):
            continue
        if paragraph.startswith("|"):
            rows = [line.strip().strip("|").split("|") for line in paragraph.splitlines() if line.startswith("|")]
            table = []
            for index, row in enumerate(rows):
                if index == 1 and all(re.fullmatch(r"\s*:?-+:?\s*", cell) for cell in row):
                    continue
                tag = "th" if index == 0 else "td"
                cells = "".join(f"<{tag}>{escape(plain(cell))}</{tag}>" for cell in row)
                table.append(f"<tr>{cells}</tr>")
            blocks.append('<div class="record-table"><table>' + "".join(table) + "</table></div>")
        else:
            blocks.append("<p>" + escape(plain(paragraph)) + "</p>")
    return "\n".join(blocks)


def read_reviews(source):
    matches = list(REVIEW.finditer(source))
    business_section = source.index("### 5.3 业务权限生效")
    records = {}
    for index, match in enumerate(matches):
        end = matches[index + 1].start() if index + 1 < len(matches) else len(source)
        section = source[match.end():end].split("\n### ", 1)[0].strip()
        title_match = re.search(r"\*\*\d+[a-z]?　(.+?)。\*\*", section)
        if not title_match:
            raise ValueError(f"复核记录缺少标题 {match[1]}")
        title = re.sub(r"（\d{4}-\d{2}-\d{2}）$", "", title_match[1])
        records[match[1]] = dict(title=title, management=match.start() < business_section, html=record_body(section))
    if len(records) != len(matches):
        raise ValueError("逐轮记录锚点重复")
    return records


def build_data():
    source = PLAN.read_text()
    records = read_reviews(source)
    gallery_chapter = source.split("## 2 原型图集", 1)[1].split("## 3 ", 1)[0]
    captions = {}
    for match in IMAGE_LINK.finditer(gallery_chapter + "\n" + source):
        label, path = match.groups()
        captions.setdefault(path, []).append(label)
    files = {p.relative_to(GALLERY).as_posix() for p in GALLERY.rglob("*.png")}
    if set(captions) != files:
        raise ValueError(f"计划与目录图片不一致 {set(captions) ^ files}")

    plates = []
    for path, labels in captions.items():
        key = Path(path).stem
        code = key.split("-", 1)[0]
        title = TITLES.get(key) or re.sub(r"^(图\s*)?\d+[a-z]?\s+", "", labels[0])
        plates.append(dict(id=key, group=code, file=path, title=title, note=NOTES.get(key, "")))
    plates.sort(key=lambda plate: plate["group"])
    keys = {plate["id"] for plate in plates}
    if len(keys) != len(plates) or (TITLES.keys() | NOTES.keys()) - keys:
        raise ValueError("图名冲突或图注指向不存在的原图")
    if set(GROUPS) != {p["group"] for p in plates} or not records.keys() <= GROUPS.keys():
        raise ValueError("图组或复核记录缺少对应原图")

    groups = {}
    for code, group in GROUPS.items():
        if group.area not in AREAS:
            raise ValueError(f"未登记的浏览入口 {group.area}")
        reviews = [code] if code in records else [r for r in records if r.startswith(code)]
        menu = group.menu
        if group.area in ("账号", "角色", "授权") and code != "01":
            menu = f"设置 → 安全管理 → {group.area} → {menu}"
        groups[code] = {**asdict(group), "menu": menu, "reviews": reviews, "keywords": KEYWORDS.get(code, "")}
    for path in JOURNEYS:
        steps = [key for key, _label in path.steps]
        if len(steps) != len(set(steps)) or set(steps) - keys:
            raise ValueError(f"办理路径的原图重复或缺失 {path.key}")
    return dict(areas=AREAS, groups=groups, plates=plates, records=records,
                shared={"20-saved-award": ["21a"]}, journeys=[asdict(path) for path in JOURNEYS])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    data = build_data()
    html = (DESIGN / "gallery.tmpl").read_text()
    html = html.replace("@@CSS@@", (DESIGN / "gallery.css").read_text().rstrip())
    html = html.replace("@@JS@@", (DESIGN / "gallery.js").read_text().rstrip())
    payload = json.dumps(data, ensure_ascii=False, separators=(",", ":")).replace("<", "\\u003c")
    html = html.replace("@@DATA@@", payload)
    output = GALLERY / "index.html"
    if args.check:
        if not output.is_file() or output.read_text() != html:
            raise SystemExit("033 图册与来源不一致，请运行 design/build.py")
    else:
        output.write_text(html)
    management = sum(r["management"] for r in data["records"].values())
    print(f"033 图册 · {len(data['plates'])} 张原图 · {management} 条管理复核 · {len(JOURNEYS)} 条路径")


if __name__ == "__main__":
    main()
