package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	p := parseArgs(args)
	switch p.info {
	case "help":
		fmt.Fprint(stdout, helpText)
	case "version":
		fmt.Fprintf(stdout, "%s\n%s\n", versionText(), copyrightLine)
	case "about":
		fmt.Fprint(stdout, aboutText())
	case "donate":
		fmt.Fprint(stdout, donateText)
	default:
		if p.err != nil {
			fmt.Fprintf(stderr, "tuksnap: %s.\n\n", p.err)
			return 2
		}
		if p.explain {
			fmt.Fprint(stdout, explainText(p.tree))
			return 0
		}
		fmt.Fprint(stdout, notYetText)
	}
	return 0
}

const notYetText = "tuksnap: that command isn't built yet.\n\n"
