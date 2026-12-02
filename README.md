# sumit

Reads your staged changes (`git diff --staged`), drops noise (lock files, build output, minified/generated files, binaries), and asks an AI for a short one-line commit message:

```
upd: update user data fetch API
```

Prefixes: `feat` / `new` / `upd` / `fix` / `refactor` / `del`.

Works with **Claude** (default), **OpenAI**, or **OpenRouter**.

## Install

```powershell
go build -o sumit.exe .
```

Put `sumit.exe` somewhere on your `PATH`, or run `go install .` (it lands in `%USERPROFILE%\go\bin`).

## Usage

```powershell
git add .
sumit
```

You can also skip `git add` and just run `sumit`. If nothing is staged, it lists your working-tree changes and asks:

```
Run `git add -A` and generate a commit message? [Y/n]:
```

Press `Y` or Enter to stage everything and continue, or `n` to cancel without staging anything. If the working tree is clean, it just says so and exits. This question is asked even with `-y`, so nothing (like a stray `.env`) gets staged without you seeing it.

On first run (or whenever the selected provider has no key) it runs the `sumit key` flow below. Settings are saved to `%APPDATA%\sumit\config.json` (`~/.config/sumit/config.json` on Linux, `~/Library/Application Support/sumit/config.json` on macOS).

| Command | What it does |
|---|---|
| `sumit` | Generate, then `Y` commit / `r` regenerate / `e` edit / `n` cancel |
| `sumit -y` | Generate and commit without asking |
| `sumit -p` | Only print the message |
| `sumit -v` | Show which files were sent and which were skipped, plus token usage (Claude) |
| `sumit -e rs,py` | Only send the diff of files with these extensions; other staged files (`.toml`, `.md`, ...) are sent by name only. Combine with others, e.g. `sumit -v -e rs,py` |
| `sumit key` | Choose a provider and set its API key (see below) |
| `sumit model` | Show the current provider and model |
| `sumit model <name>` | Change the model for the current provider |
| `sumit effort` | Show the current effort |
| `sumit effort m` | Set effort: `low`/`medium`/`high` (or `l`/`m`/`h`), `xhigh`, `max`. Default `low` |
| `sumit config` | Print the config file path |

Every setting is saved and used on later runs.

## Providers and keys

```
> sumit key
Select an AI provider:
  1. Claude (Anthropic)  (current)  [key saved]
  2. OpenAI (ChatGPT)
  3. OpenRouter
Choice [1]: 2
OpenAI (ChatGPT) API key (sk-...):
```

- Picking a provider also makes it the active one. Each provider keeps its own key, so switching back later only needs Enter at the key prompt to keep the saved key.
- The key is typed at a hidden prompt. `sumit key <key>` is not accepted, so keys don't end up in your shell history.
- Keys are checked by prefix: `sk-ant-` (Claude), `sk-` (OpenAI), `sk-or-` (OpenRouter).

| Provider | Supported models (first is default) |
|---|---|
| Claude | `claude-sonnet-5-5`, `claude-opus-5-5`, `claude-fable-5-2`, `claude-haiku-5-5` |
| OpenAI | `gpt-6.2-sol`, `gpt-6.2-astra`, `gpt-6.1-terra`, `gpt-6-luna` |
| OpenRouter | Any OpenRouter model ID, passed through as-is (default `anthropic/claude-sonnet-4.5`) |

For Claude and OpenAI, pick a model by name (case-insensitive):

- Claude: `opus`, `fable`, `sonnet`, `haiku`
- OpenAI: `astra`, `sol`, `terra`, `luna`

A version after the name is optional. If it doesn't match the supported one, sumit saves the supported version and warns you:

```
> sumit model opus 4.8
warning: opus 4.8 is not supported; saved as claude-opus-5-5 (version 5.5)
```

Just `claude` picks `sonnet`, and just `gpt` picks `sol`. Full IDs like `claude-sonnet-5-5` or `gpt-6.2-sol` work too. Any other name is rejected. `sumit model` with no name shows the current model and the available names.

Each provider remembers its own model. If a saved model drops out of the supported list, sumit says so and uses the provider default. Effort is shared: on OpenAI and OpenRouter, `xhigh` and `max` are sent as `high`, and models that don't support reasoning effort just ignore it.

## Config

```json
{
  "provider": "claude",
  "keys": { "claude": "sk-ant-...", "openai": "sk-..." },
  "models": { "claude": "claude-opus-5-5", "openai": "gpt-6.1-terra" },
  "effort": "low",
  "ignore": ["*.svg", "docs/generated/", "migrations/*.sql"]
}
```

Configs from older versions (`api_key` / `model`) are migrated to the Claude entry automatically.

`ignore` adds to the built-in list in [diff.go](diff.go). A pattern ending in `/` excludes that directory anywhere in the tree; a pattern containing `/` matches the full path; anything else matches the file name.

With Claude, the system prompt and diff are sent with prompt caching, so pressing `r` (regenerate) within 5 minutes reads them from cache at a fraction of the normal input price (1/20 on Sonnet 5.5 and Opus 5.5). The first request costs about 25% more on input to write the cache, so it pays off once you regenerate at least once. Very small diffs fall under the model's minimum cacheable size and are just sent normally. `sumit -v` shows `cache write` / `cache read` token counts so you can see it working.

Skipped files are still listed by name to the model (without content), so a commit that only bumps a lock file still gets a sensible message. Diffs larger than ~120 KB are cut off with a note to the model.
