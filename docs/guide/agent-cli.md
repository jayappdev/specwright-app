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

## `npm install` worked, but `copilot` still does not

The install finishing without an error does not mean the command can run. Go through these in order; most cases are one of the first three.

First, collect the facts. In a **new** Terminal (Mac) or PowerShell (Windows):

```bash
node --version                     # 22 or newer for Copilot CLI
npm --version
npm config get prefix              # where npm puts global commands
npm ls -g @github/copilot          # is the package really installed?
```

Then, to see which `copilot` (if any) your shell finds:

- **Mac:** `which -a copilot`
- **Windows:** `where.exe copilot` (in PowerShell, `where` alone means something else)

### 1. npm's folder is not on your PATH

npm installed the command into a folder your shell does not look in. The command is in:

- **Mac:** the `bin` folder inside the prefix, for example `/opt/homebrew/bin` or `~/.npm-global/bin`.
- **Windows:** the prefix folder itself, usually `C:\Users\<you>\AppData\Roaming\npm`, which holds `copilot.cmd` and `copilot.ps1`.

If `npm ls -g @github/copilot` shows the package but `which`/`where.exe` finds nothing, add that folder to PATH:

- **Mac:** `echo 'export PATH="$(npm config get prefix)/bin:$PATH"' >> ~/.zshrc`, then open a new Terminal.
- **Windows:** Start › "Edit environment variables for your account" › **Path** › **New** › paste the folder › OK. Then open a new PowerShell.

To check without changing PATH, run it by its full path: `"$(npm config get prefix)/bin/copilot" --version` (Mac) or `& "$env:APPDATA\npm\copilot.cmd" --version` (Windows). If that works, it is PATH.

### 2. The window was opened before the install

A Terminal or PowerShell keeps the PATH it started with. Open a new window. On a Mac you can also run `hash -r` in the same one.

### 3. Node.js is too old, or there is more than one

Copilot CLI needs Node.js 22 or newer. With an older one, `copilot` starts and then fails with a syntax error or a message about the Node version.

If you use a version manager (nvm, fnm, Volta) or installed Node twice (Homebrew and the nodejs.org installer, say), the `copilot` you installed belongs to one Node and your shell may run another:

- `which -a node` (Mac) or `where.exe node` (Windows) lists every Node it can find; the first one wins.
- With nvm: `nvm use 22`, then `npm install -g @github/copilot` again **in that version**, and `nvm alias default 22` so new windows (and Flow Studio) use it.

### 4. A different `copilot` is found first

`which -a copilot` / `where.exe copilot` shows more than one, or one that is not in npm's folder. Older tools used similar names. Remove the old one, or put npm's folder first in PATH.

Note: `gh copilot` (the GitHub CLI extension) is a **different** tool. Flow Studio needs the standalone `copilot` command from `@github/copilot`.

### 5. Windows: PowerShell will not run it

- **"running scripts is disabled on this system"**: PowerShell blocks `copilot.ps1`. Run `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` once, or call `copilot.cmd` instead. If your company forbids changing the policy, run it from **cmd** (Command Prompt), which uses `copilot.cmd`.
- **Windows PowerShell 5** (`$PSVersionTable.PSVersion`): Copilot CLI needs PowerShell 6 or newer. Install it with `winget install Microsoft.PowerShell` and use **PowerShell 7** (`pwsh`), not "Windows PowerShell".

### 6. Installed in WSL or another user account

If you ran `npm install` inside WSL (Ubuntu on Windows), the command exists only inside WSL. Flow Studio runs on Windows and cannot use it: install it again in a Windows PowerShell.

Likewise, installing as another user (an admin account, or with `sudo` on a Mac) puts it where your own account may not look. Install it as yourself.

### 7. The install did not really finish

Scroll up in the install output for lines starting `npm ERR!` or `npm error`. Common causes are the proxy or certificate (step 2), or permissions (the Mac "EACCES" fix above). On a Mac, if you ever ran npm with `sudo`, fix the ownership of npm's cache once:

```bash
sudo chown -R "$(whoami)" ~/.npm
```

Then run the install again. To start clean: `npm uninstall -g @github/copilot`, then `npm install -g @github/copilot`.

### 8. Security software blocks it

On a managed company laptop, antivirus or application control can quarantine or block programs run from your user folders (`AppData` on Windows), often without a clear message: `copilot` does nothing, or the files disappear after the install. If the earlier checks look right, ask IT whether Node.js and `@github/copilot` are allowed, or whether they have an approved way to install them.

### 9. It starts, but cannot connect or sign in

`copilot --version` works, but `/login` or the first prompt fails with a network or certificate error:

- **Company certificate:** set `NODE_EXTRA_CA_CERTS` (step 2). npm's `cafile` setting covers npm only, not the CLI.
- **Proxy:** set `HTTPS_PROXY` to the proxy address, in `~/.zshrc` on a Mac (`export HTTPS_PROXY=http://proxy.company.com:8080`) or with `setx HTTPS_PROXY "http://proxy.company.com:8080"` on Windows. Open a new window afterwards.
- **A token in your environment:** a classic token (`ghp_…`) in `GH_TOKEN` or `GITHUB_TOKEN` is rejected by Copilot CLI and can stop it from using your `/login`. Remove it from `~/.zshrc` or your Windows environment variables. (Flow Studio already ignores classic tokens when it runs the CLI.)

### 10. It runs, but says you have no access

The CLI works; your account cannot use it:

- Your GitHub account has no Copilot plan, or
- your company's GitHub organization has not turned on **Copilot CLI** (an organization policy), or
- you signed in with a different GitHub account than the one with Copilot (for example a personal account instead of your work account). Run `/logout` in `copilot`, then `/login` with the right one.

### 11. It works in Terminal, but not in Flow Studio

Quit Flow Studio completely and open it again: it looks for the CLI when it starts.

On a Mac, Flow Studio reads your login shell's PATH (from `~/.zprofile` and `~/.zshrc`). A PATH set only in a file your login shell does not read (for example only in `~/.bashrc` while your shell is zsh), or typed into one Terminal window, is not seen. Put the `export PATH=…` line in `~/.zshrc`.

On Windows, changes to environment variables reach Flow Studio only after you quit and reopen it (sometimes after signing out of Windows).

If none of these help, send the output of the first two blocks of commands above (they contain no secrets) to whoever supports Flow Studio for you.

To update a CLI later, run the same `npm install -g …` command again.
