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

func TestExec(t *testing.T) {
	// The test binary is the only initial process in Docker's cgroup.
	// Move it to a leaf so the parent can enable controllers for its children.
	if os.Getpid() != 1 {
		t.Fatal("run the test binary as PID 1 in the Docker test container")
	}
	const root = "/sys/fs/cgroup"
	if err := os.Mkdir(root+"/test", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/test/cgroup.procs", []byte("0"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/cgroup.subtree_control", []byte("+memory +pids"), 0); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name   string
		args   []string
		stdin  string
		status int
		output string
	}{
		{
			name:   "unlimited",
			args:   []string{"cat"},
			stdin:  "hello\n",
			output: "hello\n",
		},
		{
			name:   "inside cgroup",
			args:   []string{"-memory", "16777216", "-pids", "1", "cat", "/proc/self/cgroup"},
			output: "0::/exec-",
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
			cmd := exec.Command("/usr/local/bin/exec", test.args...)
			cmd.Stdin = strings.NewReader(test.stdin)
			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil {
				t.Fatal(err)
			}
			status := cmd.ProcessState.ExitCode()
			if status != test.status || !strings.Contains(string(output), test.output) {
				t.Errorf("got exit %d and output %q, want exit %d and output containing %q", status, output, test.status, test.output)
			}
			checkCleanedUp(t, root)
		})
	}

	t.Run("library with an inherited output pipe", func(t *testing.T) {
		r := runner.Runner{CgroupParent: root, MaxProcesses: 32}
		cmd := exec.Command(os.Args[0], "start-background-child")
		var output strings.Builder
		cmd.Stdout = &output
		if err := r.Run(cmd); !errors.Is(err, exec.ErrWaitDelay) || output.String() != "started\n" {
			t.Errorf("got error %v and output %q, want ErrWaitDelay and %q", err, output.String(), "started\n")
		}
		checkCleanedUp(t, root)
	})
}

func checkCleanedUp(t *testing.T, root string) {
	t.Helper()
	groups, err := filepath.Glob(root + "/exec-*")
	if err != nil || len(groups) != 0 {
		t.Errorf("cgroups remaining after command: %v (%v)", groups, err)
	}
}
