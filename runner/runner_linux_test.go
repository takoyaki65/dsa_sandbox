package runner_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/runner"
)

func TestRunRejectsInvalidLimitsBeforeStarting(t *testing.T) {
	for _, test := range []struct {
		name   string
		config runner.CgroupConfig
	}{
		{
			name:   "negative memory limit",
			config: runner.CgroupConfig{MemoryBytes: -1},
		},
		{
			name:   "negative task limit",
			config: runner.CgroupConfig{MaxTasks: -1},
		},
		{
			name:   "missing parent cgroup",
			config: runner.CgroupConfig{MemoryBytes: 1},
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
		config  runner.CgroupConfig
		control string
	}{
		{
			name: "memory limit",
			config: runner.CgroupConfig{
				Parent:      parent,
				MemoryBytes: 1,
			},
			control: "memory.max",
		},
		{
			name: "task limit",
			config: runner.CgroupConfig{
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
			entries, err := os.ReadDir(parent)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("Run left entries after cgroup setup failed: %v", entries)
			}
		})
	}
}
