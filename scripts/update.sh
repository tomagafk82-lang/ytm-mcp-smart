#!/bin/sh
set -eu

REPO="${YTM_MCP_SMART_REPO:-tomagafk82-lang/ytm-mcp-smart}"
API_URL="https://api.github.com/repos/${REPO}/releases?per_page=10"

fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO- "$1"
  else
    echo "Error: curl or wget required" >&2
    exit 1
  fi
}

LATEST_TAG=$(fetch "$API_URL" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
if [ -z "$LATEST_TAG" ]; then
  echo "Error: could not determine latest release tag from GitHub" >&2
  exit 1
fi

echo "Updating to latest release: ${LATEST_TAG}..."
export YTM_MCP_SMART_VERSION="$LATEST_TAG"
exec sh "$(dirname "$0")/install.sh" "$@"
