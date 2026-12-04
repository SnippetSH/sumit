// Package app is the sumit command line: argument parsing, the subcommands,
// the prompts shown to the user, and `sumit install`.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/SnippetSH/ezarg"

	"sumit/internal/ai"
	"sumit/internal/git"
)

// version is what `sumit version` prints; Main sets it.
var version string

const usage = `sumit - generate a commit message from staged changes with AI

Usage:
  sumit            generate a message, then commit / regenerate / edit / cancel
                   (if nothing is staged, offers to run git add -A)
  sumit -y         generate and commit without asking
  sumit -p         only print the message (for scripts)
  sumit -v         also show which files were sent / skipped, and token usage
  sumit -e rs,py   only send the diff of files with these extensions
                   (other staged files are listed by name only)
  sumit -m conventional
                   use Conventional Commits for this run: type(scope): subject
                   (-m simple for sumit's own style; short: -m c / -m s)
  sumit -b         also write a body under the header (conventional mode only)
  sumit -c "text"  give the AI extra context: why, what it's for, an issue number
                   (or press c at the commit prompt to add it and regenerate)
  sumit --no-body  header only, even when ` + "`sumit body on`" + ` is saved
  sumit -h         show this help

Long forms: --yes, --print, --verbose, --ext, --mode, --body, --context, --help.
Options can go anywhere, e.g. sumit -e go -v or sumit -v -e go.
  sumit key        choose a provider (Claude / OpenAI / OpenRouter API, or an
                   installed Claude / Codex CLI) and set its key
  sumit key delete delete the saved API keys
  sumit model      show the current provider and model
  sumit model M    set the model for the current provider
                   by name: opus / fable / sonnet / haiku (Claude, Claude CLI),
                   astra / sol / terra / luna (OpenAI); "default" lets a CLI pick
  sumit effort     show the current effort
  sumit effort E   set effort: low/medium/high (or l/m/h), xhigh, max
                   (default: ` + ai.DefaultEffort + `)
  sumit mode       show the current message mode
  sumit mode M     set the mode: simple (default) or conventional (or s/c)
  sumit body       show whether conventional mode always adds a body
  sumit body on    always add a body in conventional mode (off to stop)
  sumit config     show the config file path
  sumit install    copy sumit to your user bin folder and put it on PATH
                   (Windows: %LOCALAPPDATA%\Programs\sumit, others: ~/.local/bin)
  sumit uninstall  remove that copy and the PATH entry
  sumit version    show the sumit version (also --version)
  sumit --location show where the sumit you are running is installed

Settings are saved and used for later runs. API keys are kept in the OS
credential store (Credential Manager, Keychain, Secret Service), or in the
config file where there is none. SUMIT_API_KEY overrides the saved key.
`

// options holds the parsed command line: flags plus the subcommand words.
type options struct {
	yes, printOnly, verbose, help, version bool
	location                               bool // --location: print the running binary's path
	body, noBody                           bool
	mode                                   string // "" when -m was not given
	context                                string // -c: extra context for the AI
	exts                                   []string
	args                                   []string // subcommand and its arguments
}

// parseArgs reads argv (without the program name). Flags may come before or
// after a subcommand: `sumit -v`, `sumit model opus -v`.
func parseArgs(argv []string) (*options, error) {
	p := ezarg.New()
	p.AllowPositional()
	p.Add("--yes", ezarg.Short("-y"), ezarg.Flag(), ezarg.Help("commit without asking"))
	p.Add("--print", ezarg.Short("-p"), ezarg.Flag(), ezarg.Help("only print the message"))
	p.Add("--verbose", ezarg.Short("-v"), ezarg.Flag(), ezarg.Help("show sent/skipped files and token usage"))
	p.Add("--ext", ezarg.Short("-e"), ezarg.List(), ezarg.Arg("<ext,...>"), ezarg.Help("only send diffs of these extensions, e.g. -e rs,py"))
	p.Add("--mode", ezarg.Short("-m"), ezarg.Arg("<simple|conventional>"), ezarg.Help("message style for this run"))
	p.Add("--body", ezarg.Short("-b"), ezarg.Flag(), ezarg.Help("add a body (conventional mode)"))
	p.Add("--no-body", ezarg.Flag(), ezarg.Help("header only, even if `sumit body on` is saved"))
	p.Add("--context", ezarg.Short("-c"), ezarg.Arg("<text>"), ezarg.Help("extra context for the AI, e.g. -c \"fixes #42\""))
	p.Add("--help", ezarg.Short("-h"), ezarg.Flag(), ezarg.Help("show help"))
	p.Add("--version", ezarg.Short("-version"), ezarg.Flag(), ezarg.Help("show the version"))
	p.Add("--location", ezarg.Flag(), ezarg.Help("show where this sumit is installed"))

	a, err := p.Parse(argv)
	if err != nil {
		return nil, err
	}
	o := &options{args: a.Positional()}
	// Flags always have a default, so Bool cannot fail here.
	o.yes, _ = a.Bool("yes")
	o.printOnly, _ = a.Bool("print")
	o.verbose, _ = a.Bool("verbose")
	o.help, _ = a.Bool("help")
	o.version, _ = a.Bool("version")
	o.location, _ = a.Bool("location")
	o.body, _ = a.Bool("body")
	o.noBody, _ = a.Bool("no-body")

	c, err := a.String("context")
	switch {
	case errors.Is(err, ezarg.ErrNotSet):
	case err != nil:
		return nil, err
	default:
		if o.context = strings.TrimSpace(c); o.context == "" {
			return nil, errors.New(`-c needs some text, e.g. -c "fixes the login timeout"`)
		}
	}

	mode, err := a.String("mode")
	switch {
	case errors.Is(err, ezarg.ErrNotSet):
	case err != nil:
		return nil, err
	default:
		if o.mode, err = ai.ResolveMode(mode); err != nil {
			return nil, err
		}
	}

	ext, err := a.Strings("ext")
	switch {
	case errors.Is(err, ezarg.ErrNotSet):
	case err != nil:
		return nil, err
	default:
		// git.ParseExts also splits on spaces, so `-e "rs py"` works too.
		if o.exts = git.ParseExts(strings.Join(ext, ",")); len(o.exts) == 0 {
			return nil, errors.New("-e needs at least one extension, e.g. -e rs,py")
		}
	}
	return o, nil
}

