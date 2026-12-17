// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package profile

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// HostDir is a directory of the Orchard worker host that each VM of the profile mounts. The
// controller always asks Orchard for a read-only mount. Orchard refuses the VM unless the
// controller of Orchard runs with --insecure-allow-host-dirs and a policy of its cluster settings
// permits the path, so the operator decides on the Orchard side too.
type HostDir struct {
	// The name of the mount: lower-case letters, digits, and dashes. The guest sees the
	// directory at /Volumes/My Shared Files/NAME. Required.
	Name string `yaml:"name"`

	// The absolute path of the directory on every worker host that runs the VMs of this
	// profile. Required.
	Path string `yaml:"path"`
}

// Checkout configures how the agent of each VM authenticates its checkout.
type Checkout struct {
	// The name of one of hostDirs. Before the agent starts, the startup script copies config,
	// known_hosts, and the keys id_ed25519, id_ecdsa, and id_rsa from that mount into ~/.ssh,
	// and turns off ssh-keyscan, so that the agent trusts only the host keys of known_hosts.
	SSHFrom string `yaml:"sshFrom,omitempty"`
}

// GuestMountRoot is where the guest sees the host directories of its VM.
const GuestMountRoot = "/Volumes/My Shared Files"

func (p Profile) validateHostDirs() []error {
	var problems []error

	names := make(map[string]bool, len(p.HostDirs))
	for _, dir := range p.HostDirs {
		if !nameFormat.MatchString(dir.Name) {
			problems = append(problems, fmt.Errorf(
				"hostDirs name %q must contain only lower-case letters, digits, and dashes", dir.Name))
		}
		if names[dir.Name] {
			problems = append(problems, fmt.Errorf("hostDirs name %q is there twice", dir.Name))
		}
		names[dir.Name] = true

		if reason := badHostPath(dir.Path); reason != "" {
			problems = append(problems, fmt.Errorf("hostDirs %q: path %q %s", dir.Name, dir.Path, reason))
		}
	}

	if p.Checkout.SSHFrom != "" && !names[p.Checkout.SSHFrom] {
		problems = append(problems, fmt.Errorf(
			"checkout.sshFrom %q names no entry of hostDirs", p.Checkout.SSHFrom))
	}

	return problems
}

// badHostPath gives the reason that a path cannot be a host directory, or empty text. Tart takes
// a directory as NAME:PATH:ro, so a colon in the path could change the options of the mount.
func badHostPath(path string) string {
	switch {
	case path == "":
		return "is empty"
	case strings.Contains(path, "://"):
		return "is a URL, and only a directory of the host can be mounted"
	case !filepath.IsAbs(path):
		return "is not absolute"
	case path == "/":
		return "is the root of the host"
	case filepath.Clean(path) != path:
		return "is not clean: write " + filepath.Clean(path)
	case strings.Contains(path, ":"):
		return "has a colon, which Tart reads as the start of the mount options"
	case strings.ContainsFunc(path, unicode.IsControl):
		return "has a control character"
	}

	return ""
}
