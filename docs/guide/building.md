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

On macOS, build with `scripts/build-mac.sh` instead (see below). On Windows, use `scripts\build-windows.ps1` (see below). A plain `wails build` is the core app only: see [Choosing the features of a build](#choosing-the-features-of-a-build).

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

To sign an existing build without rebuilding, run `scripts/build-mac.sh --sign`. To pick a certificate yourself, set `SPECWRIGHT_SIGN_IDENTITY` to its name. After the first signed build, macOS asks one last time; old Flow Studio entries under System Settings › Privacy & Security › Files and Folders can be removed.

## Choosing the features of a build

Six features are optional. A build has only the ones it is given, and nobody can turn the others on in the app: there is no setting, file or variable for it. Flows (designing them by hand, running them), Tools, the Spec workflow and the rest of the app are in every build.

| Feature | Id | What leaves with it |
|---|---|---|
| Dashboards | `dashboards` | the Dashboards tab, pinned dashboards on Home, a step's Publish setting, dashboard alerts and schedules, the AI's dashboard tools, the wizard's dashboard answer |
| Knowledge base creation | `knowledge` | the Knowledge tab, Save to knowledge, the AI's `save_knowledge`; knowledge bases already there can still be searched |
| Chats | `chats` | the Chats tab, Chatflows in New, the designer's Chat step, Home's chats, the wizard's chat answer |
| Ask AI | `askai` | the Ask AI tab and its links ("Continue in Ask AI", "Ask AI about this run") |
| Automate this as a flow | `automate` | the quick wizard on Flows › Start (a request is answered there instead) |
| AI Flow Designer | `aidesigner` | New flow with AI, the flow wizard and Quick design |

Pass them to the build script, separated by commas:

```bash
scripts/build-mac.sh --features chats,askai,knowledge
```

```powershell
scripts\build-windows.ps1 -Features chats,askai,knowledge
```

Or `make build FEATURES=chats,askai`, or set `SPECWRIGHT_FEATURES`. With no list, the build is the core app with none of them. A wrong name stops the build, so a typo never leaves a feature out silently. `go run ./scripts/edition -list` lists them. Settings › About shows which ones a build has.

`wails dev`, `make dev` and the tests have every feature.

### The Product Owner's build

A build with every feature (`--features all`) is the Product Owner's, and it must be signed with the owner's key. Without a valid signature the app starts as the core app and Settings › About says why. Make the key once, outside the repository:

```bash
go run ./scripts/edition -new-key ~/flow-studio-owner.key
```

This writes the private key to that file and the public key into `internal/features/ownerkey.go`; commit that file. Keep the key file private, for example in a password manager: whoever has it can make owner builds. Then build with it:

```bash
SPECWRIGHT_OWNER_KEY=~/flow-studio-owner.key scripts/build-mac.sh --features all
```

```powershell
$env:SPECWRIGHT_OWNER_KEY = "$HOME\flow-studio-owner.key"; scripts\build-windows.ps1 -Features all
```

#### Or a passphrase

Instead of a key file, or as well as one, you can sign owner builds with a passphrase: nothing to copy between your laptops and no file to lose. Set it once, from the repository's folder:

```bash
go run ./scripts/edition -new-passphrase
```

Type it twice; nothing shows while you type. It writes the passphrase's public key and salt into `internal/features/ownerpass.go`; commit that file. Then build with `--features all` and no key file: the build asks for the passphrase.

```bash
scripts/build-mac.sh --features all
```

```bash
wails build -clean -platform windows/amd64 -ldflags "$(go run ./scripts/edition -features all)"
```

- **Make it long and random.** The public key is in the repository, so anyone who can read it can try guesses offline. The tool asks for at least 24 characters; five or six words a password manager picks are safe; a phrase you would think up is not. Each guess is slowed down on purpose (Argon2id, about a second and 256 MiB).
- **It is only ever typed**, never given as an option or a variable, so it stays out of your shell's history. A build without a terminal (a CI job) needs the key file.
- **Spacing does not count**: the same words with extra spaces give the same key. Letter case does.
- **Forgotten?** It cannot be recovered. Run `-new-passphrase` again and commit the file: builds you already made keep their features, new owner builds use the new passphrase.
- Both a key file and a passphrase can be set; either one signs. `-key` (or `$SPECWRIGHT_OWNER_KEY`) uses the file; with neither, the build asks for the passphrase.

The signature covers the feature list and the commit being built, so it cannot be copied from one owner build into a build of other source.

**What this protects, and what it does not.** It stops someone who has only the app, or the build scripts without the key, from getting the owner's build, by setting an option or editing the app's files. It cannot stop someone who changes the source code: they can take the check out. Keep the repository private, and give builds, not source, to people who should have fewer features.

To check what a build gets without building the app:

```bash
FEATURES_EXPECT=askai,chats go test -tags production -ldflags "$(go run ./scripts/edition -features chats,askai)" ./internal/features -run TestBuiltEdition -v
```

## Building on Windows

Install [Go](https://go.dev/dl/), [Node.js](https://nodejs.org/) and the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`, the version in `go.mod`). Then, in PowerShell:

```powershell
scripts\build-windows.ps1
```

It checks the tools are installed, builds `build\bin\WorkflowStudio.exe` and restores the `frontend\dist` placeholder. From cmd, or by double-clicking, run `scripts\build-windows.cmd` (same options). Options:

- `-Features chats,askai`: the optional features (see [Choosing the features of a build](#choosing-the-features-of-a-build)). Without it, the core app.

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
