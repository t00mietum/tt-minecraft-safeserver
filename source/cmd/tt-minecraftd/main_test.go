// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/config"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/host"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/kit/buildinfo"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/kit/exitcode"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/launch"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/oldbuild"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/plugins"
	repairpkg "github.com/t00mietum/tt-minecraft-safeserver/source/internal/repair"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/status"
	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/testid"
)

// noDefaultConfig points the default config at a file that isn't there.
func noDefaultConfig(t *testing.T) {
	t.Helper()
	old := defaultConfig
	defaultConfig = filepath.Join(t.TempDir(), "config.shcl")
	t.Cleanup(func() { defaultConfig = old })
}

// noHostChecks leaves repair with only the safe settings and plugin steps.
func noHostChecks(t *testing.T) {
	t.Helper()
	old := repairSteps
	repairSteps = func(inv invocation) (*repairpkg.Host, []repairpkg.Check, []repairpkg.Check) {
		return &repairpkg.Host{Cfg: &inv.cfg}, nil, nil
	}
	t.Cleanup(func() { repairSteps = old })
}

// noHostRunner gives setup and update a stand-in runner, and setup's account
// checks stand-in passwd and group files with minecraftd in them. PATH is
// empty and launch.Installed false, so nothing on the host can run. The count
// goes up each time setup or update takes the runner.
func noHostRunner(t *testing.T) (*host.Fake, *int) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	fake, took := &host.Fake{}, new(int)
	oldRunner, oldSteps, oldInstalled := hostRunner, setupSteps, launch.Installed
	t.Cleanup(func() { hostRunner, setupSteps, launch.Installed = oldRunner, oldSteps, oldInstalled })
	hostRunner = func(bool) host.Runner { *took++; return fake }
	launch.Installed = func(string) bool { return false }
	etc := t.TempDir()
	passwd, group := filepath.Join(etc, "passwd"), filepath.Join(etc, "group")
	if err := os.WriteFile(passwd, []byte("minecraftd:x:990:991::/nonexistent:/usr/sbin/nologin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(group, []byte("minecraftd:x:991:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	setupSteps = func(inv invocation) (host.Runner, func(c *config.Config) *repairpkg.Host) {
		*took++
		return fake, func(c *config.Config) *repairpkg.Host {
			return &repairpkg.Host{Run: fake, Cfg: c, ConfigPath: inv.configPath, Passwd: passwd, Group: group,
				RulesFile: filepath.Join(etc, "rules.nft"), UnitFile: filepath.Join(etc, "unit"), ResolvConf: filepath.Join(etc, "resolv.conf"), Routes: filepath.Join(etc, "ipv6_route"), BootFile: filepath.Join(etc, "boot.service"),
				PkgBin: filepath.Join(etc, "usr-bin-tt-minecraftd"), LocalBin: filepath.Join(etc, "usr-local-bin-tt-minecraftd"), OldBuilds: filepath.Join(etc, "old-builds"),
				NftThere: func() bool { return false }}
		}
	}
	return fake, took
}

// fakePaperMC points paperAPI at a stand-in that has build 249 of 26.3 only.
func fakePaperMC(t *testing.T) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/paper":
			fmt.Fprint(w, `{"versions":{"26.3":["26.3"]}}`)
		case "/paper/versions/26.3":
			fmt.Fprint(w, `{"version":{"id":"26.3","java":{"version":{"minimum":25}}}}`)
		case "/paper/versions/26.3/builds":
			fmt.Fprintf(w, `[{"id":249,"channel":"STABLE","downloads":{"server:default":{"name":"paper-26.3-249.jar","checksums":{"sha256":"%s"},"size":3,"url":"https://x/jar"}}}]`, strings.Repeat("ab", 32))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := paperAPI
	paperAPI.Base, paperAPI.Client = srv.URL+"/paper", srv.Client()
	t.Cleanup(func() { paperAPI = old })
}

// // --self is deferred (backlog 2026111318002865), so nothing looks up releases.
//
// fakeReleases points selfAPI at a stand-in GitHub with release v9.0.0, and
// // counts the lookups.
// func fakeReleases(t *testing.T) *atomic.Int32 {
// 	t.Helper()
// 	var hits atomic.Int32
// 	var srv *httptest.Server
// 	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 		bin := selfupdate.AssetName(runtime.GOARCH)
// 		switch r.URL.Path {
// 		case "/repo/releases":
// 			hits.Add(1)
// 			fmt.Fprintf(w, `[{"tag_name":"v9.0.0","assets":[{"name":%q,"browser_download_url":"%s/bin"},{"name":"SHA256SUMS","browser_download_url":"%s/sums"}]}]`, bin, srv.URL, srv.URL)
// 		case "/sums":
// 			fmt.Fprintf(w, "%s  %s\n", strings.Repeat("ab", 32), bin)
// 		default:
// 			http.NotFound(w, r)
// 		}
// 	}))
// 	t.Cleanup(srv.Close)
// 	old := selfAPI
// 	selfAPI.Base, selfAPI.Client = srv.URL+"/repo", srv.Client()
// 	t.Cleanup(func() { selfAPI = old })
// 	return &hits
// }

func runArgs(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestHelpAboutVersion(t *testing.T) {
	defer testid.Line(t, "1a3egc8")
	noDefaultConfig(t)
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"--help"}, []string{"start ", "stop ", "status ", "watch ", "--config PATH", "--set KEY=VALUE"}},
		{[]string{"-h"}, []string{"Commands:"}},
		{[]string{"start", "--help"}, []string{"--debug ", "--dry-run ", "--foreground ", "--set KEY=VALUE"}},
		{[]string{"stop", "--help"}, []string{"--warn N", "--dry-run "}},
		{[]string{"watch", "--help"}, []string{"--interval N"}},
		{[]string{"--about"}, []string{"GPL v2 or later"}},
		{[]string{"--version"}, []string{"tt-minecraftd " + version + " build "}},
	} {
		code, out, errOut := runArgs(c.args...)
		if code != exitcode.OK || errOut != "" {
			t.Errorf("%q: exit %d, stderr %q", c.args, code, errOut)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%q: output lacks %q:\n%s", c.args, w, out)
			}
		}
		if c.args[0] != "--version" && (!strings.HasPrefix(out, "\n") || !strings.HasSuffix(out, "\n\n")) {
			t.Errorf("%q: want a blank line at the start and end", c.args)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	defer testid.Line(t, "1a3egfc")
	noDefaultConfig(t)
	bad := [][]string{
		{},
		{"launch"},
		{"start", "--bogus"},
		{"start", "now"},
		{"start", "--debug", "--foreground"},
		{"stop", "--native"},
		{"stop", "--warn", "-1"},
		{"stop", "--warn", "soon"},
		{"watch", "--interval", "0"},
		{"watch", "--interval", "9300000000"},
		// --approve-plugins went in 2026111914334569, so these are unknown flags now.
		{"repair", "--approve-plugins", "--check"},
		{"repair", "--approve-plugins", "--dry-run"},
		{"status", "--set", "heapMax"},
		{"status", "--set", "=6G"},
		{"status", "--set", "noSuchKey=1"},
		{"status", "--set", "runMode=lxc"},
		{"--config"},
	}
	if !config.NativeMode {
		bad = append(bad, []string{"start", "--native"}, []string{"setup", "--native"}, []string{"status", "--set", "runMode=native"})
	}
	for _, args := range bad {
		code, _, errOut := runArgs(args...)
		if code != exitcode.Usage || errOut == "" {
			t.Errorf("%q: exit %d, stderr %q; want %d and a message", args, code, errOut, exitcode.Usage)
		}
	}
}

