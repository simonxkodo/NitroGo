<p align="center">
  <img src="build/appicon.png" alt="NitroGo icon" width="128" height="128">
</p>

<h1 align="center">NitroGo</h1>

<p align="center">
  <b>English</b> · <a href="README.it.md">Italiano</a>
</p>

An app for sending files between computers on the same network, **compatible with
NitroShare 0.3.x**. It finds NitroShare devices (and other NitroGo devices) on the local
network and exchanges files with them, in both directions.

It comes in two versions, which share the same settings:

- **NitroGo**, the desktop app for macOS and Windows;
- **nitrogo**, the command-line tool for macOS, Windows and Linux.

## Download

Get the latest version from the **[Releases](../../releases/latest)** page:

| System | File |
|---|---|
| macOS (Apple Silicon and Intel) | `NitroGo-<version>-macos-universal.dmg` (also as `.zip`) |
| Windows | `NitroGo-<version>-windows-amd64-setup.exe` (`arm64` only for PCs with an ARM processor) |
| Command line | `nitrogo-<version>-<os>-<arch>` |

Builds of the latest `main` are under *Actions* → latest *Build* run → *Artifacts*.

### Installing on macOS

Open the `.dmg` and drag **NitroGo** onto the **Applications** folder next to it.

The app is signed and notarized by Apple: it opens with a double click. macOS only asks for
confirmation because it was downloaded from the Internet.

On first launch macOS asks for permission to access the **local network**. Allow it,
otherwise NitroGo cannot see other devices. You can change it later in System Settings →
Privacy & Security → Local Network.

Test builds taken from the *Actions* tab of a fork, without the signing secrets, are not
notarized. macOS blocks them on first launch: choose **Done**, then System Settings →
Privacy & Security → **Open Anyway**.

### Installing on Windows

Run `NitroGo-<version>-windows-amd64-setup.exe`. It installs NitroGo for your user only,
without administrator rights, in `%LOCALAPPDATA%\Programs\NitroGo`, and adds it to the
Start menu and to Settings → Apps (to uninstall it). Installing a newer version updates it
in place, keeping your settings.

SmartScreen may show "Windows protected your PC": choose **More info** → **Run anyway**.
When the firewall asks, allow access at least on **private** networks.

There is also a portable version (`…-portable.zip`), with nothing to install. If you use it
with start at login, keep the `.exe` where it is: if you move it, open it once from its new
location.

### If something goes wrong

NitroGo writes a log file, and shows a message if it cannot start:

- macOS: `~/Library/Application Support/nitrogo/nitrogo.log`
- Windows: `%AppData%\nitrogo\nitrogo.log`
- Linux: `~/.config/nitrogo/nitrogo.log`

Please attach it when reporting a problem.

## The app

- Devices on the network appear by themselves. If they don't (because of a firewall, or a
  router that isolates Wi-Fi clients), you can add them **by IP address or name**.
- NitroGo remembers the devices it has seen in the last 30 days and looks for them directly
  when it opens. If none is found on the local network, **Search the network** asks every
  address once (only on private networks with at most 254 addresses, never on a VPN).
- With many devices, type in the field above the list to **filter** it by name or address.
- It also works over **Tailscale**: see below.
- To send, **drag files or folders onto a device**, or use "Files…" / "Folder…".
- You can also send **from the file manager**, then pick the device:
  - Windows: right-click → **Send with NitroGo** (on Windows 11 under "Show more options"),
    or right-click → **Send to** → **NitroGo**. Added by the installer.
  - macOS: right-click → **Open With** → **NitroGo**, or right-click → **Services** →
    **Send with NitroGo**.
- To send **a text or a link**, use "Text…" on a device: type it or paste it from the
  clipboard ("Paste from clipboard"), then Send (or Ctrl+Enter, ⌘+Enter on Mac). The other
  device shows it with **Copy** and **Open link** buttons; in the settings you can have
  received texts copied to the clipboard automatically. Up to 1 MB. The original
  NitroShare receives the text as a `.txt` file.
- When something arrives and the window is not in front, a **system notification** says so;
  click it to open NitroGo. You can turn this off in the settings.
- When a new version is out, a small **Update available** label appears at the top; click
  it to open the download page. NitroGo asks GitHub once a day which is the latest
  release (nothing is sent about you, and nothing is downloaded by itself). You can turn
  this off in the settings.
- Before receiving, NitroGo **asks for confirmation**. You can turn on automatic
  acceptance in the settings.
