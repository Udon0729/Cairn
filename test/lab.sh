#!/usr/bin/env bash
# Exercise the packaged lab client and SSH commands without contacting a host.
set -euo pipefail
root=$PWD
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
export HOME="$work/home" XDG_RUNTIME_DIR="$work/run" PATH="$work/bin:$PATH"
mkdir -p "$HOME/.config" "$work"/{bin,run,docs,ops,.local/bin}
cp ops/{lab-hosts,lab-link,install-lab-client,verify-migration.py} "$work/ops/"
cp docs/migration.md "$work/docs/"
cp -r sdk "$work/"
cp .local/bin/cairn-mcp "$work/.local/bin/"
cd "$work"
printf '%s\n' LAB_USER=fixture LAB_UID=1234 LAB_JUMP=gateway > "$HOME/.config/papers-lab.env"
cat > bin/ssh <<'MOCK'
#!/usr/bin/env bash
set -eu
printf '%s\n' "$@" > "$HOME/args"
if [[ "$1" = -T ]]; then
  mkdir "$HOME/release"
  tar -xf - -C "$HOME/release"
fi
MOCK
chmod +x bin/ssh
printf 'lab-a\nlab-b\n' > .local/lab-hosts
bash ops/install-lab-client
grep -qx 'fixture@lab-a' "$HOME/args"
cmp .local/lab-hosts "$HOME/release/lab-hosts"
cmp docs/migration.md "$HOME/release/docs/migration.md"
cmp ops/verify-migration.py "$HOME/release/ops/verify-migration.py"
cmp "$root/.local/bin/cairn-mcp" "$HOME/release/cairn-mcp"
export LAB_USER=fixture LAB_UID=1234 LAB_JUMP=gateway
bash ops/lab-link lab-b
grep -qx 'fixture@lab-b' "$HOME/args"
grep -Fq "$XDG_RUNTIME_DIR/papers/lab-b.sock" "$HOME/args"
if bash ops/lab-link unlisted; then exit 1; fi
for invalid in 'local' 'web' 'agent' '../host' 'lab a' $'lab-a\nlab-a'; do
  printf '%s\n' "$invalid" > .local/lab-hosts
  if bash ops/lab-link lab-a 2>/dev/null; then exit 1; fi
done
echo 'Lab packaging and host checks passed'
