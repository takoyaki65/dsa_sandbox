package runner_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/runner"
)

func TestMain(m *testing.M) {
	if len(os.Args) != 2 {
		os.Exit(m.Run())
	}
	switch os.Args[1] {
	case "allocate-memory":
		memory := make([]byte, 32<<20)
		for offset := 0; offset < len(memory); offset += os.Getpagesize() {
			memory[offset] = 1
		}
		runtime.KeepAlive(memory)
		os.Exit(0)
	case "start-background-child":
		child := exec.Command("/bin/sleep", "10")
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

func TestRunWithCgroup(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("cgroup tests require root (run go test with sudo)")
	}

	runCase := func(t *testing.T, limits runner.Runner, cmd *exec.Cmd) error {
		t.Helper()
		limits.CgroupParent = newCgroupParent(t)
		return limits.Run(cmd)
	}

	t.Run("starts inside the configured cgroup", func(t *testing.T) {
		parent := newCgroupParent(t)
		r := runner.Runner{CgroupParent: parent, MemoryBytes: 16 << 20, MaxProcesses: 1}
		cmd := exec.Command("/bin/sh", "-ec", `
			IFS= read -r membership < /proc/self/cgroup
			group="/sys/fs/cgroup${membership#0::}"
			IFS= read -r memory < "$group/memory.max"
			IFS= read -r tasks < "$group/pids.max"
			printf '%s\n' "$membership" "$memory" "$tasks"
		`)
		var stdout strings.Builder
		cmd.Stdout = &stdout
		if err := r.Run(cmd); err != nil {
			t.Fatal(err)
		}
		membership, limits, _ := strings.Cut(stdout.String(), "\n")
		if !strings.HasPrefix(membership, "0::/"+filepath.Base(parent)+"/") || limits != "16777216\n1\n" {
			t.Errorf("stdout = %q, want child cgroup membership and limits of 16 MiB and 1 task", stdout.String())
		}
	})

	t.Run("enforces the task limit", func(t *testing.T) {
		cmd := exec.Command("xargs", "true")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		cmd.Stdin = strings.NewReader("argument\n")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		err := runCase(t, runner.Runner{MaxProcesses: 1}, cmd)
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || !strings.Contains(stderr.String(), "Resource temporarily unavailable") {
			t.Errorf("Run returned %v and stderr %q, want task limit to prevent starting another process", err, stderr.String())
		}
	})

	t.Run("enforces the memory limit", func(t *testing.T) {
		parent := newCgroupParent(t)
		// Disable swap in the test subtree so resident memory pressure triggers OOM.
		err := os.WriteFile(filepath.Join(parent, "memory.swap.max"), []byte("0"), 0)
		if err != nil {
			t.Fatal(err)
		}

		r := runner.Runner{CgroupParent: parent, MemoryBytes: 16 << 20}
		err = r.Run(exec.Command(os.Args[0], "allocate-memory"))
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Errorf("Run returned %v, want command killed by SIGKILL", err)
		}
	})

	t.Run("cleans up descendants after exit", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "start-background-child")
		if err := runCase(t, runner.Runner{MaxProcesses: 32}, cmd); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("cleans up descendants holding the output pipe", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "start-background-child")
		var stdout strings.Builder
		cmd.Stdout = &stdout
		err := runCase(t, runner.Runner{MaxProcesses: 32}, cmd)
		if !errors.Is(err, exec.ErrWaitDelay) || stdout.String() != "started\n" {
			t.Errorf("Run returned %v and stdout %q, want ErrWaitDelay and %q", err, stdout.String(), "started\n")
		}
	})

	t.Run("cleans up after a start failure", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing-command")
		cmd := exec.Command(path)
		err := runCase(t, runner.Runner{MaxProcesses: 1}, cmd)
		var pathErr *os.PathError
		if !errors.As(err, &pathErr) || !errors.Is(pathErr, fs.ErrNotExist) || pathErr.Path != path {
			t.Errorf("Run returned %v, want file not found for %s", err, path)
		}
	})

	t.Run("restores temporary command settings", func(t *testing.T) {
		cmd := exec.Command("true")
		attr := &syscall.SysProcAttr{Setpgid: true}
		cmd.SysProcAttr = attr
		if err := runCase(t, runner.Runner{MaxProcesses: 1}, cmd); err != nil {
			t.Fatal(err)
		}
		if cmd.SysProcAttr != attr || cmd.SysProcAttr.UseCgroupFD {
			t.Error("Run left cgroup settings on the command")
		}
		if cmd.WaitDelay != 0 {
			t.Errorf("WaitDelay = %s after Run, want zero", cmd.WaitDelay)
		}
	})
}

func newCgroupParent(t *testing.T) string {
	t.Helper()
	parent, err := os.MkdirTemp("/sys/fs/cgroup", "dsa-sandbox-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(parent); err != nil {
			t.Errorf("remove test cgroup: %v", err)
		}
	})
	err = os.WriteFile(filepath.Join(parent, "cgroup.subtree_control"), []byte("+memory +pids"), 0)
	if err != nil {
		t.Fatalf("enable controllers for the test cgroup (requires writable cgroup v2 with memory and pids enabled for children of /sys/fs/cgroup): %v", err)
	}
	return parent
}
