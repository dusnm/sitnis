# Sitniš za računar

The desktop app for Linux, Windows and macOS. It's a window onto your own
Sitniš server: on first launch it asks for the server's address, then shows
that server's web app, the same one you'd open in a browser. Because the
interface comes from the server, it always matches the server's version;
the app itself only needs updating when the window around it changes, so
it has a version of its own (1.0.0 and up, apart from the server's).

## Installing

Every desktop release on GitHub (`desktop-vX.Y.Z`) carries the app:

| System | File | Updates |
|---|---|---|
| Windows 10/11 | winget: `winget install dusnm.Sitnis`, or `sitnis-desktop_X.Y.Z_windows_x64-setup.exe` | `winget upgrade dusnm.Sitnis`, or the next release's installer |
| macOS 11+ | Homebrew: `brew install --cask dusnm/sitnis/sitnis`, or `sitnis-desktop_X.Y.Z_darwin_universal.dmg` | `brew upgrade --cask sitnis`, or the next release's .dmg |
| Debian, Ubuntu | `sitnis-desktop_X.Y.Z_linux_amd64.deb` | install the next release's .deb |
| Fedora, openSUSE | `sitnis-desktop_X.Y.Z_linux_x86_64.rpm` | install the next release's .rpm |
| Arch Linux | AUR: `sitnis-desktop-bin` | your AUR helper |
| Any Linux | Flathub: `rs.sitnis.Sitnis` | `flatpak update` |

The builds aren't code-signed yet:

- **macOS:** the first time, right-click (or Control-click) the app and
  choose **Open**, then **Open** again. After that it opens normally.
- **Windows:** SmartScreen may say it protected your PC: choose **More
  info**, then **Run anyway**.

## Using it

- **Connecting:** type the address you open in the browser
  (`https://sitnis.example.com`). Without `https://` it's added; for
  `localhost` and `127.0.0.1`, plain `http://`. The app checks that a
  Sitniš server answers there. A plain `http://` address works, after a
  warning: on anything but your home network, use HTTPS.
- **Each start** the app checks the server first. If it doesn't answer,
  you can try again, open it anyway (pages you've opened before work
  offline, as in the browser), or choose another server.
- **Another server:** in the web app, the avatar menu → **Promeni server**
  (on macOS also Sitniš → Promeni server…). You stay signed in to the old
  one until you sign out there.
- **Downloads** (item exports, PDF reports, your data export) go to the
  Downloads folder, never over an existing file, and a notification says
  so.
- **Links** to anything but your server open in your browser.
- **Scanning:** the camera works as in the browser; the system asks for
  permission the first time (on macOS once for the app).

- **Notifications:** what arrives in **Obaveštenja** shows as a system
  notification while the app is open, also with its window in the
  background or minimised; clicking one (on Linux) opens what it's about.
  Not while the window is in front, where the badge shows it. Turn them
  off for this computer in Podešavanja → Obaveštenja. The web views have
  no web push, so they arrive only while the app runs; email always does.
  - Linux: the freedesktop notification service that libnotify uses
    (GNOME, KDE, dunst, mako, …), named after the app's desktop entry, so
    it shows the app's icon and can be muted in the system's settings.
  - Windows: toasts; macOS: Notification Center (the system asks once).
  - The app checks the inbox every minute, and shows at most three at
    once; more become one "N novih obaveštenja".

- **Tray icon:** closing the window leaves Sitniš running in the tray, so
  notifications keep arriving; the first time, a notification says so.
  The tray's menu:
  - **Otvori Sitniš**;
  - **Skeniraj račun**, **Dodaj trošak** and **Obaveštenja**, straight to
    those pages; Obaveštenja shows the unread count, as does the icon's
    tooltip ("Sitniš · 3 nepročitana");
  - **Obaveštenja na računaru**, the same switch as in Settings (greyed
    out until signed in);
  - **Pokreni pri prijavi**: Sitniš starts at login, hidden in the tray
    (with no tray after 10 seconds, it shows the window). On Linux this is
    a desktop entry in `$XDG_CONFIG_HOME/autostart`; on Windows the Run
    key, on macOS a login item. The Flatpak leaves it out: start it at
    login from the desktop's own settings;
  - **Izađi**, which quits.

  On Windows and macOS a click on the icon opens the window, and on macOS
  so does the Dock icon. Starting Sitniš again also brings the window back.
  - Linux needs `libayatana-appindicator` (the .deb pulls it in; the
    .rpm and AUR package recommend it) and a desktop that shows tray
    icons: KDE, Xfce, Cinnamon, Ubuntu's GNOME, or GNOME with the
    *AppIndicator and KStatusNotifierItem Support* extension. Without
    either, closing the window quits Sitniš, as it did before; the app
    checks at each close.

- **`sitnis://` links:** `sitnis://<server>/<page>` opens that page of
  that server in the app, e.g. `sitnis://sitnis.example.com/inbox`. In a
  browser on a computer, the avatar menu offers **Otvori u aplikaciji**
  for people who use the app (one of their sessions is it), and an
  invitation link offers to open the invitation in the app. Emails keep
  https links, since webmail strips other kinds.
  - A link for the connected server opens at once, also when it starts
    the app. With no server connected, it connects after checking that a
    Sitniš server answers. A link for another server asks before
    switching; the sign-in to the old one stays.
  - Any web page can start a link, so the app takes only a host and a
    page path from it: no credentials, nothing but http(s) to that host.
  - The .deb, .rpm, Flatpak and AUR packages register the scheme through
    the desktop entry (`MimeType=x-scheme-handler/sitnis`), the Windows
    installers in the registry, macOS in the app's Info.plist. A run from
    source doesn't claim it; try one with
    `./target/debug/sitnis-desktop sitnis://localhost:18095/inbox`.

## Where it keeps its files

Each kind of file goes where the system expects it; nothing is put loose in
your home folder. The folder name is the app ID, `rs.sitnis.Sitnis`.

| | Linux | macOS | Windows |
|---|---|---|---|
| **Settings** (the server) | `$XDG_CONFIG_HOME/rs.sitnis.Sitnis` (`~/.config/…`) | `~/Library/Application Support/rs.sitnis.Sitnis` | `%APPDATA%\rs.sitnis.Sitnis` |
| **Web data** (sign-in, offline copy) | `$XDG_DATA_HOME/rs.sitnis.Sitnis` (`~/.local/share/…`) | `~/Library/WebKit/rs.sitnis.Sitnis` | `%LOCALAPPDATA%\rs.sitnis.Sitnis\EBWebView` |
| **Caches** (safe to delete) | `$XDG_CACHE_HOME/rs.sitnis.Sitnis` (`~/.cache/…`) | `~/Library/Caches/rs.sitnis.Sitnis` | `%LOCALAPPDATA%\rs.sitnis.Sitnis\cache` |
| **Window size, logs** | `$XDG_STATE_HOME/rs.sitnis.Sitnis` (`~/.local/state/…`) | `~/Library/Application Support/…`, logs in `~/Library/Logs/rs.sitnis.Sitnis` | `%LOCALAPPDATA%\rs.sitnis.Sitnis` |

On Linux the `XDG_*` variables are honoured when set to absolute paths, as
the XDG Base Directory spec says; otherwise the defaults in brackets. In
the Flatpak they point into `~/.var/app/rs.sitnis.Sitnis/`. WebKitGTK keeps
no HTTP disk cache there: as Tauri sets it up it would sit in the data
folder, and the app doesn't need one, since the server's service worker
keeps its files offline. The cache folder holds what GTK and the graphics
drivers cache under their own names (`mesa_shader_cache`, …), as on any
GTK app.

**Starting over:** the connect screen's **Zaboravi podatke…** deletes the
web data and caches (your sign-in and offline copies, never anything on
the server) and the chosen server, and restarts the app. Deleting the
folders above by hand, with the app closed, does the same.

## Building

You need Rust (stable), Node.js 22, and on Linux WebKitGTK 4.1 and GTK 3:

```sh
sudo pacman -S --needed rustup base-devel webkit2gtk-4.1   # Arch
rustup default stable
```

```sh
task desktop:dev      # run from source; connect to http://localhost:18095
task desktop:test     # cargo fmt --check, clippy -D warnings, cargo test
task desktop:build    # .deb and .rpm in desktop/src-tauri/target/release/bundle
task desktop:package -- X.Y.Z  # every package of desktop-vX.Y.Z, in dist/desktop/X.Y.Z
task desktop:release -- X.Y.Z  # the same, then attach them to the GitHub release
task desktop:icons    # regenerate the icons from ui/static/logo.svg
```

A run from source has the version in `tauri.conf.json`. On Linux it goes by the app ID `rs.sitnis.Sitnis.Devel`: its own
folders (`~/.config/rs.sitnis.Sitnis.Devel`, …) and its own sign-in, so it
runs beside an installed app. `task desktop:dev` installs a hidden desktop
entry for that ID in `~/.local/share/applications`, which is where GNOME
finds the window's icon.

Layout:

```
desktop/connect/          the connect screen: plain HTML, CSS and JS
desktop/src-tauri/        the Rust shell (Tauri 2)
  src/lib.rs              window, commands, downloads, camera, updater
  src/nav.rs              which addresses stay in the window; reading typed addresses
  src/paths.rs            where files go (XDG on Linux)
  src/notify.rs           system notifications (freedesktop D-Bus on Linux)
  src/tray.rs             the tray icon and its menu; closing to it where there's one
  src/autostart.rs        starting at login
  src/links.rs            sitnis:// links
  src/store.rs            settings.json and window.json
  capabilities/connect.json   what the connect screen may call
packaging/linux/          AppStream metainfo
packaging/flatpak/        Flathub manifest, vendored crates
packaging/aur/            PKGBUILD for sitnis-desktop-bin
```

The server's pages get exactly four commands, `forget_server`,
`app_info`, `show_notification` and `update_tray` (the unread count and
the notification switch, for the tray's menu), through a capability added for that
server's origin only; no other site can call the app. `app_info` lists
the app's `features` (`notifications`, `tray`), so a newer server doesn't call
commands an older app lacks. A notification may only open a page of the
server (`notify::page_path`). To see one sent on Linux:
`cargo test -- --ignored shows_a_notification`. The web app recognises the app by
`SitnisDesktop/<version>` at the end of the user agent.

## Releasing

The app has its own version, apart from the server's: it is set in
`desktop/src-tauri/tauri.conf.json` (with `Cargo.toml` and `package.json`
kept in step) and released under `desktop-vX.Y.Z` tags, each with its own
GitHub release. It only needs a release when the app itself changes; the
server tells it apart by the `features` it reports, not by its version.
The packages are built by hand; no CI builds them.

1. **Version:** `task desktop:version -- X.Y.Z`, add the release to
   `packaging/linux/rs.sitnis.Sitnis.metainfo.xml`, commit, then tag that
   commit and push the tag:

   ```sh
   git tag desktop-vX.Y.Z && git push origin desktop-vX.Y.Z
   ```

2. **GitHub release**, never marked Latest, so the server's release stays
   the one people land on:

   ```sh
   gh release create desktop-vX.Y.Z --verify-tag --latest=false --title "Sitniš za računar X.Y.Z" --notes-file notes.md
   ```

3. **Packages:** `task desktop:release -- X.Y.Z` builds them from the tag
   (not the checkout, which may hold other work) into
   `dist/desktop/X.Y.Z/` and uploads the ones the release doesn't have
   yet, then a `.sha256` file for all of them. A file already on the
   release is never replaced: builds aren't byte-for-byte reproducible,
   and the AUR package checks the .deb's checksum.
   `task desktop:package -- X.Y.Z` stops before the upload. It runs:
   - `desktop:deb` and `desktop:rpm`: `sitnis-desktop_X.Y.Z_linux_amd64.deb`
     (the AUR package downloads it by that name) and `…_linux_x86_64.rpm`;
   - `desktop:homebrew`: the cask, `packaging/homebrew/Casks/sitnis.rb`,
     for the .dmg. A .dmg can only be built on a Mac: with both Rust
     targets (`rustup target add aarch64-apple-darwin
     x86_64-apple-darwin`), `npx tauri build --target universal-apple-darwin
     --bundles app,dmg` in `desktop/`. Put it in `dist/desktop/X.Y.Z/` as
     `sitnis-desktop_X.Y.Z_darwin_universal.dmg` (or upload it to the
     release); without one, this step is skipped with a note;
   - `desktop:winget`: `sitnis-desktop_X.Y.Z_windows_x64-setup.exe`,
     cross-compiled with `cargo-xwin` (Tauri calls building Windows
     installers on Linux experimental; there is no .msi, which needs WiX
     on Windows), and the winget manifests in
     `packaging/winget/manifests/`.

   They're built in an Ubuntu 22.04 container
   (`packaging/linux/Dockerfile`), as your user. The container is for
   glibc: a package needs the glibc it was built against or newer, and
   22.04's runs on Debian 12, Ubuntu 22.04 and later. Cargo's downloads,
   the target folder and the Windows SDK are cached in
   `~/.cache/sitnis-desktop-build`.

4. **AUR:** `task desktop:aur -- X.Y.Z` (it also builds and installs the
   package with `makepkg -si`, asking for your password), then commit
   `PKGBUILD` and `.SRCINFO` here and to the AUR repository, and push.
5. **Flathub:** in the `rs.sitnis.Sitnis` Flathub repository, set the
   manifest's `tag` to `desktop-vX.Y.Z` (and `task desktop:flatpak-sources`
   if `Cargo.lock` changed); Flathub builds it.
6. **winget:** commit `packaging/winget/manifests/` here, then submit
   them to [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs)
   as a pull request, e.g. with [Komac](https://github.com/russellbanks/Komac):
   `komac submit packaging/winget/manifests/d/dusnm/Sitnis/X.Y.Z`. Its
   bots test-install the .exe from the release, so upload it first.
7. **Homebrew:** commit the cask here, then copy it to `Casks/sitnis.rb`
   in the [dusnm/homebrew-sitnis](https://github.com/dusnm/homebrew-sitnis)
   tap and push. It isn't in homebrew/cask, which only takes notarized
   apps, so macOS still asks once on first launch.

These builds have no updater: the Windows and macOS apps only update
themselves when the build's config has `plugins.updater` (with
`bundle.createUpdaterArtifacts`), and the release then needs a signed
`latest.json` beside the installers.

The first Flathub submission is a pull request to
[flathub/flathub](https://github.com/flathub/flathub) with
`packaging/flatpak/` as its contents; their reviewers check it once.
