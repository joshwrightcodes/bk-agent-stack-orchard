// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package vmspec_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/orchard"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/profile"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/vmspec"
)

// requestWithHostDirs is the request of a profile with two host directories and the default wait,
// as the configuration resolves it.
func requestWithHostDirs() vmspec.Request {
	r := request()
	r.Profile.HostDirs = []profile.HostDir{
		{Name: "fleet-config", Path: "/opt/bkaso/fleet-config"},
		{Name: "plugin-tools", Path: "/opt/bkaso/plugin tools"},
	}
	r.Profile.Timeouts.HostDirs = 10 * time.Second

	return r
}

// T-003, invariant I-4. A VM has only the host directories of its profile, in the order of the
// profile, and each is read-only. The configuration has no field that makes a mount writable, so
// the read-only flag comes from here, for every entry.
func TestBuildMountsOnlyTheHostDirectoriesOfTheProfileReadOnly(t *testing.T) {
	vm := build(t, requestWithHostDirs())

	want := []orchard.HostDir{
		{Name: "fleet-config", Path: "/opt/bkaso/fleet-config", ReadOnly: true},
		{Name: "plugin-tools", Path: "/opt/bkaso/plugin tools", ReadOnly: true},
	}
	if !slices.Equal(vm.HostDirs, want) {
		t.Errorf("HostDirs = %+v, want %+v", vm.HostDirs, want)
	}

	// The rest of the isolation stays as it is without host directories.
	if !vm.NetSoftnet || vm.RestartPolicy != "Never" || vm.Username != "" || vm.Password != "" {
		t.Errorf("NetSoftnet = %t, RestartPolicy = %q, Username = %q, Password = %q, want true, "+
			"Never, and no credentials", vm.NetSoftnet, vm.RestartPolicy, vm.Username, vm.Password)
	}
}

// T-003. Orchard reads ro from the wire, and Go drops a false field with omitempty, so the flag
// must be on the wire for each entry.
func TestBuildSendsTheReadOnlyFlagOfEachHostDirectory(t *testing.T) {
	encoded, err := json.Marshal(build(t, requestWithHostDirs()).HostDirs)
	if err != nil {
		t.Fatalf("json.Marshal() = %v", err)
	}

	want := `[{"name":"fleet-config","path":"/opt/bkaso/fleet-config","ro":true},` +
		`{"name":"plugin-tools","path":"/opt/bkaso/plugin tools","ro":true}]`
	if string(encoded) != want {
		t.Errorf("hostDirs on the wire = %s, want %s", encoded, want)
	}
}

// T-003. The environment holds only the documented variables: the names of the mounts, one on
// each line, and the wait in whole seconds. The script is the same text as without mounts, so no
// name is ever shell text.
func TestBuildGivesTheScriptTheNamesOfTheMountsAndTheWait(t *testing.T) {
	r := requestWithHostDirs()
	vm := build(t, r)
	env := vm.StartupScript.Env

	want := []string{
		"BUILDKITE_AGENT_TOKEN", "BUILDKITE_AGENT_ACQUIRE_JOB", "BUILDKITE_AGENT_NAME",
		"BUILDKITE_AGENT_TAGS", "BKASO_AGENT_URL", "BKASO_AGENT_SHA256",
		"BKASO_HOST_DIRS", "BKASO_HOST_DIRS_WAIT",
	}
	if len(env) != len(want) {
		t.Errorf("env = %v, want only %v", env, want)
	}
	for _, key := range want {
		if env[key] == "" {
			t.Errorf("env[%q] is empty", key)
		}
	}

	if got := env["BKASO_HOST_DIRS"]; got != "fleet-config\nplugin-tools" {
		t.Errorf("BKASO_HOST_DIRS = %q, want the names, one on each line", got)
	}
	if got := env["BKASO_HOST_DIRS_WAIT"]; got != "10" {
		t.Errorf("BKASO_HOST_DIRS_WAIT = %q, want 10", got)
	}

	r.Profile.Timeouts.HostDirs = 90 * time.Second
	if got := build(t, r).StartupScript.Env["BKASO_HOST_DIRS_WAIT"]; got != "90" {
		t.Errorf("BKASO_HOST_DIRS_WAIT = %q, want 90 for a wait of 90s", got)
	}

	if plain := build(t, request()).StartupScript.ScriptContent; vm.StartupScript.ScriptContent != plain {
		t.Error("the script of a profile with host directories differs from the script without, " +
			"want one script for every machine of a source")
	}
	for _, text := range []string{"fleet-config", "plugin-tools", "/opt/bkaso"} {
		if strings.Contains(vm.StartupScript.ScriptContent, text) {
			t.Errorf("the script carries %q, which belongs in the environment", text)
		}
	}
}

// A profile without host directories gets neither variable, whatever its wait.
func TestBuildGivesNoWaitToAProfileWithoutHostDirectories(t *testing.T) {
	r := request()
	r.Profile.Timeouts.HostDirs = 10 * time.Second

	env := build(t, r).StartupScript.Env
	for _, key := range []string{"BKASO_HOST_DIRS", "BKASO_HOST_DIRS_WAIT"} {
		if _, ok := env[key]; ok {
			t.Errorf("env has %s without host directories: %v", key, env)
		}
	}
}

// The configuration resolves the wait and checks it. The builder does not trust that alone: a
// wait of 0 would fail each machine before its mounts appear.
func TestBuildRefusesAWaitThatTheScriptCannotUse(t *testing.T) {
	for _, wait := range []time.Duration{0, 999 * time.Millisecond, -time.Second, 1500 * time.Millisecond} {
		r := requestWithHostDirs()
		r.Profile.Timeouts.HostDirs = wait

		if _, err := vmspec.Build(r); err == nil || !strings.Contains(err.Error(), "wait") {
			t.Errorf("Build() with a wait of %s = %v, want an error about the wait", wait, err)
		}
	}
}

// The builder checks each mount again, as it checks the tags again.
func TestBuildRefusesAHostDirectoryThatTheConfigurationWouldRefuse(t *testing.T) {
	for name, dir := range map[string]profile.HostDir{
		"a name with a newline": {Name: "fleet\nconfig", Path: "/opt/bkaso/fleet-config"},
		"a name with a quote":   {Name: "fleet'config", Path: "/opt/bkaso/fleet-config"},
		"a path with a colon":   {Name: "fleet-config", Path: "/opt/bkaso:rw"},
		"a URL":                 {Name: "fleet-config", Path: "https://example.com/x.tar.gz"},
		"the root":              {Name: "fleet-config", Path: "/"},
	} {
		r := requestWithHostDirs()
		r.Profile.HostDirs[0] = dir

		if _, err := vmspec.Build(r); err == nil {
			t.Errorf("Build() with %s = nil, want an error", name)
		}
	}
}

// The script does not set up the checkout from a mount yet, so a machine that asked for it would
// ignore it. The builder refuses it, as the configuration does.
func TestBuildRefusesACheckoutField(t *testing.T) {
	for name, checkout := range map[string]profile.Checkout{
		"sshFrom":            {SSHFrom: "fleet-config"},
		"gitCredentialsFrom": {GitCredentialsFrom: "fleet-config"}, //nolint:gosec // G101: a mount name
	} {
		r := requestWithHostDirs()
		r.Profile.Checkout = checkout

		if _, err := vmspec.Build(r); err == nil || !strings.Contains(err.Error(), "not yet supported") {
			t.Errorf("Build() with checkout.%s = %v, want an error that says it is not yet supported",
				name, err)
		}
	}
}