// Options reach the config in the order given, so the last one wins, and the
// common ones work before the command too.
func TestOptionsReachConfig(t *testing.T) {
	defer testid.Line(t, "1a3egjg")
	t.Setenv("SUDO_USER", "")
	t.Setenv("USER", "alice")
	noDefaultConfig(t)
	path := filepath.Join(t.TempDir(), "my.shcl")
	if err := os.WriteFile(path, []byte("heapMax: 2G\nrunUser: mcfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	type optCase struct {
		args              []string
		mode, user, group string
		heap              int64
	}
	cases := []optCase{
		{[]string{"start"}, "podman", "minecraftd", "minecraftd", 4 << 30},
		{[]string{"start", "--set", "runMode=docker"}, "docker", "minecraftd", "minecraftd", 4 << 30},
		{[]string{"--set", "heapMax=6G", "start", "--set", "runUser=mc"}, "podman", "mc", "mc", 6 << 30},
		{[]string{"--config", path, "status"}, "podman", "mcfile", "mcfile", 2 << 30},
		{[]string{"status", "--config=" + path, "--set", "heapMax=3G"}, "podman", "mcfile", "mcfile", 3 << 30},
	}
	if config.NativeMode {
		cases = append(cases,
			optCase{[]string{"start", "--native"}, "native", "minecraftd", "minecraftd", 4 << 30},
			optCase{[]string{"start", "--native", "--set", "runMode=docker"}, "docker", "minecraftd", "minecraftd", 4 << 30},
			optCase{[]string{"start", "--set", "runMode=docker", "--native"}, "native", "minecraftd", "minecraftd", 4 << 30})
	}
	for _, c := range cases {
		var errOut bytes.Buffer
		inv, code, done := prepare(c.args, &bytes.Buffer{}, &errOut)
		if done {
			t.Errorf("%q: stopped with exit %d: %s", c.args, code, errOut.String())
			continue
		}
		cfg := inv.cfg
		if cfg.RunMode != c.mode || cfg.RunUser != c.user || cfg.RunGroup != c.group || cfg.HeapMax != c.heap || cfg.OwnerAfterStop != "alice" {
			t.Errorf("%q: got mode %s, user %s:%s, heap %d, owner %s", c.args, cfg.RunMode, cfg.RunUser, cfg.RunGroup, cfg.HeapMax, cfg.OwnerAfterStop)
		}
	}
}

// A missing default file means the defaults, with a warning. A missing file
// named by --config is an error.
func TestMissingConfig(t *testing.T) {
	defer testid.Line(t, "1a3egnm")
	noDefaultConfig(t)
	var errOut bytes.Buffer
	inv, _, done := prepare([]string{"status"}, &bytes.Buffer{}, &errOut)
	if done || inv.cfg.RunMode != "podman" || !strings.Contains(errOut.String(), "defaults are used") {
		t.Errorf("default missing: done %v, mode %q, stderr %q", done, inv.cfg.RunMode, errOut.String())
	}
	code, _, msg := runArgs("status", "--config", filepath.Join(t.TempDir(), "nope.shcl"))
	if code != exitcode.Failure || !strings.Contains(msg, "nope.shcl") {
		t.Errorf("--config missing: exit %d, stderr %q; want %d", code, msg, exitcode.Failure)
	}
	if inv.configPath != defaultConfig {
		t.Errorf("configPath = %q, want the default", inv.configPath)
	}
}

// watch redraws until Ctrl-C, and sends no screen codes to a file or pipe.
func TestWatch(t *testing.T) {
	defer testid.Line(t, "1a3eka0")
	cfg := config.Defaults()
	cfg.ServerDir, cfg.OwnerTrees = t.TempDir(), nil
	probe := status.NewProbe(&host.Fake{}, &cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	var out bytes.Buffer
	if err := watch(ctx, probe, &out, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out.String(), "Every 10ms, until Ctrl-C."); n < 2 || strings.Contains(out.String(), "\x1b") {
		t.Errorf("%d redraws, or a screen code:\n%s", n, out.String())
	}
	if !strings.Contains(out.String(), "Server:     not running in podman mode\n") {
		t.Errorf("no status in:\n%s", out.String())
	}
}

// Ctrl-C during a reading leaves the screen as it was: watch draws nothing
// more and exits 0, and status prints nothing and says it was interrupted.
func TestStatusCtrlC(t *testing.T) {
	defer testid.Line(t, "1a4z7n7")
	cfg := config.Defaults()
	cfg.ServerDir, cfg.OwnerTrees = t.TempDir(), nil
	r := host.NewExec(false)
	r.QuietErr = true
	probe := status.NewProbe(r, &cfg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := watch(ctx, probe, &out, time.Second); err != nil || out.Len() != 0 {
		t.Errorf("watch: err %v, drew:\n%s", err, out.String())
	}
	if err := showStatus(ctx, probe, &out); !errors.Is(err, launch.ErrInterrupted) || out.Len() != 0 {
		t.Errorf("status: err %v, printed:\n%s", err, out.String())
	}
	if err := showStatus(context.Background(), status.NewProbe(&host.Fake{}, &cfg), &out); err != nil || !strings.Contains(out.String(), "Server:     not running in podman mode\n") {
		t.Errorf("status: err %v, printed:\n%s", err, out.String())
	}
}

// repair fixes the safe settings as root, running itself through sudo when
// it isn't, and --check or --dry-run only reports, without root. Either one
// exits 1 while something is wrong.
func TestRepair(t *testing.T) {
	defer testid.Line(t, "1a3em64")
	noDefaultConfig(t)
	noHostChecks(t)
	var again []string
	old := asRoot
	asRoot = func(args []string) error { again = args; return nil }
	t.Cleanup(func() { asRoot = old })
	dir := t.TempDir()
	set := "--set=serverDir=" + dir
	if os.Geteuid() != 0 {
		if code, _, msg := runArgs("repair", set); code != exitcode.OK || !reflect.DeepEqual(again, []string{"repair", set}) {
			t.Errorf("not root: exit %d, ran again with %q, stderr %q", code, again, msg)
		}
	}
	for _, flag := range []string{"--check", "--dry-run"} {
		again = nil
		code, out, _ := runArgs("repair", flag, set)
		if code != exitcode.Failure || again != nil || !strings.Contains(out, "FAILED  server.properties: white-list isn't set") || !strings.Contains(out, "warning: the whitelist is empty") {
			t.Errorf("%s: exit %d, ran again with %q, stdout %q", flag, code, again, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "server.properties")); err == nil {
			t.Errorf("%s wrote server.properties", flag)
		}
	}

	inv, _, done := prepare([]string{"repair", set}, &bytes.Buffer{}, &bytes.Buffer{})
	if done {
		t.Fatal("prepare stopped")
	}
	var b bytes.Buffer
	if err := repair(context.Background(), inv, &b, true); err != nil || !strings.Contains(b.String(), "FIXED   server.properties: white-list is now \"true\"") {
		t.Errorf("as root: %v, %q", err, b.String())
	}
	code, out, _ := runArgs("repair", "--check", set)
	if code != exitcode.OK || !strings.HasPrefix(out, "OK      safe settings\n") {
		t.Errorf("after fix: exit %d, stdout %q", code, out)
	}
}

// repair reports jars that aren't approved, and --approve-plugins asks about
// each one: yes approves it, no moves it out, and no answer leaves it.
// Commented out by 2026111914334569: repair --approve-plugins went with plugin approval.
// func TestRepairApprovePlugins(t *testing.T) {
// 	defer testid.Line(t, "1a3enbm")
// 	noDefaultConfig(t)
// 	noHostChecks(t)
// 	dir := t.TempDir()
// 	for name, text := range map[string]string{"plugins/a.jar": "a", "plugins/b.jar": "b", "plugins/c.jar": "c", "paper.jar": "p"} {
// 		if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
// 			t.Fatal(err)
// 		}
// 		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
// 			t.Fatal(err)
// 		}
// 	}
// 	set := "--set=serverDir=" + dir
// 	code, out, _ := runArgs("repair", "--check", set)
// 	if code != exitcode.Failure || !strings.Contains(out, "FAILED  plugins/a.jar isn't approved; repair --approve-plugins") || !strings.Contains(out, "FAILED  paper.jar isn't approved") {
// 		t.Errorf("--check: exit %d, stdout %q", code, out)
// 	}
//
// 	repairWith := func(answers string) (string, error) {
// 		t.Helper()
// 		inv, _, done := prepare([]string{"repair", "--approve-plugins", set}, &bytes.Buffer{}, &bytes.Buffer{})
// 		if done {
// 			t.Fatal("prepare stopped")
// 		}
// 		var b bytes.Buffer
// 		err := repair(context.Background(), inv, strings.NewReader(answers), &b, true)
// 		return b.String(), err
// 	}
// 	out, err := repairWith("y\nmaybe\nn\ny\n")
// 	for _, want := range []string{
// 		"plugins/a.jar (new)\n  sha256: ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb\n  size:   1 bytes\n",
// 		"  says:   no plugin.yml\nApprove it? [y/n] \n",
// 		"Approve it? [y/n] Approve it? [y/n] ",
// 		"FIXED   plugins/b.jar refused, and moved to " + filepath.Join(dir, "plugins-refused", "b.jar"),
// 		"FIXED   plugins/a.jar approved\nFIXED   plugins/c.jar approved\nFAILED  paper.jar isn't approved; no answer\n",
// 	} {
// 		if !strings.Contains(out, want) {
// 			t.Errorf("first pass lacks %q:\n%s", want, out)
// 		}
// 	}
// 	if err == nil {
// 		t.Error("first pass: no error with paper.jar left")
// 	}
//
// 	if out, err := repairWith("y\n"); err != nil || !strings.Contains(out, "paper.jar (new)") || strings.Contains(out, "a.jar") {
// 		t.Errorf("second pass: %v\n%s", err, out)
// 	}
// 	code, out, _ = runArgs("repair", "--check", set)
// 	if code != exitcode.OK || !strings.Contains(out, "OK      plugins: 3 jars, all approved\n") {
// 		t.Errorf("after: exit %d, stdout %q", code, out)
// 	}
// }

// repair --approve-plugins asks once about the plugin libraries Paper
// downloaded. repair --check leaves them out, since start removes them.
// Commented out by 2026111914334569: repair no longer asks about plugin libraries, since library pinning went.
// func TestRepairApproveLibraries(t *testing.T) {
// 	defer testid.Line(t, "1a4hxz9")
// 	noDefaultConfig(t)
// 	noHostChecks(t)
// 	dir := t.TempDir()
// 	for name, text := range map[string]string{"paper.jar": "p", "libraries/org/a/a/1/a-1.jar": "a", "libraries/org/b/b/2/b-2.jar": "b", "libraries/org/b/b/2/b-2.pom": "b"} {
// 		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
// 			t.Fatal(err)
// 		}
// 		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
// 			t.Fatal(err)
// 		}
// 	}
// 	set := "--set=serverDir=" + dir
// 	repairWith := func(answers string) (string, error) {
// 		t.Helper()
// 		inv, _, done := prepare([]string{"repair", "--approve-plugins", set}, &bytes.Buffer{}, &bytes.Buffer{})
// 		if done {
// 			t.Fatal("prepare stopped")
// 		}
// 		var b bytes.Buffer
// 		err := repair(context.Background(), inv, strings.NewReader(answers), &b, true)
// 		return b.String(), err
// 	}
// 	out, err := repairWith("y\nn\n")
// 	for _, want := range []string{
// 		"FIXED   paper.jar approved\n",
// 		"Plugin libraries that Paper downloaded, not approved yet:\n  libraries/org/a/a/1/a-1.jar (new)\n    sha256: ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb, 1 bytes, ",
// 		"  libraries/org/b/b/2/b-2.jar (new)\n",
// 		"Approve all 2? [y/n] \n",
// 		"OK      libraries: left unapproved; the next start removes them\n",
// 	} {
// 		if !strings.Contains(out, want) {
// 			t.Errorf("first pass lacks %q:\n%s", want, out)
// 		}
// 	}
// 	if err != nil || strings.Contains(out, ".pom") {
// 		t.Errorf("first pass: %v\n%s", err, out)
// 	}
// 	if code, out, _ := runArgs("repair", "--check", set); code != exitcode.OK || strings.Contains(out, "libraries") {
// 		t.Errorf("--check: exit %d, stdout %q", code, out)
// 	}
// 	if out, err := repairWith("y\n"); err != nil || !strings.Contains(out, "FIXED   libraries: 2 approved") || strings.Contains(out, "paper.jar (new)") {
// 		t.Errorf("second pass: %v\n%s", err, out)
// 	}
// 	if out, err := repairWith(""); err != nil || strings.Contains(out, "Plugin libraries") {
// 		t.Errorf("third pass: %v\n%s", err, out)
// 	}
// 	if err := os.WriteFile(filepath.Join(dir, "libraries/org/b/b/2/b-2.jar"), []byte("b2"), 0o600); err != nil {
// 		t.Fatal(err)
// 	}
// 	if out, err := repairWith(""); err == nil || !strings.Contains(out, "libraries/org/b/b/2/b-2.jar (changed)\n") || !strings.Contains(out, "Approve it? [y/n] ") ||
// 		!strings.Contains(out, "FAILED  libraries: not approved; no answer") {
// 		t.Errorf("changed, no answer: %v\n%s", err, out)
// 	}
// }

// A Geyser jar approved through repair gets GeyserMC's source, as setup's do.
// Commented out by 2026111914334569: repair gives the source without asking now. TestRepairGeyserSource covers it.
// func TestRepairApproveGeyserSource(t *testing.T) {
// 	defer testid.Line(t, "1a3jh30")
// 	noDefaultConfig(t)
// 	noHostChecks(t)
// 	dir := t.TempDir()
// 	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
// 		t.Fatal(err)
// 	}
// 	var b bytes.Buffer
// 	z := zip.NewWriter(&b)
// 	w, err := z.Create("plugin.yml")
// 	if err == nil {
// 		_, err = w.Write([]byte("name: Geyser-Spigot\nversion: 2.12.1\n"))
// 	}
// 	if err == nil {
// 		err = z.Close()
// 	}
// 	if err == nil {
// 		err = os.WriteFile(filepath.Join(dir, "plugins", "Geyser-Spigot.jar"), b.Bytes(), 0o600)
// 	}
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	inv, _, done := prepare([]string{"repair", "--approve-plugins", "--set=serverDir=" + dir}, &bytes.Buffer{}, &bytes.Buffer{})
// 	if done {
// 		t.Fatal("prepare stopped")
// 	}
// 	var out bytes.Buffer
// 	_ = repair(context.Background(), inv, strings.NewReader("y\n"), &out, true) // paper.jar is missing, which isn't this test's
// 	src := geyserAPI.Source("geyser")
// 	if !strings.Contains(out.String(), "  source: "+src+"\nApprove it?") {
// 		t.Errorf("source not shown:\n%s", out.String())
// 	}
// 	approved, _, err := plugins.ReadApproved(inv.pluginsFile())
// 	if err != nil || len(approved) != 1 || approved[0].Source != src {
// 		t.Errorf("approved %v, %v; want the source %s", approved, err, src)
// 	}
// }

// repair gives a Geyser jar with no source GeyserMC's, without asking, and
// --check reports it. A jar only named like one doesn't get one, and none is
// asked about (2026111914334569).
func TestRepairGeyserSource(t *testing.T) {
	defer testid.Line(t, "1a4j1s4")
	noDefaultConfig(t)
	noHostChecks(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, yml := range map[string]string{"Geyser-Spigot.jar": "name: Geyser-Spigot\nversion: 2.12.1\n", "geyser-lookalike.jar": "name: Lookalike\n", "Thing.jar": "name: Thing\n"} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, err := z.Create("plugin.yml")
		if err == nil {
			_, err = w.Write([]byte(yml))
		}
		if err == nil {
			err = z.Close()
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "plugins", name), b.Bytes(), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	set := "--set=serverDir=" + dir
	src := geyserAPI.Source("geyser")
	code, out, _ := runArgs("repair", "--check", set)
	if code != exitcode.Failure || !strings.Contains(out, "FAILED  plugins/Geyser-Spigot.jar has no source, so update --plugins skips it; repair gives it "+src+"\n") ||
		strings.Contains(out, "Thing") || strings.Contains(out, "lookalike") || strings.Contains(out, "approve") {
		t.Errorf("--check: exit %d, stdout %q", code, out)
	}
	inv, _, done := prepare([]string{"repair", set}, &bytes.Buffer{}, &bytes.Buffer{})
	if done {
		t.Fatal("prepare stopped")
	}
	var b bytes.Buffer
	_ = repair(context.Background(), inv, &b, true) // paper.jar is missing, which isn't this test's
	if !strings.Contains(b.String(), "FIXED   plugins/Geyser-Spigot.jar gets its updates from "+src+"\n") || strings.Contains(b.String(), "[y/n]") {
		t.Errorf("repair:\n%s", b.String())
	}
	listed, _, err := plugins.ReadSources(inv.pluginsFile())
	if err != nil || len(listed) != 1 || listed[0].Name != "plugins/Geyser-Spigot.jar" || listed[0].Source != src || listed[0].SHA256 != "" {
		t.Errorf("list %v, %v; want only the source %s", listed, err, src)
	}
	if code, out, _ := runArgs("repair", "--check", set); !strings.Contains(out, "OK      plugin sources\n") {
		t.Errorf("after: exit %d, stdout %q", code, out)
	}
}

// repair leaves a plugins.shcl it can't save with its lines kept as it was,
// and warns with the line to add, rather than failing (2026112214545321).
func TestRepairGeyserSourceNotKept(t *testing.T) {
	defer testid.Line(t, "1a4z975")
	noDefaultConfig(t)
	noHostChecks(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("plugin.yml")
	if err == nil {
		_, err = w.Write([]byte("name: Geyser-Spigot\nversion: 2.12.1\n"))
	}
	if err == nil {
		err = z.Close()
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "plugins", "Geyser-Spigot.jar"), b.Bytes(), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	inv, _, done := prepare([]string{"repair", "--set=serverDir=" + dir}, &bytes.Buffer{}, &bytes.Buffer{})
	if done {
		t.Fatal("prepare stopped")
	}
	merged := "# mine\njar: plugins/Thing.jar  # by hand\n\n# pasted again\njar: plugins/Thing.jar\n"
	if err := os.MkdirAll(filepath.Dir(inv.pluginsFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inv.pluginsFile(), []byte(merged), 0o640); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	_ = repair(context.Background(), inv, &out, true) // paper.jar is missing, which isn't this test's
	src := geyserAPI.Source("geyser")
	if !strings.Contains(out.String(), "warning: "+inv.pluginsFile()+": saving would rewrite every line") ||
		!strings.Contains(out.String(), `Add source: "`+src+`" under jar: "plugins/Geyser-Spigot.jar" there by hand`) ||
		strings.Contains(out.String(), "FAILED  plugins") || strings.Contains(out.String(), "FIXED   plugins/Geyser-Spigot.jar") {
		t.Errorf("repair:\n%s", out.String())
	}
	if got, _ := os.ReadFile(inv.pluginsFile()); string(got) != merged {
		t.Errorf("file changed:\n%s", got)
	}
}

// cmd takes the rest of the line as the console command; console takes none.
func TestConsoleCmdArgs(t *testing.T) {
	defer testid.Line(t, "1a3enn0")
	noDefaultConfig(t)
	var out, errOut bytes.Buffer
	inv, _, done := prepare([]string{"cmd", "--set", "heapMax=2G", "whitelist", "add", "Steve"}, &out, &errOut)
	if done || inv.opts.line != "whitelist add Steve" || inv.cfg.HeapMax != 2<<30 {
		t.Errorf("cmd: done %v, line %q, heapMax %d, stderr %q", done, inv.opts.line, inv.cfg.HeapMax, errOut.String())
	}
	for _, args := range [][]string{{"cmd"}, {"console", "now"}, {"console", "--dry-run"}} {
		if code, _, errOut := runArgs(args...); code != exitcode.Usage || errOut == "" {
			t.Errorf("%q: exit %d, stderr %q", args, code, errOut)
		}
	}
	if code, out, _ := runArgs("cmd", "--help"); code != exitcode.OK || !strings.Contains(out, "tt-minecraftd cmd [options] <server command>") {
		t.Errorf("cmd --help: exit %d, output %q", code, out)
	}
	if code, out, _ := runArgs("--help"); code != exitcode.OK || !strings.Contains(out, "console") || !strings.Contains(out, "cmd ") {
		t.Errorf("--help: exit %d, output %q", code, out)
	}
}

// stop, console, and cmd follow a server that runs natively while runMode
// names a container, and the other way round. Podman to Docker is Boxed's.
func TestFollowMode(t *testing.T) {
	defer testid.Line(t, "1a3fgpm")
	old := serverMode
	t.Cleanup(func() { serverMode = old })
	for _, c := range []struct{ runMode, running, want, say string }{
		{"podman", "native", "native", "runs in native mode, though runMode says podman"},
		{"native", "podman", "podman", "runs in podman mode, though runMode says native"},
		{"docker", "podman", "docker", ""},
		{"native", "native", "native", ""},
		{"podman", "", "podman", ""},
	} {
		serverMode = func(context.Context, *config.Config) string { return c.running }
		cfg := config.Defaults()
		cfg.RunMode = c.runMode
		var out bytes.Buffer
		follow(context.Background(), &cfg, &out)
		if cfg.RunMode != c.want || (c.say == "") != (out.Len() == 0) || !strings.Contains(out.String(), c.say) {
			t.Errorf("%s with the server %q: runMode %s, said %q", c.runMode, c.running, cfg.RunMode, out.String())
		}
	}
}

// repair runs the host checks before the safe settings and after the plugins,
// and a failed one makes the exit 1.
func TestRepairOrder(t *testing.T) {
	defer testid.Line(t, "1a3epxm")
	noDefaultConfig(t)
	old := repairSteps
	t.Cleanup(func() { repairSteps = old })
	repairSteps = func(inv invocation) (*repairpkg.Host, []repairpkg.Check, []repairpkg.Check) {
		early := repairpkg.Check{Name: "early", Look: func(context.Context, *repairpkg.Host) ([]repairpkg.Finding, error) { return nil, nil }}
		late := repairpkg.Check{Name: "late", Look: func(context.Context, *repairpkg.Host) ([]repairpkg.Finding, error) {
			return []repairpkg.Finding{{Problem: "late is wrong"}}, nil
		}}
		return &repairpkg.Host{Cfg: &inv.cfg}, []repairpkg.Check{early}, []repairpkg.Check{late}
	}
	code, out, _ := runArgs("repair", "--check", "--set=serverDir="+t.TempDir())
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != exitcode.Failure || lines[0] != "OK      early" || !strings.HasPrefix(lines[1], "FAILED  server.properties: online-mode") || lines[len(lines)-1] != "FAILED  late is wrong" {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
}

// setup runs itself through sudo unless it's root or a dry run, and on an
// existing install it runs repair.
func TestSetup(t *testing.T) {
	defer testid.Line(t, "1a3f9jg")
	noDefaultConfig(t)
	noHostChecks(t)
	fakePaperMC(t)
	// hits := fakeReleases(t)
	_, took := noHostRunner(t)
	var again []string
	old := asRoot
	asRoot = func(args []string) error { again = args; return nil }
	t.Cleanup(func() { asRoot = old })

	code, out, _ := runArgs("setup", "--help")
	for _, want := range []string{"--yes ", "--dry-run ", "--adopt PATH", "--accept-eula "} {
		if code != exitcode.OK || !strings.Contains(out, want) {
			t.Errorf("setup --help lacks %q: %q", want, out)
		}
	}
	if os.Geteuid() != 0 {
		if code, _, msg := runArgs("setup", "--yes", "--adopt", "/srv/x"); code != exitcode.OK || !reflect.DeepEqual(again, []string{"setup", "--yes", "--adopt", "/srv/x"}) {
			t.Errorf("not root: exit %d, ran again with %q, stderr %q", code, again, msg)
		}
	}

	dir := t.TempDir()
	conf := filepath.Join(dir, "config.shcl")
	if err := os.WriteFile(conf, []byte("serverDir: "+dir+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, msg := runArgs("setup", "--dry-run", "--config", conf)
	if code != exitcode.Failure || !strings.Contains(out, "Found an install at "+conf) || !strings.Contains(out, "FAILED  server.properties: white-list isn't set") {
		t.Errorf("existing install: exit %d, stdout %q, stderr %q", code, out, msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "server.properties")); err == nil {
		t.Error("a dry run wrote server.properties")
	}
	if !strings.Contains(out, "Updating:") {
		t.Errorf("setup didn't update:\n%s", out)
	}
	// setup, and its own update.
	if *took != 2 {
		t.Errorf("setup took the stand-in runner %d times, not 2", *took)
	}
}

// update runs itself through sudo unless it's root or a dry run, and a dry
// run shows the plan without downloading.
func TestUpdate(t *testing.T) {
	defer testid.Line(t, "1a3fdz4")
	noDefaultConfig(t)
	fakePaperMC(t)
	// hits := fakeReleases(t)
	_, took := noHostRunner(t)
	var again []string
	old := asRoot
	asRoot = func(args []string) error { again = args; return nil }
	t.Cleanup(func() { asRoot = old })

	code, out, _ := runArgs("update", "--help")
	for _, want := range []string{"--paper ", "--plugins ", "--image ", "--yes ", "--dry-run "} {
		if code != exitcode.OK || !strings.Contains(out, want) {
			t.Errorf("update --help lacks %q: %q", want, out)
		}
	}
	if strings.Contains(out, "--self") {
		t.Errorf("update --help has the deferred --self: %q", out)
	}
	if os.Geteuid() != 0 {
		if code, _, msg := runArgs("update", "--paper", "--yes"); code != exitcode.OK || !reflect.DeepEqual(again, []string{"update", "--paper", "--yes"}) {
			t.Errorf("not root: exit %d, ran again with %q, stderr %q", code, again, msg)
		}
	}

	dir := t.TempDir()
	if err := os.Symlink("paper-26.3-244.jar", filepath.Join(dir, "paper.jar")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "paper-26.3-244.jar"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	*took = 0 // the not-root run above took it too
	code, out, msg := runArgs("update", "--dry-run", "--set=serverDir="+dir)
	if code != exitcode.OK || !strings.Contains(out, "from build 244 to build 249") || !strings.Contains(out, "would download paper-26.3-249.jar") || !strings.Contains(out, "would pull docker.io/library/eclipse-temurin:25-jre,") {
		t.Errorf("dry run: exit %d, stdout %q, stderr %q", code, out, msg)
	}
	if target, _ := os.Readlink(filepath.Join(dir, "paper.jar")); target != "paper-26.3-244.jar" {
		t.Errorf("a dry run moved paper.jar to %q", target)
	}
	if strings.Contains(out, "tt-minecraftd v") {
		t.Errorf("a plain update looked at tt-minecraftd releases: %q", out)
	}
	// --self is deferred (backlog 2026111318002865).
	// if !strings.Contains(out, "Move tt-minecraftd from "+version+" to v9.0.0") || !strings.Contains(out, "would download tt-minecraftd v9.0.0 and rename it over /") || hits.Load() != 1 {
	// 	t.Errorf("dry run, %d lookups: stdout %q", hits.Load(), out)
	// }
	//
	// // Only --self needs no server folder.
	// code, out, msg = runArgs("update", "--self", "--dry-run", "--set=serverDir="+filepath.Join(dir, "none"))
	// if code != exitcode.OK || !strings.Contains(out, "to v9.0.0") || strings.Contains(out, "Paper") {
	// 	t.Errorf("--self: exit %d, stdout %q, stderr %q", code, out, msg)
	// }
	// Was 2 with the --self run.
	if *took != 1 {
		t.Errorf("update took the stand-in runner %d times, not 1", *took)
	}
}

// --mc-version is in the help, and one that can't work is refused before
// sudo asks for a password.
func TestUpdateMCVersion(t *testing.T) {
	defer testid.Line(t, "1a3jq1m")
	noDefaultConfig(t)
	var again []string
	old := asRoot
	asRoot = func(args []string) error { again = args; return nil }
	t.Cleanup(func() { asRoot = old })

	if code, out, _ := runArgs("update", "--help"); code != exitcode.OK || !strings.Contains(out, "--mc-version V") {
		t.Errorf("update --help: %q", out)
	}
	for _, args := range [][]string{{"update", "--image", "--mc-version", "26.4"}, {"update", "--mc-version", "26.4;x"}} {
		if code, _, msg := runArgs(args...); code == exitcode.OK || again != nil || !strings.Contains(msg, "--mc-version") {
			t.Errorf("%q: exit %d, ran again with %q, stderr %q", args, code, again, msg)
		}
	}
	if os.Geteuid() != 0 {
		args := []string{"update", "--mc-version", "26.4", "--yes"}
		if code, _, msg := runArgs(args...); code != exitcode.OK || !reflect.DeepEqual(again, args) {
			t.Errorf("not root: exit %d, ran again with %q, stderr %q", code, again, msg)
		}
	}
}

// With agent set, update asks it as the operator, hands the answer to the
// run through sudo in a file only the operator can read, and removes it
// after. The flag that names the file isn't in the help.
func TestUpdateAgent(t *testing.T) {
	defer testid.Line(t, "1a3jgpg")
	if os.Geteuid() == 0 {
		t.Skip("the agent doesn't run as root")
	}
	noDefaultConfig(t)
	_, took := noHostRunner(t)
	dir := t.TempDir()
	server := filepath.Join(dir, "server")
	if err := os.MkdirAll(filepath.Join(server, "plugins"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(server, "plugins", "Thing.jar"), []byte("thing"), 0o600); err != nil {
		t.Fatal(err)
	}
	// It was approved here until 2026111914334585. update asks about the
	// jars in the tree now.
	ask := filepath.Join(dir, "ask")
	if err := os.WriteFile(ask, []byte("#!/bin/sh\nwhile read -r _; do :; done\necho '{\"jars\": []}'\n"), 0o700); err != nil { // #nosec G306 -- the test's own agent
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.shcl")
	if err := os.WriteFile(cfg, []byte("serverDir: "+server+"\nagent: command\nagentCommand: ["+ask+"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var again []string
	var handed os.FileInfo
	var answer []byte
	old := asRootAndWait
	asRootAndWait = func(args []string) error {
		again = args
		file := strings.TrimPrefix(args[len(args)-1], "--agent-answer=")
		handed, _ = os.Stat(file)
		answer, _ = os.ReadFile(file) // #nosec G304 -- the test's own temp file
		return exitcode.Code(3)
	}
	t.Cleanup(func() { asRootAndWait = old })

	code, out, msg := runArgs("update", "--plugins", "--config", cfg)
	if code != 3 || msg != "" || len(again) != 5 || !strings.HasPrefix(again[4], "--agent-answer=") || !strings.Contains(out, "Asking the update agent about 1 jar.") {
		t.Fatalf("exit %d, ran again with %q\nstdout %q\nstderr %q", code, again, out, msg)
	}
	if handed == nil || handed.Mode().Perm() != 0o600 || !strings.Contains(string(answer), `"jar":"plugins/Thing.jar"`) {
		t.Errorf("handed %v: %s", handed, answer)
	}
	file := strings.TrimPrefix(again[4], "--agent-answer=")
	if _, err := os.Stat(filepath.Dir(file)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the answer's folder is still there: %v", err)
	}

	// The run through sudo reads it; a dry run stands in for root here.
	file = filepath.Join(dir, "answer.json")
	if err := os.WriteFile(file, answer, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, msg = runArgs("update", "--plugins", "--dry-run", "--config", cfg, "--agent-answer="+file)
	if code != exitcode.OK || !strings.Contains(out, "plugins/Thing.jar: no answer from the update agent") {
		t.Errorf("replay: exit %d\nstdout %q\nstderr %q", code, out, msg)
	}

	if *took != 2 {
		t.Errorf("update took the stand-in runner %d times, not 2", *took)
	}

	if _, out, _ := runArgs("update", "--help"); strings.Contains(out, "agent-answer") {
		t.Errorf("help shows the hand-off flag: %q", out)
	}
}

// update --paper asks the agent too, when PaperMC's lookup fails.
func TestUpdateAgentPaper(t *testing.T) {
	defer testid.Line(t, "1a3jrkm")
	if os.Geteuid() == 0 {
		t.Skip("the agent doesn't run as root")
	}
	noDefaultConfig(t)
	noHostRunner(t)
	fakePaperMC(t)
	dir := t.TempDir()
	server := filepath.Join(dir, "server")
	if err := os.Mkdir(server, 0o750); err != nil {
		t.Fatal(err)
	}
	ask := filepath.Join(dir, "ask")
	if err := os.WriteFile(ask, []byte("#!/bin/sh\nwhile read -r _; do :; done\necho '{\"jars\": []}'\n"), 0o700); err != nil { // #nosec G306 -- the test's own agent
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.shcl")
	if err := os.WriteFile(cfg, []byte("serverDir: "+server+"\nagent: command\nagentCommand: ["+ask+"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var answer []byte
	old := asRootAndWait
	asRootAndWait = func(args []string) error {
		answer, _ = os.ReadFile(strings.TrimPrefix(args[len(args)-1], "--agent-answer=")) // #nosec G304 -- the test's own temp file
		return nil
	}
	t.Cleanup(func() { asRootAndWait = old })
	code, out, msg := runArgs("update", "--paper", "--mc-version", "26.4", "--config", cfg)
	if code != exitcode.OK || !strings.Contains(out, "Asking the update agent about Paper for Minecraft 26.4.") || !strings.Contains(string(answer), `"findPaper":"26.4"`) {
		t.Errorf("exit %d, answer %s\nstdout %q\nstderr %q", code, answer, out, msg)
	}
}

func TestBuildNumber(t *testing.T) {
	defer testid.Line(t, "1a3jnfm")
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		// The example in the CICD rules: 2026-10-24 22:00 UTC.
		{time.Date(2026, 10, 24, 22, 0, 0, 0, time.UTC), "decp8"},
		{time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), "0"},
		{time.Date(2000, 1, 1, 0, 31, 59, 0, time.UTC), "z"},
		{time.Date(2000, 1, 1, 0, 32, 0, 0, time.UTC), "10"},
	} {
		if got := buildinfo.BuildNumber(c.at); got != c.want {
			t.Errorf("buildinfo.BuildNumber(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}

func TestVersionLine(t *testing.T) {
	defer testid.Line(t, "1a3jnjr")
	at := time.Date(2026, 10, 24, 22, 0, 0, 0, time.UTC)
	date := at.Local().Format("2006-01-02")
	if got, want := versionLine(at, true, false), "tt-minecraftd "+version+" build decp8 ("+date+")"; got != want {
		t.Errorf("a non-release build: %q, want %q", got, want)
	}
	if got, want := versionLine(at, true, true), "tt-minecraftd "+version+" build decp8"; got != want {
		t.Errorf("a release build: %q, want %q", got, want)
	}
	if got, want := versionLine(time.Time{}, false, false), "tt-minecraftd "+version+" build unknown"; got != want {
		t.Errorf("no commit time: %q, want %q", got, want)
	}
}

// With the boot unit enabled for the config, start can't take --debug or
// --foreground, since systemctl runs it, and the unit is asked about that
// config.
func TestBootUnitRefuses(t *testing.T) {
	defer testid.Line(t, "1a3jqqg")
	noDefaultConfig(t)
	old := bootServes
	t.Cleanup(func() { bootServes = old })
	var asked []string
	bootServes = func(_ context.Context, path string) (bool, error) {
		asked = append(asked, path)
		return true, nil
	}
	for _, flag := range []string{"--debug", "--foreground"} {
		code, _, errOut := runArgs("start", flag, "--set=serverDir="+t.TempDir())
		if code != exitcode.Failure || !strings.Contains(errOut, "the boot unit tt-minecraftd.service is enabled") {
			t.Errorf("start %s: exit %d, %q", flag, code, errOut)
		}
	}
	if len(asked) != 2 || asked[0] != defaultConfig {
		t.Errorf("asked about %q, want %s", asked, defaultConfig)
	}
}

// A jar's name is the server account's, so repair shows it without its
// escape codes, in the report and in the question.
// Commented out by 2026111914334569: repair no longer reports or asks about jar names. Its report funnel is still covered by TestRunCleansError.
// func TestRepairCleansJarName(t *testing.T) {
// 	defer testid.Line(t, "1a3jv4w")
// 	noDefaultConfig(t)
// 	noHostChecks(t)
// 	dir := t.TempDir()
// 	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o700); err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := os.WriteFile(filepath.Join(dir, "plugins", "x\x1b]0;owned\x07\x1b[2K\r.jar"), []byte("x"), 0o600); err != nil {
// 		t.Fatal(err)
// 	}
// 	set := "--set=serverDir=" + dir
// 	shown := "plugins/x]0;owned[2K.jar"
// 	code, out, _ := runArgs("repair", "--check", set)
// 	if code != exitcode.Failure || strings.ContainsAny(out, "\x1b\x07\r") || !strings.Contains(out, "FAILED  "+shown+" isn't approved") {
// 		t.Errorf("--check: exit %d, stdout %q", code, out)
// 	}
// 	inv, _, done := prepare([]string{"repair", "--approve-plugins", set}, &bytes.Buffer{}, &bytes.Buffer{})
// 	if done {
// 		t.Fatal("prepare stopped")
// 	}
// 	var b bytes.Buffer
// 	_ = repair(context.Background(), inv, strings.NewReader("y\n"), &b, true)
// 	if out := b.String(); strings.ContainsAny(out, "\x1b\x07\r") || !strings.Contains(out, "\n"+shown+" (new)\n") || !strings.Contains(out, "FIXED   "+shown+" approved") {
// 		t.Errorf("--approve-plugins: %q", out)
// 	}
// }

// An error can name a file the server account named, so the one run prints
// is cleaned, line by line.
func TestRunCleansError(t *testing.T) {
	defer testid.Line(t, "1a3jv80")
	noDefaultConfig(t)
	dir := t.TempDir()
	if err := os.Symlink("paper\x1b[2J\x07.jar", filepath.Join(dir, "paper.jar")); err != nil {
		t.Fatal(err)
	}
	code, _, msg := runArgs("update", "--paper", "--dry-run", "--set=serverDir="+dir)
	if code != exitcode.Failure || strings.ContainsAny(msg, "\x1b\x07") || !strings.Contains(msg, "paper.jar links to") {
		t.Errorf("exit %d, stderr %q", code, msg)
	}
}

// start --foreground's error for a server that exited with a code of its own
// exits with that code, so systemd sees a crash at boot as a failure.
func TestServerExitCode(t *testing.T) {
	defer testid.Line(t, "1a3jwpw")
	for _, c := range []struct {
		err  error
		code int
	}{
		{nil, exitcode.OK},
		{launch.ExitError{Code: 137}, 137},
		{errors.Join(errors.New("hand-back failed"), launch.ExitError{Code: 1}), 1},
		{launch.ExitError{Code: -1}, exitcode.Failure},
		{launch.ExitError{Code: 300}, exitcode.Failure},
		{errors.New("other"), exitcode.Failure},
	} {
		var msg bytes.Buffer
		if got := failed(c.err, &msg); got != c.code || (c.err != nil) != strings.HasPrefix(msg.String(), "tt-minecraftd: ") {
			t.Errorf("%v: exit %d, stderr %q; want %d", c.err, got, msg.String(), c.code)
		}
	}
}

// Dry runs and repair --check never ask for a sudo password, so their
// runners put -n on every sudo (2026111715275268).
func TestDryRunsNoPrompt(t *testing.T) {
	defer testid.Line(t, "1a3jy2m")
	noPrompt := func(r host.Runner) bool {
		e, ok := r.(*host.Exec)
		return ok && e.NoPrompt
	}
	if !noPrompt(hostRunner(true)) || noPrompt(hostRunner(false)) {
		t.Error("setup's and update's runner: NoPrompt doesn't follow --dry-run")
	}
	for _, check := range []bool{true, false} {
		h, _, _ := repairSteps(invocation{opts: options{check: check}})
		if noPrompt(h.Run) != check {
			t.Errorf("repair --check %v: NoPrompt is %v", check, !check)
		}
	}
}

// install.bash's hidden retire-build keeps the build it replaces in the
// old-builds folder, and takes only a full path to a tt-minecraftd. It isn't
// in the help.
func TestRetireBuild(t *testing.T) {
	defer testid.Line(t, "1a3jzqr")
	old := oldBuilds
	oldBuilds = filepath.Join(t.TempDir(), "old-builds")
	t.Cleanup(func() { oldBuilds = old })
	bin := filepath.Join(t.TempDir(), "tt-minecraftd")
	if err := os.WriteFile(bin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2026, 11, 19, 11, 12, 57, 0, time.Local)
	if err := os.Chtimes(bin, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	kept := filepath.Join(oldBuilds, "tt-minecraftd.20261119-111257")
	if code := run([]string{"retire-build", bin}, &out, &errOut); code != exitcode.OK || out.String() != "Kept a copy of "+bin+" as "+kept+".\n" {
		t.Fatalf("code %d\n%s%s", code, out.String(), errOut.String())
	}
	if b, err := os.ReadFile(kept); err != nil || string(b) != "old" {
		t.Errorf("kept %q %v", b, err)
	}
	// Left in place, so install.bash's rename is the only change there.
	if b, err := os.ReadFile(bin); err != nil || string(b) != "old" {
		t.Errorf("the build isn't in place: %q %v", b, err)
	}
	// A failed prune is a warning, since the build is kept.
	oldbuild.FailRotate = errors.New("operation not permitted")
	t.Cleanup(func() { oldbuild.FailRotate = nil })
	out.Reset()
	if code := run([]string{"retire-build", bin}, &out, &errOut); code != exitcode.OK || !strings.HasPrefix(out.String(), "Kept a copy of "+bin+" as "+kept+".2.") ||
		!strings.Contains(errOut.String(), "warning: couldn't prune the old builds in "+oldBuilds+": operation not permitted") {
		t.Errorf("failed prune: code %d\n%s%s", code, out.String(), errOut.String())
	}
	oldbuild.FailRotate = nil
	for _, args := range [][]string{{"retire-build"}, {"retire-build", "tt-minecraftd"}, {"retire-build", "/etc/passwd"}, {"retire-build", bin, bin}} {
		out.Reset()
		errOut.Reset()
		if code := run(args, &out, &errOut); code != exitcode.Failure || !strings.Contains(errOut.String(), "takes the full path of one tt-minecraftd build") {
			t.Errorf("%q: code %d\n%s", args, code, errOut.String())
		}
	}
	out.Reset()
	run([]string{"--help"}, &out, &errOut)
	if strings.Contains(out.String(), "retire") {
		t.Errorf("in the help:\n%s", out.String())
	}
}
