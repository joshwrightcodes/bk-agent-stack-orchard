// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package config_test

import (
	"strings"
	"testing"
	"time"
)

// withHostDirs is the minimal configuration with two host directories on its profile, and the
// extra lines of the profile.
func withHostDirs(extra string) string {
	return strings.Replace(minimal, "    diskSizeGB: 150\n", "    diskSizeGB: 150\n"+
		"    hostDirs:\n"+
		"      - {name: fleet-config, path: /opt/bkaso/fleet-config}\n"+
		"      - {name: plugin-tools, path: /opt/bkaso/plugin-tools}\n"+extra, 1)
}

// withDefaultWait sets defaults.timeouts.hostDirs in a configuration.
func withDefaultWait(body, wait string) string {
	return strings.Replace(body, "profiles:", "defaults:\n  timeouts:\n    hostDirs: "+wait+
		"\nprofiles:", 1)
}

// T-002. A profile with host directories loads, and the controller warns at start that every
// pipeline on the queue can read their files.
func TestLoadWarnsThatAHostDirectoryIsReadableByEveryPipelineOnTheQueue(t *testing.T) {
	cfg, err := load(t, withHostDirs(""), secrets())
	if err != nil {
		t.Fatalf("Load() = %v, want no error", err)
	}

	if len(cfg.Profiles[0].HostDirs) != 2 || cfg.Profiles[0].HostDirs[1].Path != "/opt/bkaso/plugin-tools" {
		t.Errorf("HostDirs = %+v, want the two entries of the file", cfg.Profiles[0].HostDirs)
	}

	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], "xcode-27") ||
		!strings.Contains(cfg.Warnings[0], "/opt/bkaso/fleet-config") ||
		!strings.Contains(cfg.Warnings[0], "every pipeline on the queue, whoever wrote it") {
		t.Errorf("Warnings = %v, want one warning that names the profile, each path, and every "+
			"pipeline", cfg.Warnings)
	}
}

// T-002. The configuration has no field that makes a mount writable, so strict decoding refuses
// one, whatever its value.
func TestLoadRefusesAHostDirectoryWithAReadOnlyOrWritableField(t *testing.T) {
	for _, field := range []string{"ro: true", "ro: false", "readOnly: false", "writable: true"} {
		body := strings.Replace(minimal, "    diskSizeGB: 150\n", "    diskSizeGB: 150\n"+
			"    hostDirs:\n      - {name: fleet-config, path: /opt/bkaso/fleet-config, "+field+"}\n", 1)

		_, err := load(t, body, secrets())
		name, _, _ := strings.Cut(field, ":")
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("Load() with %q on a host directory = %v, want an error that names the field",
				field, err)
		}
	}
}

// T-002. A refusal names the profile and the rule.
func TestLoadRefusesABadHostDirectory(t *testing.T) {
	for name, entry := range map[string]string{
		"a bad name":      "{name: Fleet_Config, path: /opt/bkaso/x}",
		"a relative path": "{name: x, path: opt/bkaso/x}",
		"a URL":           `{name: x, path: "https://example.com/x.tar.gz"}`,
		"the root":        "{name: x, path: /}",
		"a parent":        "{name: x, path: /opt/bkaso/../x}",
	} {
		_, err := load(t, withHostDirs("      - "+entry+"\n"), secrets())
		if err == nil || !strings.Contains(err.Error(), "xcode-27") || !strings.Contains(err.Error(), "hostDirs") {
			t.Errorf("Load() with %s = %v, want an error that names the profile and hostDirs", name, err)
		}
	}
}

// T-002. A checkout field cannot be served yet, so it stops the controller with a message that
// says so. checkout: {} sets nothing, and loads.
func TestLoadRefusesACheckoutFieldAndAcceptsAnEmptyOne(t *testing.T) {
	for _, checkout := range []string{
		"    checkout: {sshFrom: fleet-config}\n",
		"    checkout: {gitCredentialsFrom: fleet-config}\n",
	} {
		_, err := load(t, withHostDirs(checkout), secrets())
		if err == nil || !strings.Contains(err.Error(), "not yet supported") {
			t.Errorf("Load() with %q = %v, want an error that says it is not yet supported", checkout, err)
		}
	}

	if _, err := load(t, withHostDirs("    checkout: {}\n"), secrets()); err != nil {
		t.Errorf("Load() with checkout: {} = %v, want no error", err)
	}
}

