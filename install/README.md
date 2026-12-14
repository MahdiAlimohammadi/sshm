# Installation Scripts

This directory contains installation scripts for SSHM.

## Unix/Linux/macOS Installation

### Quick Install (Recommended)

```bash
curl -sSL https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/unix.sh | bash
```

**Note:** When using the pipe method, the installer will automatically proceed with installation if SSHM is already installed.

### Install From a Local Checkout (Branch / Development Builds)

The one-line installer always downloads the latest stable release. To install
the code from a cloned repository, including an unpublished branch or commit:

```bash
cd sshm
bash install/unix.sh --from-source
```

This builds the checkout that contains `install/unix.sh` and installs that
binary. It requires Go 1.27+ and can be combined with the usual variables:

```bash
INSTALL_DIR="$HOME/.local/bin" bash install/unix.sh --from-source
SSHM_FROM_SOURCE=true bash install/unix.sh
SSHM_VERSION=my-branch bash install/unix.sh --from-source
```

The version reported by the built binary defaults to
`git describe --tags --always`, so a branch install is easy to recognise.

## Windows Installation

### Quick Install (Recommended)

```powershell
irm https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/windows.ps1 | iex
```

### Install Options

**Force install without prompts:**
```powershell
iex "& { $(irm https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/windows.ps1) } -Force"
```

**Custom installation directory:**
```powershell
iex "& { $(irm https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/windows.ps1) } -InstallDir 'C:\tools'"
```

## Unix/Linux/macOS Advanced Options

**Force install without prompts:**
```bash
FORCE_INSTALL=true bash -c "$(curl -sSL https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/unix.sh)"
```

**Disable auto-install when using pipe:**
```bash
FORCE_INSTALL=false bash -c "$(curl -sSL https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/unix.sh)"
```

### Manual Install

1. Download the script:
```bash
curl -O https://raw.githubusercontent.com/Gu1llaum-3/sshm/main/install/unix.sh
```

2. Make it executable:
```bash
chmod +x unix.sh
```

3. Run the installer:
```bash
./unix.sh
```

## What the installer does

1. **Detects your system** - Automatically detects your OS (Linux/macOS) and architecture (AMD64/ARM64)
2. **Fetches latest version** - Gets the latest release from GitHub (or builds the local checkout with `--from-source`)
3. **Downloads binary** - Downloads the appropriate binary for your system, or compiles it from source
4. **Installs to /usr/local/bin** - Installs the binary with proper permissions
5. **Verifies installation** - Checks that the installation was successful
6. **Checks for tmux** - tmux is optional; the installer prints the right install command for your package manager if it is missing (tmux is only needed for multi-host sessions)

## Supported Platforms

- **Linux**: AMD64, ARM64
- **macOS**: AMD64 (Intel), ARM64 (Apple Silicon)

## Requirements

- `curl` - for downloading
- `tar` - for extracting archives
- `tmux` (optional) - required only for opening several hosts in one tmux window with `t` in the TUI
- `sudo` access - for installing to `/usr/local/bin`

## Uninstall

To uninstall SSHM:

```bash
sudo rm /usr/local/bin/sshm
```
