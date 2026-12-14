#!/bin/bash
# Ezhilan install script
# Usage: curl -fsSL https://raw.githubusercontent.com/sarathirajan/ezhilan/main/install.sh | sh
#        or: bash install.sh

set -euo pipefail

# Set EZHILAN_REPO to your fork's URL, e.g. export EZHILAN_REPO=https://github.com/YOURNAME/ezhilan.git
EZHILAN_REPO="${EZHILAN_REPO:-https://github.com/sarathirajanhere/Ezhilan.git}"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
TMP_DIR="${TMP_DIR:-/tmp/ezhilan-install}"

echo "========================================"
echo "  Ezhilan Agent Harness - Installer"
echo "========================================"
echo ""

# Detect OS and architecture
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
    x86_64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

echo "Detected: $OS / $ARCH"

# Check for Go (needed to build from source since no prebuilt releases yet)
if command -v go >/dev/null 2>&1; then
    echo "Go found: $(go version)"
    HAS_GO=true
else
    echo "Go not found. Ezhilan is a Go binary — you need Go installed to build from source."
    echo "Install Go from https://go.dev/dl/, then re-run this script."
    exit 1
fi

# Check for git
if ! command -v git >/dev/null 2>&1; then
    echo "git is required to fetch the source. Please install git and re-run."
    exit 1
fi

# Create install directory if needed
if [ ! -d "$INSTALL_DIR" ]; then
    echo "Creating install directory: $INSTALL_DIR"
    mkdir -p "$INSTALL_DIR" || sudo mkdir -p "$INSTALL_DIR"
fi

# Clone or update the source
rm -rf "$TMP_DIR"
mkdir -p "$TMP_DIR"

echo "Fetching Ezhilan source..."
if [ -d "$TMP_DIR/.git" ]; then
    cd "$TMP_DIR" && git pull
else
    git clone --depth 1 "$EZHILAN_REPO" "$TMP_DIR"
fi

cd "$TMP_DIR"

# Build the binary
echo "Building Ezhilan binary..."
go build -o "$TMP_DIR/ezhilan" ./cmd/ezhilan

# Install the binary
echo "Installing to $INSTALL_DIR..."
cp "$TMP_DIR/ezhilan" "$INSTALL_DIR/ezhilan"
chmod +x "$INSTALL_DIR/ezhilan"

# Verify installation
if command -v ezhilan >/dev/null 2>&1 || [ -x "$INSTALL_DIR/ezhilan" ]; then
    echo ""
    echo "========================================"
    echo "  Ezhilan installed successfully!"
    echo "========================================"
    echo ""
    echo "Binary: $INSTALL_DIR/ezhilan"
    echo "Version: $($INSTALL_DIR/ezhilan --cmd version 2>/dev/null || echo "unknown")"
    echo ""
    echo "Now run the interactive setup:"
    echo ""
    echo "  ezhilan setup"
    echo ""
    echo "This will ask for your LLM provider, API key, model, and preferences."
    echo ""
    echo "Then start using Ezhilan:"
    echo ""
    echo "  cd /path/to/your/project"
    echo "  ezhilan run"
    echo ""
else
    echo "Installation failed. Please check the output above."
    exit 1
fi

# Cleanup
rm -rf "$TMP_DIR"
