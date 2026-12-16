#!/bin/bash

INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
EXECUTABLE_NAME=sshm
EXECUTABLE_PATH="$INSTALL_DIR/$EXECUTABLE_NAME"
USE_SUDO="false"
OS=""
ARCH=""
FORCE_INSTALL="${FORCE_INSTALL:-false}"
SSHM_VERSION="${SSHM_VERSION:-latest}"
FROM_SOURCE="${SSHM_FROM_SOURCE:-${FROM_SOURCE:-false}}"

# Resolve the directory containing this script so --from-source can build the
# checkout it lives in. When the script is piped from curl, BASH_SOURCE is not
# a real file and source installation is unavailable.
SCRIPT_DIR=""
if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
    SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
fi

RED='\033[0;31m'
PURPLE='\033[0;35m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

usage() {
    printf "${PURPLE}SSHM Installation Script${NC}\n\n"
    printf "Usage:\n"
    printf "  Default (latest stable):     ${GREEN}bash install.sh${NC}\n"
    printf "  Specific version:            ${GREEN}SSHM_VERSION=v1.8.0 bash install.sh${NC}\n"
    printf "  Beta/pre-release:            ${GREEN}SSHM_VERSION=v1.8.1-beta bash install.sh${NC}\n"
    printf "  Force install:               ${GREEN}FORCE_INSTALL=true bash install.sh${NC}\n"
    printf "  Custom install directory:    ${GREEN}INSTALL_DIR=/opt/bin bash install.sh${NC}\n"
    printf "  Build this checkout:         ${GREEN}bash install.sh --from-source${NC}\n\n"
    printf "Environment variables:\n"
    printf "  SSHM_VERSION     - Version to install (default: latest)\n"
    printf "  FORCE_INSTALL    - Skip confirmation prompts (default: false)\n"
    printf "  INSTALL_DIR      - Installation directory (default: /usr/local/bin)\n"
    printf "  SSHM_FROM_SOURCE - Build the local checkout instead of downloading (default: false)\n\n"
}

setSystem() {
    ARCH=$(uname -m)
    case $ARCH in
        i386|i686) ARCH="amd64" ;;
        x86_64) ARCH="amd64";;
        armv6*) ARCH="armv6" ;;
        armv7*) ARCH="armv7" ;;
        aarch64*) ARCH="arm64" ;;
        arm64) ARCH="arm64" ;;
    esac

    OS=$(echo `uname`|tr '[:upper:]' '[:lower:]')
    
    # Use sudo if we're in linux or darwin (macOS) and sudo exists
    if [[ ( "$OS" = "linux" || "$OS" = "darwin" ) && -n "$(command -v sudo)" ]]; then
        USE_SUDO="true"
    fi
}

runAsRoot() {
    local CMD="$*"
    if [ "$USE_SUDO" = "true" ]; then
        printf "${PURPLE}We need sudo access to install SSHM to $INSTALL_DIR ${NC}\n"
        CMD="sudo $CMD"
    fi
    $CMD
}

