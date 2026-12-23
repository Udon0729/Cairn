"""Portable, private Cairn archives. Never extract over a live workspace."""
from contextlib import closing
import hashlib
import json
import os
from pathlib import Path
import re
import sqlite3
import sys
import tempfile
import zipfile

DATABASES = ('profiles.sqlite', 'experiments.sqlite', 'library.sqlite')
FILE = re.compile(r'(?:meta|history|build|pdf-history|preflight|proposal)\.json|latest\.pdf|[a-f0-9-]{36}\.(?:zip|pdf|synctex\.gz)|preview-[a-f0-9-]{36}-(?:original|proposed)\.pdf')


def require(value):
    if not value:
        raise ValueError('Invalid or incomplete Cairn archive')


def copy_stream(src, dest=None):
    digest = hashlib.sha256()
    while chunk := src.read(1024 * 1024):
        digest.update(chunk)
        if dest:
            dest.write(chunk)
    return digest.hexdigest()


def snapshot(src, dest):
    with closing(sqlite3.connect(src.as_uri() + '?mode=ro', uri=True)) as db, \
            closing(sqlite3.connect(dest)) as out:
        db.backup(out)
        if src.name == 'experiments.sqlite':
            out.execute('PRAGMA secure_delete=ON')
            for table in ('push_queue', 'push_devices', 'push_config', 'git_checks'):
                out.execute('DELETE FROM ' + table)
            out.commit()
            out.execute('VACUUM')
        require(out.execute('PRAGMA integrity_check').fetchone() == ('ok',))


def create(root, target, projects):
    manifest = {'version': 1, 'projects': projects, 'files': {}}
    with tempfile.TemporaryDirectory() as work, zipfile.ZipFile(target, 'x', zipfile.ZIP_DEFLATED, compresslevel=2) as out:
        def put(file, key):
            require(file.is_file() and not file.is_symlink())
            with file.open('rb') as src, out.open(key, 'w', force_zip64=True) as dst:
                manifest['files'][key] = copy_stream(src, dst)
        for name in DATABASES:
            snapshot(root / name, Path(work) / name)
            put(Path(work) / name, name)
        for p in projects:
            require(re.fullmatch('[0-9a-f]{24}', p['id']))
            folder = root / p['id']
            require(not folder.is_symlink())
            history = json.loads((folder / 'history.json').read_bytes())
            require(history[0]['hash'] == p['hash'])
            p['source'] = history[0]['key'] + '.zip'
            for item in history:
                require(re.fullmatch('[a-f0-9-]{36}', item['key']) and (folder / (item['key'] + '.zip')).is_file())
            for file in sorted(folder.iterdir()):
                if FILE.fullmatch(file.name):
                    put(file, p['id'] + '/' + file.name)
            require(json.loads((folder / 'history.json').read_bytes()) == history)
        out.writestr('manifest.json', json.dumps(manifest, ensure_ascii=False))


def verify(archive, dest=None):
    with zipfile.ZipFile(archive) as z:
        m = json.loads(z.read('manifest.json'))
        names = z.namelist()
        require(m['version'] == 1 and len(set(names)) == len(names))
        require(set(names) == set(m['files']) | {'manifest.json'})
        require(set(DATABASES) <= set(names))
        ids = set()
        for p in m['projects']:
            uid = p['id']
            require(re.fullmatch('[a-f0-9]{24}', uid) and uid not in ids)
            require(re.fullmatch('[a-f0-9-]{36}\\.zip', p['source']) and uid + '/' + p['source'] in names)
            require(uid + '/history.json' in names)
            ids.add(uid)
        if dest:
            dest.mkdir(mode=0o700)
        for name, expected in m['files'].items():
            prefix, _, leaf = name.partition('/')
            require(name in DATABASES or (prefix in ids and FILE.fullmatch(leaf)))
            with z.open(name) as src:
                if dest:
                    path = dest / name
                    path.parent.mkdir(exist_ok=True)
                    with path.open('xb') as dst:
                        actual = copy_stream(src, dst)
                else:
                    actual = copy_stream(src)
            require(actual == expected)
        if dest:
            (dest / 'manifest.json').write_text(json.dumps(m))
        return len(ids)


if __name__ == '__main__':
    os.umask(0o077)
    command, *args = sys.argv[1:]
    if command == 'create':
        root, target = map(Path, args)
        create(root, target, json.load(sys.stdin))
        print(verify(target))
    elif command == 'verify':
        print(verify(Path(args[0])))
    elif command == 'unpack':
        archive, dest = map(Path, args)
        verify(archive)
        print(verify(archive, dest))
    elif command == 'mount':
        mount = Path(args[0])
        require(mount.is_absolute() and mount != Path('/') and mount.resolve() == mount and mount.is_mount())
    else:
        raise SystemExit('verify ARCHIVE | unpack ARCHIVE NEW_DIRECTORY')
