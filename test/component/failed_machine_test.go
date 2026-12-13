// SPDX-License-Identifier: AGPL-3.0-or-later
// SPDX-FileCopyrightText: 2026 The bk-agent-stack-orchard Authors

package component_test

import (
	"testing"
)

// T-020, the accounting of the scheduler. Orchard 0.58.0 keeps the worker of a failed machine and
// sets its scheduled condition to false, and the resources of the machine are free from then on.
// The controller must count the same way, or a failed machine that waits for deletion keeps a
// full fleet closed to a waiting job.
func TestAFailedMachineThatWaitsForDeletionFreesItsSlotForAWaitingJob(t *testing.T) {
	// The in-flight limit is above the four slots, so only the slots can close the fleet. The
	// limit counts every owned machine, failed ones too, until the Reaper deletes them.
	f := newFleetWith(t, t, quiet(t), 8)
	s := &scenario{fleet: f, t: t, checks: f.readiness(t)}

	// Two workers with two slots each: four jobs fill the fleet, and the fifth has to wait.
	var running []string

	for range 4 {
		id := s.arrive()
		s.run(3)
		s.acquire(id)
		running = append(running, string(id))
	}

	s.run(5)

	waiting := s.arrive()
	s.run(5)

	if _, exists := s.machine(waiting); exists {
		t.Fatal("the fifth job has a machine, want it to wait for a free slot")
	}

	// The delete fails, so the failed machine stays in the listing and the controller keeps seeing
	// it, with its worker and a scheduled condition that is false.
	s.orchard.deleteFails = errUnavailable

	for _, vm := range s.orchard.vms {
		if vm.Status == "running" {
			fail(vm, "the machine failed")

			break
		}
	}

	s.run(40)

	if _, exists := s.machine(waiting); !exists {
		t.Errorf("the waiting job has no machine 40 s after a machine of %v failed, "+
			"want the slot that the failure freed to be counted", running)
	}

	for name, vm := range s.orchard.vms {
		if vm.Status == "failed" && len(vm.Conditions) == 0 {
			t.Errorf("the failed machine %s has no scheduled condition", name)
		}
	}
}

// T-020, the in-flight limit. A delete that Orchard accepts takes the machine out of the count in
// the same tick, also for a machine that this process started. The launcher remembers the job of
// such a machine, and a nightly run found admission still counting the room of a machine that the
// reaper had deleted.
func TestADeletedMachineOfThisProcessFreesItsRoomInTheSameTick(t *testing.T) {
	// One machine at a time, so the failed machine holds the only place until the Reaper deletes
	// it, and the next job starts only once the count drops.
	f := newFleetWith(t, t, quiet(t), 1)
	s := &scenario{fleet: f, t: t, checks: f.readiness(t)}

	first := s.arrive()
	s.run(3)
	s.acquire(first)
	s.run(5)

	vm, exists := s.machine(first)
	if !exists || vm.Status != "running" {
		t.Fatalf("the first job has no running machine: %v", vm)
	}

	waiting := s.arrive()
	s.run(5)

	if _, exists := s.machine(waiting); exists {
		t.Fatal("the second job has a machine, want it to wait for the in-flight limit")
	}

	fail(vm, "the machine failed")

	for range 60 {
		s.run(1)

		if _, exists := s.machine(first); exists {
			continue
		}

		if _, exists := s.machine(waiting); !exists {
			t.Errorf("at %s the Reaper deleted the failed machine of %s, and the waiting job "+
				"has no machine in the same tick", s.now.Format("15:04:05"), first)
		}

		return
	}

	t.Fatal("the Reaper did not delete the failed machine in 60 s")
}
