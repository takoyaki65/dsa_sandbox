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

const (
	cgroupRoot        = "/sys/fs/cgroup"
	cgroupParentEnv   = "DSA_TEST_CGROUP_PARENT"
	cgroupRequiredEnv = "DSA_REQUIRE_CGROUP_TESTS"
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
	root, configured := os.LookupEnv(cgroupParentEnv)
	if !configured {
		root = cgroupRoot
	}
	root = filepath.Clean(root)
	relative, err := filepath.Rel(cgroupRoot, root)
	if err != nil || !filepath.IsLocal(relative) {
		t.Fatalf(
			"%s must be an absolute path at or below %s, got %q",
			cgroupParentEnv,
			cgroupRoot,
			root,
		)
	}
	controllers, err := os.ReadFile(filepath.Join(root, "cgroup.subtree_control"))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		cgroupUnavailable(t, "read enabled controllers: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	enabled := strings.Fields(string(controllers))
	if !slices.Contains(enabled, "memory") || !slices.Contains(enabled, "pids") {
		cgroupUnavailable(t, "%s must enable memory and pids for its children", root)
	}
	parent, err := newCgroupParent(t, root, "+memory +pids")
	if errors.Is(err, syscall.EROFS) || errors.Is(err, fs.ErrPermission) {
		cgroupUnavailable(t, "%v", err)
	}
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name string
		run  func(*testing.T, string)
	}{
		{
			name: "starts inside the configured cgroup",
			run:  testCgroupMembership,
		},
		{
			name: "enforces the task limit",
			run:  testCgroupTaskLimit,
		},
		{
			name: "enforces the memory limit",
			run:  testCgroupMemoryLimit,
		},
		{
			name: "cleans up descendants after exit",
			run:  testCgroupDescendantCleanup,
		},
		{
			name: "cleans up descendants holding the output pipe",
			run:  testCgroupInheritedOutputPipe,
		},
		{
			name: "cleans up after a start failure",
			run:  testCgroupStartFailure,
		},
		{
			name: "restores temporary command settings",
			run:  testCgroupCommandSettings,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			testParent, err := newCgroupParent(t, parent, "+memory +pids")
			if err != nil {
				t.Fatal(err)
			}
			test.run(t, testParent)
		})
	}
	t.Run("cleans up when a requested controller is missing", func(t *testing.T) {
		testCgroupSetupFailure(t, parent)
	})
}

func testCgroupMembership(t *testing.T, parent string) {
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:   parent,
			MaxTasks: 1,
		},
	}
	cmd := exec.Command("cat", "/proc/self/cgroup")
	var stdout strings.Builder
	cmd.Stdout = &stdout
	if err := r.Run(cmd); err != nil {
		t.Fatal(err)
	}
	membership := strings.TrimSpace(stdout.String())
	wantMembershipPrefix := "0::" + strings.TrimPrefix(parent, cgroupRoot) + "/"
	if !strings.HasPrefix(membership, wantMembershipPrefix) {
		t.Errorf("membership = %q, want prefix %q", membership, wantMembershipPrefix)
	}
}

func testCgroupTaskLimit(t *testing.T, parent string) {
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:   parent,
			MaxTasks: 1,
		},
	}
	cmd := exec.Command("xargs", "true")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = strings.NewReader("argument\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := r.Run(cmd)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) ||
		!strings.Contains(stderr.String(), "Resource temporarily unavailable") {
		t.Errorf(
			"Run returned %v and stderr %q, want task limit to prevent starting another process",
			err,
			stderr.String(),
		)
	}
}

func testCgroupMemoryLimit(t *testing.T, parent string) {
	disableCgroupSwap(t, parent)

	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:      parent,
			MemoryBytes: 16 << 20,
		},
	}
	err := r.Run(exec.Command(os.Args[0], "allocate-memory"))
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Errorf("Run returned %v, want command killed by SIGKILL", err)
	}
}

func testCgroupDescendantCleanup(t *testing.T, parent string) {
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:   parent,
			MaxTasks: 32,
		},
	}
	cmd := exec.Command(os.Args[0], "start-background-child")
	if err := r.Run(cmd); err != nil {
		t.Fatal(err)
	}
}

func testCgroupInheritedOutputPipe(t *testing.T, parent string) {
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:   parent,
			MaxTasks: 32,
		},
	}
	cmd := exec.Command(os.Args[0], "start-background-child")
	var stdout strings.Builder
	cmd.Stdout = &stdout
	err := r.Run(cmd)
	if !errors.Is(err, exec.ErrWaitDelay) || stdout.String() != "started\n" {
		t.Errorf(
			"Run returned %v and stdout %q, want ErrWaitDelay and %q",
			err,
			stdout.String(),
			"started\n",
		)
	}
}

func testCgroupStartFailure(t *testing.T, parent string) {
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:   parent,
			MaxTasks: 1,
		},
	}
	path := filepath.Join(t.TempDir(), "missing-command")
	err := r.Run(exec.Command(path))
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || !errors.Is(pathErr, fs.ErrNotExist) || pathErr.Path != path {
		t.Errorf("Run returned %v, want file not found for %s", err, path)
	}
}

func testCgroupSetupFailure(t *testing.T, parent string) {
	// Enable memory only so Run can apply the first limit before pids.max fails.
	testParent, err := newCgroupParent(t, parent, "+memory")
	if err != nil {
		t.Fatal(err)
	}
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:      testParent,
			MemoryBytes: 16 << 20,
			MaxTasks:    1,
		},
	}
	cmd := exec.Command("true")
	err = r.Run(cmd)
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || !errors.Is(err, fs.ErrNotExist) ||
		filepath.Base(pathErr.Path) != "pids.max" {
		t.Errorf("Run returned %v, want a missing pids.max control file", err)
	}
	if cmd.Process != nil {
		t.Error("Run started the command after cgroup setup failed")
	}
	// The test parent's cleanup also fails if Run leaves a child behind.
}

func testCgroupCommandSettings(t *testing.T, parent string) {
	r := runner.Runner{
		Cgroup: runner.CgroupConfig{
			Parent:   parent,
			MaxTasks: 1,
		},
	}
	cmd := exec.Command("true")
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
}

func cgroupUnavailable(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv(cgroupRequiredEnv) == "1" {
		t.Fatalf(format, args...)
	}
	t.Skipf("%s (try just test-docker)", fmt.Sprintf(format, args...))
}

func newCgroupParent(t *testing.T, root, controllers string) (string, error) {
	t.Helper()
	parent, err := os.MkdirTemp(root, "dsa-sandbox-test-")
	if err != nil {
		return "", fmt.Errorf("create test cgroup: %w", err)
	}
	t.Cleanup(func() {
		if err := os.Remove(parent); err != nil {
			t.Errorf("remove test cgroup: %v", err)
		}
	})
	if err := os.WriteFile(
		filepath.Join(parent, "cgroup.subtree_control"),
		[]byte(controllers),
		0,
	); err != nil {
		return "", fmt.Errorf("enable controllers for the test cgroup: %w", err)
	}
	return parent, nil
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
