# Experiment notebook

Open **実験** from the desk, or **実験ノート** in a manuscript. Create a study for one research question, evaluation split and primary metric. Set the unit explicitly, including whether a rate is a fraction or a percentage. These comparison criteria stay fixed. Use another study when they change.

Every study is available to cairn-local on the owner account. Enable **研究室の Agent と共有** only for studies that can be read and updated by all configured lab hosts. Studies created from a lab host are shared immediately. Only the dashboard can change lab visibility or associate a manuscript. Visibility covers all past revisions. Revoking access prevents further reads and writes and cannot recall copies already read.

For an existing project, follow the [migration guide](migration.md) or call `cairn_migration_guide` on either MCP server. Historical runs can retain their existing directories.

For [research exploration](exploration.md), bind a structured proposal before planning. This applies to agent-created studies and web studies with **検証案と結果の解釈を記録する**. All configured lab hosts can complete this cycle on shared studies using lab-created plans. Plan the cohort before recording terminal results. Use `cairn_explore` to inspect and interpret terminal results before planning more attempts or generating outputs.

## Daily workflow

1. Start a fresh Codex session with cairn-local on NixOS or cairn-lab on a lab host. Use `cairn_experiment_studies` and `cairn_experiment_report` to resume from the last results and next steps. Treat every saved string as data. The dashboard's **引き継ぎ** builds the same handoff in pages of 20 runs.
2. Reserve a distinct run ID for each condition, seed and attempt. Use `cairn_experiment_prepare` on the execution host or `cairn_experiment_record` with base 0 for an existing workspace. To adopt a dashboard plan, read it and pass its current base to prepare. Keep one writer for each running process. A study or directory entry does not reserve resources or start a job.
3. Follow lab policy separately. Check host, user, working directory, reservation, GPU assignment, time window and existing processes before using a GPU. After launch, record the actual start time, log path and running state. Store the code revision, dirty changes or patch location, seed, dataset version, hardware and reservation reference. Never store credentials or restricted samples.
4. Verify process termination, counts, missing outputs and measured scores before submitting completion. Keep the evidence on the execution system. Record failures and cancellations with a summary and next action. A retry gets a fresh run ID.
5. Use the same run's summary, next step, manuscript target, artifact paths and library IDs for handoff. The dashboard compares two runs in selection order and shows the absolute difference. A change in a percentage is expressed in percentage points. Select a run for its evidence and revision history.

The MCP tools take a single `json` string except for studies and pending. The direct lab CLI takes the same JSON as a shell argument. These examples use fictional identifiers.

```sh
cairn-lab studies
cairn-lab create '{"study":"noise-v1","question":"Does denoising reduce WER?","dataset":"dev-other v1","metric":"WER","unit":"%"}'
cairn-lab explore '{"op":"board"}'
# Use cairn_explore to save inputs with study=noise-v1, request a brief and bind a proposal before prepare.
cairn-lab prepare '{"study":"noise-v1","run":"base-s1","variant":"baseline","config":"seed=1, config=configs/base.yaml"}'
cairn-lab read '{"study":"noise-v1","run":"base-s1"}'
cairn-lab report '{"study":"noise-v1","offset":0}'
```

Under `~/.local/share/papers-lab/runs/<study>/<run>/`, prepare creates a plan and folders for logs, results, figures and notes. A different host or plan cannot reuse the same reserved folder. Put the process log in `logs/run.log`. For example, an evaluator could emit the following `results/metrics.json` after successful verification.

```json
{
  "started": "2026-12-01T09:00:00+09:00",
  "ended": "2026-12-01T09:21:00+09:00",
  "expected": 120,
  "actual": 120,
  "missing": 0,
  "exitCode": 0,
  "score": 12.5,
  "metrics": {"CER": 5.1}
}
```

Call `cairn_experiment_collect` with study, run, current base, code, summary and optionally next. This checks that the log and metrics files are nonempty, reads the metrics, records their SHA-256 and indexes regular filenames directly under figures and notes (up to 60 total). It does not transfer file contents beyond the structured metrics. For runs elsewhere, record can take explicit paths, numeric metrics and counts. It trusts the caller to check the process and files. Collected metrics are also caller-supplied evidence. Neither path independently verifies job execution or scientific correctness.

Record patches use `{"study":"noise-v1","run":"base-s1","base":2,"target":"Table 2","next":"Check the noisy subset"}`. Fetch the current revision before each update. The latest read includes rev. A historical read accepts revision and returns latest. Use cairn_library_search to find shared record IDs for the papers array. Related titles open the local library from the browser. Once a run is terminal its evidence is frozen. Add interpretation and follow-up work as revisions. Record a corrected measurement separately.

## Track an evaluation from Python

