# sumit

Reads your staged changes (`git diff --staged`), drops noise (lock files, build output, minified/generated files, binaries), and asks Claude for a short one-line commit message:

```
upd: update user data fetch API
```

Prefixes: `feat` / `new` / `upd` / `fix` / `refactor` / `del`.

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

On first run it asks for your Anthropic API key and saves it to `%APPDATA%\sumit\config.json` (`~/.config/sumit/config.json` on Linux, `~/Library/Application Support/sumit/config.json` on macOS).

| Command | What it does |
|---|---|
| `sumit` | Generate, then `Y` commit / `r` regenerate / `e` edit / `n` cancel |
| `sumit -y` | Generate and commit without asking |
| `sumit -p` | Only print the message |
| `sumit -v` | Show which files were sent and which were skipped |
| `sumit key` | Replace the saved API key (shows the masked current key, then prompts) |
| `sumit key sk-ant-...` | Replace the key directly |
| `sumit model` | Show the current model |
| `sumit model opus 5.5` | Change the model (saved for later runs; default `claude-opus-5-5`) |

`sumit model` accepts loose names: `opus 5.5`, `Sonnet5.5`, `sonnet-5.5`, `claude opus 4.8`, or just `haiku` / `sonnet` / `opus` / `fable` for the latest of that family. Full IDs like `claude-sonnet-5-5` work too.
| `sumit effort` | Show the current effort |
| `sumit effort m` | Set effort: `low`/`medium`/`high` (or `l`/`m`/`h`), `xhigh`, `max`. Saved; default `low` |
| `sumit config` | Print the config file path |

## Config

```json
{
  "api_key": "sk-ant-...",
  "model": "claude-opus-5-5",
  "effort": "low",
  "ignore": ["*.svg", "docs/generated/", "migrations/*.sql"]
}
```

`ignore` adds to the built-in list in [diff.go](diff.go). A pattern ending in `/` excludes that directory anywhere in the tree; a pattern containing `/` matches the full path; anything else matches the file name.

Skipped files are still listed by name to the model (without content), so a commit that only bumps a lock file still gets a sensible message. Diffs larger than ~120 KB are cut off with a note to the model.
