#!/bin/sh
set -eu

REPO="sahil-ramagiri/toss"
INSTALL_DIR="${TOSS_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${TOSS_VERSION:-}"

say() {
  printf '%s\n' "$*"
}

err() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1
}

download() {
  url="$1"
  dest="$2"
  if need_cmd curl; then
    curl -fsSL "$url" -o "$dest"
  elif need_cmd wget; then
    wget -qO "$dest" "$url"
  else
    err "curl or wget is required to download toss"
  fi
}

detect_os() {
  case "$(uname -s)" in
    Linux*)  echo "linux" ;;
    Darwin*) echo "darwin" ;;
    *)       err "unsupported OS: $(uname -s) (download Windows binaries from https://github.com/$REPO/releases/latest)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *)             err "unsupported architecture: $(uname -m)" ;;
  esac
}

verify_checksum() {
  file="$1"
  checksums="$2"
  archive_name="$3"

  expected="$(grep " ${archive_name}\$" "$checksums" | awk '{print $1}' | head -n 1 || true)"
  if [ -z "$expected" ]; then
    return 0
  fi

  if need_cmd sha256sum; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif need_cmd shasum; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    return 0
  fi

  if [ "$actual" != "$expected" ]; then
    err "checksum mismatch for $archive_name (expected $expected, got $actual)"
  fi
}

main() {
  need_cmd tar || err "tar is required to extract toss"

  os="$(detect_os)"
  arch="$(detect_arch)"
  archive="toss_${os}_${arch}.tar.gz"

  if [ -n "$VERSION" ]; then
    base_url="https://github.com/$REPO/releases/download/$VERSION"
  else
    base_url="https://github.com/$REPO/releases/latest/download"
  fi

  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "$tmp_dir"' EXIT INT TERM

  say "Downloading $archive..."
  download "$base_url/$archive" "$tmp_dir/$archive"

  if download "$base_url/checksums.txt" "$tmp_dir/checksums.txt" 2>/dev/null; then
    verify_checksum "$tmp_dir/$archive" "$tmp_dir/checksums.txt" "$archive"
  fi

  tar -xzf "$tmp_dir/$archive" -C "$tmp_dir"
  mkdir -p "$INSTALL_DIR"
  install -m 755 "$tmp_dir/toss" "$INSTALL_DIR/toss"

  say "Installed toss to $INSTALL_DIR/toss"

  case ":${PATH:-}:" in
    *":$INSTALL_DIR:"*) ;;
    *)
      say ""
      say "Add $INSTALL_DIR to your PATH:"
      say "  export PATH=\"$INSTALL_DIR:\$PATH\""
      ;;
  esac

  say ""
  say "Try it:"
  say "  toss -i -w -q -- python3"
}

main "$@"
