package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const usage = `sumit - generate a commit message from staged changes with AI

Usage:
  sumit            generate a message, then commit / regenerate / edit / cancel
                   (if nothing is staged, offers to run git add -A)
  sumit -y         generate and commit without asking
  sumit -p         only print the message (for scripts)
  sumit -v         also show which files were sent / skipped, and token usage
  sumit -e rs,py   only send the diff of files with these extensions
                   (other staged files are listed by name only)
  sumit key        choose a provider (Claude / OpenAI / OpenRouter) and set its key
  sumit model      show the current provider and model
  sumit model M    set the model for the current provider
                   by name: opus / fable / sonnet / haiku (Claude),
                   astra / sol / terra / luna (OpenAI)
  sumit effort     show the current effort
  sumit effort E   set effort: low/medium/high (or l/m/h), xhigh, max
                   (default: ` + defaultEffort + `)
  sumit config     show the config file path

Settings are saved and used for later runs.
`

func main() {
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	yes := flag.Bool("y", false, "commit without confirmation")
	printOnly := flag.Bool("p", false, "print the message only")
	verbose := flag.Bool("v", false, "show included/skipped files")
	extSpec := flag.String("e", "", "only send diffs of these extensions, e.g. rs,py")
	flag.Parse()

	exts := parseExts(*extSpec)
	if *extSpec != "" && len(exts) == 0 {
		fmt.Fprintln(os.Stderr, "sumit: -e needs at least one extension, e.g. -e rs,py")
		os.Exit(2)
	}
	if err := run(flag.Args(), *yes, *printOnly, *verbose, exts); err != nil {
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

	sd, err := collectStagedDiff(cfg.Ignore, exts)
	if errors.Is(err, errNothingStaged) {
		sd, err = offerStageAll(cfg.Ignore, exts)
		if sd == nil && err == nil {
			return nil // user declined, or nothing to commit
		}
	}
	if err != nil {
		return err
	}
	showUsage = verbose
	if verbose {
		for _, f := range sd.Included {
			fmt.Fprintln(os.Stderr, "  + "+f)
		}
		for _, f := range sd.Skipped {
			fmt.Fprintln(os.Stderr, "  - "+f+" (skipped)")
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

	case "config":
		p, err := configPath()
		if err != nil {
			return err
		}
		fmt.Println(p)
		return nil
	}
	flag.Usage()
	return fmt.Errorf("unknown command %q", args[0])
}

// offerStageAll runs when nothing is staged: it shows the working-tree changes
// and asks whether to `git add -A` them. Returns (nil, nil) if the user says no.
func offerStageAll(extraIgnore, exts []string) (*StagedDiff, error) {
	changes, err := unstagedChanges()
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		fmt.Fprintln(os.Stderr, "Nothing to commit: working tree is clean.")
		return nil, nil
	}

	fmt.Fprintln(os.Stderr, "Nothing is staged. Changes in the working tree:")
	const maxShown = 15
	for i, c := range changes {
		if i == maxShown {
			fmt.Fprintf(os.Stderr, "  ... and %d more\n", len(changes)-maxShown)
			break
		}
		fmt.Fprintln(os.Stderr, "  "+c)
	}
	fmt.Fprint(os.Stderr, "\nRun `git add -A` and generate a commit message? [Y/n]: ")
	switch strings.ToLower(readLine()) {
	case "", "y", "yes":
	default:
		fmt.Fprintln(os.Stderr, "Cancelled.")
		return nil, nil
	}

	if _, err := git("add", "-A"); err != nil {
		return nil, err
	}
	return collectStagedDiff(extraIgnore, exts)
}

func commit(msg string) error {
	cmd := exec.Command("git", "commit", "-m", msg)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
