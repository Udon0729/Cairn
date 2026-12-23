"""Check the proposed Git operations using temporary local fixtures only."""
import os
from pathlib import Path
import subprocess
import tempfile


def verify(directory):
    root = Path(directory)
    env = {
        "HOME": directory,
        "PATH": os.environ["PATH"],
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_ALLOW_PROTOCOL": "file",
        "GIT_AUTHOR_NAME": "Fixture",
        "GIT_COMMITTER_NAME": "Fixture",
        "GIT_AUTHOR_EMAIL": "fixture@example.invalid",
        "GIT_COMMITTER_EMAIL": "fixture@example.invalid",
    }

    def git(repo, *args, data=None, status=0):
        result = subprocess.run(
            ["git", "--no-pager", "-C", repo, *args], input=data, env=env,
            capture_output=True, timeout=15,
        )
        assert result.returncode == status, (args, result.stderr)
        return result.stdout

    cloud = root / "cloud.git"
    cache = root / "cache.git"
    editor = root / "editor"
    git(root, "init", "--bare", "--initial-branch=master", cloud)
    git(root, "clone", cloud, editor)
    for name, content in {
        "intro.tex": b"Original\n",
        "appendix.tex": b"Cloud only\n",
        "figure.pdf": b"Initial figure",
    }.items():
        (editor / name).write_bytes(content)
    git(editor, "add", ".")
    git(editor, "commit", "-m", "Base")
    git(editor, "push", "origin", "master")
    git(root, "init", "--bare", cache)

    def fetch():
        git(cache, "fetch", "--no-tags", cloud, "refs/heads/master")
        return git(cache, "rev-parse", "FETCH_HEAD").decode().strip()

    def candidate(parent, path, data):
        git(cache, "read-tree", parent)
        blob = git(cache, "hash-object", "-w", "--stdin", data=data).decode().strip()
        git(cache, "update-index", "--add", "--cacheinfo", "100644", blob, path)
        tree = git(cache, "write-tree").decode().strip()
        return git(cache, "commit-tree", tree, "-p", parent, "-m", "Reviewed").decode().strip()

    def send(commit, status=0):
        return git(cache, "push", cloud, commit + ":refs/heads/master", status=status)

    base = fetch()
    (editor / "intro.tex").write_text("Revised in Cloud\n")
    git(editor, "commit", "-am", "Introduction")
    git(editor, "push", "origin", "master")
    tip = fetch()
    local = {
        "intro.tex": git(cache, "show", base + ":intro.tex"),
        "figure.pdf": b"\x00\xfe\xff",
        "notes.tex": b"Never transfer",
    }
    assert git(cache, "show", tip + ":figure.pdf") == git(cache, "show", base + ":figure.pdf")
    staged = dict(local)
    staged["intro.tex"] = git(cache, "show", tip + ":intro.tex")
    assert staged["intro.tex"] == b"Revised in Cloud\n"
    assert "appendix.tex" not in staged and staged["notes.tex"] == local["notes.tex"]

    env["GIT_INDEX_FILE"] = str(root / "candidate.index")
    approved = candidate(tip, "figure.pdf", staged["figure.pdf"])
    assert git(cache, "diff", "--name-only", tip, approved) == b"figure.pdf\n"
    assert git(cache, "rev-list", "--parents", "-n", "1", approved).decode().split() == [approved, tip]
    send(approved)
    assert fetch() == approved
    assert git(cloud, "ls-tree", "--name-only", approved) == b"appendix.tex\nfigure.pdf\nintro.tex\n"
    assert git(cloud, "show", approved + ":appendix.tex") == b"Cloud only\n"
    for path in ("intro.tex", "figure.pdf"):
        assert git(cloud, "show", approved + ":" + path) == staged[path]

    ours = candidate(approved, "intro.tex", b"New writing\n")
    theirs = candidate(approved, "intro.tex", b"Collaborator\n")
    send(theirs)
    send(ours, status=1)
    assert fetch() == theirs

    (root / "base").write_text("one\ntwo\nthree\n")
    (root / "ours").write_text("local\ntwo\nthree\n")
    (root / "theirs").write_text("one\ntwo\nremote\n")
    merge = ("merge-file", "-p", "ours", "base", "theirs")
    assert git(root, *merge) == b"local\ntwo\nremote\n"
    (root / "theirs").write_text("cloud\ntwo\nthree\n")
    git(root, *merge, status=1)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        verify(directory)
    print("Local Git fixtures passed for path selection, linear history, concurrency and merging.")
