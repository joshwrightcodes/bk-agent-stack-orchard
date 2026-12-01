// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package profile

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxHostDirs is the most host directories that one profile mounts. The bound is a choice of the
// project, so that a profile stays short enough to review.
const MaxHostDirs = 8

// urlScheme matches the start of a URL. A path of a profile is a local directory, and Tart reads
// an http or https path as an archive to download.
var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// HostDir is one directory of the Mac host that each virtual machine of a profile mounts
// read-only. The configuration has no field that makes a mount writable: the virtual machine
// specification sets the read-only flag on every entry (ADR-0021).
type HostDir struct {
	// The name of the mount: lower-case letters, digits, and dashes, and unique in the profile.
	// The guest mounts the directory at /Volumes/My Shared Files/NAME. Required.
	Name string `yaml:"name"`

	// The directory on each Mac host that the workerLabels of the profile select: an absolute
	// path that is already clean, with no .., no colon, and no control character, and not / or a
	// URL. The fleet operator provides it on each host, and Orchard must allow it with a
	// read-only policy. Required.
	Path string `yaml:"path"`
}

// Checkout names the host directories whose files authenticate the Git checkout of a job.
type Checkout struct {
	// The name of a hostDirs entry of the profile whose SSH files the startup script copies into
	// ~/.ssh. Not yet supported: the controller refuses a value.
	SSHFrom string `yaml:"sshFrom,omitempty"`

	// The name of a hostDirs entry of the profile whose .git-credentials file a read-only
	// credential helper reads. Not yet supported: the controller refuses a value.
	GitCredentialsFrom string `yaml:"gitCredentialsFrom,omitempty"`
}

// Validate reports every rule that the entry breaks. The worker gives Tart the text
// name:path:ro, so a colon in the path would change what Tart reads, and Orchard refuses a path
// with .. anywhere, so the controller refuses the same paths before Orchard sees them.
func (d HostDir) Validate() []error {
	var problems []error

	if !nameFormat.MatchString(d.Name) {
		problems = append(problems, fmt.Errorf(
			"hostDirs name %q must contain only lower-case letters, digits, and dashes", d.Name))
	}

	if problem := d.pathProblem(); problem != "" {
		problems = append(problems, fmt.Errorf("hostDirs entry %q: path %q %s", d.Name, d.Path, problem))
	}

	return problems
}

// pathProblem says what is wrong with the path, or gives empty text for a good path.
func (d HostDir) pathProblem() string {
	path := d.Path

	switch {
	case !utf8.ValidString(path):
		return "must be UTF-8 text"
	case strings.ContainsFunc(path, unicode.IsControl):
		return "must not contain a control character"
	case urlScheme.MatchString(path):
		return "is a URL, and a profile names local directories only"
	case strings.Contains(path, ":"):
		return "must not contain \":\", because the worker gives Tart the text name:path:ro"
	case strings.Contains(path, ".."):
		return "must not contain \"..\" anywhere, because Orchard refuses it"
	case !filepath.IsAbs(path):
		return "must be an absolute path"
	case filepath.Clean(path) != path:
		return fmt.Sprintf("must be clean, so write %q", filepath.Clean(path))
	case path == "/":
		return "is the root of the host, which a VM must never mount"
	}

	return ""
}

// validateHostDirs checks each host directory and the checkout fields that name them.
func (p Profile) validateHostDirs() []error {
	var problems []error

	if len(p.HostDirs) > MaxHostDirs {
		problems = append(problems, fmt.Errorf("hostDirs has %d entries, and a profile has %d at most",
			len(p.HostDirs), MaxHostDirs))
	}

	names := make(map[string]bool, len(p.HostDirs))
	for _, dir := range p.HostDirs {
		problems = append(problems, dir.Validate()...)

		if names[dir.Name] {
			problems = append(problems, fmt.Errorf("hostDirs names the mount %q twice", dir.Name))
		}
		names[dir.Name] = true
	}

	for _, field := range []struct{ name, value string }{
		{"checkout.sshFrom", p.Checkout.SSHFrom},
		{"checkout.gitCredentialsFrom", p.Checkout.GitCredentialsFrom},
	} {
		if field.value == "" {
			continue
		}

		if !names[field.value] {
			problems = append(problems, fmt.Errorf("%s %q names no hostDirs entry of the profile",
				field.name, field.value))
		}

		// The startup script does not set up the checkout from a mount yet. A profile that
		// asked for it would get machines that ignore it, so the field is refused instead.
		problems = append(problems, fmt.Errorf("%s is not yet supported: this release of the "+
			"controller cannot set up the checkout from a mount, so remove the field", field.name))
	}

	return problems
}

// hostDirWarning says who can read the files of the host directories of the profile, or gives
// empty text for a profile without them.
func (p Profile) hostDirWarning() string {
	if len(p.HostDirs) == 0 {
		return ""
	}

	paths := make([]string, len(p.HostDirs))
	for i, dir := range p.HostDirs {
		paths[i] = fmt.Sprintf("%q", dir.Path)
	}

	warning := fmt.Sprintf("profile %q: hostDirs mounts %s read-only in every VM of the profile, "+
		"and every pipeline on the queue, whoever wrote it, can read their files, because the "+
		"pipeline author selects the profile with the agent tags, so do not put a file there that "+
		"a build of the queue must not read", p.Name, strings.Join(paths, ", "))

	if p.Checkout != (Checkout{}) {
		warning += ", and every such pipeline can read and copy the checkout credentials"
	}

	return warning
}
