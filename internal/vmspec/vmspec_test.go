// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package vmspec_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/job"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/orchard"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/profile"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/secret"
	"github.com/joshwrightcodes/bk-agent-stack-orchard/internal/vmspec"
)

const jobUUID = job.ID("018f3b2c-1c4a-7e5b-9a3d-2f1e4c5b6a7d")

func request() vmspec.Request {
	return vmspec.Request{
		ControllerID: "macos-prod",
		Queue:        "macos",
		JobID:        jobUUID,
		JobToken:     secret.String("bkjat_job_token"),
		Profile: profile.Profile{
			Name:             "xcode-27",
			Match:            map[string]string{"xcode": "27"},
			Image:            "ghcr.io/acme/macos-golden-gate-xcode@sha256:abc",
			CPU:              8,
			MemoryMiB:        28672,
			DiskSizeGB:       150,
			WorkerLabels:     map[string]string{"pool": "general"},
			SoftnetAllow:     []string{"10.20.30.40/32"},
			StartupTransport: profile.TransportGuestAgent,
		},
	}
}

func build(t *testing.T, r vmspec.Request) orchard.VM {
	t.Helper()

	vm, err := vmspec.Build(r)
	if err != nil {
		t.Fatalf("Build() = %v, want no error", err)
	}

	return vm
}

func TestBuildNamesTheVMAfterTheControllerAndTheJob(t *testing.T) {
	vm := build(t, request())

	want := "bk-macos-prod-" + jobUUID.String()
	if vm.Name != want {
		t.Errorf("Name = %q, want %q", vm.Name, want)
	}
	if len(vm.Name) > 63 {
		t.Errorf("Name is %d characters, Orchard recommends 63 or fewer", len(vm.Name))
	}
}

// Orchard recommends names of 63 characters or fewer. The identifier and the job UUID together
// must respect that, and a longer name is a defect of the configuration, not of the job.
func TestBuildRejectsANameThatIsTooLong(t *testing.T) {
	r := request()
	r.ControllerID = strings.Repeat("a", 30)

	if _, err := vmspec.Build(r); err == nil {
		t.Error("Build() with a long controller identifier = nil, want an error")
	}
}

func TestBuildRejectsAnEmptyJobOrController(t *testing.T) {
	for name, change := range map[string]func(*vmspec.Request){
		"no job identifier": func(r *vmspec.Request) { r.JobID = "" },
		"no controller ID":  func(r *vmspec.Request) { r.ControllerID = "" },
		"no queue":          func(r *vmspec.Request) { r.Queue = "" },
		"no job token":      func(r *vmspec.Request) { r.JobToken = "" },
	} {
		r := request()
		change(&r)

		if _, err := vmspec.Build(r); err == nil {
			t.Errorf("Build() with %s = nil, want an error", name)
		}
	}
}

func TestBuildCopiesTheSizeAndTheImageOfTheProfile(t *testing.T) {
	vm := build(t, request())

	if vm.Image != "ghcr.io/acme/macos-golden-gate-xcode@sha256:abc" {
		t.Errorf("Image = %q", vm.Image)
	}
	if vm.CPU != 8 || vm.Memory != 28672 || vm.DiskSize != 150 {
		t.Errorf("size = cpu %d, memory %d, disk %d", vm.CPU, vm.Memory, vm.DiskSize)
	}
	if vm.OS != "darwin" || vm.ImagePullPolicy != "IfNotPresent" {
		t.Errorf("os = %q, imagePullPolicy = %q", vm.OS, vm.ImagePullPolicy)
	}
}

// Orchard bin-packs a worker only when a virtual machine asks for resources, and Apple permits
// two machines on one host.
func TestBuildAsksForTheResourcesThatTheSchedulerCounts(t *testing.T) {
	vm := build(t, request())

	want := map[string]uint64{
		"org.cirruslabs.tart-vms":      1,
		"org.cirruslabs.logical-cores": 8,
		"org.cirruslabs.memory-mib":    28672,
	}

	for key, value := range want {
		if vm.Resources[key] != value {
			t.Errorf("Resources[%q] = %d, want %d", key, vm.Resources[key], value)
		}
	}
	if len(vm.Resources) != len(want) {
		t.Errorf("Resources = %v, want only the three that the scheduler counts", vm.Resources)
	}
}

