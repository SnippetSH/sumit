# sumit

**English** | [한국어](README.ko.md)

Reads your staged changes (`git diff --staged`), drops noise (lock files, build output, minified/generated files, binaries), and asks an AI for a short one-line commit message:

```
upd: update user data fetch API
```

Prefixes: `feat` / `new` / `upd` / `fix` / `refactor` / `del`. Prefer [Conventional Commits](#conventional-commits)? Use `-m conventional`.

Works with the **Claude** (default), **OpenAI** or **OpenRouter** API, or with the **Claude CLI** / **Codex CLI** you already have installed and logged in (no API key needed).

## Install

Download the archive for your platform from [Releases](https://github.com/SnippetSH/sumit/releases/latest). No Go install needed.

| Platform | File |
|---|---|
| Windows x64 | `sumit-windows-amd64.zip` |
| Windows ARM64 | `sumit-windows-arm64.zip` |
| Linux x64 | `sumit-linux-amd64.tar.gz` |
| Linux ARM64 | `sumit-linux-arm64.tar.gz` |
| macOS Intel | `sumit-darwin-amd64.tar.gz` |
| macOS Apple Silicon | `sumit-darwin-arm64.tar.gz` |

Each archive holds a folder of the same name with the binary, `README.md`, `README.ko.md` and `LICENSE`. `checksums.txt` lists the SHA-256 of each archive. The URLs below always point to the latest release.

**macOS / Linux** (replace `darwin-arm64` with your platform from the table):

```sh
curl -LO https://github.com/SnippetSH/sumit/releases/latest/download/sumit-darwin-arm64.tar.gz
tar -xzf sumit-darwin-arm64.tar.gz
./sumit-darwin-arm64/sumit install
```

**Windows** (PowerShell; use `windows-arm64` on ARM):

```powershell
Invoke-WebRequest https://github.com/SnippetSH/sumit/releases/latest/download/sumit-windows-amd64.zip -OutFile sumit.zip
Expand-Archive sumit.zip -DestinationPath .
.\sumit-windows-amd64\sumit.exe install
```

`sumit install` copies sumit to your own bin folder and asks before putting it on `PATH`. No `sudo` or admin rights needed:

| OS | Copied to | PATH |
|---|---|---|
| Windows | `%LOCALAPPDATA%\Programs\sumit\sumit.exe` | Added to your user `PATH` |
| macOS / Linux | `~/.local/bin/sumit` | If missing, one line is added to `~/.zshrc`, `~/.bashrc` (`~/.bash_profile` on macOS) or fish's `config.fish` |

Open a new terminal afterwards. Running a newer version's `sumit install` updates the copy. `sumit uninstall` removes the copy and the `PATH` entry (your settings file and saved API keys are kept; `sumit key delete` removes the keys). The downloaded archive and folder can be deleted after installing.

**macOS warning:** the binary is not signed by Apple. Downloading with `curl` as above avoids any warning. If you downloaded the archive with a browser and opened it in Finder, macOS may block `sumit` as from an "unidentified developer"; clear the quarantine flag once:

```sh
xattr -d com.apple.quarantine sumit-darwin-arm64/sumit
```

Check it works with 
```sh
sumit version
```

## Build from source

```sh
go build -o sumit.exe .
```

Put `sumit.exe` somewhere on your `PATH`, 
or

```sh
go install .
``` 
(it lands in `%USERPROFILE%\go\bin`).

## Usage

```powershell
git add .
sumit
```

You can also skip `git add` and just run `sumit`. If nothing is staged, it lists your working-tree changes and asks:

```
Run `git add -A` and generate a commit message? [Y/n]:
```

Press `Y` or Enter to stage everything and continue, or `n` to cancel without staging anything. If the working tree is clean, it just says so and exits. This question is asked even with `-y`.

### Files that may hold secrets

Files like `.env`, `.env.local`, `*.pem`, `*.key`, `id_rsa`, `credentials.json`, `service-account*.json`, `.npmrc` or `*.tfvars` get extra care (templates like `.env.example` are fine):

- Their content is never sent to the AI, only their name.
- Before `git add -A`, sumit lists them and asks `Include the files above that may hold secrets? [y/N]`. Enter or `n` stages everything else and leaves them out.
- If you staged them yourself, sumit asks `Keep them in the commit? [y/N]`. Enter or `n` unstages them; your files are not touched.
- When it cannot ask (with `-y`, or when input is closed as in a script or git hook), sumit stops without staging or committing anything.

Add your own patterns with `sensitive` in the config.

On first run (or whenever the selected provider has no key, or its CLI is missing) it runs the `sumit key` flow below. Settings are saved to `%APPDATA%\sumit\config.json` (`~/.config/sumit/config.json` on Linux, `~/Library/Application Support/sumit/config.json` on macOS). API keys are not in that file: see [Where keys are kept](#where-keys-are-kept).

| Command | What it does |
|---|---|
| `sumit` | Generate, then `Y` commit / `r` regenerate / `c` add context and regenerate / `e` edit / `n` cancel |
| `sumit -y` / `--yes` | Generate and commit without asking |
| `sumit -p` / `--print` | Only print the message |
| `sumit -v` / `--verbose` | Show which files were sent and which were skipped, plus token usage (Claude) |
| `sumit -e rs,py` / `--ext` | Only send the diff of files with these extensions; other staged files (`.toml`, `.md`, ...) are sent by name only. Write the list with commas (`rs,py` or `rs, py`) |
| `sumit -m conventional` / `--mode` | Use Conventional Commits for this run; `-m simple` for the default style. Short: `-m c` / `-m s` |
| `sumit -b` / `--body` | Also write a body under the header (conventional mode only) |
| `sumit --no-body` | Header only for this run, even when `sumit body on` is saved |
| `sumit -c "text"` / `--context` | Give the AI context the diff can't show: why, what it's for, an issue number. Works in every mode. Not saved |
| `sumit key` | Choose a provider and set its API key (see below) |
| `sumit key delete` | Delete the saved API keys (asks first) |
| `sumit model` | Show the current provider and model |
| `sumit model <name>` | Change the model for the current provider |
| `sumit effort` | Show the current effort |
| `sumit effort m` | Set effort: `low`/`medium`/`high` (or `l`/`m`/`h`), `xhigh`, `max`. Default `low` |
| `sumit mode` | Show the current message mode |
| `sumit mode c` | Set the mode: `simple` (default) or `conventional` (or `s`/`c`) |
| `sumit body` | Show whether conventional mode always adds a body |
| `sumit body on` | Always add a body in conventional mode (`off` to stop) |
| `sumit config` | Print the config file path |
| `sumit install` | Copy sumit to your user bin folder and put it on `PATH` (see Install) |
| `sumit uninstall` | Remove that copy and the `PATH` entry |
| `sumit version` / `--version` | Print the version |
| `sumit --location` | Print where the sumit you are running is installed (full path of the executable) |
| `sumit -h` / `--help` | Show usage |

Options can go before or after a command and combine freely: `sumit -v -e rs,py`, `sumit -e go -p`. Every setting is saved and used on later runs.

### Adding context

The diff shows what changed, not why. Pass the reason with `-c`:

```powershell
sumit -c "users were logged out after 5 minutes; fixes #42"
```

Or skip the flag and press `c` at the commit prompt after seeing a message: type the context and sumit regenerates with it (Enter keeps the current context, `-` clears it). With Claude the diff stays cached, so this costs about as little as `r`. Context may start with `-` (`-c "-fix ..."`) unless it is exactly one of sumit's options such as `-v`; write `--context=-v` for that.

## Conventional Commits

`sumit -m conventional` (or `sumit mode conventional` to make it the default) writes a [Conventional Commits](https://www.conventionalcommits.org/) header: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore` or `revert`, with an optional scope and `!` for breaking changes. By default it is just that one line:

```
feat(cli): add conventional commit mode
```

Add `-b` to also get a body (and a `BREAKING CHANGE:` footer when it applies):

```
feat(cli): add conventional commit mode

- add -m/--mode to pick simple or conventional messages per run
- add -b/--body to write a body under the header
- save the default mode and an always-body setting in the config
```

`sumit body on` adds a body every time in conventional mode; `--no-body` skips it for one run. The body setting does nothing in simple mode, and `-b` there is an error. When a message has a body, `e` (edit) opens git's editor with the message filled in instead of asking for one line.

## Providers and keys

```
> sumit key
Select an AI provider:
  1. Claude (Anthropic) API  (current)  [key saved]
  2. ChatGPT (OpenAI) API
  3. OpenRouter
  4. Claude CLI  (detected)
  5. Codex CLI
Choice [1]: 2
ChatGPT (OpenAI) API key (sk-...):
```

- Picking a provider also makes it the active one. Each provider keeps its own key, so switching back later only needs Enter at the key prompt to keep the saved key.
- The key is typed at a hidden prompt. `sumit key <key>` is not accepted, so keys don't end up in your shell history.
- Keys are checked by prefix: `sk-ant-` (Claude), `sk-` (OpenAI), `sk-or-` (OpenRouter).
- `(detected)` (bold green in a color terminal) marks a CLI found on your `PATH`. See [Using an installed CLI](#using-an-installed-cli).

### Where keys are kept

API keys are saved in your OS credential store, under the name `sumit`: Credential Manager on Windows, Keychain on macOS, the Secret Service (GNOME Keyring, KWallet) on Linux. They are not written to the config file, so that file is safe to back up or share. Programs running under your own account can still read the store, as with any saved login.

- **No credential store** (a server, WSL, a container): the key is kept in the config file as plain text instead, and `sumit key` says so. Run `sumit key` again where a store is available and the keys move there.
- **Upgrading**: keys that an older sumit wrote to the config file are moved into the store the first time you run this version.
- **`SUMIT_API_KEY`**: when this environment variable is set, it is used as the key for the current provider instead of the saved one. Useful in CI.
- **Removing keys**: `sumit key delete` deletes every saved key. Run it before `sumit uninstall` if you want nothing left behind.

| Provider | Supported models (first is default) |
|---|---|
| Claude | `claude-sonnet-5-5`, `claude-opus-5-5`, `claude-fable-5-2`, `claude-haiku-5-5` |
| OpenAI | `gpt-6.2-sol`, `gpt-6.2-astra`, `gpt-6.1-terra`, `gpt-6-luna` |
| OpenRouter | Any OpenRouter model ID, passed through as-is (default `anthropic/claude-sonnet-4.5`) |
| Claude CLI | Same names as Claude; by default the CLI's own model |
| Codex CLI | Any model ID Codex accepts, passed through as-is; by default the CLI's own model |

For Claude and OpenAI, pick a model by name (case-insensitive):

- Claude: `opus`, `fable`, `sonnet`, `haiku`
- OpenAI: `astra`, `sol`, `terra`, `luna`

A version after the name is optional. If it doesn't match the supported one, sumit saves the supported version and warns you:

```
> sumit model opus 4.8
warning: opus 4.8 is not supported; saved as claude-opus-5-5 (version 5.5)
```

Just `claude` picks `sonnet`, and just `gpt` picks `sol`. Full IDs like `claude-sonnet-5-5` or `gpt-6.2-sol` work too. Any other name is rejected. `sumit model` with no name shows the current model and the available names.

Each provider remembers its own model. If a saved model drops out of the supported list, sumit says so and uses the provider default. Effort is shared: on OpenRouter, `xhigh` and `max` are sent as `high`, and models that don't support reasoning effort just ignore it.

### Using an installed CLI

If [Claude Code](https://claude.com/claude-code) (`claude`) or [Codex](https://github.com/openai/codex) (`codex`) is installed and logged in, pick it in `sumit key`. sumit then runs it once per message instead of calling an API, so it uses that CLI's own login (a subscription or its key) and sumit stores no key.

- sumit runs `claude -p` (no tools, no MCP servers, no saved session) or `codex exec` (read-only sandbox) in an empty temp folder, with the prompt on stdin. Your repo's `CLAUDE.md` / `AGENTS.md` are not loaded.
- `sumit model opus` sets a model for the CLI; `sumit model default` goes back to the CLI's own default.
- Effort is passed as `--effort` (Claude CLI) or `model_reasoning_effort` (Codex, where `max` is sent as `xhigh`).
- A CLI is slower to start than an API call, and `-v` shows no token usage for it.
- If the CLI is not on `PATH`, `sumit` says how to install it. If it fails (not logged in, for example), sumit shows its error.

## Config

```json
{
  "provider": "claude",
  "models": { "claude": "claude-opus-5-5", "openai": "gpt-6.1-terra" },
  "effort": "low",
  "mode": "conventional",
  "body": true,
  "ignore": ["*.svg", "docs/generated/", "migrations/*.sql"],
  "sensitive": ["secrets/", "*.secret"]
}
```

API keys are not part of this file (see [Where keys are kept](#where-keys-are-kept)); only where there is no OS credential store does it also hold `"keys"` and `"key_store": "file"`.

`ignore` and `sensitive` add to the built-in lists in [internal/git/diff.go](internal/git/diff.go). A pattern ending in `/` excludes that directory anywhere in the tree; a pattern containing `/` matches the full path; anything else matches the file name.

With Claude, the system prompt and diff are sent with prompt caching, so pressing `r` (regenerate) within 5 minutes reads them from cache at a fraction of the normal input price (1/20 on Sonnet 5.5 and Opus 5.5). The first request costs about 25% more on input to write the cache, so it pays off once you regenerate at least once. Very small diffs fall under the model's minimum cacheable size and are just sent normally. `sumit -v` shows `cache write` / `cache read` token counts so you can see it working.

Skipped files are still listed by name to the model (without content), so a commit that only bumps a lock file still gets a sensible message. Diffs larger than ~120 KB are cut off with a note to the model.

## License

[MIT](LICENSE)
