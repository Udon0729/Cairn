# Operating Cairn

Check `loginctl show-user "$USER" -p Linger` to see whether the user service can run while you are signed out. If a container exits unexpectedly, restart the user service. When changing the local CE owner address, keep the email field in `~/.local/share/papers/config.json` aligned with the CE login before restarting. The Tailscale identity and the Cloud Git token are independent.

## External backup and recovery

Open **管理 → バックアップ** and select **バックアップを保存** to download a verified ZIP. Keep it on trusted encrypted storage. The ZIP itself is unencrypted and contains private research data. The browser may need space for the full download. Python 3 with SQLite is required on the host.

For optional daily backups, create `~/.local/share/papers/backup.json` containing a trusted absolute mount point, for example `{"mount":"/mnt/research-backup"}`. The service checks hourly and writes at most once every 24 hours automatically. **今すぐ外部ドライブに保存** requests another copy. The drive must be mounted and support a private, user-owned `Papers` directory. An absent mount fails the save. Check **バックアップ** for the last outcome. Keep sufficient free space and manage retention manually.

The archive contains source snapshots and local history for active owned CE manuscripts, dashboard PDFs, proposals, submission reports and SQLite copies of profiles, library, experiments, exploration records, themes and responses. It omits CE accounts and collaboration history, Git synchronization state, service credentials, push keys and subscriptions, and files on lab hosts. A manuscript's own files and notes may contain sensitive information. Avoid edits during a backup for a consistent view across projects. A busy manuscript blocks the export.

Only use a trusted archive. The manifest checks for corruption. It cannot authenticate the sender. To inspect or extract into a new directory from the repository root, run

```bash
python3 -I ops/archive.py verify /path/to/papers.zip
python3 -I ops/archive.py unpack /path/to/papers.zip /path/to/new-directory
```

For full recovery, provision a new host through `ops/stack activate` using the [host setup instructions](../README.md#set-up-a-new-host). Before enabling the Cairn service, with a fresh CE account and empty application data, run

```bash
.local/bin/cairn-server recover --fresh /path/to/papers.zip
```

The importer creates a new CE manuscript for each active original, verifies its source hash and reconnects local records to the new IDs. It leaves the recovery mapping in the printed directory. If interrupted, inspect that directory and any imported copies before attempting recovery on another fresh instance. Existing workspaces are refused. Start Cairn, check compiler and root document settings, then explicitly re-enable manuscript access, study sharing, notifications and Git links as needed. Library sharing flags remain in the library database.

## Diagnostics and tests

```bash
systemctl --user status papers
journalctl --user -u papers -n 60
.local/podman/bin/podman ps
tailscale serve status
CGO_ENABLED=0 .local/go/bin/go test ./...
python3 test/sdk_test.py
```

Run `CGO_ENABLED=0 .local/go/bin/go test -run '^$' -bench BenchmarkWorkspace -benchmem -count=3 .` for repeated reads of 2,000 papers, 5,000 runs in 250 studies and 1,200 exploration items. The benchmark varies search terms and starting points. It includes SQLite and server-side result construction. HTTP serialization, network transfer and rendering are separate costs. The first read after a database change also rebuilds the relevant in-memory index.

Run `CGO_ENABLED=0 .local/go/bin/go test -run '^$' -bench 'LongPDFSearch|LongTeXClaims' -benchmem .` to measure searches over synthetic 30- and 100-page papers, a 2,400-page library and a TeX file with 100 claims. These benchmarks exclude PDF extraction, browser rendering and network latency.

Use `PAPERS_TEST_CE=1 CGO_ENABLED=0 .local/go/bin/go test -count=1 -run TestCE .` after building on a running CE installation. The tests create disposable CE projects, exercise the owner HTTP handler and MCP client, check Japanese builds, PDF previews, SyncTeX, library indexing and submission checks, then move their projects to CE trash. Git writes use a temporary file remote. The test databases live in temporary directories. Check the live Tailscale URL separately. Run `python3 test/browser.py` with Firefox installed for the [browser checks](../test/browser.js). It serves a temporary copy on loopback and uses a disposable profile.

## Upgrade an existing installation

1. Verify a backup and finish pending Git operations. Keep the data directory and CE volumes. Save the current binaries, units and configuration privately.
2. Follow the [build steps](../README.md#set-up-a-new-host) through `ops/build` in the existing checkout. Skip `prepare` and `activate`.
3. For lab links, check `cairn-lab pending` on each host. Create the [host list](../cairn-local/experiments.md#deployment) before restarting. Earlier installations with built-in hostnames need the same short names in `.local/lab-hosts` to preserve links.
4. Run `systemctl --user daemon-reload` and `systemctl --user restart papers`. Verify the web desk and update existing MCP registrations to the command printed by `.local/bin/cairn-mcp --setup toml`.
5. If applicable, install the lab client once per shared home, restart the link units and verify `cairn-lab studies` and `cairn-lab pending` on each host.

Cairn keeps the `papers.service` name, URLs under `/papers/`, databases, volumes, socket paths and Python import `papers` for compatibility. The build creates `cairn-server` and a `papers-server` compatibility link. If verification fails, stop the new service before reverting. Never run two writers against the same data. Check database compatibility before downgrading and use a fresh host for archive recovery.

## Storage and access

- **Storage.** Keep `~/.local/share/papers/` private. It contains credentials, project metadata, source snapshots, and PDFs. The stack uses the `papers-ce`, `papers-mongo`, `papers-redis`, and `papers-tex` Podman volumes. There is no automatic pruning. Snapshot writes reserve 1 GiB of free space. Keep independent backups on another device in case the disk fails.
- **Optional ntfy notifications for builds and proposals.** To enable local ntfy notifications, set `topic` in `~/.local/share/papers/config.json` to a 16–64 character topic containing letters, digits, underscores, or hyphens. Restart the service. Only build results and proposal arrivals go to the local ntfy endpoint on port 2586. This channel defaults to off. Experiment and Git alerts use a separate inbox and optional Web Push.
- **Access.** The gateway checks the Tailscale Serve identity on a user-private Unix socket. All devices share one CE account. The CE port binds to loopback. Keep the service private and only open trusted projects. CE does not isolate individual users' LaTeX builds.
- **Upgrades.** [editor.go](../editor.go) wraps internal CE HTTP endpoints. After upgrades, check project creation, editing, reconnection, ZIP export, and compilation.
- **Track Changes.** CE 6.3.4 requests extra change authors even when the module is absent. For active, owned projects the gateway serves an empty array at `GET /project/{id}/changes/users`. The editor still loads the owner and current members from the project model. Remove this handler in [server.go](../server.go) before using a build with native Track Changes support.

### Stop and unregister

The following commands remove the dedicated Serve route, disable the user service, stop the containers, and remove the Codex registration. They preserve the data and credentials.

```bash
sudo tailscale serve --https=8446 off
systemctl --user disable --now papers.service
ops/stack stop
codex mcp remove cairn-local
```
