package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// Exits 1 when stdout can't be written, as coreutils do, so tuksnap --help > /dev/full fails.
func run(args []string, stdout, stderr io.Writer) int {
	return runOn(newSystem(), args, stdout, stderr)
}

func runOn(sys *system, args []string, stdout, stderr io.Writer) int {
	p := parseArgs(args)
	code := 0
	var err error
	switch p.info {
	case "help":
		_, err = fmt.Fprint(stdout, helpText)
	case "version":
		_, err = fmt.Fprintf(stdout, "%s\n%s\n", versionText(), copyrightLine)
	case "about":
		_, err = fmt.Fprint(stdout, aboutText())
	case "donate":
		_, err = fmt.Fprint(stdout, donateText)
	default:
		if p.err != nil {
			// Already failing with 2, so a stderr that can't take the message changes nothing.
			_, _ = fmt.Fprintf(stderr, "tuksnap: %s.\n\n", p.err)
			return 2
		}
		// prune --explain prints the config's rules, so it's handled with the config.
		switch {
		case p.explain && p.command != "prune":
			_, err = fmt.Fprint(stdout, explainText(p.steps))
		case p.dryRun && (p.command == "install" || p.command == "uninstall"):
			_, err = fmt.Fprint(stdout, cronDryRunText(p.command))
		case p.command == "list":
			code, err = runList(sys, p, stdout, stderr)
		case p.command == "create":
			code, err = runCreate(sys, p, stdout, stderr)
		default:
			_, err = fmt.Fprint(stdout, notYetText)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tuksnap: can't write the output: %s.\n\n", err)
		return 1
	}
	return code
}

const notYetText = "tuksnap: that command isn't built yet.\n\n"