// Main runs sumit with argv (the arguments without the program name) and
// returns the process exit code. ver is the version `sumit version` prints.
func Main(argv []string, ver string) int {
	version = ver
	o, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sumit: %v\nRun `sumit -h` for usage.\n", err)
		return 2
	}
	switch {
	case o.help:
		fmt.Fprint(os.Stderr, usage)
		return 0
	case o.version:
		fmt.Println("sumit", version)
		return 0
	case o.location:
		p, err := executablePath()
		if err != nil {
			fmt.Fprintln(os.Stderr, "sumit:", err)
			return 1
		}
		fmt.Println(p)
		return 0
	}

	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "sumit:", err)
		return 1
	}
	return 0
}

func run(o *options) error {
	args, yes, printOnly, verbose, exts := o.args, o.yes, o.printOnly, o.verbose, o.exts
	cfg, err := ai.LoadConfig()
	if err != nil {
		return err
	}

	if len(args) > 0 {
		return runCommand(cfg, args)
	}
	// Check the flags before staging anything.
	style, err := ai.ResolveStyle(cfg, o.mode, o.body, o.noBody)
	if err != nil {
		return err
	}

	sd, err := git.CollectStagedDiff(cfg.Ignore, cfg.Sensitive, exts)
	if errors.Is(err, git.ErrNothingStaged) {
		sd, err = offerStageAll(cfg, exts, yes)
	}
	if err == nil && sd != nil {
		sd, err = confirmStagedSensitive(cfg, sd, exts, yes)
	}
	if err != nil {
		return err
	}
	if sd == nil {
		return nil // user declined, or nothing to commit
	}
	ai.ShowUsage = verbose
	if verbose {
		for _, f := range sd.Included {
			fmt.Fprintln(os.Stderr, "  + "+f)
		}
		for _, f := range sd.Skipped {
			note := "skipped"
			if slices.Contains(sd.Sensitive, f) {
				note = "may hold secrets, content not sent"
			}
			fmt.Fprintln(os.Stderr, "  - "+f+" ("+note+")")
		}
	}

	if err := ensureAPIKey(cfg); err != nil {
		return err
	}
	if old := cfg.StaleModel(); old != "" {
		fmt.Fprintf(os.Stderr, "Saved model %s is no longer supported; using %s (change with `sumit model`)\n", old, cfg.Model())
	}

	userContext := o.context
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		if !printOnly {
			fmt.Fprintf(os.Stderr, "Generating commit message (%s, %s)...\n", cfg.ModelLabel(), style)
		}
		msg, err := ai.GenerateMessage(ctx, cfg, sd, style, userContext)
		cancel()
		if err != nil {
			return err
		}

		if printOnly {
			fmt.Println(msg)
			return nil
		}
		fmt.Printf("\n%s\n\n", indent(msg, "  "))
		if yes {
			return git.Commit(msg)
		}

		fmt.Fprint(os.Stderr, "Commit? [Y]es / [r]egenerate / [c]ontext / [e]dit / [n]o: ")
		switch strings.ToLower(readLine()) {
		case "", "y", "yes":
			return git.Commit(msg)
		case "r":
			continue
		case "c":
			userContext = askContext(userContext)
			continue
		case "e":
			if strings.Contains(msg, "\n") {
				// A body doesn't fit on one input line: open git's editor
				// with the message filled in.
				return git.CommitEdit(msg)
			}
			fmt.Fprint(os.Stderr, "Message: ")
			edited := readLine()
			if edited == "" {
				edited = msg
			}
			return git.Commit(edited)
		default:
			fmt.Fprintln(os.Stderr, "Cancelled.")
			return nil
		}
	}
}

