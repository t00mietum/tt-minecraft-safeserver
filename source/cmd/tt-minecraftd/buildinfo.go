// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)

package main

import (
	"runtime/debug"
	"time"

	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/kit/buildinfo"
)

// Set at build with -ldflags "-X main.buildEpoch=<commit time, unix seconds>
// -X main.release=1". Without them the build reads the commit time Go
// recorded, if there is one.
var (
	buildEpoch = ""
	release    = "0"
)

// versionLine is "tt-minecraftd v<version> build <build>". A build that isn't
// a release adds its date, in the viewer's time zone.
func versionLine(t time.Time, ok bool, isRelease bool) string {
	if !ok {
		return buildinfo.Line("tt-minecraftd", version, "unknown", "")
	}
	return buildinfo.Text("tt-minecraftd", version, t, true, isRelease, time.Local)
}

// Build number math is shared now.
func currentVersionLine() string {
	info, _ := debug.ReadBuildInfo()
	t, ok := buildinfo.CommitTime(buildEpoch, info)
	return versionLine(t, ok, release == "1")
}
