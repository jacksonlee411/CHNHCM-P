"""Expose the complete local candidate tree for the duration of a comparison."""
from contextlib import contextmanager
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from ci_coverage import git, run


@contextmanager
def working_candidate(base_ref, root):
    flags = run('git', 'ls-files', '-v', '-z', cwd=root).split(b'\0')
    if any(item and (item[:1].islower() or item[:1] == b'S') for item in flags):
        raise ValueError('索引隐藏了工作树文件，无法确认受测内容')
    if run('git', 'ls-files', '--unmerged', '-z', cwd=root):
        raise ValueError('请先解决候选中的合并冲突')
    status = run('git', '--no-optional-locks', 'status', '--porcelain=v1', '-z', '--no-renames', '--untracked-files=all', cwd=root)
    head = git('rev-parse', 'HEAD', root=root)
    base = git('rev-parse', '--verify', '--end-of-options', base_ref + '^{commit}', root=root)
    if not status:
        yield dict(base=base, head=head, tree=git('rev-parse', head + '^{tree}', root=root), dirty=False), None
        return

    # Stage into a temporary index and keep uncommitted objects out of the repository.
    with tempfile.TemporaryDirectory(prefix='chnhcm-ci-index-') as folder:
        index = Path(folder) / 'index'
        objects = Path(folder) / 'objects'
        objects.mkdir()
        source = git('rev-parse', '--path-format=absolute', '--git-path', 'index', root=root)
        shutil.copyfile(source, index)
        alternates = git('rev-parse', '--path-format=absolute', '--git-path', 'objects', root=root)
        if os.environ.get('GIT_ALTERNATE_OBJECT_DIRECTORIES'):
            alternates += os.pathsep + os.environ['GIT_ALTERNATE_OBJECT_DIRECTORIES']
        env = dict(os.environ, GIT_INDEX_FILE=str(index), GIT_OBJECT_DIRECTORY=str(objects),
                   GIT_ALTERNATE_OBJECT_DIRECTORIES=alternates)
        subprocess.run(['git', 'add', '-A', '--', '.'], cwd=root, env=env, check=True)
        tree = run('git', 'write-tree', cwd=root, env=env).decode().strip()
        yield dict(base=base, head=head, tree=tree, dirty=True), env