func runCommand(cfg *ai.Config, args []string) error {
	switch args[0] {
	case "key":
		if len(args) == 2 && (args[1] == "delete" || args[1] == "rm") {
			return deleteKeys(cfg)
		}
		if len(args) > 1 {
			return errors.New("`sumit key` takes no arguments (keys on the command line end up in shell history); run `sumit key` and paste the key at the prompt")
		}
		return setupKey(cfg)

	case "model":
		p := cfg.ActiveProvider()
		if len(args) < 2 {
			fmt.Printf("%s: %s\n", p.Label, cfg.ModelLabel())
			if names := ai.SupportedNames(p.ID); names != "" {
				fmt.Printf("available: %s\n", names)
			}
			return nil
		}
		if p.IsCLI() && strings.EqualFold(strings.TrimSpace(strings.Join(args[1:], " ")), "default") {
			delete(cfg.Models, p.ID)
			if err := ai.SaveConfig(cfg); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "%s uses its own default model now (saved)\n", p.Label)
			return nil
		}
		id, warning, err := ai.ResolveModel(p.ID, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if warning != "" {
			fmt.Fprintln(os.Stderr, "warning: "+warning)
		}
		cfg.Models[p.ID] = id
		if err := ai.SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s model set to %s (saved, used from now on)\n", p.Label, id)
		return nil

	case "effort":
		if len(args) < 2 {
			fmt.Println(cfg.EffortLevel())
			return nil
		}
		e, err := ai.ResolveEffort(args[1])
		if err != nil {
			return err
		}
		cfg.Effort = e
		if err := ai.SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Effort set to %s (saved, used from now on)\n", e)
		return nil

	case "mode":
		if len(args) < 2 {
			fmt.Println(cfg.MessageMode())
			return nil
		}
		m, err := ai.ResolveMode(args[1])
		if err != nil {
			return err
		}
		cfg.Mode = m
		if err := ai.SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Mode set to %s (saved, used from now on)\n", m)
		if m == ai.ModeConventional && cfg.Body {
			fmt.Fprintln(os.Stderr, "A body is added too (`sumit body off` to stop).")
		}
		return nil

	case "body":
		if len(args) < 2 {
			fmt.Println(onOff(cfg.Body))
			if cfg.Body && cfg.MessageMode() != ai.ModeConventional {
				fmt.Fprintln(os.Stderr, "(only used in conventional mode; current mode is "+cfg.MessageMode()+")")
			}
			return nil
		}
		on, err := ai.ResolveOnOff(args[1])
		if err != nil {
			return err
		}
		cfg.Body = on
		if err := ai.SaveConfig(cfg); err != nil {
			return err
		}
		if !on {
			fmt.Fprintln(os.Stderr, "Body turned off (saved; -b adds one for a single run).")
			return nil
		}
		fmt.Fprintln(os.Stderr, "Conventional mode now always adds a body (saved; --no-body skips it for a single run).")
		if cfg.MessageMode() != ai.ModeConventional {
			fmt.Fprintln(os.Stderr, "Note: the current mode is "+cfg.MessageMode()+"; it applies once you run `sumit mode conventional` or use -m conventional.")
		}
		return nil

	case "version":
		fmt.Println("sumit", version)
		return nil

	case "install":
		return runInstall()

	case "uninstall":
		return runUninstall()

	case "config":
		p, err := ai.ConfigPath()
		if err != nil {
			return err
		}
		fmt.Println(p)
		return nil
	}
	fmt.Fprint(os.Stderr, usage)
	return fmt.Errorf("unknown command %q", args[0])
}

