package cgroupv2_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

func TestRunRejectsInvalidLimitsBeforeStarting(t *testing.T) {
	for _, test := range []struct {
		name   string
		config cgroupv2.Config
	}{
		{name: "negative memory limit", config: cgroupv2.Config{MemoryBytes: -1}},
		{name: "negative task limit", config: cgroupv2.Config{MaxTasks: -1}},
		{name: "missing parent cgroup", config: cgroupv2.Config{MemoryBytes: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command("true")
			if err := test.config.Run(cmd); err == nil {
				t.Fatal("Run accepted an invalid configuration")
			}
			if cmd.Process != nil {
				t.Error("Run started the command with an invalid configuration")
			}
		})
	}
}

func TestRunCleansUpAfterSetupFailure(t *testing.T) {
	// A regular directory lacks the control files created by cgroupfs.
	parent := t.TempDir()
	config := cgroupv2.Config{Parent: parent, MemoryBytes: 1}
	cmd := exec.Command("true")
	if err := config.Run(cmd); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Run returned %v, want a missing control file error", err)
	}
	if cmd.Process != nil {
		t.Error("Run started the command after cgroup setup failed")
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("Run left entries under the parent after setup failed: %v", entries)
	}
}