getLatestVersion() {
    if [ "$SSHM_VERSION" = "latest" ]; then
        printf "${YELLOW}Fetching latest stable version...${NC}\n"
        LATEST_VERSION=$(curl -s https://api.github.com/repos/Gu1llaum-3/sshm/releases/latest | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')
        if [ -z "$LATEST_VERSION" ]; then
            printf "${RED}Failed to fetch latest version${NC}\n"
            exit 1
        fi
    else
        printf "${YELLOW}Using specified version: $SSHM_VERSION${NC}\n"
        # Validate that the specified version exists
        RELEASE_CHECK=$(curl -s "https://api.github.com/repos/Gu1llaum-3/sshm/releases/tags/$SSHM_VERSION" | grep '"tag_name":')
        if [ -z "$RELEASE_CHECK" ]; then
            printf "${RED}Version $SSHM_VERSION not found. Available versions:${NC}\n"
            curl -s https://api.github.com/repos/Gu1llaum-3/sshm/releases | grep '"tag_name":' | head -10 | sed -E 's/.*"([^"]+)".*/  - \1/'
            exit 1
        fi
        LATEST_VERSION="$SSHM_VERSION"
    fi
    printf "${GREEN}Installing version: $LATEST_VERSION${NC}\n"
}

# isLocalCheckout reports whether the script is inside a cloned source tree.
isLocalCheckout() {
    [ -n "$SCRIPT_DIR" ] && [ -f "$SCRIPT_DIR/../go.mod" ]
}

# buildFromSource builds the checkout containing install/unix.sh and prepares
# it as "sshm-tmp", the file install() expects. This is how a development
# branch can be installed without publishing a release.
buildFromSource() {
    if ! isLocalCheckout; then
        printf "${RED}--from-source requires the script to run from the SSHM checkout (install/unix.sh)${NC}\n"
        exit 1
    fi

    local repo_dir
    repo_dir=$(cd "$SCRIPT_DIR/.." && pwd)

    if ! command -v go >/dev/null 2>&1; then
        printf "${RED}Go is required for --from-source. Install Go 1.27+ and try again.${NC}\n"
        exit 1
    fi

    LATEST_VERSION="$SSHM_VERSION"
    if [ "$LATEST_VERSION" = "latest" ]; then
        if command -v git >/dev/null 2>&1 && git -C "$repo_dir" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
            LATEST_VERSION=$(git -C "$repo_dir" describe --tags --always --dirty 2>/dev/null || echo "dev")
        else
            LATEST_VERSION="dev"
        fi
    fi

    printf "${YELLOW}Building $LATEST_VERSION from $repo_dir...${NC}\n"
    local build_dir="$PWD"
    ( cd "$repo_dir" && go build -ldflags="-s -w -X github.com/Gu1llaum-3/sshm/cmd.AppVersion=$LATEST_VERSION" -o "$build_dir/sshm-tmp" . )
    if [ $? -ne 0 ] || [ ! -f "$build_dir/sshm-tmp" ]; then
        printf "${RED}Failed to build SSHM from source${NC}\n"
        exit 1
    fi
    printf "${GREEN}Built version: $LATEST_VERSION${NC}\n"
}

downloadBinary() {
    # Map OS names to match GoReleaser format
    local GORELEASER_OS="$OS"
    case $OS in
        "darwin") GORELEASER_OS="Darwin" ;;
        "linux") GORELEASER_OS="Linux" ;;
        "windows") GORELEASER_OS="Windows" ;;
    esac
    
    # Map architecture names to match GoReleaser format  
    local GORELEASER_ARCH="$ARCH"
    case $ARCH in
        "amd64") GORELEASER_ARCH="x86_64" ;;
        "arm64") GORELEASER_ARCH="arm64" ;;
        "386") GORELEASER_ARCH="i386" ;;
        "armv6") GORELEASER_ARCH="armv6" ;;
        "armv7") GORELEASER_ARCH="armv7" ;;
    esac
    
    # GoReleaser format: sshm_Linux_armv7.tar.gz
    GITHUB_FILE="sshm_${GORELEASER_OS}_${GORELEASER_ARCH}.tar.gz"
    GITHUB_URL="https://github.com/Gu1llaum-3/sshm/releases/download/$LATEST_VERSION/$GITHUB_FILE"
    
    printf "${YELLOW}Downloading $GITHUB_FILE...${NC}\n"
    curl -L "$GITHUB_URL" --progress-bar --output "sshm-tmp.tar.gz"
    
    if [ $? -ne 0 ]; then
        printf "${RED}Failed to download binary${NC}\n"
        exit 1
    fi
    
    # Extract the binary
    tar -xzf "sshm-tmp.tar.gz"
    if [ $? -ne 0 ]; then
        printf "${RED}Failed to extract binary${NC}\n"
        exit 1
    fi
    
    # GoReleaser extracts the binary as just "sshm", not with the platform suffix
    EXTRACTED_BINARY="./sshm"
    if [ ! -f "$EXTRACTED_BINARY" ]; then
        printf "${RED}Could not find extracted binary: $EXTRACTED_BINARY${NC}\n"
        exit 1
    fi
    
    mv "$EXTRACTED_BINARY" "sshm-tmp"
    rm -f "sshm-tmp.tar.gz"
}

install() {
    printf "${YELLOW}Installing SSHM...${NC}\n"
    
    # Create the install directory if needed, as the user first so that a
    # directory under $HOME doesn't end up owned by root
    if [ ! -d "$INSTALL_DIR" ]; then
        mkdir -p "$INSTALL_DIR" 2>/dev/null || runAsRoot mkdir -p "$INSTALL_DIR"
        if [ $? -ne 0 ]; then
            printf "${RED}Failed to create $INSTALL_DIR${NC}\n"
            exit 1
        fi
    fi
    
    # Backup old version if it exists to prevent interference during installation
    OLD_BACKUP=""
    if [ -f "$EXECUTABLE_PATH" ]; then
        OLD_BACKUP="$EXECUTABLE_PATH.backup.$$"
        runAsRoot mv "$EXECUTABLE_PATH" "$OLD_BACKUP"
    fi
    
    chmod +x "sshm-tmp"
    if [ $? -ne 0 ]; then
        printf "${RED}Failed to set permissions${NC}\n"
        # Restore backup if installation fails
        if [ -n "$OLD_BACKUP" ] && [ -f "$OLD_BACKUP" ]; then
            runAsRoot mv "$OLD_BACKUP" "$EXECUTABLE_PATH"
        fi
        exit 1
    fi

    runAsRoot mv "sshm-tmp" "$EXECUTABLE_PATH"
    if [ $? -ne 0 ]; then
        printf "${RED}Failed to install binary${NC}\n"
        # Restore backup if installation fails
        if [ -n "$OLD_BACKUP" ] && [ -f "$OLD_BACKUP" ]; then
            runAsRoot mv "$OLD_BACKUP" "$EXECUTABLE_PATH"
        fi
        exit 1
    fi
    
    # Clean up backup if installation succeeded
    if [ -n "$OLD_BACKUP" ] && [ -f "$OLD_BACKUP" ]; then
        runAsRoot rm -f "$OLD_BACKUP"
    fi
}

