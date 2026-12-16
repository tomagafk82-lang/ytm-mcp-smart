#!/bin/sh
set -eu

BRIDGE_DIR="/bkupgrade/data/opt/quasar-bridge"
BIN_DIR="/data/opt/bin"

echo "Rolling back quasar-copilot to backed up binaries..."
/etc/init.d/S96quasar-bridge stop || true
sleep 1

if [ -f "$BRIDGE_DIR/app/bin/quasar-bridge.bak" ]; then
  mv -f "$BRIDGE_DIR/app/bin/quasar-bridge.bak" "$BRIDGE_DIR/app/bin/quasar-bridge"
  chmod 755 "$BRIDGE_DIR/app/bin/quasar-bridge"
fi

if [ -f "$BRIDGE_DIR/runtime.env.bak" ]; then
  cp -f "$BRIDGE_DIR/runtime.env.bak" "$BRIDGE_DIR/runtime.env"
  chmod 600 "$BRIDGE_DIR/runtime.env"
fi

if [ -f "$BIN_DIR/ytm-mcp.bak" ]; then
  mv -f "$BIN_DIR/ytm-mcp.bak" "$BIN_DIR/ytm-mcp"
  chmod 755 "$BIN_DIR/ytm-mcp"
fi

/etc/init.d/S96quasar-bridge start
echo "Rollback complete."
