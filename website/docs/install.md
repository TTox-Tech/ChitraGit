# Install

ChitraGit is one binary with no dependencies other than **Git 2.30 or newer**.
It runs on Linux (glibc and musl), macOS 12+ and Windows 10/11, on x86-64 and ARM64.

=== "Windows"

    With [Winget](https://learn.microsoft.com/windows/package-manager/):

    ```powershell
    winget install TTox-Tech.ChitraGit
    ```

    With [Scoop](https://scoop.sh):

    ```powershell
    scoop bucket add chitragit https://github.com/TTox-Tech/ChitraGit
    scoop install chitragit/chitragit
    ```

    Or with the install script (puts `chitragit.exe` in
    `%LOCALAPPDATA%\Programs\chitragit` and adds it to your PATH):

    ```powershell
    irm https://raw.githubusercontent.com/TTox-Tech/ChitraGit/main/install.ps1 | iex
    ```

=== "Debian, Ubuntu, Raspberry Pi OS"

    Every release has a `.deb` for x86-64 (`amd64`) and ARM64 (`arm64`). It puts
    `chitragit` and the short name `chit` in `/usr/bin`, with completions for bash, zsh
    and fish, and pulls in `git` (and `git-lfs` when your apt installs recommended packages).

    ```sh
    tag="$(curl -fsSL https://api.github.com/repos/TTox-Tech/ChitraGit/releases/latest | grep -m1 '"tag_name"' | cut -d'"' -f4)"
    arch="$(dpkg --print-architecture)"    # amd64 or arm64
    cd "$(mktemp -d)"
    curl -fLO "https://github.com/TTox-Tech/ChitraGit/releases/download/$tag/chitragit_${tag#v}_${arch}.deb"
    curl -fLO "https://github.com/TTox-Tech/ChitraGit/releases/download/$tag/checksums.txt"
    sha256sum --ignore-missing --check checksums.txt
    sudo apt install "./chitragit_${tag#v}_${arch}.deb"
    ```

    The first line picks the latest stable release. For a release candidate, set it
    yourself: `tag=v1.0.0-rc.1`. To update, run the same lines again. To remove it: `sudo apt remove chitragit`
    (your archive and settings stay where they are).

    **Raspberry Pi.** The `arm64` package runs on a Raspberry Pi 4 or 5 (and a Pi 3, Zero 2 W
    or CM4) with the **64-bit** Raspberry Pi OS, or any other 64-bit Debian or Ubuntu. 4 GB,
    8 GB and 16 GB models all work; check which OS you have with `dpkg --print-architecture`.
    If it says `armhf`, that is the 32-bit OS, which ChitraGit does not support: install the
    64-bit Raspberry Pi OS instead. Keep the archive on an SSD or a good USB drive rather
    than the SD card if it is large, since a sync writes a lot of small files.

=== "Arch Linux"

    From the [AUR](https://aur.archlinux.org) with your helper, for x86-64 and ARM64
    (Arch Linux ARM, on a Raspberry Pi 4 or 5 too). The AUR gets stable releases only,
    from v1.0.0 on:

    ```sh
    yay -S chitragit-bin     # the release binary
    yay -S chitragit         # or build it from source (needs go)
    ```

    Or install the release package straight away with pacman (set `tag=v1.0.0-rc.1`
    yourself for a release candidate):

    ```sh
    tag="$(curl -fsSL https://api.github.com/repos/TTox-Tech/ChitraGit/releases/latest | grep -m1 '"tag_name"' | cut -d'"' -f4)"
    v="$(echo "${tag#v}" | tr -d -)"    # 1.0.0, or 1.0.0rc.1 for 1.0.0-rc.1
    arch="$(uname -m)"                  # x86_64 or aarch64
    cd "$(mktemp -d)"
    curl -fLO "https://github.com/TTox-Tech/ChitraGit/releases/download/$tag/chitragit-${v}-1-${arch}.pkg.tar.zst"
    curl -fLO "https://github.com/TTox-Tech/ChitraGit/releases/download/$tag/checksums.txt"
    sha256sum --ignore-missing --check checksums.txt
    sudo pacman -U "chitragit-${v}-1-${arch}.pkg.tar.zst"
    ```

    Both put `chitragit` and `chit` in `/usr/bin`, with completions for bash, zsh and fish.
    `git-lfs` is optional: `sudo pacman -S git-lfs` if your repos use Git LFS.

=== "macOS and Linux"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/TTox-Tech/ChitraGit/main/install.sh | sh
    ```

    The script puts `chitragit` in `~/.local/bin`.

=== "From source"

    With [Go 1.26+](https://go.dev/dl/):

    ```sh
    go install github.com/TTox-Tech/chitragit/cmd/chitragit@latest
    ```

The install scripts download the latest release for your OS and CPU and **refuse to install
it if its checksum does not match** `checksums.txt`. Two settings change what they do:

| Variable | |
|---|---|
| `CHITRAGIT_VERSION` | a tag such as `v1.0.0` (default: the latest release) |
| `CHITRAGIT_INSTALL_DIR` | where to put the binary |
| `CHITRAGIT_ALIASES` | short names for the same program: any of `chit`, `cg`, `git-chit` (default `chit`, `none` for none). A name another program already uses is skipped. |

## Download by hand

Every [release](https://github.com/TTox-Tech/ChitraGit/releases) has an archive per OS and
CPU, an SBOM per archive (`<archive>.sbom.json`), Linux packages (`.deb` and Arch
`.pkg.tar.zst`, for x86-64 and ARM64), a source tarball, a `checksums.txt` and its signature
`checksums.txt.sigstore.json`. The checks below work the same way for the packages.

## Verify your download

There are two independent checks. Either one is enough to trust an archive; the release
workflow runs both on every release.

**1. The signed checksums** ([cosign](https://docs.sigstore.dev/cosign/system_config/installation/)).
`checksums.txt` is signed by ChitraGit's release workflow, with no long-lived key: the
signature names the workflow and the tag it ran for. Check the signature, then the archive:

```sh
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/TTox-Tech/ChitraGit/\.github/workflows/release\.yml@refs/tags/v'
sha256sum --ignore-missing --check checksums.txt      # macOS: shasum -a 256 --ignore-missing -c checksums.txt
```

On Windows (PowerShell), compare the hash yourself after the cosign check:

```powershell
(Get-FileHash chitragit_1.0.0_windows_amd64.zip -Algorithm SHA256).Hash.ToLower()
Select-String chitragit_1.0.0_windows_amd64.zip checksums.txt
```

**2. The build provenance** ([GitHub CLI](https://cli.github.com)). GitHub Actions signs a
record of which workflow, commit and tag built each archive:

```sh
gh attestation verify chitragit_1.0.0_linux_amd64.tar.gz --repo TTox-Tech/ChitraGit
```

If a check fails, do not run the file, and tell us at **contact@ttox.tech**. Releases before
v1.0.0-rc.1 have provenance but no signed checksums.

## Check the install

```sh
chitragit version
chitragit doctor     # git, Git LFS, database, config and terminal
```

## Shell completion

Tab completes commands, flags and their values. Pick your shell, then open a new terminal.

**bash** (needs the `bash-completion` package, bash 4 or newer):

```sh
mkdir -p ~/.local/share/bash-completion/completions
chitragit completion bash > ~/.local/share/bash-completion/completions/chitragit
```

**zsh** (completion must be on: `autoload -U compinit && compinit` in `~/.zshrc`):

```sh
chitragit completion zsh > "${fpath[1]}/_chitragit"
```

**fish**:

```sh
chitragit completion fish > ~/.config/fish/completions/chitragit.fish
```

**PowerShell** (Windows, or `pwsh` anywhere): add this line to your profile (`notepad $PROFILE`):

```powershell
chitragit completion powershell | Out-String | Invoke-Expression
```

Every script is generated and loaded by its shell in ChitraGit's tests.