// T-006. The wait for the mounts is 10 s by default, and the configuration resolves it into each
// profile when it loads, as it resolves the agent, so the specification of a VM reads it there.
func TestLoadResolvesTheWaitForTheHostDirectories(t *testing.T) {
	cfg, err := load(t, withHostDirs(""), secrets())
	if err != nil {
		t.Fatalf("Load() = %v, want no error", err)
	}

	if cfg.Defaults.Timeouts.HostDirs != 10*time.Second {
		t.Errorf("defaults.timeouts.hostDirs = %v, want 10s", cfg.Defaults.Timeouts.HostDirs)
	}
	if got := cfg.Profiles[0].Timeouts.HostDirs; got != 10*time.Second {
		t.Errorf("the profile waits %v, want the default of 10s", got)
	}

	cfg, err = load(t, withDefaultWait(withHostDirs("    timeouts: {hostDirs: 45s}\n"), "20s"), secrets())
	if err != nil {
		t.Fatalf("Load() = %v, want no error", err)
	}
	if got := cfg.Profiles[0].Timeouts.HostDirs; got != 45*time.Second {
		t.Errorf("the profile waits %v, want its override of 45s", got)
	}

	cfg, err = load(t, withDefaultWait(withHostDirs(""), "20s"), secrets())
	if err != nil {
		t.Fatalf("Load() = %v, want no error", err)
	}
	if got := cfg.Profiles[0].Timeouts.HostDirs; got != 20*time.Second {
		t.Errorf("the profile waits %v, want the default of the file, 20s", got)
	}
}

// T-006. For a profile with host directories, the wait is a whole number of seconds, at least
// 1 s, and shorter than the acquire timeout, with the default and with an override. The wait runs
// inside the acquire timeout, so a longer one would leave no time for the agent.
func TestLoadRefusesAWaitForTheHostDirectoriesOutsideItsRange(t *testing.T) {
	for name, body := range map[string]string{
		"a default under 1 s":             withDefaultWait(withHostDirs(""), "500ms"),
		"a default of 0":                  withDefaultWait(withHostDirs(""), "\"0\""),
		"a default in part seconds":       withDefaultWait(withHostDirs(""), "1500ms"),
		"a default as long as acquire":    withDefaultWait(withHostDirs(""), "5m"),
		"an override under 1 s":           withHostDirs("    timeouts: {hostDirs: 999ms}\n"),
		"a negative override":             withHostDirs("    timeouts: {hostDirs: -10s}\n"),
		"an override in part seconds":     withHostDirs("    timeouts: {hostDirs: 10.5s}\n"),
		"an override as long as acquire":  withHostDirs("    timeouts: {hostDirs: 4m, acquire: 4m}\n"),
		"an override longer than acquire": withHostDirs("    timeouts: {acquire: 5s}\n"),
	} {
		_, err := load(t, body, secrets())
		if err == nil || !strings.Contains(err.Error(), "xcode-27") ||
			!strings.Contains(err.Error(), "timeouts.hostDirs") {
			t.Errorf("Load() with %s = %v, want an error that names the profile and timeouts.hostDirs",
				name, err)
		}
	}

	for name, body := range map[string]string{
		"1 s":                     withHostDirs("    timeouts: {hostDirs: 1s}\n"),
		"just under acquire":      withHostDirs("    timeouts: {hostDirs: 4m59s}\n"),
		"an override in a minute": withDefaultWait(withHostDirs("    timeouts: {hostDirs: 1m}\n"), "500ms"),
	} {
		if _, err := load(t, body, secrets()); err != nil {
			t.Errorf("Load() with a wait of %s = %v, want no error", name, err)
		}
	}
}

// T-006. A profile without host directories ignores the wait, whatever it is.
func TestLoadIgnoresTheWaitOfAProfileWithoutHostDirectories(t *testing.T) {
	for _, wait := range []string{"500ms", "1500ms", "10m", "-1s"} {
		body := withDefaultWait(minimal, wait)
		body = strings.Replace(body, "    diskSizeGB: 150\n", "    diskSizeGB: 150\n"+
			"    timeouts: {hostDirs: "+wait+"}\n", 1)

		if _, err := load(t, body, secrets()); err != nil {
			t.Errorf("Load() without hostDirs and a wait of %s = %v, want no error", wait, err)
		}
	}
}
