# Architecture decision records

This directory contains the architecture decision records (ADRs) of `bk-agent-stack-orchard`.

## Format

Each ADR records one decision, and its title states the decision. The structure follows the GIG
Cymru NHS Wales decision record template (summary, drivers, options, analysis, recommendation,
consequences, confirmation). The comparison table follows the Gareth Morgan template. The front
matter follows MADR 4.

Each ADR has these sections:

1. **Summary.** The problem, the decision, and the main cost, in a few sentences.
2. **Context.** The situation and the forces, as connected prose.
3. **Goals and non-goals.** Named goals that the options have to meet, and topics outside the
   decision.
4. **Options considered.** One paragraph for each option, and one table that compares the options
   against the goals.
5. **Decision.** The chosen option and the reason for it.
6. **Consequences.** The good and the bad results of the decision.
7. **Confirmation.** The checks that show that the implementation follows the decision.

## Writing rules

* ADRs follow the [writing guide](../writing-guide.md), in the third person.
* An ADR references only earlier ADRs. The status fields `superseded by` are the only exception.
* Facts that can change, such as versions, prices, and vendor terms, have a date.
* An ADR records the reasons for a decision. The target design
  (`docs/architecture/target-design.md`) contains the detailed design.
* Identifiers such as `PR-005` refer to the [product requirements](../product/requirements.md).
  Identifiers such as `QA-01` and `SC-02` refer to the
  [system design baseline](../architecture/system-design-baseline.md).

## File names

A file name is a four-digit sequence number and a present-tense imperative phrase, in lowercase
with dashes. Example: `0001-provision-macos-job-vms-with-a-custom-stack-controller.md`. The title
of the ADR uses the same number, for example `ADR-0001`.

## Conventions

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT",
"RECOMMENDED", "NOT RECOMMENDED", "MAY", and "OPTIONAL" in these documents are to be
interpreted as described in BCP 14 [RFC 2119] [RFC 8174] when, and only when, they appear in
all capitals, as shown here.

ADRs use these key words only for hard constraints that the decision sets.

## Lifecycle

The `status` field has one of these values:

* `proposed`: the ADR is in review.
* `accepted`: the decision-maker approved the ADR.
* `rejected`: the decision-maker did not approve the ADR.
* `deprecated`: the decision no longer applies, and no new decision replaces it.
* `superseded by ADR-NNNN`: a newer ADR replaces this decision.

The content of an accepted ADR does not change, except for an Errata note or an editorial change.
To replace a decision:

1. Create a new ADR with the new decision. Add `supersedes: ADR-NNNN` to its front matter.
2. Change the status of the old ADR to `superseded by ADR-NNNN`.

A dated "Errata" section at the end of an accepted ADR can correct a fact that changed later, such
as a version, a date, or a name. Each note in it states its date, the old fact, and the new fact.
An errata note cannot change the decision, or the meaning of an option or a consequence. It can
correct a fact inside them. A change of the decision, or of a meaning, needs a new ADR.

An editorial change keeps the decision, and the meaning of each option and consequence. Before
release 1.0, an editorial change can make the text of an accepted ADR follow the
[writing guide](../writing-guide.md), and it can link an identifier to its definition. From release
1.0, an editorial change can only add or correct such a link. The reviewer of the pull request
checks that the meaning stays the same.

## Index

The status column gives the state of each decision, and the front matter of each ADR gives its
date. Only an Errata note or an editorial change edits an accepted ADR: a new ADR supersedes it.
A row with the status `reserved` holds a number that no ADR has yet, so that a new ADR does not
take it.

| ADR | Decision | Status |
|---|---|---|
| [ADR-0001](0001-provision-macos-job-vms-with-a-custom-stack-controller.md) | Provision macOS job VMs with a custom Buildkite stack controller | accepted |
| [ADR-0002](0002-check-capacity-before-reserving-jobs.md) | Check free capacity before the controller reserves a job | accepted |
| [ADR-0003](0003-start-job-vms-on-demand.md) | Start job VMs on demand, without a pool of idle VMs | accepted |
| [ADR-0004](0004-treat-all-builds-as-untrusted.md) | Treat all builds as untrusted and isolate each job VM | accepted ([ADR-0021](0021-mount-operator-files-read-only-in-job-vms.md) and [ADR-0022](0022-authenticate-the-checkout-with-files-of-a-read-only-mount.md) replace the host directory rule and the rule on long-lived credentials) |
| [ADR-0005](0005-run-and-schedule-vms-with-tart-and-orchard.md) | Run and schedule the job VMs with Tart and Orchard | accepted |
| [ADR-0006](0006-route-jobs-to-vm-profiles-by-agent-tags.md) | Route jobs to VM profiles by their agent tags | accepted ([ADR-0016](0016-skip-a-job-that-matches-no-profile.md) replaces the "fails immediately" sentence) |
| [ADR-0007](0007-use-a-dedicated-queue-for-the-macos-fleet.md) | Use a dedicated queue for the macOS fleet | accepted ([ADR-0016](0016-skip-a-job-that-matches-no-profile.md) replaces the rule that only VMs of this fleet serve the queue) |
| [ADR-0008](0008-use-a-dedicated-cluster-agent-token.md) | Use a dedicated cluster agent token with an expiry and an IP allowlist | accepted |
| [ADR-0009](0009-run-startup-scripts-over-the-tart-guest-agent.md) | Run VM startup scripts over the Tart guest agent | accepted |
| [ADR-0010](0010-call-the-orchard-api-with-a-client-of-this-project.md) | Call the Orchard API with a client of this project | accepted ([ADR-0015](0015-generate-only-the-orchard-fields-the-controller-uses.md) replaces the sentence that forbids generating from an Orchard file) |
| [ADR-0011](0011-generate-the-orchard-wire-types.md) | Generate the Orchard wire types from the pinned version | superseded by [ADR-0015](0015-generate-only-the-orchard-fields-the-controller-uses.md) |
| [ADR-0012](0012-build-the-job-vm-images-from-a-vanilla-macos-image.md) | Build the job VM images from a vanilla macOS image | accepted ([ADR-0020](0020-leave-the-job-vm-images-to-the-operator.md) replaces the parts that assume that the project builds the images of the fleet) |
| [ADR-0013](0013-sign-releases-with-keyless-cosign-signatures.md) | Sign releases with keyless cosign signatures | accepted |
| [ADR-0014](0014-calculate-releases-with-release-please.md) | Calculate releases with release-please | accepted |
| [ADR-0015](0015-generate-only-the-orchard-fields-the-controller-uses.md) | Generate only the Orchard fields that the controller uses | accepted |
| [ADR-0016](0016-skip-a-job-that-matches-no-profile.md) | Skip a job that matches no profile | accepted |
| [ADR-0017](0017-download-the-agent-when-the-vm-starts.md) | Download the agent when the VM starts | accepted |
| 0018 | Reserved. The number stays free for a later decision, and no ADR has it. | reserved |
| [ADR-0019](0019-sweep-the-queue-behind-a-long-head.md) | Sweep the queue behind a long head | accepted |
| [ADR-0020](0020-leave-the-job-vm-images-to-the-operator.md) | Leave the job VM images to the operator | accepted |
| [ADR-0021](0021-mount-operator-files-read-only-in-job-vms.md) | Mount operator files read-only in job VMs | accepted |
| [ADR-0022](0022-authenticate-the-checkout-with-files-of-a-read-only-mount.md) | Authenticate the checkout with files of a read-only mount | accepted |