- If you close the window, NitroGo keeps running in the menu bar (Mac) or the notification
  area (Windows) and keeps receiving. Quit from the icon's menu.
- NitroGo **opens at login**, in the menu bar / notification area only, so it is always
  ready to receive. You can turn this off in the settings. On macOS it is listed in
  System Settings → General → Login Items, under "Allow in the Background".
- If NitroShare is open on the same computer, NitroGo receives on another port and
  announces it to the other devices, so both work.
- The interface is in **English, Italian, Spanish and Portuguese**, following the system
  language. You can change it in the settings.

## Phones (Android and iOS) — preview

The same app runs on phones, built with Wails' mobile support: same code, same interface
adapted to small screens.

- **Android:** an APK is built by the *Mobile* workflow, started by hand (Actions → Mobile →
  Run workflow → artifact `android`); it is not attached to releases yet. Received files go
  to `Download/NitroGo`.
- **iOS:** the *Mobile* workflow with "testflight" builds the app for iPhones, signs it and
  uploads it to App Store Connect, from where it is installed with TestFlight. It needs the
  secrets listed at the top of `scripts/ios-testflight.sh` (an Apple Distribution
  certificate and an App Store provisioning profile for `com.kodobeat.nitrogo`). Received
  files appear in the Files app under *On My iPhone › NitroGo*.

Current limits on phones:

- the app sends and receives only while it is open in the foreground;
- on iOS, Apple's *multicast networking* entitlement (requested, not granted yet) is the
  official requirement for broadcast. In our tests an iPhone and the computers on the same
  Wi-Fi find each other without it; if they don't, add the device by IP address;
- sharing to NitroGo from other apps (the system share sheet) is not there yet: files are
  picked inside NitroGo, with "Photos…" (iOS photo library) or "Files…". Photos and videos
  are sent as the originals; converting them to JPEG and H.264, which any computer can
  open, is an option in the settings.

## Over Tailscale

