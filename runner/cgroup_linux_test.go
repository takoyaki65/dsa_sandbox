package runner_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/runner"
)

const cgroupRoot = "/sys/fs/cgroup"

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
		t.Skip("cgroup tests require root (run sudo go test -count=1 ./...)")
	}
	controllers, err := os.ReadFile(filepath.Join(cgroupRoot, "cgroup.subtree_control"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("cgroup v2 is unavailable at /sys/fs/cgroup (try just test-docker)")
	}
	if err != nil {
		t.Fatal(err)
	}
	enabled := strings.Fields(string(controllers))
	if !slices.Contains(enabled, "memory") || !slices.Contains(enabled, "pids") {
		t.Skip("the cgroup root must enable memory and pids for its children (try just test-docker)")
	}

	t.Run("starts inside the configured cgroup", testCgroupMembershipAndLimits)
	t.Run("enforces the task limit", testCgroupTaskLimit)
	t.Run("enforces the memory limit", testCgroupMemoryLimit)
	t.Run("applies the stack limit to the command and its child", testCgroupStackLimit)
	t.Run("cleans up descendants after exit", testCgroupDescendantCleanup)
	t.Run("cleans up descendants holding the output pipe", testCgroupInheritedOutputPipe)
	t.Run("cleans up after a start failure", testCgroupStartFailure)
	t.Run("restores temporary command settings", testCgroupCommandSettings)
}

func testCgroupMembershipAndLimits(t *testing.T) {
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
	wantMembershipPrefix := "0::/" + filepath.Base(parent) + "/"
	if !strings.HasPrefix(membership, wantMembershipPrefix) {
		t.Errorf("membership = %q, want prefix %q", membership, wantMembershipPrefix)
	}
	if limits != "16777216\n1\n" {
		t.Errorf("limit settings = %q, want 16 MiB and 1 task", limits)
	}
}

func testCgroupTaskLimit(t *testing.T) {
	r := runner.Runner{CgroupParent: newCgroupParent(t), MaxProcesses: 1}
	cmd := exec.Command("xargs", "true")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = strings.NewReader("argument\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := r.Run(cmd)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || !strings.Contains(stderr.String(), "Resource temporarily unavailable") {
		t.Errorf("Run returned %v and stderr %q, want task limit to prevent starting another process", err, stderr.String())
	}
}

func testCgroupMemoryLimit(t *testing.T) {
	parent := newCgroupParent(t)
	disableCgroupSwap(t, parent)

	r := runner.Runner{CgroupParent: parent, MemoryBytes: 16 << 20}
	err := r.Run(exec.Command(os.Args[0], "allocate-memory"))
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Errorf("Run returned %v, want command killed by SIGKILL", err)
	}
}

func testCgroupStackLimit(t *testing.T) {
	parent := newCgroupParent(t)
	r := runner.Runner{CgroupParent: parent, StackBytes: 262145}
	var inherited syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_STACK, &inherited); err != nil {
		t.Fatal(err)
	}
	const readStackLimit = `
		while read -r max stack size soft hard unit; do
			if [ "$max $stack $size" = "Max stack size" ]; then
				printf '%s %s %s\n' "$soft" "$hard" "$unit"
				break
			fi
		done < /proc/self/limits
	`
	cmd := exec.Command("/bin/sh", "-ec", `
		IFS= read -r membership < /proc/self/cgroup
		printf '%s\n' "$membership"
	`+readStackLimit+`
		/bin/sh -ec "$1"
		:
	`, "sh", readStackLimit)
	var stdout strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = os.Stderr
	if err := r.Run(cmd); err != nil {
		t.Fatal(err)
	}
	membership, limits, _ := strings.Cut(stdout.String(), "\n")
	if prefix := "0::/" + filepath.Base(parent) + "/"; !strings.HasPrefix(membership, prefix) {
		t.Errorf("membership = %q, want prefix %q", membership, prefix)
	}
	stackBytes := min(uint64(r.StackBytes), inherited.Max)
	line := fmt.Sprintf("%d %d bytes\n", stackBytes, stackBytes)
	if limits != line+line {
		t.Errorf("stack limits = %q, want %q", limits, line+line)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("Run left a child cgroup behind: %s", entry.Name())
		}
	}
}

func testCgroupDescendantCleanup(t *testing.T) {
	r := runner.Runner{CgroupParent: newCgroupParent(t), MaxProcesses: 32}
	cmd := exec.Command(os.Args[0], "start-background-child")
	if err := r.Run(cmd); err != nil {
		t.Fatal(err)
	}
}

func testCgroupInheritedOutputPipe(t *testing.T) {
	r := runner.Runner{CgroupParent: newCgroupParent(t), MaxProcesses: 32}
	cmd := exec.Command(os.Args[0], "start-background-child")
	var stdout strings.Builder
	cmd.Stdout = &stdout
	err := r.Run(cmd)
	if !errors.Is(err, exec.ErrWaitDelay) || stdout.String() != "started\n" {
		t.Errorf("Run returned %v and stdout %q, want ErrWaitDelay and %q", err, stdout.String(), "started\n")
	}
}

func testCgroupStartFailure(t *testing.T) {
	r := runner.Runner{CgroupParent: newCgroupParent(t), MaxProcesses: 1}
	path := filepath.Join(t.TempDir(), "missing-command")
	err := r.Run(exec.Command(path))
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || !errors.Is(pathErr, fs.ErrNotExist) || pathErr.Path != path {
		t.Errorf("Run returned %v, want file not found for %s", err, path)
	}
}

func testCgroupCommandSettings(t *testing.T) {
	r := runner.Runner{CgroupParent: newCgroupParent(t), MaxProcesses: 1, StackBytes: 1 << 20}
	cmd := exec.Command("true")
	path, args := cmd.Path, slices.Clone(cmd.Args)
	attr := &syscall.SysProcAttr{Setpgid: true}
	cmd.SysProcAttr = attr
	if err := r.Run(cmd); err != nil {
		t.Fatal(err)
	}
	if cmd.SysProcAttr != attr || cmd.SysProcAttr.UseCgroupFD {
		t.Error("Run left cgroup settings on the command")
	}
	if cmd.WaitDelay != 0 {
		t.Errorf("WaitDelay = %s after Run, want zero", cmd.WaitDelay)
	}
	if cmd.Path != path || !slices.Equal(cmd.Args, args) {
		t.Errorf("Run left launcher settings on the command: %q %q", cmd.Path, cmd.Args)
	}
}

func newCgroupParent(t *testing.T) string {
	t.Helper()
	parent, err := os.MkdirTemp(cgroupRoot, "dsa-sandbox-test-")
	if errors.Is(err, syscall.EROFS) || errors.Is(err, fs.ErrPermission) {
		t.Skipf("cgroup v2 must be writable (try just test-docker): %v", err)
	}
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

func disableCgroupSwap(t *testing.T, parent string) {
	t.Helper()
	limit, err := os.OpenFile(filepath.Join(parent, "memory.swap.max"), os.O_WRONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer limit.Close()

	if _, err := limit.WriteString("0"); err != nil {
		t.Fatalf("disable swap for the memory test: %v", err)
	}
}
