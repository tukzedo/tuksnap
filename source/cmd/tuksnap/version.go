package main

import (
	_ "embed"
	"runtime/debug"
	"strings"
	"time"

	"github.com/tukzedo/tuksnap/internal/kit/buildinfo"
)

// The version is set here and nowhere else. A release's tag is v and this text.
//
//go:embed version.txt
var versionFile string

var version = strings.TrimSpace(versionFile)

// Commit time in unix seconds, for -X main.buildEpoch=. Without it, the vcs.time a plain go build records is used.
var buildEpoch = ""

// Set to yes only by a release build, with -X main.releaseBuild=yes. A plain build can't prove it's a release, so it shows the date.
var releaseBuild = ""

func versionText() string {
	info, _ := debug.ReadBuildInfo()
	return versionLine(version, buildEpoch, info, releaseBuild == "yes", time.Local)
}

// buildinfo.IsRelease counts 1.0.0-alpha.1 as a release, but a prerelease gets the date, per design.md, so that's checked here.
func versionLine(ver, stamp string, info *debug.BuildInfo, release bool, loc *time.Location) string {
	t, ok := buildinfo.CommitTime(stamp, info)
	noDate := release && !strings.Contains(ver, "-")
	return buildinfo.Text("tuksnap", buildinfo.WithV(ver), t, ok, noDate, loc)
}
