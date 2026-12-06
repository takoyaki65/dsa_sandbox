package runner_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/runner"
)

func TestRunUnlimited(t *testing.T) {
	const input = "hello\n"
	cmd := exec.Command("cat")
	cmd.Stdin = strings.NewReader(input)
	var stdout strings.Builder
	cmd.Stdout = &stdout

	if err := (runner.Runner{}).Run(cmd); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != input {
		t.Errorf("stdout = %q, want %q", stdout.String(), input)
	}
}

func TestRunRejectsInvalidLimitsBeforeStarting(t *testing.T) {
	for _, test := range []struct {
		name   string
		runner runner.Runner
	}{
		{name: "negative memory limit", runner: runner.Runner{MemoryBytes: -1}},
		{name: "negative task limit", runner: runner.Runner{MaxProcesses: -1}},
		{name: "negative stack limit", runner: runner.Runner{StackBytes: -1}},
		{name: "missing parent cgroup", runner: runner.Runner{MemoryBytes: 1}},
		{name: "missing parent cgroup for stack limit", runner: runner.Runner{StackBytes: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command("true")
			if err := test.runner.Run(cmd); err == nil {
				t.Fatal("Run accepted an invalid configuration")
			}
			if cmd.Process != nil {
				t.Error("Run started the command with an invalid configuration")
			}
		})
	}
}