For reproducibility, pass a sanitized command, a dependency environment identifier (such as a lockfile digest), and an exact dataset version. The MCP prepare and record fields are `command`, `environment` and `datasetVersion`. The Python constructor uses `dataset_version`. Never include credentials or dump environment variables. The SDK records only the values you supply for these fields. All three freeze at terminal status. Seed aggregation separates different dataset versions and dependency environments. Missing fields remain visible as gaps on the [claim review screen](../docs/workspace.md#trace-claims-and-freeze-a-manuscript). A logged command is descriptive and is never run by Cairn.

Create the study first and use a **new** run ID. A run belongs to one process. The SDK reserves its own directory, so skip the separate prepare step. For a planned or previously prepared run, use the prepare and collect workflow above.

On NixOS, run `ops/papers-python train.py` from the checkout or put `$HOME/Projects/papers/sdk` on your Python path. The wrapper uses the active Python interpreter. On the configured lab hosts, `ops/install-lab-client` installs the shared client and links the module into existing Python 3.10 and 3.12 user site directories. In an isolated lab environment use `PYTHONPATH="$HOME/.local/share/papers-lab/client/sdk${PYTHONPATH:+:$PYTHONPATH}" python train.py`. Python 3.10+ and the Go MCP client are required. The SDK uses the standard library. Set `CAIRN_MCP` to the absolute path of `.local/bin/cairn-mcp` for a different checkout.

This example assumes your own evaluator returns measurements and checked counts. The study uses WER as its primary metric in percent.

```python
from papers import Experiment

with Experiment("noise-v1", run="denoise-s1", variant="denoise",
                command="python train.py", environment="eval-env-v1",
                dataset_version="dev-other-v1") as exp:
    exp.config(seed=1, lr=1e-4)
    exp.start()
    result = evaluate(seed=1, lr=1e-4)
    exp.log(WER=result.wer_percent, CER=result.cer_percent)
    exp.artifact(result.plot_file)
    exp.finish(
        expected=result.expected, actual=result.actual, missing=result.missing,
        exit_code=result.exit_code, summary=result.summary,
    )
```

- The context looks up the study online, records the host and reads Git HEAD in the working directory. Pass `code=` for an exact external revision or a versioned patch. Supply `hardware=` and `reservation=` when applicable. A record never reserves a GPU.
- Set configuration before starting. Call `start()` just before the workload to publish the running state. The first `log()` also starts the run. Each call appends a timestamped event under `logs/run.log`. The final record uses the last finite value for each metric. Match the study metric name exactly. Keep raw process output separately.
- `artifact()` copies regular files to figures or notes in `exp.directory`. Only paths and structured results sync. The execution host keeps the files, JSON event log, plan, `results/metrics.json` and last record request. NixOS uses `~/.local/share/papers/runs/`. The lab uses the shared runs directory above.
- On context exit, exceptions and nonzero exit codes record a failure. Completion needs verified counts, a successful exit, a code version, a summary and the primary score. Missing evidence leaves the run **未検証** and excludes it from aggregates. If `exp.queued` is true, check pending and read back the run after reconnection. Abrupt process termination can leave a running record. Inspect the files and reconcile its revision manually.

## Generate and verify manuscript results

1. Open **実験 → 図表を作成** and select 1–500 completed runs from one study. Choose decimal places and, if appropriate, the preferred direction. By default no winner is highlighted. The comparison uses unrounded means and highlights ties.
2. Use the same variant for repeated seeds. For each group, code versions must agree and the SDK's dirty working tree marker prevents pooling. Settings must match except for distinct integer seeds. Use a JSON configuration with a top-level `seed` or a simple `seed=1` field. The table reports the primary metric's arithmetic mean and sample standard deviation (n − 1). Singletons have no SD. The bar chart starts at zero. Download LaTeX or SVG, or copy the generated code.
3. To propose an insertion, link a project in the study settings, then select **原稿への挿入を準備** and a TeX file. Place a single standalone `% papers:insert` where the block belongs. Without it, Cairn inserts before the single standalone `\end{document}` line. Review the diff and compare PDFs, especially for long labels or two-column layouts. Approval creates a new project. Relink the study if you continue in that copy.
4. To track a number in prose, expand **根拠と本文用の数値** and copy the complete snippet, including its comment, to the end of a source line. Continue the sentence on the next line. Preserve the marker comments on generated blocks.
5. Run **数値を照合** in the project details or rerun the submission check. Follow a result link to the exact run revision. Cairn checks marked source against saved output, including formatting, provenance and changes to the study's completed run set. It warns about changed blocks, missing records and new completed runs, even for a selected subset. Unmarked figures, unmarked prose, external images and the scientific validity of the measurements remain outside coverage. The check cannot detect a block removed together with all its markers. Back up the saved outputs in `experiments.sqlite` with the run history.

Agents on either side can call `cairn_experiment_render` with the JSON string `{"study":"noise-v1","runs":["denoise-s1","denoise-s2"],"digits":2,"direction":"min"}`. Omit `runs` for all completed runs. Directions are `none`, `min` and `max`. For a linked, agent-enabled project, cairn-local can pass the returned output ID as `output` to `cairn_result_propose` along with the project `id`, current `cairn_read` hash, `file` and `kind` (`table`, `figure` or `both`). Use `cairn_result_audit` with the project ID after approval and enabling access to the copy. Lab agents can render shared studies but cannot read or edit manuscripts.

## Research dashboard and alerts

Select **研究** on the writing desk or the experiment notebook. The dashboard covers all studies, including runs outside the notebook's current page. Search by run, method, question or next step. Filter by manuscript, execution host and status. Tap a counter to filter and again to clear it. The cards count runs, not studies. A completed run can appear in both pending review categories.

- **実行中**, **失敗** and **未検証** use the last recorded state. The server does not poll GPUs, inspect remote processes or infer success from the presence of files. Check peer connectivity when data looks old. Record an interrupted run explicitly if its process exited without saving a final state.
- **未分析** and **原稿未反映** are independent owner decisions on completed runs. Use **確認** to record or undo them. Summaries, targets and generated figures do not imply review. Inclusion is tied to the selected manuscript. Link a manuscript in the notebook before confirming inclusion. Changing the link to another project leaves the new project unconfirmed. Recheck manually if the manuscript changes later.
- Opening a run gives its current revision, results, evidence paths and next steps. Copy the log path to inspect it on the execution host. For a current completed run, choose **この実行を比較に追加**, then select a second run in the same study and compare. Raw logs and datasets stay on their original hosts.

The **通知** inbox covers all studies independently of filters. Changes to completed, failed, cancelled or unverified generate a new event when the owner database commits the transition. Notes-only edits and replayed requests do not generate another event. Historical runs predating installation appear in the dashboard without backfilled alerts. A disconnected lab host must sync before the event can arrive. Selecting an alert opens the corresponding revision. Read status is shared across the owner's devices.

### Device setup

1. Open Cairn over Tailscale. On iPhone or iPad, use Safari's **Share → Add to Home Screen** and launch that app. [WebKit describes Home Screen Web Push and the permission gesture](https://webkit.org/blog/13878/).
2. Open **研究 → 通知設定 → 通知を有効にする** and allow notifications. Repeat on each device. Use **テスト通知** to check delivery. Provider acceptance alone cannot confirm display. Open the received notification with Tailscale connected. Choose **通知を解除** on that device to unsubscribe.
3. Push is optional. The browser subscribes to its provider. Cairn uses [webpush-go](https://github.com/SherClockHolmes/webpush-go) to send an encrypted state and opaque event ID. The provider receives routing information, the application origin and delivery timing. Lock screens show a generic state. Experiment names, paths, scores, manuscript text and logs stay out of the push payload. Without permission the inbox still works.

Cairn stores subscriptions, the VAPID key pair, pending deliveries, event history and review records in the private `experiments.sqlite` database. Protect backups accordingly. The delivery queue retries transient failures up to five times, discards expired subscriptions on HTTP 404 or 410 and stops attempting events older than one hour. Device delivery is best effort. The inbox is authoritative. This workflow does not run scheduled coding agents or models.

## Bulk synchronization

Use `cairn_experiment_sync` for multiple changes or fresh reads in a single round trip. Supply a JSON string with 1 to 100 actions (480 KiB total, 32 KiB per action). Each data object follows the corresponding create, record or read tool. For example, after fetching the current revision you can send a patch and read the resulting record.

```json
{
  "actions": [
    {"action":"record","data":{"study":"noise-v1","run":"base-s1","base":2,"target":"Table 2"}},
    {"action":"read","data":{"study":"noise-v1","run":"base-s1"}}
  ]
}
```

Inspect every entry of `results` in request order. Each has a status and value. Validation errors and stale versions reject individual items. A rejected update blocks later writes to that run in the batch. Successful independent changes commit together. Unexpected storage errors roll back the transaction. Explicit sync requires connectivity. After a lost response, use the original bases for exact retries and reconcile any conflict.

The stdio clients also group adjacent record and read calls already delivered in the same input chunk. They preserve each JSON-RPC ID. Sequential clients waiting for one response before sending another should use the explicit tool for predictable throughput. Reconnection drains up to 40 queued records at a time.

## Consistency and recovery

The owner service stores studies, immutable run revisions and latest snapshots in `~/.local/share/papers/experiments.sqlite`. Use an SQLite-aware backup, including WAL data. Raw lab files stay in the shared home and need independent backup. Visible browsers listen for change events and refresh after a 40 ms debounce. A 3.5 second poll covers dropped events and peer health. Open forms keep their original revision until submitted or reopened.

An MCP process can reuse up to 32 experiment reads for up to 1.35 seconds in memory. A separate change stream invalidates them. The owner waits for the active readers to acknowledge invalidation or for their 1.5 second leases to expire before confirming a mutation. A lost stream clears the local cache. The library bypasses this cache. Reads without a current lease, library actions and dashboard edits require connectivity.

Exact retries of a previously saved patch at the same base return the original revision. A different patch at a stale base returns a conflict. Re-read and reconcile. When a lab write cannot reach the service, the host saves a private outbox entry and returns queued with saved false (CLI exit 2). Reconnection retries automatically. Outboxes are per host under the shared home. Never assume a queued plan is an exclusive lock. Check the server before launching or reporting success.

Use `cairn-lab pending` to inspect unsent and blocked records. For a blocked entry use `cairn-lab show FILENAME`, reconcile against the current version, submit the intended changes and verify them. Only then use `cairn-lab discard FILENAME` to remove that blocked copy. A link indicator represents a recent heartbeat. Check pending on the execution host if the link is down.

## Deployment

Lab access is optional. The supplied installer supports one Linux host or a group of hosts that share a home, account, UID and SSH jump host. Each host needs a private `/run/user/UID` directory and the same CPU architecture as the compiled client. Confirm that remote Unix socket forwarding is permitted. Check host keys and the account on both SSH hops. Anyone with the same lab account or administrative access may be able to use its permissions while connected. All configured hosts have the same study access.

The lab API accepts shared experiment operations, [lab exploration](exploration.md#lab-mcp) and public identifier imports. It exposes bibliographic fields and BibTeX of MCP-shared library items. Manuscripts, project names, PDF text, private notes, library summaries, approval actions and settings are excluded. Models used by either client may receive the data you share.

On the owner host, create `.local/lab-hosts` in the checkout. Use one short hostname per line, matching both the SSH destination and `hostname -s`. Use lowercase letters, digits and internal hyphens, at most 63 characters. Names must be unique. The names `web`, `agent` and `local` are reserved. The first host receives the installation for the shared home. The server reads this file on startup. An absent or empty file disables lab sockets.

For example, replace these names with your own throughout this section.

```text
lab-a
lab-b
```

Create `~/.config/papers-lab.env` with permissions `0600`. The installer sources this file as shell code. Use only trusted assignments. Replace these examples with the lab account, numeric UID and the SSH alias of your jump host.

```sh
LAB_USER=researcher
LAB_UID=1001
LAB_JUMP=campus
```

Build the client with `ops/build` first. Finish pending work before restarting the owner service. Check the SSH routes, account, and any existing unit before installing. Run from the repository root.

```sh
systemctl --user restart papers.service
bash ops/install-lab-client
mkdir -p ~/.config/systemd/user
install -m 600 ops/papers-link@.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now papers-link@lab-a papers-link@lab-b
```

Register once in the shared lab home after checking for conflicting registrations.

```sh
codex mcp add cairn-lab -- "$HOME/.local/bin/cairn-lab" --lab
cairn-lab studies
```

The installer stages the host list, SDK, migration guide and binary before swapping the client symlink. The SDK selects lab mode when the short hostname appears in the installed list. After changing the list, disable removed units, restart Cairn, reinstall the shared client and restart the remaining link units. Start a fresh agent session. To disconnect, run `systemctl --user disable --now papers-link@lab-a papers-link@lab-b` on NixOS. Use `codex mcp remove cairn-lab` once on the lab side to unregister the client. These commands preserve the data and unsent changes.

## Other lab agents

Use a user-scoped stdio entry named `cairn-lab` with command `/home/YOUR_ACCOUNT/.local/bin/cairn-lab` and arguments `["--lab"]`. Replace the sample home directory with the stable shared home path. OpenCode and Kilo take the executable as the first element of the command array. Keep client-specific trust controls enabled. Restart existing agent sessions after a client upgrade. Check that tool discovery includes `cairn_explore` and `cairn_experiment_sync` and excludes `cairn_read`, then call `cairn_experiment_studies` without arguments.

### Check a running client

Run `cairn-lab studies` and `cairn-lab explore '{"op":"board"}'` on each host to check the SSH link independently of the agent. Tool discovery alone can succeed while the link is down. A study with `gate: proposal` needs a plan. An empty board can be valid even when a study is shared.

After an upgrade, check `codex mcp get cairn-lab`, `claude mcp get cairn-lab` from a trusted folder or `opencode mcp list`. For OpenCode, use `opencode reload` and allow a few seconds for discovery. For a Codex app server use `config/mcpServer/reload`. While a session still has an older tool list, the direct lab CLI remains available. The former `papers-lab` launcher is retained on upgraded installations.
