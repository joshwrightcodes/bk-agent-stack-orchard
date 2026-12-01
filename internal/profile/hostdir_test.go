// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package profile_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/profile"
)

// withHostDirs is the valid profile with two read-only host directories.
func withHostDirs() profile.Profile {
	p := valid()
	p.HostDirs = []profile.HostDir{
		{Name: "fleet-config", Path: "/opt/bkaso/fleet-config"},
		{Name: "plugin-tools", Path: "/opt/bkaso/plugin tools"},
	}

	return p
}

// T-002. A profile may name host directories.
func TestValidateAcceptsHostDirectories(t *testing.T) {
	if err := withHostDirs().Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error", err)
	}
}

// T-002. The name of a mount is part of its mount point in the guest, and a later step puts it in
// shell text, so it is lower-case letters, digits, and dashes only, and unique in its profile.
func TestValidateRefusesTheNameOfAHostDirectory(t *testing.T) {
	for _, name := range []string{
		"", "Fleet", "fleet_config", "fleet config", "fleet.config",
		"../x", "fleet/config", "fleet'config", "fleet\nconfig",
	} {
		p := withHostDirs()
		p.HostDirs[0].Name = name

		err := p.Validate()
		if err == nil || !strings.Contains(err.Error(), "hostDirs") {
			t.Errorf("Validate() with the name %q = %v, want an error about hostDirs", name, err)
		}
	}

	p := withHostDirs()
	p.HostDirs[1].Name = p.HostDirs[0].Name
	if err := p.Validate(); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("Validate() with one name twice = %v, want an error that says so", err)
	}
}

// T-002. A path is one local directory, written in full. Orchard refuses .. anywhere, so the
// controller does too. A colon would break the name:path:ro text that the worker gives Tart, and
// Tart reads an http or https path as an archive to download.
func TestValidateRefusesThePathOfAHostDirectory(t *testing.T) {
	cases := map[string]struct{ path, want string }{
		"an empty path":          {"", "absolute"},
		"a relative path":        {"opt/bkaso", "absolute"},
		"a dot path":             {"./opt/bkaso", "absolute"},
		"a home path":            {"~/bkaso", "absolute"},
		"a trailing slash":       {"/opt/bkaso/", "clean"},
		"a double slash":         {"/opt//bkaso", "clean"},
		"a dot element":          {"/opt/./bkaso", "clean"},
		"a parent element":       {"/opt/bkaso/../etc", ".."},
		"two dots in a name":     {"/opt/bkaso..old", ".."},
		"a colon":                {"/opt/bkaso:rw", ":"},
		"a colon and ro":         {"/opt/bkaso:ro", ":"},
		"a newline":              {"/opt/bk\naso", "control character"},
		"a tab":                  {"/opt/bk\taso", "control character"},
		"a delete":               {"/opt/bk\x7faso", "control character"},
		"a C1 control":           {"/opt/bk\u0085aso", "control character"},
		"text that is not UTF-8": {"/opt/bk\xffaso", "UTF-8"},
		"the root":               {"/", "root"},
		"an https URL":           {"https://example.com/files.tar.gz", "URL"},
		"an http URL":            {"http://example.com/files.tar.gz", "URL"},
		"a file URL":             {"file:///opt/bkaso", "URL"},
	}

	for name, c := range cases {
		p := withHostDirs()
		p.HostDirs[1].Path = c.path

		err := p.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) ||
			!strings.Contains(err.Error(), p.HostDirs[1].Name) {
			t.Errorf("Validate() with %s (%q) = %v, want an error that names the mount and says %q",
				name, c.path, err, c.want)
		}
	}
}

// T-002. A profile has at most 8 host directories, a bound that the project chose.
func TestValidateRefusesMoreThanEightHostDirectories(t *testing.T) {
	p := valid()
	for i := range 8 {
		p.HostDirs = append(p.HostDirs,
			profile.HostDir{Name: fmt.Sprintf("dir-%d", i), Path: fmt.Sprintf("/opt/bkaso/dir-%d", i)})
	}

	if err := p.Validate(); err != nil {
		t.Fatalf("Validate() with 8 host directories = %v, want no error", err)
	}

	p.HostDirs = append(p.HostDirs, profile.HostDir{Name: "dir-8", Path: "/opt/bkaso/dir-8"})
	if err := p.Validate(); err == nil || !strings.Contains(err.Error(), "8") {
		t.Errorf("Validate() with 9 host directories = %v, want an error that names the bound", err)
	}
}