NitroGo works between devices of the same [Tailscale](https://tailscale.com) network, at
home or away, with Tailscale's encryption on top.

- **On computers** with Tailscale installed, NitroGo asks it which devices are online and
  looks for NitroGo on each: they appear in the list by themselves, marked *Tailscale*.
- **Phones** cannot ask Tailscale, but they answer a computer that looks for them, so the
  phone and the computer see each other. Between two phones, add the other one by hand.
- You can always add a device **by its Tailscale address or MagicDNS name** (`100.x.y.z`,
  `office-pc`, `office-pc.tailnet.ts.net`); adding it on one side is enough.
- The original NitroShare only announces itself by broadcast, which Tailscale does not
  carry: add it by hand.

Speed depends on Tailscale: a direct connection is close to the local network, a relayed
one (DERP) is much slower.

## Command line

```bash
nitrogo receive                         # wait for files and announce this device
nitrogo peers                           # list the devices found
nitrogo send -to "Office-PC" photo.jpg Documents/
nitrogo send -to 192.168.1.20 file.zip  # by address, even when broadcast is blocked
nitrogo send -to "Office-PC" -text "https://example.com"
pbpaste | nitrogo send -to "Office-PC" -text -   # text from standard input
nitrogo id                              # name, id and where the settings are
```

Useful options: `-name "Simon's Mac"` (the name shown to others, saved for next time),
`receive -dir PATH`, `receive -port N`. Texts received by `nitrogo receive` are printed on
standard output.

## Differences from NitroShare 0.3.4

| Problem in NitroShare 0.3.4 | NitroGo |
|---|---|
| When UDP broadcast is blocked devices can't see each other, and there is no fallback | Devices can be added by IP address |
| Files from a Mac with `: ? * " < > \|` in their name, or ending with a dot or a space, fail on Windows | Names are made valid on Windows (`Notes: draft.txt` becomes `Notes_ draft.txt`) |
| Received names are not checked: `../../file` writes outside the download folder | Refused with an error |
| An interrupted transfer leaves truncated files under their real name | Files are written to a hidden `.nitrogo-part` file, renamed only when complete |
| Everything is received without asking | Asks for confirmation (can be turned off) |
| Modification dates are lost | They are kept |
| Only files | Texts and links too, with the clipboard |

Not supported yet: **TLS**. A NitroShare device with TLS turned on is flagged, but to
exchange files with it TLS must be turned off in its settings.

## Layout

```
nitro/          NitroShare 0.3 protocol, device discovery, settings (with tests)
cmd/nitrogo/    the command-line tool
main.go, app.go the app (Wails v3): window, menu bar icon, drag and drop
platform.go     what differs on phones (storage, received files, no tray)
frontend/       the interface (HTML, CSS and JavaScript, no build step);
                translated texts are in frontend/i18n.js and messages.go
build/          icons and Info.plist for macOS, installer for Windows,
                Android and iOS projects (build/android, build/ios)
.github/        builds for macOS and Windows, and release publishing
```

## Building

Requires Go 1.26 or later.

```bash
go test ./nitro/...                          # protocol tests
go build -o nitrogo ./cmd/nitrogo            # the command-line tool, on any system
```

The app is built on the target system: on a Mac, `go build .` is enough. On Linux it needs
`libgtk-4-dev` and `libwebkitgtk-6.0-dev`. The Windows `.exe` can also be built from a Mac
or Linux:

```bash
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o NitroGo.exe .
```

For a complete `.app`, with icon and Local Network permission, see the steps of the
`macos` job in `.github/workflows/build.yml`.

### Building the phone apps

Install the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`), then:

```bash
wails3 task android:package     # needs the Android SDK, NDK r29 and a JDK → bin/NitroGo.apk
wails3 task ios:package         # needs a Mac with Xcode → bin/NitroGo.app (Simulator)
```

The app identifier on both stores is `com.kodobeat.nitrogo`.

### macOS signing and notarization

The `macos` job signs the app with a **Developer ID Application** certificate and has it
notarized by Apple when the repository has these secrets (Settings → Secrets and
variables → Actions):

| Secret | Content |
|---|---|
| `MACOS_CERTIFICATE` | the Developer ID Application certificate exported as `.p12`, base64-encoded |
| `MACOS_CERTIFICATE_PASSWORD` | the password chosen when exporting the `.p12` |
| `NOTARY_KEY` | the App Store Connect API key (`.p8`), base64-encoded |
| `NOTARY_KEY_ID` | the key's Key ID |
| `NOTARY_ISSUER_ID` | the App Store Connect Issuer ID |

Without the secrets the app only gets an ad-hoc signature and must be allowed by hand on
first launch.

### Publishing a version

```bash
git tag v0.2.0
git push origin v0.2.0
```

Actions builds everything and creates the release with the files attached. You can also
create the release on the GitHub website with a new tag: Actions attaches the files to it.

### Adding a language

Add the language to `supportedLanguages` (`lang.go`), its texts to `messages.go` and
`frontend/i18n.js`, and its code to `CFBundleLocalizations` in `build/darwin/Info.plist`.
`node scripts/check-i18n.mjs` checks that no text is missing.

## Network

- UDP **40816**: device discovery (broadcast every 5 seconds, and directly to the devices already seen)
- TCP **40818**: transfers

## Protocol (NitroShare 0.3.x)

Every TCP packet looks like this: `int32 little-endian (length of type + data)` | `1 byte type` | `data`.
Types: 0 success, 1 error (UTF-8 text), 2 JSON, 3 binary data.

1. The sender sends a JSON `{"name","size","count"}`.
2. For each item, a JSON `{"name","directory","created","last_modified","last_read","size"}`
   followed, for files, by the content in 64 KiB binary packets.
3. The receiver answers with a success or an error packet.

**Note:** NitroShare reads numbers with `toString()`, so port, sizes and dates must be
sent as JSON strings (`"40818"`, not `40818`).

**NitroGo extension:** a discovery ping sent to one address instead of broadcast carries
`"direct": true`, and a NitroGo that receives it answers with its own ping (without the
flag). This is how devices find each other where broadcast does not reach, such as
Tailscale. NitroShare ignores the extra field.

**NitroGo extension:** a text is sent as an ordinary `.txt` file item, with
`"nitrogo_text": true` in the transfer header and in the item header. NitroGo keeps it in
memory and shows it instead of saving it; NitroShare ignores the field and saves the file.

## Acknowledgements

Many thanks to **Nathan Osman**, the author of [NitroShare](https://github.com/nitroshare).
For years NitroShare has made sending files between computers simple and free for a lot
of people, and its clear, well-designed protocol is what made NitroGo possible: studying
it is how NitroGo learned to speak with every NitroShare device out there.

## License

MIT, see [LICENSE](LICENSE). © 2026 Kodobeat S.r.l.

NitroGo is an independent project, not affiliated with or endorsed by NitroShare: it
implements its protocol for compatibility, without reusing its code.
