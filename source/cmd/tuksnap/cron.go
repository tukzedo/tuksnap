package main

// See Cron entry in design.md. uninstall finds the block by these 2 lines, so changing either one means uninstall can't find the blocks already installed.
const (
	cronBegin = "# BEGIN tuksnap"
	cronEnd   = "# END tuksnap"
)

// Fixed rather than where this binary runs from, since install.bash always puts it here and a go run or test path would be wrong in cron. Cron's short PATH is why it's absolute.
const cronExe = "/usr/local/sbin/tuksnap"

// Solaris cron doesn't read */15.
const cronBlock = cronBegin + "\n" +
	"# Added by tuksnap install. tuksnap uninstall removes everything from BEGIN to END.\n" +
	"0,15,30,45 * * * * " + cronExe + " auto --quiet\n" +
	cronEnd + "\n"

// Reading root's crontab needs root, so a dry run can't say whether the block is there.
const cronNoReadText = "A dry run doesn't read the crontab, since that needs root.\n\n"

// Printed even with --quiet, since it's the only thing a dry run is for.
func cronDryRunText(command string) string {
	if command == "uninstall" {
		return "Would remove these lines from root's crontab, with everything between them, if they're there:\n\n" + cronBegin + "\n" + cronEnd + "\n\n" + cronNoReadText
	}
	return "Would add these lines to root's crontab, unless they're there already:\n\n" + cronBlock + "\n" + cronNoReadText
}
