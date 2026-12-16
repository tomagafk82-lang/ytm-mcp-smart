#!/bin/sh
set -eu

REPO="${YTM_MCP_SMART_REPO:-tomagafk82-lang/ytm-mcp-smart}"
VERSION="${YTM_MCP_SMART_VERSION:-v1.0.0}"
ARCH="${YTM_MCP_SMART_ARCH:-arm64}"
BRIDGE_DIR="/bkupgrade/data/opt/quasar-bridge"
BIN_DIR="/data/opt/bin"

ARCHIVE="ytm-mcp-smart-linux-${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/${VERSION}/${ARCHIVE}"
TMP_DIR="/tmp/ytm-mcp-smart-install"

mkdir -p "$TMP_DIR" "$BIN_DIR"
echo "Downloading ${ARCHIVE} (${VERSION})..."
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$URL" -o "$TMP_DIR/$ARCHIVE"
elif command -v wget >/dev/null 2>&1; then
  wget -qO "$TMP_DIR/$ARCHIVE" "$URL"
else
  echo "Error: curl or wget required" >&2
  exit 1
fi

tar -xzf "$TMP_DIR/$ARCHIVE" -C "$TMP_DIR"

echo "Backing up existing binaries & runtime.env..."
[ -f "$BRIDGE_DIR/app/bin/quasar-bridge" ] && cp -f "$BRIDGE_DIR/app/bin/quasar-bridge" "$BRIDGE_DIR/app/bin/quasar-bridge.bak"
[ -f "$BRIDGE_DIR/runtime.env" ] && cp -f "$BRIDGE_DIR/runtime.env" "$BRIDGE_DIR/runtime.env.bak"
[ -f "$BIN_DIR/ytm-mcp" ] && cp -f "$BIN_DIR/ytm-mcp" "$BIN_DIR/ytm-mcp.bak"

echo "Stopping quasar-bridge..."
/etc/init.d/S96quasar-bridge stop || true
sleep 1

install -m 755 "$TMP_DIR/quasar-bridge" "$BRIDGE_DIR/app/bin/quasar-bridge"
install -m 755 "$TMP_DIR/ytm-mcp" "$BIN_DIR/ytm-mcp"

if [ ! -f "$BRIDGE_DIR/copilot_oauth.json" ]; then
  echo "Run GitHub Copilot OAuth sign-in:"
  echo "  $BRIDGE_DIR/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login"
fi

echo "Starting quasar-bridge..."
/etc/init.d/S96quasar-bridge start
rm -rf "$TMP_DIR"
echo "Done! Installed YTM MCP Smart ${VERSION}."
