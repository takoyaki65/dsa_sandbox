// Package cgroupv2 runs Linux commands with cgroup v2 resource limits.
package cgroupv2

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Config controls the cgroup v2 limits for a command. Zero limits are disabled.
type Config struct {
	// Parent is required when a limit is set. It must be writable and
	// have the requested controllers enabled for its children.
	Parent      string
	MemoryBytes int64
	MaxTasks    int // Counts processes and threads.
}

// Run starts an unstarted cmd, waits for it, and cleans up its cgroup.
// For limited commands, a zero WaitDelay defaults to one second during Run.
// If a descendant holds an I/O pipe open after a successful exit, Run may
// return exec.ErrWaitDelay.
func (c Config) Run(cmd *exec.Cmd) (runErr error) {
	if c.MemoryBytes < 0 || c.MaxTasks < 0 {
		return errors.New("resource limits must be non-negative")
	}
	if c.MemoryBytes == 0 && c.MaxTasks == 0 {
		return cmd.Run()
	}
	if c.Parent == "" {
		return errors.New("limited commands require a parent cgroup")
	}

	groupPath, err := os.MkdirTemp(c.Parent, "exec-")
	if err != nil {
		return err
	}
	defer func() {
		if err := removeCgroup(groupPath); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("clean up cgroup: %w", err))
		}
	}()

	if c.MemoryBytes > 0 {
		if err := writeControl(groupPath, "memory.max", strconv.FormatInt(c.MemoryBytes, 10)); err != nil {
			return err
		}
	}
	if c.MaxTasks > 0 {
		if err := writeControl(groupPath, "pids.max", strconv.Itoa(c.MaxTasks)); err != nil {
			return err
		}
	}
	group, err := os.Open(groupPath)
	if err != nil {
		return err
	}
	defer group.Close()
	return runInCgroup(cmd, int(group.Fd()))
}

func runInCgroup(cmd *exec.Cmd, groupFD int) error {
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
