"""Inspect a trusted manuscript ZIP or compare it with a Cairn backup. No extraction."""
import argparse
import hashlib
import json
from pathlib import Path
import stat
import sys
from zipfile import BadZipFile, ZIP_DEFLATED, ZIP_STORED, ZipFile


def inventory(path, *, upload):
    if upload and path.stat().st_size > 32 * 1024**2:
        raise ValueError("Upload exceeds 32 MiB")
    with ZipFile(path) as archive:
        entries = archive.infolist()
        if len(entries) > 3000 or sum(e.file_size for e in entries) > 128 * 1024**2:
            raise ValueError("Archive exceeds 3000 entries or 128 MiB expanded")
        files = {}
        seen = set()
        for item in entries:
            name = item.filename
            parts = name.removesuffix("/").split("/")
            if (item.orig_filename != name or "\\" in name or ":" in parts[0]
                    or any(p in ("", ".", "..", "__proto__", "constructor", "prototype")
                           for p in parts)
                    or any(ord(c) < 32 for c in name)
                    or stat.S_ISLNK(item.external_attr >> 16)
                    or item.flag_bits & 1 or item.compress_type not in (ZIP_STORED, ZIP_DEFLATED)):
                raise ValueError(f"Unsupported entry {name!r}")
            if name.removesuffix("/") in seen:
                raise ValueError(f"Duplicate entry {name!r}")
            seen.add(name.removesuffix("/"))
            if item.is_dir():
                continue
            digest = hashlib.sha256()
            with archive.open(item) as src:
                for chunk in iter(lambda: src.read(1024**2), b""):
                    digest.update(chunk)
            files[name] = digest.hexdigest()
        return files


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("backup", type=Path, nargs="?")
    parser.add_argument("--main", required=True, help="Exact path inside the source ZIP")
    args = parser.parse_args()
    source = inventory(args.source, upload=True)
    if args.main not in source or not args.main.endswith(".tex"):
        raise ValueError("Expected a .tex main file at the specified path")
    manifest = json.dumps(source, sort_keys=True).encode()
    result = dict(files=len(source), manifest_sha256=hashlib.sha256(manifest).hexdigest(),
                  status="inspected")
    if args.backup:
        backup = inventory(args.backup, upload=False)
        result.update(status="match" if source == backup else "different",
                      missing=sorted(source.keys() - backup.keys()),
                      added=sorted(backup.keys() - source.keys()),
                      changed=sorted(k for k in source.keys() & backup.keys()
                                     if source[k] != backup[k]))
    print(json.dumps(result))
    return int(result["status"] == "different")


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, BadZipFile, RuntimeError) as error:
        sys.exit(f"Cannot verify manuscript ZIP. {error}")
