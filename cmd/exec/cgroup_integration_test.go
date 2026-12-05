//go:build cgroup_integration

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/runner"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "start-background-child" {
		child := exec.Command("/bin/sleep", "60")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, "started")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestExecCgroup(t *testing.T) {
	parent := setupCgroupParent(t)
	testCLIWithCgroup(t, parent)

	t.Run("library with an inherited output pipe", func(t *testing.T) {
		t.Cleanup(func() { checkCleanedUp(t, parent) })
		r := runner.Runner{CgroupParent: parent, MaxProcesses: 32}
		cmd := exec.Command(os.Args[0], "start-background-child")
		var output strings.Builder
		cmd.Stdout = &output
		if err := r.Run(cmd); !errors.Is(err, exec.ErrWaitDelay) || output.String() != "started\n" {
			t.Errorf("got error %v and output %q, want ErrWaitDelay and %q", err, output.String(), "started\n")
		}
	})
}

func testCLIWithCgroup(t *testing.T, parent string) {
	t.Helper()
	for _, test := range []struct {
		name   string
		args   []string
		stdin  string
		status int
		output string
	}{
		{
			name:   "inside cgroup",
			args:   []string{"-memory", "16777216", "-pids", "1", "cat", "/proc/self/cgroup"},
			output: "0::/" + filepath.Base(parent) + "/",
		},
		{
			name:   "task limit",
			args:   []string{"-pids", "1", "xargs", "true"},
			stdin:  "argument\n",
			status: 126,
			output: "Resource temporarily unavailable",
		},
		{
			name:   "memory limit",
			args:   []string{"-memory", "16777216", "sort", "/dev/zero"},
			status: 137,
		},
		{
			name:   "leftover child",
			args:   []string{"-pids", "32", os.Args[0], "start-background-child"},
			output: "started\n",
		},
		{
			name:   "start failure",
			args:   []string{"-pids", "1", "/missing-command"},
			status: 1,
			output: "no such file or directory",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(func() { checkCleanedUp(t, parent) })
			args := append([]string{"-cgroup", parent}, test.args...)
			cmd := exec.Command("/usr/local/bin/exec", args...)
			cmd.Stdin = strings.NewReader(test.stdin)
			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil {
				t.Fatal(err)
			}
			status := cmd.ProcessState.ExitCode()
			if status != test.status || !strings.Contains(string(output), test.output) {
				t.Errorf("got exit %d and output %q, want exit %d and output containing %q", status, output, test.status, test.output)
			}
		})
	}
}

func setupCgroupParent(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat("/.dockerenv"); err != nil || os.Getpid() != 1 {
		t.Fatal("run the test binary as PID 1 in Docker with just test-docker")
	}

	const root = "/sys/fs/cgroup"
	// Move PID 1 to a leaf so the root can enable controllers for its children.
	if err := os.Mkdir(root+"/test", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/test/cgroup.procs", []byte("0"), 0); err != nil {
		t.Fatal(err)
	}
	const parent = root + "/commands"
	if err := os.Mkdir(parent, 0755); err != nil {
		t.Fatal(err)
	}
	for _, group := range []string{root, parent} {
		if err := os.WriteFile(group+"/cgroup.subtree_control", []byte("+memory +pids"), 0); err != nil {
			t.Fatal(err)
		}
	}
	return parent
}

func checkCleanedUp(t *testing.T, parent string) {
	t.Helper()
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("cgroup remaining after command: %s", filepath.Join(parent, entry.Name()))
		}
	}
}
