# Security and data sharing

Cairn is designed for one owner on a private network. Making the source code public does not require exposing the running service.

## Reporting a concern

Use GitHub's **Security → Report a vulnerability** option if available. If the repository has no private reporting option, request a private contact channel from the maintainer without posting technical details. Include the affected revision, expected behavior, observed impact and a minimal synthetic example in the private report.

Keep credentials, manuscripts, database files, backups, private hostnames and unredacted logs out of public issues and pull requests.

## Deployment boundaries

- **Browser.** The gateway expects the owner's Tailscale identity on a private Unix socket. Keep the CE port on loopback and use only trusted projects. All devices share a CE account.
- **Local agents.** Processes running as the owner can reach the local MCP socket. The local agent can access experiments. Review manuscript permissions, library sharing and PDF text access before connecting a model provider.
- **Lab agents.** A new checkout opens no lab sockets. Each configured host receives the same lab permissions. A shared study includes past revisions. Keep sensitive information out of shared fields. Removing access cannot recall previous copies. See the [lab setup](cairn-local/experiments.md#deployment).
- **External services.** Metadata imports, optional Web Push, Overleaf Cloud Git and model providers can receive requests outside the host. Check the [Git token setup](cairn-local/git-sync.md) before linking a project.
- **Storage.** Keep `~/.local/share/papers`, the lab account and the owner's checkout private. Downloaded backup ZIPs contain private data and are unencrypted. See [backup and recovery](docs/operations.md#external-backup-and-recovery).