// Labels are placement constraints. A label that is not a worker constraint would stop Orchard
// from placing the machine.
func TestBuildLabelsTheVMWithTheWorkerConstraintsOnly(t *testing.T) {
	vm := build(t, request())

	if len(vm.Labels) != 1 || vm.Labels["pool"] != "general" {
		t.Errorf("Labels = %v, want only the worker labels of the profile", vm.Labels)
	}
}

// These four properties are the isolation of an untrusted build. A specification that loses one
// of them puts a build next to the host, another build, or a second job.
func TestBuildIsolatesTheVM(t *testing.T) {
	vm := build(t, request())

	if !vm.NetSoftnet {
		t.Error("NetSoftnet = false, want true, because a build must not reach the host")
	}
	if vm.RestartPolicy != "Never" {
		t.Errorf("RestartPolicy = %q, want Never, because a VM serves one job", vm.RestartPolicy)
	}
	if len(vm.HostDirs) != 0 {
		t.Errorf("HostDirs = %v, want none", vm.HostDirs)
	}
	if !vm.Headless || !vm.RandomSerial {
		t.Errorf("Headless = %v, RandomSerial = %v, want both true", vm.Headless, vm.RandomSerial)
	}
	if len(vm.NetSoftnetAllow) != 1 || vm.NetSoftnetAllow[0] != "10.20.30.40/32" {
		t.Errorf("NetSoftnetAllow = %v, want the allowlist of the profile", vm.NetSoftnetAllow)
	}
}

func TestBuildGivesTheVMOnlyTheTokenOfItsOwnJob(t *testing.T) {
	vm := build(t, request())

	env := vm.StartupScript.Env
	if env["BUILDKITE_AGENT_TOKEN"] != "bkjat_job_token" {
		t.Errorf("BUILDKITE_AGENT_TOKEN = %q, want the job acquisition token", env["BUILDKITE_AGENT_TOKEN"])
	}
	if env["BUILDKITE_AGENT_ACQUIRE_JOB"] != jobUUID.String() {
		t.Errorf("BUILDKITE_AGENT_ACQUIRE_JOB = %q, want the job UUID", env["BUILDKITE_AGENT_ACQUIRE_JOB"])
	}

	want := []string{
		"BUILDKITE_AGENT_TOKEN", "BUILDKITE_AGENT_ACQUIRE_JOB", "BUILDKITE_AGENT_NAME",
		"BUILDKITE_AGENT_TAGS", "BKASO_AGENT_URL", "BKASO_AGENT_SHA256",
	}
	if len(env) != len(want) {
		t.Errorf("env = %v, want only %v", env, want)
	}
	for _, key := range want {
		if env[key] == "" {
			t.Errorf("env[%q] is empty", key)
		}
	}
}

// The cluster agent token opens every self-hosted queue of the cluster, and the Orchard token
// controls the fleet. Neither may reach a machine that runs an untrusted build.
func TestBuildNeverCarriesAFleetCredential(t *testing.T) {
	r := request()
	vm := build(t, r)

	encoded, err := json.Marshal(vm) //nolint:gosec // G117: this test marshals on purpose, to
	// prove that the specification carries no fleet credential. The wire format must carry the
	// job token and, for the ssh transport, the image password.
	if err != nil {
		t.Fatalf("json.Marshal() = %v", err)
	}

	for _, secret := range []string{"bkct_", "orchard_token", "admin"} {
		if strings.Contains(string(encoded), secret) {
			t.Errorf("the specification contains %q: %s", secret, encoded)
		}
	}
}

func TestBuildUsesTheGuestAgentTransportWithoutCredentials(t *testing.T) {
	vm := build(t, request())

	if vm.StartupScript.Transport != "tart-guest-agent" {
		t.Errorf("Transport = %q, want the guest agent", vm.StartupScript.Transport)
	}
	if vm.Username != "" || vm.Password != "" {
		t.Errorf("Username = %q, Password = %q, want neither with the guest agent",
			vm.Username, vm.Password)
	}
}

