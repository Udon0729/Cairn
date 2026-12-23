"""Dependency-free client for the Cairn experiment notebook (Python 3.10+)."""
import datetime
import hashlib
import json
import math
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import warnings


def _now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds")


def _json(value):
    return json.dumps(value, allow_nan=False, ensure_ascii=False, sort_keys=True)


def _write(path, value):
    temp = path.with_suffix(".tmp")
    with temp.open("x", encoding="utf-8") as stream:
        stream.write(_json(value) + "\n")
        stream.flush()
        os.fsync(stream.fileno())
    temp.replace(path)


def _version():
    try:
        def git(*args):
            return subprocess.check_output(["git", *args], stderr=subprocess.DEVNULL,
                                           timeout=5, text=True).strip()
        revision = git("rev-parse", "HEAD")
        return revision + (" (dirty)" if git("status", "--porcelain") else "")
    except (OSError, subprocess.SubprocessError):
        return None


def _lab_host(host):
    # Installed together with the shared client. No hostname assumptions on the owner host.
    path = Path.home() / ".local/share/papers-lab/client/lab-hosts"
    try:
        return host in path.read_text(encoding="utf-8").splitlines()
    except FileNotFoundError:
        return False


def _call(action, data=None):
    lab = _lab_host(socket.gethostname().split(".")[0])
    client = (Path.home() / ".local/share/papers-lab/client" if lab
              else Path.home() / "Projects/papers/.local/bin") / "cairn-mcp"
    cmd = [os.environ.get("CAIRN_MCP") or os.environ.get("PAPERS_MCP") or str(client)]
    if lab:
        cmd.append("--lab")
    message = {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {
        "name": "cairn_experiment_" + action, "arguments": {"json": _json(data)} if data else {}
    }}
    # Keep experimental data out of the process list.
    reply = json.loads(subprocess.check_output(cmd, input=_json(message) + "\n",
                                               timeout=30, text=True))
    if "error" in reply:
        raise RuntimeError(reply["error"]["message"])
    result = reply["result"]
    value = json.loads(result["content"][0]["text"])
    if result.get("isError"):
        raise RuntimeError(value["error"])
    return value