// T-002. A checkout field names a host directory of its own profile. checkout: {} sets nothing.
func TestValidateRefusesACheckoutFieldThatNamesNoHostDirectory(t *testing.T) {
	for field, checkout := range map[string]profile.Checkout{
		"sshFrom":            {SSHFrom: "git-auth"},
		"gitCredentialsFrom": {GitCredentialsFrom: "git-auth"},
	} {
		p := withHostDirs()
		p.Checkout = checkout

		err := p.Validate()
		if err == nil || !strings.Contains(err.Error(), "checkout."+field) ||
			!strings.Contains(err.Error(), "names no hostDirs entry") {
			t.Errorf("Validate() with checkout.%s of an unknown mount = %v, want an error that says so",
				field, err)
		}
	}

	p := withHostDirs()
	p.Checkout = profile.Checkout{}
	if err := p.Validate(); err != nil {
		t.Errorf("Validate() with checkout: {} = %v, want no error", err)
	}
}

// T-002. The startup script that copies the files of a checkout field does not exist yet. A
// profile that sets one would get a machine that ignores it, so the controller refuses the field,
// even when it names a host directory of the profile.
func TestValidateRefusesACheckoutFieldThatThisReleaseCannotServe(t *testing.T) {
	for field, checkout := range map[string]profile.Checkout{
		"sshFrom":            {SSHFrom: "fleet-config"},
		"gitCredentialsFrom": {GitCredentialsFrom: "fleet-config"}, //nolint:gosec // G101: a mount name
	} {
		p := withHostDirs()
		p.Checkout = checkout

		err := p.Validate()
		if err == nil || !strings.Contains(err.Error(), "checkout."+field) ||
			!strings.Contains(err.Error(), "not yet supported") {
			t.Errorf("Validate() with checkout.%s = %v, want an error that says it is not yet supported",
				field, err)
		}
	}
}

// T-002. Every pipeline on the queue, whoever wrote it, can read the files of a mount.
func TestWarningsNameEachHostDirectoryAndWhoCanReadIt(t *testing.T) {
	p := withHostDirs()

	warnings := p.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("Warnings() = %v, want one warning for the host directories", warnings)
	}

	for _, want := range []string{
		p.Name, "/opt/bkaso/fleet-config", "/opt/bkaso/plugin tools",
		"every pipeline on the queue, whoever wrote it, can read",
	} {
		if !strings.Contains(warnings[0], want) {
			t.Errorf("Warnings() = %q, want it to hold %q", warnings[0], want)
		}
	}
	if strings.Contains(warnings[0], "credentials") {
		t.Errorf("Warnings() = %q, want no word on credentials without a checkout field", warnings[0])
	}

	p.Checkout = profile.Checkout{SSHFrom: "fleet-config"}
	warnings = p.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "read and copy the checkout credentials") {
		t.Errorf("Warnings() with a checkout field = %v, want the warning on the credentials", warnings)
	}
}

// T-006. The wait for the mounts takes the default until the profile sets its own.
func TestTheWaitForTheHostDirectoriesUsesTheDefaultUntilTheProfileOverridesIt(t *testing.T) {
	defaults := profile.Timeouts{HostDirs: 10 * time.Second}

	if got := valid().EffectiveTimeouts(defaults).HostDirs; got != 10*time.Second {
		t.Errorf("EffectiveTimeouts().HostDirs = %v, want the default of 10s", got)
	}

	p := valid()
	p.Timeouts.HostDirs = 30 * time.Second
	if got := p.EffectiveTimeouts(defaults).HostDirs; got != 30*time.Second {
		t.Errorf("EffectiveTimeouts().HostDirs = %v, want the override of 30s", got)
	}

	// The wait runs inside the acquire timeout, so it adds nothing to the life of the token.
	if got := p.EffectiveTimeouts(defaults).StartSum(); got != 0 {
		t.Errorf("StartSum() = %v, want the wait to add nothing", got)
	}
}
