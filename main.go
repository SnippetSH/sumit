package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/SnippetSH/ezarg"
)

var version = "dev"

const usage = `sumit - generate a commit message from staged changes with AI

Usage:
  sumit            generate a message, then commit / regenerate / edit / cancel
                   (if nothing is staged, offers to run git add -A)
  sumit -y         generate and commit without asking
  sumit -p         only print the message (for scripts)
  sumit -v         also show which files were sent / skipped, and token usage
  sumit -e rs,py   only send the diff of files with these extensions
                   (other staged files are listed by name only)
  sumit -h         show this help

Long forms: --yes, --print, --verbose, --ext, --help.
Options can go anywhere, e.g. sumit -e go -v or sumit -v -e go.
  sumit key        choose a provider (Claude / OpenAI / OpenRouter) and set its key
  sumit model      show the current provider and model
  sumit model M    set the model for the current provider
                   by name: opus / fable / sonnet / haiku (Claude),
                   astra / sol / terra / luna (OpenAI)
  sumit effort     show the current effort
  sumit effort E   set effort: low/medium/high (or l/m/h), xhigh, max
                   (default: ` + defaultEffort + `)
  sumit config     show the config file path
  sumit install    copy sumit to your user bin folder and put it on PATH
                   (Windows: %LOCALAPPDATA%\Programs\sumit, others: ~/.local/bin)
  sumit uninstall  remove that copy and the PATH entry
  sumit version    show the sumit version (also --version)

Settings are saved and used for later runs.
`

// options holds the parsed command line: flags plus the subcommand words.
type options struct {
	yes, printOnly, verbose, help, version bool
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
	p.Add("--help", ezarg.Short("-h"), ezarg.Flag(), ezarg.Help("show help"))
	p.Add("--version", ezarg.Short("-version"), ezarg.Flag(), ezarg.Help("show the version"))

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

	ext, err := a.Strings("ext")
	switch {
	case errors.Is(err, ezarg.ErrNotSet):
	case err != nil:
		return nil, err
	default:
		// parseExts also splits on spaces, so `-e "rs py"` works too.
		if o.exts = parseExts(strings.Join(ext, ",")); len(o.exts) == 0 {
			return nil, errors.New("-e needs at least one extension, e.g. -e rs,py")
		}
	}
	return o, nil
}

func main() {
	o, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "sumit: %v\nRun `sumit -h` for usage.\n", err)
		os.Exit(2)
	}
	switch {
	case o.help:
		fmt.Fprint(os.Stderr, usage)
		return
	case o.version:
		fmt.Println("sumit", version)
		return
	}

	if err := run(o.args, o.yes, o.printOnly, o.verbose, o.exts); err != nil {
		fmt.Fprintln(os.Stderr, "sumit:", err)
		os.Exit(1)
	}
}

func run(args []string, yes, printOnly, verbose bool, exts []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if len(args) > 0 {
		return runCommand(cfg, args)
	}

	sd, err := collectStagedDiff(cfg.Ignore, cfg.Sensitive, exts)
	if errors.Is(err, errNothingStaged) {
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
	showUsage = verbose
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
	if old := cfg.staleModel(); old != "" {
		fmt.Fprintf(os.Stderr, "Saved model %s is no longer supported; using %s (change with `sumit model`)\n", old, cfg.model())
	}

	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		if !printOnly {
			fmt.Fprintf(os.Stderr, "Generating commit message (%s)...\n", cfg.model())
		}
		msg, err := generateMessage(ctx, cfg, sd)
		cancel()
		if err != nil {
			return err
		}

		if printOnly {
			fmt.Println(msg)
			return nil
		}
		fmt.Printf("\n  %s\n\n", msg)
		if yes {
			return commit(msg)
		}

		fmt.Fprint(os.Stderr, "Commit? [Y]es / [r]egenerate / [e]dit / [n]o: ")
		switch strings.ToLower(readLine()) {
		case "", "y", "yes":
			return commit(msg)
		case "r":
			continue
		case "e":
			fmt.Fprint(os.Stderr, "Message: ")
			edited := readLine()
			if edited == "" {
				edited = msg
			}
			return commit(edited)
		default:
			fmt.Fprintln(os.Stderr, "Cancelled.")
			return nil
		}
	}
}

func runCommand(cfg *Config, args []string) error {
	switch args[0] {
	case "key":
		if len(args) > 1 {
			return errors.New("`sumit key` takes no arguments (keys on the command line end up in shell history); run `sumit key` and paste the key at the prompt")
		}
		return setupKey(cfg)

	case "model":
		p := cfg.provider()
		if len(args) < 2 {
			fmt.Printf("%s: %s\n", p.Label, cfg.model())
			if names := supportedNames(p.ID); names != "" {
				fmt.Printf("available: %s\n", names)
			}
			return nil
		}
		id, warning, err := resolveModel(p.ID, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if warning != "" {
			fmt.Fprintln(os.Stderr, "warning: "+warning)
		}
		cfg.Models[p.ID] = id
		if err := saveConfig(cfg); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s model set to %s (saved, used from now on)\n", p.Label, id)
		return nil

	case "effort":
		if len(args) < 2 {
			fmt.Println(cfg.effort())
			return nil
		}
		e, err := resolveEffort(args[1])
		if err != nil {
			return err
		}
		cfg.Effort = e
		if err := saveConfig(cfg); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Effort set to %s (saved, used from now on)\n", e)
		return nil

	case "version":
		fmt.Println("sumit", version)
		return nil

	case "install":
		return runInstall()

	case "uninstall":
		return runUninstall()

	case "config":
		p, err := configPath()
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
func offerStageAll(cfg *Config, exts []string, yes bool) (*StagedDiff, error) {
	changes, err := unstagedChanges()
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		fmt.Fprintln(os.Stderr, "Nothing to commit: working tree is clean.")
		return nil, nil
	}
	toStage, err := filesToStage()
	if err != nil {
		return nil, err
	}
	secrets := sensitiveOf(toStage, cfg.Sensitive)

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

	if _, err := git("add", "-A"); err != nil {
		return nil, err
	}
	if len(secrets) > 0 && !include {
		if err := unstage(secrets); err != nil {
			return nil, err
		}
		fmt.Fprintln(os.Stderr, "Staged everything except:")
		for _, f := range secrets {
			fmt.Fprintln(os.Stderr, "  "+f)
		}
	}

	sd, err := collectStagedDiff(cfg.Ignore, cfg.Sensitive, exts)
	if errors.Is(err, errNothingStaged) {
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
func confirmStagedSensitive(cfg *Config, sd *StagedDiff, exts []string, yes bool) (*StagedDiff, error) {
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

	if err := unstage(sd.Sensitive); err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "Unstaged them (your files are untouched).")
	sd, err := collectStagedDiff(cfg.Ignore, cfg.Sensitive, exts)
	if errors.Is(err, errNothingStaged) {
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

func commit(msg string) error {
	cmd := exec.Command("git", "commit", "-m", msg)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
