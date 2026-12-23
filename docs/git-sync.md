# Selective Git sync with Overleaf Cloud

## Available now

The owner dashboard supports an explicit read-only check. Open manuscript details, enter the regular Cloud URL (`https://www.overleaf.com/project/<24 lowercase hex characters>`) and choose **Git 接続を確認**. The check works before saving. It uses `ls-remote` to check for `main` and `master`. Exactly one must match. A positive result confirms read access at that moment. It neither tests push access nor imports source. A bookmark alone never starts polling. Use the steps below to enable synchronization for one manuscript.

When a [premium subscriber owns the project](https://docs.overleaf.com/getting-started/free-and-premium-plans/premium-features), collaborators can use their own Git tokens. Keep the existing owner. Transferring ownership to a free account can remove project benefits and change collaborators' edit access.

On the NixOS host, keep the personal [Overleaf Git token](https://docs.overleaf.com/integrations-and-add-ons/git-integration-and-github-synchronization/git-integration/git-integration-authentication-tokens) in the owner's unlocked Secret Service login collection. The Git helper expects libsecret's `secret-tool` at `~/.local/share/papers/libsecret/bin/secret-tool`. For a fresh installation, pin the trusted Nix libsecret output at that path and use the interactive prompt below. The store command replaces any entry with the same attributes, so use it only for initial setup or intentional rotation. Do not supply the token as an argument.

```sh
~/.local/share/papers/libsecret/bin/secret-tool store --label='Cairn Overleaf Git (personal)' application papers purpose overleaf-git account personal
```

The helper answers only the exact HTTPS host, project path and Git username of the current check. The token may cover other accessible projects. This per-request restriction belongs to Cairn. Unlinking a bookmark does not revoke the token at Overleaf. Revoke obsolete tokens through the personal account settings. The service reads the keyring on each check and never needs the original text file.

## Change alerts

After the first approved synchronization, Cairn checks linked manuscripts at startup and roughly every 30 minutes as part of the local snapshot pass. **変更を確認** runs the same check immediately. This compares selected paths to their last approved hashes and uses a read-only remote branch lookup. The Cloud signal covers the whole branch, so an unselected change may trigger it. Use **Overleaf Cloud と比較** to inspect individual files. Pending Git operations are skipped. A failed remote lookup is reported separately.

The research inbox and opted-in Web Push devices receive alerts when the count of local changes or the remote status changes and attention is needed. Repeated identical states are suppressed. A notification opens the synchronization screen. The existing approval, deletion and conflict checks still apply.

## Review and sync

1. Save the canonical project URL in manuscript details. Open **Git 双方向同期** (or **Git 連携済み · 比較**) and choose **Overleaf Cloud と比較**. This reads the complete Cloud source and snapshots the complete local CE project. Only the owner web session can initiate this operation. Neither MCP socket exposes the Git API.
2. Select individual paths, expand a folder into its current files, or add suggested dependencies. Suggestions follow literal TeX commands and can miss dynamically generated paths. No future file is automatically selected. Some paths such as credentials, VCS configuration and raw experiment results are excluded by name. Review the contents yourself, especially before choosing all files.
3. Select a main file, compiler and direction. On first use explicitly choose which side to keep for any differences. For identical files, approving simply establishes the shared baseline. Deselecting files stops tracking them and keeps both copies intact. Selecting **今回は保留** on a conflict retains its previous baseline.
4. Inspect the source diff, file sizes and SHA-256 digests. The text diff shows Cairn as the original and Cloud as the revision. Open **変更を確認** to review the exact actions by destination. Compare before and after PDFs for each destination that would change. The offline preview uses pdfLaTeX, LuaLaTeX, XeLaTeX or pLaTeX with fixed settings and shell escape disabled. Custom project latexmk settings are ignored in preview. Actual CE and Cloud output may differ. Build failures block approval.
5. Confirm the destination, each deletion and any changed build settings. Only approve trusted sources. CE runs project build settings during compilation. Keep a labeled version in Cloud before important changes. Git transfers source files only. Comments, tracked changes, access controls, history, experiment records and settings are separate.
6. For incoming changes open the verified new manuscript and choose **取り込み先に切り替える**. This moves the binding after a fresh comparison. The old project, metadata and approvals remain intact. The new copy starts with agent access disabled. Relink experiments explicitly when appropriate.
7. Run **Overleaf Cloud と比較** again at any time. Use **連携を解除** to stop syncing. Disconnecting also stops monitoring. Monitoring never pushes, pulls or invokes an agent.

## Decision rules

Each selected file has a verified base, including a possible tombstone. Equal current bytes converge. If one side matches the base, the other change is incoming or outgoing. A one-way review defers changes in the opposite direction. Two changed versions of a small UTF-8 text file can produce a three-way merge suggestion. Review this suggestion before applying it. Overlapping edits, concurrent additions, binary conflicts and edit/delete conflicts require an explicit choice, manual resolution, deferral or deselection. A rename is a deletion and a separate addition. Text review is limited to 512 KiB per input. Compare large and binary files using their digests and PDF previews.

## Execution and recovery

The owner page sends POST requests to `/papers/api/<ce-id>/git` with `X-Papers: 1`. The operations are `status`, `check`, `compare`, `dependencies`, `diff`, `plan`, `approve`, `recover`, `switch`, `cancel`, `abandon` and `disconnect`. One Git operation runs at a time. Resolve pending manuscript proposals first. Plans expire 30 minutes after the comparison. A new comparison invalidates previous plans. A changed source hash, Cloud tip, branch or destination blocks approval.

The NixOS worker uses a temporary bare repository and an isolated Git environment. A push changes only approved paths, preserves unrelated modes and blobs and creates a single-parent commit under Cairn <cairn@localhost>. A private pre-push guard checks the advertised destination and original tip before a normal fast-forward push. The helper never checks out or runs repository hooks. Local imports use a new CE ID, are re-exported for byte verification and compiled before publication. Every final verification checks complete destination trees. A successful read does not guarantee write access.

Private SQLite storage in `~/.local/share/papers/sync.sqlite` contains the binding, source blobs, previews, snapshots, reviewed plans, phases and receipts. Back it up using SQLite backup or stop the service before copying the database with its WAL. Disconnecting keeps recovery records and stored content. There is no automatic pruning. Size limits include 3,000 files, 128 MiB expanded per tree and 32 MiB for the imported ZIP.

If the connection drops, reopen the original manuscript's sync screen. **結果を照合** checks the current trees without resending. A lost import response can be matched by the unique operation suffix. A failed build or divergence keeps the original and any staged copy accessible. **保留を解除** releases a blocked operation without undoing external writes. Inspect both sides and compare again. Duplicate approvals return the stored result. To revert a published change, review a new forward change. Local ZIP backups remain accessible under manuscript details.

## Validation

Run `CGO_ENABLED=0 .local/go/bin/go test ./...` and `python3 test/git-sync-plan.py` for isolated fixtures. On an initialized local installation, `PAPERS_TEST_CE=1 CGO_ENABLED=0 .local/go/bin/go test -count=1 -run TestCEGit ./internal/server` creates disposable CE manuscripts, renders previews, exercises both directions against a temporary local Git repository, verifies the switch and moves the test manuscripts to CE trash. These tests do not publish to Overleaf Cloud. A live Cloud write test requires an explicitly designated test project or an approved manuscript change.
