# <img src="public/mark.svg" width="34" alt=""> Cairn

[日本語](README.ja.md) · [Set up a host](#set-up-a-new-host) · [Workspace guide](docs/workspace.md) · [Connect an agent](cairn-local/README.md) · [MIT license](LICENSE)

**A self-hosted workspace for research questions, experiments and LaTeX manuscripts.**

Trace a claim in a draft back to the run or reference that supports it. When an experiment falls short, save the tools and observations it produced and find another question they could answer.

![Cairn's discovery view matches an audio alignment tool with new research questions](docs/images/explore.png)

*The interface is in Japanese. Both screenshots use fictional studies and measurements.*

## From an experiment to the next question

Suppose a denoising method leaves speech recognition accuracy unchanged. The experiment also produced a clock alignment tool and a metric for measuring drift. Could the tool synchronize interviews recorded on separate devices? Could the metric reveal when a streaming recognizer starts to lag?

1. In **探索**, save the tool and metric separately. Link each to its source revision and describe its inputs and limits.
2. Pick a new question. Compare the approach with prior work and a cheap baseline. Record two competing explanations and a test that could distinguish them.
3. In **実験**, plan conditions and seeds, then record measurements, failures and missing outputs. Interpret each result before planning the next round.
4. Link a manuscript passage to its evidence. Cairn flags it for review when the passage changes or a new run could affect the claim.

![Experiment notebook comparing word error rates for three methods across multiple seeds](docs/images/experiments.png)

## Find your way around

The interface uses Japanese labels. The same six sections appear in the header on desktop and in the bottom bar on phones.

| Section | What you can do |
| --- | --- |
| [原稿](docs/workspace.md#write-and-review) | Edit LaTeX in Overleaf CE, compare PDF versions and jump between a PDF and its source with SyncTeX. |
| [文献](docs/workspace.md#reference-library) | Import a DOI, arXiv record or PDF, search full text and cite a source in a draft. |
| [探索](cairn-local/exploration.md) | Find new uses for methods, tools, datasets, metrics and observations. |
| [実験](cairn-local/experiments.md) | Record runs from [Python](cairn-local/experiments.md#track-an-evaluation-from-python), compare conditions and generate LaTeX tables and figures. |
| [研究](cairn-local/experiments.md#research-dashboard-and-alerts) | Review active runs, missing evidence and results awaiting analysis. |
| [管理](docs/workspace.md#trace-claims-and-freeze-a-manuscript) | Organize research themes, respond to reviewers and freeze a submission with its supporting evidence. |

## Architecture and scope

```mermaid
flowchart LR
    Browser -->|HTTPS| Serve[Tailscale Serve]
    Serve -->|Private socket| Cairn[Go server]
    Local[Local MCP client] -->|Local socket| Cairn
    Lab[Optional lab client] -->|SSH relay| Cairn
    Cairn --> CE[Overleaf Community Edition]
    Cairn --> Data[(SQLite and snapshots)]
```

Cairn is designed for **one owner on NixOS**. The browser connects through Tailscale Serve. All devices share a dedicated [Overleaf Community Edition](https://github.com/overleaf/overleaf) account. Keep the service private and open only trusted projects. See [security and data sharing](SECURITY.md).

The browser works without an agent. Local and lab agents can use the [Model Context Protocol](cairn-local/exploration.md#local-mcp) to plan studies and interpret results. The lab client sees only shared records. Manuscript proposals and [Overleaf Cloud Git sync](cairn-local/git-sync.md) have separate review controls. You or your agent run the experiments. Cairn does not allocate GPUs, schedule jobs or verify the scientific conclusions.

## Set up a new host

For an existing installation, follow the [upgrade instructions](docs/operations.md#upgrade-an-existing-installation). For a new host, enable the Nix CLI and flakes. Install Git, curl, prlimit and Python 3.10+ with SQLite. Use a systemd user session. Rootless Podman needs subordinate UID and GID ranges and the `newuidmap` and `newgidmap` helpers. Sign in to Tailscale and enable HTTPS. Check that ports 18780 and 8446 and the `papers-*` container and volume names are available.

The supplied [user service](ops/papers.service) runs from `~/Projects/papers` and serves Cairn at `/papers/`. Register [`cairn-local`](cairn-local/README.md#register-with-codex) on the owner’s host and [`cairn-lab`](cairn-local/experiments.md#deployment) on connected lab hosts. Both expose tools with the `cairn_` prefix.

```bash
mkdir -p ~/Projects
git clone https://github.com/Udon0729/Cairn.git ~/Projects/papers
cd ~/Projects/papers
mkdir -p .local
nix build github:NixOS/nixpkgs/241313f4e8e508cb9b13278c2b0fa25b9ca27163#podman -o .local/podman
nix build github:NixOS/nixpkgs/241313f4e8e508cb9b13278c2b0fa25b9ca27163#go -o .local/go
python3 -I ops/assets.py
ops/build
ops/stack prepare
ops/stack start
ops/stack activate
systemctl --user enable --now "$PWD/ops/papers.service"
sudo tailscale serve --bg --https=8446 "unix:${XDG_RUNTIME_DIR}/papers/web.sock"
```

`prepare` downloads CE 6.3.4, MongoDB 8.0, Redis 7.4, and Japanese TeX packages, then generates local credentials. Run `activate` once. No outgoing mail account is required. The stack was tested with TeX Live 2026. Container tags and CTAN packages can change. Retest after updates, especially when CTAN switches TeX Live releases.

The service starts the containers on an internal Podman network. Check `systemctl --user is-active papers` and `tailscale serve status`.

Open `https://<MagicDNS-hostname>:8446/papers/` from a device signed in to the same Tailscale account. On iPhone or iPad, use **Share → Add to Home Screen** in Safari. Cairn requires a connection to the host.

### Try it with a sample question

Open **探索 → 要素を追加**. Enter a tool, its input, capability, limitations and origin. Add a question with **問いを追加** and give it a matching capability tag. Return to the tool to see the question under **転用先の候補**. No lab access or manuscript is required. To bring in your own material, follow the [import guide](cairn-local/migration.md).

## Development and maintenance

Build with Go 1.26.4. The browser uses native JavaScript modules. The [asset installer](ops/assets.py) verifies the pinned PDF.js and Lucide downloads. The host needs no Node.js or npm installation.

```bash
CGO_ENABLED=0 .local/go/bin/go test ./...
python3 test/sdk_test.py
python3 test/git-sync-plan.py
```

[Contributing](CONTRIBUTING.md) covers the local checks, Firefox suite and CI. See [operations](docs/operations.md) for diagnostics, [backup and recovery](docs/operations.md#external-backup-and-recovery) and integration tests. Keep manuscripts, credentials, research data and backups outside this repository.

## License

Cairn is available under the [MIT License](LICENSE). Third-party software retains its own licenses. The screenshots include [Lucide icons](docs/images/LICENSE-lucide.txt).
