#!/bin/sh
# Installs the latest localspace release: curl -fsSL https://raw.githubusercontent.com/sanlilab/localspace/main/docs/public/install.sh | sh
# It downloads the binary for this machine, checks it against checksums.txt, installs it as
# ~/.local/bin/localspace and links ~/.local/bin/lo to it. LOCALSPACE_BIN_DIR picks another directory.
set -eu

bin_dir="${LOCALSPACE_BIN_DIR:-$HOME/.local/bin}"
base="https://github.com/sanlilab/localspace/releases/latest/download"

fail() {
  echo "install.sh: $*" >&2
  exit 1
}

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail "localspace runs on macOS and Linux, not on $(uname -s)" ;;
esac

case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "localspace runs on amd64 and arm64, not on $(uname -m)" ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
  check="sha256sum --check --ignore-missing"
elif command -v shasum >/dev/null 2>&1; then
  check="shasum -a 256 --check --ignore-missing"
else
  fail "sha256sum or shasum is needed to check the download"
fi

asset="localspace_${os}_${arch}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $asset"
curl -fsSL -o "$tmp/$asset" "$base/$asset"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
(cd "$tmp" && $check checksums.txt >/dev/null) || fail "the checksum of $asset does not match checksums.txt"

mkdir -p "$bin_dir"
install -m 755 "$tmp/$asset" "$bin_dir/localspace"
ln -sf localspace "$bin_dir/lo"
echo "Installed $bin_dir/localspace and $bin_dir/lo"

case ":$PATH:" in
  *":$bin_dir:"*) ;;
  *) echo "Add $bin_dir to your PATH, then open a new shell." ;;
esac
echo "Next: run 'lo setup' one time on this machine."
