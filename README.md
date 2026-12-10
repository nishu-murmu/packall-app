<p align="center">
  <img src="assets/logo.svg" width="128" alt="Packall">
</p>

<h1 align="center">Packall</h1>

<p align="center">
  A keyboard-driven catalogue of essential Linux software.<br>
  Browse 215 curated apps, queue a few, and let Packall install them with the right package manager for your distro.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/apps-215-6E56CF" alt="apps">
  <img src="https://img.shields.io/badge/categories-14-8B5CF6" alt="categories">
  <img src="https://img.shields.io/badge/license-AGPL--3.0-green" alt="license">
</p>

---

## Install

```bash
curl -fsSL https://packall.pages.dev/install.sh | sh                 # desktop app: packall
curl -fsSL https://packall.pages.dev/install.sh | sh -s -- --tui     # terminal app: packall-tui
```

`.deb`, `.rpm`, AppImage and the TUI tarball are on the [Releases](https://github.com/nishu-murmu/packall-app/releases) page.

## Update

```bash
packall --update           # desktop app (also offered on launch and in About)
packall-tui --update       # terminal app (or press P when a new version is out)
```

Add `--check` to only check. For builds 0.5.1 and older (they still look for releases under the old repo name), or to update everything at once:

```bash
curl -fsSL https://packall.pages.dev/install.sh | sh -s -- --update
```

## Features

- **Catalogue** (`1`): 215 hand-picked apps with verified package names per distro.
  Packall picks the install method for you: native, Flatpak, Snap, AUR or the vendor's script.
- **Repositories** (`2`): every package your repositories offer, read from the
  indexes already on disk. The desktop app covers pacman and apt, and the TUI adds dnf and zypper.
  Both search the AUR when `yay` or `paru` is installed. The indexes are only as fresh as your last
  `pacman -Sy`, `apt update`, `dnf makecache` or `zypper refresh`.
- **Updates** (`5`): every outdated package as `installed → newer`. Update one, a selection, or all with `U`.
  Arch packages only update through a full `pacman -Syu`.
- **Failed downloads**: when an install fails because the package database is out of date or a
  mirror is broken, Packall offers to sync and retry, or to switch to fresh mirrors first.

## Keyboard shortcuts

| Key | Action |
|---|---|
| `/` | Search |
| `j` `k` `h` `l` | Navigate |
| `Space` / `a` / `c` | Toggle in queue / queue all shown / clear queue |
| `i` / `u` / `x` | Install / update / remove |
| `1`–`5` | Catalogue · Repositories · Installed · Managers (System Packages) · Updates |
| `U` | Update every outdated package |
| `r` / `m` | After a failed download: sync & retry / refresh mirrors, sync & retry *(TUI)* |
| `m` | Refresh mirrors, in Managers *(TUI)* |
| `Tab` | Move a search between Catalogue and Repositories *(TUI)* |
| `ctrl+c` | Cancel a batch. Press again to force-stop *(TUI)* |
| `?` | All keybindings |

## Development

```bash
npm install && npm run dev:tauri    # desktop app (Rust + Tauri deps)
go run ./cmd/packall                # TUI
npm run typecheck && npm test && npm run test:rust && go test ./...
```

Contributions are welcome. To add an app, add an entry to [`src/lib/software.ts`](src/lib/software.ts).

## License

[AGPL-3.0](LICENSE)