class Experiment:
    """One attempt. Use a fresh run ID for each seed, configuration or retry."""

    def __init__(self, study, run, *, variant=None, code=None, hardware="", reservation="",
                 command="", environment="", dataset_version=""):
        for key in (study, run):
            if not re.fullmatch("[a-z0-9][a-z0-9_-]{0,63}", key):
                raise ValueError("Invalid study or run ID")
        self.ref = {"study": study, "run": run}
        self.host = socket.gethostname().split(".")[0]
        folder = "papers-lab" if _lab_host(self.host) else "papers"
        self.directory = Path.home() / ".local/share" / folder / "runs" / study / run
        self.variant = variant or run
        self.code = code
        self.hardware = hardware
        self.reservation = reservation
        # Explicit sanitized inputs only. Never copy argv, environment variables or credentials.
        self.provenance = {k: v for k, v in dict(command=command, environment=environment,
                           datasetVersion=dataset_version).items() if v}
        self._params = {}
        self._metrics = {}
        self._files = []
        self._finish = None
        self._open = False
        self._start = None
        self.rev = 0
        self.queued = False

    def __enter__(self):
        study = next((s for s in _call("studies")["studies"]
                      if s["study"] == self.ref["study"]), None)
        if not study:
            raise ValueError("Study not available. Create it and check lab sharing first.")
        if study.get("gate") in ("proposal", "interpret"):
            raise RuntimeError("Use cairn_explore to bind a plan or interpret outstanding results before starting.")
        self.metric = study["metric"]
        self.code = self.code or _version()
        self.directory.mkdir(mode=0o700, parents=True, exist_ok=False)
        for part in ("logs", "results", "figures", "notes"):
            (self.directory / part).mkdir(mode=0o700)
        self.logfile = self.directory / "logs/run.log"
        self.result = self.directory / "results/metrics.json"
        self._open = True
        self.started = _now()
        return self

    def _active(self):
        if not self._open or self._finish is not None:
            raise RuntimeError("Use the open context before finish()")

    def config(self, **settings):
        self._active()
        if self._start:
            raise RuntimeError("Set configuration before start() or log()")
        _json(settings)
        self._params.update(settings)

    def _event(self, **data):
        with self.logfile.open("a", encoding="utf-8") as out:
            out.write(_json({"time": _now(), **data}) + "\n")

    def _record(self, patch):
        request = dict(**self.ref, base=self.rev, **patch)
        _write(self.directory / "last-request.json", request)
        result = _call("record", request)
        if result.get("queued"):
            self.queued = True
            self.rev += 1
            warnings.warn("Queued on lab host. Verify pending and read back before relying on it.")
        else:
            self.rev = result["rev"]

    def start(self):
        self._active()
        if self._start:
            return
        plan = dict(host=self.host, variant=self.variant, config=_json(self._params), **self.provenance)
        _write(self.directory / "plan.json", {**self.ref, **plan})
        self._event(event="start", code=self.code, **plan)
        patch = dict(**plan, directory=str(self.directory), log=str(self.logfile),
                     state="running", started=self.started, hardware=self.hardware,
                     reservation=self.reservation)
        if self.code:
            patch["code"] = self.code
        self._start = "sending"
        self._record(patch)
        self._start = "sent"

    def log(self, **metrics):
        self._active()
        if not metrics or any(type(n) not in (int, float) or not math.isfinite(n)
                              for n in metrics.values()):
            raise ValueError("Use finite numeric metrics")
        self.start()
        self._event(event="metrics", metrics=metrics)
        self._metrics.update(metrics)

    def artifact(self, path):
        self._active()
        source = Path(path)
        if source.is_symlink() or not source.is_file():
            raise ValueError("Expected an existing regular file")
        dest = self.directory / ("figures" if source.suffix.lower() in
                                 (".pdf", ".png", ".svg", ".jpg", ".jpeg") else "notes") / source.name
        if source.resolve() != dest.resolve():
            with source.open("rb") as src, dest.open("xb") as dst:
                shutil.copyfileobj(src, dst)
        relative = dest.relative_to(self.directory).as_posix()
        self._files.append(relative)
        self._event(event="artifact", path=relative, bytes=dest.stat().st_size)
        return dest

    def finish(self, *, expected, actual, missing, exit_code, summary, next_step=""):
        """Supply counts and process status checked by the caller."""
        self._active()
        if any(type(n) is not int or n < 0 for n in (expected, actual, missing)) or type(exit_code) is not int:
            raise ValueError("Counts must be nonnegative integers and exit_code an integer")
        if not summary.strip():
            raise ValueError("Provide a result summary")
        self.start()
        self._finish = dict(expected=expected, actual=actual, missing=missing, exitCode=exit_code,
                            summary=summary, next=next_step)

    def _close(self, exc):
        if self._start == "sending":
            return
        if not self._start:
            self.start()
        outcome = dict(self._finish or {})
        ended = _now()
        score = self._metrics.get(self.metric)
        if exc or outcome.get("exitCode", 0) != 0:
            state = "failed"
            if exc:
                outcome = {"summary": type(exc).__name__}
            if not outcome.get("next"):
                outcome["next"] = "Inspect the run log and retry with a new ID."
        elif (outcome.get("expected", 0) > 0 and outcome["actual"] == outcome["expected"]
              and outcome["missing"] == 0 and score is not None and self.code):
            state = "completed"
        else:
            state = "unverified"
            if not outcome.get("next"):
                outcome["next"] = "Verify counts, exit code, primary metric, summary and code revision."
        data = dict(metrics=self._metrics, started=self.started, ended=ended, **outcome)
        if score is not None:
            data["score"] = score
        _write(self.result, data)
        self._event(event="end", state=state, **data)
        self._record(dict(**data, state=state, result=str(self.result), artifacts=self._files,
                          digest=hashlib.sha256(self.result.read_bytes()).hexdigest()))
        if state == "unverified":
            warnings.warn("Incomplete evidence. Run recorded as unverified.")

    def __exit__(self, kind, exc, tb):
        try:
            self._close(exc)
        except Exception as error:
            if exc is None:
                raise
            warnings.warn("Could not save failure to Cairn: " + str(error))
        finally:
            self._open = False
        return False
