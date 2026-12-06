package runner_test

import (
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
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

func TestRunForwardsCgroupSettings(t *testing.T) {
	parent := t.TempDir()
	for _, test := range []struct {
		name    string
		runner  runner.Runner
		control string
	}{
		{name: "memory limit", runner: runner.Runner{CgroupParent: parent, MemoryBytes: 1}, control: "memory.max"},
		{name: "task limit", runner: runner.Runner{CgroupParent: parent, MaxProcesses: 1}, control: "pids.max"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.runner.Run(exec.Command("true"))
			var pathErr *fs.PathError
			if !errors.As(err, &pathErr) || !errors.Is(err, fs.ErrNotExist) || filepath.Base(pathErr.Path) != test.control {
				t.Errorf("Run returned %v, want a missing %s control file", err, test.control)
			}
		})
	}
}
