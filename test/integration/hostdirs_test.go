// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/job"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/orchard"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/profile"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/vmspec"
)

// allowedDir is the one path that the policy of the test allows, read-only.
const allowedDir = "/opt/bkaso/fleet-config"

// T-111. The second lock on the read-only rule is Orchard, so this test asks the real Orchard,
// with no Mac: the specification of a profile with host directories passes with the flag and a
// read-only policy for its path. A create that is not read-only, a create of a path that no policy
// allows, and a create without the flag fail with 400, which the client gives as
// ErrInvalidRequest, the error that the controller counts as invalid_request. An Orchard that
// starts again without the flag fails the machine with host directories that runs.
func TestOrchardKeepsAHostDirectoryReadOnlyAndInsideItsPolicy(t *testing.T) {
	binary := orchardBinary(t)
	data := filepath.Join(t.TempDir(), "data")

	halt := runOrchard(t, binary, 1, data, "--insecure-allow-host-dirs")
	setHostDirPolicies(t, []hostDirPolicy{{PathPrefix: allowedDir, ReadOnly: true}})

	ctx := t.Context()
	client := orchardClient(t)

	spec := hostDirSpec(t, carried, allowedDir)
	if err := client.CreateVM(ctx, spec); err != nil {
		t.Fatalf("creating %s with a read-only mount of a policy path: %v", spec.Name, err)
	}

	eventually(t, "orchard runs the machine with the mount", func() bool {
		found, ok := listed(t, client, spec.Name)

		return ok && found.Status == orchard.StatusRunning
	})

	writable := hostDirSpec(t, "018f3b2c-1c4a-7e5b-9a3d-000000000001", allowedDir)
	writable.HostDirs[0].ReadOnly = false

	for name, refused := range map[string]orchard.VM{
		"a mount that is not read-only":   writable,
		"a path that no policy allows":    hostDirSpec(t, "018f3b2c-1c4a-7e5b-9a3d-000000000002", "/opt/bkaso/other"),
		"the parent of the policy path":   hostDirSpec(t, "018f3b2c-1c4a-7e5b-9a3d-000000000003", "/opt/bkaso"),
		"a path beside the policy prefix": hostDirSpec(t, "018f3b2c-1c4a-7e5b-9a3d-000000000004", allowedDir+"-old"),
	} {
		if err := client.CreateVM(ctx, refused); !errors.Is(err, orchard.ErrInvalidRequest) {
			t.Errorf("creating %s gave %v, want ErrInvalidRequest", name, err)
		}
	}

	// Without the flag, Orchard fails each machine with host directories that has not ended,
	// and it refuses each new one.
	halt()
	runOrchard(t, binary, 1, data)

	eventually(t, "orchard without the flag fails the machine with the mount", func() bool {
		found, ok := listed(t, client, spec.Name)

		return ok && found.Status == orchard.StatusFailed
	})

	again := hostDirSpec(t, "018f3b2c-1c4a-7e5b-9a3d-000000000005", allowedDir)
	if err := client.CreateVM(ctx, again); !errors.Is(err, orchard.ErrInvalidRequest) {
		t.Errorf("creating a machine with a mount without the flag gave %v, want ErrInvalidRequest", err)
	}
}

// hostDirSpec builds the specification of a job of a profile with one host directory, with the
// code that builds it for the launcher.
func hostDirSpec(t *testing.T, id job.ID, path string) orchard.VM {
	t.Helper()

	spec, err := vmspec.Build(vmspec.Request{
		ControllerID: controllerID,
		Queue:        queue,
		JobID:        id,
		JobToken:     "bkaj_integration",
		Profile: profile.Profile{
			Name:       "xcode-27",
			Image:      "ghcr.io/cirruslabs/macos-golden-gate-vanilla:27.0",
			CPU:        4,
			MemoryMiB:  8192,
			DiskSizeGB: 150,
			HostDirs:   []profile.HostDir{{Name: "fleet-config", Path: path}},
			Timeouts:   profile.Timeouts{HostDirs: 10 * time.Second},
		},
	})
	if err != nil {
		t.Fatalf("building the specification: %v", err)
	}

	if len(spec.HostDirs) != 1 || !spec.HostDirs[0].ReadOnly {
		t.Fatalf("the specification has the mounts %+v, want one that is read-only", spec.HostDirs)
	}

	return spec
}

// hostDirPolicy is one entry of hostDirPolicies in the cluster settings of Orchard 0.58.0. The
// test writes the JSON itself, because the controller has no reason to read or write the cluster
// settings, and must not have the role to.
type hostDirPolicy struct {
	PathPrefix string `json:"pathPrefix"`
	ReadOnly   bool   `json:"ro"`
}

// setHostDirPolicies replaces the policies of `orchard dev`, which checks no credentials, and
// checks that Orchard holds them.
func setHostDirPolicies(t *testing.T, policies []hostDirPolicy) {
	t.Helper()

	body, err := json.Marshal(map[string]any{"hostDirPolicies": policies})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodPut, orchardURL+"/v1/cluster-settings",
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("setting the host directory policies: %v", err)
	}
	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("setting the host directory policies: orchard answered %s", response.Status)
	}

	var settings struct {
		HostDirPolicies []hostDirPolicy `json:"hostDirPolicies"`
	}
	if err := decode(orchardURL+"/v1/cluster-settings", &settings); err != nil {
		t.Fatalf("reading the cluster settings: %v", err)
	}

	if len(settings.HostDirPolicies) != len(policies) {
		t.Fatalf("orchard holds the policies %+v, want %+v", settings.HostDirPolicies, policies)
	}
}
