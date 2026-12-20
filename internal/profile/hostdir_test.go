// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package profile_test

import (
	"strings"
	"testing"

	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/profile"
)

func withSSHMount() profile.Profile {
	p := valid()
	p.HostDirs = []profile.HostDir{{Name: "ssh", Path: "/opt/bkaso/ssh"}}
	p.Checkout = profile.Checkout{SSHFrom: "ssh"}

	return p
}

func TestValidateAcceptsAHostDirAndTheCheckoutThatNamesIt(t *testing.T) {
	if err := withSSHMount().Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error", err)
	}
}

func TestValidateRefusesAHostDirPathThatCouldEscapeOrChangeTheMount(t *testing.T) {
	for _, path := range []string{
		"", "relative/ssh", "/", "/opt/../etc", "/opt/ssh/", "/opt/ssh:rw", "/opt/ss\nh",
		"file:///opt/ssh",
	} {
		p := withSSHMount()
		p.HostDirs[0].Path = path

		if err := p.Validate(); err == nil {
			t.Errorf("Validate() with the path %q = nil, want an error", path)
		}
	}
}

func TestValidateRefusesABadOrRepeatedHostDirName(t *testing.T) {
	for name, dirs := range map[string][]profile.HostDir{
		"upper case": {{Name: "SSH", Path: "/opt/ssh"}},
		"twice":      {{Name: "ssh", Path: "/opt/a"}, {Name: "ssh", Path: "/opt/b"}},
	} {
		p := valid()
		p.HostDirs = dirs

		if err := p.Validate(); err == nil {
			t.Errorf("Validate() with a name that is %s = nil, want an error", name)
		}
	}
}

func TestValidateRefusesACheckoutThatNamesNoHostDir(t *testing.T) {
	p := withSSHMount()
	p.Checkout.SSHFrom = "keys"

	err := p.Validate()
	if err == nil || !strings.Contains(err.Error(), "checkout.sshFrom") {
		t.Fatalf("Validate() = %v, want an error about checkout.sshFrom", err)
	}
}

func TestWarningsReportsEveryHostDir(t *testing.T) {
	warnings := strings.Join(withSSHMount().Warnings(), "\n")

	if !strings.Contains(warnings, "/opt/bkaso/ssh") {
		t.Errorf("Warnings() = %q, want a warning that names the host directory", warnings)
	}
}
