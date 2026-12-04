"""Check the source workspace suffix on a pull request title (CHNHCM-005)."""
import json
import os
from pathlib import Path
import re


SUFFIX = re.compile(r'\(([a-z]+)\)\Z')


def validate_title(title, branch, registry):
    main = registry['main']['branch']
    workspaces = {row['branch'].removeprefix('wt-dev-') for row in registry['fixed_branches']}
    workspaces.add(main)
    suffix = SUFFIX.search(title)
    if not suffix or suffix[1] not in workspaces or not title[:suffix.start()].strip():
        raise ValueError('标题须含主题，并以半角括号标明源工作区，例如「修复目录查询(f)」。')
    previous = SUFFIX.search(title[:suffix.start()].rstrip())
    if previous and previous[1] in workspaces:
        raise ValueError('标题末尾只填写一个源工作区。')

    # These markers are used by fixed branches, their named trials and delivery branches.
    marker = re.search(r'(?:^|/)wt-dev-([a-z])(?=$|[-/])', branch)
    if not marker:
        marker = re.search(r'[-/]([a-z])\Z', branch)
    expected = marker[1] if marker else None
    if branch == main:
        expected = main
    if expected in workspaces and suffix[1] != expected:
        raise ValueError(f'源分支所属工作区为 {expected}，标题应以 ({expected}) 结尾。')


if __name__ == '__main__':
    pr = json.loads(Path(os.environ['GITHUB_EVENT_PATH']).read_text())['pull_request']
    registry = json.loads((Path(__file__).resolve().parents[1] / 'docs/governance/registry.json').read_text())
    try:
        validate_title(pr['title'], pr['head']['ref'], registry)
    except ValueError as error:
        raise SystemExit(str(error))
