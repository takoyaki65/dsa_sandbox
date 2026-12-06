package runner_test

import (
	"os/exec"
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