cleanup() {
    rm -f "sshm-tmp" "sshm-tmp.tar.gz" "sshm-${OS}-${ARCH}"
}

# tmux is optional: only the multi-host session feature needs it. Point the
# user at the right package manager instead of installing it silently.
checkTmux() {
    if command -v tmux >/dev/null 2>&1; then
        printf "${GREEN}tmux found: $(tmux -V 2>/dev/null)${NC}\n"
        return
    fi

    printf "\n${YELLOW}Optional dependency missing: tmux${NC}\n"
    printf "SSHM works without tmux, but multi-host sessions need it. Install with:\n"
    case "$OS" in
        darwin)
            printf "  brew install tmux\n"
            ;;
        linux)
            if command -v apt-get >/dev/null 2>&1; then
                printf "  sudo apt install tmux\n"
            fi
            if command -v dnf >/dev/null 2>&1; then
                printf "  sudo dnf install tmux\n"
            fi
            if command -v pacman >/dev/null 2>&1; then
                printf "  sudo pacman -S tmux\n"
            fi
            if command -v apk >/dev/null 2>&1; then
                printf "  sudo apk add tmux\n"
            fi
            ;;
        *)
            printf "  See https://github.com/tmux/tmux/wiki/Installing\n"
            ;;
    esac
    printf "\n"
}

checkExisting() {
    if command -v sshm >/dev/null 2>&1; then
        CURRENT_VERSION=$(sshm --version 2>/dev/null | grep -o 'version.*' | cut -d' ' -f2 || echo "unknown")
        printf "${YELLOW}SSHM is already installed (version: $CURRENT_VERSION)${NC}\n"
        
        # Check if FORCE_INSTALL is set
        if [ "$FORCE_INSTALL" = "true" ]; then
            printf "${GREEN}Force install enabled, proceeding with installation...${NC}\n"
            return
        fi
        
        # Check if running via pipe (stdin is not a terminal)
        if [ ! -t 0 ]; then
            printf "${YELLOW}Running via pipe - automatically proceeding with installation...${NC}\n"
            printf "${YELLOW}Use 'FORCE_INSTALL=false bash -c \"\$(curl -sSL ...)\"' to disable auto-install${NC}\n"
            return
        fi
        
        printf "${YELLOW}Do you want to overwrite it? [y/N]: ${NC}"
        read -r response
        case "$response" in
            [yY][eE][sS]|[yY]) 
                printf "${GREEN}Proceeding with installation...${NC}\n"
                ;;
            *)
                printf "${GREEN}Installation cancelled.${NC}\n"
                exit 0
                ;;
        esac
    fi
}

main() {
    # Parse the optional arguments. The one-line installer is still plain
    # "bash install.sh"; --from-source is only for local development builds.
    while [ $# -gt 0 ]; do
        case "$1" in
            -h|--help|help)
                usage
                exit 0
                ;;
            --from-source)
                FROM_SOURCE="true"
                ;;
            *)
                printf "${RED}Unknown option: $1${NC}\n\n"
                usage
                exit 1
                ;;
        esac
        shift
    done

    printf "${PURPLE}Installing SSHM - SSH Connection Manager${NC}\n\n"
    
    # Set up system detection
    setSystem
    printf "${GREEN}Detected system: $OS ($ARCH)${NC}\n"

    if [ "$FROM_SOURCE" = "true" ]; then
        # Check if already installed (this might prompt user)
        checkExisting
        buildFromSource
    else
        # Get and validate version FIRST (this can fail early)
        getLatestVersion

        if isLocalCheckout; then
            printf "${YELLOW}Tip: run 'bash install/unix.sh --from-source' to build this checkout instead of downloading the latest release.${NC}\n"
        fi

        # Check if already installed (this might prompt user)
        checkExisting

        # Download and install
        downloadBinary
    fi

    install
    cleanup
    
    printf "\n${GREEN}✅ SSHM was installed successfully to: ${NC}$EXECUTABLE_PATH\n"
    printf "${GREEN}You can now use 'sshm' command to manage your SSH connections!${NC}\n\n"
    
    # Show version
    printf "${YELLOW}Verifying installation...${NC}\n"
    if command -v sshm >/dev/null 2>&1; then
        # Use the full path to ensure we're using the newly installed version
        "$EXECUTABLE_PATH" --version 2>/dev/null || echo "Version check failed, but installation completed"
    else
        printf "${RED}Warning: 'sshm' command not found in PATH. You may need to restart your terminal or add $INSTALL_DIR to your PATH.${NC}\n"
    fi

    checkTmux
}

# Trap to cleanup on exit
trap cleanup EXIT

main "$@"
