package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const usage = `sumit - generate a commit message from staged changes with Claude

Usage:
  sumit            generate a message, then commit / regenerate / cancel
  sumit -y         generate and commit without asking
  sumit -p         only print the message (for scripts)
  sumit -v         also show which files were sent / skipped
  sumit key [KEY]  set or replace the saved API key (prompts if KEY omitted)
  sumit model      show the current model
  sumit model M    set the model, e.g. "opus 5.5", "sonnet 5.5", "haiku"
                   (default: ` + defaultModel + `; saved for later runs)
  sumit effort     show the current effort
  sumit effort E   set effort: low/medium/high (or l/m/h), xhigh, max
                   (default: ` + defaultEffort + `; saved for later runs)
  sumit config     show the config file path
`

func main() {
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	yes := flag.Bool("y", false, "commit without confirmation")
	printOnly := flag.Bool("p", false, "print the message only")
	verbose := flag.Bool("v", false, "show included/skipped files")
	flag.Parse()

	if err := run(flag.Args(), *yes, *printOnly, *verbose); err != nil {
		fmt.Fprintln(os.Stderr, "sumit:", err)
		os.Exit(1)
	}
}

func run(args []string, yes, printOnly, verbose bool) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if len(args) > 0 {
		switch args[0] {
		case "key":
			var key string
			if len(args) > 1 {
				key, err = parseAPIKey(args[1])
			} else {
				if cfg.APIKey != "" {
					fmt.Fprintf(os.Stderr, "Current key: %s\n", maskKey(cfg.APIKey))
				}
				key, err = promptAPIKey()
			}
			if err != nil {
				return err
			}
			cfg.APIKey = key
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "API key saved.")
			return nil
		case "model":
			if len(args) < 2 {
				m := cfg.Model
				if m == "" {
					m = defaultModel
				}
				fmt.Println(m)
				return nil
			}
			id, known, err := resolveModel(strings.Join(args[1:], " "))
			if err != nil {
				return err
			}
			if !known {
				fmt.Fprintf(os.Stderr, "warning: %s is not a model sumit knows about; saving it anyway\n", id)
			}
			cfg.Model = id
			if err := saveConfig(cfg); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "Model set to %s (saved, used from now on)\n", id)
			return nil
		case "effort":
			if len(args) < 2 {
				e := cfg.Effort
				if e == "" {
					e = defaultEffort
				}
				fmt.Println(e)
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
		default:
			flag.Usage()
			return fmt.Errorf("unknown command %q", args[0])
		}
	}

	sd, err := collectStagedDiff(cfg.Ignore)
	if err != nil {
		return err
	}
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

	in := bufio.NewReader(os.Stdin)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		if !printOnly {
			fmt.Fprintln(os.Stderr, "Generating commit message...")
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
		answer, _ := in.ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "", "y", "yes":
			return commit(msg)
		case "r":
			continue
		case "e":
			fmt.Fprint(os.Stderr, "Message: ")
			edited, _ := in.ReadString('\n')
			edited = strings.TrimSpace(edited)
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

func commit(msg string) error {
	cmd := exec.Command("git", "commit", "-m", msg)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
