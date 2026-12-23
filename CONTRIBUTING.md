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

- The root Go package contains the HTTP gateway and application logic. The database schemas live in `schema/`.
- `cmd/client/` contains the MCP client and SSH relay. Both binaries use `internal/wire/`.
- `public/` contains the browser UI. Keep interface text in Japanese and check narrow screens.
- `sdk/` contains the Python experiment client. The import name is `papers`.
- `ops/` contains deployment and recovery tools. Keep private host lists under `.local/`.

Run `gofmt` on changed Go files and include a regression test for behavior changes. Check both local and lab permissions when changing sharing. Update the relevant guide and keep the two READMEs aligned. Use fictional examples, including file paths and screenshots.