func TestBuildUsesTheImageCredentialsWithTheSSHTransport(t *testing.T) {
	r := request()
	r.Profile.StartupTransport = profile.TransportSSH
	r.Profile.VMCredentials = &profile.Credentials{UsernameEnv: "VM_USER", PasswordEnv: "VM_PASSWORD"}
	r.ImageCredentials = &vmspec.Credentials{Username: "image-admin", Password: secret.String("image-password")}

	vm := build(t, r)

	if vm.StartupScript.Transport != "ssh" {
		t.Errorf("Transport = %q, want ssh", vm.StartupScript.Transport)
	}
	if vm.Username != "image-admin" || vm.Password != "image-password" {
		t.Errorf("Username = %q, Password = %q, want the image credentials", vm.Username, vm.Password)
	}
}

// Orchard uses admin/admin when a specification names no credentials, so the SSH transport
// without them would start a machine that anybody on the host network can enter.
func TestBuildRejectsTheSSHTransportWithoutCredentials(t *testing.T) {
	r := request()
	r.Profile.StartupTransport = profile.TransportSSH
	r.Profile.VMCredentials = &profile.Credentials{UsernameEnv: "VM_USER", PasswordEnv: "VM_PASSWORD"}

	if _, err := vmspec.Build(r); err == nil {
		t.Error("Build() with ssh and no credentials = nil, want an error")
	}
}

func TestBuildAddsTheAgentTelemetryOnlyWhenTheProfileAsksForIt(t *testing.T) {
	r := request()
	r.Profile.OTel = profile.OTel{Enabled: true, Endpoint: "https://otel.example:4318"}
	r.TraceParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	r.OTelHeaders = secret.String("authorization=Bearer token")

	vm := build(t, r)
	env := vm.StartupScript.Env

	if env["BUILDKITE_OPENTELEMETRY_TRACING"] != "true" {
		t.Error("the agent telemetry is off, want it on when the profile enables it")
	}
	if env["OTEL_EXPORTER_OTLP_ENDPOINT"] != "https://otel.example:4318" {
		t.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT = %q", env["OTEL_EXPORTER_OTLP_ENDPOINT"])
	}
	if env["TRACEPARENT"] != r.TraceParent {
		t.Errorf("TRACEPARENT = %q, want the parent of the job trace", env["TRACEPARENT"])
	}

	if env := build(t, request()).StartupScript.Env; env["BUILDKITE_OPENTELEMETRY_TRACING"] != "" {
		t.Error("the agent telemetry is on by default, want it off")
	}
}

func TestBuildStartsTheAgentForOneJob(t *testing.T) {
	ends := map[profile.AgentSource]string{
		profile.AgentDownload: "\nexec \"$agent_dir/buildkite-agent\" start\n",
		profile.AgentImage:    "\nexec buildkite-agent start\n",
	}

	for source, end := range ends {
		r := request()
		r.Profile.Agent = profile.Agent{Source: source}
		vm := build(t, r)

		// The script is the same for every machine of a source, and it ends in the agent, so the
		// exit status of the agent is that of the script.
		other := r
		other.JobID = job.ID("018f3b2c-1c4a-7e5b-9a3d-000000000000")
		other.Tags = map[string]string{"xcode": "27"}
		other.Profile.Agent = profile.Agent{
			Source: source, URL: "https://mirror.example.com/a.tar.gz",
			SHA256: strings.Repeat("ab", 32),
		}
		if got, want := vm.StartupScript.ScriptContent, build(t, other).StartupScript.ScriptContent; got != want {
			t.Errorf("%s: the script = %q, want the same script for every machine %q", source, got, want)
		}
		if !strings.HasSuffix(vm.StartupScript.ScriptContent, end) {
			t.Errorf("%s: the script = %q, want it to end in %q", source, vm.StartupScript.ScriptContent, end)
		}

		// The token, the job, and the archive never appear in the script, because the environment
		// carries them.
		script := vm.StartupScript.ScriptContent
		for _, value := range []string{jobUUID.String(), "bkjat_", "https://", profile.DefaultAgent.SHA256} {
			if strings.Contains(script, value) {
				t.Errorf("%s: the script carries %q, which belongs in the environment: %q", source, value, script)
			}
		}
	}
}