// offerStageAll runs when nothing is staged: it shows the working-tree changes
// and asks whether to `git add -A` them. Returns (nil, nil) if the user says no.
//
// If any of those files look like secrets (.env, keys, ...), it also asks
// whether to include them, defaulting to no, and leaves them out on no. When
// it cannot ask (-y, or stdin is closed as in a hook or script), it stops
// without staging anything. With no such files, a closed stdin counts as yes.
func offerStageAll(cfg *ai.Config, exts []string, yes bool) (*git.StagedDiff, error) {
	changes, err := git.UnstagedChanges()
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		fmt.Fprintln(os.Stderr, "Nothing to commit: working tree is clean.")
		return nil, nil
	}
	toStage, err := git.FilesToStage()
	if err != nil {
		return nil, err
	}
	secrets := git.SensitiveOf(toStage, cfg.Sensitive)

	fmt.Fprintln(os.Stderr, "Nothing is staged. Changes in the working tree:")
	const maxShown = 15
	for i, c := range changes {
		if i == maxShown {
			fmt.Fprintf(os.Stderr, "  ... and %d more\n", len(changes)-maxShown)
			break
		}
		fmt.Fprintln(os.Stderr, "  "+c)
	}
	if len(secrets) > 0 {
		printSensitive(secrets)
		if yes {
			return nil, errors.New("not staging: files that may hold secrets were found and -y cannot ask about them; stage files yourself or run without -y")
		}
	}

	fmt.Fprint(os.Stderr, "\nRun `git add -A` and generate a commit message? [Y/n]: ")
	ans, ok := readAnswer()
	if !ok && len(secrets) > 0 {
		return nil, errors.New("not staging: files that may hold secrets were found and there is no one to ask (stdin is closed)")
	}
	switch strings.ToLower(ans) {
	case "", "y", "yes":
	default:
		fmt.Fprintln(os.Stderr, "Cancelled.")
		return nil, nil
	}

	include := false
	if len(secrets) > 0 {
		fmt.Fprint(os.Stderr, "Include the files above that may hold secrets? [y/N]: ")
		ans, ok := readAnswer()
		if !ok {
			return nil, errors.New("not staging: no answer about files that may hold secrets (stdin is closed)")
		}
		include = ans == "y" || strings.EqualFold(ans, "yes")
	}

	if _, err := git.Run("add", "-A"); err != nil {
		return nil, err
	}
	if len(secrets) > 0 && !include {
		if err := git.Unstage(secrets); err != nil {
			return nil, err
		}
		fmt.Fprintln(os.Stderr, "Staged everything except:")
		for _, f := range secrets {
			fmt.Fprintln(os.Stderr, "  "+f)
		}
	}

	sd, err := git.CollectStagedDiff(cfg.Ignore, cfg.Sensitive, exts)
	if errors.Is(err, git.ErrNothingStaged) {
		fmt.Fprintln(os.Stderr, "Nothing left to commit.")
		return nil, nil
	}
	if sd != nil && include {
		sd.SensitiveOK = true
	}
	return sd, err
}

// confirmStagedSensitive runs when secret-looking files are already staged
// (the user ran git add themselves). It asks whether to keep them in the
// commit, defaulting to no, and unstages them on no. When it cannot ask it
// stops. Returns nil sd if nothing is left to commit.
func confirmStagedSensitive(cfg *ai.Config, sd *git.StagedDiff, exts []string, yes bool) (*git.StagedDiff, error) {
	if len(sd.Sensitive) == 0 || sd.SensitiveOK {
		return sd, nil
	}
	printSensitive(sd.Sensitive)
	if yes {
		return nil, errors.New("not committing: staged files may hold secrets and -y cannot ask about them; unstage them or run without -y")
	}
	fmt.Fprint(os.Stderr, "Keep them in the commit? [y/N]: ")
	ans, ok := readAnswer()
	if !ok {
		return nil, errors.New("not committing: staged files may hold secrets and there is no one to ask (stdin is closed)")
	}
	if ans == "y" || strings.EqualFold(ans, "yes") {
		sd.SensitiveOK = true
		return sd, nil
	}

	if err := git.Unstage(sd.Sensitive); err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "Unstaged them (your files are untouched).")
	sd, err := git.CollectStagedDiff(cfg.Ignore, cfg.Sensitive, exts)
	if errors.Is(err, git.ErrNothingStaged) {
		fmt.Fprintln(os.Stderr, "Nothing left to commit.")
		return nil, nil
	}
	return sd, err
}

func printSensitive(files []string) {
	fmt.Fprintln(os.Stderr, "\nWarning: these files may hold secrets (their content is never sent to the AI):")
	for _, f := range files {
		fmt.Fprintln(os.Stderr, "  ! "+f)
	}
}

// askContext asks for context to regenerate with. Enter keeps the current
// context, "-" clears it.
func askContext(current string) string {
	if current != "" {
		fmt.Fprintf(os.Stderr, "Current context: %s\n", current)
		fmt.Fprint(os.Stderr, "Context (Enter to keep, - to clear): ")
	} else {
		fmt.Fprint(os.Stderr, "Context (why, what it's for, issue number, ...): ")
	}
	switch ans := readLine(); ans {
	case "":
		return current
	case "-":
		return ""
	default:
		return ans
	}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// indent prefixes every non-empty line of s.
func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n")
}
