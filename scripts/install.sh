#!/bin/sh
set -eu

REPO="${YTM_MCP_SMART_REPO:-tomagafk82-lang/ytm-mcp-smart}"
VERSION="${YTM_MCP_SMART_VERSION:-v1.0.0-rc.4}"
YTM_ONLY="${YTM_ONLY:-0}"
BRIDGE_DIR="/bkupgrade/data/opt/quasar-bridge"
BIN_DIR="/data/opt/bin"

for arg in "$@"; do
  case "$arg" in
    --ytm-only) YTM_ONLY=1 ;;
    --version=*) VERSION="${arg#--version=}" ;;
    --arch=*) ARCH="${arg#--arch=}" ;;
  esac
done

if [ -z "${ARCH:-}" ]; then
  case "$(uname -m)" in
    aarch64|arm64) ARCH="arm64" ;;
    armv7l|armv7|arm*) ARCH="armv7" ;;
    *) echo "Error: unsupported architecture $(uname -m)" >&2; exit 1 ;;
  esac
fi

# Check free flash space (at least 12 MB = 12288 KB)
check_space() {
  dir="$1"
  [ -d "$dir" ] || return 0
  avail_kb=$(df -k "$dir" | awk 'NR==2 {print $4}')
  if [ -n "$avail_kb" ] && [ "$avail_kb" -lt 12288 ]; then
    echo "Error: insufficient free space on $dir (${avail_kb} KB < 12288 KB)" >&2
    exit 1
  fi
}

check_space "$BIN_DIR"
[ "$YTM_ONLY" = "1" ] || check_space "$BRIDGE_DIR"

ARCHIVE="ytm-mcp-smart-linux-${ARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
TMP_DIR="/tmp/ytm-mcp-smart-install"

rm -rf "$TMP_DIR"
mkdir -p "$TMP_DIR" "$BIN_DIR"

download() {
  url="$1"
  out="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$out"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$out" "$url"
  else
    echo "Error: curl or wget required" >&2
    exit 1
  fi
}

echo "Downloading ${ARCHIVE} and SHA256SUMS (${VERSION}, arch=${ARCH})..."
download "${BASE_URL}/${ARCHIVE}" "$TMP_DIR/$ARCHIVE"
download "${BASE_URL}/SHA256SUMS" "$TMP_DIR/SHA256SUMS"

echo "Verifying SHA256 checksum..."
(cd "$TMP_DIR" && grep " ${ARCHIVE}\$" SHA256SUMS | sha256sum -c -)

gzip -dc "$TMP_DIR/$ARCHIVE" | tar -xf - -C "$TMP_DIR"

echo "Backing up existing binaries..."
[ -f "$BIN_DIR/ytm-mcp" ] && cp -f "$BIN_DIR/ytm-mcp" "$BIN_DIR/ytm-mcp.bak"
if [ "$YTM_ONLY" != "1" ]; then
  [ -f "$BRIDGE_DIR/app/bin/quasar-bridge" ] && cp -f "$BRIDGE_DIR/app/bin/quasar-bridge" "$BRIDGE_DIR/app/bin/quasar-bridge.bak"
  [ -f "$BRIDGE_DIR/runtime.env" ] && cp -f "$BRIDGE_DIR/runtime.env" "$BRIDGE_DIR/runtime.env.bak"
fi

echo "Installing ytm-mcp..."
cp -f "$TMP_DIR/ytm-mcp" "$BIN_DIR/ytm-mcp"
chmod 755 "$BIN_DIR/ytm-mcp"

if [ "$YTM_ONLY" = "1" ]; then
  echo "Standalone ytm-mcp installed. Restarting quasar-bridge if present..."
  [ -x /etc/init.d/S96quasar-bridge ] && /etc/init.d/S96quasar-bridge restart || true
  rm -rf "$TMP_DIR"
  echo "Done! Installed ytm-mcp (${VERSION}, ${ARCH})."
  exit 0
fi

rollback_on_fail() {
  echo "Health check failed! Rolling back..." >&2
  /etc/init.d/S96quasar-bridge stop || true
  [ -f "$BRIDGE_DIR/app/bin/quasar-bridge.bak" ] && mv -f "$BRIDGE_DIR/app/bin/quasar-bridge.bak" "$BRIDGE_DIR/app/bin/quasar-bridge"
  [ -f "$BIN_DIR/ytm-mcp.bak" ] && mv -f "$BIN_DIR/ytm-mcp.bak" "$BIN_DIR/ytm-mcp"
  /etc/init.d/S96quasar-bridge start || true
  rm -rf "$TMP_DIR"
  exit 1
}

echo "Updating quasar-bridge..."
/etc/init.d/S96quasar-bridge stop || true
sleep 1
cp -f "$TMP_DIR/quasar-bridge" "$BRIDGE_DIR/app/bin/quasar-bridge"
chmod 755 "$BRIDGE_DIR/app/bin/quasar-bridge"

if ! (
  if [ -f "$BRIDGE_DIR/runtime.env" ]; then
    set -a
    . "$BRIDGE_DIR/runtime.env"
    set +a
  fi
  "$BRIDGE_DIR/app/bin/quasar-bridge" -config /data/opt/quasar-bridge/config.json -check-config
); then
  rollback_on_fail
fi

if ! /etc/init.d/S96quasar-bridge start; then
  rollback_on_fail
fi

sleep 2
PID=$(cat "$BRIDGE_DIR/bridge.pid" 2>/dev/null || true)
if [ -z "$PID" ] || ! kill -0 "$PID" 2>/dev/null; then
  rollback_on_fail
fi

if [ ! -f "$BRIDGE_DIR/copilot_oauth.json" ]; then
  echo "Note: Run GitHub Copilot OAuth sign-in if using Copilot:"
  echo "  $BRIDGE_DIR/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login"
fi

rm -rf "$TMP_DIR"
echo "Done! Installed YTM MCP Smart ${VERSION} (${ARCH})."