// A profile that the configuration did not resolve downloads the default agent.
func TestBuildDownloadsThePinnedAgentByDefault(t *testing.T) {
	env := build(t, request()).StartupScript.Env

	if env["BKASO_AGENT_URL"] != profile.DefaultAgent.URL || env["BKASO_AGENT_SHA256"] != profile.DefaultAgent.SHA256 {
		t.Errorf("env = %v, want the URL and the SHA-256 of the default agent", env)
	}
}

func TestBuildDownloadsTheAgentOfTheProfile(t *testing.T) {
	r := request()
	r.Profile.Agent = profile.Agent{
		Source: profile.AgentDownload, URL: "https://mirror.example.com/a.tar.gz",
		SHA256: strings.Repeat("ab", 32),
	}
	env := build(t, r).StartupScript.Env

	if env["BKASO_AGENT_URL"] != r.Profile.Agent.URL || env["BKASO_AGENT_SHA256"] != r.Profile.Agent.SHA256 {
		t.Errorf("env = %v, want the URL and the SHA-256 of the profile", env)
	}
}

func TestBuildGivesTheAgentOfTheImageNoDownload(t *testing.T) {
	r := request()
	r.Profile.Agent = profile.Agent{
		Source: profile.AgentImage, URL: profile.DefaultAgent.URL,
		SHA256: profile.DefaultAgent.SHA256,
	}
	env := build(t, r).StartupScript.Env

	if _, ok := env["BKASO_AGENT_URL"]; ok {
		t.Errorf("env = %v, want no BKASO_AGENT_URL for the agent of the image", env)
	}
	if _, ok := env["BKASO_AGENT_SHA256"]; ok {
		t.Errorf("env = %v, want no BKASO_AGENT_SHA256 for the agent of the image", env)
	}
}

func TestBuildRefusesAnAgentThatCannotStart(t *testing.T) {
	for name, agent := range map[string]profile.Agent{
		"an unknown source": {Source: "brew"},
		"a URL without TLS": {
			Source: profile.AgentDownload, URL: "http://mirror.example.com/a.tar.gz",
			SHA256: strings.Repeat("ab", 32),
		},
		"a URL without its SHA-256": {Source: profile.AgentDownload, URL: "https://mirror.example.com/a.tar.gz"},
	} {
		r := request()
		r.Profile.Agent = agent

		if _, err := vmspec.Build(r); err == nil {
			t.Errorf("Build() with %s = nil, want an error", name)
		}
	}
}

// The agent reads its tags from BUILDKITE_AGENT_TAGS. The three fixed tags come first, then the
// literal tags of the job in the order of their keys, so that two machines of one job read alike.
func TestTheAgentTagsCarryTheJobsLiteralTags(t *testing.T) {
	r := request()
	r.Tags = map[string]string{"xcode": "27", "size": "large", "gpu": "yes"}

	vm := build(t, r)

	want := "queue=macos,agent-stack=orchard,profile=xcode-27,gpu=yes,size=large,xcode=27"
	if got := vm.StartupScript.Env["BUILDKITE_AGENT_TAGS"]; got != want {
		t.Errorf("BUILDKITE_AGENT_TAGS = %q, want %q", got, want)
	}

	if script := vm.StartupScript.ScriptContent; strings.Contains(script, "xcode") ||
		strings.Contains(script, "--tags") {
		t.Errorf("the script carries tag text: %q", script)
	}
}

func TestTheAgentTagsOfAJobWithNoLiteralTagsAreTheFixedTags(t *testing.T) {
	vm := build(t, request())

	want := "queue=macos,agent-stack=orchard,profile=xcode-27"
	if got := vm.StartupScript.Env["BUILDKITE_AGENT_TAGS"]; got != want {
		t.Errorf("BUILDKITE_AGENT_TAGS = %q, want %q", got, want)
	}
}

