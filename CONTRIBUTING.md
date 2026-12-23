# Contributing to Cairn

Start with a small change that can be tested on synthetic data. Describe what you tried, what happened and what you expected. Please use the [private reporting guidance](SECURITY.md) for security concerns.

## Run the checks

On Linux, install Go 1.26.4, Git, Bash, tar, prlimit, Python 3.10+ with SQLite and Firefox. The Git tests use system binaries under `/run/current-system/sw/bin` on NixOS or `/usr/bin` on other Linux systems. The [host setup](README.md#set-up-a-new-host) pins Go for NixOS.

From the repository root, use the following commands. The asset installer fetches PDF.js and Lucide and checks their SHA-512 digests. The browser runner starts Firefox with a temporary profile and a loopback server.

```bash
export PATH="$PWD/.local/go/bin:$PATH"
export CGO_ENABLED=0
go mod verify
ops/build
go vet ./...
go test -count=1 ./...
python3 test/sdk_test.py
python3 test/git-sync-plan.py
bash test/lab.sh
python3 -I ops/assets.py
python3 test/browser.py
```

The default suite uses temporary databases, a local Git remote and a stand-in for SSH. No CE account, Tailscale login or lab server is required. The [CI workflow](.github/workflows/ci.yml) also scans Git history with Gitleaks. The separate [CE integration tests](docs/operations.md#diagnostics-and-tests) create real disposable projects on a configured host.

## Where to make a change

| Directory | Contents |
| --- | --- |
| [cmd](cmd) | Entry points for `cairn-server` and `cairn-mcp`. Build both from the repository root using [ops/build](ops/build). |
| [internal/server](internal/server) | HTTP gateway, research workflows, Overleaf integration, server tests and [SQLite schemas](internal/server/schema). |
| [internal/mcp](internal/mcp) | MCP tools, client registration, lab relay and client tests. |
| [internal/wire](internal/wire) | Shared message types and helpers. |
| [public](public) | Browser UI. Keep interface text in Japanese and check narrow screens. |
| [sdk](sdk) | Python experiment client. The import name is `papers`. |
| [ops](ops) | Deployment, backup and migration utilities. Keep private host lists under `.local/`. |
| [test](test) | Browser, Python, Git and SSH checks. Go tests live beside the code they cover. |
| [docs](docs) | User and operator guides. The MCP binary embeds [migration.md](docs/migration.md). |

Run `gofmt` on changed Go files and include a regression test for behavior changes. Check both local and lab permissions when changing sharing. Update the relevant guide and keep the two READMEs aligned. Use fictional examples, including file paths and screenshots.

## Commit messages

Use Conventional Commits with a short scope. Write the subject in the imperative and choose a type that describes the change.

```text
feat(library): import references by DOI
fix(mcp): retry queued records after reconnecting
refactor(server): separate database access from HTTP handlers
docs(setup): clarify the lab host requirements
```
