# Build and run

```bash
npm --prefix frontend install
```

```bash
npm --prefix frontend run build
```

```bash
wails build
```

On macOS, build with `scripts/build-mac.sh` instead (see below). On Windows, use `scripts\build-windows.ps1` (see below).

Run `wails dev` for development. To use the UI in a browser with the mock backend, run `npm --prefix frontend run dev` and open http://localhost:5173.

## Signing the macOS app

`wails build` signs the app ad-hoc, so every build has a new code hash. macOS then treats each build as a new app and asks again for the Documents folder (and the keychain). `scripts/build-mac.sh` builds the app and signs it with a stable certificate, so macOS remembers what you allowed across rebuilds.

You need one certificate, created once. Either:

- **Apple Development (free):** in Xcode › Settings › Accounts, sign in with your Apple ID, then Manage Certificates › + › Apple Development.
- **Self-signed:** in Keychain Access › Certificate Assistant › Create a Certificate, set Name to `SpecWright Local`, Identity Type to Self Signed Root and Certificate Type to Code Signing.

Then build:

```bash
scripts/build-mac.sh
```

To sign an existing build without rebuilding, run `scripts/build-mac.sh --sign`. To pick a certificate yourself, set `SPECWRIGHT_SIGN_IDENTITY` to its name. After the first signed build, macOS asks one last time; old Workflow Studio entries under System Settings › Privacy & Security › Files and Folders can be removed.

## Building on Windows

Install [Go](https://go.dev/dl/), [Node.js](https://nodejs.org/) and the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`, the version in `go.mod`). Then, in PowerShell:

```powershell
scripts\build-windows.ps1
```

It checks the tools are installed, builds `build\bin\WorkflowStudio.exe` and restores the `frontend\dist` placeholder. From cmd, or by double-clicking, run `scripts\build-windows.cmd` (same options). Options:

- `-Installer`: also build an installer with NSIS (`winget install NSIS.NSIS`). It installs the WebView2 runtime where it is missing (Windows 10 and 11 have it).
- `-Arch arm64`: for Windows on ARM.
- `-SignOnly`: sign the existing build without rebuilding.

Signing is optional. It stops SmartScreen warning about an unknown publisher once your certificate has a reputation. Secrets in Credential Manager work whether or not the app is signed. To sign, give a certificate from your store by thumbprint (`-CertThumbprint`, or `$env:SPECWRIGHT_SIGN_CERT`), or a `.pfx` file (`-PfxPath`, with its password in `$env:SPECWRIGHT_SIGN_PFX_PASSWORD`). Signing uses `signtool.exe` from the Windows SDK and timestamps the signature, by default with DigiCert's public server (`$env:SPECWRIGHT_TIMESTAMP_URL` to change it).

Headless example (the mock agent needs no CLI):

```bash
go run ./cmd/headless -workspace ~/src/orders -agent mock -init claude -approve auto -input constitution="Tests for every service" -input specify="An order service"
```

Run one free-form prompt (the Playground without a window):

```bash
go run ./cmd/headless -workspace ~/src/orders -agent copilot -prompt "Find the TODOs and fix the first one"
```

Run a saved flow (see [Running a flow without the app](flows.md#running-a-flow-without-the-app)):

```bash
go run ./cmd/headless -workspace ~/src/shop -flow release-notes -input version=1.4 -approve auto -json
```

Keep a project's schedules and triggers running while the app is closed (see [Keeping schedules running when the app is closed](flows.md#keeping-schedules-running-when-the-app-is-closed)):

```bash
go run ./cmd/headless -workspace ~/src/shop -serve
```

Other flags: `-model sonnet`, `-permissions ask|allow|deny`, `-workflow file.json`, `-steps plan,tasks`, `-json` (JSONL events), `-runs`, `-replay <run-id> -speed 4`, `-reset`.

Tests: `go test -race ./...`