// A comma would split a tag in two, and the other characters would break text that carries the
// list. The matcher refuses them, and the specification does not trust the matcher alone.
func TestBuildRefusesATagThatWouldBreakTheAgentTagList(t *testing.T) {
	for name, tags := range map[string]map[string]string{
		"a comma in a value": {"xcode": "27,gpu=yes"},
		"a comma in a key":   {"xcode,gpu": "27"},
		"a newline":          {"xcode": "27\nx"},
		"a double quote":     {"xcode": `"27"`},
		"a single quote":     {"xcode": "'27'"},
		"an empty value":     {"xcode": ""},
		"an empty key":       {"": "27"},
		"a carriage return":  {"xc\rode": "27"},
	} {
		r := request()
		r.Tags = tags

		if _, err := vmspec.Build(r); err == nil {
			t.Errorf("Build() with %s = nil, want an error", name)
		}
	}
}

func TestOwnedJobReadsTheJobOfAVMThatThisControllerCreated(t *testing.T) {
	name := "bk-macos-prod-" + jobUUID.String()

	got, ok := vmspec.OwnedJob(name, "macos-prod")
	if !ok || got != jobUUID {
		t.Errorf("OwnedJob(%q) = %q, %v, want %q, true", name, got, ok, jobUUID)
	}
}

func TestOwnedJobIgnoresAVMOfAnotherOwner(t *testing.T) {
	for _, name := range []string{
		"bk-macos-dev-" + jobUUID.String(), // another controller
		"some-other-vm",                    // another tool
		"bk-macos-prod-",                   // no job
		"bk-macos-prod-not-a-uuid",         // a name that carries no job UUID
	} {
		if job, ok := vmspec.OwnedJob(name, "macos-prod"); ok {
			t.Errorf("OwnedJob(%q) = %q, true, want false", name, job)
		}
	}
}

// A name with the prefix of this controller that does not end in a job UUID carries no job, and
// nothing else removes the machine, so it is an orphan. A UUID with text after it, with text
// before it and no dash, or in upper case is not a job UUID.
func TestIsOrphanCatchesANameWithThePrefixAndNoJob(t *testing.T) {
	for _, name := range []string{
		"bk-macos-",
		"bk-macos-not-a-uuid",
		"bk-macos-" + jobUUID.String() + "-extra",
		"bk-macos-x" + jobUUID.String(),
		"bk-macos-" + strings.ToUpper(jobUUID.String()),
	} {
		if !vmspec.IsOrphan(name, "macos") {
			t.Errorf("IsOrphan(%q) = false, want true", name)
		}
	}
}

// A name that ends in a job UUID is the machine of the controller that wrote the text between
// bk- and the UUID. When that text is not this controller, the machine is not an orphan of this
// one, whatever the text looks like.
func TestIsOrphanLeavesTheMachineOfAnotherControllerAlone(t *testing.T) {
	for _, other := range []string{"macos-prod", "macos-1a2b3c4d", "macos-1a2b3c4d-5e6f", "macos-a-b-c-d-e"} {
		name := vmspec.Name(other, jobUUID)

		if vmspec.IsOrphan(name, "macos") {
			t.Errorf("IsOrphan(%q, macos) = true, want false: the machine belongs to %q", name, other)
		}

		if _, owned := vmspec.OwnedJob(name, "macos"); owned {
			t.Errorf("OwnedJob(%q, macos) claimed the machine of %q", name, other)
		}
	}
}

// A machine that this controller owns has a job, and a name without the prefix belongs to another
// tool. Neither is an orphan.
func TestIsOrphanIsFalseForAnOwnedMachineAndAForeignName(t *testing.T) {
	for _, name := range []string{vmspec.Name("macos", jobUUID), "some-other-vm", "macos-1"} {
		if vmspec.IsOrphan(name, "macos") {
			t.Errorf("IsOrphan(%q, macos) = true, want false", name)
		}
	}
}

