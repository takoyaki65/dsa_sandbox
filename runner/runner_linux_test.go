package runner_test

import (
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
	"github.com/takoyaki65/dsa-sandbox/runner"
)

func TestRunRejectsInvalidLimitsBeforeStarting(t *testing.T) {
	for _, test := range []struct {
		name   string
		config cgroupv2.Config
	}{
		{
			name:   "negative memory limit",
			config: cgroupv2.Config{MemoryBytes: -1},
		},
		{
			name:   "negative task limit",
			config: cgroupv2.Config{MaxTasks: -1},
		},
		{
			name:   "missing parent cgroup",
			config: cgroupv2.Config{MemoryBytes: 1},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := runner.Runner{Cgroup: test.config}
			cmd := exec.Command("true")
			if err := r.Run(cmd); err == nil {
				t.Fatal("Run accepted an invalid configuration")
			}
			if cmd.Process != nil {
				t.Error("Run started the command with an invalid configuration")
			}
		})
	}
}

func TestRunFailsWhenControllerIsMissing(t *testing.T) {
	parent := t.TempDir()
	for _, test := range []struct {
		name    string
		config  cgroupv2.Config
		control string
	}{
		{
			name: "memory limit",
			config: cgroupv2.Config{
				Parent:      parent,
				MemoryBytes: 1,
			},
			control: "memory.max",
		},
		{
			name: "task limit",
			config: cgroupv2.Config{
				Parent:   parent,
				MaxTasks: 1,
			},
			control: "pids.max",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := runner.Runner{Cgroup: test.config}
			cmd := exec.Command("true")
			err := r.Run(cmd)
			var pathErr *fs.PathError
			if !errors.As(err, &pathErr) || !errors.Is(err, fs.ErrNotExist) ||
				filepath.Base(pathErr.Path) != test.control {
				t.Errorf("Run returned %v, want a missing %s control file", err, test.control)
			}
			if cmd.Process != nil {
				t.Error("Run started the command after cgroup setup failed")
			}
		})
	}
}
