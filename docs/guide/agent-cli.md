# Install an agent CLI (Windows and Mac)

Flow Studio runs its AI through a coding agent's command line tool (CLI) on your computer. You need one of them:

| Agent | Command | Signs in with | Paid through |
|---|---|---|---|
| **GitHub Copilot CLI** | `copilot` | your GitHub account (with a Copilot plan) | Copilot premium requests |
| **Claude Code** | `claude` | your Claude account, or an Anthropic API key | your Claude plan or API usage |

You only need the one your company gives you access to. **Demo agent** in Settings needs nothing installed: it is for trying the app, not for real work.

Flow Studio does not need MCP. If your laptop does not allow MCP servers, the agents still work.

## 1. Install Node.js

Both CLIs are installed with npm, which comes with Node.js.

- **Copilot CLI:** Node.js 22 or newer.
- **Claude Code:** Node.js 18 or newer.

Install the current LTS version (22 or newer) and both are covered.

**Mac:**

```bash
brew install node
```

No Homebrew? Download the macOS installer from https://nodejs.org/ instead.

**Windows** (PowerShell):

```powershell
winget install OpenJS.NodeJS.LTS
```

Or download the Windows installer from https://nodejs.org/. Close and reopen PowerShell afterwards, so it finds `node` and `npm`.

Check it:

```bash
node --version
npm --version
```

## 2. If your company has a proxy

Skip this at home. On an office network, npm may need the proxy and the company's root certificate before it can download anything. Ask IT for the proxy address and the certificate file (a `.pem` or `.crt`), then:

```bash
npm config set proxy http://proxy.company.com:8080
npm config set https-proxy http://proxy.company.com:8080
npm config set cafile /path/to/company-root-ca.pem
```

On Windows the path looks like `C:\certs\company-root-ca.pem`.

The CLIs themselves also need the certificate when they run. Set `NODE_EXTRA_CA_CERTS` to the same file:

- **Mac:** add `export NODE_EXTRA_CA_CERTS=/path/to/company-root-ca.pem` to `~/.zshrc`, then open a new Terminal.
- **Windows:** run `setx NODE_EXTRA_CA_CERTS "C:\certs\company-root-ca.pem"`, then open a new PowerShell.

Flow Studio has its own proxy settings for what it downloads itself: **Settings › Packages & proxy**.

## 3. Install the CLI

### GitHub Copilot CLI

```bash
npm install -g @github/copilot
```

Windows: run it in PowerShell. Copilot CLI on Windows needs PowerShell 6 or newer (`winget install Microsoft.PowerShell` if `$PSVersionTable.PSVersion` says 5).

Sign in once:

```bash
copilot
```

Then type `/login` and follow the steps: it shows a code to enter at github.com/login/device. Type `/exit` when it says you are signed in.

Your GitHub account needs a Copilot plan, and if it belongs to your company, the company must allow Copilot CLI (an organization setting). If `copilot` says you have no access, ask whoever manages GitHub Copilot at your company.

### Claude Code

```bash
npm install -g @anthropic-ai/claude-code
```

Windows: Claude Code also needs **Git for Windows** (it uses Git Bash): `winget install Git.Git`, then reopen PowerShell.

Sign in once:

```bash
claude
```

Choose how to sign in (your Claude account, or an Anthropic Console account) and follow the browser steps. Type `/exit` when done.

### "Permission denied" or "EACCES" on a Mac

npm is trying to write into a system folder. Do not use `sudo`. Instead, give npm a folder of your own, once:

```bash
mkdir -p ~/.npm-global
npm config set prefix ~/.npm-global
echo 'export PATH="$HOME/.npm-global/bin:$PATH"' >> ~/.zshrc
source ~/.zshrc
```

Then run the `npm install -g …` command again.

## 4. Check it

```bash
copilot --version
claude --version
```

(Only the one you installed.) If it says "command not found", open a new Terminal or PowerShell window. On Windows, `where copilot` (or `where claude`) shows where it was installed.

## 5. Choose it in Flow Studio

1. **Quit Flow Studio and open it again.** It looks for the CLI when it starts. On a Mac, it reads the same PATH as your Terminal, so a CLI that works in Terminal is found.
2. Go to **Settings › Agent and model** and choose **GitHub Copilot** or **Claude**. The page shows the CLI it found, its version, and the sign-ins it found on this computer.
3. Choose **Use this** next to the sign-in to use, and **Save and continue**.

The status bar at the bottom then shows the agent, for example `Copilot · COPILOT_GITHUB_TOKEN` or `Claude`.

### Signing in with a token instead

If the CLI's own sign-in is not possible (a locked-down laptop, or a shared machine), paste a token on the same Settings page. Flow Studio keeps it in memory for this session only and passes it to the CLI; it is never written to disk or to run history.

- **Copilot:** a GitHub **fine-grained** personal access token with the **Copilot Requests** permission (github.com › Settings › Developer settings › Fine-grained tokens). Classic tokens (`ghp_…`) do not work with Copilot CLI: Flow Studio ignores them.
  The CLI reads it from `COPILOT_GITHUB_TOKEN`, `GH_TOKEN` or `GITHUB_TOKEN`, in that order.
- **Claude:** an Anthropic API key (`sk-ant-api…`, from console.anthropic.com) or a token from `claude setup-token` (`sk-ant-oat…`). It is passed to the CLI as `ANTHROPIC_API_KEY`.

## When something goes wrong

| What you see | What to do |
|---|---|
| Settings says the CLI is not installed | Check step 4 in a new Terminal or PowerShell. If it works there, quit and reopen Flow Studio. |
| Works in Terminal, not in Flow Studio (Mac) | Quit Flow Studio fully (Cmd+Q) and reopen it. If you installed with a custom npm folder, make sure the `PATH` line is in `~/.zshrc`, not only typed in one Terminal. |
| `npm install` fails with a certificate error (`UNABLE_TO_GET_ISSUER_CERT_LOCALLY`, `SELF_SIGNED_CERT_IN_CHAIN`) | The proxy needs the company certificate: step 2. |
| `npm install` times out | The proxy is not set: step 2. |
| Copilot: "no access" or "not authorized" | Your account has no Copilot plan, or your company has not allowed Copilot CLI. |
| Copilot rejects your token | It is a classic token (`ghp_…`). Make a fine-grained token with **Copilot Requests**. |
| Windows: `copilot` or `claude` is not recognized | Reopen PowerShell. If still not found, add npm's folder to PATH: run `npm config get prefix` and add that folder in System › Environment variables. |
| Windows: "running scripts is disabled on this system" | Run `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` once, then try again. |

To update a CLI later, run the same `npm install -g …` command again.