// A specification carries the token of its job and, with the ssh transport, the password of the
// image. A log line must carry neither.
func TestVMDoesNotPrintItsSecrets(t *testing.T) {
	r := request()
	r.Profile.StartupTransport = profile.TransportSSH
	r.Profile.VMCredentials = &profile.Credentials{UsernameEnv: "VM_USER", PasswordEnv: "VM_PASSWORD"}
	r.ImageCredentials = &vmspec.Credentials{Username: "image-admin", Password: secret.String("image-password")}

	vm := build(t, r)

	printed := []string{
		fmt.Sprintf("%v", vm),
		fmt.Sprintf("%+v", vm),
		fmt.Sprintf("%#v", vm),
		vm.String(),
	}

	var buffer bytes.Buffer
	slog.New(slog.NewJSONHandler(&buffer, nil)).Info("created", "vm", vm)
	printed = append(printed, buffer.String())

	for _, line := range printed {
		for _, secret := range []string{"bkjat_job_token", "image-password"} {
			if strings.Contains(line, secret) {
				t.Errorf("a secret reached the output: %s", line)
			}
		}
	}
}

// The tags of the agent name the profile of the machine, so a process that did not start the
// machine, such as the process after a restart, can read the profile back from Orchard.
func TestTheProfileOfAMachineReadsBackFromItsTags(t *testing.T) {
	t.Parallel()

	r := request()
	r.Tags = map[string]string{"os": "tahoe", "xcode": "27"}

	spec, err := vmspec.Build(r)
	if err != nil {
		t.Fatalf("Build() = %v, want a specification", err)
	}

	if got := vmspec.ProfileOf(spec); got != r.Profile.Name {
		t.Errorf("ProfileOf() = %q, want %q", got, r.Profile.Name)
	}

	for name, vm := range map[string]orchard.VM{
		"no startup script": {Name: spec.Name},
		"no tags":           {StartupScript: &orchard.Script{Env: map[string]string{}}},
		"no profile tag": {StartupScript: &orchard.Script{Env: map[string]string{
			"BUILDKITE_AGENT_TAGS": "queue=macos,agent-stack=orchard",
		}}},
	} {
		if got := vmspec.ProfileOf(vm); got != "" {
			t.Errorf("ProfileOf() of a machine with %s = %q, want empty text", name, got)
		}
	}
}

func TestBuildMountsEveryHostDirReadOnly(t *testing.T) {
	r := request()
	r.Profile.HostDirs = []profile.HostDir{{Name: "ssh", Path: "/opt/bkaso/ssh"}}

	var dirs []map[string]any
	if err := json.Unmarshal(build(t, r).HostDirs, &dirs); err != nil {
		t.Fatalf("HostDirs is not a JSON list: %v", err)
	}

	want := map[string]any{"name": "ssh", "path": "/opt/bkaso/ssh", "ro": true}
	if len(dirs) != 1 || fmt.Sprint(dirs[0]) != fmt.Sprint(want) {
		t.Errorf("HostDirs = %v, want [%v]", dirs, want)
	}
}

func TestBuildCopiesTheSSHFilesOfTheMountOnlyWhenTheCheckoutAsks(t *testing.T) {
	r := request()
	r.Profile.HostDirs = []profile.HostDir{{Name: "ssh", Path: "/opt/bkaso/ssh"}}

	plain := build(t, r).StartupScript
	if strings.Contains(plain.ScriptContent, "BUILDKITE_NO_SSH_KEYSCAN") || plain.Env["BKASO_SSH_MOUNT"] != "" {
		t.Error("a profile without checkout.sshFrom copies SSH files, want none")
	}

	r.Profile.Checkout = profile.Checkout{SSHFrom: "ssh"}
	spec := build(t, r).StartupScript

	if got := spec.Env["BKASO_SSH_MOUNT"]; got != "/Volumes/My Shared Files/ssh" {
		t.Errorf("BKASO_SSH_MOUNT = %q, want the guest path of the mount", got)
	}
	copyAt := strings.Index(spec.ScriptContent, "export BUILDKITE_NO_SSH_KEYSCAN=true")
	agentAt := strings.Index(spec.ScriptContent, "buildkite-agent\" start")
	if copyAt < 0 || agentAt < 0 || copyAt > agentAt {
		t.Error("the script does not turn off ssh-keyscan before the agent starts")
	}
}
