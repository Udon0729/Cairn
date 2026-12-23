"""Install the two static browser dependencies without npm."""
from pathlib import Path
import base64
import hashlib
import io
import re
import tarfile
import urllib.request

packages = [
    ("lucide-static", "1.94.0", "g/BZwgqPboPZwtf7CUJgHCK//zBBzVB4xbFRSBEgY6vad5fFY+YkgIWvRtsxQHnW8QM1WlAkrL/wD48xk8QmuQ==",
     r"icons/[\w-]+\.svg"),
    ("pdfjs-dist", "6.5.438", "vg8Pw1x+AFKy4AMDvhuWl5cOYV8d698UoEANoFFhc79hqXDnZQqnOXoxw3HG907WHOg1JYOvLhP756boddFxpA==",
     r"legacy/build/pdf(?:\.worker)?\.min\.mjs|(?:cmaps|standard_fonts|wasm)/[\w.-]+"),
]
for name, version, digest, allowed in packages:
    dest = Path(".local/assets") / name
    url = f"https://registry.npmjs.org/{name}/-/{name}-{version}.tgz"
    with urllib.request.urlopen(url, timeout=60) as response:
        payload = response.read()
    if hashlib.sha512(payload).digest() != base64.b64decode(digest):
        raise ValueError(f"Invalid digest for {name}")
    with tarfile.open(fileobj=io.BytesIO(payload)) as tar:
        for item in tar:
            path = item.name.removeprefix("package/")
            if item.isfile() and (re.fullmatch(allowed, path) or path == "LICENSE"):
                target = dest / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(tar.extractfile(item).read())
    print(f"{name} {version} verified")
