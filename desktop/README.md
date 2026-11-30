# ChitraGit Desktop

A window over the same archive, engine and lock that `chitragit` and its TUI use.
It lives in its own Go module so the CLI stays pure Go with cgo off.

Status: early preview (CG-45). Linux (amd64, arm64) and Windows.

## Build

Linux needs GTK 4 and WebKitGTK 6.0:

```sh
# Debian, Ubuntu 24.04+, Raspberry Pi OS (bookworm)
sudo apt install libgtk-4-dev libwebkitgtk-6.0-dev
# Arch, CachyOS
sudo pacman -S gtk4 webkitgtk-6.0
```

Windows needs nothing extra (WebView2 ships with Windows 10 and 11).

```sh
cd desktop
go build -tags production -o chitragit-desktop .
./chitragit-desktop --archive ~/code
```

Without `--archive` it searches upward from the working folder, like the CLI.

## Rules

- Every action calls `internal/frontend` and `internal/engine`, never the store or git
  directly. depguard enforces this (`desktop-boundary` in `.golangci.yml`).
- The archive is opened read-only. The lock is taken only while a write runs, so the
  app never blocks the CLI or a scheduled sync.
- Text from the archive is set with `textContent`, never as HTML.
