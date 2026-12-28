"""Read the Git trees and source files used to plan a candidate's checks."""
from contextlib import contextmanager
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import subprocess
import tempfile

from ci_impact import docs_path, numbered_plan, passive_evidence, project_skill_entry

ROOT = Path(__file__).resolve().parents[1]
SHA = re.compile(r'^[0-9a-f]{40}$')
SELECTION_DIRS = ('.github', 'api', 'apps', 'cmd', 'db', 'deploy', 'internal', 'packages', 'tests')


def run(*args, cwd=ROOT, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env, stderr=subprocess.PIPE)


def git(*args, root=ROOT):
    return run('git', *args, cwd=root).decode().strip()


def changed_paths(base, head, root=ROOT, *, env=None):
    if not SHA.fullmatch(base) or not SHA.fullmatch(head):
        raise ValueError('invalid diff endpoints')
    # Without rename detection each entry has exactly one path and both modes.
    raw = run('git', 'diff', '--raw', '--no-renames', '--ignore-submodules=none', '-z', base, head, '--', cwd=root, env=env)
    entries = iter(raw.split(b'\0')[:-1])
    paths, regular = [], True
    for metadata in entries:
        path = os.fsdecode(next(entries))
        paths.append(path)
        modes = set(metadata[1:].split()[:2])
        if modes - {b'000000', b'100644', b'100755'}:
            regular = False
        if b'100755' in modes and (numbered_plan(path) or project_skill_entry(PurePosixPath(path))
                                   or passive_evidence(path, ())):
            regular = False
    return paths, regular


def tree_entries(ref, root, env, folders=()):
    listing = run('git', 'ls-tree', '-rz', ref, '--', *folders, cwd=root, env=env)
    for entry in listing.split(b'\0')[:-1]:
        metadata, path = entry.split(b'\t', 1)
        mode, _, oid = metadata.split()
        yield os.fsdecode(path), mode, oid


def read_blobs(files, root, env):
    with tempfile.TemporaryFile() as requests:
        requests.writelines(oid + b'\n' for _, _, oid in files)
        requests.seek(0)
        with subprocess.Popen(['git', 'cat-file', '--batch'], cwd=root, env=env, stdin=requests,
                              stdout=subprocess.PIPE) as batch:
            for name, mode, oid in files:
                header = batch.stdout.readline().split()
                if len(header) != 3 or header[:2] != [oid, b'blob']:
                    raise ValueError('missing candidate blob: ' + name)
                data = batch.stdout.read(int(header[2]))
                if batch.stdout.read(1) != b'\n':
                    raise ValueError('incomplete candidate blob: ' + name)
                yield name, mode, data
            if batch.wait():
                raise subprocess.CalledProcessError(batch.returncode, batch.args)


@contextmanager
def selection_inputs(base, head, root, *, env=None):
    paths, regular = changed_paths(base, head, root, env=env)
    files = []
    has_links = False
    for name, mode, oid in tree_entries(head, root, env, SELECTION_DIRS):
        if mode not in (b'100644', b'100755'):
            has_links = True
            if mode != b'120000':
                continue
            # Resolve against Git objects only, never against the host filesystem.
            target = subprocess.check_output(['git', 'cat-file', '--batch-check', '--follow-symlinks', '-z'],
                                             input=os.fsencode(head + ':' + name) + b'\0', cwd=root, env=env)
            fields = target.partition(b'\n')[0].split()
            if len(fields) != 3 or fields[1] != b'blob':
                continue
            oid = fields[0]
        files.append((name, mode, oid))
    # Read the blobs themselves. Ignored workspace output and archive export
    # attributes must not change the sources or tests visible to the selector.
    with tempfile.TemporaryDirectory(prefix='chnhcm-ci-sources-') as folder:
        tree = Path(folder)
        for name, _, data in read_blobs(files, root, env):
            target = tree / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        # A pure description needs no source traversal. Runtime consumers may
        # depend on an opaque symlink or gitlink, so keep full coverage there.
        if has_links and any(not docs_path(path) for path in paths):
            regular = False
        yield paths, regular, tree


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
        if Path(source).exists():
            shutil.copyfile(source, index)
        alternates = git('rev-parse', '--path-format=absolute', '--git-path', 'objects', root=root)
        if os.environ.get('GIT_ALTERNATE_OBJECT_DIRECTORIES'):
            alternates += os.pathsep + os.environ['GIT_ALTERNATE_OBJECT_DIRECTORIES']
        env = dict(os.environ, GIT_INDEX_FILE=str(index), GIT_OBJECT_DIRECTORY=str(objects),
                   GIT_ALTERNATE_OBJECT_DIRECTORIES=alternates)
        # Keep scratch index writes and their notifications local to this preview.
        local_git = ['git', '-c', 'core.splitIndex=false', '-c', 'core.hooksPath=' + os.devnull]
        subprocess.run([*local_git, 'add', '-A', '--', '.'], cwd=root, env=env, check=True)
        tree = run(*local_git, 'write-tree', cwd=root, env=env).decode().strip()
        yield dict(base=base, head=head, tree=tree, dirty=True), env
