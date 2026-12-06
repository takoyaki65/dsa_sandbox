package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Runner starts commands with resource limits in a cgroup v2 child. Zero limits are disabled.
type Runner struct {
	// CgroupParent is required when a limit is set. It must be writable and
	// have the requested controllers enabled for its children.
	CgroupParent string
	MemoryBytes  int64
	MaxProcesses int // Counts processes and threads.
	// StackBytes caps the process stack using RLIMIT_STACK. Positive values
	// require util-linux prlimit in PATH and are capped at the inherited hard limit.
	StackBytes int64
}

// Run starts an unstarted cmd, waits for it, and cleans up its cgroup.
// For limited commands, a zero WaitDelay defaults to one second during Run.
// If a descendant holds an I/O pipe open after a successful exit, Run may
// return exec.ErrWaitDelay.
func (r Runner) Run(cmd *exec.Cmd) (runErr error) {
	if r.MemoryBytes < 0 || r.MaxProcesses < 0 || r.StackBytes < 0 {
		return errors.New("resource limits must be non-negative")
	}
	if r.MemoryBytes == 0 && r.MaxProcesses == 0 && r.StackBytes == 0 {
		return cmd.Run()
	}
	if r.CgroupParent == "" {
		return errors.New("limited commands require a parent cgroup")
	}

	path, err := os.MkdirTemp(r.CgroupParent, "exec-")
	if err != nil {
		return err
	}
	defer func() {
		if err := removeCgroup(path); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("clean up cgroup: %w", err))
		}
	}()

	if r.MemoryBytes > 0 {
		if err := writeControl(path, "memory.max", strconv.FormatInt(r.MemoryBytes, 10)); err != nil {
			return err
		}
	}
	if r.MaxProcesses > 0 {
		if err := writeControl(path, "pids.max", strconv.Itoa(r.MaxProcesses)); err != nil {
			return err
		}
	}
	group, err := os.Open(path)
	if err != nil {
		return err
	}
	defer group.Close()
	return runInCgroup(cmd, int(group.Fd()), r.StackBytes)
}

func runInCgroup(cmd *exec.Cmd, groupFD int, stackBytes int64) error {
	if stackBytes > 0 && cmd.Err == nil && cmd.Path != "" {
		path, args := cmd.Path, cmd.Args
		if err := wrapWithStackLimit(cmd, stackBytes); err != nil {
			return err
		}
		defer func() { cmd.Path, cmd.Args = path, args }()
	}

	sysProcAttr, waitDelay := cmd.SysProcAttr, cmd.WaitDelay
	defer func() {
		cmd.SysProcAttr, cmd.WaitDelay = sysProcAttr, waitDelay
	}()

	// Start inside the cgroup so the child is limited before it can execute.
	attr := syscall.SysProcAttr{}
	if sysProcAttr != nil {
		attr = *sysProcAttr
	}
	attr.UseCgroupFD, attr.CgroupFD = true, groupFD
	cmd.SysProcAttr = &attr
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	return cmd.Run()
}

func wrapWithStackLimit(cmd *exec.Cmd, stackBytes int64) error {
	launcher, err := exec.LookPath("prlimit")
	if err != nil {
		return fmt.Errorf("stack limit requires util-linux prlimit: %w", err)
	}
	var inherited syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_STACK, &inherited); err != nil {
		return fmt.Errorf("read inherited stack limit: %w", err)
	}
	limit := strconv.FormatUint(min(uint64(stackBytes), inherited.Max), 10)
	path := cmd.Path
	if !strings.ContainsRune(path, '/') {
		// Match exec.Cmd's working-directory-relative path instead of searching PATH again.
		path = "./" + path
	}
	args := []string{launcher, "--stack=" + limit, "--", path}
	if len(cmd.Args) > 1 {
		args = append(args, cmd.Args[1:]...)
	}
	cmd.Path, cmd.Args = launcher, args
	return nil
}

func writeControl(group, name, value string) error {
	file, err := os.OpenFile(filepath.Join(group, name), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.WriteString(file, value)
	return err
}

func removeCgroup(path string) error {
	err := os.Remove(path)
	if !errors.Is(err, syscall.EBUSY) {
		return err
	}
	// The command exited but left descendants behind.
	if err := writeControl(path, "cgroup.kill", "1"); err != nil {
		return err
	}
	deadline := time.Now().Add(time.Second)
	for {
		err := os.Remove(path)
		if !errors.Is(err, syscall.EBUSY) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}
